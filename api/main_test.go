package main

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"olympiad/internal/storage"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func newTestServer(t *testing.T) (*sql.DB, *httptest.Server) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "test.db")
	db, err := storage.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := storage.Migrate(db); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(newHandler(db))
	t.Cleanup(func() { srv.Close(); db.Close() })
	return db, srv
}

func request(t *testing.T, srv *httptest.Server, method, path string, body any, hdr map[string]string) (int, string) {
	t.Helper()
	var reader io.Reader
	switch v := body.(type) {
	case nil:
	case []byte:
		reader = bytes.NewReader(v)
	case string:
		reader = bytes.NewReader([]byte(v))
	default:
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		reader = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, srv.URL+path, reader)
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	data, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(data)
}

func jsonHdr(extra map[string]string) map[string]string {
	h := map[string]string{"Content-Type": "application/json"}
	for k, v := range extra {
		h[k] = v
	}
	return h
}

func seedBasic(t *testing.T, srv *httptest.Server) {
	t.Helper()
	for i, c := range []string{"U1", "U2", "U3"} {
		code, body := request(t, srv, "POST", "/api/participant", map[string]any{"code": c, "order_num": i + 1}, jsonHdr(nil))
		if code != 201 {
			t.Fatalf("participant %s: %d %s", c, code, body)
		}
	}
	code, body := request(t, srv, "POST", "/api/round", map[string]any{"code": "R1", "order_num": 1, "max_points": 10}, jsonHdr(nil))
	if code != 201 {
		t.Fatalf("round: %d %s", code, body)
	}
}

func setScore(t *testing.T, srv *httptest.Server, p string, v int) int {
	t.Helper()
	code, body := request(t, srv, "POST", "/api/score", map[string]any{"participant_code": p, "round_code": "R1", "value": v}, jsonHdr(nil))
	if code != 201 {
		t.Fatalf("score %s: %d %s", p, code, body)
	}
	return code
}

func publish(t *testing.T, srv *httptest.Server) string {
	t.Helper()
	code, body := request(t, srv, "POST", "/api/protocol/publish", nil, nil)
	if code != 201 {
		t.Fatalf("publish: %d %s", code, body)
	}
	return body
}

func createAppeal(t *testing.T, srv *httptest.Server, p string, proposed int, hdr map[string]string) int {
	t.Helper()
	code, body := request(t, srv, "POST", "/api/appeal", map[string]any{
		"participant_code": p, "round_code": "R1", "proposed_value": proposed, "reason": "не учтено задание",
	}, jsonHdr(hdr))
	if code != 201 {
		t.Fatalf("appeal: %d %s", code, body)
	}
	var res struct {
		AppealID int `json:"appeal_id"`
	}
	_ = json.Unmarshal([]byte(body), &res)
	return res.AppealID
}

func totalOf(t *testing.T, srv *httptest.Server, p string) int {
	t.Helper()
	code, body := request(t, srv, "GET", "/api/participant/"+p+"/scores", nil, nil)
	if code != 200 {
		t.Fatalf("scores %s: %d %s", p, code, body)
	}
	var res struct {
		Total int `json:"total"`
	}
	_ = json.Unmarshal([]byte(body), &res)
	return res.Total
}

func TestRestartPreservesData(t *testing.T) {
	path := filepath.Join(t.TempDir(), "restart.db")
	db1, err := storage.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := storage.Migrate(db1); err != nil {
		t.Fatal(err)
	}
	srv1 := httptest.NewServer(newHandler(db1))
	seedBasic(t, srv1)
	setScore(t, srv1, "U1", 8)
	srv1.Close()
	db1.Close()

	db2, err := storage.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db2.Close()
	if err := storage.Migrate(db2); err != nil {
		t.Fatal(err)
	}
	srv2 := httptest.NewServer(newHandler(db2))
	defer srv2.Close()

	if total := totalOf(t, srv2, "U1"); total != 8 {
		t.Fatalf("после перезапуска сумма %d, ожидали 8", total)
	}
}

func TestMigrationIsIdempotentOnSnapshot(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "evidence", "snapshot_v1.db"))
	if err != nil {
		t.Skip("нет снимка evidence/snapshot_v1.db")
	}
	path := filepath.Join(t.TempDir(), "snap.db")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	db, err := storage.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	if err := storage.Migrate(db); err != nil {
		t.Fatal(err)
	}
	counts := func() (int, int, int, int) {
		var p, s, a, m int
		db.QueryRow(`SELECT COUNT(*) FROM participant`).Scan(&p)
		db.QueryRow(`SELECT COUNT(*) FROM score`).Scan(&s)
		db.QueryRow(`SELECT COUNT(*) FROM appeal`).Scan(&a)
		db.QueryRow(`SELECT COUNT(*) FROM schema_migrations`).Scan(&m)
		return p, s, a, m
	}
	p1, s1, a1, m1 := counts()
	if err := storage.Migrate(db); err != nil {
		t.Fatal(err)
	}
	p2, s2, a2, m2 := counts()
	if p1 != p2 || s1 != s2 || a1 != a2 || m1 != m2 {
		t.Fatalf("повторная миграция изменила данные: %d/%d/%d/%d -> %d/%d/%d/%d", p1, s1, a1, m1, p2, s2, a2, m2)
	}
}

func TestImportInvalidRejectedAndRolledBack(t *testing.T) {
	_, srv := newTestServer(t)
	seedBasic(t, srv)
	invalid := "person;round;points\nU1;R1;8\nU2;R1;10\nU3;R1;11\n"
	code, body := request(t, srv, "POST", "/api/import/scores/preview?filename=invalid.csv", []byte(invalid), map[string]string{"Content-Type": "text/csv"})
	if code != 200 || !strings.Contains(body, "строка 4") || !strings.Contains(body, "points") || !strings.Contains(body, `"can_apply":false`) {
		t.Fatalf("предпросмотр invalid.csv: %d %s", code, body)
	}
	code, body = request(t, srv, "POST", "/api/import/scores?filename=invalid.csv", []byte(invalid), map[string]string{
		"Content-Type": "text/csv", "X-Profile": "председатель жюри",
	})
	if code != 400 {
		t.Fatalf("импорт invalid.csv: %d %s", code, body)
	}
	if totalOf(t, srv, "U1") != 0 || totalOf(t, srv, "U2") != 0 || totalOf(t, srv, "U3") != 0 {
		t.Fatal("после неверного файла баллы попали в базу")
	}
	_, logBody := request(t, srv, "GET", "/api/import/log", nil, nil)
	if !strings.Contains(logBody, "invalid.csv") || !strings.Contains(logBody, "строка 4") {
		t.Fatalf("журнал импорта не зафиксировал отказ: %s", logBody)
	}
}

func TestImportRepeatAndConflict(t *testing.T) {
	_, srv := newTestServer(t)
	seedBasic(t, srv)
	valid := "person;round;points\nU1;R1;8\nU2;R1;10\n"
	chair := map[string]string{"Content-Type": "text/csv", "X-Profile": "председатель жюри", "X-Command-Id": "imp-1"}
	code, body := request(t, srv, "POST", "/api/import/scores?filename=input.csv", []byte(valid), chair)
	if code != 200 || !strings.Contains(body, `"accepted":2`) {
		t.Fatalf("импорт input.csv: %d %s", code, body)
	}
	if totalOf(t, srv, "U1") != 8 || totalOf(t, srv, "U2") != 10 {
		t.Fatal("баллы не сохранены")
	}

	code, body = request(t, srv, "POST", "/api/import/scores?filename=input.csv", []byte(valid), map[string]string{
		"Content-Type": "text/csv", "X-Profile": "председатель жюри", "X-Command-Id": "imp-2",
	})
	if code != 400 || !strings.Contains(body, `"skipped":2`) || !strings.Contains(body, `"accepted":0`) {
		t.Fatalf("повторный импорт того же файла: %d %s", code, body)
	}
	if totalOf(t, srv, "U1") != 8 {
		t.Fatal("повтор импорта создал дубль")
	}

	conflict := "person;round;points\nU1;R1;9\n"
	code, body = request(t, srv, "POST", "/api/import/scores?filename=conflict.csv", []byte(conflict), map[string]string{
		"Content-Type": "text/csv", "X-Profile": "председатель жюри", "X-Command-Id": "imp-3",
	})
	if code != 400 || !strings.Contains(body, "конфликт") {
		t.Fatalf("конфликт ключа должен отклоняться: %d %s", code, body)
	}
	if totalOf(t, srv, "U1") != 8 {
		t.Fatal("конфликт перезаписал балл")
	}
}

func TestImportRequiresChairman(t *testing.T) {
	_, srv := newTestServer(t)
	seedBasic(t, srv)
	valid := "person;round;points\nU1;R1;8\n"
	code, body := request(t, srv, "POST", "/api/import/scores?filename=input.csv", []byte(valid), map[string]string{
		"Content-Type": "text/csv", "X-Profile": "секретарь",
	})
	if code != 403 {
		t.Fatalf("импорт секретарём: %d %s", code, body)
	}
	if totalOf(t, srv, "U1") != 0 {
		t.Fatal("импорт без прав изменил данные")
	}
}

func TestCommandReplayAndConflict(t *testing.T) {
	db, srv := newTestServer(t)
	seedBasic(t, srv)
	setScore(t, srv, "U1", 8)
	id := createAppeal(t, srv, "U1", 10, map[string]string{"X-Command-Id": "cmd-1"})

	code, body := request(t, srv, "POST", "/api/appeal", map[string]any{
		"participant_code": "U1", "round_code": "R1", "proposed_value": 10, "reason": "не учтено задание",
	}, jsonHdr(map[string]string{"X-Command-Id": "cmd-1"}))
	if code != 201 {
		t.Fatalf("повтор команды: %d %s", code, body)
	}
	var res struct {
		AppealID int `json:"appeal_id"`
	}
	_ = json.Unmarshal([]byte(body), &res)
	if res.AppealID != id {
		t.Fatalf("повтор создал новую апелляцию: %d вместо %d", res.AppealID, id)
	}
	var count int
	db.QueryRow(`SELECT COUNT(*) FROM appeal`).Scan(&count)
	if count != 1 {
		t.Fatalf("апелляций %d, ожидали 1", count)
	}

	code, _ = request(t, srv, "POST", "/api/appeal", map[string]any{
		"participant_code": "U1", "round_code": "R1", "proposed_value": 9, "reason": "другое основание",
	}, jsonHdr(map[string]string{"X-Command-Id": "cmd-1"}))
	if code != 409 {
		t.Fatalf("тот же код с другими данными должен дать 409, дал %d", code)
	}
}

func TestStaleVersionRejected(t *testing.T) {
	_, srv := newTestServer(t)
	seedBasic(t, srv)
	setScore(t, srv, "U1", 8)
	setScore(t, srv, "U2", 2)
	setScore(t, srv, "U3", 5)
	publish(t, srv)
	id := createAppeal(t, srv, "U1", 9, nil)

	code, _ := request(t, srv, "POST", "/api/appeal/"+itoa(id)+"/review", map[string]any{"action": "pass", "expected_version": 99}, jsonHdr(nil))
	if code != 409 {
		t.Fatalf("устаревшая версия при передаче: %d", code)
	}
	code, body := request(t, srv, "POST", "/api/appeal/"+itoa(id)+"/review", map[string]any{"action": "pass", "expected_version": 1}, jsonHdr(nil))
	if code != 200 {
		t.Fatalf("передача с верной версией: %d %s", code, body)
	}
	code, _ = request(t, srv, "POST", "/api/appeal/"+itoa(id)+"/decision", map[string]any{"decision": "accepted", "expected_version": 99}, jsonHdr(nil))
	if code != 409 {
		t.Fatalf("устаревшая версия при решении: %d", code)
	}
	code, body = request(t, srv, "POST", "/api/appeal/"+itoa(id)+"/decision", map[string]any{"decision": "accepted", "expected_version": 1}, jsonHdr(nil))
	if code != 200 {
		t.Fatalf("решение: %d %s", code, body)
	}
	code, _ = request(t, srv, "POST", "/api/appeal/"+itoa(id)+"/decision", map[string]any{"decision": "rejected", "expected_version": 1}, jsonHdr(nil))
	if code != 400 {
		t.Fatalf("повторное решение должно отклоняться: %d", code)
	}
	code, body = request(t, srv, "POST", "/api/appeal/"+itoa(id)+"/confirm", map[string]any{"expected_version": 1}, jsonHdr(nil))
	if code != 200 {
		t.Fatalf("подтверждение: %d %s", code, body)
	}
	if totalOf(t, srv, "U1") != 9 {
		t.Fatalf("после подтверждения балл U1 = %d, ожидали 9", totalOf(t, srv, "U1"))
	}
	code, _ = request(t, srv, "POST", "/api/appeal/"+itoa(id)+"/confirm", map[string]any{"expected_version": 1}, jsonHdr(nil))
	if code != 400 {
		t.Fatalf("повторное подтверждение должно отклоняться: %d", code)
	}
}

func TestStaleScoreVersionAtDecision(t *testing.T) {
	_, srv := newTestServer(t)
	seedBasic(t, srv)
	setScore(t, srv, "U1", 8)
	setScore(t, srv, "U2", 2)
	setScore(t, srv, "U3", 5)
	publish(t, srv)
	id := createAppeal(t, srv, "U1", 9, nil)
	request(t, srv, "POST", "/api/appeal/"+itoa(id)+"/review", map[string]any{"action": "pass", "expected_version": 1}, jsonHdr(nil))

	setScore(t, srv, "U1", 7)

	code, body := request(t, srv, "POST", "/api/appeal/"+itoa(id)+"/decision", map[string]any{"decision": "accepted", "expected_version": 1}, jsonHdr(nil))
	if code != 409 || !strings.Contains(body, "основание устарело") {
		t.Fatalf("решение по изменённой оценке: %d %s", code, body)
	}
}

func TestRollbackOnFailureInsideImport(t *testing.T) {
	db, srv := newTestServer(t)
	seedBasic(t, srv)
	if _, err := db.Exec(`CREATE TRIGGER fail_u2 BEFORE INSERT ON score
		WHEN NEW.participant_id = (SELECT id FROM participant WHERE code = 'U2')
		BEGIN SELECT RAISE(ABORT, 'сбой'); END`); err != nil {
		t.Fatal(err)
	}

	csv := "person;round;points\nU1;R1;8\nU2;R1;10\n"
	hdr := map[string]string{"Content-Type": "text/csv", "X-Profile": "председатель жюри", "X-Command-Id": "rollback-1"}
	code, _ := request(t, srv, "POST", "/api/import/scores?filename=input.csv", []byte(csv), hdr)
	if code < 400 {
		t.Fatalf("ожидали отказ при сбое, получили %d", code)
	}
	if totalOf(t, srv, "U1") != 0 || totalOf(t, srv, "U2") != 0 {
		t.Fatal("первая запись не откатилась")
	}
	var cmdCount int
	db.QueryRow(`SELECT COUNT(*) FROM command_log WHERE command_id = 'rollback-1'`).Scan(&cmdCount)
	if cmdCount != 0 {
		t.Fatal("неуспешная команда сохранена в command_log")
	}

	if _, err := db.Exec(`DROP TRIGGER fail_u2`); err != nil {
		t.Fatal(err)
	}
	code, body := request(t, srv, "POST", "/api/import/scores?filename=input.csv", []byte(csv), hdr)
	if code != 200 {
		t.Fatalf("повтор после устранения сбоя: %d %s", code, body)
	}
	if totalOf(t, srv, "U1") != 8 || totalOf(t, srv, "U2") != 10 {
		t.Fatal("повтор не применил импорт")
	}
}

func TestQuotaBorderIncluded(t *testing.T) {
	_, srv := newTestServer(t)
	for i, c := range []string{"U1", "U2", "U3", "U4"} {
		request(t, srv, "POST", "/api/participant", map[string]any{"code": c, "order_num": i + 1}, jsonHdr(nil))
	}
	request(t, srv, "POST", "/api/round", map[string]any{"code": "R1", "order_num": 1, "max_points": 10}, jsonHdr(nil))
	for p, v := range map[string]int{"U1": 10, "U2": 9, "U3": 9, "U4": 7} {
		setScore(t, srv, p, v)
	}
	publish(t, srv)

	code, body := request(t, srv, "POST", "/api/quota", map[string]any{"quota": 2}, jsonHdr(map[string]string{"X-Profile": "председатель жюри"}))
	if code != 200 {
		t.Fatalf("квота: %d %s", code, body)
	}
	_, body = request(t, srv, "GET", "/api/finalists", nil, nil)
	var list struct {
		PassingScore int `json:"passing_score"`
		Finalists    []struct {
			ParticipantCode string `json:"participant_code"`
		} `json:"finalists"`
	}
	_ = json.Unmarshal([]byte(body), &list)
	if list.PassingScore != 9 || len(list.Finalists) != 3 {
		t.Fatalf("при квоте 2 и итогах 10,9,9,7: проходной %d, финалистов %d (%s)", list.PassingScore, len(list.Finalists), body)
	}

	request(t, srv, "POST", "/api/finalists/apply", nil, jsonHdr(map[string]string{"X-Profile": "председатель жюри"}))
	setScore(t, srv, "U3", 8)
	publish(t, srv)
	code, body = request(t, srv, "POST", "/api/finalists/apply", map[string]any{"quota": 2}, jsonHdr(map[string]string{"X-Profile": "председатель жюри"}))
	if code != 200 || !strings.Contains(body, `"removed":["U3"]`) {
		t.Fatalf("после снижения девятки: %d %s", code, body)
	}
}

func TestRejectedAppealDoesNotChangeProtocol(t *testing.T) {
	_, srv := newTestServer(t)
	seedBasic(t, srv)
	setScore(t, srv, "U1", 8)
	setScore(t, srv, "U2", 2)
	setScore(t, srv, "U3", 5)
	publish(t, srv)
	_, before := request(t, srv, "GET", "/api/protocol/latest", nil, nil)

	id := createAppeal(t, srv, "U1", 10, nil)
	request(t, srv, "POST", "/api/appeal/"+itoa(id)+"/review", map[string]any{"action": "pass", "expected_version": 1}, jsonHdr(nil))
	request(t, srv, "POST", "/api/appeal/"+itoa(id)+"/decision", map[string]any{"decision": "rejected", "expected_version": 1}, jsonHdr(nil))
	code, body := request(t, srv, "POST", "/api/appeal/"+itoa(id)+"/confirm", map[string]any{"expected_version": 1}, jsonHdr(nil))
	if code != 200 {
		t.Fatalf("подтверждение отклонённой: %d %s", code, body)
	}
	_, after := request(t, srv, "GET", "/api/protocol/latest", nil, nil)
	if before != after {
		t.Fatalf("отклонённая апелляция изменила протокол:\n%s\n%s", before, after)
	}
	if totalOf(t, srv, "U1") != 8 {
		t.Fatal("отклонённая апелляция изменила балл")
	}
}

func itoa(v int) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func TestFinalistsApplyTwiceRejected(t *testing.T) {
	_, srv := newTestServer(t)
	seedBasic(t, srv)
	setScore(t, srv, "U1", 8)
	setScore(t, srv, "U2", 5)
	setScore(t, srv, "U3", 1)
	publish(t, srv)

	chair := map[string]string{"X-Profile": "chairman"}
	code, body := request(t, srv, "POST", "/api/quota", map[string]any{"quota": 1}, jsonHdr(chair))
	if code != 200 {
		t.Fatalf("квота: %d %s", code, body)
	}
	code, body = request(t, srv, "POST", "/api/finalists/apply", map[string]any{"quota": 1}, jsonHdr(chair))
	if code != 200 {
		t.Fatalf("первое утверждение: %d %s", code, body)
	}
	code, body = request(t, srv, "POST", "/api/finalists/apply", map[string]any{"quota": 1}, jsonHdr(chair))
	if code != 400 || !strings.Contains(body, "уже утверждено") {
		t.Fatalf("повторное утверждение должно отклоняться: %d %s", code, body)
	}
}

func TestImportRoundFilter(t *testing.T) {
	_, srv := newTestServer(t)
	seedBasic(t, srv)
	code, body := request(t, srv, "POST", "/api/round", map[string]any{"code": "R2", "order_num": 2, "max_points": 10}, jsonHdr(nil))
	if code != 201 {
		t.Fatalf("round R2: %d %s", code, body)
	}
	csv := "person;round;points\nU1;R1;8\nU2;R1;10\nU2;R2;3\n"
	chair := map[string]string{"Content-Type": "text/csv", "X-Profile": "chairman"}

	code, body = request(t, srv, "POST", "/api/import/scores/preview?filename=input.csv&round=R1", []byte(csv), chair)
	if code != 200 || !strings.Contains(body, `"can_apply":false`) || !strings.Contains(body, "не совпадает с выбранным") {
		t.Fatalf("предпросмотр с ограничением тура: %d %s", code, body)
	}
	code, body = request(t, srv, "POST", "/api/import/scores?filename=input.csv&round=R1", []byte(csv), chair)
	if code != 400 {
		t.Fatalf("импорт с чужим туром должен отклоняться: %d %s", code, body)
	}
	if totalOf(t, srv, "U1") != 0 {
		t.Fatal("после отклонённого импорта баллы попали в базу")
	}

	code, body = request(t, srv, "POST", "/api/import/scores?filename=input.csv", []byte(csv), chair)
	if code != 200 || !strings.Contains(body, `"accepted":3`) {
		t.Fatalf("импорт без ограничения тура: %d %s", code, body)
	}
}

func TestJuryOpinions(t *testing.T) {
	_, srv := newTestServer(t)
	seedBasic(t, srv)
	setScore(t, srv, "U1", 8)
	setScore(t, srv, "U2", 5)
	setScore(t, srv, "U3", 1)
	publish(t, srv)

	id := createAppeal(t, srv, "U1", 9, nil)
	request(t, srv, "POST", "/api/appeal/"+itoa(id)+"/review", map[string]any{"action": "pass", "expected_version": 1}, jsonHdr(nil))
	member := jsonHdr(map[string]string{"X-Profile": "member"})

	code, body := request(t, srv, "POST", "/api/appeal/"+itoa(id)+"/decision", map[string]any{
		"decision": "accepted", "expected_version": 1,
		"opinions": []map[string]string{{"code": "J1", "verdict": "accepted"}, {"code": "J2", "verdict": "rejected"}},
	}, member)
	if code != 400 || !strings.Contains(body, "председател") {
		t.Fatalf("расхождение без председателя должно отклоняться: %d %s", code, body)
	}

	code, body = request(t, srv, "POST", "/api/appeal/"+itoa(id)+"/decision", map[string]any{
		"decision": "accepted", "expected_version": 1,
		"opinions":   []map[string]string{{"code": "J1", "verdict": "accepted"}, {"code": "J2", "verdict": "rejected"}},
		"chair_code": "J1",
	}, member)
	if code != 400 {
		t.Fatalf("председатель с кодом члена жюри недопустим: %d %s", code, body)
	}

	code, body = request(t, srv, "POST", "/api/appeal/"+itoa(id)+"/decision", map[string]any{
		"decision": "accepted", "expected_version": 1,
		"opinions":   []map[string]string{{"code": "J1", "verdict": "accepted"}, {"code": "J2", "verdict": "rejected"}},
		"chair_code": "CH1",
	}, member)
	if code != 200 {
		t.Fatalf("итог председателя должен приниматься: %d %s", code, body)
	}

	_, appealsBody := request(t, srv, "GET", "/api/appeals", nil, nil)
	if !strings.Contains(appealsBody, `"jury1_code":"J1"`) || !strings.Contains(appealsBody, `"jury2_verdict":"rejected"`) || !strings.Contains(appealsBody, `"chair_code":"CH1"`) {
		t.Fatalf("заключения не сохранены: %s", appealsBody)
	}
}

func TestCompareFinalistSets(t *testing.T) {
	_, srv := newTestServer(t)
	seedBasic(t, srv)
	setScore(t, srv, "U1", 10)
	setScore(t, srv, "U2", 9)
	setScore(t, srv, "U3", 8)
	publish(t, srv)
	chair := map[string]string{"X-Profile": "chairman"}

	code, body := request(t, srv, "POST", "/api/finalists/apply", map[string]any{"quota": 2}, jsonHdr(chair))
	if code != 200 {
		t.Fatalf("первый набор: %d %s", code, body)
	}

	setScore(t, srv, "U3", 10)
	publish(t, srv)
	request(t, srv, "POST", "/api/finalists/apply", map[string]any{"quota": 2}, jsonHdr(chair))

	code, body = request(t, srv, "GET", "/api/finalists/compare", nil, nil)
	if code != 200 {
		t.Fatalf("сравнение наборов: %d %s", code, body)
	}
	var diff struct {
		Added   []string `json:"added"`
		Removed []string `json:"removed"`
	}
	_ = json.Unmarshal([]byte(body), &diff)
	hasAdded, hasRemoved := false, false
	for _, c := range diff.Added {
		if c == "U3" {
			hasAdded = true
		}
	}
	for _, c := range diff.Removed {
		if c == "U2" {
			hasRemoved = true
		}
	}
	if !hasAdded || !hasRemoved {
		t.Fatalf("ожидали вошёл U3 и выбыл U2: %s", body)
	}
}

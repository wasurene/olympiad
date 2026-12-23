package main

import (
	"strings"
	"testing"
)

func TestProfileRights(t *testing.T) {
	_, srv := newTestServer(t)
	seedBasic(t, srv)
	setScore(t, srv, "U1", 8)
	setScore(t, srv, "U2", 5)
	setScore(t, srv, "U3", 1)
	publish(t, srv)

	code, body := request(t, srv, "POST", "/api/appeal/1/review", map[string]any{
		"action": "pass", "expected_version": 1,
	}, jsonHdr(map[string]string{"X-Profile": "participant"}))
	if code != 403 {
		t.Fatalf("участник не должен передавать апелляцию в C: %d %s", code, body)
	}

	id := createAppeal(t, srv, "U1", 9, nil)
	code, body = request(t, srv, "POST", "/api/appeal/"+itoa(id)+"/review", map[string]any{
		"action": "pass", "expected_version": 1,
	}, jsonHdr(map[string]string{"X-Profile": "secretary"}))
	if code != 200 {
		t.Fatalf("секретарь должен передавать в C: %d %s", code, body)
	}

	code, body = request(t, srv, "POST", "/api/appeal/"+itoa(id)+"/decision", map[string]any{
		"decision": "accepted", "expected_version": 1,
		"opinions": []map[string]string{{"code": "J1", "verdict": "accepted"}, {"code": "J2", "verdict": "accepted"}},
	}, jsonHdr(map[string]string{"X-Profile": "secretary"}))
	if code != 403 {
		t.Fatalf("секретарь не должен решать за жюри: %d %s", code, body)
	}

	code, body = request(t, srv, "POST", "/api/appeal/"+itoa(id)+"/decision", map[string]any{
		"decision": "accepted", "expected_version": 1,
		"opinions": []map[string]string{{"code": "J1", "verdict": "accepted"}, {"code": "J2", "verdict": "accepted"}},
	}, jsonHdr(map[string]string{"X-Profile": "member"}))
	if code != 200 {
		t.Fatalf("член жюри должен решать: %d %s", code, body)
	}

	code, body = request(t, srv, "POST", "/api/appeal/"+itoa(id)+"/confirm", map[string]any{
		"expected_version": 1,
	}, jsonHdr(map[string]string{"X-Profile": "member"}))
	if code != 403 {
		t.Fatalf("член жюри не должен подтверждать итог: %d %s", code, body)
	}

	code, body = request(t, srv, "POST", "/api/appeal/"+itoa(id)+"/confirm", map[string]any{
		"expected_version": 1,
	}, jsonHdr(map[string]string{"X-Profile": "secretary"}))
	if code != 403 {
		t.Fatalf("секретарь не должен подтверждать итог (Ф-06 — председатель): %d %s", code, body)
	}

	code, body = request(t, srv, "POST", "/api/appeal/"+itoa(id)+"/confirm", map[string]any{
		"expected_version": 1,
	}, jsonHdr(map[string]string{"X-Profile": "chairman"}))
	if code != 200 {
		t.Fatalf("председатель должен подтверждать итог: %d %s", code, body)
	}
}

func TestProfileRightsStrict(t *testing.T) {
	_, srv := newTestServer(t)
	seedBasic(t, srv)
	setScore(t, srv, "U1", 8)
	setScore(t, srv, "U2", 5)
	setScore(t, srv, "U3", 1)
	publish(t, srv)
	chair := map[string]string{"X-Profile": "chairman"}

	code, body := request(t, srv, "POST", "/api/participant", map[string]any{"code": "U9", "order_num": 9}, jsonHdr(nil))
	if code != 403 {
		t.Fatalf("секретарь не должен создавать участника: %d %s", code, body)
	}
	code, body = request(t, srv, "POST", "/api/participant", map[string]any{"code": "U9", "order_num": 9}, jsonHdr(chair))
	if code != 201 {
		t.Fatalf("председатель создаёт участника: %d %s", code, body)
	}
	code, body = request(t, srv, "POST", "/api/round", map[string]any{"code": "R9", "order_num": 9, "max_points": 5}, jsonHdr(nil))
	if code != 403 {
		t.Fatalf("секретарь не должен создавать тур: %d %s", code, body)
	}

	code, body = request(t, srv, "POST", "/api/appeal", map[string]any{
		"participant_code": "U2", "round_code": "R1", "proposed_value": 9, "reason": "чужая",
	}, jsonHdr(map[string]string{"X-Profile": "participant", "X-Participant-Code": "U1"}))
	if code != 403 {
		t.Fatalf("чужая заявка должна отклоняться: %d %s", code, body)
	}
	code, body = request(t, srv, "POST", "/api/appeal", map[string]any{
		"participant_code": "U1", "round_code": "R1", "proposed_value": 9, "reason": "без кода",
	}, jsonHdr(map[string]string{"X-Profile": "participant"}))
	if code != 403 {
		t.Fatalf("заявка без X-Participant-Code должна отклоняться: %d %s", code, body)
	}

	id := createAppeal(t, srv, "U1", 9, nil)
	code, body = request(t, srv, "GET", "/api/participant/U2/appeals", nil, map[string]string{"X-Profile": "participant", "X-Participant-Code": "U1"})
	if code != 403 {
		t.Fatalf("участник не должен читать чужие апелляции: %d %s", code, body)
	}
	code, body = request(t, srv, "GET", "/api/participant/U1/appeals", nil, map[string]string{"X-Profile": "participant", "X-Participant-Code": "U1"})
	if code != 200 {
		t.Fatalf("участник должен читать свои апелляции: %d %s", code, body)
	}

	code, body = request(t, srv, "POST", "/api/appeal/"+itoa(id)+"/review", map[string]any{"action": "pass", "expected_version": 1}, jsonHdr(nil))
	if code != 200 {
		t.Fatalf("секретарь передаёт в C: %d %s", code, body)
	}
	code, body = request(t, srv, "POST", "/api/appeal/"+itoa(id)+"/decision", map[string]any{
		"decision": "accepted", "expected_version": 1,
		"opinions": []map[string]string{{"code": "J1", "verdict": "accepted"}, {"code": "J2", "verdict": "accepted"}},
	}, jsonHdr(nil))
	if code != 403 {
		t.Fatalf("без X-Profile решение жюри должно быть недоступно: %d %s", code, body)
	}
	_, list := request(t, srv, "GET", "/api/appeals", nil, nil)
	if !strings.Contains(list, `"work_code":"WORK-`) || !strings.Contains(list, `"current_value":8`) {
		t.Fatalf("в апелляции должны быть код работы и оспариваемый балл: %s", list)
	}
}

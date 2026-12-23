package storage

import (
	"database/sql"
	"errors"
	"fmt"
)

type StaleVersionError struct {
	Message        string
	CurrentVersion int
}

func (e *StaleVersionError) Error() string { return e.Message }

type JuryOpinion struct {
	Code    string `json:"code"`
	Verdict string `json:"verdict"`
}

func checkExpectedVersion(tx *sql.Tx, appealID, expected int) error {
	if expected <= 0 {
		return nil
	}
	var actual int
	err := tx.QueryRow(`SELECT version FROM appeal WHERE id = ?`, appealID).Scan(&actual)
	if errors.Is(err, sql.ErrNoRows) {
		return errors.New("апелляция не найдена")
	}
	if err != nil {
		return err
	}
	if actual != expected {
		return &StaleVersionError{
			Message:        fmt.Sprintf("устаревшая версия: ожидалась %d, актуальная %d", expected, actual),
			CurrentVersion: actual,
		}
	}
	return nil
}

type Appeal struct {
	ID             int    `json:"id"`
	CaseID         string `json:"case_id"`
	ScoreID        int    `json:"score_id"`
	RoundCode      string `json:"round_code"`
	WorkCode       string `json:"work_code"`
	CurrentValue   *int   `json:"current_value"`
	Request        string `json:"request"`
	Justification  string `json:"justification"`
	Decision       string `json:"decision"`
	WorkflowStatus string `json:"workflow_status"`
	ReturnReason   string `json:"return_reason"`
	Version        int    `json:"version"`
	CreatedAt      string `json:"created_at"`
	DecidedAt      string `json:"decided_at"`
	ProposedValue  int    `json:"proposed_value"`
	Jury1Code      string `json:"jury1_code"`
	Jury1Verdict   string `json:"jury1_verdict"`
	Jury2Code      string `json:"jury2_code"`
	Jury2Verdict   string `json:"jury2_verdict"`
	ChairCode      string `json:"chair_code"`
	ChairComment   string `json:"chair_comment"`
}

type AppealRevision struct {
	Version       int    `json:"version"`
	Request       string `json:"request"`
	Justification string `json:"justification"`
	ReturnReason  string `json:"return_reason"`
	SavedAt       string `json:"saved_at"`
}

func ListAppealRevision(db *sql.DB, appealID int) ([]AppealRevision, error) {
	rows, err := db.Query(
		`SELECT version, request, COALESCE(justification,''), COALESCE(return_reason,''), saved_at
		 FROM appeal_revision
		 WHERE appeal_id = ?
		 ORDER BY version`,
		appealID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := []AppealRevision{}
	for rows.Next() {
		var r AppealRevision
		if err := rows.Scan(&r.Version, &r.Request, &r.Justification, &r.ReturnReason, &r.SavedAt); err != nil {
			return nil, err
		}
		result = append(result, r)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return result, nil
}

const appealSelect = `
	SELECT a.id, COALESCE(a.case_id,''), a.score_id, r.code, a.request, COALESCE(a.justification,''),
	       COALESCE(a.proposed_value,0),
	       a.decision, a.workflow_status, COALESCE(a.return_reason,''), a.version,
	       a.created_at, COALESCE(a.decided_at,''),
	       COALESCE(a.jury1_code,''), COALESCE(a.jury1_verdict,''),
	       COALESCE(a.jury2_code,''), COALESCE(a.jury2_verdict,''), COALESCE(a.chair_code,''),
	       COALESCE(a.chair_comment,''),
	       'WORK-' || s.participant_id,
	       (SELECT sc.value FROM score sc
	        WHERE sc.participant_id = s.participant_id AND sc.round_id = s.round_id
	        ORDER BY sc.version DESC LIMIT 1)
	FROM appeal a
	JOIN score s ON s.id = a.score_id
	JOIN round r ON r.id = s.round_id
`

func scanAppeal(scanner interface{ Scan(...any) error }) (Appeal, error) {
	var a Appeal
	var cur sql.NullInt64
	err := scanner.Scan(
		&a.ID, &a.CaseID, &a.ScoreID, &a.RoundCode, &a.Request, &a.Justification,
		&a.ProposedValue,
		&a.Decision, &a.WorkflowStatus, &a.ReturnReason, &a.Version, &a.CreatedAt, &a.DecidedAt,
		&a.Jury1Code, &a.Jury1Verdict, &a.Jury2Code, &a.Jury2Verdict, &a.ChairCode, &a.ChairComment,
		&a.WorkCode, &cur,
	)
	if cur.Valid {
		v := int(cur.Int64)
		a.CurrentValue = &v
	}
	return a, err
}

func GetAppealOwnerCode(db *sql.DB, appealID int) (string, error) {
	var code string
	err := db.QueryRow(
		`SELECT p.code FROM appeal a
		 JOIN score s ON s.id = a.score_id
		 JOIN participant p ON p.id = s.participant_id
		 WHERE a.id = ?`, appealID,
	).Scan(&code)
	return code, err
}

func CreateAppeal(db *sql.DB, participantID, roundID int, proposedValue int, reason string) (int64, error) {
	tx, err := db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	var scoreID int
	err = tx.QueryRow(
		`SELECT id FROM score WHERE participant_id = ? AND round_id = ?
		 ORDER BY version DESC LIMIT 1`,
		participantID, roundID,
	).Scan(&scoreID)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, errors.New("оценка для этого тура еще не внесена")
	}
	if err != nil {
		return 0, err
	}

	var open int
	err = tx.QueryRow(
		`SELECT COUNT(*) FROM appeal a
		 JOIN score s ON s.id = a.score_id
		 WHERE s.participant_id = ? AND s.round_id = ?
		   AND a.active = 1
		   AND a.decision = 'pending' AND a.workflow_status IN ('new','passed_to_c','returned')`,
		participantID, roundID,
	).Scan(&open)
	if err != nil {
		return 0, err
	}

	if open > 0 {
		return 0, errors.New("уже есть открытая апелляция на эту оценку")
	}

	request := fmt.Sprintf("предложенный балл: %d", proposedValue)
	res, err := tx.Exec(
		`INSERT INTO appeal (score_id, request, justification, decision, workflow_status, version, proposed_value, base_score_version)
		 VALUES (?, ?, ?, 'pending', 'new', 1, ?, (SELECT version FROM score WHERE id = ?))`,
		scoreID, request, reason, proposedValue, scoreID,
	)
	if err != nil {
		return 0, err
	}

	id, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}

	if _, err := tx.Exec(`UPDATE appeal SET case_id = ? WHERE id = ?`, fmt.Sprintf("CASE-%d", id), id); err != nil {
		return 0, err
	}

	if err := AddHistory(tx, "участник", "appeal", int(id), "нет", fmt.Sprintf("создана, версия 1: %s", request)); err != nil {
		return 0, err
	}

	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return id, nil
}

func ListAppealsByParticipant(db *sql.DB, participantCode string) ([]Appeal, error) {
	rows, err := db.Query(appealSelect+`
		JOIN participant p ON p.id = s.participant_id
		WHERE p.code = ? ORDER BY a.id DESC`, participantCode)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := []Appeal{}
	for rows.Next() {
		a, err := scanAppeal(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, a)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return result, nil
}

func ListAllAppeals(db *sql.DB) ([]Appeal, error) {
	rows, err := db.Query(appealSelect + ` WHERE a.active = 1 ORDER BY a.id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := []Appeal{}
	for rows.Next() {
		a, err := scanAppeal(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, a)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return result, nil
}

func ReviewAppeal(db *sql.DB, appealID int, action, reason string, expectedVersion int) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if err := checkExpectedVersion(tx, appealID, expectedVersion); err != nil {
		return err
	}

	switch action {
	case "return":
		if reason == "" {
			return errors.New("укажите причину возврата")
		}
		res, err := tx.Exec(
			`UPDATE appeal SET workflow_status = 'returned', return_reason = ?
			 WHERE id = ? AND active = 1 AND decision = 'pending' AND workflow_status IN ('new','passed_to_c')`,
			reason, appealID,
		)
		if err != nil {
			return err
		}
		n, _ := res.RowsAffected()
		if n == 0 {
			return errors.New("нельзя вернуть: заявка не в подходящем статусе")
		}
		if err := AddHistory(tx, "секретарь", "appeal", appealID, "new", "возвращена на правку: "+reason); err != nil {
			return err
		}

	case "pass":
		res, err := tx.Exec(
			`UPDATE appeal SET workflow_status = 'passed_to_c'
			 WHERE id = ? AND active = 1 AND decision = 'pending' AND workflow_status = 'new'`,
			appealID,
		)
		if err != nil {
			return err
		}
		n, _ := res.RowsAffected()
		if n == 0 {
			return errors.New("нельзя передать: заявка не в статусе новой")
		}
		if err := AddHistory(tx, "секретарь", "appeal", appealID, "new", "передана в C"); err != nil {
			return err
		}

	default:
		return errors.New("недопустимое действие")
	}

	return tx.Commit()
}

func ReviseAppeal(db *sql.DB, appealID int, proposedValue int, reason string, expectedVersion int) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var version int
	var status string
	var active bool
	var oldRequest, oldJustification, oldReturnReason string
	err = tx.QueryRow(
		`SELECT version, workflow_status, active, request, COALESCE(justification,''), COALESCE(return_reason,'')
		 FROM appeal WHERE id = ?`, appealID,
	).Scan(&version, &status, &active, &oldRequest, &oldJustification, &oldReturnReason)
	if errors.Is(err, sql.ErrNoRows) {
		return errors.New("апелляция не найдена")
	}
	if err != nil {
		return err
	}

	if !active || status != "returned" {
		return errors.New("исправить можно только возвращенную апелляцию")
	}

	if expectedVersion > 0 && version != expectedVersion {
		return &StaleVersionError{
			Message:        fmt.Sprintf("устаревшая версия: ожидалась %d, актуальная %d", expectedVersion, version),
			CurrentVersion: version,
		}
	}

	if _, err := tx.Exec(
		`INSERT INTO appeal_revision (appeal_id, version, request, justification, return_reason)
		 VALUES (?, ?, ?, ?, ?)`,
		appealID, version, oldRequest, oldJustification, oldReturnReason,
	); err != nil {
		return err
	}

	newVersion := version + 1
	request := fmt.Sprintf("предложенный балл: %d", proposedValue)
	_, err = tx.Exec(
		`UPDATE appeal SET request = ?, justification = ?, version = ?,
		     workflow_status = 'new'
		 WHERE id = ?`,
		request, reason, newVersion, appealID,
	)
	if err != nil {
		return err
	}

	if err := AddHistory(tx, "участник", "appeal", appealID,
		fmt.Sprintf("версия %d", version), fmt.Sprintf("исправлена, версия %d", newVersion)); err != nil {
		return err
	}

	return tx.Commit()
}

func SetAppealDecision(db *sql.DB, appealID int, decision string, expectedVersion int, opinions []JuryOpinion, chairCode string, chairComment string) error {
	var j1c, j1v, j2c, j2v string
	if len(opinions) < 2 {
		return errors.New("нужны заключения двух членов жюри")
	}
	for _, o := range opinions {
		if o.Code == "" {
			return errors.New("укажите код члена жюри")
		}
		if o.Verdict != "accepted" && o.Verdict != "rejected" {
			return errors.New("недопустимое заключение члена жюри")
		}
	}
	if opinions[0].Code == opinions[1].Code {
		return errors.New("нужны два разных кода членов жюри")
	}
	j1c, j1v = opinions[0].Code, opinions[0].Verdict
	j2c, j2v = opinions[1].Code, opinions[1].Verdict
	if j1v == j2v {
		decision = j1v
	} else {
		if chairCode == "" {
			return errors.New("заключения расходятся: требуется итог председателя")
		}
		if chairCode == j1c || chairCode == j2c {
			return errors.New("код председателя должен отличаться от кодов членов жюри")
		}
	}
	if decision != "accepted" && decision != "rejected" {
		return errors.New("недопустимое решение")
	}

	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if err := checkExpectedVersion(tx, appealID, expectedVersion); err != nil {
		return err
	}

	var scoreID int
	var baseVersion sql.NullInt64
	if err := tx.QueryRow(`SELECT score_id, base_score_version FROM appeal WHERE id = ?`, appealID).Scan(&scoreID, &baseVersion); err != nil {
		return err
	}
	var participantID, roundID int
	if err := tx.QueryRow(`SELECT participant_id, round_id FROM score WHERE id = ?`, scoreID).Scan(&participantID, &roundID); err != nil {
		return err
	}
	var curScoreVersion int
	if err := tx.QueryRow(
		`SELECT COALESCE(MAX(version), 0) FROM score WHERE participant_id = ? AND round_id = ?`,
		participantID, roundID,
	).Scan(&curScoreVersion); err != nil {
		return err
	}
	if baseVersion.Valid && int(baseVersion.Int64) != curScoreVersion {
		return &StaleVersionError{
			Message:        fmt.Sprintf("основание устарело: оценка изменена, актуальная редакция %d", curScoreVersion),
			CurrentVersion: curScoreVersion,
		}
	}

	res, err := tx.Exec(
		`UPDATE appeal SET decision = ?, decided_at = strftime('%Y-%m-%dT%H:%M:%S+00:00','now'), workflow_status = 'decided',
		     jury1_code = NULLIF(?,''), jury1_verdict = NULLIF(?,''),
		     jury2_code = NULLIF(?,''), jury2_verdict = NULLIF(?,''),
		     chair_code = NULLIF(?,''), chair_comment = NULLIF(?,'')
		 WHERE id = ? AND active = 1 AND decision = 'pending' AND workflow_status = 'passed_to_c'`,
		decision, j1c, j1v, j2c, j2v, chairCode, chairComment, appealID,
	)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return errors.New("апелляция не передана в C или уже рассмотрена")
	}
	if err := AddHistory(tx, "член жюри", "appeal", appealID, "passed_to_c", decision); err != nil {
		return err
	}
	return tx.Commit()
}

func ConfirmAppeal(db *sql.DB, appealID int, expectedVersion int) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if err := checkExpectedVersion(tx, appealID, expectedVersion); err != nil {
		return err
	}

	var decision, status string
	var scoreID, proposedValue int
	var baseVersion sql.NullInt64
	var active bool
	err = tx.QueryRow(
		`SELECT decision, workflow_status, score_id, COALESCE(proposed_value, -1), base_score_version, active
		 FROM appeal WHERE id = ?`, appealID,
	).Scan(&decision, &status, &scoreID, &proposedValue, &baseVersion, &active)
	if errors.Is(err, sql.ErrNoRows) {
		return errors.New("апелляция не найдена")
	}
	if err != nil {
		return err
	}
	if !active {
		return errors.New("апелляция отозвана")
	}
	if status != "decided" {
		return errors.New("подтвердить можно только решённую апелляцию")
	}

	if decision == "accepted" {
		if proposedValue < 0 {
			return errors.New("в апелляции не указан предложенный балл")
		}
		var participantID, roundID, currentVersion, maxPoints int
		err = tx.QueryRow(
			`SELECT s.participant_id, s.round_id,
			        (SELECT COALESCE(MAX(version), 0) FROM score
			         WHERE participant_id = s.participant_id AND round_id = s.round_id),
			        r.max_points
			 FROM score s JOIN round r ON r.id = s.round_id WHERE s.id = ?`, scoreID,
		).Scan(&participantID, &roundID, &currentVersion, &maxPoints)
		if err != nil {
			return err
		}
		if baseVersion.Valid && int(baseVersion.Int64) != currentVersion {
			var appealVersion int
			_ = tx.QueryRow(`SELECT version FROM appeal WHERE id = ?`, appealID).Scan(&appealVersion)
			return &StaleVersionError{
				Message:        fmt.Sprintf("основание устарело: оценка изменена после решения жюри, актуальная редакция оценки %d; обновите основание в C и решите заново", currentVersion),
				CurrentVersion: appealVersion,
			}
		}
		if proposedValue > maxPoints {
			return fmt.Errorf("предложенный балл %d больше максимума тура %d", proposedValue, maxPoints)
		}

		newVersion := currentVersion + 1
		res, err := tx.Exec(
			`INSERT INTO score (participant_id, round_id, value, version) VALUES (?, ?, ?, ?)`,
			participantID, roundID, proposedValue, newVersion,
		)
		if err != nil {
			return err
		}
		newScoreID, err := res.LastInsertId()
		if err != nil {
			return err
		}
		if err := AddHistory(tx, "секретарь", "score", int(newScoreID),
			fmt.Sprintf("редакция %d", currentVersion),
			fmt.Sprintf("применена апелляция %d: балл %d, редакция %d", appealID, proposedValue, newVersion)); err != nil {
			return err
		}

		protocolID, err := publishProtocolTx(tx)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(
			`UPDATE appeal SET applied_score_version = ?, protocol_id = ? WHERE id = ?`,
			newVersion, protocolID, appealID,
		); err != nil {
			return err
		}
	}

	if _, err := tx.Exec(
		`UPDATE appeal SET workflow_status = 'confirmed'
		 WHERE id = ? AND workflow_status = 'decided'`,
		appealID,
	); err != nil {
		return err
	}
	if err := AddHistory(tx, "секретарь", "appeal", appealID, "decided", "итог подтверждён"); err != nil {
		return err
	}
	return tx.Commit()
}

func DeleteAppeal(db *sql.DB, appealID int) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	res, err := tx.Exec(
		`UPDATE appeal SET active = 0, workflow_status = 'withdrawn'
		 WHERE id = ? AND active = 1 AND decision = 'pending' AND workflow_status IN ('new','returned')`,
		appealID,
	)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return errors.New("нельзя отозвать: апелляция не найдена или уже рассмотрена")
	}
	if err := AddHistory(tx, "участник", "appeal", appealID, "ожидает решения", "отозвана участником"); err != nil {
		return err
	}
	return tx.Commit()
}

func RefreshAppealBase(db *sql.DB, appealID int, expectedVersion int) (int, int, error) {
	tx, err := db.Begin()
	if err != nil {
		return 0, 0, err
	}
	defer tx.Rollback()

	if err := checkExpectedVersion(tx, appealID, expectedVersion); err != nil {
		return 0, 0, err
	}

	var version int
	var scoreID int
	var status string
	var active bool
	if err := tx.QueryRow(`SELECT version, score_id, workflow_status, active FROM appeal WHERE id = ?`, appealID).Scan(&version, &scoreID, &status, &active); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return 0, 0, errors.New("апелляция не найдена")
		}
		return 0, 0, err
	}
	if !active {
		return 0, 0, errors.New("апелляция отозвана")
	}
	if status != "passed_to_c" && status != "decided" {
		return 0, 0, errors.New("обновить основание можно только у апелляции, переданной в C")
	}

	var participantID, roundID int
	if err := tx.QueryRow(`SELECT participant_id, round_id FROM score WHERE id = ?`, scoreID).Scan(&participantID, &roundID); err != nil {
		return 0, 0, err
	}

	var curScoreVersion int
	if err := tx.QueryRow(
		`SELECT COALESCE(MAX(version), 0) FROM score WHERE participant_id = ? AND round_id = ?`,
		participantID, roundID,
	).Scan(&curScoreVersion); err != nil {
		return 0, 0, err
	}

	newVersion := version + 1
	if status == "decided" {
		if _, err := tx.Exec(
			`UPDATE appeal SET version = ?, base_score_version = ?, workflow_status = 'passed_to_c',
			     decision = 'pending', decided_at = NULL WHERE id = ?`,
			newVersion, curScoreVersion, appealID,
		); err != nil {
			return 0, 0, err
		}
		if err := AddHistory(tx, "член жюри", "appeal", appealID,
			fmt.Sprintf("версия %d, основание — редакция оценки %d, решение устарело", version, curScoreVersion),
			fmt.Sprintf("версия %d, основание обновлено на редакцию оценки %d, решение аннулировано", newVersion, curScoreVersion)); err != nil {
			return 0, 0, err
		}
	} else {
		if _, err := tx.Exec(
			`UPDATE appeal SET version = ?, base_score_version = ? WHERE id = ?`,
			newVersion, curScoreVersion, appealID,
		); err != nil {
			return 0, 0, err
		}
		if err := AddHistory(tx, "член жюри", "appeal", appealID,
			fmt.Sprintf("версия %d, основание — редакция оценки %d", version, curScoreVersion),
			fmt.Sprintf("версия %d, основание обновлено на редакцию оценки %d", newVersion, curScoreVersion)); err != nil {
			return 0, 0, err
		}
	}

	if err := tx.Commit(); err != nil {
		return 0, 0, err
	}
	return newVersion, curScoreVersion, nil
}

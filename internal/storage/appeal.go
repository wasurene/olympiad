package storage

import (
	"database/sql"
	"errors"
	"fmt"
)

type Appeal struct {
	ID            int    `json:"id"`
	ScoreID       int    `json:"score_id"`
	RoundCode     string `json:"round_code"`
	Request       string `json:"request"`
	Justification string `json:"justification"`
	Decision      string `json:"decision"`
	CreatedAt     string `json:"created_at"`
	DecidedAt     string `json:"decided_at"`
}

func CreateAppeal(db *sql.DB, participantID, roundID int, proposedValue int, reason string) (int64, error) {
	var scoreID int

	err := db.QueryRow(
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

	var pending int

	err = db.QueryRow(
		`SELECT COUNT(*) FROM appeal WHERE score_id = ? AND decision = 'pending'`,
		scoreID,
	).Scan(&pending)
	if err != nil {
		return 0, err
	}
	if pending > 0 {
		return 0, errors.New("уже есть открытая апелляция на эту оценку")
	}

	request := fmt.Sprintf("предложенный балл: %d", proposedValue)
	res, err := db.Exec(
		`INSERT INTO appeal (score_id, request, justification, decision)
		 VALUES (?, ?, ?, 'pending')`,
		scoreID, request, reason,
	)
	if err != nil {
		return 0, err
	}

	return res.LastInsertId()
}

func ListAppealsByParticipant(db *sql.DB, participantCode string) ([]Appeal, error) {
	rows, err := db.Query(
		`SELECT a.id, a.score_id, r.code, a.request, a.justification,
		       a.decision, a.created_at, COALESCE(a.decided_at, '')
		FROM appeal a
		JOIN score s ON s.id = a.score_id
		JOIN round r ON r.id = s.round_id
		JOIN participant p ON p.id = s.participant_id
		WHERE p.code = ?
		ORDER BY a.id DESC`, participantCode,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []Appeal
	for rows.Next() {
		var a Appeal
		if err := rows.Scan(&a.ID, &a.ScoreID, &a.RoundCode, &a.Request, &a.Justification, &a.Decision, &a.CreatedAt, &a.DecidedAt); err != nil {
			return nil, err
		}
		result = append(result, a)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return result, nil
}

func DeleteAppeal(db *sql.DB, appealID int) error {
	res, err := db.Exec(`DELETE FROM appeal WHERE id = ? AND decision = 'pending'`, appealID)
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

	return nil
}

func ListAllAppeals(db *sql.DB) ([]Appeal, error) {
	rows, err := db.Query(
		`SELECT a.id, a.score_id, r.code, a.request, a.justification,
		       a.decision, a.created_at, COALESCE(a.decided_at, '')
		FROM appeal a
		JOIN score s ON s.id = a.score_id
		JOIN round r ON r.id = s.round_id
		ORDER BY a.id DESC`,
	)

	if err != nil {
		return nil, err
	}

	defer rows.Close()

	var result []Appeal
	for rows.Next() {
		var a Appeal
		if err := rows.Scan(&a.ID, &a.ScoreID, &a.RoundCode, &a.Request, &a.Justification, &a.Decision, &a.CreatedAt, &a.DecidedAt); err != nil {
			return nil, err
		}

		result = append(result, a)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return result, nil
}

func SetAppealDecision(db *sql.DB, appealID int, decision string) error {
	if decision != "accepted" && decision != "rejected" {
		return errors.New("недопустимое решение")
	}

	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	res, err := tx.Exec(
		`UPDATE appeal SET decision = ?, decided_at = datetime('now')
		 WHERE id = ? AND decision = 'pending'`,
		decision, appealID,
	)
	if err != nil {
		return err
	}

	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return errors.New("апелляция не найдена или уже рассмотрена")
	}

	if err := AddHistory(tx, "член жюри", "appeal", appealID, "pending", decision); err != nil {
		return err
	}

	return tx.Commit()
}

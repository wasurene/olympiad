package storage

import (
	"database/sql"
	"errors"
	"fmt"
)

func SetScore(db *sql.DB, participantID, roundID int, value *int) (int64, error) {
	tx, err := db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	var currentVersion int
	err = tx.QueryRow(
		`SELECT COALESCE(MAX(version), 0) FROM score WHERE participant_id = ? AND round_id = ?`,
		participantID, roundID,
	).Scan(&currentVersion)
	if err != nil {
		return 0, err
	}

	res, err := tx.Exec(
		`INSERT INTO score (participant_id, round_id, value, version) VALUES (?, ?, ?, ?)`,
		participantID, roundID, value, currentVersion+1,
	)
	if err != nil {
		return 0, err
	}

	id, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}

	old := "нет"
	if currentVersion > 0 {
		old = fmt.Sprintf("версия %d", currentVersion)
	}

	valStr := "не внесено"
	if value != nil {
		valStr = fmt.Sprintf("%d", *value)
	}

	if err := AddHistory(tx, "секретарь", "score", int(id), old, fmt.Sprintf("версия %d, балл %s", currentVersion+1, valStr)); err != nil {
		return 0, err
	}

	if err := tx.Commit(); err != nil {
		return 0, err
	}

	return id, nil
}

func GetCurrentScoreID(q queryer, participantID, roundID int) (int, error) {
	var id int
	err := q.QueryRow(
		`SELECT id FROM score
		 WHERE participant_id = ? AND round_id = ?
		 ORDER BY version DESC LIMIT 1`,
		participantID, roundID,
	).Scan(&id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return 0, nil
		}
		return 0, err
	}
	return id, nil
}

func GetCurrentScore(db queryer, participantID, roundID int) (*int, int, error) {
	var value sql.NullInt64
	var version int
	err := db.QueryRow(
		`SELECT value, version FROM score
		 WHERE participant_id = ? AND round_id = ?
		 ORDER BY version DESC LIMIT 1`,
		participantID, roundID,
	).Scan(&value, &version)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, 0, nil
		}
		return nil, 0, err
	}
	if !value.Valid {
		return nil, version, nil
	}
	v := int(value.Int64)

	return &v, version, nil
}

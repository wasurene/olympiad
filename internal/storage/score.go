package storage

import (
	"database/sql"
	"errors"
)

func SetScore(db *sql.DB, participantID, roundID int, value *int) (int64, error) {
	var currentVersion int
	err := db.QueryRow(
		`SELECT COALESCE(MAX(version), 0) FROM score WHERE participant_id = ? AND round_id = ?`,
		participantID, roundID,
	).Scan(&currentVersion)
	if err != nil {
		return 0, err
	}

	res, err := db.Exec(
		`INSERT INTO score (participant_id, round_id, value, version) VALUES (?, ?, ?, ?)`,
		participantID, roundID, value, currentVersion+1,
	)

	if err != nil {
		return 0, err
	}

	return res.LastInsertId()
}

func GetCurrentScore(db *sql.DB, participantID, roundID int) (*int, int, error) {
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

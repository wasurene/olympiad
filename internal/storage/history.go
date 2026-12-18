package storage

import "database/sql"

type HistoryRow struct {
	ID         int    `json:"id"`
	Moment     string `json:"moment"`
	Profile    string `json:"profile"`
	ObjectType string `json:"object_type"`
	ObjectID   int    `json:"object_id"`
	OldState   string `json:"old_state"`
	NewState   string `json:"new_state"`
}

func AddHistory(tx *sql.Tx, profile, objectType string, objectID int, oldState, newState string) error {
	_, err := tx.Exec(
		`INSERT INTO operation_history (profile, object_type, object_id, old_state, new_state)
		 VALUES (?, ?, ?, ?, ?)`,
		profile, objectType, objectID, oldState, newState,
	)
	return err
}

func ListHistory(db *sql.DB, limit int) ([]HistoryRow, error) {
	rows, err := db.Query(
		`SELECT id, moment, profile, object_type, object_id,
		        COALESCE(old_state,''), COALESCE(new_state,'')
		 FROM operation_history
		 ORDER BY id DESC LIMIT ?`,
		limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := []HistoryRow{}
	for rows.Next() {
		var h HistoryRow
		if err := rows.Scan(&h.ID, &h.Moment, &h.Profile, &h.ObjectType, &h.ObjectID, &h.OldState, &h.NewState); err != nil {
			return nil, err
		}
		result = append(result, h)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return result, nil
}

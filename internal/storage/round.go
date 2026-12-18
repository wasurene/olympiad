package storage

import "database/sql"

type Round struct {
	ID        int    `json:"id"`
	Code      string `json:"code"`
	OrderNum  int    `json:"order_num"`
	MaxPoints int    `json:"max_points"`
	Active    bool   `json:"active"`
}

func CreateRound(db *sql.DB, code string, orderNum, maxPoints int) (int64, error) {
	res, err := db.Exec(
		`INSERT INTO round (code, order_num, max_points) VALUES (?, ?, ?)`,
		code, orderNum, maxPoints,
	)
	if err != nil {
		return 0, err
	}

	return res.LastInsertId()
}

func GetRoundByCode(db *sql.DB, code string) (Round, error) {
	var r Round
	err := db.QueryRow(
		`SELECT id, code, order_num, max_points, active FROM round WHERE code = ?`,
		code,
	).Scan(&r.ID, &r.Code, &r.OrderNum, &r.MaxPoints, &r.Active)

	if err != nil {
		return Round{}, err
	}

	return r, nil
}

func ListRounds(db *sql.DB) ([]Round, error) {
	rows, err := db.Query(
		`SELECT id, code, order_num, max_points, active FROM round WHERE active = 1 ORDER BY order_num`,
	)

	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := []Round{}
	for rows.Next() {
		var r Round
		if err := rows.Scan(&r.ID, &r.Code, &r.OrderNum, &r.MaxPoints, &r.Active); err != nil {
			return nil, err
		}
		result = append(result, r)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return result, nil
}

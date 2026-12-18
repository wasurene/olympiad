package storage

import "database/sql"

type Participant struct {
	ID       int    `json:"id"`
	Code     string `json:"code"`
	OrderNum int    `json:"order_num"`
	Active   bool   `json:"active"`
}

func CreateParticipant(db *sql.DB, code string, orderNum int) (int64, error) {
	res, err := db.Exec(
		`INSERT INTO participant (code, order_num) VALUES (?, ?)`,
		code, orderNum,
	)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func GetParticipantByCode(db *sql.DB, code string) (Participant, error) {
	var p Participant
	err := db.QueryRow(`SELECT id, code, order_num, active FROM participant WHERE code = ?`, code).
		Scan(&p.ID, &p.Code, &p.OrderNum, &p.Active)

	if err != nil {
		return Participant{}, err
	}

	return p, nil
}

func ListParticipant(db queryer) ([]Participant, error) {
	rows, err := db.Query(
		`SELECT id, code, order_num, active FROM participant WHERE active = 1 ORDER BY order_num`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := []Participant{}
	for rows.Next() {
		var p Participant
		if err := rows.Scan(&p.ID, &p.Code, &p.OrderNum, &p.Active); err != nil {
			return nil, err
		}
		result = append(result, p)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return result, nil
}

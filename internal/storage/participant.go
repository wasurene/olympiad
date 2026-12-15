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

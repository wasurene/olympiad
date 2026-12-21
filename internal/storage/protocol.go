package storage

import (
	"database/sql"
	"fmt"
	"olympiad/internal/ranking"
	"time"
)

const CurrentRuleVersion = 2

type ProtocolRow struct {
	ParticipantCode string `json:"participant_code"`
	Total           int    `json:"total"`
	Place           int    `json:"place"`
}

type IncompleteRow struct {
	ParticipantCode string   `json:"participant_code"`
	MissingRounds   []string `json:"missing_rounds"`
}

type ProtocolPreview struct {
	RuleVersion int             `json:"rule_version"`
	Complete    []ProtocolRow   `json:"complete"`
	Incomplete  []IncompleteRow `json:"incomplete"`
}

type ResultRow struct {
	ParticipantCode string `json:"participant_code"`
	Total           int    `json:"total"`
	Place           int    `json:"place"`
}

type ProtocolView struct {
	ID          int         `json:"id"`
	Code        string      `json:"code"`
	PublishedAt string      `json:"published_at"`
	State       string      `json:"state"`
	Results     []ResultRow `json:"results"`
	RuleVersion int         `json:"rule_version"`
}

type MissingCell struct {
	ParticipantCode string `json:"participant_code"`
	RoundCode       string `json:"round_code"`
}

func PreviewProtocol(db queryer) (ProtocolPreview, error) {
	participant, err := ListParticipant(db)
	if err != nil {
		return ProtocolPreview{}, err
	}

	rounds, err := ListRounds(db)
	if err != nil {
		return ProtocolPreview{}, err
	}

	preview := ProtocolPreview{
		RuleVersion: CurrentRuleVersion,
		Complete:    []ProtocolRow{},
		Incomplete:  []IncompleteRow{},
	}

	var totals []int
	var completeParticipants []Participant

	for _, p := range participant {
		var sum int
		var missing []string

		for _, r := range rounds {
			value, _, err := GetCurrentScore(db, p.ID, r.ID)
			if err != nil {
				return ProtocolPreview{}, err
			}
			if value == nil {
				missing = append(missing, r.Code)
			} else {
				sum += *value
			}
		}

		if len(missing) > 0 {
			preview.Incomplete = append(preview.Incomplete, IncompleteRow{
				ParticipantCode: p.Code,
				MissingRounds:   missing,
			})
		} else {
			totals = append(totals, sum)
			completeParticipants = append(completeParticipants, p)
		}
	}

	if len(totals) > 0 {
		places, err := ranking.PlacesV2(totals)
		if err != nil {
			return ProtocolPreview{}, err
		}
		for i, p := range completeParticipants {
			preview.Complete = append(preview.Complete, ProtocolRow{
				ParticipantCode: p.Code,
				Total:           totals[i],
				Place:           places[i],
			})
		}
	}

	return preview, nil
}

func PublishProtocol(db *sql.DB) (int64, error) {
	tx, err := db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	id, err := publishProtocolTx(tx)
	if err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return id, nil
}

func publishProtocolTx(tx *sql.Tx) (int64, error) {
	preview, err := PreviewProtocol(tx)
	if err != nil {
		return 0, err
	}

	if len(preview.Incomplete) > 0 {
		return 0, fmt.Errorf("нельзя опубликовать: есть участники с пропусками(%d)", len(preview.Incomplete))
	}
	if len(preview.Complete) == 0 {
		return 0, fmt.Errorf("нельзя опубликовать: нет участников с полными оценками")
	}

	code := fmt.Sprintf("P%d", time.Now().UnixNano())
	res, err := tx.Exec(
		`INSERT INTO protocol (code, published_at, state, rule_version) VALUES (?, strftime('%Y-%m-%dT%H:%M:%S+00:00','now'), 'published', ?)`,
		code, CurrentRuleVersion,
	)
	if err != nil {
		return 0, err
	}

	protocolID, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}

	for _, row := range preview.Complete {
		var participantID int
		if err := tx.QueryRow(
			`SELECT id FROM participant WHERE code = ?`,
			row.ParticipantCode,
		).Scan(&participantID); err != nil {
			return 0, err
		}

		if _, err := tx.Exec(
			`INSERT INTO result (protocol_id, participant_id, total, place) VALUES (?, ?, ?, ?)`,
			protocolID, participantID, row.Total, row.Place,
		); err != nil {
			return 0, err
		}
	}

	if err := AddHistory(tx, "секретарь", "protocol", int(protocolID), "черновик", fmt.Sprintf("опубликован, результатов: %d", len(preview.Complete))); err != nil {
		return 0, err
	}

	return protocolID, nil
}

func GetProtocol(db *sql.DB, protocolID int) (ProtocolView, error) {
	p := ProtocolView{Results: []ResultRow{}}
	var publishedAt sql.NullString

	err := db.QueryRow(
		`SELECT id, code, published_at, state, rule_version FROM protocol WHERE id = ?`,
		protocolID,
	).Scan(&p.ID, &p.Code, &publishedAt, &p.State, &p.RuleVersion)
	if err != nil {
		return ProtocolView{}, err
	}
	if publishedAt.Valid {
		p.PublishedAt = publishedAt.String
	}

	rows, err := db.Query(
		`SELECT pa.code, r.total, r.place
		FROM result r
		JOIN participant pa ON pa.id = r.participant_id
		WHERE r.protocol_id = ?
		ORDER BY pa.order_num`, protocolID,
	)
	if err != nil {
		return ProtocolView{}, err
	}
	defer rows.Close()

	for rows.Next() {
		var rr ResultRow
		if err := rows.Scan(&rr.ParticipantCode, &rr.Total, &rr.Place); err != nil {
			return ProtocolView{}, err
		}
		p.Results = append(p.Results, rr)
	}
	if err := rows.Err(); err != nil {
		return ProtocolView{}, err
	}
	return p, nil
}

func GetLatestProtocol(db *sql.DB) (ProtocolView, error) {
	var id int
	err := db.QueryRow(
		`SELECT id FROM protocol WHERE state = 'published' ORDER BY id DESC LIMIT 1`,
	).Scan(&id)
	if err != nil {
		return ProtocolView{}, err
	}

	return GetProtocol(db, id)
}

func GetPreviousProtocol(db *sql.DB) (ProtocolView, error) {
	var id int
	err := db.QueryRow(
		`SELECT id FROM protocol WHERE state = 'published' ORDER BY id DESC LIMIT 1 OFFSET 1`,
	).Scan(&id)
	if err != nil {
		return ProtocolView{}, err
	}

	return GetProtocol(db, id)
}

func MissingMatrix(db *sql.DB) ([]MissingCell, error) {
	participants, err := ListParticipant(db)
	if err != nil {
		return nil, err
	}

	rounds, err := ListRounds(db)
	if err != nil {
		return nil, err
	}

	var cells []MissingCell
	for _, p := range participants {
		for _, r := range rounds {
			val, _, err := GetCurrentScore(db, p.ID, r.ID)
			if err != nil {
				return nil, err
			}
			if val == nil {
				cells = append(cells, MissingCell{
					ParticipantCode: p.Code,
					RoundCode:       r.Code,
				})
			}
		}
	}

	if cells == nil {
		cells = []MissingCell{}
	}

	return cells, nil
}

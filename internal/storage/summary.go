package storage

import (
	"bytes"
	"database/sql"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

type SummaryCriteria struct {
	ChangedOnly  bool   `json:"changed_only"`
	WithDecision bool   `json:"with_decision"`
	MinPlace     int    `json:"min_place"`
	MaxPlace     int    `json:"max_place"`
	Search       string `json:"search"`
}

type SummaryRound struct {
	RoundCode string `json:"round_code"`
	OldPoints *int   `json:"old_points"`
	NewPoints *int   `json:"new_points"`
}

type SummaryRow struct {
	ParticipantCode string         `json:"participant_code"`
	OldTotal        *int           `json:"old_total"`
	NewTotal        *int           `json:"new_total"`
	OldPlace        *int           `json:"old_place"`
	NewPlace        *int           `json:"new_place"`
	PlaceDelta      *int           `json:"place_delta"`
	Decision        string         `json:"decision"`
	Rounds          []SummaryRound `json:"rounds"`
}

type SummaryView struct {
	ProtocolFromID   int             `json:"protocol_from_id"`
	ProtocolFromCode string          `json:"protocol_from_code"`
	ProtocolToID     int             `json:"protocol_to_id"`
	ProtocolToCode   string          `json:"protocol_to_code"`
	VersionKey       string          `json:"version_key"`
	Criteria         SummaryCriteria `json:"criteria"`
	Rows             []SummaryRow    `json:"rows"`
}

type SavedFilter struct {
	Code           string          `json:"code"`
	Criteria       SummaryCriteria `json:"criteria"`
	ProtocolFromID int             `json:"protocol_from_id"`
	ProtocolToID   int             `json:"protocol_to_id"`
	VersionKey     string          `json:"version_key"`
	CreatedAt      string          `json:"created_at"`
	Rows           []SummaryRow    `json:"rows"`
}

func publishedProtocolIDs(db *sql.DB) ([]int, error) {
	rows, err := db.Query(`SELECT id FROM protocol WHERE state = 'published' ORDER BY id DESC LIMIT 2`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []int
	for rows.Next() {
		var id int
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func protocolCode(db *sql.DB, id int) (string, error) {
	var code string
	err := db.QueryRow(`SELECT code FROM protocol WHERE id = ?`, id).Scan(&code)
	return code, err
}

func protocolResults(db *sql.DB, protocolID int) (map[string][2]int, error) {
	rows, err := db.Query(
		`SELECT p.code, r.total, r.place
		 FROM result r JOIN participant p ON p.id = r.participant_id
		 WHERE r.protocol_id = ?`, protocolID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := map[string][2]int{}
	for rows.Next() {
		var code string
		var total, place int
		if err := rows.Scan(&code, &total, &place); err != nil {
			return nil, err
		}
		result[code] = [2]int{total, place}
	}
	return result, rows.Err()
}

func summaryScores(db *sql.DB, participantID, roundID int) (*int, *int, error) {
	rows, err := db.Query(
		`SELECT value FROM score WHERE participant_id = ? AND round_id = ?
		 ORDER BY version DESC LIMIT 2`, participantID, roundID,
	)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	var vals []*int
	for rows.Next() {
		var v sql.NullInt64
		if err := rows.Scan(&v); err != nil {
			return nil, nil, err
		}
		if v.Valid {
			n := int(v.Int64)
			vals = append(vals, &n)
		} else {
			vals = append(vals, nil)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	var newV, oldV *int
	if len(vals) > 0 {
		newV = vals[0]
	}
	if len(vals) > 1 {
		oldV = vals[1]
	} else {
		oldV = newV
	}
	return oldV, newV, nil
}

func summaryDecision(db *sql.DB, participantID int) (string, error) {
	var code string
	err := db.QueryRow(
		`SELECT COALESCE(a.case_id,'')
		 FROM appeal a JOIN score s ON s.id = a.score_id
		 WHERE s.participant_id = ? AND a.decision = 'accepted' AND a.workflow_status = 'confirmed'
		 ORDER BY a.id DESC LIMIT 1`, participantID,
	).Scan(&code)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return code, err
}

func diffInt(a, b *int) bool {
	if a == nil && b == nil {
		return false
	}
	if a == nil || b == nil {
		return true
	}
	return *a != *b
}

func matchSummary(row SummaryRow, c SummaryCriteria) bool {
	if c.Search != "" && !strings.Contains(strings.ToLower(row.ParticipantCode), strings.ToLower(c.Search)) {
		return false
	}
	if c.MinPlace > 0 && (row.NewPlace == nil || *row.NewPlace < c.MinPlace) {
		return false
	}
	if c.MaxPlace > 0 && (row.NewPlace == nil || *row.NewPlace > c.MaxPlace) {
		return false
	}
	if c.WithDecision && row.Decision == "" {
		return false
	}
	if c.ChangedOnly {
		changed := diffInt(row.OldTotal, row.NewTotal) || diffInt(row.OldPlace, row.NewPlace)
		for _, rd := range row.Rounds {
			if diffInt(rd.OldPoints, rd.NewPoints) {
				changed = true
			}
		}
		if !changed {
			return false
		}
	}
	return true
}

func BuildSummary(db *sql.DB, fromID, toID int, c SummaryCriteria) (SummaryView, error) {
	view := SummaryView{Criteria: c, Rows: []SummaryRow{}}

	ids, err := publishedProtocolIDs(db)
	if err != nil {
		return view, err
	}
	if len(ids) == 0 {
		return view, errors.New("нет опубликованных протоколов")
	}
	if toID == 0 {
		toID = ids[0]
	}
	if fromID == 0 {
		if len(ids) > 1 {
			fromID = ids[1]
		} else {
			fromID = ids[0]
		}
	}

	fromCode, err := protocolCode(db, fromID)
	if err != nil {
		return view, errors.New("протокол-основание не найден")
	}
	toCode, err := protocolCode(db, toID)
	if err != nil {
		return view, errors.New("протокол-снимок не найден")
	}

	view.ProtocolFromID = fromID
	view.ProtocolToID = toID
	view.ProtocolFromCode = fromCode
	view.ProtocolToCode = toCode
	view.VersionKey = fmt.Sprintf("%d->%d", fromID, toID)

	oldRes, err := protocolResults(db, fromID)
	if err != nil {
		return view, err
	}
	newRes, err := protocolResults(db, toID)
	if err != nil {
		return view, err
	}

	rounds, err := ListRounds(db)
	if err != nil {
		return view, err
	}

	participants, err := ListParticipant(db)
	if err != nil {
		return view, err
	}

	for _, p := range participants {
		row := SummaryRow{ParticipantCode: p.Code, Rounds: []SummaryRound{}}

		if r, ok := oldRes[p.Code]; ok {
			t, pl := r[0], r[1]
			row.OldTotal, row.OldPlace = &t, &pl
		}
		if r, ok := newRes[p.Code]; ok {
			t, pl := r[0], r[1]
			row.NewTotal, row.NewPlace = &t, &pl
		}
		if row.OldPlace != nil && row.NewPlace != nil {
			d := *row.NewPlace - *row.OldPlace
			row.PlaceDelta = &d
		}

		for _, rd := range rounds {
			oldPts, newPts, err := summaryScores(db, p.ID, rd.ID)
			if err != nil {
				return view, err
			}
			row.Rounds = append(row.Rounds, SummaryRound{
				RoundCode: rd.Code,
				OldPoints: oldPts,
				NewPoints: newPts,
			})
		}

		dec, err := summaryDecision(db, p.ID)
		if err != nil {
			return view, err
		}
		row.Decision = dec

		if matchSummary(row, c) {
			view.Rows = append(view.Rows, row)
		}
	}
	return view, nil
}

func SaveSummaryFilter(db *sql.DB, code string, view SummaryView) (SavedFilter, error) {
	code = strings.TrimSpace(code)
	if code == "" {
		return SavedFilter{}, errors.New("укажите код отбора")
	}
	critJSON, err := json.Marshal(view.Criteria)
	if err != nil {
		return SavedFilter{}, err
	}
	rowsJSON, err := json.Marshal(view.Rows)
	if err != nil {
		return SavedFilter{}, err
	}

	if _, err := db.Exec(
		`INSERT INTO saved_filter (code, criteria, protocol_from, protocol_to, version_key, snapshot, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, strftime('%Y-%m-%dT%H:%M:%S+00:00','now'))
		 ON CONFLICT(code) DO UPDATE SET
		     criteria = excluded.criteria,
		     protocol_from = excluded.protocol_from,
		     protocol_to = excluded.protocol_to,
		     version_key = excluded.version_key,
		     snapshot = excluded.snapshot,
		     created_at = strftime('%Y-%m-%dT%H:%M:%S+00:00','now')`,
		code, string(critJSON), view.ProtocolFromID, view.ProtocolToID, view.VersionKey, string(rowsJSON),
	); err != nil {
		return SavedFilter{}, err
	}
	return GetSummaryFilter(db, code)
}

func GetSummaryFilter(db *sql.DB, code string) (SavedFilter, error) {
	var f SavedFilter
	var critJSON, rowsJSON string
	err := db.QueryRow(
		`SELECT code, criteria, protocol_from, protocol_to, version_key, snapshot, created_at
		 FROM saved_filter WHERE code = ?`, code,
	).Scan(&f.Code, &critJSON, &f.ProtocolFromID, &f.ProtocolToID, &f.VersionKey, &rowsJSON, &f.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return SavedFilter{}, errors.New("отбор не найден")
	}
	if err != nil {
		return SavedFilter{}, err
	}
	if err := json.Unmarshal([]byte(critJSON), &f.Criteria); err != nil {
		return SavedFilter{}, err
	}
	f.Rows = []SummaryRow{}
	if err := json.Unmarshal([]byte(rowsJSON), &f.Rows); err != nil {
		return SavedFilter{}, err
	}
	return f, nil
}

func numPtr(v *int) string {
	if v == nil {
		return ""
	}
	return strconv.Itoa(*v)
}

func ExportSummaryCSV(rows []SummaryRow) ([]byte, error) {
	var buf bytes.Buffer
	buf.WriteString("\xEF\xBB\xBF")
	w := csv.NewWriter(&buf)
	w.Comma = ';'

	header := []string{
		"Код участника", "Тур", "Старый балл, баллы", "Новый балл, баллы",
		"Старая сумма, баллы", "Новая сумма, баллы", "Старое место", "Новое место",
		"Изменение места", "Решение",
	}
	if err := w.Write(header); err != nil {
		return nil, err
	}

	for _, r := range rows {
		if len(r.Rounds) == 0 {
			if err := w.Write([]string{
				r.ParticipantCode, "", "", "", numPtr(r.OldTotal), numPtr(r.NewTotal),
				numPtr(r.OldPlace), numPtr(r.NewPlace), numPtr(r.PlaceDelta), r.Decision,
			}); err != nil {
				return nil, err
			}
			continue
		}
		for _, rd := range r.Rounds {
			if err := w.Write([]string{
				r.ParticipantCode, rd.RoundCode, numPtr(rd.OldPoints), numPtr(rd.NewPoints),
				numPtr(r.OldTotal), numPtr(r.NewTotal), numPtr(r.OldPlace), numPtr(r.NewPlace),
				numPtr(r.PlaceDelta), r.Decision,
			}); err != nil {
				return nil, err
			}
		}
	}

	w.Flush()
	if err := w.Error(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

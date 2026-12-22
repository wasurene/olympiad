package storage

import (
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strings"
)

type FinalistRow struct {
	ParticipantCode string `json:"participant_code"`
	Total           int    `json:"total"`
	Place           int    `json:"place"`
	Border          bool   `json:"border"`
}

type FinalistList struct {
	ProtocolID   int           `json:"protocol_id"`
	ProtocolCode string        `json:"protocol_code"`
	Quota        int           `json:"quota"`
	PassingScore *int          `json:"passing_score"`
	Finalists    []FinalistRow `json:"finalists"`
	Cut          []FinalistRow `json:"cut"`
}

type FinalistChanges struct {
	SetID   int      `json:"set_id"`
	Added   []string `json:"added"`
	Removed []string `json:"removed"`
}

func GetQuota(db *sql.DB) (int, error) {
	var quota int
	err := db.QueryRow(`SELECT value FROM quota WHERE id = 1`).Scan(&quota)
	return quota, err
}

func SetQuota(db *sql.DB, quota int) error {
	if quota <= 0 {
		return errors.New("квота должна быть больше нуля")
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var old int
	_ = tx.QueryRow(`SELECT value FROM quota WHERE id = 1`).Scan(&old)

	if _, err := tx.Exec(
		`INSERT INTO quota (id, value, updated_at) VALUES (1, ?, strftime('%Y-%m-%dT%H:%M:%S+00:00','now'))
		 ON CONFLICT(id) DO UPDATE SET value = excluded.value, updated_at = strftime('%Y-%m-%dT%H:%M:%S+00:00','now')`,
		quota,
	); err != nil {
		return err
	}
	if err := AddHistory(tx, "председатель жюри", "quota", 1,
		fmt.Sprintf("квота %d", old), fmt.Sprintf("квота %d", quota)); err != nil {
		return err
	}
	return tx.Commit()
}

func CalcFinalists(q queryer, protocolID int, quota int) (FinalistList, error) {
	if quota <= 0 {
		return FinalistList{}, errors.New("квота должна быть больше нуля")
	}

	list := FinalistList{
		ProtocolID: protocolID,
		Quota:      quota,
		Finalists:  []FinalistRow{},
		Cut:        []FinalistRow{},
	}

	err := q.QueryRow(
		`SELECT code FROM protocol WHERE id = ? AND state = 'published'`, protocolID,
	).Scan(&list.ProtocolCode)
	if errors.Is(err, sql.ErrNoRows) {
		return FinalistList{}, errors.New("опубликованный протокол не найден")
	}
	if err != nil {
		return FinalistList{}, err
	}

	rows, err := q.Query(
		`SELECT p.code, r.total, r.place
		 FROM result r
		 JOIN participant p ON p.id = r.participant_id
		 WHERE r.protocol_id = ?
		 ORDER BY r.total DESC, p.order_num`, protocolID,
	)
	if err != nil {
		return FinalistList{}, err
	}
	defer rows.Close()

	var all []FinalistRow
	for rows.Next() {
		var f FinalistRow
		if err := rows.Scan(&f.ParticipantCode, &f.Total, &f.Place); err != nil {
			return FinalistList{}, err
		}
		all = append(all, f)
	}
	if err := rows.Err(); err != nil {
		return FinalistList{}, err
	}
	if len(all) == 0 {
		return FinalistList{}, errors.New("в протоколе нет результатов")
	}

	passing := all[len(all)-1].Total
	if quota < len(all) {
		passing = all[quota-1].Total
	}
	list.PassingScore = &passing

	for _, f := range all {
		if f.Total >= passing {
			f.Border = f.Total == passing
			list.Finalists = append(list.Finalists, f)
		} else {
			list.Cut = append(list.Cut, f)
		}
	}
	return list, nil
}

func ApplyFinalists(db *sql.DB, protocolID int, quota int) (FinalistList, FinalistChanges, error) {
	tx, err := db.Begin()
	if err != nil {
		return FinalistList{}, FinalistChanges{}, err
	}
	defer tx.Rollback()

	list, err := CalcFinalists(tx, protocolID, quota)
	if err != nil {
		return FinalistList{}, FinalistChanges{}, err
	}

	var existingSet int
	err = tx.QueryRow(
		`SELECT id FROM finalist_set WHERE protocol_id = ? AND quota = ? ORDER BY id DESC LIMIT 1`,
		protocolID, quota,
	).Scan(&existingSet)
	if err == nil {
		return FinalistList{}, FinalistChanges{}, errors.New("решение жюри по этому протоколу и квоте уже утверждено")
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return FinalistList{}, FinalistChanges{}, err
	}

	prev := map[string]bool{}
	var prevID int
	err = tx.QueryRow(`SELECT id FROM finalist_set ORDER BY id DESC LIMIT 1`).Scan(&prevID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return FinalistList{}, FinalistChanges{}, err
	}
	if err == nil {
		rows, err := tx.Query(
			`SELECT p.code FROM finalist f
			 JOIN participant p ON p.id = f.participant_id
			 WHERE f.set_id = ?`, prevID,
		)
		if err != nil {
			return FinalistList{}, FinalistChanges{}, err
		}
		for rows.Next() {
			var code string
			if err := rows.Scan(&code); err != nil {
				rows.Close()
				return FinalistList{}, FinalistChanges{}, err
			}
			prev[code] = true
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return FinalistList{}, FinalistChanges{}, err
		}
		rows.Close()
	}

	res, err := tx.Exec(
		`INSERT INTO finalist_set (protocol_id, quota, passing_score) VALUES (?, ?, ?)`,
		protocolID, quota, *list.PassingScore,
	)
	if err != nil {
		return FinalistList{}, FinalistChanges{}, err
	}
	setID, err := res.LastInsertId()
	if err != nil {
		return FinalistList{}, FinalistChanges{}, err
	}

	current := map[string]bool{}
	for _, f := range list.Finalists {
		var pid int
		if err := tx.QueryRow(`SELECT id FROM participant WHERE code = ?`, f.ParticipantCode).Scan(&pid); err != nil {
			return FinalistList{}, FinalistChanges{}, err
		}
		if _, err := tx.Exec(
			`INSERT INTO finalist (set_id, participant_id, total, place) VALUES (?, ?, ?, ?)`,
			setID, pid, f.Total, f.Place,
		); err != nil {
			return FinalistList{}, FinalistChanges{}, err
		}
		current[f.ParticipantCode] = true
	}

	added := []string{}
	removed := []string{}
	for code := range current {
		if !prev[code] {
			added = append(added, code)
		}
	}
	for code := range prev {
		if !current[code] {
			removed = append(removed, code)
		}
	}
	sort.Strings(added)
	sort.Strings(removed)

	if err := AddHistory(tx, "член жюри", "finalist_set", int(setID),
		fmt.Sprintf("протокол %s, квота %d", list.ProtocolCode, quota),
		fmt.Sprintf("проходной балл %d, финалистов %d; вошли: %s; выбыли: %s",
			*list.PassingScore, len(list.Finalists),
			strings.Join(added, ","), strings.Join(removed, ","))); err != nil {
		return FinalistList{}, FinalistChanges{}, err
	}

	if err := tx.Commit(); err != nil {
		return FinalistList{}, FinalistChanges{}, err
	}

	return list, FinalistChanges{SetID: int(setID), Added: added, Removed: removed}, nil
}

type FinalistSetInfo struct {
	ID           int    `json:"id"`
	ProtocolID   int    `json:"protocol_id"`
	ProtocolCode string `json:"protocol_code"`
	Quota        int    `json:"quota"`
	PassingScore int    `json:"passing_score"`
	CreatedAt    string `json:"created_at"`
	Count        int    `json:"count"`
}

type FinalistDiff struct {
	FromSetID int      `json:"from_set_id"`
	ToSetID   int      `json:"to_set_id"`
	Added     []string `json:"added"`
	Removed   []string `json:"removed"`
	Still     []string `json:"still"`
}

func ListFinalistSets(db *sql.DB) ([]FinalistSetInfo, error) {
	rows, err := db.Query(
		`SELECT fs.id, fs.protocol_id, p.code, fs.quota, fs.passing_score, fs.created_at, COUNT(f.id)
		 FROM finalist_set fs
		 JOIN protocol p ON p.id = fs.protocol_id
		 LEFT JOIN finalist f ON f.set_id = fs.id
		 GROUP BY fs.id
		 ORDER BY fs.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := []FinalistSetInfo{}
	for rows.Next() {
		var s FinalistSetInfo
		if err := rows.Scan(&s.ID, &s.ProtocolID, &s.ProtocolCode, &s.Quota, &s.PassingScore, &s.CreatedAt, &s.Count); err != nil {
			return nil, err
		}
		result = append(result, s)
	}
	return result, rows.Err()
}

func finalistCodes(db *sql.DB, setID int) ([]string, error) {
	rows, err := db.Query(
		`SELECT p.code FROM finalist f
		 JOIN participant p ON p.id = f.participant_id
		 WHERE f.set_id = ? ORDER BY p.code`, setID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var codes []string
	for rows.Next() {
		var code string
		if err := rows.Scan(&code); err != nil {
			return nil, err
		}
		codes = append(codes, code)
	}
	return codes, rows.Err()
}

func CompareFinalistSets(db *sql.DB, fromID, toID int) (FinalistDiff, error) {
	if fromID == 0 || toID == 0 {
		sets, err := ListFinalistSets(db)
		if err != nil {
			return FinalistDiff{}, err
		}
		if len(sets) < 2 {
			return FinalistDiff{}, errors.New("нужно не меньше двух утверждённых наборов")
		}
		if toID == 0 {
			toID = sets[len(sets)-1].ID
		}
		if fromID == 0 {
			fromID = sets[len(sets)-2].ID
		}
	}

	var exists int
	if err := db.QueryRow(`SELECT COUNT(*) FROM finalist_set WHERE id = ?`, fromID).Scan(&exists); err != nil {
		return FinalistDiff{}, err
	}
	if exists == 0 {
		return FinalistDiff{}, errors.New("исходный набор не найден")
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM finalist_set WHERE id = ?`, toID).Scan(&exists); err != nil {
		return FinalistDiff{}, err
	}
	if exists == 0 {
		return FinalistDiff{}, errors.New("новый набор не найден")
	}

	oldCodes, err := finalistCodes(db, fromID)
	if err != nil {
		return FinalistDiff{}, err
	}
	newCodes, err := finalistCodes(db, toID)
	if err != nil {
		return FinalistDiff{}, err
	}

	old := map[string]bool{}
	for _, c := range oldCodes {
		old[c] = true
	}
	cur := map[string]bool{}
	for _, c := range newCodes {
		cur[c] = true
	}

	diff := FinalistDiff{FromSetID: fromID, ToSetID: toID, Added: []string{}, Removed: []string{}, Still: []string{}}
	for c := range cur {
		if old[c] {
			diff.Still = append(diff.Still, c)
		} else {
			diff.Added = append(diff.Added, c)
		}
	}
	for c := range old {
		if !cur[c] {
			diff.Removed = append(diff.Removed, c)
		}
	}
	sort.Strings(diff.Added)
	sort.Strings(diff.Removed)
	sort.Strings(diff.Still)
	return diff, nil
}

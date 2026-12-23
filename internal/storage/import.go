package storage

import (
	"bytes"
	"database/sql"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"strconv"
)

type ImportRow struct {
	Line            int    `json:"line"`
	ParticipantCode string `json:"participant_code"`
	RoundCode       string `json:"round_code"`
	Points          *int   `json:"points"`
	Status          string `json:"status"`
	Field           string `json:"field,omitempty"`
	Message         string `json:"message,omitempty"`
	ScoreID         int64  `json:"score_id,omitempty"`
}

type ImportPreview struct {
	Filename string      `json:"filename"`
	Total    int         `json:"total"`
	Accepted int         `json:"accepted"`
	Skipped  int         `json:"skipped"`
	Rejected int         `json:"rejected"`
	CanApply bool        `json:"can_apply"`
	Reason   string      `json:"reason,omitempty"`
	Rows     []ImportRow `json:"rows"`
}

type ImportLogRow struct {
	ID        int    `json:"id"`
	Filename  string `json:"filename"`
	Profile   string `json:"profile"`
	Total     int    `json:"total"`
	Accepted  int    `json:"accepted"`
	Skipped   int    `json:"skipped"`
	Rejected  int    `json:"rejected"`
	Reason    string `json:"reason"`
	CreatedAt string `json:"created_at"`
}

func PreviewImport(q queryer, filename string, data []byte, roundFilter string) ImportPreview {
	if filename == "" {
		filename = "input.csv"
	}
	p := ImportPreview{Filename: filename, Rows: []ImportRow{}}

	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	if len(bytes.TrimSpace(data)) == 0 {
		p.Rejected = 1
		p.Reason = "файл пуст"
		return p
	}

	reader := csv.NewReader(bytes.NewReader(data))
	reader.Comma = ';'
	reader.FieldsPerRecord = -1

	header, err := reader.Read()
	if err != nil {
		p.Rejected = 1
		p.Reason = "не удалось прочитать заголовок: " + err.Error()
		return p
	}
	if len(header) != 3 || header[0] != "person" || header[1] != "round" || header[2] != "points" {
		p.Rejected = 1
		p.Reason = "ожидался заголовок person;round;points"
		return p
	}

	seen := map[string]int{}
	for {
		rec, err := reader.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			line := 0
			var pe *csv.ParseError
			if errors.As(err, &pe) {
				line = pe.Line
			}
			p.Total++
			p.Rows = append(p.Rows, ImportRow{
				Line: line, Status: "error", Field: "", Message: "ошибка формата CSV: " + err.Error(),
			})
			continue
		}

		line, _ := reader.FieldPos(0)
		p.Total++

		if len(rec) != 3 {
			p.Rows = append(p.Rows, ImportRow{
				Line: line, Status: "error", Field: "", Message: fmt.Sprintf("ожидается 3 поля, получено %d", len(rec)),
			})
			continue
		}

		row := ImportRow{Line: line, ParticipantCode: rec[0], RoundCode: rec[1]}

		if rec[0] == "" {
			row.Status, row.Field, row.Message = "error", "person", "пустое значение"
			p.Rows = append(p.Rows, row)
			continue
		}
		if rec[1] == "" {
			row.Status, row.Field, row.Message = "error", "round", "пустое значение"
			p.Rows = append(p.Rows, row)
			continue
		}
		if roundFilter != "" && rec[1] != roundFilter {
			row.Status, row.Field, row.Message = "error", "round",
				fmt.Sprintf("тур %s не совпадает с выбранным %s", rec[1], roundFilter)
			p.Rows = append(p.Rows, row)
			continue
		}
		if rec[2] == "" {
			row.Status, row.Field, row.Message = "error", "points", "пустая ячейка не является нулевой оценкой"
			p.Rows = append(p.Rows, row)
			continue
		}

		points, convErr := strconv.Atoi(rec[2])
		if convErr != nil {
			row.Status, row.Field, row.Message = "error", "points", fmt.Sprintf("%q не является целым числом", rec[2])
			p.Rows = append(p.Rows, row)
			continue
		}
		row.Points = &points

		key := rec[0] + "|" + rec[1]
		if prev, ok := seen[key]; ok {
			row.Status, row.Field, row.Message = "error", "", fmt.Sprintf("повтор ключа участник+тур, впервые в строке %d", prev)
			p.Rows = append(p.Rows, row)
			continue
		}
		seen[key] = line

		var participantID int
		err = q.QueryRow(`SELECT id FROM participant WHERE code = ? AND active = 1`, rec[0]).Scan(&participantID)
		if errors.Is(err, sql.ErrNoRows) {
			row.Status, row.Field, row.Message = "error", "person", "участник "+rec[0]+" не найден"
			p.Rows = append(p.Rows, row)
			continue
		}
		if err != nil {
			row.Status, row.Message = "error", "сбой БД: "+err.Error()
			p.Rows = append(p.Rows, row)
			continue
		}

		var roundID, maxPoints int
		err = q.QueryRow(`SELECT id, max_points FROM round WHERE code = ? AND active = 1`, rec[1]).Scan(&roundID, &maxPoints)
		if errors.Is(err, sql.ErrNoRows) {
			row.Status, row.Field, row.Message = "error", "round", "тур "+rec[1]+" не найден"
			p.Rows = append(p.Rows, row)
			continue
		}
		if err != nil {
			row.Status, row.Message = "error", "сбой БД: "+err.Error()
			p.Rows = append(p.Rows, row)
			continue
		}

		if points < 0 {
			row.Status, row.Field, row.Message = "error", "points", "балл не может быть отрицательным"
			p.Rows = append(p.Rows, row)
			continue
		}
		if points > maxPoints {
			row.Status, row.Field, row.Message = "error", "points",
				fmt.Sprintf("балл %d больше максимума тура %s (%d)", points, rec[1], maxPoints)
			p.Rows = append(p.Rows, row)
			continue
		}

		cur, _, err := GetCurrentScore(q, participantID, roundID)
		if err != nil {
			row.Status, row.Message = "error", "сбой БД: "+err.Error()
			p.Rows = append(p.Rows, row)
			continue
		}
		if cur != nil {
			existingID, err := GetCurrentScoreID(q, participantID, roundID)
			if err != nil {
				row.Status, row.Message = "error", "сбой БД: "+err.Error()
				p.Rows = append(p.Rows, row)
				continue
			}
			if *cur == points {
				row.Status = "unchanged"
				row.ScoreID = int64(existingID)
				row.Message = fmt.Sprintf("балл %d уже сохранён (запись #%d)", points, existingID)
			} else {
				row.Status, row.Field = "error", "points"
				row.Message = fmt.Sprintf("конфликт: по ключу %s/%s уже есть балл %d (запись #%d)", rec[0], rec[1], *cur, existingID)
			}
		} else {
			row.Status = "new"
		}
		p.Rows = append(p.Rows, row)
	}

	for _, row := range p.Rows {
		switch row.Status {
		case "new":
			p.Accepted++
		case "unchanged":
			p.Skipped++
		default:
			p.Rejected++
		}
	}

	if p.Total == 0 {
		p.Rejected = 1
		p.Reason = "в файле нет строк данных"
		return p
	}
	p.CanApply = p.Rejected == 0 && p.Accepted > 0
	if p.Rejected > 0 {
		for _, row := range p.Rows {
			if row.Status == "error" {
				if row.Field != "" {
					p.Reason = fmt.Sprintf("строка %d, поле %s: %s", row.Line, row.Field, row.Message)
				} else {
					p.Reason = fmt.Sprintf("строка %d: %s", row.Line, row.Message)
				}
				break
			}
		}
	} else if p.Accepted == 0 && p.Skipped > 0 {
		p.Reason = fmt.Sprintf("все строки уже сохранены в базе (пропущено: %d), дубли не созданы", p.Skipped)
	}
	return p
}

func ApplyImport(db *sql.DB, filename string, data []byte, profile string, roundFilter string) (ImportPreview, error) {
	if profile == "" {
		profile = "секретарь"
	}

	tx, err := db.Begin()
	if err != nil {
		return ImportPreview{}, err
	}
	defer tx.Rollback()

	p := PreviewImport(tx, filename, data, roundFilter)
	if !p.CanApply {
		tx.Rollback()
		reason := p.Reason
		if reason == "" {
			reason = "импорт отклонён"
		}
		_, _ = db.Exec(
			`INSERT INTO import_log (filename, profile, total, accepted, skipped, rejected, reason)
			 VALUES (?, ?, ?, ?, ?, ?, ?)`,
			p.Filename, profile, p.Total, p.Accepted, p.Skipped, p.Rejected, reason,
		)
		return p, errors.New(reason)
	}

	for i := range p.Rows {
		row := &p.Rows[i]
		if row.Status != "new" {
			continue
		}
		var participantID, roundID, version int
		if err := tx.QueryRow(`SELECT id FROM participant WHERE code = ?`, row.ParticipantCode).Scan(&participantID); err != nil {
			return ImportPreview{}, err
		}
		if err := tx.QueryRow(`SELECT id FROM round WHERE code = ?`, row.RoundCode).Scan(&roundID); err != nil {
			return ImportPreview{}, err
		}
		if err := tx.QueryRow(
			`SELECT COALESCE(MAX(version), 0) FROM score WHERE participant_id = ? AND round_id = ?`,
			participantID, roundID,
		).Scan(&version); err != nil {
			return ImportPreview{}, err
		}

		value := *row.Points
		res, err := tx.Exec(
			`INSERT INTO score (participant_id, round_id, value, version) VALUES (?, ?, ?, ?)`,
			participantID, roundID, value, version+1,
		)
		if err != nil {
			return ImportPreview{}, err
		}
		id, err := res.LastInsertId()
		if err != nil {
			return ImportPreview{}, err
		}
		row.ScoreID = id

		if err := AddHistory(tx, profile, "score", int(id),
			fmt.Sprintf("импорт %s, строка %d", p.Filename, row.Line),
			fmt.Sprintf("балл %d, редакция %d", value, version+1)); err != nil {
			return ImportPreview{}, err
		}
	}

	if _, err := tx.Exec(
		`INSERT INTO import_log (filename, profile, total, accepted, skipped, rejected, reason)
		 VALUES (?, ?, ?, ?, ?, ?, NULL)`,
		p.Filename, profile, p.Total, p.Accepted, p.Skipped, p.Rejected,
	); err != nil {
		return ImportPreview{}, err
	}

	if err := tx.Commit(); err != nil {
		return ImportPreview{}, err
	}
	return p, nil
}

func ListImportLog(db *sql.DB, limit int) ([]ImportLogRow, error) {
	rows, err := db.Query(
		`SELECT id, filename, profile, total, accepted, skipped, rejected, COALESCE(reason,''), created_at
		 FROM import_log ORDER BY id DESC LIMIT ?`, limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := []ImportLogRow{}
	for rows.Next() {
		var r ImportLogRow
		if err := rows.Scan(&r.ID, &r.Filename, &r.Profile, &r.Total, &r.Accepted, &r.Skipped, &r.Rejected, &r.Reason, &r.CreatedAt); err != nil {
			return nil, err
		}
		result = append(result, r)
	}
	return result, rows.Err()
}

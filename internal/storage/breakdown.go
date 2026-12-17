package storage

import "database/sql"

type ScoreItem struct {
	RoundCode string `json:"round_code"`
	Value     *int   `json:"value"`
	Version   int    `json:"version"`
}

type Breakdown struct {
	Participant      Participant `json:"participant"`
	Scores           []ScoreItem `json:"scores"`
	Total            int         `json:"total"`
	CurrentPlace     *int        `json:"current_place"`
	PreviousPlace    *int        `json:"previous_place"`
	CurrentProtocol  string      `json:"current_protocol"`
	PreviousProtocol string      `json:"previous_protocol"`
}

func GetBreakdown(db *sql.DB, code string) (Breakdown, error) {
	p, err := GetParticipantByCode(db, code)
	if err != nil {
		return Breakdown{}, err
	}

	rounds, err := ListRounds(db)
	if err != nil {
		return Breakdown{}, err
	}

	b := Breakdown{
		Participant: p,
		Scores:      []ScoreItem{},
	}
	for _, rd := range rounds {
		val, ver, err := GetCurrentScore(db, p.ID, rd.ID)
		if err != nil {
			return Breakdown{}, err
		}

		if val != nil {
			b.Total += *val
		}

		b.Scores = append(b.Scores, ScoreItem{
			RoundCode: rd.Code,
			Value:     val,
			Version:   ver,
		})
	}

	if proto, err := GetLatestProtocol(db); err == nil {
		b.CurrentProtocol = proto.Code
		for _, r := range proto.Results {
			if r.ParticipantCode == code {
				pl := r.Place
				b.CurrentPlace = &pl
				break
			}
		}
	} else if preview, err := PreviewProtocol(db); err == nil {
		for _, r := range preview.Complete {
			if r.ParticipantCode == code {
				pl := r.Place
				b.CurrentPlace = &pl
				break
			}
		}
	}

	if prev, err := GetPreviousProtocol(db); err == nil {
		b.PreviousProtocol = prev.Code

		for _, r := range prev.Results {
			if r.ParticipantCode == code {
				pl := r.Place
				b.PreviousPlace = &pl
				break
			}
		}
	}

	return b, nil
}

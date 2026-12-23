package main

import (
	"flag"
	"fmt"
	"log"
	"math/rand"
	"olympiad/internal/storage"
	"os"
)

func main() {
	seed := flag.Int64("seed", 42, "seed генератора")
	out := flag.String("out", "olympiad_mass.db", "файл БД")
	flag.Parse()

	if _, err := os.Stat(*out); err == nil {
		if err := os.Remove(*out); err != nil {
			log.Fatal(err)
		}
	}

	db, err := storage.Open(*out)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	if err := storage.Migrate(db); err != nil {
		log.Fatal(err)
	}

	r := rand.New(rand.NewSource(*seed))

	const participantsN = 20
	const roundsN = 4

	for i := 1; i <= participantsN; i++ {
		if _, err := storage.CreateParticipant(db, fmt.Sprintf("U%02d", i), i); err != nil {
			log.Fatal(err)
		}
	}

	for i := 1; i <= roundsN; i++ {
		if _, err := storage.CreateRound(db, fmt.Sprintf("R%02d", i), i, 10); err != nil {
			log.Fatal(err)
		}
	}

	participants, err := storage.ListParticipant(db)
	if err != nil {
		log.Fatal(err)
	}
	rounds, err := storage.ListRounds(db)
	if err != nil {
		log.Fatal(err)
	}

	for _, p := range participants {
		for _, rd := range rounds {
			v := r.Intn(11)
			if _, err := storage.SetScore(db, p.ID, rd.ID, &v); err != nil {
				log.Fatal(err)
			}
		}
	}

	for _, p := range participants {
		for _, rd := range rounds {
			if r.Intn(2) == 0 {
				v := r.Intn(11)
				if _, err := storage.SetScore(db, p.ID, rd.ID, &v); err != nil {
					log.Fatal(err)
				}
			}
		}
	}

	if _, err := storage.PublishProtocol(db); err != nil {
		log.Fatal(err)
	}

	appealsCreated := 0
	for _, p := range participants {
		for _, rd := range rounds {
			if r.Intn(5) != 0 {
				continue
			}

			val, _, err := storage.GetCurrentScore(db, p.ID, rd.ID)
			if err != nil || val == nil {
				continue
			}

			proposed := *val + r.Intn(3) + 1
			if proposed > rd.MaxPoints {
				proposed = rd.MaxPoints
			}

			id, err := storage.CreateAppeal(db, p.ID, rd.ID, proposed, fmt.Sprintf("основание %d", r.Intn(100)))
			if err != nil {
				continue
			}
			appealsCreated++

			if r.Intn(2) == 0 {
				_ = storage.ReviewAppeal(db, int(id), "pass", "", 0)
				dec := "rejected"
				if r.Intn(2) == 0 {
					dec = "accepted"
				}

				_ = storage.SetAppealDecision(db, int(id), dec, 0, []storage.JuryOpinion{
					{Code: "J1", Verdict: dec},
					{Code: "J2", Verdict: dec},
				}, "", "")
			}
		}
	}

	var historyCount int
	_ = db.QueryRow(`SELECT COUNT(*) FROM operation_history`).Scan(&historyCount)

	fmt.Printf("seed=%d out=%s participants=%d rounds=%d appeals=%d history=%d\n",
		*seed, *out, participantsN, roundsN, appealsCreated, historyCount)
}

package main

//api
import (
	"database/sql"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"olympiad/internal/storage"
)

type CreateParticipant struct {
	Code     string `json:"code"`
	OrderNum int    `json:"order_num"`
}

type CreateRound struct {
	Code      string `json:"code"`
	OrderNum  int    `json:"order_num"`
	MaxPoints int    `json:"max_points"`
}

type SetScoreRequest struct {
	ParticipantCode string `json:"participant_code"`
	RoundCode       string `json:"round_code"`
	Value           *int   `json:"value"`
}

func main() {
	db, err := storage.Open("olympiad.db")
	if err != nil {
		log.Fatal(err)
	}

	defer db.Close()

	if err := storage.Migrate(db); err != nil {
		log.Fatal(err)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/participant", createParticipantHandler(db))
	mux.HandleFunc("GET /api/participant/{code}", getParticipantHandler(db))
	mux.HandleFunc("POST /api/round", createRoundHandler(db))
	mux.HandleFunc("GET /api/round/{code}", getRoundHandler(db))
	mux.HandleFunc("GET /api/round", listRoundsHandler(db))
	mux.HandleFunc("POST /api/score", createScoreHandler(db))
	mux.HandleFunc("POST /api/protocol/preview", previewProtocolHandler(db))
	mux.HandleFunc("POST /api/protocol/publish", publishProtocolHandler(db))
	mux.HandleFunc("GET /api/protocol/latest", latestProtocolHandler(db))

	log.Println("API на :8080")
	if err := http.ListenAndServe(":8080", corsMiddleware(mux)); err != nil {
		log.Fatal(err)
	}
}

func createParticipantHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req CreateParticipant
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "некорректный JSON", http.StatusBadRequest)
			return
		}

		id, err := storage.CreateParticipant(db, req.Code, req.OrderNum)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(map[string]any{"id": id, "code": req.Code, "order_num": req.OrderNum})
	}
}

func getParticipantHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		code := r.PathValue("code")

		b, err := storage.GetParticipantByCode(db, code)
		if errors.Is(err, sql.ErrNoRows) {
			http.Error(w, "участник не найден", http.StatusNotFound)
			return
		}

		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(b)
	}
}

func createRoundHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req CreateRound
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "некорректный JSON", http.StatusBadRequest)
			return
		}

		id, err := storage.CreateRound(db, req.Code, req.OrderNum, req.MaxPoints)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(map[string]any{"id": id, "code": req.Code, "order_num": req.OrderNum, "max_points": req.MaxPoints})
	}
}

func getRoundHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		code := r.PathValue("code")

		b, err := storage.GetRoundByCode(db, code)
		if errors.Is(err, sql.ErrNoRows) {
			http.Error(w, "тур не найден", http.StatusNotFound)
			return
		}

		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(b)
	}
}

func listRoundsHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		rounds, err := storage.ListRounds(db)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(rounds)
	}
}

func createScoreHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req SetScoreRequest

		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "некорректный JSON", http.StatusBadRequest)
			return
		}

		participant, err := storage.GetParticipantByCode(db, req.ParticipantCode)
		if errors.Is(err, sql.ErrNoRows) {
			http.Error(w, "участник не найден", http.StatusNotFound)
			return
		}
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		round, err := storage.GetRoundByCode(db, req.RoundCode)
		if errors.Is(err, sql.ErrNoRows) {
			http.Error(w, "тур не найден", http.StatusNotFound)
			return
		}
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		if req.Value != nil && *req.Value > round.MaxPoints {
			http.Error(w, "балл превышает максимум тура", http.StatusBadRequest)
			return
		}

		id, err := storage.SetScore(db, participant.ID, round.ID, req.Value)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(map[string]any{
			"id":             id,
			"participant_id": participant.ID,
			"round_id":       round.ID,
			"value":          req.Value,
		})
	}
}

func previewProtocolHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		preview, err := storage.PreviewProtocol(db)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(preview)
	}
}

func publishProtocolHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		protocolID, err := storage.PublishProtocol(db)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(map[string]any{"protocol_id": protocolID})
	}
}

func latestProtocolHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		protocol, err := storage.GetLatestProtocol(db)
		if errors.Is(err, sql.ErrNoRows) {
			http.Error(w, "протокол еще не опубликован", http.StatusNotFound)
			return
		}
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(protocol)
	}
}

func corsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")

		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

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

	log.Println("API на :8080")
	if err := http.ListenAndServe(":8080", mux); err != nil {
		log.Fatal(err)
	}
}

func createParticipantHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req CreateParticipant
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid JSON", http.StatusBadRequest)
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
			http.Error(w, "not found", http.StatusNotFound)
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
			http.Error(w, "invalid JSON", http.StatusBadRequest)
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
			http.Error(w, "not found", http.StatusNotFound)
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

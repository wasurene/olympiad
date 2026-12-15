package main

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

package main

//api
import (
	"bytes"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"olympiad/internal/storage"
	"strconv"
	"strings"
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

type CreateAppealRequest struct {
	ParticipantCode string `json:"participant_code"`
	RoundCode       string `json:"round_code"`
	ProposedValue   int    `json:"proposed_value"`
	Reason          string `json:"reason"`
}

type JuryOpinionRequest struct {
	Code    string `json:"code"`
	Verdict string `json:"verdict"`
}

type AppealDecisionRequest struct {
	Decision        string               `json:"decision"`
	ExpectedVersion int                  `json:"expected_version"`
	Comment         string               `json:"comment"`
	Opinions        []JuryOpinionRequest `json:"opinions"`
	ChairCode       string               `json:"chair_code"`
}

type AppealReviewRequest struct {
	Action          string `json:"action"`
	Reason          string `json:"reason"`
	ExpectedVersion int    `json:"expected_version"`
}

type AppealReviseRequest struct {
	ProposedValue   int    `json:"proposed_value"`
	Reason          string `json:"reason"`
	ExpectedVersion int    `json:"expected_version"`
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

	log.Println("API на :8080")
	if err := http.ListenAndServe(":8080", newHandler(db)); err != nil {
		log.Fatal(err)
	}
}

func newHandler(db *sql.DB) http.Handler {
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
	mux.HandleFunc("GET /api/participant/{code}/scores", getParticipantScoresHandler(db))
	mux.HandleFunc("POST /api/appeal", createAppealHandler(db))
	mux.HandleFunc("GET /api/participant/{code}/appeals", listParticipantAppealsHandler(db))
	mux.HandleFunc("DELETE /api/appeal/{id}", deleteAppealHandler(db))
	mux.HandleFunc("GET /api/appeals", listAllAppealsHandler(db))
	mux.HandleFunc("POST /api/appeal/{id}/decision", setAppealsDecisionHandler(db))
	mux.HandleFunc("GET /api/history", listHistoryHandler(db))
	mux.HandleFunc("GET /api/participant/{code}/breakdown", breakdownHandler(db))
	mux.HandleFunc("GET /api/missing-matrix", missingMatrixHandler(db))
	mux.HandleFunc("POST /api/appeal/{id}/review", reviewAppealHandler(db))
	mux.HandleFunc("POST /api/appeal/{id}/revise", reviseAppealHandler(db))
	mux.HandleFunc("POST /api/appeal/{id}/confirm", confirmAppealHandler(db))
	mux.HandleFunc("GET /api/appeal/{id}/revisions", getAppealRevisionsHandler(db))
	mux.HandleFunc("POST /api/appeal/{id}/refresh-base", refreshAppealBaseHandler(db))
	mux.HandleFunc("GET /api/quota", getQuotaHandler(db))
	mux.HandleFunc("POST /api/quota", setQuotaHandler(db))
	mux.HandleFunc("GET /api/finalists", finalistsHandler(db))
	mux.HandleFunc("POST /api/finalists/apply", applyFinalistsHandler(db))
	mux.HandleFunc("GET /api/finalists/sets", finalistSetsHandler(db))
	mux.HandleFunc("GET /api/finalists/compare", compareFinalistsHandler(db))
	mux.HandleFunc("POST /api/import/scores/preview", importPreviewHandler(db))
	mux.HandleFunc("POST /api/import/scores", importApplyHandler(db))
	mux.HandleFunc("GET /api/import/log", importLogHandler(db))
	mux.HandleFunc("GET /api/summary", summaryHandler(db))
	mux.HandleFunc("POST /api/summary/filter", saveSummaryFilterHandler(db))
	mux.HandleFunc("GET /api/summary/filter/{code}", getSummaryFilterHandler(db))
	mux.HandleFunc("GET /api/summary/export", exportSummaryHandler(db))
	mux.HandleFunc("GET /api/diagnostics", diagnosticsHandler(db))
	return corsMiddleware(idempotencyMiddleware(db, mux))
}

func createParticipantHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireChairman(w, r) {
			return
		}
		var req CreateParticipant
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "некорректный JSON", http.StatusBadRequest)
			return
		}

		req.Code = strings.TrimSpace(req.Code)
		if req.Code == "" {
			http.Error(w, "код участника обязателен", http.StatusBadRequest)
			return
		}

		_, err := storage.GetParticipantByCode(db, req.Code)
		if err == nil {
			http.Error(w, "участник с таким кодом уже существует", http.StatusConflict)
			return
		}
		if !errors.Is(err, sql.ErrNoRows) {
			http.Error(w, err.Error(), http.StatusInternalServerError)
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
		if !requireChairman(w, r) {
			return
		}
		var req CreateRound
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "некорректный JSON", http.StatusBadRequest)
			return
		}

		req.Code = strings.TrimSpace(req.Code)
		if req.Code == "" {
			http.Error(w, "код тура обязателен", http.StatusBadRequest)
			return
		}
		if req.MaxPoints < 0 {
			http.Error(w, "максимум тура не может быть отрицательным", http.StatusBadRequest)
			return
		}

		_, err := storage.GetRoundByCode(db, req.Code)
		if err == nil {
			http.Error(w, "тур с таким кодом уже существует", http.StatusConflict)
			return
		}
		if !errors.Is(err, sql.ErrNoRows) {
			http.Error(w, err.Error(), http.StatusInternalServerError)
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
		if !requireProfile(w, r, ProfileSecretary, ProfileChairman) {
			return
		}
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
		if req.Value != nil && *req.Value < 0 {
			http.Error(w, "балл не может быть отрицательным", http.StatusBadRequest)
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
		if !requireProfile(w, r, ProfileSecretary, ProfileChairman) {
			return
		}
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
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, X-Command-Id, X-Profile, X-Participant-Code")
		w.Header().Set("Access-Control-Expose-Headers", "X-Command-Replay")

		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func getParticipantScoresHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		code := r.PathValue("code")

		p, err := storage.GetParticipantByCode(db, code)
		if errors.Is(err, sql.ErrNoRows) {
			http.Error(w, "участник не найден", http.StatusNotFound)
			return
		}
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		rounds, err := storage.ListRounds(db)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		scores := []map[string]any{}
		total := 0
		allHave := true

		for _, rd := range rounds {
			val, ver, err := storage.GetCurrentScore(db, p.ID, rd.ID)
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			var v any
			if val != nil {
				v = *val
				total += *val
			} else {
				allHave = false
			}
			scores = append(scores, map[string]any{
				"round_code": rd.Code,
				"value":      v,
				"version":    ver,
			})
		}

		var place any
		var protocol any
		if !allHave {
			place = nil
		} else {
			proto, err := storage.GetLatestProtocol(db)
			if err == nil {
				protocol = proto
				for _, res := range proto.Results {
					if res.ParticipantCode == code {
						place = res.Place
						break
					}
				}
			} else {
				preview, err := storage.PreviewProtocol(db)
				if err == nil {
					for _, row := range preview.Complete {
						if row.ParticipantCode == code {
							place = row.Place
							break
						}
					}
				}
			}
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{
			"participant": p,
			"scores":      scores,
			"total":       total,
			"place":       place,
			"protocol":    protocol,
		})
	}
}

func createAppealHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireProfile(w, r, ProfileParticipant) {
			return
		}
		var req CreateAppealRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "некорректный JSON", http.StatusBadRequest)
			return
		}
		if own := strings.TrimSpace(r.Header.Get("X-Participant-Code")); own == "" || own != req.ParticipantCode {
			http.Error(w, "участник может действовать только от своего кода", http.StatusForbidden)
			return
		}

		p, err := storage.GetParticipantByCode(db, req.ParticipantCode)
		if errors.Is(err, sql.ErrNoRows) {
			http.Error(w, "участник не найден", http.StatusNotFound)
			return
		}
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		rd, err := storage.GetRoundByCode(db, req.RoundCode)
		if errors.Is(err, sql.ErrNoRows) {
			http.Error(w, "тур не найден", http.StatusNotFound)
			return
		}
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		id, err := storage.CreateAppeal(db, p.ID, rd.ID, req.ProposedValue, req.Reason)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(map[string]any{"appeal_id": id, "decision": "pending"})
	}
}

func listParticipantAppealsHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		code := r.PathValue("code")
		p := normalizeProfile(r.Header.Get("X-Profile"))
		switch p {
		case ProfileSecretary, ProfileChairman:
		case ProfileParticipant:
			if strings.TrimSpace(r.Header.Get("X-Participant-Code")) != code {
				http.Error(w, "участник может смотреть только свои апелляции", http.StatusForbidden)
				return
			}
		default:
			http.Error(w, "действие недоступно для профиля "+p, http.StatusForbidden)
			return
		}
		appeals, err := storage.ListAppealsByParticipant(db, code)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(appeals)
	}
}

func deleteAppealHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireProfile(w, r, ProfileParticipant) {
			return
		}
		id, err := strconv.Atoi(r.PathValue("id"))
		if err != nil {
			http.Error(w, "некорректный id", http.StatusBadRequest)
			return
		}

		if !appealOwnedBy(r, db, id) {
			http.Error(w, "участник может отозвать только свою апелляцию", http.StatusForbidden)
			return
		}
		if err := storage.DeleteAppeal(db, id); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}

		w.WriteHeader(http.StatusNoContent)
	}
}

func listAllAppealsHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		appeals, err := storage.ListAllAppeals(db)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(appeals)
	}
}

func setAppealsDecisionHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireProfile(w, r, ProfileMember) {
			return
		}
		id, err := strconv.Atoi(r.PathValue("id"))
		if err != nil {
			http.Error(w, "некорректный id", http.StatusBadRequest)
			return
		}

		var req AppealDecisionRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "некорректный JSON", http.StatusBadRequest)
			return
		}

		opinions := make([]storage.JuryOpinion, 0, len(req.Opinions))
		for _, o := range req.Opinions {
			opinions = append(opinions, storage.JuryOpinion{Code: o.Code, Verdict: o.Verdict})
		}
		if err := storage.SetAppealDecision(db, id, req.Decision, req.ExpectedVersion, opinions, req.ChairCode, req.Comment); err != nil {
			writeAppealError(w, err)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{
			"appeal_id": id,
			"decision":  req.Decision,
		})
	}
}

func listHistoryHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		limit := 100
		if s := r.URL.Query().Get("limit"); s != "" {
			if n, err := strconv.Atoi(s); err == nil && n > 0 {
				limit = n
			}
		}
		history, err := storage.ListHistory(db, limit)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(history)
	}
}

func breakdownHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		code := r.PathValue("code")
		b, err := storage.GetBreakdown(db, code)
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

func missingMatrixHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		cells, err := storage.MissingMatrix(db)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(cells)
	}
}

func reviewAppealHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireProfile(w, r, ProfileSecretary, ProfileChairman) {
			return
		}
		id, err := strconv.Atoi(r.PathValue("id"))
		if err != nil {
			http.Error(w, "некорректный id", http.StatusBadRequest)
			return
		}

		var req AppealReviewRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "некорректный JSON", http.StatusBadRequest)
			return
		}

		if err := storage.ReviewAppeal(db, id, req.Action, req.Reason, req.ExpectedVersion); err != nil {
			writeAppealError(w, err)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{
			"appeal_id": id,
			"action":    req.Action,
		})
	}
}

func reviseAppealHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireProfile(w, r, ProfileParticipant) {
			return
		}
		id, err := strconv.Atoi(r.PathValue("id"))
		if err != nil {
			http.Error(w, "некорректный id", http.StatusBadRequest)
			return
		}

		var req AppealReviseRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "некорректный JSON", http.StatusBadRequest)
			return
		}
		if !appealOwnedBy(r, db, id) {
			http.Error(w, "участник может исправить только свою апелляцию", http.StatusForbidden)
			return
		}

		if err := storage.ReviseAppeal(db, id, req.ProposedValue, req.Reason, req.ExpectedVersion); err != nil {
			writeAppealError(w, err)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{
			"appeal_id": id,
			"revised":   true,
		})
	}
}

func getAppealRevisionsHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := strconv.Atoi(r.PathValue("id"))
		if err != nil {
			http.Error(w, "некорректный id", http.StatusBadRequest)
			return
		}

		revisions, err := storage.ListAppealRevision(db, id)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(revisions)
	}
}

func confirmAppealHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireChairman(w, r) {
			return
		}
		id, err := strconv.Atoi(r.PathValue("id"))
		if err != nil {
			http.Error(w, "некорректный id", http.StatusBadRequest)
			return
		}

		var req struct {
			ExpectedVersion int `json:"expected_version"`
		}
		if r.Body != nil {
			_ = json.NewDecoder(r.Body).Decode(&req)
		}

		if err := storage.ConfirmAppeal(db, id, req.ExpectedVersion); err != nil {
			writeAppealError(w, err)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{
			"appeal_id": id,
			"confirmed": true,
		})
	}
}

func getQuotaHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		quota, err := storage.GetQuota(db)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"quota": quota})
	}
}

func setQuotaHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireChairman(w, r) {
			return
		}
		var req struct {
			Quota int `json:"quota"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "неверный ввод", http.StatusBadRequest)
			return
		}
		if err := storage.SetQuota(db, req.Quota); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"quota": req.Quota})
	}
}

func resolveFinalistParams(db *sql.DB, r *http.Request) (int, int, error) {
	protocolID := 0
	quota := 0

	if s := r.URL.Query().Get("protocol_id"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil {
			return 0, 0, errors.New("некорректный protocol_id")
		}
		protocolID = n
	}
	if s := r.URL.Query().Get("quota"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil {
			return 0, 0, errors.New("некорректная квота")
		}
		quota = n
	}
	if protocolID == 0 {
		proto, err := storage.GetLatestProtocol(db)
		if err != nil {
			return 0, 0, errors.New("опубликованный протокол не найден")
		}
		protocolID = proto.ID
	}
	if quota == 0 {
		q, err := storage.GetQuota(db)
		if err != nil {
			return 0, 0, err
		}
		quota = q
	}
	return protocolID, quota, nil
}

func finalistsHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		protocolID, quota, err := resolveFinalistParams(db, r)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		list, err := storage.CalcFinalists(db, protocolID, quota)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(list)
	}
}

func applyFinalistsHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireChairman(w, r) {
			return
		}
		var req struct {
			ProtocolID int `json:"protocol_id"`
			Quota      int `json:"quota"`
		}
		if r.Body != nil {
			_ = json.NewDecoder(r.Body).Decode(&req)
		}
		protocolID, quota, err := resolveFinalistParams(db, r)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if req.ProtocolID != 0 {
			protocolID = req.ProtocolID
		}
		if req.Quota != 0 {
			quota = req.Quota
		}
		list, changes, err := storage.ApplyFinalists(db, protocolID, quota)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{
			"finalists": list,
			"changes":   changes,
		})
	}
}

func importPreviewHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		data, err := io.ReadAll(io.LimitReader(r.Body, 1<<20+1))
		if err != nil {
			http.Error(w, "не удалось прочитать файл", http.StatusBadRequest)
			return
		}
		if len(data) > 1<<20 {
			http.Error(w, "файл больше 1 МБ", http.StatusRequestEntityTooLarge)
			return
		}
		preview := storage.PreviewImport(db, r.URL.Query().Get("filename"), data, r.URL.Query().Get("round"))
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(preview)
	}
}

func importApplyHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireChairman(w, r) {
			return
		}
		data, err := io.ReadAll(io.LimitReader(r.Body, 1<<20+1))
		if err != nil {
			http.Error(w, "не удалось прочитать файл", http.StatusBadRequest)
			return
		}
		if len(data) > 1<<20 {
			http.Error(w, "файл больше 1 МБ", http.StatusRequestEntityTooLarge)
			return
		}
		profile := normalizeProfile(r.Header.Get("X-Profile"))

		preview, err := storage.ApplyImport(db, r.URL.Query().Get("filename"), data, profile, r.URL.Query().Get("round"))
		w.Header().Set("Content-Type", "application/json")
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]any{"error": err.Error(), "preview": preview})
			return
		}
		json.NewEncoder(w).Encode(preview)
	}
}

func importLogHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		limit := 50
		if s := r.URL.Query().Get("limit"); s != "" {
			if n, err := strconv.Atoi(s); err == nil && n > 0 {
				limit = n
			}
		}
		rows, err := storage.ListImportLog(db, limit)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(rows)
	}
}

func parseSummaryCriteria(r *http.Request) storage.SummaryCriteria {
	q := r.URL.Query()
	c := storage.SummaryCriteria{
		ChangedOnly:  q.Get("changed_only") == "1" || q.Get("changed_only") == "true",
		WithDecision: q.Get("with_decision") == "1" || q.Get("with_decision") == "true",
		Search:       q.Get("search"),
	}
	if n, err := strconv.Atoi(q.Get("min_place")); err == nil {
		c.MinPlace = n
	}
	if n, err := strconv.Atoi(q.Get("max_place")); err == nil {
		c.MaxPlace = n
	}
	return c
}

func summaryHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		fromID, _ := strconv.Atoi(r.URL.Query().Get("protocol_from"))
		toID, _ := strconv.Atoi(r.URL.Query().Get("protocol_to"))
		view, err := storage.BuildSummary(db, fromID, toID, parseSummaryCriteria(r))
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(view)
	}
}

func saveSummaryFilterHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireProfile(w, r, ProfileMember) {
			return
		}
		var req struct {
			Code           string                  `json:"code"`
			Criteria       storage.SummaryCriteria `json:"criteria"`
			ProtocolFromID int                     `json:"protocol_from_id"`
			ProtocolToID   int                     `json:"protocol_to_id"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "неверный ввод", http.StatusBadRequest)
			return
		}
		view, err := storage.BuildSummary(db, req.ProtocolFromID, req.ProtocolToID, req.Criteria)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		saved, err := storage.SaveSummaryFilter(db, req.Code, view)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(saved)
	}
}

func getSummaryFilterHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		saved, err := storage.GetSummaryFilter(db, r.PathValue("code"))
		if err != nil {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(saved)
	}
}

func exportSummaryHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireChairman(w, r) {
			return
		}
		var rows []storage.SummaryRow

		if code := r.URL.Query().Get("code"); code != "" {
			saved, err := storage.GetSummaryFilter(db, code)
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			rows = saved.Rows
		} else {
			fromID, _ := strconv.Atoi(r.URL.Query().Get("protocol_from"))
			toID, _ := strconv.Atoi(r.URL.Query().Get("protocol_to"))
			view, err := storage.BuildSummary(db, fromID, toID, parseSummaryCriteria(r))
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			rows = view.Rows
		}

		data, err := storage.ExportSummaryCSV(rows)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="report.csv"`)
		w.Write(data)
	}
}

const (
	ProfileSecretary   = "секретарь"
	ProfileChairman    = "председатель жюри"
	ProfileMember      = "член жюри"
	ProfileParticipant = "участник"
)

func requireChairman(w http.ResponseWriter, r *http.Request) bool {
	if normalizeProfile(r.Header.Get("X-Profile")) == ProfileChairman {
		return true
	}
	http.Error(w, "действие доступно только председателю жюри", http.StatusForbidden)
	return false
}

func appealOwnedBy(r *http.Request, db *sql.DB, appealID int) bool {
	own := strings.TrimSpace(r.Header.Get("X-Participant-Code"))
	if own == "" {
		return false
	}
	code, err := storage.GetAppealOwnerCode(db, appealID)
	if err != nil || code != own {
		return false
	}
	return true
}

func requireProfile(w http.ResponseWriter, r *http.Request, allowed ...string) bool {
	p := normalizeProfile(r.Header.Get("X-Profile"))
	for _, a := range allowed {
		if p == a {
			return true
		}
	}
	http.Error(w, "действие недоступно для профиля "+p, http.StatusForbidden)
	return false
}

type captureWriter struct {
	header http.Header
	status int
	body   bytes.Buffer
}

func (c *captureWriter) Header() http.Header {
	return c.header
}

func (c *captureWriter) WriteHeader(code int) {
	c.status = code
}

func (c *captureWriter) Write(p []byte) (int, error) {
	if c.status == 0 {
		c.status = http.StatusOK
	}
	return c.body.Write(p)
}

func idempotencyMiddleware(db *sql.DB, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		commandID := strings.TrimSpace(r.Header.Get("X-Command-Id"))
		if commandID == "" || (r.Method != http.MethodPost && r.Method != http.MethodDelete &&
			r.Method != http.MethodPut && r.Method != http.MethodPatch) {
			next.ServeHTTP(w, r)
			return
		}

		body, err := io.ReadAll(io.LimitReader(r.Body, 2<<20))
		if err != nil {
			http.Error(w, "не удалось прочитать тело запроса", http.StatusBadRequest)
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(body))

		sum := sha256.Sum256(append([]byte(r.Method+" "+r.URL.RequestURI()+"\n"), body...))
		hash := hex.EncodeToString(sum[:])

		var storedResponse, storedHash string
		var storedStatus int
		err = db.QueryRow(
			`SELECT response, COALESCE(request_hash,''), status_code FROM command_log WHERE command_id = ?`,
			commandID,
		).Scan(&storedResponse, &storedHash, &storedStatus)
		if err == nil {
			if storedHash != hash {
				http.Error(w, "код команды уже использован с другими данными", http.StatusConflict)
				return
			}
			if storedStatus == 0 {
				storedStatus = http.StatusOK
			}
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("X-Command-Replay", "1")
			w.WriteHeader(storedStatus)
			_, _ = w.Write([]byte(storedResponse))
			return
		}
		if !errors.Is(err, sql.ErrNoRows) {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		cw := &captureWriter{header: http.Header{}}
		next.ServeHTTP(cw, r)

		status := cw.status
		if status == 0 {
			status = http.StatusOK
		}
		profile := normalizeProfile(r.Header.Get("X-Profile"))

		if status >= 200 && status < 300 {
			_, _ = db.Exec(
				`INSERT OR IGNORE INTO command_log
				     (command_id, response, created_at, command_type, request_hash, status_code, profile)
				 VALUES (?, ?, strftime('%Y-%m-%dT%H:%M:%S+00:00','now'), ?, ?, ?, ?)`,
				commandID, cw.body.String(), r.Method+" "+r.URL.Path, hash, status, profile,
			)
		} else {
			_, _ = db.Exec(
				`INSERT INTO failure_log (profile, command_id, object, reason) VALUES (?, ?, ?, ?)`,
				profile, commandID, r.Method+" "+r.URL.Path, strings.TrimSpace(cw.body.String()),
			)
		}

		for k, vals := range cw.header {
			for _, v := range vals {
				w.Header().Add(k, v)
			}
		}
		w.WriteHeader(status)
		_, _ = w.Write(cw.body.Bytes())
	})
}

func diagnosticsHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		service := "ok"
		if err := db.Ping(); err != nil {
			service = "недоступна: " + err.Error()
		}

		var schemaVersion string
		_ = db.QueryRow(`SELECT version FROM schema_migrations ORDER BY version DESC LIMIT 1`).Scan(&schemaVersion)

		var lastCommandID sql.NullString
		_ = db.QueryRow(`SELECT command_id FROM command_log ORDER BY rowid DESC LIMIT 1`).Scan(&lastCommandID)

		var lastFailure sql.NullString
		_ = db.QueryRow(`SELECT reason FROM failure_log ORDER BY id DESC LIMIT 1`).Scan(&lastFailure)

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{
			"service":         service,
			"schema_version":  schemaVersion,
			"last_command_id": lastCommandID.String,
			"last_failure":    lastFailure.String,
		})
	}
}

func writeAppealError(w http.ResponseWriter, err error) {
	var stale *storage.StaleVersionError
	if errors.As(err, &stale) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusConflict)
		json.NewEncoder(w).Encode(map[string]any{
			"error":           stale.Message,
			"current_version": stale.CurrentVersion,
		})
		return
	}
	http.Error(w, err.Error(), http.StatusBadRequest)
}

func refreshAppealBaseHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireProfile(w, r, ProfileMember) {
			return
		}
		id, err := strconv.Atoi(r.PathValue("id"))
		if err != nil {
			http.Error(w, "некорректный id", http.StatusBadRequest)
			return
		}

		var req struct {
			ExpectedVersion int `json:"expected_version"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "некорректный JSON", http.StatusBadRequest)
			return
		}

		version, scoreVersion, err := storage.RefreshAppealBase(db, id, req.ExpectedVersion)
		if err != nil {
			writeAppealError(w, err)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{
			"appeal_id":          id,
			"version":            version,
			"base_score_version": scoreVersion,
		})
	}
}

func normalizeProfile(p string) string {
	switch p {
	case "", "secretary":
		return ProfileSecretary
	case "chairman":
		return ProfileChairman
	case "member":
		return ProfileMember
	case "participant":
		return ProfileParticipant
	}
	return p
}

func finalistSetsHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		sets, err := storage.ListFinalistSets(db)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(sets)
	}
}

func compareFinalistsHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		fromID, _ := strconv.Atoi(r.URL.Query().Get("from"))
		toID, _ := strconv.Atoi(r.URL.Query().Get("to"))
		diff, err := storage.CompareFinalistSets(db, fromID, toID)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(diff)
	}
}

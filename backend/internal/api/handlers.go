package api

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/gorilla/mux"
	"github.com/trace-fitness/trace/internal/agents"
	"github.com/trace-fitness/trace/internal/auth"
	redisstore "github.com/trace-fitness/trace/internal/redis"
	"github.com/trace-fitness/trace/internal/state"
)

type Handler struct {
	store     *redisstore.Store
	loop      *state.DailyLoop
	logAgent  *agents.LogAgent
	validator *auth.Validator
}

func NewHandler(
	store *redisstore.Store,
	loop *state.DailyLoop,
	logAgent *agents.LogAgent,
	validator *auth.Validator,
) *Handler {
	return &Handler{store: store, loop: loop, logAgent: logAgent, validator: validator}
}

func (h *Handler) Mount(r *mux.Router) {
	r.HandleFunc("/auth/token", h.issueToken).Methods(http.MethodPost)

	api := r.PathPrefix("/api/v1").Subrouter()
	api.Use(h.validator.Middleware)

	api.HandleFunc("/profile", h.getProfile).Methods(http.MethodGet)
	api.HandleFunc("/profile", h.upsertProfile).Methods(http.MethodPut)

	api.HandleFunc("/log", h.submitLog).Methods(http.MethodPost)
	api.HandleFunc("/log/parse", h.parseLog).Methods(http.MethodPost)
	api.HandleFunc("/log/confirm", h.confirmLog).Methods(http.MethodPost)

	// SSE endpoint: triggers the full daily loop and streams events
	api.HandleFunc("/workout/generate", h.generateWorkout).Methods(http.MethodGet)
	api.HandleFunc("/workout/today", h.getTodayPlan).Methods(http.MethodGet)

	api.HandleFunc("/graph", h.getCausalGraph).Methods(http.MethodGet)
}

// POST /auth/token  (dev-only token issue — replace with real auth in prod)
func (h *Handler) issueToken(w http.ResponseWriter, r *http.Request) {
	var body struct {
		UserID string `json:"user_id"`
		Email  string `json:"email"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.UserID == "" {
		http.Error(w, "user_id required", http.StatusBadRequest)
		return
	}
	tok, err := h.validator.IssueToken(body.UserID, body.Email, 30*24*time.Hour)
	if err != nil {
		http.Error(w, "token issue failed", http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"token": tok})
}

// GET /api/v1/profile
func (h *Handler) getProfile(w http.ResponseWriter, r *http.Request) {
	userID, _ := auth.UserIDFromContext(r.Context())
	profile, err := h.store.GetProfile(r.Context(), userID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, profile)
}

// PUT /api/v1/profile
func (h *Handler) upsertProfile(w http.ResponseWriter, r *http.Request) {
	userID, _ := auth.UserIDFromContext(r.Context())
	var p agents.UserProfile
	if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
		http.Error(w, "invalid body", http.StatusBadRequest)
		return
	}
	p.UserID = userID
	if err := h.store.SaveProfile(r.Context(), &p); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

// POST /api/v1/log/parse — step 1: NLP parse (returns structured log for confirmation)
func (h *Handler) parseLog(w http.ResponseWriter, r *http.Request) {
	userID, _ := auth.UserIDFromContext(r.Context())
	var body struct {
		Text string `json:"text"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Text == "" {
		http.Error(w, "text required", http.StatusBadRequest)
		return
	}
	log, err := h.logAgent.ParseFreeText(r.Context(), userID, body.Text)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	msg, _ := h.logAgent.ConfirmationMessage(r.Context(), log)
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"parsed_log":           log,
		"confirmation_message": msg,
	})
}

// POST /api/v1/log/confirm — step 2: user confirms → persist
func (h *Handler) confirmLog(w http.ResponseWriter, r *http.Request) {
	userID, _ := auth.UserIDFromContext(r.Context())
	var log agents.WorkoutLog
	if err := json.NewDecoder(r.Body).Decode(&log); err != nil {
		http.Error(w, "invalid body", http.StatusBadRequest)
		return
	}
	log.UserID = userID
	log.LoggedAt = time.Now()
	if err := h.store.AppendLog(r.Context(), &log); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "confirmed", "date": log.Date})
}

// POST /api/v1/log — direct structured log submission
func (h *Handler) submitLog(w http.ResponseWriter, r *http.Request) {
	userID, _ := auth.UserIDFromContext(r.Context())
	var log agents.WorkoutLog
	if err := json.NewDecoder(r.Body).Decode(&log); err != nil {
		http.Error(w, "invalid body", http.StatusBadRequest)
		return
	}
	log.UserID = userID
	log.LoggedAt = time.Now()
	if log.Date == "" {
		log.Date = time.Now().Format("2006-01-02")
	}
	if err := h.store.AppendLog(r.Context(), &log); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "logged"})
}

// GET /api/v1/workout/generate — SSE stream of the daily loop
func (h *Handler) generateWorkout(w http.ResponseWriter, r *http.Request) {
	userID, _ := auth.UserIDFromContext(r.Context())

	// SSE headers
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("Access-Control-Allow-Origin", "*")

	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming not supported", http.StatusInternalServerError)
		return
	}

	ctx := r.Context()

	// Load context from store
	graph, err := h.store.GetGraph(ctx, userID)
	if err != nil {
		sseError(w, flusher, "failed to load graph")
		return
	}
	profile, err := h.store.GetProfile(ctx, userID)
	if err != nil {
		sseError(w, flusher, "failed to load profile")
		return
	}
	recentLogs, err := h.store.GetRecentLogs(ctx, userID, 14)
	if err != nil {
		sseError(w, flusher, "failed to load logs")
		return
	}

	dc := state.BuildDailyContext(userID, profile, graph, recentLogs)

	stream := make(state.EventStream, 16)

	// Stream events to client as they arrive
	go func() {
		for ev := range stream {
			raw, _ := json.Marshal(ev)
			fmt.Fprintf(w, "data: %s\n\n", raw)
			flusher.Flush()
		}
	}()

	plan, err := h.loop.Run(ctx, dc, stream)
	close(stream)

	// Persist final plan
	if plan != nil {
		if saveErr := h.store.SavePlan(ctx, plan); saveErr != nil {
			slog.Warn("failed to save plan", "err", saveErr)
		}
		if saveErr := h.store.SaveGraph(ctx, dc.Graph); saveErr != nil {
			slog.Warn("failed to save graph", "err", saveErr)
		}
	}

	if err != nil {
		sseError(w, flusher, err.Error())
		return
	}

	// Final done event
	raw, _ := json.Marshal(map[string]string{"event": "done"})
	fmt.Fprintf(w, "data: %s\n\n", raw)
	flusher.Flush()
}

// GET /api/v1/workout/today
func (h *Handler) getTodayPlan(w http.ResponseWriter, r *http.Request) {
	userID, _ := auth.UserIDFromContext(r.Context())
	date := time.Now().Format("2006-01-02")
	plan, err := h.store.GetPlan(r.Context(), userID, date)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if plan == nil {
		http.Error(w, "no plan for today", http.StatusNotFound)
		return
	}
	writeJSON(w, http.StatusOK, plan)
}

// GET /api/v1/graph
func (h *Handler) getCausalGraph(w http.ResponseWriter, r *http.Request) {
	userID, _ := auth.UserIDFromContext(r.Context())
	g, err := h.store.GetGraph(r.Context(), userID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, g)
}

func sseError(w http.ResponseWriter, f http.Flusher, msg string) {
	raw, _ := json.Marshal(map[string]string{"error": msg})
	fmt.Fprintf(w, "data: %s\n\n", raw)
	f.Flush()
}

func writeJSON(w http.ResponseWriter, code int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

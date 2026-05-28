package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gorilla/mux"
	"github.com/joho/godotenv"
	"github.com/rs/cors"
	"google.golang.org/genai"

	"github.com/trace-fitness/trace/internal/agents"
	"github.com/trace-fitness/trace/internal/api"
	"github.com/trace-fitness/trace/internal/auth"
	"github.com/trace-fitness/trace/internal/mcp"
	redisstore "github.com/trace-fitness/trace/internal/redis"
	"github.com/trace-fitness/trace/internal/state"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo})))

	// Load .env file
	_ = godotenv.Load()

	// ── Config from environment ──────────────────────────────────────────────
	jwtSecret := mustEnv("JWT_SECRET")
	geminiKey := mustEnv("GEMINI_API_KEY")
	redisAddr := getEnv("REDIS_ADDR", "localhost:6379")
	redisPass := getEnv("REDIS_PASSWORD", "")
	port := getEnv("PORT", "8080")

	// ── Redis store ──────────────────────────────────────────────────────────
	store, err := redisstore.New(redisAddr, redisPass, 0)
	if err != nil {
		slog.Error("redis init failed", "err", err)
		os.Exit(1)
	}
	slog.Info("redis connected", "addr", redisAddr)

	// ── Gemini client ────────────────────────────────────────────────────────
	ctx := context.Background()
	geminiClient, err := genai.NewClient(ctx, &genai.ClientConfig{
		APIKey:  geminiKey,
		Backend: genai.BackendGeminiAPI,
	})
	if err != nil {
		slog.Error("gemini init failed", "err", err)
		os.Exit(1)
	}

	// ── Agent wiring ─────────────────────────────────────────────────────────
	twinAgent := agents.NewTwinAgent()
	moeGate := agents.NewMoEGateAgent(geminiClient)
	injuryAgent := agents.NewInjuryAgent()
	recoveryAgent := agents.NewRecoveryAgent()
	strengthAgent := agents.NewStrengthAgent()
	coachAgent := agents.NewCoachAgent(geminiClient)
	logAgent := agents.NewLogAgent(geminiClient)

	// ── Daily Loop ────────────────────────────────────────────────────────────
	dailyLoop := state.NewDailyLoop(twinAgent, moeGate, injuryAgent, recoveryAgent, strengthAgent, coachAgent)

	// ── Auth ──────────────────────────────────────────────────────────────────
	validator := auth.NewValidator(jwtSecret)

	// ── MCP Server ────────────────────────────────────────────────────────────
	mcpRegistry := mcp.NewRegistry(store)
	mcpServer := mcp.NewServer(mcpRegistry, validator)

	// ── HTTP Router ───────────────────────────────────────────────────────────
	r := mux.NewRouter()
	r.HandleFunc("/health", func(w http.ResponseWriter, _ *http.Request) {
		w.Write([]byte(`{"status":"ok"}`))
	}).Methods(http.MethodGet)

	apiHandler := api.NewHandler(store, dailyLoop, logAgent, validator)
	apiHandler.Mount(r)
	mcpServer.Mount(r)

	c := cors.New(cors.Options{
		AllowedOrigins:   []string{"*"},
		AllowedMethods:   []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Authorization", "Content-Type"},
		AllowCredentials: false,
	})

	srv := &http.Server{
		Addr:         ":" + port,
		Handler:      c.Handler(r),
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 120 * time.Second, // longer for SSE
		IdleTimeout:  60 * time.Second,
	}

	// ── Graceful shutdown ─────────────────────────────────────────────────────
	go func() {
		slog.Info("TRACE server starting", "port", port)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			slog.Error("server error", "err", err)
			os.Exit(1)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	slog.Info("shutting down…")
	shutCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutCtx)
}

func mustEnv(key string) string {
	v := os.Getenv(key)
	if v == "" {
		slog.Error("required env var missing", "key", key)
		os.Exit(1)
	}
	return v
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

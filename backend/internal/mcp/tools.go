package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/trace-fitness/trace/internal/agents"
	"github.com/trace-fitness/trace/internal/causal"
	redisstore "github.com/trace-fitness/trace/internal/redis"
)

// Tool is a callable MCP tool with a name, description, and handler.
type Tool struct {
	Name        string                 `json:"name"`
	Description string                 `json:"description"`
	InputSchema map[string]interface{} `json:"inputSchema"`
	Handler     func(ctx context.Context, userID string, params map[string]interface{}) (interface{}, error)
}

// Registry holds all 13 MCP tools.
type Registry struct {
	store *redisstore.Store
	tools map[string]*Tool
}

func NewRegistry(store *redisstore.Store) *Registry {
	r := &Registry{store: store, tools: map[string]*Tool{}}
	r.register()
	return r
}

func (r *Registry) Get(name string) (*Tool, bool) {
	t, ok := r.tools[name]
	return t, ok
}

func (r *Registry) List() []*Tool {
	var out []*Tool
	for _, t := range r.tools {
		out = append(out, t)
	}
	return out
}

func (r *Registry) register() {
	// 1. get_causal_graph
	r.add(&Tool{
		Name:        "get_causal_graph",
		Description: "Retrieve the Personal Causal Graph for the authenticated user.",
		InputSchema: jsonSchema(map[string]string{}),
		Handler: func(ctx context.Context, userID string, _ map[string]interface{}) (interface{}, error) {
			return r.store.GetGraph(ctx, userID)
		},
	})

	// 2. update_causal_graph
	r.add(&Tool{
		Name:        "update_causal_graph",
		Description: "Add or update a causal edge in the user's graph.",
		InputSchema: jsonSchema(map[string]string{
			"from_node_id": "string", "to_node_id": "string",
			"direction": "string", "confidence_delta": "number", "evidence_log": "string",
		}),
		Handler: func(ctx context.Context, userID string, p map[string]interface{}) (interface{}, error) {
			g, err := r.store.GetGraph(ctx, userID)
			if err != nil {
				return nil, err
			}
			dir := causal.EdgeDirection(str(p, "direction"))
			g.UpsertEdge(str(p, "from_node_id"), str(p, "to_node_id"), dir, num(p, "confidence_delta"), str(p, "evidence_log"))
			return g, r.store.SaveGraph(ctx, g)
		},
	})

	// 3. get_exercise_library
	r.add(&Tool{
		Name:        "get_exercise_library",
		Description: "Return the full exercise library with metadata.",
		InputSchema: jsonSchema(map[string]string{}),
		Handler: func(ctx context.Context, _ string, _ map[string]interface{}) (interface{}, error) {
			return agents.NewStrengthAgent().Library(), nil
		},
	})

	// 4. get_user_profile
	r.add(&Tool{
		Name:        "get_user_profile",
		Description: "Retrieve the user's fitness profile.",
		InputSchema: jsonSchema(map[string]string{}),
		Handler: func(ctx context.Context, userID string, _ map[string]interface{}) (interface{}, error) {
			return r.store.GetProfile(ctx, userID)
		},
	})

	// 5. update_user_profile
	r.add(&Tool{
		Name:        "update_user_profile",
		Description: "Update fields on the user's fitness profile.",
		InputSchema: jsonSchema(map[string]string{"profile_json": "string"}),
		Handler: func(ctx context.Context, userID string, p map[string]interface{}) (interface{}, error) {
			existing, err := r.store.GetProfile(ctx, userID)
			if err != nil {
				return nil, err
			}
			raw, _ := json.Marshal(p)
			var updates agents.UserProfile
			_ = json.Unmarshal(raw, &updates)
			mergeProfile(existing, &updates)
			existing.UserID = userID
			return existing, r.store.SaveProfile(ctx, existing)
		},
	})

	// 6. log_workout
	r.add(&Tool{
		Name:        "log_workout",
		Description: "Append a WorkoutLog for the user.",
		InputSchema: jsonSchema(map[string]string{"log_json": "string"}),
		Handler: func(ctx context.Context, userID string, p map[string]interface{}) (interface{}, error) {
			raw, _ := json.Marshal(p)
			var log agents.WorkoutLog
			if err := json.Unmarshal(raw, &log); err != nil {
				return nil, fmt.Errorf("invalid log payload: %w", err)
			}
			log.UserID = userID
			log.LoggedAt = time.Now()
			if log.Date == "" {
				log.Date = time.Now().Format("2006-01-02")
			}
			return map[string]string{"status": "logged", "date": log.Date}, r.store.AppendLog(ctx, &log)
		},
	})

	// 7. get_workout_logs
	r.add(&Tool{
		Name:        "get_workout_logs",
		Description: "Retrieve recent workout logs for the user.",
		InputSchema: jsonSchema(map[string]string{"limit": "number"}),
		Handler: func(ctx context.Context, userID string, p map[string]interface{}) (interface{}, error) {
			limit := int(num(p, "limit"))
			if limit <= 0 {
				limit = 14
			}
			return r.store.GetRecentLogs(ctx, userID, limit)
		},
	})

	// 8. get_workout_plan
	r.add(&Tool{
		Name:        "get_workout_plan",
		Description: "Retrieve the generated workout plan for a specific date.",
		InputSchema: jsonSchema(map[string]string{"date": "string"}),
		Handler: func(ctx context.Context, userID string, p map[string]interface{}) (interface{}, error) {
			date := str(p, "date")
			if date == "" {
				date = time.Now().Format("2006-01-02")
			}
			plan, err := r.store.GetPlan(ctx, userID, date)
			if err != nil {
				return nil, err
			}
			if plan == nil {
				return nil, fmt.Errorf("no plan found for %s", date)
			}
			return plan, nil
		},
	})

	// 9. create_workout_plan (stores a pre-built plan)
	r.add(&Tool{
		Name:        "create_workout_plan",
		Description: "Persist a workout plan (used internally by the daily loop).",
		InputSchema: jsonSchema(map[string]string{"plan_json": "string"}),
		Handler: func(ctx context.Context, userID string, p map[string]interface{}) (interface{}, error) {
			raw, _ := json.Marshal(p)
			var plan agents.WorkoutPlan
			if err := json.Unmarshal(raw, &plan); err != nil {
				return nil, err
			}
			plan.UserID = userID
			return map[string]string{"status": "saved"}, r.store.SavePlan(ctx, &plan)
		},
	})

	// 10. get_pain_signals
	r.add(&Tool{
		Name:        "get_pain_signals",
		Description: "Return pain signals from the user's most recent workout log.",
		InputSchema: jsonSchema(map[string]string{}),
		Handler: func(ctx context.Context, userID string, _ map[string]interface{}) (interface{}, error) {
			logs, err := r.store.GetRecentLogs(ctx, userID, 1)
			if err != nil || len(logs) == 0 {
				return []agents.PainSignal{}, err
			}
			return logs[0].PainSignals, nil
		},
	})

	// 11. update_pain_signals
	r.add(&Tool{
		Name:        "update_pain_signals",
		Description: "Append pain signals to the latest workout log.",
		InputSchema: jsonSchema(map[string]string{"pain_signals": "array"}),
		Handler: func(ctx context.Context, userID string, p map[string]interface{}) (interface{}, error) {
			raw, _ := json.Marshal(p["pain_signals"])
			var signals []agents.PainSignal
			if err := json.Unmarshal(raw, &signals); err != nil {
				return nil, err
			}
			logs, err := r.store.GetRecentLogs(ctx, userID, 1)
			if err != nil || len(logs) == 0 {
				return nil, fmt.Errorf("no recent log to update")
			}
			logs[0].PainSignals = append(logs[0].PainSignals, signals...)
			return map[string]int{"total_signals": len(logs[0].PainSignals)}, r.store.AppendLog(ctx, logs[0])
		},
	})

	// 12. get_recovery_status
	r.add(&Tool{
		Name:        "get_recovery_status",
		Description: "Compute and return the user's current recovery status from their latest data.",
		InputSchema: jsonSchema(map[string]string{}),
		Handler: func(ctx context.Context, userID string, _ map[string]interface{}) (interface{}, error) {
			logs, err := r.store.GetRecentLogs(ctx, userID, 1)
			if err != nil {
				return nil, err
			}
			graph, err := r.store.GetGraph(ctx, userID)
			if err != nil {
				return nil, err
			}
			profile, err := r.store.GetProfile(ctx, userID)
			if err != nil {
				return nil, err
			}
			latestLog := &agents.WorkoutLog{UserID: userID, RPE: 7, StressToday: 5, SleepHours: 7}
			if len(logs) > 0 {
				latestLog = logs[0]
			}
			dc := &agents.DailyContext{
				UserID: userID, Profile: profile, Graph: graph,
				LatestLog: latestLog,
			}
			status := agents.NewRecoveryAgent().AssessRecovery(dc)
			return status, nil
		},
	})

	// 13. veto_exercise
	r.add(&Tool{
		Name:        "veto_exercise",
		Description: "Manually veto an exercise in today's plan and log the reason.",
		InputSchema: jsonSchema(map[string]string{
			"exercise_id": "string", "reason": "string", "replacement": "string",
		}),
		Handler: func(ctx context.Context, userID string, p map[string]interface{}) (interface{}, error) {
			date := time.Now().Format("2006-01-02")
			plan, err := r.store.GetPlan(ctx, userID, date)
			if err != nil || plan == nil {
				return nil, fmt.Errorf("no plan for today to veto from")
			}
			exID := str(p, "exercise_id")
			for i := range plan.Exercises {
				if plan.Exercises[i].ID == exID {
					plan.Exercises[i].IsVetoed = true
					plan.Exercises[i].VetoReason = str(p, "reason")
					plan.Exercises[i].Replacement = str(p, "replacement")
					if r := str(p, "replacement"); r != "" {
						plan.Exercises[i].Name = r
					}
					return map[string]string{"status": "vetoed", "exercise_id": exID}, r.store.SavePlan(ctx, plan)
				}
			}
			return nil, fmt.Errorf("exercise %s not found in today's plan", exID)
		},
	})
}

func (r *Registry) add(t *Tool) { r.tools[t.Name] = t }

// ── param helpers ─────────────────────────────────────────────────────────────

func str(p map[string]interface{}, k string) string {
	if v, ok := p[k]; ok {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return ""
}

func num(p map[string]interface{}, k string) float64 {
	if v, ok := p[k]; ok {
		switch n := v.(type) {
		case float64:
			return n
		case int:
			return float64(n)
		}
	}
	return 0
}

func jsonSchema(fields map[string]string) map[string]interface{} {
	props := map[string]interface{}{}
	for k, t := range fields {
		props[k] = map[string]string{"type": t}
	}
	return map[string]interface{}{"type": "object", "properties": props}
}

func mergeProfile(dst, src *agents.UserProfile) {
	if src.Name != "" {
		dst.Name = src.Name
	}
	if src.Age > 0 {
		dst.Age = src.Age
	}
	if src.WeightKg > 0 {
		dst.WeightKg = src.WeightKg
	}
	if src.HeightCm > 0 {
		dst.HeightCm = src.HeightCm
	}
	if src.PrimaryGoal != "" {
		dst.PrimaryGoal = src.PrimaryGoal
	}
	if src.TrainingDaysPerWeek > 0 {
		dst.TrainingDaysPerWeek = src.TrainingDaysPerWeek
	}
	if len(src.KnownInjuries) > 0 {
		dst.KnownInjuries = src.KnownInjuries
	}
	if len(src.EquipmentAccess) > 0 {
		dst.EquipmentAccess = src.EquipmentAccess
	}
}

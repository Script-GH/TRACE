package agents

import (
	"time"

	"github.com/trace-fitness/trace/internal/causal"
)

// ── Workout Log ──────────────────────────────────────────────────────────────

type PainSignal struct {
	BodyPart  string  `json:"body_part"`
	Intensity float64 `json:"intensity"` // 0–10
	Type      string  `json:"type"`      // "sharp" | "dull" | "ache"
}

type ExerciseLog struct {
	Name       string      `json:"name"`
	Sets       []SetLog    `json:"sets"`
	PainSignal *PainSignal `json:"pain_signal,omitempty"`
}

type SetLog struct {
	Reps   int     `json:"reps"`
	Weight float64 `json:"weight_kg"`
}

type WorkoutLog struct {
	UserID      string        `json:"user_id"`
	Date        string        `json:"date"`
	Exercises   []ExerciseLog `json:"exercises"`
	RPE         float64       `json:"rpe"`          // 1–10
	PainSignals []PainSignal  `json:"pain_signals"`
	StressToday float64       `json:"stress_today"` // 1–10
	SleepHours  float64       `json:"sleep_hours"`
	HRV         float64       `json:"hrv"`
	Notes       string        `json:"notes"`
	LoggedAt    time.Time     `json:"logged_at"`
}

// ── Workout Plan ─────────────────────────────────────────────────────────────

type ExerciseItem struct {
	ID           string  `json:"id"`
	Name         string  `json:"name"`
	Sets         int     `json:"sets"`
	Reps         string  `json:"reps"`
	WeightNote   string  `json:"weight_note"`
	RestSeconds  int     `json:"rest_seconds"`
	CausalReason string  `json:"causal_reason"`
	InjuryWatch  string  `json:"injury_watch"`
	IsVetoed     bool    `json:"is_vetoed"`
	VetoReason   string  `json:"veto_reason,omitempty"`
	Replacement  string  `json:"replacement,omitempty"`
}

type WorkoutPlan struct {
	UserID      string         `json:"user_id"`
	Date        string         `json:"date"`
	Session     string         `json:"session"` // e.g. "Upper – Hypertrophy"
	Focus       string         `json:"focus"`
	Exercises   []ExerciseItem `json:"exercises"`
	CoachNote   string         `json:"coach_note"`
	GeneratedAt time.Time      `json:"generated_at"`
}

// ── User Profile ─────────────────────────────────────────────────────────────

type UserProfile struct {
	UserID           string    `json:"user_id"`
	Name             string    `json:"name"`
	Age              int       `json:"age"`
	WeightKg         float64   `json:"weight_kg"`
	HeightCm         float64   `json:"height_cm"`
	TrainingAge      int       `json:"training_age_years"`
	PrimaryGoal      string    `json:"primary_goal"` // "strength" | "hypertrophy" | "endurance" | "fat_loss"
	TrainingDaysPerWeek int    `json:"training_days_per_week"`
	KnownInjuries    []string  `json:"known_injuries"`
	EquipmentAccess  []string  `json:"equipment_access"`
	UpdatedAt        time.Time `json:"updated_at"`
}

// ── MoE Agent Weights ────────────────────────────────────────────────────────

type AgentWeights struct {
	InjuryAgent   float64 `json:"injury_agent"`
	RecoveryAgent float64 `json:"recovery_agent"`
	StrengthAgent float64 `json:"strength_agent"`
	CardioAgent   float64 `json:"cardio_agent"`
	CoachAgent    float64 `json:"coach_agent"`
}

// ── Veto Decision ────────────────────────────────────────────────────────────

type VetoDecision struct {
	AgentName    string `json:"agent_name"`
	ExerciseID   string `json:"exercise_id"`
	ExerciseName string `json:"exercise_name"`
	Reason       string `json:"reason"`
	Replacement  string `json:"replacement"`
}

// ── Daily Loop Context ───────────────────────────────────────────────────────

type DailyContext struct {
	UserID      string
	Profile     *UserProfile
	Graph       *causal.CausalGraph
	RecentLogs  []*WorkoutLog
	LatestLog   *WorkoutLog
	Weights     *AgentWeights
	Vetos       []VetoDecision
	DraftPlan   *WorkoutPlan
	FinalPlan   *WorkoutPlan
}

package agents

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
)

// StrengthAgent synthesizes the initial draft workout plan using the causal
// graph and user profile. It does not call Gemini — it uses deterministic
// periodization rules seeded by graph-derived readiness.
type StrengthAgent struct {
	library ExerciseLibrary
}

type ExerciseEntry struct {
	ID           string
	Name         string
	Category     string // "squat" | "hinge" | "push" | "pull" | "carry" | "core"
	MuscleGroups []string
	DefaultSets  int
	DefaultReps  string
	RestSeconds  int
}

type ExerciseLibrary []ExerciseEntry

func NewStrengthAgent() *StrengthAgent {
	return &StrengthAgent{library: defaultLibrary()}
}

func (a *StrengthAgent) Library() ExerciseLibrary { return a.library }

func (a *StrengthAgent) SynthesizeDraftPlan(ctx context.Context, dc *DailyContext) (*WorkoutPlan, error) {
	profile := dc.Profile
	weights := dc.Weights

	sessionType := resolveSessionType(dc)
	exercises := a.selectExercises(sessionType, profile.PrimaryGoal, weights)

	plan := &WorkoutPlan{
		UserID:      dc.UserID,
		Date:        time.Now().Format("2006-01-02"),
		Session:     sessionType,
		Focus:       fmt.Sprintf("%s — %s", profile.PrimaryGoal, sessionType),
		GeneratedAt: time.Now(),
	}

	for _, ex := range exercises {
		sets, reps := adjustForGoal(ex, profile.PrimaryGoal)
		plan.Exercises = append(plan.Exercises, ExerciseItem{
			ID:          uuid.NewString()[:8],
			Name:        ex.Name,
			Sets:        sets,
			Reps:        reps,
			WeightNote:  "Based on recent RPE; auto-adjust as needed",
			RestSeconds: ex.RestSeconds,
		})
	}

	return plan, nil
}

func resolveSessionType(dc *DailyContext) string {
	logs := dc.RecentLogs
	if len(logs) == 0 {
		return "Full Body — Strength"
	}
	last := logs[len(logs)-1]

	// Simple alternation: count upper vs lower exercises in last session
	upperCount, lowerCount := 0, 0
	lowerKeywords := map[string]bool{"squat": true, "deadlift": true, "leg": true, "lunge": true, "hip": true}
	for _, ex := range last.Exercises {
		name := normalizeExName(ex.Name)
		for kw := range lowerKeywords {
			if contains(name, kw) {
				lowerCount++
			}
		}
		upperCount++
	}
	upperCount -= lowerCount
	if lowerCount > upperCount {
		return "Upper Body — Hypertrophy"
	}
	return "Lower Body — Strength"
}

func (a *StrengthAgent) selectExercises(sessionType, goal string, weights *AgentWeights) []ExerciseEntry {
	var pool []ExerciseEntry
	for _, e := range a.library {
		pool = append(pool, e)
	}

	var selected []ExerciseEntry
	categories := sessionCategories(sessionType)
	seen := map[string]bool{}

	for _, cat := range categories {
		for _, ex := range pool {
			if ex.Category == cat && !seen[ex.ID] {
				selected = append(selected, ex)
				seen[ex.ID] = true
				break
			}
		}
	}

	// If cardio weight high, add cardio finisher
	if weights.CardioAgent > 0.7 && len(selected) < 7 {
		selected = append(selected, ExerciseEntry{
			ID: "cardio_finisher", Name: "Assault Bike or Row Ergometer",
			Category: "cardio", DefaultSets: 1, DefaultReps: "10 min Zone 2", RestSeconds: 0,
		})
	}

	return selected
}

func sessionCategories(sessionType string) []string {
	if contains(sessionType, "upper") {
		return []string{"push", "pull", "push", "pull", "core"}
	}
	if contains(sessionType, "lower") {
		return []string{"squat", "hinge", "squat", "hinge", "carry"}
	}
	return []string{"squat", "push", "hinge", "pull", "core"}
}

func adjustForGoal(ex ExerciseEntry, goal string) (int, string) {
	switch goal {
	case "strength":
		return 5, "3–5 (heavy)"
	case "hypertrophy":
		return ex.DefaultSets + 1, "8–12"
	case "endurance":
		return 3, "15–20"
	case "fat_loss":
		return 4, "12–15 (minimal rest)"
	default:
		return ex.DefaultSets, ex.DefaultReps
	}
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && (s == sub || len(s) > 0 && searchStr(s, sub))
}

func searchStr(s, sub string) bool {
	for i := 0; i <= len(s)-len(sub); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

func defaultLibrary() ExerciseLibrary {
	return ExerciseLibrary{
		{ID: "squat1", Name: "Back Squat", Category: "squat", MuscleGroups: []string{"quads", "glutes"}, DefaultSets: 4, DefaultReps: "5", RestSeconds: 180},
		{ID: "squat2", Name: "Front Squat", Category: "squat", MuscleGroups: []string{"quads"}, DefaultSets: 3, DefaultReps: "6", RestSeconds: 150},
		{ID: "squat3", Name: "Goblet Squat", Category: "squat", MuscleGroups: []string{"quads", "core"}, DefaultSets: 3, DefaultReps: "10", RestSeconds: 90},
		{ID: "hinge1", Name: "Conventional Deadlift", Category: "hinge", MuscleGroups: []string{"hamstrings", "glutes", "back"}, DefaultSets: 4, DefaultReps: "4", RestSeconds: 240},
		{ID: "hinge2", Name: "Romanian Deadlift", Category: "hinge", MuscleGroups: []string{"hamstrings"}, DefaultSets: 3, DefaultReps: "8", RestSeconds: 120},
		{ID: "hinge3", Name: "Hip Thrust", Category: "hinge", MuscleGroups: []string{"glutes"}, DefaultSets: 3, DefaultReps: "10", RestSeconds: 90},
		{ID: "push1", Name: "Bench Press", Category: "push", MuscleGroups: []string{"chest", "triceps"}, DefaultSets: 4, DefaultReps: "5", RestSeconds: 180},
		{ID: "push2", Name: "Overhead Press", Category: "push", MuscleGroups: []string{"shoulders", "triceps"}, DefaultSets: 3, DefaultReps: "8", RestSeconds: 120},
		{ID: "push3", Name: "Incline DB Press", Category: "push", MuscleGroups: []string{"upper chest"}, DefaultSets: 3, DefaultReps: "10", RestSeconds: 90},
		{ID: "pull1", Name: "Barbell Row", Category: "pull", MuscleGroups: []string{"lats", "rhomboids"}, DefaultSets: 4, DefaultReps: "6", RestSeconds: 150},
		{ID: "pull2", Name: "Pull-up", Category: "pull", MuscleGroups: []string{"lats", "biceps"}, DefaultSets: 3, DefaultReps: "AMRAP", RestSeconds: 120},
		{ID: "pull3", Name: "Cable Row", Category: "pull", MuscleGroups: []string{"mid-back"}, DefaultSets: 3, DefaultReps: "12", RestSeconds: 90},
		{ID: "core1", Name: "Plank", Category: "core", MuscleGroups: []string{"core"}, DefaultSets: 3, DefaultReps: "45 sec", RestSeconds: 60},
		{ID: "carry1", Name: "Farmer's Carry", Category: "carry", MuscleGroups: []string{"traps", "core", "grip"}, DefaultSets: 3, DefaultReps: "40m", RestSeconds: 90},
	}
}

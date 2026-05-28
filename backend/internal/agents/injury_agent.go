package agents

import (
	"context"
	"fmt"
	"strings"

	"github.com/trace-fitness/trace/internal/causal"
)

// InjuryAgent holds VETO power. It scans the causal graph for confirmed-hazardous
// edges and removes exercises that would activate those edges.
type InjuryAgent struct {
	exercisePainMap map[string][]string // exercise name → pain node IDs it loads
}

func NewInjuryAgent() *InjuryAgent {
	return &InjuryAgent{
		exercisePainMap: buildExercisePainMap(),
	}
}

// EvaluateAndVeto modifies the draft plan in-place, replacing vetoed exercises.
func (a *InjuryAgent) EvaluateAndVeto(ctx context.Context, dc *DailyContext) []VetoDecision {
	graph := dc.Graph
	plan := dc.DraftPlan
	var decisions []VetoDecision

	for i := range plan.Exercises {
		ex := &plan.Exercises[i]
		painNodes := a.exercisePainMap[normalizeExName(ex.Name)]

		for _, painNodeID := range painNodes {
			hazardous := graph.HazardousEdgesTo(painNodeID)
			if len(hazardous) == 0 {
				continue
			}

			// VETO
			reason := buildInjuryVetoReason(hazardous, painNodeID)
			replacement := safeReplacement(ex.Name, painNodeID)

			v := VetoDecision{
				AgentName:    "InjuryAgent",
				ExerciseID:   ex.ID,
				ExerciseName: ex.Name,
				Reason:       reason,
				Replacement:  replacement,
			}
			decisions = append(decisions, v)

			ex.IsVetoed = true
			ex.VetoReason = reason
			ex.Replacement = replacement
			ex.Name = replacement
			ex.CausalReason = fmt.Sprintf("Replacing %s due to confirmed causal injury pattern. %s", ex.Name, reason)
			ex.InjuryWatch = "Monitor for any discomfort during this safer alternative."
			break
		}
	}

	return decisions
}

func buildInjuryVetoReason(edges []*causal.CausalEdge, painNodeID string) string {
	parts := []string{}
	for _, e := range edges {
		parts = append(parts, fmt.Sprintf("%s→%s (conf:%.2f, n=%d)", e.FromNodeID, e.ToNodeID, e.Confidence, e.SampleCount))
	}
	return fmt.Sprintf("Causal graph shows %d confirmed hazardous pattern(s) linking to %s: %s",
		len(edges), painNodeID, strings.Join(parts, "; "))
}

func safeReplacement(exerciseName, painNodeID string) string {
	replacements := map[string]map[string]string{
		"knee_pain": {
			"squat":           "Leg Press",
			"back squat":      "Leg Press",
			"front squat":     "Goblet Squat (shallow)",
			"leg press":       "Seated Leg Extension (light)",
			"lunge":           "Step-up (low box)",
			"bulgarian split": "Hip Hinge (RDL)",
		},
		"lower_back_pain": {
			"deadlift":             "Trap Bar Deadlift",
			"conventional deadlift":"Hip Thrust",
			"romanian deadlift":    "Cable Pull-through",
			"barbell row":          "Chest-Supported Row",
			"good morning":         "Banded Hip Hinge",
		},
		"shoulder_pain": {
			"overhead press":    "Landmine Press",
			"barbell ohp":       "Landmine Press",
			"dumbbell ohp":      "Neutral-Grip Dumbbell Press",
			"bench press":       "Low-Incline DB Press",
			"flat bench":        "Low-Incline DB Press",
			"lateral raise":     "Cable Lateral Raise (light)",
			"upright row":       "Face Pull",
		},
	}

	key := normalizeExName(exerciseName)
	if m, ok := replacements[painNodeID]; ok {
		if r, ok := m[key]; ok {
			return r
		}
	}
	return exerciseName + " (reduced load)"
}

func normalizeExName(name string) string {
	return strings.ToLower(strings.TrimSpace(name))
}

func buildExercisePainMap() map[string][]string {
	return map[string][]string{
		"squat":                  {"knee_pain"},
		"back squat":             {"knee_pain", "lower_back_pain"},
		"front squat":            {"knee_pain"},
		"leg press":              {"knee_pain"},
		"lunge":                  {"knee_pain"},
		"bulgarian split squat":  {"knee_pain"},
		"deadlift":               {"lower_back_pain"},
		"conventional deadlift":  {"lower_back_pain"},
		"romanian deadlift":      {"lower_back_pain"},
		"barbell row":            {"lower_back_pain"},
		"good morning":           {"lower_back_pain"},
		"overhead press":         {"shoulder_pain"},
		"barbell ohp":            {"shoulder_pain"},
		"dumbbell ohp":           {"shoulder_pain"},
		"bench press":            {"shoulder_pain"},
		"flat bench":             {"shoulder_pain"},
		"lateral raise":          {"shoulder_pain"},
		"upright row":            {"shoulder_pain"},
	}
}

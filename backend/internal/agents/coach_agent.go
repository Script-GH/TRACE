package agents

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"google.golang.org/genai"
)

// CoachAgent uses Gemini to generate per-exercise causal reason text and
// the overall session coach note. It runs in COACH_WRITE.
type CoachAgent struct {
	client *genai.Client
	model  string
}

func NewCoachAgent(client *genai.Client) *CoachAgent {
	return &CoachAgent{client: client, model: "gemini-2.0-flash"}
}

type exerciseAnnotation struct {
	ExerciseID   string `json:"exercise_id"`
	CausalReason string `json:"causal_reason"`
	InjuryWatch  string `json:"injury_watch"`
}

type coachResponse struct {
	Exercises  []exerciseAnnotation `json:"exercises"`
	CoachNote  string               `json:"coach_note"`
	SessionFocus string             `json:"session_focus"`
}

func (a *CoachAgent) AnnotatePlan(ctx context.Context, dc *DailyContext) error {
	plan := dc.FinalPlan
	if plan == nil {
		return nil
	}

	prompt := a.buildAnnotationPrompt(dc)

	resp, err := a.client.Models.GenerateContent(ctx, a.model, genai.Text(prompt), &genai.GenerateContentConfig{
		ResponseMIMEType: "application/json",
		Temperature:      genai.Ptr[float32](0.7),
		MaxOutputTokens:  genai.Ptr[int32](1024),
	})
	if err != nil {
		// Fall back to graph-derived text rather than failing
		a.fallbackAnnotate(dc)
		return nil
	}

	var cr coachResponse
	if err := json.Unmarshal([]byte(resp.Text()), &cr); err != nil {
		a.fallbackAnnotate(dc)
		return nil
	}

	idxByID := map[string]int{}
	for i, ex := range plan.Exercises {
		idxByID[ex.ID] = i
	}
	for _, ann := range cr.Exercises {
		if i, ok := idxByID[ann.ExerciseID]; ok {
			if ann.CausalReason != "" {
				plan.Exercises[i].CausalReason = ann.CausalReason
			}
			if ann.InjuryWatch != "" {
				plan.Exercises[i].InjuryWatch = ann.InjuryWatch
			}
		}
	}
	if cr.CoachNote != "" {
		plan.CoachNote = cr.CoachNote
	}
	if cr.SessionFocus != "" {
		plan.Focus = cr.SessionFocus
	}
	return nil
}

func (a *CoachAgent) buildAnnotationPrompt(dc *DailyContext) string {
	plan := dc.FinalPlan
	profile := dc.Profile
	graph := dc.Graph

	var exerciseList strings.Builder
	for _, ex := range plan.Exercises {
		exerciseList.WriteString(fmt.Sprintf("- ID:%s  Name:%s  Sets:%d  Reps:%s\n", ex.ID, ex.Name, ex.Sets, ex.Reps))
	}

	// Summarize top positive and negative graph edges
	var posEdges, negEdges []string
	for _, e := range graph.Edges {
		line := fmt.Sprintf("%s→%s (conf:%.2f, n=%d)", e.FromNodeID, e.ToNodeID, e.Confidence, e.SampleCount)
		if e.Direction == "positive" && len(posEdges) < 5 {
			posEdges = append(posEdges, line)
		} else if e.Direction == "negative" && len(negEdges) < 5 {
			negEdges = append(negEdges, line)
		}
	}

	return fmt.Sprintf(`You are the Coach agent for TRACE fitness AI. Write plain-English, motivating explanations grounded in the user's Personal Causal Graph.

USER PROFILE:
- Goal: %s
- Training age: %d years
- Known injuries: %v
- Recent RPE: %.1f, Sleep: %.1fh, Stress: %.1f/10

CAUSAL GRAPH HIGHLIGHTS:
Positive patterns: %v
Negative patterns (hazards): %v

TODAY'S WORKOUT EXERCISES:
%s

TASK: For each exercise, write:
1. causal_reason (1–2 sentences): WHY this exercise was chosen based on their causal graph and goal. Be specific — mention the graph nodes/patterns.
2. injury_watch (1 sentence): What to watch for, referencing any negative graph edges if relevant.

Also write:
- coach_note (2–3 sentences): An overall motivating session message referencing their data.
- session_focus (4–6 words): A punchy session theme.

Output JSON only:
{"exercises":[{"exercise_id":"...","causal_reason":"...","injury_watch":"..."},...], "coach_note":"...", "session_focus":"..."}`,
		profile.PrimaryGoal, profile.TrainingAge, profile.KnownInjuries,
		dc.LatestLog.RPE, dc.LatestLog.SleepHours, dc.LatestLog.StressToday,
		posEdges, negEdges, exerciseList.String())
}

func (a *CoachAgent) fallbackAnnotate(dc *DailyContext) {
	plan := dc.FinalPlan
	for i := range plan.Exercises {
		ex := &plan.Exercises[i]
		if ex.CausalReason == "" {
			ex.CausalReason = fmt.Sprintf("Selected based on your %s goal and recent training data.", dc.Profile.PrimaryGoal)
		}
		if ex.InjuryWatch == "" {
			ex.InjuryWatch = "Listen to your body. Stop if you feel sharp pain."
		}
	}
	if plan.CoachNote == "" {
		plan.CoachNote = fmt.Sprintf("Today's session is optimized for your %s goal. Train smart.", dc.Profile.PrimaryGoal)
	}
}

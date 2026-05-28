package agents

import (
	"context"
	"encoding/json"
	"fmt"

	"google.golang.org/genai"
)

// MoEGateAgent uses Gemini to output a weight vector across the five expert agents.
type MoEGateAgent struct {
	client *genai.Client
	model  string
}

func NewMoEGateAgent(client *genai.Client) *MoEGateAgent {
	return &MoEGateAgent{client: client, model: "gemini-2.0-flash"}
}

func (a *MoEGateAgent) ComputeWeights(ctx context.Context, dc *DailyContext) (*AgentWeights, error) {
	prompt := buildGatePrompt(dc)

	resp, err := a.client.Models.GenerateContent(ctx, a.model, genai.Text(prompt), &genai.GenerateContentConfig{
		ResponseMIMEType: "application/json",
		Temperature:      genai.Ptr[float32](0.2),
		MaxOutputTokens:  genai.Ptr[int32](256),
	})
	if err != nil {
		return nil, fmt.Errorf("moe gate gemini: %w", err)
	}

	raw := resp.Text()
	var weights AgentWeights
	if err := json.Unmarshal([]byte(raw), &weights); err != nil {
		// Fallback to equal weights rather than crashing
		return equalWeights(), nil
	}
	normalizeWeights(&weights)
	return &weights, nil
}

func buildGatePrompt(dc *DailyContext) string {
	painPresent := len(dc.LatestLog.PainSignals) > 0
	rpe := dc.LatestLog.RPE
	stress := dc.LatestLog.StressToday
	sleep := dc.LatestLog.SleepHours
	goal := dc.Profile.PrimaryGoal
	injuries := dc.Profile.KnownInjuries

	return fmt.Sprintf(`You are the Mixture-of-Experts Gate for a fitness AI.
Given the user context below, output a JSON object with weights (0.0–1.0) for five expert agents.
The weights represent how much influence each agent should have on today's workout plan.
They do NOT need to sum to 1.

User context:
- Primary goal: %s
- Known injuries: %v
- Last session RPE: %.1f
- Stress today: %.1f/10
- Sleep last night: %.1f hours
- Pain signals logged: %v

Output JSON only, no prose. Schema:
{"injury_agent": float, "recovery_agent": float, "strength_agent": float, "cardio_agent": float, "coach_agent": float}

Rules:
- Raise injury_agent weight when pain_signals=true or known_injuries non-empty
- Raise recovery_agent when rpe > 8 or sleep < 6 or stress > 7
- Raise strength_agent when goal is "strength" or "hypertrophy"
- Raise cardio_agent when goal is "endurance" or "fat_loss"
- coach_agent is always >= 0.5`, goal, injuries, rpe, stress, sleep, painPresent)
}

func equalWeights() *AgentWeights {
	return &AgentWeights{
		InjuryAgent:   0.5,
		RecoveryAgent: 0.5,
		StrengthAgent: 0.5,
		CardioAgent:   0.5,
		CoachAgent:    1.0,
	}
}

func normalizeWeights(w *AgentWeights) {
	clampF := func(v float64) float64 {
		if v < 0 {
			return 0
		}
		if v > 1 {
			return 1
		}
		return v
	}
	w.InjuryAgent = clampF(w.InjuryAgent)
	w.RecoveryAgent = clampF(w.RecoveryAgent)
	w.StrengthAgent = clampF(w.StrengthAgent)
	w.CardioAgent = clampF(w.CardioAgent)
	w.CoachAgent = clampF(w.CoachAgent)
}

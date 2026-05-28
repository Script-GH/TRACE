package agents

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"google.golang.org/genai"
)

// LogAgent uses Gemini to parse a free-text workout log from the user
// into a structured WorkoutLog ready for graph ingestion.
type LogAgent struct {
	client *genai.Client
	model  string
}

func NewLogAgent(client *genai.Client) *LogAgent {
	return &LogAgent{client: client, model: "gemini-2.0-flash"}
}

// ParseFreeText takes raw user input (text or transcribed speech) and returns
// a structured WorkoutLog. It uses Gemini with JSON mode.
func (a *LogAgent) ParseFreeText(ctx context.Context, userID, rawText string) (*WorkoutLog, error) {
	prompt := fmt.Sprintf(`You are a fitness log parser. Extract a structured workout log from the user's free-form message.

User message: "%s"

Extract all information present. For any field not mentioned, use sensible defaults:
- rpe defaults to 7 if not mentioned
- stress_today defaults to 5 if not mentioned
- sleep_hours defaults to 7 if not mentioned
- pain_signals defaults to empty array
- date defaults to today

For exercises, extract sets/reps/weight if mentioned. Pain signals should include body_part, intensity (0-10), and type (sharp/dull/ache).

Output JSON only matching this schema:
{
  "date": "YYYY-MM-DD",
  "exercises": [{"name": "...", "sets": [{"reps": N, "weight_kg": N}], "pain_signal": null|{"body_part":"...","intensity":N,"type":"..."}}],
  "rpe": N,
  "pain_signals": [{"body_part": "...", "intensity": N, "type": "..."}],
  "stress_today": N,
  "sleep_hours": N,
  "hrv": N,
  "notes": "..."
}`, rawText)

	resp, err := a.client.Models.GenerateContent(ctx, a.model, genai.Text(prompt), &genai.GenerateContentConfig{
		ResponseMIMEType: "application/json",
		Temperature:      genai.Ptr[float32](0.1),
		MaxOutputTokens:  genai.Ptr[int32](1024),
	})
	if err != nil {
		return nil, fmt.Errorf("log agent gemini: %w", err)
	}

	var log WorkoutLog
	if err := json.Unmarshal([]byte(resp.Text()), &log); err != nil {
		return nil, fmt.Errorf("log agent parse: %w", err)
	}

	log.UserID = userID
	log.LoggedAt = time.Now()
	if log.Date == "" {
		log.Date = time.Now().Format("2006-01-02")
	}

	return &log, nil
}

// ConfirmationMessage generates a human-readable confirmation of what was parsed.
func (a *LogAgent) ConfirmationMessage(ctx context.Context, log *WorkoutLog) (string, error) {
	logJSON, _ := json.MarshalIndent(log, "", "  ")

	prompt := fmt.Sprintf(`You are a friendly fitness coach AI. A user's workout log was just parsed.
Write a short, warm 2–3 sentence confirmation of what was logged. Be encouraging and mention 1-2 specific details.

Parsed log:
%s

Output plain text only (no JSON, no markdown).`, string(logJSON))

	resp, err := a.client.Models.GenerateContent(ctx, a.model, genai.Text(prompt), &genai.GenerateContentConfig{
		Temperature:     genai.Ptr[float32](0.8),
		MaxOutputTokens: genai.Ptr[int32](128),
	})
	if err != nil {
		return fmt.Sprintf("Got it! Logged %d exercises for %s.", len(log.Exercises), log.Date), nil
	}
	return resp.Text(), nil
}

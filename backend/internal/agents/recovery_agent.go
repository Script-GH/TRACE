package agents

import (
	"context"
	"fmt"
)

// RecoveryAgent holds VETO power over session intensity.
// When recovery is critically low it deloads the plan or substitutes rest.
type RecoveryAgent struct{}

func NewRecoveryAgent() *RecoveryAgent { return &RecoveryAgent{} }

type RecoveryStatus struct {
	Score      float64 // 0–10
	Tier       string  // "full" | "moderate" | "low" | "critical"
	Factors    []string
}

func (a *RecoveryAgent) AssessRecovery(dc *DailyContext) RecoveryStatus {
	log := dc.LatestLog
	status := RecoveryStatus{Score: 10.0}

	var factors []string

	if log.SleepHours < 6 {
		deficit := (6 - log.SleepHours) * 1.5
		status.Score -= deficit
		factors = append(factors, fmt.Sprintf("sleep deficit %.1fh", 6-log.SleepHours))
	}
	if log.StressToday > 7 {
		status.Score -= (log.StressToday - 7) * 0.8
		factors = append(factors, fmt.Sprintf("high stress %.1f/10", log.StressToday))
	}
	if log.RPE > 8.5 {
		status.Score -= (log.RPE - 8.5) * 1.2
		factors = append(factors, fmt.Sprintf("high session RPE %.1f", log.RPE))
	}
	if log.HRV > 0 {
		recoveryEdges := dc.Graph.HazardousEdgesTo("recovery_status")
		status.Score -= float64(len(recoveryEdges)) * 0.5
		if len(recoveryEdges) > 0 {
			factors = append(factors, fmt.Sprintf("%d negative recovery graph patterns", len(recoveryEdges)))
		}
	}

	if status.Score < 0 {
		status.Score = 0
	}
	status.Factors = factors

	switch {
	case status.Score >= 7:
		status.Tier = "full"
	case status.Score >= 5:
		status.Tier = "moderate"
	case status.Score >= 3:
		status.Tier = "low"
	default:
		status.Tier = "critical"
	}

	return status
}

// EvaluateAndVeto applies recovery-based vetoes to the draft plan.
func (a *RecoveryAgent) EvaluateAndVeto(ctx context.Context, dc *DailyContext) []VetoDecision {
	status := a.AssessRecovery(dc)
	plan := dc.DraftPlan
	var decisions []VetoDecision

	switch status.Tier {
	case "full":
		// No intervention
		return nil
	case "moderate":
		// Reduce volume: drop last two exercises if plan has > 4
		if len(plan.Exercises) > 4 {
			dropped := plan.Exercises[len(plan.Exercises)-2:]
			plan.Exercises = plan.Exercises[:len(plan.Exercises)-2]
			for _, ex := range dropped {
				decisions = append(decisions, VetoDecision{
					AgentName:    "RecoveryAgent",
					ExerciseID:   ex.ID,
					ExerciseName: ex.Name,
					Reason:       fmt.Sprintf("Moderate recovery score %.1f (%v) — volume reduced", status.Score, status.Factors),
					Replacement:  "Removed",
				})
			}
		}
		plan.CoachNote = fmt.Sprintf("Recovery is moderate (%.1f/10). Volume trimmed. Keep intensity in check.", status.Score)
	case "low":
		// Keep only first 3 exercises, deload weight note
		if len(plan.Exercises) > 3 {
			dropped := plan.Exercises[3:]
			plan.Exercises = plan.Exercises[:3]
			for _, ex := range dropped {
				decisions = append(decisions, VetoDecision{
					AgentName:    "RecoveryAgent",
					ExerciseID:   ex.ID,
					ExerciseName: ex.Name,
					Reason:       fmt.Sprintf("Low recovery score %.1f — deloading session", status.Score),
					Replacement:  "Removed",
				})
			}
		}
		for i := range plan.Exercises {
			plan.Exercises[i].WeightNote = "50–60% of normal working weight (deload)"
			plan.Exercises[i].Reps = "8–10 (technique focus)"
		}
		plan.Session = plan.Session + " [DELOAD]"
		plan.CoachNote = fmt.Sprintf("Recovery score is LOW (%.1f/10). Today is a deload — move well, not heavy.", status.Score)
	case "critical":
		// VETO entire session → replace with active recovery
		original := make([]ExerciseItem, len(plan.Exercises))
		copy(original, plan.Exercises)
		for _, ex := range original {
			decisions = append(decisions, VetoDecision{
				AgentName:    "RecoveryAgent",
				ExerciseID:   ex.ID,
				ExerciseName: ex.Name,
				Reason:       fmt.Sprintf("CRITICAL recovery score %.1f — full session vetoed", status.Score),
				Replacement:  "Active Recovery",
			})
		}
		plan.Exercises = activeRecoverySession()
		plan.Session = "Active Recovery Day"
		plan.Focus = "Mobility & Blood Flow"
		plan.CoachNote = fmt.Sprintf("Recovery is CRITICAL (%.1f/10). Factors: %v. Training today would cause net harm. Active recovery only.", status.Score, status.Factors)
	}

	return decisions
}

func activeRecoverySession() []ExerciseItem {
	return []ExerciseItem{
		{ID: "ar1", Name: "Easy Walk or Cycle", Sets: 1, Reps: "20–30 min", WeightNote: "Zone 1",
			CausalReason: "Gentle movement promotes blood flow to aid tissue repair without adding stress.",
			InjuryWatch:  "Stop if any sharp pain."},
		{ID: "ar2", Name: "Foam Roll — Full Body", Sets: 1, Reps: "60s per muscle group", WeightNote: "Bodyweight",
			CausalReason: "Myofascial release reduces soreness and improves range of motion.",
			InjuryWatch:  "Avoid rolling directly over joints."},
		{ID: "ar3", Name: "Diaphragmatic Breathing (Box Breath)", Sets: 3, Reps: "4-4-4-4 × 5 rounds", WeightNote: "None",
			CausalReason: "Parasympathetic activation lowers cortisol and improves HRV recovery.",
			InjuryWatch:  "None."},
	}
}

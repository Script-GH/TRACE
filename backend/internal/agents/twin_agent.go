package agents

import (
	"context"
	"fmt"
	"time"

	"github.com/trace-fitness/trace/internal/causal"
)

// TwinAgent updates the Personal Causal Graph from a WorkoutLog.
// It runs in GRAPH_UPDATE and does not call Gemini — it's pure deterministic logic.
type TwinAgent struct{}

func NewTwinAgent() *TwinAgent { return &TwinAgent{} }

func (a *TwinAgent) UpdateGraph(ctx context.Context, graph *causal.CausalGraph, log *WorkoutLog) error {
	if log == nil {
		return nil
	}

	evidence := fmt.Sprintf("log:%s rpe:%.1f stress:%.1f sleep:%.1fh", log.Date, log.RPE, log.StressToday, log.SleepHours)

	// Sleep → Recovery
	if log.SleepHours > 0 {
		sleepNode := &causal.CausalNode{
			ID: "sleep_quality", Type: causal.NodeTypeInput,
			Label: "Sleep Quality", Value: normalizeSleep(log.SleepHours), Unit: "score/10",
		}
		graph.AddOrUpdateNode(sleepNode)

		delta := correlationDelta(log.SleepHours/8.0, 1.0) // more sleep → better recovery
		graph.UpsertEdge("sleep_quality", "recovery_status", causal.EdgePositive, delta, evidence)
	}

	// Stress → Recovery (inverse)
	if log.StressToday > 0 {
		stressNode := &causal.CausalNode{
			ID: "stress_level", Type: causal.NodeTypeInput,
			Label: "Stress Level", Value: log.StressToday, Unit: "score/10",
		}
		graph.AddOrUpdateNode(stressNode)

		delta := -correlationDelta(log.StressToday/10.0, 1.0) // high stress → worse recovery
		dir := causal.EdgeNegative
		if delta > 0 {
			dir = causal.EdgePositive
		}
		graph.UpsertEdge("stress_level", "recovery_status", dir, delta, evidence)
	}

	// HRV → Recovery
	if log.HRV > 0 {
		graph.AddOrUpdateNode(&causal.CausalNode{
			ID: "hrv", Type: causal.NodeTypeInput,
			Label: "HRV", Value: log.HRV, Unit: "ms",
		})
		delta := correlationDelta(log.HRV/70.0, 1.0)
		graph.UpsertEdge("hrv", "recovery_status", causal.EdgePositive, delta, evidence)
	}

	// RPE → Training Intensity
	graph.AddOrUpdateNode(&causal.CausalNode{
		ID: "training_intensity", Type: causal.NodeTypeMediator,
		Label: "Training Intensity", Value: log.RPE, Unit: "RPE",
	})

	// Volume node
	totalSets := 0
	for _, ex := range log.Exercises {
		totalSets += len(ex.Sets)
	}
	graph.AddOrUpdateNode(&causal.CausalNode{
		ID: "training_volume", Type: causal.NodeTypeMediator,
		Label: "Training Volume", Value: float64(totalSets), Unit: "sets",
	})

	// Pain signals → causal edges to pain output nodes
	for _, ps := range log.PainSignals {
		nodeID := painNodeID(ps.BodyPart)
		graph.AddOrUpdateNode(&causal.CausalNode{
			ID: nodeID, Type: causal.NodeTypeOutput,
			Label: ps.BodyPart + " Pain", Value: ps.Intensity, Unit: "score/10",
			LastUpdated: time.Now(),
		})

		// If pain present and intensity high, create negative causal link from volume/intensity
		if ps.Intensity > 4 {
			conf := -(ps.Intensity / 10.0)
			graph.UpsertEdge("training_intensity", nodeID, causal.EdgeNegative, conf, evidence)
			graph.UpsertEdge("training_volume", nodeID, causal.EdgeNegative, conf*0.7, evidence)
		}
	}

	// Exercise-specific strength progress edges
	for _, ex := range log.Exercises {
		outputNode := strengthNodeID(ex.Name)
		if outputNode == "" {
			continue
		}
		if len(ex.Sets) == 0 {
			continue
		}
		maxWeight := maxSetWeight(ex.Sets)
		graph.AddOrUpdateNode(&causal.CausalNode{
			ID: outputNode, Type: causal.NodeTypeOutput,
			Label: ex.Name + " Max Weight", Value: maxWeight, Unit: "kg",
			LastUpdated: time.Now(),
		})
		// Volume → strength (positive when RPE moderate)
		if log.RPE >= 6 && log.RPE <= 9 {
			graph.UpsertEdge("training_volume", outputNode, causal.EdgePositive, 0.15, evidence)
		}
	}

	return nil
}

// ── helpers ───────────────────────────────────────────────────────────────────

func normalizeSleep(hours float64) float64 {
	return (hours / 9.0) * 10.0
}

// correlationDelta returns a signed delta clamped to [-1,1].
func correlationDelta(ratio, weight float64) float64 {
	d := (ratio - 0.5) * weight
	if d > 1 {
		return 1
	}
	if d < -1 {
		return -1
	}
	return d
}

func painNodeID(bodyPart string) string {
	switch bodyPart {
	case "knee", "left knee", "right knee":
		return "knee_pain"
	case "lower back", "back":
		return "lower_back_pain"
	case "shoulder", "left shoulder", "right shoulder":
		return "shoulder_pain"
	default:
		return bodyPart + "_pain"
	}
}

func strengthNodeID(exerciseName string) string {
	switch exerciseName {
	case "Squat", "Back Squat", "Low Bar Squat":
		return "squat_1rm"
	case "Bench Press", "Flat Bench":
		return "bench_1rm"
	case "Deadlift", "Conventional Deadlift":
		return "deadlift_1rm"
	default:
		return ""
	}
}

func maxSetWeight(sets []SetLog) float64 {
	max := 0.0
	for _, s := range sets {
		if s.Weight > max {
			max = s.Weight
		}
	}
	return max
}

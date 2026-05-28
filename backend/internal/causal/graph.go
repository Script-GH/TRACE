package causal

import (
	"fmt"
	"time"
)

type NodeType string
type EdgeDirection string

const (
	NodeTypeInput    NodeType = "input"
	NodeTypeOutput   NodeType = "output"
	NodeTypeMediator NodeType = "mediator"

	EdgePositive EdgeDirection = "positive"
	EdgeNegative EdgeDirection = "negative"
)

type CausalNode struct {
	ID          string            `json:"id"`
	Type        NodeType          `json:"type"`
	Label       string            `json:"label"`
	Value       float64           `json:"value"`
	Unit        string            `json:"unit"`
	LastUpdated time.Time         `json:"last_updated"`
	Metadata    map[string]string `json:"metadata"`
}

type CausalEdge struct {
	ID           string        `json:"id"`
	FromNodeID   string        `json:"from_node_id"`
	ToNodeID     string        `json:"to_node_id"`
	Confidence   float64       `json:"confidence"` // -1.0 to 1.0; negative = harmful causal link
	Direction    EdgeDirection `json:"direction"`
	EvidenceLogs []string      `json:"evidence_logs"`
	SampleCount  int           `json:"sample_count"`
	LastUpdated  time.Time     `json:"last_updated"`
}

// IsHazardous returns true when this edge represents a confirmed harmful pattern.
func (e *CausalEdge) IsHazardous() bool {
	return e.Direction == EdgeNegative && e.Confidence > 0.7
}

type CausalGraph struct {
	UserID    string                 `json:"user_id"`
	Nodes     map[string]*CausalNode `json:"nodes"`
	Edges     []*CausalEdge          `json:"edges"`
	Version   int64                  `json:"version"`
	UpdatedAt time.Time              `json:"updated_at"`
}

func NewGraph(userID string) *CausalGraph {
	g := &CausalGraph{
		UserID:    userID,
		Nodes:     make(map[string]*CausalNode),
		Edges:     []*CausalEdge{},
		Version:   1,
		UpdatedAt: time.Now(),
	}
	g.seedDefaultNodes()
	return g
}

func (g *CausalGraph) seedDefaultNodes() {
	defaults := []CausalNode{
		{ID: "sleep_quality", Type: NodeTypeInput, Label: "Sleep Quality", Unit: "score/10"},
		{ID: "hrv", Type: NodeTypeInput, Label: "HRV", Unit: "ms"},
		{ID: "stress_level", Type: NodeTypeInput, Label: "Stress Level", Unit: "score/10"},
		{ID: "training_volume", Type: NodeTypeMediator, Label: "Training Volume", Unit: "sets"},
		{ID: "training_intensity", Type: NodeTypeMediator, Label: "Training Intensity", Unit: "RPE"},
		{ID: "recovery_status", Type: NodeTypeMediator, Label: "Recovery Status", Unit: "score/10"},
		{ID: "squat_1rm", Type: NodeTypeOutput, Label: "Squat 1RM", Unit: "kg"},
		{ID: "bench_1rm", Type: NodeTypeOutput, Label: "Bench Press 1RM", Unit: "kg"},
		{ID: "deadlift_1rm", Type: NodeTypeOutput, Label: "Deadlift 1RM", Unit: "kg"},
		{ID: "knee_pain", Type: NodeTypeOutput, Label: "Knee Pain", Unit: "score/10"},
		{ID: "lower_back_pain", Type: NodeTypeOutput, Label: "Lower Back Pain", Unit: "score/10"},
		{ID: "shoulder_pain", Type: NodeTypeOutput, Label: "Shoulder Pain", Unit: "score/10"},
	}
	for i := range defaults {
		n := defaults[i]
		n.LastUpdated = time.Now()
		if n.Metadata == nil {
			n.Metadata = map[string]string{}
		}
		g.Nodes[n.ID] = &n
	}
}

func (g *CausalGraph) AddOrUpdateNode(node *CausalNode) {
	node.LastUpdated = time.Now()
	g.Nodes[node.ID] = node
	g.Version++
	g.UpdatedAt = time.Now()
}

func (g *CausalGraph) UpsertEdge(fromID, toID string, direction EdgeDirection, confidenceDelta float64, evidenceLog string) {
	for _, e := range g.Edges {
		if e.FromNodeID == fromID && e.ToNodeID == toID {
			e.SampleCount++
			// Bayesian-lite confidence update: blend new evidence
			e.Confidence = (e.Confidence*float64(e.SampleCount-1) + confidenceDelta) / float64(e.SampleCount)
			e.Confidence = clamp(e.Confidence, -1.0, 1.0)
			if e.Confidence > 0 {
				e.Direction = EdgePositive
			} else {
				e.Direction = EdgeNegative
			}
			e.EvidenceLogs = append(e.EvidenceLogs, evidenceLog)
			e.LastUpdated = time.Now()
			g.Version++
			g.UpdatedAt = time.Now()
			return
		}
	}
	// New edge
	g.Edges = append(g.Edges, &CausalEdge{
		ID:           fmt.Sprintf("%s->%s", fromID, toID),
		FromNodeID:   fromID,
		ToNodeID:     toID,
		Confidence:   clamp(confidenceDelta, -1.0, 1.0),
		Direction:    direction,
		EvidenceLogs: []string{evidenceLog},
		SampleCount:  1,
		LastUpdated:  time.Now(),
	})
	g.Version++
	g.UpdatedAt = time.Now()
}

// HazardousEdgesTo returns all confirmed-hazardous edges pointing at the given node.
func (g *CausalGraph) HazardousEdgesTo(nodeID string) []*CausalEdge {
	var result []*CausalEdge
	for _, e := range g.Edges {
		if e.ToNodeID == nodeID && e.IsHazardous() {
			result = append(result, e)
		}
	}
	return result
}

func clamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

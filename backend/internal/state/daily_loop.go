package state

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/trace-fitness/trace/internal/agents"
	"github.com/trace-fitness/trace/internal/causal"
)

type LoopState string

const (
	StateLogComplete  LoopState = "LOG_COMPLETE"
	StateGraphUpdate  LoopState = "GRAPH_UPDATE"
	StateMoEGating    LoopState = "MOE_GATING"
	StateAgentsRun    LoopState = "AGENTS_RUN"
	StatePlanSynth    LoopState = "PLAN_SYNTH"
	StateCoachWrite   LoopState = "COACH_WRITE"
	StateWorkoutReady LoopState = "WORKOUT_READY"
	StateFailed       LoopState = "FAILED"
)

// StateEvent is emitted over SSE to the mobile client.
type StateEvent struct {
	State   LoopState   `json:"state"`
	Message string      `json:"message"`
	Payload interface{} `json:"payload,omitempty"`
	At      time.Time   `json:"at"`
}

// EventStream receives SSE events as the loop progresses.
type EventStream chan StateEvent

type DailyLoop struct {
	twinAgent     *agents.TwinAgent
	moeGate       *agents.MoEGateAgent
	injuryAgent   *agents.InjuryAgent
	recoveryAgent *agents.RecoveryAgent
	strengthAgent *agents.StrengthAgent
	coachAgent    *agents.CoachAgent
}

func NewDailyLoop(
	twin *agents.TwinAgent,
	gate *agents.MoEGateAgent,
	injury *agents.InjuryAgent,
	recovery *agents.RecoveryAgent,
	strength *agents.StrengthAgent,
	coach *agents.CoachAgent,
) *DailyLoop {
	return &DailyLoop{
		twinAgent:     twin,
		moeGate:       gate,
		injuryAgent:   injury,
		recoveryAgent: recovery,
		strengthAgent: strength,
		coachAgent:    coach,
	}
}

// Run executes the full DAILY_LOOP_PATH and streams events.
// The returned WorkoutPlan is also sent as the final WORKOUT_READY event.
func (l *DailyLoop) Run(ctx context.Context, dc *agents.DailyContext, stream EventStream) (*agents.WorkoutPlan, error) {
	emit := func(s LoopState, msg string, payload interface{}) {
		if stream == nil {
			return
		}
		select {
		case stream <- StateEvent{State: s, Message: msg, Payload: payload, At: time.Now()}:
		default:
		}
	}

	// ── LOG_COMPLETE ────────────────────────────────────────────────────────
	emit(StateLogComplete, "Workout log received, starting daily loop", nil)
	slog.Info("daily loop", "state", StateLogComplete, "user", dc.UserID)

	// ── GRAPH_UPDATE ────────────────────────────────────────────────────────
	emit(StateGraphUpdate, "TwinAgent updating Personal Causal Graph", nil)
	if err := l.twinAgent.UpdateGraph(ctx, dc.Graph, dc.LatestLog); err != nil {
		return nil, l.fail(stream, fmt.Errorf("GRAPH_UPDATE: %w", err))
	}
	slog.Info("daily loop", "state", StateGraphUpdate, "graph_version", dc.Graph.Version)

	// ── MOE_GATING ──────────────────────────────────────────────────────────
	emit(StateMoEGating, "MoEGateAgent computing expert weights via Gemini", nil)
	weights, err := l.moeGate.ComputeWeights(ctx, dc)
	if err != nil {
		slog.Warn("moe gate failed, using equal weights", "err", err)
		weights = &agents.AgentWeights{InjuryAgent: 0.5, RecoveryAgent: 0.5, StrengthAgent: 0.8, CardioAgent: 0.3, CoachAgent: 1.0}
	}
	dc.Weights = weights
	emit(StateMoEGating, "Expert weights computed", weights)

	// ── AGENTS_RUN ──────────────────────────────────────────────────────────
	emit(StateAgentsRun, "Running InjuryAgent and RecoveryAgent veto checks", nil)

	// First synthesize a draft plan (StrengthAgent)
	draft, err := l.strengthAgent.SynthesizeDraftPlan(ctx, dc)
	if err != nil {
		return nil, l.fail(stream, fmt.Errorf("PLAN_SYNTH draft: %w", err))
	}
	dc.DraftPlan = draft

	// InjuryAgent veto (always runs if weight > 0 or injuries present)
	var allVetos []agents.VetoDecision
	if weights.InjuryAgent > 0 || len(dc.Profile.KnownInjuries) > 0 {
		injuryVetos := l.injuryAgent.EvaluateAndVeto(ctx, dc)
		allVetos = append(allVetos, injuryVetos...)
		if len(injuryVetos) > 0 {
			emit(StateAgentsRun, fmt.Sprintf("InjuryAgent issued %d veto(s)", len(injuryVetos)), injuryVetos)
		}
	}

	// RecoveryAgent veto
	if weights.RecoveryAgent > 0 {
		recoveryVetos := l.recoveryAgent.EvaluateAndVeto(ctx, dc)
		allVetos = append(allVetos, recoveryVetos...)
		if len(recoveryVetos) > 0 {
			emit(StateAgentsRun, fmt.Sprintf("RecoveryAgent issued %d veto(s)", len(recoveryVetos)), recoveryVetos)
		}
	}
	dc.Vetos = allVetos

	// ── PLAN_SYNTH ──────────────────────────────────────────────────────────
	emit(StatePlanSynth, "Finalising workout plan after veto resolution", nil)
	dc.FinalPlan = dc.DraftPlan // DraftPlan was mutated in-place by veto agents
	slog.Info("daily loop", "state", StatePlanSynth, "exercises", len(dc.FinalPlan.Exercises))

	// ── COACH_WRITE ─────────────────────────────────────────────────────────
	emit(StateCoachWrite, "CoachAgent generating causal reasons via Gemini", nil)
	if err := l.coachAgent.AnnotatePlan(ctx, dc); err != nil {
		slog.Warn("coach annotation failed", "err", err)
	}

	// ── WORKOUT_READY ────────────────────────────────────────────────────────
	emit(StateWorkoutReady, "Workout plan ready", dc.FinalPlan)
	slog.Info("daily loop", "state", StateWorkoutReady, "session", dc.FinalPlan.Session)

	return dc.FinalPlan, nil
}

func (l *DailyLoop) fail(stream EventStream, err error) error {
	if stream != nil {
		select {
		case stream <- StateEvent{State: StateFailed, Message: err.Error(), At: time.Now()}:
		default:
		}
	}
	return err
}

// ── Utility: build a DailyContext from graph and logs ────────────────────────

func BuildDailyContext(
	userID string,
	profile *agents.UserProfile,
	graph *causal.CausalGraph,
	recentLogs []*agents.WorkoutLog,
) *agents.DailyContext {
	dc := &agents.DailyContext{
		UserID:     userID,
		Profile:    profile,
		Graph:      graph,
		RecentLogs: recentLogs,
	}
	if len(recentLogs) > 0 {
		dc.LatestLog = recentLogs[len(recentLogs)-1]
	} else {
		dc.LatestLog = &agents.WorkoutLog{
			UserID: userID, Date: time.Now().Format("2006-01-02"),
			RPE: 7, StressToday: 5, SleepHours: 7,
		}
	}
	return dc
}

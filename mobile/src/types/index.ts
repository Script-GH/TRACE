// ── Workout Plan ──────────────────────────────────────────────────────────────

export interface ExerciseItem {
  id: string
  name: string
  sets: number
  reps: string
  weight_note: string
  rest_seconds: number
  causal_reason: string
  injury_watch: string
  is_vetoed: boolean
  veto_reason?: string
  replacement?: string
}

export interface WorkoutPlan {
  user_id: string
  date: string
  session: string
  focus: string
  exercises: ExerciseItem[]
  coach_note: string
  generated_at: string
}

// ── Workout Log ───────────────────────────────────────────────────────────────

export interface PainSignal {
  body_part: string
  intensity: number
  type: 'sharp' | 'dull' | 'ache'
}

export interface SetLog {
  reps: number
  weight_kg: number
}

export interface ExerciseLog {
  name: string
  sets: SetLog[]
  pain_signal?: PainSignal
}

export interface WorkoutLog {
  user_id: string
  date: string
  exercises: ExerciseLog[]
  rpe: number
  pain_signals: PainSignal[]
  stress_today: number
  sleep_hours: number
  hrv: number
  notes: string
  logged_at: string
}

// ── Causal Graph ──────────────────────────────────────────────────────────────

export type NodeType = 'input' | 'output' | 'mediator'
export type EdgeDirection = 'positive' | 'negative'

export interface CausalNode {
  id: string
  type: NodeType
  label: string
  value: number
  unit: string
  last_updated: string
  metadata: Record<string, string>
}

export interface CausalEdge {
  id: string
  from_node_id: string
  to_node_id: string
  confidence: number
  direction: EdgeDirection
  evidence_logs: string[]
  sample_count: number
  last_updated: string
}

export interface CausalGraph {
  user_id: string
  nodes: Record<string, CausalNode>
  edges: CausalEdge[]
  version: number
  updated_at: string
}

// ── Daily Loop SSE Events ─────────────────────────────────────────────────────

export type LoopState =
  | 'LOG_COMPLETE'
  | 'GRAPH_UPDATE'
  | 'MOE_GATING'
  | 'AGENTS_RUN'
  | 'PLAN_SYNTH'
  | 'COACH_WRITE'
  | 'WORKOUT_READY'
  | 'FAILED'

export interface StateEvent {
  state: LoopState
  message: string
  payload?: WorkoutPlan | Record<string, unknown>
  at: string
}

// ── Auth ──────────────────────────────────────────────────────────────────────

export interface AuthToken {
  token: string
}

// ── User Profile ──────────────────────────────────────────────────────────────

export interface UserProfile {
  user_id: string
  name: string
  age: number
  weight_kg: number
  height_cm: number
  training_age_years: number
  primary_goal: 'strength' | 'hypertrophy' | 'endurance' | 'fat_loss'
  training_days_per_week: number
  known_injuries: string[]
  equipment_access: string[]
  updated_at: string
}

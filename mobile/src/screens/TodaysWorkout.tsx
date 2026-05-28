import React, { useCallback, useEffect, useRef, useState } from 'react'
import {
  ActivityIndicator,
  FlatList,
  RefreshControl,
  SafeAreaView,
  ScrollView,
  StyleSheet,
  Text,
  TouchableOpacity,
  View,
} from 'react-native'

import { ExerciseCard } from '../components/ExerciseCard'
import { getTodayPlan, streamWorkoutGeneration } from '../services/api'
import type { LoopState, StateEvent, WorkoutPlan } from '../types'

const LOOP_LABELS: Record<LoopState, string> = {
  LOG_COMPLETE: 'Log received…',
  GRAPH_UPDATE: 'Updating Causal Graph…',
  MOE_GATING: 'Weighing expert agents…',
  AGENTS_RUN: 'Running injury & recovery checks…',
  PLAN_SYNTH: 'Synthesising plan…',
  COACH_WRITE: 'Coach writing your reasons…',
  WORKOUT_READY: 'Workout ready!',
  FAILED: 'Generation failed',
}

type GenerationStatus = 'idle' | 'streaming' | 'done' | 'error'

export function TodaysWorkoutScreen() {
  const [plan, setPlan] = useState<WorkoutPlan | null>(null)
  const [status, setStatus] = useState<GenerationStatus>('idle')
  const [currentState, setCurrentState] = useState<LoopState | null>(null)
  const [errorMsg, setErrorMsg] = useState<string | null>(null)
  const abortRef = useRef<(() => void) | null>(null)

  const loadCachedPlan = useCallback(async () => {
    try {
      const p = await getTodayPlan()
      setPlan(p)
      setStatus('done')
    } catch {
      // no cached plan yet — fine
    }
  }, [])

  useEffect(() => {
    loadCachedPlan()
    return () => {
      abortRef.current?.()
    }
  }, [loadCachedPlan])

  const startGeneration = useCallback(async () => {
    abortRef.current?.()
    setStatus('streaming')
    setCurrentState(null)
    setErrorMsg(null)

    const abort = await streamWorkoutGeneration(
      (event: StateEvent) => {
        setCurrentState(event.state)
        if (event.state === 'WORKOUT_READY' && event.payload) {
          setPlan(event.payload as WorkoutPlan)
        }
      },
      (finalPlan) => {
        if (finalPlan) setPlan(finalPlan)
        setStatus('done')
        setCurrentState('WORKOUT_READY')
      },
      (err) => {
        setErrorMsg(err.message)
        setStatus('error')
      },
    )
    abortRef.current = abort
  }, [])

  return (
    <SafeAreaView style={styles.safe}>
      {/* ── Header ─────────────────────────────────────────────────────────── */}
      <View style={styles.headerBar}>
        <View>
          <Text style={styles.headerTitle}>Today's Workout</Text>
          {plan && (
            <Text style={styles.headerSub}>
              {new Date(plan.date).toLocaleDateString('en-US', {
                weekday: 'short', month: 'short', day: 'numeric',
              })}
            </Text>
          )}
        </View>
        <TouchableOpacity
          style={[styles.genButton, status === 'streaming' && styles.genButtonActive]}
          onPress={startGeneration}
          disabled={status === 'streaming'}
        >
          {status === 'streaming' ? (
            <ActivityIndicator color="#FFF" size="small" />
          ) : (
            <Text style={styles.genButtonText}>Generate</Text>
          )}
        </TouchableOpacity>
      </View>

      {/* ── Streaming status bar ────────────────────────────────────────────── */}
      {status === 'streaming' && currentState && (
        <View style={styles.statusBar}>
          <ActivityIndicator size="small" color="#0A84FF" style={{ marginRight: 8 }} />
          <Text style={styles.statusText}>{LOOP_LABELS[currentState]}</Text>
        </View>
      )}

      {status === 'error' && (
        <View style={[styles.statusBar, styles.statusError]}>
          <Text style={styles.statusText}>{errorMsg ?? 'Unknown error'}</Text>
        </View>
      )}

      {/* ── Plan display ────────────────────────────────────────────────────── */}
      {plan ? (
        <FlatList
          data={plan.exercises}
          keyExtractor={(ex) => ex.id}
          ListHeaderComponent={
            <PlanHeader plan={plan} />
          }
          renderItem={({ item, index }) => (
            <ExerciseCard exercise={item} index={index} />
          )}
          refreshControl={
            <RefreshControl
              refreshing={status === 'streaming'}
              onRefresh={startGeneration}
              tintColor="#0A84FF"
            />
          }
          contentContainerStyle={styles.listContent}
          showsVerticalScrollIndicator={false}
        />
      ) : (
        <EmptyState onGenerate={startGeneration} loading={status === 'streaming'} />
      )}
    </SafeAreaView>
  )
}

function PlanHeader({ plan }: { plan: WorkoutPlan }) {
  return (
    <View style={styles.planHeader}>
      <View style={styles.sessionPill}>
        <Text style={styles.sessionPillText}>{plan.session}</Text>
      </View>
      {plan.coach_note ? (
        <View style={styles.coachNoteCard}>
          <Text style={styles.coachNoteLabel}>Coach</Text>
          <Text style={styles.coachNoteText}>{plan.coach_note}</Text>
        </View>
      ) : null}
      <Text style={styles.exerciseCountLabel}>
        {plan.exercises.length} exercise{plan.exercises.length !== 1 ? 's' : ''}
      </Text>
    </View>
  )
}

function EmptyState({ onGenerate, loading }: { onGenerate: () => void; loading: boolean }) {
  return (
    <View style={styles.empty}>
      <Text style={styles.emptyIcon}>🏋️</Text>
      <Text style={styles.emptyTitle}>No plan yet</Text>
      <Text style={styles.emptyBody}>
        Tap Generate to run the AI loop and build today's personalised workout.
      </Text>
      <TouchableOpacity style={styles.emptyButton} onPress={onGenerate} disabled={loading}>
        {loading ? (
          <ActivityIndicator color="#FFF" />
        ) : (
          <Text style={styles.emptyButtonText}>Generate Workout</Text>
        )}
      </TouchableOpacity>
    </View>
  )
}

const styles = StyleSheet.create({
  safe: { flex: 1, backgroundColor: '#000' },
  headerBar: {
    flexDirection: 'row',
    justifyContent: 'space-between',
    alignItems: 'center',
    paddingHorizontal: 16,
    paddingVertical: 14,
    borderBottomWidth: StyleSheet.hairlineWidth,
    borderBottomColor: '#2C2C2E',
  },
  headerTitle: { color: '#FFF', fontSize: 22, fontWeight: '700' },
  headerSub: { color: '#8E8E93', fontSize: 13, marginTop: 2 },
  genButton: {
    backgroundColor: '#0A84FF',
    paddingHorizontal: 18,
    paddingVertical: 8,
    borderRadius: 20,
    minWidth: 90,
    alignItems: 'center',
  },
  genButtonActive: { backgroundColor: '#0A84FF88' },
  genButtonText: { color: '#FFF', fontSize: 14, fontWeight: '600' },
  statusBar: {
    flexDirection: 'row',
    alignItems: 'center',
    paddingHorizontal: 16,
    paddingVertical: 10,
    backgroundColor: '#1C1C1E',
    borderBottomWidth: StyleSheet.hairlineWidth,
    borderBottomColor: '#2C2C2E',
  },
  statusError: { backgroundColor: '#FF3B3022' },
  statusText: { color: '#EBEBF5', fontSize: 13 },
  listContent: { paddingBottom: 40 },
  planHeader: { paddingHorizontal: 16, paddingTop: 16, paddingBottom: 8 },
  sessionPill: {
    alignSelf: 'flex-start',
    backgroundColor: '#0A84FF22',
    borderRadius: 20,
    paddingHorizontal: 14,
    paddingVertical: 6,
    borderWidth: 1,
    borderColor: '#0A84FF66',
    marginBottom: 12,
  },
  sessionPillText: { color: '#0A84FF', fontSize: 13, fontWeight: '600' },
  coachNoteCard: {
    backgroundColor: '#1C1C1E',
    borderRadius: 12,
    padding: 14,
    marginBottom: 12,
    borderWidth: 1,
    borderColor: '#2C2C2E',
  },
  coachNoteLabel: {
    color: '#636366',
    fontSize: 10,
    fontWeight: '700',
    textTransform: 'uppercase',
    letterSpacing: 1,
    marginBottom: 4,
  },
  coachNoteText: { color: '#EBEBF5', fontSize: 14, lineHeight: 20 },
  exerciseCountLabel: { color: '#636366', fontSize: 13, marginBottom: 4 },
  empty: { flex: 1, alignItems: 'center', justifyContent: 'center', padding: 32 },
  emptyIcon: { fontSize: 56, marginBottom: 16 },
  emptyTitle: { color: '#FFF', fontSize: 20, fontWeight: '700', marginBottom: 8 },
  emptyBody: { color: '#8E8E93', fontSize: 15, textAlign: 'center', lineHeight: 22, marginBottom: 28 },
  emptyButton: {
    backgroundColor: '#0A84FF',
    paddingHorizontal: 28,
    paddingVertical: 14,
    borderRadius: 14,
    minWidth: 180,
    alignItems: 'center',
  },
  emptyButtonText: { color: '#FFF', fontSize: 16, fontWeight: '600' },
})

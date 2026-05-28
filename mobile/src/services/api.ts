import AsyncStorage from '@react-native-async-storage/async-storage'
import type { WorkoutLog, WorkoutPlan, CausalGraph, UserProfile, StateEvent } from '../types'

const BASE = process.env.EXPO_PUBLIC_API_URL ?? 'http://localhost:8080'

async function getToken(): Promise<string> {
  const t = await AsyncStorage.getItem('trace_token')
  if (!t) throw new Error('Not authenticated')
  return t
}

async function headers(): Promise<Record<string, string>> {
  return {
    'Content-Type': 'application/json',
    Authorization: `Bearer ${await getToken()}`,
  }
}

async function get<T>(path: string): Promise<T> {
  const r = await fetch(`${BASE}${path}`, { headers: await headers() })
  if (!r.ok) throw new Error(await r.text())
  return r.json()
}

async function post<T>(path: string, body: unknown): Promise<T> {
  const r = await fetch(`${BASE}${path}`, {
    method: 'POST',
    headers: await headers(),
    body: JSON.stringify(body),
  })
  if (!r.ok) throw new Error(await r.text())
  return r.json()
}

async function put<T>(path: string, body: unknown): Promise<T> {
  const r = await fetch(`${BASE}${path}`, {
    method: 'PUT',
    headers: await headers(),
    body: JSON.stringify(body),
  })
  if (!r.ok) throw new Error(await r.text())
  return r.json()
}

// ── Auth ──────────────────────────────────────────────────────────────────────

export async function issueDevToken(userID: string, email: string): Promise<string> {
  const r = await fetch(`${BASE}/auth/token`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ user_id: userID, email }),
  })
  if (!r.ok) throw new Error(await r.text())
  const { token } = await r.json()
  await AsyncStorage.setItem('trace_token', token)
  return token
}

// ── Profile ───────────────────────────────────────────────────────────────────

export const getProfile = () => get<UserProfile>('/api/v1/profile')
export const updateProfile = (p: Partial<UserProfile>) => put<UserProfile>('/api/v1/profile', p)

// ── Logs ──────────────────────────────────────────────────────────────────────

export const submitLog = (log: Partial<WorkoutLog>) => post<{ status: string }>('/api/v1/log', log)

export async function parseLog(text: string): Promise<{ parsed_log: WorkoutLog; confirmation_message: string }> {
  return post('/api/v1/log/parse', { text })
}

export async function confirmLog(log: WorkoutLog): Promise<{ status: string }> {
  return post('/api/v1/log/confirm', log)
}

// ── Workout Plan ──────────────────────────────────────────────────────────────

export const getTodayPlan = () => get<WorkoutPlan>('/api/v1/workout/today')

// ── Causal Graph ──────────────────────────────────────────────────────────────

export const getCausalGraph = () => get<CausalGraph>('/api/v1/graph')

// ── SSE: Daily Loop Streaming ─────────────────────────────────────────────────

export async function streamWorkoutGeneration(
  onEvent: (event: StateEvent) => void,
  onDone: (plan: WorkoutPlan | null) => void,
  onError: (err: Error) => void,
): Promise<() => void> {
  const token = await getToken()
  const url = `${BASE}/api/v1/workout/generate`

  // React Native uses the fetch-based EventSource polyfill (react-native-sse)
  // We implement manual SSE over fetch for broader compatibility
  const controller = new AbortController()

  fetch(url, {
    headers: { Authorization: `Bearer ${token}` },
    signal: controller.signal,
  })
    .then(async (response) => {
      if (!response.ok) {
        onError(new Error(`SSE request failed: ${response.status}`))
        return
      }

      const reader = response.body?.getReader()
      if (!reader) {
        onError(new Error('No response body'))
        return
      }

      const decoder = new TextDecoder()
      let buffer = ''
      let lastPlan: WorkoutPlan | null = null

      while (true) {
        const { done, value } = await reader.read()
        if (done) break

        buffer += decoder.decode(value, { stream: true })
        const lines = buffer.split('\n')
        buffer = lines.pop() ?? ''

        for (const line of lines) {
          if (!line.startsWith('data: ')) continue
          const raw = line.slice(6).trim()
          if (!raw) continue

          try {
            const event = JSON.parse(raw)

            if (event.event === 'done') {
              onDone(lastPlan)
              return
            }
            if (event.error) {
              onError(new Error(event.error))
              return
            }

            const stateEvent = event as StateEvent
            onEvent(stateEvent)

            if (stateEvent.state === 'WORKOUT_READY' && stateEvent.payload) {
              lastPlan = stateEvent.payload as WorkoutPlan
            }
          } catch {
            // skip malformed lines
          }
        }
      }
      onDone(lastPlan)
    })
    .catch((err) => {
      if (err.name !== 'AbortError') onError(err)
    })

  return () => controller.abort()
}

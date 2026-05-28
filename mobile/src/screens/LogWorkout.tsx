import React, { useCallback, useRef, useState } from 'react'
import {
  ActivityIndicator,
  Alert,
  KeyboardAvoidingView,
  Platform,
  SafeAreaView,
  ScrollView,
  StyleSheet,
  Text,
  TextInput,
  TouchableOpacity,
  View,
} from 'react-native'

import { ChatBubble } from '../components/ChatBubble'
import { confirmLog, parseLog } from '../services/api'
import type { WorkoutLog } from '../types'

interface Message {
  id: string
  role: 'user' | 'assistant'
  text: string
  timestamp: string
}

type Stage = 'awaiting_input' | 'parsing' | 'confirming' | 'submitting' | 'done'

const GREETING =
  "Hey! Tell me about yesterday's workout — you can speak naturally. " +
  "For example: \"Did squats at 100kg for 3×5, bench at 80kg for 4×6, felt RPE 8, " +
  "slept 7 hours, right knee ached during squats.\""

export function LogWorkoutScreen() {
  const [messages, setMessages] = useState<Message[]>([
    { id: '0', role: 'assistant', text: GREETING, timestamp: fmt(new Date()) },
  ])
  const [inputText, setInputText] = useState('')
  const [stage, setStage] = useState<Stage>('awaiting_input')
  const [parsedLog, setParsedLog] = useState<WorkoutLog | null>(null)
  const scrollRef = useRef<ScrollView>(null)

  const addMessage = useCallback((role: 'user' | 'assistant', text: string) => {
    setMessages((prev) => [
      ...prev,
      { id: String(Date.now()), role, text, timestamp: fmt(new Date()) },
    ])
    setTimeout(() => scrollRef.current?.scrollToEnd({ animated: true }), 100)
  }, [])

  const sendMessage = useCallback(async () => {
    const text = inputText.trim()
    if (!text || stage !== 'awaiting_input') return

    setInputText('')
    addMessage('user', text)
    setStage('parsing')

    try {
      const { parsed_log, confirmation_message } = await parseLog(text)
      setParsedLog(parsed_log)
      setStage('confirming')

      addMessage('assistant', confirmation_message)
      addMessage(
        'assistant',
        `Here's what I captured:\n\n${formatParsedLog(parsed_log)}\n\nDoes this look right? Reply "yes" to save it, or describe any corrections.`,
      )
    } catch (err) {
      addMessage('assistant', 'Sorry, I had trouble parsing that. Can you try again?')
      setStage('awaiting_input')
    }
  }, [inputText, stage, addMessage])

  const handleConfirmation = useCallback(
    async (userText: string) => {
      const lower = userText.toLowerCase().trim()
      addMessage('user', userText)

      if (lower === 'yes' || lower === 'yeah' || lower === 'correct' || lower === 'looks good') {
        if (!parsedLog) return
        setStage('submitting')
        try {
          await confirmLog(parsedLog)
          setStage('done')
          addMessage(
            'assistant',
            "Saved! I've updated your Causal Graph with today's data. Come back after your next session.",
          )
        } catch {
          addMessage('assistant', 'Failed to save. Please try again.')
          setStage('confirming')
        }
      } else {
        // User wants to make corrections — re-parse the full amended description
        setStage('awaiting_input')
        addMessage(
          'assistant',
          "No problem — please give me the full corrected description and I'll re-parse it.",
        )
      }
    },
    [parsedLog, addMessage],
  )

  const onSubmit = useCallback(() => {
    if (stage === 'confirming') {
      handleConfirmation(inputText)
      setInputText('')
    } else {
      sendMessage()
    }
  }, [stage, inputText, sendMessage, handleConfirmation])

  const placeholder =
    stage === 'confirming'
      ? 'Type "yes" to confirm or describe corrections…'
      : stage === 'done'
      ? 'Session logged!'
      : 'Describe your workout…'

  return (
    <SafeAreaView style={styles.safe}>
      <View style={styles.headerBar}>
        <Text style={styles.headerTitle}>Log Workout</Text>
        <Text style={styles.headerSub}>Powered by Gemini</Text>
      </View>

      <KeyboardAvoidingView
        style={styles.flex}
        behavior={Platform.OS === 'ios' ? 'padding' : 'height'}
        keyboardVerticalOffset={Platform.OS === 'ios' ? 0 : 20}
      >
        <ScrollView
          ref={scrollRef}
          style={styles.messageList}
          contentContainerStyle={styles.messageContent}
          showsVerticalScrollIndicator={false}
          onContentSizeChange={() => scrollRef.current?.scrollToEnd({ animated: true })}
        >
          {messages.map((m) => (
            <ChatBubble
              key={m.id}
              role={m.role}
              text={m.text}
              timestamp={m.timestamp}
            />
          ))}
          {stage === 'parsing' && (
            <View style={styles.typingIndicator}>
              <ActivityIndicator size="small" color="#0A84FF" />
              <Text style={styles.typingText}>Parsing with Gemini…</Text>
            </View>
          )}
          {stage === 'submitting' && (
            <View style={styles.typingIndicator}>
              <ActivityIndicator size="small" color="#30D158" />
              <Text style={styles.typingText}>Saving & updating Causal Graph…</Text>
            </View>
          )}
        </ScrollView>

        <View style={styles.inputRow}>
          <TextInput
            style={styles.input}
            value={inputText}
            onChangeText={setInputText}
            placeholder={placeholder}
            placeholderTextColor="#636366"
            multiline
            maxLength={800}
            editable={stage === 'awaiting_input' || stage === 'confirming'}
            returnKeyType="send"
            onSubmitEditing={onSubmit}
          />
          <TouchableOpacity
            style={[
              styles.sendButton,
              (!inputText.trim() || stage === 'parsing' || stage === 'submitting' || stage === 'done') &&
                styles.sendButtonDisabled,
            ]}
            onPress={onSubmit}
            disabled={!inputText.trim() || stage === 'parsing' || stage === 'submitting' || stage === 'done'}
          >
            <Text style={styles.sendIcon}>↑</Text>
          </TouchableOpacity>
        </View>
      </KeyboardAvoidingView>
    </SafeAreaView>
  )
}

function formatParsedLog(log: WorkoutLog): string {
  const lines: string[] = [
    `Date: ${log.date}`,
    `RPE: ${log.rpe}/10`,
    `Sleep: ${log.sleep_hours}h`,
    `Stress: ${log.stress_today}/10`,
  ]
  if (log.exercises?.length) {
    lines.push('\nExercises:')
    log.exercises.forEach((ex) => {
      const setStr = ex.sets.map((s) => `${s.reps}×${s.weight_kg}kg`).join(', ')
      lines.push(`  • ${ex.name}: ${setStr}`)
    })
  }
  if (log.pain_signals?.length) {
    lines.push('\nPain signals:')
    log.pain_signals.forEach((p) => {
      lines.push(`  • ${p.body_part}: ${p.intensity}/10 (${p.type})`)
    })
  }
  if (log.notes) lines.push(`\nNotes: ${log.notes}`)
  return lines.join('\n')
}

function fmt(d: Date): string {
  return d.toLocaleTimeString('en-US', { hour: '2-digit', minute: '2-digit', hour12: true })
}

const styles = StyleSheet.create({
  safe: { flex: 1, backgroundColor: '#000' },
  flex: { flex: 1 },
  headerBar: {
    paddingHorizontal: 16,
    paddingVertical: 14,
    borderBottomWidth: StyleSheet.hairlineWidth,
    borderBottomColor: '#2C2C2E',
  },
  headerTitle: { color: '#FFF', fontSize: 22, fontWeight: '700' },
  headerSub: { color: '#636366', fontSize: 12, marginTop: 2 },
  messageList: { flex: 1 },
  messageContent: { paddingTop: 12, paddingBottom: 16 },
  typingIndicator: {
    flexDirection: 'row',
    alignItems: 'center',
    marginLeft: 54,
    marginVertical: 4,
  },
  typingText: { color: '#8E8E93', fontSize: 13, marginLeft: 8 },
  inputRow: {
    flexDirection: 'row',
    alignItems: 'flex-end',
    paddingHorizontal: 12,
    paddingVertical: 10,
    borderTopWidth: StyleSheet.hairlineWidth,
    borderTopColor: '#2C2C2E',
    backgroundColor: '#000',
  },
  input: {
    flex: 1,
    backgroundColor: '#1C1C1E',
    borderRadius: 20,
    paddingHorizontal: 16,
    paddingTop: 10,
    paddingBottom: 10,
    color: '#FFF',
    fontSize: 15,
    maxHeight: 120,
    borderWidth: 1,
    borderColor: '#2C2C2E',
  },
  sendButton: {
    width: 36,
    height: 36,
    borderRadius: 18,
    backgroundColor: '#0A84FF',
    alignItems: 'center',
    justifyContent: 'center',
    marginLeft: 8,
  },
  sendButtonDisabled: { backgroundColor: '#1C1C1E' },
  sendIcon: { color: '#FFF', fontSize: 18, fontWeight: '700', lineHeight: 22 },
})

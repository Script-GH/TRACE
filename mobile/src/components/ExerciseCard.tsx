import React, { useState } from 'react'
import {
  View,
  Text,
  TouchableOpacity,
  Animated,
  StyleSheet,
} from 'react-native'
import type { ExerciseItem } from '../types'

interface Props {
  exercise: ExerciseItem
  index: number
}

export function ExerciseCard({ exercise, index }: Props) {
  const [expanded, setExpanded] = useState(false)

  const isVetoed = exercise.is_vetoed

  return (
    <View style={[styles.card, isVetoed && styles.cardVetoed]}>
      <TouchableOpacity
        activeOpacity={0.8}
        onPress={() => setExpanded((v) => !v)}
        style={styles.header}
      >
        <View style={styles.indexBadge}>
          <Text style={styles.indexText}>{index + 1}</Text>
        </View>

        <View style={styles.headerMeta}>
          <Text style={styles.exerciseName}>{exercise.name}</Text>
          <Text style={styles.exerciseMeta}>
            {exercise.sets} × {exercise.reps}
            {exercise.weight_note ? `  ·  ${exercise.weight_note}` : ''}
          </Text>
        </View>

        <Text style={styles.expandIcon}>{expanded ? '▲' : '▼'}</Text>
      </TouchableOpacity>

      {expanded && (
        <View style={styles.details}>
          {isVetoed && (
            <View style={styles.vetoBadge}>
              <Text style={styles.vetoText}>
                ⚠ Substituted — {exercise.veto_reason}
              </Text>
            </View>
          )}

          <View style={styles.section}>
            <Text style={styles.sectionLabel}>Why this exercise</Text>
            <Text style={styles.sectionBody}>{exercise.causal_reason}</Text>
          </View>

          <View style={[styles.section, styles.sectionWatch]}>
            <Text style={styles.sectionLabel}>Injury watch</Text>
            <Text style={styles.sectionBody}>{exercise.injury_watch}</Text>
          </View>

          {exercise.rest_seconds > 0 && (
            <Text style={styles.restNote}>
              Rest: {exercise.rest_seconds}s
            </Text>
          )}
        </View>
      )}
    </View>
  )
}

const styles = StyleSheet.create({
  card: {
    backgroundColor: '#1C1C1E',
    borderRadius: 12,
    marginHorizontal: 16,
    marginVertical: 6,
    overflow: 'hidden',
    borderWidth: 1,
    borderColor: '#2C2C2E',
  },
  cardVetoed: {
    borderColor: '#FF9F0A',
  },
  header: {
    flexDirection: 'row',
    alignItems: 'center',
    padding: 14,
  },
  indexBadge: {
    width: 28,
    height: 28,
    borderRadius: 14,
    backgroundColor: '#0A84FF',
    alignItems: 'center',
    justifyContent: 'center',
    marginRight: 12,
  },
  indexText: {
    color: '#FFF',
    fontSize: 12,
    fontWeight: '700',
  },
  headerMeta: {
    flex: 1,
  },
  exerciseName: {
    color: '#FFFFFF',
    fontSize: 16,
    fontWeight: '600',
    letterSpacing: 0.2,
  },
  exerciseMeta: {
    color: '#8E8E93',
    fontSize: 13,
    marginTop: 2,
  },
  expandIcon: {
    color: '#636366',
    fontSize: 11,
  },
  details: {
    paddingHorizontal: 16,
    paddingBottom: 14,
    borderTopWidth: 1,
    borderTopColor: '#2C2C2E',
  },
  vetoBadge: {
    backgroundColor: '#FF9F0A22',
    borderRadius: 8,
    padding: 8,
    marginTop: 10,
    marginBottom: 6,
  },
  vetoText: {
    color: '#FF9F0A',
    fontSize: 12,
    fontWeight: '500',
  },
  section: {
    marginTop: 12,
  },
  sectionWatch: {
    backgroundColor: '#FF3B3011',
    borderRadius: 8,
    padding: 10,
    marginTop: 8,
  },
  sectionLabel: {
    color: '#636366',
    fontSize: 11,
    fontWeight: '600',
    textTransform: 'uppercase',
    letterSpacing: 0.8,
    marginBottom: 4,
  },
  sectionBody: {
    color: '#EBEBF5',
    fontSize: 14,
    lineHeight: 20,
  },
  restNote: {
    color: '#636366',
    fontSize: 12,
    marginTop: 10,
    textAlign: 'right',
  },
})

import React, { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import {
  ActivityIndicator,
  Dimensions,
  Modal,
  SafeAreaView,
  ScrollView,
  StyleSheet,
  Text,
  TouchableOpacity,
  View,
} from 'react-native'
import Svg, {
  Circle,
  Defs,
  Line,
  Marker,
  Path,
  Text as SvgText,
} from 'react-native-svg'

import { getCausalGraph } from '../services/api'
import type { CausalEdge, CausalGraph, CausalNode } from '../types'

const { width: SCREEN_W, height: SCREEN_H } = Dimensions.get('window')
const CANVAS_W = SCREEN_W - 32
const CANVAS_H = 420
const NODE_R = 28

// ── Force-directed layout (simplified) ──────────────────────────────────────

interface LayoutNode {
  id: string
  x: number
  y: number
  node: CausalNode
}

function computeLayout(nodes: Record<string, CausalNode>): LayoutNode[] {
  const ids = Object.keys(nodes)
  const cols = Math.ceil(Math.sqrt(ids.length))
  return ids.map((id, i) => ({
    id,
    node: nodes[id],
    x: ((i % cols) + 0.5) * (CANVAS_W / cols),
    y: (Math.floor(i / cols) + 0.5) * (CANVAS_H / Math.ceil(ids.length / cols)),
  }))
}

// ── Colour helpers ────────────────────────────────────────────────────────────

function nodeColor(type: CausalNode['type']): string {
  switch (type) {
    case 'input':
      return '#0A84FF'
    case 'output':
      return '#30D158'
    case 'mediator':
      return '#FF9F0A'
    default:
      return '#636366'
  }
}

function edgeColor(direction: CausalEdge['direction'], confidence: number): string {
  if (direction === 'positive') {
    const alpha = Math.round(60 + confidence * 195).toString(16).padStart(2, '0')
    return `#30D158${alpha}`
  }
  const alpha = Math.round(60 + Math.abs(confidence) * 195).toString(16).padStart(2, '0')
  return `#FF3B30${alpha}`
}

// ── Main screen ───────────────────────────────────────────────────────────────

export function CausalGraphScreen() {
  const [graph, setGraph] = useState<CausalGraph | null>(null)
  const [loading, setLoading] = useState(true)
  const [selectedNode, setSelectedNode] = useState<CausalNode | null>(null)
  const [selectedEdge, setSelectedEdge] = useState<CausalEdge | null>(null)
  const [filterDir, setFilterDir] = useState<'all' | 'positive' | 'negative'>('all')

  useEffect(() => {
    loadGraph()
  }, [])

  async function loadGraph() {
    setLoading(true)
    try {
      const g = await getCausalGraph()
      setGraph(g)
    } catch {
      // show error state
    } finally {
      setLoading(false)
    }
  }

  const layout = useMemo<LayoutNode[]>(() => {
    if (!graph) return []
    return computeLayout(graph.nodes)
  }, [graph])

  const positionMap = useMemo<Record<string, { x: number; y: number }>>(() => {
    const m: Record<string, { x: number; y: number }> = {}
    for (const ln of layout) m[ln.id] = { x: ln.x, y: ln.y }
    return m
  }, [layout])

  const visibleEdges = useMemo(() => {
    if (!graph) return []
    return graph.edges.filter(
      (e) => filterDir === 'all' || e.direction === filterDir,
    )
  }, [graph, filterDir])

  // Edges connected to selectedNode
  const relatedEdges = useMemo(() => {
    if (!selectedNode || !graph) return []
    return graph.edges.filter(
      (e) => e.from_node_id === selectedNode.id || e.to_node_id === selectedNode.id,
    )
  }, [selectedNode, graph])

  if (loading) {
    return (
      <SafeAreaView style={styles.safe}>
        <View style={styles.center}>
          <ActivityIndicator size="large" color="#0A84FF" />
          <Text style={styles.loadingText}>Loading Causal Graph…</Text>
        </View>
      </SafeAreaView>
    )
  }

  if (!graph) {
    return (
      <SafeAreaView style={styles.safe}>
        <View style={styles.center}>
          <Text style={styles.errorText}>Failed to load graph.</Text>
          <TouchableOpacity style={styles.retryButton} onPress={loadGraph}>
            <Text style={styles.retryText}>Retry</Text>
          </TouchableOpacity>
        </View>
      </SafeAreaView>
    )
  }

  return (
    <SafeAreaView style={styles.safe}>
      <ScrollView showsVerticalScrollIndicator={false}>
        {/* Header */}
        <View style={styles.headerBar}>
          <View>
            <Text style={styles.headerTitle}>Causal Graph</Text>
            <Text style={styles.headerSub}>
              {Object.keys(graph.nodes).length} nodes · {graph.edges.length} edges · v{graph.version}
            </Text>
          </View>
          <TouchableOpacity style={styles.refreshBtn} onPress={loadGraph}>
            <Text style={styles.refreshIcon}>↺</Text>
          </TouchableOpacity>
        </View>

        {/* Filter pills */}
        <View style={styles.filterRow}>
          {(['all', 'positive', 'negative'] as const).map((f) => (
            <TouchableOpacity
              key={f}
              style={[styles.filterPill, filterDir === f && styles.filterPillActive]}
              onPress={() => setFilterDir(f)}
            >
              <Text style={[styles.filterPillText, filterDir === f && styles.filterPillTextActive]}>
                {f === 'all' ? 'All' : f === 'positive' ? '↑ Positive' : '↓ Negative'}
              </Text>
            </TouchableOpacity>
          ))}
        </View>

        {/* SVG Graph */}
        <View style={styles.graphContainer}>
          <Svg width={CANVAS_W} height={CANVAS_H}>
            {/* Edges */}
            {visibleEdges.map((edge) => {
              const from = positionMap[edge.from_node_id]
              const to = positionMap[edge.to_node_id]
              if (!from || !to) return null
              return (
                <Line
                  key={edge.id}
                  x1={from.x}
                  y1={from.y}
                  x2={to.x}
                  y2={to.y}
                  stroke={edgeColor(edge.direction, Math.abs(edge.confidence))}
                  strokeWidth={1 + Math.abs(edge.confidence) * 3}
                  strokeDasharray={edge.direction === 'negative' ? '6,4' : undefined}
                  onPress={() => { setSelectedEdge(edge); setSelectedNode(null) }}
                />
              )
            })}

            {/* Nodes */}
            {layout.map((ln) => {
              const isSelected = selectedNode?.id === ln.id
              const hasInjury = relatedEdges.some(
                (e) => e.to_node_id === ln.id && e.direction === 'negative' && e.confidence > 0.7,
              )
              return (
                <React.Fragment key={ln.id}>
                  <Circle
                    cx={ln.x}
                    cy={ln.y}
                    r={isSelected ? NODE_R + 4 : NODE_R}
                    fill={nodeColor(ln.node.type)}
                    opacity={isSelected ? 1 : 0.85}
                    stroke={hasInjury ? '#FF3B30' : '#00000044'}
                    strokeWidth={hasInjury ? 3 : 1}
                    onPress={() => { setSelectedNode(ln.node); setSelectedEdge(null) }}
                  />
                  <SvgText
                    x={ln.x}
                    y={ln.y + 4}
                    textAnchor="middle"
                    fill="#FFF"
                    fontSize="9"
                    fontWeight="600"
                    onPress={() => { setSelectedNode(ln.node); setSelectedEdge(null) }}
                  >
                    {shortLabel(ln.node.label)}
                  </SvgText>
                </React.Fragment>
              )
            })}
          </Svg>
        </View>

        {/* Legend */}
        <View style={styles.legend}>
          <LegendItem color="#0A84FF" label="Input" />
          <LegendItem color="#FF9F0A" label="Mediator" />
          <LegendItem color="#30D158" label="Output" />
          <LegendItem color="#30D158" dashed={false} line label="+ edge" />
          <LegendItem color="#FF3B30" dashed line label="− edge" />
        </View>

        {/* Selected Node Inspector */}
        {selectedNode && (
          <NodeInspector
            node={selectedNode}
            edges={relatedEdges}
            nodes={graph.nodes}
            onClose={() => setSelectedNode(null)}
          />
        )}

        {/* Selected Edge Inspector */}
        {selectedEdge && (
          <EdgeInspector
            edge={selectedEdge}
            nodes={graph.nodes}
            onClose={() => setSelectedEdge(null)}
          />
        )}

        {/* Stats */}
        <View style={styles.statsSection}>
          <Text style={styles.statsSectionTitle}>Graph Summary</Text>
          <GraphStats graph={graph} />
        </View>
      </ScrollView>
    </SafeAreaView>
  )
}

// ── Sub-components ────────────────────────────────────────────────────────────

function NodeInspector({
  node, edges, nodes, onClose,
}: {
  node: CausalNode
  edges: CausalEdge[]
  nodes: Record<string, CausalNode>
  onClose: () => void
}) {
  return (
    <View style={styles.inspector}>
      <View style={styles.inspectorHeader}>
        <View style={[styles.inspectorDot, { backgroundColor: nodeColor(node.type) }]} />
        <Text style={styles.inspectorTitle}>{node.label}</Text>
        <TouchableOpacity onPress={onClose} hitSlop={{ top: 8, right: 8, bottom: 8, left: 8 }}>
          <Text style={styles.closeX}>✕</Text>
        </TouchableOpacity>
      </View>
      <Text style={styles.inspectorMeta}>
        Type: {node.type}  ·  Value: {node.value.toFixed(1)} {node.unit}
      </Text>
      {edges.length > 0 && (
        <View style={styles.edgeList}>
          <Text style={styles.edgeListTitle}>Causal Edges ({edges.length})</Text>
          {edges.map((e) => {
            const other = e.from_node_id === node.id ? nodes[e.to_node_id] : nodes[e.from_node_id]
            const arrow = e.from_node_id === node.id ? '→' : '←'
            return (
              <View key={e.id} style={styles.edgeRow}>
                <Text style={[styles.edgeArrow, { color: edgeColor(e.direction, Math.abs(e.confidence)) }]}>
                  {arrow}
                </Text>
                <Text style={styles.edgeRowLabel}>{other?.label ?? e.to_node_id}</Text>
                <Text style={styles.edgeConf}>
                  {e.direction === 'positive' ? '+' : '−'}
                  {Math.abs(e.confidence).toFixed(2)} (n={e.sample_count})
                </Text>
              </View>
            )
          })}
        </View>
      )}
    </View>
  )
}

function EdgeInspector({
  edge, nodes, onClose,
}: {
  edge: CausalEdge
  nodes: Record<string, CausalNode>
  onClose: () => void
}) {
  const from = nodes[edge.from_node_id]
  const to = nodes[edge.to_node_id]
  return (
    <View style={styles.inspector}>
      <View style={styles.inspectorHeader}>
        <Text style={styles.inspectorTitle}>
          {from?.label ?? edge.from_node_id} → {to?.label ?? edge.to_node_id}
        </Text>
        <TouchableOpacity onPress={onClose} hitSlop={{ top: 8, right: 8, bottom: 8, left: 8 }}>
          <Text style={styles.closeX}>✕</Text>
        </TouchableOpacity>
      </View>
      <Text style={styles.inspectorMeta}>
        Direction: {edge.direction}  ·  Confidence: {edge.confidence.toFixed(3)}  ·  Samples: {edge.sample_count}
      </Text>
      {edge.evidence_logs?.length > 0 && (
        <View style={{ marginTop: 10 }}>
          <Text style={styles.edgeListTitle}>Evidence logs ({edge.evidence_logs.length})</Text>
          {edge.evidence_logs.slice(-4).map((log, i) => (
            <Text key={i} style={styles.evidenceLog}>{log}</Text>
          ))}
        </View>
      )}
    </View>
  )
}

function GraphStats({ graph }: { graph: CausalGraph }) {
  const positiveEdges = graph.edges.filter((e) => e.direction === 'positive').length
  const negativeEdges = graph.edges.filter((e) => e.direction === 'negative').length
  const hazardous = graph.edges.filter((e) => e.direction === 'negative' && e.confidence > 0.7).length

  return (
    <View style={styles.statsRow}>
      <StatCard label="Positive edges" value={positiveEdges} color="#30D158" />
      <StatCard label="Negative edges" value={negativeEdges} color="#FF9F0A" />
      <StatCard label="Hazardous (>0.7)" value={hazardous} color="#FF3B30" />
    </View>
  )
}

function StatCard({ label, value, color }: { label: string; value: number; color: string }) {
  return (
    <View style={[styles.statCard, { borderColor: color + '44' }]}>
      <Text style={[styles.statValue, { color }]}>{value}</Text>
      <Text style={styles.statLabel}>{label}</Text>
    </View>
  )
}

function LegendItem({
  color, label, line, dashed,
}: {
  color: string; label: string; line?: boolean; dashed?: boolean
}) {
  return (
    <View style={styles.legendItem}>
      {line ? (
        <View style={[styles.legendLine, { borderColor: color, borderStyle: dashed ? 'dashed' : 'solid' }]} />
      ) : (
        <View style={[styles.legendDot, { backgroundColor: color }]} />
      )}
      <Text style={styles.legendLabel}>{label}</Text>
    </View>
  )
}

function shortLabel(label: string): string {
  const words = label.split(' ')
  if (words.length === 1) return label.slice(0, 6)
  return words.map((w) => w[0]).join('').toUpperCase().slice(0, 4)
}

// ── Styles ────────────────────────────────────────────────────────────────────

const styles = StyleSheet.create({
  safe: { flex: 1, backgroundColor: '#000' },
  center: { flex: 1, alignItems: 'center', justifyContent: 'center' },
  loadingText: { color: '#8E8E93', marginTop: 12 },
  errorText: { color: '#FF3B30', fontSize: 16, marginBottom: 12 },
  retryButton: { backgroundColor: '#1C1C1E', paddingHorizontal: 20, paddingVertical: 10, borderRadius: 10 },
  retryText: { color: '#0A84FF', fontSize: 15 },
  headerBar: {
    flexDirection: 'row', justifyContent: 'space-between', alignItems: 'center',
    paddingHorizontal: 16, paddingVertical: 14,
    borderBottomWidth: StyleSheet.hairlineWidth, borderBottomColor: '#2C2C2E',
  },
  headerTitle: { color: '#FFF', fontSize: 22, fontWeight: '700' },
  headerSub: { color: '#8E8E93', fontSize: 12, marginTop: 2 },
  refreshBtn: { padding: 8 },
  refreshIcon: { color: '#0A84FF', fontSize: 22 },
  filterRow: { flexDirection: 'row', paddingHorizontal: 16, paddingVertical: 10, gap: 8 },
  filterPill: {
    paddingHorizontal: 14, paddingVertical: 6, borderRadius: 16,
    backgroundColor: '#1C1C1E', borderWidth: 1, borderColor: '#2C2C2E',
  },
  filterPillActive: { backgroundColor: '#0A84FF22', borderColor: '#0A84FF' },
  filterPillText: { color: '#8E8E93', fontSize: 13, fontWeight: '500' },
  filterPillTextActive: { color: '#0A84FF' },
  graphContainer: {
    marginHorizontal: 16, borderRadius: 16, overflow: 'hidden',
    backgroundColor: '#0A0A0F', borderWidth: 1, borderColor: '#2C2C2E',
  },
  legend: {
    flexDirection: 'row', flexWrap: 'wrap', paddingHorizontal: 20,
    paddingTop: 12, paddingBottom: 4, gap: 12,
  },
  legendItem: { flexDirection: 'row', alignItems: 'center', gap: 6 },
  legendDot: { width: 10, height: 10, borderRadius: 5 },
  legendLine: { width: 20, height: 0, borderBottomWidth: 2 },
  legendLabel: { color: '#8E8E93', fontSize: 12 },
  inspector: {
    margin: 16, backgroundColor: '#1C1C1E', borderRadius: 14,
    padding: 16, borderWidth: 1, borderColor: '#2C2C2E',
  },
  inspectorHeader: { flexDirection: 'row', alignItems: 'center', marginBottom: 6 },
  inspectorDot: { width: 12, height: 12, borderRadius: 6, marginRight: 8 },
  inspectorTitle: { flex: 1, color: '#FFF', fontSize: 16, fontWeight: '600' },
  closeX: { color: '#636366', fontSize: 16 },
  inspectorMeta: { color: '#8E8E93', fontSize: 13, marginBottom: 8 },
  edgeList: { marginTop: 8 },
  edgeListTitle: {
    color: '#636366', fontSize: 11, fontWeight: '600',
    textTransform: 'uppercase', letterSpacing: 0.8, marginBottom: 6,
  },
  edgeRow: { flexDirection: 'row', alignItems: 'center', marginBottom: 4 },
  edgeArrow: { fontSize: 16, marginRight: 6, fontWeight: '700' },
  edgeRowLabel: { flex: 1, color: '#EBEBF5', fontSize: 14 },
  edgeConf: { color: '#8E8E93', fontSize: 12 },
  evidenceLog: { color: '#636366', fontSize: 12, marginBottom: 2 },
  statsSection: { padding: 16 },
  statsSectionTitle: {
    color: '#636366', fontSize: 12, fontWeight: '600',
    textTransform: 'uppercase', letterSpacing: 0.8, marginBottom: 10,
  },
  statsRow: { flexDirection: 'row', gap: 10 },
  statCard: {
    flex: 1, backgroundColor: '#1C1C1E', borderRadius: 12,
    padding: 14, alignItems: 'center', borderWidth: 1,
  },
  statValue: { fontSize: 26, fontWeight: '700' },
  statLabel: { color: '#8E8E93', fontSize: 11, marginTop: 2, textAlign: 'center' },
})

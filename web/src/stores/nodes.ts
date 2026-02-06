import { defineStore } from 'pinia'
import { ref, computed } from 'vue'
import type { NodeInfo, NodeStatus } from '@/types'
import { API_ENDPOINTS } from '@/types'

export const useNodesStore = defineStore('nodes', () => {
  const nodes = ref<Map<string, NodeStatus>>(new Map())
  const nodeOrder = ref<string[]>([])
  const loading = ref(false)
  const error = ref<string | null>(null)

  // Fixed order for display: entry nodes first, then relay, then exit
  const sortedNodeOrder = computed(() => {
    const order = [...nodeOrder.value]
    order.sort((a, b) => {
      const nodeA = nodes.value.get(a)
      const nodeB = nodes.value.get(b)
      if (!nodeA || !nodeB) return 0

      // Sort by type: entry < relay < exit
      const typeOrder = { entry: 0, relay: 1, exit: 2 }
      const typeCompare = (typeOrder[nodeA.type] || 99) - (typeOrder[nodeB.type] || 99)
      if (typeCompare !== 0) return typeCompare

      // Then sort by ID
      return a.localeCompare(b)
    })
    return order
  })

  const nodesList = computed(() =>
    sortedNodeOrder.value.map(id => nodes.value.get(id)).filter(Boolean) as NodeStatus[]
  )

  const entryNodes = computed(() =>
    nodesList.value.filter(n => n.type === 'entry')
  )

  const relayNodes = computed(() =>
    nodesList.value.filter(n => n.type === 'relay')
  )

  const exitNodes = computed(() =>
    nodesList.value.filter(n => n.type === 'exit')
  )

  const onlineCount = computed(() =>
    nodesList.value.filter(n => n.online).length
  )

  async function fetchNodes() {
    loading.value = true
    error.value = null

    try {
      const response = await fetch(`${API_ENDPOINTS.DIRECTORY}/nodes`)
      if (!response.ok) {
        throw new Error(`Failed to fetch nodes: ${response.statusText}`)
      }

      const data: NodeInfo[] = await response.json()

      // Update nodes map
      const newOrder: string[] = []
      data.forEach(node => {
        const id = node.id.toLowerCase()
        newOrder.push(id)

        const existing = nodes.value.get(id)
        nodes.value.set(id, {
          id: node.id,
          type: node.node_type,
          address: node.address,
          online: true,
          currentStage: existing?.currentStage || '',
          pubKeyShort: node.public_key.substring(0, 16),
          sessionKey: existing?.sessionKey || '',
          cellsIn: existing?.cellsIn || 0,
          cellsOut: existing?.cellsOut || 0,
          lastLatency: existing?.lastLatency || 0,
          lastPayload: existing?.lastPayload || '',
          lastPayloadSize: existing?.lastPayloadSize || 0,
        })
      })
      nodeOrder.value = newOrder

    } catch (e) {
      error.value = e instanceof Error ? e.message : 'Unknown error'
      console.error('Failed to fetch nodes:', e)
    } finally {
      loading.value = false
    }
  }

  function updateNodeStage(nodeId: string, stage: string, nodeType?: string) {
    const id = nodeId.toLowerCase()
    let node = nodes.value.get(id)

    // Auto-create node if it doesn't exist (SSE connected before directory fetch)
    if (!node && nodeType) {
      node = {
        id: nodeId,
        type: nodeType as 'entry' | 'relay' | 'exit',
        address: `${id}:9000`,
        online: true,
        currentStage: stage,
        pubKeyShort: '(pending...)',
        sessionKey: '',
        cellsIn: 0,
        cellsOut: 0,
        lastLatency: 0,
        lastPayload: '',
        lastPayloadSize: 0,
      }
      nodes.value.set(id, node)
      if (!nodeOrder.value.includes(id)) {
        nodeOrder.value.push(id)
      }
    } else if (node) {
      node.currentStage = stage
      node.online = true
    }
  }

  function updateNodeMetrics(nodeId: string, cellsIn: number, cellsOut: number, latency: number) {
    const id = nodeId.toLowerCase()
    const node = nodes.value.get(id)
    if (node) {
      node.cellsIn = cellsIn
      node.cellsOut = cellsOut
      node.lastLatency = latency
    }
  }

  function incrementCellsIn(nodeId: string) {
    const id = nodeId.toLowerCase()
    const node = nodes.value.get(id)
    if (node) {
      node.cellsIn++
    }
  }

  function incrementCellsOut(nodeId: string) {
    const id = nodeId.toLowerCase()
    const node = nodes.value.get(id)
    if (node) {
      node.cellsOut++
    }
  }

  function updateNodePayload(nodeId: string, payload: string, size: number) {
    const id = nodeId.toLowerCase()
    const node = nodes.value.get(id)
    if (node) {
      node.lastPayload = payload
      node.lastPayloadSize = size
    }
  }

  return {
    nodes,
    nodeOrder,
    nodesList,
    entryNodes,
    relayNodes,
    exitNodes,
    onlineCount,
    loading,
    error,
    fetchNodes,
    updateNodeStage,
    updateNodeMetrics,
    incrementCellsIn,
    incrementCellsOut,
    updateNodePayload,
  }
})

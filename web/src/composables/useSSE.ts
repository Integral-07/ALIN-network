import { ref, onUnmounted } from 'vue'
import type { SSEEvent, EventType } from '@/types'
import { SSE_PORT_MAP } from '@/types'
import { useEventsStore } from '@/stores/events'
import { useNodesStore } from '@/stores/nodes'

export function useSSE() {
  const connections = ref<Map<string, EventSource>>(new Map())
  const connected = ref<Set<string>>(new Set())
  const connecting = ref<Set<string>>(new Set())
  const eventsStore = useEventsStore()
  const nodesStore = useNodesStore()

  function connectToNode(nodeId: string) {
    const id = nodeId.toLowerCase()

    if (connections.value.has(id) || connecting.value.has(id)) {
      return
    }

    const port = SSE_PORT_MAP[id]
    if (!port) {
      console.warn(`Unknown node ID: ${nodeId}`)
      return
    }

    connecting.value.add(id)

    const url = `http://localhost:${port}/events`
    const eventSource = new EventSource(url)

    eventSource.onopen = () => {
      console.log(`[SSE] Connected to ${nodeId}`)
      connecting.value.delete(id)
      connected.value.add(id)
    }

    eventSource.onerror = (error) => {
      console.error(`[SSE] Error connecting to ${nodeId}:`, error)
      connecting.value.delete(id)
      connected.value.delete(id)

      // Reconnect after delay
      setTimeout(() => {
        if (!connections.value.has(id)) {
          connectToNode(nodeId)
        }
      }, 5000)
    }

    // Handle different event types
    const eventTypes: EventType[] = ['RECV', 'DECRYPT', 'ROUTE', 'FORWARD', 'INFER', 'SEND', 'ERROR']

    eventTypes.forEach(eventType => {
      eventSource.addEventListener(eventType, (event: MessageEvent) => {
        try {
          const data: SSEEvent = JSON.parse(event.data)
          handleEvent(data)
        } catch (e) {
          console.error(`[SSE] Failed to parse ${eventType} event:`, e)
        }
      })
    })

    // Handle connected event - create node immediately
    eventSource.addEventListener('connected', (event: MessageEvent) => {
      console.log(`[SSE] Node connected:`, event.data)
      try {
        const data = JSON.parse(event.data)
        if (data.node_id && data.node_type) {
          // Create node entry if it doesn't exist
          nodesStore.updateNodeStage(data.node_id, 'IDLE', data.node_type)
        }
      } catch (e) {
        console.error('[SSE] Failed to parse connected event:', e)
      }
    })

    // Handle metrics event
    eventSource.addEventListener('metrics', (event: MessageEvent) => {
      try {
        const data = JSON.parse(event.data)
        nodesStore.updateNodeMetrics(
          data.node_id,
          data.cells_received || 0,
          data.cells_sent || 0,
          data.avg_encrypt_time || 0
        )
      } catch (e) {
        console.error('[SSE] Failed to parse metrics event:', e)
      }
    })

    connections.value.set(id, eventSource)
  }

  function handleEvent(event: SSEEvent) {
    // Add to events store
    eventsStore.addEvent({
      timestamp: new Date(event.timestamp || Date.now()),
      nodeId: event.node_id.toUpperCase(),
      nodeType: event.node_type,
      action: event.type as EventType,
      details: event.details,
      circuitId: event.circuit_id,
      duration: event.duration_us ? event.duration_us / 1000 : undefined,
      size: event.size,
    })

    // Update node stage (also creates node if not exists)
    nodesStore.updateNodeStage(event.node_id, event.type, event.node_type)

    // Update cell counts
    if (event.type === 'RECV') {
      nodesStore.incrementCellsIn(event.node_id)
      // Update payload preview if available
      if (event.payload_preview) {
        nodesStore.updateNodePayload(event.node_id, event.payload_preview, event.size || 0)
      }
    } else if (event.type === 'SEND' || event.type === 'FORWARD') {
      nodesStore.incrementCellsOut(event.node_id)
    }
  }

  function disconnectFromNode(nodeId: string) {
    const id = nodeId.toLowerCase()
    const eventSource = connections.value.get(id)

    if (eventSource) {
      eventSource.close()
      connections.value.delete(id)
      connected.value.delete(id)
      console.log(`[SSE] Disconnected from ${nodeId}`)
    }
  }

  function connectToAllNodes() {
    Object.keys(SSE_PORT_MAP).forEach(nodeId => {
      connectToNode(nodeId)
    })
  }

  function disconnectAll() {
    connections.value.forEach((eventSource, nodeId) => {
      eventSource.close()
      console.log(`[SSE] Disconnected from ${nodeId}`)
    })
    connections.value.clear()
    connected.value.clear()
    connecting.value.clear()
  }

  onUnmounted(() => {
    disconnectAll()
  })

  return {
    connections,
    connected,
    connecting,
    connectToNode,
    disconnectFromNode,
    connectToAllNodes,
    disconnectAll,
  }
}

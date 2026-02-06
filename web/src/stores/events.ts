import { defineStore } from 'pinia'
import { ref, computed } from 'vue'
import type { LogEntry, EventType, CircuitInfo } from '@/types'

const MAX_EVENTS = 500

export const useEventsStore = defineStore('events', () => {
  const events = ref<LogEntry[]>([])
  const circuits = ref<Map<string, CircuitInfo>>(new Map())
  const selectedCircuitId = ref<string | null>(null)
  const filterNodeId = ref<string | null>(null)
  const filterEventType = ref<EventType | null>(null)

  let eventIdCounter = 0

  const filteredEvents = computed(() => {
    return events.value.filter(event => {
      if (filterNodeId.value && event.nodeId.toLowerCase() !== filterNodeId.value.toLowerCase()) {
        return false
      }
      if (filterEventType.value && event.action !== filterEventType.value) {
        return false
      }
      return true
    })
  })

  const recentEvents = computed(() =>
    filteredEvents.value.slice(-100)
  )

  const activeCircuits = computed(() =>
    Array.from(circuits.value.values()).filter(c => c.status === 'active')
  )

  const selectedCircuit = computed(() =>
    selectedCircuitId.value ? circuits.value.get(selectedCircuitId.value) : null
  )

  function addEvent(entry: Omit<LogEntry, 'id'>) {
    const newEntry: LogEntry = {
      ...entry,
      id: `event-${++eventIdCounter}`,
    }

    events.value.push(newEntry)

    // Trim old events
    if (events.value.length > MAX_EVENTS) {
      events.value = events.value.slice(-MAX_EVENTS)
    }

    // Update circuit if present
    if (entry.circuitId) {
      updateCircuitFromEvent(entry.circuitId, entry)
    }
  }

  function updateCircuitFromEvent(circuitId: string, event: Omit<LogEntry, 'id'>) {
    let circuit = circuits.value.get(circuitId)

    if (!circuit) {
      circuit = {
        id: circuitId,
        shortId: circuitId.substring(0, 8) + '...',
        status: 'building',
        layers: 0,
        maxLayers: 3,
        hops: [],
        created: new Date(),
        direction: 'outbound',
      }
      circuits.value.set(circuitId, circuit)
    }

    // Update hops if node not already in list
    if (!circuit.hops.includes(event.nodeId)) {
      circuit.hops.push(event.nodeId)
    }

    // Update status based on event type
    if (event.action === 'RECV' && circuit.status === 'building') {
      circuit.layers++
    }
    if (event.action === 'INFER' || event.action === 'SEND') {
      circuit.status = 'active'
    }
  }

  function clearEvents() {
    events.value = []
  }

  function setFilterNode(nodeId: string | null) {
    filterNodeId.value = nodeId
  }

  function setFilterEventType(type: EventType | null) {
    filterEventType.value = type
  }

  function selectCircuit(circuitId: string | null) {
    selectedCircuitId.value = circuitId
  }

  return {
    events,
    circuits,
    filteredEvents,
    recentEvents,
    activeCircuits,
    selectedCircuit,
    selectedCircuitId,
    filterNodeId,
    filterEventType,
    addEvent,
    clearEvents,
    setFilterNode,
    setFilterEventType,
    selectCircuit,
  }
})

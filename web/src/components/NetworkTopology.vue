<script setup lang="ts">
import { computed } from 'vue'
import { useNodesStore } from '@/stores/nodes'
import { useEventsStore } from '@/stores/events'

const nodesStore = useNodesStore()
const eventsStore = useEventsStore()

const emit = defineEmits<{
  selectNode: [nodeId: string]
}>()

// Node positions for the visualization
const nodePositions: Record<string, { x: number; y: number }> = {
  'entry-1': { x: 80, y: 60 },
  'entry-2': { x: 80, y: 120 },
  'relay-1': { x: 200, y: 60 },
  'relay-2': { x: 200, y: 120 },
  'exit-1': { x: 320, y: 60 },
  'exit-2': { x: 320, y: 120 },
}

// Get color based on node type
function getNodeColor(type: string): string {
  switch (type) {
    case 'entry': return '#00ff00'
    case 'relay': return '#ffff00'
    case 'exit': return '#ff6600'
    default: return '#888888'
  }
}

// Check if node is active (has recent events)
function isNodeActive(nodeId: string): boolean {
  const recentEvents = eventsStore.recentEvents.slice(-10)
  return recentEvents.some(e => e.nodeId.toLowerCase() === nodeId.toLowerCase())
}

// Get all possible connections
const allConnections = [
  { from: 'entry-1', to: 'relay-1' },
  { from: 'entry-1', to: 'relay-2' },
  { from: 'entry-2', to: 'relay-1' },
  { from: 'entry-2', to: 'relay-2' },
  { from: 'relay-1', to: 'exit-1' },
  { from: 'relay-1', to: 'exit-2' },
  { from: 'relay-2', to: 'exit-1' },
  { from: 'relay-2', to: 'exit-2' },
]

// Get active route from selected circuit or recent events
const activeRoute = computed(() => {
  // First check selected circuit
  if (eventsStore.selectedCircuit && eventsStore.selectedCircuit.hops.length > 0) {
    return eventsStore.selectedCircuit.hops.map(h => h.toLowerCase())
  }

  // Otherwise, use most recent circuit from events
  const circuits = eventsStore.activeCircuits
  if (circuits.length > 0) {
    const latest = circuits[circuits.length - 1]
    if (latest) {
      return latest.hops.map(h => h.toLowerCase())
    }
  }

  return []
})

// Check if a connection is part of the active route
function isConnectionActive(from: string, to: string): boolean {
  const route = activeRoute.value
  if (route.length < 2) return false

  // Check if both nodes are in the route
  const fromInRoute = route.includes(from)
  const toInRoute = route.includes(to)

  if (!fromInRoute || !toInRoute) return false

  // Check if they are adjacent in the route (either direction)
  for (let i = 0; i < route.length - 1; i++) {
    if ((route[i] === from && route[i + 1] === to) ||
        (route[i] === to && route[i + 1] === from)) {
      return true
    }
  }

  // Also check by node type order: entry → relay → exit
  const fromType = from.split('-')[0]
  const toType = to.split('-')[0]

  // Valid forward connections: entry→relay, relay→exit
  if ((fromType === 'entry' && toType === 'relay') ||
      (fromType === 'relay' && toType === 'exit')) {
    // Both nodes are in route, and connection direction is valid
    return true
  }

  return false
}

// Get position safely
function getPos(nodeId: string): { x: number; y: number } {
  return nodePositions[nodeId] || { x: 0, y: 0 }
}
</script>

<template>
  <div class="panel h-full">
    <div class="panel-header">NETWORK TOPOLOGY</div>

    <div class="p-4">
      <svg viewBox="0 0 400 180" class="w-full h-auto">
        <!-- Definitions -->
        <defs>
          <!-- Background grid pattern -->
          <pattern id="grid" width="20" height="20" patternUnits="userSpaceOnUse">
            <path d="M 20 0 L 0 0 0 20" fill="none" stroke="#1a1a1a" stroke-width="0.5"/>
          </pattern>

          <!-- Animated gradient for active connections -->
          <linearGradient id="activeGradient" x1="0%" y1="0%" x2="100%" y2="0%">
            <stop offset="0%" stop-color="#00ff00">
              <animate attributeName="stop-color" values="#00ff00;#00ffff;#00ff00" dur="2s" repeatCount="indefinite"/>
            </stop>
            <stop offset="50%" stop-color="#00ffff">
              <animate attributeName="stop-color" values="#00ffff;#ff00ff;#00ffff" dur="2s" repeatCount="indefinite"/>
            </stop>
            <stop offset="100%" stop-color="#ff00ff">
              <animate attributeName="stop-color" values="#ff00ff;#00ff00;#ff00ff" dur="2s" repeatCount="indefinite"/>
            </stop>
          </linearGradient>

          <!-- Glow filter -->
          <filter id="glow" x="-50%" y="-50%" width="200%" height="200%">
            <feGaussianBlur stdDeviation="2" result="coloredBlur"/>
            <feMerge>
              <feMergeNode in="coloredBlur"/>
              <feMergeNode in="SourceGraphic"/>
            </feMerge>
          </filter>
        </defs>

        <rect width="100%" height="100%" fill="url(#grid)"/>

        <!-- Inactive Connections (background) -->
        <g v-for="conn in allConnections" :key="`bg-${conn.from}-${conn.to}`">
          <line
            v-if="!isConnectionActive(conn.from, conn.to)"
            :x1="getPos(conn.from).x"
            :y1="getPos(conn.from).y"
            :x2="getPos(conn.to).x"
            :y2="getPos(conn.to).y"
            stroke="#333"
            stroke-width="2"
            opacity="0.4"
          />
        </g>

        <!-- Active Connections (foreground with animation) -->
        <g v-for="conn in allConnections" :key="`active-${conn.from}-${conn.to}`">
          <template v-if="isConnectionActive(conn.from, conn.to)">
            <!-- Glow effect -->
            <line
              :x1="getPos(conn.from).x"
              :y1="getPos(conn.from).y"
              :x2="getPos(conn.to).x"
              :y2="getPos(conn.to).y"
              stroke="url(#activeGradient)"
              stroke-width="6"
              opacity="0.3"
              filter="url(#glow)"
            />
            <!-- Main line -->
            <line
              :x1="getPos(conn.from).x"
              :y1="getPos(conn.from).y"
              :x2="getPos(conn.to).x"
              :y2="getPos(conn.to).y"
              stroke="url(#activeGradient)"
              stroke-width="3"
            />
            <!-- Animated dot along the path -->
            <circle r="4" fill="#fff" filter="url(#glow)">
              <animateMotion
                :path="`M${getPos(conn.from).x},${getPos(conn.from).y} L${getPos(conn.to).x},${getPos(conn.to).y}`"
                dur="1s"
                repeatCount="indefinite"
              />
            </circle>
          </template>
        </g>

        <!-- Nodes -->
        <g
          v-for="node in nodesStore.nodesList"
          :key="node.id"
          :transform="`translate(${nodePositions[node.id.toLowerCase()]?.x || 0}, ${nodePositions[node.id.toLowerCase()]?.y || 0})`"
          class="cursor-pointer"
          @click="emit('selectNode', node.id)"
        >
          <!-- Node circle -->
          <circle
            r="20"
            :fill="node.online ? '#1a1a1a' : '#0a0a0a'"
            :stroke="getNodeColor(node.type)"
            stroke-width="2"
            :class="{ 'animate-pulse-slow': isNodeActive(node.id) }"
          />

          <!-- Glow effect for active nodes -->
          <circle
            v-if="isNodeActive(node.id)"
            r="25"
            fill="none"
            :stroke="getNodeColor(node.type)"
            stroke-width="1"
            opacity="0.3"
          />

          <!-- Node label -->
          <text
            text-anchor="middle"
            dy="0.35em"
            :fill="getNodeColor(node.type)"
            font-size="8"
            font-weight="bold"
          >
            {{ node.type.charAt(0).toUpperCase() }}{{ node.id.split('-')[1] }}
          </text>

          <!-- Status indicator -->
          <circle
            cx="15"
            cy="-15"
            r="4"
            :fill="node.online ? '#00ff00' : '#ff0000'"
          />

          <!-- Node ID label -->
          <text
            y="35"
            text-anchor="middle"
            fill="#666"
            font-size="7"
          >
            {{ node.id.toUpperCase() }}
          </text>
        </g>

        <!-- Legend -->
        <g transform="translate(10, 160)">
          <circle cx="5" cy="0" r="4" fill="#00ff00"/>
          <text x="15" y="3" fill="#666" font-size="8">Entry</text>

          <circle cx="60" cy="0" r="4" fill="#ffff00"/>
          <text x="70" y="3" fill="#666" font-size="8">Relay</text>

          <circle cx="115" cy="0" r="4" fill="#ff6600"/>
          <text x="125" y="3" fill="#666" font-size="8">Exit</text>

          <!-- Active route indicator -->
          <line x1="160" y1="0" x2="180" y2="0" stroke="url(#activeGradient)" stroke-width="3"/>
          <text x="185" y="3" fill="#666" font-size="8">Active Route</text>
        </g>

        <!-- Route info -->
        <text
          v-if="activeRoute.length > 0"
          x="200"
          y="170"
          text-anchor="middle"
          fill="#00ffff"
          font-size="8"
        >
          {{ activeRoute.map(h => h.toUpperCase()).join(' → ') }}
        </text>
      </svg>
    </div>
  </div>
</template>

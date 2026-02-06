<script setup lang="ts">
import { onMounted, ref, computed } from 'vue'
import { useNodesStore } from '@/stores/nodes'
import { useSSE } from '@/composables/useSSE'
import { SSE_PORT_MAP } from '@/types'

import NetworkTopology from '@/components/NetworkTopology.vue'
import NodePanel from '@/components/NodePanel.vue'
import EventLog from '@/components/EventLog.vue'
import CircuitInfo from '@/components/CircuitInfo.vue'
import QueryPanel from '@/components/QueryPanel.vue'
import StatusBadge from '@/components/StatusBadge.vue'

const nodesStore = useNodesStore()
const { connected, connectToAllNodes } = useSSE()

const selectedNodeId = ref<string | null>(null)
const darkMode = ref(true)

// Reserved for future use when implementing node detail view
// const selectedNode = computed(() =>
//   selectedNodeId.value
//     ? nodesStore.nodes.get(selectedNodeId.value.toLowerCase())
//     : null
// )

const totalNodes = computed(() => Object.keys(SSE_PORT_MAP).length)
const connectedCount = computed(() => connected.value.size)

function handleSelectNode(nodeId: string) {
  selectedNodeId.value = nodeId.toLowerCase()
}

onMounted(async () => {
  // Fetch nodes from directory
  await nodesStore.fetchNodes()

  // Connect to all node SSE endpoints
  connectToAllNodes()

  // Refresh nodes periodically
  setInterval(() => {
    nodesStore.fetchNodes()
  }, 10000)
})
</script>

<template>
  <div class="min-h-screen bg-[--color-surface] text-gray-200">
    <!-- Header -->
    <header class="border-b border-[--color-border] px-4 py-3">
      <div class="flex justify-between items-center">
        <div class="flex items-center gap-4">
          <h1 class="text-xl font-bold text-[--color-primary] glow-green">
            ALIN NETWORK MONITOR
          </h1>
          <span class="text-xs text-gray-600">Anonymous LLM Inference Network</span>
        </div>

        <div class="flex items-center gap-4">
          <StatusBadge :connected="connectedCount" :total="totalNodes" />

          <button
            @click="darkMode = !darkMode"
            class="px-3 py-1 text-xs border border-[--color-border] rounded hover:bg-[--color-surface-alt]"
          >
            {{ darkMode ? 'Light' : 'Dark' }}
          </button>
        </div>
      </div>
    </header>

    <!-- Main Content -->
    <main class="p-4 space-y-4">
      <!-- Top Row: Query Panel + Topology + Circuits -->
      <div class="grid grid-cols-12 gap-4">
        <!-- Query Panel -->
        <div class="col-span-5">
          <QueryPanel />
        </div>

        <!-- Network Topology -->
        <div class="col-span-4">
          <NetworkTopology @select-node="handleSelectNode" />
        </div>

        <!-- Active Circuits -->
        <div class="col-span-3">
          <CircuitInfo />
        </div>
      </div>

      <!-- Middle Row: Node Panels -->
      <div class="grid grid-cols-6 gap-3">
        <NodePanel
          v-for="node in nodesStore.nodesList"
          :key="node.id"
          :node="node"
          :selected="selectedNodeId === node.id.toLowerCase()"
          @select="handleSelectNode"
        />

        <!-- Placeholder for missing nodes -->
        <div
          v-for="i in Math.max(0, 6 - nodesStore.nodesList.length)"
          :key="`placeholder-${i}`"
          class="panel opacity-30"
        >
          <div class="panel-header text-gray-600">NO NODE</div>
          <div class="p-4 text-center text-gray-600 text-xs">
            Waiting for connection...
          </div>
        </div>
      </div>

      <!-- Bottom Row: Event Log -->
      <div class="h-80">
        <EventLog />
      </div>
    </main>

    <!-- Footer -->
    <footer class="border-t border-[--color-border] px-4 py-2 text-xs text-gray-600">
      <div class="flex justify-between items-center">
        <span>ALIN - Privacy-preserving LLM inference via onion routing</span>
        <span>
          Nodes: {{ nodesStore.onlineCount }}/{{ nodesStore.nodesList.length }} online
          | SSE: {{ connectedCount }}/{{ totalNodes }} connected
        </span>
      </div>
    </footer>
  </div>
</template>

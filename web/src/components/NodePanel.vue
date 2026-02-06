<script setup lang="ts">
import { computed } from 'vue'
import type { NodeStatus } from '@/types'

const props = defineProps<{
  node: NodeStatus
  selected?: boolean
}>()

const emit = defineEmits<{
  select: [nodeId: string]
}>()

const typeColor = computed(() => {
  switch (props.node.type) {
    case 'entry': return 'text-green-400'
    case 'relay': return 'text-yellow-400'
    case 'exit': return 'text-orange-400'
    default: return 'text-gray-400'
  }
})

// Reserved for future use when showing current stage highlight
// const stageColor = computed(() => {
//   switch (props.node.currentStage) {
//     case 'RECV': return 'text-green-400'
//     case 'DECRYPT': return 'text-cyan-400'
//     case 'ROUTE': return 'text-yellow-400'
//     case 'FORWARD': return 'text-orange-400'
//     case 'SEND': return 'text-pink-400'
//     case 'INFER': return 'text-orange-500'
//     case 'ERROR': return 'text-red-500'
//     default: return 'text-gray-500'
//   }
// })

const pipelineStages = ['RECV', 'DECRYPT', 'ROUTE', 'FORWARD', 'SEND']

// Format hex string with spaces for readability
function formatHex(hex: string): string {
  if (!hex) return ''
  // Insert space every 2 characters and limit to first 48 chars (24 bytes)
  const truncated = hex.substring(0, 48)
  const formatted = truncated.replace(/(.{2})/g, '$1 ').trim()
  return truncated.length < hex.length ? formatted + '...' : formatted
}
</script>

<template>
  <div
    class="panel cursor-pointer transition-all duration-200"
    :class="{ 'border-[--color-primary]': selected }"
    @click="emit('select', node.id)"
  >
    <!-- Header -->
    <div class="panel-header flex justify-between items-center">
      <span :class="typeColor" class="font-bold">{{ node.id.toUpperCase() }}</span>
      <span
        :class="node.online ? 'status-online' : 'status-offline'"
        class="text-lg"
      >
        ●
      </span>
    </div>

    <div class="p-3 space-y-3 text-xs">
      <!-- Basic Info -->
      <div class="grid grid-cols-2 gap-x-4 gap-y-1">
        <div class="text-gray-500">Type:</div>
        <div :class="typeColor">{{ node.type.toUpperCase() }}</div>

        <div class="text-gray-500">Address:</div>
        <div class="text-gray-400 truncate" :title="node.address">{{ node.address }}</div>

        <div class="text-gray-500">Status:</div>
        <div :class="node.online ? 'status-online' : 'status-offline'">
          {{ node.online ? 'ONLINE' : 'OFFLINE' }}
        </div>
      </div>

      <!-- Processing Stage -->
      <div>
        <div class="text-gray-500 mb-1">Processing:</div>
        <div class="flex gap-1">
          <span
            v-for="stage in pipelineStages"
            :key="stage"
            class="px-1.5 py-0.5 rounded text-[10px]"
            :class="node.currentStage === stage
              ? 'bg-[--color-primary] text-black font-bold'
              : 'bg-[--color-surface] text-gray-600'"
          >
            {{ stage }}
          </span>
        </div>
      </div>

      <!-- Keys -->
      <div class="space-y-1">
        <div class="text-gray-500 border-b border-[--color-border] pb-0.5">Keys</div>
        <div class="flex justify-between">
          <span class="text-gray-500">PubKey:</span>
          <span class="text-[--color-secondary] font-mono">{{ node.pubKeyShort }}...</span>
        </div>
        <div class="flex justify-between">
          <span class="text-gray-500">Session:</span>
          <span v-if="node.sessionKey" class="text-[--color-accent] font-mono">
            {{ node.sessionKey.substring(0, 8) }}...
          </span>
          <span v-else class="text-gray-600">(none)</span>
        </div>
      </div>

      <!-- Stats -->
      <div class="space-y-1">
        <div class="text-gray-500 border-b border-[--color-border] pb-0.5">Stats</div>
        <div class="flex justify-between">
          <span class="text-gray-500">Cells:</span>
          <span>
            <span class="text-green-400">↓{{ node.cellsIn }}</span>
            <span class="text-gray-600 mx-1">/</span>
            <span class="text-pink-400">↑{{ node.cellsOut }}</span>
          </span>
        </div>
        <div v-if="node.lastLatency > 0" class="flex justify-between">
          <span class="text-gray-500">Latency:</span>
          <span class="text-[--color-primary]">{{ node.lastLatency.toFixed(1) }}ms</span>
        </div>
      </div>

      <!-- Last Received Payload -->
      <div v-if="node.lastPayload" class="space-y-1">
        <div class="text-gray-500 border-b border-[--color-border] pb-0.5">
          Last Payload ({{ node.lastPayloadSize }}B)
        </div>
        <div class="bg-black/50 p-1.5 rounded font-mono text-[9px] leading-tight overflow-hidden">
          <div class="text-[--color-secondary] break-all">
            {{ formatHex(node.lastPayload) }}
          </div>
        </div>
      </div>
    </div>
  </div>
</template>

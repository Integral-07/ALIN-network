<script setup lang="ts">
import { computed } from 'vue'
import { useEventsStore } from '@/stores/events'

const eventsStore = useEventsStore()

const statusColor = computed(() => {
  if (!eventsStore.selectedCircuit) return 'text-gray-500'
  switch (eventsStore.selectedCircuit.status) {
    case 'active': return 'status-online'
    case 'building': return 'status-pending'
    case 'closed': return 'status-offline'
    default: return 'text-gray-500'
  }
})

function formatTime(date: Date): string {
  return date.toLocaleTimeString('en-US', {
    hour12: false,
    hour: '2-digit',
    minute: '2-digit',
    second: '2-digit',
  })
}
</script>

<template>
  <div class="panel">
    <div class="panel-header">ACTIVE CIRCUITS</div>

    <div class="p-3">
      <!-- Circuit List -->
      <div v-if="eventsStore.activeCircuits.length === 0" class="text-gray-500 text-xs text-center py-4">
        No active circuits
      </div>

      <div v-else class="space-y-2">
        <div
          v-for="circuit in eventsStore.activeCircuits.slice(0, 5)"
          :key="circuit.id"
          class="bg-[--color-surface] rounded p-2 cursor-pointer text-xs"
          :class="{ 'border border-[--color-primary]': eventsStore.selectedCircuitId === circuit.id }"
          @click="eventsStore.selectCircuit(circuit.id)"
        >
          <div class="flex justify-between items-center mb-1">
            <span class="text-[--color-secondary] font-mono">{{ circuit.shortId }}</span>
            <span :class="statusColor" class="text-[10px]">
              {{ circuit.status.toUpperCase() }}
            </span>
          </div>

          <div class="text-gray-500">
            {{ circuit.hops.join(' → ') }}
          </div>
        </div>
      </div>

      <!-- Selected Circuit Details -->
      <div v-if="eventsStore.selectedCircuit" class="mt-3 pt-3 border-t border-[--color-border] text-xs space-y-2">
        <div class="text-[--color-secondary] font-bold mb-2">CIRCUIT DETAILS</div>

        <div class="grid grid-cols-2 gap-x-4 gap-y-1">
          <div class="text-gray-500">ID:</div>
          <div class="font-mono text-[--color-primary] truncate" :title="eventsStore.selectedCircuit.id">
            {{ eventsStore.selectedCircuit.shortId }}
          </div>

          <div class="text-gray-500">Status:</div>
          <div :class="statusColor">
            {{ eventsStore.selectedCircuit.status.toUpperCase() }}
          </div>

          <div class="text-gray-500">Layers:</div>
          <div>
            <span class="text-[--color-primary]">{{ eventsStore.selectedCircuit.layers }}</span>
            <span class="text-gray-600">/{{ eventsStore.selectedCircuit.maxLayers }}</span>
          </div>

          <div class="text-gray-500">Direction:</div>
          <div class="text-[--color-accent]">
            {{ eventsStore.selectedCircuit.direction === 'outbound' ? '→ OUTBOUND' : '← INBOUND' }}
          </div>

          <div class="text-gray-500">Created:</div>
          <div>{{ formatTime(eventsStore.selectedCircuit.created) }}</div>
        </div>

        <!-- Hop visualization -->
        <div class="mt-2">
          <div class="text-gray-500 mb-1">Route:</div>
          <div class="flex items-center gap-1 flex-wrap">
            <template v-for="(hop, index) in eventsStore.selectedCircuit.hops" :key="hop">
              <span class="px-2 py-0.5 bg-[--color-surface-alt] rounded text-[--color-secondary]">
                {{ hop }}
              </span>
              <span v-if="index < eventsStore.selectedCircuit.hops.length - 1" class="text-gray-600">
                →
              </span>
            </template>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>

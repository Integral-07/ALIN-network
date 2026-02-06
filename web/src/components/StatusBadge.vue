<script setup lang="ts">
import { computed } from 'vue'

const props = defineProps<{
  connected: number
  total: number
}>()

const statusClass = computed(() => {
  if (props.connected === 0) return 'bg-red-500/20 text-red-400 border-red-500/50'
  if (props.connected < props.total) return 'bg-yellow-500/20 text-yellow-400 border-yellow-500/50'
  return 'bg-green-500/20 text-green-400 border-green-500/50'
})

const statusText = computed(() => {
  if (props.connected === 0) return 'Disconnected'
  if (props.connected < props.total) return 'Partial'
  return 'Connected'
})
</script>

<template>
  <div
    class="flex items-center gap-2 px-3 py-1 rounded border text-xs font-mono"
    :class="statusClass"
  >
    <span class="animate-pulse">●</span>
    <span>{{ statusText }}</span>
    <span class="text-gray-500">({{ connected }}/{{ total }})</span>
  </div>
</template>

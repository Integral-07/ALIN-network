<script setup lang="ts">
import { ref, watch, nextTick } from 'vue'
import { useEventsStore } from '@/stores/events'
import type { EventType } from '@/types'

const eventsStore = useEventsStore()
const logContainer = ref<HTMLElement | null>(null)
const autoScroll = ref(true)
const showHexDump = ref<string | null>(null)

const eventTypes: EventType[] = ['RECV', 'DECRYPT', 'ROUTE', 'FORWARD', 'INFER', 'SEND', 'ERROR']

const eventColors: Record<EventType, string> = {
  RECV: 'event-recv',
  DECRYPT: 'event-decrypt',
  ROUTE: 'event-route',
  FORWARD: 'event-forward',
  SEND: 'event-send',
  INFER: 'event-infer',
  ERROR: 'event-error',
}

function formatTimestamp(date: Date): string {
  const timeStr = date.toLocaleTimeString('en-US', {
    hour12: false,
    hour: '2-digit',
    minute: '2-digit',
    second: '2-digit',
  })
  const ms = date.getMilliseconds().toString().padStart(3, '0')
  return `${timeStr}.${ms}`
}

function formatDuration(ms?: number): string {
  if (!ms) return ''
  if (ms < 1) return `${(ms * 1000).toFixed(0)}μs`
  if (ms < 1000) return `${ms.toFixed(1)}ms`
  return `${(ms / 1000).toFixed(2)}s`
}

function toggleHexDump(eventId: string) {
  if (showHexDump.value === eventId) {
    showHexDump.value = null
  } else {
    showHexDump.value = eventId
  }
}

// Auto-scroll when new events arrive
watch(
  () => eventsStore.recentEvents.length,
  async () => {
    if (autoScroll.value && logContainer.value) {
      await nextTick()
      logContainer.value.scrollTop = logContainer.value.scrollHeight
    }
  }
)
</script>

<template>
  <div class="panel flex flex-col h-full">
    <div class="panel-header flex justify-between items-center">
      <span>LIVE EVENT LOG</span>
      <div class="flex items-center gap-3">
        <!-- Event Type Filter -->
        <select
          :value="eventsStore.filterEventType || ''"
          @change="eventsStore.setFilterEventType(($event.target as HTMLSelectElement).value as EventType || null)"
          class="bg-[--color-surface] border border-[--color-border] rounded px-2 py-0.5 text-xs"
        >
          <option value="">All Events</option>
          <option v-for="type in eventTypes" :key="type" :value="type">{{ type }}</option>
        </select>

        <!-- Node Filter -->
        <select
          :value="eventsStore.filterNodeId || ''"
          @change="eventsStore.setFilterNode(($event.target as HTMLSelectElement).value || null)"
          class="bg-[--color-surface] border border-[--color-border] rounded px-2 py-0.5 text-xs"
        >
          <option value="">All Nodes</option>
          <option value="entry-1">ENTRY-1</option>
          <option value="entry-2">ENTRY-2</option>
          <option value="relay-1">RELAY-1</option>
          <option value="relay-2">RELAY-2</option>
          <option value="exit-1">EXIT-1</option>
          <option value="exit-2">EXIT-2</option>
        </select>

        <!-- Auto-scroll toggle -->
        <label class="flex items-center gap-1 text-xs text-gray-500 cursor-pointer">
          <input type="checkbox" v-model="autoScroll" class="w-3 h-3">
          Auto-scroll
        </label>

        <!-- Clear button -->
        <button
          @click="eventsStore.clearEvents()"
          class="text-xs px-2 py-0.5 border border-[--color-border] rounded hover:bg-[--color-surface]"
        >
          Clear
        </button>
      </div>
    </div>

    <div ref="logContainer" class="flex-1 overflow-y-auto p-2 font-mono text-xs space-y-0.5 min-h-0">
      <div
        v-if="eventsStore.recentEvents.length === 0"
        class="text-gray-500 text-center py-8"
      >
        Waiting for events...
      </div>

      <template v-for="event in eventsStore.recentEvents" :key="event.id">
        <div
          class="flex items-start gap-2 py-0.5 hover:bg-[--color-surface] px-1 rounded cursor-pointer"
          @click="toggleHexDump(event.id)"
        >
          <!-- Timestamp -->
          <span class="text-gray-500 shrink-0">{{ formatTimestamp(event.timestamp) }}</span>

          <!-- Node ID -->
          <span class="text-[--color-secondary] w-16 shrink-0">{{ event.nodeId }}</span>

          <!-- Event Type -->
          <span :class="[eventColors[event.action], 'w-16 shrink-0 font-bold']">
            {{ event.action }}
          </span>

          <!-- Circuit ID -->
          <span v-if="event.circuitId" class="text-gray-600 shrink-0">
            [{{ event.circuitId }}]
          </span>

          <!-- Details -->
          <span class="text-gray-400 flex-1 truncate">{{ event.details }}</span>

          <!-- Size -->
          <span v-if="event.size" class="text-gray-600 shrink-0">{{ event.size }}B</span>

          <!-- Duration -->
          <span v-if="event.duration" class="text-[--color-primary] shrink-0">
            ({{ formatDuration(event.duration) }})
          </span>
        </div>

        <!-- Hex Dump (expandable) -->
        <div
          v-if="showHexDump === event.id && event.payload"
          class="hex-dump bg-[--color-surface] rounded p-2 ml-6 mb-1"
        >
          <!-- Simulated hex dump since we don't have actual payload in events -->
          <div class="grid grid-cols-[60px_1fr_1fr] gap-2">
            <span class="offset">00000000</span>
            <span class="bytes">7f 45 4c 46 02 01 01 00 00 00 00 00 00 00 00 00</span>
            <span class="ascii">|.ELF............|</span>
          </div>
        </div>
      </template>
    </div>

    <!-- Event count -->
    <div class="text-xs text-gray-600 px-2 py-1 border-t border-[--color-border]">
      {{ eventsStore.recentEvents.length }} events
      <span v-if="eventsStore.filterNodeId || eventsStore.filterEventType">
        (filtered from {{ eventsStore.events.length }})
      </span>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref } from 'vue'
import { useQueryStore } from '@/stores/query'

const queryStore = useQueryStore()

const prompt = ref('')
const hops = ref(3)

async function handleSubmit() {
  if (!prompt.value.trim()) return

  await queryStore.sendQuery(prompt.value.trim(), hops.value)
  prompt.value = ''
}

function formatDuration(ms: number): string {
  if (ms < 1000) return `${ms}ms`
  return `${(ms / 1000).toFixed(2)}s`
}
</script>

<template>
  <div class="panel">
    <div class="panel-header flex justify-between items-center">
      <span>QUERY INTERFACE</span>
      <span v-if="queryStore.isLoading" class="text-warning animate-pulse-slow">
        Processing...
      </span>
    </div>

    <div class="p-4 space-y-4">
      <!-- Input Section -->
      <div class="space-y-2">
        <textarea
          v-model="prompt"
          placeholder="Enter your prompt..."
          class="w-full h-24 bg-[--color-surface] border border-[--color-border] rounded p-3 text-sm resize-none focus:border-[--color-primary] focus:outline-none"
          :disabled="queryStore.isLoading"
          @keydown.ctrl.enter="handleSubmit"
        />

        <div class="flex justify-between items-center">
          <div class="flex items-center gap-2 text-sm text-gray-500">
            <label>Hops:</label>
            <select
              v-model="hops"
              class="bg-[--color-surface] border border-[--color-border] rounded px-2 py-1"
            >
              <option :value="1">1</option>
              <option :value="2">2</option>
              <option :value="3">3</option>
            </select>
          </div>

          <button
            @click="handleSubmit"
            :disabled="queryStore.isLoading || !prompt.trim()"
            class="px-4 py-2 bg-[--color-primary] text-black font-bold rounded hover:opacity-80 disabled:opacity-50 disabled:cursor-not-allowed"
          >
            {{ queryStore.isLoading ? 'Sending...' : 'Send Query' }}
          </button>
        </div>
      </div>

      <!-- Response Section -->
      <div v-if="queryStore.recentQueries.length > 0" class="space-y-3">
        <div class="text-[--color-secondary] text-sm font-bold border-b border-[--color-border] pb-1">
          RESPONSE
        </div>

        <div
          v-for="query in queryStore.recentQueries.slice(0, 3)"
          :key="query.id"
          class="bg-[--color-surface] border border-[--color-border] rounded p-3 space-y-2"
        >
          <!-- Prompt -->
          <div class="text-xs text-gray-500">
            <span class="text-[--color-accent]">&gt;</span> {{ query.prompt }}
          </div>

          <!-- Response -->
          <div v-if="query.status === 'success'" class="text-sm whitespace-pre-wrap">
            {{ query.response }}
          </div>
          <div v-else-if="query.status === 'error'" class="text-[--color-error] text-sm">
            Error: {{ query.error }}
          </div>
          <div v-else class="text-gray-500 text-sm animate-pulse-slow">
            Processing...
          </div>

          <!-- Metadata -->
          <div v-if="query.status === 'success'" class="text-xs text-gray-600 flex gap-4 pt-2 border-t border-[--color-border]">
            <span>Circuit: <span class="text-[--color-secondary]">{{ query.circuitId }}</span></span>
            <span>Duration: <span class="text-[--color-primary]">{{ formatDuration(query.durationMs) }}</span></span>
            <span>Hops: <span class="text-[--color-accent]">{{ query.hops.join(' → ') }}</span></span>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>

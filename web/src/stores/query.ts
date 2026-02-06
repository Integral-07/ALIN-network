import { defineStore } from 'pinia'
import { ref, computed } from 'vue'
import type { QueryHistory, QueryResponse } from '@/types'

export const useQueryStore = defineStore('query', () => {
  const history = ref<QueryHistory[]>([])
  const currentQuery = ref<QueryHistory | null>(null)
  const isLoading = ref(false)
  const error = ref<string | null>(null)

  let queryIdCounter = 0

  const recentQueries = computed(() =>
    history.value.slice(-10).reverse()
  )

  async function sendQuery(prompt: string, hops: number = 3): Promise<QueryHistory> {
    isLoading.value = true
    error.value = null

    const query: QueryHistory = {
      id: `query-${++queryIdCounter}`,
      prompt,
      response: '',
      circuitId: '',
      durationMs: 0,
      hops: [],
      timestamp: new Date(),
      status: 'pending',
    }

    currentQuery.value = query
    history.value.push(query)

    try {
      console.log('[Query] Sending query:', { prompt, hops })

      const response = await fetch('/api/query', {
        method: 'POST',
        headers: {
          'Content-Type': 'application/json',
        },
        body: JSON.stringify({ prompt, hops }),
      })

      console.log('[Query] Response status:', response.status)

      if (!response.ok) {
        throw new Error(`HTTP ${response.status}: ${response.statusText}`)
      }

      const data: QueryResponse = await response.json()
      console.log('[Query] Response data:', data)

      if (data.error) {
        query.status = 'error'
        query.error = data.error
        error.value = data.error
      } else {
        query.status = 'success'
        query.response = data.response
        query.circuitId = data.circuit_id
        query.durationMs = data.duration_ms
        query.hops = data.hops
      }

    } catch (e) {
      console.error('[Query] Error:', e)
      query.status = 'error'
      query.error = e instanceof Error ? e.message : 'Unknown error'
      error.value = query.error
    } finally {
      isLoading.value = false
      currentQuery.value = null
    }

    return query
  }

  function clearHistory() {
    history.value = []
  }

  return {
    history,
    currentQuery,
    isLoading,
    error,
    recentQueries,
    sendQuery,
    clearHistory,
  }
})

// Node types
export interface NodeInfo {
  id: string
  address: string
  public_key: string
  node_type: 'entry' | 'relay' | 'exit'
}

export interface NodeStatus {
  id: string
  type: 'entry' | 'relay' | 'exit'
  address: string
  online: boolean
  currentStage: string
  pubKeyShort: string
  sessionKey: string
  cellsIn: number
  cellsOut: number
  lastLatency: number
  lastPayload: string  // Last received payload preview (hex)
  lastPayloadSize: number
}

// SSE Event types
export type EventType = 'RECV' | 'DECRYPT' | 'ROUTE' | 'FORWARD' | 'INFER' | 'SEND' | 'ERROR'

export interface SSEEvent {
  type: EventType
  timestamp: string
  node_id: string
  node_type: string
  circuit_id?: string
  details: string
  duration_us?: number
  size?: number
  payload_preview?: string
}

export interface LogEntry {
  id: string
  timestamp: Date
  nodeId: string
  nodeType: string
  action: EventType
  details: string
  circuitId?: string
  duration?: number
  size?: number
  payload?: Uint8Array
}

// Circuit types
export interface CircuitInfo {
  id: string
  shortId: string
  status: 'building' | 'active' | 'closed'
  layers: number
  maxLayers: number
  hops: string[]
  created: Date
  direction: 'outbound' | 'inbound'
}

// Query types
export interface QueryRequest {
  prompt: string
  hops?: number
}

export interface QueryResponse {
  response: string
  circuit_id: string
  duration_ms: number
  hops: string[]
  error?: string
}

export interface QueryHistory {
  id: string
  prompt: string
  response: string
  circuitId: string
  durationMs: number
  hops: string[]
  timestamp: Date
  status: 'pending' | 'success' | 'error'
  error?: string
}

// Metrics types
export interface NodeMetrics {
  nodeId: string
  nodeType: string
  cellsReceived: number
  cellsSent: number
  bytesReceived: number
  bytesSent: number
  activeCircuits: number
  totalCircuits: number
  avgEncryptTime: number
  timestamp: Date
}

// API Status
export interface ApiStatus {
  status: 'ok' | 'error'
  directory: string
  nodes_online: number
  timestamp: string
}

// SSE Port mapping
export const SSE_PORT_MAP: Record<string, number> = {
  'entry-1': 9101,
  'entry-2': 9102,
  'relay-1': 9111,
  'relay-2': 9112,
  'exit-1': 9121,
  'exit-2': 9122,
}

// API endpoints
// In development, Vite proxies /api to localhost:8081
// In production, nginx proxies /api to webapi:8081
export const API_ENDPOINTS = {
  DIRECTORY: 'http://localhost:8080',
  WEBAPI: import.meta.env.DEV ? 'http://localhost:8081' : '',
} as const

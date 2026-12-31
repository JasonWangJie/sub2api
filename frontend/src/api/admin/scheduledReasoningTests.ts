import { apiClient } from '../client'
import type { PaginatedResponse } from '@/types'

export interface ScheduledReasoningConfig {
  enabled: boolean
  manage_scheduling: boolean
  model_id: string
  reasoning_effort: string
  locale: '' | 'zh' | 'en'
  interval_minutes: number
  next_run_at: string | null
  paused: boolean
}

export interface ScheduledReasoningResult {
  id: number
  started_at: string
  model_id: string
  upstream_model: string
  reasoning_effort: string
  status: 'running' | 'passed' | 'failed' | 'inconclusive'
  reason: string
  email_status: string
  email_sent: number
  email_failed: number
}

export interface ScheduledReasoningHistory extends PaginatedResponse<ScheduledReasoningResult> {
  recent: {
    total: number
    passed: number
    failed: number
    inconclusive: number
  }
}

type SaveScheduledReasoningConfig = Pick<ScheduledReasoningConfig,
  'enabled' | 'manage_scheduling' | 'model_id' | 'reasoning_effort' | 'locale' | 'interval_minutes'> | { enabled: false }

const endpoint = (id: number) => `/admin/accounts/${id}/scheduled-reasoning-test`

export async function getScheduledReasoningConfig(id: number, signal?: AbortSignal) {
  const { data } = await apiClient.get<ScheduledReasoningConfig>(endpoint(id), { signal })
  return data
}

export async function putScheduledReasoningConfig(id: number, config: SaveScheduledReasoningConfig) {
  const { data } = await apiClient.put<ScheduledReasoningConfig>(endpoint(id), config)
  return data
}

export async function getScheduledReasoningHistory(id: number, page: number, signal?: AbortSignal) {
  const { data } = await apiClient.get<ScheduledReasoningHistory>(`${endpoint(id)}/results`,
    { params: { page, page_size: 20 }, signal })
  return data
}

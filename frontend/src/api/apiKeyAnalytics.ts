import { apiClient } from './client'
import type { ApiKey } from '@/types'

export interface KeyAnalyticsQuery {
  search?: string
  group_id?: number
  status?: ApiKey['status']
  start_date: string
  end_date: string
}

export interface KeyAnalyticsRow {
  api_key_id: number
  name: string
  group_id: number | null
  group_name: string
  actual_cost: number
  total_tokens: string
  request_count: number
}

export interface KeyAnalyticsResponse {
  items: KeyAnalyticsRow[]
  retained_from: string | null
  coverage: 'available' | 'partial' | 'unavailable'
}

export async function fetchAPIKeyAnalytics(params: KeyAnalyticsQuery, signal: AbortSignal) {
  const { data } = await apiClient.get<KeyAnalyticsResponse>('/usage/api-key-analytics', { params, signal })
  return data
}

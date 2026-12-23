import type { KeyAnalyticsRow } from '@/api/apiKeyAnalytics'
import { formatDateLocalInput } from '@/utils/format'

export const TOKEN_BILLION = 1_000_000_000n
export const analyticsPresets = ['thisMonth', 'lastMonth', 'thisQuarter', 'halfYear', 'thisYear'] as const
export type AnalyticsPreset = typeof analyticsPresets[number]

export interface NameUsage {
  name: string
  tokens: bigint
  cost: number
}

export const usageShareMetrics = ['cost', 'tokens', 'requests'] as const
export type UsageMetric = typeof usageShareMetrics[number]
export type AnalyticsView = 'prefix' | 'keys'

export const usageShareMetricLabels: Record<UsageMetric, string> = {
  cost: 'actualAmount',
  tokens: 'tokenMetric',
  requests: 'requestCount'
}
export const usageShareLabels: Record<UsageMetric, string> = {
  cost: 'costShare',
  tokens: 'tokenShare',
  requests: 'requestShare'
}

export interface UsageTotals {
  tokens: bigint
  cost: number
  requests: number
}

export interface UsageGroup extends NameUsage, UsageTotals {
  members: KeyAnalyticsRow[]
}

interface UsageSlice extends UsageTotals {
  name?: string
  otherCount?: number
}

export interface UsageShare {
  metric: UsageMetric
  total: UsageTotals
  slices: UsageSlice[]
}

export function analyticsDateRange(preset: AnalyticsPreset, now = new Date()) {
  const year = now.getFullYear()
  const month = now.getMonth()
  let end = now
  let start: Date

  switch (preset) {
    case 'lastMonth':
      start = new Date(year, month - 1, 1)
      end = new Date(year, month, 0)
      break
    case 'thisQuarter':
      start = new Date(year, Math.floor(month / 3) * 3, 1)
      break
    case 'halfYear': {
      const lastDay = new Date(year, month - 5, 0).getDate()
      start = new Date(year, month - 6, Math.min(now.getDate(), lastDay))
      break
    }
    case 'thisYear':
      start = new Date(year, 0, 1)
      break
    default:
      start = new Date(year, month, 1)
  }
  return { startDate: formatDateLocalInput(start), endDate: formatDateLocalInput(end) }
}

export function keyRowUsage(row: KeyAnalyticsRow): UsageTotals {
  return { tokens: BigInt(row.total_tokens), cost: row.actual_cost, requests: row.request_count }
}

export function totalUsage(items: UsageTotals[]): UsageTotals {
  const total: UsageTotals = { tokens: 0n, cost: 0, requests: 0 }
  for (const item of items) {
    total.tokens += item.tokens
    total.cost += item.cost
    total.requests += item.requests
  }
  return total
}

export function groupKeyUsage(rows: KeyAnalyticsRow[], prefixLength?: number): UsageGroup[] {
  const groups = new Map<string, UsageGroup>()
  for (const row of rows) {
    const name = prefixLength === undefined ? row.name : Array.from(row.name.trim()).slice(0, prefixLength).join('')
    const usage = keyRowUsage(row)
    const group = groups.get(name)
    if (group) {
      group.tokens += usage.tokens
      group.cost += usage.cost
      group.requests += usage.requests
      group.members.push(row)
    } else {
      groups.set(name, { name, ...usage, members: [row] })
    }
  }
  return [...groups.values()]
}

export function sortUsageGroups(groups: UsageGroup[], metric: UsageMetric): UsageGroup[] {
  return [...groups].sort((a, b) => {
    if (a[metric] !== b[metric]) return a[metric] > b[metric] ? -1 : 1
    if (a.name === b.name) return 0
    return a.name < b.name ? -1 : 1
  })
}

// The input is ordered by the selected metric so the remaining categories
// are the same ones that follow the leading rows in the summary table.
export function usageShare(sortedGroups: UsageGroup[], metric: UsageMetric): UsageShare {
  const remaining = sortedGroups.length > 8 ? sortedGroups.slice(7) : []
  const slices: UsageSlice[] = remaining.length
    ? [...sortedGroups.slice(0, 7), { ...totalUsage(remaining), otherCount: remaining.length }]
    : sortedGroups
  return { metric, total: totalUsage(sortedGroups), slices }
}

export function usageFraction(usage: UsageTotals, total: UsageTotals, metric: UsageMetric): number {
  const denominator = Number(total[metric])
  return denominator > 0 ? Number(usage[metric]) / denominator : 0
}

export function usagePercent(usage: UsageTotals, total: UsageTotals, metric: UsageMetric, locale: string): string {
  return new Intl.NumberFormat(locale, {
    style: 'percent', minimumFractionDigits: 1, maximumFractionDigits: 1
  }).format(usageFraction(usage, total, metric))
}

export function formatUsageMetric(usage: UsageTotals, metric: UsageMetric, locale: string): string {
  if (metric === 'tokens') return tokenBillions(usage.tokens, locale)
  if (metric === 'cost') return keyAnalyticsAmount(usage.cost, locale)
  return usage.requests.toLocaleString(locale)
}

export function tokenBillions(tokens: bigint | string, locale: string): string {
  const value = typeof tokens === 'string' ? BigInt(tokens) : tokens
  const magnitude = value < 0n ? -value : value
  const whole = (magnitude / TOKEN_BILLION).toLocaleString(locale)
  const fraction = (magnitude % TOKEN_BILLION).toString().padStart(9, '0').replace(/0+$/, '')
  const decimal = new Intl.NumberFormat(locale).formatToParts(1.5).find(part => part.type === 'decimal')?.value ?? '.'
  return (value < 0n ? '-' : '') + whole + (fraction ? decimal + fraction : '') + ' B'
}

export function keyAnalyticsAmount(value: number, locale: string): string {
  return new Intl.NumberFormat(locale, {
    style: 'currency',
    currency: 'USD',
    minimumFractionDigits: 2,
    maximumFractionDigits: Math.abs(value) >= 0.0001 ? 4 : 10
  }).format(value)
}

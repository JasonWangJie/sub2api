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

export function summarizeKeyNames(rows: KeyAnalyticsRow[]): NameUsage[] {
  const totals = new Map<string, NameUsage>()
  for (const row of rows) {
    const total = totals.get(row.name) ?? { name: row.name, tokens: 0n, cost: 0 }
    total.tokens += BigInt(row.total_tokens)
    total.cost += row.actual_cost
    totals.set(row.name, total)
  }
  return [...totals.values()].sort((a, b) => {
    if (a.tokens !== b.tokens) return a.tokens > b.tokens ? -1 : 1
    if (a.name === b.name) return 0
    return a.name < b.name ? -1 : 1
  })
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

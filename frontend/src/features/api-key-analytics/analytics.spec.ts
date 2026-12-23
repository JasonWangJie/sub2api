import { describe, expect, it } from 'vitest'
import type { KeyAnalyticsRow } from '@/api/apiKeyAnalytics'
import { analyticsDateRange, summarizeKeyNames, tokenBillions } from './analytics'
import { reportPages } from './reportPages'

function row(id: number, name: string, tokens: string, cost = 0): KeyAnalyticsRow {
  return { api_key_id: id, name, group_id: id, group_name: '组 ' + id, total_tokens: tokens, actual_cost: cost }
}

describe('API key analytics', () => {
  it('uses natural periods and clamps a six-month range at the end of February', () => {
    const january = new Date(2026, 0, 12)
    expect(analyticsDateRange('thisMonth', january)).toEqual({ startDate: '2026-01-01', endDate: '2026-01-12' })
    expect(analyticsDateRange('lastMonth', january)).toEqual({ startDate: '2025-12-01', endDate: '2025-12-31' })
    expect(analyticsDateRange('lastMonth', new Date(2024, 2, 1)).endDate).toBe('2024-02-29')
    expect(analyticsDateRange('halfYear', new Date(2024, 7, 31)).startDate).toBe('2024-02-29')
    expect(analyticsDateRange('thisQuarter', new Date(2025, 10, 30)).startDate).toBe('2025-10-01')
    expect(analyticsDateRange('thisYear', new Date(2025, 10, 30)).startDate).toBe('2025-01-01')
  })

  it('merges exactly matching names across groups and keeps integer token precision', () => {
    const rows = [row(1, 'Beta', '12', 3), row(2, 'Alpha', '12', 2),
      row(3, '项目', '9007199254740992', 4), row(4, '项目', '1', 1.5)]
    const totals = summarizeKeyNames(rows)
    expect(totals.map(item => item.name)).toEqual(['项目', 'Alpha', 'Beta'])
    expect(totals[0]).toEqual({ name: '项目', tokens: 9007199254740993n, cost: 5.5 })
    expect(tokenBillions(totals[0].tokens, 'en')).toBe('9,007,199.254740993 B')
    expect(tokenBillions('1', 'zh')).toBe('0.000000001 B')
    expect(tokenBillions('0', 'zh')).toBe('0 B')
    expect(rows).toHaveLength(4)
  })

  it('puts every category on one report chart and includes all rows and ranks', () => {
    const rows = Array.from({ length: 53 }, (_, index) => row(index, '密钥 ' + index, String(index)))
    const chart = summarizeKeyNames(rows)
    const ranked = chart.filter(item => item.tokens > 0n)
    const pages = reportPages(rows, chart, ranked)
    expect(pages.flatMap(page => page.table ?? [])).toEqual(rows)
    expect(pages.flatMap(page => page.chart ? [page.chart] : [])).toEqual([chart])
    expect(pages.flatMap(page => [...(page.podium ?? []), ...(page.ladder ?? [])])).toEqual(ranked)
    const last = pages[pages.length - 1]
    expect(last.rankOffset! + last.ladder!.length).toBe(ranked.length)
  })
})

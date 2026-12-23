import { describe, expect, it } from 'vitest'
import type { KeyAnalyticsRow } from '@/api/apiKeyAnalytics'
import { analyticsDateRange, groupKeyUsage, sortUsageGroups, tokenBillions, usagePercent, usageShare } from './analytics'
import { reportPages } from './reportPages'

function row(id: number, name: string, tokens: string, cost = 0, requests = 0): KeyAnalyticsRow {
  return { api_key_id: id, name, group_id: id, group_name: '组 ' + id, total_tokens: tokens, actual_cost: cost, request_count: requests }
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
    const totals = sortUsageGroups(groupKeyUsage(rows), 'tokens')
    expect(totals.map(item => item.name)).toEqual(['项目', 'Alpha', 'Beta'])
    expect(totals[0]).toMatchObject({ name: '项目', tokens: 9007199254740993n, cost: 5.5 })
    expect(totals[0].members.map(member => member.api_key_id)).toEqual([3, 4])
    expect(tokenBillions(totals[0].tokens, 'en')).toBe('9,007,199.254740993 B')
    expect(tokenBillions('1', 'zh')).toBe('0.000000001 B')
    expect(tokenBillions('0', 'zh')).toBe('0 B')
    expect(rows).toHaveLength(4)
  })

  it('groups by the configured Unicode prefix and ranks shares against all filtered rows', () => {
    const rows = [
      row(1, '客服甲', '1000000000', 5, 0), row(2, '定制甲', '8000000000', 3, 2),
      row(3, '客服乙', '2000000000', 3, 1), row(4, '定制乙', '1000000000', 0, 1),
      row(5, '𠮷', '0'), row(6, '𠮷甲', '0')
    ]
    const grouped = groupKeyUsage(rows, 2)
    expect(grouped.map(group => group.name)).toEqual(['客服', '定制', '𠮷', '𠮷甲'])
    expect(groupKeyUsage(rows, 1).at(-1)?.members).toHaveLength(2)
    expect(groupKeyUsage(rows, 3)).toHaveLength(6)
    const costOrder = sortUsageGroups(grouped, 'cost')
    const costShare = usageShare(costOrder, 'cost')
    expect(usagePercent(costOrder[0], costShare.total, 'cost', 'zh')).toBe('72.7%')
    expect(costShare.total).toEqual({ cost: 11, requests: 4, tokens: 12000000000n })
    const requests = sortUsageGroups(grouped, 'requests')
    expect(requests[0].name).toBe('定制')
    expect(usagePercent(requests[0], costShare.total, 'requests', 'en')).toBe('75.0%')
    expect(usagePercent(grouped[2], costShare.total, 'tokens', 'en')).toBe('0.0%')
  })

  it('preserves the share denominator with leftover categories and paginated prefix rows', () => {
    const rows = Array.from({ length: 23 }, (_, index) => row(index, '前' + String(index).padStart(2, '0') + '甲', '1', 1, 1))
    const grouped = sortUsageGroups(groupKeyUsage(rows, 3), 'cost')
    const share = usageShare(grouped, 'cost')
    expect(share.slices).toHaveLength(8)
    expect(share.slices[7]).toEqual({ tokens: 16n, cost: 16, requests: 16, otherCount: 16 })
    expect(usagePercent(grouped[0], share.total, 'cost', 'en')).toBe('4.3%')
    const pages = reportPages({ view: 'prefix', rows: grouped }, grouped, grouped)
    expect(pages.flatMap(page => page.table?.view === 'prefix' ? page.table.rows : [])).toEqual(grouped)
    expect(pages.filter(page => page.showShare)).toHaveLength(1)
    expect(pages.filter(page => page.chart)).toHaveLength(1)
  })

  it('puts every category on one report chart and includes all rows and ranks', () => {
    const rows = Array.from({ length: 53 }, (_, index) => row(index, '密钥 ' + index, String(index)))
    const chart = sortUsageGroups(groupKeyUsage(rows), 'tokens')
    const ranked = chart.filter(item => item.tokens > 0n)
    const pages = reportPages({ view: 'keys', rows }, chart, ranked)
    expect(pages.flatMap(page => page.table?.view === 'keys' ? page.table.rows : [])).toEqual(rows)
    expect(pages.flatMap(page => page.chart ? [page.chart] : [])).toEqual([chart])
    expect(pages.flatMap(page => [...(page.podium ?? []), ...(page.ladder ?? [])])).toEqual(ranked)
    const last = pages[pages.length - 1]
    expect(last.rankOffset! + last.ladder!.length).toBe(ranked.length)
  })
})

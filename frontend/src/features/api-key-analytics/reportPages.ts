import type { KeyAnalyticsRow } from '@/api/apiKeyAnalytics'
import type { NameUsage, UsageGroup, UsageShare } from './analytics'

export type AnalyticsTable =
  | { view: 'prefix'; rows: UsageGroup[] }
  | { view: 'keys'; rows: KeyAnalyticsRow[] }

export interface AnalyticsReportPage {
  table?: AnalyticsTable
  showShare?: boolean
  chart?: NameUsage[]
  podium?: NameUsage[]
  ladder?: NameUsage[]
  rankOffset?: number
}

export interface AnalyticsReport {
  pages: AnalyticsReportPage[]
  leaderTokens: bigint
  share: UsageShare
  view: AnalyticsTable['view']
  prefixLength: number
  period: string
  search: string
  group: string
  status: string
  coverage: string
  empty: string
}

export function sliceAnalyticsTable(table: AnalyticsTable, start: number, end: number): AnalyticsTable {
  return table.view === 'prefix'
    ? { view: 'prefix', rows: table.rows.slice(start, end) }
    : { view: 'keys', rows: table.rows.slice(start, end) }
}

export function reportPages(table: AnalyticsTable, names: NameUsage[], ranked: NameUsage[]): AnalyticsReportPage[] {
  if (!table.rows.length) return [{ table, showShare: true }]
  if (table.rows.length <= 6) {
    return [{
      table, showShare: true, chart: names, podium: ranked.slice(0, 3), ladder: ranked.slice(3), rankOffset: 3
    }]
  }
  const pages: AnalyticsReportPage[] = []
  for (let start = 0; start < table.rows.length; start += 18) {
    pages.push({ table: sliceAnalyticsTable(table, start, start + 18), showShare: start === 0 })
  }
  if (names.length) pages.push({ chart: names })
  pages.push({ podium: ranked.slice(0, 3), ladder: ranked.slice(3, 15), rankOffset: 3 })
  for (let start = 15; start < ranked.length; start += 22) {
    pages.push({ ladder: ranked.slice(start, start + 22), rankOffset: start })
  }
  return pages
}

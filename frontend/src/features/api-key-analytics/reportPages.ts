import type { KeyAnalyticsRow } from '@/api/apiKeyAnalytics'
import type { NameUsage } from './analytics'

export interface AnalyticsReportPage {
  table?: KeyAnalyticsRow[]
  chart?: NameUsage[]
  podium?: NameUsage[]
  ladder?: NameUsage[]
  rankOffset?: number
}

export interface AnalyticsReport {
  pages: AnalyticsReportPage[]
  leaderTokens: bigint
  period: string
  search: string
  group: string
  status: string
  coverage: string
  empty: string
}

export function reportPages(rows: KeyAnalyticsRow[], names: NameUsage[], ranked: NameUsage[]): AnalyticsReportPage[] {
  if (!rows.length) return [{ table: rows }]
  if (rows.length <= 6) {
    return [{
      table: rows, chart: names, podium: ranked.slice(0, 3), ladder: ranked.slice(3), rankOffset: 3
    }]
  }
  const pages: AnalyticsReportPage[] = []
  for (let start = 0; start < rows.length; start += 18) {
    pages.push({ table: rows.slice(start, start + 18) })
  }
  if (names.length) pages.push({ chart: names })
  pages.push({ podium: ranked.slice(0, 3), ladder: ranked.slice(3, 15), rankOffset: 3 })
  for (let start = 15; start < ranked.length; start += 22) {
    pages.push({ ladder: ranked.slice(start, start + 22), rankOffset: start })
  }
  return pages
}

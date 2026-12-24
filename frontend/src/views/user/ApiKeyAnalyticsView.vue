<template>
  <AppLayout>
    <div class="analytics-page" :class="{ 'analytics-page--dark': isDark }" :aria-busy="loading">
      <header class="analytics-header">
        <div>
          <RouterLink to="/keys" class="analytics-back">
            <Icon name="arrowLeft" size="sm" />
            {{ t('nav.apiKeys') }}
          </RouterLink>
          <h1>{{ t('apiKeyAnalytics.title') }}</h1>
        </div>
        <div class="analytics-exports">
          <button class="btn analytics-export-button" type="button" :disabled="!canExport" @click="download('image')">
            <Icon name="download" size="sm" />{{ t('apiKeyAnalytics.exportImage') }}
          </button>
          <button class="btn analytics-export-button" type="button" :disabled="!canExport" @click="download('pdf')">
            <Icon name="document" size="sm" />{{ t('apiKeyAnalytics.exportPDF') }}
          </button>
          <span v-if="exporting" role="status" class="export-progress">{{ t('apiKeyAnalytics.exporting') }}</span>
        </div>
      </header>

      <div class="analytics-panel analytics-filters">
        <div class="analytics-fields">
          <div>
            <span class="filter-label">{{ t('apiKeyAnalytics.keyName') }}</span>
            <SearchInput v-model="search" :placeholder="t('apiKeyAnalytics.search')" :max-length="100" @search="loadReport" />
          </div>
          <div>
            <label class="filter-label" for="key-analytics-group">{{ t('apiKeyAnalytics.groupFilter') }}</label>
            <Select
              id="key-analytics-group"
              v-model="group"
              :options="analyticsGroups"
              :aria-label="t('apiKeyAnalytics.groupFilter')"
              @change="loadReport"
            />
          </div>
          <div>
            <label class="filter-label" for="key-analytics-status">{{ t('apiKeyAnalytics.statusFilter') }}</label>
            <Select
              id="key-analytics-status"
              v-model="status"
              :options="statusFilterOptions"
              :aria-label="t('apiKeyAnalytics.statusFilter')"
              @change="loadReport"
            />
          </div>
        </div>
        <p v-if="groupFailed" class="group-error" role="status">
          {{ t('apiKeyAnalytics.groupError') }}
          <button class="analytics-back" type="button" @click="loadGroups">{{ t('apiKeyAnalytics.reload') }}</button>
        </p>
        <div class="analytics-dates">
          <span class="filter-label">{{ t('apiKeyAnalytics.dateFilter') }}</span>
          <DateRangePicker
            class="analytics-date-picker"
            :start-date="range.startDate"
            :end-date="range.endDate"
            :show-presets="false"
            validate-range
            @change="setRange"
          />
          <div class="date-presets" role="group" :aria-label="t('apiKeyAnalytics.dateFilter')">
            <button
              v-for="preset in analyticsPresets"
              :key="preset"
              type="button"
              :aria-pressed="selectedPreset === preset"
              @click="applyPreset(preset)"
            >{{ t('apiKeyAnalytics.' + preset) }}</button>
          </div>
        </div>
      </div>

      <div v-if="loading || (!result && !failed)" class="analytics-panel state" role="status">
        <Icon name="refresh" size="sm" class="animate-spin motion-reduce:animate-none" />
        {{ t('common.loading') }}
      </div>
      <div v-else-if="failed" class="analytics-panel state" role="alert">
        {{ t('apiKeyAnalytics.loadError') }}
        <button type="button" class="btn btn-secondary btn-sm" @click="loadReport">{{ t('apiKeyAnalytics.reload') }}</button>
      </div>
      <template v-else-if="result">
        <p v-if="result.coverage !== 'unavailable'" class="coverage-note" :class="{ 'coverage-note--limited': result.coverage === 'partial' }">
          <Icon name="calendar" size="sm" />
          {{ coverageText }}
        </p>
        <section class="analytics-panel analytics-records">
          <div class="records-toolbar">
            <h2>{{ t('apiKeyAnalytics.records') }}</h2>
            <div class="records-controls">
              <div class="records-switch" role="group" :aria-label="t('apiKeyAnalytics.viewMode')">
                <button
                  v-for="option in viewOptions"
                  :key="option.value"
                  type="button"
                  :aria-pressed="view === option.value"
                  @click="view = option.value"
                >{{ t('apiKeyAnalytics.' + option.label) }}</button>
              </div>
              <label v-if="view === 'prefix'" class="prefix-length">
                {{ t('apiKeyAnalytics.prefixLength') }}
                <input
                  type="number"
                  min="1"
                  max="100"
                  step="1"
                  :value="prefixLength"
                  @change="setPrefixLength"
                  @keydown.enter.prevent="setPrefixLength"
                />
              </label>
            </div>
            <div class="records-switch share-metric" role="group" :aria-label="t('apiKeyAnalytics.shareMetric')">
              <button
                v-for="metric in usageShareMetrics"
                :key="metric"
                type="button"
                :aria-pressed="shareMetric === metric"
                @click="shareMetric = metric"
              >{{ t('apiKeyAnalytics.' + usageShareMetricLabels[metric]) }}</button>
            </div>
          </div>
          <div class="records-layout">
            <div class="records-table">
              <div v-if="table.rows.length" class="table-scroll">
                <PrefixUsageTable v-if="visibleTable.view === 'prefix'" :groups="visibleTable.rows" :share="share" expandable />
                <KeyUsageTable v-else :rows="visibleTable.rows" :share="share" />
              </div>
              <p v-else class="state">{{ emptyText }}</p>
              <Pagination
                v-if="table.rows.length > tablePageSize"
                class="analytics-pagination"
                v-model:page="tablePage"
                v-model:page-size="tablePageSize"
                :total="table.rows.length"
                :show-page-size-selector="false"
              />
            </div>
            <KeyUsageShareChart v-if="result.coverage !== 'unavailable'" :share="share" :dark="isDark" />
          </div>
        </section>

        <section v-if="names.length" class="analytics-panel analytics-chart">
          <div class="section-heading">
            <Icon name="chartBar" size="sm" />
            <h2>{{ t('apiKeyAnalytics.compare') }}</h2>
          </div>
          <KeyUsageChart :items="names" :dark="isDark" :prefix="view === 'prefix'" />
        </section>

        <section v-if="result.items.length" class="analytics-panel analytics-rank">
          <div class="section-heading">
            <Icon name="trophy" size="sm" />
            <h2>{{ t('apiKeyAnalytics.leaderboard') }}</h2>
          </div>
          <KeyUsageLeaderboard
            v-if="ranked.length"
            :podium="ranked.slice(0, 3)"
            :rows="ladderRows"
            :offset="ladderOffset"
            :leader-tokens="ranked[0].tokens"
          />
          <p v-else class="state">{{ t('apiKeyAnalytics.noRank') }}</p>
          <Pagination
            v-if="ranked.length - 3 > ladderPageSize"
            class="analytics-pagination"
            v-model:page="ladderPage"
            v-model:page-size="ladderPageSize"
            :total="ranked.length - 3"
            :show-page-size-selector="false"
          />
        </section>
      </template>

      <Teleport to="body">
        <KeyUsageReport
          v-if="exporting"
          :report="exporting.report"
          :page="exporting.report.pages[exporting.index]"
          :index="exporting.index"
        />
      </Teleport>
    </div>
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { fetchAPIKeyAnalytics, type KeyAnalyticsQuery, type KeyAnalyticsResponse } from '@/api/apiKeyAnalytics'
import { userGroupsAPI } from '@/api/groups'
import DateRangePicker from '@/components/common/DateRangePicker.vue'
import Pagination from '@/components/common/Pagination.vue'
import SearchInput from '@/components/common/SearchInput.vue'
import Select from '@/components/common/Select.vue'
import Icon from '@/components/icons/Icon.vue'
import AppLayout from '@/components/layout/AppLayout.vue'
import { useAPIKeyFilterOptions } from '@/composables/useAPIKeyFilterOptions'
import {
  analyticsDateRange, analyticsPresets, groupKeyUsage, sortUsageGroups, usageShare,
  usageShareMetricLabels, usageShareMetrics, type AnalyticsPreset, type AnalyticsView, type UsageMetric
} from '@/features/api-key-analytics/analytics'
import type { AnalyticsExportFormat } from '@/features/api-key-analytics/exportReport'
import KeyUsageChart from '@/features/api-key-analytics/KeyUsageChart.vue'
import KeyUsageLeaderboard from '@/features/api-key-analytics/KeyUsageLeaderboard.vue'
import KeyUsageReport from '@/features/api-key-analytics/KeyUsageReport.vue'
import KeyUsageShareChart from '@/features/api-key-analytics/KeyUsageShareChart.vue'
import KeyUsageTable from '@/features/api-key-analytics/KeyUsageTable.vue'
import PrefixUsageTable from '@/features/api-key-analytics/PrefixUsageTable.vue'
import { reportPages, sliceAnalyticsTable, type AnalyticsReport, type AnalyticsTable } from '@/features/api-key-analytics/reportPages'
import { useAppStore } from '@/stores/app'
import type { Group } from '@/types'

const { t, locale } = useI18n()
const appStore = useAppStore()
const groups = ref<Group[]>([])
const groupFailed = ref(false)
const { groupFilterOptions, statusFilterOptions } = useAPIKeyFilterOptions(groups)
const analyticsGroups = computed(() => groupFilterOptions.value.map(option => ({
  ...option,
  label: option.label + (option.isMaintenance ? t('groups.maintenanceUnavailable') : '')
})))
const search = ref('')
const group = ref<number | ''>('')
const status = ref<NonNullable<KeyAnalyticsQuery['status']> | ''>('')
const range = ref(analyticsDateRange('thisMonth'))
const selectedPreset = ref<AnalyticsPreset | null>('thisMonth')
const result = shallowRef<KeyAnalyticsResponse>()
const appliedQuery = shallowRef<KeyAnalyticsQuery>()
const loading = ref(false)
const failed = ref(false)
const exporting = shallowRef<{ report: AnalyticsReport; index: number }>()
const viewOptions = [
  { value: 'prefix', label: 'prefixView' },
  { value: 'keys', label: 'detailView' }
] as const
const view = ref<AnalyticsView>('prefix')
const prefixLength = ref(2)
const shareMetric = ref<UsageMetric>('cost')
const tablePage = ref(1)
const ladderPage = ref(1)
const tablePageSize = ref(12)
const ladderPageSize = ref(16)
const isDark = ref(document.documentElement.classList.contains('dark'))
let observer: MutationObserver | undefined
let activeRequest: AbortController | undefined
let disposed = false

const query = computed<KeyAnalyticsQuery>(() => ({
  search: search.value.trim() || undefined,
  group_id: group.value === '' ? undefined : group.value,
  status: status.value || undefined,
  start_date: range.value.startDate,
  end_date: range.value.endDate
}))
const canExport = computed(() => Boolean(
  result.value && !loading.value && !failed.value && !exporting.value && query.value === appliedQuery.value
))
const keyRows = computed(() => result.value?.items ?? [])
const nameGroups = computed(() => groupKeyUsage(keyRows.value, view.value === 'prefix' ? prefixLength.value : undefined))
const names = computed(() => sortUsageGroups(nameGroups.value, 'tokens'))
const ranked = computed(() => names.value.filter(item => item.tokens > 0n))
const byShare = computed(() => sortUsageGroups(nameGroups.value, shareMetric.value))
const share = computed(() => usageShare(byShare.value, shareMetric.value))
const table = computed<AnalyticsTable>(() => view.value === 'prefix'
  ? { view: 'prefix', rows: byShare.value }
  : { view: 'keys', rows: keyRows.value })
const visibleTable = computed(() => sliceAnalyticsTable(table.value, (tablePage.value - 1) * tablePageSize.value, tablePage.value * tablePageSize.value))
const ladderOffset = computed(() => 3 + (ladderPage.value - 1) * ladderPageSize.value)
const ladderRows = computed(() => ranked.value.slice(ladderOffset.value, ladderOffset.value + ladderPageSize.value))
const emptyText = computed(() => t(result.value?.coverage === 'unavailable' ? 'apiKeyAnalytics.unavailable' : 'apiKeyAnalytics.noKeys'))
const coverageText = computed(() => {
  if (result.value?.coverage === 'unavailable') return t('apiKeyAnalytics.unavailable')
  if (result.value?.coverage === 'partial' && result.value.retained_from) {
    const start = new Intl.DateTimeFormat(locale.value, {
      year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit'
    }).format(new Date(result.value.retained_from))
    return t('apiKeyAnalytics.partial', { start, end: appliedQuery.value?.end_date })
  }
  return t('apiKeyAnalytics.available')
})

watch([view, prefixLength], () => {
  tablePage.value = 1
  ladderPage.value = 1
})

watch(shareMetric, () => {
  if (view.value === 'prefix') tablePage.value = 1
})

function setPrefixLength(event: Event) {
  const input = event.currentTarget as HTMLInputElement
  if (Number.isFinite(input.valueAsNumber)) {
    prefixLength.value = Math.max(1, Math.min(100, Math.trunc(input.valueAsNumber)))
  }
  input.value = String(prefixLength.value)
}

async function loadGroups() {
  try {
    groups.value = await userGroupsAPI.getAvailable()
    groupFailed.value = false
  } catch {
    groupFailed.value = true
  }
}

async function loadReport() {
  if (disposed) return
  const filters = query.value
  activeRequest?.abort()
  const request = new AbortController()
  activeRequest = request
  loading.value = true
  failed.value = false
  try {
    const data = await fetchAPIKeyAnalytics(filters, request.signal)
    if (request.signal.aborted) return
    appliedQuery.value = filters
    result.value = data
    tablePage.value = 1
    ladderPage.value = 1
  } catch {
    if (!request.signal.aborted) failed.value = true
  } finally {
    if (activeRequest === request) loading.value = false
  }
}

function applyPreset(preset: AnalyticsPreset) {
  selectedPreset.value = preset
  range.value = analyticsDateRange(preset)
  void loadReport()
}

function setRange(dates: { startDate: string; endDate: string }) {
  range.value = dates
  selectedPreset.value = null
  void loadReport()
}

async function download(format: AnalyticsExportFormat) {
  if (!canExport.value || !result.value || !appliedQuery.value) return
  const filters = appliedQuery.value
  const report: AnalyticsReport = {
    pages: reportPages(table.value, names.value, ranked.value),
    share: share.value,
    view: view.value,
    prefixLength: prefixLength.value,
    leaderTokens: ranked.value[0]?.tokens ?? 0n,
    period: filters.start_date + ' – ' + filters.end_date,
    search: filters.search || t('apiKeyAnalytics.anyName'),
    group: analyticsGroups.value.find(option => option.value === (filters.group_id ?? ''))?.label ?? '',
    status: statusFilterOptions.value.find(option => option.value === (filters.status ?? ''))?.label ?? '',
    coverage: coverageText.value,
    empty: emptyText.value
  }
  exporting.value = { report, index: 0 }
  try {
    const { exportAnalyticsReport } = await import('@/features/api-key-analytics/exportReport')
    const saved = await exportAnalyticsReport(format, 'api-key-analytics_' + filters.start_date + '_' + filters.end_date, report.pages.length, async index => {
      if (disposed) throw new Error('Analytics report closed')
      exporting.value = { report, index }
      await nextTick()
      await document.fonts?.ready
      const page = document.querySelector<HTMLElement>('[data-key-usage-report-sheet]')
      if (!page) throw new Error('Analytics report unavailable')
      return page
    })
    if (saved === 'archive') appStore.showInfo(t('apiKeyAnalytics.imageArchive'))
  } catch (error) {
    if (!disposed) {
      console.error('Failed to export API key analytics report', error)
      appStore.showError(t('apiKeyAnalytics.exportError'))
    }
  } finally {
    exporting.value = undefined
  }
}

onMounted(() => {
  const readTheme = () => { isDark.value = document.documentElement.classList.contains('dark') }
  readTheme()
  observer = new MutationObserver(readTheme)
  observer.observe(document.documentElement, { attributes: true, attributeFilter: ['class'] })
  void loadGroups()
  void loadReport()
})

onBeforeUnmount(() => {
  disposed = true
  observer?.disconnect()
  activeRequest?.abort()
})
</script>

<style scoped>
.analytics-page {
  --usage-surface: #fbfdff;
  --usage-raised: #fff;
  --usage-title: #142b41;
  --usage-muted: #49657b;
  --usage-border: #d4e4eb;
  --usage-subtle: #edf5f8;
  --usage-token: #086b74;
  --usage-selection: #dcf1f1;
  --usage-aura: rgba(29, 161, 166, .17);
  --usage-shadow: 0 8px 26px rgba(31, 71, 93, .06);
  display: grid;
  gap: clamp(.75rem, 1.5vw, 1.15rem);
  width: min(100%, 92rem);
  margin-inline: auto;
  min-width: 0;
  color: var(--usage-title);
  color-scheme: light;
}
.analytics-page--dark {
  --usage-surface: #101c2c;
  --usage-raised: #142338;
  --usage-title: #e9f4fa;
  --usage-muted: #a1b8ca;
  --usage-border: #2b4055;
  --usage-subtle: #18293d;
  --usage-token: #70e2d1;
  --usage-selection: #1a3b47;
  --usage-aura: rgba(45, 194, 179, .16);
  --usage-shadow: 0 8px 28px rgba(2, 9, 20, .3);
  color-scheme: dark;
}
.analytics-header {
  display: flex;
  justify-content: space-between;
  align-items: end;
  flex-wrap: wrap;
  gap: .75rem 1rem;
  position: relative;
  padding: clamp(1rem, 2.7vw, 1.85rem);
  border: 1px solid var(--usage-border);
  border-radius: 1rem;
  background:
    radial-gradient(ellipse at 13% 0%, var(--usage-aura), transparent 63%),
    linear-gradient(112deg, var(--usage-raised), var(--usage-surface));
  box-shadow: var(--usage-shadow);
}
.analytics-header::before {
  position: absolute;
  width: 3px;
  inset: 1rem auto 1rem 0;
  border-radius: 0 3px 3px 0;
  background: var(--usage-token);
  content: '';
}
.analytics-header h1 {
  margin-top: .35rem;
  font-size: clamp(1.65rem, 4.4vw, 2.4rem);
  line-height: 1.17;
  font-weight: 750;
  letter-spacing: -.027em;
}
.analytics-back { display: inline-flex; align-items: center; gap: .35rem; color: var(--usage-token); font-size: .875rem; font-weight: 600; }
.analytics-back:hover { text-decoration: underline; }
.analytics-exports { display: flex; flex-wrap: wrap; gap: .5rem; align-items: center; }
.analytics-export-button {
  gap: .45rem;
  border: 1px solid var(--usage-border);
  background: var(--usage-raised);
  color: var(--usage-title);
}
.analytics-export-button:not(:disabled):hover { border-color: var(--usage-token); background: var(--usage-selection); }
.analytics-export-button svg { color: var(--usage-token); }
.export-progress, .group-error { font-size: .8125rem; color: var(--usage-muted); }
.group-error { margin-top: .6rem; }
.analytics-panel { min-width: 0; border: 1px solid var(--usage-border); border-radius: .9rem; background: var(--usage-surface); box-shadow: var(--usage-shadow); }
.analytics-filters, .analytics-records, .analytics-chart, .analytics-rank { padding: clamp(.72rem, 1.8vw, 1.15rem); }
.analytics-fields { display: grid; grid-template-columns: minmax(0, 2fr) repeat(2, minmax(0, 1fr)); gap: .65rem; }
.analytics-fields > div { min-width: 0; }
.analytics-fields :deep(.input),
.analytics-fields :deep(.select-trigger),
.analytics-date-picker :deep(.date-picker-trigger),
.analytics-date-picker :deep(.date-picker-input) {
  border-color: var(--usage-border);
  background: var(--usage-raised);
  color: var(--usage-title);
}
.analytics-fields :deep(.input::placeholder) { color: var(--usage-muted); opacity: .85; }
.analytics-date-picker :deep(.date-picker-dropdown) {
  border-color: var(--usage-border);
  background: var(--usage-surface);
  min-width: min(20rem, calc(100vw - 3.5rem));
}
.analytics-date-picker :deep(.date-picker-field) { min-width: 0; }
.filter-label { display: block; margin-bottom: .3rem; font-size: .8rem; font-weight: 650; color: var(--usage-muted); }
.analytics-dates { display: flex; align-items: center; flex-wrap: wrap; gap: .45rem .8rem; margin-top: .85rem; }
.analytics-dates > .filter-label { margin: 0; }
.date-presets { display: flex; flex-wrap: wrap; gap: .3rem; }
.date-presets button {
  border: 1px solid var(--usage-border);
  border-radius: .45rem;
  color: var(--usage-muted);
  padding: .26rem .56rem;
  font-size: .8125rem;
}
.date-presets button:hover { background: var(--usage-subtle); }
.date-presets button[aria-pressed='true'] { border-color: var(--usage-token); color: var(--usage-token); background: var(--usage-selection); font-weight: 650; }
.coverage-note {
  display: flex;
  gap: .38rem;
  align-items: center;
  padding: .1rem .4rem;
  color: var(--usage-muted);
  font-size: .82rem;
}
.coverage-note svg { flex: 0 0 auto; }
.coverage-note--limited { background: var(--usage-subtle); border-radius: .45rem; padding: .55rem .65rem; color: var(--usage-title); }
.analytics-page h2 { font-size: 1.04rem; font-weight: 700; line-height: 1.25; }
.records-toolbar, .records-controls { display: flex; align-items: center; flex-wrap: wrap; gap: .5rem .8rem; }
.records-toolbar { margin-bottom: .9rem; }
.records-toolbar h2 { margin-inline-end: .35rem; }
.records-switch {
  display: inline-flex;
  flex-wrap: wrap;
  gap: .15rem;
  padding: .16rem;
  border: 1px solid var(--usage-border);
  border-radius: .55rem;
  background: var(--usage-subtle);
}
.records-switch button { padding: .32rem .58rem; border-radius: .38rem; color: var(--usage-muted); font-size: .76rem; }
.records-switch button:hover { color: var(--usage-title); }
.records-switch button[aria-pressed='true'] { background: var(--usage-selection); color: var(--usage-token); font-weight: 700; }
.share-metric { margin-inline-start: auto; }
.prefix-length { display: inline-flex; align-items: center; gap: .38rem; color: var(--usage-muted); font-size: .78rem; }
.prefix-length input {
  width: 3.55rem;
  padding: .25rem .25rem .25rem .4rem;
  border: 1px solid var(--usage-border);
  border-radius: .4rem;
  background: var(--usage-raised);
  color: var(--usage-title);
  font-variant-numeric: tabular-nums;
}
.records-layout { display: grid; align-items: start; gap: .85rem; }
.records-table { min-width: 0; border: 1px solid var(--usage-border); border-radius: .7rem; overflow: hidden; background: var(--usage-surface); }
.table-scroll { overflow-x: auto; }
.section-heading { display: flex; align-items: center; gap: .6rem; margin-bottom: .95rem; }
.section-heading > svg { color: var(--usage-token); }
.analytics-chart { background: linear-gradient(150deg, var(--usage-surface) 55%, var(--usage-subtle)); }
.analytics-pagination { background: var(--usage-surface); border-color: var(--usage-border); }
.analytics-rank :deep(nav) { box-shadow: none; }
.analytics-page button:focus-visible,
.analytics-page a:focus-visible,
.analytics-page input:focus-visible {
  outline: 2px solid var(--usage-token);
  outline-offset: 2px;
}
.state { display: flex; min-height: 5rem; align-items: center; justify-content: center; gap: .55rem; padding: 1rem; font-size: .875rem; color: var(--usage-muted); }
@media (min-width: 1150px) {
  .records-layout:has(.usage-share) { grid-template-columns: minmax(0, 1fr) minmax(238px, 26%); }
}
@media (max-width: 639px) {
  .analytics-fields { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .analytics-fields > div:first-child { grid-column: 1 / -1; }
  .analytics-dates > .filter-label { flex-basis: 100%; }
  .records-toolbar h2 { flex-basis: 100%; }
  .share-metric { margin-inline-start: 0; }
  .analytics-exports { gap: .4rem; }
  .analytics-export-button { padding-inline: .68rem; }
}
</style>

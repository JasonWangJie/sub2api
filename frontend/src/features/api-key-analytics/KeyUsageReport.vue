<template>
  <div class="report-host" data-key-usage-report-host aria-hidden="true">
    <article class="report-sheet" data-key-usage-report-sheet>
      <header class="report-header">
        <h1>{{ t('apiKeyAnalytics.title') }}</h1>
        <span>{{ t('apiKeyAnalytics.reportPage', { page: index + 1 }) }}</span>
      </header>
      <dl class="report-filters">
        <div><dt>{{ t('apiKeyAnalytics.dateFilter') }}</dt><dd>{{ report.period }}</dd></div>
        <div><dt>{{ t('apiKeyAnalytics.keyName') }}</dt><dd>{{ report.search }}</dd></div>
        <div><dt>{{ t('apiKeyAnalytics.groupFilter') }}</dt><dd>{{ report.group }}</dd></div>
        <div><dt>{{ t('apiKeyAnalytics.statusFilter') }}</dt><dd>{{ report.status }}</dd></div>
        <div>
          <dt>{{ t('apiKeyAnalytics.viewMode') }}</dt>
          <dd>
            {{ report.view === 'prefix'
              ? t('apiKeyAnalytics.reportPrefixView', { count: report.prefixLength })
              : t('apiKeyAnalytics.detailView') }}
          </dd>
        </div>
        <div><dt>{{ t('apiKeyAnalytics.shareMetric') }}</dt><dd>{{ t('apiKeyAnalytics.' + usageShareMetricLabels[report.share.metric]) }}</dd></div>
      </dl>
      <p class="report-coverage">{{ report.coverage }}</p>

      <section v-if="page.table && (page.table.rows.length || report.empty !== report.coverage)">
        <h2>{{ t('apiKeyAnalytics.records') }}</h2>
        <div :class="{ 'report-records': page.showShare }">
          <div>
            <p v-if="!page.table.rows.length">{{ report.empty }}</p>
            <PrefixUsageTable v-else-if="page.table.view === 'prefix'" :groups="page.table.rows" :share="report.share" />
            <KeyUsageTable v-else :rows="page.table.rows" :share="report.share" />
          </div>
          <KeyUsageShareChart v-if="page.showShare" :share="report.share" report />
        </div>
      </section>

      <section v-if="page.chart?.length" class="report-chart">
        <h2>{{ t('apiKeyAnalytics.compare') }}</h2>
        <KeyUsageChart :items="page.chart" report />
      </section>

      <section v-if="page.podium || page.ladder">
        <h2>{{ t('apiKeyAnalytics.leaderboard') }}</h2>
        <KeyUsageLeaderboard
          v-if="page.podium?.length || page.ladder?.length"
          :podium="page.podium ?? []"
          :rows="page.ladder ?? []"
          :offset="page.rankOffset ?? 0"
          :leader-tokens="report.leaderTokens"
        />
        <p v-else>{{ t('apiKeyAnalytics.noRank') }}</p>
      </section>
    </article>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import KeyUsageChart from './KeyUsageChart.vue'
import KeyUsageLeaderboard from './KeyUsageLeaderboard.vue'
import KeyUsageShareChart from './KeyUsageShareChart.vue'
import KeyUsageTable from './KeyUsageTable.vue'
import PrefixUsageTable from './PrefixUsageTable.vue'
import { usageShareMetricLabels } from './analytics'
import type { AnalyticsReport, AnalyticsReportPage } from './reportPages'

defineProps<{ report: AnalyticsReport; page: AnalyticsReportPage; index: number }>()
const { t } = useI18n()
</script>

<style scoped>
.report-host { position: fixed; top: 0; left: -1100px; pointer-events: none; }
.report-sheet {
  box-sizing: border-box;
  width: 900px;
  padding: 24px 26px;
  background: #fff;
  color: #14253b;
  color-scheme: light;
  font: 14px/1.4 'Sora', 'Microsoft YaHei', sans-serif;
}
.report-header { display: flex; justify-content: space-between; align-items: baseline; border-bottom: 3px solid #137fa4; padding-bottom: 8px; }
.report-header h1 { font-size: 26px; font-weight: 700; margin: 0; }
.report-header span { color: #496581; }
.report-filters { display: grid; grid-template-columns: 1.1fr 1.15fr 1fr .75fr; gap: 12px; margin: 12px 0; }
.report-filters dt { font-size: 12px; color: #496581; }
.report-filters dd { margin: 0; font-weight: 600; overflow-wrap: anywhere; }
.report-coverage { background: #eaf4fb; padding: 8px 10px; color: #36516f; }
.report-sheet section { margin-top: 13px; }
.report-sheet h2 { margin: 0 0 6px; font-size: 17px; font-weight: 700; }
.report-records { display: grid; grid-template-columns: minmax(0, 1fr) 245px; align-items: start; gap: 12px; }
.report-chart h2 { padding-bottom: 4px; }
</style>

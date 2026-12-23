<template>
  <table class="key-usage-table">
    <thead>
      <tr>
        <th scope="col">{{ t('apiKeyAnalytics.keyName') }}</th>
        <th scope="col">{{ t('apiKeyAnalytics.groupFilter') }}</th>
        <th scope="col" class="numeric">{{ t('apiKeyAnalytics.requestCount') }}</th>
        <th scope="col" class="numeric">{{ t('apiKeyAnalytics.actualAmount') }}</th>
        <th scope="col" class="numeric">{{ t('apiKeyAnalytics.tokenMetric') }}</th>
        <th v-if="share" scope="col" class="numeric">{{ t('apiKeyAnalytics.' + usageShareLabels[share.metric]) }}</th>
      </tr>
    </thead>
    <tbody>
      <tr v-for="row in rows" :key="row.api_key_id">
        <th scope="row">{{ row.name }}</th>
        <td><span class="key-usage-group">{{ groupName(row) }}</span></td>
        <td class="numeric">{{ row.request_count.toLocaleString(locale) }}</td>
        <td class="numeric">{{ keyAnalyticsAmount(row.actual_cost, locale) }}</td>
        <td class="numeric usage-value">{{ tokenBillions(row.total_tokens, locale) }}</td>
        <td v-if="share" class="numeric usage-value">
          {{ usagePercent(keyRowUsage(row), share.total, share.metric, locale) }}
        </td>
      </tr>
    </tbody>
  </table>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import type { KeyAnalyticsRow } from '@/api/apiKeyAnalytics'
import { keyAnalyticsAmount, keyRowUsage, tokenBillions, usagePercent, usageShareLabels, type UsageShare } from './analytics'

defineProps<{ rows: KeyAnalyticsRow[]; share?: UsageShare }>()
const { t, locale } = useI18n()

function groupName(row: KeyAnalyticsRow): string {
  if (row.group_id === null) return t('keys.noGroup')
  return row.group_name || t('apiKeyAnalytics.missingGroup', { id: row.group_id })
}
</script>

<style scoped src="./keyUsageTable.css"></style>
<style scoped>
.key-usage-group {
  display: inline-block;
  max-width: 100%;
  padding: .14rem .48rem;
  color: var(--usage-muted, #496581);
  background: var(--usage-subtle, #f1f6fb);
  border-radius: .3rem;
}
</style>

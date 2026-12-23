<template>
  <table class="key-usage-table">
    <thead>
      <tr>
        <th scope="col">{{ t('apiKeyAnalytics.keyName') }}</th>
        <th scope="col">{{ t('apiKeyAnalytics.groupFilter') }}</th>
        <th scope="col">{{ t('apiKeyAnalytics.amount') }}</th>
        <th scope="col">{{ t('apiKeyAnalytics.tokens') }}</th>
      </tr>
    </thead>
    <tbody>
      <tr v-for="row in rows" :key="row.api_key_id">
        <th scope="row">{{ row.name }}</th>
        <td><span class="key-usage-group">{{ groupName(row) }}</span></td>
        <td>{{ keyAnalyticsAmount(row.actual_cost, locale) }}</td>
        <td>{{ tokenBillions(row.total_tokens, locale) }}</td>
      </tr>
    </tbody>
  </table>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import type { KeyAnalyticsRow } from '@/api/apiKeyAnalytics'
import { keyAnalyticsAmount, tokenBillions } from './analytics'

defineProps<{ rows: KeyAnalyticsRow[] }>()
const { t, locale } = useI18n()

function groupName(row: KeyAnalyticsRow): string {
  if (row.group_id === null) return t('keys.noGroup')
  return row.group_name || t('apiKeyAnalytics.missingGroup', { id: row.group_id })
}
</script>

<style scoped>
.key-usage-table { width: 100%; border-collapse: collapse; font-size: .875rem; }
.key-usage-table thead { color: var(--usage-muted, #496581); background: var(--usage-subtle, #f1f6fb); }
.key-usage-table th, .key-usage-table td {
  padding: .72rem .95rem;
  border-bottom: 1px solid var(--usage-border, #dce6f0);
  text-align: start;
  overflow-wrap: anywhere;
}
.key-usage-table th:first-child { width: 36%; }
.key-usage-table thead th { font-weight: 600; }
.key-usage-table tbody th { font-weight: 650; }
.key-usage-table tbody tr:last-child > * { border-bottom-color: transparent; }
.key-usage-table :is(th, td):nth-child(n+3) { text-align: end; white-space: nowrap; font-variant-numeric: tabular-nums; }
.key-usage-table td:last-child { color: var(--usage-token, #075d79); font-weight: 650; }
.key-usage-group {
  display: inline-block;
  max-width: 100%;
  padding: .14rem .48rem;
  color: var(--usage-muted, #496581);
  background: var(--usage-subtle, #f1f6fb);
  border-radius: .3rem;
}
@media (max-width: 639px) {
  .key-usage-table th, .key-usage-table td { padding: .58rem .4rem; }
  .key-usage-table { font-size: .78rem; }
}
</style>

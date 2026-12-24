<template>
  <table class="key-usage-table">
    <thead>
      <tr>
        <th scope="col">{{ t('apiKeyAnalytics.namePrefix') }}</th>
        <th scope="col" class="numeric">{{ t('apiKeyAnalytics.keyCount') }}</th>
        <th scope="col" class="numeric">{{ t('apiKeyAnalytics.requestCount') }}</th>
        <th scope="col" class="numeric">{{ t('apiKeyAnalytics.actualAmount') }}</th>
        <th scope="col" class="numeric">{{ t('apiKeyAnalytics.tokenMetric') }}</th>
        <th scope="col" class="numeric">{{ t('apiKeyAnalytics.' + usageShareLabels[share.metric]) }}</th>
      </tr>
    </thead>
    <tbody>
      <template v-for="group in groups" :key="group.name">
        <tr :class="{ 'expandable-row': expandable, 'expanded-row': expanded === group.name }" @click="expandable && toggle(group.name)">
          <th scope="row">
            <button
              v-if="expandable"
              class="prefix-toggle"
              type="button"
              :aria-expanded="expanded === group.name"
              @click.stop="toggle(group.name)"
            >
              <Icon name="chevronRight" size="xs" class="prefix-chevron" aria-hidden="true" />
              <span>{{ group.name || t('apiKeyAnalytics.blankPrefix') }}</span>
            </button>
            <span v-else>{{ group.name || t('apiKeyAnalytics.blankPrefix') }}</span>
          </th>
          <td class="numeric">{{ group.members.length.toLocaleString(locale) }}</td>
          <td class="numeric">{{ group.requests.toLocaleString(locale) }}</td>
          <td class="numeric">{{ keyAnalyticsAmount(group.cost, locale) }}</td>
          <td class="numeric">{{ tokenBillions(group.tokens, locale) }}</td>
          <td class="numeric usage-value">{{ usagePercent(group, share.total, share.metric, locale) }}</td>
        </tr>
        <tr v-if="expandable && expanded === group.name" class="prefix-members">
          <td colspan="6">
            <KeyUsageTable :rows="group.members" />
          </td>
        </tr>
      </template>
    </tbody>
  </table>
</template>

<script setup lang="ts">
import { ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import KeyUsageTable from './KeyUsageTable.vue'
import { keyAnalyticsAmount, tokenBillions, usagePercent, usageShareLabels, type UsageGroup, type UsageShare } from './analytics'

const props = defineProps<{ groups: UsageGroup[]; share: UsageShare; expandable?: boolean }>()
const { t, locale } = useI18n()
const expanded = ref<string | null>(null)

function toggle(name: string) {
  expanded.value = expanded.value === name ? null : name
}

watch(() => props.groups, () => { expanded.value = null })
</script>

<style scoped src="./keyUsageTable.css"></style>
<style scoped>
.expandable-row { cursor: pointer; }
.expandable-row:hover { background: var(--usage-subtle, #f1f6fb); }
.expanded-row { background: var(--usage-selection, #dcf1f1); }
.prefix-toggle {
  display: inline-flex;
  align-items: start;
  gap: .38rem;
  text-align: start;
  overflow-wrap: anywhere;
}
.prefix-chevron { flex-shrink: 0; margin-top: .24rem; color: var(--usage-token, #075d79); transition: transform .15s ease; }
.prefix-toggle[aria-expanded='true'] .prefix-chevron { transform: rotate(90deg); }
.prefix-members > td {
  padding: .25rem .5rem .55rem 1.15rem;
  background: var(--usage-subtle, #f1f6fb);
  border-bottom: 1px solid var(--usage-border, #dce6f0);
  border-inline-start: 2px solid var(--usage-token, #075d79);
}
.prefix-members :deep(.key-usage-table) { background: var(--usage-raised, #fff); }
@media (prefers-reduced-motion: reduce) { .prefix-chevron { transition: none; } }
</style>

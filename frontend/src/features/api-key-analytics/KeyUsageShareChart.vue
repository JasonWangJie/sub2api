<template>
  <section class="usage-share" :class="{ 'usage-share--report': report }">
    <h3>{{ t('apiKeyAnalytics.' + usageShareLabels[share.metric]) }}</h3>
    <template v-if="canDraw">
      <div class="usage-ring">
        <canvas ref="canvas" :width="ringSize" :height="ringSize" aria-hidden="true" />
        <div class="usage-ring-center">
          <span>{{ t('apiKeyAnalytics.metricTotal', { metric: t('apiKeyAnalytics.' + usageShareMetricLabels[share.metric]) }) }}</span>
          <strong>{{ formatUsageMetric(share.total, share.metric, locale) }}</strong>
        </div>
      </div>
      <ul class="usage-share-legend">
        <li v-for="(slice, index) in share.slices" :key="index">
          <i aria-hidden="true" :style="{ backgroundColor: sliceColor(index) }"></i>
          <span>{{ labels[index] }}</span>
          <strong>{{ usagePercent(slice, share.total, share.metric, locale) }}</strong>
        </li>
      </ul>
    </template>
    <p v-else class="no-distribution">{{ t('apiKeyAnalytics.noShare') }}</p>
  </section>
</template>

<script setup lang="ts">
import { computed, ref, watchEffect } from 'vue'
import { useI18n } from 'vue-i18n'
import { ArcElement, Chart, DoughnutController, Tooltip } from 'chart.js'
import { formatUsageMetric, usageFraction, usagePercent, usageShareLabels, usageShareMetricLabels, type UsageShare } from './analytics'

Chart.register(ArcElement, DoughnutController, Tooltip)
const props = defineProps<{ share: UsageShare; dark?: boolean; report?: boolean }>()
const { t, locale } = useI18n()
const canvas = ref<HTMLCanvasElement>()
const ringSize = 184
const lightColors = ['#168a93', '#526bc7', '#d18b38', '#8f63ba', '#558642', '#c76773', '#317ba8', '#75899e']
const darkColors = ['#49d3bf', '#8da5ff', '#efb467', '#bd91e4', '#9dca71', '#ec8c9b', '#70bddd', '#829bb3']
const colors = computed(() => props.dark ? darkColors : lightColors)
const labels = computed(() => props.share.slices.map(slice => slice.name === undefined
  ? t('apiKeyAnalytics.otherCategories', { count: slice.otherCount })
  : slice.name || t('apiKeyAnalytics.blankPrefix')))
const values = computed(() => props.share.slices.map(slice => usageFraction(slice, props.share.total, props.share.metric)))
const canDraw = computed(() => values.value.some(value => value > 0) && values.value.every(value => value >= 0))

function sliceColor(index: number) {
  return props.share.slices[index].otherCount ? colors.value[7] : colors.value[index]
}

watchEffect(onCleanup => {
  if (!canvas.value || !canDraw.value) return
  const share = props.share
  const chart = new Chart(canvas.value, {
    type: 'doughnut',
    data: {
      labels: labels.value,
      datasets: [{
        data: values.value,
        backgroundColor: values.value.map((_, index) => sliceColor(index)),
        borderColor: props.dark ? '#142338' : '#fff',
        borderWidth: 2,
        hoverOffset: props.report ? 0 : 3
      }]
    },
    options: {
      cutout: '74%',
      responsive: false,
      animation: false,
      devicePixelRatio: 2,
      locale: locale.value,
      plugins: {
        legend: { display: false },
        tooltip: {
          enabled: !props.report,
          callbacks: {
            label: ({ dataIndex }) => {
              const slice = share.slices[dataIndex]
              return formatUsageMetric(slice, share.metric, locale.value)
                + ' · ' + usagePercent(slice, share.total, share.metric, locale.value)
            }
          }
        }
      }
    }
  })
  onCleanup(() => chart.destroy())
}, { flush: 'post' })
</script>

<style scoped>
.usage-share {
  min-width: 0;
  padding: .9rem;
  border: 1px solid var(--usage-border, #dce6f0);
  border-radius: .7rem;
  background:
    radial-gradient(ellipse at 50% 26%, var(--usage-aura, transparent), transparent 63%),
    linear-gradient(148deg, var(--usage-raised, #fff) 40%, var(--usage-subtle, #eef5fa));
}
.usage-share h3 { margin: 0; font-size: .9rem; font-weight: 700; }
.usage-ring { position: relative; width: 184px; height: 184px; margin: .65rem auto .55rem; }
.usage-ring-center {
  position: absolute;
  inset: 25% 15%;
  display: flex;
  flex-direction: column;
  justify-content: center;
  gap: .15rem;
  text-align: center;
  pointer-events: none;
}
.usage-ring-center span { color: var(--usage-muted, #496581); font-size: .68rem; }
.usage-ring-center strong { font: 700 clamp(.86rem, 1.45vw, 1.14rem) / 1.2 'Oxanium', 'Sora', sans-serif; overflow-wrap: anywhere; }
.usage-share-legend { display: grid; gap: .38rem; margin: 0; padding: .55rem 0 0; border-top: 1px solid var(--usage-border, #dce6f0); list-style: none; }
.usage-share-legend li {
  display: grid;
  grid-template-columns: .5rem minmax(0, 1fr) auto;
  align-items: baseline;
  gap: .45rem;
  font-size: .75rem;
  overflow-wrap: anywhere;
}
.usage-share-legend i { width: .5rem; height: .5rem; border-radius: 2px; }
.usage-share-legend strong { color: var(--usage-token, #075d79); font-variant-numeric: tabular-nums; }
.no-distribution { display: grid; place-items: center; min-height: 7rem; color: var(--usage-muted, #496581); font-size: .8rem; text-align: center; }
.usage-share--report { padding: .65rem; }
</style>

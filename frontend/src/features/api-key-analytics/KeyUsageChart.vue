<template>
  <div class="usage-chart" :class="{ 'usage-chart--report': report }">
    <div class="chart-legend" :aria-label="t('apiKeyAnalytics.compare')">
      <span><i class="legend-bar" aria-hidden="true"></i>{{ t('apiKeyAnalytics.tokens') }} (B)</span>
      <span><i class="legend-line" aria-hidden="true"></i>{{ t('apiKeyAnalytics.amount') }} (USD)</span>
    </div>
    <div
      ref="viewport"
      class="chart-viewport"
      :class="{ 'chart-viewport--scroll': scrollable }"
      :tabindex="scrollable ? 0 : undefined"
      :aria-label="scrollable ? scrollLabel : undefined"
      @scroll.passive="scrollChart"
    >
      <div class="chart-track" :style="{ width: trackWidth }">
        <div class="chart-plot" :style="{ width: report ? undefined : viewportWidth + 'px' }">
          <canvas
            ref="canvas"
            role="img"
            :aria-label="t('apiKeyAnalytics.compare')"
            :width="report ? reportWidth : undefined"
            :height="report ? reportHeight : undefined"
          />
        </div>
      </div>
    </div>
    <div v-if="scrollable" class="chart-navigation">
      <span>{{ scrollLabel }}</span>
      <input
        type="range"
        min="0"
        :max="lastOffset"
        :value="offset"
        :aria-label="scrollLabel"
        :aria-valuetext="t(prefix ? 'apiKeyAnalytics.chartPrefixPosition' : 'apiKeyAnalytics.chartPosition', { start: offset + 1, end: offset + visibleCount })"
        @input="moveChart"
      />
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch, watchEffect } from 'vue'
import { useElementSize } from '@vueuse/core'
import { useI18n } from 'vue-i18n'
import {
  Chart, BarController, BarElement, CategoryScale, LinearScale, LineController,
  LineElement, PointElement, Tooltip, type ChartConfiguration, type ScriptableContext
} from 'chart.js'
import { keyAnalyticsAmount, tokenBillions, TOKEN_BILLION, type NameUsage } from './analytics'

Chart.register(
  BarController, BarElement, CategoryScale, LinearScale, LineController,
  LineElement, PointElement, Tooltip
)

const props = defineProps<{
  items: NameUsage[]
  dark?: boolean
  report?: boolean
  prefix?: boolean
}>()

const { t, locale } = useI18n()
const scrollLabel = computed(() => t(props.prefix ? 'apiKeyAnalytics.chartPrefixScroll' : 'apiKeyAnalytics.chartScroll', { count: props.items.length }))
const canvas = ref<HTMLCanvasElement>()
const viewport = ref<HTMLElement>()
const { width } = useElementSize(viewport)
const reportWidth = 848
const reportHeight = 340
const categoryWidth = 76
const axisSpace = 146
const viewportWidth = computed(() => Math.floor(width.value))
const narrow = computed(() => viewportWidth.value < 520)
const visibleCount = computed(() => {
  const plotWidth = viewportWidth.value - (narrow.value ? 120 : axisSpace)
  return Math.min(props.items.length, Math.max(2, Math.floor(plotWidth / (narrow.value ? 64 : categoryWidth))))
})
const scrollable = computed(() => !props.report && props.items.length > visibleCount.value)
const lastOffset = computed(() => props.items.length - visibleCount.value)
const trackWidth = computed(() => scrollable.value
  ? (viewportWidth.value + lastOffset.value * categoryWidth) + 'px'
  : '100%'
)
const offset = ref(0)
let chart: Chart<'bar' | 'line', number[], string> | undefined

function scrollChart() {
  if (scrollable.value) {
    offset.value = Math.min(lastOffset.value, Math.max(0, Math.round((viewport.value?.scrollLeft ?? 0) / categoryWidth)))
  }
}

function moveChart(event: Event) {
  const input = event.currentTarget as HTMLInputElement
  if (viewport.value) viewport.value.scrollLeft = input.valueAsNumber * categoryWidth
}

watch(offset, first => {
  const scale = chart?.options.scales?.x
  if (scale) {
    scale.min = first
    scale.max = first + visibleCount.value - 1
    chart?.update('none')
  }
})

watch(() => props.items, () => {
  if (viewport.value) viewport.value.scrollLeft = 0
  offset.value = 0
})

function wrapLabel(label: string, width: number, measure: (value: string) => number, maxLines: number): string[] {
  const lines: string[] = []
  let line = ''
  for (const character of label) {
    if (line && measure(line + character) > width) {
      if (lines.length === maxLines - 1) {
        const ending = Array.from(line)
        while (ending.length && measure(ending.join('') + '…') > width) ending.pop()
        return [...lines, ending.join('') + '…']
      }
      lines.push(line)
      line = ''
    }
    line += character
  }
  return [...lines, line]
}

function barGradient({ chart }: ScriptableContext<'bar'>) {
  if (!chart.chartArea) return props.dark ? '#42e7d0' : '#0ea7ad'
  const gradient = chart.ctx.createLinearGradient(0, chart.chartArea.top, 0, chart.chartArea.bottom)
  gradient.addColorStop(0, props.dark ? '#63f3d8' : '#14bbb5')
  gradient.addColorStop(1, props.dark ? '#12668f' : '#0e729c')
  return gradient
}

watchEffect(() => {
  if (!canvas.value || (!props.report && !viewportWidth.value)) return
  chart?.destroy()
  const tokenValue = (item: NameUsage) => Number(item.tokens) / Number(TOKEN_BILLION)
  const text = props.dark ? '#b1c9db' : '#425973'
  const grid = props.dark ? 'rgba(170, 196, 226, .16)' : 'rgba(72, 105, 144, .14)'
  const accent = props.dark ? '#6cf4d9' : '#0b7880'
  const costColor = props.dark ? '#ffbc78' : '#bb4c17'
  const limits = props.items.reduce((range, item) => ({
    tokens: Math.max(range.tokens, tokenValue(item)), cost: Math.max(range.cost, item.cost),
    minCost: Math.min(range.minCost, item.cost)
  }), { tokens: 0, cost: 0, minCost: 0 })
  const labelDigits = new Intl.NumberFormat(locale.value, { maximumFractionDigits: 9 })
  const labels = props.items.map(item => item.name)
  const count = props.report ? labels.length : visibleCount.value
  const first = scrollable.value
    ? Math.min(lastOffset.value, Math.max(0, Math.round((viewport.value?.scrollLeft ?? 0) / categoryWidth)))
    : 0
  const rotate = props.report && count > 10

  const config: ChartConfiguration<'bar' | 'line', number[], string> = {
    type: 'bar',
    data: {
      labels,
      datasets: [
        {
          type: 'bar',
          label: t('apiKeyAnalytics.tokens') + ' (B)',
          yAxisID: 'tokens',
          data: props.items.map(tokenValue),
          backgroundColor: barGradient,
          borderRadius: 4,
          maxBarThickness: 30,
          order: 2
        },
        {
          type: 'line',
          label: t('apiKeyAnalytics.amount') + ' (USD)',
          yAxisID: 'cost',
          data: props.items.map(item => item.cost),
          borderColor: costColor,
          backgroundColor: costColor,
          borderWidth: 2,
          pointRadius: props.report && count > 40 ? 1 : 3,
          pointHoverRadius: 5,
          tension: 0,
          order: 1
        }
      ]
    },
    options: {
      animation: false,
      responsive: !props.report,
      maintainAspectRatio: false,
      devicePixelRatio: props.report ? 2 : undefined,
      locale: locale.value,
      interaction: { mode: 'index', intersect: false },
      plugins: {
        legend: { display: false },
        tooltip: {
          enabled: !props.report,
          callbacks: {
            label: ({ dataset, dataIndex }) => {
              const item = props.items[dataIndex]
              return dataset.yAxisID === 'tokens'
                ? t('apiKeyAnalytics.tokens') + '  ' + tokenBillions(item.tokens, locale.value)
                : t('apiKeyAnalytics.amount') + '  ' + keyAnalyticsAmount(item.cost, locale.value)
            }
          }
        }
      },
      scales: {
        x: {
          type: 'category',
          min: first,
          max: first + count - 1,
          offset: true,
          grid: { display: false },
          ticks: {
            color: text,
            autoSkip: props.report && count > 34,
            maxTicksLimit: props.report && count > 34 ? 32 : undefined,
            minRotation: rotate ? 72 : 0,
            maxRotation: rotate ? 72 : 0,
            font: { size: 11 },
            callback(value) {
              const label = labels[Number(value)] ?? ''
              const width = rotate ? 108 : Math.max(22, (this.chart.width - axisSpace) / count - 8)
              const context = this.chart.ctx
              context.save()
              context.font = '11px ' + Chart.defaults.font.family
              const lines = wrapLabel(label, width, text => context.measureText(text).width, rotate ? 1 : 2)
              context.restore()
              return lines
            }
          }
        },
        tokens: {
          type: 'linear', position: 'left', min: 0, suggestedMax: limits.tokens || 1,
          grid: { color: grid },
          ticks: { color: accent, maxTicksLimit: 6, callback: value => labelDigits.format(Number(value)) + ' B' }
        },
        cost: {
          type: 'linear', position: 'right', suggestedMin: limits.minCost, suggestedMax: limits.cost || 1,
          grid: { drawOnChartArea: false },
          ticks: { color: costColor, maxTicksLimit: 6, callback: value => keyAnalyticsAmount(Number(value), locale.value) }
        }
      }
    }
  }
  chart = new Chart(canvas.value, config)
  offset.value = first
}, { flush: 'post' })

onBeforeUnmount(() => chart?.destroy())
</script>

<style scoped>
.usage-chart { min-width: 0; }
.chart-legend {
  display: flex;
  flex-wrap: wrap;
  column-gap: 1.15rem;
  row-gap: .35rem;
  padding: .15rem .35rem .75rem;
  color: var(--usage-muted, #425973);
  font-size: .79rem;
  font-weight: 625;
}
.chart-legend span { display: inline-block; }
.chart-legend i { display: inline-block; margin-inline-end: .42rem; vertical-align: middle; }
.legend-bar { width: .7rem; height: .7rem; border-radius: 3px; background: linear-gradient(#25d9c8, #107a99); }
.legend-line { position: relative; width: .95rem; height: 2px; background: #dd7f49; }
.legend-line::after { position: absolute; inset: -2px auto auto 5px; width: 6px; height: 6px; border-radius: 50%; background: inherit; content: ''; }
.chart-viewport { min-width: 0; }
.chart-viewport--scroll { overflow-x: auto; scrollbar-width: none; }
.chart-viewport--scroll:focus-visible { outline: 2px solid var(--usage-token, #0b7880); outline-offset: 3px; border-radius: 4px; }
.chart-track { position: relative; }
.chart-plot { position: sticky; left: 0; height: 19rem; }
.usage-chart--report .chart-plot { position: relative; height: 340px; }
.chart-navigation {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: .2rem .7rem;
  margin: .52rem .2rem 0;
  padding-top: .5rem;
  border-top: 1px solid var(--usage-border, #dce6f0);
  color: var(--usage-muted, #425973);
  font-size: .72rem;
}
.chart-navigation input {
  width: min(100%, 15rem);
  height: 1.28rem;
  cursor: ew-resize;
  accent-color: var(--usage-token, #0b7880);
}
@media (max-width: 520px) {
  .chart-navigation input { width: 100%; }
}
@media (min-width: 768px) {
  .usage-chart:not(.usage-chart--report) .chart-plot { height: 22rem; }
}
</style>

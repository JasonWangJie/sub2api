<template>
  <BaseDialog :show="account !== null" :title="label('title')" width="extra-wide" @close="emit('close')">
    <div class="space-y-5" @keydown="handleShortcut">
      <div class="inline-flex gap-1 rounded-lg bg-gray-100 p-1 dark:bg-dark-800" role="group" :aria-label="label('title')">
        <button
          v-for="tab in tabs"
          :key="tab"
          type="button"
          class="rounded-md px-3 py-1.5 text-sm font-medium focus-visible:outline focus-visible:outline-2 focus-visible:outline-primary-500"
          :class="activeTab === tab ? 'bg-white text-gray-900 shadow-sm dark:bg-dark-600 dark:text-dark-100' : 'text-gray-500 dark:text-dark-300'"
          :aria-pressed="activeTab === tab"
          @click="activeTab = tab"
        >{{ label(tab) }}</button>
      </div>
      <div class="grid gap-3 rounded-xl border border-gray-200 bg-gray-50 px-4 py-3 dark:border-dark-700 dark:bg-dark-900/60 sm:grid-cols-[minmax(0,1fr)_minmax(0,1.4fr)_minmax(0,0.8fr)] sm:items-start">
        <div class="min-w-0">
          <div class="text-xs font-medium text-gray-500 dark:text-dark-400">{{ label('account') }}</div>
          <div class="mt-1 break-words text-sm font-semibold text-gray-900 dark:text-dark-100">{{ account?.name }}</div>
        </div>
        <div class="min-w-0">
          <label for="reasoning-test-model" class="mb-1 block text-xs font-medium text-gray-500 dark:text-dark-400">
            {{ label('model') }}
          </label>
          <Select
            v-if="visibleModels.length > 0"
            id="reasoning-test-model"
            v-model="selectedModel"
            :options="visibleModels"
            :aria-label="label('model')"
            :disabled="modelControlsDisabled"
            :creatable="canEnterModel"
            :creatable-prefix="label('useModel')"
            searchable
          />
          <input
            v-else-if="canEnterModel && !loadingModels"
            id="reasoning-test-model"
            v-model="selectedModel"
            class="input w-full"
            :placeholder="label('modelPlaceholder')"
            :disabled="modelControlsDisabled"
            spellcheck="false"
          />
          <p v-else class="text-sm text-gray-500 dark:text-dark-400" role="status">
            {{ loadingModels ? label('loadingModels') : modelsError || label('noTextModels') }}
          </p>
          <div v-if="modelsError" class="mt-1 flex flex-wrap items-center gap-x-2 text-xs">
            <span v-if="canEnterModel" class="text-gray-500 dark:text-dark-400">{{ modelsError }}</span>
            <button type="button" class="font-medium text-primary-700 hover:underline dark:text-primary-300" :disabled="running" @click="loadModels">
              {{ label('reloadModels') }}
            </button>
          </div>
        </div>
        <div class="min-w-0">
          <label for="reasoning-test-effort" class="mb-1 block text-xs font-medium text-gray-500 dark:text-dark-400">
            {{ label('effort') }}
          </label>
          <Select
            id="reasoning-test-effort"
            v-model="selectedEffort"
            :options="effortOptions"
            :aria-label="label('effort')"
            :disabled="modelControlsDisabled || effortOptions.length <= 1"
            :searchable="false"
          />
        </div>
      </div>

      <div v-show="activeTab === 'manual'" class="grid gap-4 lg:grid-cols-2">
        <section class="min-w-0 rounded-xl border border-gray-200 p-4 dark:border-dark-700">
          <div class="mb-4 inline-flex max-w-full gap-1 rounded-lg bg-gray-100 p-1 dark:bg-dark-800" role="group" :aria-label="label('question')">
            <button
              v-for="choice in questionModes"
              :key="choice"
              type="button"
              class="rounded-md px-3 py-1.5 text-sm font-medium transition-colors focus-visible:outline focus-visible:outline-2 focus-visible:outline-primary-500"
              :class="questionMode === choice
                ? 'bg-white text-gray-900 shadow-sm dark:bg-dark-600 dark:text-dark-100'
                : 'text-gray-500 hover:text-gray-900 dark:text-dark-300 dark:hover:text-white'"
              :aria-pressed="questionMode === choice"
              @click="questionMode = choice"
            >
              {{ label(choice) }}
            </button>
          </div>

          <div v-if="questionMode === 'preset'" class="space-y-3 text-sm leading-6 text-gray-700 dark:text-dark-200">
            <h4 class="text-base font-semibold text-gray-900 dark:text-dark-50">{{ label('candyTitle') }}</h4>
            <p>{{ label('candySetup') }}</p>
            <table class="w-full table-fixed border-collapse text-center text-xs tabular-nums sm:text-sm" :aria-label="label('candyTitle')">
              <thead class="bg-gray-100 text-gray-600 dark:bg-dark-800 dark:text-dark-200">
                <tr>
                  <th scope="col" class="rounded-l-md px-1 py-1.5 font-medium">{{ label('shape') }}</th>
                  <th v-for="flavor in flavors" :key="flavor" scope="col" class="px-1 py-1.5 font-medium last:rounded-r-md">
                    {{ label(flavor) }}
                  </th>
                </tr>
              </thead>
              <tbody class="divide-y divide-gray-100 dark:divide-dark-700">
                <tr v-for="row in candyRows" :key="row.shape">
                  <th scope="row" class="px-1 py-1.5 font-medium">{{ label(row.shape) }}</th>
                  <td v-for="(count, index) in row.counts" :key="flavors[index]" class="px-1 py-1.5">{{ count }}</td>
                </tr>
              </tbody>
            </table>
            <p class="font-semibold text-gray-900 dark:text-dark-100">{{ label('candyQuestion') }}</p>
            <p class="text-gray-600 dark:text-dark-300">{{ label('candyPairs') }}</p>
          </div>
          <template v-else>
            <label for="reasoning-test-question" class="sr-only">{{ label('question') }}</label>
            <textarea
              id="reasoning-test-question"
              v-model="customPrompt"
              class="input min-h-44 w-full resize-y text-sm leading-6"
              rows="8"
              :placeholder="label('questionPlaceholder')"
            />
          </template>
        </section>

        <section ref="answerPanel" class="flex min-w-0 flex-col overflow-hidden rounded-xl border border-gray-200 dark:border-dark-700" :aria-label="label('answer')">
          <div class="flex min-h-14 items-center justify-between gap-2 border-b border-gray-200 px-4 py-2 dark:border-dark-700">
            <h4 class="text-sm font-semibold text-gray-900 dark:text-dark-100">{{ label('answer') }}</h4>
            <button v-if="result?.answer.trim()" type="button" class="btn btn-secondary btn-sm gap-1.5" @click="copyToClipboard(result.answer)">
              <Icon name="clipboard" size="sm" />
              {{ label('copy') }}
            </button>
          </div>
          <div class="flex-1 bg-gray-50 px-4 py-3 dark:bg-dark-900/60">
            <div v-if="result" class="mb-3 flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-gray-500 dark:text-dark-400">
              <span
                role="status"
                class="font-semibold"
                :class="{
                  'text-primary-700 dark:text-primary-300': running,
                  'text-emerald-700 dark:text-emerald-400': result.status === 'completed',
                  'text-red-700 dark:text-red-400': result.status === 'failed'
                }"
              >{{ label(result.status) }}</span>
              <span class="max-w-full break-all" :title="result.upstreamModel || undefined">
                {{ result.model }}<template v-if="result.upstreamModel && result.upstreamModel !== result.model"> → {{ result.upstreamModel }}</template>
              </span>
              <span>{{ label('usedEffort', { effort: effortLabel(result.effort) }) }}</span>
              <span v-if="result.duration !== null" class="tabular-nums">{{ label('elapsed', { seconds: elapsedSeconds }) }}</span>
            </div>
            <div v-if="result?.answer" class="max-h-80 overflow-y-auto overscroll-contain whitespace-pre-wrap break-words text-sm leading-7 text-gray-900 dark:text-dark-100" tabindex="0" v-text="result.answer" />
            <p v-else-if="running" class="min-h-20 text-sm text-gray-500 dark:text-dark-400">{{ label('waitingForAnswer') }}</p>
            <p v-else-if="!result" class="min-h-20 text-sm text-gray-500 dark:text-dark-400">{{ label('answerPlaceholder') }}</p>
            <p v-if="result?.error" role="alert" class="mt-2 break-words text-sm text-red-700 dark:text-red-400">{{ result.error }}</p>

            <details v-if="result?.status === 'completed' && result.question === 'preset'" class="mt-4 rounded-lg border border-gray-200 bg-white px-3 py-2 dark:border-dark-700 dark:bg-dark-800">
              <summary class="cursor-pointer text-sm font-medium text-primary-700 dark:text-primary-300">{{ label('reference') }}</summary>
              <div class="mt-2 space-y-2 text-sm leading-6 text-gray-700 dark:text-dark-200">
                <p class="font-semibold text-gray-900 dark:text-dark-100">{{ label('referenceAnswer') }}</p>
                <p>{{ label('referenceStrategy') }}</p>
                <p>{{ label('referenceMinimum') }}</p>
              </div>
            </details>
          </div>
        </section>
      </div>
      <section v-if="activeTab === 'scheduled'" class="space-y-4">
        <div class="flex flex-wrap items-center gap-x-6 gap-y-3 rounded-xl border border-gray-200 p-4 dark:border-dark-700">
          <label class="flex items-center gap-2 text-sm">
            <input v-model="scheduleEnabled" type="checkbox" :disabled="!scheduleConfig || savingSchedule" />
            {{ label('scheduleEnabled') }}
          </label>
          <label class="flex items-center gap-2 text-sm">
            {{ label('intervalMinutes') }}
            <input v-model.number="scheduleInterval" class="input w-24" type="number" min="1" max="2147483647"
              step="1" :disabled="!scheduleEnabled || !scheduleConfig || savingSchedule" />
          </label>
          <div class="flex flex-wrap items-center gap-x-4 gap-y-1 text-sm text-gray-500 dark:text-dark-400" role="status">
            <span>{{ label('nextRun') }} {{ formatTime(scheduleConfig?.next_run_at) }}</span>
            <span v-if="scheduleConfig?.paused" class="badge badge-warning">{{ label('pausedBySchedule') }}</span>
          </div>
          <p class="w-full text-xs text-gray-500 dark:text-dark-400">{{ label('scheduleRule') }}</p>
          <div class="flex w-full items-start justify-between gap-4 border-t border-gray-200 pt-3 dark:border-dark-700">
            <div class="space-y-1">
              <p id="scheduled-reasoning-manage-label" class="text-sm font-medium">{{ label('manageScheduling') }}</p>
              <p id="scheduled-reasoning-manage-help" class="text-xs text-gray-500 dark:text-dark-400">{{ label('manageSchedulingHint') }}</p>
              <p v-if="scheduleConfig?.paused && !scheduleManageScheduling" class="text-xs text-gray-500 dark:text-dark-400">
                {{ label('schedulePauseRetained') }}
              </p>
            </div>
            <Toggle
              v-model="scheduleManageScheduling"
              :disabled="!scheduleEnabled || !scheduleConfig || savingSchedule"
              aria-labelledby="scheduled-reasoning-manage-label"
              aria-describedby="scheduled-reasoning-manage-help"
            />
          </div>
        </div>
        <p v-if="scheduleError" role="alert" class="text-sm text-red-700 dark:text-red-400">{{ scheduleError }}</p>
        <p v-else-if="scheduleSaved" role="status" class="text-sm text-emerald-700 dark:text-emerald-400">{{ label('scheduleSaved') }}</p>
        <div class="space-y-2">
          <div class="flex flex-wrap items-center justify-between gap-2">
            <h3 class="text-sm font-semibold">{{ label('scheduleHistory') }}</h3>
            <button type="button" class="btn btn-secondary btn-sm" :disabled="loadingSchedule" @click="loadSchedule(false)">
              {{ t('common.refresh') }}
            </button>
          </div>
          <p v-if="history?.recent && !historyError" class="text-sm text-gray-600 dark:text-dark-300">
            {{ label('recentHistoryStats', history.recent) }}
          </p>
          <p v-if="historyError" role="alert" class="text-sm text-red-700 dark:text-red-400">{{ historyError }}</p>
          <p v-else-if="loadingSchedule && !history" class="text-sm text-gray-500 dark:text-dark-400">{{ t('common.loading') }}</p>
          <p v-else-if="!history?.items.length" class="text-sm text-gray-500 dark:text-dark-400">{{ label('noScheduleHistory') }}</p>
          <div v-else class="overflow-x-auto rounded-lg border border-gray-200 dark:border-dark-700">
            <table class="w-full text-left text-xs">
              <thead class="bg-gray-50 dark:bg-dark-800">
                <tr>
                  <th v-for="column in historyColumns" :key="column" scope="col" class="whitespace-nowrap px-3 py-2 font-medium">{{ label(column) }}</th>
                </tr>
              </thead>
              <tbody class="divide-y divide-gray-200 dark:divide-dark-700">
                <tr v-for="run in history.items" :key="run.id">
                  <td class="whitespace-nowrap px-3 py-2">{{ formatTime(run.started_at) }}</td>
                  <td class="max-w-72 break-words px-3 py-2">
                    {{ run.model_id }}<template v-if="run.upstream_model && run.upstream_model !== run.model_id"> → {{ run.upstream_model }}</template>
                  </td>
                  <td class="px-3 py-2">{{ effortLabel(run.reasoning_effort) }}</td>
                  <td class="whitespace-nowrap px-3 py-2">
                    <span class="badge" :class="run.status === 'passed' ? 'badge-success' : run.status === 'failed' ? 'badge-danger' : 'badge-warning'">
                      {{ label(`runStatus.${run.status}`) }}
                    </span>
                  </td>
                  <td class="px-3 py-2">{{ runReason(run.reason) }}</td>
                  <td class="px-3 py-2">{{ run.email_status ? label(`mailStatus.${run.email_status}`, { sent: String(run.email_sent), failed: String(run.email_failed) }) : '—' }}</td>
                </tr>
              </tbody>
            </table>
          </div>
          <div v-if="history && history.pages > 1" class="flex items-center justify-end gap-2 text-sm">
            <button type="button" class="btn btn-secondary btn-sm" :disabled="loadingSchedule || history.page <= 1" @click="loadSchedule(false, history.page - 1)">{{ label('historyPrevious') }}</button>
            <span class="tabular-nums">{{ history.page }} / {{ history.pages }}</span>
            <button type="button" class="btn btn-secondary btn-sm" :disabled="loadingSchedule || history.page >= history.pages" @click="loadSchedule(false, history.page + 1)">{{ label('historyNext') }}</button>
          </div>
        </div>
      </section>
    </div>

    <template #footer>
      <div class="flex flex-wrap items-center justify-end gap-3" @keydown="handleShortcut">
        <span v-if="activeTab === 'manual'" class="mr-auto hidden text-xs text-gray-500 dark:text-dark-400 sm:inline">{{ label('shortcut') }}</span>
        <button type="button" class="btn btn-secondary" @click="emit('close')">{{ t('common.close') }}</button>
        <button v-if="activeTab === 'scheduled'" type="button" class="btn btn-primary" :disabled="!canSaveSchedule" @click="saveSchedule">{{ t('common.save') }}</button>
        <button v-else-if="running" type="button" class="btn btn-primary" @click="stopTest">{{ label('stop') }}</button>
        <button v-else type="button" class="btn btn-primary" :disabled="!canSend" @click="sendTest">
          {{ result ? label('sendAgain') : label('send') }}
        </button>
      </div>
    </template>
  </BaseDialog>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'

import { adminAPI } from '@/api/admin'
import { openAccountTestStream, readAccountTestEvents } from '@/api/admin/accountTestStream'
import { getScheduledReasoningConfig, getScheduledReasoningHistory, putScheduledReasoningConfig } from '@/api/admin/scheduledReasoningTests'
import type { ScheduledReasoningConfig, ScheduledReasoningHistory } from '@/api/admin/scheduledReasoningTests'
import BaseDialog from '@/components/common/BaseDialog.vue'
import Select from '@/components/common/Select.vue'
import Toggle from '@/components/common/Toggle.vue'
import { Icon } from '@/components/icons'
import { useClipboard } from '@/composables/useClipboard'
import { getModelsByPlatform } from '@/composables/useModelWhitelist'
import { getProviderProfile } from '@/constants/platformCatalog'
import type { AccountListItem } from '@/types'
import { extractApiErrorMessage } from '@/utils/apiError'

const props = defineProps<{ account: AccountListItem | null }>()
const emit = defineEmits<{ close: []; 'schedule-updated': [id: number, config: ScheduledReasoningConfig] }>()
const { t, locale } = useI18n()
const { copyToClipboard } = useClipboard()
const label = (key: string, params: Record<string, string | number> = {}) => t(`admin.accounts.reasoningTest.${key}`, params)

const questionModes = ['preset', 'custom'] as const
const tabs = ['manual', 'scheduled'] as const
const historyColumns = ['runTime', 'model', 'effort', 'runResult', 'runReason', 'runEmail']
const flavors = ['apple', 'peach', 'watermelon'] as const
const candyRows = [
  { shape: 'round', counts: [7, 9, 8] },
  { shape: 'star', counts: [7, 6, 4] }
] as const

type QuestionMode = (typeof questionModes)[number]
type ResultStatus = 'sending' | 'completed' | 'failed' | 'stopped'
interface TestResult {
  question: QuestionMode
  model: string
  upstreamModel: string
  effort: string
  status: ResultStatus
  answer: string
  error: string
  startedAt: number
  duration: number | null
}

const activeTab = ref<(typeof tabs)[number]>('manual')
const manualModel = ref<string | null>(null)
const manualEffort = ref('default')
const scheduledModel = ref<string | null>(null)
const scheduledEffort = ref('default')
const scheduleConfig = ref<ScheduledReasoningConfig | null>(null)
const scheduleEnabled = ref(false)
const scheduleManageScheduling = ref(false)
const scheduleInterval = ref<number | ''>('')
const savingSchedule = ref(false)
const loadingSchedule = ref(false)
const scheduleError = ref('')
const scheduleSaved = ref(false)
const history = ref<ScheduledReasoningHistory | null>(null)
const historyError = ref('')
let scheduleRequest: AbortController | null = null

const selectedModel = computed({
  get: () => activeTab.value === 'manual' ? manualModel.value : scheduledModel.value,
  set: (value: string | null) => {
    if (activeTab.value === 'manual') {
      manualModel.value = value
    } else {
      scheduledEffort.value = 'default'
      scheduledModel.value = value
    }
  }
})
const selectedEffort = computed({
  get: () => activeTab.value === 'manual' ? manualEffort.value : scheduledEffort.value,
  set: (value: string) => {
    if (activeTab.value === 'manual') manualEffort.value = value
    else scheduledEffort.value = value
  }
})
const models = ref<{ value: string; label: string; efforts?: string[] }[]>([])
const queriedEfforts = ref<string[]>([])
const loadingModels = ref(false)
const modelsError = ref('')
const questionMode = ref<QuestionMode>('preset')
const customPrompt = ref('')
const result = ref<TestResult | null>(null)
const answerPanel = ref<HTMLElement | null>(null)
let modelRequest: AbortController | null = null
let testRequest: AbortController | null = null

const running = computed(() => result.value?.status === 'sending')
const effortLabel = (effort: string) => label(`effortLevels.${effort}`)
const availableEfforts = computed(() => models.value.find((model) => model.value === selectedModel.value)?.efforts ?? queriedEfforts.value)
const visibleModels = computed(() => {
  const savedModel = scheduledModel.value
  if (activeTab.value === 'scheduled' && savedModel && !models.value.some((model) => model.value === savedModel)) {
    return [...models.value, { value: savedModel, label: savedModel }]
  }
  return models.value
})
const effortOptions = computed(() => {
  const efforts = new Set(['default', ...availableEfforts.value])
  if (activeTab.value === 'scheduled') efforts.add(scheduledEffort.value)
  return [...efforts].map((effort) => ({ value: effort, label: effortLabel(effort) }))
})
const modelControlsDisabled = computed(() => activeTab.value === 'manual'
  ? running.value
  : !scheduleEnabled.value || !scheduleConfig.value || savingSchedule.value)
const canSaveSchedule = computed(() => Boolean(scheduleConfig.value && !savingSchedule.value &&
  (scheduleEnabled.value
    ? scheduledModel.value?.trim() && typeof scheduleInterval.value === 'number' &&
      Number.isInteger(scheduleInterval.value) && scheduleInterval.value > 0 && scheduleInterval.value <= 2147483647
    : scheduleConfig.value.enabled)))
const timeFormat = computed(() => new Intl.DateTimeFormat(locale.value, { dateStyle: 'short', timeStyle: 'medium' }))
const formatTime = (value?: string | null) => value ? timeFormat.value.format(new Date(value)) : '—'
const runReason = (reason: string) => {
  if (!reason) return '—'
  if (reason.startsWith('http_')) return label('runReasons.http', { code: reason.slice(5) })
  return label(`runReasons.${reason}`)
}
const elapsedSeconds = computed(() => new Intl.NumberFormat(locale.value, {
  minimumFractionDigits: 1,
  maximumFractionDigits: 1
}).format((result.value?.duration ?? 0) / 1000))
const mappingKeys = computed(() => {
  const mapping = props.account?.credentials?.model_mapping
  return mapping && typeof mapping === 'object' ? Object.keys(mapping) : []
})
const canEnterModel = computed(() => {
  const account = props.account
  if (!account || account.platform === 'typesafe') return false
  const extra = account.extra
  const passthrough = extra?.openai_passthrough ?? extra?.openai_oauth_passthrough
  if (account.platform === 'openai' && passthrough === true && extra?.openai_passthrough_model_filter !== true) return true
  if (account.type !== 'apikey' && account.type !== 'upstream') return false
  if (mappingKeys.value.length) return mappingKeys.value.some((key) => key.endsWith('*'))
  return account.platform !== 'ollama_cloud'
})
const presetPrompt = computed(() => {
  const headings = [label('shape'), ...flavors.map((flavor) => label(flavor))]
  const rows = candyRows.map((row) => `| ${[label(row.shape), ...row.counts].join(' | ')} |`)
  return [
    label('candySetup'),
    '',
    `| ${headings.join(' | ')} |`,
    '| --- | --- | --- | --- |',
    ...rows,
    '',
    label('candyQuestion'),
    label('candyPairs')
  ].join('\n')
})
const prompt = computed(() => questionMode.value === 'preset' ? presetPrompt.value : customPrompt.value.trim())
const canSend = computed(() => Boolean(props.account && !running.value && !loadingModels.value && selectedModel.value?.trim() && prompt.value))

async function loadModels() {
  const account = props.account
  if (!account) return
  modelRequest?.abort()
  const controller = new AbortController()
  modelRequest = controller
  loadingModels.value = true
  modelsError.value = ''
  try {
    const available = await adminAPI.accounts.getAvailableModels(account.id, { mode: 'reasoning', signal: controller.signal })
    if (modelRequest !== controller || controller.signal.aborted) return
    const options: typeof models.value = available.map((model) => ({
      value: model.id,
      label: model.display_name || model.id,
      efforts: model.supported_reasoning_levels ?? []
    }))
    if (!options.length && !mappingKeys.value.length && getProviderProfile(account.platform) && account.platform !== 'ollama_cloud') {
      for (const id of getModelsByPlatform(account.platform)) {
        if (!/^(cogview|cogvideo)/i.test(id)) options.push({ value: id, label: id })
      }
    }
    models.value = options
    manualModel.value = options[0]?.value ?? (canEnterModel.value ? manualModel.value : null)
  } catch {
    if (modelRequest === controller && !controller.signal.aborted) {
      modelsError.value = label('modelLoadFailed')
    }
  } finally {
    if (modelRequest === controller) loadingModels.value = false
  }
}

function applySchedule(config: ScheduledReasoningConfig, initializeForm: boolean) {
  scheduleConfig.value = config
  if (initializeForm) {
    scheduledModel.value = config.model_id || null
    scheduledEffort.value = config.reasoning_effort
    scheduleInterval.value = config.interval_minutes || ''
    scheduleEnabled.value = config.enabled
    scheduleManageScheduling.value = config.manage_scheduling
  }
  if (props.account) emit('schedule-updated', props.account.id, config)
}

async function loadSchedule(initializeForm: boolean, page = history.value?.page ?? 1) {
  const id = props.account?.id
  if (id == null) return
  scheduleRequest?.abort()
  const controller = new AbortController()
  scheduleRequest = controller
  loadingSchedule.value = true
  scheduleError.value = ''
  historyError.value = ''
  const [config, results] = await Promise.allSettled([
    getScheduledReasoningConfig(id, controller.signal),
    getScheduledReasoningHistory(id, page, controller.signal)
  ])
  if (controller.signal.aborted) return
  loadingSchedule.value = false
  if (config.status === 'fulfilled') applySchedule(config.value, initializeForm || !scheduleConfig.value)
  else scheduleError.value = extractApiErrorMessage(config.reason, label('scheduleLoadFailed'))
  if (results.status === 'fulfilled') history.value = results.value
  else historyError.value = extractApiErrorMessage(results.reason, label('scheduleLoadFailed'))
}

async function saveSchedule() {
  const id = props.account?.id
  if (id == null || !canSaveSchedule.value) return
  scheduleRequest?.abort()
  loadingSchedule.value = false
  savingSchedule.value = true
  scheduleError.value = ''
  scheduleSaved.value = false
  try {
    const config = await putScheduledReasoningConfig(id, scheduleEnabled.value ? {
      enabled: true,
      manage_scheduling: scheduleManageScheduling.value,
      model_id: scheduledModel.value?.trim() ?? '',
      reasoning_effort: scheduledEffort.value,
      interval_minutes: Number(scheduleInterval.value),
      locale: locale.value === 'en' ? 'en' : 'zh'
    } : { enabled: false })
    if (props.account?.id !== id) return
    applySchedule(config, true)
    scheduleSaved.value = true
    await loadSchedule(false, 1)
  } catch (error) {
    if (props.account?.id === id) scheduleError.value = extractApiErrorMessage(error, label('scheduleSaveFailed'))
  } finally {
    if (props.account?.id === id) savingSchedule.value = false
  }
}

function finishTest(run: TestResult, status: Exclude<ResultStatus, 'sending'>, error = '') {
  run.status = status
  run.error = error
  run.duration = performance.now() - run.startedAt
}

async function sendTest() {
  const account = props.account
  const model = selectedModel.value?.trim()
  if (!account || !model || !canSend.value) return
  const question = prompt.value
  const effort = availableEfforts.value.includes(selectedEffort.value) ? selectedEffort.value : 'default'
  const controller = new AbortController()
  testRequest = controller
  result.value = {
    question: questionMode.value,
    model,
    upstreamModel: '',
    effort,
    status: 'sending',
    answer: '',
    error: '',
    startedAt: performance.now(),
    duration: null
  }
  const run = result.value

  if (window.innerWidth < 1024) {
    void nextTick(() => answerPanel.value?.scrollIntoView?.({ block: 'nearest' }))
  }
  try {
    const response = await openAccountTestStream(account.id, {
      mode: 'reasoning',
      model_id: model,
      prompt: question,
      reasoning_effort: effort === 'default' ? undefined : effort
    }, controller.signal)
    if (!response.ok || !response.body) {
      const error = await response.json().catch(() => null)
      throw new Error(extractApiErrorMessage({ response: { data: error } }, label('requestFailed')))
    }
    await readAccountTestEvents(response.body, (event) => {
      if (testRequest !== controller || controller.signal.aborted) return false
      switch (event.type) {
        case 'test_start':
          run.upstreamModel = event.model ?? ''
          break
        case 'content':
          if (typeof event.text === 'string') run.answer += event.text
          break
        case 'test_complete':
          if (event.success && run.answer.trim()) {
            finishTest(run, 'completed')
          } else {
            finishTest(run, 'failed', event.error || label('emptyAnswer'))
          }
          return false
        case 'error':
          finishTest(run, 'failed', event.error || label('requestFailed'))
          return false
      }
    })
    if (testRequest === controller && run.status === 'sending') {
      finishTest(run, 'failed', label('interrupted'))
    }
  } catch (error) {
    if (testRequest === controller && !controller.signal.aborted) {
      finishTest(run, 'failed', error instanceof Error ? error.message : label('requestFailed'))
    }
  } finally {
    if (testRequest === controller) testRequest = null
  }
}

function stopTest() {
  const run = result.value
  if (!run || run.status !== 'sending') return
  testRequest?.abort()
  testRequest = null
  finishTest(run, 'stopped')
}

function handleShortcut(event: KeyboardEvent) {
  if (activeTab.value !== 'manual' || event.key !== 'Enter' || !(event.ctrlKey || event.metaKey) || event.isComposing || event.repeat) return
  event.preventDefault()
  void sendTest()
}

function cancelRequests() {
  modelRequest?.abort()
  testRequest?.abort()
  scheduleRequest?.abort()
  modelRequest = null
  testRequest = null
  scheduleRequest = null
}

watch(() => props.account?.id, (id) => {
  cancelRequests()
  models.value = []
  activeTab.value = 'manual'
  manualModel.value = null
  manualEffort.value = 'default'
  scheduledModel.value = null
  scheduledEffort.value = 'default'
  scheduleConfig.value = null
  scheduleEnabled.value = false
  scheduleManageScheduling.value = false
  scheduleInterval.value = ''
  loadingSchedule.value = false
  savingSchedule.value = false
  scheduleError.value = ''
  scheduleSaved.value = false
  history.value = null
  historyError.value = ''
  loadingModels.value = false
  modelsError.value = ''
  customPrompt.value = ''
  questionMode.value = 'preset'
  result.value = null
  if (id != null) void loadModels()
}, { immediate: true })

watch([() => props.account?.id, selectedModel], ([id, model], _previous, onCleanup) => {
  queriedEfforts.value = []
  const modelId = model?.trim()
  if (id == null || !modelId || models.value.some((option) => option.value === modelId && option.efforts !== undefined)) return

  const controller = new AbortController()
  const timer = window.setTimeout(async () => {
    try {
      const options = await adminAPI.accounts.getAvailableModels(id, { mode: 'reasoning', modelId, signal: controller.signal })
      if (!controller.signal.aborted) queriedEfforts.value = options[0]?.supported_reasoning_levels ?? []
    } catch {
      // The upstream default remains available while discovery is unavailable.
    }
  }, 250)
  onCleanup(() => {
    window.clearTimeout(timer)
    controller.abort()
  })
})

watch([activeTab, availableEfforts], ([tab, efforts]) => {
  if (tab === 'manual' && !efforts.includes(manualEffort.value)) manualEffort.value = 'default'
})

watch(activeTab, (tab, _oldTab, onCleanup) => {
  if (tab !== 'scheduled') return
  void loadSchedule(!scheduleConfig.value, 1)
  const timer = window.setInterval(() => {
    if (!savingSchedule.value && !loadingSchedule.value && (history.value?.page ?? 1) === 1) void loadSchedule(false, 1)
  }, 30_000)
  onCleanup(() => window.clearInterval(timer))
})

onBeforeUnmount(cancelRequests)
</script>

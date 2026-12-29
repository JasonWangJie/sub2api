<template>
  <BaseDialog :show="account !== null" :title="label('title')" width="extra-wide" @close="emit('close')">
    <div class="space-y-5" @keydown="handleShortcut">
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
            v-if="models.length > 0"
            id="reasoning-test-model"
            v-model="selectedModel"
            :options="models"
            :aria-label="label('model')"
            :disabled="running"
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
            :disabled="running"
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
            :disabled="running || !availableEfforts.length"
            :searchable="false"
          />
        </div>
      </div>

      <div class="grid gap-4 lg:grid-cols-2">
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
    </div>

    <template #footer>
      <div class="flex flex-wrap items-center justify-end gap-3" @keydown="handleShortcut">
        <span class="mr-auto hidden text-xs text-gray-500 dark:text-dark-400 sm:inline">{{ label('shortcut') }}</span>
        <button type="button" class="btn btn-secondary" @click="emit('close')">{{ t('common.close') }}</button>
        <button v-if="running" type="button" class="btn btn-primary" @click="stopTest">{{ label('stop') }}</button>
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
import BaseDialog from '@/components/common/BaseDialog.vue'
import Select from '@/components/common/Select.vue'
import { Icon } from '@/components/icons'
import { useClipboard } from '@/composables/useClipboard'
import { getModelsByPlatform } from '@/composables/useModelWhitelist'
import { getProviderProfile } from '@/constants/platformCatalog'
import type { AccountListItem } from '@/types'
import { extractApiErrorMessage } from '@/utils/apiError'

const props = defineProps<{ account: AccountListItem | null }>()
const emit = defineEmits<{ close: [] }>()
const { t, locale } = useI18n()
const { copyToClipboard } = useClipboard()
const label = (key: string, params: Record<string, string> = {}) => t(`admin.accounts.reasoningTest.${key}`, params)

const questionModes = ['preset', 'custom'] as const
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

const selectedModel = ref<string | null>(null)
const selectedEffort = ref('default')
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
const effortOptions = computed(() => ['default', ...availableEfforts.value].map((effort) => ({ value: effort, label: effortLabel(effort) })))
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
    selectedModel.value = options[0]?.value ?? (canEnterModel.value ? selectedModel.value : null)
  } catch {
    if (modelRequest === controller && !controller.signal.aborted) {
      modelsError.value = label('modelLoadFailed')
    }
  } finally {
    if (modelRequest === controller) loadingModels.value = false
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
  if (event.key !== 'Enter' || !(event.ctrlKey || event.metaKey) || event.isComposing || event.repeat) return
  event.preventDefault()
  void sendTest()
}

function cancelRequests() {
  modelRequest?.abort()
  testRequest?.abort()
  modelRequest = null
  testRequest = null
}

watch(() => props.account?.id, (id) => {
  cancelRequests()
  models.value = []
  selectedModel.value = null
  selectedEffort.value = 'default'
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

watch(availableEfforts, (efforts) => {
  if (!efforts.includes(selectedEffort.value)) selectedEffort.value = 'default'
})

onBeforeUnmount(cancelRequests)
</script>

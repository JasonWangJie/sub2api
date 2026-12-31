import { flushPromises, mount } from '@vue/test-utils'
import { createPinia } from 'pinia'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import type { AccountListItem } from '@/types'
import AccountReasoningTestModal from '../AccountReasoningTestModal.vue'

const api = vi.hoisted(() => ({
  availableModels: vi.fn(),
  getConfig: vi.fn(),
  putConfig: vi.fn(),
  history: vi.fn()
}))

vi.mock('@/api/admin', () => ({ adminAPI: { accounts: { getAvailableModels: api.availableModels } } }))
vi.mock('@/api/admin/scheduledReasoningTests', () => ({
  getScheduledReasoningConfig: api.getConfig,
  putScheduledReasoningConfig: api.putConfig,
  getScheduledReasoningHistory: api.history
}))
vi.mock('vue-i18n', async (importOriginal) => {
  const { ref } = await import('vue')
  return {
    ...(await importOriginal<typeof import('vue-i18n')>()),
    useI18n: () => ({ t: (key: string, params?: Record<string, number>) => key.endsWith('.recentHistoryStats') && params
      ? `${key} ${params.total}/${params.passed}/${params.failed}/${params.inconclusive}`
      : key, locale: ref('zh') })
  }
})

const account = { id: 27, name: 'test account', platform: 'openai', type: 'apikey' } as AccountListItem
const off = { enabled: false, manage_scheduling: false, model_id: '', reasoning_effort: 'default', interval_minutes: 0, locale: '', paused: false, next_run_at: null }
const enabled = { ...off, enabled: true, model_id: 'configured-model', reasoning_effort: 'high', interval_minutes: 30, locale: 'zh' }
const key = (label: string) => `admin.accounts.reasoningTest.${label}`

function render() {
  return mount(AccountReasoningTestModal, {
    props: { account },
    global: {
      plugins: [createPinia()],
      stubs: {
        BaseDialog: { template: '<div><slot /><slot name="footer" /></div>' },
        Select: {
          props: ['modelValue', 'options', 'disabled'],
          emits: ['update:modelValue'],
          template: `<select :value="modelValue" :disabled="disabled" @change="$emit('update:modelValue', $event.target.value)">
            <option value=""></option><option v-for="option in options" :key="option.value" :value="option.value">{{ option.label }}</option>
          </select>`
        },
        Icon: true
      }
    }
  })
}

describe('account reasoning test schedule', () => {
  beforeEach(() => {
    vi.resetAllMocks()
    api.availableModels.mockResolvedValue([
      { id: 'first-model', supported_reasoning_levels: ['low'] },
      { id: 'configured-model', supported_reasoning_levels: ['high'] }
    ])
    api.getConfig.mockResolvedValue(off)
    api.history.mockResolvedValue({
      items: [], total: 0, page: 1, page_size: 20, pages: 0, recent: { total: 0, passed: 0, failed: 0, inconclusive: 0 }
    })
  })

  it('requires an explicit model and saves the selected effort, interval, and preset language', async () => {
    const wrapper = render()
    await flushPromises()
    const button = (label: string) => wrapper.findAll('button').find((entry) => entry.text() === label)!
    expect(api.getConfig).not.toHaveBeenCalled()
    await button(key('scheduled')).trigger('click')
    await flushPromises()
    expect((wrapper.get('input[type="checkbox"]').element as HTMLInputElement).checked).toBe(false)
    const manageSwitch = wrapper.get('[role="switch"]')
    expect(manageSwitch.attributes('aria-checked')).toBe('false')
    expect(manageSwitch.attributes()).toHaveProperty('disabled')
    await wrapper.get('input[type="checkbox"]').setValue(true)
    expect(manageSwitch.attributes()).not.toHaveProperty('disabled')
    await wrapper.get('input[type="number"]').setValue(30)
    expect(button('common.save').attributes()).toHaveProperty('disabled')
    await wrapper.get('#reasoning-test-model').setValue('configured-model')
    await wrapper.get('#reasoning-test-effort').setValue('high')
    api.putConfig.mockResolvedValue(enabled)
    api.getConfig.mockResolvedValue(enabled)
    await button('common.save').trigger('click')
    await flushPromises()
    expect(api.putConfig).toHaveBeenCalledWith(27, {
      enabled: true, manage_scheduling: false, model_id: 'configured-model', reasoning_effort: 'high', interval_minutes: 30, locale: 'zh'
    })
    await button(key('manual')).trigger('click')
    expect((wrapper.get('#reasoning-test-model').element as HTMLSelectElement).value).toBe('first-model')
    wrapper.unmount()
  })

  it('keeps history visible when the account is paused and after disabling', async () => {
    api.getConfig.mockResolvedValue({ ...enabled, paused: true, manage_scheduling: true })
    api.history.mockResolvedValue({
      items: [{
        id: 11, started_at: '2026-12-30T10:20:30Z', model_id: 'configured-model', upstream_model: 'actual-model',
        reasoning_effort: 'high', status: 'failed', reason: 'missing_literal',
        email_status: 'failed', email_sent: 0, email_failed: 2
      }],
      total: 3, page: 1, page_size: 20, pages: 1, recent: { total: 3, passed: 1, failed: 1, inconclusive: 1 }
    })
    const wrapper = render()
    const button = (label: string) => wrapper.findAll('button').find((entry) => entry.text() === label)!
    await button(key('scheduled')).trigger('click')
    await flushPromises()
    expect(wrapper.text()).toContain(key('pausedBySchedule'))
    expect(wrapper.text()).toContain(key('runStatus.failed'))
    expect(wrapper.text()).toContain(key('mailStatus.failed'))
    expect(wrapper.text()).toContain('configured-model → actual-model')
    expect(wrapper.text()).toContain(`${key('recentHistoryStats')} 3/1/1/1`)
    const manageSwitch = wrapper.get('[role="switch"]')
    expect(manageSwitch.attributes('aria-checked')).toBe('true')
    await manageSwitch.trigger('click')
    expect(manageSwitch.attributes('aria-checked')).toBe('false')
    api.putConfig.mockResolvedValue({ ...enabled, paused: true })
    api.getConfig.mockResolvedValue({ ...enabled, paused: true })
    await button('common.save').trigger('click')
    await flushPromises()
    expect(api.putConfig).toHaveBeenLastCalledWith(27, {
      enabled: true, manage_scheduling: false, model_id: 'configured-model', reasoning_effort: 'high', interval_minutes: 30, locale: 'zh'
    })
    expect(wrapper.text()).toContain(key('schedulePauseRetained'))
    expect(wrapper.text()).toContain(key('runStatus.failed'))
    await wrapper.get('input[type="checkbox"]').setValue(false)
    api.putConfig.mockResolvedValue(off)
    api.getConfig.mockResolvedValue(off)
    await button('common.save').trigger('click')
    await flushPromises()
    expect(api.putConfig).toHaveBeenCalledWith(27, { enabled: false })
    expect(wrapper.text()).not.toContain(key('pausedBySchedule'))
    expect(wrapper.text()).toContain(key('runStatus.failed'))
    expect(wrapper.text()).toContain(`${key('recentHistoryStats')} 3/1/1/1`)
    wrapper.unmount()
  })
})

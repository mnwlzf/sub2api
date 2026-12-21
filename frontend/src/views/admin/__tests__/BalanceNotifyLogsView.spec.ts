import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { defineComponent, nextTick } from 'vue'

import Select from '@/components/common/Select.vue'
import BalanceNotifyLogsView from '../BalanceNotifyLogsView.vue'

const { list, get, showError } = vi.hoisted(() => ({
  list: vi.fn(),
  get: vi.fn(),
  showError: vi.fn()
}))

vi.mock('@/api/admin', () => ({
  adminAPI: {
    balanceNotify: { list, get }
  }
}))

vi.mock('@/stores', () => ({
  useAppStore: () => ({ showError, showSuccess: vi.fn() })
}))

vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return {
    ...actual,
    useI18n: () => ({
      t: (key: string, params?: Record<string, unknown>) =>
        params ? `${key} ${Object.values(params).join(' ')}` : key
    })
  }
})

vi.mock('@/utils/format', () => ({
  formatDateTime: (value: string) => `time:${value}`,
  formatCurrency: (value: number) => `$${Number(value).toFixed(2)}`
}))

const AppLayoutStub = defineComponent({
  name: 'AppLayout',
  template: '<div><slot /></div>'
})

const sentLog = {
  id: 101,
  created_at: '2026-12-20T09:59:58Z',
  sent_at: '2026-12-20T10:00:00Z',
  user_id: 42,
  username: 'alice',
  account_email: 'alice@example.test',
  recipient_email: 'alert-owner@example.test',
  balance: 12.34,
  threshold: 5,
  threshold_type: 'fixed' as const,
  trigger_source: 'usage' as const,
  status: 'sent' as const,
  subject: 'Low balance reminder for alice',
  error_message: ''
}

const failedLog = {
  id: 102,
  created_at: '2026-12-20T09:30:00Z',
  sent_at: null,
  user_id: null,
  username: 'former-user',
  account_email: 'former@example.test',
  recipient_email: 'backup@example.test',
  balance: 0.5,
  threshold: 20,
  threshold_type: 'percentage' as const,
  trigger_source: 'scheduled' as const,
  status: 'failed' as const,
  subject: 'Scheduled low balance reminder',
  error_message: 'SMTP timeout: connection refused'
}

const emailBody = '<!doctype html><html><body><p>Your balance is low</p><script>window.top.__mailScriptRan = true</script></body></html>'

const wrappers: VueWrapper[] = []

function mountView() {
  const wrapper = mount(BalanceNotifyLogsView, {
    global: {
      stubs: {
        AppLayout: AppLayoutStub
      }
    }
  })
  wrappers.push(wrapper)
  return wrapper
}

describe('admin BalanceNotifyLogsView', () => {
  beforeEach(() => {
    vi.resetAllMocks()
    localStorage.clear()
    list.mockResolvedValue({
      items: [sentLog, failedLog],
      total: 2,
      page: 1,
      page_size: 20,
      pages: 1
    })
    get.mockResolvedValue({ ...sentLog, body: emailBody })
  })

  afterEach(() => {
    wrappers.splice(0).forEach(wrapper => wrapper.unmount())
    document.body.innerHTML = ''
  })

  it('shows monitoring metadata and renders the email detail body only in a sandboxed iframe', async () => {
    const wrapper = mountView()
    await flushPromises()

    expect(list).toHaveBeenCalledTimes(1)
    expect(list).toHaveBeenCalledWith({
      page: 1,
      page_size: 20,
      q: undefined,
      status: undefined,
      trigger_source: undefined
    })
    expect(get).not.toHaveBeenCalled()

    const tableText = wrapper.text()
    expect(tableText).toContain('time:2026-12-20T10:00:00Z')
    expect(tableText).toContain('alice')
    expect(tableText).toContain('#42')
    expect(tableText).toContain('alice@example.test')
    expect(tableText).toContain('alert-owner@example.test')
    expect(tableText).toContain('$12.34')
    expect(tableText).toContain('$5.00')
    expect(tableText).toContain('admin.balanceNotifyLogs.thresholdType.fixed')
    expect(tableText).toContain('admin.balanceNotifyLogs.triggerSource.usage')
    expect(tableText).toContain('admin.balanceNotifyLogs.status.sent')
    expect(tableText).toContain('Low balance reminder for alice')

    // Failed rows still show the record time, nullable user fields, error summary and percentage threshold.
    expect(tableText).toContain('time:2026-12-20T09:30:00Z')
    expect(tableText).toContain('former-user')
    expect(tableText).toContain('former@example.test')
    expect(tableText).toContain('backup@example.test')
    expect(tableText).toContain('20%')
    expect(tableText).toContain('admin.balanceNotifyLogs.thresholdType.percentage')
    expect(tableText).toContain('admin.balanceNotifyLogs.triggerSource.scheduled')
    expect(tableText).toContain('admin.balanceNotifyLogs.status.failed')
    expect(tableText).toContain('SMTP timeout: connection refused')
    expect(tableText).toContain('Scheduled low balance reminder')
    expect(tableText).toContain('admin.balanceNotifyLogs.detail.notSent')

    const viewButtons = wrapper.findAll('button').filter(button => button.text() === 'admin.balanceNotifyLogs.view')
    expect(viewButtons).toHaveLength(2)
    await viewButtons[0].trigger('click')
    await flushPromises()

    expect(get).toHaveBeenCalledWith(101)
    const dialog = document.body.querySelector<HTMLElement>('[role="dialog"]')
    expect(dialog).not.toBeNull()
    const dialogText = dialog!.textContent ?? ''
    expect(dialogText).toContain('admin.balanceNotifyLogs.detail.title')
    expect(dialogText).toContain('Low balance reminder for alice')
    expect(dialogText).toContain('#101')
    expect(dialogText).toContain('alice')
    expect(dialogText).toContain('alice@example.test')
    expect(dialogText).toContain('alert-owner@example.test')
    expect(dialogText).toContain('$12.34')
    expect(dialogText).toContain('$5.00')
    expect(dialogText).toContain('admin.balanceNotifyLogs.thresholdType.fixed')
    expect(dialogText).toContain('admin.balanceNotifyLogs.triggerSource.usage')
    expect(dialogText).toContain('time:2026-12-20T09:59:58Z')
    expect(dialogText).toContain('time:2026-12-20T10:00:00Z')
    expect(dialogText).not.toContain('Your balance is low')

    const iframe = dialog!.querySelector('iframe')
    expect(iframe).not.toBeNull()
    expect(iframe!.getAttribute('srcdoc')).toBe(emailBody)
    expect(iframe!.getAttribute('sandbox')).toBe('')
    expect(iframe!.getAttribute('referrerpolicy')).toBe('no-referrer')
    expect(iframe!.getAttribute('title')).toBe('admin.balanceNotifyLogs.detail.frameTitle')
    expect(dialog!.querySelector('script')).toBeNull()
  })

  it('passes keyword, status and trigger filters to the API and resets them', async () => {
    const wrapper = mountView()
    await flushPromises()

    await wrapper.get('#balance-notify-logs-q').setValue('alice')
    await wrapper.findAll('button').find(button => button.text() === 'common.search')!.trigger('click')
    await flushPromises()
    expect(list).toHaveBeenLastCalledWith({
      page: 1,
      page_size: 20,
      q: 'alice',
      status: undefined,
      trigger_source: undefined
    })

    const selects = wrapper.findAllComponents(Select)
    expect(selects.length).toBeGreaterThanOrEqual(2)
    selects[0].vm.$emit('update:modelValue', 'failed')
    await nextTick()
    selects[0].vm.$emit('change', 'failed')
    await flushPromises()
    expect(list).toHaveBeenLastCalledWith(expect.objectContaining({ status: 'failed', page: 1 }))

    selects[1].vm.$emit('update:modelValue', 'scheduled')
    await nextTick()
    selects[1].vm.$emit('change', 'scheduled')
    await flushPromises()
    expect(list).toHaveBeenLastCalledWith(expect.objectContaining({
      q: 'alice',
      status: 'failed',
      trigger_source: 'scheduled',
      page: 1
    }))

    await wrapper.findAll('button').find(button => button.text() === 'common.reset')!.trigger('click')
    await flushPromises()
    expect(list).toHaveBeenLastCalledWith({
      page: 1,
      page_size: 20,
      q: undefined,
      status: undefined,
      trigger_source: undefined
    })
  })

  it('shows an inline load error and retries', async () => {
    list.mockRejectedValueOnce(new Error('database unavailable'))
    const wrapper = mountView()
    await flushPromises()

    const alert = wrapper.get('[role="alert"]')
    expect(alert.text()).toContain('database unavailable')
    expect(alert.text()).toContain('admin.balanceNotifyLogs.retry')
    expect(showError).toHaveBeenCalledWith('database unavailable')
    expect(wrapper.text()).not.toContain('Low balance reminder for alice')

    await alert.get('button').trigger('click')
    await flushPromises()
    expect(list).toHaveBeenCalledTimes(2)
    expect(wrapper.find('[role="alert"]').exists()).toBe(false)
    expect(wrapper.text()).toContain('Low balance reminder for alice')
  })

  it('shows an empty state when there are no records', async () => {
    list.mockResolvedValue({ items: [], total: 0, page: 1, page_size: 20, pages: 0 })
    const wrapper = mountView()
    await flushPromises()

    expect(wrapper.text()).toContain('admin.balanceNotifyLogs.empty')
  })
})

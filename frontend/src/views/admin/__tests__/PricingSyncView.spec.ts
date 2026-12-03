import { defineComponent } from 'vue'
import { mount, flushPromises } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import PricingSyncView from '@/views/admin/PricingSyncView.vue'

const mocks = vi.hoisted(() => ({ getConfig: vi.fn(), saveConfig: vi.fn(), pause: vi.fn(), listRuns: vi.fn(), getRun: vi.fn(), run: vi.fn(), preview: vi.fn(), cancel: vi.fn(), success: vi.fn(), listAccounts: vi.fn(), getGroups: vi.fn() }))
vi.mock('@/api/admin/pricingSync', () => ({ pricingSyncAPI: mocks }))
vi.mock('@/api/admin/groups', () => ({ default: {}, getAllIncludingInactive: mocks.getGroups }))
vi.mock('@/api/admin/accounts', () => ({ default: {}, list: mocks.listAccounts }))
vi.mock('@/stores/app', () => ({ useAppStore: () => ({ showSuccess: mocks.success }) }))
vi.mock('vue-i18n', async () => ({ ...await vi.importActual<typeof import('vue-i18n')>('vue-i18n'), useI18n: () => ({ t: (key: string) => key }) }))

const config = () => ({ enabled: false, interval_minutes: 360, group_ids: [], platforms: [], auto_create: true, update_existing: true, adopt_existing: false, locked_models: [], revision: 0, next_run_at: null })
const run = (status = 'completed') => ({ id: 7, trigger: 'manual', preview: false, status, started_at: '2026-11-30T10:00:00Z', finished_at: status === 'running' ? undefined : '2026-11-30T10:01:00Z', heartbeat_at: new Date().toISOString(), current: '获取模型：OAuth account', groups_total: 2, groups_done: status === 'running' ? 0 : 2, accounts_total: 2, accounts_done: 1, created: 1, added: 1, updated: 0, warnings: 0, skipped: 0, steps: [{ key: 'discover', status: 'running', message: 'OAuth manifest' }], details: [{ kind: 'account', group_id: 1, group_name: 'OAuth group', account_id: 11, name: 'OAuth account', platform: 'openai', connection_type: 'official_oauth', status: 'success', source: 'upstream', message: 'OAuth manifest', models: [{ model: 'model-a', origin: 'upstream', status: 'ready', reason: '已保存价格' }, { model: 'model-b', price_model: 'internal-b', origin: 'upstream', status: 'skipped', reason: '未通过分组模型白名单' }, { model: 'model-c', origin: 'upstream', status: 'no_price', reason: '未匹配到系统参考价' }] }, { kind: 'model', name: 'Relay group', model: 'public-model', price_model: 'official-model', status: 'added', source: 'catalog', message: 'price matched', after: { input_price: 0.000001, output_price: 0.000002 } }] })
const mountView = () => mount(PricingSyncView, { global: { stubs: { AppLayout: defineComponent({ template: '<main><slot /></main>' }) } } })
function button(wrapper: ReturnType<typeof mountView>, key: string) { return wrapper.findAll('button').find(item => item.text() === `admin.pricingSync.${key}`)! }
async function confirmRun() { document.body.querySelector<HTMLButtonElement>('[data-testid="confirm-run"]')!.click(); await flushPromises() }

describe('PricingSyncView', () => {
  beforeEach(() => { vi.clearAllMocks(); mocks.getGroups.mockResolvedValue([{ id: 1, name: 'OAuth group', platform: 'openai', status: 'active' }, { id: 2, name: 'Relay group', platform: 'anthropic', status: 'active' }]); mocks.listAccounts.mockResolvedValue({ items: [], total: 0, page: 1, page_size: 50 }); mocks.getConfig.mockResolvedValue(config()); mocks.listRuns.mockResolvedValue([]); mocks.getRun.mockResolvedValue(run()); mocks.preview.mockResolvedValue({ ...run(), preview: true }); mocks.saveConfig.mockImplementation(async value => ({ ...value, revision: value.revision + 1 })); mocks.pause.mockResolvedValue({ ...config(), enabled: false, revision: 1 }); mocks.run.mockResolvedValue(run()); mocks.cancel.mockResolvedValue({}) })

  it('shows removed prices without an after card and keeps pending deletions distinct', async () => {
    const value = { ...run(), removed: 1, rebuilds: [{ channel_id: 10, name: 'Shared', complete: true, status: 'saved', checked: 1, message: 'All accounts checked', removed: 1, protected: 0, undetermined: 0 }], details: [
      { kind: 'model', name: 'Shared', model: 'delisted', status: 'removed', message: 'Confirmed absent upstream', before: { input_price: 0.000003, output_price: 0.000004 } },
      { kind: 'model', name: 'Shared', model: 'pending-delete', status: 'planned_remove', message: 'Preview deletion', before: { input_price: 0.000005 } },
      ...run().details,
    ] }
    mocks.listRuns.mockResolvedValue([value]); mocks.getRun.mockResolvedValue(value)
    const wrapper = mountView(); await flushPromises()
    await wrapper.get('[data-testid="section-changes"]').trigger('click')
    await wrapper.get('select[aria-label="Detail filter"]').setValue('removed')
    const table = wrapper.get('#sync-changes table')
    expect(table.text()).toContain('delisted')
    expect(table.text()).toContain('pending-delete')
    expect(table.text()).not.toContain('public-model')
    expect(table.text()).toContain('admin.pricingSync.status.removed')
    expect(table.text()).toContain('admin.pricingSync.status.planned_remove')
    expect(table.text()).toContain('admin.pricingSync.rebuild.noNewPrice')
    expect(table.text()).toContain('0.000003')
    wrapper.unmount()
  })

  it('keeps automatic execution off until the administrator saves the switch', async () => {
    const wrapper = mountView(); await flushPromises()
    expect(wrapper.get('[data-testid="sync-enabled"]').element).toHaveProperty('checked', false)
    expect(button(wrapper, 'runNow').attributes('disabled')).toBeDefined()
    await wrapper.get('[data-testid="sync-enabled"]').setValue(true)
    expect(mocks.saveConfig).not.toHaveBeenCalled()
    await button(wrapper, 'save').trigger('click'); await flushPromises()
    expect(mocks.saveConfig).toHaveBeenCalledWith(expect.objectContaining({ enabled: true, interval_minutes: 360, adopt_existing: false }))
    wrapper.unmount()
  })

  it('does not display disabled defaults or allow editing before settings load', async () => {
    let finishLoad!: (value: ReturnType<typeof config>) => void
    mocks.getConfig.mockReturnValueOnce(new Promise(resolve => { finishLoad = resolve }))
    const wrapper = mountView(); await flushPromises()
    try {
      expect(wrapper.get('[data-testid="config-status"]').text()).toContain('admin.pricingSync.lifecycle.loadingConfig')
      expect(wrapper.find('[data-testid="automation-disabled"]').exists()).toBe(false)
      expect(wrapper.find('[data-testid="sync-enabled"]').exists()).toBe(false)
      expect(button(wrapper, 'save').attributes('disabled')).toBeDefined()
      finishLoad({ ...config(), enabled: true, interval_minutes: 60, revision: 5 }); await flushPromises()
      expect(wrapper.get('[data-testid="sync-enabled"]').element).toHaveProperty('checked', true)
      expect(wrapper.get('[data-testid="config-status"]').text()).toBe('admin.pricingSync.enabled')
      expect(wrapper.find('[data-testid="automation-disabled"]').exists()).toBe(false)
      expect(wrapper.find('[data-testid="config-loading"]').exists()).toBe(false)
    } finally { wrapper.unmount() }
  })

  it('reports an initial config failure as unknown and recovers without showing disabled', async () => {
    mocks.getConfig.mockRejectedValueOnce(new Error('Settings unavailable'))
    const wrapper = mountView(); await flushPromises()
    try {
      expect(wrapper.get('[data-testid="config-status"]').text()).toContain('admin.pricingSync.lifecycle.disconnected')
      expect(wrapper.get('[data-testid="refresh-error"]').text()).toContain('Settings unavailable')
      expect(wrapper.find('[data-testid="automation-disabled"]').exists()).toBe(false)
      expect(wrapper.find('[data-testid="sync-enabled"]').exists()).toBe(false)
      mocks.getConfig.mockResolvedValue({ ...config(), enabled: true, revision: 2 })
      await button(wrapper, 'refresh').trigger('click'); await flushPromises()
      expect(wrapper.get('[data-testid="sync-enabled"]').element).toHaveProperty('checked', true)
      expect(wrapper.find('[data-testid="refresh-error"]').exists()).toBe(false)
    } finally { wrapper.unmount() }
  })

  it('loads settings and continues polling them while execution history is slow', async () => {
    vi.useFakeTimers()
    mocks.getConfig.mockResolvedValue({ ...config(), enabled: true, revision: 2 })
    mocks.listRuns.mockReturnValue(new Promise(() => {}))
    const wrapper = mountView(); await flushPromises()
    try {
      expect(wrapper.get('[data-testid="sync-enabled"]').element).toHaveProperty('checked', true)
      expect(wrapper.find('[data-testid="automation-disabled"]').exists()).toBe(false)
      await wrapper.get('[data-testid="sync-platform-scope"]').setValue('openai')
      expect(button(wrapper, 'save').attributes('disabled')).toBeUndefined()
      expect(button(wrapper, 'runNow').attributes('disabled')).toBeDefined()
      await vi.advanceTimersByTimeAsync(8000); await flushPromises()
      expect(mocks.getConfig.mock.calls.length).toBeGreaterThanOrEqual(3)
      expect(mocks.listRuns).toHaveBeenCalledOnce()
    } finally { wrapper.unmount(); vi.useRealTimers() }
  })

  it('confirms a saved switch immediately while execution details remain pending', async () => {
    vi.useFakeTimers()
    mocks.listRuns.mockResolvedValue([run()])
    mocks.getRun.mockReturnValue(new Promise(() => {}))
    mocks.saveConfig.mockImplementation(async value => {
      const saved = { ...value, revision: value.revision + 1 }
      mocks.getConfig.mockResolvedValue(saved)
      return saved
    })
    const wrapper = mountView(); await flushPromises()
    try {
      await wrapper.get('[data-testid="sync-enabled"]').setValue(true)
      await button(wrapper, 'save').trigger('click'); await flushPromises()
      expect(wrapper.get('[data-testid="config-status"]').text()).toBe('admin.pricingSync.enabled')
      expect(wrapper.find('[data-testid="automation-disabled"]').exists()).toBe(false)
      expect(button(wrapper, 'save').attributes('disabled')).toBeDefined()
      expect(button(wrapper, 'runNow').attributes('disabled')).toBeUndefined()
      const configCalls = mocks.getConfig.mock.calls.length
      const historyCalls = mocks.listRuns.mock.calls.length
      await vi.advanceTimersByTimeAsync(8000); await flushPromises()
      expect(mocks.getConfig.mock.calls.length).toBeGreaterThan(configCalls)
      expect(mocks.listRuns.mock.calls.length).toBeGreaterThan(historyCalls)
    } finally { wrapper.unmount(); vi.useRealTimers() }
  })

  it('keeps settings confirmed and controls usable when only execution details fail', async () => {
    mocks.getConfig.mockResolvedValue({ ...config(), enabled: true })
    mocks.listRuns.mockResolvedValue([run()])
    mocks.getRun.mockRejectedValueOnce(new Error('Details unavailable'))
    const wrapper = mountView(); await flushPromises()
    try {
      expect(wrapper.get('[data-testid="config-status"]').text()).toBe('admin.pricingSync.enabled')
      expect(wrapper.get('[data-testid="detail-error"]').text()).toContain('Details unavailable')
      expect(wrapper.find('[data-testid="refresh-error"]').exists()).toBe(false)
      expect(button(wrapper, 'runNow').attributes('disabled')).toBeUndefined()
      await button(wrapper, 'refresh').trigger('click'); await flushPromises()
      expect(wrapper.find('[data-testid="detail-error"]').exists()).toBe(false)
      expect(wrapper.text()).toContain('OAuth manifest')
    } finally { wrapper.unmount() }
  })

  it('allows a read-only preview while disabled without calling the apply endpoint', async () => {
    const wrapper = mountView(); await flushPromises(); await button(wrapper, 'preview').trigger('click'); await flushPromises()
    expect(mocks.preview).not.toHaveBeenCalled()
    await confirmRun()
    expect(mocks.preview).toHaveBeenCalledOnce(); expect(mocks.run).not.toHaveBeenCalled(); expect(mocks.saveConfig).not.toHaveBeenCalled()
    wrapper.unmount()
  })

  it('labels an overdue schedule honestly and replaces it with the updated server schedule', async () => {
    vi.useFakeTimers()
    vi.setSystemTime(new Date('2026-12-03T04:00:00Z'))
    mocks.getConfig.mockResolvedValue({ ...config(), enabled: true, next_run_at: '2026-12-01T22:47:40Z' })
    const wrapper = mountView(); await flushPromises()
    try {
      const header = wrapper.get('[data-testid="sync-workspace-header"]')
      expect(header.text()).toContain('admin.pricingSync.lifecycle.scheduledFor')
      expect(wrapper.get('[data-testid="sync-live-state"]').text()).toBe('admin.pricingSync.lifecycle.scheduleDue')
      expect(wrapper.get('[data-testid="schedule-delayed"]').exists()).toBe(true)
      mocks.getConfig.mockResolvedValue({ ...config(), enabled: true, next_run_at: '2026-12-03T22:47:40Z' })
      await button(wrapper, 'refresh').trigger('click'); await flushPromises()
      expect(header.text()).toContain('admin.pricingSync.nextRun')
      expect(header.text()).not.toContain('admin.pricingSync.lifecycle.scheduledFor')
      expect(wrapper.find('[data-testid="schedule-delayed"]').exists()).toBe(false)
      expect(wrapper.get('[data-testid="sync-live-state"]').text()).toBe('admin.pricingSync.lifecycle.scheduled')
    } finally { wrapper.unmount(); vi.useRealTimers() }
  })

  it('renders UTC schedule timestamps in Beijing time explicitly', async () => {
    mocks.getConfig.mockResolvedValue({ ...config(), enabled: true, next_run_at: '2026-12-03T22:47:40Z' })
    const wrapper = mountView(); await flushPromises()
    try {
      const expected = new Date('2026-12-04T06:47:40+08:00').toLocaleString(undefined, { timeZone: 'Asia/Shanghai', hour12: false })
      expect(wrapper.get('[data-testid="schedule-time"]').text()).toBe(`${expected} (UTC+8)`)
    } finally { wrapper.unmount() }
  })

  it('does not report a scheduler delay when the current batch is still running', async () => {
    vi.useFakeTimers()
    vi.setSystemTime(new Date('2026-12-03T04:00:00Z'))
    mocks.getConfig.mockResolvedValue({ ...config(), enabled: true, next_run_at: '2026-12-01T22:47:40Z' })
    mocks.listRuns.mockResolvedValue([run('running')]); mocks.getRun.mockResolvedValue(run('running'))
    const wrapper = mountView(); await flushPromises()
    try {
      expect(wrapper.get('[data-testid="sync-live-state"]').text()).toContain('admin.pricingSync.lifecycle.running')
      expect(wrapper.find('[data-testid="schedule-delayed"]').exists()).toBe(false)
    } finally { wrapper.unmount(); vi.useRealTimers() }
  })

  it('explains FX, DeepSeek peak pricing, per-card overrides, and schedule rules in settings', async () => {
    const wrapper = mountView(); await flushPromises()
    await wrapper.get('[data-testid="section-settings"]').trigger('click')
    await wrapper.get('#setting-tab-calculation').trigger('click')
    expect(wrapper.text()).toContain('admin.pricingSync.policy.exchangeTitle')
    expect(wrapper.text()).toContain('admin.pricingSync.policy.peakTitle')
    expect(wrapper.text()).toContain('admin.pricingSync.policy.overwriteTitle')
    wrapper.unmount()
  })

  it.each([true, false])('passes the temporary scope to preview or sync without changing task settings (preview=%s)', async preview => {
    mocks.getConfig.mockResolvedValue({ ...config(), enabled: true, group_ids: [1], platforms: ['openai'] })
    const wrapper = mountView(); await flushPromises()
    await button(wrapper, preview ? 'preview' : 'runNow').trigger('click')
    const scope = { group_ids: [2], platforms: ['anthropic'], account_types: ['apikey'], connection_types: ['relay_api'] }
    document.body.querySelector<HTMLInputElement>('[data-testid="run-scope-custom"]')!.click()
    await flushPromises()
    document.body.querySelector<HTMLInputElement>('[data-testid="run-all-groups"]')!.click()
    await flushPromises()
    document.body.querySelector<HTMLInputElement>('[data-testid="run-group-2"]')!.click()
    document.body.querySelector<HTMLButtonElement>('[data-testid="run-platforms-anthropic"]')!.click()
    document.body.querySelector<HTMLButtonElement>('[data-testid="run-account_types-apikey"]')!.click()
    document.body.querySelector<HTMLButtonElement>('[data-testid="run-connection_types-relay_api"]')!.click()
    await flushPromises()
    await confirmRun()
    expect(preview ? mocks.preview : mocks.run).toHaveBeenCalledWith(scope)
    expect(mocks.saveConfig).not.toHaveBeenCalled()
    wrapper.unmount()
  })

  it('restores live progress and account and price detail after reopening the page', async () => {
    mocks.listRuns.mockResolvedValue([run('running')]); mocks.getRun.mockResolvedValue(run('running'))
    const wrapper = mountView(); await flushPromises()
    expect(wrapper.text()).toContain('OAuth manifest'); expect(wrapper.text()).toContain('public-model'); expect(wrapper.text()).toContain('official-model')
    expect(wrapper.text()).toContain('admin.pricingSync.connections.official_oauth')
    expect(wrapper.text()).toContain('model-a'); expect(wrapper.text()).toContain('model-b'); expect(wrapper.text()).toContain('model-c')
    expect(wrapper.text()).toContain('未通过分组模型白名单'); expect(wrapper.text()).toContain('未匹配到系统参考价')
    await button(wrapper, 'stop').trigger('click'); await flushPromises(); expect(mocks.cancel).toHaveBeenCalledWith(7)
    wrapper.unmount()
  })

  it('saves a platform scope with the selected group settings', async () => {
    const wrapper = mountView(); await flushPromises()
    await wrapper.get('[data-testid="sync-platform-scope"]').setValue('openai')
    await wrapper.get('[data-testid="sync-enabled"]').setValue(true)
    await button(wrapper, 'save').trigger('click'); await flushPromises()
    expect(mocks.saveConfig).toHaveBeenCalledWith(expect.objectContaining({ platforms: ['openai'], group_ids: [] }))
    wrapper.unmount()
  })

  it('keeps group selection explicit when combined with a platform filter', async () => {
    const wrapper = mountView(); await flushPromises()
    await wrapper.get('[data-testid="sync-group-scope"]').setValue('selected')
    await wrapper.get('[data-testid="sync-platform-scope"]').setValue('anthropic')
    expect(wrapper.findAll('button').some(item => item.text() === 'OAuth group')).toBe(false)
    await wrapper.findAll('button').find(item => item.text() === 'Relay group')!.trigger('click')
    await button(wrapper, 'save').trigger('click'); await flushPromises()
    expect(mocks.saveConfig).toHaveBeenCalledWith(expect.objectContaining({ platforms: ['anthropic'], group_ids: [2] }))
    wrapper.unmount()
  })

  it('filters diagnostics by model outcome and keeps the rejection reason visible', async () => {
    mocks.listRuns.mockResolvedValue([run()])
    const wrapper = mountView(); await flushPromises()
    await wrapper.get('[aria-label="admin.pricingSync.modelFilter"]').setValue('no_price')
    const diagnostics = wrapper.get('[data-testid="diagnostic-list"]')
    expect(diagnostics.text()).toContain('model-c')
    expect(diagnostics.text()).toContain('未匹配到系统参考价')
    expect(diagnostics.text()).not.toContain('model-a')
    expect(diagnostics.text()).not.toContain('model-b')
    wrapper.unmount()
  })

  it('includes unchanged prices in adopted results instead of issues', async () => {
    const record = run()
    record.details[0]!.models![0]!.status = 'unchanged'
    record.details[0]!.models![0]!.reason = '价格一致，无需重新写入；清理暂缓：账号关闭调度'
    mocks.listRuns.mockResolvedValue([record]); mocks.getRun.mockResolvedValue(record)
    const wrapper = mountView(); await flushPromises()
    await wrapper.get('[aria-label="admin.pricingSync.modelFilter"]').setValue('ready')
    expect(wrapper.get('[data-testid="diagnostic-list"]').text()).toContain('model-a')
    expect(wrapper.get('[data-testid="diagnostic-list"]').text()).toContain('价格一致，无需重新写入')
    await wrapper.get('[aria-label="admin.pricingSync.modelFilter"]').setValue('issue')
    expect(wrapper.get('[data-testid="diagnostic-list"]').text()).not.toContain('model-a')
    expect(wrapper.get('[data-testid="diagnostic-list"]').text()).toContain('model-c')
    wrapper.unmount()
  })

  it('keeps an edited configuration when background status refreshes', async () => {
    const wrapper = mountView(); await flushPromises(); await wrapper.get('[data-testid="sync-enabled"]').setValue(true)
    await button(wrapper, 'refresh').trigger('click'); await flushPromises()
    expect(wrapper.get('[data-testid="sync-enabled"]').element).toHaveProperty('checked', true)
    expect(button(wrapper, 'preview').attributes('disabled')).toBeDefined()
    wrapper.unmount()
  })

  it('links group and account filters, preserves skipped accounts, and clears the selection', async () => {
    const record = run()
    record.details.push({ ...record.details[0]!, group_id: 2, group_name: 'Relay group', account_id: 22, name: 'Relay account', status: 'skipped', message: '账号已关闭调度', models: [] })
    record.details.push({ ...record.details[0]!, group_id: 2, group_name: 'Relay group', account_id: 23, name: 'Second account' })
    mocks.listRuns.mockResolvedValue([record]); mocks.getRun.mockResolvedValue(record)
    const wrapper = mountView(); await flushPromises()
    const diagnostics = () => wrapper.get('[data-testid="diagnostic-list"]')
    await wrapper.get('[data-testid="diagnostic-group"]').setValue('2')
    expect(diagnostics().text()).not.toContain('OAuth account')
    expect(diagnostics().text()).toContain('Relay account')
    expect(wrapper.get('[data-testid="diagnostic-account"]').text()).not.toContain('OAuth account')
    await wrapper.get('[data-testid="diagnostic-account"]').setValue('22')
    expect(diagnostics().text()).not.toContain('Second account')
    expect(diagnostics().text()).toContain('账号已关闭调度')
    await wrapper.get('[data-testid="diagnostic-group"]').setValue('1')
    expect((wrapper.get('[data-testid="diagnostic-account"]').element as HTMLSelectElement).value).toBe('all')
    expect(diagnostics().text()).toContain('OAuth account')
    await wrapper.get('[data-testid="diagnostic-group"]').setValue('all')
    await wrapper.get('[data-testid="diagnostic-state"]').setValue('skipped')
    expect(diagnostics().text()).toContain('Relay account')
    expect(diagnostics().text()).not.toContain('OAuth account')
    await button(wrapper, 'clearFilters').trigger('click')
    expect(diagnostics().text()).toContain('OAuth account')
    expect(diagnostics().text()).toContain('Second account')
    expect(mocks.run).not.toHaveBeenCalled(); expect(mocks.saveConfig).not.toHaveBeenCalled()
    wrapper.unmount()
  })

  it('filters skipped accounts independently, resets pagination, and clears the skip filter', async () => {
    const record = run()
    record.details = Array.from({ length: 12 }, (_, index) => ({ ...record.details[0]!, account_id: 100 + index, name: `Processed ${index + 1}` }))
    record.details.push({ ...record.details[0]!, account_id: 200, name: 'Skipped relay', status: 'skipped', models: [], message: '账号已关闭调度' })
    mocks.listRuns.mockResolvedValue([record]); mocks.getRun.mockResolvedValue(record)
    const wrapper = mountView(); await flushPromises()
    const list = () => wrapper.get('[data-testid="diagnostic-list"]')
    const filter = wrapper.get('[data-testid="diagnostic-skip-filter"]')
    expect(filter.element.closest('details')).toBeNull()
    await wrapper.get('[data-testid="diagnostic-next"]').trigger('click')
    await filter.setValue('skipped')
    expect(list().findAll('[data-testid="diagnostic-select"]')).toHaveLength(1)
    expect(list().text()).toContain('账号已关闭调度')
    expect(list().text()).not.toContain('Processed')
    expect(wrapper.get('[data-testid="diagnostic-previous"]').attributes('disabled')).toBeDefined()
    await filter.setValue('not_skipped')
    expect(list().findAll('[data-testid="diagnostic-select"]')).toHaveLength(10)
    expect(list().text()).toContain('Processed 1')
    expect(list().text()).not.toContain('Skipped relay')
    // A skipped model does not make its parent account a skipped account.
    expect(list().text()).toContain('model-b')
    await button(wrapper, 'refresh').trigger('click'); await flushPromises()
    expect(filter.element).toHaveProperty('value', 'not_skipped')
    await button(wrapper, 'clearFilters').trigger('click')
    expect(filter.element).toHaveProperty('value', 'all')
    await wrapper.get('[data-testid="diagnostic-next"]').trigger('click')
    expect(list().text()).toContain('Skipped relay')
    expect(mocks.run).not.toHaveBeenCalled(); expect(mocks.saveConfig).not.toHaveBeenCalled()
    wrapper.unmount()
  })

  it('paginates accounts, renders model details on demand, and resets the page on filtering', async () => {
    const record = run()
    record.details = Array.from({ length: 25 }, (_, index) => ({ ...record.details[0]!, account_id: 100 + index, name: `Account ${index + 1}` }))
    mocks.listRuns.mockResolvedValue([record]); mocks.getRun.mockResolvedValue(record)
    const wrapper = mountView(); await flushPromises()
    const list = () => wrapper.get('[data-testid="diagnostic-list"]')
    expect(list().findAll('[data-testid="diagnostic-select"]')).toHaveLength(10)
    expect(list().text()).toContain('model-a')
    await list().findAll('[data-testid="diagnostic-select"]')[1]!.trigger('click')
    expect(wrapper.get('[data-testid="account-detail-body"]').text()).toContain('model-a')
    await wrapper.get('[data-testid="diagnostic-next"]').trigger('click')
    expect(list().text()).toContain('Account 11')
    await wrapper.get('[data-testid="diagnostic-next"]').trigger('click')
    expect(list().findAll('[data-testid="diagnostic-select"]')).toHaveLength(5)
    expect(wrapper.get('[data-testid="diagnostic-next"]').attributes('disabled')).toBeDefined()
    await wrapper.get('[data-testid="diagnostic-account"]').setValue('100')
    expect(list().findAll('[data-testid="diagnostic-select"]')).toHaveLength(1)
    expect(list().text()).toContain('Account 1')
    expect(list().text()).toContain('model-a')
    expect(wrapper.get('[data-testid="diagnostic-previous"]').attributes('disabled')).toBeDefined()
    wrapper.unmount()
  })

  it('shows a busy preview action and disables duplicate requests', async () => {
    let complete: (value: ReturnType<typeof run>) => void = () => {}
    mocks.preview.mockReturnValue(new Promise(resolve => { complete = resolve }))
    const wrapper = mountView(); await flushPromises()
    await button(wrapper, 'preview').trigger('click')
    await confirmRun()
    expect(button(wrapper, 'previewing').attributes('aria-busy')).toBe('true')
    expect(button(wrapper, 'previewing').attributes('disabled')).toBeDefined()
    complete(run()); await flushPromises()
    expect(button(wrapper, 'preview').attributes('aria-busy')).toBe('false')
    expect(mocks.preview).toHaveBeenCalledOnce()
    wrapper.unmount()
  })

  it('keeps account filters during polling and resets them when selecting another run', async () => {
    const record = run()
    mocks.listRuns.mockResolvedValue([record, { ...record, id: 8 }]); mocks.getRun.mockResolvedValue(record)
    const wrapper = mountView(); await flushPromises()
    await wrapper.get('[data-testid="diagnostic-account"]').setValue('11')
    await wrapper.get('[data-testid="diagnostic-search"]').setValue('model-c')
    await button(wrapper, 'refresh').trigger('click'); await flushPromises()
    expect((wrapper.get('[data-testid="diagnostic-account"]').element as HTMLSelectElement).value).toBe('11')
    mocks.getRun.mockResolvedValue({ ...record, id: 8 })
    await wrapper.findAll('button').filter(item => item.text() === 'admin.pricingSync.view')[1]!.trigger('click'); await flushPromises()
    expect((wrapper.get('[data-testid="diagnostic-account"]').element as HTMLSelectElement).value).toBe('all')
    expect((wrapper.get('[data-testid="diagnostic-search"]').element as HTMLInputElement).value).toBe('')
    wrapper.unmount()
  })

  it('loads groups outside the selected run and searches account management across all pages', async () => {
    mocks.getGroups.mockResolvedValue([{ id: 1, name: 'OAuth group', platform: 'openai', status: 'active' }, { id: 99, name: 'Inactive group', platform: 'openai', status: 'inactive' }])
    mocks.listRuns.mockResolvedValue([run()])
    mocks.listAccounts.mockImplementation(async (_page, _size, filters) => ({ items: filters?.search === 'Missing account' ? [{ id: 999, name: 'Missing account', platform: 'openai', type: 'apikey', group_ids: [99] }] : [], total: filters?.search ? 1 : 0, page: 1, page_size: 50 }))
    const wrapper = mountView(); await flushPromises()
    expect(wrapper.get('[data-testid="diagnostic-group"]').text()).toContain('Inactive group #99')
    await wrapper.get('[data-testid="diagnostic-group"]').setValue('99'); await flushPromises()
    await wrapper.get('[data-testid="diagnostic-search"]').setValue('Missing account')
    await vi.waitFor(() => expect(mocks.listAccounts).toHaveBeenCalledWith(1, 50, expect.objectContaining({ group: '99', search: 'Missing account', lite: '1' }), expect.anything()))
    await flushPromises()
    expect(wrapper.get('[data-testid="diagnostic-account"]').text()).toContain('Missing account #999')
    expect(wrapper.get('[data-testid="diagnostic-list"]').text()).toContain('admin.pricingSync.noAccountFlow')
    expect(mocks.run).not.toHaveBeenCalled(); expect(mocks.preview).not.toHaveBeenCalled()
    wrapper.unmount()
  })

  it('makes accounts discoverable without any previous run and allows loading later pages', async () => {
    const account = { id: 201, name: 'Page one account', platform: 'openai', type: 'apikey', group_ids: [1] }
    mocks.listAccounts.mockImplementation(async (page: number) => ({ items: page === 1 ? [account] : [{ ...account, id: 202, name: 'Page two account' }], total: 2, page, page_size: 50 }))
    const wrapper = mountView(); await flushPromises()
    expect(wrapper.get('[data-testid="diagnostic-account"]').text()).toContain('Page one account')
    await wrapper.get('[data-testid="directory-more"]').trigger('click'); await flushPromises()
    expect(wrapper.get('[data-testid="diagnostic-account"]').text()).toContain('Page two account')
    await wrapper.get('[data-testid="diagnostic-account"]').setValue('202')
    expect(wrapper.get('[data-testid="diagnostic-list"]').text()).toContain('Page two account')
    expect(wrapper.get('[data-testid="diagnostic-list"]').text()).toContain('admin.pricingSync.noAccountFlow')
    wrapper.unmount()
  })

  it('does not replace newer account search results with a slower earlier response', async () => {
    type Result = { items: { id: number; name: string; platform: string; type: string; group_ids: number[] }[]; total: number; page: number; page_size: number }
    let finishSlow: (value: Result) => void = () => {}
    mocks.listAccounts.mockImplementation(async (_page, _size, filters) => {
      if (filters?.search === 'slow') return new Promise<Result>(resolve => { finishSlow = resolve })
      return { items: filters?.search === 'fast' ? [{ id: 302, name: 'fast account', platform: 'openai', type: 'apikey', group_ids: [1] }] : [], total: filters?.search === 'fast' ? 1 : 0, page: 1, page_size: 50 }
    })
    const wrapper = mountView(); await flushPromises()
    await wrapper.get('[data-testid="diagnostic-search"]').setValue('slow')
    await vi.waitFor(() => expect(mocks.listAccounts).toHaveBeenCalledWith(1, 50, expect.objectContaining({ search: 'slow' }), expect.anything()))
    await wrapper.get('[data-testid="diagnostic-search"]').setValue('fast')
    await vi.waitFor(() => expect(wrapper.get('[data-testid="diagnostic-account"]').text()).toContain('fast account'))
    finishSlow({ items: [{ id: 301, name: 'slow account', platform: 'openai', type: 'apikey', group_ids: [1] }], total: 1, page: 1, page_size: 50 }); await flushPromises()
    expect(wrapper.get('[data-testid="diagnostic-account"]').text()).toContain('fast account')
    expect(wrapper.get('[data-testid="diagnostic-account"]').text()).not.toContain('slow account')
    wrapper.unmount()
  })

  it('finds an existing flow by the current account name after the account was renamed', async () => {
    mocks.listRuns.mockResolvedValue([run()])
    mocks.listAccounts.mockResolvedValue({ items: [{ id: 11, name: 'Renamed account', platform: 'openai', type: 'oauth', group_ids: [1] }], total: 1, page: 1, page_size: 50 })
    const wrapper = mountView(); await flushPromises()
    await wrapper.get('[data-testid="diagnostic-search"]').setValue('Renamed account')
    expect(wrapper.get('[data-testid="diagnostic-list"]').text()).toContain('model-a')
    expect(wrapper.get('[data-testid="diagnostic-list"]').text()).not.toContain('admin.pricingSync.noAccountFlow')
    wrapper.unmount()
  })
  it('shows exact and AI evidence separately and opens the immutable price snapshot', async () => {
    const record = run()
    const audit = { method: 'exact', status: 'matched', requested_model: 'model-a', reference_model: 'model-a', reason: 'Exact catalog key', checked_at: '2026-12-01T10:00:00Z', catalog_hash: 'historical-catalog', price: { input_price: 0.000001, output_price: 0.000002 } }
    const aiAudit = { ...audit, method: 'ai', requested_model: 'model-c', reference_model: 'known-model', reason: 'AI selected an existing card', ai_model: 'judge-model', api_key_id: 7, api_key_name: 'My judge key', request: 'candidate input', response: 'decision output' }
    const data = { ...record, details: [{ ...record.details[0]!, models: [
      { model: 'model-a', origin: 'upstream', status: 'ready', reason: 'saved', match: audit },
      { model: 'model-c', origin: 'upstream', status: 'ready', reason: 'saved', match: aiAudit }
    ] }] }
    mocks.listRuns.mockResolvedValue([data]); mocks.getRun.mockResolvedValue(data)
    const wrapper = mountView(); await flushPromises()
    await wrapper.get('[data-testid="diagnostic-account"]').setValue('11')
    await wrapper.get('[data-testid="match-filter"]').setValue('ai')
    expect(wrapper.get('[data-testid="diagnostic-list"]').text()).toContain('model-c')
    expect(wrapper.get('[data-testid="diagnostic-list"]').text()).not.toContain('model-a')
    await wrapper.get('[data-testid="model-audit"]').trigger('click'); await flushPromises()
    expect(document.body.textContent).toContain('historical-catalog')
    expect(document.body.textContent).toContain('My judge key #7')
    expect(document.body.textContent).toContain('$1/1M tokens')
    expect(document.body.textContent).toContain('AI selected an existing card')
    wrapper.unmount()
  })

  it('keeps the selected tab while automatic and manual refreshes update run data', async () => {
    vi.useFakeTimers()
    mocks.listRuns.mockResolvedValue([run('running')])
    mocks.getRun.mockResolvedValue(run('running'))
    const wrapper = mountView()
    try {
      await flushPromises()
      for (const section of ['matching', 'accounts', 'changes', 'settings', 'history']) {
        await wrapper.get(`[data-testid="section-${section}"]`).trigger('click')
        const calls = mocks.getRun.mock.calls.length
        await vi.advanceTimersByTimeAsync(8000)
        await flushPromises()
        expect(mocks.getRun.mock.calls.length).toBeGreaterThan(calls)
        expect(wrapper.get(`#sync-${section}`).isVisible()).toBe(true)
        expect(wrapper.get(`#sync-tab-${section}`).attributes('aria-selected')).toBe('true')
        await button(wrapper, 'refresh').trigger('click'); await flushPromises()
        expect(wrapper.get(`#sync-${section}`).isVisible()).toBe(true)
      }
      await wrapper.get('[data-testid="section-settings"]').trigger('click')
      await wrapper.get('[data-testid="sync-enabled"]').setValue(true)
      await button(wrapper, 'lifecycle.saveAndStop').trigger('click'); await flushPromises()
      expect(wrapper.get('#sync-settings').isVisible()).toBe(true)
      expect(button(wrapper, 'stopping').exists()).toBe(true)
      expect(wrapper.get('#sync-settings').isVisible()).toBe(true)
    } finally {
      wrapper.unmount()
      vi.useRealTimers()
    }
  })

  it('keeps controls outside the scroll pane, resets scroll on tab changes, and preserves it on refresh', async () => {
    mocks.listRuns.mockResolvedValue([run()])
    const wrapper = mountView(); await flushPromises()
    try {
      const pane = wrapper.get('[data-testid="sync-content"]').element as HTMLElement
      expect(pane.contains(wrapper.get('[data-testid="sync-workspace-header"]').element)).toBe(false)
      expect(pane.contains(wrapper.get('[data-testid="section-matching"]').element)).toBe(false)
      pane.scrollTop = 360
      await wrapper.get('[data-testid="section-matching"]').trigger('click')
      expect(pane.scrollTop).toBe(0)
      pane.scrollTop = 240
      await button(wrapper, 'refresh').trigger('click'); await flushPromises()
      expect(pane.scrollTop).toBe(240)
      expect(wrapper.get('#sync-matching').isVisible()).toBe(true)
      mocks.getConfig.mockRejectedValueOnce(new Error('Refresh failed'))
      await button(wrapper, 'refresh').trigger('click'); await flushPromises()
      expect(pane.scrollTop).toBe(0)
      expect(wrapper.get('[data-testid="refresh-error"]').text()).toContain('Refresh failed')
    } finally {
      wrapper.unmount()
    }
  })

  it('treats a draft changed back to its saved values as clean after polling', async () => {
    const fullConfig = { ...config(), probe_enabled: false, ai_enabled: false, ai_api_key_id: 0, ai_model: '', ai_owner_id: 0, ai_retry_count: 3, ai_retry_interval_seconds: 10 }
    mocks.getConfig.mockResolvedValue(fullConfig)
    const wrapper = mountView(); await flushPromises()
    try {
      await wrapper.get('[data-testid="sync-enabled"]').setValue(true)
      await button(wrapper, 'refresh').trigger('click'); await flushPromises()
      await wrapper.get('[data-testid="sync-enabled"]').setValue(false)
      expect(wrapper.text()).not.toContain('admin.pricingSync.redesign.actionBlockedDirty')
      expect(button(wrapper, 'save').attributes('disabled')).toBeDefined()
    } finally { wrapper.unmount() }
  })

  it('ignores an older config poll after saving newer settings', async () => {
    let serverConfig = { ...config(), probe_enabled: false, ai_enabled: false, ai_api_key_id: 0, ai_model: '', ai_owner_id: 0, ai_retry_count: 3, ai_retry_interval_seconds: 10 }
    let resolveOld!: (value: ReturnType<typeof config>) => void
    mocks.getConfig.mockImplementation(async () => serverConfig)
    mocks.saveConfig.mockImplementation(async value => { serverConfig = { ...value, revision: value.revision + 1 }; return serverConfig })
    const wrapper = mountView(); await flushPromises()
    try {
      mocks.getConfig.mockReturnValueOnce(new Promise(resolve => { resolveOld = resolve }))
      await button(wrapper, 'refresh').trigger('click')
      await wrapper.get('[data-testid="sync-enabled"]').setValue(true)
      await button(wrapper, 'save').trigger('click'); await flushPromises()
      expect(wrapper.get('[data-testid="sync-enabled"]').element).toHaveProperty('checked', true)
      resolveOld(config()); await flushPromises()
      expect(wrapper.get('[data-testid="sync-enabled"]').element).toHaveProperty('checked', true)
      expect(button(wrapper, 'save').attributes('disabled')).toBeDefined()
    } finally { wrapper.unmount() }
  })

  it('follows new executions automatically and pins a selected history run', async () => {
    const oldRun = run()
    const newRun = { ...run('running'), id: 8 }
    mocks.listRuns.mockResolvedValue([oldRun]); mocks.getRun.mockImplementation(async id => id === 8 ? newRun : oldRun)
    const wrapper = mountView(); await flushPromises()
    try {
      mocks.listRuns.mockResolvedValue([newRun, oldRun])
      await button(wrapper, 'refresh').trigger('click'); await flushPromises()
      expect(mocks.getRun).toHaveBeenLastCalledWith(8)
      expect(wrapper.text()).toContain('#8')
      await wrapper.get('[data-testid="section-history"]').trigger('click')
      await wrapper.findAll('button').filter(item => item.text() === 'admin.pricingSync.view')[1]!.trigger('click'); await flushPromises()
      expect(wrapper.get('[data-testid="history-pinned"]').text()).toContain('#7')
      await button(wrapper, 'refresh').trigger('click'); await flushPromises()
      expect(mocks.getRun).toHaveBeenLastCalledWith(7)
      await button(wrapper, 'lifecycle.followLatest').trigger('click'); await flushPromises()
      expect(mocks.getRun).toHaveBeenLastCalledWith(8)
      expect(wrapper.find('[data-testid="history-pinned"]').exists()).toBe(false)
    } finally { wrapper.unmount() }
  })

  it('keeps a visible stopping state until the worker confirms cancellation', async () => {
    let finishStop!: () => void
    mocks.listRuns.mockResolvedValue([run('running')]); mocks.getRun.mockResolvedValue(run('running'))
    mocks.cancel.mockReturnValue(new Promise(resolve => { finishStop = () => resolve({}) }))
    const wrapper = mountView(); await flushPromises()
    try {
      await button(wrapper, 'stop').trigger('click')
      expect(button(wrapper, 'stopping').attributes('disabled')).toBeDefined()
      expect(wrapper.text()).toContain('admin.pricingSync.lifecycle.stopping')
      finishStop(); await flushPromises()
      expect(wrapper.get('[data-testid="stop-progress"]').text()).toContain('admin.pricingSync.lifecycle.stopWaiting')
      mocks.listRuns.mockResolvedValue([run('cancelled')]); mocks.getRun.mockResolvedValue(run('cancelled'))
      await button(wrapper, 'refresh').trigger('click'); await flushPromises()
      expect(wrapper.find('[data-testid="stop-progress"]').exists()).toBe(false)
      expect(wrapper.text()).toContain('admin.pricingSync.lifecycle.stopFinished')
    } finally { wrapper.unmount() }
  })

  it('pauses scheduling using the last saved scope while preserving other draft fields', async () => {
    mocks.getConfig.mockResolvedValue({ ...config(), enabled: true })
    const wrapper = mountView(); await flushPromises()
    try {
      await wrapper.get('[data-testid="sync-enabled"]').setValue(false)
      await wrapper.get('[data-testid="sync-platform-scope"]').setValue('openai')
      await wrapper.get('[data-testid="pause-automation"]').trigger('click'); await flushPromises()
      expect(mocks.pause).toHaveBeenCalledOnce(); expect(mocks.saveConfig).not.toHaveBeenCalled()
      expect(wrapper.text()).toContain('admin.pricingSync.lifecycle.pauseAccepted')
      expect((wrapper.get('[data-testid="sync-platform-scope"]').element as HTMLSelectElement).value).toBe('openai')
    } finally { wrapper.unmount() }
  })

  it('keeps edits made while a save request is in flight as a new draft', async () => {
    let finishSave!: () => void
    mocks.saveConfig.mockImplementation(value => new Promise(resolve => {
      finishSave = () => {
        const saved = { ...value, revision: value.revision + 1 }
        mocks.getConfig.mockResolvedValue(saved); resolve(saved)
      }
    }))
    const wrapper = mountView(); await flushPromises()
    try {
      await wrapper.get('[data-testid="sync-enabled"]').setValue(true)
      await button(wrapper, 'save').trigger('click')
      await wrapper.get('[data-testid="sync-platform-scope"]').setValue('openai')
      finishSave(); await flushPromises()
      expect(wrapper.get('[data-testid="sync-platform-scope"]').element).toHaveProperty('value', 'openai')
      expect(button(wrapper, 'save').attributes('disabled')).toBeUndefined()
      expect(wrapper.text()).not.toContain('admin.pricingSync.lifecycle.configConflict')
    } finally { wrapper.unmount() }
  })

  it('reconciles a committed save after its response was lost', async () => {
    mocks.saveConfig.mockImplementation(async value => {
      mocks.getConfig.mockResolvedValue({ ...value, revision: value.revision + 1 })
      throw new Error('Response lost')
    })
    const wrapper = mountView(); await flushPromises()
    try {
      await wrapper.get('[data-testid="sync-enabled"]').setValue(true)
      await button(wrapper, 'save').trigger('click'); await flushPromises()
      expect(wrapper.get('[data-testid="sync-enabled"]').element).toHaveProperty('checked', true)
      expect(button(wrapper, 'save').attributes('disabled')).toBeDefined()
      expect(wrapper.text()).toContain('admin.pricingSync.lifecycle.saveConfirmed')
      expect(wrapper.text()).not.toContain('Response lost')
      expect(wrapper.text()).not.toContain('admin.pricingSync.lifecycle.configConflict')
    } finally { wrapper.unmount() }
  })

  it('protects a draft from a concurrent settings update and allows reloading it', async () => {
    const wrapper = mountView(); await flushPromises()
    try {
      await wrapper.get('[data-testid="sync-enabled"]').setValue(true)
      mocks.getConfig.mockResolvedValue({ ...config(), revision: 3, platforms: ['anthropic'] })
      await button(wrapper, 'refresh').trigger('click'); await flushPromises()
      expect(wrapper.text()).toContain('admin.pricingSync.lifecycle.configConflict')
      expect(button(wrapper, 'save').attributes('disabled')).toBeDefined()
      expect(wrapper.get('[data-testid="sync-enabled"]').element).toHaveProperty('checked', true)
      await button(wrapper, 'lifecycle.reloadSettings').trigger('click')
      expect(wrapper.get('[data-testid="sync-enabled"]').element).toHaveProperty('checked', false)
      expect(wrapper.get('[data-testid="sync-platform-scope"]').element).toHaveProperty('value', 'anthropic')
      expect(wrapper.text()).not.toContain('admin.pricingSync.lifecycle.configConflict')
    } finally { wrapper.unmount() }
  })

  it('recovers stopping state after reopening and disables actions on refresh failure', async () => {
    const stopping = { ...run('running'), stop_requested_at: new Date().toISOString(), stop_reason: 'manual_stop' }
    mocks.listRuns.mockResolvedValue([stopping]); mocks.getRun.mockResolvedValue(stopping)
    const wrapper = mountView(); await flushPromises()
    try {
      expect(wrapper.get('[data-testid="stop-progress"]').exists()).toBe(true)
      expect(button(wrapper, 'stopping').attributes('disabled')).toBeDefined()
      mocks.getConfig.mockRejectedValueOnce(new Error('Offline'))
      await button(wrapper, 'refresh').trigger('click'); await flushPromises()
      expect(wrapper.get('[data-testid="sync-live-state"]').text()).toContain('admin.pricingSync.lifecycle.disconnected')
      expect(wrapper.get('[data-testid="stop-progress"]').exists()).toBe(true)
      await button(wrapper, 'refresh').trigger('click'); await flushPromises()
      expect(wrapper.find('[data-testid="refresh-error"]').exists()).toBe(false)
    } finally { wrapper.unmount() }
  })

  it('polls execution state even when loading the account directory never finishes', async () => {
    vi.useFakeTimers()
    mocks.listAccounts.mockReturnValue(new Promise(() => {}))
    const wrapper = mountView()
    try {
      await flushPromises()
      const calls = mocks.getConfig.mock.calls.length
      await vi.advanceTimersByTimeAsync(8000); await flushPromises()
      expect(mocks.getConfig.mock.calls.length).toBeGreaterThan(calls)
      expect(button(wrapper, 'preview').attributes('disabled')).toBeUndefined()
      await button(wrapper, 'refresh').trigger('click'); await flushPromises()
      expect(button(wrapper, 'refresh').attributes('disabled')).toBeUndefined()
    } finally { wrapper.unmount(); vi.useRealTimers() }
  })

  it('separates functional tabs and preserves filters and unsaved settings across switches', async () => {
    mocks.listRuns.mockResolvedValue([run()])
    const wrapper = mountView(); await flushPromises()
    expect(wrapper.get('#sync-execution').isVisible()).toBe(true)
    expect(wrapper.get('#sync-accounts').isVisible()).toBe(false)
    expect(wrapper.get('#sync-settings').isVisible()).toBe(false)
    await wrapper.get('[data-testid="section-accounts"]').trigger('click')
    await wrapper.get('[data-testid="diagnostic-account"]').setValue('11')
    await wrapper.get('[data-testid="section-settings"]').trigger('click')
    await wrapper.get('[data-testid="sync-enabled"]').setValue(true)
    await wrapper.get('[data-testid="section-matching"]').trigger('click')
    expect(wrapper.get('#sync-settings').isVisible()).toBe(false)
    expect(wrapper.get('#sync-matching').isVisible()).toBe(true)
    await wrapper.get('[data-testid="section-accounts"]').trigger('click')
    expect(wrapper.get('[data-testid="diagnostic-account"]').element).toHaveProperty('value', '11')
    await wrapper.get('[data-testid="section-settings"]').trigger('click')
    expect(wrapper.get('[data-testid="sync-enabled"]').element).toHaveProperty('checked', true)
    expect(mocks.saveConfig).not.toHaveBeenCalled()
    await wrapper.get('[data-testid="section-settings"]').trigger('keydown', { key: 'ArrowRight' })
    expect(wrapper.get('[data-testid="section-history"]').attributes('aria-selected')).toBe('true')
    wrapper.unmount()
  })

})

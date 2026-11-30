import { defineComponent } from 'vue'
import { mount, flushPromises } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import PricingSyncView from '@/views/admin/PricingSyncView.vue'

const mocks = vi.hoisted(() => ({ getConfig: vi.fn(), saveConfig: vi.fn(), listRuns: vi.fn(), getRun: vi.fn(), run: vi.fn(), preview: vi.fn(), cancel: vi.fn(), success: vi.fn() }))
vi.mock('@/api/admin/pricingSync', () => ({ pricingSyncAPI: mocks }))
vi.mock('@/api/admin/groups', () => ({ default: {}, getAll: vi.fn().mockResolvedValue([{ id: 1, name: 'OAuth group', platform: 'openai' }, { id: 2, name: 'Relay group', platform: 'anthropic' }]) }))
vi.mock('@/stores/app', () => ({ useAppStore: () => ({ showSuccess: mocks.success }) }))
vi.mock('vue-i18n', async () => ({ ...await vi.importActual<typeof import('vue-i18n')>('vue-i18n'), useI18n: () => ({ t: (key: string) => key }) }))

const config = () => ({ enabled: false, interval_minutes: 360, group_ids: [], platforms: [], auto_create: true, update_existing: true, adopt_existing: false, locked_models: [], revision: 0, next_run_at: null })
const run = (status = 'completed') => ({ id: 7, trigger: 'manual', preview: false, status, started_at: '2026-11-30T10:00:00Z', finished_at: status === 'running' ? undefined : '2026-11-30T10:01:00Z', heartbeat_at: new Date().toISOString(), current: '获取模型：OAuth account', groups_total: 2, groups_done: status === 'running' ? 0 : 2, accounts_total: 2, accounts_done: 1, created: 1, added: 1, updated: 0, warnings: 0, skipped: 0, steps: [{ key: 'discover', status: 'running', message: 'OAuth manifest' }], details: [{ kind: 'account', group_id: 1, group_name: 'OAuth group', account_id: 11, name: 'OAuth account', platform: 'openai', connection_type: 'official_oauth', status: 'success', source: 'upstream', message: 'OAuth manifest', models: [{ model: 'model-a', origin: 'upstream', status: 'ready', reason: '已保存价格' }, { model: 'model-b', price_model: 'internal-b', origin: 'upstream', status: 'skipped', reason: '未通过分组模型白名单' }, { model: 'model-c', origin: 'upstream', status: 'no_price', reason: '未匹配到系统参考价' }] }, { kind: 'model', name: 'Relay group', model: 'public-model', price_model: 'official-model', status: 'added', source: 'catalog', message: 'price matched', after: { input_price: 0.000001, output_price: 0.000002 } }] })
const mountView = () => mount(PricingSyncView, { global: { stubs: { AppLayout: defineComponent({ template: '<main><slot /></main>' }) } } })
function button(wrapper: ReturnType<typeof mountView>, key: string) { return wrapper.findAll('button').find(item => item.text() === `admin.pricingSync.${key}`)! }

describe('PricingSyncView', () => {
  beforeEach(() => { vi.clearAllMocks(); mocks.getConfig.mockResolvedValue(config()); mocks.listRuns.mockResolvedValue([]); mocks.getRun.mockResolvedValue(run()); mocks.preview.mockResolvedValue({ ...run(), preview: true }); mocks.saveConfig.mockImplementation(async value => ({ ...value, revision: value.revision + 1 })); mocks.run.mockResolvedValue(run()); mocks.cancel.mockResolvedValue({}) })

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

  it('allows a read-only preview while disabled without calling the apply endpoint', async () => {
    const wrapper = mountView(); await flushPromises(); await button(wrapper, 'preview').trigger('click'); await flushPromises()
    expect(mocks.preview).toHaveBeenCalledOnce(); expect(mocks.run).not.toHaveBeenCalled(); expect(mocks.saveConfig).not.toHaveBeenCalled()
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
    const diagnostics = wrapper.get('[aria-labelledby="account-model-diagnostics"]')
    expect(diagnostics.text()).toContain('model-c')
    expect(diagnostics.text()).toContain('未匹配到系统参考价')
    expect(diagnostics.text()).not.toContain('model-a')
    expect(diagnostics.text()).not.toContain('model-b')
    wrapper.unmount()
  })

  it('keeps an edited configuration when background status refreshes', async () => {
    const wrapper = mountView(); await flushPromises(); await wrapper.get('[data-testid="sync-enabled"]').setValue(true)
    await button(wrapper, 'refresh').trigger('click'); await flushPromises()
    expect(wrapper.get('[data-testid="sync-enabled"]').element).toHaveProperty('checked', true)
    expect(button(wrapper, 'preview').attributes('disabled')).toBeDefined()
    wrapper.unmount()
  })
})

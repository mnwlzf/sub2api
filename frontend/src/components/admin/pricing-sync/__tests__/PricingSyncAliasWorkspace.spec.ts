import { defineComponent } from 'vue'
import { mount, flushPromises } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import PricingSyncAliasWorkspace from '../PricingSyncAliasWorkspace.vue'
import type { PricingSyncRun, PricingSyncMatchAudit } from '@/api/admin/pricingSync'

const api = vi.hoisted(() => ({ aliases: vi.fn(), referenceModels: vi.fn(), reviews: vi.fn(), review: vi.fn(), createAlias: vi.fn(), updateAlias: vi.fn(), deleteAlias: vi.fn() }))
vi.mock('@/api/admin/pricingSync', () => ({ pricingSyncAPI: api }))
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))
const dialog = defineComponent({ props: ['show'], template: '<section v-if="show"><slot /><slot name="footer" /></section>' })
const audit: PricingSyncMatchAudit = { method: 'ai', status: 'pending_review', requested_model: 'deepseek-v4.1-flash-1017', reference_model: 'deepseek-flash', platform: 'openai', reason: 'Pending human review', catalog_hash: 'hash', checked_at: '2026-12-01T10:00:00Z', decision: { relationship: 'Flash alias', evidence: ['Same vendor'], uncertainties: ['Version unverified'] } }
const run = (): PricingSyncRun => ({ id: 9, status: 'completed_with_warnings', details: [{ kind: 'model', name: 'Test group', platform: 'openai', status: 'warning', message: 'No price written', match: { ...audit } }, { kind: 'account', name: 'Account A', group_name: 'Group A', platform: 'openai', account_id: 7, status: 'warning', message: 'No price written', models: [{ model: audit.requested_model, status: 'pending_review', reason: 'No price written', origin: 'upstream', match: { ...audit } }] }] } as PricingSyncRun)
function open(mode: 'aliases' | 'reviews' = 'aliases', record = run()) { return mount(PricingSyncAliasWorkspace, { props: { mode, run: record }, global: { stubs: { BaseDialog: dialog } } }) }
beforeEach(() => { vi.clearAllMocks(); api.aliases.mockResolvedValue([]); api.referenceModels.mockResolvedValue(['deepseek-flash', 'deepseek-v4-pro']); api.reviews.mockResolvedValue([]); api.review.mockResolvedValue({}); api.createAlias.mockResolvedValue({}); api.updateAlias.mockResolvedValue({}); api.deleteAlias.mockResolvedValue({}) })

describe('PricingSyncAliasWorkspace', () => {
  it('requires explicit approval and keeps the selected reference across run refreshes', async () => {
    const wrapper = open('reviews'); await flushPromises()
    expect(api.review).not.toHaveBeenCalled()
    expect(wrapper.text()).toContain('Same vendor')
    expect(wrapper.text()).toContain('Version unverified')
    expect(wrapper.text()).toContain('Account A')
    expect(wrapper.findAll('[data-testid="approve-suggestion"]')).toHaveLength(1)
    await wrapper.get('[data-testid="reference-select"]').setValue('deepseek-v4-pro')
    await wrapper.setProps({ run: { ...run() } })
    expect((wrapper.get('[data-testid="reference-select"]').element as HTMLSelectElement).value).toBe('deepseek-v4-pro')
    await wrapper.get('[data-testid="approve-suggestion"]').trigger('click'); await flushPromises()
    expect(api.review).toHaveBeenCalledWith(9, expect.objectContaining({ source_model: audit.requested_model, reference_model: 'deepseek-v4-pro', decision: 'approved', platform: 'openai' }))
    expect(wrapper.text()).toContain('admin.pricingSync.aliases.approvedNotice')
    wrapper.unmount()
  })

  it('allows manual selection after an AI abstention, while blocking active runs', async () => {
    const record = run(); record.details![0]!.match!.reference_model = ''; record.details![1]!.models![0]!.match!.reference_model = ''
    const wrapper = open('reviews', record); await flushPromises()
    expect(wrapper.get('[data-testid="approve-suggestion"]').attributes('disabled')).toBeDefined()
    await wrapper.get('[data-testid="reference-select"]').setValue('deepseek-flash')
    expect(wrapper.get('[data-testid="approve-suggestion"]').attributes('disabled')).toBeUndefined()
    await wrapper.setProps({ run: { ...record, status: 'running' } })
    expect(wrapper.get('[data-testid="approve-suggestion"]').attributes('disabled')).toBeDefined()
    expect(api.review).not.toHaveBeenCalled()
    wrapper.unmount()
  })

  it('creates a manual mapping using a current reference card', async () => {
    const wrapper = open(); await flushPromises()
    await wrapper.get('[data-testid="alias-add"]').trigger('click')
    await wrapper.get('[data-testid="alias-source"]').setValue(audit.requested_model)
    await wrapper.get('[data-testid="reference-select"]').setValue('deepseek-flash')
    await wrapper.get('#alias-editor').trigger('submit'); await flushPromises()
    expect(api.createAlias).toHaveBeenCalledWith(expect.objectContaining({ source_model: audit.requested_model, reference_model: 'deepseek-flash', platform: '', enabled: true }))
    expect(api.review).not.toHaveBeenCalled()
    wrapper.unmount()
  })

  it('shows durable review results without offering approval again', async () => {
    api.reviews.mockResolvedValue([{ run_id: 9, platform: 'openai', source_model: audit.requested_model, reference_model: 'deepseek-flash', decision: 'approved', note: 'Confirmed manually', reviewed_by: 7, reviewed_at: '2026-12-01T10:10:00Z' }])
    const wrapper = open('reviews'); await flushPromises()
    expect(wrapper.find('[data-testid="approve-suggestion"]').exists()).toBe(false)
    expect(wrapper.text()).toContain('Confirmed manually')
    wrapper.unmount()
  })

  it('prevents approving over an existing mapping and reports request failures', async () => {
    api.aliases.mockResolvedValue([{ id: 1, platform: 'openai', source_model: audit.requested_model, reference_model: 'deepseek-flash', enabled: true, note: '' }])
    const wrapper = open('reviews'); await flushPromises()
    expect(wrapper.get('[data-testid="approve-suggestion"]').attributes('disabled')).toBeDefined()
    api.aliases.mockRejectedValue(new Error('Database unavailable'))
    await wrapper.findAll('button').find(v => v.text() === 'admin.pricingSync.refresh')!.trigger('click'); await flushPromises()
    expect(wrapper.get('[role="alert"]').text()).toContain('Database unavailable')
    wrapper.unmount()
  })
})

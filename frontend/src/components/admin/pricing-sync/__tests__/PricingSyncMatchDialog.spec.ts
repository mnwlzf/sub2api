import { mount, flushPromises } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import PricingSyncMatchDialog from '../PricingSyncMatchDialog.vue'
import type { PricingSyncMatchAudit } from '@/api/admin/pricingSync'
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))

const audit = (): PricingSyncMatchAudit => ({ method: 'ai', status: 'matched', requested_model: 'deepseek-v4.1-flash', reference_model: 'deepseek-flash', checked_at: '2026-12-01T10:00:00Z', catalog_hash: 'saved-catalog', reason: 'AI explanation', candidates: ['deepseek-flash', 'deepseek-v4-pro'], candidate_rule: 'Same family text cards', retry_count: 3, retry_interval_seconds: 10, price: { input_price: 0.000001 }, decision: { relationship: 'Flash alias', evidence: ['same vendor'], uncertainties: ['alias not manually verified'] }, attempts: [{ number: 1, status: 'failed', started_at: '2026-12-01T10:00:00Z', finished_at: '2026-12-01T10:00:01Z', duration_ms: 1000, http_status: 503, request_id: 'failed-request', reason: 'Service unavailable', retryable: true }, { number: 2, status: 'matched', started_at: '2026-12-01T10:00:11Z', duration_ms: 200, reason: 'Matched card', retryable: false, response: 'Successful decision' }] })

describe('PricingSyncMatchDialog', () => {
  it('separates original reference, FX, and peak prices into their own tab', async () => {
    const record = audit()
    record.price = { input_price: 0.00000108, output_price: 0.00000432 }
    record.calculation = { manufacturer: 'deepseek', original_fx: 7.2, applied_fx: 7.2, fx_source: 'test source', peak_rule: 'Asia/Shanghai weekdays peak ×2', original_price: { input_price: 0.00000015, output_price: 0.0000006 }, off_peak: { input: 1.08, output: 4.32, cache_read: 0.0216 }, peak: { input: 2.16, output: 8.64, cache_read: 0.0432 } }
    const wrapper = mount(PricingSyncMatchDialog, { global: { stubs: { teleport: true } }, props: { audit: record, model: record.requested_model, context: 'Account', runId: 12 } })
    await wrapper.get('[data-testid="audit-tab-calculation"]').trigger('click')
    const panel = wrapper.get('#audit-panel-calculation')
    expect((panel.element as HTMLElement).style.display).toBe('')
    expect(panel.text()).toContain('test source')
    expect(panel.text()).toContain('7.2')
    expect(panel.text()).toContain('1.08')
    expect(panel.text()).toContain('2.16')
    expect(panel.text()).toContain('0.15')
    expect(panel.text()).toContain('0.0432')
    expect(panel.text()).not.toContain('43,200')
    wrapper.unmount()
  })
  it('separates summary, attempt evidence, candidates and raw records without losing context', async () => {
    const wrapper = mount(PricingSyncMatchDialog, { global: { stubs: { teleport: true } }, props: { audit: audit(), model: 'deepseek-v4.1-flash', context: 'Group / Account', runId: 12 } })
    await flushPromises()
    expect((wrapper.get('#audit-panel-result').element as HTMLElement).style.display).toBe('')
    expect(wrapper.get('#audit-panel-result').text()).toContain('Flash alias')
    expect(wrapper.get('#audit-panel-result').text()).toContain('alias not manually verified')
    expect((wrapper.get('#audit-panel-attempts').element as HTMLElement).style.display).toBe('none')
    await wrapper.get('[data-testid="audit-tab-attempts"]').trigger('click')
    expect((wrapper.get('#audit-panel-attempts').element as HTMLElement).style.display).toBe('')
    expect(wrapper.get('#audit-panel-attempts').text()).toContain('failed-request')
    expect(wrapper.get('#audit-panel-attempts').text()).toContain('HTTP 503')
    expect((wrapper.get('#audit-panel-result').element as HTMLElement).style.display).toBe('none')
    await wrapper.get('[data-testid="audit-tab-candidates"]').trigger('click')
    expect(wrapper.get('#audit-panel-candidates').text()).toContain('Same family text cards')
    await wrapper.get('#audit-panel-candidates input').setValue('pro')
    expect(wrapper.get('#audit-panel-candidates').text()).not.toContain('deepseek-flash')
    await wrapper.get('[data-testid="audit-tab-candidates"]').trigger('keydown', { key: 'ArrowRight' })
    expect((wrapper.get('#audit-panel-raw').element as HTMLElement).style.display).toBe('')
    wrapper.unmount()
  })

  it('refreshes active attempt details while retaining the selected detail tab', async () => {
    const record = audit(); record.status = 'running'; record.phase = 'retry_wait'; record.next_retry_at = new Date(Date.now() + 10000).toISOString()
    const wrapper = mount(PricingSyncMatchDialog, { global: { stubs: { teleport: true } }, props: { audit: record, model: record.requested_model, context: 'Account', runId: 12 } })
    await wrapper.get('[data-testid="audit-tab-attempts"]').trigger('click')
    expect(wrapper.get('#audit-panel-attempts').text()).toContain('admin.pricingSync.evidence.retryWait')
    await wrapper.setProps({ audit: { ...record, checked_at: '2026-12-01T10:01:00Z', next_retry_at: undefined, phase: 'completed', status: 'matched' } })
    expect((wrapper.get('#audit-panel-attempts').element as HTMLElement).style.display).toBe('')
    expect(wrapper.get('#audit-panel-attempts').text()).not.toContain('admin.pricingSync.evidence.retryWait')
    wrapper.unmount()
  })

  it('resets detail scroll on category changes without losing the model context', async () => {
    const record = audit()
    const wrapper = mount(PricingSyncMatchDialog, { global: { stubs: { teleport: true } }, props: { audit: record, model: record.requested_model, context: 'Account', runId: 12 } })
    const body = wrapper.get('[data-testid="audit-detail-body"]').element as HTMLElement
    body.scrollTop = 320
    await wrapper.get('[data-testid="audit-tab-result"]').trigger('keydown', { key: 'ArrowDown' })
    expect(wrapper.get('[data-testid="audit-tab-calculation"]').attributes('aria-selected')).toBe('true')
    expect(body.scrollTop).toBe(0)
    expect(wrapper.text()).toContain(record.requested_model)
    wrapper.unmount()
  })
})

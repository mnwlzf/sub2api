import { mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import PricingSyncMatchWorkspace from '../PricingSyncMatchWorkspace.vue'
import type { PricingSyncRun } from '@/api/admin/pricingSync'
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string, values?: Record<string, unknown>) => values ? `${key} ${JSON.stringify(values)}` : key }) }))

function run(status = 'matched'): PricingSyncRun {
  const audit = { method: 'ai' as const, status, requested_model: 'deepseek-v4.1-flash-1017', reference_model: 'deepseek-flash', checked_at: '2026-12-01T10:00:00Z', catalog_hash: 'catalog-hash', reason: 'AI 认为这是日期版本变种', candidates: ['deepseek-flash', 'deepseek-v4-pro'], candidate_rule: '同厂商 Flash 型号候选', ai_model: 'judge-model', api_key_name: 'pricing-key', api_key_id: 8, retry_count: 3, retry_interval_seconds: 10, attempts: [{ number: 1, status: 'failed', started_at: '2026-12-01T10:00:00Z', duration_ms: 400, http_status: 503, request_id: 'request-1', reason: '服务暂不可用', retryable: true }], decision: { relationship: '可能是日期变种', evidence: ['名称层级一致'], uncertainties: ['尚未人工验证'] }, price: { input_price: 0.000001 } }
  return { id: 9, trigger: 'manual', preview: true, status: 'completed', started_at: audit.checked_at, heartbeat_at: audit.checked_at, current: '', groups_total: 1, groups_done: 1, accounts_total: 1, accounts_done: 1, created: 0, added: 0, updated: 0, skipped: 0, warnings: 0, steps: [], details: [{ kind: 'account', status: 'success', group_id: 3, group_name: '测试分组', account_id: 41, name: '测试账号', platform: 'deepseek', connection_type: 'relay_api', message: '获取到模型', models: [{ model: audit.requested_model, origin: 'upstream', status: status === 'pending_review' ? status : 'no_price', reason: audit.reason, match: audit }] }] }
}

describe('PricingSyncMatchWorkspace', () => {
  it('shows match and application as separate facts, with focused trace sections', async () => {
    const wrapper = mount(PricingSyncMatchWorkspace, { props: { run: run() } })
    expect(wrapper.text()).toContain('deepseek-v4.1-flash-1017')
    expect(wrapper.text()).toContain('AI 认为这是日期版本变种')
    await wrapper.get('[data-testid="evidence-select"]').trigger('click')
    expect(wrapper.get('[data-testid="evidence-detail"]').text()).toContain('尚未人工验证')
    await wrapper.get('[data-testid="trace-tab-calls"]').trigger('click')
    expect(wrapper.get('#trace-panel-calls').text()).toContain('request-1')
    expect(wrapper.get('#trace-panel-calls').text()).toContain('pricing-key #8')
    await wrapper.get('[data-testid="trace-tab-contexts"]').trigger('click')
    expect(wrapper.get('#trace-panel-contexts').text()).toContain('测试分组')
    expect(wrapper.get('#trace-panel-contexts').text()).toContain('no_price')
    wrapper.unmount()
  })

  it('routes pending AI guesses to manual review without implying a price was written', async () => {
    const wrapper = mount(PricingSyncMatchWorkspace, { props: { run: run('pending_review') } })
    await wrapper.get('[data-testid="evidence-select"]').trigger('click')
    expect(wrapper.get('[data-testid="evidence-detail"]').text()).toContain('pending_review')
    await wrapper.get('[data-testid="trace-go-review"]').trigger('click')
    expect(wrapper.emitted('review')).toHaveLength(1)
    wrapper.unmount()
  })

  it('excludes suggestions from failed results and preserves the detail tab during a live update', async () => {
    const initial = run('running')
    const wrapper = mount(PricingSyncMatchWorkspace, { props: { run: initial } })
    await wrapper.get('[data-testid="evidence-select"]').trigger('click')
    await wrapper.get('[data-testid="trace-tab-calls"]').trigger('click')
    const refreshed = run('pending_review')
    refreshed.details![0]!.models![0]!.match!.checked_at = '2026-12-01T10:00:10Z'
    await wrapper.setProps({ run: refreshed })
    expect(wrapper.get('[data-testid="trace-tab-calls"]').attributes('aria-selected')).toBe('true')
    await wrapper.get('[data-testid="evidence-status"]').setValue('failed')
    expect(wrapper.findAll('[data-testid="evidence-select"]')).toHaveLength(0)
    await wrapper.get('[data-testid="evidence-status"]').setValue('pending_review')
    expect(wrapper.findAll('[data-testid="evidence-select"]')).toHaveLength(1)
    wrapper.unmount()
  })
})

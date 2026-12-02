import { mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import PricingSyncAccountInspector from '../PricingSyncAccountInspector.vue'
import type { PricingSyncDetail } from '@/api/admin/pricingSync'
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))

const account = (): PricingSyncDetail => ({ kind: 'account', name: 'Relay A', account_id: 11, group_name: 'Group A', status: 'success', source: 'upstream', platform: 'deepseek', message: 'Upstream list fetched', models: Array.from({ length: 12 }, (_, index) => ({ model: `variant-${index + 1}`, origin: 'upstream', status: index === 0 ? 'ready' : 'no_price', reason: `Reason for model ${index + 1}` })) })
describe('PricingSyncAccountInspector', () => {
  it('paginates models separately from accounts and shows the selected model reason', async () => {
    const value = account()
    const wrapper = mount(PricingSyncAccountInspector, { props: { rows: [{ key: '1:11', account: value, models: value.models! }], runId: 7 } })
    expect(wrapper.findAll('[data-testid="diagnostic-model"]')).toHaveLength(5)
    await wrapper.findAll('[data-testid="diagnostic-model"]')[2]!.trigger('click')
    expect(wrapper.get('[data-testid="diagnostic-model-detail"]').text()).toContain('Reason for model 3')
    await wrapper.findAll('button').find(b => b.text() === 'pagination.next')!.trigger('click')
    expect(wrapper.get('[data-testid="diagnostic-model-detail"]').text()).toContain('Reason for model 6')
    expect(wrapper.get('[data-testid="diagnostic-model-detail"]').text()).toContain('noProbeRecord')
    await wrapper.setProps({ rows: [{ key: '1:11', account: { ...value, message: 'Latest result' }, models: value.models! }] })
    expect(wrapper.get('[data-testid="diagnostic-model-detail"]').text()).toContain('Reason for model 6')
    wrapper.unmount()
  })

  it('preserves skipped and missing-flow accounts without inventing per-model diagnostics', async () => {
    const value = { ...account(), status: 'skipped', message: '账号不可调度，跳过获取', models: [] }
    const wrapper = mount(PricingSyncAccountInspector, { props: { rows: [{ key: '1:11', account: value, models: [] }], runId: 7 } })
    expect(wrapper.text()).toContain('账号不可调度，跳过获取')
    expect(wrapper.find('[data-testid="diagnostic-model-detail"]').exists()).toBe(false)
    expect(wrapper.text()).toContain('skippedNoModels')
    wrapper.unmount()
  })

  it('shows unchanged prices as successful outcomes with the concrete cleanup reason', () => {
    const reason = '已匹配参考价，且与现有渠道价一致，无需重新写入；下架模型清理暂缓：账号“Disabled relay”已关闭调度。'
    const value = { ...account(), models: [{ model: 'deepseek-flash', origin: 'upstream', status: 'unchanged', reason }] }
    const wrapper = mount(PricingSyncAccountInspector, { props: { rows: [{ key: '1:11', account: value, models: value.models }] } })
    const row = wrapper.get('[data-testid="diagnostic-model"]')
    expect(row.get('.ps-pill').classes()).toContain('ps-good')
    expect(wrapper.get('[data-testid="diagnostic-model-detail"]').text()).toContain(reason)
    expect(wrapper.text()).toContain('admin.pricingSync.status.unchanged')
    wrapper.unmount()
  })
})

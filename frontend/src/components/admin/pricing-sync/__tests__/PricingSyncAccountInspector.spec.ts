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
})

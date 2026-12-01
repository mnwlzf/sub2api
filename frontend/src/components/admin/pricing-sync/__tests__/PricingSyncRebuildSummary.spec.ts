import { mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import PricingSyncRebuildSummary from '../PricingSyncRebuildSummary.vue'
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))

describe('PricingSyncRebuildSummary', () => {
  it('shows incomplete coverage, blocking accounts and planned versus saved results', async () => {
    const item = { channel_id: 10, name: 'Shared channel', complete: false, status: 'preview', checked: 2, message: 'Skipped accounts prevent cleanup', removed: 0, protected: 1, undetermined: 3, blocked: [{ group_id: 1, account_id: 9, name: 'Account B', reason: '调度已关闭，本轮未请求上游' }] }
    const wrapper = mount(PricingSyncRebuildSummary, { props: { items: [item] } })
    expect(wrapper.text()).toContain('rebuild.partial')
    expect(wrapper.text()).toContain('rebuild.states.preview')
    expect(wrapper.get('details').text()).toContain('Account B · #9')
    expect(wrapper.get('details').text()).toContain('调度已关闭，本轮未请求上游')
    await wrapper.setProps({ items: [{ ...item, complete: true, status: 'saved', blocked: [], message: 'All linked accounts checked' }] })
    expect(wrapper.text()).toContain('rebuild.complete')
    expect(wrapper.text()).toContain('rebuild.states.saved')
    expect(wrapper.find('details').exists()).toBe(false)
  })
})

import { defineComponent, ref } from 'vue'
import { mount, flushPromises } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import PricingSyncAISettings from '../PricingSyncAISettings.vue'
import type { PricingSyncConfig } from '@/api/admin/pricingSync'

const mocks = vi.hoisted(() => ({ aiKeys: vi.fn(), aiModels: vi.fn(), aiTest: vi.fn() }))
vi.mock('@/api/admin/pricingSync', () => ({ pricingSyncAPI: mocks }))
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))
const config = (): PricingSyncConfig => ({ enabled: false, interval_minutes: 360, group_ids: [], platforms: [], auto_create: true, update_existing: true, adopt_existing: false, locked_models: [], revision: 0, next_run_at: null, ai_enabled: false, ai_api_key_id: 0, ai_model: '' })
function mountSettings(value = config()) {
  return mount(defineComponent({ components: { PricingSyncAISettings }, setup: () => ({ form: ref(value) }), template: '<PricingSyncAISettings v-model="form" />' }))
}
describe('PricingSyncAISettings', () => {
  beforeEach(() => { vi.clearAllMocks(); mocks.aiKeys.mockResolvedValue({ items: [{ id: 7, name: 'My key', group_name: 'Judge group', available: true }, { id: 8, name: 'Expired key', available: false, reason: 'expired' }], page: 1, total: 2 }); mocks.aiModels.mockResolvedValue(['judge-model']); mocks.aiTest.mockResolvedValue({ success: true }) })
  it('defaults off and never starts an AI call just by opening settings', async () => {
    const wrapper = mountSettings(); await flushPromises()
    expect(wrapper.get('[data-testid="ai-enabled"]').element).toHaveProperty('checked', false)
    expect(mocks.aiKeys).not.toHaveBeenCalled(); expect(mocks.aiTest).not.toHaveBeenCalled()
    wrapper.unmount()
  })
  it('loads only own-key options and retains the key when clearing the old model', async () => {
    const wrapper = mountSettings({ ...config(), ai_enabled: true, ai_model: 'old-model' }); await flushPromises()
    expect(mocks.aiKeys).toHaveBeenCalledWith(1, '')
    expect(wrapper.get('option[value="8"]').attributes('disabled')).toBeDefined()
    await wrapper.get('[data-testid="ai-key"]').setValue('7'); await flushPromises()
    expect(wrapper.get('[data-testid="ai-key"]').element).toHaveProperty('value', '7')
    expect(wrapper.get('[data-testid="ai-model"]').element).toHaveProperty('value', '')
    expect(wrapper.get('[data-testid="ai-test"]').attributes('disabled')).toBeDefined()
    await wrapper.get('[data-testid="ai-model"]').setValue('judge-model')
    await wrapper.get('[data-testid="ai-test"]').trigger('click'); await flushPromises()
    expect(mocks.aiTest).toHaveBeenCalledWith(7, 'judge-model'); expect(wrapper.text()).toContain('admin.pricingSync.ai.testPassed')
    await wrapper.get('[data-testid="ai-model"]').setValue('another-model'); expect(wrapper.text()).not.toContain('admin.pricingSync.ai.testPassed')
    wrapper.unmount()
  })
  it('ignores a connection result after the selected model changes', async () => {
    let finish!: () => void; mocks.aiTest.mockImplementation(() => new Promise<void>(resolve => { finish = resolve }))
    const wrapper = mountSettings({ ...config(), ai_enabled: true, ai_api_key_id: 7, ai_model: 'first' }); await flushPromises()
    await wrapper.get('[data-testid="ai-test"]').trigger('click')
    await wrapper.get('[data-testid="ai-model"]').setValue('second'); finish(); await flushPromises()
    expect(wrapper.text()).not.toContain('admin.pricingSync.ai.testPassed'); wrapper.unmount()
  })
  it('shows actionable failure feedback without losing the configuration', async () => {
    mocks.aiTest.mockRejectedValue({ response: { data: { message: 'Quota exhausted' } } })
    const wrapper = mountSettings({ ...config(), ai_enabled: true, ai_api_key_id: 7, ai_model: 'judge-model' }); await flushPromises()
    await wrapper.get('[data-testid="ai-test"]').trigger('click'); await flushPromises()
    expect(wrapper.get('[role="alert"]').text()).toBe('Quota exhausted')
    expect(wrapper.get('[data-testid="ai-model"]').element).toHaveProperty('value', 'judge-model'); wrapper.unmount()
  })
  it('exposes retry defaults and allows disabling automatic retries', async () => {
    const wrapper = mountSettings({ ...config(), ai_enabled: true }); await flushPromises()
    expect(wrapper.get('[data-testid="ai-retry-count"]').element).toHaveProperty('value', '3')
    expect(wrapper.get('[data-testid="ai-retry-interval"]').element).toHaveProperty('value', '10')
    await wrapper.get('[data-testid="ai-retry-count"]').setValue('0')
    await wrapper.get('[data-testid="ai-retry-interval"]').setValue('30')
    expect(wrapper.getComponent(PricingSyncAISettings).props('modelValue')).toEqual(expect.objectContaining({ ai_retry_count: 0, ai_retry_interval_seconds: 30 }))
    expect(mocks.aiTest).not.toHaveBeenCalled()
    wrapper.unmount()
  })

})

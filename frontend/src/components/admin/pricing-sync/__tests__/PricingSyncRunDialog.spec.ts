import { mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import PricingSyncRunDialog from '../PricingSyncRunDialog.vue'
import type { PricingSyncConfig, PricingSyncScope } from '@/api/admin/pricingSync'

vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))
const config: PricingSyncConfig = { enabled: true, interval_minutes: 360, group_ids: [1], platforms: ['openai'], auto_create: true, update_existing: true, adopt_existing: false, locked_models: [], revision: 1, next_run_at: null }
const groups = [{ id: 1, name: 'OAuth group', platform: 'openai' }, { id: 2, name: 'Relay group', platform: 'anthropic' }]
async function open(initialScope?: PricingSyncScope) {
  const wrapper = mount(PricingSyncRunDialog, { props: { show: false, preview: true, busy: false, config, groups, initialScope }, global: { stubs: { teleport: true } } })
  await wrapper.setProps({ show: true })
  return wrapper
}

describe('PricingSyncRunDialog', () => {
  it('uses the latest saved scope by default without a temporary override', async () => {
    const wrapper = await open()
    expect(wrapper.text()).toContain('OAuth group #1')
    await wrapper.get('[data-testid="confirm-run"]').trigger('click')
    expect(wrapper.emitted('submit')).toEqual([[undefined]])
    wrapper.unmount()
  })

  it('combines multiple groups, authentication types and connections for a single run', async () => {
    const wrapper = await open()
    await wrapper.get('[data-testid="run-scope-custom"]').setValue()
    await wrapper.get('[data-testid="run-all-groups"]').setValue(false)
    await wrapper.get('[data-testid="run-group-1"]').setValue(true)
    await wrapper.get('[data-testid="run-group-2"]').setValue(true)
    await wrapper.get('[data-testid="run-account_types-oauth"]').trigger('click')
    await wrapper.get('[data-testid="run-account_types-apikey"]').trigger('click')
    await wrapper.get('[data-testid="run-connection_types-relay_api"]').trigger('click')
    await wrapper.get('[data-testid="confirm-run"]').trigger('click')
    expect(wrapper.emitted('submit')).toEqual([[{ group_ids: [1, 2], platforms: [], account_types: ['oauth', 'apikey'], connection_types: ['relay_api'] }]])
    expect(config.group_ids).toEqual([1])
    expect(config.platforms).toEqual(['openai'])
    wrapper.unmount()
  })

  it('starts custom scope independently of saved filters and submits only explicit selections', async () => {
    const wrapper = await open()
    await wrapper.get('[data-testid="run-scope-custom"]').setValue()
    expect(wrapper.get('[data-testid="run-all-groups"]').element).toHaveProperty('checked', true)
    expect(wrapper.get('[data-testid="run-platforms-openai"]').attributes('aria-pressed')).toBe('false')
    expect(wrapper.get('[data-testid="run-scope-summary"]').text()).not.toContain('OAuth group #1')
    await wrapper.get('[data-testid="run-all-groups"]').setValue(false)
    expect(wrapper.get('[data-testid="run-group-1"]').element).toHaveProperty('checked', false)
    await wrapper.get('[data-testid="run-group-2"]').setValue(true)
    expect(wrapper.get('[data-testid="run-group-2"]').element).toHaveProperty('checked', true)
    await wrapper.get('[data-testid="run-platforms-anthropic"]').trigger('click')
    await wrapper.get('[data-testid="run-scope-saved"]').setValue()
    expect(wrapper.get('[data-testid="run-scope-summary"]').text()).toContain('OAuth group #1')
    await wrapper.get('[data-testid="run-scope-custom"]').setValue()
    expect(wrapper.get('[data-testid="run-group-2"]').element).toHaveProperty('checked', true)
    await wrapper.get('[data-testid="confirm-run"]').trigger('click')
    expect(wrapper.emitted('submit')).toEqual([[{ group_ids: [2], platforms: ['anthropic'], account_types: [], connection_types: [] }]])
    expect(config.group_ids).toEqual([1])
    expect(config.platforms).toEqual(['openai'])
    wrapper.unmount()
  })

  it('submits an unrestricted custom scope without falling back to saved settings', async () => {
    const wrapper = await open()
    await wrapper.get('[data-testid="run-scope-custom"]').setValue()
    await wrapper.get('[data-testid="confirm-run"]').trigger('click')
    expect(wrapper.emitted('submit')).toEqual([[{ group_ids: [], platforms: [], account_types: [], connection_types: [] }]])
    wrapper.unmount()
  })

  it('blocks an empty explicit group selection and preserves selected chips across platform filters', async () => {
    const wrapper = await open()
    await wrapper.get('[data-testid="run-scope-custom"]').setValue()
    await wrapper.get('[data-testid="run-all-groups"]').setValue(false)
    await wrapper.get('[data-testid="run-group-1"]').setValue(true)
    await wrapper.get('[data-testid="run-platforms-anthropic"]').trigger('click')
    expect(wrapper.get('[data-testid="run-scope-summary"]').text()).toContain('OAuth group #1')
    expect(wrapper.find('[data-testid="run-group-1"]').exists()).toBe(false)
    await wrapper.get('[aria-label="admin.pricingSync.runScope.removeGroup"]').trigger('click')
    expect(wrapper.get('[data-testid="confirm-run"]').attributes('disabled')).toBeDefined()
    await wrapper.get('[data-testid="run-all-groups"]').setValue(true)
    expect(wrapper.get('[data-testid="confirm-run"]').attributes('disabled')).toBeUndefined()
    wrapper.unmount()
  })

  it('retains a historical scope for rerun and keeps a failed selection editable', async () => {
    const scope = { group_ids: [2], platforms: [], account_types: ['apikey'], connection_types: ['relay_api'] }
    const wrapper = await open(scope)
    expect(wrapper.get('[data-testid="run-scope-custom"]').element).toHaveProperty('checked', true)
    await wrapper.setProps({ error: 'Request failed', busy: true })
    expect(wrapper.get('[data-testid="confirm-run"]').attributes('disabled')).toBeDefined()
    await wrapper.setProps({ busy: false })
    expect(wrapper.text()).toContain('Request failed')
    await wrapper.get('[data-testid="confirm-run"]').trigger('click')
    expect(wrapper.emitted('submit')).toEqual([[scope]])
    await wrapper.setProps({ show: false, initialScope: undefined })
    await wrapper.setProps({ show: true })
    expect(wrapper.get('[data-testid="run-scope-saved"]').element).toHaveProperty('checked', true)
    await wrapper.get('[data-testid="run-scope-custom"]').setValue()
    expect(wrapper.get('[data-testid="run-all-groups"]').element).toHaveProperty('checked', true)
    expect(wrapper.get('[data-testid="run-account_types-apikey"]').attributes('aria-pressed')).toBe('false')
    wrapper.unmount()
  })

  it('explains incompatible authentication and connection filters before execution', async () => {
    const wrapper = await open({ group_ids: [], platforms: [], account_types: ['oauth'], connection_types: ['relay_api'] })
    expect(wrapper.text()).toContain('admin.pricingSync.runScope.conflictingTypes')
    expect(wrapper.get('[data-testid="confirm-run"]').attributes('disabled')).toBeDefined()
    await wrapper.get('[data-testid="run-account_types-apikey"]').trigger('click')
    expect(wrapper.get('[data-testid="confirm-run"]').attributes('disabled')).toBeUndefined()
    wrapper.unmount()
  })
})

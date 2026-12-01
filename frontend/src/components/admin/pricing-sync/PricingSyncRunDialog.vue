<template>
  <BaseDialog :show="show" :title="t(preview ? 'admin.pricingSync.runScope.previewTitle' : 'admin.pricingSync.runScope.runTitle')" width="wide" @close="!busy && $emit('close')">
    <div class="space-y-5">
      <p class="rounded-xl bg-blue-50 p-3 text-sm leading-6 text-blue-800 dark:bg-blue-950/30 dark:text-blue-200">{{ t('admin.pricingSync.runScope.intro') }}</p>
      <fieldset :disabled="busy" class="space-y-5">
        <legend class="sr-only">{{ t('admin.pricingSync.runScope.title') }}</legend>
        <div class="grid gap-3 sm:grid-cols-2">
          <label v-for="option in ['saved', 'custom'] as const" :key="option" class="flex cursor-pointer items-start gap-3 rounded-xl border p-4" :class="mode === option ? 'border-blue-500 bg-blue-50/50 dark:bg-blue-950/20' : 'border-gray-200 dark:border-gray-700'">
            <input v-model="mode" type="radio" name="execution-scope-mode" :value="option" :data-testid="`run-scope-${option}`" class="mt-1 accent-blue-600" />
            <span><span class="block text-sm font-semibold">{{ t(`admin.pricingSync.runScope.${option}`) }}</span><span class="mt-1 block text-xs leading-5 text-gray-500">{{ t(`admin.pricingSync.runScope.${option}Hint`) }}</span></span>
          </label>
        </div>
        <template v-if="mode === 'custom'">
          <section class="rounded-xl border border-gray-200 p-4 dark:border-gray-700">
            <div class="flex flex-wrap items-center justify-between gap-3"><h4 class="text-sm font-semibold">{{ t('admin.pricingSync.scope') }}</h4><label class="flex items-center gap-2 text-xs"><input v-model="allGroups" type="checkbox" data-testid="run-all-groups" class="accent-blue-600" />{{ t('admin.pricingSync.allGroups') }}</label></div>
            <template v-if="!allGroups">
              <input v-model="groupSearch" class="input mt-3 w-full" :aria-label="t('admin.pricingSync.redesign.groupSearch')" :placeholder="t('admin.pricingSync.redesign.groupSearch')" />
              <div v-if="draft.group_ids.length" class="mt-3 flex flex-wrap gap-2"><button v-for="id in draft.group_ids" :key="id" type="button" class="rounded-lg bg-blue-50 px-2.5 py-1.5 text-xs text-blue-700 dark:bg-blue-950/40 dark:text-blue-200" :aria-label="t('admin.pricingSync.runScope.removeGroup', { name: groupName(id) })" @click="toggleGroup(id)">{{ groupName(id) }} <span aria-hidden="true">×</span></button></div>
              <div class="mt-3 grid max-h-44 gap-2 overflow-y-auto sm:grid-cols-2">
                <label v-for="group in filteredGroups" :key="group.id" class="flex cursor-pointer items-center gap-2 rounded-lg border px-3 py-2 text-xs" :class="draft.group_ids.includes(group.id) ? 'border-blue-300 bg-blue-50/40 dark:bg-blue-950/20' : 'border-gray-100 dark:border-gray-800'"><input v-model="draft.group_ids" type="checkbox" :value="group.id" :data-testid="`run-group-${group.id}`" class="accent-blue-600" /><span class="min-w-0 break-words">{{ group.name }} <span class="text-gray-400">#{{ group.id }}</span></span></label>
                <p v-if="!filteredGroups.length" class="py-3 text-xs text-gray-500">{{ t('admin.pricingSync.noDetails') }}</p>
              </div>
              <p v-if="!draft.group_ids.length" class="mt-2 text-xs text-amber-700 dark:text-amber-300" role="status">{{ t('admin.pricingSync.selectGroup') }}</p>
            </template>
            <p v-if="groupsError" role="alert" class="mt-3 text-xs text-red-600">{{ t('admin.pricingSync.groupDirectoryError') }} <button type="button" class="font-semibold underline" @click="$emit('reload-groups')">{{ t('admin.pricingSync.directoryRetry') }}</button></p>
          </section>
          <section v-for="dimension in dimensions" :key="dimension.key" class="rounded-xl border border-gray-200 p-4 dark:border-gray-700">
            <div class="flex flex-wrap items-center justify-between gap-3"><h4 class="text-sm font-semibold">{{ dimension.label }}</h4><button type="button" class="rounded-lg px-2 py-1 text-xs font-medium" :class="draft[dimension.key].length ? 'text-gray-500 hover:bg-gray-100 dark:hover:bg-gray-800' : 'bg-blue-50 text-blue-700 dark:bg-blue-950/40 dark:text-blue-200'" :aria-pressed="!draft[dimension.key].length" @click="draft[dimension.key] = []">{{ t('admin.pricingSync.runScope.all') }}</button></div>
            <div class="mt-3 flex flex-wrap gap-2"><button v-for="option in dimension.options" :key="option.value" type="button" class="rounded-lg border px-3 py-2 text-xs font-medium" :class="draft[dimension.key].includes(option.value) ? 'border-blue-500 bg-blue-50 text-blue-700 dark:bg-blue-950/40 dark:text-blue-200' : 'border-gray-200 text-gray-600 hover:border-gray-400 dark:border-gray-700 dark:text-gray-300'" :aria-pressed="draft[dimension.key].includes(option.value)" :data-testid="`run-${dimension.key}-${option.value}`" @click="toggle(dimension.key, option.value)">{{ option.label }}</button></div>
          </section>
        </template>
      </fieldset>
      <section class="rounded-xl bg-gray-50 p-4 dark:bg-gray-800/60"><h4 class="mb-3 text-sm font-semibold">{{ t('admin.pricingSync.runScope.effective') }}</h4><PricingSyncScopeSummary :scope="effective" :groups="groups" /><p class="mt-3 border-t border-gray-200 pt-3 text-xs leading-5 text-gray-500 dark:border-gray-700">{{ t('admin.pricingSync.runScope.intersection') }}</p></section>
      <p v-if="conflictingTypes" role="status" class="rounded-xl bg-amber-50 p-3 text-xs leading-6 text-amber-800 dark:bg-amber-950/30 dark:text-amber-200">{{ t('admin.pricingSync.runScope.conflictingTypes') }}</p>
      <p class="text-xs leading-6 text-gray-500">{{ t('admin.pricingSync.runScope.safety') }}</p>
      <p v-if="preview" class="text-xs leading-6 text-blue-700 dark:text-blue-300">{{ t('admin.pricingSync.ai.costHint') }}</p>
      <p v-if="error" role="alert" class="rounded-xl bg-red-50 p-3 text-sm text-red-700 dark:bg-red-950/30 dark:text-red-300">{{ error }}</p>
    </div>
    <template #footer>
      <button type="button" class="btn btn-secondary" :disabled="busy" @click="$emit('close')">{{ t('common.cancel') }}</button>
      <button type="button" class="btn btn-primary" :disabled="busy || invalid" :aria-busy="busy" data-testid="confirm-run" @click="$emit('submit', mode === 'saved' ? undefined : effective)"><Icon :name="busy ? 'refresh' : preview ? 'eye' : 'play'" size="sm" :class="{ 'animate-spin': busy }" aria-hidden="true" />{{ t(`admin.pricingSync.${busy ? preview ? 'previewing' : 'starting' : preview ? 'preview' : 'runNow'}`) }}</button>
    </template>
  </BaseDialog>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import BaseDialog from '@/components/common/BaseDialog.vue'
import Icon from '@/components/icons/Icon.vue'
import { GROUP_PLATFORM_OPTIONS } from '@/constants/platforms'
import type { PricingSyncConfig, PricingSyncScope } from '@/api/admin/pricingSync'
import PricingSyncScopeSummary from './PricingSyncScopeSummary.vue'

const props = defineProps<{ show: boolean; preview: boolean; busy: boolean; config: PricingSyncConfig; groups: { id: number; name: string; platform?: string }[]; groupsError?: boolean; initialScope?: PricingSyncScope; error?: string }>()
defineEmits<{ (e: 'close'): void; (e: 'submit', scope?: PricingSyncScope): void; (e: 'reload-groups'): void }>()
const { t } = useI18n()
const empty = (): PricingSyncScope => ({ group_ids: [], platforms: [], account_types: [], connection_types: [] })
const mode = ref<'saved' | 'custom'>('saved'), draft = ref<PricingSyncScope>(empty()), allGroups = ref(true), groupSearch = ref('')
const saved = computed<PricingSyncScope>(() => ({ ...empty(), group_ids: props.config.group_ids, platforms: props.config.platforms }))
watch(() => props.show, show => {
  if (!show) return
  mode.value = props.initialScope ? 'custom' : 'saved'
  // Only an explicit historical rerun may seed the custom scope.
  draft.value = JSON.parse(JSON.stringify(props.initialScope || empty()))
  allGroups.value = draft.value.group_ids.length === 0
  groupSearch.value = ''
}, { immediate: true })
const effective = computed<PricingSyncScope>(() => mode.value === 'saved' ? saved.value : { ...draft.value, group_ids: allGroups.value ? [] : draft.value.group_ids })
const conflictingTypes = computed(() => {
  const { account_types: types, connection_types: connections } = effective.value
  if (!types.length || !connections.length) return false
  const isOAuth = (type: string) => ['oauth', 'setup-token'].includes(type)
  return !((types.some(isOAuth) && connections.includes('official_oauth')) || (types.some(type => !isOAuth(type)) && connections.some(connection => connection !== 'official_oauth')))
})
const invalid = computed(() => conflictingTypes.value || (mode.value === 'custom' && !allGroups.value && !draft.value.group_ids.length))
const filteredGroups = computed(() => props.groups.filter(g => (!draft.value.platforms.length || draft.value.platforms.includes(g.platform || 'anthropic')) && `${g.name} ${g.id}`.toLowerCase().includes(groupSearch.value.trim().toLowerCase())))
const dimensions = computed(() => [
  { key: 'platforms' as const, label: t('admin.pricingSync.platformScope'), options: GROUP_PLATFORM_OPTIONS.map(p => ({ value: p.value, label: p.label })) },
  { key: 'account_types' as const, label: t('admin.pricingSync.runScope.authentication'), options: ['oauth', 'apikey', 'setup-token', 'upstream', 'bedrock', 'service_account'].map(value => ({ value, label: t(`admin.pricingSync.runScope.types.${value}`) })) },
  { key: 'connection_types' as const, label: t('admin.pricingSync.runScope.connection'), options: ['official_oauth', 'official_api', 'relay_api'].map(value => ({ value, label: t(`admin.pricingSync.connections.${value}`) })) },
])
function toggle(key: 'platforms' | 'account_types' | 'connection_types', value: string) { draft.value[key] = draft.value[key].includes(value) ? draft.value[key].filter(v => v !== value) : [...draft.value[key], value] }
function toggleGroup(id: number) { draft.value.group_ids = draft.value.group_ids.includes(id) ? draft.value.group_ids.filter(v => v !== id) : [...draft.value.group_ids, id] }
function groupName(id: number) { return `${props.groups.find(g => g.id === id)?.name || ''} #${id}`.trim() }
</script>

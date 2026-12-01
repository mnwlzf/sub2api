<template>
  <div class="overflow-hidden rounded-2xl border border-indigo-200 dark:border-indigo-900/70">
    <div class="flex flex-wrap items-start justify-between gap-4 bg-indigo-50/70 p-5 dark:bg-indigo-950/20">
      <div class="max-w-2xl">
        <div class="flex items-center gap-2"><span class="rounded-md bg-indigo-600 px-2 py-1 text-xs font-bold text-white">AI</span><h3 class="font-semibold">{{ t('admin.pricingSync.ai.title') }}</h3></div>
        <p class="mt-2 text-sm leading-6 text-gray-600 dark:text-gray-400">{{ t('admin.pricingSync.ai.hint') }}</p>
      </div>
      <label class="flex shrink-0 cursor-pointer items-center gap-2 rounded-lg bg-white px-3 py-2 text-sm shadow-sm dark:bg-gray-900"><input data-testid="ai-enabled" type="checkbox" :checked="modelValue.ai_enabled" class="h-4 w-4 accent-indigo-600" @change="update('ai_enabled', ($event.target as HTMLInputElement).checked)" />{{ t('admin.pricingSync.ai.enable') }}</label>
    </div>
    <div v-if="modelValue.ai_enabled" class="space-y-4 p-5">
      <div class="grid gap-5 lg:grid-cols-2">
        <div class="space-y-2">
          <label class="block text-sm font-medium" for="pricing-ai-key">{{ t('admin.pricingSync.ai.key') }}</label>
          <input v-model="search" :placeholder="t('admin.pricingSync.ai.keySearch')" :aria-label="t('admin.pricingSync.ai.keySearch')" class="input w-full" />
          <select id="pricing-ai-key" data-testid="ai-key" :value="modelValue.ai_api_key_id || 0" class="input w-full" @change="selectKey($event)">
            <option :value="0">{{ t('admin.pricingSync.ai.chooseKey') }}</option>
            <option v-if="modelValue.ai_api_key_id && !options.some(k => k.id === modelValue.ai_api_key_id)" :value="modelValue.ai_api_key_id">#{{ modelValue.ai_api_key_id }} · {{ t('admin.pricingSync.ai.savedKey') }}</option>
            <option v-for="key in options" :key="key.id" :value="key.id" :disabled="!key.available">{{ key.name }} · {{ key.group_name || '—' }} #{{ key.id }}{{ !key.available ? ` · ${key.reason}` : '' }}</option>
          </select>
          <div class="flex flex-wrap items-center gap-3 text-xs text-gray-500" aria-live="polite"><span>{{ loadingKeys ? t('admin.pricingSync.ai.loadingKeys') : t('admin.pricingSync.ai.keyCount', { loaded: keys.length, total }) }}</span><button v-if="keys.length < total" type="button" class="text-indigo-600 hover:underline dark:text-indigo-300" :disabled="loadingKeys" @click="loadKeys(true)">{{ t('admin.pricingSync.directoryMore') }}</button><button type="button" class="text-indigo-600 hover:underline dark:text-indigo-300" :disabled="loadingKeys" @click="loadKeys()">{{ t('admin.pricingSync.refresh') }}</button></div>
          <p class="text-xs leading-5 text-gray-500">{{ t('admin.pricingSync.ai.keyHint') }}</p>
        </div>
        <div class="space-y-2">
          <label class="block text-sm font-medium" for="pricing-ai-model">{{ t('admin.pricingSync.ai.model') }}</label>
          <div class="flex gap-2"><input id="pricing-ai-model" data-testid="ai-model" :value="modelValue.ai_model || ''" list="pricing-ai-models" autocomplete="off" class="input min-w-0 flex-1" :placeholder="t('admin.pricingSync.ai.modelPlaceholder')" @input="update('ai_model', ($event.target as HTMLInputElement).value)" /><button type="button" class="inline-flex min-h-10 shrink-0 items-center justify-center rounded-xl border border-gray-200 bg-white px-3 py-2 text-sm font-medium text-gray-700 transition-colors hover:bg-gray-50 disabled:cursor-not-allowed disabled:opacity-50 dark:border-gray-700 dark:bg-gray-900 dark:text-gray-200 dark:hover:bg-gray-800" :disabled="!modelValue.ai_api_key_id || loadingModels" @click="loadModels">{{ t(`admin.pricingSync.ai.${loadingModels ? 'loadingModels' : 'loadModels'}`) }}</button></div>
          <datalist id="pricing-ai-models"><option v-for="model in models" :key="model" :value="model" /></datalist>
          <p class="text-xs leading-5 text-gray-500">{{ t('admin.pricingSync.ai.modelHint') }}</p>
          <button data-testid="ai-test" type="button" class="inline-flex min-h-10 items-center justify-center gap-2 rounded-xl border border-indigo-200 px-4 py-2 text-sm font-semibold text-indigo-700 hover:bg-indigo-50 disabled:opacity-50 dark:border-indigo-800 dark:text-indigo-300 dark:hover:bg-indigo-950/30" :disabled="!modelValue.ai_api_key_id || !modelValue.ai_model?.trim() || testing" :aria-busy="testing" @click="testConnection"><Icon :name="testing ? 'refresh' : 'play'" size="sm" :class="{ 'animate-spin': testing }" />{{ t(`admin.pricingSync.ai.${testing ? 'testing' : 'test'}`) }}</button>
          <p v-if="tested" class="text-xs text-emerald-700 dark:text-emerald-300" role="status">{{ t('admin.pricingSync.ai.testPassed') }}</p>
        </div>
      </div>
      <section class="rounded-xl border border-gray-200 p-4 dark:border-gray-700" aria-labelledby="ai-retry-title">
        <h4 id="ai-retry-title" class="text-sm font-semibold">{{ t('admin.pricingSync.retry.title') }}</h4>
        <div class="mt-3 grid gap-4 sm:grid-cols-2"><label class="space-y-2 text-sm"><span class="block">{{ t('admin.pricingSync.retry.count') }}</span><input data-testid="ai-retry-count" type="number" min="0" max="10" step="1" class="input w-full" :value="modelValue.ai_retry_count ?? 3" @input="update('ai_retry_count', Number(($event.target as HTMLInputElement).value))" /></label><label class="space-y-2 text-sm"><span class="block">{{ t('admin.pricingSync.retry.interval') }}</span><input data-testid="ai-retry-interval" type="number" min="1" max="300" step="1" class="input w-full" :value="modelValue.ai_retry_interval_seconds ?? 10" @input="update('ai_retry_interval_seconds', Number(($event.target as HTMLInputElement).value))" /></label></div>
        <p class="mt-3 text-xs leading-6 text-gray-500">{{ t('admin.pricingSync.retry.summary', { retries: modelValue.ai_retry_count ?? 3, attempts: (modelValue.ai_retry_count ?? 3) + 1, seconds: modelValue.ai_retry_interval_seconds ?? 10 }) }}</p>
        <p class="mt-1 text-xs leading-6 text-gray-500">{{ t('admin.pricingSync.retry.hint') }}</p>
      </section>
      <p v-if="error" role="alert" class="rounded-xl bg-amber-50 p-3 text-sm text-amber-800 dark:bg-amber-950/30 dark:text-amber-200">{{ error }}</p>
      <div class="rounded-xl bg-gray-50 p-3 text-xs leading-6 text-gray-500 dark:bg-gray-800/70">{{ t('admin.pricingSync.ai.costHint') }}</div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onUnmounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import { pricingSyncAPI, type PricingSyncConfig, type PricingSyncKeyOption } from '@/api/admin/pricingSync'
const props = defineProps<{ modelValue: PricingSyncConfig }>()
const emit = defineEmits<{ (e: 'update:modelValue', value: PricingSyncConfig): void }>()
const { t } = useI18n()
const keys = ref<PricingSyncKeyOption[]>([]), cache = ref(new Map<number, PricingSyncKeyOption>())
const models = ref<string[]>([]), search = ref(''), error = ref('')
const loadingKeys = ref(false), loadingModels = ref(false), testing = ref(false), tested = ref(false)
const page = ref(0), total = ref(0)
let keyRequest = 0, modelRequest = 0, testRequest = 0, disposed = false
let timer: ReturnType<typeof setTimeout> | undefined
const options = computed(() => { const values = new Map(keys.value.map(k => [k.id, k])); const selected = cache.value.get(props.modelValue.ai_api_key_id || 0); if (selected) values.set(selected.id, selected); return [...values.values()] })
function update<K extends keyof PricingSyncConfig>(key: K, value: PricingSyncConfig[K]) { emit('update:modelValue', { ...props.modelValue, [key]: value }) }
function selectKey(event: Event) { emit('update:modelValue', { ...props.modelValue, ai_api_key_id: Number((event.target as HTMLSelectElement).value), ai_model: '' }) }
function message(e: unknown) { const v = e as { response?: { data?: { message?: string } }; message?: string }; return v.response?.data?.message || v.message || t('admin.pricingSync.ai.loadFailed') }
async function loadKeys(append = false) {
  const request = ++keyRequest; loadingKeys.value = true; error.value = ''
  try { const data = await pricingSyncAPI.aiKeys(append ? page.value + 1 : 1, search.value.trim()); if (disposed || request !== keyRequest) return; keys.value = append ? [...keys.value, ...data.items] : data.items; for (const key of data.items) cache.value.set(key.id, key); total.value = data.total; page.value = data.page } catch (e) { if (!disposed && request === keyRequest) error.value = message(e) } finally { if (request === keyRequest) loadingKeys.value = false }
}
async function loadModels() {
  const request = ++modelRequest; loadingModels.value = true; error.value = ''
  try { const data = await pricingSyncAPI.aiModels(props.modelValue.ai_api_key_id!); if (!disposed && request === modelRequest) { models.value = data; if (!data.length) error.value = t('admin.pricingSync.ai.noModels') } } catch (e) { if (!disposed && request === modelRequest) error.value = message(e) } finally { if (request === modelRequest) loadingModels.value = false }
}
async function testConnection() {
  const request = ++testRequest; testing.value = true; tested.value = false; error.value = ''
  try { await pricingSyncAPI.aiTest(props.modelValue.ai_api_key_id!, props.modelValue.ai_model!.trim()); if (!disposed && request === testRequest) tested.value = true } catch (e) { if (!disposed && request === testRequest) error.value = message(e) } finally { if (request === testRequest) testing.value = false }
}
watch(() => props.modelValue.ai_enabled, enabled => { if (enabled) void loadKeys() }, { immediate: true })
watch(() => props.modelValue.ai_api_key_id, () => { modelRequest++; loadingModels.value = false; models.value = [] })
watch(() => `${props.modelValue.ai_api_key_id}:${props.modelValue.ai_model}:${props.modelValue.ai_enabled}`, () => { testRequest++; testing.value = false; tested.value = false; error.value = '' })
watch(search, () => { keyRequest++; if (timer) clearTimeout(timer); timer = setTimeout(() => { void loadKeys() }, 300) })
onUnmounted(() => { disposed = true; if (timer) clearTimeout(timer) })
</script>

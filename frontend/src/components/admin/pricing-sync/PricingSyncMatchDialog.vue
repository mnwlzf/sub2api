<template>
  <BaseDialog :show="!!audit" :title="t('admin.pricingSync.audit.title')" width="extra-wide" @close="$emit('close')">
    <div v-if="audit" class="space-y-5 text-sm" aria-live="polite">
      <div class="flex flex-wrap items-start justify-between gap-3 rounded-xl bg-gray-50 p-4 dark:bg-gray-800">
        <div><p class="text-xs text-gray-500">{{ t('admin.pricingSync.audit.context') }} #{{ runId }}</p><p class="mt-2 break-all font-mono font-semibold">{{ model }} <span class="text-gray-400">→</span> {{ audit.reference_model || '—' }}</p><p class="mt-2 text-xs text-gray-500">{{ context }}</p></div>
        <span class="rounded-full px-3 py-1 text-xs font-semibold" :class="audit.status === 'matched' ? 'bg-emerald-100 text-emerald-800 dark:bg-emerald-950 dark:text-emerald-200' : 'bg-amber-100 text-amber-800 dark:bg-amber-950 dark:text-amber-200'">{{ t(`admin.pricingSync.audit.${audit.method}`) }} · {{ t(audit.status === 'matched' || audit.status === 'unmatched' ? `admin.pricingSync.audit.${audit.status}` : `admin.pricingSync.status.${audit.status}`) }}</span>
      </div>
      <p class="rounded-xl border border-gray-200 p-4 leading-6 dark:border-gray-700">{{ audit.reason }}</p><p v-if="outcome" class="text-sm leading-6 text-gray-600 dark:text-gray-400">{{ outcome }}</p>
      <div class="grid gap-4 sm:grid-cols-2">
        <div v-for="field in metadata" :key="field.label" class="min-w-0"><p class="text-xs text-gray-500">{{ field.label }}</p><p class="mt-1 break-all font-medium">{{ field.value || '—' }}</p></div>
      </div>
      <section v-if="audit.price" class="rounded-xl border border-emerald-200 p-4 dark:border-emerald-900"><h4 class="font-semibold">{{ t('admin.pricingSync.audit.price') }}</h4><p class="mt-1 text-xs text-gray-500">{{ t('admin.pricingSync.audit.priceHint') }}</p><div class="mt-3 grid gap-3 sm:grid-cols-3"><div v-for="field in priceFields" :key="field"><p class="text-xs text-gray-500">{{ t(`admin.pricingSync.priceFields.${field}`) }}</p><p class="mt-1 font-mono">{{ price(audit.price[field], field) }}</p></div></div><details v-if="audit.price.intervals" class="mt-3"><summary class="cursor-pointer text-xs text-blue-600">{{ t('admin.pricingSync.audit.tiers') }}</summary><pre class="mt-2 max-h-52 overflow-auto whitespace-pre-wrap break-all rounded-lg bg-gray-50 p-3 text-xs dark:bg-gray-800">{{ JSON.stringify(audit.price.intervals, null, 2) }}</pre></details></section>
      <template v-if="audit.method === 'ai'">
        <p class="rounded-xl bg-indigo-50 p-3 text-xs leading-6 text-indigo-800 dark:bg-indigo-950/30 dark:text-indigo-200">{{ t('admin.pricingSync.audit.aiHint') }}</p>
        <details class="rounded-xl border border-gray-200 p-4 dark:border-gray-700"><summary class="cursor-pointer font-medium">{{ t('admin.pricingSync.audit.candidates') }} · {{ audit.candidates?.length || 0 }}</summary><div class="mt-3 flex max-h-44 flex-wrap gap-2 overflow-auto"><code v-for="candidate in audit.candidates" :key="candidate" class="rounded-md bg-gray-100 px-2 py-1 text-xs dark:bg-gray-800">{{ candidate }}</code></div></details>
        <details v-for="field in ['request', 'response', 'usage'] as const" :key="field" class="rounded-xl border border-gray-200 p-4 dark:border-gray-700"><summary class="cursor-pointer font-medium">{{ t(`admin.pricingSync.audit.${field}`) }}</summary><pre class="mt-3 max-h-72 overflow-auto whitespace-pre-wrap break-all rounded-lg bg-gray-50 p-3 text-xs leading-6 dark:bg-gray-800">{{ typeof audit[field] === 'object' ? JSON.stringify(audit[field], null, 2) : audit[field] || '—' }}</pre></details>
      </template>
    </div>
    <template #footer><button class="inline-flex min-h-10 items-center justify-center rounded-xl border border-gray-200 bg-white px-4 py-2 text-sm font-medium hover:bg-gray-50 dark:border-gray-700 dark:bg-gray-900 dark:text-gray-200 dark:hover:bg-gray-800" @click="$emit('close')">{{ t('admin.pricingSync.audit.close') }}</button></template>
  </BaseDialog>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import BaseDialog from '@/components/common/BaseDialog.vue'
import type { PricingSyncMatchAudit } from '@/api/admin/pricingSync'
const props = defineProps<{ audit: PricingSyncMatchAudit | null; model: string; context: string; runId?: number; outcome?: string }>()
defineEmits<{ (e: 'close'): void }>()
const { t } = useI18n()
const metadata = computed(() => {
  const a = props.audit; if (!a) return []
  const fields = [{ label: t('admin.pricingSync.audit.time'), value: new Date(a.checked_at).toLocaleString() }, { label: t('admin.pricingSync.audit.catalogHash'), value: a.catalog_hash }, { label: t('admin.pricingSync.audit.requested'), value: a.requested_model }, { label: t('admin.pricingSync.audit.source'), value: a.source ? t(`admin.pricingSync.sources.${a.source}`) : '—' }]
  if (a.method === 'ai') fields.push({ label: t('admin.pricingSync.ai.model'), value: a.ai_model || '—' }, { label: t('admin.pricingSync.ai.key'), value: `${a.api_key_name || '—'} #${a.api_key_id || '—'}` }, { label: t('admin.pricingSync.audit.requestID'), value: a.request_id || '—' }, { label: t('admin.pricingSync.audit.promptVersion'), value: a.prompt_version || '—' }, { label: t('admin.pricingSync.audit.reused'), value: t(`admin.pricingSync.audit.${a.reused ? 'reusedYes' : 'reusedNo'}`) })
  return fields
})
const priceFields = computed(() => ['input_price', 'output_price', 'cache_read_price', 'cache_write_price', 'image_input_price', 'image_output_price', 'per_request_price'].filter(f => typeof props.audit?.price?.[f] === 'number'))
function price(value: unknown, field: string) { if (typeof value !== 'number') return '—'; return field === 'per_request_price' ? `$${value}/${t(`admin.pricingSync.${props.audit?.price?.billing_mode === 'video' ? 'perSecond' : 'perImage'}`)}` : `$${Number((value * 1e6).toPrecision(8))}/1M tokens` }
</script>

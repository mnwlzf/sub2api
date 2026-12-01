<template>
  <BaseDialog :show="!!audit" :title="t('admin.pricingSync.audit.title')" width="extra-wide" @close="$emit('close')">
    <div v-if="audit" class="space-y-4 text-sm">
      <div class="flex flex-wrap items-start justify-between gap-3 rounded-xl bg-gray-50 p-4 dark:bg-gray-800">
        <div><p class="text-xs text-gray-500">{{ t('admin.pricingSync.audit.context') }} #{{ runId }}</p><p class="mt-2 break-all font-mono font-semibold">{{ model }} <span class="text-gray-400">→</span> {{ audit.reference_model || '—' }}</p><p class="mt-2 text-xs text-gray-500">{{ context }}</p></div>
        <span class="rounded-full px-3 py-1 text-xs font-semibold" :class="audit.status === 'matched' ? 'bg-emerald-100 text-emerald-800 dark:bg-emerald-950 dark:text-emerald-200' : 'bg-amber-100 text-amber-800 dark:bg-amber-950 dark:text-amber-200'">{{ t(`admin.pricingSync.audit.${audit.method}`) }} · {{ t(audit.status === 'matched' || audit.status === 'unmatched' ? `admin.pricingSync.audit.${audit.status}` : `admin.pricingSync.status.${audit.status}`) }}</span>
      </div>
      <div class="grid gap-4 md:grid-cols-[156px_minmax(0,1fr)]">
      <div class="flex flex-wrap content-start gap-1 rounded-xl bg-gray-50 p-2 dark:bg-gray-800/60 md:flex-col" role="tablist" :aria-label="t('admin.pricingSync.evidence.detailTabs')"><button v-for="tab in tabs" :id="`audit-tab-${tab}`" :key="tab" role="tab" :aria-selected="activeTab === tab" :aria-controls="`audit-panel-${tab}`" :tabindex="activeTab === tab ? 0 : -1" :data-testid="`audit-tab-${tab}`" class="flex items-center justify-between gap-2 rounded-lg px-3 py-3 text-left text-xs font-semibold" :class="activeTab === tab ? 'bg-white text-indigo-700 shadow-sm dark:bg-gray-900 dark:text-indigo-300' : 'text-gray-500 hover:bg-white/60 hover:text-gray-800 dark:hover:bg-gray-900/60 dark:hover:text-gray-200'" @click="activeTab = tab" @keydown="navigate($event, tab)"><span>{{ t(`admin.pricingSync.evidence.${tab}`) }}</span><span v-if="tab === 'attempts'" class="rounded bg-gray-100 px-1.5 py-0.5 text-[10px] tabular-nums text-gray-500 dark:bg-gray-700">{{ audit.attempts?.length ?? 0 }}</span><span v-if="tab === 'candidates'" class="rounded bg-gray-100 px-1.5 py-0.5 text-[10px] tabular-nums text-gray-500 dark:bg-gray-700">{{ audit.candidates?.length ?? 0 }}</span></button><p class="mt-3 hidden px-2 text-[11px] leading-5 text-gray-400 md:block">{{ t('admin.pricingSync.redesign.detailHint') }}</p></div>
      <div ref="detailBody" class="min-w-0 max-h-[58vh] overflow-y-auto overscroll-contain pr-2" data-testid="audit-detail-body">
      <section id="audit-panel-result" v-show="activeTab === 'result'" role="tabpanel" aria-labelledby="audit-tab-result" class="space-y-4">
      <p class="rounded-xl border border-gray-200 p-4 leading-6 dark:border-gray-700">{{ audit.reason }}</p><p v-if="outcome" class="text-sm leading-6 text-gray-600 dark:text-gray-400">{{ outcome }}</p>
      <div v-if="audit.alias" class="rounded-xl bg-indigo-50 p-4 text-xs leading-6 dark:bg-indigo-950/30"><p class="font-semibold">{{ t('admin.pricingSync.aliases.snapshot') }} #{{ audit.alias.id }}</p><p>{{ audit.alias.platform || t('admin.pricingSync.aliases.common') }} · {{ audit.alias.source_model }} → {{ audit.alias.reference_model }}</p><p>{{ audit.alias.note }}</p><p>{{ t('admin.pricingSync.aliases.creator', { id: audit.alias.created_by || '—' }) }} · {{ time(audit.alias.updated_at || audit.checked_at) }}</p></div>
      <section v-if="audit.price" class="rounded-xl border border-emerald-200 p-4 dark:border-emerald-900"><h4 class="font-semibold">{{ t('admin.pricingSync.audit.price') }}</h4><p class="mt-1 text-xs text-gray-500">{{ t('admin.pricingSync.audit.priceHint') }}</p><div class="mt-3 grid gap-3 sm:grid-cols-3"><div v-for="field in priceFields" :key="field"><p class="text-xs text-gray-500">{{ t(`admin.pricingSync.priceFields.${field}`) }}</p><p class="mt-1 font-mono">{{ price(audit.price[field], field) }}</p></div></div><details v-if="audit.price.intervals" class="mt-3"><summary class="cursor-pointer text-xs text-blue-600">{{ t('admin.pricingSync.audit.tiers') }}</summary><pre class="mt-2 max-h-52 overflow-auto whitespace-pre-wrap break-all rounded-lg bg-gray-50 p-3 text-xs dark:bg-gray-800">{{ JSON.stringify(audit.price.intervals, null, 2) }}</pre></details></section>
      <div v-if="audit.decision" class="rounded-xl border border-indigo-200 p-4 dark:border-indigo-900"><h4 class="font-semibold">{{ t('admin.pricingSync.evidence.relationship') }}</h4><p class="mt-2 leading-6">{{ audit.decision.relationship || '—' }}</p><div v-for="field in ['evidence', 'uncertainties'] as const" :key="field" class="mt-3"><h5 class="text-xs font-medium text-gray-500">{{ t(`admin.pricingSync.evidence.${field}`) }}</h5><ul class="mt-1 list-inside list-disc space-y-1 text-xs leading-6"><li v-for="(item, index) in audit.decision[field]" :key="index">{{ item }}</li><li v-if="!audit.decision[field]?.length">{{ t('admin.pricingSync.evidence.notProvided') }}</li></ul></div></div>
      <div v-if="audit.validation?.length" class="rounded-xl border border-gray-200 p-4 dark:border-gray-700"><h4 class="font-semibold">{{ t('admin.pricingSync.evidence.validation') }}</h4><p v-for="(check, index) in audit.validation" :key="index" class="mt-2 text-xs leading-6" :class="check.passed ? 'text-emerald-700 dark:text-emerald-300' : 'text-amber-700 dark:text-amber-300'">{{ check.passed ? '✓' : '!' }} {{ check.message }}</p></div>
      <p v-if="audit.method === 'ai'" class="rounded-xl bg-indigo-50 p-3 text-xs leading-6 text-indigo-800 dark:bg-indigo-950/30 dark:text-indigo-200">{{ t('admin.pricingSync.evidence.explanationHint') }}</p>
      </section>
      <section id="audit-panel-calculation" v-show="activeTab === 'calculation'" role="tabpanel" aria-labelledby="audit-tab-calculation"><PricingSyncCalculationPanel :audit="audit" /><p v-if="!audit.calculation" class="py-6 text-center text-gray-500">{{ t('admin.pricingSync.calculation.unavailable') }}</p></section>
      <section id="audit-panel-attempts" v-show="activeTab === 'attempts'" role="tabpanel" aria-labelledby="audit-tab-attempts" class="space-y-4">
        <p class="rounded-xl bg-gray-50 p-3 text-xs leading-6 text-gray-500 dark:bg-gray-800">{{ t('admin.pricingSync.retry.summary', { retries: audit.retry_count ?? 0, attempts: (audit.retry_count ?? 0) + 1, seconds: audit.retry_interval_seconds ?? 10 }) }}</p>
        <p v-if="audit.next_retry_at" class="rounded-xl bg-amber-50 p-3 text-sm text-amber-800 dark:bg-amber-950/30 dark:text-amber-200" role="status">{{ t('admin.pricingSync.evidence.retryWait') }} · {{ t('admin.pricingSync.evidence.retryAt') }} {{ time(audit.next_retry_at) }} · {{ t('admin.pricingSync.evidence.countdown', { seconds: remaining }) }}</p>
        <p v-if="!audit.attempts?.length" class="py-6 text-center text-gray-500">{{ t('admin.pricingSync.evidence.noAttempts') }}</p>
        <article v-for="attempt in audit.attempts" :key="attempt.number" class="rounded-xl border border-gray-200 p-4 dark:border-gray-700">
          <div class="flex flex-wrap items-center justify-between gap-2"><h4 class="font-semibold">{{ t('admin.pricingSync.evidence.attemptNumber', { number: attempt.number }) }}</h4><span class="rounded-md bg-gray-100 px-2 py-1 text-xs dark:bg-gray-800">{{ t(attempt.status === 'matched' ? 'admin.pricingSync.audit.matched' : `admin.pricingSync.status.${attempt.status}`) }}</span></div>
          <p class="mt-2 text-xs text-gray-500">{{ time(attempt.started_at) }} · {{ attempt.finished_at ? `${attempt.duration_ms} ms` : t('admin.pricingSync.status.running') }} · HTTP {{ attempt.http_status || '—' }}</p>
          <p class="mt-2 text-sm leading-6">{{ attempt.reason }}</p><p v-if="attempt.reference_model" class="mt-1 break-all font-mono text-xs">→ {{ attempt.reference_model }}</p>
          <p class="mt-2 text-xs text-gray-500">{{ t('admin.pricingSync.audit.requestID') }}: {{ attempt.request_id || '—' }} · {{ t(`admin.pricingSync.evidence.${attempt.retryable ? 'retryable' : 'notRetryable'}`) }}</p>
          <ul v-if="attempt.validation?.length" class="mt-3 space-y-1 rounded-lg bg-gray-50 p-3 text-xs dark:bg-gray-800"><li v-for="(check, index) in attempt.validation" :key="index" :class="check.passed ? 'text-emerald-700 dark:text-emerald-300' : 'text-amber-700 dark:text-amber-300'">{{ check.passed ? '✓' : '!' }} {{ check.message }}</li></ul>
          <details v-if="attempt.response" class="mt-3"><summary class="cursor-pointer text-xs font-medium text-indigo-700 dark:text-indigo-300">{{ t('admin.pricingSync.audit.response') }}</summary><pre class="mt-2 max-h-52 overflow-auto whitespace-pre-wrap break-all rounded-lg bg-gray-50 p-3 text-xs dark:bg-gray-800">{{ attempt.response }}</pre></details>
          <details v-if="attempt.usage" class="mt-3"><summary class="cursor-pointer text-xs font-medium text-indigo-700 dark:text-indigo-300">{{ t('admin.pricingSync.audit.usage') }}</summary><pre class="mt-2 overflow-auto rounded-lg bg-gray-50 p-3 text-xs dark:bg-gray-800">{{ JSON.stringify(attempt.usage, null, 2) }}</pre></details>
        </article>
      </section>
      <section id="audit-panel-candidates" v-show="activeTab === 'candidates'" role="tabpanel" aria-labelledby="audit-tab-candidates" class="space-y-4">
        <p class="rounded-xl bg-indigo-50 p-4 text-sm leading-6 text-indigo-800 dark:bg-indigo-950/30 dark:text-indigo-200">{{ audit.candidate_rule || t('admin.pricingSync.evidence.legacyCandidates') }}</p>
        <div class="grid grid-cols-2 gap-3"><div class="rounded-xl border border-gray-200 p-4 dark:border-gray-700"><p class="text-xs text-gray-500">{{ t('admin.pricingSync.catalog') }}</p><p class="mt-1 text-xl font-bold">{{ audit.catalog_count ?? '—' }}</p></div><div class="rounded-xl border border-gray-200 p-4 dark:border-gray-700"><p class="text-xs text-gray-500">{{ t('admin.pricingSync.audit.candidates') }}</p><p class="mt-1 text-xl font-bold">{{ audit.candidates?.length ?? 0 }}</p></div></div>
        <input v-model="candidateSearch" class="input w-full" :aria-label="t('admin.pricingSync.evidence.candidateSearch')" :placeholder="t('admin.pricingSync.evidence.candidateSearch')" />
        <div class="max-h-72 space-y-2 overflow-y-auto"><div v-for="candidate in candidates" :key="candidate" class="flex items-center justify-between gap-3 rounded-lg border px-3 py-2" :class="candidate === audit.reference_model ? 'border-emerald-300 bg-emerald-50 dark:border-emerald-800 dark:bg-emerald-950/30' : 'border-gray-200 dark:border-gray-700'"><code class="break-all text-xs">{{ candidate }}</code><span v-if="candidate === audit.reference_model" class="shrink-0 text-xs text-emerald-700 dark:text-emerald-300">{{ t('admin.pricingSync.evidence.selected') }}</span></div><p v-if="!candidates.length" class="py-6 text-center text-gray-500">{{ t('admin.pricingSync.evidence.noCandidates') }}</p></div>
      </section>
      <section id="audit-panel-raw" v-show="activeTab === 'raw'" role="tabpanel" aria-labelledby="audit-tab-raw" class="space-y-4">
        <p class="text-xs leading-6 text-gray-500">{{ t('admin.pricingSync.evidence.rawHint') }}</p>
      <div class="grid gap-4 sm:grid-cols-2">
        <div v-for="field in metadata" :key="field.label" class="min-w-0"><p class="text-xs text-gray-500">{{ field.label }}</p><p class="mt-1 break-all font-medium">{{ field.value || '—' }}</p></div>
      </div>

        <div v-for="field in ['request', 'response', 'usage'] as const" :key="field" class="rounded-xl border border-gray-200 p-4 dark:border-gray-700"><h4 class="font-medium">{{ t(`admin.pricingSync.audit.${field}`) }}</h4><pre class="mt-3 max-h-64 overflow-auto whitespace-pre-wrap break-all rounded-lg bg-gray-50 p-3 text-xs leading-6 dark:bg-gray-800">{{ typeof audit[field] === 'object' ? JSON.stringify(audit[field], null, 2) : audit[field] || '—' }}</pre></div>
      </section>
      </div>
      </div>
    </div>
    <template #footer><button class="inline-flex min-h-10 items-center justify-center rounded-xl border border-gray-200 bg-white px-4 py-2 text-sm font-medium hover:bg-gray-50 dark:border-gray-700 dark:bg-gray-900 dark:text-gray-200 dark:hover:bg-gray-800" @click="$emit('close')">{{ t('admin.pricingSync.audit.close') }}</button></template>
  </BaseDialog>
</template>

<script setup lang="ts">
import { computed, ref, watch, onMounted, onUnmounted, nextTick } from 'vue'
import { useI18n } from 'vue-i18n'
import BaseDialog from '@/components/common/BaseDialog.vue'
import PricingSyncCalculationPanel from './PricingSyncCalculationPanel.vue'
import type { PricingSyncMatchAudit } from '@/api/admin/pricingSync'
const props = defineProps<{ audit: PricingSyncMatchAudit | null; model: string; context: string; runId?: number; outcome?: string }>()
defineEmits<{ (e: 'close'): void }>()
const { t } = useI18n()
const tabs = ['result', 'calculation', 'attempts', 'candidates', 'raw'] as const
const activeTab = ref<(typeof tabs)[number]>('result'), candidateSearch = ref(''), now = ref(Date.now())
const detailBody = ref<HTMLElement | null>(null)
watch(activeTab, () => { if (detailBody.value) detailBody.value.scrollTop = 0 })
let timer: ReturnType<typeof setInterval> | undefined
onMounted(() => { timer = setInterval(() => { now.value = Date.now() }, 1000) })
onUnmounted(() => { if (timer) clearInterval(timer) })
watch(() => `${props.runId}:${props.model}:${props.context}:${!!props.audit}`, () => { activeTab.value = 'result'; candidateSearch.value = ''; if (detailBody.value) detailBody.value.scrollTop = 0 })
const remaining = computed(() => props.audit?.next_retry_at ? Math.max(0, Math.ceil((Date.parse(props.audit.next_retry_at) - now.value) / 1000)) : 0)
const candidates = computed(() => (props.audit?.candidates ?? []).filter(n => n.toLowerCase().includes(candidateSearch.value.toLowerCase())))
function time(value: string) { return new Date(value).toLocaleString() }
function navigate(event: KeyboardEvent, tab: (typeof tabs)[number]) {
  let index = tabs.indexOf(tab)
  if (event.key === 'ArrowRight' || event.key === 'ArrowDown') index = (index + 1) % tabs.length
  else if (event.key === 'ArrowLeft' || event.key === 'ArrowUp') index = (index + tabs.length - 1) % tabs.length
  else if (event.key === 'Home') index = 0
  else if (event.key === 'End') index = tabs.length - 1
  else return
  event.preventDefault(); activeTab.value = tabs[index]!; void nextTick(() => document.getElementById(`audit-tab-${activeTab.value}`)?.focus())
}
const metadata = computed(() => {
  const a = props.audit; if (!a) return []
  const fields = [{ label: t('admin.pricingSync.audit.time'), value: new Date(a.checked_at).toLocaleString() }, { label: t('admin.pricingSync.audit.catalogHash'), value: a.catalog_hash }, { label: t('admin.pricingSync.audit.requested'), value: a.requested_model }, { label: t('admin.pricingSync.audit.source'), value: a.source ? t(`admin.pricingSync.sources.${a.source}`) : '—' }]
  if (a.method === 'ai') fields.push({ label: t('admin.pricingSync.ai.model'), value: a.ai_model || '—' }, { label: t('admin.pricingSync.ai.key'), value: `${a.api_key_name || '—'} #${a.api_key_id || '—'}` }, { label: t('admin.pricingSync.audit.requestID'), value: a.request_id || '—' }, { label: t('admin.pricingSync.audit.promptVersion'), value: a.prompt_version || '—' }, { label: t('admin.pricingSync.audit.reused'), value: t(`admin.pricingSync.audit.${a.reused ? 'reusedYes' : 'reusedNo'}`) })
  return fields
})
const priceFields = computed(() => ['input_price', 'output_price', 'cache_read_price', 'cache_write_price', 'cache_write_1h_price', 'cache_write_12h_price', 'image_input_price', 'image_output_price', 'per_request_price'].filter(f => typeof props.audit?.price?.[f] === 'number'))
function price(value: unknown, field: string) {
  if (typeof value !== 'number') return '—'
  const converted = Boolean(props.audit?.calculation?.manufacturer)
  const amount = field === 'per_request_price' ? value : Number((value * 1e6).toPrecision(8))
  return field === 'per_request_price' ? `${converted ? '' : '$'}${amount}/${t(`admin.pricingSync.${props.audit?.price?.billing_mode === 'video' ? 'perSecond' : props.audit?.price?.billing_mode === 'image' ? 'perImage' : 'perRequest'}`)}` : converted ? `${amount} ${t('admin.pricingSync.overwrite.balanceUnit')}` : `$${amount}/1M tokens`
}
</script>

<template>
  <article class="ps-detail" data-testid="evidence-detail">
    <header class="ps-detail-head">
      <button class="ps-button lg:hidden" @click="$emit('back')">← {{ t('admin.pricingSync.inspection.backMatches') }}</button>
      <div class="flex flex-wrap items-start justify-between gap-3"><div class="min-w-0"><p class="ps-label">{{ t('admin.pricingSync.inspection.selectedModel') }}</p><h3 class="mt-1 break-all font-mono text-base font-bold">{{ record.model }}</h3><p class="ps-muted mt-1">{{ new Date(audit.checked_at).toLocaleString() }} · {{ audit.platform || '—' }}</p></div><button class="ps-button" data-testid="evidence-open" @click="$emit('audit')">{{ t('admin.pricingSync.inspection.fullRecord') }} ↗</button></div>
      <div class="flex flex-wrap gap-2"><span class="ps-pill" :class="audit.status === 'matched' ? 'ps-good' : audit.status === 'running' ? 'ps-info' : 'ps-warn'">{{ audit.phase === 'retry_wait' ? t('admin.pricingSync.evidence.retryWait') : t(audit.status === 'matched' ? 'admin.pricingSync.audit.matched' : audit.status === 'unmatched' ? 'admin.pricingSync.inspection.unresolved' : `admin.pricingSync.status.${audit.status}`) }}</span><span class="ps-pill ps-neutral">{{ t(`admin.pricingSync.audit.${audit.method}`) }}</span><span v-if="audit.reused" class="ps-pill ps-info">{{ t('admin.pricingSync.audit.reused') }}</span></div>
    </header>
    <div class="ps-tabs" role="tablist" :aria-label="t('admin.pricingSync.evidence.detailTabs')"><button v-for="tab in tabs" :id="`trace-tab-${tab}`" :key="tab" class="ps-tab" role="tab" :aria-selected="activeTab === tab" :aria-controls="`trace-panel-${tab}`" :tabindex="activeTab === tab ? 0 : -1" :data-testid="`trace-tab-${tab}`" @click="activeTab = tab" @keydown="navigate($event, tab)">{{ t(`admin.pricingSync.inspection.tabs.${tab}`) }}<span v-if="tab === 'calls'" class="ml-1 text-[10px]">{{ audit.attempts?.length ?? 0 }}</span><span v-if="tab === 'contexts'" class="ml-1 text-[10px]">{{ record.contexts.length }}</span></button></div>
    <div ref="detailBody" class="ps-detail-body" data-testid="trace-detail-body">
      <section id="trace-panel-result" v-show="activeTab === 'result'" role="tabpanel" aria-labelledby="trace-tab-result" class="space-y-4">
        <div class="rounded-xl border p-4" :class="audit.status === 'matched' ? 'border-emerald-200 bg-emerald-50/40 dark:border-emerald-900 dark:bg-emerald-950/10' : 'border-amber-200 bg-amber-50/40 dark:border-amber-900 dark:bg-amber-950/10'"><h4 class="ps-heading">{{ t('admin.pricingSync.inspection.matchConclusion') }}</h4><p class="mt-2 text-sm leading-6">{{ audit.reason }}</p><div v-if="audit.status === 'pending_review'" class="mt-3 flex flex-wrap items-center justify-between gap-2 border-t border-amber-200 pt-3 dark:border-amber-900"><span class="ps-muted">{{ t('admin.pricingSync.inspection.reviewHint') }}</span><button class="ps-button ps-primary" data-testid="trace-go-review" @click="$emit('review')">{{ t('admin.pricingSync.inspection.goReview') }} →</button></div></div>
        <div class="grid gap-2 sm:grid-cols-2"><div class="ps-step"><p class="ps-label">{{ t('admin.pricingSync.audit.requested') }}</p><code class="mt-2 block break-all text-xs">{{ audit.requested_model }}</code></div><div class="ps-step"><p class="ps-label">{{ t('admin.pricingSync.inspection.referenceCard') }}</p><code class="mt-2 block break-all text-xs">{{ audit.reference_model || t('admin.pricingSync.inspection.noReference') }}</code></div></div>
        <div v-if="audit.alias" class="ps-box"><h4 class="ps-heading">{{ t('admin.pricingSync.aliases.snapshot') }} #{{ audit.alias.id }}</h4><p class="ps-muted mt-2">{{ audit.alias.platform || t('admin.pricingSync.aliases.common') }} · {{ audit.alias.note || t('admin.pricingSync.inspection.noNote') }}</p></div>
        <section v-if="audit.decision" class="space-y-3"><h4 class="ps-heading">{{ t('admin.pricingSync.evidence.relationship') }}</h4><p class="text-sm leading-6">{{ audit.decision.relationship || '—' }}</p><div class="grid gap-3 xl:grid-cols-2"><div v-for="field in ['evidence', 'uncertainties'] as const" :key="field" class="ps-box" :class="{ '!border-amber-200 dark:!border-amber-900': field === 'uncertainties' }"><h5 class="ps-label">{{ t(`admin.pricingSync.evidence.${field}`) }}</h5><ul class="mt-2 space-y-2 text-xs leading-6"><li v-for="(item, index) in audit.decision[field]" :key="index" class="flex gap-2"><span class="shrink-0 text-gray-400">{{ index + 1 }}.</span><span>{{ item }}</span></li><li v-if="!audit.decision[field]?.length" class="text-gray-500">{{ t('admin.pricingSync.evidence.notProvided') }}</li></ul></div></div></section>
        <section v-if="audit.validation?.length" class="ps-box"><h4 class="ps-heading">{{ t('admin.pricingSync.evidence.validation') }}</h4><p v-for="(check, index) in audit.validation" :key="index" class="mt-2 flex gap-2 text-xs leading-6" :class="check.passed ? 'text-emerald-700 dark:text-emerald-300' : 'text-amber-700 dark:text-amber-300'"><span>{{ check.passed ? '✓' : '!' }}</span>{{ check.message }}</p></section>
        <p class="ps-notice">{{ t('admin.pricingSync.inspection.matchNotWrite') }}</p>
      </section>
      <section id="trace-panel-price" v-show="activeTab === 'price'" role="tabpanel" aria-labelledby="trace-tab-price" class="space-y-4">
        <PricingSyncCalculationPanel v-if="audit.calculation" :audit="audit" />
        <template v-else><h4 class="ps-heading">{{ t('admin.pricingSync.audit.price') }}</h4><p class="ps-muted">{{ t('admin.pricingSync.audit.priceHint') }}</p><div v-if="numericPrice.length" class="grid gap-3 sm:grid-cols-2"><div v-for="field in numericPrice" :key="field" class="ps-box"><p class="ps-label">{{ t(`admin.pricingSync.priceFields.${field}`) }}</p><p class="mt-2 font-mono text-sm font-semibold">{{ formatPrice(audit.price?.[field], field) }}</p></div></div><p v-else class="ps-notice">{{ t('admin.pricingSync.inspection.noPriceSnapshot') }}</p></template>
        <div v-if="audit.calculation && typeof audit.price?.per_request_price === 'number'" class="ps-box"><p class="ps-label">{{ t('admin.pricingSync.priceFields.per_request_price') }}</p><p class="mt-2 font-mono text-sm">{{ formatPrice(audit.price.per_request_price, 'per_request_price') }}</p></div><details v-if="audit.price?.intervals" class="ps-box"><summary class="cursor-pointer text-xs font-semibold">{{ t('admin.pricingSync.audit.tiers') }}</summary><pre class="mt-3 overflow-auto whitespace-pre-wrap break-all text-xs">{{ JSON.stringify(audit.price.intervals, null, 2) }}</pre></details><p class="ps-notice">{{ t('admin.pricingSync.inspection.matchNotWrite') }}</p>
      </section>
      <section id="trace-panel-calls" v-show="activeTab === 'calls'" role="tabpanel" aria-labelledby="trace-tab-calls" class="space-y-4">
        <template v-if="audit.method === 'ai'">
          <div class="grid gap-3 sm:grid-cols-2"><div class="ps-box"><p class="ps-label">{{ t('admin.pricingSync.ai.model') }}</p><p class="mt-2 break-all text-sm font-semibold">{{ audit.ai_model || '—' }}</p></div><div class="ps-box"><p class="ps-label">{{ t('admin.pricingSync.ai.key') }}</p><p class="mt-2 break-all text-sm font-semibold">{{ audit.api_key_name || '—' }} #{{ audit.api_key_id || '—' }}</p></div></div>
          <p class="ps-notice">{{ t('admin.pricingSync.retry.summary', { retries: audit.retry_count ?? 0, attempts: (audit.retry_count ?? 0) + 1, seconds: audit.retry_interval_seconds ?? 10 }) }}</p><p v-if="audit.next_retry_at" class="ps-notice !bg-amber-50 !text-amber-800 dark:!bg-amber-950/30 dark:!text-amber-200">{{ t('admin.pricingSync.evidence.retryAt') }} · {{ new Date(audit.next_retry_at).toLocaleString() }}</p>
          <article v-for="attempt in audit.attempts" :key="attempt.number" class="ps-box"><div class="flex flex-wrap items-center justify-between gap-2"><h4 class="ps-heading">{{ t('admin.pricingSync.evidence.attemptNumber', { number: attempt.number }) }}</h4><span class="ps-pill ps-neutral">{{ t(`admin.pricingSync.status.${attempt.status}`) }}</span></div><p class="ps-muted mt-2">{{ new Date(attempt.started_at).toLocaleTimeString() }} · {{ attempt.finished_at ? `${attempt.duration_ms} ms` : t('admin.pricingSync.status.running') }} · HTTP {{ attempt.http_status || '—' }}</p><p class="mt-2 text-sm leading-6">{{ attempt.reason }}</p><p class="ps-muted mt-2 break-all">{{ t('admin.pricingSync.audit.requestID') }}：{{ attempt.request_id || '—' }} · {{ t(`admin.pricingSync.evidence.${attempt.retryable ? 'retryable' : 'notRetryable'}`) }}</p><details v-if="attempt.response" class="mt-3"><summary class="cursor-pointer text-xs font-medium text-blue-600 dark:text-blue-300">{{ t('admin.pricingSync.audit.response') }}</summary><pre class="mt-2 whitespace-pre-wrap break-all rounded-lg bg-gray-50 p-3 text-xs leading-5 dark:bg-gray-800">{{ attempt.response }}</pre></details></article><p v-if="!audit.attempts?.length" class="ps-notice">{{ t('admin.pricingSync.evidence.noAttempts') }}</p>
        </template><p v-else class="ps-notice">{{ t('admin.pricingSync.inspection.noAICall') }}</p>
        <div v-if="audit.method === 'ai' || audit.candidates?.length" class="ps-box"><p class="ps-label">{{ t('admin.pricingSync.audit.candidates') }}</p><p class="ps-muted mt-2">{{ audit.candidate_rule || t('admin.pricingSync.evidence.legacyCandidates') }}</p><p class="mt-2 text-sm">{{ audit.candidates?.length ?? 0 }} / {{ audit.catalog_count ?? '—' }}</p><p class="ps-muted mt-2">{{ t('admin.pricingSync.inspection.rawHint') }}</p></div>
      </section>
      <section id="trace-panel-contexts" v-show="activeTab === 'contexts'" role="tabpanel" aria-labelledby="trace-tab-contexts" class="space-y-4"><h4 class="ps-heading">{{ t('admin.pricingSync.inspection.relatedContexts') }}</h4><p class="ps-muted">{{ t('admin.pricingSync.inspection.contextHint') }}</p><article v-for="(item, index) in record.occurrences" :key="index" class="ps-box"><h5 class="break-all text-sm font-semibold">{{ item.context }}</h5><p class="ps-label mt-3">{{ t('admin.pricingSync.inspection.processingOutcomes') }}</p><p class="mt-1 text-xs leading-6 text-gray-600 dark:text-gray-300">{{ item.outcome }}</p></article></section>
    </div>
  </article>
</template>

<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import PricingSyncCalculationPanel from './PricingSyncCalculationPanel.vue'
import type { PricingSyncMatchAudit } from '@/api/admin/pricingSync'
const props = defineProps<{ record: { key: string; identity: string; model: string; audit: PricingSyncMatchAudit; contexts: string[]; outcomes: string[]; occurrences: { context: string; outcome: string }[] } }>()
defineEmits<{ (e: 'audit'): void; (e: 'review'): void; (e: 'back'): void }>()
const { t } = useI18n()
const audit = computed(() => props.record.audit)
const tabs = ['result', 'price', 'calls', 'contexts'] as const
const activeTab = ref<(typeof tabs)[number]>('result'), detailBody = ref<HTMLElement | null>(null)
const numericPrice = computed(() => ['input_price', 'output_price', 'cache_read_price', 'cache_write_price', 'cache_write_1h_price', 'cache_write_12h_price', 'image_input_price', 'image_output_price', 'per_request_price'].filter(f => typeof audit.value.price?.[f] === 'number'))
watch(() => props.record.identity, () => { activeTab.value = 'result'; if (detailBody.value) detailBody.value.scrollTop = 0 })
watch(activeTab, () => { if (detailBody.value) detailBody.value.scrollTop = 0 })
function formatPrice(value: unknown, field: string) {
  if (typeof value !== 'number') return '—'
  const currency = audit.value.calculation?.manufacturer ? '' : '$'
  if (field === 'per_request_price') {
    const unit = audit.value.price?.billing_mode === 'video' ? 'perSecond' : audit.value.price?.billing_mode === 'image' ? 'perImage' : 'perRequest'
    return `${currency}${value}/${t(`admin.pricingSync.${unit}`)}`
  }
  return `${currency}${Number((value * 1e6).toPrecision(8))}/1M tokens`
}
function navigate(event: KeyboardEvent, tab: (typeof tabs)[number]) {
  let index = tabs.indexOf(tab)
  if (event.key === 'ArrowRight') index = (index + 1) % tabs.length
  else if (event.key === 'ArrowLeft') index = (index + tabs.length - 1) % tabs.length
  else if (event.key === 'Home') index = 0
  else if (event.key === 'End') index = tabs.length - 1
  else return
  event.preventDefault(); activeTab.value = tabs[index]!; void nextTick(() => document.getElementById(`trace-tab-${activeTab.value}`)?.focus())
}
</script>

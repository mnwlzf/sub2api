<template>
  <div class="space-y-4">
    <header class="flex flex-wrap items-start justify-between gap-3"><div><h2 class="text-lg font-bold">{{ t('admin.pricingSync.workspace.matching') }}</h2><p class="mt-1 text-sm leading-6 text-gray-500">{{ t('admin.pricingSync.inspection.matchingIntro') }}</p></div><span class="ps-pill ps-neutral">{{ t('admin.pricingSync.inspection.readOnly') }}</span></header>
    <div class="grid grid-cols-2 gap-3 xl:grid-cols-4"><button v-for="stat in stats" :key="stat.label" class="ps-stat hover:border-blue-300" :aria-pressed="status === stat.filter" @click="status = status === stat.filter ? 'all' : stat.filter"><span class="ps-label">{{ t('admin.pricingSync.inspection.' + stat.label) }}</span><strong :class="stat.color">{{ stat.value }}</strong></button></div>
    <div class="flex flex-wrap gap-3 rounded-xl border border-gray-200 bg-gray-50/60 p-3 dark:border-gray-700 dark:bg-gray-800/30"><input v-model="search" class="input min-w-48 flex-1" data-testid="evidence-search" :aria-label="t('admin.pricingSync.evidence.search')" :placeholder="t('admin.pricingSync.evidence.search')" /><select v-model="method" class="input !w-auto max-w-full" :aria-label="t('admin.pricingSync.audit.filter')"><option value="all">{{ t('admin.pricingSync.audit.allMethods') }}</option><option value="exact">{{ t('admin.pricingSync.audit.exact') }}</option><option value="alias">{{ t('admin.pricingSync.audit.alias') }}</option><option value="ai">{{ t('admin.pricingSync.audit.ai') }}</option></select><select v-model="status" class="input !w-auto max-w-full" data-testid="evidence-status" :aria-label="t('admin.pricingSync.result')"><option value="all">{{ t('admin.pricingSync.filterAllStates') }}</option><option value="matched">{{ t('admin.pricingSync.audit.matched') }}</option><option value="pending_review">{{ t('admin.pricingSync.status.pending_review') }}</option><option value="running">{{ t('admin.pricingSync.inspection.processing') }}</option><option value="failed">{{ t('admin.pricingSync.inspection.unresolved') }}</option></select><button class="ps-button" :disabled="!search && method === 'all' && status === 'all'" @click="search = ''; method = 'all'; status = 'all'">{{ t('admin.pricingSync.clearFilters') }}</button></div>
    <div class="ps-inspector"><div class="ps-split">
      <aside class="ps-index" :class="{ 'hidden lg:block': mobileDetail }" :aria-label="t('admin.pricingSync.inspection.matchIndex')"><div class="ps-toolbar"><h3 class="ps-heading">{{ t('admin.pricingSync.inspection.matchIndex') }}</h3><span class="ps-muted">{{ rows.length }} / {{ records.length }}</span></div><div ref="list" class="ps-list"><button v-for="row in pageRows" :key="row.key" class="ps-list-item" :aria-pressed="selected?.key === row.key" data-testid="evidence-select" @click="selectedKey = row.key; selectedIdentity = row.identity; mobileDetail = true"><div class="flex items-center justify-between gap-2"><span class="ps-pill ps-neutral">{{ t('admin.pricingSync.audit.' + row.audit.method) }}</span><span class="ps-pill" :class="row.audit.status === 'matched' ? 'ps-good' : row.audit.status === 'running' ? 'ps-info' : 'ps-warn'">{{ phaseText(row.audit) }}</span></div><code class="mt-2 block break-all text-xs font-semibold">{{ row.model }}</code><p class="ps-muted mt-1 break-all">→ {{ row.audit.reference_model || t('admin.pricingSync.inspection.noReference') }}</p><p class="ps-muted mt-2 truncate">{{ row.contexts[0] }}<span v-if="row.contexts.length > 1"> · +{{ row.contexts.length - 1 }}</span></p></button><div v-if="!rows.length" class="ps-empty"><p>{{ t(run ? 'admin.pricingSync.evidence.empty' : 'admin.pricingSync.empty') }}</p><p v-if="records.length" class="ps-muted">{{ t('admin.pricingSync.inspection.adjustFilters') }}</p></div></div><div class="flex items-center justify-between gap-2 p-3"><span class="ps-muted">{{ t('admin.pricingSync.inspection.perPage', { count: 15 }) }}</span><div class="flex items-center gap-2"><button class="ps-button !p-1.5" :disabled="page === 1" :aria-label="t('pagination.previous')" @click="page--">←</button><span class="ps-muted tabular-nums">{{ page }} / {{ pages }}</span><button class="ps-button !p-1.5" :disabled="page >= pages" :aria-label="t('pagination.next')" @click="page++">→</button></div></div></aside>
      <PricingSyncTracePanel v-if="selected" :record="selected" :class="{ 'hidden lg:block': !mobileDetail }" @back="mobileDetail = false" @review="$emit('review')" @audit="$emit('audit', selected.audit, selected.model, selected.contexts.join(' / '), selected.outcomes.join(' / '))" />
      <div v-else class="ps-empty"><p>{{ t('admin.pricingSync.inspection.noMatchSelected') }}</p><p class="ps-muted">{{ t('admin.pricingSync.inspection.adjustFilters') }}</p></div>
    </div></div><p class="ps-muted">{{ t('admin.pricingSync.evidence.catalogHint') }}</p>
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import type { PricingSyncRun, PricingSyncMatchAudit } from '@/api/admin/pricingSync'
import PricingSyncTracePanel from './PricingSyncTracePanel.vue'
const props = defineProps<{ run: PricingSyncRun | null }>()
defineEmits<{ (e: 'audit', audit: PricingSyncMatchAudit, model: string, context: string, outcome: string): void; (e: 'review'): void }>()
const { t } = useI18n()
const search = ref(''), method = ref('all'), status = ref('all'), page = ref(1), selectedKey = ref(''), selectedIdentity = ref(''), mobileDetail = ref(false)
const list = ref<HTMLElement | null>(null)
const records = computed(() => {
  const result = new Map<string, { key: string; identity: string; model: string; audit: PricingSyncMatchAudit; contexts: string[]; outcomes: string[]; occurrences: { context: string; outcome: string }[] }>()
  function add(audit: PricingSyncMatchAudit, model: string, context: string, outcome: string) {
    const identity = `${props.run?.id}:${model}:${audit.platform || ''}:${audit.method}:${audit.requested_model}`
    const key = `${identity}:${audit.checked_at}`
    const row = result.get(key)
    if (row) { if (!row.contexts.includes(context)) row.contexts.push(context); if (!row.outcomes.includes(outcome)) row.outcomes.push(outcome); if (!row.occurrences.some(item => item.context === context && item.outcome === outcome)) row.occurrences.push({ context, outcome }) }
    else result.set(key, { key, identity, model, audit, contexts: [context], outcomes: [outcome], occurrences: [{ context, outcome }] })
  }
  for (const detail of props.run?.details ?? []) {
    for (const model of detail.models ?? []) if (model.match) add(model.match, model.model, `${detail.group_name || ''} · ${detail.name} #${detail.account_id}`, `${t(`admin.pricingSync.status.${model.status}`)} · ${model.reason}`)
    if (detail.match) add(detail.match, detail.model || detail.match.requested_model, detail.group_name || detail.name, `${t(`admin.pricingSync.status.${detail.status}`)} · ${detail.message}`)
  }
  return [...result.values()]
})
const stats = computed(() => [{ label: 'matched', filter: 'matched', value: records.value.filter(r => r.audit.status === 'matched').length, color: 'text-emerald-600' }, { label: 'pendingReview', filter: 'pending_review', value: records.value.filter(r => r.audit.status === 'pending_review').length, color: 'text-amber-600' }, { label: 'processing', filter: 'running', value: records.value.filter(r => r.audit.status === 'running').length, color: 'text-blue-600' }, { label: 'unresolved', filter: 'failed', value: records.value.filter(r => !['matched', 'pending_review', 'running'].includes(r.audit.status)).length, color: 'text-gray-600 dark:text-gray-300' }])
const rows = computed(() => records.value.filter(r => (method.value === 'all' || r.audit.method === method.value) && (status.value === 'all' || (status.value === 'failed' ? !['matched', 'running', 'pending_review'].includes(r.audit.status) : r.audit.status === status.value)) && `${r.model} ${r.audit.reference_model || ''} ${r.audit.reason} ${r.contexts.join(' ')}`.toLowerCase().includes(search.value.trim().toLowerCase())))
const pages = computed(() => Math.max(1, Math.ceil(rows.value.length / 15)))
const pageRows = computed(() => rows.value.slice((page.value - 1) * 15, page.value * 15))
watch([search, method, status, () => props.run?.id], () => { page.value = 1 })
const selected = computed(() => pageRows.value.find(r => r.key === selectedKey.value) ?? pageRows.value.find(r => r.identity === selectedIdentity.value) ?? pageRows.value[0])
watch(() => props.run?.id, () => { selectedKey.value = ''; selectedIdentity.value = ''; mobileDetail.value = false })
watch(page, () => { void nextTick(() => { if (list.value) list.value.scrollTop = 0 }) })
watch(pages, total => { page.value = Math.min(page.value, total) })
function phaseText(a: PricingSyncMatchAudit) { return a.phase === 'retry_wait' ? t('admin.pricingSync.evidence.retryWait') : a.status === 'pending_review' ? t('admin.pricingSync.status.pending_review') : a.status === 'matched' ? t('admin.pricingSync.audit.matched') : a.status === 'running' ? t('admin.pricingSync.status.running') : t('admin.pricingSync.audit.unresolved') }
</script>

<template>
  <div class="space-y-5">
    <div><h2 class="text-lg font-bold">{{ t('admin.pricingSync.workspace.matching') }}</h2><p class="mt-1 text-sm leading-6 text-gray-500">{{ t('admin.pricingSync.workspace.matchingHint') }}</p></div>
    <div class="grid grid-cols-2 gap-3 lg:grid-cols-4">
      <div v-for="stat in stats" :key="stat.label" class="rounded-xl border border-gray-200 p-4 dark:border-gray-700"><p class="text-xs text-gray-500">{{ t(`admin.pricingSync.evidence.${stat.label}`) }}</p><p class="mt-2 text-2xl font-bold tabular-nums" :class="stat.label === 'waiting' ? 'text-amber-600' : ''">{{ stat.value }}</p></div>
    </div>
    <div class="rounded-xl bg-indigo-50 p-3 text-xs leading-6 text-indigo-800 dark:bg-indigo-950/30 dark:text-indigo-200">{{ t('admin.pricingSync.evidence.catalogHint') }}</div>
    <div class="grid gap-3 sm:grid-cols-[1fr_auto_auto]">
      <input v-model="search" class="input min-w-0" data-testid="evidence-search" :aria-label="t('admin.pricingSync.evidence.search')" :placeholder="t('admin.pricingSync.evidence.search')" />
      <select v-model="method" class="input" :aria-label="t('admin.pricingSync.audit.filter')"><option value="all">{{ t('admin.pricingSync.audit.allMethods') }}</option><option value="ai">{{ t('admin.pricingSync.audit.ai') }}</option><option value="alias">{{ t('admin.pricingSync.audit.alias') }}</option><option value="exact">{{ t('admin.pricingSync.audit.exact') }}</option></select>
      <select v-model="status" class="input" :aria-label="t('admin.pricingSync.result')"><option value="all">{{ t('admin.pricingSync.filterAllStates') }}</option><option value="matched">{{ t('admin.pricingSync.audit.matched') }}</option><option value="pending_review">{{ t('admin.pricingSync.status.pending_review') }}</option><option value="running">{{ t('admin.pricingSync.evidence.waiting') }}</option><option value="failed">{{ t('admin.pricingSync.audit.unresolved') }}</option></select>
    </div>
    <div class="max-h-[34rem] overflow-auto rounded-xl border border-gray-200 dark:border-gray-700">
      <table class="w-full text-left text-sm"><thead class="sticky top-0 z-10 bg-gray-50 text-xs text-gray-500 dark:bg-gray-800"><tr><th class="p-3">{{ t('admin.pricingSync.evidence.modelContext') }}</th><th class="p-3">{{ t('admin.pricingSync.audit.filter') }}</th><th class="p-3">{{ t('admin.pricingSync.evidence.decision') }}</th><th class="p-3">{{ t('admin.pricingSync.evidence.attempts') }}</th><th class="p-3">{{ t('admin.pricingSync.actions') }}</th></tr></thead>
        <tbody class="divide-y divide-gray-100 dark:divide-gray-800"><tr v-for="row in pageRows" :key="row.key" class="align-top hover:bg-gray-50/70 dark:hover:bg-gray-800/40"><td class="min-w-48 max-w-72 p-3"><code class="break-all font-semibold">{{ row.model }}</code><p class="mt-1 text-xs leading-5 text-gray-500">{{ row.contexts.slice(0, 2).join(' / ') }}<span v-if="row.contexts.length > 2"> · +{{ row.contexts.length - 2 }}</span></p></td><td class="whitespace-nowrap p-3"><span class="rounded-md px-2 py-1 text-xs" :class="row.audit.method === 'ai' ? 'bg-indigo-50 text-indigo-700 dark:bg-indigo-950/40 dark:text-indigo-300' : 'bg-gray-100 text-gray-600 dark:bg-gray-800 dark:text-gray-300'">{{ t(`admin.pricingSync.audit.${row.audit.method}`) }}</span><p v-if="row.audit.reused" class="mt-2 text-xs text-gray-500">{{ t('admin.pricingSync.audit.reused') }}</p></td><td class="min-w-56 max-w-md p-3"><p class="font-medium" :class="row.audit.status === 'matched' ? 'text-emerald-700 dark:text-emerald-300' : 'text-amber-700 dark:text-amber-300'">{{ phaseText(row.audit) }}</p><code v-if="row.audit.reference_model" class="mt-1 block break-all text-xs">{{ row.audit.reference_model }}</code><p class="mt-1 text-xs leading-5 text-gray-500">{{ row.audit.reason }}</p></td><td class="whitespace-nowrap p-3 text-xs"><p>{{ row.audit.method === 'ai' ? row.audit.attempts?.length || (row.audit.request ? 1 : 0) : '—' }} / {{ row.audit.method === 'ai' ? (row.audit.retry_count ?? 0) + 1 : '—' }}</p><p v-if="row.audit.next_retry_at" class="mt-1 text-amber-700 dark:text-amber-300">{{ t('admin.pricingSync.evidence.retryAt') }} {{ new Date(row.audit.next_retry_at).toLocaleTimeString() }}</p></td><td class="p-3"><button class="whitespace-nowrap rounded-lg border border-indigo-200 px-3 py-2 text-xs font-semibold text-indigo-700 hover:bg-indigo-50 dark:border-indigo-800 dark:text-indigo-300 dark:hover:bg-indigo-950/30" data-testid="evidence-open" @click="$emit('audit', row.audit, row.model, row.contexts.join(' / '), row.outcomes.join(' / '))">{{ t('admin.pricingSync.evidence.open') }}</button></td></tr><tr v-if="!rows.length"><td colspan="5" class="p-10 text-center text-gray-500">{{ t(run ? 'admin.pricingSync.evidence.empty' : 'admin.pricingSync.empty') }}</td></tr></tbody>
      </table>
    </div>
    <div class="flex flex-wrap items-center justify-between gap-3 text-xs text-gray-500"><p>{{ t('admin.pricingSync.evidence.count', { shown: rows.length, total: records.length }) }}</p><div class="flex items-center gap-3"><button class="rounded-lg border border-gray-200 px-3 py-2 disabled:opacity-40 dark:border-gray-700" :disabled="page === 1" @click="page--">{{ t('pagination.previous') }}</button><span>{{ page }} / {{ pages }}</span><button class="rounded-lg border border-gray-200 px-3 py-2 disabled:opacity-40 dark:border-gray-700" :disabled="page === pages" @click="page++">{{ t('pagination.next') }}</button></div></div>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import type { PricingSyncRun, PricingSyncMatchAudit } from '@/api/admin/pricingSync'
const props = defineProps<{ run: PricingSyncRun | null }>()
defineEmits<{ (e: 'audit', audit: PricingSyncMatchAudit, model: string, context: string, outcome: string): void }>()
const { t } = useI18n()
const search = ref(''), method = ref('all'), status = ref('all'), page = ref(1)
const records = computed(() => {
  const result = new Map<string, { key: string; model: string; audit: PricingSyncMatchAudit; contexts: string[]; outcomes: string[] }>()
  function add(audit: PricingSyncMatchAudit, model: string, context: string, outcome: string) {
    const key = `${model}:${audit.method}:${audit.requested_model}:${audit.checked_at}`
    const row = result.get(key)
    if (row) { if (!row.contexts.includes(context)) row.contexts.push(context); if (!row.outcomes.includes(outcome)) row.outcomes.push(outcome) }
    else result.set(key, { key, model, audit, contexts: [context], outcomes: [outcome] })
  }
  for (const detail of props.run?.details ?? []) {
    for (const model of detail.models ?? []) if (model.match) add(model.match, model.model, `${detail.group_name || ''} · ${detail.name} #${detail.account_id}`, model.reason)
    if (detail.match) add(detail.match, detail.model || detail.match.requested_model, detail.name, detail.message)
  }
  return [...result.values()]
})
const stats = computed(() => [{ label: 'total', value: records.value.length }, { label: 'aiCalls', value: records.value.filter(r => r.audit.method === 'ai' && !r.audit.reused).reduce((n, r) => n + (r.audit.attempts?.length ?? (r.audit.request ? 1 : 0)), 0) }, { label: 'matched', value: records.value.filter(r => r.audit.status === 'matched').length }, { label: 'waiting', value: records.value.filter(r => r.audit.status !== 'matched').length }])
const rows = computed(() => records.value.filter(r => (method.value === 'all' || r.audit.method === method.value) && (status.value === 'all' || (status.value === 'failed' ? !['matched', 'running'].includes(r.audit.status) : r.audit.status === status.value)) && `${r.model} ${r.audit.reference_model || ''} ${r.audit.reason} ${r.contexts.join(' ')}`.toLowerCase().includes(search.value.trim().toLowerCase())))
const pages = computed(() => Math.max(1, Math.ceil(rows.value.length / 20)))
const pageRows = computed(() => rows.value.slice((page.value - 1) * 20, page.value * 20))
watch([search, method, status, () => props.run?.id], () => { page.value = 1 })
watch(pages, total => { page.value = Math.min(page.value, total) })
function phaseText(a: PricingSyncMatchAudit) { return a.phase === 'retry_wait' ? t('admin.pricingSync.evidence.retryWait') : a.status === 'pending_review' ? t('admin.pricingSync.status.pending_review') : a.status === 'matched' ? t('admin.pricingSync.audit.matched') : a.status === 'running' ? t('admin.pricingSync.status.running') : t('admin.pricingSync.audit.unresolved') }
</script>

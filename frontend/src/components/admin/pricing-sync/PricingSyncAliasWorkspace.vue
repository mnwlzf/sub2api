<template>
  <div class="space-y-5">
    <header class="flex flex-wrap items-start justify-between gap-3">
      <div><h2 class="text-lg font-bold">{{ tx(mode === 'aliases' ? 'title' : 'reviewTitle') }}</h2><p class="mt-1 max-w-3xl text-sm leading-6 text-gray-500">{{ tx(mode === 'aliases' ? 'intro' : 'reviewIntro') }}</p></div>
      <div class="flex gap-2"><button class="action" :disabled="loading || busy" @click="load">{{ t('admin.pricingSync.refresh') }}</button><button v-if="mode === 'aliases'" class="action primary" :disabled="loading || busy" data-testid="alias-add" @click="edit()">{{ tx('add') }}</button></div>
    </header>
    <ol class="grid gap-2 text-xs sm:grid-cols-3"><li v-for="(step, index) in ['exactStep', 'aliasStep', 'aiStep']" :key="step" class="flex gap-3 rounded-xl border border-gray-200 p-3 dark:border-gray-700"><span class="flex h-6 w-6 shrink-0 items-center justify-center rounded-full bg-indigo-50 font-bold text-indigo-600 dark:bg-indigo-950 dark:text-indigo-300">{{ index + 1 }}</span><span class="leading-6">{{ tx(step) }}</span></li></ol>
    <p v-if="error" role="alert" class="rounded-xl bg-red-50 p-3 text-sm text-red-700 dark:bg-red-950/30 dark:text-red-300">{{ error }}</p>
    <p v-if="notice" role="status" class="rounded-xl bg-emerald-50 p-3 text-sm text-emerald-800 dark:bg-emerald-950/30 dark:text-emerald-200">{{ notice }}</p>
    <div class="grid grid-cols-3 gap-3"><div v-for="stat in stats" :key="stat.label" class="rounded-xl bg-gray-50 p-4 dark:bg-gray-800/60"><p class="text-xs text-gray-500">{{ tx(stat.label) }}</p><p class="mt-2 text-2xl font-bold tabular-nums">{{ stat.value }}</p></div></div>
    <div class="flex flex-wrap gap-2">
      <input v-model="search" class="input min-w-48 flex-1" :placeholder="tx('search')" :aria-label="tx('search')" />
      <select v-model="platform" class="input" :aria-label="tx('platform')"><option value="all">{{ tx('allPlatforms') }}</option><option v-if="mode === 'aliases'" value="common">{{ tx('common') }}</option><option v-for="name in platforms" :key="name" :value="name">{{ name }}</option></select>
      <select v-model="state" class="input" :aria-label="t('admin.pricingSync.result')"><option value="all">{{ t('admin.pricingSync.filterAllStates') }}</option><template v-if="mode === 'aliases'"><option value="enabled">{{ tx('enabled') }}</option><option value="disabled">{{ tx('disabled') }}</option><option value="invalid">{{ tx('invalid') }}</option></template><template v-else><option value="pending">{{ tx('pending') }}</option><option value="approved">{{ tx('approved') }}</option><option value="rejected">{{ tx('rejected') }}</option></template></select>
    </div>
    <p v-if="loading" role="status" class="py-8 text-center text-sm text-gray-500">{{ tx('loading') }}</p>
    <div v-else-if="mode === 'aliases'" class="max-h-[34rem] overflow-auto rounded-xl border border-gray-200 dark:border-gray-700">
      <table class="w-full text-left text-sm"><thead class="sticky top-0 bg-gray-50 text-xs text-gray-500 dark:bg-gray-800"><tr><th class="p-3">{{ tx('mapping') }}</th><th class="p-3">{{ tx('platform') }}</th><th class="p-3">{{ t('admin.pricingSync.result') }}</th><th class="p-3">{{ tx('maintenance') }}</th><th class="p-3">{{ t('admin.pricingSync.actions') }}</th></tr></thead><tbody class="divide-y divide-gray-100 dark:divide-gray-800"><tr v-for="item in pagedAliases" :key="item.id" class="align-top"><td class="max-w-sm p-3"><code class="break-all font-semibold">{{ item.source_model }}</code><code class="mt-1 block break-all text-xs text-gray-500">→ {{ item.reference_model }}</code><p v-if="item.note" class="mt-2 text-xs leading-5 text-gray-500">{{ item.note }}</p></td><td class="p-3">{{ item.platform || tx('common') }}</td><td class="p-3"><span class="badge" :class="item.enabled && validReference(item.reference_model) ? 'good' : 'attention'">{{ tx(!validReference(item.reference_model) ? 'invalid' : item.enabled ? 'enabled' : 'disabled') }}</span></td><td class="p-3 text-xs leading-6 text-gray-500"><p>{{ time(item.updated_at) }}</p><p>#{{ item.id }} · {{ item.origin_run_id ? tx('fromRun', { id: item.origin_run_id }) : tx('manual') }}</p><p v-if="item.created_by">{{ tx('creator', { id: item.created_by }) }}</p></td><td class="p-3"><div class="flex flex-wrap gap-2"><button class="action" :disabled="busy" @click="edit(item)">{{ tx('edit') }}</button><button class="action" :disabled="busy || (!item.enabled && !validReference(item.reference_model))" @click="toggle(item)">{{ tx(item.enabled ? 'disable' : 'enable') }}</button><button class="action text-red-600" :disabled="busy" @click="deleting = item">{{ tx('delete') }}</button></div></td></tr><tr v-if="!filteredAliases.length"><td colspan="5" class="p-10 text-center text-gray-500">{{ tx(aliases.length ? 'noResults' : 'empty') }}</td></tr></tbody></table>
    </div>
    <div v-else class="grid gap-4 lg:grid-cols-[minmax(240px,0.85fr)_minmax(0,1.5fr)]">
      <div class="max-h-[36rem] space-y-2 overflow-y-auto pr-1"><button v-for="row in pagedSuggestions" :key="row.key" class="w-full rounded-xl border p-4 text-left transition-colors" :class="selectedKey === row.key ? 'border-indigo-400 bg-indigo-50/60 dark:border-indigo-600 dark:bg-indigo-950/30' : 'border-gray-200 hover:bg-gray-50 dark:border-gray-700 dark:hover:bg-gray-800'" @click="selectedKey = row.key"><span class="badge" :class="reviewFor(row)?.decision === 'approved' ? 'good' : 'attention'">{{ tx(reviewFor(row)?.decision || 'pending') }}</span><code class="mt-3 block break-all text-sm font-semibold">{{ row.model }}</code><p class="mt-2 break-all text-xs text-gray-500">{{ row.platform }} · {{ row.audit.reference_model || tx('noSuggestion') }}</p><p class="mt-2 text-xs leading-5 text-gray-500">{{ row.contexts.slice(0, 2).join(' / ') }}</p></button><p v-if="!filteredSuggestions.length" class="rounded-xl border border-dashed border-gray-200 p-10 text-center text-sm text-gray-500 dark:border-gray-700">{{ tx(!run ? 'noRun' : suggestions.length ? 'noResults' : 'noSuggestions') }}</p></div>
      <article v-if="selected" class="min-w-0 self-start rounded-2xl border border-gray-200 dark:border-gray-700">
        <div class="border-b border-gray-100 p-5 dark:border-gray-800"><div class="flex items-start justify-between gap-3"><div><p class="text-xs text-gray-500">{{ tx('reviewRecord', { id: run?.id || 0 }) }} · {{ selected.platform }}</p><h3 class="mt-2 break-all font-mono font-semibold">{{ selected.model }}</h3></div><button class="action shrink-0" @click="$emit('audit', selected.audit, selected.model, selected.contexts.join(' / '), '')">{{ tx('fullEvidence') }}</button></div><p class="mt-3 text-sm leading-6 text-gray-600 dark:text-gray-400">{{ selected.audit.reason }}</p></div>
        <div class="max-h-[27rem] space-y-5 overflow-y-auto p-5">
          <div><h4 class="text-xs font-semibold text-gray-500">{{ tx('suggestion') }}</h4><code class="mt-2 block break-all">{{ selected.audit.reference_model || tx('noSuggestion') }}</code><p v-if="selected.audit.reference_model && !validReference(selected.audit.reference_model)" class="mt-2 text-xs text-amber-700">{{ tx('stale') }}</p></div>
          <template v-if="selected.audit.decision"><div v-for="field in ['evidence', 'uncertainties'] as const" :key="field"><h4 class="text-xs font-semibold text-gray-500">{{ t(`admin.pricingSync.evidence.${field}`) }}</h4><ul class="mt-2 list-inside list-disc space-y-1 text-sm leading-6"><li v-for="(text, index) in selected.audit.decision[field]" :key="index">{{ text }}</li><li v-if="!selected.audit.decision[field]?.length">{{ t('admin.pricingSync.evidence.notProvided') }}</li></ul></div></template>
          <div v-if="selectedReview" class="rounded-xl bg-gray-50 p-4 text-sm dark:bg-gray-800"><p class="font-semibold">{{ tx(selectedReview.decision) }} · {{ time(selectedReview.reviewed_at) }}</p><p class="mt-2 break-all">{{ selectedReview.reference_model }}</p><p class="mt-2 whitespace-pre-wrap text-gray-500">{{ selectedReview.note }}</p><p v-if="selectedReview.reviewed_by" class="mt-2 text-xs text-gray-500">{{ tx('reviewer', { id: selectedReview.reviewed_by }) }}</p></div>
          <div v-else class="space-y-4 rounded-xl bg-gray-50 p-4 dark:bg-gray-800/60"><p class="text-xs leading-6 text-indigo-700 dark:text-indigo-300">{{ tx('approveHint') }}</p><ReferencePicker v-model="reviewTarget" :models="references" :label="tx('reference')" /><label class="block text-sm">{{ tx('note') }}<textarea v-model="reviewNote" class="input mt-2 w-full" rows="2" maxlength="2000" :placeholder="tx('noteHint')" /></label><p v-if="matchingAlias" class="text-xs leading-6 text-amber-700 dark:text-amber-300">{{ tx('exists') }} <button class="font-semibold underline" @click="edit(matchingAlias)">{{ tx('edit') }}</button></p><div class="flex flex-wrap gap-2"><button class="action primary" data-testid="approve-suggestion" :disabled="busy || loading || !validReference(reviewTarget) || !!matchingAlias || run?.status === 'running'" @click="review('approved')">{{ tx('approve') }}</button><button class="action" :disabled="busy || loading || run?.status === 'running'" @click="review('rejected')">{{ tx('reject') }}</button></div><p v-if="run?.status === 'running'" class="text-xs text-amber-700">{{ tx('waitRun') }}</p></div>
        </div>
      </article><p v-else class="self-center p-10 text-center text-sm text-gray-500">{{ tx('selectSuggestion') }}</p>
    </div>
    <div class="flex flex-wrap items-center justify-between gap-3 text-xs text-gray-500"><p>{{ tx('count', { count: total }) }}</p><div class="flex items-center gap-3"><button class="action" :disabled="page <= 1" @click="page--">{{ t('pagination.previous') }}</button><span>{{ page }} / {{ pages }}</span><button class="action" :disabled="page >= pages" @click="page++">{{ t('pagination.next') }}</button></div></div>
    <BaseDialog :show="!!draft" :title="tx(draft?.id ? 'edit' : 'add')" width="wide" @close="closeEditor">
      <form v-if="draft" id="alias-editor" class="space-y-4" @submit.prevent="save">
        <p class="rounded-xl bg-indigo-50 p-3 text-xs leading-6 text-indigo-800 dark:bg-indigo-950/30 dark:text-indigo-200">{{ tx('scopeHint') }}</p>
        <p v-if="editorError" role="alert" class="rounded-lg bg-red-50 p-3 text-sm text-red-700 dark:bg-red-950/30 dark:text-red-300">{{ editorError }}</p>
        <label class="block text-sm">{{ tx('source') }}<input v-model="draft.source_model" data-testid="alias-source" required maxlength="200" class="input mt-2 w-full" /></label>
        <ReferencePicker v-model="draft.reference_model" :models="references" :label="tx('reference')" />
        <label class="block text-sm">{{ tx('platform') }}<select v-model="draft.platform" class="input mt-2 w-full"><option value="">{{ tx('common') }}</option><option v-for="name in editorPlatforms" :key="name" :value="name">{{ name }}</option></select></label>
        <label class="block text-sm">{{ tx('note') }}<textarea v-model="draft.note" class="input mt-2 w-full" rows="3" maxlength="2000" :placeholder="tx('noteHint')" /></label>
        <label class="flex items-center gap-2 text-sm"><input v-model="draft.enabled" type="checkbox" class="h-4 w-4 accent-indigo-600" />{{ tx('enabled') }}</label>
      </form>
      <template #footer><button class="action" :disabled="busy" @click="closeEditor">{{ tx('cancel') }}</button><button class="action primary" type="submit" form="alias-editor" :disabled="busy || !draft?.source_model.trim() || !validReference(draft?.reference_model || '')">{{ tx(busy ? 'saving' : 'save') }}</button></template>
    </BaseDialog>
    <BaseDialog :show="!!deleting" :title="tx('delete')" width="narrow" @close="!busy && (deleting = null)"><p class="break-all text-sm leading-7">{{ tx('deleteHint', { model: deleting?.source_model || '' }) }}</p><template #footer><button class="action" :disabled="busy" @click="deleting = null">{{ tx('cancel') }}</button><button class="action border-red-200 bg-red-600 text-white hover:bg-red-700" :disabled="busy" @click="remove">{{ tx('confirmDelete') }}</button></template></BaseDialog>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import BaseDialog from '@/components/common/BaseDialog.vue'
import ReferencePicker from './PricingSyncReferencePicker.vue'
import { pricingSyncAPI, type PricingSyncAlias, type PricingSyncRun, type PricingSyncMatchAudit, type PricingSyncReview } from '@/api/admin/pricingSync'
const props = defineProps<{ mode: 'aliases' | 'reviews'; run: PricingSyncRun | null; platformOptions?: string[] }>()
defineEmits<{ (e: 'audit', audit: PricingSyncMatchAudit, model: string, context: string, outcome: string): void }>()
const { t } = useI18n()
const tx = (key: string, values: Record<string, string | number> = {}) => t(`admin.pricingSync.aliases.${key}`, values)
const aliases = ref<PricingSyncAlias[]>([]), references = ref<string[]>([]), reviews = ref<PricingSyncReview[]>([])
const loading = ref(false), busy = ref(false), error = ref(''), notice = ref(''), editorError = ref('')
const search = ref(''), platform = ref('all'), state = ref('all'), page = ref(1)
const draft = ref<PricingSyncAlias | null>(null), deleting = ref<PricingSyncAlias | null>(null)
const selectedKey = ref(''), reviewTarget = ref(''), reviewNote = ref('')
let generation = 0
const validReference = (name: string) => references.value.includes(name)
function message(e: unknown) { const value = e as { response?: { data?: { message?: string } }; message?: string }; return value.response?.data?.message || value.message || tx('loadError') }
async function load() {
  const request = ++generation, runID = props.run?.id
  loading.value = true; error.value = ''
  try {
    const [a, r, v] = await Promise.all([pricingSyncAPI.aliases(), pricingSyncAPI.referenceModels(), runID ? pricingSyncAPI.reviews(runID) : Promise.resolve([])])
    if (request !== generation) return
    aliases.value = a; references.value = r; reviews.value = v
  } catch (e) { if (request === generation) error.value = message(e) } finally { if (request === generation) loading.value = false }
}
watch(() => props.run?.id, () => { selectedKey.value = ''; notice.value = ''; void load() }, { immediate: true })
watch(() => props.mode, () => { state.value = 'all'; page.value = 1; notice.value = ''; void load() })
function edit(item?: PricingSyncAlias) { editorError.value = ''; draft.value = item ? { ...item } : { id: 0, platform: '', source_model: '', reference_model: '', note: '', enabled: true } }
function closeEditor() { if (!busy.value) draft.value = null }
async function save() {
  if (!draft.value || busy.value) return
  busy.value = true; editorError.value = ''
  try { const value = { ...draft.value }; if (value.id) await pricingSyncAPI.updateAlias(value.id, value); else await pricingSyncAPI.createAlias(value); draft.value = null; notice.value = tx('saved'); await load() } catch (e) { editorError.value = message(e) } finally { busy.value = false }
}
async function toggle(item: PricingSyncAlias) {
  busy.value = true; error.value = ''
  try { await pricingSyncAPI.updateAlias(item.id, { ...item, enabled: !item.enabled }); notice.value = tx('saved'); await load() } catch (e) { error.value = message(e) } finally { busy.value = false }
}
async function remove() {
  if (!deleting.value) return
  busy.value = true
  try { await pricingSyncAPI.deleteAlias(deleting.value.id); deleting.value = null; notice.value = tx('deleted'); await load() } catch (e) { deleting.value = null; error.value = message(e) } finally { busy.value = false }
}
type Suggestion = { key: string; model: string; platform: string; audit: PricingSyncMatchAudit; contexts: string[] }
const suggestions = computed(() => {
  const records = new Map<string, Suggestion>()
  function add(audit: PricingSyncMatchAudit | undefined, name: string, context: string) {
    if (!audit || audit.method !== 'ai' || audit.status === 'running') return
    const model = audit.requested_model, scope = audit.platform || name, key = `${scope}\u0000${model}`
    const existing = records.get(key)
    if (existing) { if (!existing.contexts.includes(context)) existing.contexts.push(context) }
    else records.set(key, { key, model, platform: scope, audit, contexts: [context] })
  }
  for (const detail of props.run?.details ?? []) {
    add(detail.match, detail.platform || '', detail.name)
    for (const model of detail.models ?? []) add(model.match, detail.platform || '', `${detail.group_name || ''} · ${detail.name} #${detail.account_id}`)
  }
  return [...records.values()]
})
const reviewFor = (row: Suggestion) => reviews.value.find(r => r.platform === row.platform && r.source_model === row.model)
const platforms = computed(() => [...new Set((props.mode === 'aliases' ? aliases.value : suggestions.value).map(v => v.platform).filter(Boolean))].sort())
const editorPlatforms = computed(() => [...new Set([...platforms.value, ...(props.platformOptions ?? []), ...(draft.value?.platform ? [draft.value.platform] : [])])].sort())
const filteredAliases = computed(() => aliases.value.filter(v => (platform.value === 'all' || v.platform === (platform.value === 'common' ? '' : platform.value)) && (state.value === 'all' || (state.value === 'invalid' ? !validReference(v.reference_model) : v.enabled === (state.value === 'enabled'))) && `${v.source_model} ${v.reference_model} ${v.note} ${v.created_by || ''}`.toLowerCase().includes(search.value.trim().toLowerCase())))
const filteredSuggestions = computed(() => suggestions.value.filter(v => (platform.value === 'all' || v.platform === platform.value) && (state.value === 'all' || (reviewFor(v)?.decision || 'pending') === state.value) && `${v.model} ${v.audit.reference_model || ''} ${v.contexts.join(' ')} ${v.audit.reason}`.toLowerCase().includes(search.value.trim().toLowerCase())))
const total = computed(() => props.mode === 'aliases' ? filteredAliases.value.length : filteredSuggestions.value.length)
const pages = computed(() => Math.max(1, Math.ceil(total.value / 15)))
const pagedAliases = computed(() => filteredAliases.value.slice((page.value - 1) * 15, page.value * 15))
const pagedSuggestions = computed(() => filteredSuggestions.value.slice((page.value - 1) * 15, page.value * 15))
const selected = computed(() => pagedSuggestions.value.find(v => v.key === selectedKey.value) ?? pagedSuggestions.value[0])
const selectedReview = computed(() => selected.value ? reviewFor(selected.value) : undefined)
const matchingAlias = computed(() => selected.value ? aliases.value.find(a => a.platform === selected.value!.platform && a.source_model.toLowerCase() === selected.value!.model.toLowerCase()) : undefined)
watch([search, platform, state], () => { page.value = 1 })
watch(pages, n => { page.value = Math.min(page.value, n) })
watch(() => `${props.run?.id}:${selected.value?.key || ''}`, () => { reviewTarget.value = selected.value?.audit.reference_model || ''; reviewNote.value = ''; notice.value = '' })
const stats = computed(() => props.mode === 'aliases' ? [{ label: 'total', value: aliases.value.length }, { label: 'enabled', value: aliases.value.filter(a => a.enabled).length }, { label: 'invalid', value: aliases.value.filter(a => !validReference(a.reference_model)).length }] : [{ label: 'pending', value: suggestions.value.filter(a => !reviewFor(a)).length }, { label: 'approved', value: reviews.value.filter(a => a.decision === 'approved').length }, { label: 'rejected', value: reviews.value.filter(a => a.decision === 'rejected').length }])
async function review(decision: 'approved' | 'rejected') {
  if (!selected.value || !props.run || busy.value) return
  busy.value = true; error.value = ''; notice.value = ''
  const runID = props.run.id, row = selected.value
  try { await pricingSyncAPI.review(runID, { platform: row.platform, source_model: row.model, reference_model: reviewTarget.value, decision, note: reviewNote.value }); if (props.run?.id === runID) { await load(); notice.value = tx(decision === 'approved' ? 'approvedNotice' : 'rejectedNotice') } } catch (e) { error.value = message(e) } finally { busy.value = false }
}
function time(value?: string) { return value ? new Date(value).toLocaleString() : '—' }
</script>

<style scoped>
.action { @apply inline-flex min-h-9 items-center justify-center rounded-lg border border-gray-200 px-3 py-2 text-xs font-semibold transition-colors hover:bg-gray-50 disabled:cursor-not-allowed disabled:opacity-40 dark:border-gray-700 dark:hover:bg-gray-800; }
.primary { @apply border-indigo-600 bg-indigo-600 text-white hover:bg-indigo-700 dark:border-indigo-500 dark:bg-indigo-600 dark:hover:bg-indigo-700; }
.badge { @apply inline-block whitespace-nowrap rounded-md px-2 py-1 text-xs font-medium; }
.good { @apply bg-emerald-50 text-emerald-700 dark:bg-emerald-950/40 dark:text-emerald-300; }
.attention { @apply bg-amber-50 text-amber-700 dark:bg-amber-950/40 dark:text-amber-300; }
</style>

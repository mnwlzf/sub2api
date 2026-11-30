<template>
  <AppLayout>
    <div class="mx-auto max-w-7xl space-y-6 p-4 sm:p-6">
      <section class="sync-card">
        <div class="flex flex-wrap items-start justify-between gap-4">
          <div>
            <div class="flex items-center gap-3">
              <h1 class="text-2xl font-bold">{{ t('admin.pricingSync.title') }}</h1>
              <span class="sync-badge" :class="savedConfig.enabled ? 'sync-good' : 'sync-muted'">{{ t(`admin.pricingSync.${savedConfig.enabled ? 'enabled' : 'disabled'}`) }}</span>
            </div>
            <p class="mt-2 max-w-3xl text-sm leading-6 text-gray-500">{{ t('admin.pricingSync.intro') }}</p>
          </div>
          <div class="flex flex-wrap gap-2">
            <button class="btn-secondary" :disabled="busy || isRunning || dirty" @click="launch(true)">{{ t('admin.pricingSync.preview') }}</button>
            <button v-if="isRunning" class="btn-secondary" :disabled="busy" @click="stopRun">{{ t('admin.pricingSync.stop') }}</button>
            <button v-else class="btn-primary" :disabled="busy || !savedConfig.enabled || dirty" @click="launch(false)">{{ t('admin.pricingSync.runNow') }}</button>
            <button class="btn-secondary" :disabled="busy" @click="refresh">{{ t('admin.pricingSync.refresh') }}</button>
          </div>
        </div>
        <p class="mt-4 rounded-xl bg-amber-50 p-4 text-sm leading-6 text-amber-800 dark:bg-amber-950/30 dark:text-amber-200">{{ t('admin.pricingSync.sourceNote') }}</p>
        <p v-if="error" role="alert" class="mt-3 rounded-lg bg-red-50 p-3 text-sm text-red-700 dark:bg-red-950/30 dark:text-red-300">{{ error }}</p>
        <p v-if="dirty" class="mt-3 text-sm text-amber-700 dark:text-amber-300">{{ t('admin.pricingSync.unsaved') }}</p>
        <div class="mt-5 grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
          <div class="sync-stat"><span>{{ t('admin.pricingSync.nextRun') }}</span><strong>{{ savedConfig.enabled ? formatTime(savedConfig.next_run_at) : t('admin.pricingSync.notScheduled') }}</strong></div>
          <div class="sync-stat"><span>{{ t('admin.pricingSync.lastResult') }}</span><strong>{{ activeRun ? statusText(activeRun.status) : t('admin.pricingSync.noRuns') }}</strong></div>
          <div class="sync-stat"><span>{{ t('admin.pricingSync.catalog') }}</span><strong>{{ activeRun?.catalog?.model_count ?? '—' }} {{ t('admin.pricingSync.models') }}</strong></div>
          <div class="sync-stat"><span>{{ t('admin.pricingSync.catalogTime') }}</span><strong>{{ formatTime(String(activeRun?.catalog?.last_updated ?? '')) }}</strong></div>
        </div>
      </section>

      <section class="sync-card">
        <div class="flex items-start justify-between gap-3">
          <div><h2 class="text-lg font-bold">{{ t('admin.pricingSync.settings') }}</h2><p class="mt-1 text-sm text-gray-500">{{ t('admin.pricingSync.settingsHint') }}</p></div>
          <button class="btn-primary" :disabled="busy" @click="saveSettings">{{ t('admin.pricingSync.save') }}</button>
        </div>
        <div class="mt-5 grid gap-5 md:grid-cols-2 xl:grid-cols-4">
          <label class="flex items-center justify-between gap-4 rounded-xl border border-gray-200 p-4 dark:border-gray-700"><span><span class="block font-medium">{{ t('admin.pricingSync.enableLabel') }}</span><span class="mt-1 block text-xs text-gray-500">{{ t('admin.pricingSync.enableHint') }}</span></span><input v-model="form.enabled" data-testid="sync-enabled" type="checkbox" class="h-5 w-5 accent-blue-600" /></label>
          <label class="space-y-2"><span class="block text-sm font-medium">{{ t('admin.pricingSync.interval') }}</span><div class="flex gap-2"><input v-model.number="intervalValue" aria-label="Interval" type="number" min="1" class="input w-28" /><select v-model="intervalUnit" aria-label="Interval unit" class="input flex-1"><option value="minutes">{{ t('admin.pricingSync.minutes') }}</option><option value="hours">{{ t('admin.pricingSync.hours') }}</option><option value="days">{{ t('admin.pricingSync.days') }}</option></select></div></label>
          <label class="space-y-2"><span class="block text-sm font-medium">{{ t('admin.pricingSync.scope') }}</span><select v-model="scope" class="input w-full"><option value="all">{{ t('admin.pricingSync.allGroups') }}</option><option value="selected">{{ t('admin.pricingSync.selectedGroups') }}</option></select></label>
          <div class="space-y-3"><label class="flex items-center gap-2 text-sm"><input v-model="form.auto_create" type="checkbox" class="h-4 w-4 accent-blue-600" />{{ t('admin.pricingSync.autoCreate') }}</label><label class="flex items-center gap-2 text-sm"><input v-model="form.update_existing" type="checkbox" class="h-4 w-4 accent-blue-600" />{{ t('admin.pricingSync.updateManaged') }}</label><label class="flex items-center gap-2 text-sm"><input v-model="form.adopt_existing" type="checkbox" class="h-4 w-4 accent-blue-600" />{{ t('admin.pricingSync.adoptExisting') }}</label></div>
        </div>
        <div v-if="scope === 'selected'" class="mt-4 flex flex-wrap gap-2"><button v-for="group in groups" :key="group.id" class="rounded-full border px-3 py-1 text-sm" :aria-pressed="form.group_ids.includes(group.id)" :class="form.group_ids.includes(group.id) ? 'border-blue-500 bg-blue-50 text-blue-700 dark:bg-blue-950/30 dark:text-blue-200' : 'border-gray-300 dark:border-gray-700'" @click="toggleGroup(group.id)">{{ group.name }}</button></div>
        <div class="mt-5 grid gap-4 lg:grid-cols-2">
          <div class="rounded-xl border border-gray-200 p-4 dark:border-gray-700"><div class="flex items-center justify-between gap-3"><strong>{{ t('admin.pricingSync.limitTitle') }}</strong><span class="sync-badge sync-good">{{ t('admin.pricingSync.limitAuto') }}</span></div><p class="mt-2 text-sm leading-6 text-gray-500">{{ t('admin.pricingSync.limitHint') }}</p></div>
          <label class="space-y-2 rounded-xl border border-gray-200 p-4 dark:border-gray-700"><span class="block font-medium">{{ t('admin.pricingSync.lockedModels') }}</span><textarea v-model="lockedText" class="input min-h-20 w-full" :placeholder="t('admin.pricingSync.lockedPlaceholder')" /><span class="block text-xs leading-5 text-gray-500">{{ t('admin.pricingSync.lockedHint') }}</span></label>
        </div>
        <p class="mt-4 text-xs leading-6 text-gray-500">{{ t('admin.pricingSync.safetyHint') }}</p>
      </section>

      <section class="sync-card">
        <button v-if="isRunning && selectedRun?.id !== runningRun?.id" class="mb-4 w-full rounded-xl bg-blue-50 p-3 text-left text-sm text-blue-800 dark:bg-blue-950/30 dark:text-blue-200" @click="selectRun(runningRun!.id)">{{ t('admin.pricingSync.showLive') }}</button>
        <div class="flex flex-wrap items-center justify-between gap-3"><h2 class="text-lg font-bold">{{ t('admin.pricingSync.execution') }}</h2><span v-if="selectedRun" class="sync-badge" :class="badgeClass(selectedRun.status)">{{ selectedRun.preview ? t('admin.pricingSync.previewLabel') + ' · ' : '' }}{{ statusText(selectedRun.status) }}</span></div>
        <div v-if="!selectedRun" class="py-12 text-center text-gray-500"><p>{{ t('admin.pricingSync.empty') }}</p><p class="mt-2 text-sm">{{ t('admin.pricingSync.emptyHint') }}</p></div>
        <template v-else>
          <div class="mt-4 flex flex-wrap items-center justify-between gap-3 text-sm"><strong>{{ selectedRun.status === 'running' ? selectedRun.current : statusText(selectedRun.status) }}</strong><span class="text-gray-500">{{ t('admin.pricingSync.progress', { done: selectedRun.groups_done, total: selectedRun.groups_total }) }} · {{ t('admin.pricingSync.accountProgress', { done: selectedRun.accounts_done, total: selectedRun.accounts_total }) }} · {{ elapsed(selectedRun) }}</span></div>
          <div class="mt-4 grid gap-3 sm:grid-cols-2 lg:grid-cols-3"><div v-for="(step, index) in selectedRun.steps" :key="step.key" class="rounded-xl border p-4" :class="step.status === 'running' ? 'border-blue-400 bg-blue-50 dark:bg-blue-950/20' : 'border-gray-200 dark:border-gray-700'"><div class="flex items-center gap-2"><span class="h-2.5 w-2.5 shrink-0 rounded-full" :class="dotClass(step.status)"></span><span class="text-sm font-semibold">{{ index + 1 }}. {{ t(`admin.pricingSync.steps.${step.key}`) }}</span><span class="ml-auto text-xs text-gray-500">{{ statusText(step.status) }}</span></div><p class="mt-2 text-xs leading-5 text-gray-500">{{ step.message || t('admin.pricingSync.waiting') }}</p></div></div>
          <p v-if="selectedRun.preview" class="mt-4 rounded-lg bg-blue-50 p-3 text-sm text-blue-800 dark:bg-blue-950/30 dark:text-blue-200">{{ t('admin.pricingSync.previewHint') }}</p>
          <div class="mt-4 flex flex-wrap gap-5 text-sm"><span>{{ t('admin.pricingSync.summaryCreated', { count: selectedRun.created }) }}</span><span>{{ t('admin.pricingSync.summaryAdded', { count: selectedRun.added }) }}</span><span>{{ t('admin.pricingSync.summaryUpdated', { count: selectedRun.updated }) }}</span><span>{{ t('admin.pricingSync.summaryWarnings', { count: selectedRun.warnings }) }}</span></div>
          <div class="mt-5 flex flex-wrap items-center justify-between gap-3"><select v-model="detailFilter" aria-label="Detail filter" class="input w-44"><option value="all">{{ t('admin.pricingSync.allDetails') }}</option><option value="account">{{ t('admin.pricingSync.accounts') }}</option><option value="model">{{ t('admin.pricingSync.modelChanges') }}</option><option value="issues">{{ t('admin.pricingSync.issues') }}</option></select><input v-model="search" class="input w-64" :placeholder="t('admin.pricingSync.search')" /></div>
          <div class="mt-3 max-h-[34rem] overflow-auto rounded-xl border border-gray-200 dark:border-gray-700">
            <table class="w-full text-left text-sm"><thead class="sticky top-0 bg-gray-50 text-xs text-gray-500 dark:bg-gray-800"><tr><th class="px-4 py-3">{{ t('admin.pricingSync.object') }}</th><th class="px-4 py-3">{{ t('admin.pricingSync.source') }}</th><th class="px-4 py-3">{{ t('admin.pricingSync.result') }}</th><th class="px-4 py-3">{{ t('admin.pricingSync.detail') }}</th></tr></thead><tbody class="divide-y divide-gray-100 dark:divide-gray-800"><tr v-for="(item, index) in filteredDetails" :key="index"><td class="px-4 py-3 align-top"><div class="font-medium">{{ item.model || item.name || '—' }}</div><div class="mt-1 text-xs text-gray-500">{{ item.platform }} {{ item.connection_type ? t(`admin.pricingSync.connections.${item.connection_type}`) : item.account_type }} {{ item.model ? ' · ' + item.name : '' }}</div></td><td class="px-4 py-3 align-top"><div>{{ sourceText(item.source) }}</div><div v-if="item.price_model && item.price_model !== item.model" class="mt-1 text-xs text-gray-500">{{ item.price_model }}</div></td><td class="px-4 py-3 align-top"><span class="sync-badge whitespace-nowrap" :class="badgeClass(item.status)">{{ statusText(item.status) }}</span></td><td class="max-w-xl px-4 py-3 align-top"><p class="leading-5">{{ item.message }}</p><details v-if="item.after" class="mt-2 text-xs"><summary class="cursor-pointer text-blue-600 dark:text-blue-300">{{ t('admin.pricingSync.priceDetails') }}</summary><div class="mt-2 space-y-1 rounded-lg bg-gray-50 p-3 dark:bg-gray-800"><div v-for="field in priceFields" :key="field">{{ priceLabel(field) }}: {{ displayPrice(item.before?.[field], field, item.before?.billing_mode) }} → {{ displayPrice(item.after[field], field, item.after.billing_mode) }}</div><div v-for="(tier, tierIndex) in (item.after.intervals as Record<string, unknown>[] | undefined)" :key="tierIndex">{{ String(tier.tier_label || t('admin.pricingSync.tier', { index: tierIndex + 1 })) }}: {{ displayPrice(tier.input_price, 'input_price') }} / {{ displayPrice(tier.output_price, 'output_price') }} / {{ displayPrice(tier.per_request_price, 'per_request_price', item.after.billing_mode) }}</div></div></details></td></tr><tr v-if="!filteredDetails.length"><td colspan="4" class="p-8 text-center text-gray-500">{{ t('admin.pricingSync.noDetails') }}</td></tr></tbody></table>
          </div>
        </template>
      </section>

      <section class="sync-card"><h2 class="text-lg font-bold">{{ t('admin.pricingSync.history') }}</h2><p class="mt-1 text-xs text-gray-500">{{ t('admin.pricingSync.historyHint') }}</p><div class="mt-4 overflow-auto"><table class="w-full text-left text-sm"><thead class="text-xs text-gray-500"><tr><th class="p-3">{{ t('admin.pricingSync.time') }}</th><th class="p-3">{{ t('admin.pricingSync.trigger') }}</th><th class="p-3">{{ t('admin.pricingSync.result') }}</th><th class="p-3">{{ t('admin.pricingSync.changes') }}</th><th class="p-3">{{ t('admin.pricingSync.actions') }}</th></tr></thead><tbody class="divide-y divide-gray-100 dark:divide-gray-800"><tr v-for="run in runs" :key="run.id" :class="run.id === selectedRun?.id ? 'bg-blue-50/60 dark:bg-blue-950/20' : ''"><td class="p-3 whitespace-nowrap">{{ formatTime(run.started_at) }}<span class="mt-1 block text-xs text-gray-500">{{ elapsed(run) }}</span></td><td class="p-3">{{ t(`admin.pricingSync.triggers.${run.trigger}`) }}</td><td class="p-3"><span class="sync-badge whitespace-nowrap" :class="badgeClass(run.status)">{{ statusText(run.status) }}</span></td><td class="p-3">+{{ run.added }} / ↻{{ run.updated }} · {{ t('admin.pricingSync.summaryWarnings', { count: run.warnings }) }}</td><td class="p-3"><button class="text-blue-600 hover:underline dark:text-blue-300" @click="selectRun(run.id)">{{ t('admin.pricingSync.view') }}</button><button v-if="run.status !== 'running' && run.warnings > 0 && savedConfig.enabled" class="ml-3 text-blue-600 hover:underline dark:text-blue-300" :disabled="busy || isRunning || dirty" @click="launch(false)">{{ t('admin.pricingSync.resync') }}</button></td></tr><tr v-if="!runs.length"><td colspan="5" class="p-8 text-center text-gray-500">{{ t('admin.pricingSync.noRuns') }}</td></tr></tbody></table></div></section>
    </div>
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import AppLayout from '@/components/layout/AppLayout.vue'
import { useAppStore } from '@/stores/app'
import { getAll } from '@/api/admin/groups'
import { pricingSyncAPI, type PricingSyncConfig, type PricingSyncRun } from '@/api/admin/pricingSync'

const { t } = useI18n()
const appStore = useAppStore()
const defaults: PricingSyncConfig = { enabled: false, interval_minutes: 360, group_ids: [], auto_create: true, update_existing: true, adopt_existing: false, locked_models: [], revision: 0, next_run_at: null }
const savedConfig = ref<PricingSyncConfig>({ ...defaults })
const form = ref<PricingSyncConfig>({ ...defaults })
const intervalValue = ref(6)
const intervalUnit = ref('hours')
const scope = ref('all')
const lockedText = ref('')
const groups = ref<{ id: number; name: string }[]>([])
const runs = ref<PricingSyncRun[]>([])
const selectedRun = ref<PricingSyncRun | null>(null)
const activeRun = computed(() => runs.value[0])
const runningRun = computed(() => runs.value.find(run => run.status === 'running'))
const isRunning = computed(() => Boolean(runningRun.value))
const busy = ref(false)
const error = ref('')
const search = ref('')
const detailFilter = ref('all')
const clock = ref(Date.now())
let timer: ReturnType<typeof setInterval> | undefined
let polling = false
let disposed = false
const minutes = computed(() => intervalValue.value * (intervalUnit.value === 'days' ? 1440 : intervalUnit.value === 'hours' ? 60 : 1))
const payload = computed<PricingSyncConfig>(() => ({ ...form.value, interval_minutes: minutes.value, group_ids: scope.value === 'all' ? [] : form.value.group_ids, locked_models: [...new Set(lockedText.value.split(/[\n,，]/).map(v => v.trim()).filter(Boolean))] }))
const dirty = computed(() => JSON.stringify({ ...payload.value, next_run_at: null }) !== JSON.stringify({ ...savedConfig.value, next_run_at: null }))
const filteredDetails = computed(() => (selectedRun.value?.details ?? []).filter(d => (detailFilter.value === 'all' || d.kind === detailFilter.value || (detailFilter.value === 'issues' && ['warning', 'failed', 'skipped'].includes(d.status))) && `${d.name} ${d.model ?? ''} ${d.platform ?? ''} ${d.message}`.toLowerCase().includes(search.value.toLowerCase())))
const priceFields = ['input_price', 'output_price', 'cache_write_price', 'cache_write_1h_price', 'cache_write_12h_price', 'cache_read_price', 'image_input_price', 'image_output_price', 'per_request_price']
function hydrate(c: PricingSyncConfig) { savedConfig.value = JSON.parse(JSON.stringify(c)); form.value = JSON.parse(JSON.stringify(c)); scope.value = c.group_ids.length ? 'selected' : 'all'; lockedText.value = c.locked_models.join('\n'); intervalUnit.value = c.interval_minutes % 1440 === 0 ? 'days' : c.interval_minutes % 60 === 0 ? 'hours' : 'minutes'; intervalValue.value = c.interval_minutes / (intervalUnit.value === 'days' ? 1440 : intervalUnit.value === 'hours' ? 60 : 1) }
function showError(e: unknown) { const response = e as { response?: { data?: { message?: string } }; message?: string }; error.value = response.response?.data?.message || response.message || t('admin.pricingSync.loadError') }
async function refresh() { if (polling || disposed) return; polling = true; try { const [c, history] = await Promise.all([pricingSyncAPI.getConfig(), pricingSyncAPI.listRuns()]); if (disposed) return; if (!dirty.value) hydrate(c); else savedConfig.value = c; runs.value = history; const id = selectedRun.value?.id ?? history[0]?.id; if (id) selectedRun.value = await pricingSyncAPI.getRun(id); error.value = '' } catch (e) { showError(e) } finally { polling = false } }
async function saveSettings() { if (!Number.isInteger(minutes.value) || minutes.value < 1 || minutes.value > 525600) { error.value = t('admin.pricingSync.invalidInterval'); return } if (scope.value === 'selected' && !form.value.group_ids.length) { error.value = t('admin.pricingSync.selectGroup'); return } busy.value = true; try { hydrate(await pricingSyncAPI.saveConfig(payload.value)); appStore.showSuccess(t('admin.pricingSync.saved')); error.value = ''; await refresh() } catch (e) { showError(e) } finally { busy.value = false } }
async function launch(preview: boolean) { busy.value = true; try { const run = preview ? await pricingSyncAPI.preview() : await pricingSyncAPI.run(); selectedRun.value = run; await refresh() } catch (e) { showError(e) } finally { busy.value = false } }
async function stopRun() { const run = runs.value.find(r => r.status === 'running'); if (!run) return; busy.value = true; try { await pricingSyncAPI.cancel(run.id); appStore.showSuccess(t('admin.pricingSync.stopRequested')); await refresh() } catch (e) { showError(e) } finally { busy.value = false } }
async function selectRun(id: number) { try { selectedRun.value = await pricingSyncAPI.getRun(id) } catch (e) { showError(e) } }
function toggleGroup(id: number) { form.value.group_ids = form.value.group_ids.includes(id) ? form.value.group_ids.filter(v => v !== id) : [...form.value.group_ids, id] }
function formatTime(value?: string | null) { if (!value || Number.isNaN(Date.parse(value)) || new Date(value).getFullYear() < 2000) return '—'; return new Date(value).toLocaleString() }
function elapsed(run: PricingSyncRun) { const seconds = Math.max(0, Math.floor(((run.finished_at ? Date.parse(run.finished_at) : clock.value) - Date.parse(run.started_at)) / 1000)); return `${Math.floor(seconds / 60)}m ${seconds % 60}s` }
function statusText(value: string) { return t(`admin.pricingSync.status.${value}`) }
function sourceText(value?: string) { return value ? t(`admin.pricingSync.sources.${value}`) : '—' }
function badgeClass(value: string) { if (['completed', 'success', 'added', 'updated', 'unchanged'].includes(value)) return 'sync-good'; if (['failed', 'interrupted', 'warning', 'completed_with_warnings'].includes(value)) return 'sync-warn'; if (['running', 'preview'].includes(value)) return 'sync-blue'; return 'sync-muted' }
function dotClass(value: string) { if (value === 'success') return 'bg-emerald-500'; if (value === 'running') return 'animate-pulse bg-blue-500'; if (['failed', 'interrupted'].includes(value)) return 'bg-red-500'; return 'bg-gray-300 dark:bg-gray-600' }
function priceLabel(field: string) { return t(`admin.pricingSync.priceFields.${field}`) }
function displayPrice(value: unknown, field: string, billingMode?: unknown) { if (field === 'per_request_price' && typeof value === 'number') return `$${value}/${billingMode === 'video' ? t('admin.pricingSync.perSecond') : billingMode === 'image' ? t('admin.pricingSync.perImage') : t('admin.pricingSync.perRequest')}`; if (typeof value === 'number') return value === 0 ? '$0' : `$${Number((value * 1000000).toPrecision(8))}/1M`; return '—' }
onMounted(async () => { try { groups.value = await getAll() } catch (e) { showError(e) } await refresh(); timer = setInterval(() => { clock.value = Date.now(); void refresh() }, 4000) })
onUnmounted(() => { disposed = true; if (timer) clearInterval(timer) })
</script>

<style scoped>
.sync-card { @apply rounded-2xl border border-gray-200 bg-white p-5 text-gray-900 shadow-sm dark:border-gray-800 dark:bg-gray-900 dark:text-gray-100 sm:p-6; }
.sync-badge { @apply inline-flex rounded-full px-2.5 py-1 text-xs font-medium; }
.sync-good { @apply bg-emerald-50 text-emerald-700 dark:bg-emerald-950/40 dark:text-emerald-300; }
.sync-warn { @apply bg-amber-50 text-amber-800 dark:bg-amber-950/40 dark:text-amber-200; }
.sync-blue { @apply bg-blue-50 text-blue-700 dark:bg-blue-950/40 dark:text-blue-200; }
.sync-muted { @apply bg-gray-100 text-gray-600 dark:bg-gray-800 dark:text-gray-300; }
.sync-stat { @apply rounded-xl bg-gray-50 p-4 dark:bg-gray-800/70; }
.sync-stat span { @apply block text-xs text-gray-500; }
.sync-stat strong { @apply mt-1 block text-sm; }
</style>

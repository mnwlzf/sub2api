<template>
  <div class="ps-inspector" data-testid="diagnostic-list">
    <div class="ps-split">
      <aside class="ps-index" :class="{ 'hidden lg:block': mobileDetail }" :aria-label="t('admin.pricingSync.inspection.accountIndex')">
        <div class="ps-toolbar"><h3 class="ps-heading">{{ t('admin.pricingSync.inspection.accountIndex') }}</h3><span class="ps-muted">{{ rows.length }}</span></div>
        <div class="ps-list">
          <button v-for="row in rows" :key="row.key" type="button" class="ps-list-item" :aria-pressed="selected?.key === row.key" data-testid="diagnostic-select" @click="selectAccount(row.key)">
            <div class="flex items-center justify-between gap-2"><span class="truncate text-sm font-semibold">{{ row.account.name }}</span><span class="ps-pill shrink-0" :class="tone(row.account.status)">{{ statusText(row.account.status) }}</span></div>
            <p class="ps-muted mt-1 truncate">#{{ row.account.account_id || '—' }} · {{ row.account.group_name || t('admin.pricingSync.unknownGroup') }}</p>
            <div class="mt-2 flex flex-wrap items-center gap-2"><span class="ps-pill ps-neutral">{{ row.account.platform || '—' }}</span><span class="ps-muted">{{ t('admin.pricingSync.modelReadyCount', { count: countReady(row.account.models) }) }} / {{ row.account.models?.length ?? 0 }}</span><span v-if="row.models.length !== (row.account.models?.length ?? 0)" class="ps-pill ps-info">{{ t('admin.pricingSync.inspection.hits', { count: row.models.length }) }}</span></div>
          </button>
          <div v-if="!rows.length" class="ps-empty"><p>{{ t('admin.pricingSync.noAccountsForFilter') }}</p><p class="ps-muted">{{ t('admin.pricingSync.inspection.adjustFilters') }}</p></div>
        </div>
        <slot name="pagination" />
      </aside>
      <article v-if="selected" class="ps-detail" :class="{ 'hidden lg:block': !mobileDetail }" :aria-label="t('admin.pricingSync.inspection.accountDetail')">
        <header class="ps-detail-head">
          <button class="ps-button lg:hidden" @click="mobileDetail = false">← {{ t('admin.pricingSync.inspection.backAccounts') }}</button>
          <div class="flex flex-wrap items-start justify-between gap-3"><div class="min-w-0"><h3 class="break-all text-lg font-bold">{{ selected.account.name }}</h3><p class="ps-muted mt-1">#{{ selected.account.account_id || '—' }} · {{ selected.account.group_name || t('admin.pricingSync.unknownGroup') }} · {{ selected.account.platform || '—' }}</p></div><span class="ps-pill ps-neutral">{{ selected.account.connection_type ? t(`admin.pricingSync.connections.${selected.account.connection_type}`) : selected.account.account_type || '—' }}</span></div>
          <div class="ps-notice" :class="{ '!bg-amber-50 !text-amber-800 dark:!bg-amber-950/30 dark:!text-amber-200': ['skipped', 'failed', 'not_in_run'].includes(selected.account.status) }"><span class="font-semibold">{{ statusText(selected.account.status) }} · </span>{{ selected.account.message }}</div>
        </header>
        <div ref="detailBody" class="ps-detail-body" data-testid="account-detail-body">
          <section :aria-label="t('admin.pricingSync.inspection.modelFlow')">
            <div class="mb-3 flex flex-wrap items-center justify-between gap-2"><h4 class="ps-heading">{{ t('admin.pricingSync.inspection.modelFlow') }}</h4><span class="ps-muted">{{ t('admin.pricingSync.inspection.recordedModels', { count: selected.account.models?.length ?? 0 }) }}</span></div>
            <div class="grid grid-cols-3 gap-2"><div v-for="stat in modelStats" :key="stat.label" class="rounded-xl bg-gray-50 p-3 dark:bg-gray-800/60"><p class="ps-muted">{{ t(`admin.pricingSync.inspection.${stat.label}`) }}</p><p class="mt-1 text-xl font-semibold tabular-nums" :class="stat.color">{{ stat.value }}</p></div></div>
            <div v-if="selected.account.models?.length" class="mt-3 flex h-1.5 overflow-hidden rounded-full bg-gray-100 dark:bg-gray-800" aria-hidden="true"><span v-for="stat in modelStats" :key="stat.label" :class="stat.bar" :style="{ width: `${stat.value / selected.account.models.length * 100}%` }" /></div>
            <p class="ps-muted mt-3">{{ t('admin.pricingSync.inspection.discoverySource') }}：{{ selected.account.source ? t(`admin.pricingSync.sources.${selected.account.source}`) : t('admin.pricingSync.notFetched') }}</p>
          </section>
          <div class="flex flex-wrap items-center justify-between gap-2 border-t border-gray-100 pt-4 dark:border-gray-800"><h4 class="ps-heading">{{ t('admin.pricingSync.inspection.modelInventory') }} <span class="ml-1 font-normal text-gray-400">{{ selected.models.length }}</span></h4><span class="ps-muted">{{ t('admin.pricingSync.inspection.selectModel') }}</span></div>
          <div v-if="!selected.models.length" class="ps-notice">{{ selected.account.status === 'not_in_run' ? t('admin.pricingSync.noAccountFlow') : selected.account.status === 'skipped' ? t('admin.pricingSync.inspection.skippedNoModels') : !selected.account.models ? t('admin.pricingSync.diagnosticsUnavailable') : t('admin.pricingSync.noModelsForFilter') }}</div>
          <div v-else class="grid items-start gap-3 xl:grid-cols-[minmax(0,0.85fr)_minmax(0,1.15fr)]">
            <div class="min-w-0 space-y-2"><div class="overflow-hidden rounded-xl border border-gray-200 dark:border-gray-700">
              <button v-for="model in pageModels" :key="model.model" class="flex w-full items-start justify-between gap-3 border-b border-gray-100 px-3 py-3 text-left last:border-0 hover:bg-gray-50 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-blue-500 dark:border-gray-800 dark:hover:bg-gray-800/60" :class="{ 'bg-blue-50/70 dark:bg-blue-950/20': selectedModel?.model === model.model }" :aria-pressed="selectedModel?.model === model.model" data-testid="diagnostic-model" @click="modelKey = model.model">
                <span class="min-w-0"><code class="break-all text-xs font-semibold">{{ model.model }}</code><span class="ps-muted mt-1 block">{{ t(`admin.pricingSync.modelOrigins.${model.origin}`) }}</span><span class="mt-1 block truncate text-xs leading-5 text-gray-600 dark:text-gray-300" :title="model.reason">{{ model.reason }}</span></span><span class="ps-pill shrink-0" :class="tone(model.status)">{{ statusText(model.status) }}</span>
              </button>
            </div>
            <div v-if="modelPages > 1" class="mt-2 flex items-center justify-end gap-3"><button class="ps-button" :disabled="modelPage === 1" @click="modelPage--">{{ t('pagination.previous') }}</button><span class="ps-muted">{{ modelPage }} / {{ modelPages }}</span><button class="ps-button" :disabled="modelPage >= modelPages" @click="modelPage++">{{ t('pagination.next') }}</button></div>
            </div>
          <section v-if="selectedModel" class="space-y-3 rounded-xl border border-blue-200 bg-blue-50/20 p-4 dark:border-blue-900 dark:bg-blue-950/10" data-testid="diagnostic-model-detail">
            <div><p class="ps-label">{{ t('admin.pricingSync.inspection.modelConclusion') }}</p><code class="mt-1 block break-all text-sm font-semibold">{{ selectedModel.model }}</code><p class="mt-2 text-sm leading-6">{{ selectedModel.reason }}</p></div>
            <div class="grid gap-2">
              <div class="ps-step"><p class="ps-label">1 · {{ t('admin.pricingSync.inspection.range') }}</p><p class="mt-2 text-xs leading-5">{{ selectedModel.range_action ? t(`admin.pricingSync.range.${selectedModel.range_action}`) : t('admin.pricingSync.inspection.notRecorded') }}</p><code v-if="selectedModel.price_model" class="mt-1 block break-all text-[11px] text-gray-500">→ {{ selectedModel.price_model }}</code></div>
              <div class="ps-step"><p class="ps-label">2 · {{ t('admin.pricingSync.inspection.priceMatch') }}</p><p class="mt-2 text-xs leading-5">{{ selectedModel.match ? t(`admin.pricingSync.audit.${selectedModel.match.method}`) : t('admin.pricingSync.inspection.noMatchRecord') }}</p><code v-if="selectedModel.match?.reference_model" class="mt-1 block break-all text-[11px] text-gray-500">→ {{ selectedModel.match.reference_model }}</code></div>
              <div class="ps-step"><p class="ps-label">3 · {{ t('admin.pricingSync.probeTitle') }}</p><p class="mt-2 text-xs leading-5">{{ selectedModel.probe_status ? t(`admin.pricingSync.probe.${selectedModel.probe_status}`) : t('admin.pricingSync.inspection.noProbeRecord') }}</p><p v-if="selectedModel.probe_reason" class="ps-muted mt-1">{{ selectedModel.probe_reason }}</p></div>
            </div>
            <button v-if="selectedModel.match" class="ps-button ps-primary" data-testid="model-audit" @click="$emit('audit', selectedModel.match, selectedModel.model, `${selected.account.name} #${selected.account.account_id} · ${selected.account.group_name || ''}`, `${statusText(selectedModel.status)} · ${selectedModel.reason}`)">{{ t('admin.pricingSync.inspection.openTrace') }} →</button>
          </section>
          </div>
          <p class="ps-muted">{{ t('admin.pricingSync.inspection.adoptionHint') }}</p>
        </div>
      </article>
      <div v-else class="ps-empty"><p>{{ t('admin.pricingSync.inspection.noAccountSelected') }}</p><p class="ps-muted">{{ t('admin.pricingSync.inspection.adjustFilters') }}</p></div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import type { PricingSyncDetail, PricingSyncModelDiagnostic, PricingSyncMatchAudit } from '@/api/admin/pricingSync'
const props = defineProps<{ rows: { key: string; account: PricingSyncDetail; models: PricingSyncModelDiagnostic[] }[]; runId?: number }>()
defineEmits<{ (e: 'audit', audit: PricingSyncMatchAudit, model: string, context: string, outcome: string): void }>()
const { t } = useI18n()
const selectedKey = ref(''), modelKey = ref(''), modelPage = ref(1), mobileDetail = ref(false)
const detailBody = ref<HTMLElement | null>(null)
const selected = computed(() => props.rows.find(r => r.key === selectedKey.value) ?? props.rows[0])
const modelPages = computed(() => Math.max(1, Math.ceil((selected.value?.models.length ?? 0) / 5)))
const pageModels = computed(() => selected.value?.models.slice((modelPage.value - 1) * 5, modelPage.value * 5) ?? [])
const selectedModel = computed(() => pageModels.value.find(m => m.model === modelKey.value) ?? pageModels.value[0])
const modelStats = computed(() => {
  const models = selected.value?.account.models ?? [], ready = countReady(models), missing = models.filter(m => m.status === 'no_price').length
  return [{ label: 'adopted', value: ready, color: 'text-emerald-600 dark:text-emerald-300', bar: 'bg-emerald-500' }, { label: 'missingPrice', value: missing, color: 'text-amber-600 dark:text-amber-300', bar: 'bg-amber-400' }, { label: 'otherResults', value: models.length - ready - missing, color: 'text-gray-600 dark:text-gray-300', bar: 'bg-slate-400' }]
})
function countReady(models?: PricingSyncModelDiagnostic[]) { return models?.filter(m => ['ready', 'preview', 'unchanged'].includes(m.status)).length ?? 0 }
function statusText(status: string) { return t(status === 'not_in_run' ? 'admin.pricingSync.filterNoFlow' : `admin.pricingSync.status.${status}`) }
function tone(status: string) { return ['ready', 'success', 'matched', 'unchanged'].includes(status) ? 'ps-good' : ['preview', 'checking', 'running'].includes(status) ? 'ps-info' : status === 'not_in_run' ? 'ps-neutral' : 'ps-warn' }
function selectAccount(key: string) { selectedKey.value = key; mobileDetail.value = true }
watch(() => selected.value?.key, () => { modelPage.value = 1; modelKey.value = ''; if (detailBody.value) detailBody.value.scrollTop = 0 })
watch(modelPages, pages => { modelPage.value = Math.min(modelPage.value, pages) })
watch(() => props.runId, () => { selectedKey.value = ''; mobileDetail.value = false; modelKey.value = ''; modelPage.value = 1 })
</script>

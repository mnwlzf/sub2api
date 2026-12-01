<template>
  <section v-if="audit.calculation" class="space-y-4" data-testid="pricing-calculation">
    <header class="flex flex-wrap items-start justify-between gap-3">
      <div><h4 class="font-semibold">{{ t('admin.pricingSync.calculation.title') }}</h4><p class="mt-1 text-xs text-gray-500">{{ t('admin.pricingSync.calculation.auditModel', { model: audit.requested_model }) }}</p><p class="mt-1 text-[11px] text-gray-400">{{ t('admin.pricingSync.redesign.allPrices') }}</p></div>
      <span class="rounded-full px-3 py-1 text-xs font-semibold" :class="audit.calculation.peak_rule ? 'bg-indigo-50 text-indigo-700 dark:bg-indigo-950/40 dark:text-indigo-200' : 'bg-gray-100 text-gray-600 dark:bg-gray-800 dark:text-gray-300'">{{ audit.calculation.peak_rule ? t('admin.pricingSync.calculation.hasPeak') : t('admin.pricingSync.calculation.baseOnly') }}</span>
    </header>

    <div class="grid gap-3 sm:grid-cols-3">
      <article class="rounded-2xl border border-gray-200 bg-white p-4 dark:border-gray-700 dark:bg-gray-900"><p class="text-xs font-medium text-gray-500">{{ t('admin.pricingSync.calculation.manufacturer') }}</p><p class="mt-2 text-base font-semibold">{{ audit.calculation.manufacturer || t('admin.pricingSync.calculation.noConversion') }}</p></article>
      <article class="rounded-2xl border border-blue-200 bg-blue-50/70 p-4 dark:border-blue-900 dark:bg-blue-950/30"><p class="text-xs font-medium text-blue-700 dark:text-blue-300">{{ t('admin.pricingSync.calculation.factor') }}</p><p class="mt-1 font-mono text-2xl font-bold text-blue-900 dark:text-blue-100">× {{ audit.calculation.applied_fx.toLocaleString(undefined, { maximumFractionDigits: 4 }) }}</p><p class="mt-1 text-[11px] text-blue-700/80 dark:text-blue-300/80">USD/CNY</p></article>
      <article class="rounded-2xl border border-gray-200 bg-white p-4 dark:border-gray-700 dark:bg-gray-900"><p class="text-xs font-medium text-gray-500">{{ t('admin.pricingSync.calculation.rateSource') }}</p><p class="mt-2 text-sm font-semibold">{{ audit.calculation.fx_source || '—' }}</p><p v-if="audit.calculation.original_fx" class="mt-1 text-xs text-gray-500">{{ t('admin.pricingSync.calculation.actualRate') }} {{ audit.calculation.original_fx }}</p></article>
    </div>

    <div class="overflow-x-auto rounded-2xl border border-gray-200 dark:border-gray-700">
      <div class="flex items-center justify-between gap-3 border-b border-gray-100 px-4 py-3 dark:border-gray-800"><div><p class="text-sm font-semibold">{{ t('admin.pricingSync.calculation.priceFlow') }}</p><p class="mt-1 text-xs text-gray-500">{{ t('admin.pricingSync.calculation.formula') }}</p></div></div>
      <div class="grid min-w-[480px] grid-cols-[minmax(5.5rem,0.8fr)_1fr_auto_1fr] gap-2 bg-gray-50/70 px-4 py-2 text-[10px] font-medium uppercase tracking-wide text-gray-400 dark:bg-gray-800/40 sm:grid-cols-[minmax(8rem,1fr)_minmax(8rem,1fr)_auto_minmax(8rem,1fr)]"><span>{{ t('admin.pricingSync.calculation.item') }}</span><span class="text-right">{{ t('admin.pricingSync.calculation.originalShort') }}</span><span></span><span class="text-right">{{ t('admin.pricingSync.calculation.finalShort') }}</span></div>
      <div class="divide-y divide-gray-100 dark:divide-gray-800">
        <div v-for="field in visibleFields" :key="field" class="grid min-w-[480px] grid-cols-[minmax(5.5rem,0.8fr)_1fr_auto_1fr] items-center gap-2 px-4 py-3 sm:grid-cols-[minmax(8rem,1fr)_minmax(8rem,1fr)_auto_minmax(8rem,1fr)]">
          <span class="text-xs font-medium text-gray-600 dark:text-gray-300">{{ t(`admin.pricingSync.priceFields.${field}`) }}</span>
          <span class="text-right font-mono text-xs text-gray-500">{{ format(audit.calculation.original_price[field], true) }}</span><span class="text-xs text-gray-400">× {{ audit.calculation.applied_fx.toLocaleString(undefined, { maximumFractionDigits: 4 }) }} →</span>
          <span class="text-right font-mono text-sm font-semibold text-gray-900 dark:text-white">{{ format(audit.price?.[field], false) }}</span>
        </div>
      </div>
    </div>

    <div v-if="audit.calculation.peak_rule" class="overflow-hidden rounded-2xl border border-indigo-200 dark:border-indigo-900">
      <div class="flex items-center gap-3 bg-indigo-50 px-4 py-3 dark:bg-indigo-950/40"><span class="grid h-9 w-9 place-items-center rounded-xl bg-indigo-100 text-indigo-700 dark:bg-indigo-900 dark:text-indigo-200">↗</span><div><p class="text-sm font-semibold text-indigo-900 dark:text-indigo-100">{{ t('admin.pricingSync.calculation.peakTitle') }}</p><p class="text-xs text-indigo-700/80 dark:text-indigo-300">{{ t('admin.pricingSync.calculation.peakSubtitle') }}</p></div></div>
      <div class="grid gap-3 p-4 sm:grid-cols-2"><div class="rounded-xl bg-gray-50 p-3 dark:bg-gray-800"><p class="text-xs text-gray-500">{{ t('admin.pricingSync.calculation.offPeak') }}</p><div class="mt-2 space-y-1 text-sm"><p v-for="key in peakFields" :key="key" class="flex justify-between gap-3"><span class="text-gray-500">{{ t(`admin.pricingSync.priceFields.${peakFieldNames[key]}`) }}</span><span class="font-mono font-semibold">{{ formatBalance(audit.calculation.off_peak?.[key]) }}</span></p></div></div><div class="rounded-xl bg-indigo-50 p-3 dark:bg-indigo-950/30"><p class="text-xs text-indigo-700 dark:text-indigo-300">{{ t('admin.pricingSync.calculation.peak') }}</p><div class="mt-2 space-y-1 text-sm"><p v-for="key in peakFields" :key="key" class="flex justify-between gap-3"><span class="text-indigo-700/70 dark:text-indigo-300/70">{{ t(`admin.pricingSync.priceFields.${peakFieldNames[key]}`) }}</span><span class="font-mono font-semibold text-indigo-900 dark:text-indigo-100">{{ formatBalance(audit.calculation.peak?.[key]) }}</span></p></div></div></div>
      <p class="mx-4 mb-4 rounded-xl bg-white/80 p-3 text-xs leading-5 text-gray-600 dark:bg-gray-900/70 dark:text-gray-300">{{ audit.calculation.peak_rule }}</p>
    </div>
    <p class="rounded-xl bg-gray-50 p-3 text-xs leading-5 text-gray-500 dark:bg-gray-800/70">{{ t('admin.pricingSync.calculation.multiplierHint') }}</p>
  </section>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { computed } from 'vue'
import type { PricingSyncMatchAudit } from '@/api/admin/pricingSync'
const props = defineProps<{ audit: PricingSyncMatchAudit }>()
const { t } = useI18n()
const fields = ['input_price', 'output_price', 'cache_read_price', 'cache_write_price', 'cache_write_1h_price', 'cache_write_12h_price', 'image_input_price', 'image_output_price']
const visibleFields = computed(() => fields.filter(field => typeof props.audit.calculation?.original_price[field] === 'number' || typeof props.audit.price?.[field] === 'number'))
const peakFields = ['input', 'output', 'cache_read', 'cache_write'] as const
const peakFieldNames = { input: 'input_price', output: 'output_price', cache_read: 'cache_read_price', cache_write: 'cache_write_price' } as const
function format(value: unknown, dollars: boolean) { return typeof value === 'number' && Number.isFinite(value) ? `${dollars ? '$' : ''}${(value * 1_000_000).toLocaleString(undefined, { maximumFractionDigits: 8 })}` : '—' }
function formatBalance(value: unknown) { return typeof value === 'number' && Number.isFinite(value) ? value.toLocaleString(undefined, { maximumFractionDigits: 8 }) : '—' }
</script>

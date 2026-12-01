<template>
  <section v-if="audit.calculation" class="rounded-xl border border-blue-200 p-4 dark:border-blue-900" data-testid="pricing-calculation">
    <h4 class="font-semibold">{{ t('admin.pricingSync.calculation.title') }}</h4>
    <div class="mt-3 grid gap-3 sm:grid-cols-3">
      <div class="rounded-lg bg-gray-50 p-3 dark:bg-gray-800"><p class="text-xs text-gray-500">{{ t('admin.pricingSync.calculation.manufacturer') }}</p><p class="mt-1 font-semibold">{{ audit.calculation.manufacturer || t('admin.pricingSync.calculation.noConversion') }}</p></div>
      <div class="rounded-lg bg-blue-50 p-3 dark:bg-blue-950/30"><p class="text-xs text-gray-500">{{ t('admin.pricingSync.calculation.factor') }}</p><p class="mt-1 font-mono text-lg font-semibold">× {{ audit.calculation.applied_fx }}</p></div>
      <div class="rounded-lg bg-gray-50 p-3 dark:bg-gray-800"><p class="text-xs text-gray-500">{{ t('admin.pricingSync.calculation.rateSource') }}</p><p class="mt-1 text-xs">{{ audit.calculation.fx_source || '—' }}</p><p v-if="audit.calculation.original_fx" class="mt-1 font-mono text-xs">USD/CNY {{ audit.calculation.original_fx }}</p></div>
    </div>
    <p class="mt-3 text-xs leading-5 text-gray-500">{{ t('admin.pricingSync.calculation.formula') }}</p>
    <div class="mt-3 overflow-x-auto">
      <table class="w-full text-left text-xs">
        <thead class="text-gray-500"><tr><th class="p-2">{{ t('admin.pricingSync.calculation.item') }}</th><th class="p-2">{{ t('admin.pricingSync.calculation.original') }}</th><th class="p-2">{{ t('admin.pricingSync.calculation.base') }}</th><th v-if="audit.calculation.peak_rule" class="p-2">{{ t('admin.pricingSync.calculation.peak') }}</th></tr></thead>
        <tbody class="divide-y divide-gray-100 dark:divide-gray-800"><tr v-for="field in fields" :key="field"><td class="p-2">{{ t(`admin.pricingSync.priceFields.${field}`) }}</td><td class="p-2 font-mono">{{ format(audit.calculation.original_price[field]) }}</td><td class="p-2 font-mono">{{ format(audit.price?.[field]) }}</td><td v-if="audit.calculation.peak_rule" class="p-2 font-mono">{{ format(audit.price?.[field], 2) }}</td></tr></tbody>
      </table>
    </div>
    <p v-if="audit.calculation.peak_rule" class="mt-3 rounded-lg bg-blue-50 p-3 text-xs leading-6 text-blue-800 dark:bg-blue-950/30 dark:text-blue-200">{{ audit.calculation.peak_rule }}</p>
    <p class="mt-3 text-xs leading-5 text-gray-500">{{ t('admin.pricingSync.calculation.multiplierHint') }}</p>
  </section>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import type { PricingSyncMatchAudit } from '@/api/admin/pricingSync'
defineProps<{ audit: PricingSyncMatchAudit }>()
const { t } = useI18n()
const fields = ['input_price', 'output_price', 'cache_read_price', 'cache_write_price']
function format(value: unknown, multiplier = 1) {
  return typeof value === 'number' && Number.isFinite(value) ? (value * 1_000_000 * multiplier).toLocaleString('en-US', { maximumFractionDigits: 8 }) : '—'
}
</script>

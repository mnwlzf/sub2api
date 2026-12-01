<template>
  <div class="space-y-5">
    <header class="rounded-2xl bg-gray-50 p-4 dark:bg-gray-800/60"><h3 class="font-semibold">{{ t('admin.pricingSync.redesign.policyTitle') }}</h3><p class="mt-1 text-sm leading-6 text-gray-500">{{ t('admin.pricingSync.redesign.policyIntro') }}</p></header>
    <ol class="grid gap-3 md:grid-cols-3">
      <li v-for="(step, index) in ['reference', 'convert', 'schedule']" :key="step" class="relative rounded-2xl border border-gray-200 p-4 dark:border-gray-700"><span class="mb-3 grid h-7 w-7 place-items-center rounded-full bg-blue-50 text-xs font-bold text-blue-700 dark:bg-blue-950/50 dark:text-blue-300">{{ index + 1 }}</span><h4 class="text-sm font-semibold">{{ t(`admin.pricingSync.redesign.${step}Title`) }}</h4><p class="mt-2 text-xs leading-6 text-gray-500">{{ t(`admin.pricingSync.redesign.${step}Hint`) }}</p></li>
    </ol>

    <div class="grid items-start gap-4 lg:grid-cols-2">
      <section class="overflow-hidden rounded-2xl border border-gray-200 dark:border-gray-700">
        <div class="border-b border-gray-100 px-5 py-4 dark:border-gray-800"><h3 class="text-sm font-semibold">{{ t('admin.pricingSync.policy.exchangeTitle') }}</h3><p class="mt-1 text-xs text-gray-500">{{ t('admin.pricingSync.redesign.exchangeScope') }}</p></div>
        <div class="p-5"><div class="flex flex-wrap items-center gap-3 rounded-xl bg-blue-50 p-4 dark:bg-blue-950/30"><span class="text-xs text-blue-700 dark:text-blue-300">{{ t('admin.pricingSync.redesign.rateFormula') }}</span><strong class="font-mono text-lg text-blue-900 dark:text-blue-100">max(USD/CNY, 6.6667)</strong></div><p class="mt-3 text-xs leading-6 text-gray-500">{{ t('admin.pricingSync.policy.exchangeHint') }}</p></div>
      </section>
      <section class="overflow-hidden rounded-2xl border border-gray-200 dark:border-gray-700">
        <div class="border-b border-gray-100 px-5 py-4 dark:border-gray-800"><h3 class="text-sm font-semibold">{{ t('admin.pricingSync.policy.peakTitle') }} · DeepSeek</h3><p class="mt-1 text-xs text-gray-500">{{ t('admin.pricingSync.redesign.scheduleTimezone') }}</p></div>
        <div class="p-5">
          <div class="relative mb-2 h-4 text-[10px] tabular-nums text-gray-400"><span class="absolute left-0">00</span><span class="absolute left-[37.5%] -translate-x-1/2">09</span><span class="absolute left-1/2 -translate-x-1/2">12</span><span class="absolute left-[58.3333%] -translate-x-1/2">14</span><span class="absolute left-3/4 -translate-x-1/2">18</span><span class="absolute right-0">24</span></div>
          <div class="flex h-9 overflow-hidden rounded-lg bg-gray-100 text-[10px] font-bold dark:bg-gray-800" :aria-label="t('admin.pricingSync.policy.peakHint')"><span class="grid w-[37.5%] place-items-center text-gray-500">×1</span><span class="grid w-[12.5%] place-items-center bg-indigo-600 text-white">×2</span><span class="grid w-[8.3333%] place-items-center text-gray-500">×1</span><span class="grid w-[16.6667%] place-items-center bg-indigo-600 text-white">×2</span><span class="grid w-1/4 place-items-center text-gray-500">×1</span></div>
          <p class="mt-3 text-xs leading-6 text-gray-500">{{ t('admin.pricingSync.policy.peakHint') }}</p>
        </div>
      </section>
    </div>
    <section class="rounded-2xl border border-gray-200 p-5 dark:border-gray-700"><div class="flex flex-wrap items-center justify-between gap-3"><h3 class="text-sm font-semibold">{{ t('admin.pricingSync.policy.overwriteTitle') }}</h3><a href="/admin/channels" class="text-xs font-semibold text-blue-600 hover:underline dark:text-blue-300">{{ t('admin.pricingSync.redesign.manageCards') }} →</a></div><p class="mt-2 text-xs leading-6 text-gray-500">{{ t('admin.pricingSync.policy.overwriteHint') }}</p><div class="mt-4 grid gap-3 sm:grid-cols-2"><div v-for="mode in ['protected', 'allowed']" :key="mode" class="rounded-xl p-4" :class="mode === 'allowed' ? 'bg-blue-50 dark:bg-blue-950/30' : 'bg-gray-50 dark:bg-gray-800'"><p class="text-sm font-semibold">{{ t(`admin.pricingSync.overwrite.${mode}`) }}</p><p class="mt-1 text-xs leading-5 text-gray-500">{{ t(`admin.pricingSync.redesign.${mode}Summary`) }}</p></div></div></section>
    <details class="rounded-xl border border-gray-200 px-4 py-3 text-xs dark:border-gray-700"><summary class="cursor-pointer font-medium">{{ t('admin.pricingSync.redesign.billingPriority') }}</summary><p class="mt-3 leading-6 text-gray-500">{{ t('admin.pricingSync.policy.priorityHint') }}</p><p class="mt-2 leading-6 text-gray-500">{{ t('admin.pricingSync.policy.frequencyHint') }}</p></details>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
const { t } = useI18n()
</script>

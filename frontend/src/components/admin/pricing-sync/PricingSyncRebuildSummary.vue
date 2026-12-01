<template>
  <section v-if="items?.length" class="mt-5 rounded-xl border border-gray-200 dark:border-gray-700" aria-label="channel-rebuild">
    <header class="border-b border-gray-100 px-4 py-3 dark:border-gray-800">
      <h3 class="text-sm font-semibold">{{ t('admin.pricingSync.rebuild.title') }}</h3>
      <p class="mt-1 text-xs leading-5 text-gray-500">{{ t('admin.pricingSync.rebuild.hint') }}</p>
    </header>
    <div class="max-h-80 divide-y divide-gray-100 overflow-auto dark:divide-gray-800">
      <article v-for="(item, index) in items" :key="`${item.channel_id}:${index}`" class="px-4 py-3">
        <div class="flex flex-wrap items-center gap-2 text-sm">
          <strong>{{ item.name }}</strong>
          <span class="rounded-full px-2 py-0.5 text-xs" :class="item.complete ? 'bg-emerald-50 text-emerald-700 dark:bg-emerald-950 dark:text-emerald-300' : 'bg-amber-50 text-amber-800 dark:bg-amber-950 dark:text-amber-300'">{{ t(`admin.pricingSync.rebuild.${item.complete ? 'complete' : 'partial'}`) }}</span>
          <span class="text-xs text-gray-500">{{ t(`admin.pricingSync.rebuild.states.${item.status}`) }}</span>
        </div>
        <p class="mt-2 text-xs leading-5 text-gray-600 dark:text-gray-400">{{ item.message }}</p>
        <div class="mt-2 flex flex-wrap gap-x-4 gap-y-1 text-xs text-gray-500">
          <span>{{ t('admin.pricingSync.rebuild.checked', { count: item.checked }) }}</span>
          <span>{{ t('admin.pricingSync.rebuild.removalPlan', { count: item.removed }) }}</span>
          <span>{{ t('admin.pricingSync.rebuild.protected', { count: item.protected }) }}</span>
          <span>{{ t('admin.pricingSync.rebuild.undetermined', { count: item.undetermined }) }}</span>
        </div>
        <details v-if="item.blocked?.length" class="mt-3 text-xs">
          <summary class="cursor-pointer font-medium text-amber-700 dark:text-amber-300">{{ t('admin.pricingSync.rebuild.blocked', { count: item.blocked.length }) }}</summary>
          <ul class="mt-2 max-h-40 space-y-2 overflow-auto rounded-lg bg-gray-50 p-3 dark:bg-gray-800">
            <li v-for="(account, i) in item.blocked" :key="i"><span class="font-medium">{{ account.name || `#${account.group_id}` }}{{ account.account_id ? ` · #${account.account_id}` : '' }}</span><span class="ml-2 text-gray-500">{{ account.reason }}</span></li>
          </ul>
        </details>
      </article>
    </div>
  </section>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import type { PricingSyncRebuild } from '@/api/admin/pricingSync'
defineProps<{ items?: PricingSyncRebuild[] }>()
const { t } = useI18n()
</script>

<template>
  <dl v-if="scope" class="grid gap-3 text-xs sm:grid-cols-2" data-testid="run-scope-summary">
    <div v-for="dimension in dimensions" :key="dimension.label" class="min-w-0">
      <dt class="text-gray-500">{{ dimension.label }}</dt>
      <dd class="mt-1 break-words font-medium leading-5 text-gray-800 dark:text-gray-200">{{ dimension.value }}</dd>
    </div>
  </dl>
  <p v-else class="text-xs text-gray-500">{{ t('admin.pricingSync.runScope.legacy') }}</p>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { GROUP_PLATFORM_OPTIONS } from '@/constants/platforms'
import type { PricingSyncScope } from '@/api/admin/pricingSync'
const props = defineProps<{ scope?: PricingSyncScope; groups?: { id: number; name: string }[] }>()
const { t } = useI18n()
const dimensions = computed(() => {
  const scope = props.scope
  if (!scope) return []
  const all = t('admin.pricingSync.runScope.all')
  return [
    { label: t('admin.pricingSync.scope'), value: scope.group_ids.length ? scope.group_ids.map(id => `${props.groups?.find(g => g.id === id)?.name || ''} #${id}`.trim()).join(' / ') : t('admin.pricingSync.allGroups') },
    { label: t('admin.pricingSync.platformScope'), value: scope.platforms.length ? scope.platforms.map(p => GROUP_PLATFORM_OPTIONS.find(option => option.value === p)?.label || p).join(' / ') : all },
    { label: t('admin.pricingSync.runScope.authentication'), value: scope.account_types.length ? scope.account_types.map(p => t(`admin.pricingSync.runScope.types.${p}`)).join(' / ') : all },
    { label: t('admin.pricingSync.runScope.connection'), value: scope.connection_types.length ? scope.connection_types.map(p => t(`admin.pricingSync.connections.${p}`)).join(' / ') : all },
  ]
})
</script>

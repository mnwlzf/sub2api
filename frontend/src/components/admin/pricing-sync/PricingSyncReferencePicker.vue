<template>
  <div class="space-y-2">
    <label :for="id" class="block text-sm font-medium">{{ label }}</label>
    <input v-model="query" class="input w-full" :aria-label="t('admin.pricingSync.aliases.referenceSearch')" :placeholder="t('admin.pricingSync.aliases.referenceSearch')" />
    <select :id="id" :value="modelValue" class="input w-full" data-testid="reference-select" @change="$emit('update:modelValue', ($event.target as HTMLSelectElement).value)"><option value="">{{ t('admin.pricingSync.aliases.chooseReference') }}</option><option v-if="modelValue && !filtered.includes(modelValue)" :value="modelValue">{{ modelValue }}{{ !models.includes(modelValue) ? ` · ${t('admin.pricingSync.aliases.invalid')}` : '' }}</option><option v-for="name in filtered" :key="name" :value="name">{{ name }}</option></select>
    <p class="text-xs text-gray-500">{{ t('admin.pricingSync.aliases.referenceCount', { shown: filtered.length, total: models.length }) }}</p>
  </div>
</template>
<script lang="ts">
let pickerID = 0
</script>
<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
const props = defineProps<{ modelValue: string; models: string[]; label: string }>()
defineEmits<{ (e: 'update:modelValue', value: string): void }>()
const { t } = useI18n(), query = ref(''), id = `pricing-reference-${++pickerID}`
const filtered = computed(() => props.models.filter(name => name.toLowerCase().includes(query.value.trim().toLowerCase())).slice(0, 100))
</script>

<template>
  <AppLayout>
    <TablePageLayout>
      <!-- Filters -->
      <template #filters>
        <div class="card p-4 sm:p-6">
          <div class="flex flex-wrap items-end justify-between gap-4">
            <div class="flex flex-1 flex-wrap items-end gap-4">
              <div class="w-full sm:w-auto sm:min-w-[260px]">
                <label class="input-label" for="balance-notify-logs-q">
                  {{ t('admin.balanceNotifyLogs.filters.q') }}
                </label>
                <div class="relative">
                  <Icon
                    name="search"
                    size="md"
                    class="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-gray-400"
                  />
                  <input
                    id="balance-notify-logs-q"
                    v-model.trim="filters.q"
                    type="text"
                    class="input pl-10"
                    :placeholder="t('admin.balanceNotifyLogs.filters.qPlaceholder')"
                    @keyup.enter="search"
                  />
                </div>
              </div>

              <div class="w-full sm:w-auto sm:min-w-[160px]">
                <label class="input-label">{{ t('admin.balanceNotifyLogs.filters.status') }}</label>
                <Select v-model="filters.status" :options="statusOptions" @change="search" />
              </div>

              <div class="w-full sm:w-auto sm:min-w-[180px]">
                <label class="input-label">{{ t('admin.balanceNotifyLogs.filters.triggerSource') }}</label>
                <Select v-model="filters.trigger_source" :options="triggerSourceOptions" @change="search" />
              </div>
            </div>

            <div class="flex w-full flex-wrap items-center justify-end gap-3 sm:w-auto">
              <button type="button" class="btn btn-primary" :disabled="loading" @click="search">
                {{ t('common.search') }}
              </button>
              <button type="button" class="btn btn-secondary" :disabled="loading" @click="resetFilters">
                {{ t('common.reset') }}
              </button>
            </div>
          </div>

          <div
            v-if="errorMessage"
            role="alert"
            class="mt-4 flex flex-wrap items-center justify-between gap-3 rounded-lg bg-red-50 px-3 py-2 text-sm text-red-700 dark:bg-red-900/20 dark:text-red-300"
          >
            <span class="break-words">{{ errorMessage }}</span>
            <button type="button" class="btn btn-secondary btn-sm" :disabled="loading" @click="fetchLogs">
              {{ t('admin.balanceNotifyLogs.retry') }}
            </button>
          </div>
        </div>
      </template>

      <!-- Table -->
      <template #table>
        <DataTable :columns="columns" :data="logs" :loading="loading" row-key="id">
          <template #cell-sent_at="{ row }">
            <div class="whitespace-nowrap">
              <div v-if="row.sent_at" class="text-gray-600 dark:text-gray-300">
                {{ formatTime(row.sent_at) }}
              </div>
              <div v-else class="text-xs font-medium text-amber-600 dark:text-amber-400">
                {{ t('admin.balanceNotifyLogs.detail.notSent') }}
              </div>
              <div v-if="!row.sent_at" class="mt-0.5 text-xs text-gray-400">
                {{ t('admin.balanceNotifyLogs.recordedAt', { time: formatTime(row.created_at) }) }}
              </div>
            </div>
          </template>

          <template #cell-user="{ row }">
            <div class="min-w-0 max-w-[240px]">
              <div class="flex items-center gap-1.5">
                <span class="truncate font-medium text-gray-900 dark:text-white" :title="row.username">
                  {{ row.username || '—' }}
                </span>
                <span
                  v-if="row.user_id !== null && row.user_id !== undefined"
                  class="shrink-0 font-mono text-xs text-gray-400"
                  :title="t('admin.balanceNotifyLogs.detail.userId')"
                >
                  #{{ row.user_id }}
                </span>
              </div>
              <div class="mt-0.5 truncate text-xs text-gray-400" :title="row.account_email">
                {{ row.account_email || '—' }}
              </div>
            </div>
          </template>

          <template #cell-recipient_email="{ value }">
            <span class="block max-w-[220px] truncate text-gray-600 dark:text-gray-300" :title="value || ''">
              {{ value || '—' }}
            </span>
          </template>

          <template #cell-balance="{ value }">
            <span class="whitespace-nowrap font-medium text-gray-900 dark:text-white">
              {{ formatCurrency(value) }}
            </span>
          </template>

          <template #cell-threshold="{ row }">
            <div class="whitespace-nowrap">
              <span class="font-medium text-gray-900 dark:text-white">{{ formatThreshold(row) }}</span>
              <span class="ml-1.5 text-xs text-gray-400">{{ thresholdTypeLabel(row.threshold_type) }}</span>
            </div>
          </template>

          <template #cell-trigger_source="{ value }">
            <span class="whitespace-nowrap text-gray-600 dark:text-gray-300">{{ triggerSourceLabel(value) }}</span>
          </template>

          <template #cell-status="{ value }">
            <span :class="statusBadgeClass(value)">
              <span class="h-1.5 w-1.5 rounded-full" :class="statusDotClass(value)"></span>
              {{ statusLabel(value) }}
            </span>
          </template>

          <template #cell-error_message="{ value }">
            <div
              v-if="value"
              class="line-clamp-2 max-w-[240px] whitespace-normal break-words text-xs text-red-600 dark:text-red-400"
              :title="value"
            >
              {{ value }}
            </div>
            <span v-else class="text-gray-400 dark:text-gray-500">—</span>
          </template>

          <template #cell-subject="{ value }">
            <span class="block max-w-[260px] truncate text-gray-700 dark:text-gray-200" :title="value || ''">
              {{ value || '—' }}
            </span>
          </template>

          <template #cell-actions="{ row }">
            <button
              type="button"
              class="inline-flex items-center gap-1 whitespace-nowrap font-medium text-primary-600 transition-colors hover:text-primary-700 dark:text-primary-400 dark:hover:text-primary-300"
              @click="openDetail(row)"
            >
              <Icon name="eye" size="sm" />
              {{ t('admin.balanceNotifyLogs.view') }}
            </button>
          </template>

          <template #empty>
            <div class="flex flex-col items-center py-8">
              <Icon name="bell" size="xl" class="mb-4 h-12 w-12 text-gray-300 dark:text-dark-600" />
              <p class="text-sm font-medium text-gray-500 dark:text-gray-400">
                {{ t('admin.balanceNotifyLogs.empty') }}
              </p>
            </div>
          </template>
        </DataTable>
      </template>

      <!-- Pagination -->
      <template #pagination>
        <Pagination
          v-if="total > 0"
          :total="total"
          :page="page"
          :page-size="pageSize"
          @update:page="onPageChange"
          @update:pageSize="onPageSizeChange"
        />
      </template>
    </TablePageLayout>

    <!-- Detail dialog -->
    <BaseDialog
      :show="detailVisible"
      :title="t('admin.balanceNotifyLogs.detail.title')"
      width="extra-wide"
      :close-on-click-outside="true"
      @close="closeDetail"
    >
      <div v-if="detailLoading" class="flex items-center justify-center py-16">
        <div class="flex flex-col items-center gap-3">
          <div class="h-8 w-8 animate-spin rounded-full border-b-2 border-primary-600"></div>
          <div class="text-sm font-medium text-gray-500 dark:text-gray-400">
            {{ t('admin.balanceNotifyLogs.detail.loading') }}
          </div>
        </div>
      </div>

      <div v-else-if="detailError" class="flex flex-col items-center gap-3 py-10 text-center">
        <Icon name="exclamationTriangle" size="lg" class="text-red-500" />
        <p class="break-words text-sm text-red-600 dark:text-red-400">{{ detailError }}</p>
        <button type="button" class="btn btn-secondary btn-sm" :disabled="detailLoading" @click="retryDetail">
          {{ t('admin.balanceNotifyLogs.retry') }}
        </button>
      </div>

      <div v-else-if="detail" class="space-y-5 py-2">
        <!-- Subject + status -->
        <div class="rounded-2xl border border-gray-200 bg-gray-50/60 p-5 dark:border-dark-700 dark:bg-dark-900/60">
          <div class="flex flex-wrap items-start justify-between gap-3">
            <div class="min-w-0">
              <div class="text-xs font-bold uppercase tracking-wider text-gray-400">
                {{ t('admin.balanceNotifyLogs.detail.subject') }}
              </div>
              <h4 class="mt-1 break-words text-base font-semibold text-gray-900 dark:text-white">
                {{ detail.subject || '—' }}
              </h4>
            </div>
            <span :class="statusBadgeClass(detail.status)">
              <span class="h-1.5 w-1.5 rounded-full" :class="statusDotClass(detail.status)"></span>
              {{ statusLabel(detail.status) }}
            </span>
          </div>
          <div class="mt-3 flex flex-wrap items-center gap-x-5 gap-y-1.5 text-xs text-gray-500 dark:text-gray-400">
            <span class="font-mono">#{{ detail.id }}</span>
            <span class="inline-flex items-center gap-1.5">
              <Icon name="clock" size="xs" />
              {{ formatTime(detail.created_at) }}
            </span>
            <span v-if="detail.sent_at" class="inline-flex items-center gap-1.5">
              <Icon name="checkCircle" size="xs" />
              {{ formatTime(detail.sent_at) }}
            </span>
            <span v-else>{{ t('admin.balanceNotifyLogs.detail.notSent') }}</span>
          </div>
        </div>

        <!-- Key metadata -->
        <div class="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-3">
          <div class="rounded-xl bg-gray-50 p-4 dark:bg-dark-900">
            <div class="text-xs font-bold uppercase tracking-wider text-gray-400">
              {{ t('admin.balanceNotifyLogs.detail.user') }}
            </div>
            <div class="mt-1 break-all text-sm font-medium text-gray-900 dark:text-white">
              {{ detail.username || '—' }}
            </div>
            <div class="mt-0.5 break-all text-xs text-gray-500 dark:text-gray-400">
              {{ t('admin.balanceNotifyLogs.detail.userId') }}: {{ detail.user_id ?? '—' }}
            </div>
            <div class="mt-0.5 break-all text-xs text-gray-500 dark:text-gray-400">
              {{ t('admin.balanceNotifyLogs.detail.accountEmail') }}: {{ detail.account_email || '—' }}
            </div>
          </div>

          <div class="rounded-xl bg-gray-50 p-4 dark:bg-dark-900">
            <div class="text-xs font-bold uppercase tracking-wider text-gray-400">
              {{ t('admin.balanceNotifyLogs.detail.recipientEmail') }}
            </div>
            <div class="mt-1 break-all text-sm font-medium text-gray-900 dark:text-white">
              {{ detail.recipient_email || '—' }}
            </div>
          </div>

          <div class="rounded-xl bg-gray-50 p-4 dark:bg-dark-900">
            <div class="text-xs font-bold uppercase tracking-wider text-gray-400">
              {{ t('admin.balanceNotifyLogs.detail.balance') }}
            </div>
            <div class="mt-1 text-sm font-medium text-gray-900 dark:text-white">
              {{ formatCurrency(detail.balance) }}
            </div>
          </div>

          <div class="rounded-xl bg-gray-50 p-4 dark:bg-dark-900">
            <div class="text-xs font-bold uppercase tracking-wider text-gray-400">
              {{ t('admin.balanceNotifyLogs.detail.threshold') }}
            </div>
            <div class="mt-1 text-sm font-medium text-gray-900 dark:text-white">
              {{ formatThreshold(detail) }}
            </div>
            <div class="mt-0.5 text-xs text-gray-500 dark:text-gray-400">
              {{ t('admin.balanceNotifyLogs.detail.thresholdType') }}: {{ thresholdTypeLabel(detail.threshold_type) }}
            </div>
          </div>

          <div class="rounded-xl bg-gray-50 p-4 dark:bg-dark-900">
            <div class="text-xs font-bold uppercase tracking-wider text-gray-400">
              {{ t('admin.balanceNotifyLogs.detail.triggerSource') }}
            </div>
            <div class="mt-1 text-sm font-medium text-gray-900 dark:text-white">
              {{ triggerSourceLabel(detail.trigger_source) }}
            </div>
          </div>

          <div class="rounded-xl bg-gray-50 p-4 dark:bg-dark-900">
            <div class="text-xs font-bold uppercase tracking-wider text-gray-400">
              {{ t('admin.balanceNotifyLogs.detail.status') }}
            </div>
            <div class="mt-1">
              <span :class="statusBadgeClass(detail.status)">
                <span class="h-1.5 w-1.5 rounded-full" :class="statusDotClass(detail.status)"></span>
                {{ statusLabel(detail.status) }}
              </span>
            </div>
          </div>
        </div>

        <!-- Timestamps -->
        <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <div class="rounded-xl bg-gray-50 p-4 dark:bg-dark-900">
            <div class="text-xs font-bold uppercase tracking-wider text-gray-400">
              {{ t('admin.balanceNotifyLogs.detail.createdAt') }}
            </div>
            <div class="mt-1 text-sm font-medium text-gray-900 dark:text-white">
              {{ formatTime(detail.created_at) }}
            </div>
          </div>
          <div class="rounded-xl bg-gray-50 p-4 dark:bg-dark-900">
            <div class="text-xs font-bold uppercase tracking-wider text-gray-400">
              {{ t('admin.balanceNotifyLogs.detail.sentAt') }}
            </div>
            <div class="mt-1 text-sm font-medium text-gray-900 dark:text-white">
              {{ detail.sent_at ? formatTime(detail.sent_at) : t('admin.balanceNotifyLogs.detail.notSent') }}
            </div>
          </div>
        </div>

        <!-- Error message -->
        <section v-if="detail.error_message">
          <h4 class="mb-1.5 text-xs font-bold uppercase tracking-wider text-gray-400">
            {{ t('admin.balanceNotifyLogs.detail.errorMessage') }}
          </h4>
          <pre class="max-h-48 overflow-auto whitespace-pre-wrap break-words rounded-xl bg-red-50 p-4 font-mono text-xs leading-relaxed text-red-700 dark:bg-red-900/20 dark:text-red-300">{{ detail.error_message }}</pre>
        </section>

        <!-- HTML email body: only render inside a sandboxed iframe -->
        <section>
          <div class="mb-1.5 flex flex-wrap items-center justify-between gap-2">
            <h4 class="text-xs font-bold uppercase tracking-wider text-gray-400">
              {{ t('admin.balanceNotifyLogs.detail.emailBody') }}
            </h4>
            <span class="text-xs text-gray-400">{{ t('admin.balanceNotifyLogs.detail.bodyHint') }}</span>
          </div>
          <iframe
            v-if="detail.body"
            :srcdoc="detail.body"
            sandbox=""
            referrerpolicy="no-referrer"
            :title="t('admin.balanceNotifyLogs.detail.frameTitle')"
            data-testid="balance-notify-email-body"
            class="h-[480px] w-full rounded-xl border border-gray-200 bg-white dark:border-dark-700"
          ></iframe>
          <div
            v-else
            class="flex flex-col items-center justify-center rounded-xl border border-dashed border-gray-200 bg-gray-50 px-4 py-12 text-center dark:border-dark-700 dark:bg-dark-900"
          >
            <Icon name="mail" size="lg" class="mb-2 text-gray-300 dark:text-dark-600" />
            <p class="text-sm text-gray-500 dark:text-gray-400">
              {{ t('admin.balanceNotifyLogs.detail.bodyEmpty') }}
            </p>
          </div>
        </section>
      </div>

      <div v-else class="py-10 text-center text-sm text-gray-500 dark:text-gray-400">
        {{ t('admin.balanceNotifyLogs.detail.empty') }}
      </div>
    </BaseDialog>
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  adminAPI,
  type BalanceNotifyLog,
  type BalanceNotifyLogDetail,
  type BalanceNotifyLogQuery
} from '@/api/admin'
import AppLayout from '@/components/layout/AppLayout.vue'
import TablePageLayout from '@/components/layout/TablePageLayout.vue'
import DataTable from '@/components/common/DataTable.vue'
import type { Column } from '@/components/common/types'
import Pagination from '@/components/common/Pagination.vue'
import Select from '@/components/common/Select.vue'
import BaseDialog from '@/components/common/BaseDialog.vue'
import Icon from '@/components/icons/Icon.vue'
import { useAppStore } from '@/stores'
import { formatCurrency, formatDateTime } from '@/utils/format'
import { extractApiErrorMessage } from '@/utils/apiError'

const { t } = useI18n()
const appStore = useAppStore()

const loading = ref(false)
const logs = ref<BalanceNotifyLog[]>([])
const total = ref(0)
const page = ref(1)
const pageSize = ref(20)
const errorMessage = ref('')

const filters = reactive({
  q: '',
  status: '',
  trigger_source: ''
})

const statusOptions = computed(() => [
  { value: '', label: t('common.all') },
  { value: 'sent', label: t('admin.balanceNotifyLogs.status.sent') },
  { value: 'failed', label: t('admin.balanceNotifyLogs.status.failed') }
])

const triggerSourceOptions = computed(() => [
  { value: '', label: t('common.all') },
  { value: 'usage', label: t('admin.balanceNotifyLogs.triggerSource.usage') },
  { value: 'scheduled', label: t('admin.balanceNotifyLogs.triggerSource.scheduled') }
])

const columns = computed<Column[]>(() => [
  { key: 'sent_at', label: t('admin.balanceNotifyLogs.columns.sentAt') },
  { key: 'user', label: t('admin.balanceNotifyLogs.columns.user') },
  { key: 'recipient_email', label: t('admin.balanceNotifyLogs.columns.recipientEmail') },
  { key: 'balance', label: t('admin.balanceNotifyLogs.columns.balance') },
  { key: 'threshold', label: t('admin.balanceNotifyLogs.columns.threshold') },
  { key: 'trigger_source', label: t('admin.balanceNotifyLogs.columns.triggerSource') },
  { key: 'status', label: t('admin.balanceNotifyLogs.columns.status') },
  { key: 'error_message', label: t('admin.balanceNotifyLogs.columns.error') },
  { key: 'subject', label: t('admin.balanceNotifyLogs.columns.subject') },
  { key: 'actions', label: t('admin.balanceNotifyLogs.columns.actions') }
])

const statusLabels: Record<string, string> = {
  sent: 'admin.balanceNotifyLogs.status.sent',
  failed: 'admin.balanceNotifyLogs.status.failed'
}

const triggerSourceKeys: Record<string, string> = {
  usage: 'admin.balanceNotifyLogs.triggerSource.usage',
  scheduled: 'admin.balanceNotifyLogs.triggerSource.scheduled'
}

const thresholdTypeKeys: Record<string, string> = {
  fixed: 'admin.balanceNotifyLogs.thresholdType.fixed',
  percentage: 'admin.balanceNotifyLogs.thresholdType.percentage'
}

let listRequestId = 0
let detailRequestId = 0

function buildQuery(): BalanceNotifyLogQuery {
  return {
    page: page.value,
    page_size: pageSize.value,
    q: filters.q || undefined,
    status: filters.status ? (filters.status as BalanceNotifyLog['status']) : undefined,
    trigger_source: filters.trigger_source
      ? (filters.trigger_source as BalanceNotifyLog['trigger_source'])
      : undefined
  }
}

async function fetchLogs() {
  const requestId = ++listRequestId
  loading.value = true
  errorMessage.value = ''
  try {
    const res = await adminAPI.balanceNotify.list(buildQuery())
    if (requestId !== listRequestId) return
    logs.value = res.items ?? []
    total.value = res.total ?? 0
  } catch (err: unknown) {
    if (requestId !== listRequestId) return
    logs.value = []
    total.value = 0
    errorMessage.value = extractApiErrorMessage(err, t('admin.balanceNotifyLogs.loadFailed'))
    appStore.showError(errorMessage.value)
  } finally {
    if (requestId === listRequestId) loading.value = false
  }
}

function search() {
  page.value = 1
  void fetchLogs()
}

function resetFilters() {
  filters.q = ''
  filters.status = ''
  filters.trigger_source = ''
  page.value = 1
  void fetchLogs()
}

function onPageChange(newPage: number) {
  page.value = newPage
  void fetchLogs()
}

function onPageSizeChange(newPageSize: number) {
  pageSize.value = newPageSize
  page.value = 1
  void fetchLogs()
}

// Detail dialog
const detailVisible = ref(false)
const detailLoading = ref(false)
const detail = ref<BalanceNotifyLogDetail | null>(null)
const detailError = ref('')
const detailTargetId = ref<number | null>(null)

async function openDetail(row: BalanceNotifyLog) {
  detailVisible.value = true
  await loadDetail(row.id)
}

async function loadDetail(id: number) {
  detailTargetId.value = id
  const requestId = ++detailRequestId
  detailLoading.value = true
  detailError.value = ''
  detail.value = null
  try {
    const res = await adminAPI.balanceNotify.get(id)
    if (requestId !== detailRequestId) return
    detail.value = res
  } catch (err: unknown) {
    if (requestId !== detailRequestId) return
    detailError.value = extractApiErrorMessage(err, t('admin.balanceNotifyLogs.detailLoadFailed'))
    appStore.showError(detailError.value)
  } finally {
    if (requestId === detailRequestId) detailLoading.value = false
  }
}

function retryDetail() {
  if (detailTargetId.value !== null) void loadDetail(detailTargetId.value)
}

function closeDetail() {
  detailRequestId++
  detailVisible.value = false
  detailLoading.value = false
  detailTargetId.value = null
  detailError.value = ''
  detail.value = null
}

// Helpers
function formatTime(value: string | null | undefined): string {
  if (!value) return '—'
  const formatted = formatDateTime(value)
  return formatted || value
}

function formatThreshold(row: Pick<BalanceNotifyLog, 'threshold' | 'threshold_type'>): string {
  if (row.threshold_type === 'percentage') return `${row.threshold}%`
  return formatCurrency(row.threshold)
}

function statusLabel(status: string): string {
  const key = statusLabels[status]
  return key ? t(key) : status || '—'
}

function statusDotClass(status: string): string {
  if (status === 'sent') return 'bg-green-500'
  if (status === 'failed') return 'bg-red-500'
  return 'bg-gray-400'
}

function statusBadgeClass(status: string): string {
  const base = 'inline-flex items-center gap-1.5 rounded-full px-2.5 py-0.5 text-xs font-semibold '
  if (status === 'failed') return base + 'bg-red-100 text-red-700 dark:bg-red-900/30 dark:text-red-300'
  if (status === 'sent') return base + 'bg-green-100 text-green-700 dark:bg-green-900/30 dark:text-green-300'
  return base + 'bg-gray-100 text-gray-700 dark:bg-dark-700 dark:text-gray-300'
}

function triggerSourceLabel(source: string): string {
  const key = triggerSourceKeys[source]
  return key ? t(key) : source || '—'
}

function thresholdTypeLabel(type: string): string {
  const key = thresholdTypeKeys[type]
  return key ? t(key) : type || '—'
}

onMounted(() => {
  void fetchLogs()
})

onBeforeUnmount(() => {
  listRequestId++
  detailRequestId++
})
</script>

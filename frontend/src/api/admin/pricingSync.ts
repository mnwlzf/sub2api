import { apiClient } from '../client'

export interface PricingSyncConfig {
  enabled: boolean
  interval_minutes: number
  group_ids: number[]
  platforms: string[]
  auto_create: boolean
  update_existing: boolean
  adopt_existing: boolean
  locked_models: string[]
  revision: number
  next_run_at: string | null
}

export interface PricingSyncStep { key: string; status: string; message: string }
export interface PricingSyncModelDiagnostic { model: string; price_model?: string; origin: string; status: string; reason: string }
export interface PricingSyncDetail {
  kind: string; status: string; group_id?: number; group_name?: string; channel_id?: number; account_id?: number
  name: string; platform?: string; account_type?: string; connection_type?: string; source?: string; model?: string
  price_model?: string; message: string; models?: PricingSyncModelDiagnostic[]; before?: Record<string, unknown>; after?: Record<string, unknown>
}
export interface PricingSyncRun {
  id: number; trigger: string; preview: boolean; status: string; started_at: string
  finished_at?: string; heartbeat_at: string; current: string
  groups_total: number; groups_done: number; accounts_total: number; accounts_done: number
  created: number; added: number; updated: number; skipped: number; warnings: number
  steps: PricingSyncStep[]; details?: PricingSyncDetail[]; catalog?: Record<string, unknown>
}

export const pricingSyncAPI = {
  async getConfig() { return (await apiClient.get<PricingSyncConfig>('/admin/pricing-sync/config')).data },
  async saveConfig(value: PricingSyncConfig) { return (await apiClient.put<PricingSyncConfig>('/admin/pricing-sync/config', value)).data },
  async listRuns() { return (await apiClient.get<PricingSyncRun[]>('/admin/pricing-sync/runs')).data },
  async getRun(id: number) { return (await apiClient.get<PricingSyncRun>(`/admin/pricing-sync/runs/${id}`)).data },
  async run() { return (await apiClient.post<PricingSyncRun>('/admin/pricing-sync/run')).data },
  async preview() { return (await apiClient.post<PricingSyncRun>('/admin/pricing-sync/preview')).data },
  async cancel(id: number) { return (await apiClient.post(`/admin/pricing-sync/runs/${id}/cancel`)).data },
}

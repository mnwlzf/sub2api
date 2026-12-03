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
  schedule_note?: string
  schedule_deferred_at?: string | null
  probe_enabled?: boolean
  ai_enabled?: boolean
  ai_api_key_id?: number
  ai_model?: string
  ai_owner_id?: number
  ai_retry_count?: number
  ai_retry_interval_seconds?: number
}

export interface PricingSyncAIDecision { relationship: string; evidence: string[]; uncertainties: string[] }
export interface PricingSyncValidation { rule: string; passed: boolean; message: string }
export interface PricingSyncMatchAttempt { number: number; status: string; started_at: string; finished_at?: string; duration_ms: number; http_status?: number; request_id?: string; response?: string; usage?: Record<string, unknown>; reference_model?: string; reason: string; retryable: boolean; validation?: PricingSyncValidation[]; decision?: PricingSyncAIDecision }
export interface PricingSyncMatchAudit {
	platform?: string
	alias?: PricingSyncAlias
  calculation?: PricingSyncCalculation
	method: 'exact' | 'alias' | 'ai'; status: string; requested_model: string; reference_model?: string
  source?: string; reason: string; checked_at: string; catalog_hash: string; candidates?: string[]
  ai_model?: string; api_key_id?: number; api_key_name?: string; owner_id?: number; prompt_version?: string
  request?: string; response?: string; request_id?: string; usage?: Record<string, unknown>; reused?: boolean
  price?: Record<string, unknown>
  phase?: string; catalog_count?: number; candidate_rule?: string; retry_count?: number; retry_interval_seconds?: number; next_retry_at?: string; attempts?: PricingSyncMatchAttempt[]; validation?: PricingSyncValidation[]; decision?: PricingSyncAIDecision
}
export interface PricingSyncCalculation { manufacturer: string; original_fx: number; applied_fx: number; fx_source: string; peak_rule?: string; off_peak?: Record<string, number>; peak?: Record<string, number>; original_price: Record<string, unknown> }
export interface PricingSyncFXRate { rate: number; source: string; rate_date: string; fetched_at: string; message?: string }
export interface PricingSyncKeyOption { id: number; name: string; group_name: string; available: boolean; reason?: string }

export interface PricingSyncStep { key: string; status: string; message: string }
export interface PricingSyncModelDiagnostic { model: string; price_model?: string; origin: string; status: string; reason: string; range_action?: string; probe_status?: string; probe_reason?: string; match?: PricingSyncMatchAudit }
export interface PricingSyncDetail {
  kind: string; status: string; group_id?: number; group_name?: string; channel_id?: number; account_id?: number
  name: string; platform?: string; account_type?: string; connection_type?: string; source?: string; model?: string
  price_model?: string; message: string; models?: PricingSyncModelDiagnostic[]; before?: Record<string, unknown>; after?: Record<string, unknown>; match?: PricingSyncMatchAudit
}
export interface PricingSyncRebuild {
  channel_id: number; name: string; complete: boolean; status: string; checked: number
  blocked?: { group_id: number; account_id: number; name: string; reason?: string }[]
  message: string; removed: number; protected: number; undetermined: number
}
export interface PricingSyncChannelCommit {
  channel_id: number; at: string; before: Record<string, unknown>[]; after: Record<string, unknown>[]
  removed: PricingSyncDetail[]; rebuild: PricingSyncRebuild
}
export interface PricingSyncRun {
  scope?: PricingSyncScope
  scope_overridden?: boolean
  id: number; trigger: string; preview: boolean; status: string; started_at: string
  finished_at?: string; heartbeat_at: string; current: string
  stop_requested_at?: string; stop_reason?: string
  groups_total: number; groups_done: number; accounts_total: number; accounts_done: number
  created: number; added: number; updated: number; skipped: number; warnings: number
  removed?: number
  rebuilds?: PricingSyncRebuild[]
  channel_commits?: PricingSyncChannelCommit[]
  exchange_rate?: PricingSyncFXRate
  steps: PricingSyncStep[]; details?: PricingSyncDetail[]; catalog?: Record<string, unknown>
}

export interface PricingSyncScope {
  group_ids: number[]
  platforms: string[]
  account_types: string[]
  connection_types: string[]
}

export interface PricingSyncAlias { id: number; platform: string; source_model: string; reference_model: string; note: string; enabled: boolean; created_by?: number; created_at?: string; updated_at?: string; origin_run_id?: number }
export interface PricingSyncReview { run_id: number; platform: string; source_model: string; reference_model: string; decision: 'approved' | 'rejected'; note: string; reviewed_by?: number; reviewed_at?: string }
export const pricingSyncAPI = {
  async referenceModels() { return (await apiClient.get<string[]>('/admin/pricing-sync/reference-models')).data },
  async aliases() { return (await apiClient.get<PricingSyncAlias[]>('/admin/pricing-sync/aliases')).data },
  async createAlias(value: Partial<PricingSyncAlias>) { return (await apiClient.post<PricingSyncAlias>('/admin/pricing-sync/aliases', value)).data },
  async updateAlias(id: number, value: Partial<PricingSyncAlias>) { return (await apiClient.put<PricingSyncAlias>(`/admin/pricing-sync/aliases/${id}`, value)).data },
  async deleteAlias(id: number) { return (await apiClient.delete(`/admin/pricing-sync/aliases/${id}`)).data },
  async reviews(id: number) { return (await apiClient.get<PricingSyncReview[]>(`/admin/pricing-sync/runs/${id}/reviews`)).data },
  async review(id: number, value: Partial<PricingSyncReview>) { return (await apiClient.post(`/admin/pricing-sync/runs/${id}/reviews`, value)).data },
  async aiKeys(page = 1, search = '') { return (await apiClient.get<{ items: PricingSyncKeyOption[]; page: number; total: number; pages: number }>('/admin/pricing-sync/ai/keys', { params: { page, search } })).data },
  async aiModels(keyID: number) { return (await apiClient.get<string[]>('/admin/pricing-sync/ai/models', { params: { key_id: keyID }, timeout: 75000 })).data },
  async aiTest(keyID: number, model: string) { return (await apiClient.post('/admin/pricing-sync/ai/test', { key_id: keyID, model }, { timeout: 75000 })).data },
  async getConfig() { return (await apiClient.get<PricingSyncConfig>('/admin/pricing-sync/config', { headers: { 'Cache-Control': 'no-cache' } })).data },
  async saveConfig(value: PricingSyncConfig) { return (await apiClient.put<PricingSyncConfig>('/admin/pricing-sync/config', value)).data },
  async pause() { return (await apiClient.post<PricingSyncConfig>('/admin/pricing-sync/pause')).data },
  async listRuns() { return (await apiClient.get<PricingSyncRun[]>('/admin/pricing-sync/runs', { headers: { 'Cache-Control': 'no-cache' } })).data },
  async getRun(id: number) { return (await apiClient.get<PricingSyncRun>(`/admin/pricing-sync/runs/${id}`, { headers: { 'Cache-Control': 'no-cache' } })).data },
  async run(scope?: PricingSyncScope) { return (await apiClient.post<PricingSyncRun>('/admin/pricing-sync/run', scope ? { scope } : {})).data },
  async preview(scope?: PricingSyncScope) { return (await apiClient.post<PricingSyncRun>('/admin/pricing-sync/preview', scope ? { scope } : {})).data },
  async cancel(id: number) { return (await apiClient.post(`/admin/pricing-sync/runs/${id}/cancel`)).data },
}

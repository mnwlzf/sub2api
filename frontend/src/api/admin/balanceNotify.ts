/**
 * Admin balance notification delivery log API.
 *
 * List responses omit the HTML email body; fetch a single record to inspect
 * the rendered message.
 */

import { apiClient } from '../client'
import type { PaginatedResponse } from '@/types'

export type BalanceNotifyThresholdType = 'fixed' | 'percentage'
export type BalanceNotifyTriggerSource = 'usage' | 'scheduled'
export type BalanceNotifyStatus = 'sent' | 'failed'

export interface BalanceNotifyLog {
  id: number
  created_at: string
  sent_at: string | null
  user_id: number | null
  username: string
  account_email: string
  recipient_email: string
  balance: number
  threshold: number
  threshold_type: BalanceNotifyThresholdType
  trigger_source: BalanceNotifyTriggerSource
  status: BalanceNotifyStatus
  subject: string
  error_message: string
}

export interface BalanceNotifyLogDetail extends BalanceNotifyLog {
  body: string
}

export interface BalanceNotifyLogQuery {
  page?: number
  page_size?: number
  q?: string
  status?: BalanceNotifyStatus
  trigger_source?: BalanceNotifyTriggerSource
}

export type BalanceNotifyLogListResponse = PaginatedResponse<BalanceNotifyLog>

/**
 * List balance notification delivery logs (paginated, filterable).
 */
export async function list(params: BalanceNotifyLogQuery): Promise<BalanceNotifyLogListResponse> {
  const { data } = await apiClient.get('/admin/balance-notify/logs', { params })
  return data
}

/**
 * Get a single delivery log entry including the HTML email body.
 */
export async function get(id: number): Promise<BalanceNotifyLogDetail> {
  const { data } = await apiClient.get(`/admin/balance-notify/logs/${id}`)
  return data
}

export const balanceNotifyAPI = {
  list,
  get
}

export default balanceNotifyAPI

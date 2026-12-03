/**
 * Admin Cursor API endpoints
 */

import { apiClient } from '../client'
import type { Account } from '@/types'

export interface CursorAuthUrlResponse {
  auth_url: string
  session_id: string
}

export interface CursorGenerateAuthUrlRequest {
  proxy_id?: number
  redirect_uri?: string
}

export interface CursorExchangeCodeRequest {
  session_id: string
  code: string
  state: string
  redirect_uri?: string
  proxy_id?: number
  name?: string
  concurrency?: number
  priority?: number
  group_ids?: number[]
}

export interface CursorImportTokensRequest {
  access_token: string
  refresh_token: string
  proxy_id?: number
  name: string
  concurrency?: number
  priority?: number
  group_ids?: number[]
}

export interface CursorTokenInfo {
  access_token?: string
  refresh_token?: string
  id_token?: string
  expires_at?: number
  email?: string
  plan_type?: string
  [key: string]: unknown
}

export interface CursorQuotaResponse {
  usage?: {
    planUsage?: {
      totalPercentUsed?: number
      limit?: number
      remaining?: number
    }
  }
  plan?: {
    planInfo?: {
      planName?: string
      includedAmountCents?: number
      price?: string
    }
  }
}

export async function generateAuthUrl(
  payload: CursorGenerateAuthUrlRequest
): Promise<CursorAuthUrlResponse> {
  const { data } = await apiClient.post<CursorAuthUrlResponse>(
    '/admin/cursor/generate-auth-url',
    payload
  )
  return data
}

export async function exchangeCode(payload: CursorExchangeCodeRequest): Promise<Account> {
  const { data } = await apiClient.post<Account>('/admin/cursor/exchange-code', payload)
  return data
}

export async function exchangeCodeTokens(
  payload: Omit<CursorExchangeCodeRequest, 'name' | 'concurrency' | 'priority' | 'group_ids'>
): Promise<CursorTokenInfo> {
  const { data } = await apiClient.post<CursorTokenInfo>('/admin/cursor/exchange-code-tokens', payload)
  return data
}

export async function importTokens(payload: CursorImportTokensRequest): Promise<Account> {
  const { data } = await apiClient.post<Account>('/admin/cursor/import-tokens', payload)
  return data
}

export async function refreshAccountToken(accountId: number): Promise<Account> {
  const { data } = await apiClient.post<Account>(`/admin/cursor/accounts/${accountId}/refresh`)
  return data
}

export async function getAccountQuota(accountId: number): Promise<CursorQuotaResponse> {
  const { data } = await apiClient.get<CursorQuotaResponse>(
    `/admin/cursor/accounts/${accountId}/quota`
  )
  return data
}

export default {
  generateAuthUrl,
  exchangeCode,
  exchangeCodeTokens,
  importTokens,
  refreshAccountToken,
  getAccountQuota
}

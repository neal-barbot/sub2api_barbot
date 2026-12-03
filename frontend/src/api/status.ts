/**
 * Public service status API (no auth required).
 */

import { apiClient } from './client'
import type { UserMonitorDetail, UserMonitorListResponse } from './channelMonitor'

export async function listPublicServices(options?: {
  signal?: AbortSignal
}): Promise<UserMonitorListResponse> {
  const { data } = await apiClient.get<UserMonitorListResponse>('/status/services', {
    signal: options?.signal,
  })
  return data
}

export async function getPublicServiceDetail(id: number): Promise<UserMonitorDetail> {
  const { data } = await apiClient.get<UserMonitorDetail>(`/status/services/${id}`)
  return data
}

import { apiRequest } from '@/lib/api'

export type Merchant = {
  id: string
  sellerId: string
  nick?: string
  avatar?: string
  itemCount: number
  soldCount: number
  fans?: number
  location?: string
  lastSyncAt?: string
}

export type MerchantFollow = {
  id: string
  merchantId: string
  sellerId: string
  enabled: boolean
  intervalSec: number
  note?: string
  pending: boolean
}

export async function listMerchants(params?: { q?: string; page?: number; size?: number }) {
  const sp = new URLSearchParams()
  if (params?.q) sp.set('q', params.q)
  if (params?.page) sp.set('page', String(params.page))
  if (params?.size) sp.set('size', String(params.size))
  const q = sp.toString()
  return apiRequest<{ list: Merchant[]; total: number }>(
    `/api/v1/merchants${q ? `?${q}` : ''}`
  )
}

export async function createMerchant(body: {
  sellerId: string
  nick?: string
  itemCount?: number
  soldCount?: number
}) {
  return apiRequest<Merchant>('/api/v1/merchants', { method: 'POST', body })
}

export async function updateMerchant(
  id: string,
  body: { nick?: string; itemCount?: number; soldCount?: number }
) {
  return apiRequest<Merchant>(`/api/v1/merchants/${id}`, { method: 'PATCH', body })
}

export async function deleteMerchant(id: string) {
  return apiRequest(`/api/v1/merchants/${id}`, { method: 'DELETE' })
}

export async function batchDeleteMerchants(ids: string[]) {
  return apiRequest<{ deleted: number }>('/api/v1/merchants/batch-delete', {
    method: 'POST',
    body: { ids },
  })
}

export async function fetchMerchant(id: string) {
  return apiRequest<{ jobId: string; pool: string }>(`/api/v1/merchants/${id}/fetch`, {
    method: 'POST',
  })
}

export async function listFollows(params?: {
  page?: number
  size?: number
  pending?: boolean
}) {
  const sp = new URLSearchParams()
  if (params?.page) sp.set('page', String(params.page))
  if (params?.size) sp.set('size', String(params.size))
  if (params?.pending) sp.set('pending', '1')
  const q = sp.toString()
  return apiRequest<{ list: MerchantFollow[]; total: number }>(
    `/api/v1/merchants/follows${q ? `?${q}` : ''}`
  )
}

export async function createFollow(body: { sellerId: string; note?: string; intervalSec?: number }) {
  return apiRequest<MerchantFollow>('/api/v1/merchants/follows', { method: 'POST', body })
}

export async function updateFollow(
  id: string,
  body: { enabled?: boolean; note?: string; intervalSec?: number; pending?: boolean }
) {
  return apiRequest<MerchantFollow>(`/api/v1/merchants/follows/${id}`, {
    method: 'PATCH',
    body,
  })
}

export async function deleteFollow(id: string) {
  return apiRequest(`/api/v1/merchants/follows/${id}`, { method: 'DELETE' })
}

export async function batchDeleteFollows(ids: string[]) {
  return apiRequest<{ deleted: number }>('/api/v1/merchants/follows/batch-delete', {
    method: 'POST',
    body: { ids },
  })
}

export async function scoutFollow(id: string) {
  return apiRequest<{ jobId: string }>(`/api/v1/merchants/follows/${id}/scout`, {
    method: 'POST',
  })
}

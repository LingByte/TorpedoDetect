import { apiRequest } from '@/lib/api'

export type Watch = {
  id: string
  name: string
  keyword: string
  pages: number
  intervalSec: number
  status: number
  minPrice?: number
  maxPrice?: number
}

export async function listWatches(params?: {
  q?: string
  page?: number
  size?: number
}) {
  const sp = new URLSearchParams()
  if (params?.q) sp.set('q', params.q)
  if (params?.page) sp.set('page', String(params.page))
  if (params?.size) sp.set('size', String(params.size))
  const q = sp.toString()
  return apiRequest<{ list: Watch[]; total: number }>(
    `/api/v1/watches${q ? `?${q}` : ''}`
  )
}

export async function createWatch(body: {
  keyword: string
  name?: string
  pages?: number
  intervalSec?: number
}) {
  return apiRequest<Watch>('/api/v1/watches', { method: 'POST', body })
}

export async function updateWatch(
  id: string,
  body: { name?: string; keyword?: string; pages?: number; intervalSec?: number; status?: number }
) {
  return apiRequest<Watch>(`/api/v1/watches/${id}`, { method: 'PATCH', body })
}

export async function deleteWatch(id: string) {
  return apiRequest(`/api/v1/watches/${id}`, { method: 'DELETE' })
}

export async function batchDeleteWatches(ids: string[]) {
  return apiRequest<{ deleted: number }>('/api/v1/watches/batch-delete', {
    method: 'POST',
    body: { ids },
  })
}

export async function scanWatch(id: string) {
  return apiRequest<{ jobId: string }>(`/api/v1/watches/${id}/scan`, { method: 'POST' })
}

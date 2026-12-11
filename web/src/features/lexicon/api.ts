import { apiRequest } from '@/lib/api'

export type LexiconTerm = {
  id: string
  term: string
  count: number
  source?: string
  probeOk: boolean
}

export async function listLexicon(params?: { q?: string; page?: number; size?: number }) {
  const sp = new URLSearchParams()
  if (params?.q) sp.set('q', params.q)
  sp.set('page', String(params?.page ?? 1))
  sp.set('size', String(params?.size ?? 20))
  return apiRequest<{ list: LexiconTerm[]; total: number }>(
    `/api/v1/market/lexicon?${sp.toString()}`
  )
}

export async function createLexiconTerm(body: { term: string; source?: string }) {
  return apiRequest<LexiconTerm>('/api/v1/market/lexicon', { method: 'POST', body })
}

export async function updateLexiconTerm(
  id: string,
  body: { count?: number; probeOk?: boolean; source?: string }
) {
  return apiRequest<LexiconTerm>(`/api/v1/market/lexicon/${id}`, { method: 'PATCH', body })
}

export async function deleteLexiconTerm(id: string) {
  return apiRequest(`/api/v1/market/lexicon/${id}`, { method: 'DELETE' })
}

export async function batchDeleteLexiconTerms(ids: string[]) {
  return apiRequest<{ deleted: number }>('/api/v1/market/lexicon/batch-delete', {
    method: 'POST',
    body: { ids },
  })
}

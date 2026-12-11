import { apiRequest } from '@/lib/api'
import type { BriefPayload, MarketReport } from './api'

export type Track = {
  id: string
  name: string
  seedKeywords: string
  enabled: boolean
  intervalSec: number
  seedIndex: number
  note?: string
  lastProbeAt?: string
  nextProbeAt?: string
  lastBriefAt?: string
}

export function parseSeeds(raw?: string): string[] {
  if (!raw) return []
  const t = raw.trim()
  if (!t) return []
  if (t.startsWith('[')) {
    try {
      const arr = JSON.parse(t) as unknown
      if (Array.isArray(arr)) return arr.map(String).filter(Boolean)
    } catch {
      /* fallthrough */
    }
  }
  return t.split(',').map((s) => s.trim()).filter(Boolean)
}

export async function listTracks(params?: { page?: number; size?: number; q?: string }) {
  const sp = new URLSearchParams()
  if (params?.page) sp.set('page', String(params.page))
  if (params?.size) sp.set('size', String(params.size))
  if (params?.q) sp.set('q', params.q)
  const q = sp.toString()
  return apiRequest<{ list: Track[]; total: number }>(
    `/api/v1/tracks${q ? `?${q}` : ''}`
  )
}

export async function createTrack(body: {
  name: string
  seedKeywords: string[]
  intervalSec?: number
  note?: string
}) {
  return apiRequest<Track>('/api/v1/tracks', { method: 'POST', body })
}

export async function updateTrack(
  id: string,
  body: { name?: string; seedKeywords?: string[]; enabled?: boolean; intervalSec?: number; note?: string }
) {
  return apiRequest<Track>(`/api/v1/tracks/${id}`, { method: 'PATCH', body })
}

export async function deleteTrack(id: string) {
  return apiRequest(`/api/v1/tracks/${id}`, { method: 'DELETE' })
}

export async function startTrack(id: string) {
  return apiRequest<{ trackId: string; jobIds: string[]; scope: string; message: string }>(
    `/api/v1/tracks/${id}/start`,
    { method: 'POST' }
  )
}

export async function generateTrackBrief(id: string) {
  return apiRequest<{
    brief: BriefPayload
    report: MarketReport
    riskTags: string[]
  }>(`/api/v1/tracks/${id}/brief`, { method: 'POST' })
}

export async function getTrackReport(trackId: string) {
  return apiRequest<{ report: MarketReport; riskTags: string[] }>(
    `/api/v1/market/report?scope=${encodeURIComponent(`track:${trackId}`)}`
  )
}

export async function getTrackBrief(trackId: string) {
  return apiRequest<BriefPayload | null>(
    `/api/v1/market/brief?scope=${encodeURIComponent(`track:${trackId}`)}`
  )
}

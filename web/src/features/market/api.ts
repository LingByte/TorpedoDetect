import { apiRequest } from '@/lib/api'

export type MerchantFollow = {
  id: string
  merchantId: string
  sellerId: string
  enabled: boolean
  intervalSec: number
  note?: string
  lastScanAt?: string
  nextScanAt?: string
  pending: boolean
}

export type Listing = {
  id: string
  itemId: string
  title: string
  price: number
  wantCount: number
  browseCount: number
  heat: number
  sellerId?: string
  sellerNick?: string
  keyword?: string
  status: string
}

export type LexiconTerm = {
  id: string
  term: string
  count: number
  source?: string
  probeOk: boolean
}

export type BriefPayload = {
  id?: string
  scope: string
  enabled: boolean
  summary: string
  hotThemes: string[]
  recommendedBands: string[]
  risks: string[]
  actions: string[]
  riskTags: string[]
  model?: string
  note?: string
  generatedAt?: string
}

export type ExpandCandidate = {
  sellerId: string
  nick: string
  listingCount: number
  heatSum: number
  alreadyFollowed: boolean
  pending: boolean
}

export type MarketReport = {
  scope: string
  sampleSize: number
  priceMedian: number
  wantMedian: number
  heatMedian: number
  heatP90: number
  topHeat?: Listing[]
  bestBand?: {
    minPrice: number
    maxPrice: number
    supply: number
    opportunityScore: number
  }
  clusters?: { term: string; listingCount: number; merchantCount: number }[]
  merchantPulse?: { sellerId: string; nick: string; listingCount: number }[]
  generatedNote?: string
}

export type Watch = {
  id: string
  name: string
  keyword: string
  pages: number
  intervalSec: number
  status: number
}

export async function listFollows(pending?: boolean) {
  const sp = new URLSearchParams()
  if (pending) sp.set('pending', '1')
  sp.set('page', '1')
  sp.set('size', '20')
  return apiRequest<{ list: MerchantFollow[]; total: number }>(
    `/api/v1/merchants/follows?${sp.toString()}`
  )
}

export async function createFollow(body: {
  sellerId: string
  note?: string
  intervalSec?: number
}) {
  return apiRequest<MerchantFollow>('/api/v1/merchants/follows', {
    method: 'POST',
    body,
  })
}

export async function deleteFollow(id: string) {
  return apiRequest(`/api/v1/merchants/follows/${id}`, { method: 'DELETE' })
}

export async function scoutFollow(id: string) {
  return apiRequest<{ jobId: string; pool: string; kind: string }>(
    `/api/v1/merchants/follows/${id}/scout`,
    { method: 'POST' }
  )
}

export async function listListings(params?: { q?: string; page?: number }) {
  const sp = new URLSearchParams()
  if (params?.q) sp.set('q', params.q)
  if (params?.page) sp.set('page', String(params.page))
  const q = sp.toString()
  return apiRequest<{ list: Listing[]; total: number }>(
    `/api/v1/market/listings${q ? `?${q}` : ''}`
  )
}

export async function listLexicon() {
  return apiRequest<LexiconTerm[]>('/api/v1/market/lexicon')
}

export async function getReport(scope = 'global') {
  return apiRequest<{ report: MarketReport; riskTags: string[] }>(
    `/api/v1/market/report?scope=${encodeURIComponent(scope)}`
  )
}

export async function getBrief() {
  return apiRequest<BriefPayload | null>('/api/v1/market/brief')
}

export async function generateBrief() {
  return apiRequest<{
    brief: BriefPayload
    report: MarketReport
    riskTags: string[]
  }>('/api/v1/market/brief', { method: 'POST' })
}

export async function coldStart(keyword: string, pages = 1, trackId?: string | number) {
  return apiRequest<{ jobId: string; pool: string; kind: string; message: string }>(
    '/api/v1/market/cold-start',
    {
      method: 'POST',
      body: {
        keyword,
        pages,
        trackId: trackId ? Number(trackId) : undefined,
      },
    }
  )
}

export async function enqueueEnrich(limit = 15) {
  return apiRequest<{ jobId: string; pool: string }>('/api/v1/market/enrich?limit=' + limit, {
    method: 'POST',
  })
}

export async function mirrorBackfill(limit = 100) {
  return apiRequest<{
    listingCovers: number
    listingGalleries: number
    merchantAvatars: number
    errors: number
    scanned: number
  }>(`/api/v1/market/mirror-backfill?limit=${limit}`, { method: 'POST' })
}

export async function listExpand() {
  return apiRequest<ExpandCandidate[]>('/api/v1/market/expand')
}

export async function confirmExpand(sellerId: string) {
  return apiRequest('/api/v1/market/expand/confirm', {
    method: 'POST',
    body: { sellerId },
  })
}

export async function rejectExpand(sellerId: string) {
  return apiRequest('/api/v1/market/expand/reject', {
    method: 'POST',
    body: { sellerId },
  })
}

export async function queueExpand(sellerId: string) {
  return apiRequest('/api/v1/market/expand/queue', {
    method: 'POST',
    body: { sellerId },
  })
}

export async function listWatches() {
  return apiRequest<{ list: Watch[]; total: number }>('/api/v1/watches')
}

export async function promoteWatch(
  keyword: string,
  name?: string,
  trackId?: string | number
) {
  return apiRequest<Watch>('/api/v1/watches/promote', {
    method: 'POST',
    body: {
      keyword,
      name,
      trackId: trackId ? Number(trackId) : undefined,
    },
  })
}

export async function scanWatch(id: string) {
  return apiRequest(`/api/v1/watches/${id}/scan`, { method: 'POST' })
}

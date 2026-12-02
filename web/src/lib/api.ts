export type ApiEnvelope<T> = {
  code: number | string
  msg: string
  data: T
}

export type Page<T> = {
  list: T[]
  total: number
  page: number
  size: number
  total_page?: number
}

export type Watch = {
  id: string
  name: string
  keyword: string
  pages: number
  minPrice?: number
  maxPrice?: number
  intervalSec: number
  status: number
  lastScannedAt?: string
  nextScanAt?: string
  createdAt: string
}

export type Listing = {
  id: string
  itemId: string
  title: string
  price: number
  wantCount: number
  browseCount: number
  collectCount: number
  heat: number
  location?: string
  sellerNick?: string
  imageUrl?: string
  itemUrl?: string
  keyword?: string
  lastSeenAt: string
  firstSeenAt?: string
  publishedAt?: string
}

export type ScanRun = {
  id: string
  watchId: string
  keyword: string
  status: string
  fetched: number
  createdCount: number
  updatedCount: number
  errorMessage?: string
  startedAt?: string
  finishedAt?: string
}

export type MarketReport = {
  keyword: string
  sampleSize: number
  priceMedian: number
  wantMedian: number
  heatMedian: number
  heatP90: number
  topHeat: Listing[]
  priceBands: Array<{
    minPrice: number
    maxPrice: number
    supply: number
    wantMedian: number
    priceMedian: number
    heatMedian: number
    opportunityScore: number
  }>
  bestBand?: {
    minPrice: number
    maxPrice: number
    supply: number
    opportunityScore: number
    wantMedian: number
  }
  generatedNote: string
}

function isSuccessCode(code: number | string) {
  return code === 200 || code === 0 || code === 'OK' || code === 'SUCCESS' || code === '200'
}

/** Snowflake IDs must stay strings — JS Number loses precision above 2^53-1. */
export function snowflakeId(id: unknown): string {
  if (typeof id === 'string' && id.trim() !== '') return id.trim()
  if (typeof id === 'number') {
    throw new Error('收到数字型雪花 ID（精度已丢失）。请强制刷新页面（Cmd+Shift+R）后重试。')
  }
  throw new Error('无效的资源 ID')
}

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const res = await fetch(path, {
    ...init,
    headers: {
      'Content-Type': 'application/json',
      ...(init?.headers || {}),
    },
  })
  const body = (await res.json()) as ApiEnvelope<T>
  if (!res.ok || !isSuccessCode(body.code)) {
    throw new Error(body.msg || `request failed: ${res.status}`)
  }
  return body.data
}

function normalizeWatch(w: Watch): Watch {
  return { ...w, id: snowflakeId(w.id) }
}

function normalizeListing(l: Listing): Listing {
  return { ...l, id: snowflakeId(l.id) }
}

function normalizeScan(s: ScanRun): ScanRun {
  return { ...s, id: snowflakeId(s.id), watchId: snowflakeId(s.watchId) }
}

export const api = {
  status: () => request<{ collector: string; mode: string; note: string }>('/api/v1/radar/status'),
  session: () =>
    request<{
      available: boolean
      loggedIn: boolean
      userId?: string
      nick?: string
      profileDir?: string
      inCooldown?: boolean
      loginPending?: boolean
      loginError?: string
      loginUrl?: string
      note?: string
    }>('/api/v1/radar/session'),
  loginSession: () =>
    request<{
      started?: boolean
      loginPending?: boolean
      loginUrl?: string
      loggedIn: boolean
      userId?: string
      nick?: string
      hint?: string
    }>('/api/v1/radar/session/login', {
      method: 'POST',
    }),
  clearSession: () => request<{ cleared: boolean }>('/api/v1/radar/session', { method: 'DELETE' }),
  listWatches: async () => {
    const page = await request<Page<Watch>>('/api/v1/radar/watches?page=1&size=50')
    return { ...page, list: (page.list || []).map(normalizeWatch) }
  },
  createWatch: async (payload: { name: string; keyword: string; pages?: number; intervalSec?: number }) =>
    normalizeWatch(await request<Watch>('/api/v1/radar/watches', { method: 'POST', body: JSON.stringify(payload) })),
  scanWatch: (id: string) =>
    request<ScanRun>(`/api/v1/radar/watches/${encodeURIComponent(snowflakeId(id))}/scan`, { method: 'POST' }),
  deleteWatch: (id: string) =>
    request<{ deleted: boolean }>(`/api/v1/radar/watches/${encodeURIComponent(snowflakeId(id))}`, {
      method: 'DELETE',
    }),
  listListings: async (keyword = '', sort = 'heat', pageNo = 1, size = 24) => {
    const page = await request<Page<Listing>>(
      `/api/v1/radar/listings?page=${pageNo}&size=${size}&sort=${encodeURIComponent(sort)}&keyword=${encodeURIComponent(keyword)}`,
    )
    return { ...page, list: (page.list || []).map(normalizeListing) }
  },
  report: (keyword: string) => request<MarketReport>(`/api/v1/radar/report?keyword=${encodeURIComponent(keyword)}`),
  listScans: async () => {
    const page = await request<Page<ScanRun>>('/api/v1/radar/scans?page=1&size=20')
    return { ...page, list: (page.list || []).map(normalizeScan) }
  },
}

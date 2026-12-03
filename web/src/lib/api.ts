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
  description?: string
  price: number
  originalPrice?: number
  wantCount: number
  browseCount: number
  collectCount: number
  heat: number
  location?: string
  sellerNick?: string
  imageUrl?: string
  imageUrls?: string[]
  itemUrl?: string
  category?: string
  conditionLabel?: string
  keyword?: string
  status?: string
  lastSeenAt: string
  firstSeenAt?: string
  publishedAt?: string
  detailFetchedAt?: string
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

export type SessionSlot = {
  id: string
  name?: string
  available?: boolean
  enabled?: boolean
  loggedIn?: boolean
  userId?: string
  nick?: string
  profileDir?: string
  inCooldown?: boolean
  needVerify?: boolean
  verifyUrl?: string
  loginPending?: boolean
  loginError?: string
  loginUrl?: string
  qrImage?: string
}

export type Merchant = {
  id: string
  sellerId: string
  nick: string
  location?: string
  listingCount: number
  firstSeenAt: string
  lastSeenAt: string
  lastNewItemAt?: string
  lastNewItemId?: string
}

export type MerchantEvent = {
  id: string
  sellerId: string
  itemId: string
  event: string
  payload?: string
  occurredAt: string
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

export type OpportunityBrief = {
  enabled: boolean
  summary?: string
  hotThemes?: string[]
  recommendedBands?: string[]
  risks?: string[]
  actions?: string[]
  model?: string
  generatedAt?: string
  note?: string
}

export type OpportunityBriefResult = {
  report: MarketReport
  brief: OpportunityBrief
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
      id?: string
      name?: string
      available: boolean
      loggedIn: boolean
      enabled?: boolean
      userId?: string
      nick?: string
      profileDir?: string
      inCooldown?: boolean
      needVerify?: boolean
      verifyUrl?: string
      loginPending?: boolean
      loginError?: string
      loginUrl?: string
      qrImage?: string
      note?: string
    }>('/api/v1/radar/session'),
  listSessions: async () => {
    const page = await request<Page<SessionSlot>>('/api/v1/radar/sessions')
    return { ...page, list: (page.list || []).map((s) => ({ ...s, id: snowflakeId(s.id) })) }
  },
  createSession: (name: string) =>
    request<SessionSlot>('/api/v1/radar/sessions', { method: 'POST', body: JSON.stringify({ name }) }),
  loginSessionById: (id: string) =>
    request<{
      id?: string
      started?: boolean
      loginPending?: boolean
      loginUrl?: string
      qrImage?: string
      loggedIn: boolean
      userId?: string
      nick?: string
      hint?: string
    }>(`/api/v1/radar/sessions/${encodeURIComponent(snowflakeId(id))}/login`, { method: 'POST' }),
  resumeSession: (id: string) =>
    request<SessionSlot>(`/api/v1/radar/sessions/${encodeURIComponent(snowflakeId(id))}/resume`, {
      method: 'POST',
    }),
  updateSession: (id: string, body: { name?: string; enabled?: boolean }) =>
    request<SessionSlot>(`/api/v1/radar/sessions/${encodeURIComponent(snowflakeId(id))}`, {
      method: 'PUT',
      body: JSON.stringify(body),
    }),
  deleteSession: (id: string) =>
    request<{ deleted: boolean }>(`/api/v1/radar/sessions/${encodeURIComponent(snowflakeId(id))}`, {
      method: 'DELETE',
    }),
  loginSession: () =>
    request<{
      started?: boolean
      loginPending?: boolean
      loginUrl?: string
      qrImage?: string
      loggedIn: boolean
      userId?: string
      nick?: string
      hint?: string
    }>('/api/v1/radar/session/login', {
      method: 'POST',
    }),
  clearSession: () => request<{ cleared: boolean }>('/api/v1/radar/session', { method: 'DELETE' }),
  listMerchants: async (keyword = '') => {
    const page = await request<Page<Merchant>>(
      `/api/v1/radar/merchants?page=1&size=50&keyword=${encodeURIComponent(keyword)}`,
    )
    return { ...page, list: page.list || [] }
  },
  getMerchant: (sellerId: string) =>
    request<{ merchant: Merchant; events: MerchantEvent[] }>(
      `/api/v1/radar/merchants/${encodeURIComponent(sellerId)}`,
    ),
  listMerchantListings: async (sellerId: string) => {
    const page = await request<Page<Listing>>(
      `/api/v1/radar/merchants/${encodeURIComponent(sellerId)}/listings?page=1&size=40`,
    )
    return { ...page, list: (page.list || []).map(normalizeListing) }
  },
  listWatches: async () => {
    const page = await request<Page<Watch>>('/api/v1/radar/watches?page=1&size=50')
    return { ...page, list: (page.list || []).map(normalizeWatch) }
  },
  createWatch: async (payload: { name: string; keyword: string; pages?: number; intervalSec?: number }) =>
    normalizeWatch(await request<Watch>('/api/v1/radar/watches', { method: 'POST', body: JSON.stringify(payload) })),
  scanWatch: async (id: string) =>
    normalizeScan(
      await request<ScanRun>(`/api/v1/radar/watches/${encodeURIComponent(snowflakeId(id))}/scan`, {
        method: 'POST',
      }),
    ),
  getScan: async (id: string) =>
    normalizeScan(
      await request<ScanRun>(`/api/v1/radar/scans/${encodeURIComponent(snowflakeId(id))}`),
    ),
  /** Poll until scan reaches success/failed (list+detail async job). */
  waitScan: async (id: string, opts?: { intervalMs?: number; timeoutMs?: number; onUpdate?: (s: ScanRun) => void }) => {
    const interval = opts?.intervalMs ?? 2000
    const timeout = opts?.timeoutMs ?? 12 * 60 * 1000
    const started = Date.now()
    let last = await api.getScan(id)
    opts?.onUpdate?.(last)
    while (
      last.status === 'pending' ||
      last.status === 'running' ||
      last.status === 'enriching'
    ) {
      if (Date.now() - started > timeout) {
        throw new Error('扫描超时：后台任务仍在进行，可稍后在概览查看扫描记录')
      }
      await new Promise((r) => setTimeout(r, interval))
      last = await api.getScan(id)
      opts?.onUpdate?.(last)
    }
    return last
  },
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
  report: async (keyword: string) => {
    const r = await request<MarketReport>(
      `/api/v1/radar/report?keyword=${encodeURIComponent(keyword)}`,
    )
    return {
      ...r,
      topHeat: (r.topHeat || []).map(normalizeListing),
      priceBands: r.priceBands || [],
    }
  },
  opportunityBrief: async (keyword: string, topN = 15) => {
    const out = await request<OpportunityBriefResult>('/api/v1/radar/opportunity/brief', {
      method: 'POST',
      body: JSON.stringify({ keyword, topN }),
    })
    const report = out.report || ({} as MarketReport)
    return {
      ...out,
      report: {
        ...report,
        topHeat: (report.topHeat || []).map(normalizeListing),
        priceBands: report.priceBands || [],
      },
    }
  },
  listScans: async () => {
    const page = await request<Page<ScanRun>>('/api/v1/radar/scans?page=1&size=20')
    return { ...page, list: (page.list || []).map(normalizeScan) }
  },
}

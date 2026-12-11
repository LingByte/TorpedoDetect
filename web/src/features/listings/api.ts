import { apiRequest } from '@/lib/api'

export type Listing = {
  id: string
  itemId: string
  title: string
  description?: string
  price: number
  originalPrice?: number
  wantCount: number
  browseCount: number
  collectCount?: number
  heat: number
  location?: string
  sellerId?: string
  sellerNick?: string
  imageUrl?: string
  imageUrls?: string
  itemUrl?: string
  category?: string
  conditionLabel?: string
  keyword?: string
  status: string
  lastSeenAt?: string
  firstSeenAt?: string
  detailFetchedAt?: string
}

export async function getListing(id: string) {
  return apiRequest<Listing>(`/api/v1/market/listings/${id}`)
}

export async function listListings(params?: {
  q?: string
  sellerId?: string
  status?: string
  page?: number
  size?: number
  sort?: string
}) {
  const sp = new URLSearchParams()
  if (params?.q) sp.set('q', params.q)
  if (params?.sellerId) sp.set('sellerId', params.sellerId)
  if (params?.status) sp.set('status', params.status)
  if (params?.page) sp.set('page', String(params.page))
  if (params?.size) sp.set('size', String(params.size))
  if (params?.sort) sp.set('sort', params.sort)
  const q = sp.toString()
  return apiRequest<{ list: Listing[]; total: number }>(
    `/api/v1/market/listings${q ? `?${q}` : ''}`
  )
}

export async function createListing(body: {
  itemId: string
  title: string
  price?: number
  sellerId?: string
  sellerNick?: string
  keyword?: string
}) {
  return apiRequest<Listing>('/api/v1/market/listings', { method: 'POST', body })
}

export async function updateListing(
  id: string,
  body: { title?: string; price?: number; keyword?: string; status?: string }
) {
  return apiRequest<Listing>(`/api/v1/market/listings/${id}`, {
    method: 'PATCH',
    body,
  })
}

export async function deleteListing(id: string) {
  return apiRequest(`/api/v1/market/listings/${id}`, { method: 'DELETE' })
}

export async function batchDeleteListings(ids: string[]) {
  return apiRequest<{ deleted: number }>('/api/v1/market/listings/batch-delete', {
    method: 'POST',
    body: { ids },
  })
}

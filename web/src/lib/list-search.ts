/** 管理列表默认每页条数（与后端 size 默认对齐） */
export const DEFAULT_PAGE_SIZE = 20

export type ListSearchParams = {
  page?: number
  pageSize?: number
  q?: string
}

function asPositiveInt(v: unknown): number | undefined {
  if (typeof v === 'number' && Number.isFinite(v) && v > 0) {
    return Math.floor(v)
  }
  if (typeof v === 'string' && v.trim() !== '') {
    const n = Number(v)
    if (Number.isFinite(n) && n > 0) return Math.floor(n)
  }
  return undefined
}

/** TanStack Router validateSearch：把 query 收成 number，供 useTableUrlState 使用 */
export function validateListSearch(
  search: Record<string, unknown>
): ListSearchParams {
  return {
    page: asPositiveInt(search.page),
    pageSize: asPositiveInt(search.pageSize),
    q: typeof search.q === 'string' && search.q !== '' ? search.q : undefined,
  }
}

export type DualListSearchParams = ListSearchParams & {
  fPage?: number
  fPageSize?: number
}

/** 商家页：商家分页 + 订阅分页 */
export function validateDualListSearch(
  search: Record<string, unknown>
): DualListSearchParams {
  return {
    ...validateListSearch(search),
    fPage: asPositiveInt(search.fPage),
    fPageSize: asPositiveInt(search.fPageSize),
  }
}

export type JobsSearchParams = ListSearchParams & {
  status?: string
}

export function validateJobsSearch(
  search: Record<string, unknown>
): JobsSearchParams {
  const status =
    typeof search.status === 'string' && search.status !== ''
      ? search.status
      : undefined
  return {
    ...validateListSearch(search),
    status: status && status !== 'all' ? status : undefined,
  }
}

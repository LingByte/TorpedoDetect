import { useEffect, useMemo } from 'react'
import {
  getCoreRowModel,
  useReactTable,
  type ColumnDef,
  type Table,
} from '@tanstack/react-table'
import {
  type NavigateFn,
  useTableUrlState,
} from '@/hooks/use-table-url-state'
import { DEFAULT_PAGE_SIZE } from '@/lib/list-search'

const EMPTY_DATA: unknown[] = []
const EMPTY_COLUMNS: ColumnDef<unknown>[] = []

type UseServerPaginationOpts = {
  search: Record<string, unknown>
  navigate: NavigateFn
  total: number
  defaultPageSize?: number
  pageKey?: string
  pageSizeKey?: string
  /** 启用 URL 同步的 q（搜索框） */
  enableGlobalFilter?: boolean
  globalFilterKey?: string
}

/**
 * 服务端分页：复用 useTableUrlState + 最小 useReactTable，
 * 以便直接挂 DataTablePagination（默认每页 20，可选 pageSize）。
 */
export function useServerPagination(opts: UseServerPaginationOpts): {
  table: Table<unknown>
  page: number
  pageSize: number
  q: string
  setQ: (value: string) => void
} {
  const defaultPageSize = opts.defaultPageSize ?? DEFAULT_PAGE_SIZE
  const {
    pagination,
    onPaginationChange,
    ensurePageInRange,
    globalFilter,
    onGlobalFilterChange,
  } = useTableUrlState({
    search: opts.search,
    navigate: opts.navigate as NavigateFn,
    pagination: {
      defaultPage: 1,
      defaultPageSize,
      pageKey: opts.pageKey,
      pageSizeKey: opts.pageSizeKey,
    },
    globalFilter: {
      enabled: opts.enableGlobalFilter ?? false,
      key: opts.globalFilterKey ?? 'q',
    },
  })

  const pageCount = useMemo(() => {
    const size = pagination.pageSize || defaultPageSize
    return Math.max(1, Math.ceil((opts.total || 0) / size) || 1)
  }, [opts.total, pagination.pageSize, defaultPageSize])

  const table = useReactTable({
    data: EMPTY_DATA,
    columns: EMPTY_COLUMNS,
    pageCount,
    state: { pagination },
    onPaginationChange,
    manualPagination: true,
    getCoreRowModel: getCoreRowModel(),
  })

  useEffect(() => {
    ensurePageInRange(pageCount)
  }, [pageCount, ensurePageInRange])

  return {
    table,
    page: pagination.pageIndex + 1,
    pageSize: pagination.pageSize,
    q: globalFilter ?? '',
    setQ: (value: string) => {
      onGlobalFilterChange?.(value)
    },
  }
}

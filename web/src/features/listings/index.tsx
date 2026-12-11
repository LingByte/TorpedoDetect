import { useCallback, useEffect, useMemo, useState } from 'react'
import { getRouteApi } from '@tanstack/react-router'
import { Plus, RefreshCw, Trash2 } from 'lucide-react'
import { toast } from 'sonner'
import { ConfigDrawer } from '@/components/config-drawer'
import { DataTablePagination } from '@/components/data-table'
import { ImageLightbox } from '@/components/image-lightbox'
import { Header } from '@/components/layout/header'
import { Main } from '@/components/layout/main'
import { ProfileDropdown } from '@/components/profile-dropdown'
import { ThemeSwitch } from '@/components/theme-switch'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Input } from '@/components/ui/input'
import { useServerPagination } from '@/hooks/use-server-pagination'
import { ApiError } from '@/lib/api'
import {
  batchDeleteListings,
  createListing,
  deleteListing,
  listListings,
  updateListing,
  type Listing,
} from './api'
import { ListingDetailSheet } from './listing-detail-sheet'

const routeApi = getRouteApi('/_authenticated/listings/')

export function ListingsPage() {
  const search = routeApi.useSearch()
  const navigate = routeApi.useNavigate()
  const [rows, setRows] = useState<Listing[]>([])
  const [total, setTotal] = useState(0)
  const [loading, setLoading] = useState(true)
  const [itemId, setItemId] = useState('')
  const [title, setTitle] = useState('')
  const [price, setPrice] = useState('')
  const [selected, setSelected] = useState<Set<string>>(() => new Set())
  const [busy, setBusy] = useState(false)
  const [detailId, setDetailId] = useState<string | null>(null)
  const [detailOpen, setDetailOpen] = useState(false)

  const { table, page, pageSize, q, setQ } = useServerPagination({
    search,
    navigate,
    total,
    enableGlobalFilter: true,
  })

  const refresh = useCallback(async () => {
    setLoading(true)
    try {
      const data = await listListings({
        q: q.trim() || undefined,
        page,
        size: pageSize,
        sort: 'newest',
      })
      setRows(data?.list ?? [])
      setTotal(data?.total ?? 0)
      setSelected(new Set())
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : '加载商品失败')
    } finally {
      setLoading(false)
    }
  }, [q, page, pageSize])

  useEffect(() => {
    void refresh()
  }, [refresh])

  const allSelected = rows.length > 0 && selected.size === rows.length
  const selectedIds = useMemo(() => [...selected], [selected])

  const onCreate = async () => {
    if (!itemId.trim() || !title.trim()) {
      toast.error('需要商品 ID 和标题')
      return
    }
    try {
      await createListing({
        itemId: itemId.trim(),
        title: title.trim(),
        price: price ? Number(price) : 0,
      })
      toast.success('已入库')
      setItemId('')
      setTitle('')
      setPrice('')
      await refresh()
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : '创建失败')
    }
  }

  const onBatchDelete = async () => {
    if (selectedIds.length === 0) return
    if (!confirm(`确认删除选中的 ${selectedIds.length} 条商品？`)) return
    setBusy(true)
    try {
      const res = await batchDeleteListings(selectedIds)
      toast.success(`已删除 ${res.deleted} 条`)
      await refresh()
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : '批量删除失败')
    } finally {
      setBusy(false)
    }
  }

  return (
    <>
      <Header fixed>
        <div className='ms-auto flex items-center gap-2'>
          <ThemeSwitch />
          <ConfigDrawer />
          <ProfileDropdown />
        </div>
      </Header>
      <Main className='flex flex-1 flex-col gap-4'>
        <div className='flex flex-wrap items-end justify-between gap-2'>
          <div>
            <h2 className='text-2xl font-bold tracking-tight'>商品</h2>
            <p className='text-muted-foreground'>Listing 入库与维护（共 {total}）</p>
          </div>
          <div className='flex flex-wrap gap-2'>
            <Input
              className='w-40'
              placeholder='搜索标题/关键词'
              value={q}
              onChange={(e) => setQ(e.target.value)}
              onKeyDown={(e) => {
                if (e.key === 'Enter') void refresh()
              }}
            />
            <Button variant='outline' onClick={() => void refresh()} disabled={loading}>
              <RefreshCw className='size-4' />
              刷新
            </Button>
            <Button
              variant='destructive'
              disabled={busy || selectedIds.length === 0}
              onClick={() => void onBatchDelete()}
            >
              <Trash2 className='size-4' />
              批量删除{selectedIds.length > 0 ? ` (${selectedIds.length})` : ''}
            </Button>
          </div>
        </div>

        <div className='flex flex-wrap gap-2 rounded-md border p-3'>
          <Input className='w-36' placeholder='itemId' value={itemId} onChange={(e) => setItemId(e.target.value)} />
          <Input className='w-56' placeholder='标题' value={title} onChange={(e) => setTitle(e.target.value)} />
          <Input className='w-24' placeholder='价格' value={price} onChange={(e) => setPrice(e.target.value)} />
          <Button onClick={() => void onCreate()}>
            <Plus className='size-4' />
            新增/更新
          </Button>
        </div>

        <div className='flex items-center gap-2 text-sm'>
          <Checkbox
            checked={allSelected}
            onCheckedChange={(v) => {
              if (v === true) setSelected(new Set(rows.map((r) => r.id)))
              else setSelected(new Set())
            }}
            aria-label='全选'
          />
          <span className='text-muted-foreground'>全选当前页</span>
        </div>

        <ul className='divide-border rounded-md border'>
          {rows.length === 0 && (
            <li className='text-muted-foreground p-4 text-sm'>暂无商品</li>
          )}
          {rows.map((r) => (
            <li key={r.id} className='flex items-start justify-between gap-3 border-b p-3 text-sm last:border-0'>
              <Checkbox
                className='mt-4'
                checked={selected.has(r.id)}
                onCheckedChange={(v) => {
                  setSelected((prev) => {
                    const next = new Set(prev)
                    if (v === true) next.add(r.id)
                    else next.delete(r.id)
                    return next
                  })
                }}
                aria-label={`选择 ${r.title}`}
              />
              <button
                type='button'
                className='hover:bg-muted/40 flex min-w-0 flex-1 items-start gap-3 rounded-md text-left transition-colors'
                onClick={() => {
                  setDetailId(r.id)
                  setDetailOpen(true)
                }}
              >
                <ImageLightbox
                  src={r.imageUrl}
                  className='size-14'
                  empty='无图'
                />
                <div className='min-w-0 flex-1 py-0.5'>
                  <div className='truncate font-medium'>{r.title}</div>
                  <div className='text-muted-foreground'>
                    {r.itemId} · ¥{r.price} · 热度 {r.heat.toFixed?.(1) ?? r.heat} · 想要{' '}
                    {r.wantCount}
                    {r.sellerNick ? ` · ${r.sellerNick}` : ''}
                    {r.status !== 'active' ? ` · ${r.status}` : ''}
                  </div>
                </div>
              </button>
              <div className='flex shrink-0 gap-1'>
                <Button
                  size='sm'
                  variant='outline'
                  onClick={async () => {
                    const next = r.status === 'active' ? 'delisted' : 'active'
                    try {
                      await updateListing(r.id, { status: next })
                      await refresh()
                    } catch (err) {
                      toast.error(err instanceof ApiError ? err.message : '更新失败')
                    }
                  }}
                >
                  {r.status === 'active' ? '下架标记' : '恢复'}
                </Button>
                <Button
                  size='sm'
                  variant='ghost'
                  onClick={async () => {
                    try {
                      await deleteListing(r.id)
                      toast.success('已删除')
                      await refresh()
                    } catch (err) {
                      toast.error(err instanceof ApiError ? err.message : '删除失败')
                    }
                  }}
                >
                  <Trash2 className='size-4' />
                </Button>
              </div>
            </li>
          ))}
        </ul>

        <DataTablePagination table={table} className='mt-2' />

        <ListingDetailSheet
          listingId={detailId}
          open={detailOpen}
          onOpenChange={setDetailOpen}
        />
      </Main>
    </>
  )
}

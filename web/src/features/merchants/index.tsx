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
  batchDeleteFollows,
  batchDeleteMerchants,
  createFollow,
  createMerchant,
  deleteFollow,
  deleteMerchant,
  fetchMerchant,
  listFollows,
  listMerchants,
  scoutFollow,
  updateFollow,
  type Merchant,
  type MerchantFollow,
} from './api'

const routeApi = getRouteApi('/_authenticated/merchants/')

export function MerchantsPage() {
  const search = routeApi.useSearch()
  const navigate = routeApi.useNavigate()
  const [merchants, setMerchants] = useState<Merchant[]>([])
  const [follows, setFollows] = useState<MerchantFollow[]>([])
  const [total, setTotal] = useState(0)
  const [followTotal, setFollowTotal] = useState(0)
  const [sellerId, setSellerId] = useState('')
  const [nick, setNick] = useState('')
  const [loading, setLoading] = useState(true)
  const [selMerchants, setSelMerchants] = useState<Set<string>>(() => new Set())
  const [selFollows, setSelFollows] = useState<Set<string>>(() => new Set())
  const [busy, setBusy] = useState(false)

  const merchantPage = useServerPagination({
    search,
    navigate,
    total,
    enableGlobalFilter: true,
  })
  const followPage = useServerPagination({
    search,
    navigate,
    total: followTotal,
    pageKey: 'fPage',
    pageSizeKey: 'fPageSize',
  })

  const refresh = useCallback(async () => {
    setLoading(true)
    try {
      const [m, f] = await Promise.all([
        listMerchants({
          q: merchantPage.q.trim() || undefined,
          page: merchantPage.page,
          size: merchantPage.pageSize,
        }),
        listFollows({
          page: followPage.page,
          size: followPage.pageSize,
        }),
      ])
      setMerchants(m?.list ?? [])
      setTotal(m?.total ?? 0)
      setFollows(f?.list ?? [])
      setFollowTotal(f?.total ?? 0)
      setSelMerchants(new Set())
      setSelFollows(new Set())
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : '加载失败')
    } finally {
      setLoading(false)
    }
  }, [
    merchantPage.q,
    merchantPage.page,
    merchantPage.pageSize,
    followPage.page,
    followPage.pageSize,
  ])

  useEffect(() => {
    void refresh()
  }, [refresh])

  const merchantIds = useMemo(() => [...selMerchants], [selMerchants])
  const followIds = useMemo(() => [...selFollows], [selFollows])

  return (
    <>
      <Header fixed>
        <div className='ms-auto flex items-center gap-2'>
          <ThemeSwitch />
          <ConfigDrawer />
          <ProfileDropdown />
        </div>
      </Header>
      <Main className='flex flex-1 flex-col gap-6'>
        <div className='flex flex-wrap items-end justify-between gap-2'>
          <div>
            <h2 className='text-2xl font-bold tracking-tight'>商家 / 订阅</h2>
            <p className='text-muted-foreground'>Merchant 画像与 MerchantFollow 订阅</p>
          </div>
          <div className='flex gap-2'>
            <Input
              className='w-40'
              placeholder='搜索'
              value={merchantPage.q}
              onChange={(e) => merchantPage.setQ(e.target.value)}
            />
            <Button variant='outline' onClick={() => void refresh()} disabled={loading}>
              <RefreshCw className='size-4' />
              刷新
            </Button>
          </div>
        </div>

        <section className='space-y-3'>
          <div className='flex flex-wrap items-center justify-between gap-2'>
            <h3 className='font-semibold'>商家（{total}）</h3>
            <Button
              variant='destructive'
              size='sm'
              disabled={busy || merchantIds.length === 0}
              onClick={async () => {
                if (!confirm(`确认删除选中的 ${merchantIds.length} 个商家？`)) return
                setBusy(true)
                try {
                  const res = await batchDeleteMerchants(merchantIds)
                  toast.success(`已删除 ${res.deleted} 个商家`)
                  await refresh()
                } catch (err) {
                  toast.error(err instanceof ApiError ? err.message : '批量删除失败')
                } finally {
                  setBusy(false)
                }
              }}
            >
              <Trash2 className='size-4' />
              批量删除{merchantIds.length > 0 ? ` (${merchantIds.length})` : ''}
            </Button>
          </div>
          <div className='flex flex-wrap gap-2'>
            <Input className='w-40' placeholder='sellerId' value={sellerId} onChange={(e) => setSellerId(e.target.value)} />
            <Input className='w-32' placeholder='昵称' value={nick} onChange={(e) => setNick(e.target.value)} />
            <Button
              onClick={async () => {
                if (!sellerId.trim()) return toast.error('需要 sellerId')
                try {
                  await createMerchant({ sellerId: sellerId.trim(), nick: nick.trim() || undefined })
                  toast.success('商家已入库')
                  setSellerId('')
                  setNick('')
                  await refresh()
                } catch (err) {
                  toast.error(err instanceof ApiError ? err.message : '创建失败')
                }
              }}
            >
              <Plus className='size-4' />
              新增商家
            </Button>
            <Button
              variant='secondary'
              onClick={async () => {
                if (!sellerId.trim()) return toast.error('需要 sellerId')
                try {
                  await createFollow({ sellerId: sellerId.trim() })
                  toast.success('已订阅')
                  await refresh()
                } catch (err) {
                  toast.error(err instanceof ApiError ? err.message : '订阅失败')
                }
              }}
            >
              订阅该卖家
            </Button>
          </div>
          <div className='flex items-center gap-2 text-sm'>
            <Checkbox
              checked={merchants.length > 0 && selMerchants.size === merchants.length}
              onCheckedChange={(v) => {
                if (v === true) setSelMerchants(new Set(merchants.map((m) => m.id)))
                else setSelMerchants(new Set())
              }}
              aria-label='全选商家'
            />
            <span className='text-muted-foreground'>全选商家</span>
          </div>
          <ul className='divide-border rounded-md border'>
            {merchants.length === 0 && (
              <li className='text-muted-foreground p-3 text-sm'>暂无商家</li>
            )}
            {merchants.map((m) => (
              <li key={m.id} className='flex items-center justify-between gap-2 border-b p-3 text-sm last:border-0'>
                <Checkbox
                  checked={selMerchants.has(m.id)}
                  onCheckedChange={(v) => {
                    setSelMerchants((prev) => {
                      const next = new Set(prev)
                      if (v === true) next.add(m.id)
                      else next.delete(m.id)
                      return next
                    })
                  }}
                  aria-label={`选择 ${m.sellerId}`}
                />
                <ImageLightbox
                  src={m.avatar}
                  className='size-10 rounded-full'
                  empty='—'
                />
                <div className='min-w-0 flex-1'>
                  <div className='font-medium'>{m.nick || m.sellerId}</div>
                  <div className='text-muted-foreground'>
                    {m.sellerId} · 在售 {m.itemCount} · 已售 {m.soldCount}
                  </div>
                </div>
                <div className='flex gap-1'>
                  <Button
                    size='sm'
                    variant='outline'
                    title='从闲鱼拉昵称/头像/在售已售等商家资料；冷启动达标时还会自动订阅'
                    onClick={async () => {
                      try {
                        const res = await fetchMerchant(m.id)
                        toast.success(`画像任务 ${res.jobId}`)
                      } catch (err) {
                        toast.error(err instanceof ApiError ? err.message : '入队失败')
                      }
                    }}
                  >
                    刷新画像
                  </Button>
                  <Button
                    size='sm'
                    variant='ghost'
                    onClick={async () => {
                      await deleteMerchant(m.id)
                      await refresh()
                    }}
                  >
                    <Trash2 className='size-4' />
                  </Button>
                </div>
              </li>
            ))}
          </ul>
          <DataTablePagination table={merchantPage.table} />
        </section>

        <section className='space-y-3'>
          <div className='flex flex-wrap items-center justify-between gap-2'>
            <h3 className='font-semibold'>订阅（{followTotal}）</h3>
            <Button
              variant='destructive'
              size='sm'
              disabled={busy || followIds.length === 0}
              onClick={async () => {
                if (!confirm(`确认删除选中的 ${followIds.length} 条订阅？`)) return
                setBusy(true)
                try {
                  const res = await batchDeleteFollows(followIds)
                  toast.success(`已删除 ${res.deleted} 条订阅`)
                  await refresh()
                } catch (err) {
                  toast.error(err instanceof ApiError ? err.message : '批量删除失败')
                } finally {
                  setBusy(false)
                }
              }}
            >
              <Trash2 className='size-4' />
              批量删除{followIds.length > 0 ? ` (${followIds.length})` : ''}
            </Button>
          </div>
          <div className='flex items-center gap-2 text-sm'>
            <Checkbox
              checked={follows.length > 0 && selFollows.size === follows.length}
              onCheckedChange={(v) => {
                if (v === true) setSelFollows(new Set(follows.map((f) => f.id)))
                else setSelFollows(new Set())
              }}
              aria-label='全选订阅'
            />
            <span className='text-muted-foreground'>全选订阅</span>
          </div>
          <ul className='divide-border rounded-md border'>
            {follows.length === 0 && (
              <li className='text-muted-foreground p-3 text-sm'>暂无订阅</li>
            )}
            {follows.map((f) => (
              <li key={f.id} className='flex items-center justify-between gap-2 border-b p-3 text-sm last:border-0'>
                <div className='flex min-w-0 flex-1 items-center gap-3'>
                  <Checkbox
                    checked={selFollows.has(f.id)}
                    onCheckedChange={(v) => {
                      setSelFollows((prev) => {
                        const next = new Set(prev)
                        if (v === true) next.add(f.id)
                        else next.delete(f.id)
                        return next
                      })
                    }}
                    aria-label={`选择订阅 ${f.sellerId}`}
                  />
                  <div>
                    {f.sellerId}
                    {f.pending ? '（待确认）' : ''}
                    {!f.enabled ? ' · 停用' : ''}
                    {f.note ? ` · ${f.note}` : ''}
                  </div>
                </div>
                <div className='flex gap-1'>
                  <Button
                    size='sm'
                    variant='outline'
                    disabled={f.pending}
                    onClick={async () => {
                      try {
                        const res = await scoutFollow(f.id)
                        toast.success(`Scout ${res.jobId}`)
                      } catch (err) {
                        toast.error(err instanceof ApiError ? err.message : '入队失败')
                      }
                    }}
                  >
                    Scout
                  </Button>
                  <Button
                    size='sm'
                    variant='outline'
                    onClick={async () => {
                      await updateFollow(f.id, { enabled: !f.enabled })
                      await refresh()
                    }}
                  >
                    {f.enabled ? '停用' : '启用'}
                  </Button>
                  <Button
                    size='sm'
                    variant='ghost'
                    onClick={async () => {
                      await deleteFollow(f.id)
                      await refresh()
                    }}
                  >
                    <Trash2 className='size-4' />
                  </Button>
                </div>
              </li>
            ))}
          </ul>
          <DataTablePagination table={followPage.table} />
        </section>
      </Main>
    </>
  )
}

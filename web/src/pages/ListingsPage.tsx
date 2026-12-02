import { useEffect, useMemo, useState } from 'react'
import { Link } from 'react-router-dom'
import { ExternalLink, RefreshCw, Search } from 'lucide-react'
import { api, type Listing, type Watch } from '@/lib/api'
import { cn, formatHeat, formatPrice, formatRelativeTime } from '@/lib/utils'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Skeleton } from '@/components/ui/skeleton'
import { PageFade } from '@/components/motion/page'

type SortKey = 'heat' | 'price' | 'want' | 'newest'

const SORTS: { id: SortKey; label: string }[] = [
  { id: 'heat', label: '热度' },
  { id: 'want', label: '想要' },
  { id: 'price', label: '价格' },
  { id: 'newest', label: '最近扫到' },
]

const PAGE_SIZE = 24

export default function ListingsPage() {
  const [keyword, setKeyword] = useState('')
  const [activeKeyword, setActiveKeyword] = useState('')
  const [sort, setSort] = useState<SortKey>('newest')
  const [page, setPage] = useState(1)
  const [total, setTotal] = useState(0)
  const [items, setItems] = useState<Listing[]>([])
  const [watches, setWatches] = useState<Watch[]>([])
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [expanded, setExpanded] = useState<string | null>(null)

  const totalPages = Math.max(1, Math.ceil(total / PAGE_SIZE) || 1)

  const watchKeywords = useMemo(() => {
    const seen = new Set<string>()
    const out: string[] = []
    for (const w of watches) {
      const k = w.keyword?.trim()
      if (k && !seen.has(k)) {
        seen.add(k)
        out.push(k)
      }
    }
    return out
  }, [watches])

  const load = async (opts?: { kw?: string; sort?: SortKey; page?: number }) => {
    const kw = opts?.kw ?? activeKeyword
    const s = opts?.sort ?? sort
    const p = opts?.page ?? page
    setBusy(true)
    setError('')
    try {
      const res = await api.listListings(kw, s, p, PAGE_SIZE)
      setItems(res.list || [])
      setTotal(res.total || 0)
    } catch (e) {
      setError((e as Error).message)
    } finally {
      setBusy(false)
    }
  }

  useEffect(() => {
    api.listWatches().then((p) => setWatches(p.list || [])).catch(() => undefined)
    load({ kw: '', sort: 'newest', page: 1 }).catch(() => undefined)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  const applySearch = (kw: string) => {
    setKeyword(kw)
    setActiveKeyword(kw)
    setPage(1)
    void load({ kw, page: 1 })
  }

  const changeSort = (s: SortKey) => {
    setSort(s)
    setPage(1)
    void load({ sort: s, page: 1 })
  }

  const changePage = (p: number) => {
    const next = Math.min(Math.max(1, p), totalPages)
    setPage(next)
    void load({ page: next })
  }

  return (
    <PageFade className="space-y-6">
      <div className="flex flex-col gap-3 md:flex-row md:items-end md:justify-between">
        <div>
          <h1 className="font-display text-3xl text-foam">商品库</h1>
          <p className="mt-1 max-w-2xl text-sm leading-relaxed text-mist">
            真实扫描结果会写入本地库 <span className="font-mono text-radar/90">data/app.db</span>
            ，同商品按 itemId 更新保留；不会因为离开页面而消失。
          </p>
        </div>
        <div className="flex items-center gap-2 text-sm text-mist">
          <span className="rounded-md border border-line bg-panel/60 px-3 py-1.5 font-mono text-foam">
            {total} 条在库
          </span>
          <Button
            type="button"
            variant="secondary"
            size="sm"
            disabled={busy}
            onClick={() => load()}
          >
            <RefreshCw className={cn('h-3.5 w-3.5', busy && 'animate-spin')} />
            刷新
          </Button>
        </div>
      </div>

      <div className="space-y-3 rounded-2xl border border-line/80 bg-panel/50 p-4">
        <div className="flex flex-col gap-3 sm:flex-row">
          <div className="relative flex-1">
            <Search className="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-mist" />
            <Input
              className="pl-9"
              value={keyword}
              onChange={(e) => setKeyword(e.target.value)}
              placeholder="按关键词或标题过滤"
              onKeyDown={(e) => e.key === 'Enter' && applySearch(keyword.trim())}
            />
          </div>
          <Button type="button" disabled={busy} onClick={() => applySearch(keyword.trim())}>
            搜索
          </Button>
        </div>

        {watchKeywords.length > 0 && (
          <div className="flex flex-wrap items-center gap-2">
            <span className="text-xs text-mist">关注词</span>
            <button
              type="button"
              onClick={() => applySearch('')}
              className={cn(
                'rounded-md border px-2.5 py-1 text-xs transition',
                activeKeyword === ''
                  ? 'border-radar/40 bg-radar/15 text-radar'
                  : 'border-line text-mist hover:border-radar/30 hover:text-foam',
              )}
            >
              全部
            </button>
            {watchKeywords.map((k) => (
              <button
                key={k}
                type="button"
                onClick={() => applySearch(k)}
                className={cn(
                  'rounded-md border px-2.5 py-1 text-xs transition',
                  activeKeyword === k
                    ? 'border-radar/40 bg-radar/15 text-radar'
                    : 'border-line text-mist hover:border-radar/30 hover:text-foam',
                )}
              >
                {k}
              </button>
            ))}
          </div>
        )}

        <div className="flex flex-wrap gap-2">
          {SORTS.map((s) => (
            <button
              key={s.id}
              type="button"
              onClick={() => changeSort(s.id)}
              className={cn(
                'rounded-md border px-3 py-1.5 text-xs transition',
                sort === s.id
                  ? 'border-amber/40 bg-amber/15 text-amber'
                  : 'border-line text-mist hover:border-amber/30 hover:text-foam',
              )}
            >
              {s.label}
            </button>
          ))}
        </div>
      </div>

      {error && <div className="rounded-lg border border-danger/30 bg-danger/10 px-4 py-3 text-sm text-danger">{error}</div>}

      {busy && items.length === 0 && (
        <div className="space-y-2 rounded-2xl border border-line/80 bg-panel/40 p-4">
          <Skeleton className="h-16 w-full" />
          <Skeleton className="h-16 w-full" />
          <Skeleton className="h-16 w-2/3" />
        </div>
      )}

      {items.length > 0 ? (
        <div className="overflow-hidden rounded-2xl border border-line/80 bg-panel/40">
          <div className="hidden grid-cols-[96px_minmax(0,1fr)_100px_88px_88px_120px_72px] gap-3 border-b border-line px-4 py-2 text-xs text-mist md:grid">
            <span>图</span>
            <span>标题</span>
            <span>价格</span>
            <span>热度</span>
            <span>想要</span>
            <span>最近扫到</span>
            <span />
          </div>
          <ul className="divide-y divide-line/70">
            {items.map((it) => {
              const open = expanded === it.id
              const gallery = it.imageUrls?.length ? it.imageUrls : it.imageUrl ? [it.imageUrl] : []
              return (
                <li key={it.id} className="transition hover:bg-panel-2/60">
                  <div className="grid grid-cols-[72px_minmax(0,1fr)] gap-3 px-3 py-3 md:grid-cols-[96px_minmax(0,1fr)_100px_88px_88px_120px_72px] md:items-center md:px-4">
                    <button
                      type="button"
                      onClick={() => setExpanded(open ? null : it.id)}
                      className="block overflow-hidden rounded-lg border border-line/70 bg-ink/40 text-left"
                    >
                      <div className="aspect-square">
                        {it.imageUrl ? (
                          <img src={it.imageUrl} alt="" className="h-full w-full object-cover" loading="lazy" />
                        ) : (
                          <div className="flex h-full items-center justify-center text-[10px] text-mist">无图</div>
                        )}
                      </div>
                    </button>

                    <div className="min-w-0 space-y-1.5 md:pr-2">
                      <button
                        type="button"
                        onClick={() => setExpanded(open ? null : it.id)}
                        className="line-clamp-2 text-left text-sm font-medium leading-snug text-foam hover:text-radar"
                      >
                        {it.title}
                      </button>
                      <div className="flex flex-wrap items-center gap-2 text-[11px] text-mist">
                        {it.keyword && <Badge variant="muted">{it.keyword}</Badge>}
                        {it.conditionLabel && <Badge variant="amber">{it.conditionLabel}</Badge>}
                        <span>{it.location || '地区未知'}</span>
                        {it.sellerNick && <span>· {it.sellerNick}</span>}
                        {it.description ? (
                          <span className="text-radar">{open ? '收起详情' : '查看详情'}</span>
                        ) : (
                          <span className="opacity-60">暂无正文</span>
                        )}
                      </div>
                      <div className="flex flex-wrap gap-3 text-xs md:hidden">
                        <span className="font-display text-base text-amber">{formatPrice(it.price)}</span>
                        <span className="text-mist">热度 {formatHeat(it.heat)}</span>
                        <span className="text-mist">想要 {it.wantCount}</span>
                        <span className="text-mist">{formatRelativeTime(it.lastSeenAt)}</span>
                      </div>
                    </div>

                    <div className="hidden font-display text-lg text-amber md:block">{formatPrice(it.price)}</div>
                    <div className="hidden font-mono text-sm text-mist md:block">{formatHeat(it.heat)}</div>
                    <div className="hidden font-mono text-sm text-mist md:block">{it.wantCount}</div>
                    <div className="hidden text-xs text-mist md:block">{formatRelativeTime(it.lastSeenAt)}</div>
                    <div className="hidden md:block">
                      {it.itemUrl ? (
                        <a
                          href={it.itemUrl}
                          target="_blank"
                          rel="noreferrer"
                          className="inline-flex items-center gap-1 text-xs text-radar hover:underline"
                        >
                          原链 <ExternalLink className="h-3 w-3" />
                        </a>
                      ) : null}
                    </div>
                  </div>

                  {open && (
                    <div className="space-y-3 border-t border-line/60 bg-ink/20 px-4 py-3 md:px-6">
                      {gallery.length > 0 && (
                        <div className="flex gap-2 overflow-x-auto pb-1">
                          {gallery.map((url) => (
                            <a
                              key={url}
                              href={url}
                              target="_blank"
                              rel="noreferrer"
                              className="h-20 w-20 shrink-0 overflow-hidden rounded-md border border-line/70"
                            >
                              <img src={url} alt="" className="h-full w-full object-cover" loading="lazy" />
                            </a>
                          ))}
                        </div>
                      )}
                      <div className="flex flex-wrap gap-3 text-xs text-mist">
                        {it.originalPrice ? <span>原价 {formatPrice(it.originalPrice)}</span> : null}
                        {it.category ? <span>类目 {it.category}</span> : null}
                        <span>浏览 {it.browseCount}</span>
                        <span>收藏 {it.collectCount}</span>
                        {it.detailFetchedAt ? (
                          <span>详情入库 {formatRelativeTime(it.detailFetchedAt)}</span>
                        ) : (
                          <span>详情未补全（下次扫描会慢速拉取）</span>
                        )}
                      </div>
                      <p className="whitespace-pre-wrap text-sm leading-relaxed text-foam/90">
                        {it.description || '尚无商品正文，重新扫描后会按较长间隔补详情。'}
                      </p>
                    </div>
                  )}
                </li>
              )
            })}
          </ul>
        </div>
      ) : (
        !busy && (
          <div className="rounded-2xl border border-dashed border-line px-6 py-16 text-center">
            <p className="text-foam">暂无入库商品</p>
            <p className="mt-2 text-sm text-mist">先去关注页创建关键词并「立即扫描」，结果会沉淀在这里。</p>
            <Button asChild className="mt-5" variant="secondary">
              <Link to="/watches">去关注页</Link>
            </Button>
          </div>
        )
      )}

      {total > PAGE_SIZE && (
        <div className="flex items-center justify-between gap-3 text-sm text-mist">
          <span>
            第 {page} / {totalPages} 页
          </span>
          <div className="flex gap-2">
            <Button type="button" variant="secondary" size="sm" disabled={page <= 1 || busy} onClick={() => changePage(page - 1)}>
              上一页
            </Button>
            <Button
              type="button"
              variant="secondary"
              size="sm"
              disabled={page >= totalPages || busy}
              onClick={() => changePage(page + 1)}
            >
              下一页
            </Button>
          </div>
        </div>
      )}
    </PageFade>
  )
}

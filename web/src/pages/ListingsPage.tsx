import { useEffect, useMemo, useState } from 'react'
import { Link } from 'react-router-dom'
import { ExternalLink, RefreshCw, Search } from 'lucide-react'
import { api, type Listing, type Watch } from '@/lib/api'
import { cn, formatHeat, formatPrice, formatRelativeTime } from '@/lib/utils'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Skeleton } from '@/components/ui/skeleton'
import { SectionPageLayout } from '@/components/layout/section-page-layout'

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
    <SectionPageLayout>
      <SectionPageLayout.Title>商品</SectionPageLayout.Title>
      <SectionPageLayout.Description>
        扫描结果入库后可在此筛选；同 itemId 会更新保留。
      </SectionPageLayout.Description>
      <SectionPageLayout.Actions>
        <span className="rounded-md border border-border bg-muted/40 px-2.5 py-1 font-mono text-xs">
          {total} 条
        </span>
        <Button type="button" variant="outline" size="sm" disabled={busy} onClick={() => load()}>
          <RefreshCw className={cn('h-3.5 w-3.5', busy && 'animate-spin')} />
          刷新
        </Button>
      </SectionPageLayout.Actions>
      <SectionPageLayout.Content>
        <div className="space-y-4">
          <div className="space-y-3 rounded-xl border border-border bg-card p-3 sm:p-4">
            <div className="flex flex-col gap-2 sm:flex-row">
              <div className="relative flex-1">
                <Search className="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-muted-foreground" />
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
                <span className="text-xs text-muted-foreground">关注词</span>
                <FilterChip active={activeKeyword === ''} onClick={() => applySearch('')}>
                  全部
                </FilterChip>
                {watchKeywords.map((k) => (
                  <FilterChip key={k} active={activeKeyword === k} onClick={() => applySearch(k)}>
                    {k}
                  </FilterChip>
                ))}
              </div>
            )}

            <div className="flex flex-wrap gap-2">
              {SORTS.map((s) => (
                <FilterChip key={s.id} active={sort === s.id} tone="warning" onClick={() => changeSort(s.id)}>
                  {s.label}
                </FilterChip>
              ))}
            </div>
          </div>

          {error && (
            <div className="rounded-lg border border-destructive/30 bg-destructive/10 px-3 py-2 text-sm text-destructive">
              {error}
            </div>
          )}

          {busy && items.length === 0 && (
            <div className="space-y-2 rounded-xl border border-border p-4">
              <Skeleton className="h-14 w-full" />
              <Skeleton className="h-14 w-full" />
            </div>
          )}

          {items.length > 0 ? (
            <div className="overflow-hidden rounded-xl border border-border bg-card">
              <div className="hidden grid-cols-[96px_minmax(0,1fr)_100px_88px_88px_120px_72px] gap-3 border-b border-border px-4 py-2 text-xs text-muted-foreground md:grid">
                <span>图</span>
                <span>标题</span>
                <span>价格</span>
                <span>热度</span>
                <span>想要</span>
                <span>最近扫到</span>
                <span />
              </div>
              <ul className="divide-y divide-border">
                {items.map((it) => {
                  const open = expanded === it.id
                  const gallery = it.imageUrls?.length
                    ? it.imageUrls
                    : it.imageUrl
                      ? [it.imageUrl]
                      : []
                  return (
                    <li key={it.id} className="transition hover:bg-muted/40">
                      <div className="grid grid-cols-[72px_minmax(0,1fr)] gap-3 px-3 py-3 md:grid-cols-[96px_minmax(0,1fr)_100px_88px_88px_120px_72px] md:items-center md:px-4">
                        <button
                          type="button"
                          onClick={() => setExpanded(open ? null : it.id)}
                          className="block overflow-hidden rounded-lg border border-border bg-muted/30 text-left"
                        >
                          <div className="aspect-square">
                            {it.imageUrl ? (
                              <img
                                src={it.imageUrl}
                                alt=""
                                className="h-full w-full object-cover"
                                loading="lazy"
                              />
                            ) : (
                              <div className="flex h-full items-center justify-center text-[10px] text-muted-foreground">
                                无图
                              </div>
                            )}
                          </div>
                        </button>

                        <div className="min-w-0 space-y-1.5 md:pr-2">
                          <button
                            type="button"
                            onClick={() => setExpanded(open ? null : it.id)}
                            className="line-clamp-2 text-left text-sm font-medium leading-snug hover:text-primary"
                          >
                            {it.title}
                          </button>
                          <div className="flex flex-wrap items-center gap-2 text-[11px] text-muted-foreground">
                            {it.keyword && <Badge variant="muted">{it.keyword}</Badge>}
                            {it.conditionLabel && <Badge variant="amber">{it.conditionLabel}</Badge>}
                            <span>{it.location || '地区未知'}</span>
                            {it.sellerNick && <span>· {it.sellerNick}</span>}
                            <span className="text-primary">{open ? '收起' : '详情'}</span>
                          </div>
                          <div className="flex flex-wrap gap-3 text-xs md:hidden">
                            <span className="text-base font-semibold">{formatPrice(it.price)}</span>
                            <span className="text-muted-foreground">热度 {formatHeat(it.heat)}</span>
                            <span className="text-muted-foreground">想要 {it.wantCount}</span>
                          </div>
                        </div>

                        <div className="hidden text-base font-semibold md:block">{formatPrice(it.price)}</div>
                        <div className="hidden font-mono text-sm text-muted-foreground md:block">
                          {formatHeat(it.heat)}
                        </div>
                        <div className="hidden font-mono text-sm text-muted-foreground md:block">
                          {it.wantCount}
                        </div>
                        <div className="hidden text-xs text-muted-foreground md:block">
                          {formatRelativeTime(it.lastSeenAt)}
                        </div>
                        <div className="hidden md:block">
                          {it.itemUrl ? (
                            <a
                              href={it.itemUrl}
                              target="_blank"
                              rel="noreferrer"
                              className="inline-flex items-center gap-1 text-xs text-primary hover:underline"
                            >
                              原链 <ExternalLink className="h-3 w-3" />
                            </a>
                          ) : null}
                        </div>
                      </div>

                      {open && (
                        <div className="space-y-3 border-t border-border bg-muted/20 px-4 py-3 md:px-6">
                          {gallery.length > 0 && (
                            <div className="flex gap-2 overflow-x-auto pb-1">
                              {gallery.map((url) => (
                                <a
                                  key={url}
                                  href={url}
                                  target="_blank"
                                  rel="noreferrer"
                                  className="h-20 w-20 shrink-0 overflow-hidden rounded-md border border-border"
                                >
                                  <img
                                    src={url}
                                    alt=""
                                    className="h-full w-full object-cover"
                                    loading="lazy"
                                  />
                                </a>
                              ))}
                            </div>
                          )}
                          <div className="flex flex-wrap gap-3 text-xs text-muted-foreground">
                            {it.originalPrice ? <span>原价 {formatPrice(it.originalPrice)}</span> : null}
                            {it.category ? <span>类目 {it.category}</span> : null}
                            <span>浏览 {it.browseCount}</span>
                            <span>收藏 {it.collectCount}</span>
                          </div>
                          <p className="whitespace-pre-wrap text-sm leading-relaxed text-foreground/90">
                            {it.description || '尚无商品正文，重新扫描后会补详情。'}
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
              <div className="rounded-xl border border-dashed border-border px-6 py-14 text-center">
                <p className="font-medium">暂无入库商品</p>
                <p className="mt-2 text-sm text-muted-foreground">
                  先去关注页创建关键词并「立即扫描」。
                </p>
                <Button asChild className="mt-4" variant="secondary">
                  <Link to="/watches">去关注页</Link>
                </Button>
              </div>
            )
          )}

          {total > PAGE_SIZE && (
            <div className="flex items-center justify-between gap-3 text-sm text-muted-foreground">
              <span>
                第 {page} / {totalPages} 页
              </span>
              <div className="flex gap-2">
                <Button
                  type="button"
                  variant="outline"
                  size="sm"
                  disabled={page <= 1 || busy}
                  onClick={() => changePage(page - 1)}
                >
                  上一页
                </Button>
                <Button
                  type="button"
                  variant="outline"
                  size="sm"
                  disabled={page >= totalPages || busy}
                  onClick={() => changePage(page + 1)}
                >
                  下一页
                </Button>
              </div>
            </div>
          )}
        </div>
      </SectionPageLayout.Content>
    </SectionPageLayout>
  )
}

function FilterChip({
  active,
  onClick,
  children,
  tone = 'primary',
}: {
  active: boolean
  onClick: () => void
  children: React.ReactNode
  tone?: 'primary' | 'warning'
}) {
  return (
    <button
      type="button"
      onClick={onClick}
      className={cn(
        'rounded-md border px-2.5 py-1 text-xs transition',
        active
          ? tone === 'warning'
            ? 'border-warning/40 bg-warning/10 text-warning'
            : 'border-primary/40 bg-primary/10 text-primary'
          : 'border-border text-muted-foreground hover:bg-muted',
      )}
    >
      {children}
    </button>
  )
}

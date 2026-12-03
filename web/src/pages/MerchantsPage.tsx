import { useEffect, useState } from 'react'
import { ExternalLink } from 'lucide-react'
import { api, type Listing, type Merchant, type MerchantEvent } from '@/lib/api'
import { cn } from '@/lib/utils'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { SectionPageLayout } from '@/components/layout/section-page-layout'

function listingHref(l: Listing) {
  if (l.itemUrl) return l.itemUrl
  if (l.itemId) return `https://www.goofish.com/item?id=${encodeURIComponent(l.itemId)}`
  return ''
}

function eventLabel(event: string) {
  switch (event) {
    case 'new_listing':
      return '上新'
    case 'price_drop':
      return '降价'
    case 'delisted':
      return '下架'
    default:
      return event
  }
}

function formatPayload(e: MerchantEvent) {
  if (!e.payload) return ''
  try {
    const p = JSON.parse(e.payload) as {
      priceFrom?: number
      priceTo?: number
      title?: string
    }
    if (e.event === 'price_drop' && p.priceFrom != null && p.priceTo != null) {
      return `¥${p.priceFrom}→¥${p.priceTo}`
    }
    if (p.title) return p.title
  } catch {
    /* ignore */
  }
  return ''
}

export default function MerchantsPage() {
  const [list, setList] = useState<Merchant[]>([])
  const [keyword, setKeyword] = useState('')
  const [active, setActive] = useState<Merchant | null>(null)
  const [events, setEvents] = useState<MerchantEvent[]>([])
  const [listings, setListings] = useState<Listing[]>([])
  const [msg, setMsg] = useState('')

  const reload = () =>
    api
      .listMerchants(keyword)
      .then((p) => setList(p.list || []))
      .catch((e: Error) => setMsg(e.message))

  useEffect(() => {
    reload()
  }, [])

  const open = async (m: Merchant) => {
    setActive(m)
    try {
      setEvents([])
      setListings([])
      const detail = await api.getMerchant(m.sellerId)
      setEvents(detail.events || [])
      const page = await api.listMerchantListings(m.sellerId)
      setListings(page?.list || [])
    } catch (e) {
      setMsg((e as Error).message)
      setEvents([])
      setListings([])
    }
  }

  return (
    <SectionPageLayout>
      <SectionPageLayout.Title>商家</SectionPageLayout.Title>
      <SectionPageLayout.Description>
        上新 / 降价 / 下架动向；详情补全后会合并 nick 与 sellerId。
      </SectionPageLayout.Description>
      <SectionPageLayout.Actions>
        <Input
          className="w-44 sm:w-56"
          value={keyword}
          onChange={(e) => setKeyword(e.target.value)}
          placeholder="昵称 / sellerId"
          onKeyDown={(e) => e.key === 'Enter' && reload()}
        />
        <Button size="sm" variant="outline" onClick={() => reload()}>
          查询
        </Button>
      </SectionPageLayout.Actions>
      <SectionPageLayout.Content>
        <div className="space-y-4">
          {msg && (
            <div className="rounded-lg border border-border bg-muted/40 px-3 py-2 text-sm">{msg}</div>
          )}

          <div className="grid gap-4 xl:grid-cols-[minmax(0,1fr)_minmax(0,1.1fr)]">
            <Card>
              <CardHeader>
                <CardTitle>商家列表</CardTitle>
                <CardDescription>{list.length} 条</CardDescription>
              </CardHeader>
              <CardContent className="p-0">
                <Table>
                  <TableHeader>
                    <TableRow>
                      <TableHead>昵称</TableHead>
                      <TableHead>地点</TableHead>
                      <TableHead>件数</TableHead>
                    </TableRow>
                  </TableHeader>
                  <TableBody>
                    {list.map((m) => (
                      <TableRow
                        key={m.sellerId}
                        className={cn(
                          'cursor-pointer',
                          active?.sellerId === m.sellerId && 'bg-accent/60',
                        )}
                        onClick={() => open(m)}
                      >
                        <TableCell className="font-medium">{m.nick || m.sellerId}</TableCell>
                        <TableCell className="text-muted-foreground">{m.location || '—'}</TableCell>
                        <TableCell>
                          <Badge variant="muted">{m.listingCount}</Badge>
                        </TableCell>
                      </TableRow>
                    ))}
                    {list.length === 0 && (
                      <TableRow>
                        <TableCell colSpan={3} className="py-10 text-center text-muted-foreground">
                          暂无商家，先跑一轮扫描
                        </TableCell>
                      </TableRow>
                    )}
                  </TableBody>
                </Table>
              </CardContent>
            </Card>

            <Card>
              <CardHeader>
                <CardTitle>{active ? active.nick || active.sellerId : '商家详情'}</CardTitle>
                <CardDescription>
                  {active ? `sellerId ${active.sellerId}` : '从左侧点选一行'}
                </CardDescription>
              </CardHeader>
              <CardContent className="space-y-5">
                {!active && (
                  <p className="text-sm text-muted-foreground">选择商家查看动向与关联商品</p>
                )}
                {active && (
                  <>
                    <div>
                      <h4 className="mb-2 text-sm font-medium">最近动向</h4>
                      <ul className="space-y-2 text-sm text-muted-foreground">
                        {(events || []).map((e) => {
                          const href = e.itemId
                            ? `https://www.goofish.com/item?id=${encodeURIComponent(e.itemId)}`
                            : ''
                          return (
                            <li key={e.id} className="flex flex-wrap items-center gap-2">
                              <Badge variant="muted">{eventLabel(e.event)}</Badge>
                              <span>{formatPayload(e)}</span>
                              {href ? (
                                <a
                                  href={href}
                                  target="_blank"
                                  rel="noreferrer"
                                  className="font-mono text-xs text-primary hover:underline"
                                >
                                  {e.itemId}
                                </a>
                              ) : (
                                <span className="font-mono text-xs">{e.itemId}</span>
                              )}
                              <span className="text-xs">{new Date(e.occurredAt).toLocaleString()}</span>
                            </li>
                          )
                        })}
                        {(events || []).length === 0 && <li>暂无事件</li>}
                      </ul>
                    </div>
                    <div>
                      <h4 className="mb-2 text-sm font-medium">关联商品</h4>
                      <ul className="space-y-2 text-sm">
                        {(listings || []).map((l) => {
                          const href = listingHref(l)
                          return (
                            <li key={l.id} className="flex flex-wrap items-center gap-2">
                              <span className="font-medium">¥{l.price}</span>
                              {href ? (
                                <a
                                  href={href}
                                  target="_blank"
                                  rel="noreferrer"
                                  className="inline-flex max-w-full items-center gap-1 text-primary hover:underline"
                                  title="打开闲鱼商品页"
                                >
                                  <span className="line-clamp-2">{l.title}</span>
                                  <ExternalLink className="h-3 w-3 shrink-0" />
                                </a>
                              ) : (
                                <span className="text-muted-foreground">{l.title}</span>
                              )}
                              {l.status === 'delisted' && <Badge variant="muted">已下架</Badge>}
                            </li>
                          )
                        })}
                        {(listings || []).length === 0 && (
                          <li className="text-muted-foreground">暂无商品</li>
                        )}
                      </ul>
                    </div>
                  </>
                )}
              </CardContent>
            </Card>
          </div>
        </div>
      </SectionPageLayout.Content>
    </SectionPageLayout>
  )
}

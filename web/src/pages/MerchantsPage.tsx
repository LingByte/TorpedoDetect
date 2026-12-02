import { useEffect, useState } from 'react'
import { api, type Listing, type Merchant, type MerchantEvent } from '@/lib/api'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { PageFade, Rise, Stagger } from '@/components/motion/page'

export default function MerchantsPage() {
  const [list, setList] = useState<Merchant[]>([])
  const [keyword, setKeyword] = useState('')
  const [active, setActive] = useState<Merchant | null>(null)
  const [events, setEvents] = useState<MerchantEvent[]>([])
  const [listings, setListings] = useState<Listing[]>([])
  const [msg, setMsg] = useState('')

  const reload = () =>
    api.listMerchants(keyword).then((p) => setList(p.list || [])).catch((e: Error) => setMsg(e.message))

  useEffect(() => {
    reload()
  }, [])

  const open = async (m: Merchant) => {
    setActive(m)
    try {
      const detail = await api.getMerchant(m.sellerId)
      setEvents(detail.events || [])
      const page = await api.listMerchantListings(m.sellerId)
      setListings(page.list || [])
    } catch (e) {
      setMsg((e as Error).message)
    }
  }

  return (
    <PageFade className="space-y-6">
      <div>
        <h1 className="font-display text-3xl text-foam">商家</h1>
        <p className="mt-1 text-sm text-mist">从扫描结果沉淀卖家档案，跟踪最近上新</p>
      </div>

      <Card>
        <CardHeader>
          <CardTitle>筛选</CardTitle>
          <CardDescription>按昵称或 sellerId</CardDescription>
        </CardHeader>
        <CardContent className="flex flex-wrap gap-3">
          <Input
            className="max-w-sm"
            value={keyword}
            onChange={(e) => setKeyword(e.target.value)}
            placeholder="关键词"
          />
          <Button onClick={() => reload()}>查询</Button>
        </CardContent>
      </Card>

      {msg && <div className="rounded-lg border border-line bg-panel-2 px-4 py-3 text-sm text-foam">{msg}</div>}

      <div className="grid gap-6 lg:grid-cols-2">
        <Stagger className="space-y-3">
          {list.map((m) => (
            <Rise key={m.sellerId}>
              <Card className="cursor-pointer" onClick={() => open(m)}>
                <CardContent className="p-4">
                  <div className="flex items-center gap-2">
                    <h3 className="font-display text-lg text-foam">{m.nick || m.sellerId}</h3>
                    <Badge variant="muted">{m.listingCount} 件</Badge>
                  </div>
                  <p className="mt-1 text-sm text-mist">{m.location || '地点未知'}</p>
                  <p className="mt-1 font-mono text-xs text-mist/80">
                    最近上新{' '}
                    {m.lastNewItemAt ? new Date(m.lastNewItemAt).toLocaleString() : '—'}
                  </p>
                </CardContent>
              </Card>
            </Rise>
          ))}
          {list.length === 0 && <div className="py-10 text-center text-mist">暂无商家，先跑一轮扫描</div>}
        </Stagger>

        <Card>
          <CardHeader>
            <CardTitle>{active ? active.nick || active.sellerId : '商家详情'}</CardTitle>
            <CardDescription>{active ? `sellerId ${active.sellerId}` : '从左侧点选'}</CardDescription>
          </CardHeader>
          <CardContent className="space-y-4">
            {!active && <p className="text-sm text-mist">选择商家查看上新动向与在售</p>}
            {active && (
              <>
                <div>
                  <h4 className="mb-2 text-sm text-radar">最近动向</h4>
                  <ul className="space-y-2 text-sm text-mist">
                    {events.map((e) => (
                      <li key={e.id}>
                        {e.event === 'new_listing' ? '上新' : e.event} · {e.itemId} ·{' '}
                        {new Date(e.occurredAt).toLocaleString()}
                      </li>
                    ))}
                    {events.length === 0 && <li>暂无事件</li>}
                  </ul>
                </div>
                <div>
                  <h4 className="mb-2 text-sm text-radar">关联商品</h4>
                  <ul className="space-y-2 text-sm text-foam">
                    {listings.map((l) => (
                      <li key={l.id}>
                        ¥{l.price} · {l.title}
                      </li>
                    ))}
                    {listings.length === 0 && <li className="text-mist">暂无商品</li>}
                  </ul>
                </div>
              </>
            )}
          </CardContent>
        </Card>
      </div>
    </PageFade>
  )
}

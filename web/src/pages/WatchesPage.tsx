import { useEffect, useState } from 'react'
import { api, type Watch } from '@/lib/api'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'

export default function WatchesPage() {
  const [watches, setWatches] = useState<Watch[]>([])
  const [name, setName] = useState('')
  const [keyword, setKeyword] = useState('')
  const [pages, setPages] = useState(1)
  const [busy, setBusy] = useState<string | null>(null)
  const [msg, setMsg] = useState('')

  const reload = () => api.listWatches().then((p) => setWatches(p.list || []))

  useEffect(() => {
    reload().catch((e: Error) => setMsg(e.message))
  }, [])

  const create = async () => {
    setBusy('create')
    setMsg('')
    try {
      await api.createWatch({ name: name || keyword, keyword, pages })
      setName('')
      setKeyword('')
      await reload()
      setMsg('关注已创建')
    } catch (e) {
      setMsg((e as Error).message)
    } finally {
      setBusy(null)
    }
  }

  const scan = async (id: string) => {
    setBusy(`scan-${id}`)
    setMsg('扫描中，真采集可能需要几十秒…')
    try {
      const run = await api.scanWatch(id)
      setMsg(`扫描完成：抓取 ${run.fetched}，新增 ${run.createdCount}`)
      await reload()
    } catch (e) {
      setMsg((e as Error).message)
    } finally {
      setBusy(null)
    }
  }

  const remove = async (id: string) => {
    setBusy(`del-${id}`)
    setMsg('')
    try {
      await api.deleteWatch(id)
      setMsg('已删除关注')
      await reload()
    } catch (e) {
      setMsg((e as Error).message)
    } finally {
      setBusy(null)
    }
  }

  return (
    <div className="space-y-6">
      <div>
        <h1 className="font-display text-3xl text-foam">关注</h1>
        <p className="mt-1 text-sm text-mist">用关键词持续探测公开在售与热度</p>
      </div>

      <Card>
        <CardHeader>
          <CardTitle>新建关注</CardTitle>
          <CardDescription>pages 控制抓取页数（每页约 30 条）</CardDescription>
        </CardHeader>
        <CardContent className="grid gap-4 md:grid-cols-4">
          <div className="space-y-2">
            <Label>名称</Label>
            <Input value={name} onChange={(e) => setName(e.target.value)} placeholder="关注名称（可空，默认用关键词）" />
          </div>
          <div className="space-y-2 md:col-span-2">
            <Label>关键词</Label>
            <Input value={keyword} onChange={(e) => setKeyword(e.target.value)} placeholder="闲鱼搜索关键词" />
          </div>
          <div className="space-y-2">
            <Label>页数</Label>
            <Input
              type="number"
              min={1}
              max={5}
              value={pages}
              onChange={(e) => setPages(Number(e.target.value) || 1)}
            />
          </div>
          <div className="md:col-span-4">
            <Button disabled={!keyword || busy === 'create'} onClick={create}>
              {busy === 'create' ? '创建中…' : '创建关注'}
            </Button>
          </div>
        </CardContent>
      </Card>

      {msg && <div className="rounded-lg border border-line bg-panel-2 px-4 py-3 text-sm text-foam">{msg}</div>}

      <div className="grid gap-4">
        {watches.map((w) => (
          <Card key={String(w.id)}>
            <CardContent className="flex flex-col gap-4 p-5 md:flex-row md:items-center md:justify-between">
              <div>
                <div className="flex items-center gap-2">
                  <h3 className="font-display text-lg text-foam">{w.name}</h3>
                  <Badge variant={w.status === 1 ? 'default' : 'muted'}>{w.status === 1 ? 'active' : 'paused'}</Badge>
                </div>
                <p className="mt-1 text-sm text-mist">
                  关键词 <span className="text-radar">{w.keyword}</span> · {w.pages} 页 · 间隔 {w.intervalSec}s
                </p>
                <p className="mt-1 font-mono text-xs text-mist/80">
                  上次 {w.lastScannedAt ? new Date(w.lastScannedAt).toLocaleString() : '尚未扫描'}
                </p>
              </div>
              <div className="flex gap-2">
                <Button
                  type="button"
                  size="sm"
                  disabled={busy === `scan-${w.id}` || busy === `del-${w.id}`}
                  onClick={() => scan(w.id)}
                >
                  {busy === `scan-${w.id}` ? '扫描中…' : '立即扫描'}
                </Button>
                <Button
                  type="button"
                  size="sm"
                  variant="danger"
                  disabled={busy === `scan-${w.id}` || busy === `del-${w.id}`}
                  onClick={() => remove(w.id)}
                >
                  {busy === `del-${w.id}` ? '删除中…' : '删除'}
                </Button>
              </div>
            </CardContent>
          </Card>
        ))}
        {watches.length === 0 && <div className="py-12 text-center text-mist">还没有关注，先创建一个吧</div>}
      </div>
    </div>
  )
}

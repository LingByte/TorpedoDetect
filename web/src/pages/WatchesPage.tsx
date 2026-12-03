import { useEffect, useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { toast } from 'sonner'
import { api, type Watch } from '@/lib/api'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Skeleton } from '@/components/ui/skeleton'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { SectionPageLayout } from '@/components/layout/section-page-layout'

export default function WatchesPage() {
  const navigate = useNavigate()
  const [watches, setWatches] = useState<Watch[]>([])
  const [name, setName] = useState('')
  const [keyword, setKeyword] = useState('')
  const [pages, setPages] = useState(1)
  const [busy, setBusy] = useState<string | null>(null)
  const [msg, setMsg] = useState('')
  const [loading, setLoading] = useState(true)
  const [showCreate, setShowCreate] = useState(false)

  const reload = () => api.listWatches().then((p) => setWatches(p.list || []))

  useEffect(() => {
    reload()
      .catch((e: Error) => setMsg(e.message))
      .finally(() => setLoading(false))
  }, [])

  const create = async () => {
    setBusy('create')
    setMsg('')
    try {
      await api.createWatch({ name: name || keyword, keyword, pages })
      setName('')
      setKeyword('')
      setShowCreate(false)
      await reload()
      toast.success('关注已创建')
    } catch (e) {
      setMsg((e as Error).message)
      toast.error((e as Error).message)
    } finally {
      setBusy(null)
    }
  }

  const scan = async (id: string) => {
    setBusy(`scan-${id}`)
    setMsg('已提交扫描任务…')
    try {
      const sess = await api.session().catch(() => null)
      if (sess && !sess.loggedIn) {
        const tip = '尚未登录闲鱼，请先到会话池扫码登录'
        setMsg(tip)
        toast.error(tip, {
          action: { label: '去登录', onClick: () => navigate('/session') },
        })
        navigate('/session')
        return
      }
      if (sess?.inCooldown) {
        const tip = '闲鱼触发风控，请稍后再试'
        setMsg(tip)
        toast.error(tip)
        return
      }

      const started = await api.scanWatch(id)
      toast.message('扫描已启动')
      const run = await api.waitScan(started.id, {
        onUpdate: (s) => {
          if (s.status === 'running') setMsg('正在拉取列表…')
          else if (s.status === 'enriching')
            setMsg(`列表已入库 ${s.fetched} 条，正在补详情…`)
          else if (s.status === 'pending') setMsg('任务排队中…')
        },
      })
      if (run.status === 'failed') {
        const tip = run.errorMessage || '扫描失败'
        setMsg(tip)
        toast.error(tip, {
          action:
            tip.includes('会话') || tip.includes('登录')
              ? { label: '去登录', onClick: () => navigate('/session') }
              : undefined,
        })
      } else if (run.status === 'partial') {
        const tip = run.errorMessage || '列表已入库，详情未完全补全'
        setMsg(tip)
        toast.message(`部分成功 · 抓取 ${run.fetched}`, { description: tip })
      } else {
        setMsg(`扫描完成：抓取 ${run.fetched}，新增 ${run.createdCount}`)
        toast.success(`扫描完成 · 新增 ${run.createdCount}`)
      }
      await reload()
    } catch (e) {
      const tip = (e as Error).message || '扫描失败'
      setMsg(tip)
      toast.error(tip)
      if (tip.includes('会话') || tip.includes('登录')) navigate('/session')
    } finally {
      setBusy(null)
    }
  }

  const remove = async (id: string) => {
    setBusy(`del-${id}`)
    try {
      await api.deleteWatch(id)
      toast.message('已删除关注')
      await reload()
    } catch (e) {
      toast.error((e as Error).message)
    } finally {
      setBusy(null)
    }
  }

  return (
    <SectionPageLayout>
      <SectionPageLayout.Title>关注</SectionPageLayout.Title>
      <SectionPageLayout.Description>按关键词扫描闲鱼公开在售，结果写入商品库。</SectionPageLayout.Description>
      <SectionPageLayout.Actions>
        <Button size="sm" onClick={() => setShowCreate((v) => !v)}>
          {showCreate ? '收起' : '新建关注'}
        </Button>
      </SectionPageLayout.Actions>
      <SectionPageLayout.Content>
        <div className="space-y-4">
          {showCreate && (
            <Card>
              <CardHeader>
                <CardTitle>新建关注</CardTitle>
                <CardDescription>pages 控制抓取页数（每页约 30 条）</CardDescription>
              </CardHeader>
              <CardContent className="grid gap-3 md:grid-cols-4">
                <div className="space-y-1.5">
                  <Label>名称</Label>
                  <Input value={name} onChange={(e) => setName(e.target.value)} placeholder="可空" />
                </div>
                <div className="space-y-1.5 md:col-span-2">
                  <Label>关键词</Label>
                  <Input
                    value={keyword}
                    onChange={(e) => setKeyword(e.target.value)}
                    placeholder="闲鱼搜索关键词"
                  />
                </div>
                <div className="space-y-1.5">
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
                    {busy === 'create' ? '创建中…' : '创建'}
                  </Button>
                </div>
              </CardContent>
            </Card>
          )}

          {msg && (
            <div className="rounded-lg border border-border bg-muted/40 px-3 py-2 text-sm">{msg}</div>
          )}

          {loading ? (
            <Skeleton className="h-40 w-full" />
          ) : (
            <Card>
              <CardContent className="p-0 pt-0">
                <Table>
                  <TableHeader>
                    <TableRow>
                      <TableHead>名称</TableHead>
                      <TableHead>关键词</TableHead>
                      <TableHead>页数</TableHead>
                      <TableHead>状态</TableHead>
                      <TableHead>上次扫描</TableHead>
                      <TableHead className="text-right">操作</TableHead>
                    </TableRow>
                  </TableHeader>
                  <TableBody>
                    {watches.map((w) => (
                      <TableRow key={String(w.id)}>
                        <TableCell className="font-medium">{w.name}</TableCell>
                        <TableCell>{w.keyword}</TableCell>
                        <TableCell className="font-mono text-muted-foreground">{w.pages}</TableCell>
                        <TableCell>
                          <Badge variant={w.status === 1 ? 'success' : 'muted'}>
                            {w.status === 1 ? '启用' : '暂停'}
                          </Badge>
                        </TableCell>
                        <TableCell className="text-muted-foreground">
                          {w.lastScannedAt ? new Date(w.lastScannedAt).toLocaleString() : '—'}
                        </TableCell>
                        <TableCell className="text-right">
                          <div className="inline-flex gap-2">
                            <Button
                              size="sm"
                              disabled={busy === `scan-${w.id}` || busy === `del-${w.id}`}
                              onClick={() => scan(w.id)}
                            >
                              {busy === `scan-${w.id}` ? '扫描中…' : '立即扫描'}
                            </Button>
                            <Button
                              size="sm"
                              variant="danger"
                              disabled={busy === `scan-${w.id}` || busy === `del-${w.id}`}
                              onClick={() => remove(w.id)}
                            >
                              删除
                            </Button>
                          </div>
                        </TableCell>
                      </TableRow>
                    ))}
                    {watches.length === 0 && (
                      <TableRow>
                        <TableCell colSpan={6} className="py-10 text-center text-muted-foreground">
                          还没有关注，点右上角新建
                        </TableCell>
                      </TableRow>
                    )}
                  </TableBody>
                </Table>
              </CardContent>
            </Card>
          )}
        </div>
      </SectionPageLayout.Content>
    </SectionPageLayout>
  )
}

import { useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import { api, type ScanRun, type Watch } from '@/lib/api'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { PageFade, Rise, Stagger } from '@/components/motion/page'

export default function OverviewPage() {
  const [status, setStatus] = useState<{ collector: string; note: string } | null>(null)
  const [session, setSession] = useState<{
    loggedIn?: boolean
    available?: boolean
    userId?: string
    nick?: string
    note?: string
  } | null>(null)
  const [watches, setWatches] = useState<Watch[]>([])
  const [scans, setScans] = useState<ScanRun[]>([])
  const [error, setError] = useState('')
  const [loading, setLoading] = useState(true)

  useEffect(() => {
    Promise.all([api.status(), api.session().catch(() => null), api.listWatches(), api.listScans()])
      .then(([st, sess, w, s]) => {
        setStatus(st)
        setSession(sess)
        setWatches(w.list || [])
        setScans(s.list || [])
      })
      .catch((e: Error) => setError(e.message))
      .finally(() => setLoading(false))
  }, [])

  return (
    <PageFade className="space-y-6">
      <div className="relative overflow-hidden rounded-2xl border border-line/80 bg-panel/60 p-8 glow-radar">
        <div className="pointer-events-none absolute -right-10 -top-10 h-56 w-56 rounded-full border border-radar/20" />
        <div className="pointer-events-none absolute -right-2 top-6 h-40 w-40 rounded-full border border-radar/10" />
        <div className="pointer-events-none absolute right-16 top-16 h-24 w-24 rounded-full bg-radar/10 blur-2xl" />
        <p className="text-xs uppercase tracking-[0.28em] text-radar">Torpedo Detect</p>
        <h1 className="mt-3 max-w-2xl font-display text-4xl leading-tight tracking-tight text-foam md:text-5xl">
          闲鱼行情雷达
        </h1>
        <p className="mt-3 max-w-xl text-sm leading-relaxed text-mist">
          全部为真实闲鱼数据采集。先完成扫码登录，再创建关注并「立即扫描」。
        </p>
        <div className="mt-6 flex flex-wrap gap-3">
          <Button asChild>
            <Link to="/session">配置会话</Link>
          </Button>
          <Button variant="secondary" asChild>
            <Link to="/watches">管理关注</Link>
          </Button>
        </div>
      </div>

      {error && <div className="rounded-lg border border-danger/30 bg-danger/10 px-4 py-3 text-sm text-danger">{error}</div>}

      <Stagger className="grid gap-4 md:grid-cols-3">
        {loading ? (
          <>
            <Skeleton className="h-32" />
            <Skeleton className="h-32" />
            <Skeleton className="h-32" />
          </>
        ) : (
          <>
            <Rise>
              <Card>
                <CardHeader>
                  <CardDescription>采集器</CardDescription>
                  <CardTitle className="flex items-center gap-2">
                    {status?.collector || 'goofish'}
                    <Badge>LIVE</Badge>
                  </CardTitle>
                </CardHeader>
                <CardContent className="text-sm text-mist">{status?.note}</CardContent>
              </Card>
            </Rise>
            <Rise>
              <Card>
                <CardHeader>
                  <CardDescription>登录态</CardDescription>
                  <CardTitle>
                    {session?.loggedIn ? session.nick || `用户 ${session.userId || ''}` : '未登录'}
                  </CardTitle>
                </CardHeader>
                <CardContent className="text-sm text-mist">
                  {session?.loggedIn
                    ? `User ID：${session.userId || '—'}`
                    : '请先在「会话」页扫码登录'}
                </CardContent>
              </Card>
            </Rise>
            <Rise>
              <Card>
                <CardHeader>
                  <CardDescription>关注中</CardDescription>
                  <CardTitle>{watches.length}</CardTitle>
                </CardHeader>
                <CardContent className="text-sm text-mist">最近扫描 {scans[0]?.keyword || '暂无'}</CardContent>
              </Card>
            </Rise>
          </>
        )}
      </Stagger>

      <Card>
        <CardHeader>
          <CardTitle>最近扫描</CardTitle>
          <CardDescription>每次 ScanRun 的抓取结果</CardDescription>
        </CardHeader>
        <CardContent>
          {loading ? (
            <div className="space-y-2">
              <Skeleton className="h-8 w-full" />
              <Skeleton className="h-8 w-full" />
              <Skeleton className="h-8 w-3/4" />
            </div>
          ) : (
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>关键词</TableHead>
                  <TableHead>状态</TableHead>
                  <TableHead>抓取</TableHead>
                  <TableHead>新增</TableHead>
                  <TableHead>说明</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {scans.slice(0, 8).map((s) => (
                  <TableRow key={String(s.id)}>
                    <TableCell className="text-foam">{s.keyword}</TableCell>
                    <TableCell>
                      <Badge
                        variant={
                          s.status === 'success'
                            ? 'default'
                            : s.status === 'failed'
                              ? 'danger'
                              : s.status === 'partial'
                                ? 'amber'
                                : s.status === 'enriching' || s.status === 'running'
                                  ? 'amber'
                                  : 'muted'
                        }
                      >
                        {s.status === 'enriching'
                          ? '补详情'
                          : s.status === 'running'
                            ? '拉列表'
                            : s.status === 'pending'
                              ? '排队'
                              : s.status === 'failed'
                                ? '失败'
                                : s.status === 'partial'
                                  ? '部分成功'
                                  : s.status === 'success'
                                    ? '成功'
                                    : s.status}
                      </Badge>
                    </TableCell>
                    <TableCell className="font-mono text-mist">{s.fetched}</TableCell>
                    <TableCell className="font-mono text-mist">{s.createdCount}</TableCell>
                    <TableCell className="max-w-[280px] text-sm text-mist">
                      {s.status === 'failed' || s.errorMessage ? (
                        <span title={s.errorMessage || ''}>{s.errorMessage || '—'}</span>
                      ) : (
                        '—'
                      )}
                    </TableCell>
                  </TableRow>
                ))}
                {scans.length === 0 && (
                  <TableRow>
                    <TableCell colSpan={5} className="py-8 text-center text-mist">
                      还没有扫描记录
                    </TableCell>
                  </TableRow>
                )}
              </TableBody>
            </Table>
          )}
        </CardContent>
      </Card>
    </PageFade>
  )
}

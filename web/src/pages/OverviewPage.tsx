import { useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import { api, type ScanRun, type Watch } from '@/lib/api'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'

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

  useEffect(() => {
    Promise.all([api.status(), api.session().catch(() => null), api.listWatches(), api.listScans()])
      .then(([st, sess, w, s]) => {
        setStatus(st)
        setSession(sess)
        setWatches(w.list || [])
        setScans(s.list || [])
      })
      .catch((e: Error) => setError(e.message))
  }, [])

  return (
    <div className="space-y-6">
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

      <div className="grid gap-4 md:grid-cols-3">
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
        <Card>
          <CardHeader>
            <CardDescription>登录态</CardDescription>
            <CardTitle>
              {session?.loggedIn
                ? session.nick || `用户 ${session.userId || ''}`
                : '未登录'}
            </CardTitle>
          </CardHeader>
          <CardContent className="text-sm text-mist">
            {session?.loggedIn
              ? `User ID：${session.userId || '—'}`
              : '请先在「会话」页扫码登录'}
          </CardContent>
        </Card>
        <Card>
          <CardHeader>
            <CardDescription>关注中</CardDescription>
            <CardTitle>{watches.length}</CardTitle>
          </CardHeader>
          <CardContent className="text-sm text-mist">最近扫描 {scans[0]?.keyword || '暂无'}</CardContent>
        </Card>
      </div>

      <Card>
        <CardHeader>
          <CardTitle>最近扫描</CardTitle>
          <CardDescription>每次 ScanRun 的抓取结果</CardDescription>
        </CardHeader>
        <CardContent>
          <div className="overflow-x-auto">
            <table className="w-full text-left text-sm">
              <thead className="text-mist">
                <tr className="border-b border-line">
                  <th className="py-2 font-medium">关键词</th>
                  <th className="py-2 font-medium">状态</th>
                  <th className="py-2 font-medium">抓取</th>
                  <th className="py-2 font-medium">新增</th>
                </tr>
              </thead>
              <tbody>
                {scans.slice(0, 8).map((s) => (
                  <tr key={String(s.id)} className="border-b border-line/60">
                    <td className="py-2.5 text-foam">{s.keyword}</td>
                    <td className="py-2.5">
                      <Badge variant={s.status === 'success' ? 'default' : s.status === 'failed' ? 'danger' : 'muted'}>
                        {s.status}
                      </Badge>
                    </td>
                    <td className="py-2.5 font-mono text-mist">{s.fetched}</td>
                    <td className="py-2.5 font-mono text-mist">{s.createdCount}</td>
                  </tr>
                ))}
                {scans.length === 0 && (
                  <tr>
                    <td colSpan={4} className="py-8 text-center text-mist">
                      还没有扫描记录
                    </td>
                  </tr>
                )}
              </tbody>
            </table>
          </div>
        </CardContent>
      </Card>
    </div>
  )
}

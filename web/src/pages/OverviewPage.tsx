import { useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import { api, type ScanRun, type Watch } from '@/lib/api'
import { scanStatusLabel, scanStatusVariant } from '@/lib/scan-status'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { SectionPageLayout } from '@/components/layout/section-page-layout'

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
    <SectionPageLayout>
      <SectionPageLayout.Title>总览</SectionPageLayout.Title>
      <SectionPageLayout.Description>
        采集状态、登录态与最近扫描。先配会话登录，再在关注里扫关键词。
      </SectionPageLayout.Description>
      <SectionPageLayout.Actions>
        <Button variant="outline" size="sm" asChild>
          <Link to="/session">会话池</Link>
        </Button>
        <Button size="sm" asChild>
          <Link to="/watches">管理关注</Link>
        </Button>
      </SectionPageLayout.Actions>
      <SectionPageLayout.Content>
        <div className="space-y-5">
          {error && (
            <div className="rounded-lg border border-destructive/30 bg-destructive/10 px-3 py-2 text-sm text-destructive">
              {error}
            </div>
          )}

          <div className="grid gap-3 sm:grid-cols-3">
            {loading ? (
              <>
                <Skeleton className="h-24" />
                <Skeleton className="h-24" />
                <Skeleton className="h-24" />
              </>
            ) : (
              <>
                <Card>
                  <CardHeader>
                    <CardDescription>采集器</CardDescription>
                    <CardTitle className="flex items-center gap-2 text-base">
                      {status?.collector || 'goofish'}
                      <Badge variant="success">LIVE</Badge>
                    </CardTitle>
                  </CardHeader>
                  <CardContent className="text-sm text-muted-foreground">{status?.note}</CardContent>
                </Card>
                <Card>
                  <CardHeader>
                    <CardDescription>登录态</CardDescription>
                    <CardTitle className="text-base">
                      {session?.loggedIn ? session.nick || `用户 ${session.userId || ''}` : '未登录'}
                    </CardTitle>
                  </CardHeader>
                  <CardContent className="text-sm text-muted-foreground">
                    {session?.loggedIn
                      ? `User ID：${session.userId || '—'}`
                      : '请先到会话池扫码登录'}
                  </CardContent>
                </Card>
                <Card>
                  <CardHeader>
                    <CardDescription>关注中</CardDescription>
                    <CardTitle className="text-base">{watches.length}</CardTitle>
                  </CardHeader>
                  <CardContent className="text-sm text-muted-foreground">
                    最近扫描 {scans[0]?.keyword || '暂无'}
                  </CardContent>
                </Card>
              </>
            )}
          </div>

          <Card>
            <CardHeader>
              <CardTitle>最近扫描</CardTitle>
              <CardDescription>ScanRun 抓取结果</CardDescription>
            </CardHeader>
            <CardContent>
              {loading ? (
                <div className="space-y-2">
                  <Skeleton className="h-8 w-full" />
                  <Skeleton className="h-8 w-full" />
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
                    {scans.slice(0, 10).map((s) => (
                      <TableRow key={String(s.id)}>
                        <TableCell className="font-medium">{s.keyword}</TableCell>
                        <TableCell>
                          <Badge variant={scanStatusVariant(s.status)}>{scanStatusLabel(s.status)}</Badge>
                        </TableCell>
                        <TableCell className="font-mono text-muted-foreground">{s.fetched}</TableCell>
                        <TableCell className="font-mono text-muted-foreground">{s.createdCount}</TableCell>
                        <TableCell className="max-w-[280px] text-sm text-muted-foreground">
                          {s.errorMessage || '—'}
                        </TableCell>
                      </TableRow>
                    ))}
                    {scans.length === 0 && (
                      <TableRow>
                        <TableCell colSpan={5} className="py-8 text-center text-muted-foreground">
                          还没有扫描记录
                        </TableCell>
                      </TableRow>
                    )}
                  </TableBody>
                </Table>
              )}
            </CardContent>
          </Card>
        </div>
      </SectionPageLayout.Content>
    </SectionPageLayout>
  )
}

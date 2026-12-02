import { useState } from 'react'
import { ExternalLink, Sparkles } from 'lucide-react'
import { api, type MarketReport, type OpportunityBrief } from '@/lib/api'
import { formatHeat, formatPrice } from '@/lib/utils'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Skeleton } from '@/components/ui/skeleton'
import { Separator } from '@/components/ui/separator'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { PageFade, Rise, Stagger } from '@/components/motion/page'

export default function ReportPage() {
  const [keyword, setKeyword] = useState('')
  const [report, setReport] = useState<MarketReport | null>(null)
  const [brief, setBrief] = useState<OpportunityBrief | null>(null)
  const [busy, setBusy] = useState(false)
  const [aiBusy, setAiBusy] = useState(false)
  const [error, setError] = useState('')

  const run = async () => {
    setBusy(true)
    setError('')
    setBrief(null)
    try {
      setReport(await api.report(keyword))
    } catch (e) {
      setError((e as Error).message)
    } finally {
      setBusy(false)
    }
  }

  const runAI = async () => {
    setAiBusy(true)
    setError('')
    try {
      const out = await api.opportunityBrief(keyword, 15)
      setReport(out.report)
      setBrief(out.brief)
    } catch (e) {
      setError((e as Error).message)
    } finally {
      setAiBusy(false)
    }
  }

  return (
    <PageFade className="space-y-6">
      <div>
        <h1 className="font-display text-3xl text-foam">高热与商机</h1>
        <p className="mt-1 text-sm text-mist">
          基于入库 Listing 的热度榜与价格带机会分；可再生成卖家侧 AI 商机简报
        </p>
      </div>

      <div className="flex flex-col gap-3 sm:flex-row">
        <Input
          value={keyword}
          onChange={(e) => setKeyword(e.target.value)}
          placeholder="已扫描过的关键词"
          onKeyDown={(e) => e.key === 'Enter' && keyword && run()}
        />
        <Button disabled={busy || !keyword} onClick={run}>
          {busy ? '分析中…' : '生成报告'}
        </Button>
        <Button variant="amber" disabled={aiBusy || !keyword} onClick={runAI}>
          <Sparkles className="h-4 w-4" />
          {aiBusy ? 'AI 分析中…' : '生成 AI 商机简报'}
        </Button>
      </div>
      {error && <div className="text-sm text-danger">{error}</div>}
      {busy && (
        <div className="grid gap-4 md:grid-cols-4">
          <Skeleton className="h-24" />
          <Skeleton className="h-24" />
          <Skeleton className="h-24" />
          <Skeleton className="h-24" />
        </div>
      )}
      {!report && !error && !busy && (
        <div className="rounded-lg border border-line bg-panel-2 px-4 py-8 text-center text-sm text-mist">
          暂无报告。先在「关注」里创建关键词并「立即扫描」，再回来看高热榜与商机。
        </div>
      )}

      {brief && (
        <Card className="glow-radar">
          <CardHeader>
            <CardDescription>OpportunityBrief · 卖家侧</CardDescription>
            <CardTitle className="flex flex-wrap items-center gap-2">
              AI 商机简报
              {brief.enabled ? <Badge>AI</Badge> : <Badge variant="muted">未启用</Badge>}
              {brief.model && <span className="text-xs font-normal text-mist">{brief.model}</span>}
            </CardTitle>
          </CardHeader>
          <CardContent className="space-y-4 text-sm">
            {!brief.enabled ? (
              <p className="text-mist">{brief.note || 'AI 未启用'}</p>
            ) : (
              <>
                <p className="leading-relaxed text-foam">{brief.summary}</p>
                <Separator />
                <BriefList title="高热主题" items={brief.hotThemes} />
                <BriefList title="建议价带" items={brief.recommendedBands} />
                <BriefList title="风险" items={brief.risks} />
                <BriefList title="下一步" items={brief.actions} />
              </>
            )}
          </CardContent>
        </Card>
      )}

      {report && (
        <>
          <Stagger className="grid gap-4 md:grid-cols-4">
            <Rise>
              <Stat label="样本" value={String(report.sampleSize)} />
            </Rise>
            <Rise>
              <Stat label="价格中位" value={formatPrice(report.priceMedian)} />
            </Rise>
            <Rise>
              <Stat label="想要中位" value={String(report.wantMedian)} />
            </Rise>
            <Rise>
              <Stat label="热度 P90" value={formatHeat(report.heatP90)} />
            </Rise>
          </Stagger>

          {report.bestBand && (
            <Card className="glow-radar">
              <CardHeader>
                <CardDescription>最佳机会带（供给缺口）</CardDescription>
                <CardTitle>
                  {formatPrice(report.bestBand.minPrice)} – {formatPrice(report.bestBand.maxPrice)}
                </CardTitle>
              </CardHeader>
              <CardContent className="flex flex-wrap gap-3 text-sm text-mist">
                <Badge variant="amber">机会分 {report.bestBand.opportunityScore.toFixed(2)}</Badge>
                <span>供给 {report.bestBand.supply}</span>
                <span>想要中位 {report.bestBand.wantMedian}</span>
              </CardContent>
            </Card>
          )}

          <Card>
            <CardHeader>
              <CardTitle>高热商品榜</CardTitle>
              <CardDescription>按 Heat 排序的 Top Listing（卖得好 / 人气高的公开在售）</CardDescription>
            </CardHeader>
            <CardContent>
              {(report.topHeat || []).length === 0 ? (
                <p className="py-6 text-center text-sm text-mist">暂无高热样本</p>
              ) : (
                <ul className="divide-y divide-line/70">
                  {report.topHeat.map((it, idx) => (
                    <li key={it.id || it.itemId || String(idx)} className="flex gap-3 py-3">
                      <div className="w-6 shrink-0 font-mono text-xs text-mist">{idx + 1}</div>
                      <a
                        href={it.itemUrl || '#'}
                        target="_blank"
                        rel="noreferrer"
                        className="h-14 w-14 shrink-0 overflow-hidden rounded-lg border border-line bg-ink/40"
                      >
                        {it.imageUrl ? (
                          <img src={it.imageUrl} alt="" className="h-full w-full object-cover" loading="lazy" />
                        ) : (
                          <div className="flex h-full items-center justify-center text-[10px] text-mist">无图</div>
                        )}
                      </a>
                      <div className="min-w-0 flex-1">
                        <div className="line-clamp-2 text-sm text-foam">{it.title}</div>
                        <div className="mt-1 flex flex-wrap gap-3 text-xs text-mist">
                          <span className="text-amber">{formatPrice(it.price)}</span>
                          <span>热度 {formatHeat(it.heat)}</span>
                          <span>想要 {it.wantCount}</span>
                          {it.itemUrl && (
                            <a
                              href={it.itemUrl}
                              target="_blank"
                              rel="noreferrer"
                              className="inline-flex items-center gap-1 text-radar hover:underline"
                            >
                              原链 <ExternalLink className="h-3 w-3" />
                            </a>
                          )}
                        </div>
                      </div>
                    </li>
                  ))}
                </ul>
              )}
            </CardContent>
          </Card>

          <Card>
            <CardHeader>
              <CardTitle>价格带</CardTitle>
              <CardDescription>{report.generatedNote}</CardDescription>
            </CardHeader>
            <CardContent>
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>区间</TableHead>
                    <TableHead>供给</TableHead>
                    <TableHead>想要</TableHead>
                    <TableHead>机会分</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {report.priceBands.map((b) => (
                    <TableRow key={`${b.minPrice}-${b.maxPrice}`}>
                      <TableCell className="text-foam">
                        {formatPrice(b.minPrice)}–{formatPrice(b.maxPrice)}
                      </TableCell>
                      <TableCell className="font-mono text-mist">{b.supply}</TableCell>
                      <TableCell className="font-mono text-mist">{b.wantMedian}</TableCell>
                      <TableCell className="font-mono text-radar">{b.opportunityScore.toFixed(2)}</TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            </CardContent>
          </Card>
        </>
      )}
    </PageFade>
  )
}

function BriefList({ title, items }: { title: string; items?: string[] }) {
  if (!items || items.length === 0) return null
  return (
    <div>
      <div className="mb-1.5 text-xs uppercase tracking-[0.16em] text-radar">{title}</div>
      <ul className="list-disc space-y-1 pl-5 text-mist">
        {items.map((t) => (
          <li key={t}>{t}</li>
        ))}
      </ul>
    </div>
  )
}

function Stat({ label, value }: { label: string; value: string }) {
  return (
    <Card>
      <CardHeader className="pb-2">
        <CardDescription>{label}</CardDescription>
        <CardTitle className="font-display text-2xl">{value}</CardTitle>
      </CardHeader>
    </Card>
  )
}

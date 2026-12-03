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
import { SectionPageLayout } from '@/components/layout/section-page-layout'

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
    <SectionPageLayout>
      <SectionPageLayout.Title>行情</SectionPageLayout.Title>
      <SectionPageLayout.Description>
        基于入库商品的热度榜与价格带；可选 AI 商机简报。
      </SectionPageLayout.Description>
      <SectionPageLayout.Actions>
        <Input
          className="w-44 sm:w-56"
          value={keyword}
          onChange={(e) => setKeyword(e.target.value)}
          placeholder="已扫描过的关键词"
          onKeyDown={(e) => e.key === 'Enter' && keyword && run()}
        />
        <Button size="sm" disabled={busy || !keyword} onClick={run}>
          {busy ? '分析中…' : '生成报告'}
        </Button>
        <Button size="sm" variant="amber" disabled={aiBusy || !keyword} onClick={runAI}>
          <Sparkles className="h-3.5 w-3.5" />
          {aiBusy ? 'AI…' : 'AI 简报'}
        </Button>
      </SectionPageLayout.Actions>
      <SectionPageLayout.Content>
        <div className="space-y-4">
          {error && <div className="text-sm text-destructive">{error}</div>}
          {busy && (
            <div className="grid gap-3 md:grid-cols-4">
              <Skeleton className="h-20" />
              <Skeleton className="h-20" />
              <Skeleton className="h-20" />
              <Skeleton className="h-20" />
            </div>
          )}
          {!report && !error && !busy && (
            <div className="rounded-xl border border-border bg-muted/30 px-4 py-10 text-center text-sm text-muted-foreground">
              先在关注里扫描关键词，再生成行情报告。
            </div>
          )}

          {brief && (
            <Card>
              <CardHeader>
                <CardDescription>OpportunityBrief · 卖家侧</CardDescription>
                <CardTitle className="flex flex-wrap items-center gap-2">
                  AI 商机简报
                  {brief.enabled ? <Badge>AI</Badge> : <Badge variant="muted">未启用</Badge>}
                  {brief.model && (
                    <span className="text-xs font-normal text-muted-foreground">{brief.model}</span>
                  )}
                </CardTitle>
              </CardHeader>
              <CardContent className="space-y-4 text-sm">
                {!brief.enabled ? (
                  <p className="text-muted-foreground">{brief.note || 'AI 未启用'}</p>
                ) : (
                  <>
                    <p className="leading-relaxed">{brief.summary}</p>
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
              <div className="grid gap-3 md:grid-cols-4">
                <Stat label="样本" value={String(report.sampleSize)} />
                <Stat label="价格中位" value={formatPrice(report.priceMedian)} />
                <Stat label="想要中位" value={String(report.wantMedian)} />
                <Stat label="热度 P90" value={formatHeat(report.heatP90)} />
              </div>

              {report.bestBand && (
                <Card>
                  <CardHeader>
                    <CardDescription>最佳机会带</CardDescription>
                    <CardTitle>
                      {formatPrice(report.bestBand.minPrice)} – {formatPrice(report.bestBand.maxPrice)}
                    </CardTitle>
                  </CardHeader>
                  <CardContent className="flex flex-wrap gap-3 text-sm text-muted-foreground">
                    <Badge variant="amber">机会分 {report.bestBand.opportunityScore.toFixed(2)}</Badge>
                    <span>供给 {report.bestBand.supply}</span>
                    <span>想要中位 {report.bestBand.wantMedian}</span>
                  </CardContent>
                </Card>
              )}

              <Card>
                <CardHeader>
                  <CardTitle>高热商品榜</CardTitle>
                  <CardDescription>按 Heat 排序</CardDescription>
                </CardHeader>
                <CardContent>
                  {(report.topHeat || []).length === 0 ? (
                    <p className="py-6 text-center text-sm text-muted-foreground">暂无高热样本</p>
                  ) : (
                    <ul className="divide-y divide-border">
                      {(report.topHeat || []).map((it, idx) => (
                        <li key={it.id || it.itemId || String(idx)} className="flex gap-3 py-3">
                          <div className="w-6 shrink-0 font-mono text-xs text-muted-foreground">
                            {idx + 1}
                          </div>
                          <a
                            href={it.itemUrl || '#'}
                            target="_blank"
                            rel="noreferrer"
                            className="h-14 w-14 shrink-0 overflow-hidden rounded-lg border border-border bg-muted/40"
                          >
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
                          </a>
                          <div className="min-w-0 flex-1">
                            <div className="line-clamp-2 text-sm font-medium">{it.title}</div>
                            <div className="mt-1 flex flex-wrap gap-3 text-xs text-muted-foreground">
                              <span className="font-medium text-foreground">{formatPrice(it.price)}</span>
                              <span>热度 {formatHeat(it.heat)}</span>
                              <span>想要 {it.wantCount}</span>
                              {it.itemUrl && (
                                <a
                                  href={it.itemUrl}
                                  target="_blank"
                                  rel="noreferrer"
                                  className="inline-flex items-center gap-1 text-primary hover:underline"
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
                      {(report.priceBands || []).map((b) => (
                        <TableRow key={`${b.minPrice}-${b.maxPrice}`}>
                          <TableCell>
                            {formatPrice(b.minPrice)}–{formatPrice(b.maxPrice)}
                          </TableCell>
                          <TableCell className="font-mono text-muted-foreground">{b.supply}</TableCell>
                          <TableCell className="font-mono text-muted-foreground">
                            {b.wantMedian}
                          </TableCell>
                          <TableCell className="font-mono text-primary">
                            {b.opportunityScore.toFixed(2)}
                          </TableCell>
                        </TableRow>
                      ))}
                      {(report.priceBands || []).length === 0 && (
                        <TableRow>
                          <TableCell colSpan={4} className="py-6 text-center text-muted-foreground">
                            暂无价格带
                          </TableCell>
                        </TableRow>
                      )}
                    </TableBody>
                  </Table>
                </CardContent>
              </Card>
            </>
          )}
        </div>
      </SectionPageLayout.Content>
    </SectionPageLayout>
  )
}

function BriefList({ title, items }: { title: string; items?: string[] }) {
  if (!items || items.length === 0) return null
  return (
    <div>
      <div className="mb-1.5 text-xs font-medium text-primary">{title}</div>
      <ul className="list-disc space-y-1 pl-5 text-muted-foreground">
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
        <CardTitle className="text-2xl">{value}</CardTitle>
      </CardHeader>
    </Card>
  )
}

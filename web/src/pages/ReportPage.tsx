import { useState } from 'react'
import { api, type MarketReport } from '@/lib/api'
import { formatHeat, formatPrice } from '@/lib/utils'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Input } from '@/components/ui/input'

export default function ReportPage() {
  const [keyword, setKeyword] = useState('')
  const [report, setReport] = useState<MarketReport | null>(null)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')

  const run = async () => {
    setBusy(true)
    setError('')
    try {
      setReport(await api.report(keyword))
    } catch (e) {
      setError((e as Error).message)
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className="space-y-6">
      <div>
        <h1 className="font-display text-3xl text-foam">行情报告</h1>
        <p className="mt-1 text-sm text-mist">基于真实扫描入库的商品聚合热度与价格带机会分</p>
      </div>

      <div className="flex flex-col gap-3 sm:flex-row">
        <Input value={keyword} onChange={(e) => setKeyword(e.target.value)} placeholder="已扫描过的关键词" />
        <Button disabled={busy || !keyword} onClick={run}>
          {busy ? '分析中…' : '生成报告'}
        </Button>
      </div>
      {error && <div className="text-sm text-danger">{error}</div>}
      {!report && !error && (
        <div className="rounded-lg border border-line bg-panel-2 px-4 py-8 text-center text-sm text-mist">
          暂无报告。先在「关注」里创建关键词并「立即扫描」，再回来分析。
        </div>
      )}

      {report && (
        <>
          <div className="grid gap-4 md:grid-cols-4">
            <Stat label="样本" value={String(report.sampleSize)} />
            <Stat label="价格中位" value={formatPrice(report.priceMedian)} />
            <Stat label="想要中位" value={String(report.wantMedian)} />
            <Stat label="热度 P90" value={formatHeat(report.heatP90)} />
          </div>

          {report.bestBand && (
            <Card className="glow-radar">
              <CardHeader>
                <CardDescription>最佳机会带</CardDescription>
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
              <CardTitle>价格带</CardTitle>
              <CardDescription>{report.generatedNote}</CardDescription>
            </CardHeader>
            <CardContent className="overflow-x-auto">
              <table className="w-full text-left text-sm">
                <thead className="text-mist">
                  <tr className="border-b border-line">
                    <th className="py-2">区间</th>
                    <th className="py-2">供给</th>
                    <th className="py-2">想要</th>
                    <th className="py-2">机会分</th>
                  </tr>
                </thead>
                <tbody>
                  {report.priceBands.map((b) => (
                    <tr key={`${b.minPrice}-${b.maxPrice}`} className="border-b border-line/50">
                      <td className="py-2 text-foam">
                        {formatPrice(b.minPrice)}–{formatPrice(b.maxPrice)}
                      </td>
                      <td className="py-2 font-mono text-mist">{b.supply}</td>
                      <td className="py-2 font-mono text-mist">{b.wantMedian}</td>
                      <td className="py-2 font-mono text-radar">{b.opportunityScore.toFixed(2)}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </CardContent>
          </Card>
        </>
      )}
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

import { useCallback, useEffect, useMemo, useState } from 'react'
import { Link } from '@tanstack/react-router'
import { BookOpenText, Monitor, Package, Play, Plus, RefreshCw, Store } from 'lucide-react'
import { toast } from 'sonner'
import { ConfigDrawer } from '@/components/config-drawer'
import { Header } from '@/components/layout/header'
import { Main } from '@/components/layout/main'
import { ProfileDropdown } from '@/components/profile-dropdown'
import { ThemeSwitch } from '@/components/theme-switch'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { ApiError } from '@/lib/api'
import {
  confirmExpand,
  enqueueEnrich,
  listExpand,
  mirrorBackfill,
  promoteWatch,
  queueExpand,
  rejectExpand,
  type BriefPayload,
  type ExpandCandidate,
  type MarketReport,
} from './api'
import {
  createTrack,
  generateTrackBrief,
  getTrackBrief,
  getTrackReport,
  listTracks,
  parseSeeds,
  startTrack,
  type Track,
} from './tracks-api'

/**
 * 商机抓手：以赛道 Track 为主入口——建赛道、启动种子搜索、赛道简报与扩订/盯盘建议。
 */
export function MarketWorkbench() {
  const [tracks, setTracks] = useState<Track[]>([])
  const [selectedId, setSelectedId] = useState<string>('')
  const [report, setReport] = useState<MarketReport | null>(null)
  const [riskTags, setRiskTags] = useState<string[]>([])
  const [brief, setBrief] = useState<BriefPayload | null>(null)
  const [expand, setExpand] = useState<ExpandCandidate[]>([])
  const [name, setName] = useState('')
  const [seedsText, setSeedsText] = useState('')
  const [suggestWatch, setSuggestWatch] = useState('')
  const [loading, setLoading] = useState(true)
  const [busy, setBusy] = useState(false)

  const selected = useMemo(
    () => tracks.find((t) => String(t.id) === selectedId) ?? null,
    [tracks, selectedId]
  )

  const refreshTracks = useCallback(async () => {
    const data = await listTracks({ size: 50 })
    const list = data?.list ?? []
    setTracks(list)
    if (!selectedId && list.length > 0) {
      setSelectedId(String(list[0].id))
    }
    return list
  }, [selectedId])

  const refreshScope = useCallback(async (trackId: string) => {
    if (!trackId) {
      setReport(null)
      setBrief(null)
      setRiskTags([])
      return
    }
    const [r, b, e] = await Promise.all([
      getTrackReport(trackId),
      getTrackBrief(trackId),
      listExpand(),
    ])
    setReport(r?.report ?? null)
    setRiskTags(r?.riskTags ?? [])
    setBrief(b)
    setExpand(e ?? [])
  }, [])

  const refresh = useCallback(async () => {
    setLoading(true)
    try {
      const list = await refreshTracks()
      const id = selectedId || (list[0] ? String(list[0].id) : '')
      if (id) await refreshScope(id)
      else {
        const e = await listExpand()
        setExpand(e ?? [])
      }
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : '加载失败')
    } finally {
      setLoading(false)
    }
  }, [refreshTracks, refreshScope, selectedId])

  useEffect(() => {
    void refresh()
  }, []) // eslint-disable-line react-hooks/exhaustive-deps

  useEffect(() => {
    if (!selectedId) return
    void refreshScope(selectedId).catch((err) => {
      toast.error(err instanceof ApiError ? err.message : '加载赛道行情失败')
    })
  }, [selectedId, refreshScope])

  const onCreate = async () => {
    const n = name.trim()
    const seeds = seedsText
      .split(/[,，\n]/)
      .map((s) => s.trim())
      .filter(Boolean)
    if (!n || seeds.length === 0) {
      toast.error('需要赛道名称和至少一个种子词')
      return
    }
    setBusy(true)
    try {
      const t = await createTrack({ name: n, seedKeywords: seeds, intervalSec: 1800 })
      toast.success(`赛道已创建：${t.name}`)
      setName('')
      setSeedsText('')
      setSelectedId(String(t.id))
      await refreshTracks()
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : '创建失败')
    } finally {
      setBusy(false)
    }
  }

  const onStart = async () => {
    if (!selected) {
      toast.error('先选择或创建赛道')
      return
    }
    setBusy(true)
    try {
      const res = await startTrack(selected.id)
      toast.success(`已入队 ${res.jobIds?.length ?? 0} 个种子任务`)
      await refresh()
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : '启动失败（需就绪会话）')
    } finally {
      setBusy(false)
    }
  }

  return (
    <>
      <Header>
        <div className='ms-auto flex items-center space-x-4'>
          <ThemeSwitch />
          <ConfigDrawer />
          <ProfileDropdown />
        </div>
      </Header>
      <Main className='flex flex-1 flex-col gap-6'>
        <div className='flex flex-wrap items-end justify-between gap-3'>
          <div>
            <h1 className='text-2xl font-semibold tracking-tight'>赛道 / 商机</h1>
            <p className='text-muted-foreground text-sm'>
              选定赛道（如模型、软件）后启动种子搜索；调度器按间隔续转 Scout / 词网探针 / 详情。分析出简报，盯盘与扩订需确认。
            </p>
          </div>
          <div className='flex flex-wrap gap-2'>
            <Button variant='outline' onClick={() => void refresh()} disabled={loading}>
              <RefreshCw className='size-4' />
              刷新
            </Button>
            <Button onClick={() => void onStart()} disabled={busy || !selected}>
              <Play className='size-4' />
              启动赛道
            </Button>
            <Button
              variant='secondary'
              disabled={busy || !selected}
              onClick={async () => {
                if (!selected) return
                setBusy(true)
                try {
                  const res = await generateTrackBrief(selected.id)
                  setBrief(res.brief)
                  setReport(res.report)
                  setRiskTags(res.riskTags)
                  toast.success('赛道简报已生成')
                } catch (err) {
                  toast.error(err instanceof ApiError ? err.message : '生成失败')
                } finally {
                  setBusy(false)
                }
              }}
            >
              生成赛道简报
            </Button>
            <Button
              variant='outline'
              disabled={busy}
              onClick={async () => {
                setBusy(true)
                try {
                  const res = await enqueueEnrich(15)
                  toast.success(`详情任务 ${res.jobId}`)
                } catch (err) {
                  toast.error(err instanceof ApiError ? err.message : '入队失败')
                } finally {
                  setBusy(false)
                }
              }}
            >
              详情入队
            </Button>
            <Button
              variant='outline'
              disabled={busy}
              onClick={async () => {
                setBusy(true)
                try {
                  const res = await mirrorBackfill(200)
                  toast.success(
                    `转存：封面 ${res.listingCovers} · 图集 ${res.listingGalleries} · 头像 ${res.merchantAvatars}`
                  )
                } catch (err) {
                  toast.error(err instanceof ApiError ? err.message : '转存失败')
                } finally {
                  setBusy(false)
                }
              }}
            >
              图片回填
            </Button>
          </div>
        </div>

        <div className='flex flex-wrap gap-2'>
          <Button variant='outline' size='sm' asChild>
            <Link to='/listings'>
              <Package className='size-4' />
              商品
            </Link>
          </Button>
          <Button variant='outline' size='sm' asChild>
            <Link to='/merchants'>
              <Store className='size-4' />
              商家 / Scout
            </Link>
          </Button>
          <Button variant='outline' size='sm' asChild>
            <Link to='/watches'>
              <Monitor className='size-4' />
              盯盘
            </Link>
          </Button>
          <Button variant='outline' size='sm' asChild>
            <Link to='/lexicon'>
              <BookOpenText className='size-4' />
              词网
            </Link>
          </Button>
        </div>

        <section className='space-y-3 rounded-lg border p-4'>
          <h2 className='font-medium'>赛道</h2>
          <div className='flex flex-wrap gap-2'>
            <Input
              className='w-40'
              placeholder='赛道名，如 AI模型'
              value={name}
              onChange={(e) => setName(e.target.value)}
            />
            <Input
              className='min-w-64 flex-1'
              placeholder='种子词，逗号分隔：comfyui, lora, sd模型'
              value={seedsText}
              onChange={(e) => setSeedsText(e.target.value)}
            />
            <Button disabled={busy} onClick={() => void onCreate()}>
              <Plus className='size-4' />
              新建赛道
            </Button>
          </div>
          <ul className='divide-border rounded-md border'>
            {tracks.length === 0 && (
              <li className='text-muted-foreground p-3 text-sm'>尚无赛道，先建一个</li>
            )}
            {tracks.map((t) => {
              const active = String(t.id) === selectedId
              const seeds = parseSeeds(t.seedKeywords)
              return (
                <li key={t.id}>
                  <button
                    type='button'
                    className={`flex w-full items-start justify-between gap-3 p-3 text-left text-sm transition-colors ${
                      active ? 'bg-muted/60' : 'hover:bg-muted/40'
                    }`}
                    onClick={() => setSelectedId(String(t.id))}
                  >
                    <div className='min-w-0'>
                      <div className='font-medium'>
                        {t.name}
                        {!t.enabled ? ' · 停用' : ''}
                      </div>
                      <div className='text-muted-foreground truncate'>
                        种子：{seeds.join(' · ') || '—'} · 间隔 {Math.round(t.intervalSec / 60)} 分钟
                      </div>
                    </div>
                    <span className='text-muted-foreground shrink-0 text-xs'>
                      {active ? '当前' : '选择'}
                    </span>
                  </button>
                </li>
              )
            })}
          </ul>
        </section>

        <div className='grid gap-6 lg:grid-cols-2'>
          <section className='space-y-3 rounded-lg border p-4'>
            <h2 className='font-medium'>赛道简报</h2>
            <div className='bg-muted/40 min-h-40 rounded-md border p-3 text-sm whitespace-pre-wrap'>
              {brief?.summary || '尚无简报。启动赛道积累样本后点「生成赛道简报」。'}
              {brief?.note ? `\n\n(${brief.note})` : ''}
            </div>
            {brief?.hotThemes?.length ? (
              <p className='text-muted-foreground text-xs'>
                主题：{brief.hotThemes.join(' · ')}
              </p>
            ) : null}
            {brief?.actions?.length ? (
              <ul className='text-muted-foreground list-inside list-disc text-xs'>
                {brief.actions.map((a) => (
                  <li key={a}>{a}</li>
                ))}
              </ul>
            ) : null}
            <div className='flex flex-wrap gap-2 pt-1'>
              <Input
                className='w-48'
                placeholder='建议盯盘词'
                value={suggestWatch}
                onChange={(e) => setSuggestWatch(e.target.value)}
              />
              <Button
                size='sm'
                variant='outline'
                disabled={!suggestWatch.trim() || !selected}
                onClick={async () => {
                  if (!selected) return
                  try {
                    await promoteWatch(suggestWatch.trim(), undefined, selected.id)
                    toast.success('已晋升为 Watch（需会话后由调度扫描）')
                    setSuggestWatch('')
                  } catch (err) {
                    toast.error(err instanceof ApiError ? err.message : '晋升失败')
                  }
                }}
              >
                确认盯盘
              </Button>
            </div>
          </section>

          <section className='space-y-3 rounded-lg border p-4'>
            <h2 className='font-medium'>行情 / 风险</h2>
            <p className='text-sm'>
              样本 {report?.sampleSize ?? 0} · 热度中位 {report?.heatMedian?.toFixed?.(1) ?? '-'}
              {report?.bestBand
                ? ` · 最佳带 ${report.bestBand.minPrice}-${report.bestBand.maxPrice}（机会分 ${report.bestBand.opportunityScore.toFixed(2)}）`
                : ''}
            </p>
            <ul className='text-muted-foreground list-inside list-disc text-xs'>
              {riskTags.map((t) => (
                <li key={t}>{t}</li>
              ))}
            </ul>
            {report?.clusters?.length ? (
              <p className='text-xs'>
                强簇：
                {report.clusters
                  .slice(0, 5)
                  .map((c) => `${c.term}(${c.merchantCount}商)`)
                  .join(' · ')}
              </p>
            ) : null}
          </section>

          <section className='space-y-3 rounded-lg border p-4 lg:col-span-2'>
            <h2 className='font-medium'>扩订候选（需确认）</h2>
            <ul className='divide-border space-y-2 rounded-md border p-2 text-sm'>
              {expand.length === 0 && (
                <li className='text-muted-foreground p-2'>暂无候选</li>
              )}
              {expand.slice(0, 20).map((e) => (
                <li key={e.sellerId} className='flex items-center justify-between gap-2'>
                  <span>
                    {e.nick || e.sellerId} · 热度合计 {e.heatSum.toFixed(0)}
                    {e.pending ? ' ·已排队' : ''}
                  </span>
                  <span className='flex gap-1'>
                    {e.pending ? (
                      <>
                        <Button
                          size='sm'
                          onClick={async () => {
                            await confirmExpand(e.sellerId)
                            toast.success('已确认订阅')
                            await refreshScope(selectedId)
                          }}
                        >
                          确认
                        </Button>
                        <Button
                          size='sm'
                          variant='ghost'
                          onClick={async () => {
                            await rejectExpand(e.sellerId)
                            await refreshScope(selectedId)
                          }}
                        >
                          拒
                        </Button>
                      </>
                    ) : (
                      <Button
                        size='sm'
                        variant='outline'
                        onClick={async () => {
                          await queueExpand(e.sellerId)
                          toast.success('已加入待确认')
                          await refreshScope(selectedId)
                        }}
                      >
                        排队
                      </Button>
                    )}
                  </span>
                </li>
              ))}
            </ul>
          </section>
        </div>
      </Main>
    </>
  )
}

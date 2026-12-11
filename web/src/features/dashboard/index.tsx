import { useCallback, useEffect, useState } from 'react'
import { Link } from '@tanstack/react-router'
import {
  BookOpenText,
  KeyRound,
  Layers,
  Monitor,
  Package,
  Radar,
  RefreshCw,
  Store,
} from 'lucide-react'
import { toast } from 'sonner'
import { ConfigDrawer } from '@/components/config-drawer'
import { ImageLightbox } from '@/components/image-lightbox'
import { Header } from '@/components/layout/header'
import { Main } from '@/components/layout/main'
import { ProfileDropdown } from '@/components/profile-dropdown'
import { ThemeSwitch } from '@/components/theme-switch'
import { Button } from '@/components/ui/button'
import { ApiError } from '@/lib/api'
import { listJobs } from '@/features/jobs/api'
import { listLexicon } from '@/features/lexicon/api'
import { listListings, type Listing } from '@/features/listings/api'
import { ListingDetailSheet } from '@/features/listings/listing-detail-sheet'
import {
  getBrief,
  getReport,
  listFollows,
  type BriefPayload,
  type MarketReport,
} from '@/features/market/api'
import { listMerchants } from '@/features/merchants/api'
import { listSessions } from '@/features/sessions/api'
import { listWatches } from '@/features/watches/api'

type StatCard = {
  label: string
  value: string | number
  hint?: string
  to: '/listings' | '/merchants' | '/watches' | '/lexicon' | '/sessions' | '/jobs' | '/market'
  icon: typeof Package
}

export function Dashboard() {
  const [loading, setLoading] = useState(true)
  const [detailId, setDetailId] = useState<string | null>(null)
  const [detailOpen, setDetailOpen] = useState(false)
  const [listingsTotal, setListingsTotal] = useState(0)
  const [merchantsTotal, setMerchantsTotal] = useState(0)
  const [followsTotal, setFollowsTotal] = useState(0)
  const [watchesTotal, setWatchesTotal] = useState(0)
  const [lexiconTotal, setLexiconTotal] = useState(0)
  const [sessionsReady, setSessionsReady] = useState(0)
  const [sessionsTotal, setSessionsTotal] = useState(0)
  const [jobsRunning, setJobsRunning] = useState(0)
  const [jobsDead, setJobsDead] = useState(0)
  const [topHeat, setTopHeat] = useState<Listing[]>([])
  const [report, setReport] = useState<MarketReport | null>(null)
  const [brief, setBrief] = useState<BriefPayload | null>(null)
  const [riskTags, setRiskTags] = useState<string[]>([])

  const refresh = useCallback(async () => {
    setLoading(true)
    try {
      const [listings, merchants, follows, watches, lexicon, sessions, jobs, reportRes, briefRes] =
        await Promise.all([
          listListings({ size: 8, sort: 'heat' }),
          listMerchants({ size: 1 }),
          listFollows(),
          listWatches({ page: 1, size: 1 }),
          listLexicon({ size: 1 }),
          listSessions({ page: 1, size: 100 }),
          listJobs({ page: 1, size: 100 }),
          getReport(),
          getBrief(),
        ])

      setListingsTotal(listings?.total ?? 0)
      setTopHeat(listings?.list ?? [])
      setMerchantsTotal(merchants?.total ?? 0)
      setFollowsTotal(follows?.total ?? 0)
      setWatchesTotal(watches?.total ?? 0)
      setLexiconTotal(lexicon?.total ?? 0)
      const sess = sessions?.list ?? []
      setSessionsTotal(sessions?.total ?? sess.length)
      setSessionsReady(sess.filter((s) => s.enabled && s.status === 'ready').length)
      const jobList = jobs?.list ?? []
      setJobsRunning(jobList.filter((j) => j.status === 'running' || j.status === 'pending').length)
      setJobsDead(jobList.filter((j) => j.status === 'dead').length)
      setReport(reportRes?.report ?? null)
      setRiskTags(reportRes?.riskTags ?? [])
      setBrief(briefRes)
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : '加载大盘失败')
    } finally {
      setLoading(false)
    }
  }, [])

  useEffect(() => {
    void refresh()
  }, [refresh])

  const stats: StatCard[] = [
    {
      label: '在库商品',
      value: listingsTotal,
      hint: 'Listing',
      to: '/listings',
      icon: Package,
    },
    {
      label: '商家 / 订阅',
      value: `${merchantsTotal} / ${followsTotal}`,
      hint: 'MerchantFollow 启用中',
      to: '/merchants',
      icon: Store,
    },
    {
      label: '盯盘',
      value: watchesTotal,
      hint: 'Watch',
      to: '/watches',
      icon: Monitor,
    },
    {
      label: '词网',
      value: lexiconTotal,
      hint: 'LexiconTerm',
      to: '/lexicon',
      icon: BookOpenText,
    },
    {
      label: '会话 Ready',
      value: `${sessionsReady}/${sessionsTotal}`,
      hint: 'SessionPool',
      to: '/sessions',
      icon: KeyRound,
    },
    {
      label: '作业排队/死信',
      value: `${jobsRunning} / ${jobsDead}`,
      hint: '三协程池',
      to: '/jobs',
      icon: Layers,
    },
  ]

  return (
    <>
      <Header>
        <div className='ms-auto flex items-center gap-2'>
          <ThemeSwitch />
          <ConfigDrawer />
          <ProfileDropdown />
        </div>
      </Header>

      <Main className='flex flex-1 flex-col gap-6'>
        <div className='flex flex-wrap items-end justify-between gap-3'>
          <div>
            <h1 className='text-2xl font-bold tracking-tight'>数据大盘</h1>
            <p className='text-muted-foreground mt-1 max-w-2xl text-sm'>
              本机雷达库存与行情快照。冷启动与简报在「行情」页操作。
            </p>
          </div>
          <div className='flex gap-2'>
            <Button variant='outline' onClick={() => void refresh()} disabled={loading}>
              <RefreshCw className='size-4' />
              刷新
            </Button>
            <Button asChild>
              <Link to='/market'>
                <Radar className='size-4' />
                去行情
              </Link>
            </Button>
          </div>
        </div>

        <section className='grid gap-3 sm:grid-cols-2 xl:grid-cols-3'>
          {stats.map((s) => (
            <Link
              key={s.label}
              to={s.to}
              className='hover:bg-muted/40 block rounded-lg border p-4 transition-colors'
            >
              <div className='text-muted-foreground mb-2 flex items-center gap-2 text-sm'>
                <s.icon className='size-4' />
                {s.label}
              </div>
              <div className='text-2xl font-semibold tracking-tight'>{s.value}</div>
              {s.hint ? <p className='text-muted-foreground mt-1 text-xs'>{s.hint}</p> : null}
            </Link>
          ))}
        </section>

        <section className='grid gap-4 lg:grid-cols-2'>
          <div className='rounded-lg border p-4'>
            <div className='mb-3 flex items-center justify-between'>
              <h2 className='text-sm font-medium'>行情摘要</h2>
              <Button variant='ghost' size='sm' asChild>
                <Link to='/market'>详情</Link>
              </Button>
            </div>
            {report ? (
              <dl className='grid grid-cols-2 gap-3 text-sm'>
                <div>
                  <dt className='text-muted-foreground'>样本</dt>
                  <dd className='font-medium'>{report.sampleSize}</dd>
                </div>
                <div>
                  <dt className='text-muted-foreground'>价格中位</dt>
                  <dd className='font-medium'>¥{Math.round(report.priceMedian)}</dd>
                </div>
                <div>
                  <dt className='text-muted-foreground'>热度中位 / P90</dt>
                  <dd className='font-medium'>
                    {report.heatMedian.toFixed(1)} / {report.heatP90.toFixed(1)}
                  </dd>
                </div>
                <div>
                  <dt className='text-muted-foreground'>最佳机会带</dt>
                  <dd className='font-medium'>
                    {report.bestBand
                      ? `¥${report.bestBand.minPrice}-${report.bestBand.maxPrice}（分 ${report.bestBand.opportunityScore.toFixed(2)}）`
                      : '—'}
                  </dd>
                </div>
              </dl>
            ) : (
              <p className='text-muted-foreground text-sm'>
                {loading ? '加载中…' : '暂无行情样本，先冷启动搜一批商品'}
              </p>
            )}
            {riskTags.length > 0 ? (
              <ul className='mt-3 flex flex-wrap gap-1.5'>
                {riskTags.slice(0, 6).map((t) => (
                  <li
                    key={t}
                    className='bg-muted text-muted-foreground rounded px-2 py-0.5 text-xs'
                  >
                    {t}
                  </li>
                ))}
              </ul>
            ) : null}
          </div>

          <div className='rounded-lg border p-4'>
            <div className='mb-3 flex items-center justify-between'>
              <h2 className='text-sm font-medium'>商机简报</h2>
              <Button variant='ghost' size='sm' asChild>
                <Link to='/market'>生成</Link>
              </Button>
            </div>
            {brief?.summary ? (
              <div className='space-y-2 text-sm'>
                <p className='leading-relaxed'>{brief.summary}</p>
                {brief.hotThemes?.length ? (
                  <p className='text-muted-foreground text-xs'>
                    主题：{brief.hotThemes.slice(0, 4).join(' · ')}
                  </p>
                ) : null}
                {brief.note ? (
                  <p className='text-muted-foreground text-xs'>{brief.note}</p>
                ) : null}
              </div>
            ) : (
              <p className='text-muted-foreground text-sm'>
                {loading ? '加载中…' : '尚未生成简报'}
              </p>
            )}
          </div>
        </section>

        <section className='rounded-lg border'>
          <div className='flex items-center justify-between border-b px-4 py-3'>
            <h2 className='text-sm font-medium'>高热商品</h2>
            <Button variant='ghost' size='sm' asChild>
              <Link to='/listings'>全部商品</Link>
            </Button>
          </div>
          <ul className='divide-border divide-y'>
            {topHeat.length === 0 && (
              <li className='text-muted-foreground p-4 text-sm'>
                {loading ? '加载中…' : '暂无商品'}
              </li>
            )}
            {topHeat.map((r) => (
              <li key={r.id}>
                <button
                  type='button'
                  className='hover:bg-muted/40 flex w-full items-center gap-3 px-4 py-3 text-left text-sm transition-colors'
                  onClick={() => {
                    setDetailId(r.id)
                    setDetailOpen(true)
                  }}
                >
                  <ImageLightbox src={r.imageUrl} className='size-10' />
                  <div className='min-w-0 flex-1'>
                    <div className='truncate font-medium'>{r.title}</div>
                    <div className='text-muted-foreground text-xs'>
                      ¥{r.price} · 热度 {Number(r.heat).toFixed(1)} · 想要 {r.wantCount}
                      {r.sellerNick ? ` · ${r.sellerNick}` : ''}
                    </div>
                  </div>
                </button>
              </li>
            ))}
          </ul>
        </section>
      </Main>

      <ListingDetailSheet
        listingId={detailId}
        open={detailOpen}
        onOpenChange={setDetailOpen}
      />
    </>
  )
}

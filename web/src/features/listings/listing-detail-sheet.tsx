import { useEffect, useState } from 'react'
import { ExternalLink } from 'lucide-react'
import { toast } from 'sonner'
import { ImageLightbox } from '@/components/image-lightbox'
import { Button } from '@/components/ui/button'
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
} from '@/components/ui/sheet'
import { ApiError } from '@/lib/api'
import { getListing, type Listing } from './api'

function parseImageUrls(raw?: string): string[] {
  if (!raw) return []
  const t = raw.trim()
  if (!t) return []
  if (t.startsWith('[')) {
    try {
      const arr = JSON.parse(t) as unknown
      if (Array.isArray(arr)) return arr.map(String).filter(Boolean)
    } catch {
      /* fallthrough */
    }
  }
  return t.split(',').map((s) => s.trim()).filter(Boolean)
}

type Props = {
  listingId: string | null
  open: boolean
  onOpenChange: (open: boolean) => void
}

export function ListingDetailSheet({ listingId, open, onOpenChange }: Props) {
  const [row, setRow] = useState<Listing | null>(null)
  const [loading, setLoading] = useState(false)

  useEffect(() => {
    if (!open || !listingId) {
      setRow(null)
      return
    }
    let cancelled = false
    setLoading(true)
    void getListing(listingId)
      .then((data) => {
        if (!cancelled) setRow(data)
      })
      .catch((err) => {
        if (!cancelled) {
          toast.error(err instanceof ApiError ? err.message : '加载详情失败')
          onOpenChange(false)
        }
      })
      .finally(() => {
        if (!cancelled) setLoading(false)
      })
    return () => {
      cancelled = true
    }
  }, [open, listingId, onOpenChange])

  const gallery = (() => {
    if (!row) return [] as string[]
    const fromJson = parseImageUrls(row.imageUrls)
    if (fromJson.length > 0) return fromJson
    return row.imageUrl ? [row.imageUrl] : []
  })()

  return (
    <Sheet open={open} onOpenChange={onOpenChange}>
      <SheetContent className='w-full overflow-y-auto sm:max-w-lg'>
        <SheetHeader>
          <SheetTitle className='text-left leading-snug'>
            {loading ? '加载中…' : (row?.title ?? '商品详情')}
          </SheetTitle>
          <SheetDescription className='text-left font-mono text-xs'>
            {row?.itemId ?? '—'}
          </SheetDescription>
        </SheetHeader>

        {row && (
          <div className='mt-4 flex flex-col gap-4 px-1 pb-6'>
            {gallery.length > 0 ? (
              <div className='flex gap-2 overflow-x-auto pb-1'>
                {gallery.map((src) => (
                  <ImageLightbox
                    key={src}
                    src={src}
                    className='size-28 rounded-md'
                  />
                ))}
              </div>
            ) : (
              <div className='bg-muted text-muted-foreground flex h-28 items-center justify-center rounded-md text-sm'>
                无图
              </div>
            )}

            <dl className='grid grid-cols-2 gap-x-3 gap-y-2 text-sm'>
              <div>
                <dt className='text-muted-foreground'>现价</dt>
                <dd className='font-medium'>¥{row.price}</dd>
              </div>
              <div>
                <dt className='text-muted-foreground'>热度</dt>
                <dd className='font-medium'>{Number(row.heat).toFixed(1)}</dd>
              </div>
              <div>
                <dt className='text-muted-foreground'>想要</dt>
                <dd>{row.wantCount}</dd>
              </div>
              <div>
                <dt className='text-muted-foreground'>浏览</dt>
                <dd>{row.browseCount}</dd>
              </div>
              <div>
                <dt className='text-muted-foreground'>收藏</dt>
                <dd>{row.collectCount ?? 0}</dd>
              </div>
              <div>
                <dt className='text-muted-foreground'>状态</dt>
                <dd>{row.status}</dd>
              </div>
              <div className='col-span-2'>
                <dt className='text-muted-foreground'>卖家</dt>
                <dd>
                  {row.sellerNick || '—'}
                  {row.sellerId ? (
                    <span className='text-muted-foreground ms-1 font-mono text-xs'>
                      {row.sellerId}
                    </span>
                  ) : null}
                </dd>
              </div>
              {row.location ? (
                <div className='col-span-2'>
                  <dt className='text-muted-foreground'>地区</dt>
                  <dd>{row.location}</dd>
                </div>
              ) : null}
              {row.conditionLabel ? (
                <div>
                  <dt className='text-muted-foreground'>成色</dt>
                  <dd>{row.conditionLabel}</dd>
                </div>
              ) : null}
              {row.keyword ? (
                <div>
                  <dt className='text-muted-foreground'>关键词</dt>
                  <dd>{row.keyword}</dd>
                </div>
              ) : null}
              {row.lastSeenAt ? (
                <div className='col-span-2'>
                  <dt className='text-muted-foreground'>最近见到</dt>
                  <dd className='text-xs'>{new Date(row.lastSeenAt).toLocaleString()}</dd>
                </div>
              ) : null}
            </dl>

            {row.description ? (
              <div>
                <h4 className='mb-1 text-sm font-medium'>详情正文</h4>
                <p className='text-muted-foreground whitespace-pre-wrap text-sm leading-relaxed'>
                  {row.description}
                </p>
              </div>
            ) : (
              <p className='text-muted-foreground text-sm'>
                尚无详情正文（可对商品跑 listing.enrich 补拉）
              </p>
            )}

            {row.itemUrl ? (
              <Button variant='outline' asChild className='w-fit'>
                <a href={row.itemUrl} target='_blank' rel='noreferrer'>
                  <ExternalLink className='size-4' />
                  打开闲鱼原页
                </a>
              </Button>
            ) : null}
          </div>
        )}
      </SheetContent>
    </Sheet>
  )
}

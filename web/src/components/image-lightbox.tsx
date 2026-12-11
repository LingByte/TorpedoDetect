import { useState, type MouseEvent } from 'react'
import {
  Dialog,
  DialogContent,
  DialogTitle,
} from '@/components/ui/dialog'
import { cn } from '@/lib/utils'

type ImageLightboxProps = {
  src?: string | null
  alt?: string
  className?: string
  imgClassName?: string
  /** 无图时占位文案 */
  empty?: string
}

/** 缩略图可点，弹层查看大图 */
export function ImageLightbox({
  src,
  alt = '',
  className,
  imgClassName,
  empty = '无图',
}: ImageLightboxProps) {
  const [open, setOpen] = useState(false)
  const url = (src ?? '').trim()

  if (!url) {
    return (
      <div
        className={cn(
          'bg-muted text-muted-foreground flex shrink-0 items-center justify-center rounded text-xs',
          className
        )}
      >
        {empty}
      </div>
    )
  }

  const openPreview = (e: MouseEvent) => {
    e.preventDefault()
    e.stopPropagation()
    setOpen(true)
  }

  return (
    <>
      <button
        type='button'
        className={cn(
          'bg-muted shrink-0 overflow-hidden rounded focus-visible:ring-ring focus-visible:ring-2 focus-visible:outline-none',
          className
        )}
        onClick={openPreview}
        aria-label='查看大图'
      >
        <img
          src={url}
          alt={alt}
          className={cn('size-full object-cover', imgClassName)}
          loading='lazy'
        />
      </button>
      <Dialog open={open} onOpenChange={setOpen}>
        <DialogContent className='max-w-3xl border-none bg-transparent p-2 shadow-none sm:max-w-4xl'>
          <DialogTitle className='sr-only'>图片预览</DialogTitle>
          <img
            src={url}
            alt={alt}
            className='max-h-[85vh] w-full rounded-md object-contain'
          />
        </DialogContent>
      </Dialog>
    </>
  )
}

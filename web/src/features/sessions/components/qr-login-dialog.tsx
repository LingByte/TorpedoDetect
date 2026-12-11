import { useEffect, useRef, useState } from 'react'
import { Loader2 } from 'lucide-react'
import { toast } from 'sonner'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { ApiError } from '@/lib/api'
import {
  cancelSessionQRLogin,
  getSessionQRLogin,
  sessionDisplayName,
  startSessionQRLogin,
  type LoginQRResult,
  type Session,
} from '../api'

type QrLoginDialogProps = {
  session: Session | null
  open: boolean
  onOpenChange: (open: boolean) => void
  onDone: () => void
}

const IN_PROGRESS = new Set([
  'waiting_scan',
  'scanned',
  'confirming',
])

function statusHint(job: Pick<LoginQRResult, 'status' | 'message' | 'remainSec'>) {
  const base =
    job.message ||
    ({
      waiting_scan: '请用闲鱼 App 扫码',
      scanned: '已扫码，请在手机上确认登录',
      confirming: '正在完成登录…',
      confirmed: '登录成功',
      expired: '二维码已过期',
      failed: '扫码失败',
      cancelled: '已取消',
      idle: '',
    }[job.status] ??
      job.status)

  if (
    IN_PROGRESS.has(job.status) &&
    typeof job.remainSec === 'number' &&
    job.remainSec >= 0
  ) {
    return `${base}（剩余 ${job.remainSec}s）`
  }
  return base
}

export function QrLoginDialog({
  session,
  open,
  onOpenChange,
  onDone,
}: QrLoginDialogProps) {
  const [qrBase64, setQrBase64] = useState<string | null>(null)
  const [status, setStatus] = useState('idle')
  const [message, setMessage] = useState('')
  const [loading, setLoading] = useState(false)
  const pollRef = useRef<number | null>(null)
  const sessionId = session?.id
  const inProgress = IN_PROGRESS.has(status)

  const stopPoll = () => {
    if (pollRef.current != null) {
      window.clearInterval(pollRef.current)
      pollRef.current = null
    }
  }

  const applyJob = (job: LoginQRResult) => {
    setStatus(job.status)
    setMessage(statusHint(job))
    if (job.qrPngBase64) setQrBase64(job.qrPngBase64)
  }

  const finishTerminal = (job: LoginQRResult) => {
    stopPoll()
    if (job.status === 'confirmed') {
      toast.success('扫码登录成功')
      onDone()
      onOpenChange(false)
      return
    }
    if (job.status === 'cancelled') {
      toast.message(job.message || '已取消扫码')
      onDone()
      return
    }
    toast.error(job.message || '扫码登录未完成')
    onDone()
  }

  const startPoll = (id: string) => {
    stopPoll()
    const tick = async () => {
      try {
        const job = await getSessionQRLogin(id)
        applyJob(job)
        if (
          job.status === 'confirmed' ||
          job.status === 'cancelled' ||
          job.status === 'failed' ||
          job.status === 'expired'
        ) {
          finishTerminal(job)
        }
      } catch (err) {
        stopPoll()
        toast.error(err instanceof ApiError ? err.message : '轮询登录状态失败')
      }
    }
    void tick()
    pollRef.current = window.setInterval(() => void tick(), 1000)
  }

  const startLogin = async (id: string) => {
    setLoading(true)
    setMessage('正在获取二维码…')
    try {
      const existing = await getSessionQRLogin(id)
      if (IN_PROGRESS.has(existing.status) && existing.qrPngBase64) {
        applyJob(existing)
        startPoll(id)
        return
      }

      try {
        const result = await startSessionQRLogin(id, 180)
        applyJob(result)
        setQrBase64(result.qrPngBase64 || null)
        startPoll(id)
      } catch (err) {
        if (err instanceof ApiError && err.code === 1004) {
          const job = await getSessionQRLogin(id)
          applyJob(job)
          if (job.qrPngBase64 || IN_PROGRESS.has(job.status)) startPoll(id)
          return
        }
        throw err
      }
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : '启动扫码失败')
      setStatus('failed')
      setMessage(err instanceof ApiError ? err.message : '启动扫码失败')
    } finally {
      setLoading(false)
    }
  }

  const handleCancel = async () => {
    stopPoll()
    if (sessionId && inProgress) {
      try {
        await cancelSessionQRLogin(sessionId)
      } catch {
        // ignore
      }
    }
    onOpenChange(false)
    onDone()
  }

  useEffect(() => {
    if (!open || !sessionId) {
      stopPoll()
      setQrBase64(null)
      setStatus('idle')
      setMessage('')
      setLoading(false)
      return
    }
    void startLogin(sessionId)
    return stopPoll
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open, sessionId])

  return (
    <Dialog
      open={open}
      onOpenChange={(next) => {
        if (!next) void handleCancel()
        else onOpenChange(next)
      }}
    >
      <DialogContent className='sm:max-w-sm'>
        <DialogHeader>
          <DialogTitle>扫码登录</DialogTitle>
          <DialogDescription>
            {session
              ? `会话「${sessionDisplayName(session)}」— 请用闲鱼 App 扫码确认`
              : '请用闲鱼 App 扫码确认'}
          </DialogDescription>
        </DialogHeader>

        <div className='flex flex-col items-center gap-3 py-2'>
          {qrBase64 ? (
            <img
              src={`data:image/png;base64,${qrBase64}`}
              alt='登录二维码'
              className={`size-56 rounded-md border bg-white p-2 ${
                status === 'scanned' || status === 'confirming'
                  ? 'opacity-80'
                  : ''
              }`}
            />
          ) : (
            <div className='flex size-56 items-center justify-center rounded-md border border-dashed text-sm text-muted-foreground'>
              {loading ? (
                <span className='inline-flex items-center gap-2'>
                  <Loader2 className='size-4 animate-spin' />
                  正在生成二维码…
                </span>
              ) : (
                '暂无二维码'
              )}
            </div>
          )}
          <div className='space-y-1 text-center'>
            <p className='inline-flex items-center justify-center gap-2 text-sm text-muted-foreground'>
              {inProgress ? (
                <Loader2 className='size-3.5 animate-spin' />
              ) : null}
              {message ||
                (status === 'idle' ? '' : status)}
            </p>
            {status === 'scanned' ? (
              <p className='text-xs text-amber-700 dark:text-amber-400'>
                已检测到扫码，请在闲鱼 App 点确认
              </p>
            ) : null}
            {status === 'confirming' ? (
              <p className='text-xs text-sky-700 dark:text-sky-400'>
                确认成功，正在写入本机登录态
              </p>
            ) : null}
          </div>
        </div>

        <DialogFooter className='gap-2 sm:justify-between'>
          <Button
            type='button'
            variant='outline'
            onClick={() => void handleCancel()}
          >
            {inProgress ? '取消' : '关闭'}
          </Button>
          {!inProgress && status !== 'confirmed' && sessionId && (
            <Button
              type='button'
              disabled={loading}
              onClick={() => void startLogin(sessionId)}
            >
              重新生成
            </Button>
          )}
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

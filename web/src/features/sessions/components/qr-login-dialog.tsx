import { useEffect, useRef, useState } from 'react'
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
  startSessionQRLogin,
  type Session,
} from '../api'

type QrLoginDialogProps = {
  session: Session | null
  open: boolean
  onOpenChange: (open: boolean) => void
  onDone: () => void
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

  const stopPoll = () => {
    if (pollRef.current != null) {
      window.clearInterval(pollRef.current)
      pollRef.current = null
    }
  }

  const applyJob = (job: {
    status: string
    message?: string
    qrPngBase64?: string
  }) => {
    setStatus(job.status)
    if (job.message) setMessage(job.message)
    if (job.qrPngBase64) setQrBase64(job.qrPngBase64)
  }

  const startPoll = (id: string) => {
    stopPoll()
    pollRef.current = window.setInterval(async () => {
      try {
        const job = await getSessionQRLogin(id)
        applyJob(job)

        if (job.status === 'confirmed') {
          stopPoll()
          toast.success('扫码登录成功')
          onDone()
          onOpenChange(false)
          return
        }
        if (job.status === 'cancelled') {
          stopPoll()
          toast.message(job.message || '已取消扫码')
          onDone()
          return
        }
        if (job.status === 'failed' || job.status === 'expired') {
          stopPoll()
          toast.error(job.message || '扫码登录未完成')
          onDone()
        }
      } catch (err) {
        stopPoll()
        toast.error(err instanceof ApiError ? err.message : '轮询登录状态失败')
      }
    }, 2000)
  }

  const startLogin = async (id: string) => {
    setLoading(true)
    setMessage('')
    try {
      const existing = await getSessionQRLogin(id)
      if (existing.status === 'waiting_scan' && existing.qrPngBase64) {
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
        // StrictMode / 重复点击时可能已有进行中的任务
        if (err instanceof ApiError && err.code === 1004) {
          const job = await getSessionQRLogin(id)
          applyJob(job)
          if (job.qrPngBase64) startPoll(id)
          return
        }
        throw err
      }
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : '启动扫码失败')
      setStatus('failed')
    } finally {
      setLoading(false)
    }
  }

  const handleCancel = async () => {
    stopPoll()
    if (sessionId && status === 'waiting_scan') {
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
              ? `会话「${session.name}」— 请用闲鱼 App 扫码确认`
              : '请用闲鱼 App 扫码确认'}
          </DialogDescription>
        </DialogHeader>

        <div className='flex flex-col items-center gap-3 py-2'>
          {qrBase64 ? (
            <img
              src={`data:image/png;base64,${qrBase64}`}
              alt='登录二维码'
              className='size-56 rounded-md border bg-white p-2'
            />
          ) : (
            <div className='flex size-56 items-center justify-center rounded-md border border-dashed text-sm text-muted-foreground'>
              {loading ? '正在生成二维码…' : '暂无二维码'}
            </div>
          )}
          <p className='text-center text-sm text-muted-foreground'>
            {message ||
              (status === 'waiting_scan'
                ? '等待扫码确认…'
                : status === 'idle'
                  ? ''
                  : status)}
          </p>
        </div>

        <DialogFooter className='gap-2 sm:justify-between'>
          <Button type='button' variant='outline' onClick={() => void handleCancel()}>
            {status === 'waiting_scan' ? '取消' : '关闭'}
          </Button>
          {status !== 'waiting_scan' && status !== 'confirmed' && sessionId && (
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

import { useEffect, useState } from 'react'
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
import { deleteJobLogs, listJobLogs, type Job, type JobLog } from '../api'

type JobLogsDialogProps = {
  job: Job | null
  open: boolean
  onOpenChange: (open: boolean) => void
}

export function JobLogsDialog({ job, open, onOpenChange }: JobLogsDialogProps) {
  const [logs, setLogs] = useState<JobLog[]>([])
  const [loading, setLoading] = useState(false)

  const load = async () => {
    if (!job) return
    setLoading(true)
    try {
      const rows = await listJobLogs(job.id)
      setLogs(rows ?? [])
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : '加载日志失败')
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    if (open && job) void load()
    if (!open) setLogs([])
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open, job?.id])

  const clear = async () => {
    if (!job) return
    try {
      await deleteJobLogs(job.id)
      setLogs([])
      toast.success('日志已清空')
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : '清空失败')
    }
  }

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className='sm:max-w-lg'>
        <DialogHeader>
          <DialogTitle>作业日志</DialogTitle>
          <DialogDescription>
            {job ? `${job.kind} · ${job.id}` : ''}
          </DialogDescription>
        </DialogHeader>
        <div className='max-h-80 overflow-auto rounded-md border bg-muted/30 p-3 font-mono text-xs'>
          {loading ? (
            <p className='text-muted-foreground'>加载中…</p>
          ) : logs.length === 0 ? (
            <p className='text-muted-foreground'>暂无日志</p>
          ) : (
            <ul className='space-y-2'>
              {logs.map((log, i) => (
                <li key={log.id ?? i}>
                  <span className='text-muted-foreground'>
                    [{log.level}] {new Date(log.createdAt).toLocaleString()}
                  </span>
                  <div>{log.message}</div>
                </li>
              ))}
            </ul>
          )}
        </div>
        <DialogFooter className='gap-2'>
          <Button type='button' variant='outline' onClick={() => void load()}>
            刷新
          </Button>
          <Button type='button' variant='destructive' onClick={() => void clear()}>
            清空日志
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

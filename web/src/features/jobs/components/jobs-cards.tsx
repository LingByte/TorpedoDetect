import { FileText, MoreHorizontal, Trash2 } from 'lucide-react'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import type { Job } from '../api'
import { jobStatusBadgeClass, jobStatusLabel } from '../status'

type JobsCardsProps = {
  jobs: Job[]
  onLogs: (job: Job) => void
  onDelete: (job: Job) => void
}

function shortId(id: string) {
  return id.length > 12 ? `${id.slice(0, 8)}…` : id
}

export function JobsCards({ jobs, onLogs, onDelete }: JobsCardsProps) {
  if (jobs.length === 0) {
    return (
      <div className='rounded-lg border border-dashed px-6 py-16 text-center text-sm text-muted-foreground'>
        还没有作业。扫描编排提交后会出现在这里。
      </div>
    )
  }

  return (
    <div className='grid gap-4 sm:grid-cols-2 xl:grid-cols-3'>
      {jobs.map((job) => (
        <article
          key={job.id}
          className='flex flex-col gap-3 rounded-lg border bg-card p-4 shadow-xs'
        >
          <div className='flex items-start justify-between gap-2'>
            <div className='min-w-0 space-y-1'>
              <h3 className='truncate font-semibold'>{job.kind}</h3>
              <p className='truncate text-xs text-muted-foreground'>
                {job.pool} · {shortId(job.id)}
              </p>
            </div>
            <div className='flex shrink-0 items-center gap-1'>
              <Badge className={jobStatusBadgeClass(job.status)}>
                {jobStatusLabel[job.status] ?? job.status}
              </Badge>
              <DropdownMenu>
                <DropdownMenuTrigger asChild>
                  <Button variant='ghost' size='icon' className='size-8'>
                    <MoreHorizontal className='size-4' />
                    <span className='sr-only'>更多</span>
                  </Button>
                </DropdownMenuTrigger>
                <DropdownMenuContent align='end'>
                  <DropdownMenuItem onClick={() => onLogs(job)}>
                    <FileText />
                    查看日志
                  </DropdownMenuItem>
                  <DropdownMenuItem
                    variant='destructive'
                    onClick={() => onDelete(job)}
                  >
                    <Trash2 />
                    删除
                  </DropdownMenuItem>
                </DropdownMenuContent>
              </DropdownMenu>
            </div>
          </div>

          <div className='space-y-1 text-xs text-muted-foreground'>
            <p>
              尝试 {job.attempts}/{job.maxAttempts}
              {job.priority ? ` · 优先 ${job.priority}` : ''}
            </p>
            <p>更新 {new Date(job.updatedAt).toLocaleString()}</p>
            {job.lastError ? (
              <p className='line-clamp-2 text-destructive'>{job.lastError}</p>
            ) : null}
          </div>

          <div className='mt-auto flex flex-wrap gap-2'>
            <Button size='sm' variant='outline' onClick={() => onLogs(job)}>
              <FileText />
              日志
            </Button>
            <Button size='sm' variant='ghost' onClick={() => onDelete(job)}>
              <Trash2 />
              删除
            </Button>
          </div>
        </article>
      ))}
    </div>
  )
}

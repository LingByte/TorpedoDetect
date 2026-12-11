import type { JobStatus } from './api'

export const jobStatusLabel: Record<JobStatus, string> = {
  pending: '等待中',
  running: '执行中',
  succeeded: '成功',
  failed: '失败',
  dead: '死信',
  cancelled: '已取消',
}

export function jobStatusBadgeClass(status: JobStatus): string {
  switch (status) {
    case 'succeeded':
      return 'border-transparent bg-emerald-600/15 text-emerald-700 dark:text-emerald-400'
    case 'running':
      return 'border-transparent bg-sky-600/15 text-sky-700 dark:text-sky-400'
    case 'pending':
      return 'border-transparent bg-amber-600/15 text-amber-800 dark:text-amber-400'
    case 'failed':
    case 'dead':
      return 'border-transparent bg-destructive/15 text-destructive'
    case 'cancelled':
      return 'border-transparent bg-muted text-muted-foreground'
    default:
      return 'border-transparent bg-secondary text-secondary-foreground'
  }
}

import type { SessionStatus } from './api'

export const sessionStatusLabel: Record<SessionStatus, string> = {
  unknown: '未知',
  ready: '就绪',
  busy: '使用中',
  need_login: '待登录',
  need_verify: '待验证',
  cooldown: '冷却中',
  disabled: '已禁用',
  error: '异常',
}

export function statusBadgeClass(status: SessionStatus): string {
  switch (status) {
    case 'ready':
      return 'border-transparent bg-emerald-600/15 text-emerald-700 dark:text-emerald-400'
    case 'busy':
      return 'border-transparent bg-sky-600/15 text-sky-700 dark:text-sky-400'
    case 'need_login':
    case 'need_verify':
      return 'border-transparent bg-amber-600/15 text-amber-800 dark:text-amber-400'
    case 'cooldown':
    case 'error':
      return 'border-transparent bg-destructive/15 text-destructive'
    case 'disabled':
      return 'border-transparent bg-muted text-muted-foreground'
    default:
      return 'border-transparent bg-secondary text-secondary-foreground'
  }
}

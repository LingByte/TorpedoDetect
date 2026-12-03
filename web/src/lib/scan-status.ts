import type { ScanRun } from '@/lib/api'

export function scanStatusLabel(status: string) {
  switch (status) {
    case 'enriching':
      return '补详情'
    case 'running':
      return '拉列表'
    case 'pending':
      return '排队'
    case 'failed':
      return '失败'
    case 'partial':
      return '部分成功'
    case 'success':
      return '成功'
    default:
      return status
  }
}

export function scanStatusVariant(
  status: string,
): 'default' | 'danger' | 'amber' | 'muted' | 'success' {
  switch (status) {
    case 'success':
      return 'success'
    case 'failed':
      return 'danger'
    case 'partial':
    case 'enriching':
    case 'running':
      return 'amber'
    default:
      return 'muted'
  }
}

export type { ScanRun }

import { useCallback, useEffect, useState } from 'react'
import { getRouteApi } from '@tanstack/react-router'
import { RefreshCw, Trash2 } from 'lucide-react'
import { toast } from 'sonner'
import { ConfigDrawer } from '@/components/config-drawer'
import { ConfirmDialog } from '@/components/confirm-dialog'
import { DataTablePagination } from '@/components/data-table'
import { Header } from '@/components/layout/header'
import { Main } from '@/components/layout/main'
import { ProfileDropdown } from '@/components/profile-dropdown'
import { ThemeSwitch } from '@/components/theme-switch'
import { Button } from '@/components/ui/button'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { useServerPagination } from '@/hooks/use-server-pagination'
import { ApiError } from '@/lib/api'
import {
  deleteJob,
  deleteJobsByStatus,
  listJobs,
  type Job,
} from './api'
import { JobLogsDialog } from './components/job-logs-dialog'
import { JobsCards } from './components/jobs-cards'

const STATUS_FILTERS = [
  { value: 'all', label: '全部状态' },
  { value: 'pending', label: '等待中' },
  { value: 'running', label: '执行中' },
  { value: 'succeeded', label: '成功' },
  { value: 'failed', label: '失败' },
  { value: 'dead', label: '死信' },
  { value: 'cancelled', label: '已取消' },
]

const routeApi = getRouteApi('/_authenticated/jobs/')

export function Jobs() {
  const search = routeApi.useSearch()
  const navigate = routeApi.useNavigate()
  const [jobs, setJobs] = useState<Job[]>([])
  const [total, setTotal] = useState(0)
  const [loading, setLoading] = useState(true)
  const [logsJob, setLogsJob] = useState<Job | null>(null)
  const [deleteTarget, setDeleteTarget] = useState<Job | null>(null)
  const [deleting, setDeleting] = useState(false)
  const [purging, setPurging] = useState(false)

  const status = search.status ?? 'all'

  const { table, page, pageSize } = useServerPagination({
    search,
    navigate,
    total,
  })

  const refresh = useCallback(async () => {
    setLoading(true)
    try {
      const data = await listJobs({
        status: status === 'all' ? undefined : status,
        page,
        size: pageSize,
      })
      setJobs(data?.list ?? [])
      setTotal(data?.total ?? 0)
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : '加载作业失败')
    } finally {
      setLoading(false)
    }
  }, [status, page, pageSize])

  useEffect(() => {
    void refresh()
  }, [refresh])

  const handleDelete = async () => {
    if (!deleteTarget) return
    setDeleting(true)
    try {
      await deleteJob(deleteTarget.id)
      toast.success('作业已删除')
      setDeleteTarget(null)
      await refresh()
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : '删除失败')
    } finally {
      setDeleting(false)
    }
  }

  const handlePurgeTerminal = async () => {
    setPurging(true)
    try {
      const res = await deleteJobsByStatus('succeeded,dead,cancelled')
      toast.success(`已清理 ${res.deleted} 条终态作业`)
      await refresh()
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : '清理失败')
    } finally {
      setPurging(false)
    }
  }

  return (
    <>
      <Header fixed>
        <div className='ms-auto flex items-center gap-2'>
          <ThemeSwitch />
          <ConfigDrawer />
          <ProfileDropdown />
        </div>
      </Header>

      <Main className='flex flex-1 flex-col gap-4 sm:gap-6'>
        <div className='flex flex-wrap items-end justify-between gap-2'>
          <div>
            <h2 className='text-2xl font-bold tracking-tight'>任务池</h2>
            <p className='text-muted-foreground'>
              Workpool 持久化作业：查看状态、日志，清理终态任务。
              {total > 0 ? ` 共 ${total} 条` : ''}
            </p>
          </div>
          <div className='flex flex-wrap items-center gap-2'>
            <Select
              value={status}
              onValueChange={(value) => {
                navigate({
                  search: (prev) => ({
                    ...prev,
                    status: value === 'all' ? undefined : value,
                    page: undefined,
                  }),
                })
              }}
            >
              <SelectTrigger className='w-[140px]'>
                <SelectValue placeholder='状态' />
              </SelectTrigger>
              <SelectContent>
                {STATUS_FILTERS.map((f) => (
                  <SelectItem key={f.value} value={f.value}>
                    {f.label}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
            <Button
              variant='outline'
              size='sm'
              onClick={() => void refresh()}
              disabled={loading}
            >
              <RefreshCw className={loading ? 'animate-spin' : undefined} />
              刷新
            </Button>
            <Button
              variant='outline'
              size='sm'
              disabled={purging}
              onClick={() => void handlePurgeTerminal()}
            >
              <Trash2 />
              {purging ? '清理中…' : '清理终态'}
            </Button>
          </div>
        </div>

        {loading && jobs.length === 0 ? (
          <div className='rounded-lg border border-dashed px-6 py-16 text-center text-sm text-muted-foreground'>
            加载中…
          </div>
        ) : (
          <>
            <JobsCards
              jobs={jobs}
              onLogs={setLogsJob}
              onDelete={setDeleteTarget}
            />
            <DataTablePagination table={table} />
          </>
        )}
      </Main>

      <JobLogsDialog
        job={logsJob}
        open={!!logsJob}
        onOpenChange={(open) => {
          if (!open) setLogsJob(null)
        }}
      />

      <ConfirmDialog
        open={!!deleteTarget}
        onOpenChange={(open) => {
          if (!open) setDeleteTarget(null)
        }}
        title='删除作业'
        desc={
          deleteTarget
            ? `确定删除作业「${deleteTarget.kind}」(${deleteTarget.id})？日志会一并删除。`
            : ''
        }
        confirmText='删除'
        destructive
        isLoading={deleting}
        handleConfirm={() => void handleDelete()}
      />
    </>
  )
}

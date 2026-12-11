import { useCallback, useEffect, useState } from 'react'
import { getRouteApi } from '@tanstack/react-router'
import { QrCode, RefreshCw } from 'lucide-react'
import { toast } from 'sonner'
import { ConfigDrawer } from '@/components/config-drawer'
import { ConfirmDialog } from '@/components/confirm-dialog'
import { DataTablePagination } from '@/components/data-table'
import { Header } from '@/components/layout/header'
import { Main } from '@/components/layout/main'
import { ProfileDropdown } from '@/components/profile-dropdown'
import { ThemeSwitch } from '@/components/theme-switch'
import { Button } from '@/components/ui/button'
import { useServerPagination } from '@/hooks/use-server-pagination'
import { ApiError } from '@/lib/api'
import {
  createSession,
  deleteSession,
  listSessions,
  sessionDisplayName,
  startSessionHealth,
  updateSession,
  waitSessionHealth,
  type Session,
} from './api'
import { QrLoginDialog } from './components/qr-login-dialog'
import { SessionsCards } from './components/sessions-cards'

const routeApi = getRouteApi('/_authenticated/sessions/')

export function Sessions() {
  const search = routeApi.useSearch()
  const navigate = routeApi.useNavigate()
  const [sessions, setSessions] = useState<Session[]>([])
  const [total, setTotal] = useState(0)
  const [loading, setLoading] = useState(true)
  const [busyId, setBusyId] = useState<string | null>(null)
  const [healthIds, setHealthIds] = useState<Set<string>>(() => new Set())
  const [adding, setAdding] = useState(false)
  const [qrSession, setQrSession] = useState<Session | null>(null)
  const [deleteTarget, setDeleteTarget] = useState<Session | null>(null)
  const [deleting, setDeleting] = useState(false)

  const { table, page, pageSize } = useServerPagination({
    search,
    navigate,
    total,
  })

  const refresh = useCallback(async () => {
    setLoading(true)
    try {
      const data = await listSessions({ page, size: pageSize })
      setSessions(data?.list ?? [])
      setTotal(data?.total ?? 0)
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : '加载会话失败')
    } finally {
      setLoading(false)
    }
  }, [page, pageSize])

  useEffect(() => {
    void refresh()
  }, [refresh])

  const handleScanAdd = async () => {
    setAdding(true)
    try {
      const row = await createSession({})
      setQrSession(row)
      await refresh()
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : '创建会话失败')
    } finally {
      setAdding(false)
    }
  }

  const handleHealth = async (session: Session) => {
    if (healthIds.has(session.id)) return
    setHealthIds((prev) => new Set(prev).add(session.id))
    toast.message(`「${sessionDisplayName(session)}」探活中…`)
    try {
      await startSessionHealth(session.id)
      const result = await waitSessionHealth(session.id)
      if (result.status === 'done') {
        toast.success(`「${sessionDisplayName(session)}」探活完成`)
      } else {
        toast.error(result.message || '探活失败')
      }
      await refresh()
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : '探活失败')
    } finally {
      setHealthIds((prev) => {
        const next = new Set(prev)
        next.delete(session.id)
        return next
      })
    }
  }

  const handleToggleEnabled = async (session: Session) => {
    setBusyId(session.id)
    try {
      await updateSession(session.id, { enabled: !session.enabled })
      toast.success(session.enabled ? '已停用' : '已启用')
      await refresh()
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : '更新失败')
    } finally {
      setBusyId(null)
    }
  }

  const handleDelete = async () => {
    if (!deleteTarget) return
    setDeleting(true)
    try {
      await deleteSession(deleteTarget.id)
      toast.success('会话已删除')
      setDeleteTarget(null)
      await refresh()
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : '删除失败')
    } finally {
      setDeleting(false)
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
            <h2 className='text-2xl font-bold tracking-tight'>会话池</h2>
            <p className='text-muted-foreground'>
              扫码添加闲鱼登录态，供扫描租借复用。
              {total > 0 ? ` 共 ${total} 条` : ''}
            </p>
          </div>
          <div className='flex items-center gap-2'>
            <Button
              variant='outline'
              size='sm'
              onClick={() => void refresh()}
              disabled={loading}
            >
              <RefreshCw className={loading ? 'animate-spin' : undefined} />
              刷新
            </Button>
            <Button size='sm' disabled={adding} onClick={() => void handleScanAdd()}>
              <QrCode />
              {adding ? '准备中…' : '扫码添加'}
            </Button>
          </div>
        </div>

        {loading && sessions.length === 0 ? (
          <div className='rounded-md border border-dashed px-6 py-16 text-center text-sm text-muted-foreground'>
            加载中…
          </div>
        ) : (
          <>
            <SessionsCards
              sessions={sessions}
              busyId={busyId}
              healthIds={healthIds}
              onQrLogin={setQrSession}
              onHealth={(s) => void handleHealth(s)}
              onToggleEnabled={(s) => void handleToggleEnabled(s)}
              onDelete={setDeleteTarget}
            />
            <DataTablePagination table={table} />
          </>
        )}
      </Main>

      <QrLoginDialog
        session={qrSession}
        open={!!qrSession}
        onOpenChange={(open) => {
          if (!open) setQrSession(null)
        }}
        onDone={() => void refresh()}
      />

      <ConfirmDialog
        open={!!deleteTarget}
        onOpenChange={(open) => {
          if (!open) setDeleteTarget(null)
        }}
        title='删除会话'
        desc={
          deleteTarget
            ? `确定删除「${sessionDisplayName(deleteTarget)}」？仅删除库内登记，不会自动清理本机 Profile。`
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

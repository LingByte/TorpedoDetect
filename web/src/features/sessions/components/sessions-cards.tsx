import {
  HeartPulse,
  MoreHorizontal,
  Power,
  QrCode,
  Trash2,
} from 'lucide-react'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { sessionDisplayName, type Session } from '../api'
import { sessionStatusLabel, statusBadgeClass } from '../status'

type SessionsCardsProps = {
  sessions: Session[]
  busyId?: string | null
  healthIds?: Set<string>
  onQrLogin: (session: Session) => void
  onHealth: (session: Session) => void
  onToggleEnabled: (session: Session) => void
  onDelete: (session: Session) => void
}

function formatTime(iso?: string) {
  if (!iso) return null
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return null
  return d.toLocaleString()
}

function isSessionAlive(s: Session) {
  return s.loggedIn && (s.status === 'ready' || s.status === 'busy')
}

export function SessionsCards({
  sessions,
  busyId,
  healthIds,
  onQrLogin,
  onHealth,
  onToggleEnabled,
  onDelete,
}: SessionsCardsProps) {
  if (sessions.length === 0) {
    return (
      <div className='rounded-lg border border-dashed px-6 py-16 text-center text-sm text-muted-foreground'>
        还没有会话。点「扫码添加」，用闲鱼 App 扫码即可。
      </div>
    )
  }

  return (
    <div className='grid gap-4 sm:grid-cols-2 xl:grid-cols-3'>
      {sessions.map((s) => {
        const busy = busyId === s.id
        const checking = healthIds?.has(s.id) ?? false
        const alive = isSessionAlive(s)
        const title = sessionDisplayName(s)
        const healthAt = formatTime(s.lastHealthAt)
        const showNick =
          s.nick && s.name && s.name !== '待登录' && s.name !== s.nick

        return (
          <article
            key={s.id}
            className='flex flex-col gap-4 rounded-lg border bg-card p-4 shadow-xs'
          >
            <div className='flex items-start justify-between gap-3'>
              <div className='min-w-0 space-y-1'>
                <h3 className='truncate text-base font-semibold'>{title}</h3>
                {showNick ? (
                  <p className='truncate text-xs text-muted-foreground'>
                    昵称 {s.nick}
                  </p>
                ) : null}
                <p className='truncate text-xs text-muted-foreground'>
                  {s.platformUserId
                    ? `ID ${s.platformUserId}`
                    : s.loggedIn
                      ? '已登录'
                      : '未登录'}
                </p>
              </div>
              <div className='flex shrink-0 items-center gap-1'>
                <Badge className={statusBadgeClass(s.status)}>
                  {sessionStatusLabel[s.status] ?? s.status}
                </Badge>
                <DropdownMenu>
                  <DropdownMenuTrigger asChild>
                    <Button
                      variant='ghost'
                      size='icon'
                      className='size-8'
                      disabled={busy}
                    >
                      <MoreHorizontal className='size-4' />
                      <span className='sr-only'>更多</span>
                    </Button>
                  </DropdownMenuTrigger>
                  <DropdownMenuContent align='end'>
                    {alive ? (
                      <DropdownMenuItem onClick={() => onQrLogin(s)}>
                        <QrCode />
                        重新扫码登录
                      </DropdownMenuItem>
                    ) : null}
                    <DropdownMenuItem onClick={() => onToggleEnabled(s)}>
                      <Power />
                      {s.enabled ? '停用' : '启用'}
                    </DropdownMenuItem>
                    <DropdownMenuSeparator />
                    <DropdownMenuItem
                      variant='destructive'
                      onClick={() => onDelete(s)}
                    >
                      <Trash2 />
                      删除
                    </DropdownMenuItem>
                  </DropdownMenuContent>
                </DropdownMenu>
              </div>
            </div>

            <div className='space-y-1 text-xs text-muted-foreground'>
              {!s.enabled ? <p>已停用，不会参与租借</p> : null}
              {healthAt ? <p>最近探活 {healthAt}</p> : <p>尚未探活</p>}
              {s.lastError ? (
                <p className='line-clamp-2 text-destructive'>{s.lastError}</p>
              ) : null}
            </div>

            <div className='mt-auto flex flex-wrap gap-2'>
              {alive ? (
                <Button
                  size='sm'
                  variant='outline'
                  disabled={checking}
                  onClick={() => onHealth(s)}
                >
                  <HeartPulse
                    className={checking ? 'animate-pulse' : undefined}
                  />
                  {checking ? '探活中…' : '探活'}
                </Button>
              ) : (
                <>
                  <Button
                    size='sm'
                    disabled={busy}
                    onClick={() => onQrLogin(s)}
                  >
                    <QrCode />
                    扫码登录
                  </Button>
                  <Button
                    size='sm'
                    variant='outline'
                    disabled={checking}
                    onClick={() => onHealth(s)}
                  >
                    <HeartPulse
                      className={checking ? 'animate-pulse' : undefined}
                    />
                    {checking ? '探活中…' : '探活'}
                  </Button>
                </>
              )}
            </div>
          </article>
        )
      })}
    </div>
  )
}

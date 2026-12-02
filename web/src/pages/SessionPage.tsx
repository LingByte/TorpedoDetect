import { useEffect, useRef, useState } from 'react'
import { api } from '@/lib/api'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'

type SessionInfo = {
  available?: boolean
  loggedIn?: boolean
  userId?: string
  nick?: string
  profileDir?: string
  inCooldown?: boolean
  loginPending?: boolean
  loginError?: string
  loginUrl?: string
  note?: string
}

export default function SessionPage() {
  const [info, setInfo] = useState<SessionInfo | null>(null)
  const [busy, setBusy] = useState(false)
  const [msg, setMsg] = useState('')
  const pollRef = useRef<number | null>(null)

  const stopPoll = () => {
    if (pollRef.current != null) {
      window.clearInterval(pollRef.current)
      pollRef.current = null
    }
  }

  const applySession = (st: SessionInfo) => {
    setInfo(st)
    if (st.loggedIn) {
      stopPoll()
      setBusy(false)
      const who = st.nick ? `${st.nick}（${st.userId}）` : st.userId || '未知账号'
      setMsg(`当前已登录：${who}`)
      return 'loggedIn' as const
    }
    if (st.loginPending) {
      setBusy(true)
      setMsg('桌面浏览器登录中，请在弹出窗口完成扫码…')
      return 'pending' as const
    }
    if (st.loginError) {
      stopPoll()
      setBusy(false)
      setMsg(st.loginError)
      return 'error' as const
    }
    setBusy(false)
    return 'idle' as const
  }

  const reload = async () => {
    const st = await api.session()
    return applySession(st)
  }

  const startPoll = () => {
    stopPoll()
    pollRef.current = window.setInterval(async () => {
      try {
        const state = await reload()
        if (state === 'loggedIn' || state === 'error') {
          stopPoll()
        }
      } catch (e) {
        setMsg((e as Error).message)
      }
    }, 2000)
  }

  useEffect(() => {
    let cancelled = false
    ;(async () => {
      try {
        const state = await reload()
        if (!cancelled && state === 'pending') {
          startPoll()
        }
      } catch (e) {
        if (!cancelled) setMsg((e as Error).message)
      }
    })()
    return () => {
      cancelled = true
      stopPoll()
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  const login = async () => {
    setBusy(true)
    setMsg('正在打开桌面浏览器访问 https://www.goofish.com/ …')
    stopPoll()
    try {
      const st = await api.loginSession()
      setMsg(st.hint || '浏览器已打开，请在弹出窗口扫码；正在等待登录…')
      startPoll()
    } catch (e) {
      setBusy(false)
      setMsg((e as Error).message)
    }
  }

  const clear = async () => {
    setBusy(true)
    stopPoll()
    try {
      await api.clearSession()
      setMsg('已清除浏览器 Profile，请重新扫码登录')
      await reload()
    } catch (e) {
      setMsg((e as Error).message)
    } finally {
      setBusy(false)
    }
  }

  const displayName = info?.nick || (info?.userId ? `用户 ${info.userId}` : null)

  return (
    <div className="space-y-6">
      <div>
        <h1 className="font-display text-3xl text-foam">会话</h1>
        <p className="mt-1 text-sm text-mist">
          打开官方桌面站 www.goofish.com 登录；只有出现账号 ID（unb）才算成功
        </p>
      </div>

      <Card className="glow-radar">
        <CardHeader>
          <CardDescription>Goofish Session</CardDescription>
          <CardTitle className="flex flex-wrap items-center gap-2">
            {info?.loggedIn ? '已登录' : info?.loginPending ? '等待扫码' : '未登录'}
            <Badge variant={info?.loggedIn ? 'default' : 'muted'}>
              {info?.loggedIn ? 'ready' : info?.loginPending ? 'pending' : 'need login'}
            </Badge>
          </CardTitle>
        </CardHeader>
        <CardContent className="space-y-4 text-sm text-mist">
          <div className="rounded-lg border border-line bg-ink/40 p-4">
            <div className="text-xs uppercase tracking-[0.18em] text-radar">当前账号</div>
            {info?.loggedIn && displayName ? (
              <div className="mt-2 space-y-1">
                <div className="font-display text-xl text-foam">{displayName}</div>
                <div className="font-mono text-xs text-mist">
                  User ID：{info.userId || '—'}
                  {info.nick ? ` · 昵称：${info.nick}` : ' · 昵称未读取到（仍以 User ID 为准）'}
                </div>
              </div>
            ) : (
              <div className="mt-2 text-foam">尚未登录。请点击下方按钮扫码。</div>
            )}
          </div>

          <p>Profile：{info?.profileDir || '—'}</p>
          {info?.inCooldown && <Badge variant="danger">风控冷却中</Badge>}
          <div className="flex flex-wrap gap-3">
            <Button disabled={busy} onClick={login}>
              {busy ? '等待扫码…' : info?.loggedIn ? '重新扫码 / 切换账号' : '打开扫码登录'}
            </Button>
            <Button
              variant="secondary"
              disabled={busy}
              onClick={() => reload().catch((e: Error) => setMsg(e.message))}
            >
              刷新状态
            </Button>
            <Button variant="danger" disabled={busy} onClick={clear}>
              清除会话
            </Button>
          </div>
          {msg && <p className="rounded-md border border-line bg-ink/40 px-3 py-2 text-foam">{msg}</p>}
          <ul className="list-disc space-y-1 pl-5 text-xs leading-relaxed">
            <li>进入本页会从后端重新读取登录态；切走再回来不会丢账号。</li>
            <li>若提示 chrome failed / profile lock：先「清除会话」，等 2 秒再登录，不要连点。</li>
            <li>商品库只展示真实扫描结果；请先创建关注并点「立即扫描」。</li>
          </ul>
        </CardContent>
      </Card>
    </div>
  )
}

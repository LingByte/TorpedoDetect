import { useEffect, useRef, useState } from 'react'
import { motion, AnimatePresence } from 'motion/react'
import { toast } from 'sonner'
import { api } from '@/lib/api'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Separator } from '@/components/ui/separator'
import { PageFade } from '@/components/motion/page'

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
  qrImage?: string
  note?: string
}

export default function SessionPage() {
  const [info, setInfo] = useState<SessionInfo | null>(null)
  const [busy, setBusy] = useState(false)
  const [msg, setMsg] = useState('')
  const [qrImage, setQrImage] = useState('')
  const pollRef = useRef<number | null>(null)

  const stopPoll = () => {
    if (pollRef.current != null) {
      window.clearInterval(pollRef.current)
      pollRef.current = null
    }
  }

  const applySession = (st: SessionInfo) => {
    setInfo(st)
    if (st.qrImage) {
      setQrImage(st.qrImage)
    }
    if (st.loggedIn) {
      stopPoll()
      setBusy(false)
      setQrImage('')
      const who = st.nick ? `${st.nick}（${st.userId}）` : st.userId || '未知账号'
      setMsg(`当前已登录：${who}`)
      return 'loggedIn' as const
    }
    if (st.loginPending) {
      setBusy(true)
      setMsg('请用闲鱼 App 扫描本页二维码（后台无头等待，不会弹出 Chrome）')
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
        if (state === 'loggedIn') {
          stopPoll()
          toast.success('扫码登录成功')
        } else if (state === 'error') {
          stopPoll()
          toast.error(msg || '登录失败')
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
    setQrImage('')
    setMsg('正在后台生成登录二维码…')
    stopPoll()
    try {
      const st = await api.loginSession()
      if (st.qrImage) {
        setQrImage(st.qrImage)
      }
      setMsg(st.hint || '请用闲鱼 App 扫描本页二维码')
      startPoll()
    } catch (e) {
      setBusy(false)
      setMsg((e as Error).message)
      toast.error((e as Error).message)
    }
  }

  const clear = async () => {
    setBusy(true)
    stopPoll()
    setQrImage('')
    try {
      await api.clearSession()
      setMsg('已清除浏览器 Profile，请重新获取二维码')
      toast.message('会话已清除')
      await reload()
    } catch (e) {
      setMsg((e as Error).message)
    } finally {
      setBusy(false)
    }
  }

  const displayName = info?.nick || (info?.userId ? `用户 ${info.userId}` : null)
  const showQR = Boolean(qrImage) && !info?.loggedIn

  return (
    <PageFade className="space-y-6">
      <div>
        <h1 className="font-display text-3xl text-foam">会话</h1>
        <p className="mt-1 text-sm text-mist">
          在本页扫码登录闲鱼（passport 出码，不弹 Chrome；确认后才写入采集会话）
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
              <div className="mt-2 text-foam">尚未登录。点击下方按钮获取二维码。</div>
            )}
          </div>

          <AnimatePresence>
            {showQR && (
              <motion.div
                initial={{ opacity: 0, scale: 0.96 }}
                animate={{ opacity: 1, scale: 1 }}
                exit={{ opacity: 0, scale: 0.96 }}
                transition={{ duration: 0.3 }}
                className="flex flex-col items-center gap-3 rounded-2xl border border-radar/30 bg-ink/50 p-5"
              >
                <div className="text-xs uppercase tracking-[0.2em] text-radar">闲鱼 App 扫码</div>
                <img
                  src={qrImage}
                  alt="闲鱼登录二维码"
                  className="h-56 w-56 rounded-xl border border-line bg-white object-contain p-2 shadow-[0_0_24px_rgba(45,212,191,0.15)]"
                />
                <p className="max-w-sm text-center text-xs leading-relaxed text-mist">
                  打开闲鱼 App → 左上角扫一扫。确认登录后本页会自动变成「已登录」。
                </p>
              </motion.div>
            )}
          </AnimatePresence>

          <Separator />
          <p>Profile：{info?.profileDir || '—'}</p>
          {info?.inCooldown && <Badge variant="danger">风控冷却中</Badge>}
          <div className="flex flex-wrap gap-3">
            <Button disabled={busy && !showQR} onClick={login}>
              {busy && !showQR
                ? '生成二维码…'
                : info?.loggedIn
                  ? '重新扫码 / 切换账号'
                  : showQR
                    ? '刷新二维码'
                    : '获取扫码登录'}
            </Button>
            <Button
              variant="secondary"
              disabled={busy && !showQR}
              onClick={() => reload().catch((e: Error) => setMsg(e.message))}
            >
              刷新状态
            </Button>
            <Button variant="danger" disabled={busy && !showQR} onClick={clear}>
              清除会话
            </Button>
          </div>
          {msg && <p className="rounded-md border border-line bg-ink/40 px-3 py-2 text-foam">{msg}</p>}
          <ul className="list-disc space-y-1 pl-5 text-xs leading-relaxed">
            <li>获取二维码走官方 passport 接口，通常 1 秒内返回，不弹窗。</li>
            <li>二维码约两分钟过期；过期点「刷新二维码」。</li>
            <li>扫码确认后才会把 Cookie 写入采集 Profile。</li>
          </ul>
        </CardContent>
      </Card>
    </PageFade>
  )
}

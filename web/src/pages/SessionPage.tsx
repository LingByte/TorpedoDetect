import { useEffect, useRef, useState } from 'react'
import { toast } from 'sonner'
import { api, type SessionSlot } from '@/lib/api'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { PageFade, Rise, Stagger } from '@/components/motion/page'

export default function SessionPage() {
  const [list, setList] = useState<SessionSlot[]>([])
  const [busy, setBusy] = useState<string | null>(null)
  const [msg, setMsg] = useState('')
  const [name, setName] = useState('')
  const [qrFor, setQrFor] = useState<string | null>(null)
  const [qrImage, setQrImage] = useState('')
  const pollRef = useRef<number | null>(null)

  const stopPoll = () => {
    if (pollRef.current != null) {
      window.clearInterval(pollRef.current)
      pollRef.current = null
    }
  }

  const reload = async () => {
    const page = await api.listSessions()
    setList(page.list || [])
    return page.list || []
  }

  useEffect(() => {
    reload().catch((e: Error) => setMsg(e.message))
    return () => stopPoll()
  }, [])

  const create = async () => {
    setBusy('create')
    try {
      await api.createSession(name || '新会话')
      setName('')
      await reload()
      toast.success('已添加会话，请扫码登录')
    } catch (e) {
      toast.error((e as Error).message)
    } finally {
      setBusy(null)
    }
  }

  const login = async (id: string) => {
    setBusy(`login-${id}`)
    setMsg('正在生成登录二维码…')
    try {
      const st = await api.loginSessionById(id)
      setQrFor(id)
      setQrImage(st.qrImage || '')
      setMsg('请用闲鱼 App 扫描二维码')
      stopPoll()
      pollRef.current = window.setInterval(async () => {
        const rows = await reload()
        const cur = rows.find((r) => r.id === id)
        if (cur?.loggedIn) {
          stopPoll()
          setQrFor(null)
          setQrImage('')
          setBusy(null)
          setMsg(`已登录：${cur.nick || cur.userId}`)
          toast.success('扫码登录成功')
        }
      }, 2500)
    } catch (e) {
      toast.error((e as Error).message)
      setBusy(null)
    }
  }

  const resume = async (id: string) => {
    setBusy(`resume-${id}`)
    try {
      await api.resumeSession(id)
      await reload()
      toast.success('已清除验证标记，可继续扫描')
    } catch (e) {
      toast.error((e as Error).message)
    } finally {
      setBusy(null)
    }
  }

  const toggle = async (s: SessionSlot) => {
    setBusy(`en-${s.id}`)
    try {
      await api.updateSession(s.id, { enabled: !s.enabled })
      await reload()
    } catch (e) {
      toast.error((e as Error).message)
    } finally {
      setBusy(null)
    }
  }

  const remove = async (id: string) => {
    setBusy(`del-${id}`)
    try {
      await api.deleteSession(id)
      await reload()
      toast.message('已删除会话')
    } catch (e) {
      toast.error((e as Error).message)
    } finally {
      setBusy(null)
    }
  }

  return (
    <PageFade className="space-y-6">
      <div>
        <h1 className="font-display text-3xl text-foam">会话池</h1>
        <p className="mt-1 text-sm text-mist">多个闲鱼 Profile 轮转扫描；风控后可在此完成验证并恢复</p>
      </div>

      <Card>
        <CardHeader>
          <CardTitle>添加会话</CardTitle>
          <CardDescription>每个会话独立 Chrome 用户目录，需各自扫码登录</CardDescription>
        </CardHeader>
        <CardContent className="flex flex-wrap gap-3">
          <Input
            className="max-w-xs"
            value={name}
            onChange={(e) => setName(e.target.value)}
            placeholder="名称（可选）"
          />
          <Button disabled={busy === 'create'} onClick={create}>
            {busy === 'create' ? '创建中…' : '新建会话'}
          </Button>
        </CardContent>
      </Card>

      {msg && <div className="rounded-lg border border-line bg-panel-2 px-4 py-3 text-sm text-foam">{msg}</div>}

      {qrImage && (
        <Card>
          <CardHeader>
            <CardTitle>扫码登录</CardTitle>
            <CardDescription>会话 {qrFor}</CardDescription>
          </CardHeader>
          <CardContent>
            <img src={qrImage} alt="登录二维码" className="mx-auto max-w-[240px] rounded-lg border border-line" />
          </CardContent>
        </Card>
      )}

      <Stagger className="grid gap-4">
        {list.map((s) => (
          <Rise key={s.id}>
            <Card>
              <CardContent className="flex flex-col gap-4 p-5 md:flex-row md:items-center md:justify-between">
                <div>
                  <div className="flex flex-wrap items-center gap-2">
                    <h3 className="font-display text-lg text-foam">{s.name || '会话'}</h3>
                    <Badge variant={s.loggedIn ? 'default' : 'muted'}>{s.loggedIn ? '已登录' : '未登录'}</Badge>
                    <Badge variant={s.enabled ? 'default' : 'muted'}>{s.enabled ? '启用' : '停用'}</Badge>
                    {s.needVerify && <Badge variant="danger">需验证</Badge>}
                    {s.inCooldown && <Badge variant="amber">冷却中</Badge>}
                  </div>
                  <p className="mt-1 text-sm text-mist">
                    {s.loggedIn ? `${s.nick || ''} ${s.userId || ''}`.trim() || '已登录' : '点击登录获取二维码'}
                  </p>
                  <p className="mt-1 font-mono text-xs text-mist/80">{s.profileDir}</p>
                  {s.needVerify && s.verifyUrl && (
                    <p className="mt-2 text-sm text-amber-200/90">
                      请在浏览器打开验证页完成滑块后点「已完成验证」：
                      <a className="ml-1 underline" href={s.verifyUrl} target="_blank" rel="noreferrer">
                        打开验证链接
                      </a>
                    </p>
                  )}
                </div>
                <div className="flex flex-wrap gap-2">
                  <Button size="sm" disabled={!!busy} onClick={() => login(s.id)}>
                    登录
                  </Button>
                  {s.needVerify && (
                    <Button size="sm" variant="secondary" disabled={!!busy} onClick={() => resume(s.id)}>
                      已完成验证
                    </Button>
                  )}
                  <Button size="sm" variant="secondary" disabled={!!busy} onClick={() => toggle(s)}>
                    {s.enabled ? '停用' : '启用'}
                  </Button>
                  <Button size="sm" variant="danger" disabled={!!busy} onClick={() => remove(s.id)}>
                    删除
                  </Button>
                </div>
              </CardContent>
            </Card>
          </Rise>
        ))}
        {list.length === 0 && <div className="py-12 text-center text-mist">还没有会话，先新建一个</div>}
      </Stagger>
    </PageFade>
  )
}

import { useEffect, useRef, useState } from 'react'
import { toast } from 'sonner'
import { api, type SessionSlot } from '@/lib/api'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { SectionPageLayout } from '@/components/layout/section-page-layout'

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
    <SectionPageLayout>
      <SectionPageLayout.Title>会话池</SectionPageLayout.Title>
      <SectionPageLayout.Description>
        多个闲鱼 Profile 轮转扫描；触发验证后在此恢复。
      </SectionPageLayout.Description>
      <SectionPageLayout.Actions>
        <Input
          className="w-40 sm:w-52"
          value={name}
          onChange={(e) => setName(e.target.value)}
          placeholder="名称（可选）"
        />
        <Button size="sm" disabled={busy === 'create'} onClick={create}>
          {busy === 'create' ? '创建中…' : '新建会话'}
        </Button>
      </SectionPageLayout.Actions>
      <SectionPageLayout.Content>
        <div className="space-y-4">
          {msg && (
            <div className="rounded-lg border border-border bg-muted/40 px-3 py-2 text-sm">{msg}</div>
          )}

          {qrImage && (
            <Card>
              <CardHeader>
                <CardTitle>扫码登录</CardTitle>
                <CardDescription>会话 {qrFor}</CardDescription>
              </CardHeader>
              <CardContent>
                <img
                  src={qrImage}
                  alt="登录二维码"
                  className="mx-auto max-w-[220px] rounded-lg border border-border"
                />
              </CardContent>
            </Card>
          )}

          <Card>
            <CardContent className="p-0">
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>名称</TableHead>
                    <TableHead>状态</TableHead>
                    <TableHead>账号</TableHead>
                    <TableHead>目录</TableHead>
                    <TableHead className="text-right">操作</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {list.map((s) => (
                    <TableRow key={s.id}>
                      <TableCell className="font-medium">{s.name || '会话'}</TableCell>
                      <TableCell>
                        <div className="flex flex-wrap gap-1">
                          <Badge variant={s.loggedIn ? 'success' : 'muted'}>
                            {s.loggedIn ? '已登录' : '未登录'}
                          </Badge>
                          <Badge variant={s.enabled ? 'default' : 'muted'}>
                            {s.enabled ? '启用' : '停用'}
                          </Badge>
                          {s.needVerify && <Badge variant="danger">需验证</Badge>}
                          {s.inCooldown && <Badge variant="amber">冷却</Badge>}
                        </div>
                      </TableCell>
                      <TableCell className="text-muted-foreground">
                        {s.loggedIn
                          ? `${s.nick || ''} ${s.userId || ''}`.trim() || '已登录'
                          : '—'}
                        {s.needVerify && s.verifyUrl && (
                          <div className="mt-1">
                            <a
                              className="text-xs text-primary underline"
                              href={s.verifyUrl}
                              target="_blank"
                              rel="noreferrer"
                            >
                              打开验证链接
                            </a>
                          </div>
                        )}
                      </TableCell>
                      <TableCell className="max-w-[180px] truncate font-mono text-xs text-muted-foreground">
                        {s.profileDir}
                      </TableCell>
                      <TableCell className="text-right">
                        <div className="inline-flex flex-wrap justify-end gap-1.5">
                          <Button size="sm" disabled={!!busy} onClick={() => login(s.id)}>
                            登录
                          </Button>
                          {s.needVerify && (
                            <Button
                              size="sm"
                              variant="secondary"
                              disabled={!!busy}
                              onClick={() => resume(s.id)}
                            >
                              已验证
                            </Button>
                          )}
                          <Button
                            size="sm"
                            variant="outline"
                            disabled={!!busy}
                            onClick={() => toggle(s)}
                          >
                            {s.enabled ? '停用' : '启用'}
                          </Button>
                          <Button
                            size="sm"
                            variant="danger"
                            disabled={!!busy}
                            onClick={() => remove(s.id)}
                          >
                            删除
                          </Button>
                        </div>
                      </TableCell>
                    </TableRow>
                  ))}
                  {list.length === 0 && (
                    <TableRow>
                      <TableCell colSpan={5} className="py-10 text-center text-muted-foreground">
                        还没有会话，点右上角新建
                      </TableCell>
                    </TableRow>
                  )}
                </TableBody>
              </Table>
            </CardContent>
          </Card>
        </div>
      </SectionPageLayout.Content>
    </SectionPageLayout>
  )
}

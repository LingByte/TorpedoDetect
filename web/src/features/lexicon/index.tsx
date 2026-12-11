import { useCallback, useEffect, useMemo, useState } from 'react'
import { getRouteApi } from '@tanstack/react-router'
import { Plus, RefreshCw, Trash2 } from 'lucide-react'
import { toast } from 'sonner'
import { ConfigDrawer } from '@/components/config-drawer'
import { DataTablePagination } from '@/components/data-table'
import { Header } from '@/components/layout/header'
import { Main } from '@/components/layout/main'
import { ProfileDropdown } from '@/components/profile-dropdown'
import { ThemeSwitch } from '@/components/theme-switch'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Input } from '@/components/ui/input'
import { useServerPagination } from '@/hooks/use-server-pagination'
import { ApiError } from '@/lib/api'
import {
  batchDeleteLexiconTerms,
  createLexiconTerm,
  deleteLexiconTerm,
  listLexicon,
  updateLexiconTerm,
  type LexiconTerm,
} from './api'

const routeApi = getRouteApi('/_authenticated/lexicon/')

export function LexiconPage() {
  const search = routeApi.useSearch()
  const navigate = routeApi.useNavigate()
  const [rows, setRows] = useState<LexiconTerm[]>([])
  const [total, setTotal] = useState(0)
  const [term, setTerm] = useState('')
  const [loading, setLoading] = useState(true)
  const [selected, setSelected] = useState<Set<string>>(() => new Set())
  const [busy, setBusy] = useState(false)

  const { table, page, pageSize, q, setQ } = useServerPagination({
    search,
    navigate,
    total,
    enableGlobalFilter: true,
  })

  const refresh = useCallback(async () => {
    setLoading(true)
    try {
      const data = await listLexicon({
        q: q.trim() || undefined,
        page,
        size: pageSize,
      })
      setRows(data?.list ?? [])
      setTotal(data?.total ?? 0)
      setSelected(new Set())
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : '加载失败')
    } finally {
      setLoading(false)
    }
  }, [q, page, pageSize])

  useEffect(() => {
    void refresh()
  }, [refresh])

  const allSelected = rows.length > 0 && selected.size === rows.length
  const selectedIds = useMemo(() => [...selected], [selected])

  const onBatchDelete = async () => {
    if (selectedIds.length === 0) return
    if (!confirm(`确认删除选中的 ${selectedIds.length} 条词条？`)) return
    setBusy(true)
    try {
      const res = await batchDeleteLexiconTerms(selectedIds)
      toast.success(`已删除 ${res.deleted} 条`)
      await refresh()
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : '批量删除失败')
    } finally {
      setBusy(false)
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
      <Main className='flex flex-1 flex-col gap-4'>
        <div className='flex flex-wrap items-end justify-between gap-2'>
          <div>
            <h2 className='text-2xl font-bold tracking-tight'>词网</h2>
            <p className='text-muted-foreground'>LexiconTerm 观察词条（共 {total}）</p>
          </div>
          <div className='flex gap-2'>
            <Input
              className='w-40'
              placeholder='搜索'
              value={q}
              onChange={(e) => setQ(e.target.value)}
            />
            <Button variant='outline' onClick={() => void refresh()} disabled={loading}>
              <RefreshCw className='size-4' />
              刷新
            </Button>
            <Button
              variant='destructive'
              disabled={busy || selectedIds.length === 0}
              onClick={() => void onBatchDelete()}
            >
              <Trash2 className='size-4' />
              批量删除{selectedIds.length > 0 ? ` (${selectedIds.length})` : ''}
            </Button>
          </div>
        </div>
        <div className='flex flex-wrap gap-2'>
          <Input className='w-48' placeholder='新词条' value={term} onChange={(e) => setTerm(e.target.value)} />
          <Button
            onClick={async () => {
              if (!term.trim()) return toast.error('输入词条')
              try {
                await createLexiconTerm({ term: term.trim() })
                toast.success('已写入')
                setTerm('')
                await refresh()
              } catch (err) {
                toast.error(err instanceof ApiError ? err.message : '创建失败')
              }
            }}
          >
            <Plus className='size-4' />
            新增
          </Button>
        </div>
        <div className='flex items-center gap-2 text-sm'>
          <Checkbox
            checked={allSelected}
            onCheckedChange={(v) => {
              if (v === true) setSelected(new Set(rows.map((r) => r.id)))
              else setSelected(new Set())
            }}
            aria-label='全选'
          />
          <span className='text-muted-foreground'>全选当前页</span>
        </div>
        <ul className='divide-border rounded-md border'>
          {rows.length === 0 && (
            <li className='text-muted-foreground p-4 text-sm'>暂无词条</li>
          )}
          {rows.map((r) => (
            <li key={r.id} className='flex items-center justify-between gap-2 border-b p-3 text-sm last:border-0'>
              <div className='flex min-w-0 flex-1 items-center gap-3'>
                <Checkbox
                  checked={selected.has(r.id)}
                  onCheckedChange={(v) => {
                    setSelected((prev) => {
                      const next = new Set(prev)
                      if (v === true) next.add(r.id)
                      else next.delete(r.id)
                      return next
                    })
                  }}
                  aria-label={`选择 ${r.term}`}
                />
                <div>
                  <span className='font-medium'>{r.term}</span>
                  <span className='text-muted-foreground'>
                    {' '}
                    · 计数 {r.count} · {r.source || '—'}
                    {!r.probeOk ? ' · 探针关闭' : ''}
                  </span>
                </div>
              </div>
              <div className='flex gap-1'>
                <Button
                  size='sm'
                  variant='outline'
                  onClick={async () => {
                    await updateLexiconTerm(r.id, { probeOk: !r.probeOk })
                    await refresh()
                  }}
                >
                  {r.probeOk ? '关探针' : '开探针'}
                </Button>
                <Button
                  size='sm'
                  variant='ghost'
                  onClick={async () => {
                    await deleteLexiconTerm(r.id)
                    await refresh()
                  }}
                >
                  <Trash2 className='size-4' />
                </Button>
              </div>
            </li>
          ))}
        </ul>
        <DataTablePagination table={table} className='mt-2' />
      </Main>
    </>
  )
}

import type { LucideIcon } from 'lucide-react'
import { Activity, Crosshair, LayoutDashboard, Package, Settings2, Store } from 'lucide-react'

export type NavItem = {
  to: string
  label: string
  icon: LucideIcon
  end?: boolean
}

export type NavGroup = {
  id: string
  title: string
  items: NavItem[]
}

export const navGroups: NavGroup[] = [
  {
    id: 'work',
    title: '工作台',
    items: [
      { to: '/', label: '总览', icon: LayoutDashboard, end: true },
      { to: '/watches', label: '关注', icon: Crosshair },
      { to: '/listings', label: '商品', icon: Package },
      { to: '/merchants', label: '商家', icon: Store },
      { to: '/report', label: '行情', icon: Activity },
    ],
  },
  {
    id: 'system',
    title: '系统',
    items: [{ to: '/session', label: '会话池', icon: Settings2 }],
  },
]

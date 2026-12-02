import type { LucideIcon } from 'lucide-react'
import { Activity, Crosshair, Fish, Radar, Settings2 } from 'lucide-react'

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
    id: 'radar',
    title: '雷达',
    items: [
      { to: '/', label: '总览', icon: Radar, end: true },
      { to: '/watches', label: '关注', icon: Crosshair },
      { to: '/listings', label: '商品库', icon: Fish },
      { to: '/report', label: '高热与商机', icon: Activity },
    ],
  },
  {
    id: 'system',
    title: '系统',
    items: [{ to: '/session', label: '会话', icon: Settings2 }],
  },
]

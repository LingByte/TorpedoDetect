import {
  LayoutDashboard,
  Monitor,
  Package,
  Command,
  KeyRound,
  Layers,
  Radar,
  Store,
  BookOpenText,
} from 'lucide-react'
import { type SidebarData } from '../types'

export const sidebarData: SidebarData = {
  user: {
    name: 'TorpedoDetect',
    email: '本机雷达控制台',
    avatar: '/avatars/shadcn.jpg',
  },
  teams: [
    {
      name: 'TorpedoDetect',
      logo: Command,
      plan: '本机工作台',
    },
  ],
  navGroups: [
    {
      title: '工作台',
      items: [
        {
          title: '总览',
          url: '/',
          icon: LayoutDashboard,
        },
        {
          title: '会话池',
          url: '/sessions',
          icon: KeyRound,
        },
        {
          title: '任务池',
          url: '/jobs',
          icon: Layers,
        },
        {
          title: '赛道 / 商机',
          url: '/market',
          icon: Radar,
        },
      ],
    },
    {
      title: '数据',
      items: [
        {
          title: '商品',
          url: '/listings',
          icon: Package,
        },
        {
          title: '商家',
          url: '/merchants',
          icon: Store,
        },
        {
          title: '盯盘',
          url: '/watches',
          icon: Monitor,
        },
        {
          title: '词网',
          url: '/lexicon',
          icon: BookOpenText,
        },
      ],
    },
  ],
}

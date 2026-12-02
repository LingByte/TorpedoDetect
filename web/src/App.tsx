import { NavLink, Route, Routes } from 'react-router-dom'
import { Activity, Crosshair, Fish, Radar, Settings2 } from 'lucide-react'
import { cn } from '@/lib/utils'
import OverviewPage from '@/pages/OverviewPage'
import WatchesPage from '@/pages/WatchesPage'
import ListingsPage from '@/pages/ListingsPage'
import ReportPage from '@/pages/ReportPage'
import SessionPage from '@/pages/SessionPage'

const nav = [
  { to: '/', label: '总览', icon: Radar },
  { to: '/watches', label: '关注', icon: Crosshair },
  { to: '/listings', label: '商品库', icon: Fish },
  { to: '/report', label: '行情', icon: Activity },
  { to: '/session', label: '会话', icon: Settings2 },
]

export default function App() {
  return (
    <div className="min-h-screen radar-grid">
      <div className="mx-auto flex min-h-screen max-w-7xl gap-6 px-4 py-6 md:px-8">
        <aside className="sticky top-6 hidden h-[calc(100vh-3rem)] w-56 shrink-0 flex-col rounded-2xl border border-line/80 bg-panel/70 p-4 backdrop-blur md:flex">
          <div className="mb-8 px-2">
            <div className="font-display text-2xl tracking-tight text-foam">Torpedo</div>
            <div className="mt-1 text-xs uppercase tracking-[0.22em] text-radar">Detect Radar</div>
            <p className="mt-3 text-xs leading-relaxed text-mist">闲鱼公开行情探测 · 热度与机会分</p>
          </div>
          <nav className="flex flex-1 flex-col gap-1">
            {nav.map((item) => (
              <NavLink
                key={item.to}
                to={item.to}
                end={item.to === '/'}
                className={({ isActive }) =>
                  cn(
                    'flex items-center gap-2 rounded-lg px-3 py-2.5 text-sm transition',
                    isActive ? 'bg-radar/15 text-radar glow-radar' : 'text-mist hover:bg-panel-2 hover:text-foam',
                  )
                }
              >
                <item.icon className="h-4 w-4" />
                {item.label}
              </NavLink>
            ))}
          </nav>
          <div className="mt-auto rounded-lg border border-line/70 bg-ink/30 p-3 text-[11px] leading-relaxed text-mist">
            采集仅读取公开在售字段，请本人扫码登录、控制频率。
          </div>
        </aside>

        <main className="min-w-0 flex-1 pb-10">
          <header className="mb-6 flex items-end justify-between gap-4 md:hidden">
            <div>
              <div className="font-display text-xl text-foam">Torpedo Detect</div>
              <div className="text-xs text-radar">Radar Console</div>
            </div>
          </header>
          <div className="mb-4 flex gap-2 overflow-x-auto md:hidden">
            {nav.map((item) => (
              <NavLink
                key={item.to}
                to={item.to}
                end={item.to === '/'}
                className={({ isActive }) =>
                  cn(
                    'whitespace-nowrap rounded-full border px-3 py-1.5 text-xs',
                    isActive ? 'border-radar/40 bg-radar/15 text-radar' : 'border-line text-mist',
                  )
                }
              >
                {item.label}
              </NavLink>
            ))}
          </div>
          <Routes>
            <Route path="/" element={<OverviewPage />} />
            <Route path="/watches" element={<WatchesPage />} />
            <Route path="/listings" element={<ListingsPage />} />
            <Route path="/report" element={<ReportPage />} />
            <Route path="/session" element={<SessionPage />} />
          </Routes>
        </main>
      </div>
    </div>
  )
}

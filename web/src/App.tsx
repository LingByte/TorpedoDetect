import { useEffect, useState } from 'react'
import { Route, Routes, useLocation } from 'react-router-dom'
import { Toaster } from 'sonner'
import { AppSidebar, MobileSidebarTrigger } from '@/components/layout/app-sidebar'
import OverviewPage from '@/pages/OverviewPage'
import WatchesPage from '@/pages/WatchesPage'
import ListingsPage from '@/pages/ListingsPage'
import ReportPage from '@/pages/ReportPage'
import SessionPage from '@/pages/SessionPage'
import MerchantsPage from '@/pages/MerchantsPage'

const COLLAPSE_KEY = 'torpedo.sidebar.collapsed'

export default function App() {
  const location = useLocation()
  const [collapsed, setCollapsed] = useState(() => {
    try {
      return localStorage.getItem(COLLAPSE_KEY) === '1'
    } catch {
      return false
    }
  })
  const [mobileOpen, setMobileOpen] = useState(false)

  useEffect(() => {
    try {
      localStorage.setItem(COLLAPSE_KEY, collapsed ? '1' : '0')
    } catch {
      /* ignore */
    }
  }, [collapsed])

  useEffect(() => {
    setMobileOpen(false)
  }, [location.pathname])

  return (
    <div className="flex h-svh overflow-hidden bg-background text-foreground">
      <Toaster
        theme="dark"
        position="top-center"
        toastOptions={{
          classNames: {
            toast: 'border border-border bg-card text-card-foreground shadow-lg',
            description: 'text-muted-foreground',
          },
        }}
      />

      <AppSidebar
        collapsed={collapsed}
        onCollapsedChange={setCollapsed}
        mobileOpen={mobileOpen}
        onMobileOpenChange={setMobileOpen}
      />

      <div className="flex min-h-0 min-w-0 flex-1 flex-col overflow-hidden">
        <header className="flex h-[var(--app-header-height)] shrink-0 items-center justify-between gap-3 border-b border-border px-4 md:hidden">
          <div>
            <div className="text-sm font-bold">TorpedoDetect</div>
            <div className="text-[11px] text-muted-foreground">闲鱼雷达</div>
          </div>
          <MobileSidebarTrigger onClick={() => setMobileOpen(true)} />
        </header>

        <div className="flex min-h-0 flex-1 flex-col overflow-hidden">
          <Routes>
            <Route path="/" element={<OverviewPage />} />
            <Route path="/watches" element={<WatchesPage />} />
            <Route path="/listings" element={<ListingsPage />} />
            <Route path="/report" element={<ReportPage />} />
            <Route path="/merchants" element={<MerchantsPage />} />
            <Route path="/session" element={<SessionPage />} />
          </Routes>
        </div>
      </div>
    </div>
  )
}

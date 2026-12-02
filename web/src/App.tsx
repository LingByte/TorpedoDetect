import { useEffect, useState } from 'react'
import { Route, Routes, useLocation } from 'react-router-dom'
import { AnimatePresence } from 'motion/react'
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

  return (
    <div className="min-h-screen radar-grid md:flex">
      <Toaster
        theme="dark"
        position="top-center"
        toastOptions={{
          classNames: {
            toast: 'border border-line bg-panel text-foam shadow-lg',
            description: 'text-mist',
          },
        }}
      />

      <AppSidebar
        collapsed={collapsed}
        onCollapsedChange={setCollapsed}
        mobileOpen={mobileOpen}
        onMobileOpenChange={setMobileOpen}
      />

      <main className="min-w-0 flex-1 px-4 py-6 md:px-8">
        <header className="mb-6 flex items-center justify-between gap-3 md:hidden">
          <div>
            <div className="font-display text-xl text-foam">Torpedo Detect</div>
            <div className="text-xs text-radar">Radar Console</div>
          </div>
          <MobileSidebarTrigger onClick={() => setMobileOpen(true)} />
        </header>

        <div className="mx-auto max-w-6xl pb-10">
          <AnimatePresence mode="wait">
            <Routes location={location} key={location.pathname}>
              <Route path="/" element={<OverviewPage />} />
              <Route path="/watches" element={<WatchesPage />} />
              <Route path="/listings" element={<ListingsPage />} />
              <Route path="/report" element={<ReportPage />} />
              <Route path="/merchants" element={<MerchantsPage />} />
              <Route path="/session" element={<SessionPage />} />
            </Routes>
          </AnimatePresence>
        </div>
      </main>
    </div>
  )
}

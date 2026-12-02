import { NavLink } from 'react-router-dom'
import { motion } from 'motion/react'
import { PanelLeftClose, PanelLeft } from 'lucide-react'
import { cn } from '@/lib/utils'
import { Button } from '@/components/ui/button'
import { Separator } from '@/components/ui/separator'
import { navGroups } from './nav-config'

type AppSidebarProps = {
  collapsed: boolean
  onCollapsedChange: (next: boolean) => void
  mobileOpen?: boolean
  onMobileOpenChange?: (open: boolean) => void
}

export function AppSidebar({
  collapsed,
  onCollapsedChange,
  mobileOpen = false,
  onMobileOpenChange,
}: AppSidebarProps) {
  return (
    <>
      {/* Mobile overlay */}
      <div
        className={cn(
          'fixed inset-0 z-40 bg-ink/60 backdrop-blur-sm transition md:hidden',
          mobileOpen ? 'opacity-100' : 'pointer-events-none opacity-0',
        )}
        onClick={() => onMobileOpenChange?.(false)}
      />

      <motion.aside
        initial={false}
        animate={{ width: collapsed ? 72 : 224 }}
        transition={{ duration: 0.28, ease: [0.22, 1, 0.36, 1] }}
        className={cn(
          'fixed inset-y-0 left-0 z-50 flex h-full flex-col border-r border-line/80 bg-panel/90 backdrop-blur-md md:sticky md:top-0 md:z-0 md:h-screen',
          mobileOpen ? 'translate-x-0' : '-translate-x-full md:translate-x-0',
          'transition-transform duration-300 md:transition-none',
        )}
      >
        <div
          className={cn(
            'flex h-14 shrink-0 items-center border-b border-line/80 px-3',
            collapsed ? 'justify-center gap-0' : 'justify-between gap-2',
          )}
        >
          {!collapsed && (
            <div className="min-w-0 px-1">
              <div className="font-display text-lg leading-none tracking-tight text-foam">Torpedo</div>
              <div className="mt-1 text-[10px] uppercase tracking-[0.22em] text-radar">Detect</div>
            </div>
          )}
          <Button
            type="button"
            variant="ghost"
            size="sm"
            className="hidden size-8 shrink-0 p-0 md:inline-flex"
            onClick={() => onCollapsedChange(!collapsed)}
            aria-label={collapsed ? '展开侧栏' : '收起侧栏'}
          >
            {collapsed ? <PanelLeft className="h-4 w-4" /> : <PanelLeftClose className="h-4 w-4" />}
          </Button>
        </div>

        <nav className="flex-1 space-y-4 overflow-y-auto px-2 py-3 [scrollbar-width:thin]">
          {navGroups.map((group) => (
            <div key={group.id} className="space-y-1">
              {!collapsed && (
                <div className="px-2.5 pb-1 text-[10px] font-medium uppercase tracking-[0.16em] text-mist/80">
                  {group.title}
                </div>
              )}
              {collapsed && <Separator className="mx-auto my-1 w-6 opacity-50" />}
              {group.items.map((item) => (
                <NavLink
                  key={item.to}
                  to={item.to}
                  end={item.end}
                  onClick={() => onMobileOpenChange?.(false)}
                  title={collapsed ? item.label : undefined}
                  className={({ isActive }) =>
                    cn(
                      'flex items-center gap-2.5 rounded-lg px-2.5 py-2 text-sm transition',
                      collapsed && 'justify-center px-0',
                      isActive
                        ? 'bg-radar/15 text-radar glow-radar'
                        : 'text-mist hover:bg-panel-2 hover:text-foam',
                    )
                  }
                >
                  <item.icon className="h-4 w-4 shrink-0" />
                  {!collapsed && <span className="truncate">{item.label}</span>}
                </NavLink>
              ))}
            </div>
          ))}
        </nav>

      </motion.aside>
    </>
  )
}

export function MobileSidebarTrigger({ onClick }: { onClick: () => void }) {
  return (
    <Button type="button" variant="secondary" size="sm" className="md:hidden" onClick={onClick}>
      <PanelLeft className="h-4 w-4" />
      菜单
    </Button>
  )
}

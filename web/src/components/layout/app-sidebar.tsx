import { NavLink } from 'react-router-dom'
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
      <div
        className={cn(
          'fixed inset-0 z-40 bg-foreground/20 backdrop-blur-[2px] transition md:hidden',
          mobileOpen ? 'opacity-100' : 'pointer-events-none opacity-0',
        )}
        onClick={() => onMobileOpenChange?.(false)}
      />

      <aside
        className={cn(
          'fixed inset-y-0 left-0 z-50 flex h-full flex-col border-r border-sidebar-border bg-sidebar text-sidebar-foreground md:sticky md:top-0 md:z-0 md:h-svh',
          collapsed ? 'w-[4.25rem]' : 'w-56',
          mobileOpen ? 'translate-x-0' : '-translate-x-full md:translate-x-0',
          'transition-[width,transform] duration-200',
        )}
      >
        <div
          className={cn(
            'flex h-[var(--app-header-height)] shrink-0 items-center border-b border-sidebar-border px-2',
            collapsed ? 'justify-center' : 'justify-between gap-1',
          )}
        >
          {!collapsed && (
            <div className="min-w-0 px-2">
              <div className="truncate text-sm font-bold tracking-tight">TorpedoDetect</div>
              <div className="truncate text-[11px] text-muted-foreground">闲鱼雷达控制台</div>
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

        <nav className="flex-1 space-y-3 overflow-y-auto px-2 py-3 [scrollbar-width:thin]">
          {navGroups.map((group) => (
            <div key={group.id} className="space-y-0.5">
              {!collapsed && (
                <div className="px-2.5 pb-1 text-[11px] font-medium text-muted-foreground">
                  {group.title}
                </div>
              )}
              {collapsed && <Separator className="mx-auto my-1 w-6" />}
              {group.items.map((item) => (
                <NavLink
                  key={item.to}
                  to={item.to}
                  end={item.end}
                  onClick={() => onMobileOpenChange?.(false)}
                  title={collapsed ? item.label : undefined}
                  className={({ isActive }) =>
                    cn(
                      'flex items-center gap-2.5 rounded-lg px-2.5 py-2 text-sm transition-colors',
                      collapsed && 'justify-center px-0',
                      isActive
                        ? 'bg-sidebar-accent text-sidebar-accent-foreground font-medium'
                        : 'text-muted-foreground hover:bg-accent hover:text-foreground',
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
      </aside>
    </>
  )
}

export function MobileSidebarTrigger({ onClick }: { onClick: () => void }) {
  return (
    <Button type="button" variant="outline" size="sm" className="md:hidden" onClick={onClick}>
      <PanelLeft className="h-4 w-4" />
      菜单
    </Button>
  )
}

import {
  Children,
  isValidElement,
  type ReactElement,
  type ReactNode,
} from 'react'
import { cn } from '@/lib/utils'

type SlotProps = { children?: ReactNode }

function Title(_props: SlotProps) {
  return null
}
Title.displayName = 'SectionPageLayout.Title'

function Description(_props: SlotProps) {
  return null
}
Description.displayName = 'SectionPageLayout.Description'

function Actions(_props: SlotProps) {
  return null
}
Actions.displayName = 'SectionPageLayout.Actions'

function Content(_props: SlotProps) {
  return null
}
Content.displayName = 'SectionPageLayout.Content'

export type SectionPageLayoutProps = {
  children: ReactNode
  className?: string
}

/** lingpan-style page chrome: title row + scrollable body. */
export function SectionPageLayout({ children, className }: SectionPageLayoutProps) {
  let title: ReactNode = null
  let description: ReactNode = null
  let actions: ReactNode = null
  let content: ReactNode = null

  Children.forEach(children, (node) => {
    if (!isValidElement(node)) return
    const child = node as ReactElement<SlotProps>
    if (child.type === Title) title = child.props.children
    else if (child.type === Description) description = child.props.children
    else if (child.type === Actions) actions = child.props.children
    else if (child.type === Content) content = child.props.children
  })

  return (
    <div className={cn('flex min-h-0 flex-1 flex-col', className)}>
      <div className="shrink-0 px-4 pt-5 pb-3 sm:px-6">
        <div className="flex flex-wrap items-start justify-between gap-3">
          <div className="min-w-0 flex-1">
            <h1 className="text-lg font-bold tracking-tight sm:text-xl">{title}</h1>
            {description != null && (
              <p className="mt-1 text-sm text-muted-foreground">{description}</p>
            )}
          </div>
          {actions != null && (
            <div className="flex shrink-0 flex-wrap items-center justify-end gap-2">{actions}</div>
          )}
        </div>
      </div>
      <div className="min-h-0 flex-1 overflow-auto px-4 pb-6 sm:px-6">{content}</div>
    </div>
  )
}

SectionPageLayout.Title = Title
SectionPageLayout.Description = Description
SectionPageLayout.Actions = Actions
SectionPageLayout.Content = Content

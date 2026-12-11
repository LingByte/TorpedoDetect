import { createFileRoute } from '@tanstack/react-router'
import { WatchesPage } from '@/features/watches'
import { validateListSearch } from '@/lib/list-search'

export const Route = createFileRoute('/_authenticated/watches/')({
  validateSearch: validateListSearch,
  component: WatchesPage,
})

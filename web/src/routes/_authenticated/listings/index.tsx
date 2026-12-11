import { createFileRoute } from '@tanstack/react-router'
import { ListingsPage } from '@/features/listings'
import { validateListSearch } from '@/lib/list-search'

export const Route = createFileRoute('/_authenticated/listings/')({
  validateSearch: validateListSearch,
  component: ListingsPage,
})

import { createFileRoute } from '@tanstack/react-router'
import { MerchantsPage } from '@/features/merchants'
import { validateDualListSearch } from '@/lib/list-search'

export const Route = createFileRoute('/_authenticated/merchants/')({
  validateSearch: validateDualListSearch,
  component: MerchantsPage,
})

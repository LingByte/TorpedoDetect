import { createFileRoute } from '@tanstack/react-router'
import { Sessions } from '@/features/sessions'
import { validateListSearch } from '@/lib/list-search'

export const Route = createFileRoute('/_authenticated/sessions/')({
  validateSearch: validateListSearch,
  component: Sessions,
})

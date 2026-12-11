import { createFileRoute } from '@tanstack/react-router'
import { LexiconPage } from '@/features/lexicon'
import { validateListSearch } from '@/lib/list-search'

export const Route = createFileRoute('/_authenticated/lexicon/')({
  validateSearch: validateListSearch,
  component: LexiconPage,
})

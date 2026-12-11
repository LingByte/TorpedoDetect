import { createFileRoute } from '@tanstack/react-router'
import { Jobs } from '@/features/jobs'
import { validateJobsSearch } from '@/lib/list-search'

export const Route = createFileRoute('/_authenticated/jobs/')({
  validateSearch: validateJobsSearch,
  component: Jobs,
})
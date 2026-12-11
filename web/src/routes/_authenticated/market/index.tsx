import { createFileRoute } from '@tanstack/react-router'
import { MarketWorkbench } from '@/features/market'

export const Route = createFileRoute('/_authenticated/market/')({
  component: MarketWorkbench,
})

import { render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'
import { MetricsPanel } from './metrics-panel'
import { MrrCaveats } from './mrr-caveats'
import { MrrChart } from './mrr-chart'
import type { MrrCaveat, MrrPoint, SaaSMetric } from './schemas'

const metric = (m: Partial<SaaSMetric> & Pick<SaaSMetric, 'key'>): SaaSMetric => ({ unit: 'bps', value: 0, source: 'verified', na: false, ...m })

describe('metrics panel', () => {
  it('shows each figure with its source badge and a definition', () => {
    render(
      <MetricsPanel
        currency="USD"
        metrics={[
          metric({ key: 'gross_churn', value: 270 }),
          metric({ key: 'arpu', unit: 'cents', value: 1_150, source: 'partial' }),
          metric({ key: 'cac', unit: 'cents', value: 25_000, source: 'self_reported' }),
          metric({ key: 'ltv', unit: 'cents', source: 'partial', na: true }),
        ]}
      />,
    )
    const list = screen.getByRole('heading', { name: 'Metrics' }).closest('section')!
    expect(within(list).getByText('2.7%')).toBeInTheDocument()
    expect(within(list).getByText('$11.50')).toBeInTheDocument()
    expect(within(list).getByText('$250')).toBeInTheDocument()
    expect(within(list).getByText('n/a')).toBeInTheDocument()
    expect(within(list).getByText('Verified')).toBeInTheDocument()
    expect(within(list).getAllByText('Partial')).toHaveLength(2)
    expect(within(list).getByText('Self-reported')).toBeInTheDocument()
    expect(within(list).getByText('Gross MRR churn')).toHaveAttribute('title', expect.stringContaining('starting MRR'))
  })

  it('renders nothing when there is not enough data', () => {
    const { container } = render(<MetricsPanel metrics={[]} currency="USD" />)
    expect(container).toBeEmptyDOMElement()
  })
})

const point = (period: string, extra: Partial<MrrPoint> = {}): MrrPoint => ({
  period, mrrCents: 100_000, verified: true, revenueCents: 100_000,
  newMrrCents: null, expansionMrrCents: null, contractionMrrCents: null, churnedMrrCents: null, ...extra,
})

describe('MRR chart', () => {
  it('offers only the views that have data', () => {
    const { rerender } = render(<MrrChart points={[point('2026-09-01'), point('2026-10-01')]} currency="USD" />)
    expect(screen.queryByRole('group', { name: 'Chart view' })).not.toBeInTheDocument()
    rerender(<MrrChart points={[point('2026-09-01'), point('2026-10-01')]} currency="USD" monthlyCostsCents={20_000} />)
    expect(screen.getByRole('button', { name: 'Revenue, costs and profit' })).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'MRR movement' })).not.toBeInTheDocument()
  })

  it('switches to the MRR movement and profit views', async () => {
    const moving = { newMrrCents: 10_000, expansionMrrCents: 2_000, contractionMrrCents: 1_000, churnedMrrCents: 3_000 }
    render(<MrrChart points={[point('2026-09-01', moving), point('2026-10-01', moving)]} currency="USD" monthlyCostsCents={20_000} />)
    const user = userEvent.setup()
    await user.click(screen.getByRole('button', { name: 'MRR movement' }))
    expect(screen.getByRole('list', { name: 'Legend' })).toHaveTextContent('Churned')
    expect(screen.getByRole('table', { name: 'MRR movement by month' })).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: 'Revenue, costs and profit' }))
    const table = screen.getByRole('table', { name: 'Revenue, costs and profit by month' })
    expect(within(table).getAllByText('$800')).toHaveLength(2) // $1,000 revenue minus $200 costs
  })

  it('marks months that are not verified', () => {
    render(<MrrChart points={[point('2026-09-01', { verified: false }), point('2026-10-01')]} currency="USD" />)
    expect(screen.getByText('Verified by the connected source')).toBeInTheDocument()
    const table = screen.getByRole('table', { name: 'Monthly recurring revenue by month' })
    expect(within(table).getByText('Self-reported')).toBeInTheDocument()
  })
})

describe('MRR caveats', () => {
  it('renders nothing without caveats', () => {
    const { container } = render(<MrrCaveats caveats={[]} />)
    expect(container).toBeEmptyDOMElement()
  })

  it('explains each connected source and shows its sync note', () => {
    const caveats: MrrCaveat[] = [
      { source: 'stripe', codes: ['rebuilt_from_current_subscriptions'], note: 'Skipped EUR: no rate.' },
      { source: 'paddle', codes: ['discounts_not_subtracted'], note: '' },
      { source: 'lemon_squeezy', codes: ['current_variant_prices'], note: '' },
      { source: 'dodo_payments', codes: [], note: 'Tax estimated for older payments.' },
    ]
    render(<MrrCaveats caveats={caveats} />)
    expect(screen.getByText(/rebuilt from subscriptions as they are now/)).toBeInTheDocument()
    expect(screen.getByText(/Skipped EUR: no rate\./)).toBeInTheDocument()
    expect(screen.getByText(/Discounts are not subtracted/)).toBeInTheDocument()
    expect(screen.getByText(/current price/)).toBeInTheDocument()
    expect(screen.getByText('Dodo Payments:')).toBeInTheDocument()
    expect(screen.getByText(/Tax estimated for older payments\./)).toBeInTheDocument()
  })
})

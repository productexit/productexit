import { money, percentFromBps } from '../../lib/format'
import type { SaaSMetric, SaaSMetricKey } from './schemas'

type Def = { label: string; definition: string }

/** The same written definitions as internal/saasmetrics, so a buyer can compare listings. */
export const defs: Record<SaaSMetricKey, Def> = {
  growth_3m: { label: 'MRR growth, 3 months', definition: 'Compounded monthly MRR growth over the last 3 months.' },
  growth_6m: { label: 'MRR growth, 6 months', definition: 'Compounded monthly MRR growth over the last 6 months.' },
  growth_12m: { label: 'MRR growth, 12 months', definition: 'Compounded monthly MRR growth over the last 12 months.' },
  gross_churn: {
    label: 'Gross MRR churn',
    definition: 'Churned plus contraction MRR divided by starting MRR. Monthly, averaged over the last 3 months.',
  },
  nrr: {
    label: 'Net revenue retention',
    definition:
      'Starting MRR plus expansion and reactivation, minus contraction and churned MRR, divided by starting MRR. Annualised from the last 3 months.',
  },
  logo_churn: {
    label: 'Logo churn',
    definition: 'Customers lost divided by customers at the start of the month. Monthly, averaged over the last 3 months.',
  },
  arpu: { label: 'ARPU', definition: 'Average revenue per user: MRR divided by paying customers.' },
  ltv: {
    label: 'LTV',
    definition: 'Lifetime value: ARPU times gross margin, divided by monthly logo churn. Not available when churn is zero.',
  },
  cac: {
    label: 'CAC',
    definition: 'Customer acquisition cost: marketing spend divided by new customers over the last 3 months. Always self-reported.',
  },
  annual_profit: { label: 'Annual profit', definition: 'Trailing 12-month revenue minus 12 months of the stated running costs.' },
  profit_margin: { label: 'Profit margin', definition: 'Annual profit divided by trailing 12-month revenue.' },
  top_customer: { label: 'Largest customer', definition: 'The largest customer’s share of MRR.' },
  top10_customers: { label: 'Top 10 customers', definition: 'The ten largest customers’ share of MRR.' },
}

export function metricSourceLabel(source: SaaSMetric['source']): string {
  switch (source) {
    case 'verified':
      return 'Verified'
    case 'self_reported':
      return 'Self-reported'
    case 'partial':
      return 'Partial'
    default: {
      const exhaustive: never = source
      return exhaustive
    }
  }
}

export function sourceHelp(source: SaaSMetric['source']): string {
  switch (source) {
    case 'verified':
      return 'Computed from the connected payment source.'
    case 'self_reported':
      return 'Entered by the seller.'
    case 'partial':
      return 'Mixes connected data with figures the seller entered, such as costs.'
    default: {
      const exhaustive: never = source
      return exhaustive
    }
  }
}

export function formatMetric(m: SaaSMetric, currency: string): string {
  if (m.na) return 'n/a'
  return m.unit === 'bps' ? percentFromBps(m.value) : money(m.value, currency)
}

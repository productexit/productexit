import { useMutation, useQuery } from '@tanstack/react-query'
import { apiFetch } from '../../lib/api'
import { valuationLeadsResponseSchema, valuationResponseSchema, type ValuationInputs } from './schemas'

/** Value a business. Nothing is stored unless the visitor asks for the report. */
export function useCalculateValuation() {
  return useMutation({
    mutationFn: async (inputs: ValuationInputs & { turnstileToken?: string }) =>
      (await apiFetch('/api/v1/valuation', valuationResponseSchema, { method: 'POST', body: inputs })).result,
  })
}

/** Email the report. This is the only call that stores the inputs. */
export function useEmailValuationReport() {
  return useMutation({
    mutationFn: async (input: { email: string; consentMarketing: boolean; subscribeDigest: boolean; inputs: ValuationInputs; turnstileToken?: string }) =>
      (await apiFetch('/api/v1/valuation/report', valuationResponseSchema, { method: 'POST', body: input })).result,
  })
}

export function useValuationLeads(offset: number) {
  return useQuery({
    queryKey: ['admin', 'valuation-leads', offset] as const,
    queryFn: ({ signal }) => apiFetch(`/api/v1/admin/valuation-leads?limit=50&offset=${offset}`, valuationLeadsResponseSchema, { signal }),
  })
}

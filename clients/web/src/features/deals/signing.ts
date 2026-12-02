import { useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { z } from '../../lib/zod-config'
import { apiFetch } from '../../lib/api'
import type { components } from '../../lib/generated/openapi-types'
import { signatureReady } from './signature'

const consentSchema = z.object({ version: z.string(), text: z.string() })

type Same<A, B> = [A] extends [B] ? ([B] extends [A] ? true : false) : false
export const consentContractMatches = {
  consent: true satisfies Same<z.infer<typeof consentSchema>, components['schemas']['ESignConsent']>,
}

/** What every signature sends. */
export type SigningBody = components['schemas']['SignRequest']

/**
 * The state of one signing form: the typed name and the consent to sign
 * electronically. The consent wording comes from the API, and agreeing counts
 * only for the version that was shown.
 */
export function useSigning(initialName = '') {
  const consent = useQuery({
    queryKey: ['esign-consent'],
    queryFn: ({ signal }) => apiFetch('/api/v1/esign-consent', consentSchema, { signal }),
  })
  const [name, setName] = useState(initialName)
  const [agreedVersion, setAgreedVersion] = useState('')
  const version = consent.data?.version
  const consented = version !== undefined && agreedVersion === version
  const body: SigningBody = {
    signedName: name.trim(),
    electronicRecordsConsent: consented,
    consentVersion: consented ? version : '',
  }
  return {
    name,
    setName,
    consent,
    consented,
    setConsented: (agreed: boolean) => setAgreedVersion(agreed && version !== undefined ? version : ''),
    ready: consented && signatureReady(name),
    body,
    reset: () => {
      setName(initialName)
      setAgreedVersion('')
    },
  }
}

export type SigningState = ReturnType<typeof useSigning>

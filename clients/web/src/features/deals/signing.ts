import { useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { z } from '../../lib/zod-config'
import { ApiError, apiFetch } from '../../lib/api'
import type { components } from '../../lib/generated/openapi-types'
import { signatureReady } from './signature'

const consentSchema = z.object({ version: z.string(), text: z.string() })

type Same<A, B> = [A] extends [B] ? ([B] extends [A] ? true : false) : false
export const consentContractMatches = {
  consent: true satisfies Same<z.infer<typeof consentSchema>, components['schemas']['ESignConsent']>,
}

/** A signature on the signer's own terms, such as the Studio handover contract. */
export type SigningBody = Omit<components['schemas']['SignRequest'], 'documentHash'>

/** A signature on a document the API returned, naming the version that was shown. */
export type DocumentSigningBody = components['schemas']['SignRequest']

/** The server refused a signature because the document is no longer the one that was shown. */
export function isDocumentChanged(error: unknown): boolean {
  return error instanceof ApiError && error.code === 'DOCUMENT_CHANGED'
}

/** A signing error for the form to show. A changed document has its own notice in SignatureFields. */
export function signingError(error: Error | null): Error | null {
  return isDocumentChanged(error) ? null : error
}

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

/**
 * useSigning for a document someone else can change. Pass the documentHash that
 * came with the text on screen. The consent counts only for that version: when
 * a refetch brings another one, or the server refuses the signature (give the
 * mutation `onError`), the tick is cleared and SignatureFields says why.
 */
export function useDocumentSigning(documentHash: string | undefined) {
  const signing = useSigning()
  const [read, setRead] = useState(documentHash)
  const [refused, setRefused] = useState(false)
  // The document can load after the form.
  if (read === undefined && documentHash !== undefined) setRead(documentHash)
  const changed = refused || (read !== undefined && read !== documentHash)
  const body: DocumentSigningBody = { ...signing.body, documentHash: documentHash ?? '' }
  return {
    ...signing,
    body,
    changed,
    refused,
    consented: signing.consented && !changed,
    setConsented: (agreed: boolean) => {
      signing.setConsented(agreed)
      if (!agreed) return
      setRead(documentHash)
      setRefused(false)
    },
    ready: signing.ready && !changed && documentHash !== undefined,
    onError: (error: Error) => {
      if (!isDocumentChanged(error)) return
      signing.setConsented(false)
      setRefused(true)
    },
  }
}

export type SigningState = ReturnType<typeof useSigning> & Partial<Pick<ReturnType<typeof useDocumentSigning>, 'changed' | 'refused'>>

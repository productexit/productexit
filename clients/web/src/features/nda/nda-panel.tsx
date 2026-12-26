import { useId, useState, type FormEvent } from 'react'
import { Link, useLocation, useNavigate } from 'react-router'
import { Dialog } from '../../components/dialog'
import { LockIcon } from '../../components/icons'
import { useAuth } from '../auth/auth-context'
import { SignatureFields } from '../deals/signature-field'
import { isDocumentChanged, signingError, useDocumentSigning } from '../deals/signing'
import type { ListingDetail } from '../listing/schemas'
import { MyNdaCopy } from '../signed-documents/list'
import { useBlobUrl, useNdaAgreement, useSignNda } from './api'
import { ndaSectionLabel } from './labels'
import type { ListingNDA } from './schemas'
import { returnTo } from '../auth/return-to'

function CustomDocument({ listingId, name }: { listingId: string; name: string }) {
  const { url, failed } = useBlobUrl(`/api/v1/listings/${listingId}/nda/document`, true)
  if (failed) return <p role="alert" className="text-red-700">Couldn’t load the NDA.</p>
  if (!url) return <p className="text-slate-500 animate-loading">Loading the NDA…</p>
  return (
    <>
      <iframe src={url} title={name} className="h-[55vh] w-full rounded-lg border border-slate-200" />
      <a href={url} download={name} className="mt-2 inline-block text-sm font-semibold text-brand-700 hover:text-brand-800">
        Download {name}
      </a>
    </>
  )
}

/** Read the listing's NDA and sign it by typing a name. */
function SignNdaDialog({ listing, onClose }: { listing: ListingDetail; onClose: () => void }) {
  const agreement = useNdaAgreement(listing.id, true)
  const sign = useSignNda(listing.id)
  const documentHash = agreement.data?.documentHash
  const signing = useDocumentSigning(documentHash)
  // Agreeing counts for the version on screen, like the consent.
  const [agreedHash, setAgreedHash] = useState('')
  const agreed = agreedHash !== '' && agreedHash === documentHash
  const signError = signingError(sign.error)
  const agreeId = useId()

  function onSubmit(e: FormEvent) {
    e.preventDefault()
    if (sign.isPending || !signing.ready || !agreed) return
    sign.mutate(signing.body, {
      onSuccess: onClose,
      onError: (error) => {
        if (isDocumentChanged(error)) setAgreedHash('')
        signing.onError(error)
      },
    })
  }

  return (
    <Dialog title="Non-disclosure agreement" onClose={onClose} wide>
      {agreement.isPending ? (
        <p className="text-slate-500 animate-loading">Loading the NDA…</p>
      ) : agreement.isError ? (
        <p role="alert" className="text-red-700">{agreement.error.message}</p>
      ) : (
        <form onSubmit={onSubmit} className="space-y-4">
          {agreement.data.kind === 'custom' ? (
            <>
              <p className="text-[15px] text-slate-700">{agreement.data.text}</p>
              <CustomDocument key={documentHash} listingId={listing.id} name={agreement.data.documentName} />
            </>
          ) : (
            // eslint-disable-next-line jsx-a11y/no-noninteractive-tabindex -- it scrolls, so keyboard users must be able to focus it
            <pre tabIndex={0} className="focus-visible:ring-2 focus-visible:ring-brand-600 focus-visible:outline-none max-h-[50vh] overflow-auto rounded-lg border border-slate-200 bg-slate-50 p-4 font-sans text-sm whitespace-pre-wrap text-slate-700">
              {agreement.data.text}
            </pre>
          )}
          <SignatureFields signing={signing} />
          <div className="flex items-start gap-3">
            <input id={agreeId} type="checkbox" checked={agreed} onChange={(e) => setAgreedHash(e.target.checked ? (documentHash ?? '') : '')} className="mt-1 size-4 accent-brand-600" />
            <label htmlFor={agreeId} className="text-[15px] text-slate-700">
              I’ve read this NDA and agree to its terms. Typing my name is my signature.
            </label>
          </div>
          <p className="text-sm text-slate-500">
            We’ll email you a copy. {agreement.data.sellerName} then reviews your profile and decides whether to share the
            confidential details.
          </p>
          {signError && <p role="alert" className="rounded-lg bg-red-50 p-3 text-sm text-red-700">{signError.message}</p>}
          <div className="flex justify-end gap-2">
            <button type="button" onClick={onClose} className="rounded-xl border border-slate-300 px-4 py-2.5 font-semibold hover:bg-slate-50">
              Cancel
            </button>
            <button
              type="submit"
              disabled={!signing.ready || !agreed}
              aria-disabled={sign.isPending || undefined}
              className="rounded-xl bg-brand-600 px-5 py-2.5 font-semibold text-white hover:bg-brand-700 disabled:opacity-60 aria-disabled:opacity-60"
            >
              {sign.isPending ? 'Signing…' : 'Sign NDA'}
            </button>
          </div>
        </form>
      )}
    </Dialog>
  )
}

function HiddenList({ nda }: { nda: ListingNDA }) {
  return (
    <ul className="mt-3 flex flex-wrap gap-2" aria-label="Hidden until the NDA is approved">
      {nda.hidden.map((s) => (
        <li key={s} className="flex items-center gap-1.5 rounded-full bg-white px-3 py-1 text-sm text-slate-700 ring-1 ring-slate-200">
          <LockIcon className="size-3.5 text-slate-500" /> {ndaSectionLabel(s)}
        </li>
      ))}
    </ul>
  )
}

/** Explains what an NDA-gated listing keeps hidden and lets the visitor sign. */
export function NdaPanel({ listing }: { listing: ListingDetail }) {
  const nda = listing.nda
  const auth = useAuth()
  const navigate = useNavigate()
  const location = useLocation()
  const [signing, setSigning] = useState(false)
  if (!nda) return null

  if (listing.viewer?.isSeller) {
    return (
      <section className="rounded-2xl border border-slate-200 bg-white p-6">
        <h2 className="flex items-center gap-2 text-lg font-semibold"><LockIcon className="size-5 text-brand-600" /> NDA required</h2>
        <p className="mt-1 text-[15px] text-slate-600">
          You see everything. Other visitors don’t see these until you approve their signed NDA:
        </p>
        <HiddenList nda={nda} />
        <Link to="/studio/ndas" className="mt-4 inline-block text-[15px] font-semibold text-brand-600 hover:text-brand-800">
          Review signed NDAs
        </Link>
      </section>
    )
  }

  if (nda.unlocked) {
    return (
      <div className="rounded-2xl border border-emerald-200 bg-emerald-50 px-5 py-3 text-[15px] text-emerald-900">
        <p className="flex items-center gap-2">
          <LockIcon className="size-4 shrink-0" />
          You’re seeing confidential details covered by the NDA you signed. Keep them to yourself.
        </p>
        {nda.status === 'approved' && <MyNdaCopy listingId={listing.id} />}
      </div>
    )
  }

  let action
  switch (nda.status) {
    case 'none':
      action =
        auth.status === 'authenticated' ? (
          <button type="button" onClick={() => setSigning(true)} className="press rounded-xl bg-brand-600 px-5 py-2.5 font-semibold text-white hover:bg-brand-700">
            Review and sign the NDA
          </button>
        ) : (
          <button
            type="button"
            onClick={() => navigate('/login', { state: { from: returnTo(location) } })}
            className="press rounded-xl bg-brand-600 px-5 py-2.5 font-semibold text-white hover:bg-brand-700"
          >
            Sign in to sign the NDA
          </button>
        )
      break
    case 'pending':
      action = (
        <p role="status" className="rounded-xl bg-white p-3 text-[15px] text-slate-700 ring-1 ring-slate-200">
          You signed the NDA and we emailed you a copy. {listing.seller.nameHidden ? 'The seller' : listing.seller.displayName} is reviewing your request.
        </p>
      )
      break
    case 'declined':
      action = (
        <p className="rounded-xl bg-white p-3 text-[15px] text-slate-700 ring-1 ring-slate-200">
          The seller decided not to share these details with you.
        </p>
      )
      break
    case 'approved':
      // Approved signers are unlocked above; nothing to do.
      action = null
      break
    default: {
      const exhaustive: never = nda.status
      return exhaustive
    }
  }

  return (
    <section aria-labelledby="nda-heading" className="rounded-2xl border border-orange-200 bg-orange-50/60 p-6">
      <h2 id="nda-heading" className="flex items-center gap-2 text-lg font-semibold">
        <LockIcon className="size-5 text-orange-700" /> Some details are confidential
      </h2>
      <p className="mt-1 text-[15px] text-slate-700">
        The seller shares these after you sign {nda.kind === 'custom' ? 'their' : 'an'} NDA and they approve your request:
      </p>
      <HiddenList nda={nda} />
      <div className="mt-4">{action}</div>
      {auth.status === 'authenticated' && nda.status !== 'none' && <MyNdaCopy listingId={listing.id} />}
      {signing && <SignNdaDialog listing={listing} onClose={() => setSigning(false)} />}
    </section>
  )
}

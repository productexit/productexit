import { useState } from 'react'
import { fileSize, longDate } from '../../lib/format'
import { downloadFile } from '../nda/api'
import { useDealSignedDocuments, useMySignedDocuments } from './api'
import type { SignedDocument } from './schemas'

/** A button that saves an authenticated PDF, saying so if it can't. */
export function PdfDownload({ path, filename, label, name }: { path: string; filename: string; label: string; name: string }) {
  const [failed, setFailed] = useState(false)
  return (
    <span className="flex flex-wrap items-center gap-2">
      <button
        type="button"
        aria-label={name}
        onClick={() => {
          setFailed(false)
          downloadFile(path, filename).catch(() => setFailed(true))
        }}
        className="rounded-lg border border-slate-300 bg-white px-3 py-1.5 text-sm font-semibold hover:bg-slate-50"
      >
        {label}
      </button>
      {failed && <span role="alert" className="text-sm text-red-700">Couldn’t download it. Try again.</span>}
    </span>
  )
}

function Status({ document }: { document: SignedDocument }) {
  switch (document.status) {
    case 'preparing':
      return <span role="status" className="text-sm text-slate-500">Preparing the PDF…</span>
    case 'ready':
      return (
        <PdfDownload
          path={`/api/v1/signed-documents/${document.id}/file`}
          filename={document.filename}
          label="Download PDF"
          name={`Download PDF: ${document.title}`}
        />
      )
    default: {
      const exhaustive: never = document.status
      return exhaustive
    }
  }
}

export function SignedDocumentRows({ documents }: { documents: SignedDocument[] }) {
  return (
    <ul className="divide-y divide-slate-200">
      {documents.map((d) => (
        <li key={d.id} className="flex flex-wrap items-center justify-between gap-3 py-3">
          <div className="min-w-0">
            <p className="font-semibold">{d.title}</p>
            <p className="text-sm text-slate-500">
              {d.reference && `${d.reference} · `}signed {longDate(d.signedAt)}
              {d.status === 'ready' && ` · ${fileSize(d.sizeBytes)}`}
              {d.status === 'ready' && !d.auditRecorded && ' · no audit record (signed before records were kept)'}
            </p>
          </div>
          <Status document={d} />
        </li>
      ))}
    </ul>
  )
}

/** The deal room's signed documents. Parties only: each downloads their own copy. */
export function DealSignedDocuments({ dealId, role }: { dealId: string; role: 'buyer' | 'seller' | 'staff' }) {
  const query = useDealSignedDocuments(dealId, role !== 'staff')
  if (role === 'staff') return null
  return (
    <section aria-labelledby="signed-documents-heading" className="rounded-2xl border border-slate-200 bg-white p-6">
      <h2 id="signed-documents-heading" className="text-xl font-bold">Signed documents</h2>
      <p className="mt-1 text-sm text-slate-600">
        Once everyone required has signed a document, its PDF with the audit certificate appears here, usually within a
        minute, and is emailed to you. Only you can download your copy.
      </p>
      {query.isPending ? (
        <p className="mt-3 text-slate-500 animate-loading">Loading signed documents…</p>
      ) : query.isLoadingError ? (
        <p role="alert" className="mt-3 text-red-700">{query.error.message}</p>
      ) : query.data.length === 0 ? (
        <p className="mt-3 text-slate-600">Nothing has been fully signed yet.</p>
      ) : (
        <div className="mt-2"><SignedDocumentRows documents={query.data} /></div>
      )}
    </section>
  )
}

/** The signed-in buyer's copy of the NDA they signed on a listing, once it is ready. */
export function MyNdaCopy({ listingId }: { listingId: string }) {
  const query = useMySignedDocuments()
  const documents = query.data?.filter((d) => d.kind === 'nda' && d.role === 'buyer' && d.listingId === listingId) ?? []
  if (documents.length === 0) return null
  return <div className="mt-3 rounded-xl bg-white px-4 ring-1 ring-slate-200"><SignedDocumentRows documents={documents} /></div>
}

/** Everything the user has signed, so a copy stays reachable after a listing or deal is gone. */
export function MySignedDocuments() {
  const query = useMySignedDocuments()
  return (
    <section aria-labelledby="my-signed-heading">
      <h2 id="my-signed-heading" className="text-xl font-bold">Signed documents</h2>
      <p className="mt-1 text-slate-600">Your copies of the agreements and NDAs you are a party to.</p>
      {query.isPending ? (
        <p className="mt-3 text-slate-500 animate-loading">Loading signed documents…</p>
      ) : query.isLoadingError ? (
        <p role="alert" className="mt-3 text-red-700">{query.error.message}</p>
      ) : query.data.length === 0 ? (
        <p className="mt-3 text-slate-600">You have no signed documents yet.</p>
      ) : (
        <div className="mt-2"><SignedDocumentRows documents={query.data} /></div>
      )}
    </section>
  )
}

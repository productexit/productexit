import { useId, useRef, useState, type FormEvent } from 'react'
import { Link } from 'react-router'
import { ApiError } from '../../lib/api'
import { useNdaTemplate } from '../nda/api'
import { ndaChannelSectionHelp, ndaSectionHelp, ndaSectionLabel } from '../nda/labels'
import { NDA_SECTIONS, type NDASection } from '../nda/schemas'
import { useConfirmNdaBlanks, useSetNda, useUploadNdaDocument } from './api'
import { EditorShell } from './editors'
import type { StudioProduct } from './schemas'
import type { StudioNDA } from '../nda/schemas'

const MAX_NDA_BYTES = 10 << 20
const DEFAULT_HIDDEN: NDASection[] = ['identity', 'financials']

/**
 * Require buyers to sign an NDA before chosen parts of the listing show.
 * Hidden parts are removed by the server, so they never reach the browser.
 */
export function NdaEditor({ product, onDone }: { product: StudioProduct; onDone: () => void }) {
  const save = useSetNda(product.id)
  const upload = useUploadNdaDocument(product.id)
  const confirmBlanks = useConfirmNdaBlanks(product.id)
  const nda = product.nda
  // A file refused for its blanks on a live listing, kept so the seller can send it again confirmed.
  const [refused, setRefused] = useState<File | null>(null)
  const [required, setRequired] = useState(nda.mode !== 'none')
  const [kind, setKind] = useState<'builtin' | 'custom'>(nda.mode === 'custom' ? 'custom' : 'builtin')
  const [hidden, setHidden] = useState<NDASection[]>(nda.hidden.length > 0 ? nda.hidden : DEFAULT_HIDDEN)
  const [showTemplate, setShowTemplate] = useState(false)
  const [fileError, setFileError] = useState('')
  const template = useNdaTemplate(showTemplate)
  const fileInput = useRef<HTMLInputElement>(null)
  const fileId = useId()
  const requiredId = useId()

  const needsDocument = required && kind === 'custom' && !nda.documentName
  const needsSection = required && hidden.length === 0

  function onPick(file: File | undefined) {
    setFileError('')
    if (!file) return
    if (file.type !== 'application/pdf' || file.size > MAX_NDA_BYTES) {
      setFileError('Upload your NDA as a PDF under 10 MB.')
      return
    }
    setRefused(null)
    upload.mutate({ file }, {
      onError: (err) => {
        if (err instanceof ApiError && err.code === 'NDA_HAS_BLANKS') setRefused(file)
      },
    })
  }

  // A channel has no tech section, unless an earlier choice hid it and needs a way back.
  const channel = product.assetType === 'social_channel'
  const sections = NDA_SECTIONS.filter((s) => !channel || s !== 'tech' || hidden.includes(s))

  function toggle(section: NDASection, on: boolean) {
    setHidden((h) => (on ? NDA_SECTIONS.filter((s) => s === section || h.includes(s)) : h.filter((s) => s !== section)))
  }

  function onSubmit(e: FormEvent) {
    e.preventDefault()
    save.mutate({ mode: required ? kind : 'none', hidden }, { onSuccess: onDone })
  }

  return (
    <EditorShell
      onSubmit={onSubmit}
      onCancel={onDone}
      pending={save.isPending}
      error={save.error}
      submitDisabled={needsDocument || needsSection}
      extra={
        nda.pendingCount > 0 || nda.mode !== 'none' ? (
          <Link to="/studio/ndas" className="ml-auto text-sm font-semibold text-brand-700 hover:text-brand-800">
            Review signed NDAs{nda.pendingCount > 0 ? ` (${nda.pendingCount})` : ''}
          </Link>
        ) : undefined
      }
    >
      <div className="flex items-start gap-3">
        <input
          id={requiredId}
          type="checkbox"
          checked={required}
          onChange={(e) => setRequired(e.target.checked)}
          className="mt-1 size-4 accent-brand-600"
        />
        <label htmlFor={requiredId} className="text-[15px]">
          <span className="font-semibold">Require an NDA</span>
          <span className="block text-sm text-slate-500">
            Buyers see the listing with the parts you choose hidden. When they sign, you review their profile and decide who
            sees the rest. Each signer is emailed a copy.
          </span>
        </label>
      </div>

      {required && (
        <>
          <fieldset className="space-y-2 border-t border-slate-200 pt-4">
            <legend className="text-[15px] font-semibold">Which NDA?</legend>
            <label className="flex items-start gap-3 text-[15px]">
              <input type="radio" name="nda-kind" checked={kind === 'builtin'} onChange={() => setKind('builtin')} className="mt-1 accent-brand-600" />
              <span>
                Product Exit’s NDA
                <span className="block text-sm text-slate-500">
                  A standard one-way NDA: buyers keep your details confidential for two years and use them only to evaluate the
                  purchase.{' '}
                  <button type="button" onClick={() => setShowTemplate((v) => !v)} className="font-semibold text-brand-700 underline hover:text-brand-800">
                    {showTemplate ? 'Hide it' : 'Read it'}
                  </button>
                </span>
              </span>
            </label>
            {showTemplate && (
              // eslint-disable-next-line jsx-a11y/no-noninteractive-tabindex -- it scrolls, so keyboard users must be able to focus it
              <pre tabIndex={0} className="focus-visible:ring-2 focus-visible:ring-brand-600 focus-visible:outline-none max-h-72 overflow-auto rounded-lg border border-slate-200 bg-white p-4 font-sans text-sm whitespace-pre-wrap text-slate-700">
                {template.isPending ? 'Loading…' : template.isError ? template.error.message : template.data}
              </pre>
            )}
            <label className="flex items-start gap-3 text-[15px]">
              <input type="radio" name="nda-kind" checked={kind === 'custom'} onChange={() => setKind('custom')} className="mt-1 accent-brand-600" />
              <span>
                Your own NDA
                <span className="block text-sm text-slate-500">Upload it as a PDF. Buyers read it, then sign by typing their name.</span>
              </span>
            </label>
            {kind === 'custom' && (
              <div className="ml-7 flex flex-wrap items-center gap-3">
                <label htmlFor={fileId} className="sr-only">NDA document (PDF)</label>
                <input
                  id={fileId}
                  ref={fileInput}
                  type="file"
                  accept="application/pdf"
                  className="sr-only"
                  onChange={(e) => {
                    onPick(e.target.files?.[0])
                    e.target.value = ''
                  }}
                />
                <button
                  type="button"
                  disabled={upload.isPending}
                  onClick={() => fileInput.current?.click()}
                  className="rounded-lg border border-slate-300 bg-white px-4 py-2 text-sm font-semibold hover:bg-slate-50 disabled:opacity-60"
                >
                  {upload.isPending ? 'Uploading…' : nda.documentName ? 'Replace PDF' : 'Upload PDF'}
                </button>
                <span className="text-sm text-slate-600">
                  {nda.documentName ? <>Current: <span className="font-medium">{nda.documentName}</span></> : 'No document yet. Up to 10 MB.'}
                </span>
              </div>
            )}
            {(fileError || upload.error) && (
              <p role="alert" className="ml-7 text-sm text-red-700">{fileError || upload.error?.message}</p>
            )}
            {refused && (
              <button type="button" disabled={upload.isPending}
                onClick={() => upload.mutate({ file: refused, confirmBlanks: true }, { onSuccess: () => setRefused(null) })}
                className="ml-7 rounded-lg border border-slate-300 bg-white px-3 py-1.5 text-sm font-semibold hover:bg-slate-50 disabled:opacity-60">
                Upload it anyway: buyers sign it as it is
              </button>
            )}
            {kind === 'custom' && nda.documentName && (
              <BlankCheck nda={nda} pending={confirmBlanks.isPending} error={confirmBlanks.error?.message}
                onConfirm={() => confirmBlanks.mutate()} />
            )}
            {kind === 'custom' && nda.documentName && (
              <p className="ml-7 text-sm text-slate-500">Buyers who already signed keep the version they signed.</p>
            )}
          </fieldset>

          <fieldset className="space-y-2 border-t border-slate-200 pt-4">
            <legend className="text-[15px] font-semibold">Hide until you approve</legend>
            {sections.map((section) => (
              <label key={section} className="flex items-start gap-3 text-[15px]">
                <input
                  type="checkbox"
                  checked={hidden.includes(section)}
                  onChange={(e) => toggle(section, e.target.checked)}
                  className="mt-1 size-4 accent-brand-600"
                />
                <span>
                  {ndaSectionLabel(section)}
                  <span className="block text-sm text-slate-500">{channel ? ndaChannelSectionHelp(section) : ndaSectionHelp(section)}</span>
                </span>
              </label>
            ))}
            {needsSection && <p className="text-sm text-orange-800">Choose at least one thing to hide.</p>}
          </fieldset>
          {needsDocument && <p className="text-sm text-orange-800">Upload your NDA before saving.</p>}
        </>
      )}
    </EditorShell>
  )
}

/** What the upload check found in the seller's NDA, and the confirmation publishing waits for. */
function BlankCheck({ nda, pending, error, onConfirm }: { nda: StudioNDA; pending: boolean; error?: string; onConfirm: () => void }) {
  switch (nda.documentCheck) {
    case '':
    case 'unchecked':
    case 'clear':
      return null
    case 'unreadable':
      return (
        <p className="ml-7 text-sm text-slate-600">
          We couldn't read the text of this PDF (for example, a scan), so check by eye that every blank is filled in.
        </p>
      )
    case 'blanks':
      return (
        <div className="ml-7 space-y-2 rounded-lg bg-orange-50 p-3 text-sm text-orange-900">
          <p>Your NDA seems to have blanks that aren't filled in:</p>
          <ul className="list-disc pl-5">
            {nda.documentBlanks.map((b) => <li key={b}>{b}</li>)}
          </ul>
          {nda.documentBlanksConfirmed ? (
            <p>You confirmed buyers should sign it as it is.</p>
          ) : (
            <>
              <p>Upload a completed version, or confirm that buyers should sign it as it is. Publishing waits for one or the other.</p>
              <button type="button" disabled={pending} onClick={onConfirm}
                className="rounded-lg border border-orange-300 bg-white px-3 py-1.5 font-semibold hover:bg-orange-100 disabled:opacity-60">
                Buyers sign it as it is
              </button>
              {error && <p role="alert" className="text-red-700">{error}</p>}
            </>
          )}
        </div>
      )
    default: {
      const exhaustive: never = nda.documentCheck
      return exhaustive
    }
  }
}

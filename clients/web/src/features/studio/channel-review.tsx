import { useEffect, useId, useRef, useState, type FormEvent } from 'react'
import { fileSize, money, utcDate } from '../../lib/format'
import { useSubmitChannelReview, useWithdrawChannelReview } from './api'
import { inputClass, Labeled } from './editors'
import type { ChannelReview, StudioProduct } from './schemas'

const MAX_FILES = 5
const MAX_BYTES = 10 << 20
// By name, because browsers disagree about a CSV's type.
const ALLOWED = /\.(pdf|csv|png|jpe?g|webp)$/i

function heading(review: ChannelReview | null): string {
  if (!review) return 'Not sent yet'
  switch (review.status) {
    case 'pending':
      return 'Waiting for our team'
    case 'approved':
      return `Reviewed by staff on ${utcDate(review.decidedAt ?? review.submittedAt)}`
    case 'declined':
      return 'Declined'
    case 'withdrawn':
      return 'Withdrawn'
    case 'superseded':
      return 'Needs a new review'
    default: {
      const exhaustive: never = review.status
      return exhaustive
    }
  }
}

function Outcome({ review, currency }: { review: ChannelReview; currency: string }) {
  switch (review.status) {
    case 'pending':
      return <p>We’re checking {money(review.monthlyRevenueCents, currency)} a month against your exports. We’ll let you know when it’s decided.</p>
    case 'approved':
      return <p>Buyers see that staff reviewed your exports on that date. It isn’t shown as verified revenue. Publishing needs a review from the last 90 days.</p>
    case 'declined':
      return (
        <>
          <p className="whitespace-pre-line rounded-lg bg-orange-50 p-3 text-orange-900"><span className="font-semibold">Why:</span> {review.reason}</p>
          <p className="mt-2">Fix this and send your exports again.</p>
        </>
      )
    case 'withdrawn':
      return <p>You took your last exports back before they were decided.</p>
    case 'superseded':
      return <p>The channel link or its revenue changed after the last review, so that review no longer counts.</p>
    default: {
      const exhaustive: never = review.status
      return exhaustive
    }
  }
}

/** Send revenue exports to staff, and follow the decision. */
export function ChannelRevenueReview({ product }: { product: StudioProduct }) {
  const review = product.channelReview
  const withdraw = useWithdrawChannelReview(product.id)
  const [again, setAgain] = useState(false)
  const statusRef = useRef<HTMLHeadingElement>(null)
  const [moves, setMoves] = useState(0)
  // Sending and withdrawing remove the control that was used, so focus goes to the new state.
  useEffect(() => {
    if (moves > 0) statusRef.current?.focus()
  }, [moves])
  const moved = () => setMoves((n) => n + 1)
  const currency = product.listing?.currency ?? 'USD'

  if (!product.channel || product.channel.monthlyRevenueCents <= 0) {
    return <p className="mt-3 rounded-xl bg-slate-50 p-4 text-sm text-slate-600">Save the channel’s monthly revenue first. A channel that earns nothing yet needs no review.</p>
  }
  const formOpen = review?.status !== 'pending' && (review?.status !== 'approved' || again)

  return (
    <div role="region" aria-label="Revenue review" className="mt-3 animate-enter space-y-3 rounded-xl bg-slate-50 p-4 text-sm text-slate-700">
      <h3 ref={statusRef} tabIndex={-1} className="text-base font-bold text-ink focus:outline-2 focus:outline-offset-2 focus:outline-brand-600">{heading(review)}</h3>
      {review && <Outcome review={review} currency={currency} />}
      {review && (review.status === 'pending' || review.status === 'approved') && (
        <>
          <p className="text-slate-600">Period: {utcDate(review.periodFrom)} to {utcDate(review.periodTo)}</p>
          <ul aria-label="Files you sent" className="space-y-1">
            {review.files.map((f) => <li key={f.id} className="break-all">{f.fileName} <span className="text-slate-500">({fileSize(f.sizeBytes)})</span></li>)}
          </ul>
        </>
      )}
      {review?.status === 'pending' && (
        <button
          type="button"
          aria-disabled={withdraw.isPending}
          onClick={() => {
            if (!withdraw.isPending) withdraw.mutate(undefined, { onSuccess: moved })
          }}
          className="rounded-lg border border-slate-300 bg-white px-4 py-2 font-semibold hover:bg-slate-50 aria-disabled:opacity-60"
        >
          {withdraw.isPending ? 'Withdrawing…' : 'Withdraw'}
        </button>
      )}
      {withdraw.error && <p role="alert" className="text-red-700">{withdraw.error.message}</p>}
      {review?.status === 'approved' && !again && (
        <button type="button" onClick={() => setAgain(true)} className="rounded-lg border border-slate-300 bg-white px-4 py-2 font-semibold hover:bg-slate-50">
          Send newer exports
        </button>
      )}
      {formOpen && (
        <ReviewForm
          productId={product.id}
          amount={money(product.channel.monthlyRevenueCents, currency)}
          focusOnOpen={again}
          onSent={() => {
            setAgain(false)
            moved()
          }}
        />
      )}
    </div>
  )
}

function ReviewForm({ productId, amount, focusOnOpen, onSent }: { productId: string; amount: string; focusOnOpen: boolean; onSent: () => void }) {
  const send = useSubmitChannelReview(productId)
  const [files, setFiles] = useState<File[]>([])
  const [from, setFrom] = useState('')
  const [to, setTo] = useState('')
  const [error, setError] = useState('')
  const inputRef = useRef<HTMLInputElement>(null)
  const fileId = useId()
  const today = new Date().toISOString().slice(0, 10)
  useEffect(() => {
    if (focusOnOpen) inputRef.current?.focus()
  }, [focusOnOpen])

  function add(picked: File[]) {
    setError('')
    if (picked.some((f) => !ALLOWED.test(f.name) || f.size > MAX_BYTES || f.size === 0)) {
      setError('Use PDF, CSV, PNG, JPEG or WebP files of up to 10 MB each.')
      return
    }
    if (files.length + picked.length > MAX_FILES) {
      setError(`Send at most ${MAX_FILES} files.`)
      return
    }
    setFiles([...files, ...picked])
  }

  function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    if (send.isPending) return
    setError('')
    if (files.length === 0) {
      setError('Add at least one file.')
      inputRef.current?.focus()
      return
    }
    if (from > to) {
      setError('The period must start before it ends.')
      return
    }
    send.mutate({ files, periodFrom: from, periodTo: to }, { onSuccess: onSent })
  }

  const problem = error || send.error?.message
  return (
    <form onSubmit={submit} aria-label="Send revenue exports" className="space-y-3">
      <p>
        Upload exports from YouTube Studio or AdSense that show about {amount} a month. Only Product Exit staff see these files. Buyers never do.
      </p>
      <div>
        <label htmlFor={fileId} className="font-medium text-slate-700">Revenue exports</label>
        <input
          ref={inputRef}
          id={fileId}
          type="file"
          multiple
          accept=".pdf,.csv,.png,.jpg,.jpeg,.webp"
          aria-describedby={`${fileId}-hint`}
          onChange={(e) => {
            add([...(e.target.files ?? [])])
            // So the same file can be picked again after it is removed.
            e.target.value = ''
          }}
          className="mt-1 block w-full text-sm file:mr-3 file:rounded-lg file:border file:border-solid file:border-slate-300 file:bg-white file:px-4 file:py-2 file:font-semibold"
        />
        <p id={`${fileId}-hint`} className="mt-1 text-slate-500">One to five files: PDF, CSV, PNG, JPEG or WebP, up to 10 MB each.</p>
      </div>
      {files.length > 0 && (
        <ul aria-label="Files to send" className="space-y-1">
          {files.map((f, i) => (
            <li key={`${f.name}-${i}`} className="flex flex-wrap items-center gap-x-3">
              <span className="break-all">{f.name} <span className="text-slate-500">({fileSize(f.size)})</span></span>
              <button
                type="button"
                aria-label={`Remove ${f.name}`}
                onClick={() => {
                  setFiles(files.filter((_, j) => j !== i))
                  inputRef.current?.focus()
                }}
                className="text-slate-500 hover:text-red-700"
              >
                Remove
              </button>
            </li>
          ))}
        </ul>
      )}
      <fieldset className="grid gap-3 sm:grid-cols-2">
        <legend className="mb-1 font-medium text-slate-700">Period the files cover</legend>
        <Labeled label="From">{(id) => <input id={id} type="date" required max={today} value={from} onChange={(e) => setFrom(e.target.value)} className={inputClass} />}</Labeled>
        <Labeled label="To">{(id) => <input id={id} type="date" required max={today} value={to} onChange={(e) => setTo(e.target.value)} className={inputClass} />}</Labeled>
      </fieldset>
      {problem && <p role="alert" className="text-red-700">{problem}</p>}
      <button type="submit" aria-disabled={send.isPending} className="rounded-lg bg-ink px-4 py-2 font-semibold text-white hover:bg-ink-soft aria-disabled:opacity-60">
        {send.isPending ? 'Sending…' : 'Send for review'}
      </button>
    </form>
  )
}

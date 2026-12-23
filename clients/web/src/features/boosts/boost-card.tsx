import { useQueryClient } from '@tanstack/react-query'
import { useEffect, useRef, useState, type ReactNode } from 'react'
import { Dialog } from '../../components/dialog'
import { FormError } from '../../components/form'
import { ApiError } from '../../lib/api'
import { formatCount, longDate, money } from '../../lib/format'
import { formatMoney } from '../../lib/money'
import { useCheckout } from '../billing/api'
import { AdPreviews } from './ad-preview'
import { studioBoostKey, useStudioBoost, useStudioBoostAction } from './api'
import { BoostCopyForm } from './copy-editor'
import { boostStatusLabel, eligibilityText, endReasonText, pauseReasonText } from './labels'
import { BoostResults } from './results'
import type { Boost, BoostPackage, StudioBoost } from './schemas'

const price = (cents: number, currency: string) => formatMoney(cents, currency.toUpperCase(), 'en-US', { trimZeroFraction: true })

const secondaryButton =
  'rounded-lg border border-slate-300 bg-white px-4 py-2 text-sm font-semibold text-slate-700 hover:bg-slate-50 aria-disabled:opacity-60'
const primaryButton =
  'rounded-lg bg-brand-700 px-4 py-2 text-sm font-semibold text-white hover:bg-brand-800 aria-disabled:opacity-60'

/**
 * The paid Boost card on a Studio listing page: Product Exit advertises the
 * listing on Facebook and Instagram from its own accounts. Buy a package, check
 * and approve the ad, then follow its results.
 */
export function ListingBoostCard({ productId }: { productId: string }) {
  const card = useStudioBoost(productId)
  // After an action removes the button that had focus, focus moves here.
  const statusRef = useRef<HTMLHeadingElement>(null)
  const [notice, setNotice] = useState('')
  const [moves, setMoves] = useState(0)
  useEffect(() => {
    // After the render (and after a closing dialog hands focus back to a
    // trigger that no longer exists), so the heading keeps it.
    if (moves > 0) statusRef.current?.focus()
  }, [moves])
  if (card.isPending) return null
  if (card.isLoadingError) {
    return (
      <Shell>
        <p role="alert" className="mt-3 text-sm text-red-700">{card.error.message}</p>
      </Shell>
    )
  }
  const { current, history, packages, eligibility } = card.data
  // Nothing to show for a listing that never could be boosted and never was.
  if (!current && history.length === 0 && (eligibility.detail === 'no_listing' || eligibility.detail === 'disabled')) return null

  const moved = (message: string) => {
    setNotice(message)
    setMoves((n) => n + 1)
  }

  return (
    <Shell>
      <h3 ref={statusRef} tabIndex={-1} className="mt-4 text-lg font-bold focus:outline-2 focus:outline-offset-2 focus:outline-brand-600">
        {current ? `Boost: ${boostStatusLabel(current.status)}` : 'Not boosted'}
      </h3>
      {notice && <p role="status" className="mt-1 text-[15px] font-semibold text-brand-700">{notice}</p>}
      {current ? (
        <CurrentBoost key={current.id} productId={productId} boost={current} onMoved={moved} />
      ) : (
        <Packages productId={productId} card={card.data} packages={packages} />
      )}
      {history.length > 0 && <History boosts={history} />}
    </Shell>
  )
}

function Shell({ children }: { children: ReactNode }) {
  return (
    <section aria-labelledby="ad-boost-heading" className="rounded-2xl border border-slate-200 bg-white p-7">
      <h2 id="ad-boost-heading" className="text-xl font-bold tracking-tight">Boost on Facebook and Instagram</h2>
      <p className="mt-1 text-[15px] text-slate-600">
        Product Exit advertises your listing from its own Facebook and Instagram accounts, marked "Featured on Product Exit", and
        sends the clicks to your listing page. You approve the ad before it runs.
      </p>
      {children}
    </section>
  )
}

function Packages({ productId, card, packages }: { productId: string; card: StudioBoost; packages: BoostPackage[] }) {
  const checkout = useCheckout()
  const queryClient = useQueryClient()
  const { eligibility } = card
  const blocked = !eligibility.eligible
  const reasonId = `boost-ineligible-${productId}`
  return (
    <div className="mt-3">
      <ul className="list-disc space-y-1 pl-5 text-[15px] text-slate-700">
        <li>An ad made from your public listing, in three formats for feeds, stories and the right column.</li>
        <li>Product Exit reviews the ad, builds the campaign and runs it for the days you buy.</li>
        <li>Reach, clicks and spend in Studio, and a results email at the end.</li>
        <li>If the ad reaches fewer people than promised, part of the ad budget is refunded.</li>
      </ul>
      <p className="mt-3 text-sm text-slate-600">
        <strong className="font-semibold text-slate-800">Not promised:</strong> buyers, offers or a sale. A boost brings people to your listing; what they do there is up to them.
      </p>
      {blocked && (
        <p id={reasonId} className="mt-3 rounded-lg bg-amber-50 px-3 py-2 text-[15px] text-amber-900">{eligibilityText(eligibility)}</p>
      )}
      {packages.length > 0 && (
        <ul className="mt-4 space-y-3">
          {packages.map((p) => (
            <li key={p.productKey} className="rounded-xl border border-slate-200 p-4">
              <div className="flex items-baseline justify-between gap-3">
                <p className="font-semibold">{p.name}</p>
                <p className="font-mono font-semibold">{price(p.amountCents, p.currency)}</p>
              </div>
              {p.description && <p className="mt-1 text-sm text-slate-600">{p.description}</p>}
              <p className="mt-1 text-sm text-slate-700">
                {p.days} days · reaches at least {formatCount(p.minReach)} people · {price(p.mediaBudgetCents, p.currency)} of it spent on ads
              </p>
              <button
                type="button"
                aria-disabled={blocked || checkout.isPending || checkout.isSuccess || undefined}
                aria-describedby={blocked ? reasonId : undefined}
                onClick={() => {
                  if (blocked || checkout.isPending || checkout.isSuccess) return
                  checkout.mutate({ productKey: p.productKey, productId, returnPath: `/studio/listings/${productId}` }, {
                    onError: (err) => {
                      // The listing can't be boosted any more (boosted
                      // elsewhere, no longer public, boosts off): reload the
                      // card so it says why instead of offering packages.
                      if (err instanceof ApiError && err.code === 'BOOST_NOT_AVAILABLE') {
                        void queryClient.invalidateQueries({ queryKey: studioBoostKey(productId) })
                      }
                    },
                  })
                }}
                className={`mt-3 w-full ${primaryButton} aria-disabled:cursor-not-allowed`}
              >
                Boost for {p.days} days<span className="sr-only">, {price(p.amountCents, p.currency)}</span>
              </button>
            </li>
          ))}
        </ul>
      )}
      <div className="mt-2"><FormError error={checkout.error} /></div>
    </div>
  )
}

/** The boost in progress, by status. */
function CurrentBoost({ productId, boost, onMoved }: { productId: string; boost: Boost; onMoved: (notice: string) => void }) {
  const action = useStudioBoostAction(productId)
  const [editing, setEditing] = useState(false)
  const [confirmCancel, setConfirmCancel] = useState(false)
  // Cancelling the text form returns focus to the button that opened it.
  const editButton = useRef<HTMLButtonElement>(null)
  const refocusEdit = useRef(false)
  useEffect(() => {
    if (!editing && refocusEdit.current) {
      refocusEdit.current = false
      editButton.current?.focus()
    }
  }, [editing])
  const currency = boost.currency.toUpperCase()

  const approve = () => {
    if (action.isPending) return
    action.mutate({ kind: 'approve', creativeVersion: boost.creative.version }, { onSuccess: () => onMoved('You approved the ad.') })
  }

  const review = (
    <>
      {!editing && <AdPreviews previewUrls={boost.previewUrls} copy={boost.creative.copy} narrow />}
      {editing ? (
        <BoostCopyForm
          copy={boost.creative.copy}
          pending={action.isPending}
          error={action.error}
          submitLabel="Save text"
          onCancel={() => {
            action.reset()
            refocusEdit.current = true
            setEditing(false)
          }}
          onSubmit={(input) =>
            action.mutate({ kind: 'copy', ...input }, {
              onSuccess: () => {
                setEditing(false)
                onMoved('Ad text saved. Product Exit reviews it again before it runs.')
              },
            })}
        />
      ) : (
        <div className="mt-4 flex flex-wrap gap-2">
          {boost.canApprove && (
            <button type="button" onClick={approve} aria-disabled={action.isPending || undefined} className={primaryButton}>
              {action.isPending ? 'Approving…' : 'Approve'}
            </button>
          )}
          {boost.canEdit && (
            <button
              ref={editButton}
              type="button"
              onClick={() => {
                action.reset()
                setEditing(true)
              }}
              className={secondaryButton}
            >
              Edit text
            </button>
          )}
        </div>
      )}
      {!editing && <div className="mt-2"><FormError error={action.error} /></div>}
    </>
  )

  let body: ReactNode
  switch (boost.status) {
    case 'pending_approval':
      body = (
        <>
          <p className="mt-1 text-[15px] text-slate-700">
            {boost.canApprove
              ? boost.creative.editedBy === 'staff'
                ? 'Product Exit edited the ad text. Check it, then approve it or change it.'
                : 'Check the ad below, then approve it. Product Exit reviews it too before it runs.'
              : boost.staffApprovedAt
                ? 'Both sides have approved the ad.'
                : "You approved the ad. Product Exit is reviewing it, and we'll email you when it's ready to run."}
          </p>
          {review}
        </>
      )
      break
    case 'changes_requested':
      body = (
        <>
          <ReviewNote note={boost.reviewNote} />
          <p className="mt-2 text-[15px] text-slate-700">Edit the text to send the ad back for review.</p>
          {review}
        </>
      )
      break
    case 'approved':
      body = (
        <p className="mt-1 text-[15px] text-slate-700">
          You and Product Exit approved the ad. We're setting up the campaign now; it usually starts within one business day, and we'll email you when it does.
        </p>
      )
      break
    case 'scheduled':
      body = (
        <p className="mt-1 text-[15px] text-slate-700">
          {boost.startsAt ? `Starts ${longDate(boost.startsAt)}` : 'Starting soon'}
          {boost.endsAt && ` and runs until ${longDate(boost.endsAt)}`}.
        </p>
      )
      break
    case 'running':
      body = (
        <>
          <p className="mt-1 text-[15px] text-slate-700">
            {boost.startsAt && `Started ${longDate(boost.startsAt)}.`} {boost.endsAt && `Ends ${longDate(boost.endsAt)}.`}
          </p>
          <BoostResults boost={boost} />
        </>
      )
      break
    case 'paused':
      body = (
        <>
          <p role="status" className="mt-2 rounded-lg bg-amber-50 px-3 py-2 text-[15px] text-amber-900">{pauseReasonText(boost.pauseReason)}</p>
          {boost.pauseReason === 'mask_changed' && review}
          {boost.startsAt && <BoostResults boost={boost} />}
        </>
      )
      break
    case 'completed':
    case 'cancelled':
    case 'rejected':
    case 'needs_refund':
      // Finished boosts are listed in the history; the server never makes one current.
      body = <EndedSummary boost={boost} />
      break
    default: {
      const exhaustive: never = boost.status
      body = exhaustive
    }
  }

  return (
    <div>
      <p className="text-sm text-slate-500">
        {boost.packageName} · {price(boost.priceCents, currency)}
      </p>
      {body}
      {boost.canCancel && !editing && (
        <div className="mt-5 border-t border-slate-100 pt-4">
          <button type="button" onClick={() => setConfirmCancel(true)} className="text-sm font-semibold text-red-700 underline hover:text-red-800">
            Cancel boost
          </button>
        </div>
      )}
      {confirmCancel && (
        <Dialog title="Cancel this boost?" onClose={() => setConfirmCancel(false)}>
          <p className="text-[15px] text-slate-700">
            The ad won't run, and you'll get a full refund of {price(boost.priceCents, currency)} to the card you paid with. Product Exit
            issues it in Stripe; it usually reaches your account within 5 to 10 business days. This can't be undone, but you can buy a new boost later.
          </p>
          <FormError error={action.error} />
          <div className="mt-5 flex justify-end gap-2">
            <button type="button" onClick={() => setConfirmCancel(false)} className={secondaryButton}>Keep the boost</button>
            <button
              type="button"
              aria-disabled={action.isPending || undefined}
              onClick={() => {
                if (action.isPending) return
                action.mutate({ kind: 'cancel' }, {
                  onSuccess: () => {
                    setConfirmCancel(false)
                    onMoved(`Boost cancelled. A full refund of ${price(boost.priceCents, currency)} is on its way.`)
                  },
                })
              }}
              className="rounded-lg bg-red-700 px-4 py-2 text-sm font-semibold text-white hover:bg-red-800 aria-disabled:opacity-60"
            >
              {action.isPending ? 'Cancelling…' : 'Cancel boost'}
            </button>
          </div>
        </Dialog>
      )}
    </div>
  )
}

function ReviewNote({ note }: { note: string }) {
  if (!note) return null
  return (
    <div className="mt-2 rounded-lg border border-amber-200 bg-amber-50 p-3 text-[15px] text-amber-900">
      <p className="font-semibold">Product Exit's review:</p>
      <p className="mt-1 whitespace-pre-wrap">{note}</p>
    </div>
  )
}

/** The refund on a boost, if any: issued, flagged and on its way, or both (part issued). */
export function RefundLine({ boost }: { boost: Boost }) {
  const currency = boost.currency.toUpperCase()
  // refundCents is the total due; what Stripe hasn't refunded yet is still on its way.
  const owed = boost.refundFlaggedAt ? Math.max(boost.refundCents - boost.refundIssuedCents, 0) : 0
  if (boost.refundIssuedAt) {
    return (
      <p className="mt-1 text-sm text-slate-700">
        Refunded {money(boost.refundIssuedCents, currency)} on {longDate(boost.refundIssuedAt)}.
        {owed > 0 && ` A further ${money(owed, currency)} is being issued to the card you paid with.`}
      </p>
    )
  }
  if (boost.refundFlaggedAt && boost.refundCents > 0) {
    return <p className="mt-1 text-sm text-slate-700">A refund of {money(boost.refundCents, currency)} is being issued to the card you paid with.</p>
  }
  return null
}

/** A finished boost: why it ended, its results and any refund. */
function EndedSummary({ boost }: { boost: Boost }) {
  const ran = boost.startsAt !== null && boost.impressions > 0
  let summary: string
  switch (boost.status) {
    case 'completed':
      summary = boost.reach >= boost.minReach
        ? `Reached ${formatCount(boost.reach)} people, ${formatCount(boost.clicks)} clicks.`
        : `Reached ${formatCount(boost.reach)} of the ${formatCount(boost.minReach)} people promised, ${formatCount(boost.clicks)} clicks.`
      break
    case 'cancelled':
    case 'rejected':
    case 'needs_refund':
      summary = ran ? `Reached ${formatCount(boost.reach)} people, ${formatCount(boost.clicks)} clicks before it stopped.` : "The ad didn't run."
      break
    case 'pending_approval':
    case 'changes_requested':
    case 'approved':
    case 'scheduled':
    case 'running':
    case 'paused':
      summary = ''
      break
    default: {
      const exhaustive: never = boost.status
      summary = exhaustive
    }
  }
  return (
    <div>
      {boost.endReason && <p className="mt-1 text-sm text-slate-700">{endReasonText(boost.endReason)}</p>}
      {boost.status === 'rejected' && boost.reviewNote && <p className="mt-1 text-sm text-slate-700">Reason: {boost.reviewNote}</p>}
      {summary && <p className="mt-1 text-sm text-slate-700">{summary}</p>}
      <RefundLine boost={boost} />
    </div>
  )
}

function History({ boosts }: { boosts: Boost[] }) {
  return (
    <div className="mt-6 border-t border-slate-100 pt-4">
      <h3 className="font-semibold">Past boosts</h3>
      <ul className="mt-2 space-y-3">
        {boosts.map((b) => (
          <li key={b.id}>
            <details>
              <summary className="cursor-pointer text-[15px]">
                <span className="font-semibold">{b.packageName}</span> · {boostStatusLabel(b.status)} · {longDate(b.startsAt ?? b.createdAt)}
              </summary>
              <EndedSummary boost={b} />
              {b.startsAt && <BoostResults boost={b} />}
            </details>
          </li>
        ))}
      </ul>
    </div>
  )
}

import { useId, useRef, useState, type FormEvent } from 'react'
import { FormError } from '../../components/form'
import { formatCount, longDateTime } from '../../lib/format'
import {
  useCancelScheduledEmail,
  useScheduleEmail,
  useSetWeeklySchedule,
  useTestWeeklyEmail,
  useWeeklyEmails,
  type ScheduledEmail,
  type WeeklyEmail,
  type WeeklyEmailKind,
} from './weekly-emails-api'
import { hourLabel, localWeeklyTime } from './weekly-time'

const weekdays = ['Sunday', 'Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday', 'Saturday']
const field = 'mt-1 block rounded-lg border border-slate-300 bg-white px-3 py-2 text-slate-900 focus:border-brand-600 focus:ring-2 focus:ring-brand-100 focus:outline-none'
const primary = 'rounded-lg bg-ink px-4 py-2 font-semibold text-white hover:bg-ink-soft disabled:opacity-50 aria-disabled:opacity-50'
const outline = 'rounded-lg border border-slate-300 px-4 py-2 font-semibold hover:bg-slate-50 aria-disabled:opacity-50'

function kindName(kind: WeeklyEmailKind): string {
  switch (kind) {
    case 'weekly_digest':
      return 'Weekly digest'
    case 'listing_weekly_report':
      return 'Seller reports'
    default: {
      const exhaustive: never = kind
      return exhaustive
    }
  }
}

function ScheduleForm({ email }: { email: WeeklyEmail }) {
  const save = useSetWeeklySchedule(email.kind)
  const [enabled, setEnabled] = useState(email.enabled)
  const [weekday, setWeekday] = useState(email.weekday)
  const [hour, setHour] = useState(email.hour)
  const digest = email.kind === 'weekly_digest'
  const changed = enabled !== email.enabled || weekday !== email.weekday || hour !== email.hour

  const submit = (e: FormEvent) => {
    e.preventDefault()
    if (changed && !save.isPending) save.mutate({ enabled, weekday, hour })
  }

  return (
    <form onSubmit={submit} aria-label={`${kindName(email.kind)}: weekly time`} className="space-y-3">
      <h4 className="font-semibold">Every week</h4>
      <label className="flex items-center gap-2">
        <input type="checkbox" checked={enabled} onChange={(e) => setEnabled(e.target.checked)} className="size-4" />
        Send it every week
      </label>
      <div className="flex flex-wrap items-end gap-3">
        <label className="text-sm font-medium text-slate-700">
          Day
          <select value={weekday} disabled={!enabled} onChange={(e) => setWeekday(Number(e.target.value))} className={field}>
            {weekdays.map((name, day) => <option key={name} value={day}>{name}</option>)}
          </select>
        </label>
        <label className="text-sm font-medium text-slate-700">
          {digest ? 'Time (UTC)' : 'Time'}
          <select value={hour} disabled={!enabled} onChange={(e) => setHour(Number(e.target.value))} className={field}>
            {Array.from({ length: 24 }, (_, h) => <option key={h} value={h}>{hourLabel(h)}</option>)}
          </select>
        </label>
        <button type="submit" aria-disabled={!changed || save.isPending} className={primary}>
          {save.isPending ? 'Saving…' : 'Save'}
        </button>
      </div>
      {enabled && (
        <p className="text-sm text-slate-600">
          {digest ? `${localWeeklyTime(weekday, hour)} your time.` : 'In each seller’s own time zone. It can go out up to an hour later.'}
        </p>
      )}
      {digest && (!enabled || weekday !== 1) && (
        <p role="note" className="rounded-lg bg-amber-50 px-3 py-2 text-sm text-amber-900">
          The signup forms on the site tell visitors that the digest comes every Monday.
        </p>
      )}
      <FormError error={save.error} />
      {save.isSuccess && !changed && <p role="status" className="text-sm text-green-700">Saved</p>}
    </form>
  )
}

function SendOnceForm({ email }: { email: WeeklyEmail }) {
  const schedule = useScheduleEmail(email.kind)
  const [value, setValue] = useState('')

  const submit = (e: FormEvent) => {
    e.preventDefault()
    // A datetime-local value has no zone, so Date reads it as the reader's time.
    const at = new Date(value)
    if (schedule.isPending || Number.isNaN(at.getTime())) return
    schedule.mutate(at.toISOString(), { onSuccess: () => setValue('') })
  }

  return (
    <form onSubmit={submit} aria-label={`${kindName(email.kind)}: queue one`} className="space-y-3">
      <h4 className="font-semibold">Queue one</h4>
      <div className="flex flex-wrap items-end gap-3">
        <label className="text-sm font-medium text-slate-700">
          Date and time (your time)
          <input
            type="datetime-local"
            required
            value={value}
            onChange={(e) => {
              setValue(e.target.value)
              schedule.reset()
            }}
            className={field}
          />
        </label>
        <button type="submit" aria-disabled={schedule.isPending} className={primary}>
          {schedule.isPending ? 'Queuing…' : 'Queue'}
        </button>
      </div>
      <p className="text-sm text-slate-600">Built when it goes out, so it has that day’s figures. At most one a day.</p>
      <FormError error={schedule.error} />
      {schedule.data && <p role="status" className="text-sm text-green-700">Queued for {longDateTime(schedule.data.sendAt)}</p>}
    </form>
  )
}

function EmailCard({ email }: { email: WeeklyEmail }) {
  const test = useTestWeeklyEmail(email.kind)
  const heading = useId()
  const digest = email.kind === 'weekly_digest'
  const count = formatCount(email.recipients)
  return (
    <section aria-labelledby={heading} className="space-y-6 rounded-2xl border border-slate-200 bg-white p-6">
      <div>
        <h3 id={heading} className="text-lg font-bold">{kindName(email.kind)}</h3>
        <p className="mt-1 text-slate-600">
          {digest
            ? `New listings, recent sales and one guide. ${count} ${email.recipients === 1 ? 'person' : 'people'} would get it now. With nothing new, nothing is sent.`
            : `How each published listing did in the last 7 days. ${count} ${email.recipients === 1 ? 'report' : 'reports'} would go out now.`}
        </p>
      </div>
      <ScheduleForm email={email} />
      <SendOnceForm email={email} />
      <div className="space-y-2">
        <button
          type="button"
          aria-disabled={test.isPending}
          aria-label={`Send me a test of ${digest ? 'the weekly digest' : 'a seller report'}`}
          onClick={() => {
            if (!test.isPending) test.mutate()
          }}
          className={outline}
        >
          {test.isPending ? 'Sending…' : 'Send me a test'}
        </button>
        <FormError error={test.error} />
        {test.data && (
          <p role="status" className="text-sm text-green-700">
            Test sent to {test.data.sentTo}
            {test.data.sample && (digest ? '. Nothing is new right now, so it has sample data' : '. No listing is published, so it has sample data')}.
          </p>
        )}
      </div>
    </section>
  )
}

function statusLabel(send: ScheduledEmail): string {
  switch (send.status) {
    case 'scheduled':
      return 'Queued'
    case 'sent':
      return send.recipients === 0 ? 'Nothing sent' : `Sent, ${formatCount(send.recipients)} ${send.recipients === 1 ? 'email' : 'emails'}`
    case 'missed':
      return 'Missed'
    case 'cancelled':
      return 'Cancelled'
    default: {
      const exhaustive: never = send.status
      return exhaustive
    }
  }
}

function Sends({ sends }: { sends: ScheduledEmail[] }) {
  const cancel = useCancelScheduledEmail()
  const heading = useRef<HTMLHeadingElement>(null)
  return (
    <section aria-labelledby="queued-sends" className="mt-8">
      <h3 id="queued-sends" ref={heading} tabIndex={-1} className="text-xl font-semibold focus:outline-none">Queued and recent</h3>
      <div className="mt-2"><FormError error={cancel.error} /></div>
      {cancel.isSuccess && <p role="status" className="mt-2 text-sm text-green-700">Cancelled</p>}
      {sends.length === 0 ? (
        <p className="mt-3 text-slate-600">Nothing queued.</p>
      ) : (
        <div className="relative mt-3 overflow-x-auto rounded-xl border border-slate-200 bg-white">
          <table className="w-full text-left text-[15px]">
            <thead className="bg-slate-50 text-sm text-slate-600">
              <tr>
                <th scope="col" className="px-4 py-3">Email</th>
                <th scope="col" className="px-4 py-3">Time</th>
                <th scope="col" className="px-4 py-3">Status</th>
                <th scope="col" className="px-4 py-3"><span className="sr-only">Actions</span></th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-100">
              {sends.map((s) => (
                <tr key={s.id}>
                  <th scope="row" className="px-4 py-3 font-medium">{kindName(s.kind)}</th>
                  <td className="px-4 py-3 whitespace-nowrap">{longDateTime(s.sendAt)}</td>
                  <td className="px-4 py-3">
                    {statusLabel(s)}
                    {s.note && <span className="block text-sm text-slate-600">{s.note}</span>}
                  </td>
                  <td className="px-4 py-3 text-right">
                    {s.status === 'scheduled' && (
                      <button
                        type="button"
                        aria-disabled={cancel.isPending}
                        aria-label={`Cancel the ${kindName(s.kind)} for ${longDateTime(s.sendAt)}`}
                        onClick={() => {
                          // The button goes away, so focus moves to the heading above.
                          if (!cancel.isPending) cancel.mutate(s.id, { onSuccess: () => heading.current?.focus() })
                        }}
                        className="rounded-lg border border-slate-300 px-3 py-1.5 text-sm font-semibold hover:bg-slate-50 aria-disabled:opacity-50"
                      >
                        Cancel
                      </button>
                    )}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </section>
  )
}

/** Admin: the weekly times of both emails, one-off sends, and tests to yourself. */
export function WeeklyEmailsPanel() {
  const query = useWeeklyEmails()
  if (query.isPending) return <p className="mt-6 text-slate-500" aria-busy="true">Loading…</p>
  if (query.isLoadingError) return <div className="mt-6"><FormError error={query.error} /></div>
  return (
    <>
      <div className="mt-6 grid gap-4 lg:grid-cols-2">
        {query.data.emails.map((email) => <EmailCard key={email.kind} email={email} />)}
      </div>
      <Sends sends={query.data.sends} />
    </>
  )
}

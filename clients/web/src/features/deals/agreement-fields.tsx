import { useId, useState, type FormEvent } from 'react'
import { shortDate } from '../../lib/format'
import { useSetAgreementField } from './api'
import type { AgreementBlank, AgreementField, Deal } from './schemas'

function canFill(field: AgreementField, role: Deal['viewerRole']): boolean {
  switch (field.filler) {
    case 'either':
      return role === 'buyer' || role === 'seller'
    case 'buyer':
    case 'seller':
      return field.filler === role
    default: {
      const exhaustive: never = field.filler
      return exhaustive
    }
  }
}

function fillerText(field: AgreementField): string {
  switch (field.filler) {
    case 'either':
      return 'Either side can fill this in'
    case 'buyer':
      return 'The buyer fills this in'
    case 'seller':
      return 'The seller fills this in'
    default: {
      const exhaustive: never = field.filler
      return exhaustive
    }
  }
}

/** The facts the agreement templates leave blank, filled in by the parties before anyone signs. */
export function AgreementFieldsPanel({ deal }: { deal: Deal }) {
  if (deal.agreementFields.length === 0) return null
  return (
    <div className="mt-4 rounded-xl border border-slate-200 bg-slate-50 p-4">
      <h3 className="font-semibold">Details for the agreements</h3>
      <p className="mt-1 text-sm text-slate-600">
        The agreements leave these facts blank. What each side types appears in every agreement that has it, and both
        of you can see who entered it. A detail can change until someone signs an agreement that uses it.
      </p>
      <ul className="mt-3 space-y-4">
        {deal.agreementFields.map((f) => (
          <FieldRow key={f.key} deal={deal} field={f} />
        ))}
      </ul>
    </div>
  )
}

function FieldRow({ deal, field }: { deal: Deal; field: AgreementField }) {
  const id = useId()
  const save = useSetAgreementField(deal.id)
  const [value, setValue] = useState(field.value)
  const [editing, setEditing] = useState(false)
  const editable = !field.locked && canFill(field, deal.viewerRole) &&
    (deal.status === 'loi' || deal.status === 'due_diligence' || deal.status === 'awaiting_signatures')
  const who = field.enteredByRole === null
    ? null
    : field.enteredByRole === deal.viewerRole
      ? 'you'
      : (field.enteredByName ?? `the ${field.enteredByRole}`)

  function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    save.mutate({ key: field.key, value }, { onSuccess: () => setEditing(false) })
  }

  return (
    <li>
      <p className="text-sm font-medium" id={`${id}-label`}>{field.label}</p>
      {field.value && !editing ? (
        <p className="whitespace-pre-wrap text-sm text-slate-800">{field.value}</p>
      ) : !editing ? (
        <p className="text-sm text-orange-800">Not filled in yet. {fillerText(field)}.</p>
      ) : null}
      {field.value && who && !editing && (
        <p className="text-xs text-slate-500">
          Entered by {who}{field.updatedAt ? ` · ${shortDate(field.updatedAt)}` : ''}
          {field.locked ? ' · locked by a signature' : ''}
        </p>
      )}
      {editable && !editing && (
        <button type="button" onClick={() => { setValue(field.value); setEditing(true) }}
          className="mt-1 text-sm font-semibold text-ink underline">
          {field.value ? 'Change' : 'Fill in'}
        </button>
      )}
      {editable && editing && (
        <form onSubmit={submit} className="mt-1 space-y-2" aria-labelledby={`${id}-label`}>
          {field.multiline ? (
            <textarea value={value} onChange={(e) => setValue(e.target.value)} rows={3} maxLength={300}
              aria-labelledby={`${id}-label`}
              className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm" />
          ) : (
            <input value={value} onChange={(e) => setValue(e.target.value)} maxLength={200}
              aria-labelledby={`${id}-label`}
              className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm" />
          )}
          <div className="flex gap-2">
            <button type="submit" disabled={save.isPending}
              className="rounded-lg bg-ink px-3 py-1.5 text-sm font-semibold text-white hover:bg-ink-soft disabled:opacity-60">
              Save
            </button>
            <button type="button" onClick={() => setEditing(false)} className="px-3 py-1.5 text-sm text-slate-600">
              Cancel
            </button>
          </div>
          {save.error && <p role="alert" className="text-sm text-red-700">{save.error.message}</p>}
        </form>
      )}
    </li>
  )
}

/** What is still blank in one agreement and who can fill it. */
export function BlanksNote({ blanks, blocking }: { blanks: AgreementBlank[]; blocking: boolean }) {
  if (blanks.length === 0) return null
  const party = blanks.filter((b) => b.class === 'party')
  const counsel = blanks.filter((b) => b.class === 'counsel')
  return (
    <div className="space-y-1 text-sm text-orange-800">
      <p>
        {blocking
          ? "This agreement still has blanks in square brackets, so it can't be signed yet."
          : 'This is a template draft. Text in square brackets is not filled in. Have a lawyer review it before you sign.'}
      </p>
      {party.length > 0 && (
        <p>{party.length === 1 ? '1 blank is' : `${party.length} blanks are`} for you and the other side to fill in above.</p>
      )}
      {counsel.length > 0 && (
        <p>
          {counsel.length === 1 ? '1 point needs' : `${counsel.length} points need`} wording from a lawyer, which the
          parties can't fill in here. Contact Product Exit.
        </p>
      )}
    </div>
  )
}

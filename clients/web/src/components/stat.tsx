/** A Studio summary tile: a label over a big number. Use inside a <dl>. */
export function Stat({ label, value }: { label: string; value: string | number }) {
  return (
    <div className="rounded-2xl border border-slate-200 bg-white px-6 py-5">
      <dt className="text-sm text-slate-500">{label}</dt>
      <dd className="mt-1 font-mono text-3xl">{value}</dd>
    </div>
  )
}

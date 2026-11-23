import { useId } from 'react'

/** The typed name recorded as a signature on the handover contract. */
export function SignatureName({ value, onChange }: { value: string; onChange: (name: string) => void }) {
  const id = useId()
  return (
    <div>
      <label htmlFor={id} className="text-sm font-medium text-slate-700">Type your full name to sign</label>
      <input
        id={id}
        value={value}
        maxLength={120}
        autoComplete="name"
        onChange={(e) => onChange(e.target.value)}
        className="mt-1 w-full rounded-lg border border-slate-300 bg-white px-3 py-2 text-[15px] focus:border-brand-600 focus:ring-2 focus:ring-brand-100 focus:outline-none"
      />
    </div>
  )
}

export function signatureReady(name: string): boolean {
  return name.trim().length >= 2
}

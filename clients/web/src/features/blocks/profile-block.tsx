import { useEffect, useRef, useState } from 'react'
import { useBlocks } from './api'
import { BlockButton } from './block-button'

/** Block or Unblock on someone's public profile, for signed-in visitors. */
export function ProfileBlock({ person }: { person: { id: string; name: string } }) {
  const blocks = useBlocks()
  const [retried, setRetried] = useState(false)
  const wrapper = useRef<HTMLDivElement>(null)
  const loaded = blocks.data !== undefined

  // Try again had focus and is gone, so the button it brought back takes it.
  useEffect(() => {
    if (retried && loaded) wrapper.current?.querySelector('button')?.focus()
  }, [retried, loaded])

  if (blocks.data) {
    return (
      <div ref={wrapper}>
        <BlockButton person={person} blocked={blocks.data.some((b) => b.userId === person.id)} />
      </div>
    )
  }
  if (!blocks.isError) return null
  return (
    <div className="text-sm">
      <p role="alert" className="text-red-700">We couldn't check whether you blocked this person.</p>
      <button
        type="button"
        aria-disabled={blocks.isFetching || undefined}
        onClick={() => {
          if (blocks.isFetching) return
          setRetried(true)
          void blocks.refetch()
        }}
        className="mt-1 font-semibold text-brand-700 hover:underline aria-disabled:opacity-60"
      >
        Try again
      </button>
    </div>
  )
}

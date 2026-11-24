import { useEffect, useRef, useState } from 'react'
import { Link, Navigate, useSearchParams } from 'react-router'
import { useGitHubCallback } from '../features/github/api'
import { githubReturnKey } from '../features/github/repo-transfer'

/** GitHub sends people here after installing the app or signing in. */
export function GitHubCallbackPage() {
  // Read the values once, then take them out of the address bar.
  const [params] = useSearchParams()
  const [input] = useState(() => ({
    code: params.get('code') ?? '',
    state: params.get('state') ?? '',
    installationId: Number(params.get('installation_id')) || undefined,
  }))
  const callback = useGitHubCallback()
  const started = useRef(false)

  useEffect(() => {
    window.history.replaceState(window.history.state, '', window.location.pathname)
  }, [])

  // The code is single-use, so send it once (StrictMode runs effects twice in dev).
  useEffect(() => {
    if (!input.code || !input.state || started.current) return
    started.current = true
    callback.mutate(input)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  if (callback.data) {
    const back = sessionStorage.getItem(githubReturnKey)
    if (callback.data.purpose === 'install' && callback.data.productId) {
      return <Navigate to={`/studio/listings/${callback.data.productId}`} replace />
    }
    sessionStorage.removeItem(githubReturnKey)
    return <Navigate to={back && back.startsWith('/') ? back : '/profile'} replace />
  }
  const missing = !input.code || !input.state

  return (
    <div className="mx-auto max-w-md px-6 py-16">
      <h1 className="text-3xl font-bold">Connecting GitHub</h1>
      {missing || callback.error ? (
        <div className="mt-6 space-y-3">
          <p role="alert" className="rounded-md bg-red-50 px-3 py-2 text-sm text-red-700">
            {callback.error?.message ?? 'GitHub did not send what we need. Start again from Product Exit.'}
          </p>
          <Link to="/studio" className="font-semibold text-brand-700">Back to the Studio</Link>
        </div>
      ) : (
        <p role="status" className="mt-6 text-slate-600">One moment…</p>
      )}
    </div>
  )
}

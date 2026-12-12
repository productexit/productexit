import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import { describe, expect, it } from 'vitest'
import { renderApp } from '../../test/render'
import { signedIn, testSession } from '../../test/mocks/handlers'
import { server } from '../../test/mocks/server'
import { useAuth } from './auth-context'
import { AuthProvider } from './auth-provider'

function Status() {
  const auth = useAuth()
  return <p>{auth.status === 'authenticated' ? auth.user.email : auth.status}</p>
}

/** Posts what another tab would, using the epoch this browser is on. */
function fromAnotherTab(message: { type: 'signed-in' | 'signed-out' | 'refreshed'; session?: typeof testSession }) {
  const epoch = (Number(localStorage.getItem('pe-auth-epoch')) || 0) + (message.type === 'refreshed' ? 0 : 1)
  localStorage.setItem('pe-auth-epoch', String(epoch))
  const channel = new BroadcastChannel('pe-auth')
  channel.postMessage({ ...message, epoch })
  channel.close()
}

describe('AuthProvider across tabs', () => {
  it('follows a sign-out and a sign-in made in another tab', async () => {
    server.use(signedIn)
    render(
      <QueryClientProvider client={new QueryClient()}>
        <AuthProvider>
          <Status />
        </AuthProvider>
      </QueryClientProvider>,
    )
    await screen.findByText(testSession.user.email)

    fromAnotherTab({ type: 'signed-out' })
    await screen.findByText('anonymous')

    fromAnotherTab({ type: 'refreshed', session: testSession })
    await new Promise((resolve) => setTimeout(resolve, 50))
    expect(screen.getByText('anonymous')).toBeInTheDocument()

    fromAnotherTab({ type: 'signed-in', session: testSession })
    await waitFor(() => expect(screen.getByText(testSession.user.email)).toBeInTheDocument())
  })
})

describe('AuthProvider when the session check fails', () => {
  /** Refreshes fail with a 502 until `recover` is called. */
  function outage(after: typeof signedIn) {
    server.use(http.post('*/api/v1/auth/refresh', () => new HttpResponse('Bad Gateway', { status: 502 })))
    return { recover: () => server.use(after) }
  }
  const noSession = http.post('*/api/v1/auth/refresh', () =>
    HttpResponse.json({ error: { code: 'UNAUTHORIZED', message: 'No session.' } }, { status: 401 }),
  )

  it.each(['/account/security', '/studio'])('offers a retry on %s instead of sending a signed-in person to log in', async (path) => {
    const { recover } = outage(signedIn)
    renderApp(path)
    const retry = await screen.findByRole('button', { name: 'Try again' }, { timeout: 3000 })
    expect(screen.queryByRole('heading', { name: 'Log in' })).not.toBeInTheDocument()

    const user = userEvent.setup()
    await user.click(retry)
    expect(await screen.findByText(/still can’t/i, {}, { timeout: 3000 })).toBeInTheDocument()
    expect(retry).toHaveFocus()

    recover()
    await user.click(retry)
    await waitFor(() => expect(retry).not.toBeInTheDocument())
    expect(screen.queryByRole('heading', { name: 'Log in' })).not.toBeInTheDocument()
    await waitFor(() => expect(document.getElementById('main-content')).toHaveFocus())
  })

  it('signs the person back in by itself once the API answers', async () => {
    const { recover } = outage(signedIn)
    renderApp('/account/security')
    const retry = await screen.findByRole('button', { name: 'Try again' }, { timeout: 3000 })
    recover()
    await waitFor(() => expect(retry).not.toBeInTheDocument(), { timeout: 4000 })
    expect(screen.queryByRole('heading', { name: 'Log in' })).not.toBeInTheDocument()
  })

  it('goes to log in once the API says there is no session', async () => {
    const { recover } = outage(noSession)
    renderApp('/account/security')
    const retry = await screen.findByRole('button', { name: 'Try again' }, { timeout: 3000 })
    recover()
    await userEvent.setup().click(retry)
    expect(await screen.findByRole('heading', { name: 'Log in' })).toBeInTheDocument()
  })

  it('still shows public pages', async () => {
    outage(signedIn)
    renderApp('/')
    expect((await screen.findAllByText('ShipLog', {}, { timeout: 3000 })).length).toBeGreaterThan(0)
  })
})

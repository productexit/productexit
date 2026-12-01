import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen, waitFor } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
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

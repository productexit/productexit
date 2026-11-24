import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import { describe, expect, it } from 'vitest'
import { deal, dealId, listingDetail, listingId, productId, studioProduct } from '../../test/mocks/fixtures'
import { signedIn } from '../../test/mocks/handlers'
import { server } from '../../test/mocks/server'
import { renderApp } from '../../test/render'

const code = {
  verified: true,
  languages: [{ name: 'Go', shareBps: 6000 }, { name: 'TypeScript', shareBps: 4000 }],
  commits30d: 41, commits90d: 188, lastCommitAt: '2026-11-20T08:00:00Z', contributors: 3, repoAgeMonths: 22,
  openIssues: 4, approxLines: 52_000, ciConfigured: true, repoNames: [], syncedAt: '2026-11-23T00:00:00Z',
}

const repoItem = (confirmed: boolean) => ({
  id: '50000000-0000-4000-8000-0000000000aa', kind: 'github_repo', code: 'GH', title: 'GitHub repository', detail: 'Source code',
  sentAt: '2026-11-20T00:00:00Z', sellerNote: '', confirmedAt: confirmed ? '2026-11-21T00:00:00Z' : null,
})

describe('GitHub code card', () => {
  it('shows verified stats without repository names', async () => {
    const base = listingDetail()
    server.use(http.get('*/api/v1/listings/:id', () => HttpResponse.json({ listing: { ...base, tech: { ...base.tech, code } } })))
    renderApp(`/listings/${listingId}`)
    const card = (await screen.findByRole('heading', { name: 'Code' })).closest('section')!
    expect(within(card).getByText('Verified via GitHub')).toBeInTheDocument()
    expect(within(card).getByText('188')).toBeInTheDocument()
    expect(within(card).getByText('~52,000')).toBeInTheDocument()
    expect(within(card).getByText('Go 60% · TypeScript 40%')).toBeInTheDocument()
  })

  it('is absent when no repository is linked', async () => {
    renderApp(`/listings/${listingId}`)
    await screen.findByRole('heading', { level: 1, name: 'ShipLog' })
    expect(screen.queryByRole('heading', { name: 'Code' })).not.toBeInTheDocument()
  })
})

describe('GitHub repository transfer', () => {
  it('asks the buyer to link GitHub, then checks the transfer', async () => {
    let linked = false
    const checks: string[] = []
    server.use(
      signedIn,
      http.get('*/api/v1/deals/:id', () => HttpResponse.json({ deal: deal({ items: [repoItem(false)] }) })),
      http.get('*/api/v1/me/github', () =>
        HttpResponse.json({ configured: true, identity: linked ? { login: 'buyer-gh', linkedAt: '2026-11-22T00:00:00Z' } : null })),
      http.post('*/api/v1/deals/:id/items/:itemId/github-check', ({ params }) => {
        checks.push(String(params.itemId))
        return HttpResponse.json({ error: { code: 'CONFLICT', message: 'Not yet: seller/app isn\'t owned by @buyer-gh.' } }, { status: 409 })
      }),
    )
    renderApp(`/deals/${dealId}`)
    const user = userEvent.setup()
    expect(await screen.findByRole('button', { name: 'Link GitHub to check' })).toBeInTheDocument()

    linked = true
    renderApp(`/deals/${dealId}`)
    const checkButtons = await screen.findAllByRole('button', { name: 'Check transfer' })
    await user.click(checkButtons[0]!)
    await waitFor(() => expect(checks).toEqual(['50000000-0000-4000-8000-0000000000aa']))
    expect(await screen.findByText(/isn't owned by @buyer-gh/)).toBeInTheDocument()
  })

  it('shows the verified event in the activity', async () => {
    server.use(
      signedIn,
      http.get('*/api/v1/deals/:id', () =>
        HttpResponse.json({
          deal: deal({
            items: [repoItem(true)],
            activity: [{ id: 'e-9', type: 'event', kind: 'repo_transfer_verified', actorName: 'Marcus R.', body: '', data: { title: 'GitHub repository' }, createdAt: '2026-11-22T09:00:00Z' }],
          }),
        })),
    )
    renderApp(`/deals/${dealId}`)
    expect(await screen.findByText('GitHub repository transfer verified through GitHub for Marcus R.')).toBeInTheDocument()
  })
})

describe('GitHub card in the Studio', () => {
  it('links an available repository and offers the languages as tech stack', async () => {
    const linked: unknown[] = []
    const repo = { repoId: 77, installationId: 5, fullName: 'seller-co/app', private: true, linked: false }
    server.use(
      signedIn,
      http.get('*/api/v1/studio/products/:id', () => HttpResponse.json({ product: studioProduct({ techStack: ['Go'] }) })),
      http.get('*/api/v1/studio/products/:id/github', () =>
        HttpResponse.json({
          configured: true, installations: [{ id: 5, accountLogin: 'seller-co', accountType: 'Organization' }],
          available: [repo], repos: [], suggestedTechStack: ['Go', 'TypeScript'],
        })),
      http.post('*/api/v1/studio/products/:id/github/repos', async ({ request }) => {
        linked.push(await request.json())
        return HttpResponse.json({ configured: true, installations: [], available: [], repos: [], suggestedTechStack: [] })
      }),
    )
    renderApp(`/studio/listings/${productId}`)
    const user = userEvent.setup()
    expect(await screen.findByRole('button', { name: 'Add to tech stack' })).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: 'Link seller-co/app' }))
    await waitFor(() => expect(linked).toEqual([{ installationId: 5, repoId: 77 }]))
  })
})

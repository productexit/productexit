import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import { describe, expect, it, vi } from 'vitest'
import { listingDetail, listingId, noTrack } from '../test/mocks/fixtures'
import { paidBackgroundCheck, signedIn, testSession, testUser } from '../test/mocks/handlers'
import { server } from '../test/mocks/server'
import { renderApp } from '../test/render'

const clearUser = {
  ...testUser,
  firstName: 'Ada',
  lastName: 'Lovelace',
  displayName: 'Ada Lovelace',
  backgroundCheckStatus: 'clear',
}

describe('profile', () => {
  it('opens profile setup after signup', async () => {
    server.use(http.post('*/api/v1/auth/signup', () => HttpResponse.json(testSession, { status: 201 })))
    renderApp('/signup')
    const user = userEvent.setup()
    await user.type(await screen.findByLabelText('Display name'), 'Ada Lovelace')
    await user.type(screen.getByLabelText('Email'), 'ada@example.com')
    await user.type(screen.getByLabelText('Password'), 'correct-horse-battery')
    await user.selectOptions(screen.getByLabelText('Country of residence'), 'US')
    await user.click(screen.getByRole('checkbox', { name: /18 years old/ }))
    await user.click(screen.getByRole('checkbox', { name: /I agree to the/ }))
    await user.click(await screen.findByRole('button', { name: 'Create account' }))

    expect(await screen.findByRole('heading', { name: 'Set up your profile' })).toBeInTheDocument()
    expect(screen.getByLabelText('First name')).toBeInTheDocument()
    expect(screen.getByLabelText('Last name')).toBeInTheDocument()
    expect(screen.getByLabelText('Email')).toHaveValue('seller@example.com')
    expect(screen.getByLabelText('About me')).toBeInTheDocument()
    expect(screen.getByText(/People trust a real photo of you/)).toBeInTheDocument()
    expect(await screen.findByRole('button', { name: 'Start Background Check' })).toBeInTheDocument()
  })

  it('saves name, bio, and qualifications', async () => {
    const bodies: unknown[] = []
    server.use(
      signedIn,
      http.patch('*/api/v1/me', async ({ request }) => {
        const body = await request.json()
        bodies.push(body)
        return HttpResponse.json({ user: { ...testUser, ...(body as object), displayName: 'Ada Lovelace' } })
      }),
    )
    renderApp('/profile')
    const user = userEvent.setup()
    await user.type(await screen.findByLabelText('First name'), 'Ada')
    await user.type(screen.getByLabelText('Last name'), 'Lovelace')
    await user.type(screen.getByLabelText('About me'), 'I build compilers.')
    await user.type(screen.getByLabelText('Add a qualification'), 'Mathematics')
    await user.click(screen.getByRole('button', { name: 'Add' }))
    await user.click(screen.getByRole('button', { name: 'Save profile' }))

    await waitFor(() =>
      expect(bodies[0]).toEqual({
        firstName: 'Ada',
        lastName: 'Lovelace',
        email: 'seller@example.com',
        about: 'I build compilers.',
        expertise: ['Mathematics'],
      }),
    )
    expect(await screen.findByText('Profile saved.')).toBeInTheDocument()
  })

  it('starts the sell-ready checklist with nothing done', async () => {
    server.use(signedIn)
    renderApp('/profile')
    expect(await screen.findByRole('heading', { name: 'Get ready to sell' })).toBeInTheDocument()
    expect(screen.getByRole('progressbar', { name: 'Profile completeness' })).toHaveAttribute('aria-valuenow', '0')
    expect(await screen.findByText('0 / 6 done')).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'Go to step: Add a photo of your face' })).toHaveAttribute('href', '#profile-photo')
  })

  it('hides background checks until Checkr is set up', async () => {
    server.use(
      signedIn,
      http.get('*/api/v1/settings', () =>
        HttpResponse.json({ successFeeBps: 500, auctionDurationsDays: [7], loiThresholdCents: 5_000_000, loiThresholds: { USD: 5_000_000, EUR: 4_629_629, AUD: 7_638_888, CAD: 6_944_444, GBP: 0 }, earlyAccessHours: 48, freeSavedSearchLimit: 3, freeWatchlistLimit: 25, supportedCurrencies: ['USD'], fxRatesAsOf: '', waitlistMode: false, turnstileSiteKey: '', escrowFeePayer: 'buyer', publishRequiresKyc: false, listingReviewMode: 'off', backgroundChecks: false }),
      ),
    )
    renderApp('/profile')
    expect(await screen.findByRole('heading', { name: 'Identity verification' })).toBeInTheDocument()
    await waitFor(() => expect(screen.getByText('0 / 5 done')).toBeInTheDocument())
    expect(screen.queryByRole('heading', { name: /Background check/ })).not.toBeInTheDocument()
    expect(screen.queryByRole('link', { name: 'Go to step: Pass a background check' })).not.toBeInTheDocument()
  })

  it('checks off steps from the saved profile', async () => {
    const complete = {
      ...clearUser,
      avatarUrl: '/api/v1/avatars/x?v=1',
      about: 'a'.repeat(150),
      expertise: ['Go', 'React', 'Postgres'],
      kycStatus: 'verified',
    }
    server.use(signedIn, http.get('*/api/v1/me', () => HttpResponse.json({ user: complete })))
    renderApp('/profile')
    expect(await screen.findByText('6 / 6 done')).toBeInTheDocument()
    expect(screen.getByText(/Your profile is complete/)).toBeInTheDocument()
    expect(screen.queryByRole('link', { name: /Go to step/ })).not.toBeInTheDocument()
  })

  it('ticks the name step after saving', async () => {
    server.use(
      signedIn,
      http.patch('*/api/v1/me', async ({ request }) => {
        const body = (await request.json()) as object
        return HttpResponse.json({ user: { ...testUser, ...body, displayName: 'Ada Lovelace' } })
      }),
    )
    renderApp('/profile')
    const user = userEvent.setup()
    await user.type(await screen.findByLabelText('First name'), 'Ada')
    await user.type(screen.getByLabelText('Last name'), 'Lovelace')
    expect(screen.getByText('0 / 6 done')).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: 'Save profile' }))
    expect(await screen.findByText('1 / 6 done')).toBeInTheDocument()
    expect(screen.getByText('(done)', { exact: false })).toBeInTheDocument()
  })

  it('shows a green check when Checkr reports a clear result', async () => {
    server.use(signedIn, http.get('*/api/v1/me', () => HttpResponse.json({ user: clearUser })))
    renderApp('/profile')
    expect(await screen.findByRole('img', { name: 'Background check clear' })).toBeInTheDocument()
    expect(screen.getByText(/Your background check is clear/)).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Start Background Check' })).not.toBeInTheDocument()
  })

  it('starts a Checkr invitation for the chosen state', async () => {
    const popup = { location: { href: '' }, close: vi.fn(), opener: null } as unknown as Window
    const open = vi.spyOn(window, 'open').mockReturnValue(popup)
    const bodies: unknown[] = []
    server.use(
      signedIn,
      http.post('*/api/v1/me/background-check', async ({ request }) => {
        bodies.push(await request.json())
        return HttpResponse.json({
          user: { ...testUser, backgroundCheckStatus: 'pending', checkrInvitationUrl: 'https://apply.checkr.com/invite/abc' },
          invitationUrl: 'https://apply.checkr.com/invite/abc',
        })
      }),
    )
    renderApp('/profile')
    const user = userEvent.setup()
    await user.selectOptions(await screen.findByLabelText('Work state'), 'CA')
    await user.click(screen.getByRole('button', { name: 'Start Background Check' }))
    await waitFor(() => expect(bodies[0]).toEqual({ workState: 'CA', workCity: '' }))
    expect(open).toHaveBeenCalled()
    expect(popup.location.href).toBe('https://apply.checkr.com/invite/abc')
    open.mockRestore()
  })

  it('asks for payment before a background check and opens checkout', async () => {
    const bodies: unknown[] = []
    server.use(
      signedIn,
      http.get('*/api/v1/me/background-check', () => HttpResponse.json({ ...paidBackgroundCheck, paid: false })),
      http.post('*/api/v1/billing/checkout', async ({ request }) => {
        bodies.push(await request.json())
        return HttpResponse.json({ error: { code: 'UNAVAILABLE', message: 'Billing is not set up.' } }, { status: 503 })
      }),
    )
    renderApp('/profile')
    const user = userEvent.setup()
    await user.click(await screen.findByRole('button', { name: 'Pay $49 for a background check' }))
    await waitFor(() =>
      expect(bodies[0]).toEqual({ productKey: 'background_check', context: { returnPath: '/profile' } }),
    )
    expect(screen.queryByLabelText('Work state')).toBeNull()
  })

  it('says when background checks are not on sale', async () => {
    server.use(
      signedIn,
      http.get('*/api/v1/me/background-check', () =>
        HttpResponse.json({ ...paidBackgroundCheck, paid: false, forSale: false }),
      ),
    )
    renderApp('/profile')
    expect(await screen.findByText('Background checks are not on sale at the moment.')).toBeInTheDocument()
  })

  it('shows the identity badge next to the name once Stripe verifies the ID', async () => {
    server.use(signedIn, http.get('*/api/v1/me', () => HttpResponse.json({ user: { ...testUser, kycStatus: 'verified' } })))
    renderApp('/profile')
    expect(await screen.findByRole('img', { name: 'Identity verified' })).toBeInTheDocument()
    expect(screen.getByText(/Your identity is verified/)).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Verify Identity' })).not.toBeInTheDocument()
    expect(screen.queryByRole('link', { name: 'Go to step: Verify your identity' })).not.toBeInTheDocument()
  })

  it('starts Stripe Identity and shows the in-progress state', async () => {
    let calls = 0
    server.use(
      signedIn,
      http.post('*/api/v1/me/identity-verification', () => {
        calls++
        // Stripe is already processing an earlier submission, so there is no link to follow.
        return HttpResponse.json({ user: { ...testUser, kycStatus: 'pending' }, verificationUrl: '' })
      }),
    )
    renderApp('/profile')
    const user = userEvent.setup()
    expect(await screen.findByRole('link', { name: 'Go to step: Verify your identity' })).toHaveAttribute('href', '#profile-identity')
    await user.click(screen.getByRole('button', { name: 'Verify Identity' }))
    expect(await screen.findByText(/Stripe is checking your ID/)).toBeInTheDocument()
    expect(calls).toBe(1)
    expect(screen.queryByRole('button', { name: 'Verify Identity' })).not.toBeInTheDocument()
  })

  it('explains a rejected verification and offers a retry', async () => {
    server.use(
      signedIn,
      http.get('*/api/v1/me', () =>
        HttpResponse.json({
          user: { ...testUser, kycStatus: 'rejected', identityError: 'Your ID has expired. Try again with a current ID.' },
        }),
      ),
    )
    renderApp('/profile')
    expect(await screen.findByText(/Your ID has expired/)).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Try Again' })).toBeInTheDocument()
  })

  it('refreshes the result when the user returns from Stripe', async () => {
    let refreshed = 0
    server.use(
      signedIn,
      http.post('*/api/v1/me/identity-verification/refresh', () => {
        refreshed++
        return HttpResponse.json({ user: { ...testUser, kycStatus: 'verified' } })
      }),
    )
    renderApp('/profile?identity=returned')
    expect(await screen.findByText(/Your identity is verified/)).toBeInTheDocument()
    expect(refreshed).toBe(1)
  })

  it('shows the green check on a public profile and hides email', async () => {
    server.use(
      http.get('*/api/v1/profiles/:id', () =>
        HttpResponse.json({
          profile: {
            id: testUser.id,
            displayName: 'Ada Lovelace',
            firstName: 'Ada',
            lastName: 'Lovelace',
            headline: 'Engineer',
            about: 'I build compilers.',
            expertise: ['Mathematics'],
            avatarUrl: '',
            backgroundClear: true,
            identityVerified: true,
            memberSince: '2026-01-01T00:00:00Z',
            buyer: null,
            track: noTrack,
            reviews: [],
          },
        }),
      ),
    )
    renderApp(`/u/${testUser.id}`)
    expect(await screen.findByRole('heading', { name: /Ada Lovelace/ })).toBeInTheDocument()
    expect(screen.getByRole('img', { name: 'Background check clear' })).toBeInTheDocument()
    expect(screen.getByRole('img', { name: 'Identity verified' })).toBeInTheDocument()
    expect(screen.getByText('Mathematics')).toBeInTheDocument()
    expect(screen.queryByText('seller@example.com')).not.toBeInTheDocument()
  })

  it('loads further reviews on a public profile with Show more', async () => {
    const review = (n: number) => ({
      id: `00000000-0000-4000-8000-0000000000${n}0`,
      dealId: '00000000-0000-4000-8000-000000000001',
      reviewerId: '00000000-0000-4000-8000-000000000002',
      reviewerName: 'Reviewer',
      reviewerAvatarUrl: '',
      reviewerRole: 'buyer',
      revieweeId: testUser.id,
      rating: 5,
      accuracy: 5,
      communication: 5,
      handover: 5,
      body: `Review number ${n}`,
      createdAt: '2026-01-01T00:00:00Z',
      publishedAt: '2026-01-02T00:00:00Z',
      reply: null,
      hidden: false,
      listingName: 'Listing',
    })
    const urls: string[] = []
    server.use(
      http.get('*/api/v1/profiles/:id/reviews', ({ request }) => {
        urls.push(request.url)
        return HttpResponse.json({ reviews: [review(1), review(2)], nextCursor: null })
      }),
      http.get('*/api/v1/profiles/:id', () =>
        HttpResponse.json({
          profile: {
            id: testUser.id,
            displayName: 'Ada Lovelace',
            firstName: 'Ada',
            lastName: 'Lovelace',
            headline: '',
            about: '',
            expertise: [],
            avatarUrl: '',
            backgroundClear: false,
            identityVerified: false,
            memberSince: '2026-01-01T00:00:00Z',
            buyer: null,
            track: { ...noTrack, ratingCount: 3, ratingAverage: 5 },
            reviews: [review(1)],
          },
        }),
      ),
    )
    renderApp(`/u/${testUser.id}`)
    expect(await screen.findByText('Review number 1')).toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: 'Show more' }))
    expect(await screen.findByText('Review number 2')).toBeInTheDocument()
    expect(screen.getAllByText('Review number 1')).toHaveLength(1)
    expect(urls[0]).toContain('limit=50')
    await waitFor(() => expect(screen.queryByRole('button', { name: 'Show more' })).not.toBeInTheDocument())
  })

  it('shows the seller badge on a listing', async () => {
    server.use(
      http.get('*/api/v1/listings/:id', () =>
        HttpResponse.json({
          listing: listingDetail(null, {
            seller: {
              id: '00000000-0000-4000-8000-00000000d3e0',
              displayName: 'Priya N.',
              nameHidden: false,
              headline: 'Full-stack engineer',
              memberSince: '2025-03-01T00:00:00Z',
              productsSold: 2,
              identityVerified: true,
              backgroundClear: true,
              avatarUrl: '',
              ratingAverage: null,
              ratingCount: 0,
            },
          }),
        }),
      ),
    )
    renderApp(`/listings/${listingId}`)
    expect(await screen.findByText('Background check clear')).toBeInTheDocument()
    expect(screen.getByText('Seller identity verified')).toBeInTheDocument()
    expect(screen.getByRole('img', { name: 'Identity verified' })).toBeInTheDocument()
    expect(screen.getByRole('link', { name: /Priya N./ })).toHaveAttribute('href', '/u/00000000-0000-4000-8000-00000000d3e0')
  })

  it('updates the password from the profile password tab', async () => {
    const password: unknown[] = []
    server.use(
      signedIn,
      http.post('*/api/v1/auth/password', async ({ request }) => {
        password.push(await request.json())
        return new HttpResponse(null, { status: 204 })
      }),
    )
    renderApp('/profile')
    const user = userEvent.setup()

    expect(await screen.findByRole('tab', { name: 'Profile' })).toHaveAttribute('aria-selected', 'true')
    expect(screen.queryByLabelText('Current password')).not.toBeInTheDocument()

    await user.click(screen.getByRole('tab', { name: 'Password' }))
    expect(screen.getByRole('tab', { name: 'Password' })).toHaveAttribute('aria-selected', 'true')
    expect(screen.queryByLabelText('First name')).not.toBeInTheDocument()

    await user.type(screen.getByLabelText('Current password'), 'current-password')
    await user.type(screen.getByLabelText('New password'), 'another-long-password')
    await user.type(screen.getByLabelText('Confirm new password'), 'different-long-password')
    await user.click(screen.getByRole('button', { name: 'Update password' }))
    expect(await screen.findByRole('alert')).toHaveTextContent("New passwords don't match.")
    expect(password).toHaveLength(0)

    await user.clear(screen.getByLabelText('Confirm new password'))
    await user.type(screen.getByLabelText('Confirm new password'), 'another-long-password')
    await user.click(screen.getByRole('button', { name: 'Update password' }))
    await waitFor(() =>
      expect(password[0]).toEqual({ currentPassword: 'current-password', newPassword: 'another-long-password' }),
    )
    expect(screen.getByText('Password updated.')).toBeInTheDocument()
  })

  it('shows a rejected password change', async () => {
    server.use(
      signedIn,
      http.post('*/api/v1/auth/password', () =>
        HttpResponse.json(
          { error: { code: 'VALIDATION_FAILED', message: 'Current password is incorrect.' } },
          { status: 400 },
        ),
      ),
    )
    renderApp('/profile?tab=password')
    const user = userEvent.setup()
    await user.type(await screen.findByLabelText('Current password'), 'wrong-password!')
    await user.type(screen.getByLabelText('New password'), 'another-long-password')
    await user.type(screen.getByLabelText('Confirm new password'), 'another-long-password')
    await user.click(screen.getByRole('button', { name: 'Update password' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('Current password is incorrect.')
  })
})

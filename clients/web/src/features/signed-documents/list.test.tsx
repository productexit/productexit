import { screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import { describe, expect, it } from 'vitest'
import { testSession } from '../../test/mocks/handlers'
import { server } from '../../test/mocks/server'
import { renderApp } from '../../test/render'
import type { SignedDocument } from './schemas'

const ready: SignedDocument = {
  id: '70000000-0000-4000-8000-000000000001',
  kind: 'deal_agreement',
  agreementKind: 'asset_purchase',
  title: 'Asset purchase agreement',
  reference: 'PE-1042',
  dealId: '70000000-0000-4000-8000-000000000002',
  ndaSignatureId: null,
  listingId: '70000000-0000-4000-8000-000000000003',
  role: 'seller',
  status: 'ready',
  signedAt: '2026-11-30T14:00:00Z',
  generatedAt: '2026-11-30T14:01:00Z',
  auditRecorded: true,
  filename: 'Asset purchase agreement - PE-1042 (seller copy).pdf',
  sizeBytes: 40_960,
  sha256: 'a'.repeat(64),
}

const preparing: SignedDocument = {
  ...ready,
  id: '70000000-0000-4000-8000-000000000004',
  title: 'Letter of intent',
  agreementKind: 'loi',
  status: 'preparing',
  generatedAt: null,
  auditRecorded: false,
  filename: '',
  sizeBytes: 0,
  sha256: '',
}

describe('signed documents', () => {
  it('lists the user’s copies in Settings and says which are still being made', async () => {
    let downloaded = ''
    server.use(
      http.post('*/api/v1/auth/refresh', () => HttpResponse.json(testSession)),
      http.get('*/api/v1/me/signed-documents', () => HttpResponse.json({ documents: [ready, preparing] })),
      http.get('*/api/v1/signed-documents/:id/file', ({ params }) => {
        downloaded = String(params.id)
        return new HttpResponse('missing', { status: 404 })
      }),
    )
    renderApp('/account/data')
    const button = await screen.findByRole('button', { name: 'Download PDF: Asset purchase agreement' })
    expect(screen.getByText('Preparing the PDF…')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Download PDF: Letter of intent' })).not.toBeInTheDocument()

    await userEvent.click(button)
    expect(await screen.findByText('Couldn’t download it. Try again.')).toBeInTheDocument()
    expect(downloaded).toBe(ready.id)
  })
})

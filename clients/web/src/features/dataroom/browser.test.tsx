import { render, screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { DataRoomBrowser } from './browser'
import type { DataRoom } from './schemas'

const room: DataRoom = {
  productId: '10000000-0000-4000-8000-000000000001',
  ndaMode: 'builtin',
  hint: '',
  canAsk: false,
  folders: [
    {
      id: '20000000-0000-4000-8000-000000000001',
      name: 'Financials',
      position: 0,
      access: 'nda',
      viewOnly: true,
      files: [
        {
          id: '30000000-0000-4000-8000-000000000001',
          name: 'pnl.pdf',
          mime: 'application/pdf',
          size: 1200,
          sha256: 'abc',
          uploadedBy: '40000000-0000-4000-8000-000000000001',
          createdAt: '2026-11-20T00:00:00Z',
          new: true,
        },
      ],
    },
  ],
  questions: [],
}

describe('DataRoomBrowser', () => {
  it('marks a file new and hides download when the folder is view only', () => {
    render(<DataRoomBrowser room={room} />)
    expect(screen.getByText('New')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Download' })).not.toBeInTheDocument()
    expect(screen.getByText(/deterrent/i)).toBeInTheDocument()
  })
})

import { screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { deal, dealId } from '../../test/mocks/fixtures'
import { signedIn } from '../../test/mocks/handlers'
import { server } from '../../test/mocks/server'
import { renderApp } from '../../test/render'

const text = 'LETTER OF INTENT\n\nBetween <b>Priya</b> & Marcus "R."<script>alert(1)</script>'

async function openLetter() {
  const loi = {
    amountCents: 6_000_000, paymentStructure: 'cash_at_close', assets: '', ddDays: 30, exclusivityDays: 30,
    targetClose: '', supportDays: 0, conditions: '', governingLaw: '', buyerSignedAt: null, sellerSignedAt: null,
    buyerSignedName: '', sellerSignedName: '', text, textVersion: 2, documentHash: 'letter-v1',
  }
  server.use(
    signedIn,
    http.get('*/api/v1/deals/:id', () =>
      HttpResponse.json({ deal: deal({ status: 'loi', usesLoi: true, loi, reference: 'SLB-<2041>' }) }),
    ),
  )
  renderApp(`/deals/${dealId}`)
  return screen.findByRole('button', { name: 'Print' })
}

const printFrame = () => document.querySelector<HTMLIFrameElement>('iframe[title="Letter of intent to print"]')

/** jsdom doesn't load srcdoc, so fill the frame in and report the load. */
function loadFrame(print: () => void) {
  const frame = printFrame()!
  const printed = new DOMParser().parseFromString(frame.srcdoc, 'text/html')
  Object.defineProperty(frame.contentWindow, 'print', { configurable: true, value: print })
  frame.dispatchEvent(new Event('load'))
  return printed
}

describe('printing the letter of intent', () => {
  afterEach(() => vi.unstubAllGlobals())

  it('prints the letter, with its text escaped, without opening a tab', async () => {
    const open = vi.fn(() => null)
    vi.stubGlobal('open', open)
    const print = vi.fn()
    await userEvent.setup().click(await openLetter())
    const printed = loadFrame(print)
    expect(print).toHaveBeenCalledOnce()
    expect(open).not.toHaveBeenCalled()
    expect(printed.title).toBe('Letter of intent · SLB-<2041>')
    expect(printed.querySelector('pre')?.textContent).toBe(text)
    expect(printed.querySelector('script, b')).toBeNull()
  })

  it('says so when the browser will not print', async () => {
    await userEvent.setup().click(await openLetter())
    loadFrame(() => {
      throw new Error('not supported')
    })
    expect(await screen.findByText(/couldn’t open the print dialog/i)).toBeInTheDocument()
  })
})

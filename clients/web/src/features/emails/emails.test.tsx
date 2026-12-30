import { fireEvent, renderHook, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { testSession, testUser } from '../../test/mocks/handlers'
import { server } from '../../test/mocks/server'
import { renderApp } from '../../test/render'
import { contrastRatio } from './contrast'
import { useUnsavedGuard } from './use-unsaved-guard'
import type { Block, EmailDesign, EmailTemplate } from './schemas'

const asAdmin = http.post('*/api/v1/auth/refresh', () => HttpResponse.json({ ...testSession, user: { ...testUser, platformRole: 'admin' } }))

const design: EmailDesign = {
  logoUrl: '', logoAlt: 'Product Exit', logoWidth: 160, headerAlign: 'left', pageColor: '#f4f5f7', contentColor: '#ffffff', headerColor: '#1f3a5f',
  headerTextColor: '#ffffff', textColor: '#1a1a1a', linkColor: '#1f3a5f', buttonColor: '#1f3a5f', buttonTextColor: '#ffffff', font: 'system',
  buttonRadius: 6, contentRadius: 8, footerText: '',
}

function template(over: Partial<EmailTemplate> = {}): EmailTemplate {
  const blocks: Block[] = [{ type: 'heading', text: 'Hello' }, { type: 'text', text: 'New offer from {{.Buyer}}' }, { type: 'button', label: 'Open', url: '{{.URL}}' }]
  return {
    key: 'offer_received', name: 'New offer (seller)', description: 'Sent for a new offer.', group: 'Offers', variables: [{ name: 'Buyer', help: 'Who made it' }, { name: 'URL', help: 'Link' }],
    subject: 'An offer', body: 'b', blocks, defaultSubject: 'An offer', defaultBody: 'b', defaultBlocks: blocks, blocksSaved: true, editable: true, customized: false, updatedAt: null, ...over,
  }
}

const report = template({ key: 'listing_weekly_report', name: 'Weekly listing report', description: 'Sent weekly.', group: 'Seller reports', subject: 'Views', customized: true })

function useEmails(templates = [template(), report]) {
  const saves: unknown[] = []
  server.use(
    asAdmin,
    http.get('*/api/v1/admin/email-templates', () => HttpResponse.json({ templates, emailConfigured: true })),
    http.get('*/api/v1/admin/email-deliveries', () => HttpResponse.json({ deliveries: [] })),
    http.get('*/api/v1/admin/email-design', () =>
      HttpResponse.json({ design, defaultDesign: design, fonts: [{ key: 'system', label: 'System' }, { key: 'georgia', label: 'Georgia' }], customized: false, updatedAt: null }),
    ),
    http.post('*/api/v1/admin/email-templates/:key/preview', async ({ request }) => {
      const body = (await request.json()) as { subject: string }
      return HttpResponse.json({ subject: body.subject, body: `text of ${body.subject}`, html: `<p>html of ${body.subject}</p>` })
    }),
    http.post('*/api/v1/admin/email-design/preview', async ({ request }) => {
      const body = (await request.json()) as { design: EmailDesign }
      return HttpResponse.json({ subject: 's', body: 't', html: `<p>${body.design.buttonColor}</p>` })
    }),
    http.put('*/api/v1/admin/email-templates/:key', async ({ request }) => {
      const body = (await request.json()) as { subject: string; blocks: Block[] }
      saves.push(body)
      return HttpResponse.json(template({ subject: body.subject, blocks: body.blocks, customized: true, updatedAt: '2026-12-30T10:00:00Z' }))
    }),
  )
  return saves
}

const blockNames = () => within(screen.getByRole('list', { name: 'Blocks' })).getAllByRole('button', { expanded: false }).map((b) => b.textContent)

afterEach(() => vi.restoreAllMocks())

describe('emails', () => {
  it('groups the emails, searches them and opens one at its address', async () => {
    useEmails()
    renderApp('/admin/emails')
    const user = userEvent.setup()
    const list = await screen.findByRole('navigation', { name: 'Emails' })
    expect(within(list).getByRole('heading', { name: 'Offers' })).toBeInTheDocument()
    expect(within(list).getByRole('link', { name: /Weekly listing report.*Edited/ })).toHaveAttribute('href', '/admin/emails/listing_weekly_report')

    await user.type(screen.getByRole('searchbox', { name: 'Search emails' }), 'weekly')
    expect(within(list).queryByRole('link', { name: /New offer/ })).not.toBeInTheDocument()
    await user.click(within(list).getByRole('link', { name: /Weekly listing report/ }))
    expect(await screen.findByRole('heading', { name: 'Weekly listing report' })).toBeInTheDocument()
    expect(screen.getByLabelText('Subject')).toHaveValue('Views')

    await user.clear(screen.getByRole('searchbox', { name: 'Search emails' }))
    await user.type(screen.getByRole('searchbox', { name: 'Search emails' }), 'zzz')
    expect(within(list).getByText('No email matches “zzz”.')).toBeInTheDocument()
  })

  it('edits, moves, adds and deletes blocks, and saves them', async () => {
    const saves = useEmails()
    renderApp('/admin/emails/offer_received')
    const user = userEvent.setup()
    await user.click(await screen.findByRole('button', { name: 'Move Heading down' }))
    expect(blockNames()).toEqual(['TextNew offer from {{.Buyer}}', 'HeadingHello', 'ButtonOpen'])
    // The button went with its block and keeps focus, so it can be pressed again.
    expect(screen.getByRole('button', { name: 'Move Heading down' })).toHaveFocus()
    expect(screen.getByRole('status', { name: 'Block changes' })).toHaveTextContent('Heading is now 2 of 3')

    await user.click(screen.getByRole('button', { name: /^Text/ }))
    const words = screen.getByLabelText('Text')
    await user.clear(words)
    await user.type(words, 'Hi ')
    await user.selectOptions(screen.getByLabelText('Insert a placeholder into Text'), 'Buyer')
    expect(words).toHaveValue('Hi {{.Buyer}}')

    await user.click(screen.getByRole('button', { name: 'Delete Button' }))
    await user.click(screen.getByRole('button', { name: 'Add Divider' }))
    await user.click(screen.getByRole('button', { name: 'Save' }))
    await waitFor(() => expect(saves).toHaveLength(1))
    expect(saves[0]).toEqual({
      subject: 'An offer', body: '',
      blocks: [{ type: 'text', text: 'Hi {{.Buyer}}' }, { type: 'heading', text: 'Hello' }, { type: 'divider', spaceAbove: 8, spaceBelow: 16 }],
    })
    expect(await screen.findByText('Saved')).toBeInTheDocument()
  })

  it('edits blocks inside a box', async () => {
    const saves = useEmails([template({ blocks: [{ type: 'box', showIf: 'Buyer', blocks: [{ type: 'heading', text: 'Inside' }] }] })])
    renderApp('/admin/emails/offer_received')
    const user = userEvent.setup()
    await user.click(await screen.findByRole('button', { name: /^Box/ }))
    const box = screen.getByRole('list', { name: 'Blocks in the box' })
    expect(within(box.parentElement!).queryByRole('button', { name: 'Add Box' })).not.toBeInTheDocument()
    await user.click(within(box).getByRole('button', { name: /^Heading/ }))
    await user.type(within(box).getByLabelText('Heading'), '!')
    await user.click(screen.getByRole('button', { name: 'Save' }))
    await waitFor(() => expect(saves[0]).toMatchObject({ blocks: [{ type: 'box', showIf: 'Buyer', blocks: [{ type: 'heading', text: 'Inside!' }] }] }))
  })

  it('asks before leaving unsaved changes', async () => {
    useEmails()
    const confirm = vi.spyOn(window, 'confirm').mockReturnValue(false)
    renderApp('/admin/emails/offer_received')
    const user = userEvent.setup()
    await user.type(await screen.findByLabelText('Subject'), '!')
    await user.click(screen.getByRole('link', { name: /Weekly listing report/ }))
    expect(confirm).toHaveBeenCalledTimes(1)
    expect(screen.getByLabelText('Subject')).toHaveValue('An offer!')
    await user.click(screen.getByRole('link', { name: 'Deliveries' }))
    expect(confirm).toHaveBeenCalledTimes(2)

    await user.click(screen.getByRole('button', { name: 'Save' }))
    await screen.findByText('Saved')
    await user.click(screen.getByRole('link', { name: /Weekly listing report/ }))
    expect(confirm).toHaveBeenCalledTimes(2)
    expect(await screen.findByRole('heading', { name: 'Weekly listing report' })).toBeInTheDocument()
  })

  it('previews the real email in a sandbox and ignores a late older answer', async () => {
    useEmails()
    let releaseOld = () => {}
    server.use(
      http.post('*/api/v1/admin/email-templates/:key/preview', async ({ request }) => {
        const { subject } = (await request.json()) as { subject: string }
        if (subject === 'An offer1') await new Promise<void>((resolve) => (releaseOld = resolve))
        return HttpResponse.json({ subject, body: `text of ${subject}`, html: `<p>html of ${subject}</p>` })
      }),
    )
    renderApp('/admin/emails/offer_received')
    const frame = await screen.findByTitle('Email preview')
    expect(frame).toHaveAttribute('sandbox', '')
    const subject = screen.getByLabelText('Subject')
    fireEvent.change(subject, { target: { value: 'An offer1' } })
    await new Promise((r) => setTimeout(r, 600))
    fireEvent.change(subject, { target: { value: 'An offer12' } })
    await waitFor(() => expect(screen.getByTitle('Email preview')).toHaveAttribute('srcdoc', '<p>html of An offer12</p>'), { timeout: 3000 })
    releaseOld()
    await new Promise((r) => setTimeout(r, 100))
    expect(screen.getByTitle('Email preview')).toHaveAttribute('srcdoc', '<p>html of An offer12</p>')

    await userEvent.click(screen.getByRole('button', { name: 'Plain text' }))
    expect(screen.getByText('text of An offer12')).toBeInTheDocument()
  })

  it('keeps edits made while an image uploads, even with its block closed', async () => {
    const saves = useEmails([template({ blocks: [{ type: 'image' }, { type: 'text', text: 'Words' }] })])
    let finish = () => {}
    // jsdom's FormData can't be sent, so answer the upload before it is.
    const realFetch = globalThis.fetch
    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input, init) => {
      if (!String(input).includes('/admin/email-images')) return realFetch(input, init)
      await new Promise<void>((resolve) => (finish = resolve))
      return Response.json({ url: 'https://x.example/api/v1/email-images/a.png' })
    })
    renderApp('/admin/emails/offer_received')
    const user = userEvent.setup()
    await user.click(await screen.findByRole('button', { name: /^Image/ }))
    await user.upload(screen.getByLabelText('Image file'), new File(['x'], 'a.png', { type: 'image/png' }))
    await user.type(screen.getByLabelText(/^Description, for people/), 'A chart')
    await user.click(screen.getByRole('button', { name: 'Add Divider' }))
    finish()
    await new Promise((r) => setTimeout(r, 100))
    await user.click(screen.getByRole('button', { name: 'Save' }))
    await waitFor(() => expect(saves).toHaveLength(1))
    expect(saves[0]).toMatchObject({
      blocks: [{ type: 'image', src: 'https://x.example/api/v1/email-images/a.png', alt: 'A chart' }, { type: 'text', text: 'Words' }, { type: 'divider' }],
    })
  })

  it('keeps keyboard focus when a button removes itself', async () => {
    useEmails([template({ customized: true, blocks: [{ type: 'heading', text: 'Hello', color: '#ff0000' }] })])
    server.use(http.delete('*/api/v1/admin/email-templates/:key', () => HttpResponse.json(template())))
    vi.spyOn(window, 'confirm').mockReturnValue(true)
    renderApp('/admin/emails/offer_received')
    const user = userEvent.setup()
    await user.click(await screen.findByRole('button', { name: /^Heading/ }))
    await user.click(screen.getByRole('button', { name: 'Use the design’s color: Color' }))
    expect(screen.getByLabelText('Color')).toHaveFocus()
    await user.click(screen.getByRole('button', { name: 'Restore default' }))
    await waitFor(() => expect(screen.getByText('Restored').parentElement).toHaveFocus())
  })

  it('asks before the Back button throws changes away', () => {
    const confirm = vi.spyOn(window, 'confirm').mockReturnValue(false)
    const go = vi.spyOn(window.history, 'go').mockImplementation(() => {})
    window.history.replaceState({ idx: 3 }, '')
    const router = vi.fn()
    window.addEventListener('popstate', router)
    const { rerender, unmount } = renderHook(({ unsaved }) => useUnsavedGuard(unsaved), { initialProps: { unsaved: true } })
    const back = () => window.dispatchEvent(new PopStateEvent('popstate', { state: { idx: 2 } }))
    back()
    expect(confirm).toHaveBeenCalledTimes(1)
    expect(go).toHaveBeenCalledWith(1)
    window.dispatchEvent(new PopStateEvent('popstate', { state: { idx: 3 } })) // the return itself
    expect(confirm).toHaveBeenCalledTimes(1)
    expect(router).not.toHaveBeenCalled()
    confirm.mockReturnValue(true)
    back()
    expect(router).toHaveBeenCalledTimes(1)
    rerender({ unsaved: false })
    back()
    expect(confirm).toHaveBeenCalledTimes(2)
    unmount()
    window.removeEventListener('popstate', router)
  })

  it('shows but does not edit the security alert', async () => {
    useEmails([template({ editable: false })])
    renderApp('/admin/emails/offer_received')
    expect(await screen.findByText(/can’t be edited/)).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Save' })).not.toBeInTheDocument()
  })

  it('changes the shared design', async () => {
    useEmails()
    const puts: unknown[] = []
    server.use(
      http.put('*/api/v1/admin/email-design', async ({ request }) => {
        const body = (await request.json()) as { design: EmailDesign }
        puts.push(body)
        return HttpResponse.json({ design: body.design, defaultDesign: design, fonts: [{ key: 'system', label: 'System' }], customized: true, updatedAt: '2026-12-30T10:00:00Z' })
      }),
    )
    renderApp('/admin/emails?tab=design')
    const button = await screen.findByLabelText('Button')
    fireEvent.change(button, { target: { value: '#ffff00' } })
    expect(await screen.findByText(/Button text is hard to read/)).toBeInTheDocument()
    await waitFor(() => expect(screen.getByTitle('Email preview')).toHaveAttribute('srcdoc', '<p>#ffff00</p>'), { timeout: 3000 })
    await userEvent.click(screen.getByRole('button', { name: 'Save' }))
    await waitFor(() => expect(puts).toEqual([{ design: { ...design, buttonColor: '#ffff00' } }]))
    expect(await screen.findByRole('button', { name: 'Restore default' })).toBeInTheDocument()
  })

  it('measures contrast', () => {
    expect(contrastRatio('#000000', '#ffffff')).toBeCloseTo(21)
    expect(contrastRatio('#ffffff', '#ffff00')).toBeLessThan(1.2)
    expect(contrastRatio('red', '#ffffff')).toBeNull()
  })
})

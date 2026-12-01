import type { BrowserOptions } from '@sentry/browser'
import { describe, expect, it, vi } from 'vitest'
import { createReporter } from './error-reporter'
import { redactPath, scrub, scrubFileName } from './error-scrub'

const token = 'q3Zt9fK2mX7pLw8cRv1nHy6bGd4sJa0eTu5oIiQrVkA'
const jwt = 'eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxMjM0NTY3ODkwIn0.dozjgNryP4J3jVmNHl0w5N_XgL0n3I9PlFUP0THsR8U'
const id = '0b6f1c1e-1111-4222-8333-444455556666'

describe('scrub', () => {
  it.each([
    ['mail to jane.doe+x@example.co.uk failed', ['jane', 'example.co.uk']],
    [`GET https://user:hunter2pass@shop.test/reset-password?token=${token} failed`, ['hunter2pass', token, 'token=']],
    [`bad link /verify-email?token=${token}`, [token, 'token=']],
    [`unsubscribe ?token=abc.def123`, ['abc.def123']],
    ['share=9f2c1ab0 rejected', ['9f2c1ab0']],
    [`token ${token} expired`, [token]],
    ['Authorization: Bearer abc123def456', ['abc123def456']],
    ['Cookie: pe_refresh=abc; ref=XyZ12345', ['abc;', 'XyZ12345']],
    [`jwt ${jwt}`, ['eyJ']],
    ['key sk_live_51H8abcdEFGH rejected', ['51H8abcd']],
    ['password="correct horse"', ['correct']],
    ['Unexpected token \'J\', "Jane secre"... is not valid JSON', ['Jane', 'secre']],
    ['value "Jane Doe, 42 High Street" is invalid', ['Jane', 'High Street']],
    ['host 203.0.113.9 refused', ['203.0.113.9']],
    ['POST /api/v1/webhooks/escrowcom/s3cretHookToken123456789012', ['s3cretHookToken']],
  ])('%s', (input, banned) => {
    for (const secret of banned) expect(scrub(input)).not.toContain(secret)
  })

  it('keeps what an engineer needs', () => {
    expect(scrub(`Cannot read properties of undefined (reading 'name') for ${id}`)).toBe(
      `Cannot read properties of undefined (reading 'name') for ${id}`,
    )
    expect(scrub('x'.repeat(5000)).length).toBeLessThanOrEqual(1001)
  })

  it('redacts ids and tokens in paths', () => {
    expect(redactPath(`/deals/${id}?tab=1`)).toBe('/deals/:id')
    expect(redactPath('/r/AbCd1234')).toBe('/r/:code')
    expect(redactPath(`/account/export/${token}`)).toBe('/account/export/:token')
    expect(redactPath('/studio/settings')).toBe('/studio/settings')
    expect(scrubFileName('https://shop.test/assets/valuation-report-page-Di7VbQVm.js?v=1')).toBe(
      'https://shop.test/assets/valuation-report-page-Di7VbQVm.js',
    )
    expect(scrubFileName(`https://shop.test/reset-password?token=${token}`)).toBe('https://shop.test/reset-password')
  })
})

describe('createReporter', () => {
  it('sends the error and stack and nothing about the visitor', async () => {
    const sent: unknown[] = []
    const transport: NonNullable<BrowserOptions['transport']> = () => ({
      send: async (envelope) => {
        sent.push(envelope)
        return {}
      },
      flush: async () => true,
    })
    window.history.replaceState(null, '', `/reset-password?token=${token}`)
    document.cookie = 'ref=COOKIESECRET'
    const reporter = createReporter(
      { dsn: 'https://public@o1.ingest.sentry.io/2', environment: 'test', release: 'r1' },
      transport,
    )

    const error = new Error(`no account for jane@example.com (${token})`)
    Object.assign(error, { body: 'BODYSECRET' })
    reporter.capture(error, 'boundary', `/deals/${id}`)
    await vi.waitFor(() => expect(sent).toHaveLength(1))

    const payload = JSON.stringify(sent[0])
    for (const banned of [token, 'jane', 'COOKIESECRET', 'BODYSECRET', id, navigator.userAgent, 'breadcrumbs', '"request"']) {
      expect(payload).not.toContain(banned)
    }
    expect(payload).toContain('no account for [email]')
    expect(payload).toContain('/deals/:id')
    expect(payload).toContain('"infer_ip":"never"')
    expect(payload).toContain('"frames"')
    expect(payload).toContain('"release":"r1"')

    // A rejection with an object: its contents stay here.
    reporter.capture({ email: 'jane@example.com', note: 'OBJECTSECRET' }, 'rejection', '/')
    await vi.waitFor(() => expect(sent).toHaveLength(2))
    expect(JSON.stringify(sent[1])).not.toMatch(/jane|OBJECTSECRET/)
  })
})

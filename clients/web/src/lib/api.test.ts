import { http, HttpResponse } from 'msw'
import { describe, expect, it } from 'vitest'
import { z } from './zod-config'
import { server } from '../test/mocks/server'
import { apiFetch, ApiError, setStepUpHandler } from './api'

describe('step-up retry', () => {
  it('asks for a fresh second factor once, then sends the request again', async () => {
    let calls = 0
    server.use(
      http.post('*/api/v1/things', () => {
        calls += 1
        if (calls === 1) {
          return HttpResponse.json({ error: { code: 'MFA_STEP_UP_REQUIRED', message: 'Confirm it is you.' } }, { status: 403 })
        }
        return HttpResponse.json({ ok: true })
      }),
    )
    let asked = 0
    setStepUpHandler(async () => {
      asked += 1
      return true
    })
    try {
      const res = await apiFetch('/api/v1/things', z.object({ ok: z.boolean() }), { method: 'POST' })
      expect(res.ok).toBe(true)
      expect(asked).toBe(1)
      expect(calls).toBe(2)
    } finally {
      setStepUpHandler(null)
    }
  })

  it('gives up when the person declines, and the error still says why', async () => {
    let calls = 0
    server.use(
      http.post('*/api/v1/things', () => {
        calls += 1
        return HttpResponse.json({ error: { code: 'MFA_STEP_UP_REQUIRED', message: 'Confirm it is you.' } }, { status: 403 })
      }),
    )
    setStepUpHandler(async () => false)
    try {
      const err = await apiFetch('/api/v1/things', z.undefined(), { method: 'POST' }).catch((e: unknown) => e)
      expect(err).toBeInstanceOf(ApiError)
      expect((err as ApiError).code).toBe('MFA_STEP_UP_REQUIRED')
      expect(calls).toBe(1)
    } finally {
      setStepUpHandler(null)
    }
  })
})

import { expect, type Page } from '@playwright/test'

export type ApiResult = { status: number; ok: boolean; body: unknown; text: string }

// Calls the API with the access token from a UI login. Paths are on the page
// origin (/api is proxied by Vite in dev and by nginx in the smoke stack).
export async function api(page: Page, token: string, method: string, path: string, data?: unknown): Promise<ApiResult> {
  const res = await page.request.fetch(path, {
    method,
    timeout: 60_000,
    headers: token ? { Authorization: `Bearer ${token}` } : {},
    ...(data !== undefined ? { data } : {}),
  })
  const text = await res.text()
  let body: unknown = null
  if (text) {
    try {
      body = JSON.parse(text) as unknown
    } catch {
      body = text
    }
  }
  return { status: res.status(), ok: res.ok(), body, text }
}

export function requireOk(result: ApiResult, what: string): void {
  expect(result.ok, `${what} failed (${result.status}): ${result.text}`).toBeTruthy()
}

export function record(value: unknown, what: string): Record<string, unknown> {
  if (value !== null && typeof value === 'object' && !Array.isArray(value)) return value as Record<string, unknown>
  throw new Error(`${what} is not an object: ${JSON.stringify(value)}`)
}

export function productOf(body: unknown): Record<string, unknown> {
  return record(record(body, 'response').product, 'product')
}

export function str(value: unknown, what: string): string {
  if (typeof value === 'string' && value !== '') return value
  throw new Error(`${what} is missing`)
}

import { readFileSync } from 'node:fs'

import { describe, expect, it } from 'vitest'

import { containerEnv, containerSpec } from '../src/container-spec'
import { OPTIONAL_SETTINGS, REQUIRED_SETTINGS, type ContainerSettings } from '../src/env'

const read = (path: string) => readFileSync(new URL(path, import.meta.url), 'utf8')

const settings: ContainerSettings = {
  ...Object.fromEntries(REQUIRED_SETTINGS.map((name) => [name, `value-of-${name}`])),
  PUBLIC_WEB_ORIGIN: 'https://www.example.com',
  R2_ENDPOINT: 'https://acct.r2.cloudflarestorage.com',
}

describe('containerEnv', () => {
  it('fixes the production rules whatever the settings say', () => {
    const sneaky = {
      ...settings,
      APP_ENV: 'development',
      SEED_DEMO_DATA: 'true',
      SKIP_EMAIL_VERIFICATION: 'true',
      COOKIE_SECURE: 'false',
      UNRELATED: 'x',
    } as ContainerSettings
    const { env, shellHost } = containerEnv(sneaky, 'proxy-secret')
    expect(env).toMatchObject({
      APP_ENV: 'production',
      COOKIE_SECURE: 'true',
      RUN_MIGRATIONS: 'false',
      PROXY_SHARED_SECRET: 'proxy-secret',
      WEB_SHELL_URL: 'http://www.example.com/index.html',
      S3_ENDPOINT: 'https://acct.r2.cloudflarestorage.com',
      STORAGE_DRIVER: 's3',
    })
    expect(env).not.toHaveProperty('AVATAR_DIR')
    expect(env).not.toHaveProperty('R2_UPLOADS_BUCKET')
    expect(env).not.toHaveProperty('R2_UPLOADS_ENDPOINT')
    expect(shellHost).toBe('www.example.com')
    for (const name of ['SEED_DEMO_DATA', 'SKIP_EMAIL_VERIFICATION', 'UNRELATED', 'ALLOW_INSECURE_DATABASE']) {
      expect(env).not.toHaveProperty(name)
    }
  })

  it('leaves out unset options', () => {
    expect(containerEnv({ ...settings, SMTP_HOST: '' }, 's').env).not.toHaveProperty('SMTP_HOST')
    expect(containerEnv({ ...settings, SMTP_HOST: 'smtp.test' }, 's').env.SMTP_HOST).toBe('smtp.test')
  })

  it('names missing settings without printing any value', () => {
    expect(() => containerEnv({ ...settings, JWT_SECRET: '', DATABASE_URL: undefined }, 's')).toThrow(
      /^missing settings: DATABASE_URL, JWT_SECRET$/,
    )
  })

  it('allows a plaintext database only on request', () => {
    const local = { ...settings, ALLOW_INSECURE_DATABASE: 'true' }
    expect(containerEnv(local, 's').env.ALLOW_INSECURE_DATABASE).toBe('true')
  })
})

describe('containerSpec', () => {
  it('changes its hash with the image, size, a secret or the proxy secret', async () => {
    const hash = async (s = settings, secret = 'p', image = 'img1', size = 'standard-1') =>
      (await containerSpec(s, secret, image, size)).hash
    const base = await hash()
    expect(base).toMatch(/^[0-9a-f]{64}$/)
    expect(await hash({ ...settings })).toBe(base)
    expect(await hash({ ...settings, JWT_SECRET: 'other' })).not.toBe(base)
    expect(await hash(settings, 'q')).not.toBe(base)
    expect(await hash(settings, 'p', 'img2')).not.toBe(base)
    expect(await hash(settings, 'p', 'img1', 'standard-2')).not.toBe(base)
  })
})

describe('settings', () => {
  const passed = new Set<string>([...REQUIRED_SETTINGS, ...OPTIONAL_SETTINGS])

  it('pass on every integration the admin portal knows', () => {
    const go = read('../../../server/internal/integrations/integrations.go')
    const keys = [...go.matchAll(/\{Key: "([A-Z0-9_]+)"/g)].map((m) => m[1]!)
    expect(keys.length).toBeGreaterThan(20)
    // Set by container-spec.ts itself.
    const fixed = ['STORAGE_DRIVER', 'S3_ENDPOINT', 'S3_REGION', 'S3_PATH_STYLE']
    expect(keys.filter((k) => !passed.has(k) && !fixed.includes(k))).toEqual([])
  })

  it('require in wrangler.jsonc only secrets the container needs', () => {
    const config = read('../wrangler.jsonc')
    const lists = [...config.matchAll(/"required": (\[[^\]]*\])/g)].map(
      (m) => JSON.parse(m[1]!) as string[],
    )
    expect(lists).toHaveLength(2) // staging and production
    expect(lists[0]).toEqual(lists[1])
    for (const name of lists[0]!) expect(REQUIRED_SETTINGS).toContain(name)
  })
})

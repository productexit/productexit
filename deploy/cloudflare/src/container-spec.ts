// What the API container is started with.

import {
  OPTIONAL_SETTINGS,
  REQUIRED_SETTINGS,
  type ContainerSettings,
  type WorkerSettings,
} from './env'

export const API_PORT = 8080

export interface ContainerSpec {
  env: Record<string, string>
  /** The host the API asks for the SPA shell; the Worker answers it. */
  shellHost: string
  /** Changes whenever the image, size or environment does. */
  hash: string
}

/**
 * Builds the container environment. proxySecret is what the Durable Object adds
 * to requests so the API believes the client address in them.
 */
export function containerEnv(
  settings: ContainerSettings & WorkerSettings,
  proxySecret: string,
): { env: Record<string, string>; shellHost: string } {
  const missing = REQUIRED_SETTINGS.filter((name) => !settings[name])
  if (missing.length > 0) {
    // Names only: the values are secrets.
    throw new Error(`missing settings: ${missing.join(', ')}`)
  }
  const env: Record<string, string> = {}
  for (const name of [...REQUIRED_SETTINGS, ...OPTIONAL_SETTINGS]) {
    const value = settings[name]
    if (value) env[name] = value
  }
  const origin = new URL(env.PUBLIC_WEB_ORIGIN!)
  const r2 = env.R2_ENDPOINT!
  delete env.R2_ENDPOINT

  // Fixed by this deployment, so no setting can weaken them.
  Object.assign(env, {
    APP_ENV: 'production',
    PORT: String(API_PORT),
    COOKIE_SECURE: 'true',
    // Migrations are a deploy step (cmd/migrate), run before the new code.
    RUN_MIGRATIONS: 'false',
    PROXY_SHARED_SECRET: proxySecret,
    // Plain HTTP on purpose: the Worker intercepts it on the same machine.
    WEB_SHELL_URL: `http://${origin.host}/index.html`,
    // Images, the data room and exports share this bucket. No filesystem mount.
    STORAGE_DRIVER: 's3',
    S3_ENDPOINT: r2,
    S3_REGION: 'auto',
    S3_PATH_STYLE: 'true',
  })
  if (settings.ALLOW_INSECURE_DATABASE === 'true') env.ALLOW_INSECURE_DATABASE = 'true'
  return { env, shellHost: origin.host }
}

export async function containerSpec(
  settings: ContainerSettings & WorkerSettings,
  proxySecret: string,
  image: string,
  instance: string,
): Promise<ContainerSpec> {
  const { env, shellHost } = containerEnv(settings, proxySecret)
  const sorted = Object.keys(env)
    .sort()
    .map((name) => [name, env[name]])
  const digest = await crypto.subtle.digest(
    'SHA-256',
    new TextEncoder().encode(JSON.stringify([image, instance, sorted])),
  )
  const hash = [...new Uint8Array(digest)].map((b) => b.toString(16).padStart(2, '0')).join('')
  return { env, shellHost, hash }
}

// The Worker: serves the SPA, proxies to the API container and keeps that
// container running. docs/DEPLOYMENT-cloudflare.md explains the design.

import { DurableObject, WorkerEntrypoint } from 'cloudflare:workers'

import { API_PORT, containerSpec, type ContainerSpec } from './container-spec'
import type { ContainerSettings, WorkerSettings } from './env'
import { PROXY_SECRET_HEADER } from './headers'
import { apiError, handleRequest } from './site'
import { Supervisor, type ManagedContainer } from './supervisor'

export interface Env extends ContainerSettings, WorkerSettings {
  ASSETS: Fetcher
  API: DurableObjectNamespace<ApiContainer>
}

declare global {
  // Types ctx.exports with this module's entrypoints.
  namespace Cloudflare {
    interface GlobalProps {
      mainModule: typeof import('./index')
    }
  }
}

/** One container: this Durable Object owns a single name. The bucket can be shared. */
const INSTANCE_NAME = 'api'
const DEFAULT_INSTANCE_TYPE = 'standard-1'
const SECRET_KEY = 'proxySecret'

export class ApiContainer extends DurableObject<Env> {
  private proxySecret = ''
  private spec: Promise<ContainerSpec> | undefined
  private readonly supervisor: Supervisor

  constructor(ctx: DurableObjectState, env: Env) {
    super(ctx, env)
    // Generated here and never leaves the platform. It survives restarts, so a
    // new instance can talk to a container that is still running.
    void ctx.blockConcurrencyWhile(async () => {
      let secret = await ctx.storage.get<string>(SECRET_KEY)
      if (!secret) {
        const bytes = crypto.getRandomValues(new Uint8Array(32))
        secret = btoa(String.fromCharCode(...bytes))
        await ctx.storage.put(SECRET_KEY, secret)
      }
      this.proxySecret = secret
    })
    this.supervisor = new Supervisor(this.managed(), async () => (await this.containerSpec()).hash)
  }

  override async fetch(request: Request): Promise<Response> {
    try {
      await this.supervisor.ensureReady()
    } catch (error) {
      console.error('API unavailable:', error instanceof Error ? error.message : String(error))
      return apiError(503, 'UNAVAILABLE', 'Product Exit is restarting. Try again in a moment.', {
        'Retry-After': '5',
      })
    }
    const url = new URL(request.url)
    url.protocol = 'http:'
    const forwarded = new Request(url.href, request)
    // Replaces anything already there.
    forwarded.headers.set(PROXY_SECRET_HEADER, this.proxySecret)
    try {
      return await this.container().getTcpPort(API_PORT).fetch(forwarded)
    } catch {
      this.supervisor.invalidate()
      return apiError(502, 'UNAVAILABLE', 'Product Exit did not respond. Try again in a moment.', {
        'Retry-After': '5',
      })
    }
  }

  /** Called by the cron trigger every minute. */
  async keepAlive(): Promise<void> {
    await this.supervisor.keepAlive()
  }

  private container(): Container {
    const container = this.ctx.container
    if (!container) throw new Error('no container is configured for this Durable Object')
    return container
  }

  private image(): string {
    const image = this.container().images?.['api']
    if (!image) throw new Error('the "api" image is missing from wrangler.jsonc')
    return image
  }

  /** Settings only change with a deploy, which restarts this object. */
  private containerSpec(): Promise<ContainerSpec> {
    this.spec ??= containerSpec(
      this.env,
      this.proxySecret,
      this.image(),
      this.env.INSTANCE_TYPE || DEFAULT_INSTANCE_TYPE,
    )
    return this.spec
  }

  private managed(): ManagedContainer {
    // Set by attach(), which the supervisor always calls before start().
    let spec: ContainerSpec | undefined
    const container = () => this.container()
    return {
      get running() {
        return container().running
      },
      start: () => {
        if (!spec) throw new Error('attach() must run before start()')
        container().start({
          image: this.image(),
          instance: (this.env.INSTANCE_TYPE || DEFAULT_INSTANCE_TYPE) as ContainerStartupOptions['instance'],
          // For Postgres, SMTP, R2 and the partner APIs.
          enableInternet: true,
          env: spec.env,
          labels: { config: spec.hash },
        })
      },
      runningHash: async () => {
        const info = await container().inspect()
        return info ? (info.labels['config'] ?? '') : null
      },
      monitor: () => container().monitor(),
      signal: (signo) => container().signal(signo),
      destroy: () => container().destroy(),
      attach: async (timeoutMs) => {
        spec = await this.containerSpec()
        await container().interceptOutboundHttp(spec.shellHost, this.ctx.exports.ShellGateway)
        if (container().running) await container().setInactivityTimeout(timeoutMs)
      },
      healthy: async (timeoutMs) => {
        try {
          const response = await container()
            .getTcpPort(API_PORT)
            .fetch('http://container/health', { signal: AbortSignal.timeout(timeoutMs) })
          await response.body?.cancel()
          return response.ok
        } catch {
          return false
        }
      },
    }
  }
}

/**
 * Answers the API's request for the SPA shell (WEB_SHELL_URL) from this
 * version's static files, without a trip through the public internet.
 */
export class ShellGateway extends WorkerEntrypoint<Env> {
  override async fetch(request: Request): Promise<Response> {
    const url = new URL(request.url)
    if (request.method !== 'GET' || url.pathname !== '/index.html') {
      return new Response('Not found', { status: 404 })
    }
    return this.env.ASSETS.fetch(new Request(`${url.origin}/index.html`))
  }
}

function api(env: Env): DurableObjectStub<ApiContainer> {
  const locationHint = env.DO_LOCATION_HINT as DurableObjectLocationHint | undefined
  return env.API.getByName(INSTANCE_NAME, locationHint ? { locationHint } : undefined)
}

export default {
  fetch(request: Request, env: Env): Promise<Response> {
    return handleRequest(request, {
      api: { fetch: (forwarded) => api(env).fetch(forwarded) },
      assets: env.ASSETS,
      redirectHttp: env.HTTPS_REDIRECT !== 'false',
      noindex: env.NOINDEX === 'true',
    })
  },

  async scheduled(_event: ScheduledController, env: Env): Promise<void> {
    await api(env).keepAlive()
  },
} satisfies ExportedHandler<Env>

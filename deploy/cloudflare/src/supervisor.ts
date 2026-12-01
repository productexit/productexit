// Keeps the one API container running. The API holds about twenty background
// loops (auctions, the email outbox, escrow sync), so it must run whether or not
// anyone is visiting. Kept apart from the Durable Object so it can be tested.

/** The largest inactivity timeout the platform accepts: six hours. */
export const INACTIVITY_TIMEOUT_MS = 6 * 60 * 60 * 1000
const SIGTERM = 15

export interface Timings {
  /** How long a new container has to start listening. */
  startTimeoutMs: number
  /** How long a stopping container has to drain before it is destroyed. */
  stopTimeoutMs: number
  /** After a failed start, how long to refuse another attempt. */
  cooldownMs: number
  pollMs: number
  healthTimeoutMs: number
  /** Failed keep-alive checks in a row before the container is replaced. */
  maxHealthFailures: number
}

export const DEFAULT_TIMINGS: Timings = {
  startTimeoutMs: 90_000,
  stopTimeoutMs: 30_000,
  cooldownMs: 5_000,
  pollMs: 250,
  healthTimeoutMs: 5_000,
  maxHealthFailures: 3,
}

/** The parts of ctx.container the supervisor uses. */
export interface ManagedContainer {
  readonly running: boolean
  start(): void
  /** The configuration hash the running container was started with. */
  runningHash(): Promise<string | null>
  /** Resolves or rejects when the container exits. */
  monitor(): Promise<void>
  signal(signo: number): void
  destroy(): Promise<void>
  /** Intercepts and the inactivity timeout, set on every attach. */
  attach(inactivityTimeoutMs: number): Promise<void>
  /** Whether the API answers /health. */
  healthy(timeoutMs: number): Promise<boolean>
}

export class Supervisor {
  private pending: Promise<void> | undefined
  private ready = false
  /** Whether this instance has confirmed the running container's settings. */
  private verified = false
  private failures = 0
  private failedAt: number | undefined

  constructor(
    private readonly container: ManagedContainer,
    private readonly hash: () => Promise<string>,
    private readonly timings: Timings = DEFAULT_TIMINGS,
    private readonly log: (message: string) => void = console.log,
  ) {}

  /** Resolves once an up-to-date container is accepting requests. */
  ensureReady(): Promise<void> {
    if (this.ready && this.verified && this.container.running) return Promise.resolve()
    this.pending ??= this.bringUp().finally(() => {
      this.pending = undefined
    })
    return this.pending
  }

  /** Called every minute: starts a stopped container and replaces a hung one. */
  async keepAlive(): Promise<void> {
    await this.ensureReady()
    await this.container.attach(INACTIVITY_TIMEOUT_MS)
    if (await this.container.healthy(this.timings.healthTimeoutMs)) {
      this.failures = 0
      return
    }
    this.failures += 1
    this.log(`API health check failed (${this.failures} in a row)`)
    if (this.failures < this.timings.maxHealthFailures) return
    this.failures = 0
    await this.stop()
    await this.ensureReady()
  }

  /** Forgets that the container was ready, after a request to it failed. */
  invalidate(): void {
    this.ready = false
  }

  private async bringUp(): Promise<void> {
    if (this.failedAt !== undefined && Date.now() - this.failedAt < this.timings.cooldownMs) {
      throw new Error('the API failed to start a moment ago')
    }
    this.ready = false
    try {
      const wanted = await this.hash()
      // A deploy or a changed secret restarts the Durable Object, not the
      // container, so replace a container started with anything else.
      if (this.container.running && !this.verified) {
        const current = await this.container.runningHash()
        if (current !== null && current !== wanted) {
          this.log('replacing the API container: its image or settings changed')
          await this.stop()
        }
      }
      if (!this.container.running) {
        await this.container.attach(INACTIVITY_TIMEOUT_MS)
        this.container.start()
        this.log('started the API container')
      }
      this.watch()
      await this.container.attach(INACTIVITY_TIMEOUT_MS)
      await this.waitUntilHealthy()
      this.verified = true
      this.ready = true
      this.failedAt = undefined
    } catch (error) {
      this.failedAt = Date.now()
      throw error
    }
  }

  private watch(): void {
    const exited = (outcome: string) => {
      this.ready = false
      this.log(`API container ${outcome}`)
    }
    this.container.monitor().then(
      () => exited('exited'),
      (error: unknown) => exited(`stopped: ${error instanceof Error ? error.message : String(error)}`),
    )
  }

  private async waitUntilHealthy(): Promise<void> {
    const deadline = Date.now() + this.timings.startTimeoutMs
    while (Date.now() < deadline) {
      if (!this.container.running) throw new Error('the API container exited while starting')
      if (await this.container.healthy(this.timings.healthTimeoutMs)) return
      await sleep(this.timings.pollMs)
    }
    // Not left running: the next attempt starts a fresh one.
    await this.container.destroy()
    throw new Error('the API did not start listening in time')
  }

  /** SIGTERM, so the API drains and the upload mount is flushed, then destroy. */
  private async stop(): Promise<void> {
    this.ready = false
    this.verified = false
    if (!this.container.running) return
    const exited = this.container.monitor().catch(() => undefined)
    this.container.signal(SIGTERM)
    let timer: ReturnType<typeof setTimeout> | undefined
    await Promise.race([
      exited,
      new Promise<void>((resolve) => {
        timer = setTimeout(resolve, this.timings.stopTimeoutMs)
      }),
    ])
    if (timer !== undefined) clearTimeout(timer)
    if (this.container.running) await this.container.destroy()
  }
}

function sleep(ms: number): Promise<void> {
  return new Promise((resolve) => setTimeout(resolve, ms))
}

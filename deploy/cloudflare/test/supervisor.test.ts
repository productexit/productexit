import { describe, expect, it } from 'vitest'

import { DEFAULT_TIMINGS, Supervisor, type ManagedContainer } from '../src/supervisor'

const timings = {
  ...DEFAULT_TIMINGS,
  startTimeoutMs: 50,
  stopTimeoutMs: 20,
  cooldownMs: 0,
  pollMs: 1,
}

class Fake implements ManagedContainer {
  running = false
  hash: string | null = null
  isHealthy = true
  ignoresSigterm = false
  events: string[] = []
  private exit: Array<() => void> = []
  constructor(public next = 'v1') {}

  start() {
    this.events.push('start')
    this.running = true
    this.hash = this.next
  }
  async runningHash() {
    return this.hash
  }
  monitor() {
    return new Promise<void>((resolve) => this.exit.push(resolve))
  }
  stopped() {
    this.running = false
    for (const resolve of this.exit.splice(0)) resolve()
  }
  signal(signo: number) {
    this.events.push(`signal ${signo}`)
    if (!this.ignoresSigterm) this.stopped()
  }
  async destroy() {
    this.events.push('destroy')
    this.stopped()
  }
  async attach() {}
  async healthy() {
    return this.running && this.isHealthy
  }
}

const supervise = (container: Fake, wanted = () => container.next, t = timings) =>
  new Supervisor(container, async () => wanted(), t, () => {})

describe('Supervisor', () => {
  it('starts one container however many requests arrive', async () => {
    const fake = new Fake()
    const s = supervise(fake)
    await Promise.all([s.ensureReady(), s.ensureReady(), s.keepAlive()])
    await s.ensureReady()
    expect(fake.events).toEqual(['start'])
  })

  it('keeps a running container that is up to date', async () => {
    const fake = new Fake()
    fake.start()
    await supervise(fake).ensureReady()
    expect(fake.events).toEqual(['start'])
  })

  it('replaces a container left over from an earlier deploy, with SIGTERM', async () => {
    const fake = new Fake('v1')
    fake.start()
    fake.next = 'v2'
    await supervise(fake).ensureReady()
    expect(fake.events).toEqual(['start', 'signal 15', 'start'])
    expect(fake.hash).toBe('v2')
  })

  it('destroys a container that ignores SIGTERM', async () => {
    const fake = new Fake('v1')
    fake.start()
    fake.next = 'v2'
    fake.ignoresSigterm = true
    await supervise(fake).ensureReady()
    expect(fake.events).toEqual(['start', 'signal 15', 'destroy', 'start'])
  })

  it('restarts a container that exited', async () => {
    const fake = new Fake()
    const s = supervise(fake)
    await s.ensureReady()
    fake.stopped()
    await s.keepAlive()
    expect(fake.events).toEqual(['start', 'start'])
  })

  it('fails, destroys and can retry when the API never listens', async () => {
    const fake = new Fake()
    fake.isHealthy = false
    const s = supervise(fake)
    await expect(s.ensureReady()).rejects.toThrow('did not start listening')
    expect(fake.events).toEqual(['start', 'destroy'])
    fake.isHealthy = true
    await s.ensureReady()
    expect(fake.running).toBe(true)
  })

  it('does not hammer a failing start', async () => {
    const fake = new Fake()
    fake.isHealthy = false
    const s = supervise(fake, undefined, { ...timings, cooldownMs: 60_000 })
    await expect(s.ensureReady()).rejects.toThrow()
    await expect(s.ensureReady()).rejects.toThrow('a moment ago')
    expect(fake.events.filter((e) => e === 'start')).toHaveLength(1)
  })

  it('replaces a hung container only after repeated failed checks', async () => {
    const fake = new Fake()
    const s = supervise(fake)
    await s.ensureReady()
    fake.isHealthy = false
    await s.keepAlive()
    await s.keepAlive()
    expect(fake.events).toEqual(['start'])
    const third = s.keepAlive()
    setTimeout(() => (fake.isHealthy = true), 5)
    await third
    expect(fake.events).toEqual(['start', 'signal 15', 'start'])
  })

  it('reports a bad configuration', async () => {
    const fake = new Fake()
    const s = new Supervisor(
      fake,
      async () => {
        throw new Error('missing settings: JWT_SECRET')
      },
      timings,
      () => {},
    )
    await expect(s.ensureReady()).rejects.toThrow('JWT_SECRET')
    expect(fake.events).toEqual([])
  })
})

#!/usr/bin/env node
// Local stand-in for the Escrow.com API (versioned paths are not required:
// point ESCROW_API_BASE at this process's origin).
//
//   cd clients/web
//   npm run e2e:escrow-stub
//
// Defaults: listen 0.0.0.0:8099, basic auth api@productexit.test / test-key
// (override with ESCROW_STUB_PORT, ESCROW_API_EMAIL, ESCROW_API_KEY).
//
// The API container must use the same email and key, and an API base it can
// dial. From `make dev` that is http://host.docker.internal:8099 — restart the
// stack so the server process picks the variables up. Then run the money
// tests with E2E_ESCROW_STUB_URL=http://127.0.0.1:8099.
//
// POST /e2e/transactions/:id/fund marks the asset payment secured.
// POST /e2e/transactions/:id/release marks it disbursed to the seller.
// Both require the same basic auth. GET /health does not.

import { createServer } from 'node:http'

const port = Number(process.env.ESCROW_STUB_PORT || 8099)
const email = process.env.ESCROW_API_EMAIL || 'api@productexit.test'
const apiKey = process.env.ESCROW_API_KEY || 'test-key'

const txs = new Map()
const byRef = new Map()
let nextId = 9000

function unauthorized(res) {
  res.writeHead(401, { 'Content-Type': 'application/json', 'WWW-Authenticate': 'Basic realm="escrow-stub"' })
  res.end('{"error":"unauthorized"}')
}

function authorized(req) {
  const header = req.headers.authorization || ''
  if (!header.startsWith('Basic ')) return false
  let decoded = ''
  try {
    decoded = Buffer.from(header.slice(6), 'base64').toString('utf8')
  } catch {
    return false
  }
  const split = decoded.indexOf(':')
  if (split < 0) return false
  return decoded.slice(0, split) === email && decoded.slice(split + 1) === apiKey
}

function send(res, status, body) {
  res.writeHead(status, { 'Content-Type': 'application/json' })
  res.end(JSON.stringify(body))
}

function readBody(req) {
  return new Promise((resolve, reject) => {
    const chunks = []
    let size = 0
    req.on('data', (chunk) => {
      size += chunk.length
      if (size > 1_000_000) {
        reject(new Error('body too large'))
        req.destroy()
        return
      }
      chunks.push(chunk)
    })
    req.on('end', () => resolve(Buffer.concat(chunks).toString('utf8')))
    req.on('error', reject)
  })
}

function prepare(tx) {
  tx.is_cancelled = false
  const parties = Array.isArray(tx.parties) ? tx.parties : []
  for (const party of parties) {
    if (party && party.role === 'broker') party.agreed = true
    if (party && party.customer === 'me') party.customer = email
  }
  const items = Array.isArray(tx.items) ? tx.items : []
  for (const item of items) {
    const schedule = item && Array.isArray(item.schedule) ? item.schedule : []
    for (const step of schedule) {
      if (step && (step.status === undefined || step.status === null)) step.status = {}
    }
  }
}

function assetSchedules(tx) {
  const out = []
  for (const item of tx.items ?? []) {
    if (!item || item.type === 'broker_fee' || item.type === 'partner_fee' || item.type === 'shipping_fee') continue
    for (const step of item.schedule ?? []) out.push(step)
  }
  return out
}

const server = createServer(async (req, res) => {
  const url = new URL(req.url || '/', 'http://127.0.0.1')
  if (req.method === 'GET' && url.pathname === '/health') {
    send(res, 200, { ok: true })
    return
  }
  if (!authorized(req)) {
    unauthorized(res)
    return
  }

  const fund = url.pathname.match(/^\/e2e\/transactions\/(\d+)\/(fund|release)$/)
  if (req.method === 'POST' && fund) {
    const tx = txs.get(Number(fund[1]))
    if (!tx) {
      send(res, 404, { error: 'not found' })
      return
    }
    for (const step of assetSchedules(tx)) {
      step.status = step.status || {}
      step.status.secured = true
      if (fund[2] === 'release') step.status.disbursed_to_beneficiary = true
    }
    send(res, 200, { id: tx.id, action: fund[2] })
    return
  }

  if (req.method === 'POST' && url.pathname === '/transaction') {
    let tx
    try {
      tx = JSON.parse(await readBody(req))
    } catch {
      send(res, 400, {})
      return
    }
    if (!tx || typeof tx !== 'object' || Array.isArray(tx)) {
      send(res, 400, {})
      return
    }
    nextId += 1
    tx.id = nextId
    prepare(tx)
    txs.set(tx.id, tx)
    if (typeof tx.reference === 'string') byRef.set(tx.reference, tx.id)
    send(res, 201, tx)
    return
  }

  if (req.method === 'GET' && url.pathname.startsWith('/transaction/reference/')) {
    const reference = decodeURIComponent(url.pathname.slice('/transaction/reference/'.length))
    const id = byRef.get(reference)
    if (!id || !txs.has(id)) {
      send(res, 404, { error: 'not found' })
      return
    }
    send(res, 200, txs.get(id))
    return
  }

  if (req.method === 'GET' && url.pathname.startsWith('/transaction/')) {
    const id = Number(decodeURIComponent(url.pathname.slice('/transaction/'.length)))
    const tx = txs.get(id)
    if (!tx) {
      send(res, 404, { error: 'not found' })
      return
    }
    send(res, 200, tx)
    return
  }

  send(res, 404, {})
})

server.listen(port, '0.0.0.0', () => {
  process.stdout.write(`escrow stub listening on :${port} as ${email}\n`)
})

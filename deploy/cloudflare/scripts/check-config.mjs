// Refuses to deploy an environment that still has placeholders, or that shares
// a hostname or bucket with the other one. Usage:
//   node scripts/check-config.mjs staging|production [path/to/wrangler.jsonc]

import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { argv, exit } from 'node:process'
import { unstable_readConfig as readConfig } from 'wrangler'

const ENVIRONMENTS = ['staging', 'production']
const name = argv[2]
if (!ENVIRONMENTS.includes(name)) {
  console.error('usage: node scripts/check-config.mjs staging|production')
  exit(2)
}

const config = argv[3]
  ? resolve(argv[3])
  : new URL('../wrangler.jsonc', import.meta.url).pathname
// Fail early with a readable message on a file that doesn't parse.
readFileSync(config)
const [wanted, other] = [name, ENVIRONMENTS.find((e) => e !== name)].map((env) =>
  readConfig({ config, env }),
)

const problems = []
const vars = wanted.vars ?? {}
for (const [key, value] of Object.entries(vars)) {
  if (/<[A-Z_]+>/.test(String(value))) problems.push(`${key} still holds a placeholder: ${value}`)
}
const hosts = (wanted.routes ?? []).map((r) => (typeof r === 'string' ? r : r.pattern))
let origin
try {
  origin = new URL(vars.PUBLIC_WEB_ORIGIN)
} catch {
  problems.push('PUBLIC_WEB_ORIGIN is not a URL')
}
if (origin) {
  if (origin.protocol !== 'https:' || origin.origin !== vars.PUBLIC_WEB_ORIGIN) {
    problems.push('PUBLIC_WEB_ORIGIN must be https://host with no path or trailing slash')
  }
  if (!hosts.includes(origin.host)) problems.push(`routes does not include ${origin.host}`)
}
for (const host of hosts) {
  if (/(^|\.)example\.(com|org|net)$/.test(host)) problems.push(`route ${host} is a placeholder`)
}
for (const key of ['PUBLIC_WEB_ORIGIN', 'S3_BUCKET']) {
  if (vars[key] && vars[key] === other.vars?.[key]) {
    problems.push(`${key} is the same in staging and production`)
  }
}
for (const key of ['ALLOW_INSECURE_DATABASE', 'HTTPS_REDIRECT']) {
  if (key in vars) problems.push(`${key} is for local development only`)
}
if (name === 'staging' && !String(vars.ESCROW_API_BASE ?? '').includes('escrow-sandbox.com')) {
  problems.push('staging must set ESCROW_API_BASE to the Escrow.com sandbox')
}
if (name === 'production' && vars.NOINDEX === 'true') problems.push('production has NOINDEX on')

if (problems.length > 0) {
  console.error(`wrangler.jsonc is not ready for ${name}:\n- ${problems.join('\n- ')}`)
  exit(1)
}
console.log(`wrangler.jsonc: ${name} looks ready (${vars.PUBLIC_WEB_ORIGIN})`)

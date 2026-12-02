import { execFileSync } from 'node:child_process'
import { existsSync } from 'node:fs'
import { dirname, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

// Repo root, so `docker compose exec` attaches to the `make dev` project.
function repoRootFrom(start: string): string {
  let dir = start
  for (let i = 0; i < 8; i++) {
    if (existsSync(resolve(dir, 'docker-compose.yml'))) return dir
    const parent = dirname(dir)
    if (parent === dir) break
    dir = parent
  }
  throw new Error(`docker-compose.yml not found above ${start}`)
}

const repoRoot = repoRootFrom(dirname(fileURLToPath(import.meta.url)))

const uuidPattern = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i
const domainPattern = /^e2e-[a-z0-9]+\.example\.com$/

function assertUuid(id: string): string {
  if (!uuidPattern.test(id)) throw new Error(`refusing a non-uuid product id: ${id}`)
  return id
}

function assertDomain(domain: string): string {
  if (!domainPattern.test(domain) || domain.length > 200) throw new Error(`refusing domain ${domain}`)
  return domain
}

function run(command: string, args: string[], cwd: string | undefined, input: string): void {
  try {
    execFileSync(command, args, { cwd, input, encoding: 'utf8', stdio: ['pipe', 'pipe', 'pipe'] })
  } catch (err) {
    const failure = err as { stderr?: string; stdout?: string; message?: string }
    const detail = [failure.stderr, failure.stdout, failure.message].filter(Boolean).join('\n')
    throw new Error(detail)
  }
}

// Publish requires a passed domain check, and the API only passes one when the
// TXT record is on the public DNS. These statements are what CheckDomain
// writes. They run against the dev database: E2E_DATABASE_URL via psql, or
// `docker compose exec` into the `make dev` Postgres.
function execSql(sql: string, vars: Record<string, string>): void {
  const args = ['-v', 'ON_ERROR_STOP=1']
  for (const [key, value] of Object.entries(vars)) {
    if (!/^[a-z_]+$/.test(key)) throw new Error(`bad sql variable ${key}`)
    args.push('-v', `${key}=${value}`)
  }
  // psql does not substitute :'variables' inside -c. The script goes on stdin.
  const url = process.env.E2E_DATABASE_URL
  if (url) {
    run('psql', [url, ...args], undefined, sql)
    return
  }
  try {
    run(
      'docker',
      ['compose', '-f', 'docker-compose.yml', '-f', 'docker-compose.dev.yml', 'exec', '-T', 'postgres', 'psql', '-U', 'productexit', '-d', 'productexit', ...args],
      repoRoot,
      sql,
    )
  } catch (err) {
    const reason = err instanceof Error ? err.message : String(err)
    throw new Error(
      `Could not reach the dev database.\n${reason}\n` +
        'Start the stack with `make dev`, or set E2E_DATABASE_URL to its Postgres URL. ' +
        'Publishing needs a passed domain row; the public TXT check cannot be completed from this test.',
    )
  }
}

const dealIds = `(SELECT id FROM deals WHERE listing_id IN (SELECT id FROM listings WHERE product_id = :'product_id'::uuid))`
const listingIds = `(SELECT id FROM listings WHERE product_id = :'product_id'::uuid)`

// Removes a product the money tests created, including offers, bids and deals.
// The Studio delete API refuses a product once anyone has offered or bid.
export function deleteProduct(productId: string): void {
  const id = assertUuid(productId)
  execSql(
    `BEGIN;
     DELETE FROM service_requests WHERE deal_id IN ${dealIds};
     DELETE FROM referral_rewards WHERE deal_id IN ${dealIds};
     DELETE FROM deal_fee_receivables WHERE deal_id IN ${dealIds};
     DELETE FROM case_studies WHERE deal_id IN ${dealIds};
     DELETE FROM escrow_transactions WHERE deal_id IN ${dealIds};
     DELETE FROM deals WHERE listing_id IN ${listingIds};
     UPDATE offers SET parent_offer_id = NULL WHERE listing_id IN ${listingIds};
     DELETE FROM bids WHERE listing_id IN ${listingIds};
     DELETE FROM offers WHERE listing_id IN ${listingIds};
     DELETE FROM valuation_reports WHERE product_id = :'product_id'::uuid;
     DELETE FROM listings WHERE product_id = :'product_id'::uuid;
     DELETE FROM products WHERE id = :'product_id'::uuid;
     COMMIT;`,
    { product_id: id },
  )
}

// Records a passed domain check for a fresh product. domain must be unique.
export function markDomainVerified(productId: string, domain: string): void {
  execSql(
    `INSERT INTO product_sources (product_id, kind, external_ref, connected_at, last_synced_at)
     VALUES (:'product_id'::uuid, 'domain', :'domain', now(), now())
     ON CONFLICT (product_id, kind) DO UPDATE
         SET external_ref = EXCLUDED.external_ref, last_synced_at = now(), disconnected_at = NULL;
     INSERT INTO product_verifications (product_id, kind, status, detail, verified_at)
     VALUES (:'product_id'::uuid, 'domain', 'passed', :'domain' || ' · DNS TXT record', now())
     ON CONFLICT (product_id, kind) DO UPDATE
         SET status = 'passed', detail = EXCLUDED.detail, verified_at = now();
     DELETE FROM domain_challenges WHERE product_id = :'product_id'::uuid;`,
    { product_id: assertUuid(productId), domain: assertDomain(domain) },
  )
}

const a11yAdminPattern = /^a11y-admin@productexit\.invalid$/

// Makes the a11y scan's own account an admin with a verified address and no
// second factor, so the test can enrol a fresh TOTP secret it knows. Only the
// dedicated a11y account is touched; a missing account is a no-op.
export function prepareA11yAdmin(email: string): void {
  if (!a11yAdminPattern.test(email)) throw new Error(`refusing to change ${email}`)
  execSql(
    `BEGIN;
     UPDATE users SET platform_role = 'admin', email_verified_at = COALESCE(email_verified_at, now())
      WHERE email = :'email';
     DELETE FROM mfa_recovery_codes WHERE user_id IN (SELECT id FROM users WHERE email = :'email');
     DELETE FROM user_mfa WHERE user_id IN (SELECT id FROM users WHERE email = :'email');
     COMMIT;`,
    { email },
  )
}

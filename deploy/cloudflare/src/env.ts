// Bindings, variables and secrets. wrangler.jsonc sets the variables; secrets
// are set with `wrangler secret put` (docs/DEPLOYMENT-cloudflare.md).

/** Settings the API container needs. Startup fails without them. */
export const REQUIRED_SETTINGS = [
  'PUBLIC_WEB_ORIGIN',
  'R2_ENDPOINT',
  'S3_BUCKET',
  // Secrets.
  'DATABASE_URL',
  'JWT_SECRET',
  'SETTINGS_ENCRYPTION_KEY',
  'S3_ACCESS_KEY_ID',
  'S3_SECRET_ACCESS_KEY',
] as const

/**
 * Passed to the container when set, as a variable or a secret. Integration
 * credentials can instead be entered in Admin, Integrations, which wins.
 */
export const OPTIONAL_SETTINGS = [
  'ACCESS_TOKEN_TTL',
  'REFRESH_TOKEN_TTL',
  'ADMIN_EMAIL',
  'BOOTSTRAP_ADMIN_EMAIL',
  'DATABASE_CA_PEM',
  'DB_MAX_CONNS',
  'DB_MIN_CONNS',
  'DB_STATEMENT_TIMEOUT',
  'DB_IDLE_IN_TX_TIMEOUT',
  'SMTP_HOST',
  'SMTP_PORT',
  'SMTP_USERNAME',
  'SMTP_PASSWORD',
  'SMTP_REQUIRE_TLS',
  'EMAIL_FROM',
  'STRIPE_SECRET_KEY',
  'STRIPE_WEBHOOK_SECRET',
  'STRIPE_API_BASE',
  'STRIPE_CONNECT_CLIENT_ID',
  'STRIPE_CONNECT_WEBHOOK_SECRET',
  'CHECKR_API_KEY',
  'CHECKR_API_BASE',
  'CHECKR_PACKAGE',
  'CHECKR_NODE',
  'CHECKR_WEBHOOK_SECRET',
  'ESCROW_API_EMAIL',
  'ESCROW_API_KEY',
  'ESCROW_API_BASE',
  'ESCROW_WEBHOOK_TOKEN',
  'ESCROW_WEBHOOK_TOKEN_PREVIOUS',
  'GITHUB_APP_ID',
  'GITHUB_APP_SLUG',
  'GITHUB_APP_PRIVATE_KEY',
  'GITHUB_CLIENT_ID',
  'GITHUB_CLIENT_SECRET',
  'GITHUB_WEBHOOK_SECRET',
  'GITHUB_API_BASE',
  'GITHUB_WEB_BASE',
  'RESEND_WEBHOOK_SECRET',
  'PLAUSIBLE_API_BASE',
  'META_PAGE_ID',
  'META_PAGE_ACCESS_TOKEN',
  'META_APP_SECRET',
  'META_AD_ACCOUNT_ID',
  'META_SYSTEM_USER_TOKEN',
  'META_INSTAGRAM_ACTOR_ID',
  'X_API_KEY',
  'X_API_SECRET',
  'X_ACCESS_TOKEN',
  'X_ACCESS_SECRET',
  'TURNSTILE_SITE_KEY',
  'TURNSTILE_SECRET_KEY',
  // Monitoring (docs/MONITORING.md). Set METRICS_TOKEN as a secret.
  'SENTRY_DSN',
  'SENTRY_ENVIRONMENT',
  'SENTRY_RELEASE',
  'METRICS_TOKEN',
  // Read by nothing. Set or change it to restart the container.
  'RESTART_TOKEN',
] as const

/** Settings for the Worker itself, plus the local-development escape hatch. */
export interface WorkerSettings {
  INSTANCE_TYPE?: string
  DO_LOCATION_HINT?: string
  HTTPS_REDIRECT?: string
  NOINDEX?: string
  /** "true" only in local development: lets the container use plain Postgres. */
  ALLOW_INSECURE_DATABASE?: string
}

export type ContainerSettings = Partial<
  Record<(typeof REQUIRED_SETTINGS)[number] | (typeof OPTIONAL_SETTINGS)[number], string>
>

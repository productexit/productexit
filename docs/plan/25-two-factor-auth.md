# 25 · Two-factor authentication

**Priority:** P3 · **Size:** M · **Depends on:** —

## Goal

Accounts that move hundreds of thousands of dollars are protected by more than a password.

## Stories

### 25.1 Authenticator app (TOTP)

*As a user, I want to enable two-factor login with an authenticator app.*

**Acceptance criteria**
- Settings → Security → "Enable two-factor":
  - shows a QR code (`otpauth://` URI, issuer "Product Exit") and a manual key
  - the user confirms by entering a code
  - the page then shows 10 one-time recovery codes once, with download and copy options
- `user_mfa (user_id PK, totp_secret_encrypted, enabled_at, last_used_step)`. The secret is AES-GCM encrypted with the settings key. Codes use 30-second steps, accept ±1 step of drift, and can't be reused (track `last_used_step`).
- Recovery codes are stored as argon2id hashes and each can be used once.
- Use `github.com/pquerna/otp`.

### 25.2 Login challenge

**Acceptance criteria**
- `POST /auth/login` for a user with two-factor returns `200 {mfaRequired: true, mfaToken}`. `mfaToken` is a 5-minute signed token and grants **no** access.
- `POST /auth/login/mfa {mfaToken, code | recoveryCode}` issues the session.
- Challenge attempts are rate limited (epic 04): 5 per `mfaToken`, 20 per hour per user.
- The refresh flow is unchanged. Refresh tokens already prove the earlier login.

### 25.3 Step-up for sensitive actions

**Acceptance criteria**
- These require a fresh second factor (within 10 minutes) when two-factor is enabled:
  - changing email or password
  - disabling two-factor
  - signing deal agreements
  - starting escrow
  - accepting an offer
  - changing payout or referral details
- Admins **must** enable two-factor. The admin portal returns `403 MFA_REQUIRED` until they have.
- `platform_settings.mfa_required_above_cents`: optionally require two-factor for any deal at or above this amount.

### 25.4 Recovery

**Acceptance criteria**
- Disabling two-factor needs a code or a recovery code. Support can reset two-factor only after identity re-verification through Stripe Identity. This is logged, and the user is emailed.

## Out of scope

- Passkeys and WebAuthn (good follow-up).
- SMS codes (deliberately excluded because of SIM-swap risk).

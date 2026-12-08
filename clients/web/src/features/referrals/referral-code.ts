/**
 * The referral code from a /r/<code> link. The server redirects to
 * /signup?referral=<code> (no cookie, L-7); the signup page keeps the code in
 * sessionStorage for this tab, so it survives a detour through /login, and
 * sends it as referralCode. It is cleared once signup succeeds. The query
 * name is not "ref", which listing pages use for the analytics source.
 */
export const referralParam = 'referral'
const referralKey = 'productexit.referralCode'
const codeShape = /^[A-Za-z0-9]{8}$/

/** A code with the shape the server accepts, or '' for anything else. */
export function normaliseReferralCode(raw: string | null | undefined): string {
  const code = (raw ?? '').trim()
  return codeShape.test(code) ? code : ''
}

export function storeReferralCode(raw: string | null | undefined): string {
  const code = normaliseReferralCode(raw)
  if (!code) return ''
  try {
    sessionStorage.setItem(referralKey, code)
  } catch {
    // Storage can be blocked; the copy the page holds still goes with signup.
  }
  return code
}

export function readReferralCode(): string {
  try {
    return normaliseReferralCode(sessionStorage.getItem(referralKey))
  } catch {
    return ''
  }
}

export function clearReferralCode(): void {
  try {
    sessionStorage.removeItem(referralKey)
  } catch {
    // Storage is blocked. Nothing to remove.
  }
}

/** The code in this URL's query, stored for the tab, else the one already stored. */
export function captureReferralCode(params: URLSearchParams): string {
  return storeReferralCode(params.get(referralParam)) || readReferralCode()
}

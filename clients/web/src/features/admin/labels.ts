import type { KYCStatus, PlatformRole } from '../../lib/schemas'

export function roleLabel(role: PlatformRole): string {
  switch (role) {
    case 'user':
      return 'User'
    case 'support':
      return 'Support'
    case 'admin':
      return 'Admin'
    default: {
      const exhaustive: never = role
      return exhaustive
    }
  }
}

/** Where someone's identity check (Stripe Identity) stands. */
export function identityLabel(status: KYCStatus): string {
  switch (status) {
    case 'verified':
      return 'Verified'
    case 'pending':
      return 'Pending'
    case 'rejected':
      return 'Failed'
    case 'unverified':
      return 'Not verified'
    default: {
      const exhaustive: never = status
      return exhaustive
    }
  }
}

/** Audit actions as a sentence an admin can read. Unknown ones show as written. */
export function auditLabel(action: string): string {
  switch (action) {
    case 'user.suspended':
      return 'Suspended'
    case 'user.reinstated':
      return 'Reinstated'
    case 'user.role_changed':
      return 'Role changed'
    case 'user.suspension_email':
      return 'Suspension email'
    case 'user.reinstatement_email':
      return 'Reinstatement email'
    case 'email.suppressed':
      return 'Email suppressed'
    case 'email.suppression_cleared':
      return 'Email suppression cleared'
    case 'referral.reward_rate_set':
      return 'Referral share changed'
    case 'billing.success_fee_waiver_set':
      return 'Success fee waiver changed'
    default:
      return action
  }
}

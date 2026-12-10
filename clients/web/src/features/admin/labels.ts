import type { PlatformRole } from '../../lib/schemas'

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

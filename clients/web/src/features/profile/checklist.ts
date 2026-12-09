import type { User } from '../../lib/schemas'

export const minAboutLength = 150
export const minExpertise = 3

export type ProfileStepKey = 'name' | 'photo' | 'about' | 'expertise' | 'identity' | 'background'

export type ProfileStep = {
  key: ProfileStepKey
  title: string
  detail: string
  done: boolean
  /** Id of the section on the profile page that completes this step. */
  target: string
}

/**
 * The steps that make a seller look trustworthy to buyers. Each one is derived
 * from the saved profile, so it checks itself off once the change is saved.
 */
export function profileChecklist(user: User, { backgroundChecks = true }: { backgroundChecks?: boolean } = {}): ProfileStep[] {
  const aboutLength = user.about.trim().length
  const expertise = user.expertise.length
  const steps: ProfileStep[] = [
    {
      key: 'name',
      title: 'Use your real name',
      detail: 'Buyers are more likely to make an offer to a person they can name.',
      done: user.firstName.trim() !== '' && user.lastName.trim() !== '',
      target: 'profile-basics',
    },
    {
      key: 'photo',
      title: 'Add a photo of your face',
      detail: 'A clear headshot makes your listings feel less anonymous.',
      done: user.avatarUrl !== '',
      target: 'profile-photo',
    },
    {
      key: 'about',
      title: 'Write a short bio',
      detail:
        aboutLength >= minAboutLength
          ? 'Say what you build and how you hand over a product.'
          : `Say what you build and how you hand over a product. ${aboutLength} of ${minAboutLength} characters.`,
      done: aboutLength >= minAboutLength,
      target: 'profile-about',
    },
    {
      key: 'expertise',
      title: `List at least ${minExpertise} qualifications`,
      detail:
        expertise >= minExpertise
          ? 'Your skills show buyers you can support the handover.'
          : `Your skills show buyers you can support the handover. ${expertise} of ${minExpertise} added.`,
      done: expertise >= minExpertise,
      target: 'profile-expertise',
    },
    {
      key: 'identity',
      title: 'Verify your identity',
      detail: 'Stripe checks your government ID and a selfie. Adds the identity badge next to your name.',
      done: user.kycStatus === 'verified',
      target: 'profile-identity',
    },
    {
      key: 'background',
      title: 'Pass a background check',
      detail: 'A clear Checkr result adds the green check next to your name.',
      done: user.backgroundCheckStatus === 'clear',
      target: 'profile-background',
    },
  ]
  return backgroundChecks ? steps : steps.filter((s) => s.key !== 'background')
}

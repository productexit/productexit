import { z } from '../../lib/zod-config'

export const SOCIAL_PLATFORMS = ['github', 'x', 'instagram', 'facebook', 'tiktok', 'youtube'] as const
export const socialPlatformSchema = z.enum(SOCIAL_PLATFORMS)
export type SocialPlatform = z.infer<typeof socialPlatformSchema>

export const socialLinkSchema = z.object({ platform: socialPlatformSchema, url: z.string() })
export type SocialLink = z.infer<typeof socialLinkSchema>

export const labeledLinkSchema = z.object({ label: z.string(), url: z.string() })
export type LabeledLink = z.infer<typeof labeledLinkSchema>

export const MAX_LABELED_LINKS = 10
export const MAX_LINK_LABEL = 40

export function socialLabel(p: SocialPlatform): string {
  switch (p) {
    case 'github':
      return 'GitHub'
    case 'x':
      return 'X'
    case 'instagram':
      return 'Instagram'
    case 'facebook':
      return 'Facebook'
    case 'tiktok':
      return 'TikTok'
    case 'youtube':
      return 'YouTube'
    default: {
      const never: never = p
      return never
    }
  }
}

export function socialPlaceholder(p: SocialPlatform): string {
  switch (p) {
    case 'github':
      return 'https://github.com/yourname'
    case 'x':
      return 'https://x.com/yourname'
    case 'instagram':
      return 'https://instagram.com/yourname'
    case 'facebook':
      return 'https://facebook.com/yourpage'
    case 'tiktok':
      return 'https://tiktok.com/@yourname'
    case 'youtube':
      return 'https://youtube.com/@yourchannel'
    default: {
      const never: never = p
      return never
    }
  }
}

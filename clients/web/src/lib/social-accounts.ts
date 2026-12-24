export type SocialAccount = { platform: 'x' | 'instagram' | 'linkedin' | 'tiktok' | 'youtube'; label: string; url: string }

/** Product Exit's own accounts, linked from the footer. Add one only once its address is confirmed. */
export const SOCIAL_ACCOUNTS: SocialAccount[] = [
  { platform: 'x', label: 'X', url: 'https://x.com/Product_Exit' },
  { platform: 'instagram', label: 'Instagram', url: 'https://www.instagram.com/productexit/' },
  { platform: 'linkedin', label: 'LinkedIn', url: 'https://www.linkedin.com/company/product-exit' },
]

import { z } from '../../lib/zod-config'

const time = z.iso.datetime({ offset: true })
const languageSchema = z.object({ name: z.string(), shareBps: z.number().int() })

/** The public "Code" card on a listing, verified through GitHub. */
export const listingCodeSchema = z.object({
  verified: z.boolean(),
  languages: z.array(languageSchema),
  commits30d: z.number().int(),
  commits90d: z.number().int(),
  lastCommitAt: time.nullable(),
  contributors: z.number().int(),
  repoAgeMonths: z.number().int(),
  openIssues: z.number().int(),
  approxLines: z.number().int(),
  ciConfigured: z.boolean(),
  repoNames: z.array(z.string()),
  syncedAt: time.nullable(),
})
export type ListingCode = z.infer<typeof listingCodeSchema>

export const githubRepoSchema = z.object({
  repoId: z.number().int(),
  installationId: z.number().int(),
  fullName: z.string(),
  private: z.boolean(),
  showName: z.boolean(),
  languages: z.array(languageSchema),
  commits30d: z.number().int().nullable(),
  commits90d: z.number().int().nullable(),
  lastCommitAt: time.nullable(),
  contributors: z.number().int().nullable(),
  repoCreatedAt: time.nullable(),
  openIssues: z.number().int().nullable(),
  ciConfigured: z.boolean().nullable(),
  syncedAt: time.nullable(),
  syncError: z.string(),
})
export type GitHubRepo = z.infer<typeof githubRepoSchema>

export const githubSettingsSchema = z.object({
  configured: z.boolean(),
  installations: z.array(z.object({ id: z.number().int(), accountLogin: z.string(), accountType: z.string() })),
  available: z.array(
    z.object({
      repoId: z.number().int(),
      installationId: z.number().int(),
      fullName: z.string(),
      private: z.boolean(),
      linked: z.boolean(),
    }),
  ),
  repos: z.array(githubRepoSchema),
  suggestedTechStack: z.array(z.string()),
})
export type GitHubSettings = z.infer<typeof githubSettingsSchema>

export const githubIdentitySchema = z.object({ login: z.string(), linkedAt: time })

export const myGitHubSchema = z.object({
  configured: z.boolean(),
  identity: githubIdentitySchema.nullable(),
})
export type MyGitHub = z.infer<typeof myGitHubSchema>

export const githubUrlSchema = z.object({ url: z.url({ protocol: /^https?$/ }) })

export const githubCallbackSchema = z.object({
  purpose: z.enum(['install', 'link']),
  productId: z.uuid().nullable(),
  login: z.string(),
})
export type GitHubCallbackResult = z.infer<typeof githubCallbackSchema>

import { z } from '../../lib/zod-config'

export const mediaImageSchema = z.object({ id: z.uuid(), url: z.string() })
export type MediaImage = z.infer<typeof mediaImageSchema>

export const mediaVideoSchema = z.object({
  provider: z.enum(['youtube', 'vimeo', 'loom']),
  url: z.string(),
  embedUrl: z.string(),
})
export type MediaVideo = z.infer<typeof mediaVideoSchema>

export const MAX_GALLERY_IMAGES = 12

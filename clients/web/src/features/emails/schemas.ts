import { z } from '../../lib/zod-config'

const dateTime = z.iso.datetime({ offset: true })

export const blockTypes = ['heading', 'text', 'button', 'image', 'stats', 'box', 'apps', 'divider', 'spacer'] as const
export type BlockType = (typeof blockTypes)[number]

/** One piece of an email. Which fields count depends on the type; a missing color or size means the design's own. */
export type Block = {
  type: BlockType
  text?: string | undefined
  label?: string | undefined
  url?: string | undefined
  src?: string | undefined
  alt?: string | undefined
  align?: string | undefined
  color?: string | undefined
  textColor?: string | undefined
  borderColor?: string | undefined
  size?: number | undefined
  width?: number | undefined
  height?: number | undefined
  spaceAbove?: number | undefined
  spaceBelow?: number | undefined
  full?: boolean | undefined
  paste?: boolean | undefined
  showIf?: string | undefined
  stats?: { value: string; label: string }[] | undefined
  blocks?: Block[] | undefined
}

const text = z.string().optional()
const int = z.number().int().optional()

const blockSchema: z.ZodType<Block> = z.object({
  type: z.enum(blockTypes),
  text, label: text, url: text, src: text, alt: text, align: text, color: text, textColor: text, borderColor: text, showIf: text,
  size: int, width: int, height: int, spaceAbove: int, spaceBelow: int,
  full: z.boolean().optional(),
  paste: z.boolean().optional(),
  stats: z.array(z.object({ value: z.string(), label: z.string() })).optional(),
  blocks: z.lazy(() => z.array(blockSchema)).optional(),
})

export const emailTemplateSchema = z.object({
  key: z.string(),
  name: z.string(),
  description: z.string(),
  group: z.string(),
  variables: z.array(z.object({ name: z.string(), help: z.string() })),
  subject: z.string(),
  body: z.string(),
  blocks: z.array(blockSchema),
  defaultSubject: z.string(),
  defaultBody: z.string(),
  defaultBlocks: z.array(blockSchema),
  blocksSaved: z.boolean(),
  editable: z.boolean(),
  customized: z.boolean(),
  updatedAt: dateTime.nullable(),
})
export type EmailTemplate = z.infer<typeof emailTemplateSchema>
export type EmailVariable = EmailTemplate['variables'][number]

export const emailTemplateListSchema = z.object({ templates: z.array(emailTemplateSchema), emailConfigured: z.boolean() })

export const emailPreviewSchema = z.object({ subject: z.string(), body: z.string(), html: z.string() })
export type EmailPreview = z.infer<typeof emailPreviewSchema>

export const testEmailSchema = z.object({ sentTo: z.string() })

export const emailDesignSchema = z.object({
  logoUrl: z.string(),
  logoAlt: z.string(),
  logoWidth: z.number().int(),
  headerAlign: z.enum(['left', 'center', 'right']),
  pageColor: z.string(),
  contentColor: z.string(),
  headerColor: z.string(),
  headerTextColor: z.string(),
  textColor: z.string(),
  linkColor: z.string(),
  buttonColor: z.string(),
  buttonTextColor: z.string(),
  font: z.string(),
  buttonRadius: z.number().int(),
  contentRadius: z.number().int(),
  footerText: z.string(),
})
export type EmailDesign = z.infer<typeof emailDesignSchema>

export const emailDesignViewSchema = z.object({
  design: emailDesignSchema,
  defaultDesign: emailDesignSchema,
  fonts: z.array(z.object({ key: z.string(), label: z.string() })),
  customized: z.boolean(),
  updatedAt: dateTime.nullable(),
})
export type EmailDesignView = z.infer<typeof emailDesignViewSchema>

export const emailImageSchema = z.object({ url: z.string() })

export const emailDeliverySchema = z.object({
  id: z.uuid(),
  templateKey: z.string(),
  recipient: z.string(),
  status: z.enum(['pending', 'sent', 'failed', 'skipped']),
  attempts: z.number().int(),
  lastError: z.string(),
  sendAfter: dateTime,
  sentAt: dateTime.nullable(),
  createdAt: dateTime,
})
export type EmailDelivery = z.infer<typeof emailDeliverySchema>

export const emailDeliveryListSchema = z.object({ deliveries: z.array(emailDeliverySchema) })
export const emailRequeueSchema = z.object({ requeued: z.number().int() })

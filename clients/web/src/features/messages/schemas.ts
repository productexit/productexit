import { z } from '../../lib/zod-config'
import type { components } from '../../lib/generated/openapi-types'
import { buyerSummarySchema } from '../buyers/schemas'

const time = z.iso.datetime({ offset: true })

export const attachmentSchema = z.object({
  id: z.uuid(),
  filename: z.string(),
  contentType: z.string(),
  sizeBytes: z.number().int(),
  previewable: z.boolean(),
})
export type Attachment = z.infer<typeof attachmentSchema>

export const chatMessageSchema = z.object({
  id: z.uuid(),
  senderId: z.uuid(),
  body: z.string(),
  createdAt: time,
  likeCount: z.number().int(),
  likedByMe: z.boolean(),
  reportedByMe: z.boolean(),
  removed: z.boolean(),
  attachments: z.array(attachmentSchema),
})
export type ChatMessage = z.infer<typeof chatMessageSchema>

const summaryShape = {
  id: z.uuid(),
  listingId: z.uuid(),
  listingName: z.string(),
  role: z.enum(['buyer', 'seller']),
  other: z.object({ id: z.uuid(), displayName: z.string(), avatarUrl: z.string() }),
  lastMessage: z.string(),
  lastMessageAt: time,
  unreadCount: z.number().int(),
}
export const conversationSummarySchema = z.object(summaryShape)
export type ConversationSummary = z.infer<typeof conversationSummarySchema>

export const conversationSchema = z.object({
  ...summaryShape,
  messages: z.array(chatMessageSchema),
  buyer: buyerSummarySchema.nullable(),
  blockedByMe: z.boolean(),
})
export type Conversation = z.infer<typeof conversationSchema>

export const reportReasonSchema = z.enum(['spam', 'harassment', 'scam', 'inappropriate', 'other'])
export type ReportReason = z.infer<typeof reportReasonSchema>

export const sentMessageSchema = z.object({ conversationId: z.uuid(), messageId: z.uuid() })

/** Limits the server enforces; checked here too so people hear about them before uploading. */
export const MAX_FILES = 5
export const MAX_FILE_BYTES = 10 * 1024 * 1024
export const MAX_BODY_CHARS = 4000

type Same<A, B> = [A] extends [B] ? ([B] extends [A] ? true : false) : false
type Api = components['schemas']
export const contractMatches = {
  conversation: true satisfies Same<Conversation, Api['Conversation']>,
  summary: true satisfies Same<ConversationSummary, Api['ConversationSummary']>,
  message: true satisfies Same<ChatMessage, Api['ChatMessage']>,
}

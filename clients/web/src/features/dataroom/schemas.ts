import { z } from '../../lib/zod-config'

const time = z.iso.datetime({ offset: true })

export const dataRoomAccessSchema = z.enum(['nda', 'loi', 'seller_only'])
export type DataRoomAccess = z.infer<typeof dataRoomAccessSchema>

export const questionStatusSchema = z.enum(['open', 'answered', 'closed'])
export type QuestionStatus = z.infer<typeof questionStatusSchema>

export interface DataRoomFile {
  id: string
  name: string
  mime: string
  size: number
  sha256: string
  uploadedBy: string
  createdAt: string
  new: boolean
  versions?: DataRoomFile[]
}

export const dataRoomFileSchema: z.ZodType<DataRoomFile> = z.object({
  id: z.uuid(),
  name: z.string(),
  mime: z.string(),
  size: z.number(),
  sha256: z.string(),
  uploadedBy: z.uuid(),
  createdAt: time,
  new: z.boolean(),
  versions: z.array(z.lazy(() => dataRoomFileSchema)).optional(),
})

const grantSchema = z.object({
  userId: z.uuid(),
  displayName: z.string(),
  createdAt: time,
})

export const dataRoomFolderSchema = z.object({
  id: z.uuid(),
  name: z.string(),
  position: z.number(),
  access: dataRoomAccessSchema,
  viewOnly: z.boolean(),
  files: z.array(dataRoomFileSchema),
  grants: z.array(grantSchema).optional(),
})
export type DataRoomFolder = z.infer<typeof dataRoomFolderSchema>

const questionFileSchema = z.object({
  id: z.uuid(),
  name: z.string(),
  mime: z.string(),
  size: z.number(),
})

export const ddQuestionSchema = z.object({
  id: z.uuid(),
  dealId: z.uuid().nullable(),
  askedBy: z.uuid(),
  askerName: z.string(),
  folderId: z.uuid().nullable(),
  folderName: z.string(),
  question: z.string(),
  answer: z.string(),
  answeredAt: time.nullable(),
  status: questionStatusSchema,
  createdAt: time,
  files: z.array(questionFileSchema),
})
export type DDQuestion = z.infer<typeof ddQuestionSchema>

export const dataRoomSchema = z.object({
  productId: z.uuid(),
  ndaMode: z.enum(['none', 'builtin', 'custom']),
  hint: z.string(),
  canAsk: z.boolean(),
  folders: z.array(dataRoomFolderSchema),
  questions: z.array(ddQuestionSchema),
  candidates: z.array(z.object({
    userId: z.uuid(),
    displayName: z.string(),
    reason: z.string(),
  })).optional(),
  activity: z.array(z.object({
    userId: z.uuid(),
    displayName: z.string(),
    filesViewed: z.number(),
    downloads: z.number(),
    lastVisit: time.nullable(),
    files: z.array(z.object({
      fileId: z.uuid(),
      name: z.string(),
      views: z.number(),
      downloads: z.number(),
      lastAt: time,
    })),
  })).optional(),
})
export type DataRoom = z.infer<typeof dataRoomSchema>

export const dataRoomResponseSchema = z.object({ room: dataRoomSchema })

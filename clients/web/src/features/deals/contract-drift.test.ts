// Deal values and fields are defined three times: in the database and Go on the
// server, in openapi.yaml, and in the Zod schemas here. A value the Zod schemas
// don't know makes the whole page fail to load, so this test compares them with
// the server's source. Zod against openapi.yaml is checked by the typecheck
// (`contractMatches`), and openapi.yaml against the generated types by CI.
import { describe, expect, it } from 'vitest'
import { ddReviewSchema } from '../addons/api'
import { adminDisputeRowSchema, disputeNoteSchema } from '../admin/disputes-api'
import { structureSchema } from '../deal-structure/api'
import { saleVisibilitySchema } from '../sold/schemas'
import {
  activityKindSchema, activitySchema, agreementKindSchema, dealSchema, dealStatusSchema, dealSummarySchema, escrowSchema,
  escrowStatusSchema, handoverItemSchema, handoverKindSchema, loiAmendmentSchema, loiSchema, saleTypeSchema,
} from './schemas'

// Vite reads glob options statically, so each call spells them out.
const migrations = import.meta.glob<string>('../../../../../server/migrations/*.sql', { query: '?raw', import: 'default', eager: true })
const models = import.meta.glob<string>('../../../../../server/internal/models/{deal,deal_structures}.go', {
  query: '?raw', import: 'default', eager: true,
})
const services = import.meta.glob<string>(['../../../../../server/internal/{service,repos}/*.go', '!**/*_test.go'], {
  query: '?raw', import: 'default', eager: true,
})

/** The allowed values of every `column IN (...)` check, as the last migration leaves them. */
function databaseEnums(): Map<string, string[]> {
  const enums = new Map<string, string[]>()
  for (const path of Object.keys(migrations).sort()) {
    const sql = migrations[path]!.replace(/--.*$/gm, '')
    for (const statement of sql.split(';')) {
      const table = /^\s*(?:CREATE|ALTER) TABLE (?:IF (?:NOT )?EXISTS )?(\w+)/i.exec(statement)?.[1]
      if (!table) continue
      for (const m of statement.matchAll(/(\w+)\s+(?:IN\s*\(|<@\s*ARRAY\s*\[)\s*('[^)\]]*')/gi)) {
        enums.set(`${table}.${m[1]}`, [...m[2]!.matchAll(/'([^']*)'/g)].map((v) => v[1]!))
      }
    }
  }
  return enums
}

const sorted = (values: Iterable<string>) => [...new Set(values)].sort()

const saleTypes = saleTypeSchema.options
const structure = structureSchema.shape
const note = structure.sellerNote.unwrap().shape
const earnout = structure.earnout.unwrap().shape

/** Each database enum a deal response can carry, with the schema that parses it. */
const parsedBy: Record<string, readonly string[]> = {
  'deals.status': dealStatusSchema.options,
  'deals.sale_type': saleTypes,
  'offers.sale_type': saleTypes,
  'listings.sale_types_accepted': saleTypes,
  'deals.sale_visibility': saleVisibilitySchema.options,
  'deal_agreements.kind': agreementKindSchema.options,
  'handover_items.kind': handoverKindSchema.options,
  'escrow_transactions.provider': escrowSchema.shape.provider.options,
  'escrow_transactions.status': escrowStatusSchema.options,
  'loi_amendments.proposed_by': loiAmendmentSchema.shape.proposedBy.options,
  'disputes.status': adminDisputeRowSchema.shape.status.options,
  'disputes.outcome': adminDisputeRowSchema.shape.outcome.unwrap().options,
  'dispute_notes.visibility': disputeNoteSchema.shape.visibility.options,
  'seller_notes.frequency': note.frequency.options,
  'seller_notes.status': note.status.options,
  'earnouts.kind': earnout.kind.options,
  'earnouts.status': earnout.status.options,
  'earnout_measurements.status': structure.measurements.element.shape.status.options,
  'transition_plans.channels': structure.transitionPlan.unwrap().shape.channels.element.options,
  'service_requests.status': ddReviewSchema.shape.status.options,
}

/** Database enums on those tables that no response carries as they are. */
const notSent = new Set([
  // Not serialized. The letter of intent always says cash_at_close.
  'deals.payment_structure',
  // The only kind is dd_review, which the response doesn't name.
  'service_requests.kind',
])

describe('deal enums match the database', () => {
  const database = databaseEnums()

  it.each(Object.entries(parsedBy))('%s', (column, values) => {
    expect(sorted(values)).toEqual(sorted(database.get(column) ?? []))
  })

  it('covers every enum column on the deal tables', () => {
    const tables = new Set(Object.keys(parsedBy).map((c) => c.split('.')[0]!).filter((t) => t !== 'offers' && t !== 'listings'))
    const unchecked = [...database.keys()].filter((c) => tables.has(c.split('.')[0]!) && !(c in parsedBy) && !notSent.has(c))
    expect(unchecked).toEqual([])
  })

  it('accepts a payment structure the database allows', () => {
    expect(database.get('deals.payment_structure')).toContain(loiSchema.shape.paymentStructure.value)
  })
})

const source = (files: Record<string, string>, name: string) =>
  Object.entries(files).find(([path]) => path.endsWith(`/${name}`))![1]

describe('deal event kinds match the server', () => {
  // deal_events.kind has no database check, so the Go code is the list.
  it('knows every activity kind', () => {
    const constants = [...source(models, 'deal.go').matchAll(/^\s*Event\w+\s*=\s*"(\w+)"/gm)].map((m) => m[1]!)
    const literals = Object.values(services).flatMap((go) =>
      [...go.matchAll(/AddDealEvent\([^"{\n]*,\s*"(\w+)"/g)].map((m) => m[1]!),
    )
    expect(constants.length).toBeGreaterThan(20)
    // `message` and `support` are made by the activity query, not stored as events.
    expect(sorted(activityKindSchema.options)).toEqual(sorted([...constants, ...literals, 'message', 'support']))
  })
})

/** The JSON field names of a Go struct, including none marked `json:"-"`. */
function jsonFields(file: string, struct: string): string[] {
  const body = new RegExp(`^type ${struct} struct \\{\\n([\\s\\S]*?)^\\}`, 'm').exec(source(models, file))?.[1]
  if (!body) throw new Error(`struct ${struct} not found in ${file}`)
  return [...body.matchAll(/json:"(\w+)/g)].map((m) => m[1]!)
}

describe('deal response fields match the Go models', () => {
  // Zod drops unknown keys silently, so a field added only on the server would go unnoticed.
  it.each([
    ['deal.go', 'Deal', dealSchema],
    ['deal.go', 'DealSummary', dealSummarySchema],
    ['deal.go', 'HandoverItem', handoverItemSchema],
    ['deal.go', 'Agreement', dealSchema.shape.agreements.element],
    ['deal.go', 'Activity', activitySchema],
    ['deal.go', 'Issue', dealSchema.shape.openIssue.unwrap()],
    ['deal.go', 'Escrow', escrowSchema],
    ['deal.go', 'LOI', loiSchema],
    ['deal.go', 'LOIAmendment', loiAmendmentSchema],
    ['deal.go', 'CaseStudyConsent', dealSchema.shape.caseStudyConsent],
    ['deal_structures.go', 'DealStructures', structureSchema],
    ['deal_structures.go', 'SaleDisclosure', structure.disclosure.unwrap()],
    ['deal_structures.go', 'SellerNote', structure.sellerNote.unwrap()],
    ['deal_structures.go', 'Installment', structure.installments.element],
    ['deal_structures.go', 'Earnout', structure.earnout.unwrap()],
    ['deal_structures.go', 'EarnoutMeasurement', structure.measurements.element],
    ['deal_structures.go', 'TransitionPlan', structure.transitionPlan.unwrap()],
    ['deal_structures.go', 'SupportSession', structure.supportSessions.element],
  ])('%s %s', (file, struct, schema) => {
    expect(sorted(Object.keys(schema.shape))).toEqual(sorted(jsonFields(file, struct)))
  })
})

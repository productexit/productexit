# 13 · Due-diligence data room

**Priority:** P1 · **Size:** L · **Depends on:** 12

## Goal

The seller shares due-diligence material in one organised, access-controlled place instead of scattered chat attachments. Buyers can find everything they need, and both sides have a record of what was disclosed.

## Current state

- Message attachments (5 per message, 10 MB each, stored in Postgres, type sniffed from the bytes) are the only way to share files.
- NDA approval unlocks hidden listing sections, but not documents.
- Agreement PDFs aren't built.

## Stories

### 13.1 Seller builds a data room

*As a seller, I want to upload documents into standard due-diligence folders before I list.*

**Acceptance criteria**
- `data_room_folders (id, product_id, name, position)` are seeded with standard folders:
  - Financials (P&L, payment-processor exports)
  - Metrics (MRR, churn, cohorts)
  - Customers (anonymised list, concentration)
  - Product & Tech (architecture, stack, repo access notes)
  - Legal (incorporation, IP, contracts, terms of service)
  - Marketing (channels, SEO, ads)
  - Operations (vendors, costs, SOPs)
- The seller can rename, add, delete and reorder folders.
- `data_room_files (id, product_id, folder_id, name, mime, size, storage_key, sha256, uploaded_by, created_at, replaced_by)`.
- **Storage:** don't put these files in Postgres (they can be large). Add a `storage` package with a local-disk driver (beside `AVATAR_DIR`) and an S3-compatible driver selected by settings. File limit 50 MB. Allowed types: PDF, images, CSV, XLSX, DOCX, TXT and ZIP, sniffed from the bytes.
- Replacing a file keeps the old version, visible to the seller.
- Managed from a new "Data room" tab on `/studio/listings/:productId`. A readiness hint (not a blocker) suggests at least Financials and Metrics.

### 13.2 Access levels

*As a seller, I want to control who sees what and when.*

**Acceptance criteria**
- Each folder has an access level:
  - `nda`: any buyer unlocked by the NDA (seller, approved signer, deal party)
  - `loi`: only the buyer in an active `due_diligence` deal (epic 12)
  - `seller_only`: a draft folder nobody else sees
- The seller can grant or revoke per-buyer access manually.
- Access is checked on the server for every file request. Files are served through `GET /data-room/files/{id}`, which requires the bearer token (the SPA fetches files as blobs, like attachments). Non-parties get **404**.
- A listing with no NDA mode can't use `nda` folders. The UI prompts the seller to enable an NDA.

### 13.3 Buyer view and watermarking

*As a buyer, I want to browse and download the data room.*

**Acceptance criteria**
- A "Data room" tab on the listing page (for an unlocked buyer) and in the deal room shows folders, files, sizes and dates, with "new since your last visit" markers.
- PDFs are watermarked when downloaded with "Confidential · {buyer display name} · {date}" (stamped in Go with `pdfcpu`). Images are served unmodified.
- The seller can enable "view only" per folder: the file is shown in an inline viewer and downloading is disabled. This is a deterrent only. Say so in the UI.

### 13.4 Activity log

*As a seller, I want to know which buyers looked at which documents.*

**Acceptance criteria**
- `data_room_events (id, file_id, user_id, action view|download, created_at)`.
- The seller sees a per-buyer table of files viewed, last visit and total downloads. It feeds the seller analytics (epic 17).

### 13.5 Q&A tracker

*As a buyer, I want to raise due-diligence questions and track their answers.*

**Acceptance criteria**
- `dd_questions (id, product_id, deal_id?, asked_by, folder_id?, question, answer, answered_at, status open|answered|closed)`.
- During `due_diligence`, the buyer adds questions. The seller answers them inline and can attach data room files.
- Questions are visible only to the asking buyer and the seller. Both sides get notifications (epic 03).

## Out of scope

- Collaborating on documents in the browser.
- Redaction tools.

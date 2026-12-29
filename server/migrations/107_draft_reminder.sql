-- When the seller was reminded that this draft is waiting for them. Each draft
-- is reminded about once (AnalyticsService.queueDraftReminders).
ALTER TABLE listings ADD COLUMN draft_reminded_at TIMESTAMPTZ;

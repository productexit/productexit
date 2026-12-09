-- Epic 32 phase A: new public listings are posted to Product Exit's own
-- Facebook Page and X account (service/social.go). One row per listing per
-- network; the poster claims due rows with SKIP LOCKED.
--
-- listing_id is set to NULL (not cascaded) when a listing row is deleted, so a
-- post that is live on a network keeps its external id and can still be taken
-- down. repos.DeleteProduct requests that deletion first.
CREATE TABLE social_posts (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    listing_id          UUID REFERENCES listings (id) ON DELETE SET NULL,
    network             TEXT NOT NULL CHECK (network IN ('facebook_page', 'x')),
    status              TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'posted', 'failed', 'deleted', 'skipped')),
    external_id         TEXT,
    url                 TEXT,
    attempts            INT NOT NULL DEFAULT 0,
    next_attempt_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_error          TEXT,
    posted_at           TIMESTAMPTZ,
    -- SHA-256 of the masked fields the post used, and the NDA sections whose
    -- content it showed (name and logo: identity; MRR on the card: financials).
    content_hash        TEXT,
    shown_sections      TEXT[] NOT NULL DEFAULT '{}',
    -- When the listing was last compared with the post for a tightened mask.
    checked_at          TIMESTAMPTZ,
    -- Set when the post must come down (removal, opt-out, mask tightened, staff).
    delete_requested_at TIMESTAMPTZ,
    delete_reason       TEXT,
    deleted_at          TIMESTAMPTZ,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (listing_id, network),
    CHECK (status <> 'posted' OR external_id IS NOT NULL)
);

CREATE INDEX social_posts_due_idx ON social_posts (next_attempt_at)
    WHERE status = 'pending' OR (status = 'posted' AND delete_requested_at IS NOT NULL);
CREATE INDEX social_posts_recent_idx ON social_posts (created_at DESC);

ALTER TABLE listings ADD COLUMN social_autopost_opt_out BOOLEAN NOT NULL DEFAULT false;

-- Off until the founders turn it on. plans: [] means every plan.
INSERT INTO platform_settings (key, value)
VALUES ('social_autopost', '{"enabled": false, "networks": ["facebook_page", "x"], "plans": ["plus", "premium"]}')
ON CONFLICT (key) DO NOTHING;

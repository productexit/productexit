-- Reviews after a completed deal, published double-blind, and the reports and
-- hiding that moderate them.

CREATE TABLE deal_reviews (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    deal_id       UUID NOT NULL REFERENCES deals (id) ON DELETE CASCADE,
    reviewer_id   UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    reviewee_id   UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    rating        SMALLINT NOT NULL CHECK (rating BETWEEN 1 AND 5),
    -- accuracy and handover are asked only when the reviewee is the seller.
    accuracy      SMALLINT CHECK (accuracy BETWEEN 1 AND 5),
    communication SMALLINT NOT NULL CHECK (communication BETWEEN 1 AND 5),
    handover      SMALLINT CHECK (handover BETWEEN 1 AND 5),
    body          TEXT NOT NULL DEFAULT '' CHECK (char_length(body) <= 2000),
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    -- Null until both sides have reviewed or 14 days have passed.
    published_at  TIMESTAMPTZ,
    reply_body    TEXT NOT NULL DEFAULT '' CHECK (char_length(reply_body) <= 1000),
    replied_at    TIMESTAMPTZ,
    hidden_at     TIMESTAMPTZ,
    hidden_by     UUID REFERENCES users (id) ON DELETE SET NULL,
    hidden_reason TEXT NOT NULL DEFAULT '' CHECK (char_length(hidden_reason) <= 2000),
    CHECK (reviewer_id <> reviewee_id),
    UNIQUE (deal_id, reviewer_id)
);
CREATE INDEX deal_reviews_reviewee_idx ON deal_reviews (reviewee_id, published_at DESC)
    WHERE published_at IS NOT NULL AND hidden_at IS NULL;
CREATE INDEX deal_reviews_unpublished_idx ON deal_reviews (created_at) WHERE published_at IS NULL;

-- The reviewee reports a review; staff decide in the admin reports queue.
CREATE TABLE deal_review_reports (
    id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    review_id   UUID NOT NULL REFERENCES deal_reviews (id) ON DELETE CASCADE,
    reporter_id UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    reason      TEXT NOT NULL CHECK (char_length(reason) BETWEEN 1 AND 1000),
    status      TEXT NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'closed')),
    action      TEXT CHECK (action IN ('dismiss', 'hide')),
    resolved_by UUID REFERENCES users (id) ON DELETE SET NULL,
    resolved_at TIMESTAMPTZ,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (review_id, reporter_id)
);
CREATE INDEX deal_review_reports_status_idx ON deal_review_reports (status, created_at);

INSERT INTO platform_settings (key, value) VALUES
    ('review_window_days', '60'),
    ('review_publish_after_days', '14')
ON CONFLICT (key) DO NOTHING;

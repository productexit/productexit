-- An admin can feature one listing for free (the partner arrangement is made
-- off-platform). While a promotion is active the listing is in the featured
-- pool and its success fee is 0: a deal opened then snapshots fee_bps = 0
-- (repos.listingFeeSQL), and a deal opened after it ended pays the normal fee.
-- Active means ended_at IS NULL and ends_at is unset or in the future, so dated
-- promotions lapse with no scheduler. The open-ended rules are ended by a sale
-- or a removal (ended_at, end_reason), so a relisted listing is never revived.
CREATE TABLE listing_promotions (
    listing_id UUID PRIMARY KEY REFERENCES listings(id) ON DELETE CASCADE,
    end_rule   TEXT NOT NULL CHECK (end_rule IN ('days', 'date', 'until_sold', 'until_removed')),
    ends_at    TIMESTAMPTZ,
    note       TEXT NOT NULL DEFAULT '',
    created_by UUID NOT NULL REFERENCES users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    ended_at   TIMESTAMPTZ,
    ended_by   UUID REFERENCES users(id),
    end_reason TEXT CHECK (end_reason IN ('admin', 'sold', 'removed', 'relisted')),
    CHECK ((end_rule IN ('days', 'date')) = (ends_at IS NOT NULL))
);

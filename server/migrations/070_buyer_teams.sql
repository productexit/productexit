-- Team seats for the Pro buyer membership (F-17). A team belongs to the member
-- who pays for Pro; the seats it has come from the plan's metadata.seats
-- (default 1, the owner's own seat) plus any active seat add-ons
-- (metadata.grants = 'buyer_pro_seat', metadata.seats per purchase). Members
-- share the membership's benefits only: their offers, NDAs, watchlists and
-- saved searches stay their own. Access is derived on every check, so it stops
-- the moment the owner lapses or removes someone.
CREATE TABLE buyer_teams (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    owner_id   UUID NOT NULL UNIQUE REFERENCES users(id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- A person is on at most one team at a time.
CREATE TABLE buyer_team_members (
    team_id   UUID NOT NULL REFERENCES buyer_teams(id) ON DELETE CASCADE,
    user_id   UUID NOT NULL UNIQUE REFERENCES users(id) ON DELETE CASCADE,
    joined_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
    PRIMARY KEY (team_id, user_id)
);

-- Invitations by email. Only the SHA-256 of the link's token is stored; a link
-- is single use, expires, and can only be accepted by a verified account with
-- the invited address.
CREATE TABLE buyer_team_invites (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    team_id     UUID NOT NULL REFERENCES buyer_teams(id) ON DELETE CASCADE,
    email       TEXT NOT NULL CHECK (email = lower(email)),
    token_hash  TEXT NOT NULL UNIQUE,
    invited_by  UUID REFERENCES users(id) ON DELETE SET NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at  TIMESTAMPTZ NOT NULL,
    accepted_at TIMESTAMPTZ,
    accepted_by UUID REFERENCES users(id) ON DELETE SET NULL,
    revoked_at  TIMESTAMPTZ
);

CREATE UNIQUE INDEX buyer_team_invites_open ON buyer_team_invites (team_id, email)
    WHERE accepted_at IS NULL AND revoked_at IS NULL;

-- Listing inquiries: a buyer messages a listing's seller, and they reply in a
-- thread. Separate from `messages`, which is the evidence log inside a deal room.

CREATE TABLE conversations (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    listing_id          UUID NOT NULL REFERENCES listings (id) ON DELETE CASCADE,
    buyer_id            UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    seller_id           UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    buyer_last_read_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    seller_last_read_at TIMESTAMPTZ NOT NULL DEFAULT '-infinity',
    last_message_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (buyer_id <> seller_id),
    UNIQUE (listing_id, buyer_id)
);
CREATE INDEX conversations_buyer_idx  ON conversations (buyer_id, last_message_at DESC);
CREATE INDEX conversations_seller_idx ON conversations (seller_id, last_message_at DESC);

CREATE TABLE conversation_messages (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    conversation_id UUID NOT NULL REFERENCES conversations (id) ON DELETE CASCADE,
    sender_id       UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    body            TEXT NOT NULL DEFAULT '' CHECK (char_length(body) <= 4000), -- markdown
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX conversation_messages_thread_idx ON conversation_messages (conversation_id, created_at);

-- Files live in the database so they survive container restarts and move with backups.
CREATE TABLE message_attachments (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    message_id   UUID NOT NULL REFERENCES conversation_messages (id) ON DELETE CASCADE,
    filename     TEXT NOT NULL CHECK (char_length(filename) BETWEEN 1 AND 200),
    content_type TEXT NOT NULL,
    size_bytes   INTEGER NOT NULL CHECK (size_bytes > 0),
    data         BYTEA NOT NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX message_attachments_message_idx ON message_attachments (message_id);

CREATE TABLE message_likes (
    message_id UUID NOT NULL REFERENCES conversation_messages (id) ON DELETE CASCADE,
    user_id    UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (message_id, user_id)
);

CREATE TABLE message_reports (
    id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    message_id  UUID NOT NULL REFERENCES conversation_messages (id) ON DELETE CASCADE,
    reporter_id UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    reason      TEXT NOT NULL CHECK (reason IN ('spam', 'harassment', 'scam', 'inappropriate', 'other')),
    details     TEXT NOT NULL DEFAULT '' CHECK (char_length(details) <= 500),
    status      TEXT NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'reviewed', 'dismissed')),
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (message_id, reporter_id)
);
CREATE INDEX message_reports_open_idx ON message_reports (created_at) WHERE status = 'open';

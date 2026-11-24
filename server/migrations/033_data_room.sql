-- Due-diligence data room. Files live in object storage; these rows are the
-- index, the access rules, and the record of what was disclosed.

CREATE TABLE data_room_folders (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    product_id   UUID NOT NULL REFERENCES products (id) ON DELETE CASCADE,
    name         TEXT NOT NULL CHECK (char_length(name) BETWEEN 1 AND 80),
    position     SMALLINT NOT NULL CHECK (position >= 0),
    access_level TEXT NOT NULL DEFAULT 'seller_only' CHECK (access_level IN ('nda', 'loi', 'seller_only')),
    view_only    BOOLEAN NOT NULL DEFAULT false,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX data_room_folders_name_idx ON data_room_folders (product_id, lower(name));
CREATE INDEX data_room_folders_product_idx ON data_room_folders (product_id, position);

CREATE TABLE data_room_files (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    product_id   UUID NOT NULL REFERENCES products (id) ON DELETE CASCADE,
    folder_id    UUID NOT NULL REFERENCES data_room_folders (id) ON DELETE CASCADE,
    name         TEXT NOT NULL CHECK (char_length(name) BETWEEN 1 AND 200),
    mime         TEXT NOT NULL CHECK (char_length(mime) BETWEEN 1 AND 120),
    size_bytes   BIGINT NOT NULL CHECK (size_bytes > 0 AND size_bytes <= 52428800),
    storage_key  TEXT NOT NULL UNIQUE CHECK (char_length(storage_key) BETWEEN 1 AND 300),
    sha256       BYTEA NOT NULL CHECK (octet_length(sha256) = 32),
    uploaded_by  UUID NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    replaced_by  UUID REFERENCES data_room_files (id) ON DELETE SET NULL
);
CREATE INDEX data_room_files_folder_idx ON data_room_files (folder_id, created_at);
CREATE INDEX data_room_files_product_idx ON data_room_files (product_id);

-- A seller can open a folder to one buyer regardless of its access level.
CREATE TABLE data_room_grants (
    folder_id  UUID NOT NULL REFERENCES data_room_folders (id) ON DELETE CASCADE,
    user_id    UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    granted_by UUID NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (folder_id, user_id)
);

-- "New since your last visit" compares file timestamps with this mark.
CREATE TABLE data_room_visits (
    user_id      UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    product_id   UUID NOT NULL REFERENCES products (id) ON DELETE CASCADE,
    last_seen_at TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (user_id, product_id)
);

CREATE TABLE data_room_events (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    file_id    UUID NOT NULL REFERENCES data_room_files (id) ON DELETE CASCADE,
    user_id    UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    action     TEXT NOT NULL CHECK (action IN ('view', 'download')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX data_room_events_file_idx ON data_room_events (file_id, created_at DESC);
CREATE INDEX data_room_events_user_idx ON data_room_events (user_id, created_at DESC);

CREATE TABLE dd_questions (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    product_id  UUID NOT NULL REFERENCES products (id) ON DELETE CASCADE,
    deal_id     UUID REFERENCES deals (id) ON DELETE SET NULL,
    asked_by    UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    folder_id   UUID REFERENCES data_room_folders (id) ON DELETE SET NULL,
    question    TEXT NOT NULL CHECK (char_length(question) BETWEEN 1 AND 4000),
    answer      TEXT NOT NULL DEFAULT '' CHECK (char_length(answer) <= 8000),
    answered_at TIMESTAMPTZ,
    status      TEXT NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'answered', 'closed')),
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (answered_at IS NULL OR status <> 'open')
);
CREATE INDEX dd_questions_product_idx ON dd_questions (product_id, created_at);

-- Files the seller attached while answering. The asking buyer can open these
-- even when the folder's access level would hide them.
CREATE TABLE dd_question_files (
    question_id UUID NOT NULL REFERENCES dd_questions (id) ON DELETE CASCADE,
    file_id     UUID NOT NULL REFERENCES data_room_files (id) ON DELETE CASCADE,
    PRIMARY KEY (question_id, file_id)
);

-- Every product starts with the standard diligence folders. Sellers can rename,
-- reorder, add and delete them afterwards.
INSERT INTO data_room_folders (product_id, name, position, access_level)
SELECT p.id, f.name, f.position, 'seller_only'
FROM products p
CROSS JOIN (VALUES
    ('Financials', 0),
    ('Metrics', 1),
    ('Customers', 2),
    ('Product & Tech', 3),
    ('Legal', 4),
    ('Marketing', 5),
    ('Operations', 6)
) AS f(name, position)
WHERE NOT EXISTS (SELECT 1 FROM data_room_folders d WHERE d.product_id = p.id);

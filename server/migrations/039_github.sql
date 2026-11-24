-- GitHub App integration: sellers link repositories read-only for code stats;
-- buyers prove a repository transfer during handover.

-- A GitHub App installation a Product Exit user made on their GitHub account
-- or organisation. The id is GitHub's.
CREATE TABLE github_installations (
    id            BIGINT PRIMARY KEY,
    user_id       UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    account_login TEXT NOT NULL CHECK (char_length(account_login) BETWEEN 1 AND 100),
    account_type TEXT NOT NULL DEFAULT 'User',
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX github_installations_user_idx ON github_installations (user_id);

-- Repositories that belong to a product. A repository (GitHub's numeric id,
-- which survives renames) can be linked to one product only. Stats are the
-- daily sync's output; no source code is ever stored.
CREATE TABLE product_repos (
    id              BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    product_id      UUID NOT NULL REFERENCES products (id) ON DELETE CASCADE,
    installation_id BIGINT NOT NULL REFERENCES github_installations (id) ON DELETE CASCADE,
    repo_id         BIGINT NOT NULL UNIQUE,
    full_name       TEXT NOT NULL CHECK (char_length(full_name) BETWEEN 3 AND 200),
    private         BOOLEAN NOT NULL DEFAULT true,
    show_name       BOOLEAN NOT NULL DEFAULT false,
    languages       JSONB NOT NULL DEFAULT '{}',   -- language -> bytes
    commits_30d     INTEGER CHECK (commits_30d >= 0),
    commits_90d     INTEGER CHECK (commits_90d >= 0),
    last_commit_at  TIMESTAMPTZ,
    contributors    INTEGER CHECK (contributors >= 0),
    repo_created_at TIMESTAMPTZ,
    open_issues     INTEGER CHECK (open_issues >= 0),
    ci_configured   BOOLEAN,
    -- Set when GitHub says the installation lost the repository, such as after a
    -- transfer. The link stays until a handover check has used it.
    lost_access_at  TIMESTAMPTZ,
    stats_synced_at TIMESTAMPTZ,
    sync_claimed_at TIMESTAMPTZ,
    sync_error      TEXT NOT NULL DEFAULT '' CHECK (char_length(sync_error) <= 300),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX product_repos_product_idx ON product_repos (product_id);
CREATE INDEX product_repos_installation_idx ON product_repos (installation_id);
CREATE INDEX product_repos_due_idx ON product_repos (stats_synced_at NULLS FIRST);

-- A user's proven GitHub account (OAuth once; the token is never stored).
CREATE TABLE github_identities (
    user_id        UUID PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    github_user_id BIGINT NOT NULL UNIQUE,
    login          TEXT NOT NULL CHECK (char_length(login) BETWEEN 1 AND 100),
    linked_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

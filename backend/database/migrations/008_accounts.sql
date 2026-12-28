CREATE TABLE IF NOT EXISTS id7m_accounts (
    id BIGSERIAL PRIMARY KEY,
    email TEXT NOT NULL UNIQUE,
    name TEXT NOT NULL,
    password_hash TEXT,
    status TEXT NOT NULL CHECK (status IN ('pending','approved','active','rejected','blocked')),
    is_owner BOOLEAN NOT NULL DEFAULT false,
    workspace TEXT NOT NULL UNIQUE,
    auth_version BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK ((is_owner AND workspace = '' AND status = 'active') OR (NOT is_owner AND workspace ~ '^id7m_[0-9a-f]{32}$')),
    CHECK (status <> 'active' OR password_hash IS NOT NULL)
);
CREATE UNIQUE INDEX IF NOT EXISTS id7m_single_owner ON id7m_accounts (is_owner) WHERE is_owner;
CREATE TABLE IF NOT EXISTS id7m_account_tokens (
    account_id BIGINT NOT NULL REFERENCES id7m_accounts(id) ON DELETE CASCADE,
    purpose TEXT NOT NULL CHECK (purpose IN ('activate','reset')),
    digest BYTEA NOT NULL UNIQUE,
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (account_id,purpose)
);

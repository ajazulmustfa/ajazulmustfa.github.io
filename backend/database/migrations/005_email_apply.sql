CREATE TABLE IF NOT EXISTS career_email_apply_settings (
    id INTEGER PRIMARY KEY CHECK (id = 1),
    enabled BOOLEAN NOT NULL DEFAULT false,
    daily_limit INTEGER NOT NULL DEFAULT 1 CHECK (daily_limit BETWEEN 1 AND 3),
    recipients TEXT NOT NULL DEFAULT '',
    resume_pdf BYTEA NOT NULL DEFAULT ''::bytea CHECK (octet_length(resume_pdf) <= 2097152)
);
INSERT INTO career_email_apply_settings(id) VALUES (1) ON CONFLICT DO NOTHING;
CREATE TABLE IF NOT EXISTS career_email_apply_attempts (
    application_id BIGINT PRIMARY KEY REFERENCES career_applications(id),
    recipient TEXT NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('reserved','sent','skipped','uncertain')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS career_email_apply_attempts_date ON career_email_apply_attempts(created_at);

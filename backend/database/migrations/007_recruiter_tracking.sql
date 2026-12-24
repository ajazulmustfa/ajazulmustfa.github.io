ALTER TABLE career_email_apply_attempts ADD COLUMN IF NOT EXISTS message_id TEXT NOT NULL DEFAULT '';
ALTER TABLE career_email_apply_attempts ADD COLUMN IF NOT EXISTS tracking_checked_at TIMESTAMPTZ;
CREATE TABLE IF NOT EXISTS career_tracking_settings (
    id INTEGER PRIMARY KEY CHECK (id=1),
    enabled BOOLEAN NOT NULL DEFAULT false,
    revision BIGINT NOT NULL DEFAULT 0,
    last_scan TIMESTAMPTZ,
    result TEXT NOT NULL DEFAULT 'never' CHECK (result IN ('never','checking','ok','unavailable','partial','empty'))
);
INSERT INTO career_tracking_settings(id) VALUES(1) ON CONFLICT DO NOTHING;
CREATE TABLE IF NOT EXISTS career_recruiter_replies (
    gmail_id TEXT PRIMARY KEY,
    application_id BIGINT NOT NULL REFERENCES career_applications(id),
    subject TEXT NOT NULL CHECK (char_length(subject)<=300),
    kind TEXT NOT NULL CHECK (kind IN ('reply','possible_interview','possible_rejection')),
    received_at TIMESTAMPTZ NOT NULL
);
CREATE INDEX IF NOT EXISTS career_recruiter_reply_date ON career_recruiter_replies(received_at);

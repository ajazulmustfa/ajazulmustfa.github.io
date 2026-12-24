ALTER TABLE career_email_apply_attempts ADD COLUMN IF NOT EXISTS channel TEXT NOT NULL DEFAULT 'email' CHECK (channel IN ('email','greenhouse'));
CREATE TABLE IF NOT EXISTS career_portal_apply_settings (
    id INTEGER PRIMARY KEY CHECK (id=1),
    enabled BOOLEAN NOT NULL DEFAULT false,
    daily_limit INTEGER NOT NULL DEFAULT 1 CHECK (daily_limit BETWEEN 1 AND 3),
    boards TEXT NOT NULL DEFAULT ''
);
INSERT INTO career_portal_apply_settings(id) VALUES(1) ON CONFLICT DO NOTHING;

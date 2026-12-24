CREATE TABLE IF NOT EXISTS career_preparation_settings (
    id INTEGER PRIMARY KEY CHECK(id = 1),
    enabled BOOLEAN NOT NULL DEFAULT false,
    daily_limit INTEGER NOT NULL DEFAULT 3 CHECK(daily_limit BETWEEN 1 AND 5)
);
INSERT INTO career_preparation_settings(id) VALUES(1) ON CONFLICT DO NOTHING;
CREATE TABLE IF NOT EXISTS career_preparation_tasks (
    application_id BIGINT PRIMARY KEY REFERENCES career_applications(id) ON DELETE CASCADE,
    status TEXT NOT NULL CHECK(status IN ('running','ready','retry','failed','cancelled')),
    attempts INTEGER NOT NULL CHECK(attempts BETWEEN 1 AND 2),
    next_attempt_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_attempt_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    detail TEXT NOT NULL DEFAULT ''
);
CREATE TABLE IF NOT EXISTS career_preparation_attempts (
    id BIGSERIAL PRIMARY KEY,
    application_id BIGINT NOT NULL REFERENCES career_applications(id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS career_preparation_attempts_date ON career_preparation_attempts(created_at);

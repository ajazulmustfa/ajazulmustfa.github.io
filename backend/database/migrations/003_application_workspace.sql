CREATE TABLE IF NOT EXISTS career_applicant_profile (
    id INTEGER PRIMARY KEY CHECK(id = 1),
    data JSONB NOT NULL DEFAULT '{}'::jsonb,
    revision BIGINT NOT NULL DEFAULT 0 CHECK(revision >= 0)
);
INSERT INTO career_applicant_profile(id) VALUES(1) ON CONFLICT DO NOTHING;
CREATE TABLE IF NOT EXISTS career_application_drafts (
    application_id BIGINT PRIMARY KEY REFERENCES career_applications(id) ON DELETE CASCADE,
    content TEXT NOT NULL DEFAULT '' CHECK(octet_length(content) <= 48000),
    revision BIGINT NOT NULL CHECK(revision > 0),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

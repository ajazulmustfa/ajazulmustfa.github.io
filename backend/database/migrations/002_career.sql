CREATE TABLE IF NOT EXISTS career_sources (
    id BIGSERIAL PRIMARY KEY,
    company TEXT NOT NULL,
    provider TEXT NOT NULL CHECK (provider IN ('ashby','greenhouse','lever','lever-eu')),
    slug TEXT NOT NULL,
    verified_at TIMESTAMPTZ NOT NULL,
    UNIQUE(provider, slug)
);
CREATE TABLE IF NOT EXISTS career_settings (
    id INTEGER PRIMARY KEY CHECK (id = 1),
    enabled BOOLEAN NOT NULL DEFAULT false,
    interval_hours INTEGER NOT NULL DEFAULT 24 CHECK (interval_hours BETWEEN 6 AND 168),
    filters JSONB NOT NULL DEFAULT '{"minYears":2,"maxYears":3,"hours":72}',
    next_run_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
INSERT INTO career_settings(id) VALUES (1) ON CONFLICT DO NOTHING;
CREATE TABLE IF NOT EXISTS career_runs (
    id BIGSERIAL PRIMARY KEY,
    status TEXT NOT NULL CHECK (status IN ('queued','running','complete','partial','failed')),
    filters JSONB NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    started_at TIMESTAMPTZ,
    finished_at TIMESTAMPTZ,
    boards INTEGER NOT NULL DEFAULT 0,
    successful INTEGER NOT NULL DEFAULT 0,
    matches INTEGER NOT NULL DEFAULT 0,
    warnings JSONB NOT NULL DEFAULT '[]'
);
CREATE UNIQUE INDEX IF NOT EXISTS career_one_active_run ON career_runs ((1)) WHERE status IN ('queued','running');
CREATE TABLE IF NOT EXISTS career_opportunities (
    id BIGSERIAL PRIMARY KEY,
    job_key TEXT NOT NULL UNIQUE,
    data JSONB NOT NULL,
    run_id BIGINT NOT NULL REFERENCES career_runs(id),
    discovered_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS career_opportunities_run ON career_opportunities(run_id);
CREATE TABLE IF NOT EXISTS career_resume (
    id INTEGER PRIMARY KEY CHECK(id = 1),
    content TEXT NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS career_messages (
    id BIGSERIAL PRIMARY KEY,
    role TEXT NOT NULL CHECK(role IN ('user','assistant')),
    content TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS career_applications (
    id BIGSERIAL PRIMARY KEY,
    opportunity_id BIGINT NOT NULL UNIQUE REFERENCES career_opportunities(id),
    status TEXT NOT NULL CHECK(status IN ('review','approved','applied','interview','rejected','withdrawn')),
    notes TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

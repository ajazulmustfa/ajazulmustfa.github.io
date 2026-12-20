CREATE TABLE IF NOT EXISTS saved_jobs (
    job_key TEXT PRIMARY KEY,
    title VARCHAR(250) NOT NULL,
    company VARCHAR(100) NOT NULL,
    location VARCHAR(500) NOT NULL,
    workplace VARCHAR(30) NOT NULL,
    experience VARCHAR(250) NOT NULL,
    published_at TIMESTAMPTZ NOT NULL,
    apply_url TEXT NOT NULL,
    saved_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

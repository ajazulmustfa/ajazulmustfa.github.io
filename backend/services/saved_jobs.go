package services

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"portfolio/models"
)

const maxSavedJobs = 200
const savedJobsTimeout = 8 * time.Second
const listSavedSQL = "SELECT title, company, location, workplace, experience, published_at, apply_url FROM saved_jobs ORDER BY saved_at, job_key"

var ErrSavedDisabled = errors.New("saved jobs not configured")
var ErrInvalidJob = errors.New("invalid job")
var ErrSavedLimit = errors.New("saved jobs limit reached")

type SavedJobs struct {
	pool *pgxpool.Pool
}

func NewSavedJobs(pool *pgxpool.Pool) *SavedJobs {
	return &SavedJobs{pool: pool}
}

func (store *SavedJobs) List(ctx context.Context) ([]models.Job, error) {
	if store.pool == nil {
		return nil, ErrSavedDisabled
	}
	ctx, cancel := context.WithTimeout(ctx, savedJobsTimeout)
	defer cancel()
	return readSavedRows(store.pool.Query(ctx, listSavedSQL))
}

func (store *SavedJobs) Save(ctx context.Context, job models.Job) ([]models.Job, error) {
	if !validSavedJob(job) {
		return nil, ErrInvalidJob
	}
	if store.pool == nil {
		return nil, ErrSavedDisabled
	}
	ctx, cancel := context.WithTimeout(ctx, savedJobsTimeout)
	defer cancel()

	tx, err := store.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	if err := lockSavedJobs(ctx, tx); err != nil {
		return nil, err
	}
	key := jobKey(job.ApplyURL)
	if err := checkSavedLimit(ctx, tx, key); err != nil {
		return nil, err
	}
	_, err = tx.Exec(ctx, `INSERT INTO saved_jobs
		(job_key, title, company, location, workplace, experience, published_at, apply_url)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		ON CONFLICT (job_key) DO UPDATE SET title = EXCLUDED.title,
		company = EXCLUDED.company, location = EXCLUDED.location,
		workplace = EXCLUDED.workplace, experience = EXCLUDED.experience,
		published_at = EXCLUDED.published_at, apply_url = EXCLUDED.apply_url`,
		key, job.Title, job.Company, job.Location, job.Workplace,
		job.Experience, job.PublishedAt, job.ApplyURL)
	if err != nil {
		return nil, err
	}
	return finishSavedChange(ctx, tx)
}

func lockSavedJobs(ctx context.Context, tx pgx.Tx) error {
	// Keep the 200-job limit correct across concurrent requests and server instances.
	_, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(701002)")
	return err
}

func checkSavedLimit(ctx context.Context, tx pgx.Tx, key string) error {
	var count int
	var exists bool
	err := tx.QueryRow(ctx, "SELECT count(*), coalesce(bool_or(job_key = $1), false) FROM saved_jobs", key).Scan(&count, &exists)
	if err != nil {
		return err
	}
	if count >= maxSavedJobs && !exists {
		return ErrSavedLimit
	}
	return nil
}

func (store *SavedJobs) Remove(ctx context.Context, applyURL string) ([]models.Job, error) {
	if store.pool == nil {
		return nil, ErrSavedDisabled
	}
	ctx, cancel := context.WithTimeout(ctx, savedJobsTimeout)
	defer cancel()

	tx, err := store.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	if err := lockSavedJobs(ctx, tx); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, "DELETE FROM saved_jobs WHERE job_key = $1", jobKey(applyURL)); err != nil {
		return nil, err
	}
	return finishSavedChange(ctx, tx)
}

func finishSavedChange(ctx context.Context, tx pgx.Tx) ([]models.Job, error) {
	jobs, err := readSavedRows(tx.Query(ctx, listSavedSQL))
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return jobs, nil
}

func readSavedRows(rows pgx.Rows, err error) ([]models.Job, error) {
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	jobs := []models.Job{}
	for rows.Next() {
		var job models.Job
		if err := rows.Scan(&job.Title, &job.Company, &job.Location, &job.Workplace,
			&job.Experience, &job.PublishedAt, &job.ApplyURL); err != nil {
			return nil, err
		}
		jobs = append(jobs, job)
	}
	return jobs, rows.Err()
}

func validSavedJob(job models.Job) bool {
	parts := strings.Split(job.ApplyURL, "/")
	if len(parts) != 6 || OfficialApplyURL(job.ApplyURL, parts[3]) != job.ApplyURL {
		return false
	}
	return job.Title != "" && len(job.Title) <= 250 &&
		job.Company != "" && len(job.Company) <= 100 &&
		len(job.Location) <= 500 && len(job.Workplace) <= 30 &&
		job.Experience != "" && len(job.Experience) <= 250 && !job.PublishedAt.IsZero()
}


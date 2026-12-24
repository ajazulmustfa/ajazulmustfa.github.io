package services

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"portfolio/database"
	"portfolio/models"
)

func TestSavedJobsDisabled(t *testing.T) {
	store := NewSavedJobs(nil)
	if _, err := store.List(t.Context()); !errors.Is(err, ErrSavedDisabled) {
		t.Fatal("expected disabled store")
	}
	if _, err := store.Save(t.Context(), models.Job{ApplyURL: "javascript:alert(1)"}); !errors.Is(err, ErrInvalidJob) {
		t.Fatal("accepted invalid job")
	}
}

func TestSavedJobsPostgres(t *testing.T) {
	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("TEST_DATABASE_URL is not configured")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	defer cancel()
	config, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		t.Fatal("invalid test database configuration")
	}
	config.MaxConns = 3
	config.ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeExec
	admin, err := pgxpool.NewWithConfig(ctx, config.Copy())
	if err != nil {
		t.Fatal("test database pool failed")
	}
	defer admin.Close()

	schema := fmt.Sprintf("saved_jobs_test_%d", time.Now().UnixNano())
	identifier := pgx.Identifier{schema}.Sanitize()
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+identifier); err != nil {
		t.Fatal("test schema creation failed")
	}
	defer dropTestSchema(t, admin, identifier)
	config.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, config.Copy())
	if err != nil {
		t.Fatal("test schema pool failed")
	}
	defer pool.Close()
	if err := database.Migrate(ctx, pool); err != nil {
		t.Fatal("migration failed")
	}
	if err := database.Migrate(ctx, pool); err != nil {
		t.Fatal("migration is not repeatable")
	}
	var versions int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM schema_migrations").Scan(&versions); err != nil || versions != 7 {
		t.Fatal("expected seven applied migrations")
	}
	store := NewSavedJobs(pool)
	checkSavedCount(t, ctx, store, 0)
	job, ok := matchJob(JobBoard{Company: "Example", Slug: "example"}, testPosting(time.Now()), models.JobFilters{}, time.Now())
	if !ok {
		t.Fatal("test job did not match")
	}
	job.Title = "Go developer'; DROP TABLE saved_jobs; --"
	jobs, err := store.Save(ctx, job)
	if err != nil || len(jobs) != 1 || jobs[0].Title != job.Title {
		t.Fatal("parameterized save failed")
	}

	job.ApplyURL = strings.TrimSuffix(job.ApplyURL, "/application") + "/apply"
	jobs, err = store.Save(ctx, job)
	if err != nil || len(jobs) != 1 || jobs[0].ApplyURL != job.ApplyURL {
		t.Fatal("duplicate job was not updated")
	}

	reopened, err := pgxpool.NewWithConfig(ctx, config.Copy())
	if err != nil {
		t.Fatal("reopened database pool failed")
	}
	defer reopened.Close()
	reopenedStore := NewSavedJobs(reopened)
	checkSavedCount(t, ctx, reopenedStore, 1)
	jobs, err = reopenedStore.Remove(ctx, exampleApply)
	if err != nil || len(jobs) != 0 {
		t.Fatal("canonical URL removal failed")
	}
	checkSavedCount(t, ctx, store, 0)
	checkSavedJobLimit(t, ctx, pool, store, reopenedStore, job)

	cancelled, stop := context.WithCancel(ctx)
	stop()
	if _, err := store.List(cancelled); !errors.Is(err, context.Canceled) {
		t.Fatal("cancelled request did not stop")
	}
}

func dropTestSchema(t *testing.T, pool *pgxpool.Pool, identifier string) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err := pool.Exec(ctx, "DROP SCHEMA "+identifier+" CASCADE"); err != nil {
		t.Error("test schema cleanup failed")
	}
}

func checkSavedCount(t *testing.T, ctx context.Context, store *SavedJobs, expected int) {
	t.Helper()
	jobs, err := store.List(ctx)
	if err != nil || jobs == nil || len(jobs) != expected {
		t.Fatalf("expected %d saved jobs, got %d", expected, len(jobs))
	}
}

func checkSavedJobLimit(t *testing.T, ctx context.Context, pool *pgxpool.Pool, first, second *SavedJobs, job models.Job) {
	t.Helper()
	// Fill all but one slot, then make two concurrent requests to separate pools.
	_, err := pool.Exec(ctx, `INSERT INTO saved_jobs
		(job_key, title, company, location, workplace, experience, published_at, apply_url)
		SELECT 'seed-' || n, $1, $2, $3, $4, $5, $6, $7
		FROM generate_series(1, $8::integer) AS n`,
		job.Title, job.Company, job.Location, job.Workplace, job.Experience, job.PublishedAt,
		job.ApplyURL, maxSavedJobs-1)
	if err != nil {
		t.Fatal("test seed failed")
	}
	other := job
	other.ApplyURL = strings.Replace(job.ApplyURL, "12345678-abcd", "12345679-abcd", 1)
	results := make(chan error, 2)
	go saveTestJob(ctx, first, job, results)
	go saveTestJob(ctx, second, other, results)
	one, two := <-results, <-results
	if !((one == nil && errors.Is(two, ErrSavedLimit)) || (two == nil && errors.Is(one, ErrSavedLimit))) {
		t.Fatal("concurrent save exceeded limit or failed")
	}
	checkSavedCount(t, ctx, first, maxSavedJobs)
}

func saveTestJob(ctx context.Context, store *SavedJobs, job models.Job, results chan<- error) {
	_, err := store.Save(ctx, job)
	results <- err
}

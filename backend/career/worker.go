package career

import (
	"context"
	"errors"
	"log"
	"time"

	"github.com/jackc/pgx/v5"
)

func (s *Service) RunWorker(ctx context.Context) {
	if !s.WorkerEnabled() {
		return
	}
	for {
		if err := s.workerStep(ctx); err != nil && ctx.Err() == nil {
			log.Print("Career discovery worker: operation failed")
		}
		if err := s.preparationStep(ctx); err != nil && ctx.Err() == nil {
			log.Print("Career preparation worker: operation failed")
		}
		if err := s.emailApplyStep(ctx); err != nil && ctx.Err() == nil {
			log.Print("Career email application worker: operation failed")
		}
		if err := s.portalApplyStep(ctx); err != nil && ctx.Err() == nil {
			log.Print("Career portal application worker: operation failed")
		}
		if err := s.trackingStep(ctx); err != nil && ctx.Err() == nil {
			log.Print("Career recruiter tracking worker: operation failed")
		}
		timer := time.NewTimer(10 * time.Minute)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-s.wake:
			timer.Stop()
		case <-timer.C:
		}
	}
}

func (s *Service) claimRun(ctx context.Context) (int64, Filters, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return 0, Filters{}, err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, "SELECT pg_advisory_xact_lock(701005)"); err != nil {
		return 0, Filters{}, err
	}
	// The worker timeout is six minutes. Recover abandoned claims after ten minutes.
	if _, err = tx.Exec(ctx, "UPDATE career_runs SET status='failed',finished_at=now(),warnings='[\"Interrupted run; retry manually or wait for the next schedule.\"]' WHERE status='running' AND started_at<now()-interval '10 minutes'"); err != nil {
		return 0, Filters{}, err
	}
	if _, err = tx.Exec(ctx, `INSERT INTO career_runs(status,filters) SELECT 'queued',filters FROM career_settings WHERE enabled AND next_run_at<=now()
	AND EXISTS(SELECT 1 FROM career_sources) ON CONFLICT DO NOTHING`); err != nil {
		return 0, Filters{}, err
	}
	if _, err = tx.Exec(ctx, `UPDATE career_settings SET next_run_at=now()+make_interval(hours=>interval_hours) WHERE enabled AND next_run_at<=now()`); err != nil {
		return 0, Filters{}, err
	}
	var id int64
	var f Filters
	err = tx.QueryRow(ctx, "UPDATE career_runs SET status='running',started_at=now() WHERE id=(SELECT id FROM career_runs WHERE status='queued' ORDER BY id LIMIT 1 FOR UPDATE SKIP LOCKED) RETURNING id,filters").Scan(&id, &f)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, Filters{}, tx.Commit(ctx)
	}
	if err != nil {
		return 0, Filters{}, err
	}
	return id, f, tx.Commit(ctx)
}

func (s *Service) workerStep(ctx context.Context) error {
	dbCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	id, f, err := s.claimRun(dbCtx)
	cancel()
	if err != nil || id == 0 {
		return err
	}
	dbCtx, cancel = context.WithTimeout(ctx, 8*time.Second)
	sources, err := s.Sources(dbCtx)
	cancel()
	if err != nil || !ValidFilters(f) {
		dbCtx, cancel = context.WithTimeout(ctx, 8*time.Second)
		defer cancel()
		return s.finishRun(dbCtx, id, nil, 0, 0, []string{"Unable to load sources or filters."})
	}
	searchCtx, cancel := context.WithTimeout(ctx, 6*time.Minute)
	jobs, successful, warnings := search(searchCtx, s.boardClient, sources, f, time.Now())
	cancel()
	dbCtx, cancel = context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	return s.finishRun(dbCtx, id, jobs, len(sources), successful, warnings)
}

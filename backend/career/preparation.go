package career

import (
	"context"
	"errors"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

type PreparationSettings struct {
	Enabled       bool `json:"enabled"`
	DailyLimit    int  `json:"dailyLimit"`
	ResumeConsent bool `json:"resumeConsent"`
}

type PreparationStatus struct {
	Enabled    bool `json:"enabled"`
	DailyLimit int  `json:"dailyLimit"`
	Attempts   int  `json:"attempts"`
	Ready      int  `json:"ready"`
	Retry      int  `json:"retry"`
	Running    int  `json:"running"`
	Failed     int  `json:"failed"`
	Cancelled  int  `json:"cancelled"`
}

type preparationClaim struct {
	ID       int64
	Attempts int
}

func (s *Service) PreparationStatus(ctx context.Context) (PreparationStatus, error) {
	var out PreparationStatus
	err := s.pool.QueryRow(ctx, `SELECT enabled,daily_limit,
		(SELECT count(*) FROM career_preparation_attempts WHERE created_at>now()-interval '24 hours'),
		(SELECT count(*) FROM career_preparation_tasks WHERE status='ready'),
		(SELECT count(*) FROM career_preparation_tasks WHERE status='retry'),
		(SELECT count(*) FROM career_preparation_tasks WHERE status='running'),
		(SELECT count(*) FROM career_preparation_tasks WHERE status='failed'),
		(SELECT count(*) FROM career_preparation_tasks WHERE status='cancelled')
		FROM career_preparation_settings WHERE id=1`).Scan(&out.Enabled, &out.DailyLimit, &out.Attempts, &out.Ready, &out.Retry, &out.Running, &out.Failed, &out.Cancelled)
	return out, err
}

func (s *Service) SavePreparationSettings(ctx context.Context, v PreparationSettings) error {
	if v.DailyLimit < 1 || v.DailyLimit > 5 || (v.Enabled && !v.ResumeConsent) {
		return ErrInvalid
	}
	if v.Enabled {
		if !s.WorkerEnabled() || !s.AIAvailable() {
			return ErrUnavailable
		}
		settings, err := s.Settings(ctx)
		if err != nil {
			return err
		}
		resume, err := s.Resume(ctx)
		if err != nil {
			return err
		}
		if !settings.Enabled || strings.TrimSpace(resume) == "" {
			return ErrInvalid
		}
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, "UPDATE career_preparation_settings SET enabled=$1,daily_limit=$2 WHERE id=1", v.Enabled, v.DailyLimit); err != nil {
		return err
	}
	if !v.Enabled {
		if _, err = tx.Exec(ctx, "UPDATE career_preparation_tasks SET status='cancelled',detail='Stopped by administrator' WHERE status IN ('running','retry')"); err != nil {
			return err
		}
	}
	if err = tx.Commit(ctx); err != nil {
		return err
	}
	s.wakeWorker()
	return nil
}

// This conservative filter is independent of a user's broader manual discovery filters.
// It is a shortlist heuristic, not confirmation of visa, location or hiring eligibility.
func preparationEligible(job Job, filters Filters, now time.Time) bool {
	if job.Date == nil || (job.DateKind != "published or republished" && job.DateKind != "created (if supplied)" && job.DateKind != "first published") {
		return false
	}
	u, err := url.Parse(job.ApplyURL)
	if err != nil {
		return false
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) != 3 {
		return false
	}
	source := Source{Company: job.Company, Provider: job.Provider, Slug: parts[0]}
	if !validSource(source) {
		return false
	}
	filters.MinYears, filters.MaxYears = 2, 3
	filters.IncludeUnknownDate, filters.IncludeUnknownExperience = false, false
	if filters.Hours > 72 {
		filters.Hours = 72
	}
	if _, ok := filterJob(job, source, filters, now); !ok {
		return false
	}
	// The target applicant has 2.6 years, so a 3+ minimum is not treated as eligible.
	hasTwoYears := false
	for _, p := range yearsPattern.FindAllStringSubmatch(job.Description, -1) {
		min, _ := strconv.Atoi(p[1])
		if min > 2 {
			return false
		}
		if min == 2 {
			hasTwoYears = true
		}
	}
	return hasTwoYears
}

// Claim at most one AI attempt. The transaction serializes workers and respects the
// application queue lock and a rolling 24-hour cap. Attempts include failed requests.
func (s *Service) claimPreparation(ctx context.Context, now time.Time) (preparationClaim, error) {
	var claim preparationClaim
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return claim, err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, "SELECT pg_advisory_xact_lock(701006)"); err != nil {
		return claim, err
	}
	var enabled, scheduled bool
	var limit int
	var filters Filters
	err = tx.QueryRow(ctx, "SELECT enabled,daily_limit FROM career_preparation_settings WHERE id=1 FOR UPDATE").Scan(&enabled, &limit)
	if err != nil {
		return claim, err
	}
	if _, err = tx.Exec(ctx, `UPDATE career_preparation_tasks SET status=CASE WHEN attempts<2 THEN 'retry' ELSE 'failed' END,
		next_attempt_at=now()+interval '1 hour',detail='Interrupted preparation' WHERE status='running' AND last_attempt_at<now()-interval '10 minutes'`); err != nil {
		return claim, err
	}
	if !enabled {
		return claim, tx.Commit(ctx)
	}
	err = tx.QueryRow(ctx, "SELECT enabled,filters FROM career_settings WHERE id=1").Scan(&scheduled, &filters)
	if err != nil {
		return claim, err
	}
	var resumeExists bool
	if err = tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM career_resume WHERE btrim(content)<>'')").Scan(&resumeExists); err != nil {
		return claim, err
	}
	if !scheduled || !resumeExists {
		return claim, tx.Commit(ctx)
	}
	var used, running int
	err = tx.QueryRow(ctx, `SELECT (SELECT count(*) FROM career_preparation_attempts WHERE created_at>now()-interval '24 hours'),
		(SELECT count(*) FROM career_preparation_tasks WHERE status='running')`).Scan(&used, &running)
	if err != nil {
		return claim, err
	}
	if used >= limit || running > 0 {
		return claim, tx.Commit(ctx)
	}
	if _, err = tx.Exec(ctx, "SELECT pg_advisory_xact_lock(701004)"); err != nil {
		return claim, err
	}
	var applicationCount int
	if err = tx.QueryRow(ctx, "SELECT count(*) FROM career_applications").Scan(&applicationCount); err != nil {
		return claim, err
	}
	rows, err := tx.Query(ctx, `SELECT o.id,o.data,coalesce(a.id,0),coalesce(t.attempts,0)
		FROM career_opportunities o
		LEFT JOIN career_applications a ON a.opportunity_id=o.id
		LEFT JOIN career_preparation_tasks t ON t.application_id=a.id
		WHERE o.run_id=(SELECT id FROM career_runs WHERE status IN ('complete','partial') ORDER BY id DESC LIMIT 1)
		AND EXISTS(
			SELECT 1 FROM career_sources src WHERE src.provider=o.data->>'provider'
			AND lower(src.slug)=lower(split_part(o.data->>'applyUrl','/',4))
			AND lower(src.company)=lower(o.data->>'company')
		)
		AND (a.id IS NULL OR (a.status='review' AND t.status='retry' AND t.attempts<2 AND t.next_attempt_at<=now()
			AND NOT EXISTS(SELECT 1 FROM career_application_drafts d WHERE d.application_id=a.id)))
		AND NOT EXISTS(
			SELECT 1 FROM career_applications a2 JOIN career_opportunities o2 ON o2.id=a2.opportunity_id
			WHERE o2.id<>o.id AND lower(o2.data->>'company')=lower(o.data->>'company')
			AND lower(o2.data->>'title')=lower(o.data->>'title') AND lower(o2.data->>'location')=lower(o.data->>'location')
		)
		ORDER BY (o.data->>'date') DESC NULLS LAST,o.id LIMIT 200`)
	if err != nil {
		return claim, err
	}
	var opportunityID int64
	for rows.Next() {
		var id, app int64
		var job Job
		var attempts int
		if err = rows.Scan(&id, &job, &app, &attempts); err != nil {
			rows.Close()
			return claim, err
		}
		if (app != 0 || applicationCount < 250) && preparationEligible(job, filters, now) {
			opportunityID, claim.ID, claim.Attempts = id, app, attempts+1
			break
		}
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return preparationClaim{}, err
	}
	if opportunityID == 0 {
		return preparationClaim{}, tx.Commit(ctx)
	}
	if claim.ID == 0 {
		err = tx.QueryRow(ctx, "INSERT INTO career_applications(opportunity_id,status,notes) VALUES($1,'review','Automatically shortlisted; verify eligibility and employer requirements.') ON CONFLICT DO NOTHING RETURNING id", opportunityID).Scan(&claim.ID)
		if errors.Is(err, pgx.ErrNoRows) {
			return preparationClaim{}, tx.Commit(ctx)
		}
		if err != nil {
			return preparationClaim{}, err
		}
	}
	_, err = tx.Exec(ctx, `INSERT INTO career_preparation_tasks(application_id,status,attempts) VALUES($1,'running',$2)
		ON CONFLICT(application_id) DO UPDATE SET status='running',attempts=excluded.attempts,last_attempt_at=now(),detail=''`, claim.ID, claim.Attempts)
	if err != nil {
		return preparationClaim{}, err
	}
	if _, err = tx.Exec(ctx, "INSERT INTO career_preparation_attempts(application_id) VALUES($1)", claim.ID); err != nil {
		return preparationClaim{}, err
	}
	if _, err = tx.Exec(ctx, "DELETE FROM career_preparation_attempts WHERE created_at<now()-interval '30 days'"); err != nil {
		return preparationClaim{}, err
	}
	return claim, tx.Commit(ctx)
}

func preparationFailure(err error, attempts int) (string, string) {
	if attempts < 2 && (errors.Is(err, ErrProvider) || errors.Is(err, ErrProviderQuota) || errors.Is(err, ErrConflict)) {
		return "retry", "Temporary AI failure or busy service; one bounded retry"
	}
	if errors.Is(err, ErrProviderAuth) || errors.Is(err, ErrProviderRequest) || errors.Is(err, ErrUnavailable) {
		return "failed", "AI configuration unavailable; review provider"
	}
	return "failed", "Preparation failed; review manually"
}

func (s *Service) finishPreparation(ctx context.Context, claim preparationClaim, draft string, prepareErr error) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var enabled bool
	if err = tx.QueryRow(ctx, "SELECT enabled FROM career_preparation_settings WHERE id=1 FOR UPDATE").Scan(&enabled); err != nil {
		return err
	}
	var status string
	var attempts int
	if err = tx.QueryRow(ctx, "SELECT status,attempts FROM career_preparation_tasks WHERE application_id=$1 FOR UPDATE", claim.ID).Scan(&status, &attempts); err != nil {
		return err
	}
	if status != "running" || attempts != claim.Attempts {
		return tx.Commit(ctx)
	}
	detail := ""
	if !enabled {
		status, detail = "cancelled", "Background preparation disabled; result discarded"
	} else if prepareErr != nil {
		status, detail = preparationFailure(prepareErr, claim.Attempts)
	} else {
		var appStatus string
		if err = tx.QueryRow(ctx, "SELECT status FROM career_applications WHERE id=$1 FOR UPDATE", claim.ID).Scan(&appStatus); err != nil {
			return err
		}
		status, detail = "cancelled", "Application changed or draft already exists"
		if appStatus == "review" && strings.TrimSpace(draft) != "" {
			result, err := tx.Exec(ctx, "INSERT INTO career_application_drafts(application_id,content,revision) VALUES($1,$2,1) ON CONFLICT DO NOTHING", claim.ID, draft)
			if err != nil {
				return err
			}
			if result.RowsAffected() == 1 {
				status, detail = "ready", "Draft saved for review; not submitted"
			}
		}
	}
	_, err = tx.Exec(ctx, "UPDATE career_preparation_tasks SET status=$2,detail=$3,next_attempt_at=now()+interval '1 hour' WHERE application_id=$1", claim.ID, status, detail)
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Service) preparationStep(ctx context.Context) error {
	if !s.WorkerEnabled() || !s.AIAvailable() {
		return nil
	}
	dbCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	claim, err := s.claimPreparation(dbCtx, time.Now())
	cancel()
	if err != nil || claim.ID == 0 {
		return err
	}
	// Read the opt-in immediately before the provider call. Revocation prevents
	// new calls; an already-started request cannot be recalled and is discarded.
	dbCtx, cancel = context.WithTimeout(ctx, 8*time.Second)
	var enabled bool
	err = s.pool.QueryRow(dbCtx, `SELECT p.enabled AND EXISTS(SELECT 1 FROM career_settings WHERE enabled) AND EXISTS(
		SELECT 1 FROM career_preparation_tasks t JOIN career_applications a ON a.id=t.application_id
		JOIN career_opportunities o ON o.id=a.opportunity_id JOIN career_sources src
		ON src.provider=o.data->>'provider' AND lower(src.slug)=lower(split_part(o.data->>'applyUrl','/',4))
		AND lower(src.company)=lower(o.data->>'company')
		WHERE t.application_id=$1 AND t.status='running' AND t.attempts=$2
	) FROM career_preparation_settings p WHERE id=1`, claim.ID, claim.Attempts).Scan(&enabled)
	cancel()
	var draft string
	if err == nil && enabled {
		draft, err = s.PrepareApplication(ctx, claim.ID, true)
	}
	dbCtx, cancel = context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	return s.finishPreparation(dbCtx, claim, draft, err)
}

package career

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Service struct {
	pool        *pgxpool.Pool
	ai          AIConfig
	aiClient    *http.Client
	boardClient *http.Client
	chatGate    chan struct{}
	wake        chan struct{}
	isolated    bool
}

func New(pool *pgxpool.Pool) *Service {
	return &Service{pool: pool, ai: AIConfigFromEnv(), aiClient: &http.Client{Timeout: 12 * time.Second, CheckRedirect: rejectRedirect}, boardClient: discoveryClient(), chatGate: make(chan struct{}, 1), wake: make(chan struct{}, 1)}
}

// NewWorkspace reuses job/AI functionality without the owner's mailbox,
// employer submission keys, or automatic sending permissions.
func NewWorkspace(pool *pgxpool.Pool) *Service {
	svc := New(pool)
	svc.isolated = true
	return svc
}

func (s *Service) OwnerIntegrations() bool { return !s.isolated }

func (s *Service) wakeWorker() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

func (s *Service) Available() bool    { return s.pool != nil }
func (s *Service) AIStatus() string   { return s.ai.status() }
func (s *Service) AIAvailable() bool  { return s.Available() && s.ai.Valid() }
func (s *Service) PDFAvailable() bool { return pdfAvailable() }

func (s *Service) Sources(ctx context.Context) ([]Source, error) {
	rows, err := s.pool.Query(ctx, "SELECT id,company,provider,slug,verified_at FROM career_sources ORDER BY company,id LIMIT 250")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Source{}
	for rows.Next() {
		var x Source
		if err := rows.Scan(&x.ID, &x.Company, &x.Provider, &x.Slug, &x.VerifiedAt); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

func (s *Service) AddSource(ctx context.Context, source Source) error {
	source.Company = strings.TrimSpace(source.Company)
	source.Slug = strings.TrimSpace(source.Slug)
	if !validSource(source) {
		return ErrInvalid
	}
	// A successful official API response verifies reachability, not ownership; admin confirms employer.
	if _, err := fetchBoard(ctx, s.boardClient, source); err != nil {
		return err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, "SELECT pg_advisory_xact_lock(701003)"); err != nil {
		return err
	}
	var count int
	var exists bool
	if err = tx.QueryRow(ctx, "SELECT count(*),coalesce(bool_or(provider=$1 AND slug=$2),false) FROM career_sources", source.Provider, source.Slug).Scan(&count, &exists); err != nil {
		return err
	}
	if count >= maxSources && !exists {
		return ErrConflict
	}
	_, err = tx.Exec(ctx, `INSERT INTO career_sources(company,provider,slug,verified_at) VALUES($1,$2,$3,now())
	ON CONFLICT(provider,slug) DO UPDATE SET company=excluded.company,verified_at=now()`, source.Company, source.Provider, source.Slug)
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Service) RemoveSource(ctx context.Context, id int64) error {
	if id <= 0 {
		return ErrInvalid
	}
	_, err := s.pool.Exec(ctx, "DELETE FROM career_sources WHERE id=$1", id)
	return err
}

func (s *Service) Settings(ctx context.Context) (Settings, error) {
	result := Settings{Filters: DefaultFilters()}
	err := s.pool.QueryRow(ctx, "SELECT enabled,interval_hours,filters,next_run_at FROM career_settings WHERE id=1").Scan(&result.Enabled, &result.IntervalHours, &result.Filters, &result.NextRunAt)
	return result, err
}

func (s *Service) SaveSettings(ctx context.Context, v Settings) error {
	if !ValidFilters(v.Filters) || v.IntervalHours < 6 || v.IntervalHours > 168 {
		return ErrInvalid
	}
	raw, err := json.Marshal(v.Filters)
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, `UPDATE career_settings SET enabled=$1,interval_hours=$2,filters=$3::jsonb,
	next_run_at=now()+make_interval(hours=>$2) WHERE id=1`, v.Enabled, v.IntervalHours, string(raw))
	if err == nil {
		s.wakeWorker()
	}
	return err
}

func (s *Service) Queue(ctx context.Context, f Filters) error {
	if !ValidFilters(f) {
		return ErrInvalid
	}
	var count int
	if err := s.pool.QueryRow(ctx, "SELECT count(*) FROM career_sources").Scan(&count); err != nil {
		return err
	}
	if count == 0 {
		return ErrSource
	}
	raw, err := json.Marshal(f)
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, "INSERT INTO career_runs(status,filters) VALUES('queued',$1::jsonb)", string(raw))
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return ErrConflict
	}
	if err == nil {
		s.wakeWorker()
	}
	return err
}

func (s *Service) Runs(ctx context.Context) ([]Run, error) {
	rows, err := s.pool.Query(ctx, "SELECT id,status,created_at,boards,successful,matches,warnings FROM career_runs ORDER BY id DESC LIMIT 20")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Run{}
	for rows.Next() {
		var r Run
		if err := rows.Scan(&r.ID, &r.Status, &r.CreatedAt, &r.Boards, &r.Successful, &r.Matches, &r.Warnings); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Service) Jobs(ctx context.Context) ([]Job, error) {
	rows, err := s.pool.Query(ctx, `SELECT id,data - 'description' FROM career_opportunities WHERE run_id=(SELECT id FROM career_runs WHERE status IN ('complete','partial') ORDER BY id DESC LIMIT 1) ORDER BY id LIMIT 200`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Job{}
	for rows.Next() {
		var j Job
		var id int64
		if err := rows.Scan(&id, &j); err != nil {
			return nil, err
		}
		j.ID = id
		out = append(out, j)
	}
	return out, rows.Err()
}

func (s *Service) Resume(ctx context.Context) (string, error) {
	var value string
	err := s.pool.QueryRow(ctx, "SELECT content FROM career_resume WHERE id=1").Scan(&value)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return value, err
}

func (s *Service) SaveResume(ctx context.Context, value string) error {
	value = strings.TrimSpace(value)
	if len(value) > 20000 || strings.ContainsRune(value, 0) {
		return ErrInvalid
	}
	if value == "" {
		_, err := s.pool.Exec(ctx, "DELETE FROM career_resume WHERE id=1")
		return err
	}
	_, err := s.pool.Exec(ctx, `INSERT INTO career_resume(id,content) VALUES(1,$1)
	ON CONFLICT(id) DO UPDATE SET content=excluded.content,updated_at=now()`, value)
	return err
}

func (s *Service) Messages(ctx context.Context) ([]Message, error) {
	rows, err := s.pool.Query(ctx, `SELECT role,content,created_at FROM (SELECT id,role,content,created_at FROM career_messages ORDER BY id DESC LIMIT 40) AS latest ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Message{}
	for rows.Next() {
		var m Message
		if err := rows.Scan(&m.Role, &m.Content, &m.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *Service) ClearMessages(ctx context.Context) error {
	select {
	case s.chatGate <- struct{}{}:
		defer s.releaseChat()
	default:
		return ErrConflict
	}
	_, err := s.pool.Exec(ctx, "DELETE FROM career_messages")
	return err
}

func (s *Service) saveTurn(ctx context.Context, question, answer string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, "INSERT INTO career_messages(role,content) VALUES ('user',$1),('assistant',$2)", question, answer); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, "DELETE FROM career_messages WHERE id NOT IN (SELECT id FROM career_messages ORDER BY id DESC LIMIT 200)"); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Service) Applications(ctx context.Context) ([]Application, error) {
	rows, err := s.pool.Query(ctx, `SELECT a.id,o.id,o.data - 'description',a.status,a.notes,a.updated_at,coalesce(CASE WHEN e.channel='email' THEN e.status END,''),coalesce(CASE WHEN e.channel='greenhouse' THEN e.status END,'') FROM career_applications a JOIN career_opportunities o ON o.id=a.opportunity_id LEFT JOIN career_email_apply_attempts e ON e.application_id=a.id ORDER BY a.updated_at DESC LIMIT 250`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Application{}
	for rows.Next() {
		var a Application
		var id int64
		if err := rows.Scan(&a.ID, &id, &a.Job, &a.Status, &a.Notes, &a.UpdatedAt, &a.EmailStatus, &a.PortalStatus); err != nil {
			return nil, err
		}
		a.Job.ID = id
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *Service) QueueApplication(ctx context.Context, id int64) error {
	if id <= 0 {
		return ErrInvalid
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, "SELECT pg_advisory_xact_lock(701004)"); err != nil {
		return err
	}
	var count int
	if err = tx.QueryRow(ctx, "SELECT count(*) FROM career_applications").Scan(&count); err != nil {
		return err
	}
	if count >= 250 {
		return ErrConflict
	}
	result, err := tx.Exec(ctx, `INSERT INTO career_applications(opportunity_id,status) SELECT id,'review' FROM career_opportunities WHERE id=$1 ON CONFLICT DO NOTHING`, id)
	if err != nil {
		return err
	}
	if result.RowsAffected() == 0 {
		return ErrConflict
	}
	return tx.Commit(ctx)
}

func validTransition(from, to string) bool {
	if from == to {
		return true
	}
	switch from {
	case "review":
		return to == "approved" || to == "withdrawn"
	case "approved":
		return to == "applied" || to == "withdrawn"
	case "applied":
		return to == "interview" || to == "rejected" || to == "withdrawn"
	case "interview":
		return to == "rejected" || to == "withdrawn"
	}
	return false
}

func (s *Service) UpdateApplication(ctx context.Context, id int64, status, notes string) error {
	if id <= 0 || len(notes) > 2000 {
		return ErrInvalid
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var current string
	if err = tx.QueryRow(ctx, "SELECT status FROM career_applications WHERE id=$1 FOR UPDATE", id).Scan(&current); err != nil {
		return err
	}
	if !validTransition(current, status) {
		return ErrInvalid
	}
	_, err = tx.Exec(ctx, "UPDATE career_applications SET status=$2,notes=$3,updated_at=now() WHERE id=$1", id, status, notes)
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// Worker is idle until manual discovery or an explicitly enabled schedule.
func (s *Service) WorkerEnabled() bool {
	return s.Available() && os.Getenv("CAREER_WORKER_ENABLED") != "false"
}

// Keep run results in one transaction; an interrupted run never publishes partial database writes.
func (s *Service) finishRun(ctx context.Context, id int64, jobs []Job, boards, successful int, warnings []string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var status string
	if err = tx.QueryRow(ctx, "SELECT status FROM career_runs WHERE id=$1 FOR UPDATE", id).Scan(&status); err != nil {
		return err
	}
	if status != "running" {
		return ErrConflict
	}
	for _, job := range jobs {
		raw, err := json.Marshal(job)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO career_opportunities(job_key,data,run_id) VALUES($1,$2::jsonb,$3)
		ON CONFLICT(job_key) DO UPDATE SET data=excluded.data,run_id=excluded.run_id,discovered_at=now()`, jobKey(job), string(raw), id)
		if err != nil {
			return err
		}
	}
	status = "complete"
	if successful == 0 {
		status = "failed"
	} else if successful < boards {
		status = "partial"
	}
	warningJSON, err := json.Marshal(warnings)
	if err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, "UPDATE career_runs SET status=$2,finished_at=now(),boards=$3,successful=$4,matches=$5,warnings=$6::jsonb WHERE id=$1", id, status, boards, successful, len(jobs), string(warningJSON)); err != nil {
		return err
	}
	// Retain tracked opportunities; bound untracked history to 30 days and old run metadata to 100.
	if _, err = tx.Exec(ctx, "DELETE FROM career_opportunities WHERE discovered_at<now()-interval '30 days' AND id NOT IN (SELECT opportunity_id FROM career_applications)"); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, "DELETE FROM career_runs WHERE id NOT IN (SELECT id FROM career_runs ORDER BY id DESC LIMIT 100) AND id NOT IN (SELECT run_id FROM career_opportunities)"); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

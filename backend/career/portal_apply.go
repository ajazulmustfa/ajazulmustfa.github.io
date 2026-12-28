package career

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"
)

type PortalApplySettings struct {
	Enabled    bool   `json:"enabled"`
	DailyLimit int    `json:"dailyLimit"`
	Boards     string `json:"boards"`
	Consent    bool   `json:"consent"`
}

type PortalApplyStatus struct {
	Enabled          bool     `json:"enabled"`
	DailyLimit       int      `json:"dailyLimit"`
	Boards           string   `json:"boards"`
	AuthorizedBoards []string `json:"authorizedBoards"`
	ResumeReady      bool     `json:"resumeReady"`
	Attempts         int      `json:"attempts"`
	Sent             int      `json:"sent"`
	Uncertain        int      `json:"uncertain"`
	Skipped          int      `json:"skipped"`
}

// Employer-provided Job Board API keys only, server-side.
func greenhouseKeys() map[string]string {
	keys := map[string]string{}
	raw := os.Getenv("CAREER_GREENHOUSE_APPLICATION_KEYS")
	if len(raw) > 16000 || json.Unmarshal([]byte(raw), &keys) != nil || len(keys) > 50 {
		return nil
	}
	for slug, key := range keys {
		if slug != strings.ToLower(slug) || slug == "internal" || !validSource(Source{Company: "Verified", Provider: "greenhouse", Slug: slug}) || len(key) < 16 || len(key) > 256 || strings.ContainsAny(key, "\r\n\x00:") || strings.TrimSpace(key) != key {
			return nil
		}
	}
	return keys
}

func portalBoards(value string, keys map[string]string) (map[string]string, error) {
	allow := map[string]string{}
	if len(value) > 4000 {
		return nil, ErrInvalid
	}
	for _, slug := range strings.FieldsFunc(strings.ToLower(value), portalBoardSeparator) {
		slug = strings.TrimSpace(slug)
		if slug == "" {
			continue
		}
		if keys[slug] == "" {
			return nil, ErrInvalid
		}
		allow[slug] = keys[slug]
	}
	return allow, nil
}

func portalBoardSeparator(r rune) bool { return r == ',' || r == '\n' }

func permittedPortal(job Job, allow map[string]string) (Source, string, bool) {
	u, err := url.Parse(job.ApplyURL)
	if err != nil || job.Provider != "greenhouse" {
		return Source{}, "", false
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) != 3 || !numericID.MatchString(parts[2]) || strings.Contains(u.Host, ".eu.") {
		return Source{}, "", false
	}
	source := Source{Company: job.Company, Provider: "greenhouse", Slug: parts[0]}
	if !validSource(source) || officialLink(job.ApplyURL, source) == "" || allow[strings.ToLower(source.Slug)] == "" {
		return Source{}, "", false
	}
	return source, "https://boards-api.greenhouse.io/v1/boards/" + url.PathEscape(source.Slug) + "/jobs/" + parts[2], true
}

func (s *Service) PortalApplyStatus(ctx context.Context) (PortalApplyStatus, error) {
	if s.isolated {
		return PortalApplyStatus{AuthorizedBoards: []string{}}, nil
	}
	out := PortalApplyStatus{AuthorizedBoards: []string{}}
	for slug := range greenhouseKeys() {
		out.AuthorizedBoards = append(out.AuthorizedBoards, slug)
	}
	sort.Strings(out.AuthorizedBoards)
	err := s.pool.QueryRow(ctx, `SELECT p.enabled,p.daily_limit,p.boards,octet_length(e.resume_pdf)>0,
		(SELECT count(*) FROM career_email_apply_attempts WHERE created_at>now()-interval '24 hours'),
		(SELECT count(*) FROM career_email_apply_attempts WHERE channel='greenhouse' AND status='sent'),
		(SELECT count(*) FROM career_email_apply_attempts WHERE channel='greenhouse' AND status IN ('reserved','uncertain')),
		(SELECT count(*) FROM career_email_apply_attempts WHERE channel='greenhouse' AND status='skipped')
		FROM career_portal_apply_settings p CROSS JOIN career_email_apply_settings e WHERE p.id=1 AND e.id=1`).Scan(&out.Enabled, &out.DailyLimit, &out.Boards, &out.ResumeReady, &out.Attempts, &out.Sent, &out.Uncertain, &out.Skipped)
	return out, err
}

func (s *Service) SavePortalApplySettings(ctx context.Context, input PortalApplySettings) error {
	if !input.Enabled {
		_, err := s.pool.Exec(ctx, "UPDATE career_portal_apply_settings SET enabled=false WHERE id=1")
		return err
	}
	allow, err := portalBoards(input.Boards, greenhouseKeys())
	if err != nil || len(allow) == 0 || !input.Consent || input.DailyLimit < 1 || input.DailyLimit > 3 {
		return ErrInvalid
	}
	if !s.WorkerEnabled() {
		return ErrUnavailable
	}
	profile, err := s.ApplicantProfile(ctx)
	if err != nil {
		return err
	}
	if !validProfile(profile.Profile) || strings.TrimSpace(profile.Profile.FirstName) == "" || strings.TrimSpace(profile.Profile.LastName) == "" || !simpleEmail(profile.Profile.Email) {
		return ErrInvalid
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var ready bool
	if err = tx.QueryRow(ctx, "SELECT octet_length(resume_pdf)>0 FROM career_email_apply_settings WHERE id=1 FOR UPDATE").Scan(&ready); err != nil {
		return err
	}
	if !ready {
		return ErrInvalid
	}
	result, err := tx.Exec(ctx, `UPDATE career_portal_apply_settings SET enabled=true,daily_limit=$1,boards=$2 WHERE id=1
		AND EXISTS(SELECT 1 FROM career_preparation_settings WHERE enabled)
		AND EXISTS(SELECT 1 FROM career_settings WHERE enabled)`, input.DailyLimit, input.Boards)
	if err != nil {
		return err
	}
	if result.RowsAffected() != 1 {
		return ErrInvalid
	}
	if err = tx.Commit(ctx); err != nil {
		return err
	}
	s.wakeWorker()
	return nil
}

type greenhouseField struct {
	Name string `json:"name"`
	Type string `json:"type"`
}

type greenhouseQuestion struct {
	Required *bool             `json:"required"`
	Fields   []greenhouseField `json:"fields"`
}

type greenhouseForm struct {
	ID            int64     `json:"id"`
	InternalJobID *int64    `json:"internal_job_id"`
	Title         string    `json:"title"`
	AbsoluteURL   string    `json:"absolute_url"`
	Content       string    `json:"content"`
	Published     time.Time `json:"first_published"`
	Location      struct {
		Name string `json:"name"`
	} `json:"location"`
	Questions         []greenhouseQuestion `json:"questions"`
	LocationQuestions json.RawMessage      `json:"location_questions"`
	Compliance        json.RawMessage      `json:"compliance"`
	Demographics      json.RawMessage      `json:"demographic_questions"`
	DataCompliance    json.RawMessage      `json:"data_compliance"`
	AIDisclaimer      json.RawMessage      `json:"include_ai_disclaimer"`
	Deadline          json.RawMessage      `json:"application_deadline"`
}

func emptyFormField(raw json.RawMessage) bool {
	switch strings.TrimSpace(string(raw)) {
	case "", "null", "[]", "{}", "false", "\"\"":
		return true
	}
	return false
}

func greenhousePayload(form greenhouseForm, profile ApplicantProfile, pdf []byte) (map[string]string, error) {
	if form.Questions == nil || !emptyFormField(form.LocationQuestions) || !emptyFormField(form.Compliance) || !emptyFormField(form.Demographics) || !emptyFormField(form.DataCompliance) || !emptyFormField(form.AIDisclaimer) || !emptyFormField(form.Deadline) || !validProfile(profile) || !simpleEmail(profile.Email) || strings.TrimSpace(profile.FirstName) == "" || strings.TrimSpace(profile.LastName) == "" || !bytes.HasPrefix(pdf, []byte("%PDF-")) || len(pdf) > MaxPDFBytes {
		return nil, ErrInvalid
	}
	values := map[string]string{"first_name": profile.FirstName, "last_name": profile.LastName, "email": profile.Email, "phone": profile.Phone}
	payload := map[string]string{}
	for _, question := range form.Questions {
		if question.Required == nil || len(question.Fields) == 0 {
			return nil, ErrInvalid
		}
		answered := false
		for _, field := range question.Fields {
			if field.Type == "input_text" && strings.TrimSpace(values[field.Name]) != "" {
				payload[field.Name] = values[field.Name]
				answered = true
			}
			if field.Name == "resume" && field.Type == "input_file" {
				payload["resume_content"] = base64.StdEncoding.EncodeToString(pdf)
				payload["resume_content_filename"] = "CV.pdf"
				answered = true
			}
		}
		if *question.Required && !answered {
			return nil, ErrInvalid
		}
	}
	for _, key := range []string{"first_name", "last_name", "email", "resume_content"} {
		if payload[key] == "" {
			return nil, ErrInvalid
		}
	}
	return payload, nil
}

func (s *Service) livePortalJob(ctx context.Context, candidate emailCandidate) (Job, greenhouseForm, bool) {
	var form greenhouseForm
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, candidate.recipient+"?questions=true", nil)
	if err != nil {
		return Job{}, form, false
	}
	resp, err := s.boardClient.Do(req)
	if err != nil {
		return Job{}, form, false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&form) != nil || form.InternalJobID == nil || *form.InternalJobID <= 0 || form.ID <= 0 || !strings.HasSuffix(candidate.recipient, "/"+strconv.FormatInt(form.ID, 10)) {
		return Job{}, form, false
	}
	job := Job{Company: candidate.source.Company, Provider: "greenhouse", Title: form.Title, Location: form.Location.Name, Description: textHTML(form.Content), ApplyURL: officialLink(form.AbsoluteURL, candidate.source), Date: datePointer(form.Published), DateKind: "first published"}
	return job, form, job.ApplyURL != "" && jobKey(job) == jobKey(candidate.job) && job.Title == candidate.job.Title && job.Location == candidate.job.Location && preparationEligible(job, candidate.filters, time.Now())
}

func submitGreenhouse(ctx context.Context, endpoint, key string, payload map[string]string) error {
	return submitGreenhouseWithClient(ctx, discoveryClient(), endpoint, key, payload)
}

func submitGreenhouseWithClient(ctx context.Context, client *http.Client, endpoint, key string, payload map[string]string) error {
	u, err := url.Parse(endpoint)
	if err != nil || u.Scheme != "https" || u.Host != "boards-api.greenhouse.io" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || key == "" {
		return ErrInvalid
	}
	p := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(p) != 5 || p[0] != "v1" || p[1] != "boards" || !slugPattern.MatchString(p[2]) || p[2] == "internal" || p[3] != "jobs" || !numericID.MatchString(p[4]) {
		return ErrInvalid
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return ErrInvalid
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return ErrInvalid
	}
	req.Header.Set("Content-Type", "application/json")
	req.SetBasicAuth(key, "")
	resp, err := client.Do(req)
	if err != nil {
		return ErrUnavailable
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
		return ErrUnavailable
	}
	return nil
}

func (s *Service) portalApplyStep(ctx context.Context) error {
	if s.isolated {
		return nil
	}
	if !s.WorkerEnabled() || len(greenhouseKeys()) == 0 {
		return nil
	}
	dbCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	candidate, err := s.reservePortalApplication(dbCtx)
	cancel()
	if err != nil || candidate.id == 0 {
		return err
	}
	checkCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	job, form, live := s.livePortalJob(checkCtx, candidate)
	cancel()
	if !live {
		_, err := s.pool.Exec(ctx, "UPDATE career_email_apply_attempts SET status='skipped',updated_at=now() WHERE application_id=$1 AND channel='greenhouse' AND status='reserved'", candidate.id)
		return err
	}
	return s.deliverReservedPortal(ctx, candidate, job, form, submitGreenhouse)
}

func (s *Service) reservePortalApplication(ctx context.Context) (emailCandidate, error) {
	var candidate emailCandidate
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return candidate, err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, "SELECT pg_advisory_xact_lock(701007)"); err != nil {
		return candidate, err
	}
	// Never resend an ambiguous delivery after a crash.
	if _, err = tx.Exec(ctx, "UPDATE career_email_apply_attempts SET status='uncertain',updated_at=now() WHERE status='reserved' AND created_at<now()-interval '10 minutes'"); err != nil {
		return candidate, err
	}
	var enabled bool
	var limit, used int
	var recipients string
	var filters Filters
	err = tx.QueryRow(ctx, `SELECT g.enabled AND octet_length(e.resume_pdf)>0 AND p.enabled AND c.enabled,g.daily_limit,g.boards,c.filters,
		(SELECT count(*) FROM career_email_apply_attempts WHERE created_at>now()-interval '24 hours')
		FROM career_email_apply_settings e CROSS JOIN career_portal_apply_settings g CROSS JOIN career_preparation_settings p CROSS JOIN career_settings c WHERE e.id=1 FOR UPDATE OF g`).Scan(&enabled, &limit, &recipients, &filters, &used)
	if err != nil {
		return candidate, err
	}
	if !enabled || used >= limit {
		return candidate, tx.Commit(ctx)
	}
	allow, err := portalBoards(recipients, greenhouseKeys())
	if err != nil {
		return candidate, tx.Commit(ctx)
	}
	rows, err := tx.Query(ctx, `SELECT a.id,o.data FROM career_applications a JOIN career_opportunities o ON o.id=a.opportunity_id
		JOIN career_preparation_tasks t ON t.application_id=a.id AND t.status='ready'
		JOIN career_application_drafts d ON d.application_id=a.id AND btrim(d.content)<>''
		JOIN career_sources src ON src.provider=o.data->>'provider' AND lower(src.slug)=lower(split_part(o.data->>'applyUrl','/',4))
		AND lower(src.company)=lower(o.data->>'company')
		WHERE a.status='review' AND o.run_id=(SELECT id FROM career_runs WHERE status IN ('complete','partial') ORDER BY id DESC LIMIT 1)
		AND NOT EXISTS(SELECT 1 FROM career_email_apply_attempts x WHERE x.application_id=a.id)
		AND NOT EXISTS(SELECT 1 FROM career_email_apply_attempts x JOIN career_applications a2 ON a2.id=x.application_id
			JOIN career_opportunities o2 ON o2.id=a2.opportunity_id WHERE lower(o2.data->>'company')=lower(o.data->>'company')
			AND lower(o2.data->>'title')=lower(o.data->>'title') AND lower(o2.data->>'location')=lower(o.data->>'location'))
		ORDER BY a.id LIMIT 200`)
	if err != nil {
		return candidate, err
	}
	for rows.Next() {
		var id int64
		var job Job
		if err = rows.Scan(&id, &job); err != nil {
			rows.Close()
			return candidate, err
		}
		source, recipient, ok := permittedPortal(job, allow)
		if ok && preparationEligible(job, filters, time.Now()) {
			candidate = emailCandidate{id: id, job: job, source: source, recipient: recipient, filters: filters}
			break
		}
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return emailCandidate{}, err
	}
	if candidate.id != 0 {
		if _, err = tx.Exec(ctx, "INSERT INTO career_email_apply_attempts(application_id,recipient,status,channel) VALUES($1,$2,'reserved','greenhouse')", candidate.id, candidate.recipient); err != nil {
			return emailCandidate{}, err
		}
	}
	return candidate, tx.Commit(ctx)
}

func (s *Service) deliverReservedPortal(ctx context.Context, candidate emailCandidate, job Job, form greenhouseForm, send func(context.Context, string, string, map[string]string) error) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var enabled bool
	var recipients string
	var pdf []byte
	var profile ApplicantProfile
	if err = tx.QueryRow(ctx, "SELECT resume_pdf FROM career_email_apply_settings WHERE id=1 FOR UPDATE").Scan(&pdf); err != nil {
		return err
	}
	var filters Filters
	var appStatus, attemptStatus string
	err = tx.QueryRow(ctx, `SELECT g.enabled AND p.enabled AND c.enabled,g.boards,c.filters
		FROM career_email_apply_settings e CROSS JOIN career_portal_apply_settings g CROSS JOIN career_settings c CROSS JOIN career_preparation_settings p WHERE e.id=1 FOR UPDATE OF g`).Scan(&enabled, &recipients, &filters)
	if err != nil {
		return err
	}
	if err = tx.QueryRow(ctx, "SELECT data FROM career_applicant_profile WHERE id=1 FOR SHARE").Scan(&profile); err != nil {
		return err
	}
	if err = tx.QueryRow(ctx, "SELECT status FROM career_applications WHERE id=$1 FOR UPDATE", candidate.id).Scan(&appStatus); err != nil {
		return err
	}
	if err = tx.QueryRow(ctx, "SELECT status FROM career_email_apply_attempts WHERE application_id=$1 AND channel='greenhouse' FOR UPDATE", candidate.id).Scan(&attemptStatus); err != nil {
		return err
	}
	if attemptStatus != "reserved" {
		return tx.Commit(ctx)
	}
	var sourceExists bool
	err = tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM career_sources WHERE provider=$1 AND lower(slug)=lower($2) AND company=$3)", candidate.source.Provider, candidate.source.Slug, candidate.source.Company).Scan(&sourceExists)
	if err != nil {
		return err
	}
	allow, _ := portalBoards(recipients, greenhouseKeys())
	_, recipient, permitted := permittedPortal(job, allow)
	status := "skipped"
	if enabled && sourceExists && permitted && recipient == candidate.recipient && appStatus == "review" && len(pdf) > 0 && validProfile(profile) && preparationEligible(job, filters, time.Now()) {
		message, err := greenhousePayload(form, profile, pdf)
		if err == nil {
			status = "uncertain"
			if send(ctx, recipient, greenhouseKeys()[strings.ToLower(candidate.source.Slug)], message) == nil {
				status = "sent"
				if _, err = tx.Exec(ctx, "UPDATE career_applications SET status='applied',notes=left(notes||' | Greenhouse API accepted application; recruiter receipt not confirmed.',2000),updated_at=now() WHERE id=$1", candidate.id); err != nil {
					return err
				}
			}
		}
	}
	if _, err = tx.Exec(ctx, "UPDATE career_email_apply_attempts SET status=$2,updated_at=now() WHERE application_id=$1 AND channel='greenhouse'", candidate.id, status); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

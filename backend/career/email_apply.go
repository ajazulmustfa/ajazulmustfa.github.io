package career

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/base64"
	"fmt"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/smtp"
	"net/textproto"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"
)

type EmailApplySettings struct {
	Enabled    bool   `json:"enabled"`
	DailyLimit int    `json:"dailyLimit"`
	Recipients string `json:"recipients"`
	Consent    bool   `json:"consent"`
}

type EmailApplyStatus struct {
	Enabled     bool   `json:"enabled"`
	DailyLimit  int    `json:"dailyLimit"`
	Recipients  string `json:"recipients"`
	Configured  bool   `json:"configured"`
	ResumeReady bool   `json:"resumeReady"`
	Attempts    int    `json:"attempts"`
	Sent        int    `json:"sent"`
	Uncertain   int    `json:"uncertain"`
	Skipped     int    `json:"skipped"`
}

type emailSender struct {
	address  string
	password string
}

func simpleEmail(value string) bool {
	if len(value) > 254 || strings.ContainsAny(value, "\r\n\x00") {
		return false
	}
	address, err := mail.ParseAddress(value)
	return err == nil && address.Address == value && address.Name == "" && strings.Contains(value, "@")
}

func emailSenderFromEnv() emailSender {
	return emailSender{address: strings.TrimSpace(os.Getenv("CAREER_APPLY_GMAIL")), password: strings.ReplaceAll(strings.TrimSpace(os.Getenv("CAREER_APPLY_GMAIL_APP_PASSWORD")), " ", "")}
}

func (s emailSender) configured() bool {
	return simpleEmail(s.address) && strings.HasSuffix(strings.ToLower(s.address), "@gmail.com") && len(s.password) == 16
}

// Only exact, administrator-approved employer board and mailbox pairs.
func emailRecipients(value string) (map[string]string, error) {
	result := map[string]string{}
	if len(value) > 8000 {
		return nil, ErrInvalid
	}
	for _, line := range strings.Split(value, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		key, recipient, ok := strings.Cut(line, "=")
		provider, slug, valid := strings.Cut(strings.TrimSpace(key), ":")
		recipient = strings.TrimSpace(recipient)
		key = strings.ToLower(provider + ":" + slug)
		if !ok || !valid || !validSource(Source{Company: "Verified", Provider: provider, Slug: slug}) || !simpleEmail(recipient) || result[key] != "" || len(result) >= 50 {
			return nil, ErrInvalid
		}
		result[key] = recipient
	}
	return result, nil
}

var directEmailInvitation = regexp.MustCompile(`(?i)\b(?:to apply[,:]?\s+|apply by email[.:]?\s+)(?:email|send)\s+(?:us\s+)?(?:your\s+)?(?:resume|résumé|cv)\s+(?:as\s+a\s+pdf\s+)?(?:to|at)\s+([a-z0-9._%+~-]+@[a-z0-9.-]+\.[a-z]{2,})\b`)
var manualEmailRequirements = regexp.MustCompile(`(?i)\b(?:cover letter|salary expectation|salary history|screening question|application question|subject line|work authorization|security clearance|visa sponsorship|portfolio required|only apply via|do not email|do not send|never email|never send|don't email|don't send|no email applications|no unsolicited|no agencies)\b`)

func permittedEmail(job Job, allow map[string]string) (Source, string, bool) {
	u, err := url.Parse(job.ApplyURL)
	if err != nil {
		return Source{}, "", false
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) != 3 {
		return Source{}, "", false
	}
	source := Source{Company: job.Company, Provider: job.Provider, Slug: parts[0]}
	to := allow[strings.ToLower(source.Provider+":"+source.Slug)]
	if !validSource(source) || officialLink(job.ApplyURL, source) == "" || to == "" || manualEmailRequirements.MatchString(job.Description) {
		return Source{}, "", false
	}
	matches := directEmailInvitation.FindAllStringSubmatch(job.Description, -1)
	if len(matches) != 1 || !strings.EqualFold(matches[0][1], to) {
		return Source{}, "", false
	}
	return source, to, true
}

func (s *Service) EmailApplyStatus(ctx context.Context) (EmailApplyStatus, error) {
	if s.isolated {
		out := EmailApplyStatus{Configured: false}
		return out, nil
	}
	out := EmailApplyStatus{Configured: emailSenderFromEnv().configured()}
	err := s.pool.QueryRow(ctx, `SELECT enabled,daily_limit,recipients,octet_length(resume_pdf)>0,
		(SELECT count(*) FROM career_email_apply_attempts WHERE created_at>now()-interval '24 hours'),
		(SELECT count(*) FROM career_email_apply_attempts WHERE channel='email' AND status='sent'),
		(SELECT count(*) FROM career_email_apply_attempts WHERE channel='email' AND status IN ('reserved','uncertain')),
		(SELECT count(*) FROM career_email_apply_attempts WHERE channel='email' AND status='skipped')
		FROM career_email_apply_settings WHERE id=1`).Scan(&out.Enabled, &out.DailyLimit, &out.Recipients, &out.ResumeReady, &out.Attempts, &out.Sent, &out.Uncertain, &out.Skipped)
	return out, err
}

func (s *Service) SaveEmailApplySettings(ctx context.Context, input EmailApplySettings) error {
	if !input.Enabled {
		_, err := s.pool.Exec(ctx, "UPDATE career_email_apply_settings SET enabled=false WHERE id=1")
		return err
	}
	recipients, err := emailRecipients(input.Recipients)
	if err != nil || len(recipients) == 0 || !input.Consent || input.DailyLimit < 1 || input.DailyLimit > 3 {
		return ErrInvalid
	}
	sender := emailSenderFromEnv()
	if !sender.configured() || !s.WorkerEnabled() {
		return ErrUnavailable
	}
	profile, err := s.ApplicantProfile(ctx)
	if err != nil {
		return err
	}
	if !emailProfileMatches(profile.Profile, sender) {
		return ErrInvalid
	}
	result, err := s.pool.Exec(ctx, `UPDATE career_email_apply_settings SET enabled=true,daily_limit=$1,recipients=$2 WHERE id=1
		AND octet_length(resume_pdf)>0 AND EXISTS(SELECT 1 FROM career_preparation_settings WHERE enabled)
		AND EXISTS(SELECT 1 FROM career_settings WHERE enabled)`, input.DailyLimit, input.Recipients)
	if err != nil {
		return err
	}
	if result.RowsAffected() != 1 {
		return ErrInvalid
	}
	s.wakeWorker()
	return nil
}

func emailProfileMatches(profile ApplicantProfile, sender emailSender) bool {
	return validProfile(profile) && strings.TrimSpace(profile.FirstName) != "" && strings.TrimSpace(profile.LastName) != "" && strings.EqualFold(profile.Email, sender.address)
}

func (s *Service) SaveEmailResume(ctx context.Context, pdf []byte) error {
	if len(pdf) != 0 {
		if _, err := ParsePDF(ctx, pdf); err != nil {
			return err
		}
	}
	if pdf == nil {
		pdf = []byte{}
	}
	// Replacing/deleting the original PDF revokes sending consent.
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, "UPDATE career_email_apply_settings SET resume_pdf=$1,enabled=false WHERE id=1", pdf); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, "UPDATE career_portal_apply_settings SET enabled=false WHERE id=1"); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

type emailCandidate struct {
	id        int64
	job       Job
	source    Source
	recipient string
	filters   Filters
}

func (s *Service) reserveEmailApplication(ctx context.Context) (emailCandidate, error) {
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
	err = tx.QueryRow(ctx, `SELECT e.enabled AND octet_length(e.resume_pdf)>0 AND p.enabled AND c.enabled,e.daily_limit,e.recipients,c.filters,
		(SELECT count(*) FROM career_email_apply_attempts WHERE created_at>now()-interval '24 hours')
		FROM career_email_apply_settings e CROSS JOIN career_preparation_settings p CROSS JOIN career_settings c WHERE e.id=1 FOR UPDATE OF e`).Scan(&enabled, &limit, &recipients, &filters, &used)
	if err != nil {
		return candidate, err
	}
	if !enabled || used >= limit {
		return candidate, tx.Commit(ctx)
	}
	allow, err := emailRecipients(recipients)
	if err != nil {
		return candidate, err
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
		source, recipient, ok := permittedEmail(job, allow)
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
		if _, err = tx.Exec(ctx, "INSERT INTO career_email_apply_attempts(application_id,recipient,status) VALUES($1,$2,'reserved')", candidate.id, candidate.recipient); err != nil {
			return emailCandidate{}, err
		}
	}
	return candidate, tx.Commit(ctx)
}

func (s *Service) liveEmailJob(ctx context.Context, candidate emailCandidate) (Job, bool) {
	jobs, err := fetchBoard(ctx, s.boardClient, candidate.source)
	if err != nil {
		return Job{}, false
	}
	for _, job := range jobs {
		job.ApplyURL = officialLink(job.ApplyURL, candidate.source)
		job.Company, job.Provider = candidate.source.Company, candidate.source.Provider
		if job.ApplyURL != "" && jobKey(job) == jobKey(candidate.job) && job.Title == candidate.job.Title && job.Location == candidate.job.Location && preparationEligible(job, candidate.filters, time.Now()) {
			return job, true
		}
	}
	return Job{}, false
}

func (s *Service) emailApplyStep(ctx context.Context) error {
	if s.isolated {
		return nil
	}
	sender := emailSenderFromEnv()
	if !s.WorkerEnabled() || !sender.configured() {
		return nil
	}
	dbCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	candidate, err := s.reserveEmailApplication(dbCtx)
	cancel()
	if err != nil || candidate.id == 0 {
		return err
	}
	checkCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	job, live := s.liveEmailJob(checkCtx, candidate)
	cancel()
	if !live {
		_, err := s.pool.Exec(ctx, "UPDATE career_email_apply_attempts SET status='skipped',updated_at=now() WHERE application_id=$1 AND status='reserved'", candidate.id)
		return err
	}
	return s.deliverReservedEmail(ctx, sender, candidate, job, sendApplicationEmail)
}

func (s *Service) deliverReservedEmail(ctx context.Context, sender emailSender, candidate emailCandidate, job Job, send func(context.Context, emailSender, string, []byte) error) error {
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
	var filters Filters
	var appStatus, attemptStatus string
	err = tx.QueryRow(ctx, `SELECT e.enabled AND p.enabled AND c.enabled,e.recipients,e.resume_pdf,c.filters
		FROM career_email_apply_settings e CROSS JOIN career_settings c CROSS JOIN career_preparation_settings p WHERE e.id=1 FOR UPDATE OF e`).Scan(&enabled, &recipients, &pdf, &filters)
	if err != nil {
		return err
	}
	if err = tx.QueryRow(ctx, "SELECT data FROM career_applicant_profile WHERE id=1 FOR SHARE").Scan(&profile); err != nil {
		return err
	}
	if err = tx.QueryRow(ctx, "SELECT status FROM career_applications WHERE id=$1 FOR UPDATE", candidate.id).Scan(&appStatus); err != nil {
		return err
	}
	if err = tx.QueryRow(ctx, "SELECT status FROM career_email_apply_attempts WHERE application_id=$1 FOR UPDATE", candidate.id).Scan(&attemptStatus); err != nil {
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
	allow, err := emailRecipients(recipients)
	if err != nil {
		return err
	}
	_, recipient, permitted := permittedEmail(job, allow)
	status := "skipped"
	if enabled && sourceExists && permitted && recipient == candidate.recipient && appStatus == "review" && len(pdf) > 0 && emailProfileMatches(profile, sender) && preparationEligible(job, filters, time.Now()) {
		message, err := applicationEmail(sender.address, recipient, profile, job, pdf, candidate.id)
		if err != nil {
			return err
		}
		parsed, err := mail.ReadMessage(bytes.NewReader(message))
		if err != nil || !outboundMessagePattern.MatchString(parsed.Header.Get("Message-ID")) {
			return ErrInvalid
		}
		status = "uncertain"
		if send(ctx, sender, recipient, message) == nil {
			if _, err = tx.Exec(ctx, "UPDATE career_email_apply_attempts SET message_id=$2 WHERE application_id=$1", candidate.id, parsed.Header.Get("Message-ID")); err != nil {
				return err
			}
			status = "sent"
			if _, err = tx.Exec(ctx, "UPDATE career_applications SET status='applied',notes=left(notes||' | CV sent by email; Gmail accepted it, employer receipt not confirmed.',2000),updated_at=now() WHERE id=$1", candidate.id); err != nil {
				return err
			}
		}
	}
	if _, err = tx.Exec(ctx, "UPDATE career_email_apply_attempts SET status=$2,updated_at=now() WHERE application_id=$1", candidate.id, status); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// Deterministic message, not AI-generated claims or answers.
func applicationEmail(from, to string, profile ApplicantProfile, job Job, pdf []byte, id int64) ([]byte, error) {
	if !simpleEmail(from) || !simpleEmail(to) || !validProfile(profile) || !bytes.HasPrefix(pdf, []byte("%PDF-")) || len(pdf) > MaxPDFBytes {
		return nil, ErrInvalid
	}
	var body bytes.Buffer
	parts := multipart.NewWriter(&body)
	textHeader := textproto.MIMEHeader{}
	textHeader.Set("Content-Type", "text/plain; charset=UTF-8")
	textHeader.Set("Content-Transfer-Encoding", "quoted-printable")
	part, err := parts.CreatePart(textHeader)
	if err != nil {
		return nil, err
	}
	text := quotedprintable.NewWriter(part)
	name := strings.TrimSpace(profile.FirstName + " " + profile.LastName)
	if _, err = fmt.Fprintf(text, "Hello Hiring Team,\r\n\r\nI would like to apply for %s at %s. Please find my original CV attached.\r\n\r\nRole: %s\r\n\r\nThank you for your consideration.\r\n%s\r\n%s\r\n", job.Title, job.Company, job.ApplyURL, name, from); err != nil {
		return nil, err
	}
	if err = text.Close(); err != nil {
		return nil, err
	}
	pdfHeader := textproto.MIMEHeader{}
	pdfHeader.Set("Content-Type", "application/pdf; name=CV.pdf")
	pdfHeader.Set("Content-Disposition", "attachment; filename=CV.pdf")
	pdfHeader.Set("Content-Transfer-Encoding", "base64")
	part, err = parts.CreatePart(pdfHeader)
	if err != nil {
		return nil, err
	}
	encoded := base64.StdEncoding.EncodeToString(pdf)
	for len(encoded) > 76 {
		if _, err = fmt.Fprint(part, encoded[:76]+"\r\n"); err != nil {
			return nil, err
		}
		encoded = encoded[76:]
	}
	if _, err = fmt.Fprint(part, encoded+"\r\n"); err != nil {
		return nil, err
	}
	if err = parts.Close(); err != nil {
		return nil, err
	}
	subject := mime.QEncoding.Encode("UTF-8", "Application: "+strings.Join(strings.Fields(job.Title), " "))
	var message bytes.Buffer
	fmt.Fprintf(&message, "From: %s\r\nTo: %s\r\nSubject: %s\r\nDate: %s\r\nMessage-ID: <id7m-%d-%d@gmail.com>\r\nMIME-Version: 1.0\r\nContent-Type: multipart/mixed; boundary=%q\r\n\r\n", from, to, subject, time.Now().Format(time.RFC1123Z), id, time.Now().UnixNano(), parts.Boundary())
	message.Write(body.Bytes())
	return message.Bytes(), nil
}

func sendApplicationEmail(ctx context.Context, sender emailSender, recipient string, message []byte) error {
	if !sender.configured() || !simpleEmail(recipient) {
		return ErrInvalid
	}
	const host = "smtp.gmail.com"
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	dialer := net.Dialer{}
	conn, err := dialer.DialContext(ctx, "tcp", host+":465")
	if err != nil {
		return ErrUnavailable
	}
	defer conn.Close()
	deadline, ok := ctx.Deadline()
	if ok {
		if err = conn.SetDeadline(deadline); err != nil {
			return ErrUnavailable
		}
	}
	secure := tls.Client(conn, &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12})
	if err = secure.HandshakeContext(ctx); err != nil {
		return ErrUnavailable
	}
	client, err := smtp.NewClient(secure, host)
	if err != nil {
		return ErrUnavailable
	}
	defer client.Close()
	if err = client.Auth(smtp.PlainAuth("", sender.address, sender.password, host)); err != nil {
		return ErrUnavailable
	}
	if err = client.Mail(sender.address); err != nil {
		return ErrUnavailable
	}
	if err = client.Rcpt(recipient); err != nil {
		return ErrUnavailable
	}
	writer, err := client.Data()
	if err != nil {
		return ErrUnavailable
	}
	if _, err = writer.Write(message); err != nil {
		return ErrUnavailable
	}
	if err = writer.Close(); err != nil {
		return ErrUnavailable
	}
	return nil
}

// Account notifications may reuse the existing SMTP transport only when the
// owner explicitly selects ACCOUNT_MAIL_PROVIDER=gmail. This is not a tenant
// application-sending capability, and no raw SMTP credentials leave the server.
func AccountMailGmailConfigured() bool {
	return emailSenderFromEnv().configured()
}

func SendAccountNotification(ctx context.Context, recipient, subject, body string) error {
	sender := emailSenderFromEnv()
	if !sender.configured() || !simpleEmail(recipient) || strings.ContainsAny(subject, "\r\n\x00") {
		return ErrInvalid
	}
	var message bytes.Buffer
	fmt.Fprintf(&message, "From: %s\r\nTo: %s\r\nSubject: %s\r\nDate: %s\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\nContent-Transfer-Encoding: quoted-printable\r\n\r\n", sender.address, recipient, mime.QEncoding.Encode("UTF-8", subject), time.Now().Format(time.RFC1123Z))
	writer := quotedprintable.NewWriter(&message)
	if _, err := writer.Write([]byte(body)); err != nil {
		return err
	}
	if err := writer.Close(); err != nil {
		return err
	}
	return sendApplicationEmail(ctx, sender, recipient, message.Bytes())
}

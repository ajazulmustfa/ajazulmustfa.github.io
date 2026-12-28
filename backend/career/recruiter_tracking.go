package career

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/mail"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

const gmailAPI = "https://gmail.googleapis.com/gmail/v1/users/me"
const gmailReadScope = "https://www.googleapis.com/auth/gmail.readonly"

type TrackingSettings struct {
	Enabled bool `json:"enabled"`
	Consent bool `json:"consent"`
}

type RecruiterReply struct {
	ApplicationID int64     `json:"applicationId"`
	Subject       string    `json:"subject"`
	Kind          string    `json:"kind"`
	ReceivedAt    time.Time `json:"receivedAt"`
}

type TrackingStatus struct {
	Enabled    bool             `json:"enabled"`
	Configured bool             `json:"configured"`
	LastScan   *time.Time       `json:"lastScan"`
	Result     string           `json:"result"`
	Replies    []RecruiterReply `json:"replies"`
}

type gmailTrackingConfig struct {
	clientID     string
	clientSecret string
	refreshToken string
	address      string
}

func trackingConfig() gmailTrackingConfig {
	return gmailTrackingConfig{
		clientID:     strings.TrimSpace(os.Getenv("CAREER_GMAIL_CLIENT_ID")),
		clientSecret: strings.TrimSpace(os.Getenv("CAREER_GMAIL_CLIENT_SECRET")),
		refreshToken: strings.TrimSpace(os.Getenv("CAREER_GMAIL_REFRESH_TOKEN")),
		address:      strings.TrimSpace(os.Getenv("CAREER_APPLY_GMAIL")),
	}
}

func (c gmailTrackingConfig) configured() bool {
	return c.clientID != "" && c.clientSecret != "" && c.refreshToken != "" && simpleEmail(c.address)
}

func (s *Service) TrackingStatus(ctx context.Context) (TrackingStatus, error) {
	if s.isolated {
		return TrackingStatus{Replies: []RecruiterReply{}, Result: "never"}, nil
	}
	out := TrackingStatus{Configured: trackingConfig().configured(), Replies: []RecruiterReply{}}
	err := s.pool.QueryRow(ctx, "SELECT enabled,last_scan,result FROM career_tracking_settings WHERE id=1").Scan(&out.Enabled, &out.LastScan, &out.Result)
	if err != nil {
		return out, err
	}
	rows, err := s.pool.Query(ctx, `SELECT application_id,subject,kind,received_at FROM career_recruiter_replies ORDER BY received_at DESC LIMIT 100`)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var reply RecruiterReply
		if err = rows.Scan(&reply.ApplicationID, &reply.Subject, &reply.Kind, &reply.ReceivedAt); err != nil {
			return out, err
		}
		out.Replies = append(out.Replies, reply)
	}
	return out, rows.Err()
}

func (s *Service) SaveTrackingSettings(ctx context.Context, input TrackingSettings) error {
	if input.Enabled && !input.Consent {
		return ErrInvalid
	}
	if input.Enabled && (!trackingConfig().configured() || !s.WorkerEnabled()) {
		return ErrUnavailable
	}
	_, err := s.pool.Exec(ctx, "UPDATE career_tracking_settings SET enabled=$1,revision=revision+1,last_scan=NULL,result='never' WHERE id=1", input.Enabled)
	if err == nil && input.Enabled {
		s.wakeWorker()
	}
	return err
}

func (s *Service) ClearTracking(ctx context.Context) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, "UPDATE career_tracking_settings SET enabled=false,revision=revision+1,last_scan=NULL,result='never' WHERE id=1"); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, "DELETE FROM career_recruiter_replies"); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// No provider response bodies or credentials are logged or returned.
func gmailJSON(client *http.Client, req *http.Request, dst any) error {
	resp, err := client.Do(req)
	if err != nil {
		return ErrUnavailable
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return ErrUnavailable
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, (2<<20)+1))
	if err != nil || len(raw) > 2<<20 || json.Unmarshal(raw, dst) != nil {
		return ErrUnavailable
	}
	return nil
}

func gmailAccessToken(ctx context.Context, client *http.Client, cfg gmailTrackingConfig) (string, error) {
	form := url.Values{"client_id": {cfg.clientID}, "client_secret": {cfg.clientSecret}, "refresh_token": {cfg.refreshToken}, "grant_type": {"refresh_token"}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://oauth2.googleapis.com/token", strings.NewReader(form.Encode()))
	if err != nil {
		return "", ErrUnavailable
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	var out struct {
		Token string `json:"access_token"`
		Scope string `json:"scope"`
		Type  string `json:"token_type"`
	}
	if gmailJSON(client, req, &out) != nil || out.Token == "" || !strings.EqualFold(out.Type, "Bearer") || out.Scope != gmailReadScope {
		return "", ErrUnavailable
	}
	return out.Token, nil
}

func gmailGet(ctx context.Context, client *http.Client, token, path string, query url.Values, dst any) error {
	address := gmailAPI + path
	if len(query) > 0 {
		address += "?" + query.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return ErrUnavailable
	}
	req.Header.Set("Authorization", "Bearer "+token)
	return gmailJSON(client, req, dst)
}

type trackedEmail struct {
	id        int64
	messageID string
	recipient string
	sentAt    time.Time
}

type gmailHeader struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

type gmailMessage struct {
	ID           string   `json:"id"`
	ThreadID     string   `json:"threadId"`
	Labels       []string `json:"labelIds"`
	InternalDate string   `json:"internalDate"`
	Payload      struct {
		Headers []gmailHeader `json:"headers"`
	} `json:"payload"`
}

type gmailReply struct {
	RecruiterReply
	id string
}

var gmailIDPattern = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,128}$`)
var outboundMessagePattern = regexp.MustCompile(`^<id7m-[0-9]+-[0-9]+@gmail\.com>$`)

func gmailHeaderValue(msg gmailMessage, name string) string {
	for _, header := range msg.Payload.Headers {
		if strings.EqualFold(header.Name, name) {
			return strings.TrimSpace(header.Value)
		}
	}
	return ""
}

func gmailHasLabel(msg gmailMessage, label string) bool {
	for _, value := range msg.Labels {
		if value == label {
			return true
		}
	}
	return false
}

func sameMailAddress(value, expected string) bool {
	parsed, err := mail.ParseAddress(value)
	return err == nil && strings.EqualFold(parsed.Address, expected)
}

func linkedReply(msg gmailMessage, target string) bool {
	for _, header := range []string{"In-Reply-To", "References"} {
		for _, id := range strings.Fields(gmailHeaderValue(msg, header)) {
			if id == target {
				return true
			}
		}
	}
	return false
}

func replyKind(subject string) string {
	subject = strings.ToLower(subject)
	for _, phrase := range []string{"application unsuccessful", "application rejected", "not moving forward", "not selected", "unable to proceed"} {
		if strings.Contains(subject, phrase) {
			return "possible_rejection"
		}
	}
	for _, phrase := range []string{"interview invitation", "invite to interview", "interview scheduled", "schedule an interview", "interview request"} {
		if strings.Contains(subject, phrase) {
			return "possible_interview"
		}
	}
	return "reply"
}

// A subject is a review signal, not proof of an interview or rejection.
func matchRecruiterReplies(messages []gmailMessage, candidate trackedEmail, address string, now time.Time) []gmailReply {
	var originalDate int64
	for _, msg := range messages {
		if gmailHasLabel(msg, "SENT") && !gmailHasLabel(msg, "TRASH") && !gmailHasLabel(msg, "SPAM") && gmailHeaderValue(msg, "Message-ID") == candidate.messageID && sameMailAddress(gmailHeaderValue(msg, "From"), address) && sameMailAddress(gmailHeaderValue(msg, "To"), candidate.recipient) {
			originalDate, _ = strconv.ParseInt(msg.InternalDate, 10, 64)
			break
		}
	}
	out := []gmailReply{}
	if originalDate <= 0 {
		return nil
	}
	for _, msg := range messages {
		if !gmailIDPattern.MatchString(msg.ID) || gmailHasLabel(msg, "SENT") || gmailHasLabel(msg, "DRAFT") || gmailHasLabel(msg, "SPAM") || gmailHasLabel(msg, "TRASH") || !sameMailAddress(gmailHeaderValue(msg, "From"), candidate.recipient) || !linkedReply(msg, candidate.messageID) {
			continue
		}
		if auto := gmailHeaderValue(msg, "Auto-Submitted"); auto != "" && !strings.EqualFold(auto, "no") {
			continue
		}
		stamp, err := strconv.ParseInt(msg.InternalDate, 10, 64)
		when := time.UnixMilli(stamp)
		if err != nil || stamp < originalDate || when.Before(candidate.sentAt.Add(-time.Minute)) || when.After(now.Add(time.Minute)) {
			continue
		}
		subject := gmailHeaderValue(msg, "Subject")
		if decoded, err := new(mime.WordDecoder).DecodeHeader(subject); err == nil {
			subject = decoded
		}
		subject = strings.Join(strings.Fields(strings.ReplaceAll(subject, "\x00", "")), " ")
		if chars := []rune(subject); len(chars) > 300 {
			subject = string(chars[:300])
		}
		if subject == "" {
			subject = "(no subject)"
		}
		out = append(out, gmailReply{RecruiterReply: RecruiterReply{ApplicationID: candidate.id, Subject: subject, Kind: replyKind(subject), ReceivedAt: when}, id: msg.ID})
	}
	return out
}

func fetchRecruiterReplies(ctx context.Context, client *http.Client, token, address string, candidate trackedEmail) ([]gmailReply, error) {
	if !outboundMessagePattern.MatchString(candidate.messageID) || !simpleEmail(candidate.recipient) {
		return nil, ErrInvalid
	}
	var result struct {
		Messages []gmailMessage `json:"messages"`
		Next     string         `json:"nextPageToken"`
	}
	query := url.Values{"q": {"in:sent rfc822msgid:" + candidate.messageID}, "maxResults": {"2"}}
	if err := gmailGet(ctx, client, token, "/messages", query, &result); err != nil {
		return nil, err
	}
	if len(result.Messages) == 0 {
		return nil, ErrSource
	}
	if len(result.Messages) != 1 || result.Next != "" || !gmailIDPattern.MatchString(result.Messages[0].ThreadID) {
		return nil, ErrUnavailable
	}
	var thread struct {
		Messages []gmailMessage `json:"messages"`
	}
	query = url.Values{"format": {"metadata"}, "metadataHeaders": {"Message-ID", "From", "To", "Subject", "In-Reply-To", "References", "Auto-Submitted"}, "fields": {"messages(id,threadId,labelIds,internalDate,payload(headers))"}}
	if err := gmailGet(ctx, client, token, "/threads/"+result.Messages[0].ThreadID, query, &thread); err != nil {
		return nil, err
	}
	matched := matchRecruiterReplies(thread.Messages, candidate, address, time.Now())
	if matched == nil {
		return nil, ErrSource
	}
	return matched, nil
}

func (s *Service) trackingStep(ctx context.Context) error {
	if s.isolated {
		return nil
	}
	return s.trackReplies(ctx, trackingConfig(), &http.Client{Timeout: 8 * time.Second, CheckRedirect: rejectRedirect})
}

func (s *Service) trackReplies(ctx context.Context, cfg gmailTrackingConfig, client *http.Client) error {
	if !s.WorkerEnabled() || !cfg.configured() {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, 75*time.Second)
	defer cancel()
	var revision int64
	err := s.pool.QueryRow(ctx, "UPDATE career_tracking_settings SET last_scan=now(),result='checking',revision=revision+1 WHERE id=1 AND enabled AND (last_scan IS NULL OR last_scan<now()-interval '10 minutes') RETURNING revision").Scan(&revision)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	result := "ok"
	if err = s.scanRecruiterReplies(ctx, cfg, client, revision); errors.Is(err, ErrSource) {
		result = "partial"
		err = nil
	} else if errors.Is(err, errNoTrackedMail) {
		result = "empty"
		err = nil
	} else if err != nil {
		result = "unavailable"
	}
	// Even on a timed-out request, record a generic failure without provider data.
	finishCtx, finishCancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer finishCancel()
	_, finishErr := s.pool.Exec(finishCtx, "UPDATE career_tracking_settings SET result=$1 WHERE id=1 AND enabled AND result='checking' AND revision=$2", result, revision)
	if err != nil {
		return err
	}
	return finishErr
}

var errNoTrackedMail = errors.New("no eligible sent email")

func (s *Service) scanRecruiterReplies(ctx context.Context, cfg gmailTrackingConfig, client *http.Client, revision int64) error {
	rows, err := s.pool.Query(ctx, `SELECT application_id,message_id,recipient,updated_at FROM career_email_apply_attempts
		WHERE channel='email' AND status='sent' AND message_id<>'' AND created_at>now()-interval '90 days'
		ORDER BY tracking_checked_at NULLS FIRST,application_id LIMIT 5`)
	if err != nil {
		return err
	}
	var candidates []trackedEmail
	for rows.Next() {
		var candidate trackedEmail
		if err = rows.Scan(&candidate.id, &candidate.messageID, &candidate.recipient, &candidate.sentAt); err != nil {
			rows.Close()
			return err
		}
		candidates = append(candidates, candidate)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	if len(candidates) == 0 {
		return errNoTrackedMail
	}
	token, err := gmailAccessToken(ctx, client, cfg)
	if err != nil {
		return err
	}
	var profile struct {
		Email string `json:"emailAddress"`
	}
	if err = gmailGet(ctx, client, token, "/profile", nil, &profile); err != nil || !strings.EqualFold(profile.Email, cfg.address) {
		return ErrUnavailable
	}
	var scanErr error
	for _, candidate := range candidates {
		var enabled bool
		if err = s.pool.QueryRow(ctx, "SELECT enabled AND revision=$1 FROM career_tracking_settings WHERE id=1", revision).Scan(&enabled); err != nil || !enabled {
			return err
		}
		replies, err := fetchRecruiterReplies(ctx, client, token, cfg.address, candidate)
		if err != nil {
			// Rotate an inaccessible thread behind others so it cannot starve the queue.
			if scanErr == nil || !errors.Is(err, ErrSource) {
				scanErr = err
			}
			replies = nil
		}
		if err = s.saveRecruiterReplies(ctx, candidate.id, revision, replies); err != nil {
			return err
		}
	}
	return scanErr
}

func (s *Service) saveRecruiterReplies(ctx context.Context, applicationID, revision int64, replies []gmailReply) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var enabled bool
	if err = tx.QueryRow(ctx, "SELECT enabled AND revision=$1 FROM career_tracking_settings WHERE id=1 FOR UPDATE", revision).Scan(&enabled); err != nil || !enabled {
		return err
	}
	for _, reply := range replies {
		if _, err = tx.Exec(ctx, `INSERT INTO career_recruiter_replies(gmail_id,application_id,subject,kind,received_at)
			VALUES($1,$2,$3,$4,$5) ON CONFLICT DO NOTHING`, reply.id, applicationID, reply.Subject, reply.Kind, reply.ReceivedAt); err != nil {
			return err
		}
	}
	if _, err = tx.Exec(ctx, "UPDATE career_email_apply_attempts SET tracking_checked_at=now() WHERE application_id=$1", applicationID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

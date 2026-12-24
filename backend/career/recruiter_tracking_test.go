package career

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestIndiaDayAtMidnight(t *testing.T) {
	boundary := time.Date(2026, 12, 24, 18, 30, 0, 0, time.UTC)
	if !indiaDay(boundary).Equal(boundary) || !indiaDay(boundary.Add(-time.Nanosecond)).Equal(boundary.Add(-24*time.Hour)) {
		t.Fatal("daily report crossed the wrong boundary")
	}
}

func trackingMessage(id, sender, subject, parent string, stamp time.Time, labels ...string) gmailMessage {
	msg := gmailMessage{ID: id, ThreadID: "fixturethread", Labels: labels, InternalDate: strconv.FormatInt(stamp.UnixMilli(), 10)}
	msg.Payload.Headers = []gmailHeader{
		{Name: "From", Value: sender},
		{Name: "To", Value: "careers@example.com"},
		{Name: "Subject", Value: subject},
		{Name: "In-Reply-To", Value: parent},
	}
	return msg
}

func trackingThread(id string, now time.Time) []gmailMessage {
	sent := trackingMessage("original", "test@gmail.com", "Application", "", now, "SENT")
	sent.Payload.Headers = append(sent.Payload.Headers, gmailHeader{Name: "Message-ID", Value: id})
	reply := trackingMessage("reply", "Jobs <careers@example.com>", "=?UTF-8?Q?Interview_invitation?=", id, now)
	automatic := trackingMessage("auto", "careers@example.com", "Auto reply", id, now)
	automatic.Payload.Headers = append(automatic.Payload.Headers, gmailHeader{Name: "Auto-Submitted", Value: "auto-replied"})
	return []gmailMessage{
		sent, reply, automatic,
		trackingMessage("spam", "careers@example.com", "Interview request", id, now, "SPAM"),
		trackingMessage("trash", "careers@example.com", "Application unsuccessful", id, now, "TRASH"),
		trackingMessage("wrong", "other@example.com", "Interview request", id, now),
		trackingMessage("unrelated", "careers@example.com", "Interview request", "<elsewhere@example.com>", now),
		trackingMessage("old", "careers@example.com", "Interview request", id, now.Add(-time.Hour)),
	}
}

func TestReplyEvidence(t *testing.T) {
	now := time.Now()
	candidate := trackedEmail{id: 1, messageID: "<id7m-1-123@gmail.com>", recipient: "careers@example.com", sentAt: now}
	thread := trackingThread(candidate.messageID, now)
	matches := matchRecruiterReplies(thread, candidate, "test@gmail.com", now)
	if len(matches) != 1 || matches[0].Kind != "possible_interview" || matches[0].Subject != "Interview invitation" {
		t.Fatal("incorrect reply filtering", matches)
	}
	if len(matchRecruiterReplies(thread[1:], candidate, "test@gmail.com", now)) != 0 || len(matchRecruiterReplies(thread, candidate, "other@gmail.com", now)) != 0 {
		t.Fatal("missing or mismatched sent message accepted")
	}
	if replyKind("Application unsuccessful") != "possible_rejection" || replyKind("Thank you for applying") != "reply" {
		t.Fatal("incorrect subject classification")
	}
}

type trackingTransport struct {
	t       *testing.T
	id      string
	account string
	calls   int
}

func (f *trackingTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	f.t.Helper()
	f.calls++
	if req.URL.Scheme != "https" {
		f.t.Fatal("insecure Gmail request")
	}
	if req.URL.Host == "oauth2.googleapis.com" && req.URL.Path == "/token" {
		if req.Method != "POST" || req.Header.Get("Authorization") != "" || req.ParseForm() != nil || req.PostForm.Get("refresh_token") != "fixture-refresh" {
			f.t.Fatal("incorrect token exchange")
		}
		return trackingResponse(map[string]string{"access_token": "fixture-access", "scope": gmailReadScope, "token_type": "Bearer"})
	}
	if req.Method != "GET" || req.URL.Host != "gmail.googleapis.com" || req.Header.Get("Authorization") != "Bearer fixture-access" {
		f.t.Fatal("unexpected Gmail API request")
	}
	query := req.URL.Query()
	switch req.URL.Path {
	case "/gmail/v1/users/me/profile":
		return trackingResponse(map[string]string{"emailAddress": f.account})
	case "/gmail/v1/users/me/messages":
		if query.Get("q") != "in:sent rfc822msgid:"+f.id {
			f.t.Fatal("search not restricted to sent Message-ID")
		}
		return trackingResponse(map[string]any{"messages": []gmailMessage{{ID: "original", ThreadID: "fixturethread"}}})
	case "/gmail/v1/users/me/threads/fixturethread":
		if query.Get("format") != "metadata" || len(query["metadataHeaders"]) != 7 || query.Get("fields") != "messages(id,threadId,labelIds,internalDate,payload(headers))" {
			f.t.Fatal("request did not restrict headers and fields")
		}
		return trackingResponse(map[string]any{"messages": trackingThread(f.id, time.Now())})
	}
	f.t.Fatal("unexpected path")
	return nil, ErrInvalid
}

func trackingResponse(value any) (*http.Response, error) {
	body, err := json.Marshal(value)
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(string(body))), Header: http.Header{}}, err
}

func checkTrackingPostgres(t *testing.T, ctx context.Context, s *Service, applicationID int64) {
	t.Helper()
	t.Setenv("CAREER_GMAIL_CLIENT_ID", "fixture-client")
	t.Setenv("CAREER_GMAIL_CLIENT_SECRET", "fixture-secret")
	t.Setenv("CAREER_GMAIL_REFRESH_TOKEN", "fixture-refresh")
	cfg := trackingConfig()
	transport := &trackingTransport{t: t, account: cfg.address}
	client := &http.Client{Transport: transport, CheckRedirect: rejectRedirect}
	if err := s.pool.QueryRow(ctx, "SELECT message_id FROM career_email_apply_attempts WHERE application_id=$1", applicationID).Scan(&transport.id); err != nil || !outboundMessagePattern.MatchString(transport.id) {
		t.Fatal("outbound Message-ID unavailable", err)
	}
	if err := s.trackReplies(ctx, cfg, client); err != nil || transport.calls != 0 {
		t.Fatal("Gmail accessed before consent", err)
	}
	if err := s.SaveTrackingSettings(ctx, TrackingSettings{Enabled: true}); !errors.Is(err, ErrInvalid) {
		t.Fatal("enabled without consent", err)
	}
	if err := s.SaveTrackingSettings(ctx, TrackingSettings{Enabled: true, Consent: true}); err != nil {
		t.Fatal(err)
	}
	transport.account = "wrong@gmail.com"
	if err := s.trackReplies(ctx, cfg, client); !errors.Is(err, ErrUnavailable) || transport.calls != 2 {
		t.Fatal("wrong account allowed", err)
	}
	transport.account = cfg.address
	for i := 0; i < 2; i++ {
		if _, err := s.pool.Exec(ctx, "UPDATE career_tracking_settings SET last_scan=NULL"); err != nil {
			t.Fatal(err)
		}
		if err := s.trackReplies(ctx, cfg, client); err != nil {
			t.Fatal("mock sync", err)
		}
	}
	status, err := s.TrackingStatus(ctx)
	if err != nil || status.Result != "ok" || len(status.Replies) != 1 || status.Replies[0].ApplicationID != applicationID {
		t.Fatal("missing or duplicate reply", status, err)
	}
	if err := s.trackReplies(ctx, cfg, client); err != nil || transport.calls != 10 {
		t.Fatal("scan interval not enforced", err)
	}
	var appStatus string
	if err := s.pool.QueryRow(ctx, "SELECT status FROM career_applications WHERE id=$1", applicationID).Scan(&appStatus); err != nil || appStatus != "applied" {
		t.Fatal("review signal overwrote the application", err)
	}
	reports, err := s.DailyReports(ctx, time.Now())
	if err != nil || len(reports) != 2 || reports[0].Attempts+reports[1].Attempts != 2 || reports[0].EmailAccepted+reports[1].EmailAccepted != 1 || reports[0].PortalAccepted+reports[1].PortalAccepted != 1 || reports[0].PossibleInterviews+reports[1].PossibleInterviews != 1 {
		t.Fatal("report counts", reports, err)
	}
	var revision int64
	if err := s.pool.QueryRow(ctx, "SELECT revision FROM career_tracking_settings WHERE id=1").Scan(&revision); err != nil {
		t.Fatal(err)
	}
	if err := s.ClearTracking(ctx); err != nil {
		t.Fatal(err)
	}
	if err := s.saveRecruiterReplies(ctx, applicationID, revision, []gmailReply{{id: "late", RecruiterReply: status.Replies[0]}}); err != nil {
		t.Fatal(err)
	}
	status, err = s.TrackingStatus(ctx)
	if err != nil || status.Enabled || status.LastScan != nil || len(status.Replies) != 0 {
		t.Fatal("delete/stop did not persist", status, err)
	}
}

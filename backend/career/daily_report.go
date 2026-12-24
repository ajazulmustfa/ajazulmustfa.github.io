package career

import (
	"context"
	"time"
)

type DailyReport struct {
	Date               string `json:"date"`
	DiscoveryRuns      int    `json:"discoveryRuns"`
	ReportedMatches    int    `json:"reportedMatches"`
	DraftsReady        int    `json:"draftsReady"`
	Attempts           int    `json:"attempts"`
	EmailAccepted      int    `json:"emailAccepted"`
	PortalAccepted     int    `json:"portalAccepted"`
	ReservedOrUnclear  int    `json:"reservedOrUnclear"`
	Skipped            int    `json:"skipped"`
	Replies            int    `json:"replies"`
	PossibleInterviews int    `json:"possibleInterviews"`
	PossibleRejections int    `json:"possibleRejections"`
}

func indiaDay(now time.Time) time.Time {
	india := time.FixedZone("IST", 5*60*60+30*60)
	local := now.In(india)
	return time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, india)
}

// Counts use event dates in IST. Outcomes are current, not fabricated historical snapshots.
func (s *Service) DailyReports(ctx context.Context, now time.Time) ([]DailyReport, error) {
	today := indiaDay(now)
	out := make([]DailyReport, 0, 2)
	for _, start := range []time.Time{today, today.AddDate(0, 0, -1)} {
		end := start.AddDate(0, 0, 1)
		report := DailyReport{Date: start.Format("2006-01-02")}
		err := s.pool.QueryRow(ctx, `SELECT
			(SELECT count(*) FROM career_runs WHERE status IN ('complete','partial') AND finished_at >= $1 AND finished_at < $2),
			(SELECT coalesce(sum(matches),0) FROM career_runs WHERE status IN ('complete','partial') AND finished_at >= $1 AND finished_at < $2),
			(SELECT count(*) FROM career_preparation_tasks WHERE status='ready' AND last_attempt_at >= $1 AND last_attempt_at < $2),
			count(*),
			count(*) FILTER (WHERE channel='email' AND status='sent'),
			count(*) FILTER (WHERE channel='greenhouse' AND status='sent'),
			count(*) FILTER (WHERE status IN ('reserved','uncertain')),
			count(*) FILTER (WHERE status='skipped'),
			(SELECT count(*) FROM career_recruiter_replies WHERE received_at >= $1 AND received_at < $2),
			(SELECT count(*) FROM career_recruiter_replies WHERE kind='possible_interview' AND received_at >= $1 AND received_at < $2),
			(SELECT count(*) FROM career_recruiter_replies WHERE kind='possible_rejection' AND received_at >= $1 AND received_at < $2)
			FROM career_email_apply_attempts WHERE created_at >= $1 AND created_at < $2`, start, end).Scan(
			&report.DiscoveryRuns, &report.ReportedMatches, &report.DraftsReady, &report.Attempts, &report.EmailAccepted, &report.PortalAccepted,
			&report.ReservedOrUnclear, &report.Skipped, &report.Replies, &report.PossibleInterviews, &report.PossibleRejections)
		if err != nil {
			return nil, err
		}
		out = append(out, report)
	}
	return out, nil
}

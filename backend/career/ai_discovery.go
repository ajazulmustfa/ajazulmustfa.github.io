package career

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
)

func discoveryToolDefinition() map[string]any {
	return toolDefinition("queue_discovery", "Queue one fresh Go job discovery on existing verified boards. Use current user filters. Only use if the latest user explicitly asks to search now. Optional location is one literal city/country, not a region list; workplace is Remote, Hybrid, OnSite or empty for any.", map[string]any{
		"location":  map[string]any{"type": "string"},
		"workplace": map[string]any{"type": "string", "enum": []string{"Remote", "Hybrid", "OnSite", ""}},
	}, []string{})
}

func discoveryToolFilters(call toolCall, base Filters) (Filters, error) {
	if call.Type != "function" || call.Function.Name != "queue_discovery" || call.ID == "" || len(call.ID) > 200 || len(call.Function.Arguments) > 2000 {
		return Filters{}, ErrInvalid
	}
	var args struct {
		Location  *string `json:"location"`
		Workplace *string `json:"workplace"`
	}
	decoder := json.NewDecoder(strings.NewReader(call.Function.Arguments))
	decoder.DisallowUnknownFields()
	if !strings.HasPrefix(strings.TrimSpace(call.Function.Arguments), "{") || decoder.Decode(&args) != nil || decoder.Decode(new(any)) != io.EOF {
		return Filters{}, ErrInvalid
	}
	if args.Location != nil {
		base.Location = strings.TrimSpace(*args.Location)
	}
	if args.Workplace != nil {
		base.Workplace = *args.Workplace
	}
	if !ValidFilters(base) || strings.ContainsRune(base.Location, 0) {
		return Filters{}, ErrInvalid
	}
	return base, nil
}

func (s *Service) discoveryToolResult(ctx context.Context, call toolCall, approved *Filters) string {
	if approved == nil {
		return "Fresh search not authorized for this message. Enable the one-time job search option and try again."
	}
	if !s.WorkerEnabled() {
		return "The discovery worker is not available. No search was queued."
	}
	filters, err := discoveryToolFilters(call, *approved)
	if err != nil {
		return "Invalid discovery filters. No search was queued."
	}
	switch err = s.Queue(ctx, filters); {
	case errors.Is(err, ErrConflict):
		return "A discovery run is already queued or running. Ask for its status or check Opportunities; no duplicate search was started."
	case errors.Is(err, ErrSource):
		return "No employer boards are configured. Add verified boards in Sources & schedule before searching."
	case err != nil:
		return "Unable to queue the discovery search. Check Opportunities for the current status before retrying."
	}
	location, workplace := filters.Location, filters.Workplace
	if location == "" {
		location = "Any"
	}
	if workplace == "" {
		workplace = "Any"
	}
	return fmt.Sprintf("Fresh Go job search queued successfully. Location: %s; workplace: %s; experience: %d–%d years; posting age: %d hours; include unknown dates: %t; include unknown experience: %t. The background worker is checking configured employer boards. Results are not ready yet. Ask me to show latest discovered jobs after a moment; Opportunities and Activity also update automatically.", location, workplace, filters.MinYears, filters.MaxYears, filters.Hours, filters.IncludeUnknownDate, filters.IncludeUnknownExperience)
}

func (s *Service) opportunityToolResult(ctx context.Context) string {
	runs, err := s.Runs(ctx)
	if err != nil {
		return "Discovery status unavailable."
	}
	var latest, completed *Run
	if len(runs) > 0 {
		latest = &runs[0]
	}
	for i := range runs {
		if runs[i].Status == "complete" || runs[i].Status == "partial" {
			completed = &runs[i]
			break
		}
	}
	jobs := []Job{}
	if completed != nil {
		rows, err := s.pool.Query(ctx, "SELECT id,data - 'description' FROM career_opportunities WHERE run_id=$1 ORDER BY id LIMIT 10", completed.ID)
		if err != nil {
			return "Job lookup unavailable."
		}
		defer rows.Close()
		for rows.Next() {
			var job Job
			var id int64
			if err := rows.Scan(&id, &job); err != nil {
				return "Job lookup unavailable."
			}
			job.ID = id
			jobs = append(jobs, job)
		}
		if rows.Err() != nil {
			return "Job lookup unavailable."
		}
	}
	// Warnings can be large; counts and status are sufficient for the chat summary.
	if latest != nil {
		latest.Warnings = nil
	}
	if completed != nil {
		completed.Warnings = nil
	}
	raw, err := json.Marshal(map[string]any{"latestRun": latest, "resultRun": completed, "jobs": jobs, "returnedCount": len(jobs), "limit": 10})
	if err != nil {
		return "Job lookup unavailable."
	}
	return string(raw)
}

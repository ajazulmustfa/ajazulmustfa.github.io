package services

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"portfolio/models"
)

const exampleApply = "https://jobs.ashbyhq.com/example/12345678-abcd-1234-9876-123456789abc/application"

func testPosting(now time.Time) ashbyJob {
	return ashbyJob{Title: "Backend Engineer", Location: "Berlin, Germany", Workplace: "Remote",
		Description: "Experience with Golang. 2–3 years of backend experience.",
		PublishedAt: now.Add(-24 * time.Hour), Listed: true, ApplyURL: exampleApply}
}

func TestJobMatching(t *testing.T) {
	now := time.Now()
	board := JobBoard{Company: "Example", Slug: "example"}
	valid := testPosting(now)
	job, ok := matchJob(board, valid, models.JobFilters{Location: "Europe", Workplace: "Remote"}, now)
	if !ok || job.ApplyURL != exampleApply || job.Experience == "" {
		t.Fatalf("expected matching job: %+v", job)
	}
	cases := []ashbyJob{valid, valid, valid, valid, valid, valid, valid, valid}
	cases[0].PublishedAt = now.Add(-73 * time.Hour)
	cases[1].PublishedAt = now.Add(time.Hour)
	cases[2].Listed = false
	cases[3].Description = "Python, 2 years of experience"
	cases[4].Description = "Go, 5+ years of experience"
	cases[5].Description = "Go, experience not specified"
	cases[6].Title = "Senior Backend Engineer"
	cases[7].ApplyURL = "https://example.com/apply"
	for i, posting := range cases {
		if _, ok := matchJob(board, posting, models.JobFilters{}, now); ok {
			t.Errorf("unexpected match for case %d", i)
		}
	}
	if _, ok := matchJob(board, valid, models.JobFilters{Workplace: "Hybrid"}, now); ok {
		t.Error("remote posting matched hybrid")
	}
	if _, ok := matchJob(board, valid, models.JobFilters{Location: "India"}, now); ok {
		t.Error("Germany matched India")
	}
}

type mockJobTransport struct {
	body string
}

func (m mockJobTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	if request.URL.Path == "/posting-api/job-board/broken" {
		return &http.Response{StatusCode: 503, Body: io.NopCloser(strings.NewReader("")), Header: make(http.Header)}, nil
	}
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(m.body)), Header: make(http.Header)}, nil
}

func TestSearchJobsDeduplicatesAndReportsErrors(t *testing.T) {
	now := time.Now()
	first := testPosting(now)
	second := first
	second.ApplyURL += "?utm_source=duplicate"
	second.PublishedAt = now.Add(-time.Hour)
	body, err := json.Marshal(map[string]any{"jobs": []ashbyJob{first, second}})
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Transport: mockJobTransport{body: string(body)}}
	boards := []JobBoard{{Company: "Example", Slug: "example"}, {Company: "Broken", Slug: "broken"}}
	result := searchJobs(context.Background(), client, boards, models.JobFilters{}, now)
	if len(result.Jobs) != 1 || result.Successful != 1 || len(result.Warnings) != 1 ||
		!result.Jobs[0].PublishedAt.Equal(second.PublishedAt) {
		t.Fatalf("unexpected search response: %+v", result)
	}
}

func TestJobBoardConfig(t *testing.T) {
	boards, err := ParseJobBoards("Example=example, Duplicate=example")
	if err != nil || len(boards) != 1 {
		t.Fatalf("unexpected boards: %+v, %v", boards, err)
	}
	if _, err := ParseJobBoards("Unsafe=https://example.com"); err == nil {
		t.Fatal("accepted arbitrary URL")
	}
}

func TestSavedJobsPersistAndRemove(t *testing.T) {
	path := filepath.Join(t.TempDir(), "saved.json")
	store := NewSavedJobs(path)
	job, ok := matchJob(JobBoard{Company: "Example", Slug: "example"}, testPosting(time.Now()), models.JobFilters{}, time.Now())
	if !ok {
		t.Fatal("test job did not match")
	}
	for i := 0; i < 2; i++ {
		jobs, err := store.Save(job)
		if err != nil || len(jobs) != 1 {
			t.Fatalf("save: %+v, %v", jobs, err)
		}
	}
	reopened := NewSavedJobs(path)
	jobs, err := reopened.List()
	if err != nil || len(jobs) != 1 || jobs[0].ApplyURL != job.ApplyURL {
		t.Fatalf("persisted jobs: %+v, %v", jobs, err)
	}
	jobs, err = reopened.Remove(job.ApplyURL)
	if err != nil || len(jobs) != 0 {
		t.Fatalf("remove: %+v, %v", jobs, err)
	}
	job.ApplyURL = "javascript:alert(1)"
	if _, err := store.Save(job); err != ErrInvalidJob {
		t.Fatalf("unsafe job accepted: %v", err)
	}
}

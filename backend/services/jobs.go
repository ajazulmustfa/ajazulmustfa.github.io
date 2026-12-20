package services

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"portfolio/models"
)

const maxBoards = 8

type JobBoard struct {
	Company string
	Slug    string
}

type ashbyAddress struct {
	Country string `json:"addressCountry"`
}

type ashbyJob struct {
	Title       string    `json:"title"`
	Location    string    `json:"location"`
	Workplace   string    `json:"workplaceType"`
	Description string    `json:"descriptionPlain"`
	PublishedAt time.Time `json:"publishedAt"`
	Listed      bool      `json:"isListed"`
	ApplyURL    string    `json:"applyUrl"`
	Address     struct {
		PostalAddress ashbyAddress `json:"postalAddress"`
	} `json:"address"`
	SecondaryLocations []struct {
		Location string       `json:"location"`
		Address  ashbyAddress `json:"address"`
	} `json:"secondaryLocations"`
}

var boardSlug = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]{0,79}$`)
var jobID = regexp.MustCompile(`^[a-fA-F0-9]{8}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{12}$`)
var engineeringTitle = regexp.MustCompile(`(?i)\b(engineer|developer|programmer|backend|back-end)\b`)
var seniorTitle = regexp.MustCompile(`(?i)\b(senior|sr\.?|staff|principal|lead|manager|director|head|architect|intern)\b`)
var goSkill = regexp.MustCompile(`(?i:\bgolang\b)|\bGo\b`)
var experienceYears = regexp.MustCompile(`(?i)\b([0-9]{1,2})(?:\s*[-–—]\s*([0-9]{1,2}))?\s*\+?\s*(?:years?|yrs?)(?:\s+of)?(?:\s+[a-z-]+){0,4}\s+experience\b`)

func ParseJobBoards(value string) ([]JobBoard, error) {
	boards := make([]JobBoard, 0)
	seen := make(map[string]bool)
	for _, entry := range strings.Split(value, ",") {
		if strings.TrimSpace(entry) == "" {
			continue
		}
		company, slug, ok := strings.Cut(entry, "=")
		company, slug = strings.TrimSpace(company), strings.TrimSpace(slug)
		if !ok || company == "" || len(company) > 100 || !boardSlug.MatchString(slug) {
			return nil, errors.New("invalid job board configuration")
		}
		key := strings.ToLower(slug)
		if seen[key] {
			continue
		}
		if len(boards) == maxBoards {
			return nil, errors.New("too many job boards")
		}
		seen[key] = true
		boards = append(boards, JobBoard{Company: company, Slug: slug})
	}
	return boards, nil
}

func jobClient() *http.Client {
	return &http.Client{Timeout: 3 * time.Second, CheckRedirect: rejectJobRedirect}
}

func rejectJobRedirect(_ *http.Request, _ []*http.Request) error {
	return http.ErrUseLastResponse
}

func SearchJobs(ctx context.Context, boards []JobBoard, filters models.JobFilters, now time.Time) models.JobSearch {
	return searchJobs(ctx, jobClient(), boards, filters, now)
}

func searchJobs(ctx context.Context, client *http.Client, boards []JobBoard, filters models.JobFilters, now time.Time) models.JobSearch {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	result := models.JobSearch{Jobs: []models.Job{}, Warnings: []string{}, Boards: len(boards)}
	seen := make(map[string]int)
	for _, board := range boards {
		postings, err := fetchJobBoard(ctx, client, board)
		if err != nil {
			result.Warnings = append(result.Warnings, board.Company+": unable to read job board")
			continue
		}
		result.Successful++
		for _, posting := range postings {
			job, ok := matchJob(board, posting, filters, now)
			if !ok {
				continue
			}
			key := jobKey(job.ApplyURL)
			if index, exists := seen[key]; exists {
				if job.PublishedAt.After(result.Jobs[index].PublishedAt) {
					result.Jobs[index] = job
				}
				continue
			}
			seen[key] = len(result.Jobs)
			result.Jobs = append(result.Jobs, job)
		}
	}
	sort.Sort(newestJobs(result.Jobs))
	return result
}

type newestJobs []models.Job

func (jobs newestJobs) Len() int { return len(jobs) }
func (jobs newestJobs) Swap(i, j int) { jobs[i], jobs[j] = jobs[j], jobs[i] }
func (jobs newestJobs) Less(i, j int) bool {
	return jobs[i].PublishedAt.After(jobs[j].PublishedAt)
}

func fetchJobBoard(ctx context.Context, client *http.Client, board JobBoard) ([]ashbyJob, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet,
		"https://api.ashbyhq.com/posting-api/job-board/"+url.PathEscape(board.Slug), nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("Accept", "application/json")
	response, err := client.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, errors.New("job board unavailable")
	}
	const maxBody = 12 * 1024 * 1024
	body, err := io.ReadAll(io.LimitReader(response.Body, maxBody+1))
	if err != nil || len(body) > maxBody {
		return nil, errors.New("job board response too large or unreadable")
	}
	var data struct {
		Jobs []ashbyJob `json:"jobs"`
	}
	if err := json.Unmarshal(body, &data); err != nil || data.Jobs == nil {
		return nil, errors.New("invalid job board response")
	}
	return data.Jobs, nil
}

func matchJob(board JobBoard, posting ashbyJob, filters models.JobFilters, now time.Time) (models.Job, bool) {
	if !posting.Listed || posting.PublishedAt.Before(now.Add(-72*time.Hour)) || posting.PublishedAt.After(now) {
		return models.Job{}, false
	}
	if !engineeringTitle.MatchString(posting.Title) || seniorTitle.MatchString(posting.Title) ||
		!goSkill.MatchString(posting.Title+" "+posting.Description) {
		return models.Job{}, false
	}
	experience := matchingExperience(posting.Description)
	if experience == "" {
		return models.Job{}, false
	}
	location := jobLocations(posting)
	if !matchesLocation(location, filters.Location) {
		return models.Job{}, false
	}
	if filters.Workplace != "" && posting.Workplace != filters.Workplace {
		return models.Job{}, false
	}
	applyURL := OfficialApplyURL(posting.ApplyURL, board.Slug)
	if applyURL == "" {
		return models.Job{}, false
	}
	return models.Job{
		Title: posting.Title, Company: board.Company, Location: location,
		Workplace: posting.Workplace, Experience: experience, PublishedAt: posting.PublishedAt, ApplyURL: applyURL,
	}, true
}

func matchingExperience(description string) string {
	var match string
	for _, parts := range experienceYears.FindAllStringSubmatch(description, -1) {
		minimum, _ := strconv.Atoi(parts[1])
		maximum := minimum
		if parts[2] != "" {
			maximum, _ = strconv.Atoi(parts[2])
		} else if strings.Contains(parts[0], "+") {
			maximum = 99
		}
		// A stated requirement above three years is not a confident match.
		if minimum > 3 {
			return ""
		}
		if minimum <= 3 && maximum >= 2 && maximum >= minimum && match == "" {
			match = parts[0]
		}
	}
	return match
}

func matchesLocation(location, filter string) bool {
	location, filter = strings.ToLower(location), strings.ToLower(filter)
	if filter == "" || strings.Contains(location, filter) {
		return true
	}
	if filter != "europe" {
		return false
	}
	for _, country := range []string{"united kingdom", "ireland", "france", "germany", "netherlands", "belgium",
		"spain", "portugal", "italy", "switzerland", "austria", "poland", "czechia", "czech republic",
		"sweden", "norway", "denmark", "finland", "iceland", "estonia", "latvia", "lithuania",
		"romania", "bulgaria", "greece", "hungary", "slovakia", "slovenia", "croatia", "serbia", "ukraine"} {
		if strings.Contains(location, country) {
			return true
		}
	}
	return false
}

func jobLocations(posting ashbyJob) string {
	locations := []string{posting.Location, posting.Address.PostalAddress.Country}
	for _, secondary := range posting.SecondaryLocations {
		locations = append(locations, secondary.Location, secondary.Address.Country)
	}
	seen := make(map[string]bool)
	var unique []string
	for _, location := range locations {
		location = strings.TrimSpace(location)
		if location != "" && !seen[strings.ToLower(location)] {
			seen[strings.ToLower(location)] = true
			unique = append(unique, location)
		}
	}
	return strings.Join(unique, " · ")
}

func jobKey(applyURL string) string {
	return strings.ToLower(strings.TrimSuffix(strings.TrimSuffix(applyURL, "/application"), "/apply"))
}

func OfficialApplyURL(value, board string) string {
	parsed, err := url.Parse(value)
	if err != nil || parsed.Scheme != "https" || parsed.Host != "jobs.ashbyhq.com" || parsed.User != nil {
		return ""
	}
	parts := strings.Split(strings.Trim(parsed.Path, "/"), "/")
	if len(parts) != 3 || !boardSlug.MatchString(parts[0]) || !strings.EqualFold(parts[0], board) ||
		!jobID.MatchString(parts[1]) || (parts[2] != "application" && parts[2] != "apply") {
		return ""
	}
	return "https://jobs.ashbyhq.com/" + strings.Join(parts, "/")
}

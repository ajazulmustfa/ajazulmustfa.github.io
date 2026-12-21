package career

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	htmlparser "golang.org/x/net/html"
)

const maxSources = 250
const maxResults = 200
const workers = 4

var slugPattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]{0,79}$`)
var uuidPattern = regexp.MustCompile(`(?i)^[a-f0-9]{8}(-[a-f0-9]{4}){3}-[a-f0-9]{12}$`)
var numericID = regexp.MustCompile(`^[0-9]{1,20}$`)
var rolePattern = regexp.MustCompile(`(?i)\b(engineer|developer|programmer|backend|back-end)\b`)
var seniorPattern = regexp.MustCompile(`(?i)\b(senior|sr|staff|principal|lead|manager|director|head|architect|intern)\b`)
var goPattern = regexp.MustCompile(`(?i:\bgolang\b)|\bGo\b`)
var anyYearsPattern = regexp.MustCompile(`(?i)\b[0-9]{1,2}\s*(?:\+\s*)?(?:years?|yrs?|yoe)\b`)
var yearsPattern = regexp.MustCompile(`(?i)\b([0-9]{1,2})(?:\s*[-–—]\s*([0-9]{1,2}))?\s*\+?\s*(?:years?|yrs?)(?:\s+of)?(?:\s+[a-z-]+){0,4}\s+experience\b`)

func DefaultFilters() Filters { return Filters{MinYears: 2, MaxYears: 3, Hours: 72} }

func ValidFilters(f Filters) bool {
	return len(f.Location) <= 100 && f.MinYears >= 0 && f.MaxYears >= f.MinYears && f.MaxYears <= 20 &&
		f.Hours >= 1 && f.Hours <= 720 && (f.Workplace == "" || f.Workplace == "Remote" || f.Workplace == "Hybrid" || f.Workplace == "OnSite")
}

func validSource(s Source) bool {
	return strings.TrimSpace(s.Company) != "" && len(s.Company) <= 100 && slugPattern.MatchString(s.Slug) &&
		(s.Provider == "ashby" || s.Provider == "greenhouse" || s.Provider == "lever" || s.Provider == "lever-eu")
}

func boardURL(s Source) string {
	switch s.Provider {
	case "ashby":
		return "https://api.ashbyhq.com/posting-api/job-board/" + url.PathEscape(s.Slug)
	case "greenhouse":
		return "https://boards-api.greenhouse.io/v1/boards/" + url.PathEscape(s.Slug) + "/jobs?content=true"
	case "lever":
		return "https://api.lever.co/v0/postings/" + url.PathEscape(s.Slug) + "?mode=json"
	case "lever-eu":
		return "https://api.eu.lever.co/v0/postings/" + url.PathEscape(s.Slug) + "?mode=json"
	}
	return ""
}

func rejectRedirect(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }

func discoveryClient() *http.Client {
	return &http.Client{Timeout: 5 * time.Second, CheckRedirect: rejectRedirect}
}

func fetchBoard(ctx context.Context, client *http.Client, source Source) ([]Job, error) {
	if !validSource(source) {
		return nil, ErrInvalid
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, boardURL(source), nil)
	if err != nil {
		return nil, ErrSource
	}
	req.Header.Set("Accept", "application/json")
	res, err := client.Do(req)
	if err != nil {
		return nil, ErrSource
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, ErrSource
	}
	const limit = 4 * 1024 * 1024
	raw, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil || len(raw) > limit {
		return nil, ErrSource
	}
	switch source.Provider {
	case "ashby":
		return ashbyJobs(source, raw)
	case "greenhouse":
		return greenhouseJobs(source, raw)
	default:
		return leverJobs(source, raw)
	}
}

func officialLink(value string, source Source) string {
	u, err := url.Parse(value)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Host != u.Hostname() {
		return ""
	}
	p := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(p) < 2 || !strings.EqualFold(p[0], source.Slug) {
		return ""
	}
	switch source.Provider {
	case "ashby":
		if u.Host != "jobs.ashbyhq.com" || len(p) != 3 || !uuidPattern.MatchString(p[1]) || (p[2] != "apply" && p[2] != "application") {
			return ""
		}
	case "greenhouse":
		if (u.Host != "boards.greenhouse.io" && u.Host != "job-boards.greenhouse.io" && u.Host != "boards.eu.greenhouse.io" && u.Host != "job-boards.eu.greenhouse.io") || len(p) != 3 || p[1] != "jobs" || !numericID.MatchString(p[2]) {
			return ""
		}
	case "lever", "lever-eu":
		host := "jobs.lever.co"
		if source.Provider == "lever-eu" {
			host = "jobs.eu.lever.co"
		}
		if u.Host != host || len(p) != 3 || !uuidPattern.MatchString(p[1]) || p[2] != "apply" {
			return ""
		}
	default:
		return ""
	}
	return "https://" + u.Host + "/" + strings.Join(p, "/")
}

func boundedText(s string, limit int) string {
	s = strings.ReplaceAll(strings.ToValidUTF8(s, ""), "\x00", "")
	if len(s) <= limit {
		return strings.TrimSpace(s)
	}
	s = s[:limit]
	for !utf8.ValidString(s) {
		s = s[:len(s)-1]
	}
	return strings.TrimSpace(s)
}

func textHTML(value string) string {
	tokenizer := htmlparser.NewTokenizer(strings.NewReader(html.UnescapeString(value)))
	var out strings.Builder
	for out.Len() < 16000 {
		switch tokenizer.Next() {
		case htmlparser.ErrorToken:
			return boundedText(out.String(), 12000)
		case htmlparser.TextToken:
			out.WriteString(string(tokenizer.Text()))
			out.WriteByte(' ')
		}
	}
	return boundedText(out.String(), 12000)
}

func datePointer(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	return &t
}

type ashbyLocation struct {
	Location string `json:"location"`
}

func ashbyJobs(source Source, body []byte) ([]Job, error) {
	var data struct {
		Jobs []struct {
			Title              string          `json:"title"`
			Location           string          `json:"location"`
			SecondaryLocations []ashbyLocation `json:"secondaryLocations"`
			Workplace          string          `json:"workplaceType"`
			Description        string          `json:"descriptionPlain"`
			Published          time.Time       `json:"publishedAt"`
			Listed             bool            `json:"isListed"`
			Apply              string          `json:"applyUrl"`
		} `json:"jobs"`
	}
	if json.Unmarshal(body, &data) != nil || data.Jobs == nil {
		return nil, ErrSource
	}
	jobs := []Job{}
	for _, p := range data.Jobs {
		if !p.Listed {
			continue
		}
		locations := []string{p.Location}
		for _, secondary := range p.SecondaryLocations {
			if secondary.Location != "" {
				locations = append(locations, secondary.Location)
			}
		}
		jobs = append(jobs, Job{Title: p.Title, Location: strings.Join(locations, "; "), Workplace: p.Workplace, Description: p.Description, Date: datePointer(p.Published), DateKind: "published or republished", ApplyURL: p.Apply})
	}
	return jobs, nil
}

func greenhouseJobs(source Source, body []byte) ([]Job, error) {
	var data struct {
		Jobs []struct {
			Title    string `json:"title"`
			Location struct {
				Name string `json:"name"`
			} `json:"location"`
			Description string    `json:"content"`
			Published   time.Time `json:"first_published"`
			Updated     time.Time `json:"updated_at"`
			Apply       string    `json:"absolute_url"`
		} `json:"jobs"`
	}
	if json.Unmarshal(body, &data) != nil || data.Jobs == nil {
		return nil, ErrSource
	}
	jobs := []Job{}
	for _, p := range data.Jobs {
		date, kind := datePointer(p.Published), "first published"
		if date == nil {
			date, kind = datePointer(p.Updated), "updated (not posting date)"
		}
		// Only explicit workplace data is used for filtering; location text is not enough.
		jobs = append(jobs, Job{Title: p.Title, Location: p.Location.Name, Description: textHTML(p.Description), Date: date, DateKind: kind, ApplyURL: p.Apply})
	}
	return jobs, nil
}

func leverJobs(source Source, body []byte) ([]Job, error) {
	var data []struct {
		Title       string `json:"text"`
		Description string `json:"descriptionPlain"`
		Additional  string `json:"additionalPlain"`
		Workplace   string `json:"workplaceType"`
		Created     int64  `json:"createdAt"`
		Apply       string `json:"applyUrl"`
		Categories  struct {
			Location string `json:"location"`
		} `json:"categories"`
		Lists []struct {
			Text    string `json:"text"`
			Content string `json:"content"`
		} `json:"lists"`
	}
	if json.Unmarshal(body, &data) != nil || data == nil {
		return nil, ErrSource
	}
	jobs := []Job{}
	for _, p := range data {
		var date *time.Time
		if p.Created > 0 {
			date = datePointer(time.UnixMilli(p.Created))
		}
		description := p.Description + " " + p.Additional
		for _, list := range p.Lists {
			description += " " + list.Text + " " + textHTML(list.Content)
		}
		workplace := map[string]string{"remote": "Remote", "hybrid": "Hybrid", "on-site": "OnSite"}[p.Workplace]
		jobs = append(jobs, Job{Title: p.Title, Location: p.Categories.Location, Workplace: workplace, Description: description, Date: date, DateKind: "created (if supplied)", ApplyURL: p.Apply})
	}
	return jobs, nil
}

func experienceMatch(description string, filters Filters) string {
	match := ""
	for _, parts := range yearsPattern.FindAllStringSubmatch(description, -1) {
		min, _ := strconv.Atoi(parts[1])
		max := min
		if parts[2] != "" {
			max, _ = strconv.Atoi(parts[2])
		} else if strings.Contains(parts[0], "+") {
			max = 99
		}
		if min > filters.MaxYears {
			return ""
		}
		if min <= filters.MaxYears && max >= filters.MinYears && max >= min && match == "" {
			match = parts[0]
		}
	}
	return match
}

func filterJob(job Job, source Source, f Filters, now time.Time) (Job, bool) {
	job.ApplyURL = officialLink(job.ApplyURL, source)
	if job.ApplyURL == "" || !rolePattern.MatchString(job.Title) || seniorPattern.MatchString(job.Title) || !goPattern.MatchString(job.Title+" "+job.Description) {
		return Job{}, false
	}
	// An update timestamp is not evidence of a fresh posting.
	if job.DateKind == "updated (not posting date)" {
		if !f.IncludeUnknownDate {
			return Job{}, false
		}
	}
	if job.Date == nil {
		if !f.IncludeUnknownDate {
			return Job{}, false
		}
		job.DateKind = "unknown"
	} else if job.Date.After(now) || job.Date.Before(now.Add(-time.Duration(f.Hours)*time.Hour)) {
		return Job{}, false
	}
	if f.Workplace != "" && job.Workplace != f.Workplace {
		return Job{}, false
	}
	if f.Location != "" && !strings.Contains(strings.ToLower(job.Location), strings.ToLower(f.Location)) {
		return Job{}, false
	}
	job.Experience = experienceMatch(job.Description, f)
	if job.Experience == "" {
		// Unknown experience is opt-in, never a way to bypass explicit incompatible years.
		if !f.IncludeUnknownExperience || anyYearsPattern.MatchString(job.Description) {
			return Job{}, false
		}
		job.Experience = "Years not stated in recognised format — verify eligibility"
	}
	job.Company, job.Provider = source.Company, source.Provider
	job.Title = boundedText(job.Title, 250)
	job.Location = boundedText(job.Location, 500)
	job.Description = boundedText(job.Description, 12000)
	return job, true
}

func jobKey(job Job) string {
	return strings.ToLower(strings.TrimSuffix(strings.TrimSuffix(job.ApplyURL, "/application"), "/apply"))
}

type boardResult struct {
	Source Source
	Jobs   []Job
	Err    error
}

func fetchWorker(ctx context.Context, client *http.Client, f Filters, now time.Time, input <-chan Source, output chan<- boardResult, group *sync.WaitGroup) {
	defer group.Done()
	for source := range input {
		jobs, err := fetchBoard(ctx, client, source)
		matches := []Job{}
		if err == nil {
			for _, job := range jobs {
				if matched, ok := filterJob(job, source, f, now); ok {
					matches = append(matches, matched)
				}
			}
		}
		sort.Sort(byDate(matches))
		if len(matches) > maxResults {
			matches = matches[:maxResults]
		}
		output <- boardResult{Source: source, Jobs: matches, Err: err}
	}
}

func search(ctx context.Context, client *http.Client, sources []Source, f Filters, now time.Time) ([]Job, int, []string) {
	input := make(chan Source, len(sources))
	output := make(chan boardResult, workers)
	for _, source := range sources {
		input <- source
	}
	close(input)
	var group sync.WaitGroup
	for i := 0; i < workers; i++ {
		group.Add(1)
		go fetchWorker(ctx, client, f, now, input, output, &group)
	}
	jobs := []Job{}
	successful := 0
	warnings := []string{}
	for range sources {
		result := <-output
		if result.Err != nil {
			warnings = append(warnings, fmt.Sprintf("%s (%s): unavailable", result.Source.Company, result.Source.Provider))
			continue
		}
		successful++
		jobs = append(jobs, result.Jobs...)
		sort.Sort(byDate(jobs))
		jobs = uniqueJobs(jobs)
		if len(jobs) > maxResults {
			jobs = jobs[:maxResults]
		}
	}
	group.Wait()
	sort.Sort(byDate(jobs))
	return jobs, successful, warnings
}

func uniqueJobs(jobs []Job) []Job {
	urls := map[string]bool{}
	fingerprints := map[[32]byte]bool{}
	out := jobs[:0]
	for _, job := range jobs {
		key := jobKey(job)
		// A cross-ATS duplicate requires matching employer, title, location and complete normalized text.
		normalized := strings.ToLower(strings.Join(strings.Fields(job.Company+"\n"+job.Title+"\n"+job.Location+"\n"+job.Description), " "))
		fingerprint := sha256.Sum256([]byte(normalized))
		if urls[key] || fingerprints[fingerprint] {
			continue
		}
		urls[key] = true
		fingerprints[fingerprint] = true
		out = append(out, job)
	}
	return out
}

type byDate []Job

func (j byDate) Len() int      { return len(j) }
func (j byDate) Swap(a, b int) { j[a], j[b] = j[b], j[a] }
func (j byDate) Less(a, b int) bool {
	if j[a].Date == nil && j[b].Date == nil {
		return j[a].ApplyURL < j[b].ApplyURL
	}
	if j[a].Date == nil {
		return false
	}
	if j[b].Date == nil {
		return true
	}
	if j[a].Date.Equal(*j[b].Date) {
		return j[a].ApplyURL < j[b].ApplyURL
	}
	return j[a].Date.After(*j[b].Date)
}

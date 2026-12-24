package career

import (
	"errors"
	"time"
)

var ErrUnavailable = errors.New("career service unavailable")
var ErrInvalid = errors.New("invalid career request")
var ErrConflict = errors.New("career operation already active or limit reached")
var ErrProvider = errors.New("AI provider unavailable; check configuration or quota")
var ErrProviderAuth = errors.New("AI provider rejected credentials")
var ErrProviderQuota = errors.New("AI provider quota or rate limit reached")
var ErrProviderRequest = errors.New("AI provider rejected model or tool request")
var ErrSource = errors.New("job board could not be verified")

type Source struct {
	ID         int64     `json:"id"`
	Company    string    `json:"company"`
	Provider   string    `json:"provider"`
	Slug       string    `json:"slug"`
	VerifiedAt time.Time `json:"verifiedAt"`
}

type Filters struct {
	Location                 string `json:"location"`
	Workplace                string `json:"workplace"`
	MinYears                 int    `json:"minYears"`
	MaxYears                 int    `json:"maxYears"`
	Hours                    int    `json:"hours"`
	IncludeUnknownDate       bool   `json:"includeUnknownDate"`
	IncludeUnknownExperience bool   `json:"includeUnknownExperience"`
}

type Job struct {
	ID          int64      `json:"id"`
	Company     string     `json:"company"`
	Provider    string     `json:"provider"`
	Title       string     `json:"title"`
	Location    string     `json:"location"`
	Workplace   string     `json:"workplace"`
	Experience  string     `json:"experience"`
	Date        *time.Time `json:"date"`
	DateKind    string     `json:"dateKind"`
	ApplyURL    string     `json:"applyUrl"`
	Description string     `json:"description"`
}

type Run struct {
	ID         int64     `json:"id"`
	Status     string    `json:"status"`
	CreatedAt  time.Time `json:"createdAt"`
	Boards     int       `json:"boards"`
	Successful int       `json:"successful"`
	Matches    int       `json:"matches"`
	Warnings   []string  `json:"warnings"`
}

type Settings struct {
	Enabled       bool      `json:"enabled"`
	IntervalHours int       `json:"intervalHours"`
	Filters       Filters   `json:"filters"`
	NextRunAt     time.Time `json:"nextRunAt"`
}

type Application struct {
	ID           int64     `json:"id"`
	Job          Job       `json:"job"`
	Status       string    `json:"status"`
	Notes        string    `json:"notes"`
	UpdatedAt    time.Time `json:"updatedAt"`
	EmailStatus  string    `json:"emailStatus"`
	PortalStatus string    `json:"portalStatus"`
}

type Message struct {
	Role      string    `json:"role"`
	Content   string    `json:"content"`
	CreatedAt time.Time `json:"createdAt"`
}

package models

import "time"

type Job struct {
	Title       string    `json:"title"`
	Company     string    `json:"company"`
	Location    string    `json:"location"`
	Workplace   string    `json:"workplace"`
	Experience  string    `json:"experience"`
	PublishedAt time.Time `json:"publishedAt"`
	ApplyURL    string    `json:"applyUrl"`
}

type JobSearch struct {
	Jobs       []Job    `json:"jobs"`
	Warnings   []string `json:"warnings"`
	Boards     int      `json:"boards"`
	Successful int      `json:"successful"`
}

type JobFilters struct {
	Location  string
	Workplace string
}

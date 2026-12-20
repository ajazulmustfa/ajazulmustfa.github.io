package services

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"portfolio/models"
)

const maxSavedJobs = 200

var ErrSavedDisabled = errors.New("saved jobs not configured")
var ErrInvalidJob = errors.New("invalid job")
var ErrSavedLimit = errors.New("saved jobs limit reached")

// One store per server process. The file lives outside the public frontend.
type SavedJobs struct {
	path string
	mu   sync.Mutex
}

func NewSavedJobs(path string) *SavedJobs {
	return &SavedJobs{path: path}
}

func (store *SavedJobs) List() ([]models.Job, error) {
	store.mu.Lock()
	defer store.mu.Unlock()
	return store.read()
}

func (store *SavedJobs) Save(job models.Job) ([]models.Job, error) {
	if !validSavedJob(job) {
		return nil, ErrInvalidJob
	}
	store.mu.Lock()
	defer store.mu.Unlock()
	jobs, err := store.read()
	if err != nil {
		return nil, err
	}
	for index, saved := range jobs {
		if jobKey(saved.ApplyURL) == jobKey(job.ApplyURL) {
			jobs[index] = job
			return jobs, store.write(jobs)
		}
	}
	if len(jobs) >= maxSavedJobs {
		return nil, ErrSavedLimit
	}
	jobs = append(jobs, job)
	return jobs, store.write(jobs)
}

func (store *SavedJobs) Remove(applyURL string) ([]models.Job, error) {
	store.mu.Lock()
	defer store.mu.Unlock()
	jobs, err := store.read()
	if err != nil {
		return nil, err
	}
	for index, job := range jobs {
		if jobKey(job.ApplyURL) == jobKey(applyURL) {
			jobs = append(jobs[:index], jobs[index+1:]...)
			return jobs, store.write(jobs)
		}
	}
	return jobs, nil
}

func validSavedJob(job models.Job) bool {
	parts := strings.Split(job.ApplyURL, "/")
	if len(parts) != 6 || OfficialApplyURL(job.ApplyURL, parts[3]) != job.ApplyURL {
		return false
	}
	return job.Title != "" && len(job.Title) <= 250 &&
		job.Company != "" && len(job.Company) <= 100 &&
		len(job.Location) <= 500 && len(job.Workplace) <= 30 &&
		job.Experience != "" && len(job.Experience) <= 250 && !job.PublishedAt.IsZero()
}

func (store *SavedJobs) read() ([]models.Job, error) {
	if store.path == "" {
		return nil, ErrSavedDisabled
	}
	file, err := os.Open(store.path)
	if errors.Is(err, os.ErrNotExist) {
		return []models.Job{}, nil
	}
	if err != nil {
		return nil, err
	}
	defer file.Close()
	const maxBytes = 1024 * 1024
	data, err := io.ReadAll(io.LimitReader(file, maxBytes+1))
	if err != nil || len(data) > maxBytes {
		return nil, errors.New("saved jobs file is unreadable")
	}
	var jobs []models.Job
	if err := json.Unmarshal(data, &jobs); err != nil || jobs == nil || len(jobs) > maxSavedJobs {
		return nil, errors.New("invalid saved jobs file")
	}
	for _, job := range jobs {
		if !validSavedJob(job) {
			return nil, errors.New("invalid saved job")
		}
	}
	return jobs, nil
}

func (store *SavedJobs) write(jobs []models.Job) error {
	dir := filepath.Dir(store.path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	file, err := os.CreateTemp(dir, ".saved-jobs-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	defer file.Close()
	if err := json.NewEncoder(file).Encode(jobs); err != nil {
		return err
	}
	if err := file.Sync(); err != nil {
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	return os.Rename(file.Name(), store.path)
}

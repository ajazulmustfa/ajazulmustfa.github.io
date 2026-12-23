package career

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/mail"
	"net/url"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
)

type ApplicantProfile struct {
	FirstName string `json:"firstName"`
	LastName  string `json:"lastName"`
	Email     string `json:"email"`
	Phone     string `json:"phone"`
	LinkedIn  string `json:"linkedin"`
	GitHub    string `json:"github"`
	Website   string `json:"website"`
	Years     string `json:"years"`
}

type ProfileRecord struct {
	Profile  ApplicantProfile `json:"profile"`
	Revision int64            `json:"revision"`
}

type DraftRecord struct {
	Content  string `json:"content"`
	Revision int64  `json:"revision"`
}

func validProfile(p ApplicantProfile) bool {
	for _, value := range []string{p.FirstName, p.LastName, p.Email, p.Phone, p.LinkedIn, p.GitHub, p.Website, p.Years} {
		if strings.ContainsAny(value, "\x00\r\n") || len(value) > 500 {
			return false
		}
	}
	if len(p.FirstName) > 100 || len(p.LastName) > 100 || len(p.Email) > 254 || len(p.Phone) > 40 {
		return false
	}
	if p.Email != "" {
		address, err := mail.ParseAddress(p.Email)
		if err != nil || address.Address != p.Email {
			return false
		}
	}
	for _, value := range []string{p.LinkedIn, p.GitHub, p.Website} {
		if value == "" {
			continue
		}
		u, err := url.Parse(value)
		if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil {
			return false
		}
	}
	if p.Years != "" {
		years, err := strconv.ParseFloat(p.Years, 64)
		if err != nil || math.IsNaN(years) || math.IsInf(years, 0) || years < 0 || years > 80 {
			return false
		}
	}
	return true
}

func (s *Service) ApplicantProfile(ctx context.Context) (ProfileRecord, error) {
	var result ProfileRecord
	err := s.pool.QueryRow(ctx, "SELECT data,revision FROM career_applicant_profile WHERE id=1").Scan(&result.Profile, &result.Revision)
	return result, err
}

func (s *Service) SaveApplicantProfile(ctx context.Context, input ProfileRecord) (ProfileRecord, error) {
	if input.Revision < 0 || !validProfile(input.Profile) {
		return ProfileRecord{}, ErrInvalid
	}
	raw, err := json.Marshal(input.Profile)
	if err != nil {
		return ProfileRecord{}, ErrInvalid
	}
	err = s.pool.QueryRow(ctx, "UPDATE career_applicant_profile SET data=$1::jsonb,revision=revision+1 WHERE id=1 AND revision=$2 RETURNING revision", string(raw), input.Revision).Scan(&input.Revision)
	if errors.Is(err, pgx.ErrNoRows) {
		return ProfileRecord{}, ErrConflict
	}
	return input, err
}

func (s *Service) ApplicationDraft(ctx context.Context, id int64) (DraftRecord, error) {
	if id <= 0 {
		return DraftRecord{}, ErrInvalid
	}
	var draft DraftRecord
	err := s.pool.QueryRow(ctx, "SELECT coalesce(d.content,''),coalesce(d.revision,0) FROM career_applications a LEFT JOIN career_application_drafts d ON a.id=d.application_id WHERE a.id=$1", id).Scan(&draft.Content, &draft.Revision)
	if errors.Is(err, pgx.ErrNoRows) {
		return DraftRecord{}, ErrInvalid
	}
	return draft, err
}

func (s *Service) SaveApplicationDraft(ctx context.Context, id int64, draft DraftRecord) (DraftRecord, error) {
	if id <= 0 || draft.Revision < 0 || len(draft.Content) > 48000 || strings.ContainsRune(draft.Content, 0) {
		return DraftRecord{}, ErrInvalid
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return DraftRecord{}, err
	}
	defer tx.Rollback(ctx)
	var status string
	err = tx.QueryRow(ctx, "SELECT status FROM career_applications WHERE id=$1 FOR UPDATE", id).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		return DraftRecord{}, ErrInvalid
	}
	if err != nil {
		return DraftRecord{}, err
	}
	// Deletion is allowed at any stage; only draft/approved applications can be edited.
	if draft.Content != "" && status != "review" && status != "approved" {
		return DraftRecord{}, ErrConflict
	}
	var revision int64
	err = tx.QueryRow(ctx, "SELECT revision FROM career_application_drafts WHERE application_id=$1", id).Scan(&revision)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return DraftRecord{}, err
	}
	if revision != draft.Revision {
		return DraftRecord{}, ErrConflict
	}
	// Preserve an empty revision tombstone so a stale tab cannot resurrect a deleted draft.
	draft.Revision++
	_, err = tx.Exec(ctx, "INSERT INTO career_application_drafts(application_id,content,revision) VALUES($1,$2,$3) ON CONFLICT(application_id) DO UPDATE SET content=excluded.content,revision=excluded.revision,updated_at=now()", id, draft.Content, draft.Revision)
	if err != nil {
		return DraftRecord{}, err
	}
	return draft, tx.Commit(ctx)
}

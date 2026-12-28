package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net/mail"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"
)

const maxApprovedAccounts = 5
const maxPendingAccounts = 40
const accountLink = "https://ajazul.is-a.dev/agent/"

var errAccountConflict = errors.New("account state or capacity does not permit this action")
var errAccountInput = errors.New("invalid account request")
var errAccountMail = errors.New("account notification delivery unavailable")

type account struct {
	ID        int64     `json:"id"`
	Email     string    `json:"email"`
	Name      string    `json:"name"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"createdAt"`
	Hash      string    `json:"-"`
	Owner     bool      `json:"-"`
	Workspace string    `json:"-"`
	Version   int64     `json:"-"`
}

type accountStore struct {
	pool *pgxpool.Pool
}

const accountColumns = "id,email,name,status,created_at,coalesce(password_hash,''),is_owner,workspace,auth_version"

type accountScanner interface {
	Scan(...any) error
}

func scanAccount(row accountScanner) (account, error) {
	var a account
	err := row.Scan(&a.ID, &a.Email, &a.Name, &a.Status, &a.CreatedAt, &a.Hash, &a.Owner, &a.Workspace, &a.Version)
	return a, err
}

func normalizeAccountEmail(value string) (string, bool) {
	value = strings.ToLower(strings.TrimSpace(value))
	address, err := mail.ParseAddress(value)
	return value, err == nil && address.Address == value && len(value) <= 254
}

func validNewPassword(password string) bool {
	return len(password) >= 12 && len(password) <= 72
}

func newAccountToken() (string, [32]byte, error) {
	var raw [32]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", [32]byte{}, err
	}
	token := base64.RawURLEncoding.EncodeToString(raw[:])
	return token, sha256.Sum256([]byte(token)), nil
}

func tokenDigest(token string) ([32]byte, bool) {
	raw, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil || len(raw) != 32 || base64.RawURLEncoding.EncodeToString(raw) != token {
		return [32]byte{}, false
	}
	return sha256.Sum256([]byte(token)), true
}

func (s *accountStore) bootstrap(ctx context.Context, email, hash string) error {
	// The configured owner is inserted exactly once. A reset is never overwritten
	// by the old environment hash, even after a process restart.
	_, err := s.pool.Exec(ctx, `INSERT INTO id7m_accounts(email,name,status,password_hash,is_owner,workspace)
		VALUES($1,'Owner','active',$2,true,'') ON CONFLICT DO NOTHING`, email, hash)
	if err != nil {
		return err
	}
	a, err := s.byEmail(ctx, email)
	if err != nil || !a.Owner || a.Status != "active" {
		return ErrAuthUnavailable
	}
	return nil
}

func (s *accountStore) byEmail(ctx context.Context, email string) (account, error) {
	return scanAccount(s.pool.QueryRow(ctx, "SELECT "+accountColumns+" FROM id7m_accounts WHERE email=$1", email))
}

func (s *accountStore) byID(ctx context.Context, id int64) (account, error) {
	return scanAccount(s.pool.QueryRow(ctx, "SELECT "+accountColumns+" FROM id7m_accounts WHERE id=$1", id))
}

func (s *accountStore) list(ctx context.Context) ([]account, error) {
	rows, err := s.pool.Query(ctx, "SELECT "+accountColumns+" FROM id7m_accounts WHERE NOT is_owner ORDER BY CASE WHEN status IN ('pending','approved','active') THEN 0 ELSE 1 END,created_at DESC LIMIT 100")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []account{}
	for rows.Next() {
		a, err := scanAccount(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *accountStore) register(ctx context.Context, name, email string) (bool, error) {
	name = strings.TrimSpace(name)
	email, valid := normalizeAccountEmail(email)
	if !valid || name == "" || len(name) > 120 || strings.ContainsAny(name, "\r\n") {
		return false, errAccountInput
	}
	// No applicant password before the owner approves and the email is proven.
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return false, err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, "SELECT pg_advisory_xact_lock(701090)"); err != nil {
		return false, err
	}
	var pending int
	if err = tx.QueryRow(ctx, "SELECT count(*) FROM id7m_accounts WHERE status='pending'").Scan(&pending); err != nil {
		return false, err
	}
	if pending >= maxPendingAccounts {
		return false, nil
	}
	tag, err := tx.Exec(ctx, `INSERT INTO id7m_accounts(email,name,status,workspace) VALUES($1,$2,'pending',$3)
		ON CONFLICT(email) DO NOTHING`, email, name, "id7m_"+hex.EncodeToString(raw[:]))
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, tx.Commit(ctx)
}

func (s *accountStore) decide(ctx context.Context, id int64, action string) (account, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return account{}, err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, "SELECT pg_advisory_xact_lock(701090)"); err != nil {
		return account{}, err
	}
	a, err := scanAccount(tx.QueryRow(ctx, "SELECT "+accountColumns+" FROM id7m_accounts WHERE id=$1 AND NOT is_owner FOR UPDATE", id))
	if errors.Is(err, pgx.ErrNoRows) {
		return account{}, errAccountConflict
	}
	if err != nil {
		return account{}, err
	}
	switch action {
	case "approve":
		if a.Status != "pending" && a.Status != "rejected" && a.Status != "blocked" {
			return account{}, errAccountConflict
		}
		var count int
		if err = tx.QueryRow(ctx, "SELECT count(*) FROM id7m_accounts WHERE NOT is_owner AND status IN ('approved','active')").Scan(&count); err != nil {
			return account{}, err
		}
		if count >= maxApprovedAccounts {
			return account{}, errAccountConflict
		}
		a.Status = "approved"
	case "reject":
		if a.Status != "pending" && a.Status != "approved" {
			return account{}, errAccountConflict
		}
		a.Status = "rejected"
	case "block":
		if a.Status != "active" {
			return account{}, errAccountConflict
		}
		a.Status = "blocked"
	case "resend":
		if a.Status != "approved" {
			return account{}, errAccountConflict
		}
		return a, tx.Commit(ctx)
	default:
		return account{}, errAccountInput
	}
	if _, err = tx.Exec(ctx, "UPDATE id7m_accounts SET status=$2,auth_version=auth_version+1,updated_at=now() WHERE id=$1", id, a.Status); err != nil {
		return account{}, err
	}
	if _, err = tx.Exec(ctx, "DELETE FROM id7m_account_tokens WHERE account_id=$1", id); err != nil {
		return account{}, err
	}
	return a, tx.Commit(ctx)
}

func (s *accountStore) issueToken(ctx context.Context, a account, purpose string) (string, error) {
	token, digest, err := newAccountToken()
	if err != nil {
		return "", err
	}
	lifetime, state := 15*60, "active"
	if purpose == "activate" {
		lifetime, state = 24*60*60, "approved"
	} else if purpose != "reset" {
		return "", errAccountInput
	}
	// A per-account cooldown limits mail flooding even across process restarts.
	tag, err := s.pool.Exec(ctx, `INSERT INTO id7m_account_tokens(account_id,purpose,digest,expires_at)
		SELECT id,$2,$3,now()+$4::integer*interval '1 second' FROM id7m_accounts WHERE id=$1 AND status=$5
		ON CONFLICT(account_id,purpose) DO UPDATE SET digest=excluded.digest,expires_at=excluded.expires_at,created_at=now()
		WHERE id7m_account_tokens.created_at < now()-interval '1 minute'`, a.ID, purpose, digest[:], lifetime, state)
	if err != nil {
		return "", err
	}
	if tag.RowsAffected() == 0 {
		return "", errAccountConflict
	}
	return token, nil
}

func (s *accountStore) consumeToken(ctx context.Context, token, password string) error {
	digest, valid := tokenDigest(token)
	if !valid || !validNewPassword(password) {
		return errAccountInput
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), 12)
	if err != nil {
		return err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	// Lock account first (same lock order as approval/rejection). Verify token
	// again under the lock and consume it in the password update transaction.
	var id int64
	var purpose string
	err = tx.QueryRow(ctx, "SELECT account_id,purpose FROM id7m_account_tokens WHERE digest=$1 AND expires_at>now()", digest[:]).Scan(&id, &purpose)
	if errors.Is(err, pgx.ErrNoRows) {
		return errAccountInput
	}
	if err != nil {
		return err
	}
	a, err := scanAccount(tx.QueryRow(ctx, "SELECT "+accountColumns+" FROM id7m_accounts WHERE id=$1 FOR UPDATE", id))
	if err != nil {
		return err
	}
	if (purpose == "reset" && a.Status != "active") || (purpose == "activate" && a.Status != "approved") {
		return errAccountInput
	}
	tag, err := tx.Exec(ctx, "DELETE FROM id7m_account_tokens WHERE account_id=$1 AND purpose=$2 AND digest=$3 AND expires_at>now()", id, purpose, digest[:])
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return errAccountInput
	}
	_, err = tx.Exec(ctx, "UPDATE id7m_accounts SET password_hash=$2,status='active',auth_version=auth_version+1,updated_at=now() WHERE id=$1", id, string(hash))
	if err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, "DELETE FROM id7m_account_tokens WHERE account_id=$1", id); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

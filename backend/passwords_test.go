package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"

	"portfolio/database"
	"portfolio/models"
)

type memoryPasswordStore struct {
	hash string
	version int64
	fail bool
}

func (s *memoryPasswordStore) Update(_ context.Context, _ string, version int64, hash string) (int64, error) {
	if s.fail || version != s.version {
		return 0, errors.New("test storage failure")
	}
	s.hash = hash
	s.version++
	return s.version, nil
}

func TestPasswordChangeAndReset(t *testing.T) {
	configureAuth(t)
	auth, err := AuthFromEnv()
	if err != nil {
		t.Fatal(err)
	}
	store := &memoryPasswordStore{version: 1}
	auth.passwordStore = store
	auth.passwordVersion = 1
	ctx := t.Context()
	credentials := models.LoginRequest{Email: testEmail, Password: testPassword}
	access, err := auth.Login(credentials)
	if err != nil {
		t.Fatal(err)
	}
	tab, err := auth.TabLogin(credentials)
	if err != nil {
		t.Fatal(err)
	}
	const changedPassword = "changed-test-password-2026"
	if err := auth.ChangePassword(ctx, changePasswordRequest{testEmail, "wrong", changedPassword}); !errors.Is(err,ErrInvalidCredentials) {
		t.Fatal("incorrect current password accepted")
	}
	if err := auth.ChangePassword(ctx, changePasswordRequest{testEmail, testPassword, "short"}); !errors.Is(err,errPasswordPolicy) {
		t.Fatal("short password accepted")
	}
	store.fail = true
	if err := auth.ChangePassword(ctx, changePasswordRequest{testEmail, testPassword, changedPassword}); !errors.Is(err,ErrAuthUnavailable) {
		t.Fatal("failed persistence was reported as success")
	}
	if _, err := auth.Verify(access.AccessToken); err != nil {
		t.Fatal("failed update invalidated current access")
	}
	store.fail = false
	if err := auth.ChangePassword(ctx, changePasswordRequest{testEmail, testPassword, changedPassword}); err != nil {
		t.Fatal(err)
	}
	if bcrypt.CompareHashAndPassword([]byte(store.hash),[]byte(changedPassword)) != nil {
		t.Fatal("new hash not persisted")
	}
	if _, err := auth.Login(credentials); !errors.Is(err,ErrInvalidCredentials) {
		t.Fatal("old password accepted")
	}
	if _, err := auth.Verify(access.AccessToken); err == nil {
		t.Fatal("old JWT accepted after change")
	}
	if _, err := auth.RefreshTab(tab.RefreshToken); err == nil {
		t.Fatal("old tab session renewed after change")
	}
	credentials.Password = changedPassword
	if _, err := auth.Login(credentials); err != nil {
		t.Fatal("new password rejected")
	}
	type emailEvent struct{ to, code string }
	sent := make(chan emailEvent, 1)
	auth.resetSender = func(_ context.Context, to, code string) error {
		sent <- emailEvent{to,code}
		return nil
	}
	if err := auth.RequestPasswordReset("not-admin@example.test"); err != nil {
		t.Fatal("unknown email should return generic success")
	}
	select {
	case <-sent:
		t.Fatal("email sent to unverified address")
	default:
	}
	if err := auth.RequestPasswordReset(testEmail); err != nil {
		t.Fatal(err)
	}
	var message emailEvent
	select {
	case message = <-sent:
	case <-time.After(3*time.Second):
		t.Fatal("reset email was not queued")
	}
	if message.to != testEmail || len(message.code) != 43 {
		t.Fatal("invalid reset email")
	}
	const resetPassword = "reset-test-password-2026"
	if err := auth.ResetPassword(ctx, resetPasswordRequest{testEmail,"bad-code",resetPassword}); !errors.Is(err,ErrInvalidCredentials) {
		t.Fatal("invalid reset code accepted")
	}
	if err := auth.ResetPassword(ctx, resetPasswordRequest{testEmail,message.code,resetPassword}); err != nil {
		t.Fatal(err)
	}
	if err := auth.ResetPassword(ctx, resetPasswordRequest{testEmail,message.code,changedPassword}); !errors.Is(err,ErrInvalidCredentials) {
		t.Fatal("single-use code accepted twice")
	}
	if _, err := auth.Login(models.LoginRequest{Email:testEmail,Password:resetPassword}); err != nil {
		t.Fatal("reset password rejected")
	}
}

func TestPasswordManagementUnavailable(t *testing.T) {
	configureAuth(t)
	auth, err := AuthFromEnv()
	if err != nil {
		t.Fatal(err)
	}
	if err := auth.ChangePassword(t.Context(),changePasswordRequest{testEmail,testPassword,"new-test-password"}); !errors.Is(err,ErrAuthUnavailable) {
		t.Fatal("nonpersistent password change was allowed")
	}
	if err := auth.RequestPasswordReset(testEmail); !errors.Is(err,ErrAuthUnavailable) {
		t.Fatal("unconfigured mail was reported as available")
	}
}

func TestPasswordPersistsAfterRestart(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not configured")
	}
	configureAuth(t)
	ctx,cancel := context.WithTimeout(t.Context(),30*time.Second)
	defer cancel()
	config, err := pgxpool.ParseConfig(dsn)
	if err != nil { t.Fatal("test database config") }
	config.ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeExec
	admin, err := pgxpool.NewWithConfig(ctx,config.Copy())
	if err != nil { t.Fatal("test database pool") }
	defer admin.Close()
	schema := fmt.Sprintf("password_test_%d",time.Now().UnixNano())
	identifier := pgx.Identifier{schema}.Sanitize()
	if _,err := admin.Exec(ctx,"CREATE SCHEMA "+identifier); err != nil { t.Fatal("create test schema") }
	defer func() {
		cleanup,stop := context.WithTimeout(context.Background(),5*time.Second)
		defer stop()
		_,_ = admin.Exec(cleanup,"DROP SCHEMA "+identifier+" CASCADE")
	}()
	config.ConnConfig.RuntimeParams["search_path"] = schema
	pool,err := pgxpool.NewWithConfig(ctx,config)
	if err != nil { t.Fatal("test schema pool") }
	defer pool.Close()
	if err := database.Migrate(ctx,pool); err != nil { t.Fatal("migration failed",err) }
	auth,err := AuthFromEnv()
	if err != nil { t.Fatal(err) }
	if err := auth.loadCredentials(ctx,pool); err != nil { t.Fatal(err) }
	old,err := auth.Login(models.LoginRequest{Email:testEmail,Password:testPassword})
	if err != nil { t.Fatal(err) }
	const newPassword = "persistent-test-password"
	if err := auth.ChangePassword(ctx,changePasswordRequest{testEmail,testPassword,newPassword}); err != nil { t.Fatal(err) }
	restarted,err := AuthFromEnv()
	if err != nil { t.Fatal(err) }
	if err := restarted.loadCredentials(ctx,pool); err != nil { t.Fatal(err) }
	if _,err := restarted.Login(models.LoginRequest{Email:testEmail,Password:testPassword}); err == nil {
		t.Fatal("restart restored old bootstrap password")
	}
	if _,err := restarted.Verify(old.AccessToken); err == nil { t.Fatal("restart restored old JWT") }
	if _,err := restarted.Login(models.LoginRequest{Email:testEmail,Password:newPassword}); err != nil { t.Fatal("new password rejected after restart") }
}

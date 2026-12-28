package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"strings"
	"portfolio/career"
	"time"
)

type accountMailer func(context.Context, string, string, string) error

func rejectAccountMailRedirect(_ *http.Request, _ []*http.Request) error {
	return http.ErrUseLastResponse
}

var accountMailClient = &http.Client{Timeout: 10 * time.Second, CheckRedirect: rejectAccountMailRedirect}

func accountMailConfigured() bool {
	if accountMailProvider() == "gmail" {
		return career.AccountMailGmailConfigured()
	}
	return accountMailProvider() == "resend" && os.Getenv("RESEND_API_KEY") != "" && os.Getenv("CONTACT_FROM") != ""
}

func accountMailProvider() string {
	provider := strings.ToLower(strings.TrimSpace(os.Getenv("ACCOUNT_MAIL_PROVIDER")))
	if provider == "" {return "resend"}
	return provider
}

func sendAccountEmail(ctx context.Context, to, subject, message string) error {
	if !accountMailConfigured() {
		return errAccountMail
	}
	if accountMailProvider() == "gmail" {
		if err := career.SendAccountNotification(ctx, to, subject, message); err != nil {return errAccountMail}
		return nil
	}
	payload := map[string]any{"from": os.Getenv("CONTACT_FROM"), "to": []string{to}, "subject": subject, "text": message}
	data, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.resend.com/emails", bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+os.Getenv("RESEND_API_KEY"))
	req.Header.Set("Content-Type", "application/json")
	resp, err := accountMailClient.Do(req)
	if err != nil {
		return errAccountMail
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return errors.New("account mail provider rejected delivery")
	}
	return nil
}

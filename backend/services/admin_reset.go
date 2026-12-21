package services

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"strings"
	"time"
)

func AdminResetEmailAvailable() bool {
	return strings.EqualFold(strings.TrimSpace(os.Getenv("ADMIN_RESET_ENABLED")), "true") &&
		os.Getenv("RESEND_API_KEY") != "" && os.Getenv("CONTACT_FROM") != ""
}

// SendAdminReset is used only with the configured administrator email. It
// never accepts a destination from the public reset form.
func SendAdminReset(ctx context.Context, email, code string) error {
	if !AdminResetEmailAvailable() {
		return errors.New("admin reset email unavailable")
	}
	payload := map[string]any{
		"from": os.Getenv("CONTACT_FROM"),
		"to": []string{email},
		"subject": "ID7M password reset code",
		"text": "Your ID7M reset code is: " + code + "\n\nIt expires after 10 minutes. Do not share it. If you did not request a reset, ignore this message.",
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.resend.com/emails", bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+os.Getenv("RESEND_API_KEY"))
	client := &http.Client{Timeout: 8*time.Second, CheckRedirect: rejectResetRedirect}
	res, err := client.Do(req)
	if err != nil {
		return errors.New("admin reset email delivery failed")
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return errors.New("admin reset email rejected")
	}
	return nil
}

func rejectResetRedirect(_ *http.Request, _ []*http.Request) error {
	return http.ErrUseLastResponse
}

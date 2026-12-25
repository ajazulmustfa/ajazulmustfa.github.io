package services

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/mail"
	"os"
	"portfolio/models"
	"portfolio/repository"
	"slices"
	"strings"
	"time"
)

const MaxJDBytes = 2 * 1024 * 1024

// ValidateJD checks size and PDF signatures without parsing or executing the file.
// Signature validation is not malware scanning.
func ValidateJD(data []byte) error {
	if len(data) == 0 || len(data) > MaxJDBytes {
		return errors.New("Choose a non-empty PDF up to 2 MB")
	}
	if !bytes.HasPrefix(data, []byte("%PDF-")) || !bytes.HasSuffix(bytes.TrimSpace(data), []byte("%%EOF")) {
		return errors.New("Job description must be a PDF file")
	}
	return nil
}

func ValidateContact(req *models.ContactRequest) error {
	req.Name = strings.TrimSpace(req.Name)
	req.Email = strings.TrimSpace(req.Email)
	req.Type = strings.TrimSpace(req.Type)
	req.Message = strings.TrimSpace(req.Message)

	if req.Name == "" || len(req.Name) > 120 || strings.ContainsAny(req.Name, "\r\n") {
		return errors.New("Enter a valid name (up to 120 bytes)")
	}
	address, err := mail.ParseAddress(req.Email)
	if err != nil || address.Address != req.Email || len(req.Email) > 254 {
		return errors.New("Enter a valid email address")
	}
	if !slices.Contains(repository.ContactTypes(), req.Type) {
		return errors.New("Select a valid inquiry type")
	}
	if req.Message == "" || len(req.Message) > 5000 {
		return errors.New("Enter a message (up to 5000 bytes)")
	}
	if req.JD != nil {
		return ValidateJD(req.JD)
	}
	return nil
}

var emailClient = &http.Client{Timeout: 10 * time.Second}

func SendContact(ctx context.Context, req models.ContactRequest) error {
	key := os.Getenv("RESEND_API_KEY")
	from := os.Getenv("CONTACT_FROM")
	to := os.Getenv("CONTACT_TO")
	if key == "" || from == "" || to == "" {
		return errors.New("email configuration missing")
	}

	return sendEmail(ctx, emailClient, "https://api.resend.com/emails", key, from, to, req)
}

func sendEmail(ctx context.Context, client *http.Client, endpoint, key, from, to string, req models.ContactRequest) error {
	payload := map[string]any{
		"from": from,
		"to": []string{to},
		"reply_to": req.Email,
		"subject": "Portfolio inquiry: " + req.Type,
		"text": "Name: " + req.Name + "\nEmail: " + req.Email + "\n\n" + req.Message,
	}

	if req.JD != nil {
		if err := ValidateJD(req.JD); err != nil {
			return err
		}
		payload["attachments"] = []map[string]string{{
			"filename": "job-description.pdf",
			"content":  base64.StdEncoding.EncodeToString(req.JD),
		}}
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}

	request, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return err
	}
	request.Header.Set("Authorization", "Bearer "+key)
	request.Header.Set("Content-Type", "application/json")

	response, err := client.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()

	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return errors.New("email provider rejected request")
	}
	return nil
}

package career

import (
	"bytes"
	"context"
	"encoding/base64"
	"mime"
	"mime/multipart"
	"net/mail"
	"strings"
	"testing"
)

func TestEmailApplyInvitations(t *testing.T) {
	allow, err := emailRecipients("ashby:example=careers@example.com")
	if err != nil {
		t.Fatal(err)
	}
	job := Job{Company: "Example", Provider: "ashby", Title: "Go Engineer", ApplyURL: ashbyLink, Description: "Golang, 2 years of experience. To apply, email your CV to careers@example.com."}
	if _, address, ok := permittedEmail(job, allow); !ok || address != "careers@example.com" {
		t.Fatal("verified direct application invitation rejected")
	}
	for _, description := range []string{
		"Questions? Contact careers@example.com.",
		"To apply, email your CV to someone@example.com.",
		"To apply, email your CV to careers@example.com. Do not email applications.",
		"To apply, email your CV to careers@example.com. Include a cover letter.",
		"To apply, email your CV to careers@example.com. To apply, email your CV to other@example.com.",
	} {
		job.Description = description
		if _, _, ok := permittedEmail(job, allow); ok {
			t.Fatal("unauthorized or ambiguous email accepted", description)
		}
	}
	if _, err := emailRecipients("ashby:example=careers@example.com\nashby:example=other@example.com"); err == nil {
		t.Fatal("duplicate allowlist entry accepted")
	}
	if _, err := emailRecipients("unsupported:example=careers@example.com"); err == nil {
		t.Fatal("unsupported provider accepted")
	}
}

func TestApplicationEmailOriginalPDF(t *testing.T) {
	pdf := []byte("%PDF-1.4\noriginal fixture\n%%EOF")
	profile := ApplicantProfile{FirstName: "Test", LastName: "Applicant", Email: "test@gmail.com"}
	job := Job{Company: "Example", Title: "Go Engineer", ApplyURL: ashbyLink}
	raw, err := applicationEmail(profile.Email, "careers@example.com", profile, job, pdf, 1)
	if err != nil {
		t.Fatal(err)
	}
	message, err := mail.ReadMessage(bytes.NewReader(raw))
	if err != nil || message.Header.Get("To") != "careers@example.com" {
		t.Fatal("invalid mail headers", err)
	}
	_, params, err := mime.ParseMediaType(message.Header.Get("Content-Type"))
	if err != nil {
		t.Fatal(err)
	}
	reader := multipart.NewReader(message.Body, params["boundary"])
	body, err := reader.NextPart()
	if err != nil || !strings.HasPrefix(body.Header.Get("Content-Type"), "text/plain") {
		t.Fatal("missing application body", err)
	}
	attachment, err := reader.NextPart()
	if err != nil || attachment.FileName() != "CV.pdf" {
		t.Fatal("missing original CV", err)
	}
	var decoded bytes.Buffer
	if _, err = decoded.ReadFrom(base64.NewDecoder(base64.StdEncoding, attachment)); err != nil || !bytes.Equal(decoded.Bytes(), pdf) {
		t.Fatal("PDF changed in transit", err)
	}
}

func acceptFixtureEmail(_ context.Context, sender emailSender, recipient string, message []byte) error {
	if sender.address != "test@gmail.com" || recipient != "careers@example.com" || !bytes.Contains(message, []byte("filename=CV.pdf")) {
		return ErrInvalid
	}
	return nil
}

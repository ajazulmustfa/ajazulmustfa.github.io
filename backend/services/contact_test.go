package services

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"portfolio/models"
	"testing"
)

func TestSendEmail(t *testing.T) {
	received := make(chan map[string]any, 1)
	provider := &testEmailProvider{t: t, received: received}
	server := httptest.NewServer(provider)
	defer server.Close()

	request := models.ContactRequest{
		Name: "Jane",
		Email: "jane@example.com",
		Type: "Other",
		Message: "Hello",
	}
	err := sendEmail(context.Background(), server.Client(), server.URL, "test-key", "portfolio@example.com", "owner@example.com", request)
	if err != nil {
		t.Fatal(err)
	}
	body := <-received
	if _, exists := body["attachments"]; exists {
		t.Error("text-only email unexpectedly included an attachment")
	}
	if body["reply_to"] != request.Email || body["subject"] != "Portfolio inquiry: Other" {
		t.Errorf("unexpected email payload: %+v", body)
	}
}

func TestValidateContact(t *testing.T) {
	valid := models.ContactRequest{Name: "Jane", Email: "jane@example.com", Type: "Other", Message: "Hello"}
	if err := ValidateContact(&valid); err != nil {
		t.Fatal(err)
	}

	for _, request := range []models.ContactRequest{
		{Name: "", Email: valid.Email, Type: valid.Type, Message: valid.Message},
		{Name: "Jane\nDoe", Email: valid.Email, Type: valid.Type, Message: valid.Message},
		{Name: valid.Name, Email: "Jane <jane@example.com>", Type: valid.Type, Message: valid.Message},
		{Name: valid.Name, Email: valid.Email, Type: "", Message: valid.Message},
		{Name: valid.Name, Email: valid.Email, Type: valid.Type, Message: ""},
	} {
		if err := ValidateContact(&request); err == nil {
			t.Errorf("unexpectedly accepted %+v", request)
		}
	}
}

type testEmailProvider struct {
	t        *testing.T
	received chan map[string]any
}

func (p *testEmailProvider) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost || r.Header.Get("Authorization") != "Bearer test-key" {
		p.t.Error("invalid provider request")
	}
	var body map[string]any
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		p.t.Error(err)
	}
	p.received <- body
	w.WriteHeader(http.StatusOK)
}

func TestSendEmailWithJD(t *testing.T) {
	received := make(chan map[string]any, 1)
	server := httptest.NewServer(&testEmailProvider{t: t, received: received})
	defer server.Close()
	pdf := []byte("%PDF-1.4\nexample\n%%EOF\n")
	inquiry := models.ContactRequest{
		Name: "Jane", Email: "jane@example.com", Type: "Other", Message: "Job details", JD: pdf,
	}
	if err := ValidateContact(&inquiry); err != nil {
		t.Fatal(err)
	}
	if err := sendEmail(context.Background(), server.Client(), server.URL, "test-key", "portfolio@example.com", "owner@example.com", inquiry); err != nil {
		t.Fatal(err)
	}
	body := <-received
	attachments, ok := body["attachments"].([]any)
	if !ok || len(attachments) != 1 {
		t.Fatal("missing provider attachment")
	}
	attachment, ok := attachments[0].(map[string]any)
	if !ok || attachment["filename"] != "job-description.pdf" ||
		attachment["content"] != base64.StdEncoding.EncodeToString(pdf) ||
		body["reply_to"] != inquiry.Email {
		t.Fatal("incorrect provider attachment payload")
	}
}

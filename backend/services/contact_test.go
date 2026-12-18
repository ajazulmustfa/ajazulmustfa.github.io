package services

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"portfolio/models"
	"testing"
)

func TestSendEmail(t *testing.T) {
	received := make(chan map[string]any, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.Header.Get("Authorization") != "Bearer test-key" {
			t.Error("invalid provider request")
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		received <- body
		w.WriteHeader(http.StatusOK)
	}))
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

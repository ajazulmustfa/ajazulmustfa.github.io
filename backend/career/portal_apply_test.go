package career

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

func basicGreenhouseForm() greenhouseForm {
	required := true
	form := greenhouseForm{}
	for _, name := range []string{"first_name", "last_name", "email"} {
		form.Questions = append(form.Questions, greenhouseQuestion{Required: &required, Fields: []greenhouseField{{Name: name, Type: "input_text"}}})
	}
	form.Questions = append(form.Questions, greenhouseQuestion{Required: &required, Fields: []greenhouseField{{Name: "resume", Type: "input_file"}}})
	return form
}

func TestGreenhousePayload(t *testing.T) {
	profile := ApplicantProfile{FirstName: "Test", LastName: "Applicant", Email: "test@example.invalid"}
	pdf := []byte("%PDF-fixture")
	form := basicGreenhouseForm()
	payload, err := greenhousePayload(form, profile, pdf)
	if err != nil || payload["resume_content"] != base64.StdEncoding.EncodeToString(pdf) || payload["email"] != profile.Email {
		t.Fatal("valid form rejected")
	}
	required := true
	form.Questions = append(form.Questions, greenhouseQuestion{Required: &required, Fields: []greenhouseField{{Name: "question_123", Type: "input_text"}}})
	if _, err = greenhousePayload(form, profile, pdf); err == nil {
		t.Fatal("unknown mandatory question accepted")
	}
	form = basicGreenhouseForm()
	form.Compliance = json.RawMessage("[{}]")
	if _, err = greenhousePayload(form, profile, pdf); err == nil {
		t.Fatal("compliance question accepted")
	}
}

type greenhouseFixtureTransport struct {
	t *testing.T
}

func (f greenhouseFixtureTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	user, pass, ok := req.BasicAuth()
	if req.Method != "POST" || req.URL.String() != "https://boards-api.greenhouse.io/v1/boards/example/jobs/123" || !ok || user != "fixture-key" || pass != "" {
		f.t.Fatal("unexpected request")
	}
	var payload map[string]string
	if json.NewDecoder(req.Body).Decode(&payload) != nil || payload["email"] != "test@example.invalid" {
		f.t.Fatal("incorrect payload")
	}
	return &http.Response{StatusCode: 201, Body: io.NopCloser(strings.NewReader("{}")), Header: http.Header{}}, nil
}

func TestGreenhouseSubmit(t *testing.T) {
	client := &http.Client{Transport: greenhouseFixtureTransport{t: t}, CheckRedirect: rejectRedirect}
	endpoint := "https://boards-api.greenhouse.io/v1/boards/example/jobs/123"
	payload := map[string]string{"email": "test@example.invalid"}
	if err := submitGreenhouseWithClient(context.Background(), client, endpoint, "fixture-key", payload); err != nil {
		t.Fatal(err)
	}
	if err := submitGreenhouseWithClient(context.Background(), client, "https://example.invalid/v1/boards/example/jobs/123", "fixture-key", payload); err == nil {
		t.Fatal("untrusted host accepted")
	}
}

func TestGreenhouseAuthorization(t *testing.T) {
	t.Setenv("CAREER_GREENHOUSE_APPLICATION_KEYS", `{"example":"fixture-secret-key-123"}`)
	allow, err := portalBoards("example", greenhouseKeys())
	job := Job{Provider: "greenhouse", Company: "Example", ApplyURL: "https://job-boards.greenhouse.io/example/jobs/123"}
	_, _, ok := permittedPortal(job, allow)
	if err != nil || !ok {
		t.Fatal("authorized board rejected")
	}
	if _, err = portalBoards("other", greenhouseKeys()); err == nil {
		t.Fatal("unauthorized board accepted")
	}
}

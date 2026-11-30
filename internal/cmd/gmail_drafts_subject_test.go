package cmd

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/mail"
	"strings"
	"testing"

	"google.golang.org/api/gmail/v1"
)

func TestGmailDraftsUpdateCmd_Subject(t *testing.T) {
	for _, tt := range []struct {
		name    string
		args    []string
		subject string
	}{
		{name: "omitted", subject: "Existing subject"},
		{name: "provided", args: []string{"--subject", "Changed subject"}, subject: "Changed subject"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var posted gmail.Draft
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				switch {
				case r.URL.Path == "/gmail/v1/users/me/drafts/d1" && r.Method == http.MethodGet:
					if err := json.NewEncoder(w).Encode(gmail.Draft{Id: "d1", Message: &gmail.Message{
						Id: "m1",
						Payload: &gmail.MessagePart{Headers: []*gmail.MessagePartHeader{
							{Name: "To", Value: "keep@example.com"},
							{Name: "Subject", Value: "Existing subject"},
						}},
					}}); err != nil {
						t.Error(err)
					}
				case r.URL.Path == "/gmail/v1/users/me/drafts/d1" && r.Method == http.MethodPut:
					if err := json.NewDecoder(r.Body).Decode(&posted); err != nil {
						t.Error(err)
					}
					if err := json.NewEncoder(w).Encode(gmail.Draft{Id: "d1", Message: &gmail.Message{Id: "m2"}}); err != nil {
						t.Error(err)
					}
				default:
					http.NotFound(w, r)
				}
			}))
			defer srv.Close()

			runDraftUpdate(t, srv, append([]string{"d1", "--body", "Updated body"}, tt.args...))
			if posted.Message == nil {
				t.Fatal("no draft updated")
			}
			raw, err := base64.RawURLEncoding.DecodeString(posted.Message.Raw)
			if err != nil {
				t.Fatal(err)
			}
			message, err := mail.ReadMessage(bytes.NewReader(raw))
			if err != nil {
				t.Fatal(err)
			}
			if got := message.Header.Get("Subject"); got != tt.subject {
				t.Fatalf("subject = %q, want %q", got, tt.subject)
			}
		})
	}
}

func TestGmailDraftsUpdateCmd_DryRunKeepsSubject(t *testing.T) {
	requests := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		http.NotFound(w, r)
	}))
	defer srv.Close()

	var stdout bytes.Buffer
	ctx := withGmailTestService(newCmdRuntimeJSONOutputContext(t, &stdout, io.Discard), newGmailServiceFromServer(t, srv))
	err := runKong(t, &GmailDraftsUpdateCmd{}, []string{"d1", "--body", "Updated body"}, ctx, &RootFlags{Account: "a@b.com", DryRun: true})
	if code := ExitCode(err); code != 0 {
		t.Fatalf("dry-run failed: %v", err)
	}
	var plan struct {
		Request struct {
			KeepSubject bool `json:"subject_keep_existing"`
		} `json:"request"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &plan); err != nil {
		t.Fatal(err)
	}
	if !plan.Request.KeepSubject {
		t.Fatalf("dry-run did not preserve the subject: %s", stdout.String())
	}
	if requests != 0 {
		t.Fatalf("dry-run made %d API requests", requests)
	}
}

func TestGmailDraftsUpdateCmd_ExplicitEmptySubjectStillRejected(t *testing.T) {
	ctx := newCmdRuntimeJSONOutputContext(t, io.Discard, io.Discard)
	err := runKong(t, &GmailDraftsUpdateCmd{}, []string{"d1", "--subject", "", "--body", "Updated body"}, ctx, &RootFlags{DryRun: true})
	if err == nil || !strings.Contains(err.Error(), "required: --subject") {
		t.Fatalf("expected required subject error, got %v", err)
	}
}

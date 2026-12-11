package server

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/havce/first-blood/internal/ctfd"
	"github.com/havce/first-blood/internal/discord"
)

func makeSignature(secret string, ts int64, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(fmt.Sprintf("%d.", ts)))
	mac.Write(body)
	return fmt.Sprintf("t=%d,v1=%s", ts, hex.EncodeToString(mac.Sum(nil)))
}

func TestVerifyEndpoint(t *testing.T) {
	srv := New(Options{WebhookSecret: "secret-key"})

	req := httptest.NewRequest(http.MethodGet, "/?token=12345", nil)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("got status %d, want %d", rec.Code, http.StatusOK)
	}

	var resp map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	want := ctfd.ComputeValidationToken("secret-key", "12345")
	if resp["response"] != want {
		t.Fatalf("got %q, want %q", resp["response"], want)
	}
}

func TestVerifyEndpointMissingToken(t *testing.T) {
	srv := New(Options{WebhookSecret: "secret-key"})

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("got status %d, want %d", rec.Code, http.StatusBadRequest)
	}
}

func TestEndToEndFirstBloodNoAward(t *testing.T) {
	var awardCalled bool
	var discordCalled bool

	ctfdSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/submissions/99":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{
				"success": true,
				"data": {
					"id": 99,
					"challenge_id": 5,
					"user_id": 12,
					"team_id": 8,
					"type": "correct",
					"date": "2026-12-11T08:45:00+00:00",
					"challenge": {"id": 5, "name": "SQLi Baby", "category": "web", "value": 250},
					"user": {"id": 12, "name": "alice"},
					"team": {"id": 8, "name": "NullSec"}
				}
			}`))
		case r.URL.Path == "/api/v1/awards":
			awardCalled = true
			w.WriteHeader(http.StatusInternalServerError)
		default:
			t.Fatalf("unexpected CTFd request: %s %s", r.Method, r.URL.Path)
		}
	}))
	defer ctfdSrv.Close()

	discordSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		discordCalled = true
		w.WriteHeader(http.StatusNoContent)
	}))
	defer discordSrv.Close()

	now := time.Date(2026, 12, 11, 8, 45, 5, 0, time.UTC)
	secret := "my-webhook-secret"

	srv := New(Options{
		WebhookSecret: secret,
		WebhookMaxAge: 5 * time.Minute,
		CTFdBaseURL:   ctfdSrv.URL,
		CTFdClient:    ctfd.NewClient(ctfdSrv.URL, "admin-token", ctfdSrv.Client()),
		DiscordClient: discord.NewClient(discordSrv.URL, "First Blood", "", discordSrv.Client()),
		Now:           func() time.Time { return now },
	})

	body := []byte(`{"challenge":null,"team":null,"date":"2026-12-11T08:45:00+00:00","type":"correct","challenge_id":5,"id":99,"user":null}`)
	req := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(ctfd.HeaderEvent, "first_blood")
	req.Header.Set(ctfd.HeaderSignature, makeSignature(secret, now.Unix(), body))

	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("got status %d, body=%s", rec.Code, rec.Body.String())
	}
	if !discordCalled {
		t.Fatal("expected Discord webhook to be called")
	}
	if awardCalled {
		t.Fatal("expected CTFd /api/v1/awards NOT to be called")
	}
}

func TestWebhookInvalidSignatureRejected(t *testing.T) {
	srv := New(Options{
		WebhookSecret: "secret-key",
		WebhookMaxAge: 5 * time.Minute,
		CTFdClient:    &stubFetcher{},
		DiscordClient: &stubNotifier{},
	})

	body := []byte(`{"id":1,"type":"correct"}`)
	req := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(body))
	req.Header.Set(ctfd.HeaderSignature, "t=1700000000,v1=deadbeef")

	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("got status %d, want %d", rec.Code, http.StatusUnauthorized)
	}
}

func TestHealthEndpoints(t *testing.T) {
	srv := New(Options{WebhookSecret: "secret-key"})
	for _, path := range []string{"/healthz", "/readyz"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: got status %d, want 200", path, rec.Code)
		}
	}
}

type stubFetcher struct{}

func (s *stubFetcher) GetSubmission(context.Context, int) (*ctfd.Submission, error) {
	return &ctfd.Submission{}, nil
}

type stubNotifier struct{}

func (s *stubNotifier) SendFirstBlood(context.Context, discord.FirstBloodEvent) error {
	return nil
}

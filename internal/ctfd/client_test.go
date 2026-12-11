package ctfd

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func signPayload(secret string, ts int64, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(fmt.Sprintf("%d.", ts)))
	mac.Write(body)
	return fmt.Sprintf("t=%d,v1=%s", ts, hex.EncodeToString(mac.Sum(nil)))
}

func TestComputeValidationToken(t *testing.T) {
	secret := "my-secret"
	token := "2b00042f6"

	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(token))
	want := hex.EncodeToString(mac.Sum(nil))

	if got := ComputeValidationToken(secret, token); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestVerifySignature(t *testing.T) {
	secret := "shared-secret"
	body := []byte(`{"id":1,"challenge_id":2,"type":"correct"}`)
	now := time.Unix(1700000000, 0)

	validHeader := signPayload(secret, now.Unix(), body)
	if err := VerifySignature(secret, validHeader, body, now, 5*time.Minute); err != nil {
		t.Fatalf("expected valid signature, got error: %v", err)
	}

	if err := VerifySignature(secret, "", body, now, 5*time.Minute); err == nil {
		t.Fatal("expected error for empty header")
	}

	if err := VerifySignature(secret, "t=1700000000", body, now, 5*time.Minute); err == nil {
		t.Fatal("expected error for malformed header")
	}

	if err := VerifySignature("wrong-secret", validHeader, body, now, 5*time.Minute); err == nil {
		t.Fatal("expected error for wrong secret")
	}

	if err := VerifySignature(secret, validHeader, []byte(`{"id":2}`), now, 5*time.Minute); err == nil {
		t.Fatal("expected error for tampered body")
	}

	oldHeader := signPayload(secret, now.Add(-10*time.Minute).Unix(), body)
	if err := VerifySignature(secret, oldHeader, body, now, 5*time.Minute); err == nil {
		t.Fatal("expected error for expired signature")
	}

	if err := VerifySignature(secret, oldHeader, body, now, 0); err != nil {
		t.Fatalf("expected old signature accepted when maxAge=0, got error: %v", err)
	}
}

func TestClientGetSubmission(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Fatalf("unexpected method: %s", r.Method)
		}
		if r.URL.Path != "/api/v1/submissions/42" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Token test-token" {
			t.Fatalf("unexpected auth header: %q", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"success": true,
			"data": {
				"id": 42,
				"challenge_id": 7,
				"user_id": 10,
				"team_id": 3,
				"type": "correct",
				"date": "2026-12-11T08:00:00+00:00",
				"challenge": {"id": 7, "name": "Heap Smash", "category": "pwn", "value": 500},
				"user": {"id": 10, "name": "alice"},
				"team": {"id": 3, "name": "RedTeam"}
			}
		}`))
	}))
	defer srv.Close()

	client := NewClient(srv.URL, "test-token", srv.Client())
	sub, err := client.GetSubmission(context.Background(), 42)
	if err != nil {
		t.Fatalf("GetSubmission() error: %v", err)
	}
	if sub.Challenge == nil || sub.Challenge.Name != "Heap Smash" || sub.Challenge.Value != 500 {
		t.Fatalf("unexpected challenge: %+v", sub.Challenge)
	}
	if sub.User == nil || sub.User.Name != "alice" {
		t.Fatalf("unexpected user: %+v", sub.User)
	}
	if sub.Team == nil || sub.Team.Name != "RedTeam" {
		t.Fatalf("unexpected team: %+v", sub.Team)
	}
}

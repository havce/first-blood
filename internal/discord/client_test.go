package discord

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestSendFirstBlood(t *testing.T) {
	var received webhookPayload

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Fatalf("unexpected method: %s", r.Method)
		}
		if err := json.NewDecoder(r.Body).Decode(&received); err != nil {
			t.Fatalf("decode body: %v", err)
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	client := NewClient(srv.URL, "First Blood", "https://example.com/icon.png", srv.Client())
	err := client.SendFirstBlood(context.Background(), FirstBloodEvent{
		ChallengeName:     "Crypto 101",
		ChallengeCategory: "crypto",
		ChallengeValue:    300,
		ChallengeURL:      "https://ctf.example.com/challenges",
		TeamName:          "Hackers",
		UserName:          "bob",
		SolvedAt:          time.Date(2026, 12, 11, 8, 30, 0, 0, time.UTC),
	})
	if err != nil {
		t.Fatalf("SendFirstBlood() error: %v", err)
	}

	if received.Username != "First Blood" {
		t.Fatalf("unexpected username: %q", received.Username)
	}
	if len(received.Embeds) != 1 {
		t.Fatalf("expected 1 embed, got %d", len(received.Embeds))
	}
	emb := received.Embeds[0]
	if !strings.Contains(emb.Description, "Hackers (bob)") || !strings.Contains(emb.Description, "Crypto 101") {
		t.Fatalf("unexpected description: %q", emb.Description)
	}
	if emb.Timestamp != "2026-12-11T08:30:00Z" {
		t.Fatalf("unexpected timestamp: %q", emb.Timestamp)
	}
}

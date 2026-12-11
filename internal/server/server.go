package server

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/havce/first-blood/internal/ctfd"
	"github.com/havce/first-blood/internal/discord"
)

const maxBodyBytes = 1 << 20 // 1 MiB

type SubmissionFetcher interface {
	GetSubmission(ctx context.Context, id int) (*ctfd.Submission, error)
}

type FirstBloodNotifier interface {
	SendFirstBlood(ctx context.Context, event discord.FirstBloodEvent) error
}

type Server struct {
	webhookSecret string
	webhookMaxAge time.Duration
	ctfdBaseURL   string
	ctfdClient    SubmissionFetcher
	discordClient FirstBloodNotifier
	logger        *slog.Logger
	now           func() time.Time
	mux           *http.ServeMux
}

type Options struct {
	WebhookSecret string
	WebhookMaxAge time.Duration
	CTFdBaseURL   string
	CTFdClient    SubmissionFetcher
	DiscordClient FirstBloodNotifier
	Logger        *slog.Logger
	Now           func() time.Time
}

func New(opts Options) *Server {
	logger := opts.Logger
	if logger == nil {
		logger = slog.Default()
	}
	nowFn := opts.Now
	if nowFn == nil {
		nowFn = time.Now
	}

	s := &Server{
		webhookSecret: opts.WebhookSecret,
		webhookMaxAge: opts.WebhookMaxAge,
		ctfdBaseURL:   strings.TrimRight(opts.CTFdBaseURL, "/"),
		ctfdClient:    opts.CTFdClient,
		discordClient: opts.DiscordClient,
		logger:        logger,
		now:           nowFn,
		mux:           http.NewServeMux(),
	}

	s.mux.HandleFunc("GET /healthz", s.handleHealth)
	s.mux.HandleFunc("GET /readyz", s.handleHealth)
	s.mux.HandleFunc("GET /{$}", s.handleVerify)
	s.mux.HandleFunc("POST /{$}", s.handleWebhook)
	s.mux.HandleFunc("GET /webhook", s.handleVerify)
	s.mux.HandleFunc("POST /webhook", s.handleWebhook)

	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mux.ServeHTTP(w, r)
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleVerify(w http.ResponseWriter, r *http.Request) {
	token := r.URL.Query().Get("token")
	if token == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "missing token query parameter"})
		return
	}

	sig := ctfd.ComputeValidationToken(s.webhookSecret, token)
	s.logger.Info("validated ctfd webhook endpoint")
	writeJSON(w, http.StatusOK, map[string]string{"response": sig})
}

func (s *Server) handleWebhook(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	rawBody, err := io.ReadAll(r.Body)
	if err != nil {
		s.logger.Warn("failed to read webhook body", "error", err)
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "failed to read request body"})
		return
	}

	sigHeader := r.Header.Get(ctfd.HeaderSignature)
	if err := ctfd.VerifySignature(s.webhookSecret, sigHeader, rawBody, s.now(), s.webhookMaxAge); err != nil {
		s.logger.Warn("invalid webhook signature", "error", err)
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid signature"})
		return
	}

	var payload ctfd.Submission
	if err := json.Unmarshal(rawBody, &payload); err != nil {
		s.logger.Warn("failed to decode webhook json", "error", err)
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json payload"})
		return
	}

	eventHeader := r.Header.Get(ctfd.HeaderEvent)
	s.logger.Info("received ctfd webhook",
		"event", eventHeader,
		"submission_id", payload.ID,
		"challenge_id", payload.ChallengeID,
		"type", payload.Type,
	)

	if payload.Type != "" && payload.Type != "correct" {
		s.logger.Debug("ignoring non-correct submission", "type", payload.Type, "submission_id", payload.ID)
		writeJSON(w, http.StatusOK, map[string]string{"status": "ignored"})
		return
	}

	if payload.ID <= 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "missing submission id"})
		return
	}

	submission, err := s.ctfdClient.GetSubmission(r.Context(), payload.ID)
	if err != nil {
		s.logger.Error("failed to fetch submission from ctfd", "submission_id", payload.ID, "error", err)
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "failed to fetch submission from ctfd"})
		return
	}

	event := buildDiscordEvent(s.ctfdBaseURL, submission, payload.Date)
	if err := s.discordClient.SendFirstBlood(r.Context(), event); err != nil {
		s.logger.Error("failed to send discord webhook", "submission_id", payload.ID, "error", err)
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "failed to publish discord webhook"})
		return
	}

	s.logger.Info("published first blood to discord",
		"submission_id", payload.ID,
		"challenge", event.ChallengeName,
		"team", event.TeamName,
		"user", event.UserName,
	)

	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func buildDiscordEvent(ctfdBaseURL string, sub *ctfd.Submission, fallbackDate string) discord.FirstBloodEvent {
	event := discord.FirstBloodEvent{}
	if sub.Challenge != nil {
		event.ChallengeName = sub.Challenge.Name
		event.ChallengeCategory = sub.Challenge.Category
		event.ChallengeValue = sub.Challenge.Value
	}
	if sub.User != nil {
		event.UserName = sub.User.Name
	}
	if sub.Team != nil {
		event.TeamName = sub.Team.Name
	}
	if ctfdBaseURL != "" {
		event.ChallengeURL = ctfdBaseURL + "/challenges"
	}

	dateStr := sub.Date
	if dateStr == "" {
		dateStr = fallbackDate
	}
	if parsed, err := parseCTFdTime(dateStr); err == nil {
		event.SolvedAt = parsed
	}

	return event
}

func parseCTFdTime(raw string) (time.Time, error) {
	if raw == "" {
		return time.Time{}, io.EOF
	}
	if t, err := time.Parse(time.RFC3339Nano, raw); err == nil {
		return t, nil
	}
	return time.Parse(time.RFC3339, raw)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

package discord

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const firstBloodColor = 0xDC143C

type FirstBloodEvent struct {
	ChallengeName     string
	ChallengeCategory string
	ChallengeValue    int
	ChallengeURL      string
	UserName          string
	TeamName          string
	SolvedAt          time.Time
}

type webhookPayload struct {
	Username  string  `json:"username,omitempty"`
	AvatarURL string  `json:"avatar_url,omitempty"`
	Embeds    []embed `json:"embeds"`
}

type embed struct {
	Title       string       `json:"title"`
	Description string       `json:"description"`
	URL         string       `json:"url,omitempty"`
	Color       int          `json:"color"`
	Fields      []embedField `json:"fields,omitempty"`
	Timestamp   string       `json:"timestamp,omitempty"`
}

type embedField struct {
	Name   string `json:"name"`
	Value  string `json:"value"`
	Inline bool   `json:"inline"`
}

type Client struct {
	webhookURL string
	username   string
	avatarURL  string
	httpClient *http.Client
}

func NewClient(webhookURL, username, avatarURL string, httpClient *http.Client) *Client {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 10 * time.Second}
	}
	return &Client{
		webhookURL: webhookURL,
		username:   username,
		avatarURL:  avatarURL,
		httpClient: httpClient,
	}
}

func (c *Client) SendFirstBlood(ctx context.Context, event FirstBloodEvent) error {
	solver := formatSolver(event.TeamName, event.UserName)
	challengeName := event.ChallengeName
	if challengeName == "" {
		challengeName = "Unknown Challenge"
	}

	fields := []embedField{
		{Name: "Challenge", Value: challengeName, Inline: true},
	}
	if event.ChallengeCategory != "" {
		fields = append(fields, embedField{Name: "Category", Value: event.ChallengeCategory, Inline: true})
	}
	if event.ChallengeValue > 0 {
		fields = append(fields, embedField{Name: "Points", Value: strconv.Itoa(event.ChallengeValue), Inline: true})
	}
	if event.TeamName != "" {
		fields = append(fields, embedField{Name: "Team", Value: event.TeamName, Inline: true})
	}
	if event.UserName != "" {
		fields = append(fields, embedField{Name: "Player", Value: event.UserName, Inline: true})
	}

	ts := event.SolvedAt
	if ts.IsZero() {
		ts = time.Now().UTC()
	}

	payload := webhookPayload{
		Username:  c.username,
		AvatarURL: c.avatarURL,
		Embeds: []embed{
			{
				Title:       "🩸 First Blood!",
				Description: fmt.Sprintf("**%s** got First Blood on **%s**!", solver, challengeName),
				URL:         event.ChallengeURL,
				Color:       firstBloodColor,
				Fields:      fields,
				Timestamp:   ts.UTC().Format(time.RFC3339),
			},
		},
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("marshal discord payload: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.webhookURL, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("create discord request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("send discord webhook: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
		return fmt.Errorf("discord webhook returned status %d: %s", resp.StatusCode, strings.TrimSpace(string(respBody)))
	}

	return nil
}

func formatSolver(teamName, userName string) string {
	switch {
	case teamName != "" && userName != "":
		return fmt.Sprintf("%s (%s)", teamName, userName)
	case teamName != "":
		return teamName
	case userName != "":
		return userName
	default:
		return "Unknown"
	}
}

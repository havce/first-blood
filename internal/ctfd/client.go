package ctfd

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const (
	HeaderSignature = "CTFd-Webhook-Signature"
	HeaderEvent     = "CTFd-Webhook-Event"
)

type Challenge struct {
	ID       int    `json:"id"`
	Name     string `json:"name"`
	Category string `json:"category"`
	Value    int    `json:"value"`
}

type Account struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

type Submission struct {
	ID          int        `json:"id"`
	ChallengeID int        `json:"challenge_id"`
	UserID      int        `json:"user_id"`
	TeamID      *int       `json:"team_id"`
	Type        string     `json:"type"`
	Date        string     `json:"date"`
	Challenge   *Challenge `json:"challenge"`
	User        *Account   `json:"user"`
	Team        *Account   `json:"team"`
}

type submissionResponse struct {
	Success bool       `json:"success"`
	Data    Submission `json:"data"`
}

// ComputeValidationToken computes the hex-encoded HMAC-SHA256 hash required
// by CTFd's GET /?token=... webhook ownership validation.
func ComputeValidationToken(secret, token string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(token))
	return hex.EncodeToString(mac.Sum(nil))
}

// VerifySignature validates the CTFd-Webhook-Signature header ("t=<unix>,v1=<hex>")
// against the raw request body using constant-time HMAC-SHA256 comparison.
func VerifySignature(secret, header string, body []byte, now time.Time, maxAge time.Duration) error {
	if header == "" {
		return errors.New("missing signature header")
	}

	var tsStr, sigHex string
	for part := range strings.SplitSeq(header, ",") {
		k, v, ok := strings.Cut(strings.TrimSpace(part), "=")
		if !ok {
			continue
		}
		switch k {
		case "t":
			tsStr = v
		case "v1":
			sigHex = v
		}
	}

	if tsStr == "" || sigHex == "" {
		return errors.New("malformed signature header")
	}

	ts, err := strconv.ParseInt(tsStr, 10, 64)
	if err != nil {
		return fmt.Errorf("invalid signature timestamp: %w", err)
	}

	if maxAge > 0 {
		diff := now.Sub(time.Unix(ts, 0))
		if diff < 0 {
			diff = -diff
		}
		if diff > maxAge {
			return errors.New("signature timestamp outside allowed window")
		}
	}

	providedSig, err := hex.DecodeString(sigHex)
	if err != nil {
		return fmt.Errorf("invalid signature hex: %w", err)
	}

	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(tsStr))
	mac.Write([]byte("."))
	mac.Write(body)
	expectedSig := mac.Sum(nil)

	if !hmac.Equal(expectedSig, providedSig) {
		return errors.New("signature mismatch")
	}

	return nil
}

type Client struct {
	baseURL    string
	apiToken   string
	httpClient *http.Client
}

func NewClient(baseURL, apiToken string, httpClient *http.Client) *Client {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 10 * time.Second}
	}
	return &Client{
		baseURL:    strings.TrimRight(baseURL, "/"),
		apiToken:   apiToken,
		httpClient: httpClient,
	}
}

func (c *Client) GetSubmission(ctx context.Context, id int) (*Submission, error) {
	endpoint := fmt.Sprintf("%s/api/v1/submissions/%d", c.baseURL, id)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Authorization", "Token "+c.apiToken)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("request submission %d: %w", id, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
		return nil, fmt.Errorf("ctfd api returned status %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var parsed submissionResponse
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return nil, fmt.Errorf("decode submission response: %w", err)
	}
	if !parsed.Success {
		return nil, fmt.Errorf("ctfd api returned success=false for submission %d", id)
	}

	return &parsed.Data, nil
}

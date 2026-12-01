// Package checkr calls the Checkr API. Identity details and consent are
// collected on Checkr's hosted invitation, so this package never sends a
// Social Security number.
package checkr

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const defaultBaseURL = "https://api.checkr.com/v1"

// Client is a Checkr API client. Auth is HTTP Basic with the API key as the
// username and an empty password.
type Client struct {
	apiKey string
	base   string
	http   *http.Client
}

// APIError is a non-2xx response from Checkr.
type APIError struct {
	Status int
	Body   string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("checkr status %d", e.Status)
}

// New builds a client. baseURL empty uses the production API.
func New(apiKey, baseURL string) *Client {
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if base == "" {
		base = defaultBaseURL
	}
	return &Client{
		apiKey: apiKey,
		base:   base,
		http: &http.Client{
			Timeout: 20 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}
}

type candidateBody struct {
	FirstName    string `json:"first_name"`
	LastName     string `json:"last_name"`
	NoMiddleName bool   `json:"no_middle_name"`
	Email        string `json:"email"`
	CustomID     string `json:"custom_id,omitempty"`
}

type candidateResponse struct {
	ID string `json:"id"`
}

// CreateCandidate registers someone for a hosted invitation. Only name, email,
// and our user id are sent.
func (c *Client) CreateCandidate(ctx context.Context, first, last, email, customID string) (string, error) {
	var out candidateResponse
	err := c.do(ctx, http.MethodPost, "/candidates", candidateBody{
		FirstName: first, LastName: last, NoMiddleName: true, Email: email, CustomID: customID,
	}, &out)
	if err != nil {
		return "", err
	}
	if out.ID == "" {
		return "", fmt.Errorf("checkr candidate response has no id")
	}
	return out.ID, nil
}

// UpdateCandidate sets the email Checkr already has on file. Name fields are
// left alone: after a report exists, Checkr rejects updates to anything that
// is already filled in except email, phone, and a few account fields.
func (c *Client) UpdateCandidate(ctx context.Context, candidateID, email string) error {
	return c.do(ctx, http.MethodPost, "/candidates/"+candidateID, struct {
		Email string `json:"email"`
	}{Email: email}, nil)
}

// Invitation is the hosted apply flow the user finishes on Checkr.
type Invitation struct {
	ID        string
	URL       string
	ExpiresAt time.Time
}

type invitationBody struct {
	Package       string         `json:"package"`
	CandidateID   string         `json:"candidate_id"`
	Node          string         `json:"node,omitempty"`
	WorkLocations []workLocation `json:"work_locations"`
}

type workLocation struct {
	Country string `json:"country"`
	State   string `json:"state"`
	City    string `json:"city,omitempty"`
}

type invitationResponse struct {
	ID            string    `json:"id"`
	InvitationURL string    `json:"invitation_url"`
	ExpiresAt     time.Time `json:"expires_at"`
}

// CreateInvitation starts a background check. state is a US state code. city
// may be empty. node is the Checkr hierarchy node, or empty.
func (c *Client) CreateInvitation(ctx context.Context, candidateID, pkg, node, state, city string) (Invitation, error) {
	var out invitationResponse
	err := c.do(ctx, http.MethodPost, "/invitations", invitationBody{
		Package:     pkg,
		CandidateID: candidateID,
		Node:        node,
		WorkLocations: []workLocation{{
			Country: "US",
			State:   state,
			City:    city,
		}},
	}, &out)
	if err != nil {
		return Invitation{}, err
	}
	if out.ID == "" || out.InvitationURL == "" {
		return Invitation{}, fmt.Errorf("checkr invitation response is missing an id or url")
	}
	expires := out.ExpiresAt
	if expires.IsZero() {
		expires = time.Now().Add(7 * 24 * time.Hour)
	}
	return Invitation{ID: out.ID, URL: out.InvitationURL, ExpiresAt: expires}, nil
}

func (c *Client) do(ctx context.Context, method, path string, in, out any) error {
	var body io.Reader
	if in != nil {
		raw, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, body)
	if err != nil {
		return err
	}
	req.SetBasicAuth(c.apiKey, "")
	req.Header.Set("Accept", "application/json")
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("checkr: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return fmt.Errorf("checkr: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return &APIError{Status: resp.StatusCode, Body: string(raw)}
	}
	if out != nil && len(bytes.TrimSpace(raw)) > 0 {
		if err := json.Unmarshal(raw, out); err != nil {
			return fmt.Errorf("checkr: %w", err)
		}
	}
	return nil
}

// Package github is a deliberately read-only source integration.
package github

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type Client struct {
	base  string
	http  *http.Client
	token string
}
type Issue struct {
	Number      int             `json:"number"`
	Title       string          `json:"title"`
	State       string          `json:"state"`
	URL         string          `json:"html_url"`
	PullRequest json.RawMessage `json:"pull_request"`
}

var repoPattern = regexp.MustCompile(`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$`)

func New(token string) (*Client, error) {
	if strings.TrimSpace(token) == "" {
		return nil, errors.New("GITHUB_TOKEN is required for assigned issues")
	}
	return &Client{base: "https://api.github.com", token: token, http: &http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}, nil
}
func (c *Client) get(ctx context.Context, path string, result any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("GitHub read failed: HTTP %d (check authorization, availability, and rate limits)", resp.StatusCode)
	}
	reader := io.LimitReader(resp.Body, 5<<20)
	return json.NewDecoder(reader).Decode(result)
}

// Assigned retrieves one user-requested page with no remote mutation.
func (c *Client) Assigned(ctx context.Context, repo string, page int) ([]Issue, error) {
	if !repoPattern.MatchString(repo) || page < 1 || page > 100 {
		return nil, errors.New("invalid repository or page")
	}
	var user struct {
		Login string `json:"login"`
	}
	if err := c.get(ctx, "/user", &user); err != nil {
		return nil, err
	}
	if user.Login == "" {
		return nil, errors.New("GitHub returned no login")
	}
	q := url.Values{"assignee": {user.Login}, "state": {"open"}, "per_page": {"50"}, "page": {strconv.Itoa(page)}}
	var raw []Issue
	if err := c.get(ctx, "/repos/"+repo+"/issues?"+q.Encode(), &raw); err != nil {
		return nil, err
	}
	issues := make([]Issue, 0, len(raw))
	for _, issue := range raw {
		if len(issue.PullRequest) == 0 || string(issue.PullRequest) == "null" {
			issues = append(issues, issue)
		}
	}
	return issues, nil
}

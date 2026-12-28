package github

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/google/go-github/v94/github"
)

// Client wraps GitHub API client
type Client struct {
	client *github.Client
}

// NewClient creates a new GitHub client
// It will use GITHUB_TOKEN environment variable if available
func NewClient() (*Client, error) {
	token := os.Getenv("GITHUB_TOKEN")

	var opts []github.ClientOptionsFunc
	if token == "" {
		fmt.Fprintln(os.Stderr, "⚠️  GITHUB_TOKEN not set — using unauthenticated GitHub API (60 req/hr rate limit)")
	} else {
		opts = append(opts, github.WithAuthToken(token))
	}

	client, err := github.NewClient(opts...)
	if err != nil {
		return nil, fmt.Errorf("creating GitHub client: %w", err)
	}

	return &Client{
		client: client,
	}, nil
}

// PRInfo holds a PR's title and author login
type PRInfo struct {
	Title       string
	AuthorLogin string
}

// GetPRInfo fetches the title and author of a pull request
// repo format: "owner/name" or "org/repo"
func (c *Client) GetPRInfo(ctx context.Context, repo string, prNumber int) (*PRInfo, error) {
	parts := strings.Split(repo, "/")
	if len(parts) != 2 {
		return nil, fmt.Errorf("invalid repo format: %s (expected owner/repo)", repo)
	}

	owner := parts[0]
	repoName := parts[1]

	pr, _, err := c.client.PullRequests.Get(ctx, owner, repoName, prNumber)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch PR #%d: %w", prNumber, err)
	}

	if pr.Title == nil {
		return nil, fmt.Errorf("PR #%d has no title", prNumber)
	}

	return &PRInfo{
		Title:       *pr.Title,
		AuthorLogin: pr.GetUser().GetLogin(),
	}, nil
}

// PRCommit holds a commit SHA, message, and author details
type PRCommit struct {
	SHA         string
	Message     string
	AuthorEmail string
	AuthorName  string
}

// GetPRCommits fetches all commits for a pull request
func (c *Client) GetPRCommits(ctx context.Context, owner, repo string, prNumber int) ([]PRCommit, error) {
	var allCommits []PRCommit
	opts := &github.ListOptions{PerPage: 100}

	for {
		commits, resp, err := c.client.PullRequests.ListCommits(ctx, owner, repo, prNumber, opts)
		if err != nil {
			return nil, fmt.Errorf("failed to list commits for PR #%d: %w", prNumber, err)
		}

		for _, c := range commits {
			allCommits = append(allCommits, PRCommit{
				SHA:         c.GetSHA(),
				Message:     c.GetCommit().GetMessage(),
				AuthorEmail: c.GetCommit().GetAuthor().GetEmail(),
				AuthorName:  c.GetCommit().GetAuthor().GetName(),
			})
		}

		if resp.NextPage == 0 {
			break
		}
		opts.Page = resp.NextPage
	}

	return allCommits, nil
}

// GetPRCommitsFromEnv fetches PR commits using environment variables (REPO_OWNER, REPO_NAME, PULL_NUMBER)
func (c *Client) GetPRCommitsFromEnv(ctx context.Context) ([]PRCommit, error) {
	owner := os.Getenv("REPO_OWNER")
	repoName := os.Getenv("REPO_NAME")
	prNumberStr := os.Getenv("PULL_NUMBER")

	if owner == "" || repoName == "" || prNumberStr == "" {
		return nil, fmt.Errorf("missing required environment variables (REPO_OWNER, REPO_NAME, PULL_NUMBER)")
	}

	var prNumber int
	_, err := fmt.Sscanf(prNumberStr, "%d", &prNumber)
	if err != nil {
		return nil, fmt.Errorf("invalid PULL_NUMBER %q: %w", prNumberStr, err)
	}

	return c.GetPRCommits(ctx, owner, repoName, prNumber)
}

// GetPRInfoFromEnv fetches PR title and author using environment variables
// Uses REPO_OWNER, REPO_NAME, PULL_NUMBER from Prow
func (c *Client) GetPRInfoFromEnv(ctx context.Context) (info *PRInfo, prNumberStr string, err error) {
	owner := os.Getenv("REPO_OWNER")
	repoName := os.Getenv("REPO_NAME")
	prNumberStr = os.Getenv("PULL_NUMBER")

	if owner == "" || repoName == "" || prNumberStr == "" {
		return nil, "", fmt.Errorf("missing required environment variables (REPO_OWNER, REPO_NAME, PULL_NUMBER)")
	}

	var prNumber int
	_, err = fmt.Sscanf(prNumberStr, "%d", &prNumber)
	if err != nil {
		return nil, "", fmt.Errorf("invalid PULL_NUMBER %q: %w", prNumberStr, err)
	}

	repo := fmt.Sprintf("%s/%s", owner, repoName)
	info, err = c.GetPRInfo(ctx, repo, prNumber)
	if err != nil {
		return nil, "", fmt.Errorf("fetching PR info from env: %w", err)
	}
	return info, prNumberStr, nil
}

// Package githubsource provides the controlled public GitHub repository adapter.
package githubsource

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"platform/backend/internal/projectlib"
)

const (
	githubAPIBase  = "https://api.github.com"
	metadataLimit  = 1 << 20
	requestTimeout = 20 * time.Second
)

var (
	repositoryPart = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,99}$`)
	commitSHA      = regexp.MustCompile(`^[0-9a-fA-F]{40}$`)
	redirectHosts  = map[string]bool{"api.github.com": true, "codeload.github.com": true}
)

type Client struct{ http *http.Client }

func New(httpClient *http.Client) *Client {
	if httpClient == nil {
		httpClient = &http.Client{}
	}
	client := *httpClient
	if client.Timeout == 0 {
		client.Timeout = requestTimeout
	}
	client.CheckRedirect = func(request *http.Request, via []*http.Request) error {
		if len(via) >= 5 || request.URL.Scheme != "https" || !redirectHosts[strings.ToLower(request.URL.Hostname())] {
			return fmt.Errorf("unsafe GitHub redirect")
		}
		return nil
	}
	return &Client{http: &client}
}

func (client *Client) Fetch(ctx context.Context, sourceURL string) (projectlib.GitHubArchive, error) {
	owner, repository, canonical, err := normalizeRepositoryURL(sourceURL)
	if err != nil {
		return projectlib.GitHubArchive{}, err
	}
	base := githubAPIBase + "/repos/" + url.PathEscape(owner) + "/" + url.PathEscape(repository)
	var metadata struct {
		DefaultBranch string `json:"default_branch"`
	}
	if err := client.getJSON(ctx, base, &metadata); err != nil {
		return projectlib.GitHubArchive{}, err
	}
	metadata.DefaultBranch = strings.TrimSpace(metadata.DefaultBranch)
	if metadata.DefaultBranch == "" || len(metadata.DefaultBranch) > 255 {
		return projectlib.GitHubArchive{}, fmt.Errorf("%w: invalid default branch", projectlib.ErrSourceFailure)
	}
	var commit struct {
		SHA string `json:"sha"`
	}
	if err := client.getJSON(ctx, base+"/commits/"+url.PathEscape(metadata.DefaultBranch), &commit); err != nil {
		return projectlib.GitHubArchive{}, err
	}
	if !commitSHA.MatchString(commit.SHA) {
		return projectlib.GitHubArchive{}, fmt.Errorf("%w: invalid commit SHA", projectlib.ErrSourceFailure)
	}
	archive, err := client.getArchive(ctx, base+"/zipball/"+strings.ToLower(commit.SHA))
	if err != nil {
		return projectlib.GitHubArchive{}, err
	}
	return projectlib.GitHubArchive{
		CanonicalURL: canonical, CommitSHA: strings.ToLower(commit.SHA), ZIP: archive,
	}, nil
}

func (client *Client) getJSON(ctx context.Context, endpoint string, destination any) error {
	response, err := client.do(ctx, endpoint)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("%w: GitHub metadata status %d", projectlib.ErrSourceFailure, response.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, metadataLimit+1))
	if err != nil {
		return fmt.Errorf("%w: read GitHub metadata", projectlib.ErrSourceFailure)
	}
	if len(body) > metadataLimit || json.Unmarshal(body, destination) != nil {
		return fmt.Errorf("%w: invalid GitHub metadata", projectlib.ErrSourceFailure)
	}
	return nil
}

func (client *Client) getArchive(ctx context.Context, endpoint string) ([]byte, error) {
	response, err := client.do(ctx, endpoint)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%w: GitHub archive status %d", projectlib.ErrSourceFailure, response.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, projectlib.MaxArchiveBytes+1))
	if err != nil {
		return nil, fmt.Errorf("%w: read GitHub archive", projectlib.ErrSourceFailure)
	}
	if len(body) == 0 || len(body) > projectlib.MaxArchiveBytes {
		return nil, fmt.Errorf("%w: GitHub archive size", projectlib.ErrSourceFailure)
	}
	return body, nil
}

func (client *Client) do(ctx context.Context, endpoint string) (*http.Response, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("%w: build GitHub request", projectlib.ErrSourceFailure)
	}
	request.Header.Set("Accept", "application/vnd.github+json")
	request.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	request.Header.Set("User-Agent", "go-learning-platform")
	response, err := client.http.Do(request)
	if err != nil {
		return nil, fmt.Errorf("%w: request GitHub: %w", projectlib.ErrSourceFailure, err)
	}
	return response, nil
}

func normalizeRepositoryURL(value string) (owner, repository, canonical string, err error) {
	parsed, parseErr := url.Parse(strings.TrimSpace(value))
	if parseErr != nil || parsed.Scheme != "https" || !strings.EqualFold(parsed.Hostname(), "github.com") ||
		parsed.Port() != "" || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
		return "", "", "", projectlib.ErrInvalid
	}
	path := strings.Trim(parsed.EscapedPath(), "/")
	parts := strings.Split(path, "/")
	if len(parts) != 2 {
		return "", "", "", projectlib.ErrInvalid
	}
	owner, parseErr = url.PathUnescape(parts[0])
	if parseErr != nil {
		return "", "", "", projectlib.ErrInvalid
	}
	repository, parseErr = url.PathUnescape(parts[1])
	if parseErr != nil {
		return "", "", "", projectlib.ErrInvalid
	}
	repository = strings.TrimSuffix(repository, ".git")
	if !repositoryPart.MatchString(owner) || !repositoryPart.MatchString(repository) || strings.Contains(owner, "..") || strings.Contains(repository, "..") {
		return "", "", "", projectlib.ErrInvalid
	}
	return owner, repository, "https://github.com/" + owner + "/" + repository, nil
}

package githubsource

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"platform/backend/internal/projectlib"
)

func TestClientPinsDefaultBranchCommitAndDownloadsOnlyAllowedRedirect(t *testing.T) {
	t.Parallel()
	const sha = "0123456789abcdef0123456789abcdef01234567"
	requests := make([]string, 0, 4)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		original := request.Header.Get("X-Original-URL")
		requests = append(requests, original)
		switch {
		case strings.HasSuffix(original, "/repos/acme/course"):
			_, _ = io.WriteString(w, `{"default_branch":"main"}`)
		case strings.HasSuffix(original, "/repos/acme/course/commits/main"):
			_, _ = io.WriteString(w, `{"sha":"`+sha+`"}`)
		case strings.HasSuffix(original, "/repos/acme/course/zipball/"+sha):
			http.Redirect(w, request, "https://codeload.github.com/acme/course/zip/"+sha, http.StatusFound)
		case strings.Contains(original, "codeload.github.com/acme/course/zip/"):
			_, _ = w.Write([]byte("bounded-zip"))
		default:
			http.NotFound(w, request)
		}
	}))
	defer server.Close()

	archive, err := New(&http.Client{Transport: rewriteTransport{serverURL: server.URL}}).Fetch(t.Context(), "https://github.com/acme/course.git")
	if err != nil {
		t.Fatalf("Fetch() error = %v", err)
	}
	if archive.CanonicalURL != "https://github.com/acme/course" || archive.CommitSHA != sha || string(archive.ZIP) != "bounded-zip" {
		t.Fatalf("archive = %+v", archive)
	}
	if len(requests) != 4 {
		t.Fatalf("requests = %v", requests)
	}
}

func TestClientRejectsUserControlledDestinationsAndRedirects(t *testing.T) {
	t.Parallel()
	client := New(nil)
	for _, value := range []string{
		"http://github.com/acme/course",
		"https://user@github.com/acme/course",
		"https://github.com/acme/course/issues",
		"https://github.com/acme/course?ref=main",
		"https://github.example/acme/course",
		"https://github.com/acme/../course",
	} {
		if _, err := client.Fetch(t.Context(), value); !errors.Is(err, projectlib.ErrInvalid) {
			t.Fatalf("Fetch(%q) error = %v", value, err)
		}
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		if strings.HasSuffix(request.Header.Get("X-Original-URL"), "/repos/acme/course") {
			_, _ = io.WriteString(w, `{"default_branch":"main"}`)
			return
		}
		if strings.Contains(request.Header.Get("X-Original-URL"), "/commits/") {
			_, _ = io.WriteString(w, `{"sha":"0123456789abcdef0123456789abcdef01234567"}`)
			return
		}
		http.Redirect(w, request, "https://evil.example/archive.zip", http.StatusFound)
	}))
	defer server.Close()
	_, err := New(&http.Client{Transport: rewriteTransport{serverURL: server.URL}}).Fetch(t.Context(), "https://github.com/acme/course")
	if !errors.Is(err, projectlib.ErrSourceFailure) {
		t.Fatalf("unsafe redirect error = %v", err)
	}
}

func TestClientHonorsCancellation(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err := New(&http.Client{Transport: rewriteTransport{serverURL: "http://127.0.0.1:1"}}).Fetch(ctx, "https://github.com/acme/course")
	if !errors.Is(err, projectlib.ErrSourceFailure) || !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation error = %v", err)
	}
}

type rewriteTransport struct{ serverURL string }

func (transport rewriteTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	base, err := url.Parse(transport.serverURL)
	if err != nil {
		return nil, err
	}
	clone := request.Clone(request.Context())
	clone.Header = request.Header.Clone()
	clone.Header.Set("X-Original-URL", request.URL.String())
	clone.URL = &url.URL{Scheme: base.Scheme, Host: base.Host, Path: request.URL.Path, RawQuery: request.URL.RawQuery}
	response, err := http.DefaultTransport.RoundTrip(clone)
	if err != nil {
		return nil, fmt.Errorf("rewrite transport: %w", err)
	}
	return response, nil
}

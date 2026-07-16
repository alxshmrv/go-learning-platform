package coderunner

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"platform/backend/internal/practice"
)

func TestJudge0RunCreatesAndPollsABoundedSubmission(t *testing.T) {
	var polls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		if request.Header.Get("X-Auth-Token") != "contract-token" {
			t.Errorf("auth header = %q", request.Header.Get("X-Auth-Token"))
		}
		switch {
		case request.Method == http.MethodGet && request.URL.Path == "/system_info":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"version":"1.13.1"}`))
		case request.Method == http.MethodGet && request.URL.Path == "/languages/60":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":60,"name":"Go (1.26.5)"}`))
		case request.Method == http.MethodGet && request.URL.Path == "/workers":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`[{"queue":"1.13.1","available":1,"idle":1}]`))
		case request.Method == http.MethodPost && request.URL.Path == "/submissions":
			if request.URL.Query().Get("base64_encoded") != "true" || request.URL.Query().Get("wait") != "false" {
				t.Errorf("create query = %q", request.URL.RawQuery)
			}
			var body submissionRequest
			if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
				t.Fatalf("decode submission: %v", err)
			}
			if body.LanguageID != 60 || decodeTestBase64(t, body.SourceCode) != "package main\nfunc main() {}" || decodeTestBase64(t, body.Stdin) != "Alex" {
				t.Errorf("submission = %+v", body)
			}
			if body.EnableNetwork || body.EnablePerProcessTime || body.EnablePerProcessMemory || body.CPUTimeLimit != submissionCPUTimeLimit || body.CPUExtraTime != submissionCPUExtraTime || body.WallTimeLimit != submissionWallTimeLimit || body.MemoryLimit != submissionMemoryLimitKiB || body.StackLimit != submissionStackLimitKiB || body.MaxProcessesAndOrThreads != submissionMaxProcesses || body.MaxFileSize != submissionMaxFileSizeKiB || body.NumberOfRuns != 1 {
				t.Errorf("submission limits = %+v", body)
			}
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"token":"submission-token"}`))
		case request.Method == http.MethodGet && request.URL.Path == "/submissions/submission-token":
			if request.URL.Query().Get("base64_encoded") != "true" {
				t.Errorf("poll query = %q", request.URL.RawQuery)
			}
			w.Header().Set("Content-Type", "application/json")
			if polls.Add(1) == 1 {
				_, _ = w.Write([]byte(`{"status":{"id":2,"description":"Processing"}}`))
				return
			}
			_, _ = w.Write([]byte(`{"stdout":"aGVsbG8K","stderr":null,"compile_output":null,"message":null,"time":"0.01","memory":1024,"status":{"id":3,"description":"Accepted"}}`))
		default:
			http.NotFound(w, request)
		}
	}))
	t.Cleanup(server.Close)

	client, err := NewJudge0(Config{
		BaseURL: server.URL, AuthToken: "contract-token", LanguageID: 60, LanguageName: "Go (1.26.5)",
		Timeout: time.Second, PollInterval: time.Nanosecond, HTTPClient: server.Client(),
	})
	if err != nil {
		t.Fatalf("NewJudge0() error = %v", err)
	}
	if err := client.Ping(t.Context()); err != nil {
		t.Fatalf("Ping() error = %v", err)
	}

	result, err := client.Run(t.Context(), practice.RunRequest{Kind: practice.TaskStdout, Files: []practice.File{{Path: "main.go", Content: "package main\nfunc main() {}"}}, Stdin: "Alex"})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if result.Status != practice.RunAccepted || result.Stdout != "hello\n" || result.Description != "Accepted" || polls.Load() != 2 {
		t.Fatalf("Run() result = %+v, polls = %d", result, polls.Load())
	}
}

func TestSubmissionFilesBuildsARootOnlyArchiveWithoutDuplicatingMain(t *testing.T) {
	source, additional, err := submissionFiles([]practice.File{
		{Path: "main.go", Content: "package task\n"},
		{Path: "helper.go", Content: "package task\nconst answer = 42\n"},
		{Path: "answer_test.go", Content: "package task\n"},
	})
	if err != nil {
		t.Fatalf("submissionFiles() error = %v", err)
	}
	if source != "package task\n" || additional == "" {
		t.Fatalf("submissionFiles() source=%q additional=%q", source, additional)
	}
	archive, err := base64.StdEncoding.DecodeString(additional)
	if err != nil {
		t.Fatalf("decode archive: %v", err)
	}
	reader, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		t.Fatalf("open archive: %v", err)
	}
	contents := make(map[string]string)
	for _, file := range reader.File {
		body, openErr := file.Open()
		if openErr != nil {
			t.Fatalf("open %s: %v", file.Name, openErr)
		}
		payload, readErr := io.ReadAll(body)
		_ = body.Close()
		if readErr != nil {
			t.Fatalf("read %s: %v", file.Name, readErr)
		}
		contents[file.Name] = string(payload)
	}
	if _, exists := contents["main.go"]; exists || contents["helper.go"] == "" || contents["answer_test.go"] == "" {
		t.Fatalf("archive contents = %+v", contents)
	}
}

func TestJudge0StdoutTestComparesHiddenExpectedOutputInsideTheAdapter(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		if request.Method == http.MethodPost {
			var body submissionRequest
			if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
				t.Fatalf("decode submission: %v", err)
			}
			if decodeTestBase64(t, body.Stdin) != "hidden-input" {
				t.Fatalf("stdin = %q", decodeTestBase64(t, body.Stdin))
			}
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"token":"submission-token"}`))
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"stdout": base64.StdEncoding.EncodeToString([]byte("actual\n")),
			"status": map[string]any{"id": 3, "description": "Accepted"},
		})
	}))
	t.Cleanup(server.Close)
	client, err := NewJudge0(Config{
		BaseURL: server.URL, AuthToken: "contract-token", LanguageID: 60, LanguageName: "Go (1.26.5)",
		Timeout: time.Second, PollInterval: time.Millisecond, HTTPClient: server.Client(),
	})
	if err != nil {
		t.Fatalf("NewJudge0() error = %v", err)
	}
	result, err := client.Test(t.Context(), practice.TestRequest{
		Kind:         practice.TaskStdout,
		Files:        []practice.File{{Path: "main.go", Content: "package main\nfunc main() {}"}},
		HiddenChecks: []practice.HiddenCheck{{Kind: practice.CheckStdout, Stdin: "hidden-input", ExpectedOutput: "expected\n"}},
	})
	if err != nil || result.Status != practice.RunWrongAnswer || result.Stdout != "" {
		t.Fatalf("Test() result=%+v error=%v", result, err)
	}
}

func TestJudge0FormatUsesGoFormatWithoutExecutingCode(t *testing.T) {
	client := &Judge0{}
	files, err := client.Format(t.Context(), practice.FormatRequest{Files: []practice.File{{
		Path: "main.go", Content: "package main\nfunc main(){println(42)}\n",
	}}})
	if err != nil || files[0].Content != "package main\n\nfunc main() { println(42) }\n" {
		t.Fatalf("Format() files=%+v error=%v", files, err)
	}
	if _, err := client.Format(t.Context(), practice.FormatRequest{Files: []practice.File{{Path: "main.go", Content: "package"}}}); !errors.Is(err, practice.ErrInvalidFiles) {
		t.Fatalf("Format(invalid) error = %v", err)
	}
}

func TestJudge0RunStopsPollingWhenTheCallerCancels(t *testing.T) {
	pollObserved := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		switch {
		case request.Method == http.MethodPost:
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"token":"submission-token"}`))
		case request.Method == http.MethodGet:
			select {
			case <-pollObserved:
			default:
				close(pollObserved)
			}
			_, _ = w.Write([]byte(`{"status":{"id":1,"description":"In Queue"}}`))
		default:
			http.NotFound(w, request)
		}
	}))
	t.Cleanup(server.Close)

	client, err := NewJudge0(Config{
		BaseURL: server.URL, AuthToken: "contract-token", LanguageID: 60, LanguageName: "Go (1.26.5)",
		Timeout: 2 * time.Hour, PollInterval: time.Hour, HTTPClient: server.Client(),
	})
	if err != nil {
		t.Fatalf("NewJudge0() error = %v", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() {
		_, runErr := client.Run(ctx, practice.RunRequest{Kind: practice.TaskStdout, Files: []practice.File{{Path: "main.go", Content: "package main\nfunc main() {}"}}})
		done <- runErr
	}()

	<-pollObserved
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatalf("Run() error = %v, want context.Canceled", err)
	}
}

func TestJudge0RunCancelsAnInflightPollRequest(t *testing.T) {
	pollStarted := make(chan struct{})
	pollCanceled := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		switch request.Method {
		case http.MethodPost:
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"token":"submission-token"}`))
		case http.MethodGet:
			close(pollStarted)
			<-request.Context().Done()
			close(pollCanceled)
		default:
			http.NotFound(w, request)
		}
	}))
	t.Cleanup(server.Close)

	client, err := NewJudge0(Config{
		BaseURL: server.URL, AuthToken: "contract-token", LanguageID: 60, LanguageName: "Go (1.26.5)",
		Timeout: time.Minute, PollInterval: time.Millisecond, HTTPClient: server.Client(),
	})
	if err != nil {
		t.Fatalf("NewJudge0() error = %v", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() {
		_, runErr := client.Run(ctx, practice.RunRequest{Kind: practice.TaskStdout, Files: []practice.File{{Path: "main.go", Content: "package main\nfunc main() {}"}}})
		done <- runErr
	}()

	<-pollStarted
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatalf("Run() error = %v, want context.Canceled", err)
	}
	<-pollCanceled
}

func TestJudge0RunRejectsAggregateOutputBeyondTheAdapterLimit(t *testing.T) {
	encoded := base64.StdEncoding.EncodeToString([]byte("123456789"))
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		if request.Method == http.MethodPost {
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"token":"submission-token"}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"stdout": encoded,
			"status": map[string]any{"id": 3, "description": "Accepted"},
		})
	}))
	t.Cleanup(server.Close)

	client, err := NewJudge0(Config{
		BaseURL: server.URL, AuthToken: "contract-token", LanguageID: 60, LanguageName: "Go (1.26.5)",
		Timeout: time.Second, PollInterval: time.Millisecond, MaxOutputBytes: 8, HTTPClient: server.Client(),
	})
	if err != nil {
		t.Fatalf("NewJudge0() error = %v", err)
	}
	_, err = client.Run(t.Context(), practice.RunRequest{Kind: practice.TaskStdout, Files: []practice.File{{Path: "main.go", Content: "package main\nfunc main() {}"}}})
	if err == nil || !strings.Contains(err.Error(), "output exceeds the configured limit") {
		t.Fatalf("Run() error = %v, want output limit error", err)
	}
}

func TestJudge0PingRequiresAnExecutionWorker(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if request.URL.Path == "/system_info" {
			_, _ = w.Write([]byte(`{"version":"1.13.1"}`))
			return
		}
		if request.URL.Path == "/languages/60" {
			_, _ = w.Write([]byte(`{"id":60,"name":"Go (1.26.5)"}`))
			return
		}
		if request.URL.Path == "/workers" {
			_, _ = w.Write([]byte(`[{"queue":"1.13.1","available":0}]`))
			return
		}
		http.NotFound(w, request)
	}))
	t.Cleanup(server.Close)

	client, err := NewJudge0(Config{
		BaseURL: server.URL, AuthToken: "contract-token", LanguageID: 60, LanguageName: "Go (1.26.5)",
		Timeout: time.Second, PollInterval: time.Millisecond, HTTPClient: server.Client(),
	})
	if err != nil {
		t.Fatalf("NewJudge0() error = %v", err)
	}
	if err := client.Ping(t.Context()); err == nil {
		t.Fatal("Ping() error = nil, want unavailable worker error")
	}
}

func TestJudge0PingRejectsAStaleLanguageToolchain(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if request.URL.Path == "/system_info" {
			_, _ = w.Write([]byte(`{"version":"1.13.1"}`))
			return
		}
		if request.URL.Path == "/languages/60" {
			_, _ = w.Write([]byte(`{"id":60,"name":"Go (1.13.5)"}`))
			return
		}
		http.NotFound(w, request)
	}))
	t.Cleanup(server.Close)

	client, err := NewJudge0(Config{
		BaseURL: server.URL, AuthToken: "contract-token", LanguageID: 60, LanguageName: "Go (1.26.5)",
		Timeout: time.Second, PollInterval: time.Millisecond, HTTPClient: server.Client(),
	})
	if err != nil {
		t.Fatalf("NewJudge0() error = %v", err)
	}
	if err := client.Ping(t.Context()); err == nil || !strings.Contains(err.Error(), `got 60 "Go (1.13.5)"`) {
		t.Fatalf("Ping() error = %v, want stale language error", err)
	}
}

func TestJudge0PingTimesOutAStalledDependency(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, request *http.Request) {
		<-request.Context().Done()
	}))
	t.Cleanup(server.Close)

	client, err := NewJudge0(Config{
		BaseURL: server.URL, AuthToken: "contract-token", LanguageID: 60, LanguageName: "Go (1.26.5)",
		Timeout: 20 * time.Millisecond, PollInterval: time.Millisecond, HTTPClient: server.Client(),
	})
	if err != nil {
		t.Fatalf("NewJudge0() error = %v", err)
	}
	if err := client.Ping(t.Context()); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Ping() error = %v, want context.DeadlineExceeded", err)
	}
}

func TestNewJudge0RejectsAnOriginWithQueryOrFragment(t *testing.T) {
	for _, baseURL := range []string{"http://judge0.local?token=leak", "http://judge0.local/#fragment"} {
		_, err := NewJudge0(Config{
			BaseURL: baseURL, AuthToken: "contract-token", LanguageID: 60, LanguageName: "Go (1.26.5)",
			Timeout: time.Second, PollInterval: time.Millisecond,
		})
		if err == nil {
			t.Fatalf("NewJudge0(%q) error = nil", baseURL)
		}
	}
}

func TestNewJudge0RejectsAPollIntervalWithoutTimeToPoll(t *testing.T) {
	_, err := NewJudge0(Config{
		BaseURL: "http://judge0.local", AuthToken: "contract-token", LanguageID: 60, LanguageName: "Go (1.26.5)",
		Timeout: time.Second, PollInterval: time.Second,
	})
	if err == nil {
		t.Fatal("NewJudge0() error = nil, want invalid timing error")
	}
}

func decodeTestBase64(t *testing.T, value string) string {
	t.Helper()
	decoded, err := base64.StdEncoding.DecodeString(value)
	if err != nil {
		t.Fatalf("decode base64 %q: %v", value, err)
	}
	return string(decoded)
}

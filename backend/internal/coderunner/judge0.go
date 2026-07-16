// Package coderunner adapts the internal Judge0 HTTP API to practice-owned
// execution contracts. It never exposes Judge0 topology or tokens to callers.
package coderunner

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"go/format"
	"go/parser"
	"go/token"
	"io"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"time"

	"platform/backend/internal/practice"
)

const (
	defaultMaxResponseBytes  int64 = 512 << 10
	defaultMaxOutputBytes          = practice.MaxSpikeOutputBytes
	submissionCPUTimeLimit         = 2.0
	submissionCPUExtraTime         = 1.0
	submissionWallTimeLimit        = 5.0
	submissionMemoryLimitKiB       = 256000
	submissionStackLimitKiB        = 64000
	submissionMaxProcesses         = 64
	submissionMaxFileSizeKiB       = 64
	internalRunTestPath            = "platform_internal_run_test.go"
)

type Config struct {
	BaseURL          string
	AuthToken        string
	LanguageID       int
	LanguageName     string
	Timeout          time.Duration
	PollInterval     time.Duration
	MaxResponseBytes int64
	MaxOutputBytes   int
	HTTPClient       *http.Client
}

type Judge0 struct {
	baseURL          *url.URL
	authToken        string
	languageID       int
	languageName     string
	timeout          time.Duration
	pollInterval     time.Duration
	maxResponseBytes int64
	maxOutputBytes   int
	httpClient       *http.Client
}

type submissionRequest struct {
	SourceCode               string  `json:"source_code"`
	AdditionalFiles          string  `json:"additional_files,omitempty"`
	LanguageID               int     `json:"language_id"`
	Stdin                    string  `json:"stdin"`
	CPUTimeLimit             float64 `json:"cpu_time_limit"`
	CPUExtraTime             float64 `json:"cpu_extra_time"`
	WallTimeLimit            float64 `json:"wall_time_limit"`
	MemoryLimit              int     `json:"memory_limit"`
	StackLimit               int     `json:"stack_limit"`
	MaxProcessesAndOrThreads int     `json:"max_processes_and_or_threads"`
	EnablePerProcessTime     bool    `json:"enable_per_process_and_thread_time_limit"`
	EnablePerProcessMemory   bool    `json:"enable_per_process_and_thread_memory_limit"`
	MaxFileSize              int     `json:"max_file_size"`
	NumberOfRuns             int     `json:"number_of_runs"`
	EnableNetwork            bool    `json:"enable_network"`
}

type createSubmissionResponse struct {
	Token string `json:"token"`
}

type submissionResponse struct {
	Stdout        string `json:"stdout"`
	Stderr        string `json:"stderr"`
	CompileOutput string `json:"compile_output"`
	Message       string `json:"message"`
	Time          string `json:"time"`
	Status        struct {
		ID          int    `json:"id"`
		Description string `json:"description"`
	} `json:"status"`
}

type workerStatus struct {
	Queue     string `json:"queue"`
	Available int    `json:"available"`
}

type languageResponse struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

func NewJudge0(cfg Config) (*Judge0, error) {
	parsed, err := url.Parse(strings.TrimSpace(cfg.BaseURL))
	if err != nil || parsed.Scheme == "" || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.User != nil || (parsed.Path != "" && parsed.Path != "/") || parsed.RawQuery != "" || parsed.Fragment != "" {
		return nil, errors.New("Judge0 base URL must be an absolute HTTP(S) origin")
	}
	if strings.TrimSpace(cfg.AuthToken) == "" || cfg.LanguageID <= 0 || strings.TrimSpace(cfg.LanguageName) == "" || cfg.Timeout <= 0 || cfg.PollInterval <= 0 || cfg.PollInterval >= cfg.Timeout {
		return nil, errors.New("Judge0 token, language identity, timeout, and poll interval are required")
	}
	maxResponseBytes := cfg.MaxResponseBytes
	if maxResponseBytes <= 0 {
		maxResponseBytes = defaultMaxResponseBytes
	}
	maxOutputBytes := cfg.MaxOutputBytes
	if maxOutputBytes <= 0 {
		maxOutputBytes = defaultMaxOutputBytes
	}
	httpClient := cfg.HTTPClient
	if httpClient == nil {
		httpClient = &http.Client{}
	} else {
		copy := *httpClient
		httpClient = &copy
	}
	httpClient.CheckRedirect = func(_ *http.Request, _ []*http.Request) error {
		return errors.New("Judge0 redirects are disabled")
	}
	parsed.Path = ""
	parsed.RawQuery = ""
	parsed.Fragment = ""
	return &Judge0{
		baseURL: parsed, authToken: cfg.AuthToken, languageID: cfg.LanguageID, languageName: strings.TrimSpace(cfg.LanguageName),
		timeout: cfg.Timeout, pollInterval: cfg.PollInterval,
		maxResponseBytes: maxResponseBytes, maxOutputBytes: maxOutputBytes,
		httpClient: httpClient,
	}, nil
}

func (client *Judge0) Ping(ctx context.Context) error {
	pingCtx, cancel := context.WithTimeout(ctx, client.timeout)
	defer cancel()

	var response json.RawMessage
	if err := client.doJSON(pingCtx, http.MethodGet, "/system_info", nil, http.StatusOK, &response); err != nil {
		return fmt.Errorf("query Judge0 system info: %w", err)
	}
	var language languageResponse
	if err := client.doJSON(pingCtx, http.MethodGet, "/languages/"+strconv.Itoa(client.languageID), nil, http.StatusOK, &language); err != nil {
		return fmt.Errorf("query Judge0 language: %w", err)
	}
	if language.ID != client.languageID || language.Name != client.languageName {
		return fmt.Errorf("query Judge0 language: got %d %q, want %d %q", language.ID, language.Name, client.languageID, client.languageName)
	}
	var workers []workerStatus
	if err := client.doJSON(pingCtx, http.MethodGet, "/workers", nil, http.StatusOK, &workers); err != nil {
		return fmt.Errorf("query Judge0 workers: %w", err)
	}
	for _, worker := range workers {
		if worker.Available > 0 {
			return nil
		}
	}
	return errors.New("query Judge0 workers: no execution worker is available")
}

func (client *Judge0) Run(ctx context.Context, request practice.RunRequest) (practice.RunResult, error) {
	files := append([]practice.File(nil), request.Files...)
	if request.Kind == practice.TaskGoTest {
		packageName, err := packageName(files)
		if err != nil {
			return practice.RunResult{Status: practice.RunCompileError, Description: "Compilation Error", CompileOutput: err.Error()}, nil
		}
		files = append(files, practice.File{
			Path:    internalRunTestPath,
			Content: "package " + packageName + "\n\nimport \"testing\"\n\nfunc TestPlatformRunCompiles(t *testing.T) {}\n",
		})
	}
	return client.submit(ctx, files, request.Stdin)
}

func (client *Judge0) Test(ctx context.Context, request practice.TestRequest) (practice.RunResult, error) {
	switch request.Kind {
	case practice.TaskStdout:
		for _, check := range request.HiddenChecks {
			if check.Kind != practice.CheckStdout {
				return practice.RunResult{}, errors.New("stdout task contains an invalid hidden check")
			}
			result, err := client.submit(ctx, request.Files, check.Stdin)
			if err != nil || result.Status != practice.RunAccepted {
				return result, err
			}
			if result.Stdout != check.ExpectedOutput {
				return practice.RunResult{Status: practice.RunWrongAnswer, Description: "Wrong Answer"}, nil
			}
		}
		return practice.RunResult{Status: practice.RunAccepted, Description: "Accepted"}, nil
	case practice.TaskGoTest:
		files := append([]practice.File(nil), request.Files...)
		for _, check := range request.HiddenChecks {
			if check.Kind != practice.CheckGoTest {
				return practice.RunResult{}, errors.New("go test task contains an invalid hidden check")
			}
			files = append(files, practice.File{Path: check.Path, Content: check.Source})
		}
		return client.submit(ctx, files, "")
	default:
		return practice.RunResult{}, errors.New("unsupported practice task kind")
	}
}

func (client *Judge0) Format(_ context.Context, request practice.FormatRequest) ([]practice.File, error) {
	formatted := make([]practice.File, len(request.Files))
	for index, file := range request.Files {
		result, err := format.Source([]byte(file.Content))
		if err != nil {
			return nil, fmt.Errorf("%w: format %s", practice.ErrInvalidFiles, file.Path)
		}
		formatted[index] = practice.File{Path: file.Path, Content: string(result)}
	}
	return formatted, nil
}

func (client *Judge0) submit(ctx context.Context, files []practice.File, stdin string) (practice.RunResult, error) {
	runCtx, cancel := context.WithTimeout(ctx, client.timeout)
	defer cancel()
	source, additional, err := submissionFiles(files)
	if err != nil {
		return practice.RunResult{}, err
	}

	input := submissionRequest{
		SourceCode:               base64.StdEncoding.EncodeToString([]byte(source)),
		AdditionalFiles:          additional,
		LanguageID:               client.languageID,
		Stdin:                    base64.StdEncoding.EncodeToString([]byte(stdin)),
		CPUTimeLimit:             submissionCPUTimeLimit,
		CPUExtraTime:             submissionCPUExtraTime,
		WallTimeLimit:            submissionWallTimeLimit,
		MemoryLimit:              submissionMemoryLimitKiB,
		StackLimit:               submissionStackLimitKiB,
		MaxProcessesAndOrThreads: submissionMaxProcesses,
		EnablePerProcessTime:     false,
		EnablePerProcessMemory:   false,
		MaxFileSize:              submissionMaxFileSizeKiB,
		NumberOfRuns:             1,
		EnableNetwork:            false,
	}
	var created createSubmissionResponse
	if err := client.doJSON(runCtx, http.MethodPost, "/submissions?base64_encoded=true&wait=false", input, http.StatusCreated, &created); err != nil {
		return practice.RunResult{}, fmt.Errorf("create Judge0 submission: %w", err)
	}
	if !validToken(created.Token) {
		return practice.RunResult{}, errors.New("create Judge0 submission: invalid token")
	}

	for {
		result, pending, err := client.poll(runCtx, created.Token)
		if err != nil {
			return practice.RunResult{}, err
		}
		if !pending {
			return result, nil
		}
		if err := waitForPoll(runCtx, client.pollInterval); err != nil {
			return practice.RunResult{}, err
		}
	}
}

func submissionFiles(files []practice.File) (string, string, error) {
	if len(files) == 0 || len(files) > practice.MaxTaskFiles+practice.MaxTaskChecks+1 {
		return "", "", errors.New("invalid Judge0 file set")
	}
	seen := make(map[string]struct{}, len(files))
	mainSource := ""
	var archive bytes.Buffer
	zipWriter := zip.NewWriter(&archive)
	for _, file := range files {
		if !validSubmissionPath(file.Path) || len(file.Content) > practice.MaxHiddenChecksBytes {
			return "", "", errors.New("invalid Judge0 file")
		}
		if _, duplicate := seen[file.Path]; duplicate {
			return "", "", errors.New("duplicate Judge0 file")
		}
		seen[file.Path] = struct{}{}
		if file.Path == "main.go" {
			mainSource = file.Content
			continue
		}
		entry, err := zipWriter.Create(file.Path)
		if err != nil {
			return "", "", fmt.Errorf("create Judge0 archive entry: %w", err)
		}
		if _, err := entry.Write([]byte(file.Content)); err != nil {
			return "", "", fmt.Errorf("write Judge0 archive entry: %w", err)
		}
	}
	if mainSource == "" {
		return "", "", errors.New("Judge0 file set has no main.go")
	}
	if err := zipWriter.Close(); err != nil {
		return "", "", fmt.Errorf("close Judge0 archive: %w", err)
	}
	if len(seen) == 1 {
		return mainSource, "", nil
	}
	if archive.Len() > practice.MaxSourceBytes+practice.MaxHiddenChecksBytes {
		return "", "", errors.New("Judge0 archive exceeds the configured limit")
	}
	return mainSource, base64.StdEncoding.EncodeToString(archive.Bytes()), nil
}

func validSubmissionPath(value string) bool {
	return value != "" && len(value) <= 128 && value == path.Base(value) && path.Clean(value) == value && !strings.HasPrefix(value, ".") && strings.HasSuffix(value, ".go")
}

func packageName(files []practice.File) (string, error) {
	for _, file := range files {
		if file.Path != "main.go" {
			continue
		}
		parsed, err := parser.ParseFile(token.NewFileSet(), file.Path, file.Content, parser.PackageClauseOnly)
		if err != nil {
			return "", errors.New("main.go has an invalid package clause")
		}
		return parsed.Name.Name, nil
	}
	return "", errors.New("main.go is missing")
}

func (client *Judge0) poll(ctx context.Context, token string) (practice.RunResult, bool, error) {
	fields := "stdout,stderr,compile_output,message,status,time"
	path := "/submissions/" + url.PathEscape(token) + "?base64_encoded=true&fields=" + url.QueryEscape(fields)
	var response submissionResponse
	if err := client.doJSON(ctx, http.MethodGet, path, nil, http.StatusOK, &response); err != nil {
		return practice.RunResult{}, false, fmt.Errorf("poll Judge0 submission: %w", err)
	}
	if response.Status.ID == 1 || response.Status.ID == 2 {
		return practice.RunResult{}, true, nil
	}
	status, ok := mapStatus(response.Status.ID)
	if !ok {
		return practice.RunResult{}, false, fmt.Errorf("poll Judge0 submission: unsupported terminal status %d", response.Status.ID)
	}

	remaining := client.maxOutputBytes
	stdout, err := decodeOutput(response.Stdout, &remaining)
	if err != nil {
		return practice.RunResult{}, false, fmt.Errorf("decode Judge0 stdout: %w", err)
	}
	stderr, err := decodeOutput(response.Stderr, &remaining)
	if err != nil {
		return practice.RunResult{}, false, fmt.Errorf("decode Judge0 stderr: %w", err)
	}
	compileOutput, err := decodeOutput(response.CompileOutput, &remaining)
	if err != nil {
		return practice.RunResult{}, false, fmt.Errorf("decode Judge0 compile output: %w", err)
	}
	message, err := decodeOutput(response.Message, &remaining)
	if err != nil {
		return practice.RunResult{}, false, fmt.Errorf("decode Judge0 message: %w", err)
	}
	return practice.RunResult{
		Status: status, Description: response.Status.Description,
		Stdout: stdout, Stderr: stderr, CompileOutput: compileOutput, Message: message,
		Time: response.Time,
	}, false, nil
}

func (client *Judge0) doJSON(ctx context.Context, method, path string, input any, expectedStatus int, output any) error {
	var body io.Reader
	if input != nil {
		encoded, err := json.Marshal(input)
		if err != nil {
			return fmt.Errorf("encode request: %w", err)
		}
		body = bytes.NewReader(encoded)
	}
	request, err := http.NewRequestWithContext(ctx, method, client.baseURL.String()+path, body)
	if err != nil {
		return fmt.Errorf("create request: %w", err)
	}
	request.Header.Set("X-Auth-Token", client.authToken)
	if input != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	response, err := client.httpClient.Do(request)
	if err != nil {
		return fmt.Errorf("send request: %w", err)
	}
	defer response.Body.Close()
	limited := io.LimitReader(response.Body, client.maxResponseBytes+1)
	payload, err := io.ReadAll(limited)
	if err != nil {
		return fmt.Errorf("read response: %w", err)
	}
	if int64(len(payload)) > client.maxResponseBytes {
		return errors.New("Judge0 response is too large")
	}
	if response.StatusCode != expectedStatus {
		return fmt.Errorf("unexpected Judge0 status %d", response.StatusCode)
	}
	if err := json.Unmarshal(payload, output); err != nil {
		return fmt.Errorf("decode response: %w", err)
	}
	return nil
}

func validToken(token string) bool {
	if token == "" || len(token) > 128 {
		return false
	}
	for _, character := range token {
		if (character >= 'a' && character <= 'z') || (character >= 'A' && character <= 'Z') || (character >= '0' && character <= '9') || character == '-' || character == '_' {
			continue
		}
		return false
	}
	return true
}

func waitForPoll(ctx context.Context, interval time.Duration) error {
	timer := time.NewTimer(interval)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func decodeOutput(encoded string, remaining *int) (string, error) {
	if encoded == "" {
		return "", nil
	}
	if len(encoded) > base64.StdEncoding.EncodedLen(*remaining)+4 {
		return "", errors.New("output exceeds the configured limit")
	}
	decoded, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return "", errors.New("output is not valid base64")
	}
	if len(decoded) > *remaining {
		return "", errors.New("output exceeds the configured limit")
	}
	*remaining -= len(decoded)
	return string(decoded), nil
}

func mapStatus(statusID int) (practice.RunStatus, bool) {
	switch statusID {
	case 3:
		return practice.RunAccepted, true
	case 4:
		return practice.RunWrongAnswer, true
	case 5:
		return practice.RunTimeLimit, true
	case 6:
		return practice.RunCompileError, true
	case 7, 8, 9, 10, 11, 12, 14:
		return practice.RunRuntimeError, true
	case 13:
		return practice.RunInternalError, true
	default:
		return "", false
	}
}

var _ practice.Runner = (*Judge0)(nil)

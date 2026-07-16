package practice

import (
	"context"
	"errors"
	"fmt"
	"path"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	MaxTaskFiles         = 8
	MaxTaskChecks        = 16
	MaxTaskTitleBytes    = 200
	MaxInstructionsBytes = 16 << 10
	MaxSourceBytes       = 32 << 10
	MaxHiddenChecksBytes = 64 << 10
	MaxStdinBytes        = 8 << 10
	MaxOutputBytes       = 64 << 10

	// The spike remains available as a narrow infrastructure diagnostic while
	// real task endpoints use the same hardened runner.
	MaxSpikeSourceBytes = MaxSourceBytes
	MaxSpikeStdinBytes  = MaxStdinBytes
	MaxSpikeOutputBytes = MaxOutputBytes
)

var (
	ErrInvalidRun          = errors.New("the stdout spike program is invalid")
	ErrRunnerUnavailable   = errors.New("the code runner is unavailable")
	ErrTaskNotFound        = errors.New("practice task not found")
	ErrTaskVersionConflict = errors.New("practice task version changed")
	ErrInvalidTask         = errors.New("practice task is invalid")
	ErrInvalidFiles        = errors.New("practice files are invalid")
)

type TaskKind string

const (
	TaskStdout TaskKind = "stdout"
	TaskGoTest TaskKind = "go_test"
)

type CheckKind string

const (
	CheckStdout CheckKind = "stdout"
	CheckGoTest CheckKind = "go_test"
)

type TaskStatus string

const (
	TaskNotStarted TaskStatus = "not_started"
	TaskInProgress TaskStatus = "in_progress"
	TaskCompleted  TaskStatus = "completed"
)

type Operation string

const (
	OperationRun  Operation = "run"
	OperationTest Operation = "test"
)

type RunStatus string

const (
	RunAccepted      RunStatus = "accepted"
	RunWrongAnswer   RunStatus = "wrong_answer"
	RunTimeLimit     RunStatus = "time_limit"
	RunCompileError  RunStatus = "compile_error"
	RunRuntimeError  RunStatus = "runtime_error"
	RunInternalError RunStatus = "internal_error"
)

type File struct {
	Path    string
	Content string
}

type FileTemplate struct {
	Path     string
	Starter  string
	Solution string
}

type HiddenCheck struct {
	Kind           CheckKind
	Stdin          string
	ExpectedOutput string
	Path           string
	Source         string
}

// TaskDraft is the admin-owned working task configuration. HiddenChecks and
// Solution are deliberately absent from every student-facing HTTP DTO.
type TaskDraft struct {
	ID                   string
	Kind                 TaskKind
	Title                string
	Instructions         string
	Files                []FileTemplate
	HiddenChecks         []HiddenCheck
	PreserveSolutions    bool
	PreserveHiddenChecks bool
}

type RunRequest struct {
	Kind  TaskKind
	Files []File
	Stdin string
}

type TestRequest struct {
	Kind         TaskKind
	Files        []File
	HiddenChecks []HiddenCheck
}

type FormatRequest struct {
	Files []File
}

type RunResult struct {
	Status        RunStatus
	Description   string
	Stdout        string
	Stderr        string
	CompileOutput string
	Message       string
	Time          string
}

type Result struct {
	Operation     Operation
	Status        RunStatus
	Passed        bool
	Description   string
	Stdout        string
	Stderr        string
	CompileOutput string
	Message       string
	Time          string
}

type TaskState struct {
	Status           TaskStatus
	Attempts         int
	SolutionViewed   bool
	Completed        bool
	FirstSucceededAt time.Time
	LastSucceededAt  time.Time
	LastResult       *Result
}

type Task struct {
	ID            string
	VersionID     string
	VersionNumber int
	Kind          TaskKind
	Title         string
	Instructions  string
	Files         []File
	State         TaskState
}

// TaskRecord is a persistence-facing read model. StarterFiles are always from
// the current published version; SavedFiles are the single latest user
// snapshot and may have been written against an earlier version.
type TaskRecord struct {
	ID             string
	VersionID      string
	VersionNumber  int
	Kind           TaskKind
	Title          string
	Instructions   string
	StarterFiles   []File
	SavedFiles     []File
	SavedVersionID string
	State          TaskState
}

type Solution struct {
	VersionID string
	Files     []File
	State     TaskState
}

type Runner interface {
	Run(context.Context, RunRequest) (RunResult, error)
	Test(context.Context, TestRequest) (RunResult, error)
	Format(context.Context, FormatRequest) ([]File, error)
}

type Store interface {
	Task(context.Context, string, string) (TaskRecord, error)
	SaveFiles(context.Context, string, string, string, []File) (TaskState, error)
	HiddenChecks(context.Context, string, string) ([]HiddenCheck, error)
	SaveResult(context.Context, string, string, string, Result, bool) (TaskState, error)
	RevealSolution(context.Context, string, string, string) (Solution, error)
}

type Service struct {
	runner Runner
	store  Store
}

func NewService(runner Runner, stores ...Store) *Service {
	var store Store
	if len(stores) > 0 {
		store = stores[0]
	}
	return &Service{runner: runner, store: store}
}

func (service *Service) Task(ctx context.Context, subject, taskID string) (Task, error) {
	record, err := service.taskRecord(ctx, subject, taskID)
	if err != nil {
		return Task{}, err
	}
	return publicTask(record), nil
}

func (service *Service) Save(ctx context.Context, subject, taskID, versionID string, files []File) (TaskState, error) {
	record, normalized, err := service.validateCurrentFiles(ctx, subject, taskID, versionID, files)
	if err != nil {
		return TaskState{}, err
	}
	return service.store.SaveFiles(ctx, subject, record.ID, record.VersionID, normalized)
}

func (service *Service) RunTask(ctx context.Context, subject, taskID, versionID string, files []File, stdin string) (Result, TaskState, error) {
	if service.runner == nil {
		return Result{}, TaskState{}, ErrRunnerUnavailable
	}
	record, normalized, err := service.validateCurrentFiles(ctx, subject, taskID, versionID, files)
	if err != nil {
		return Result{}, TaskState{}, err
	}
	if len(stdin) > MaxStdinBytes || !utf8.ValidString(stdin) {
		return Result{}, TaskState{}, ErrInvalidFiles
	}
	if _, err := service.store.SaveFiles(ctx, subject, record.ID, record.VersionID, normalized); err != nil {
		return Result{}, TaskState{}, err
	}

	run, err := service.runner.Run(ctx, RunRequest{Kind: record.Kind, Files: normalized, Stdin: stdin})
	if err != nil {
		return Result{}, TaskState{}, fmt.Errorf("%w: run task: %w", ErrRunnerUnavailable, err)
	}
	result, err := publicRunResult(OperationRun, run, false)
	if err != nil {
		return Result{}, TaskState{}, err
	}
	state, err := service.store.SaveResult(ctx, subject, record.ID, record.VersionID, result, false)
	if err != nil {
		return Result{}, TaskState{}, err
	}
	return result, state, nil
}

func (service *Service) TestTask(ctx context.Context, subject, taskID, versionID string, files []File) (Result, TaskState, error) {
	if service.runner == nil {
		return Result{}, TaskState{}, ErrRunnerUnavailable
	}
	record, normalized, err := service.validateCurrentFiles(ctx, subject, taskID, versionID, files)
	if err != nil {
		return Result{}, TaskState{}, err
	}
	if _, err := service.store.SaveFiles(ctx, subject, record.ID, record.VersionID, normalized); err != nil {
		return Result{}, TaskState{}, err
	}
	checks, err := service.store.HiddenChecks(ctx, record.ID, record.VersionID)
	if err != nil {
		return Result{}, TaskState{}, err
	}
	run, err := service.runner.Test(ctx, TestRequest{Kind: record.Kind, Files: normalized, HiddenChecks: checks})
	if err != nil {
		return Result{}, TaskState{}, fmt.Errorf("%w: test task: %w", ErrRunnerUnavailable, err)
	}
	result := privateTestResult(run)
	state, err := service.store.SaveResult(ctx, subject, record.ID, record.VersionID, result, true)
	if err != nil {
		return Result{}, TaskState{}, err
	}
	return result, state, nil
}

func (service *Service) FormatTask(ctx context.Context, subject, taskID, versionID string, files []File) ([]File, TaskState, error) {
	if service.runner == nil {
		return nil, TaskState{}, ErrRunnerUnavailable
	}
	record, normalized, err := service.validateCurrentFiles(ctx, subject, taskID, versionID, files)
	if err != nil {
		return nil, TaskState{}, err
	}
	formatted, err := service.runner.Format(ctx, FormatRequest{Files: normalized})
	if err != nil {
		if errors.Is(err, ErrInvalidFiles) {
			return nil, TaskState{}, ErrInvalidFiles
		}
		return nil, TaskState{}, fmt.Errorf("%w: format task: %w", ErrRunnerUnavailable, err)
	}
	formatted, err = validateFiles(record.StarterFiles, formatted)
	if err != nil {
		return nil, TaskState{}, fmt.Errorf("%w: invalid formatter result", ErrRunnerUnavailable)
	}
	state, err := service.store.SaveFiles(ctx, subject, record.ID, record.VersionID, formatted)
	if err != nil {
		return nil, TaskState{}, err
	}
	return formatted, state, nil
}

func (service *Service) ViewSolution(ctx context.Context, subject, taskID, versionID string) (Solution, error) {
	record, err := service.taskRecord(ctx, subject, taskID)
	if err != nil {
		return Solution{}, err
	}
	if versionID == "" || versionID != record.VersionID {
		return Solution{}, ErrTaskVersionConflict
	}
	return service.store.RevealSolution(ctx, subject, record.ID, record.VersionID)
}

func (service *Service) RunSpike(ctx context.Context, source, stdin string) (RunResult, error) {
	if service.runner == nil {
		return RunResult{}, ErrRunnerUnavailable
	}
	if strings.TrimSpace(source) == "" || len(source) > MaxSpikeSourceBytes || len(stdin) > MaxSpikeStdinBytes || !utf8.ValidString(source) || !utf8.ValidString(stdin) {
		return RunResult{}, ErrInvalidRun
	}

	result, err := service.runner.Run(ctx, RunRequest{
		Kind:  TaskStdout,
		Files: []File{{Path: "main.go", Content: source}},
		Stdin: stdin,
	})
	if err != nil {
		return RunResult{}, fmt.Errorf("%w: execute stdout spike: %w", ErrRunnerUnavailable, err)
	}
	public, err := sanitizeRunResult(result)
	if err != nil {
		return RunResult{}, err
	}
	return public, nil
}

func (service *Service) taskRecord(ctx context.Context, subject, taskID string) (TaskRecord, error) {
	if service.store == nil || strings.TrimSpace(subject) == "" || strings.TrimSpace(taskID) == "" {
		return TaskRecord{}, ErrTaskNotFound
	}
	record, err := service.store.Task(ctx, subject, taskID)
	if err != nil {
		return TaskRecord{}, fmt.Errorf("load practice task: %w", err)
	}
	if err := validatePublishedRecord(record); err != nil {
		return TaskRecord{}, fmt.Errorf("load practice task: %w", err)
	}
	return record, nil
}

func (service *Service) validateCurrentFiles(ctx context.Context, subject, taskID, versionID string, files []File) (TaskRecord, []File, error) {
	record, err := service.taskRecord(ctx, subject, taskID)
	if err != nil {
		return TaskRecord{}, nil, err
	}
	if versionID == "" || versionID != record.VersionID {
		return TaskRecord{}, nil, ErrTaskVersionConflict
	}
	normalized, err := validateFiles(record.StarterFiles, files)
	if err != nil {
		return TaskRecord{}, nil, err
	}
	return record, normalized, nil
}

func publicTask(record TaskRecord) Task {
	return Task{
		ID: record.ID, VersionID: record.VersionID, VersionNumber: record.VersionNumber,
		Kind: record.Kind, Title: record.Title, Instructions: record.Instructions,
		Files: mergeSavedFiles(record.StarterFiles, record.SavedFiles), State: record.State,
	}
}

func mergeSavedFiles(starter, saved []File) []File {
	savedByPath := make(map[string]string, len(saved))
	for _, file := range saved {
		savedByPath[file.Path] = file.Content
	}
	merged := make([]File, len(starter))
	for index, file := range starter {
		merged[index] = file
		if content, exists := savedByPath[file.Path]; exists {
			merged[index].Content = content
		}
	}
	return merged
}

func validatePublishedRecord(record TaskRecord) error {
	if record.ID == "" || record.VersionID == "" || record.VersionNumber <= 0 || !validTaskKind(record.Kind) || strings.TrimSpace(record.Title) == "" || record.Instructions == "" {
		return ErrInvalidTask
	}
	_, err := validateFiles(record.StarterFiles, record.StarterFiles)
	return err
}

func validateFiles(expected, submitted []File) ([]File, error) {
	if len(expected) == 0 || len(expected) > MaxTaskFiles || len(submitted) != len(expected) {
		return nil, ErrInvalidFiles
	}
	byPath := make(map[string]string, len(submitted))
	total := 0
	for _, file := range submitted {
		if !validSourcePath(file.Path) || !utf8.ValidString(file.Content) {
			return nil, ErrInvalidFiles
		}
		if _, duplicate := byPath[file.Path]; duplicate {
			return nil, ErrInvalidFiles
		}
		total += len(file.Content)
		if total > MaxSourceBytes {
			return nil, ErrInvalidFiles
		}
		byPath[file.Path] = file.Content
	}
	normalized := make([]File, len(expected))
	for index, file := range expected {
		content, exists := byPath[file.Path]
		if !exists {
			return nil, ErrInvalidFiles
		}
		normalized[index] = File{Path: file.Path, Content: content}
	}
	return normalized, nil
}

func ValidateTaskDraft(task TaskDraft) (TaskDraft, error) {
	task.Title = strings.TrimSpace(task.Title)
	task.Instructions = strings.TrimSpace(task.Instructions)
	if !validTaskKind(task.Kind) || task.Title == "" || len(task.Title) > MaxTaskTitleBytes || task.Instructions == "" || len(task.Instructions) > MaxInstructionsBytes || !utf8.ValidString(task.Title) || !utf8.ValidString(task.Instructions) {
		return TaskDraft{}, ErrInvalidTask
	}
	if len(task.Files) == 0 || len(task.Files) > MaxTaskFiles || len(task.HiddenChecks) == 0 || len(task.HiddenChecks) > MaxTaskChecks {
		return TaskDraft{}, ErrInvalidTask
	}

	paths := make(map[string]struct{}, len(task.Files)+len(task.HiddenChecks))
	studentBytes := 0
	solutionBytes := 0
	for index := range task.Files {
		file := &task.Files[index]
		if !validSourcePath(file.Path) || !utf8.ValidString(file.Starter) || strings.TrimSpace(file.Solution) == "" || !utf8.ValidString(file.Solution) {
			return TaskDraft{}, ErrInvalidTask
		}
		if _, duplicate := paths[file.Path]; duplicate {
			return TaskDraft{}, ErrInvalidTask
		}
		paths[file.Path] = struct{}{}
		studentBytes += len(file.Starter)
		solutionBytes += len(file.Solution)
		if studentBytes > MaxSourceBytes || solutionBytes > MaxSourceBytes {
			return TaskDraft{}, ErrInvalidTask
		}
	}
	if _, exists := paths["main.go"]; !exists {
		return TaskDraft{}, ErrInvalidTask
	}

	hiddenBytes := 0
	for index := range task.HiddenChecks {
		check := &task.HiddenChecks[index]
		switch task.Kind {
		case TaskStdout:
			if check.Kind != CheckStdout || len(check.Stdin) > MaxStdinBytes || len(check.ExpectedOutput) > MaxOutputBytes || !utf8.ValidString(check.Stdin) || !utf8.ValidString(check.ExpectedOutput) || check.Path != "" || check.Source != "" {
				return TaskDraft{}, ErrInvalidTask
			}
			hiddenBytes += len(check.Stdin) + len(check.ExpectedOutput)
		case TaskGoTest:
			if check.Kind != CheckGoTest || !validHiddenTestPath(check.Path) || check.Source == "" || !utf8.ValidString(check.Source) || check.Stdin != "" || check.ExpectedOutput != "" {
				return TaskDraft{}, ErrInvalidTask
			}
			if _, duplicate := paths[check.Path]; duplicate {
				return TaskDraft{}, ErrInvalidTask
			}
			paths[check.Path] = struct{}{}
			hiddenBytes += len(check.Source)
		}
		if hiddenBytes > MaxHiddenChecksBytes {
			return TaskDraft{}, ErrInvalidTask
		}
	}
	return task, nil
}

func validTaskKind(kind TaskKind) bool {
	return kind == TaskStdout || kind == TaskGoTest
}

func validSourcePath(value string) bool {
	return value != "" && len(value) <= 128 && value == path.Base(value) && path.Clean(value) == value && !strings.HasPrefix(value, ".") && !strings.HasPrefix(value, "platform_internal_") && strings.HasSuffix(value, ".go")
}

func validHiddenTestPath(value string) bool {
	return validSourcePath(value) && strings.HasSuffix(value, "_test.go")
}

func publicRunResult(operation Operation, run RunResult, passed bool) (Result, error) {
	sanitized, err := sanitizeRunResult(run)
	if err != nil {
		return Result{}, err
	}
	return Result{
		Operation: operation, Status: sanitized.Status, Passed: passed,
		Description: sanitized.Description, Stdout: sanitized.Stdout, Stderr: sanitized.Stderr,
		CompileOutput: sanitized.CompileOutput, Message: sanitized.Message, Time: sanitized.Time,
	}, nil
}

func privateTestResult(run RunResult) Result {
	result := Result{Operation: OperationTest, Status: run.Status, Passed: run.Status == RunAccepted, Time: sanitizeTerminalText(run.Time)}
	switch run.Status {
	case RunAccepted:
		result.Description = "Проверки пройдены."
	case RunTimeLimit:
		result.Description = "Проверка превысила лимит времени."
	case RunCompileError:
		result.Description = "Код не прошёл компиляцию для проверки."
	case RunInternalError:
		result.Description = "Среда проверки временно недоступна."
	default:
		result.Description = "Есть непройденные проверки."
	}
	return result
}

func sanitizeRunResult(result RunResult) (RunResult, error) {
	result.Description = sanitizeTerminalText(result.Description)
	result.Stdout = sanitizeTerminalText(result.Stdout)
	result.Stderr = sanitizeTerminalText(result.Stderr)
	result.CompileOutput = sanitizeTerminalText(result.CompileOutput)
	result.Message = sanitizeTerminalText(result.Message)
	result.Time = sanitizeTerminalText(result.Time)
	if result.Status == RunInternalError {
		result.Description = "Execution environment error"
		result.Stdout = ""
		result.Stderr = ""
		result.CompileOutput = ""
		result.Message = ""
	}
	if len(result.Stdout)+len(result.Stderr)+len(result.CompileOutput)+len(result.Message) > MaxOutputBytes {
		return RunResult{}, fmt.Errorf("%w: runner output exceeds the task limit", ErrRunnerUnavailable)
	}
	return result, nil
}

func sanitizeTerminalText(value string) string {
	value = strings.ToValidUTF8(value, "")
	var sanitized strings.Builder
	sanitized.Grow(len(value))
	for index := 0; index < len(value); {
		current := value[index]
		if current == 0x1b {
			index++
			if index < len(value) && value[index] == '[' {
				index++
				for index < len(value) {
					terminator := value[index]
					index++
					if terminator >= 0x40 && terminator <= 0x7e {
						break
					}
				}
			} else if index < len(value) {
				index++
			}
			continue
		}
		if current == '\r' {
			if index+1 < len(value) && value[index+1] == '\n' {
				index++
			}
			sanitized.WriteByte('\n')
			index++
			continue
		}
		if (current < 0x20 && current != '\n' && current != '\t') || current == 0x7f {
			index++
			continue
		}
		sanitized.WriteByte(current)
		index++
	}
	return sanitized.String()
}

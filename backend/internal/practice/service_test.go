package practice

import (
	"context"
	"errors"
	"strings"
	"testing"
)

type runnerStub struct {
	result RunResult
	err    error
	calls  int
	tests  int
}

func (runner *runnerStub) Run(_ context.Context, _ RunRequest) (RunResult, error) {
	runner.calls++
	return runner.result, runner.err
}

func (runner *runnerStub) Test(_ context.Context, _ TestRequest) (RunResult, error) {
	runner.tests++
	return runner.result, runner.err
}

func (runner *runnerStub) Format(_ context.Context, request FormatRequest) ([]File, error) {
	return request.Files, runner.err
}

type storeStub struct {
	record         TaskRecord
	err            error
	checks         []HiddenCheck
	savedFiles     []File
	savedResult    Result
	countedAttempt bool
	state          TaskState
	solution       Solution
}

func (store *storeStub) Task(context.Context, string, string) (TaskRecord, error) {
	return store.record, store.err
}

func (store *storeStub) SaveFiles(_ context.Context, _, _, _ string, files []File) (TaskState, error) {
	store.savedFiles = append([]File(nil), files...)
	return store.state, store.err
}

func (store *storeStub) HiddenChecks(context.Context, string, string) ([]HiddenCheck, error) {
	return append([]HiddenCheck(nil), store.checks...), store.err
}

func (store *storeStub) SaveResult(_ context.Context, _, _, _ string, result Result, countAttempt bool) (TaskState, error) {
	store.savedResult = result
	store.countedAttempt = countAttempt
	return store.state, store.err
}

func (store *storeStub) RevealSolution(context.Context, string, string, string) (Solution, error) {
	return store.solution, store.err
}

func publishedTaskRecord() TaskRecord {
	return TaskRecord{
		ID: "task-1", VersionID: "task-version-2", VersionNumber: 2,
		Kind: TaskStdout, Title: "Выведите ответ", Instructions: "Напечатайте 42.",
		StarterFiles: []File{{Path: "main.go", Content: "package main\n"}, {Path: "helper.go", Content: "package main\n"}},
	}
}

func TestServiceTaskMergesOnlyPathsFromTheCurrentVersion(t *testing.T) {
	record := publishedTaskRecord()
	record.SavedVersionID = "task-version-1"
	record.SavedFiles = []File{
		{Path: "main.go", Content: "package main\nfunc main() {}\n"},
		{Path: "removed.go", Content: "must not return"},
	}
	store := &storeStub{record: record}
	service := NewService(&runnerStub{}, store)

	task, err := service.Task(t.Context(), "student-sub", "task-1")
	if err != nil {
		t.Fatalf("Task() error = %v", err)
	}
	if len(task.Files) != 2 || task.Files[0].Content != record.SavedFiles[0].Content || task.Files[1].Content != record.StarterFiles[1].Content {
		t.Fatalf("Task() files = %+v", task.Files)
	}
}

func TestServiceRejectsStaleOrStructurallyDifferentStudentFiles(t *testing.T) {
	service := NewService(&runnerStub{}, &storeStub{record: publishedTaskRecord()})
	valid := []File{{Path: "main.go", Content: "package main\n"}, {Path: "helper.go", Content: "package main\n"}}

	if _, err := service.Save(t.Context(), "student-sub", "task-1", "old-version", valid); !errors.Is(err, ErrTaskVersionConflict) {
		t.Fatalf("stale Save() error = %v", err)
	}
	if _, err := service.Save(t.Context(), "student-sub", "task-1", "task-version-2", valid[:1]); !errors.Is(err, ErrInvalidFiles) {
		t.Fatalf("partial Save() error = %v", err)
	}
	invalidPath := append([]File(nil), valid...)
	invalidPath[1].Path = "../helper.go"
	if _, err := service.Save(t.Context(), "student-sub", "task-1", "task-version-2", invalidPath); !errors.Is(err, ErrInvalidFiles) {
		t.Fatalf("unsafe-path Save() error = %v", err)
	}
}

func TestServiceTestKeepsHiddenDiagnosticsOutOfThePublicResult(t *testing.T) {
	record := publishedTaskRecord()
	store := &storeStub{
		record: record,
		checks: []HiddenCheck{{Kind: CheckStdout, Stdin: "secret input", ExpectedOutput: "secret output"}},
		state:  TaskState{Status: TaskInProgress, Attempts: 1},
	}
	runner := &runnerStub{result: RunResult{
		Status: RunWrongAnswer, Description: "hidden assertion failed", Stdout: "secret output",
		Stderr: "hidden stack", CompileOutput: "hidden source", Message: "hidden path",
	}}
	service := NewService(runner, store)
	files := []File{{Path: "main.go", Content: "package main\n"}, {Path: "helper.go", Content: "package main\n"}}

	result, _, err := service.TestTask(t.Context(), "student-sub", record.ID, record.VersionID, files)
	if err != nil {
		t.Fatalf("TestTask() error = %v", err)
	}
	if result.Description != "Есть непройденные проверки." || result.Stdout != "" || result.Stderr != "" || result.CompileOutput != "" || result.Message != "" {
		t.Fatalf("public test result leaked diagnostics: %+v", result)
	}
	if !store.countedAttempt || store.savedResult != result || runner.tests != 1 {
		t.Fatalf("store=%+v runner=%+v", store, runner)
	}
}

func TestServiceRunDoesNotCountAnAttempt(t *testing.T) {
	record := publishedTaskRecord()
	store := &storeStub{record: record, state: TaskState{Status: TaskInProgress}}
	runner := &runnerStub{result: RunResult{Status: RunAccepted, Stdout: "42\n"}}
	service := NewService(runner, store)
	files := []File{{Path: "main.go", Content: "package main\n"}, {Path: "helper.go", Content: "package main\n"}}

	result, _, err := service.RunTask(t.Context(), "student-sub", record.ID, record.VersionID, files, "")
	if err != nil || result.Stdout != "42\n" || store.countedAttempt || store.savedResult.Operation != OperationRun {
		t.Fatalf("RunTask() result=%+v store=%+v err=%v", result, store, err)
	}
}

func TestValidateTaskDraftEnforcesKindAndHiddenFileBoundaries(t *testing.T) {
	valid := TaskDraft{
		Kind: TaskGoTest, Title: "Add", Instructions: "Implement Add.",
		Files:        []FileTemplate{{Path: "main.go", Starter: "package task\n", Solution: "package task\n"}},
		HiddenChecks: []HiddenCheck{{Kind: CheckGoTest, Path: "add_test.go", Source: "package task\n"}},
	}
	if _, err := ValidateTaskDraft(valid); err != nil {
		t.Fatalf("ValidateTaskDraft(valid) error = %v", err)
	}

	tests := []struct {
		name string
		edit func(*TaskDraft)
	}{
		{name: "wrong check kind", edit: func(task *TaskDraft) { task.HiddenChecks[0].Kind = CheckStdout }},
		{name: "unsafe hidden path", edit: func(task *TaskDraft) { task.HiddenChecks[0].Path = "../add_test.go" }},
		{name: "reserved internal path", edit: func(task *TaskDraft) { task.HiddenChecks[0].Path = internalRunTestPathForTest }},
		{name: "missing main file", edit: func(task *TaskDraft) { task.Files[0].Path = "task.go" }},
		{name: "aggregate solution too large", edit: func(task *TaskDraft) {
			task.Files = []FileTemplate{
				{Path: "main.go", Starter: "package task\n", Solution: strings.Repeat("a", MaxSourceBytes/2+1)},
				{Path: "helper.go", Starter: "package task\n", Solution: strings.Repeat("b", MaxSourceBytes/2+1)},
			}
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			candidate := valid
			candidate.Files = append([]FileTemplate(nil), valid.Files...)
			candidate.HiddenChecks = append([]HiddenCheck(nil), valid.HiddenChecks...)
			test.edit(&candidate)
			if _, err := ValidateTaskDraft(candidate); !errors.Is(err, ErrInvalidTask) {
				t.Fatalf("ValidateTaskDraft() error = %v", err)
			}
		})
	}
}

const internalRunTestPathForTest = "platform_internal_run_test.go"

func TestServiceRunSpikeValidatesTheBoundedProgram(t *testing.T) {
	tests := []struct {
		name   string
		source string
		stdin  string
	}{
		{name: "blank_source", source: " \n"},
		{name: "source_too_large", source: strings.Repeat("x", MaxSpikeSourceBytes+1)},
		{name: "stdin_too_large", source: "package main\nfunc main() {}", stdin: strings.Repeat("x", MaxSpikeStdinBytes+1)},
		{name: "invalid_source_utf8", source: "package main\n// " + string([]byte{0xff})},
		{name: "invalid_stdin_utf8", source: "package main\nfunc main() {}", stdin: string([]byte{0xff})},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			runner := &runnerStub{}
			service := NewService(runner)

			_, err := service.RunSpike(t.Context(), tt.source, tt.stdin)
			if !errors.Is(err, ErrInvalidRun) {
				t.Fatalf("RunSpike() error = %v, want ErrInvalidRun", err)
			}
			if runner.calls != 0 {
				t.Fatalf("runner calls = %d, want 0", runner.calls)
			}
		})
	}
}

func TestServiceRunSpikeSanitizesRunnerOutput(t *testing.T) {
	runner := &runnerStub{result: RunResult{
		Status:        RunAccepted,
		Description:   "Accepted\x1b[31m",
		Stdout:        "hello\x1b[31m world\x00\n",
		Stderr:        "warning\x7f",
		CompileOutput: "compile\r\n",
	}}
	service := NewService(runner)

	result, err := service.RunSpike(t.Context(), "package main\nfunc main() {}", "")
	if err != nil {
		t.Fatalf("RunSpike() error = %v", err)
	}
	if result.Description != "Accepted" || result.Stdout != "hello world\n" || result.Stderr != "warning" || result.CompileOutput != "compile\n" {
		t.Fatalf("RunSpike() result = %+v", result)
	}
}

func TestServiceRunSpikePreservesRunnerFailureCause(t *testing.T) {
	cause := errors.New("judge0 unavailable")
	service := NewService(&runnerStub{err: cause})

	_, err := service.RunSpike(t.Context(), "package main\nfunc main() {}", "")
	if !errors.Is(err, ErrRunnerUnavailable) || !errors.Is(err, cause) {
		t.Fatalf("RunSpike() error = %v, want runner category and cause", err)
	}
}

func TestServiceRunSpikeDoesNotExposeInternalRunnerDiagnostics(t *testing.T) {
	service := NewService(&runnerStub{result: RunResult{
		Status: RunInternalError, Description: "Internal Error",
		Stdout: "worker topology", Stderr: "/internal/path", Message: "secret detail",
	}})

	result, err := service.RunSpike(t.Context(), "package main\nfunc main() {}", "")
	if err != nil {
		t.Fatalf("RunSpike() error = %v", err)
	}
	if result.Description != "Execution environment error" || result.Stdout != "" || result.Stderr != "" || result.CompileOutput != "" || result.Message != "" {
		t.Fatalf("RunSpike() result = %+v", result)
	}
}

func TestServiceRunSpikeRejectsAggregateOutputBeyondTheBoundary(t *testing.T) {
	service := NewService(&runnerStub{result: RunResult{
		Status: RunAccepted,
		Stdout: strings.Repeat("x", MaxSpikeOutputBytes),
		Stderr: "x",
	}})

	_, err := service.RunSpike(t.Context(), "package main\nfunc main() {}", "")
	if !errors.Is(err, ErrRunnerUnavailable) {
		t.Fatalf("RunSpike() error = %v, want ErrRunnerUnavailable", err)
	}
}

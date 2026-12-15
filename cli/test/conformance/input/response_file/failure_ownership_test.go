package conformance

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

type responseFailureChainError struct{ cause error }

func (*responseFailureChainError) Error() string   { return "host response error" }
func (e *responseFailureChainError) Unwrap() error { return e.cause }

type responseFailureBranchesErrors []error

func (responseFailureBranchesErrors) Error() string     { return "host response branches" }
func (e responseFailureBranchesErrors) Unwrap() []error { return e }

func TestEarlyInspectionOwnsDiagnosticPayloadNotDiscovery(t *testing.T) {
	t.Parallel()
	app := responseFileApp(t)
	ordinary := errors.New("ordinary loader cause")
	var long error
	long = ordinary
	for range 5000 {
		long = &responseFailureChainError{cause: long}
	}
	wide := make(responseFailureBranchesErrors, 5000)
	for index := range wide {
		wide[index] = ordinary
	}
	cycle := &responseFailureChainError{}
	cycle.cause = cycle
	// An application may return a diagnostic from a different invocation.
	// Public Diagnostics discovers it; this Inspection does not own it.
	_, prior := app.Inspect(t.Context(), cli.InspectionRequest{Args: []string{"--unknown"}})
	if prior == nil {
		t.Fatal("fixture did not produce a prior invocation failure")
	}
	for _, tc := range []struct {
		name       string
		cause      error
		truncated  bool
		discovered int
	}{
		{"short", ordinary, false, 1},
		{"deep", long, true, 1},
		{"wide", wide, true, 1},
		{"cycle", cycle, true, 1},
		{"nil tail", responseFailureBranchesErrors{ordinary, nil, nil}, false, 1},
		{"prior invocation", prior, false, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			access := cli.ResponseFileAccess{Load: func(_ context.Context, request cli.ResponseFileRequest) (cli.ResponseFile, error) {
				if request.Path == "accepted" {
					file := cli.ResponseFile{Key: "accepted", Content: []byte("--name before")}
					return file, nil
				}
				return cli.ResponseFile{}, tc.cause
			}}
			request := cli.InspectionRequest{Args: []string{"@accepted", "@bad"}, ResponseFiles: access}
			result, err := app.Inspect(t.Context(), request)
			if err == nil || result.Truncated || len(result.Diagnostics) != 1 || result.Diagnostics[0].Code != cli.DiagnosticResponseFileLoadFailure {
				t.Fatalf("inspection: truncated=%v diagnostics=%v err=%v", result.Truncated, result.Diagnostics, err)
			}
			report := cli.Diagnostics(err)
			if report.Truncated != tc.truncated || len(report.Diagnostics) != tc.discovered {
				t.Fatalf("discovery: truncated=%v diagnostics=%v", report.Truncated, report.Diagnostics)
			}
			accepted := false
			for _, source := range result.Sources {
				if source.Kind == cli.InputKindResponseFile && source.Key == "accepted" {
					accepted = true
				}
				if source.Key == "bad" {
					t.Fatal("failed response source published")
				}
			}
			if !accepted {
				t.Fatal("accepted prefix lost")
			}
		})
	}
}

func TestResponseCancellationRetainsIndependentHostOutcome(t *testing.T) {
	t.Parallel()
	definition := cli.Definition[struct{}]{
		Name:    "tool",
		Declare: func(root *cli.CommandBuilder[struct{}]) { root.Dialect.ResponseFiles(true) },
		Run:     func(context.Context, *struct{}) error { return errors.New("handler must not run") },
	}
	app := clitest.Compile(t, definition)
	caller := errors.New("caller cancellation")
	independent := errors.New("independent load failure")
	wrapped := fmt.Errorf("host cancellation detail: %w", context.Canceled)
	policy := cli.WithExitCode(context.Canceled, 37)
	for _, operation := range []string{"inspect", "run", "complete"} {
		for _, tc := range []struct {
			name    string
			failure error
			code    cli.DiagnosticCode
			retain  bool
		}{
			{"bare", context.Canceled, cli.DiagnosticResponseFileCancellation, false},
			{"authoritative", caller, cli.DiagnosticResponseFileCancellation, true},
			{"independent", independent, cli.DiagnosticResponseFileLoadFailure, true},
			{"wrapped", wrapped, cli.DiagnosticResponseFileCancellation, true},
			{"explicit", policy, cli.DiagnosticResponseFileCancellation, true},
			{"compound", errors.Join(context.Canceled, independent), cli.DiagnosticResponseFileLoadFailure, true},
			{"successful canceled", nil, cli.DiagnosticResponseFileCancellation, false},
		} {
			t.Run(operation+"/"+tc.name, func(t *testing.T) {
				t.Parallel()
				ctx, cancel := context.WithCancelCause(t.Context())
				defer cancel(nil)
				calls := 0
				access := cli.ResponseFileAccess{Load: func(context.Context, cli.ResponseFileRequest) (cli.ResponseFile, error) {
					calls++
					cancel(caller)
					file := cli.ResponseFile{Key: "rejected", Content: []byte("not admitted")}
					return file, tc.failure
				}}
				var err error
				switch operation {
				case "inspect":
					request := cli.InspectionRequest{Args: []string{"@bad"}, ResponseFiles: access}
					var result cli.Inspection
					result, err = app.Inspect(ctx, request)
					if result.Truncated {
						t.Fatal("cancellation is not analysis truncation")
					}
					for _, source := range result.Sources {
						if source.Key == "rejected" {
							t.Fatal("published rejected source")
						}
					}
				case "run":
					request := cli.RunRequest{Args: []string{"@bad"}, ResponseFiles: access}
					err = app.Run(ctx, request)
				case "complete":
					request := cli.CompletionRequest{Args: []string{"@bad", ""}, Cursor: cli.CompletionCursor{Argument: 1}, ResponseFiles: access}
					var result cli.Completion
					result, err = app.Complete(ctx, request)
					if result.Truncated || result.DiagnosticsTruncated || !result.Partial {
						t.Fatalf("completion: %+v", result)
					}
					for _, source := range result.Sources {
						if source.Key == "rejected" {
							t.Fatal("published rejected source")
						}
					}
				}
				if err == nil || calls != 1 || !errors.Is(err, caller) {
					t.Fatalf("calls=%d error=%v", calls, err)
				}
				if tc.failure != nil && errors.Is(err, tc.failure) != tc.retain {
					t.Fatalf("retained=%v want=%v", errors.Is(err, tc.failure), tc.retain)
				}
				report := cli.Diagnostics(err)
				if report.Truncated || len(report.Diagnostics) != 1 || report.Diagnostics[0].Code != tc.code {
					t.Fatalf("diagnostics=%+v", report)
				}
				if tc.retain && tc.failure != caller { //nolint:err113,errorlint // Exact caller cause is the distinct control.
					branches, ok := err.(interface{ Unwrap() []error })
					if !ok || len(branches.Unwrap()) != 2 || !errors.Is(branches.Unwrap()[0], tc.failure) || branches.Unwrap()[1] != caller { //nolint:err113,errorlint // Exact aggregate order and caller identity.
						t.Fatalf("independent cause order not retained: %T", err)
					}
				}
			})
		}
	}
}

func TestResponseLoaderCancellationDoesNotDependOnAmbientCancellation(t *testing.T) {
	t.Parallel()
	definition := cli.Definition[struct{}]{
		Name:    "tool",
		Declare: func(root *cli.CommandBuilder[struct{}]) { root.Dialect.ResponseFiles(true) },
		Run:     func(context.Context, *struct{}) error { return errors.New("handler must not run") },
	}
	app := clitest.Compile(t, definition)
	independent := errors.New("independent load failure")
	wrapped := fmt.Errorf("loader cancellation detail: %w", context.Canceled)
	exact := context.Canceled
	for range 4095 {
		exact = &responseFailureChainError{cause: exact}
	}
	beyond := &responseFailureChainError{cause: exact}
	for _, test := range []struct {
		name    string
		failure error
		code    cli.DiagnosticCode
	}{
		{"ordinary", independent, cli.DiagnosticResponseFileLoadFailure},
		{"canceled", context.Canceled, cli.DiagnosticResponseFileCancellation},
		{"deadline", context.DeadlineExceeded, cli.DiagnosticResponseFileCancellation},
		{"wrapped", wrapped, cli.DiagnosticResponseFileCancellation},
		{"last eligible", exact, cli.DiagnosticResponseFileCancellation},
		{"first excluded", beyond, cli.DiagnosticResponseFileLoadFailure},
		{"compound", errors.Join(context.Canceled, independent), cli.DiagnosticResponseFileLoadFailure},
		{"custom-is", &responseCallbackSpoofError{}, cli.DiagnosticResponseFileLoadFailure},
	} {
		for _, operation := range []string{"inspect", "run", "complete"} {
			t.Run(operation+"/"+test.name, func(t *testing.T) {
				t.Parallel()
				calls := 0
				access := cli.ResponseFileAccess{Load: func(context.Context, cli.ResponseFileRequest) (cli.ResponseFile, error) {
					calls++
					return cli.ResponseFile{}, test.failure
				}}
				var err error
				switch operation {
				case "inspect":
					var result cli.Inspection
					request := cli.InspectionRequest{Args: []string{"@bad"}, ResponseFiles: access}
					result, err = app.Inspect(t.Context(), request)
					for _, source := range result.Sources {
						if source.Key == "rejected" {
							t.Fatal("failed response source published")
						}
					}
				case "run":
					request := cli.RunRequest{Args: []string{"@bad"}, ResponseFiles: access}
					err = app.Run(t.Context(), request)
				case "complete":
					var result cli.Completion
					request := cli.CompletionRequest{
						Args:          []string{"@bad", ""},
						Cursor:        cli.CompletionCursor{Argument: 1},
						ResponseFiles: access,
					}
					result, err = app.Complete(t.Context(), request)
					for _, source := range result.Sources {
						if source.Key == "rejected" {
							t.Fatal("failed response source published")
						}
					}
				}
				if calls != 1 {
					t.Fatalf("calls=%d", calls)
				}
				report := cli.Diagnostics(err)
				if len(report.Diagnostics) != 1 || report.Diagnostics[0].Code != test.code {
					t.Fatalf("diagnostics=%+v, want %s", report.Diagnostics, test.code)
				}
				if !errors.Is(err, test.failure) {
					t.Fatalf("loader cause not retained: %v", err)
				}
			})
		}
	}
}

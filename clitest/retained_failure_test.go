package clitest_test

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

type changingFailureError struct {
	nested atomic.Pointer[error]
	calls  atomic.Int64
}

func (e *changingFailureError) Error() string { return "provider failed" }
func (e *changingFailureError) Unwrap() error {
	e.calls.Add(1)
	if p := e.nested.Load(); p != nil {
		return *p
	}
	return nil
}

func TestRetainedFailureEvidence(t *testing.T) {
	t.Parallel()
	nestedAppDefinition := cli.Definition[struct{}]{
		Name: "nested",
	}
	nestedApp := clitest.Compile(t, nestedAppDefinition)
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"--unknown"},
	}
	_, nested := nestedApp.Inspect(ctx, request)
	if nested == nil {
		t.Fatal("nested operation succeeded")
	}
	diagnostics := clitest.Diagnostics(nested)
	diagnostics.Require(t, clitest.Diagnostic(cli.DiagnosticUnknownFlag).Present())
	for _, operation := range []string{"inspection", "completion"} {
		t.Run(operation, func(t *testing.T) {
			t.Parallel()
			cause := &changingFailureError{}
			var providerCalls atomic.Int64
			definition := cli.Definition[struct{}]{
				Name: "outer",
				Declare: func(root *cli.CommandBuilder[struct{}]) {
					provideCommands := func(context.Context, *cli.CommandBatch[struct{}]) error {
						providerCalls.Add(1)
						return cause
					}
					root.Subcommands.CommandsFrom(provideCommands)
				},
			}
			app := clitest.Compile(t, definition)
			var raw error
			var require func(testing.TB, clitest.FailureExpectation)
			var readError func() error
			if operation == "inspection" {
				ctx := t.Context()
				result := clitest.Inspect(ctx, app, cli.InspectionRequest{})
				_, raw = result.Inspection()
				require = func(tb testing.TB, e clitest.FailureExpectation) { tb.Helper(); result.Require(tb, e) }
				readError = func() error {
					_, err := result.Inspection()
					return fmt.Errorf("inspection accessor: %w", err)
				}
			} else {
				ctx := t.Context()
				request := cli.CompletionRequest{
					Args: []string{""},
					Cursor: cli.CompletionCursor{
						Argument: 0,
					},
					Client: cli.CompletionClient{
						Match: cli.CompletionMatchOptions{
							Mode: cli.CompletionMatchModePrefix,
							Case: cli.CompletionCaseSensitive,
						},
					},
				}
				result := clitest.Complete(ctx, app, request)
				_, raw = result.Completion()
				require = func(tb testing.TB, e clitest.FailureExpectation) { tb.Helper(); result.Require(tb, e) }
				readError = func() error {
					_, err := result.Completion()
					return fmt.Errorf("completion accessor: %w", err)
				}
			}
			if raw == nil {
				observedCount := providerCalls.Load()
				t.Fatalf("expected one failed provider call: provider error absent; call count = %d", observedCount)
			}
			callsBeforeFailure := providerCalls.Load()
			if callsBeforeFailure != 1 {
				observedCount := providerCalls.Load()
				t.Fatalf("expected one failed provider call: call count = %d, want 1; failure observation = %d", callsBeforeFailure, observedCount)
			}

			stable := clitest.Diagnostics(raw)
			stable.Require(t, clitest.Diagnostic(cli.DiagnosticCommandProviderFailure).Present(), clitest.Diagnostic(cli.DiagnosticUnknownFlag).Absent())
			// Change the cause before the first Require, so lazy discovery cannot pass.
			cause.nested.Store(&nested)
			diagnostics := clitest.Diagnostics(raw)
			diagnostics.Require(t, clitest.Diagnostic(cli.DiagnosticUnknownFlag).Present())
			stable.Require(t, clitest.Diagnostic(cli.DiagnosticUnknownFlag).Absent())
			before := cause.calls.Load()
			expect := clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticCommandProviderFailure).Present(), clitest.Diagnostic(cli.DiagnosticUnknownFlag).Absent())
			for range 3 {
				require(t, expect)
				if !errors.Is(readError(), raw) {
					t.Fatal("accessor changed original error identity")
				}
			}
			if got := cause.calls.Load(); got != before {
				t.Errorf("Require/accessor discovered mutable error again: %d additional Unwrap calls", got-before)
			}
			if providerCalls.Load() != 1 {
				t.Fatal("provider replay")
			}
		})
	}
}

func TestSuccessfulCompletionAndReferenceExposeNoError(t *testing.T) {
	t.Parallel()
	definition := cli.Definition[struct{}]{
		Name: "tool",
	}
	app := clitest.Compile(t, definition)
	ctx := t.Context()
	request := cli.CompletionRequest{
		Args: []string{""},
		Cursor: cli.CompletionCursor{
			Argument: 0,
		},
	}
	completion := clitest.Complete(ctx, app, request)
	observedCompletion, completionErr := completion.Completion()
	if completionErr != nil {
		t.Fatal("invalid successful completion premise (check 1): completionErr is non-nil, want nil")
	}
	if observedCompletion.Truncated {
		t.Fatal("invalid successful completion premise (check 2): observedCompletion.Truncated = true, want false")
	}

	reference := clitest.Reference(app, cli.ReferenceOptions{})
	if _, err := reference.Reference(); err != nil {
		t.Fatalf("invalid successful reference premise: %v", err)
	}
}

// Reference rejects invalid projection options without structured diagnostics.
func TestReferenceUnstructuredRejectionAndSuccessControl(t *testing.T) {
	t.Parallel()
	definition := cli.Definition[struct{}]{
		Name: "tool",
	}
	app := clitest.Compile(t, definition)
	options := cli.ReferenceOptions{
		Visibility: cli.ReferenceVisibility(255),
	}
	result := clitest.Reference(app, options)
	_, err := result.Reference()
	if err == nil {
		t.Fatal("expected unstructured reference rejection: operation returned no error")
	}
	diagnostics := clitest.Diagnostics(err)
	report := diagnostics.Report()
	if len(report.Diagnostics) != 0 {
		t.Fatalf("expected unstructured reference rejection: diagnostics = %d, want 0", len(report.Diagnostics))
	}

	reference := clitest.Reference(app, cli.ReferenceOptions{})
	reference.Require(t, clitest.RootCommand().Exists())
}

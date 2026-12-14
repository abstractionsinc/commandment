package clitest_test

import (
	"context"
	"errors"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

type diagnosticDiscoveryError struct{ next error }

func (*diagnosticDiscoveryError) Error() string       { return "caller cancellation cause" }
func (cause *diagnosticDiscoveryError) Unwrap() error { return cause.next }

func TestTruncatedAndCompleteEmptyDiagnosticDiscovery(t *testing.T) {
	t.Parallel()
	definition := cli.Definition[struct{}]{
		Name: "tool",
	}
	app := clitest.Compile(t, definition)
	cause := errors.New("terminal cause")
	for range 4096 {
		cause = &diagnosticDiscoveryError{
			next: cause,
		}
	}
	testCtx := t.Context()
	ctx, cancel := context.WithCancelCause(testCtx)
	cancel(cause)
	inspection := clitest.Inspect(ctx, app, cli.InspectionRequest{})
	_, err := inspection.Inspection()
	if err != cause { //nolint:errorlint,err113 // The sole cancellation cause must retain exact identity.
		t.Fatalf("Inspection did not retain the sole cancellation cause: %T", err)
	}
	request := cli.CompletionRequest{
		Args: []string{""},
		Cursor: cli.CompletionCursor{
			Argument: 0,
		},
	}
	completion := clitest.Complete(ctx, app, request)
	partial, completionErr := completion.Completion()
	if completionErr == nil {
		t.Fatal("expected admitted partial Completion failure (check 1): completionErr is nil, want non-nil")
	}
	if !partial.Partial {
		t.Fatal("expected admitted partial Completion failure (check 2): partial.Partial = false, want true")
	}

	for _, failure := range []error{err, completionErr} {
		report := cli.Diagnostics(failure)
		if !report.Truncated {
			t.Fatal("not an empty truncated discovery (check 1): report.Truncated = false, want true")
		}
		if len(report.Diagnostics) != 0 {
			t.Fatalf("not an empty truncated discovery (check 2): len(report.Diagnostics) = %d, want %d", len(report.Diagnostics), 0)
		}
	}
	// A real structured failure establishes the contrasting proof boundary.
	requestForFixture := cli.InspectionRequest{
		Args: []string{"--unknown"},
	}
	diagnosticInspection := clitest.Inspect(testCtx, app, requestForFixture)
	diagnosticInspection.Require(t, clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticUnknownFlag).Present()))

	ordinary, cancelOrdinary := context.WithCancelCause(testCtx)
	testFailure := errors.New("ordinary caller cancellation")
	cancelOrdinary(testFailure)
	result := clitest.Inspect(ordinary, app, cli.InspectionRequest{})
	_, ordinaryErr := result.Inspection()
	report := cli.Diagnostics(ordinaryErr)
	if ordinaryErr == nil {
		t.Fatal("not a complete empty discovery (check 1): err is nil, want non-nil")
	}
	if report.Truncated {
		t.Fatal("not a complete empty discovery (check 2): report.Truncated = true, want false")
	}
	if len(report.Diagnostics) != 0 {
		t.Fatalf("not a complete empty discovery (check 3): len(report.Diagnostics) = %d, want %d", len(report.Diagnostics), 0)
	}
}

func TestDiagnosticDiscoveryOriginPresenceAndEmptyReports(t *testing.T) {
	t.Parallel()
	definition := cli.Definition[struct{}]{
		Name: "tool",
	}
	app := clitest.Compile(t, definition)
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"--unknown"},
	}
	inspection, err := app.Inspect(ctx, request)
	if err == nil {
		t.Fatal("invalid origin fixture (check 1): err is nil, want non-nil")
	}
	if len(inspection.Origins) == 0 {
		t.Fatal("invalid origin fixture (check 2): len(inspection.Origins) == 0 = true, want false")
	}

	var id cli.InputOriginID
	for origin := range inspection.Origins {
		id = origin
		break
	}
	if id == (cli.InputOriginID{}) {
		t.Fatal("missing origin identity")
	}
	full := clitest.Diagnostics(err)
	if _, found := full.Report().Origins[id]; !found {
		t.Fatal("real error report does not retain origin")
	}
	full.Require(t, clitest.InputOriginByID(id).Present())
	cause := errors.New("terminal cause")
	for range 4096 {
		cause = &diagnosticDiscoveryError{
			next: cause,
		}
	}
	truncated := clitest.Diagnostics(cause)
	failure := errors.New("complete cause")
	complete := clitest.Diagnostics(failure)
	{
		r := truncated.Report()
		if !r.Truncated {
			t.Fatal("invalid truncated report (check 1): r.Truncated = false, want true")
		}
		if len(r.Origins) != 0 {
			t.Fatalf("invalid truncated report (check 2): len(r.Origins) = %d, want %d", len(r.Origins), 0)
		}
	}

	{
		r := complete.Report()
		if r.Truncated {
			t.Fatal("invalid complete report (check 1): r.Truncated = true, want false")
		}
		if len(r.Origins) != 0 {
			t.Fatalf("invalid complete report (check 2): len(r.Origins) = %d, want %d", len(r.Origins), 0)
		}
	}
}

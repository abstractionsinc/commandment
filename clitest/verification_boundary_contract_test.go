package clitest_test

import (
	"sync"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

// An expectation is an immutable public value: callers may reuse it concurrently
// against the same captured operation result without observing private state.
func TestReusableSchemaExpectationAcrossGoroutines(t *testing.T) {
	t.Parallel()
	definition := cli.Definition[struct{}]{
		Name: "alienctl",
	}
	app := clitest.Compile(t, definition)
	proof := clitest.Schema(app)
	expectation := clitest.RootCommand().Exists()
	const readers = 32
	const repetitions = 64
	var group sync.WaitGroup
	group.Add(readers)
	for range readers {
		go func() {
			defer group.Done()
			for range repetitions {
				proof.Require(t, expectation)
			}
		}()
	}
	group.Wait()
}

// The zero value is intentionally unusable as an operation result. This is
// ordinary public Go API behavior, not a contract over a private state field.
func TestOperationResultsRejectZeroValue(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		read func()
	}{
		{
			name: "inspection",
			read: func() { var v clitest.InspectionResult; _, _ = v.Inspection() },
		},
		{
			name: "completion",
			read: func() { var v clitest.CompletionResult; _, _ = v.Completion() },
		},
		{
			name: "schema",
			read: func() { var v clitest.SchemaResult; _ = v.Schema() },
		},
		{
			name: "reference",
			read: func() { var v clitest.ReferenceResult; _, _ = v.Reference() },
		},
		{
			name: "diagnostics",
			read: func() { var v clitest.DiagnosticsResult; _ = v.Report() },
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			defer func() {
				if recover() == nil {
					t.Fatal("uninitialized public result unexpectedly accepted")
				}
			}()
			tc.read()
		})
	}
}

// Diagnostics takes the actual structured error of a public CLI operation.
// Reading a second report must not expose a mutable alias into the retained
// observation, and its diagnostic code must remain independently provable.
func TestDiagnosticsCaptureExactProducedError(t *testing.T) {
	t.Parallel()
	definition := cli.Definition[struct{}]{
		Name: "alienctl",
	}
	app := clitest.Compile(t, definition)
	request := cli.InspectionRequest{
		Args: []string{"--definitely-unrecognized"},
	}
	ctx := t.Context()
	inspection := clitest.Inspect(ctx, app, request)
	_, err := inspection.Inspection()
	if err == nil {
		t.Fatal("unknown input did not produce a Commandment error")
	}
	original := cli.Diagnostics(err)
	if len(original.Diagnostics) == 0 {
		t.Fatalf("no structured diagnostics from real error: %v", err)
	}
	proof := clitest.Diagnostics(err)
	observed := proof.Report()
	if len(observed.Diagnostics) != len(original.Diagnostics) || observed.Truncated != original.Truncated {
		t.Fatalf("captured report differs from public diagnostic report: %#v vs %#v", observed, original)
	}
	code := original.Diagnostics[0].Code
	if observed.Diagnostics[0].Code != code {
		t.Fatalf("captured code %q != emitted code %q", observed.Diagnostics[0].Code, code)
	}
	proof.Require(t, clitest.Diagnostic(code).Present())
	original.Diagnostics[0].Code = cli.DiagnosticCode("corrupted-caller-copy")
	if got := proof.Report(); got.Diagnostics[0].Code != code {
		t.Fatalf("retained error mutated by separate returned report: %#v", got)
	}
}

func TestSchemaEvaluatedRelease(t *testing.T) {
	t.Parallel()
	definition := cli.Definition[struct{}]{
		Name:    "alienctl",
		Release: cli.Release.SemVer("1.2.3"),
	}
	app := clitest.Compile(t, definition)
	proof := clitest.Schema(app)
	proof.Require(t, clitest.EvaluatedRelease("1.2.3"))
}

// FailsWith's nested expectation snapshot is verified against a real structured
// CLI failure.
func TestFailsWithSnapshotsExpectationsOnStructuredFailure(t *testing.T) {
	t.Parallel()
	definition := cli.Definition[struct{}]{
		Name: "alienctl",
	}
	app := clitest.Compile(t, definition)
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"--unrecognized"},
	}
	bad := clitest.Inspect(ctx, app, request)
	_, err := bad.Inspection()
	if err == nil {
		t.Fatal("expected real structured unknown-input failure, got (check 1): err is nil, want non-nil")
	}
	if len(cli.Diagnostics(err).Diagnostics) == 0 {
		t.Fatal("expected real structured unknown-input failure, got (check 2): len(cli.Diagnostics(err).Diagnostics) == 0 = true, want false")
	}

	nested := []clitest.DiagnosticReportExpectation{
		clitest.Diagnostic(cli.DiagnosticUnknownFlag).Present(),
	}
	snapshotted := clitest.FailsWith(nested...)
	nested[0] = clitest.Diagnostic(cli.DiagnosticInvalidDeclaration).Present()
	bad.Require(t, snapshotted)
}

// Both complete ordering and incomplete absence are measured on CLI-produced
// diagnostics. They must not be inferred from a fabricated report's Truncated
// field or a private status enum.
func TestDiagnosticExactnessAndTruncationFromEmittedInspection(t *testing.T) {
	t.Parallel()
	type config struct{ A, B bool }
	definition := cli.Definition[config]{
		Name: "alienctl",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Flags.Bool(&root.Config.A).Occurrences(cli.Count.OneOrMore()).Long("required-a")
			root.Flags.Bool(&root.Config.B).Occurrences(cli.Count.OneOrMore()).Long("required-b")
		},
	}
	app := clitest.Compile(t, definition)
	ctx := t.Context()
	complete := clitest.Inspect(ctx, app, cli.InspectionRequest{})
	observed, err := complete.Inspection()
	if err == nil {
		t.Fatal("expected at least two fully observed missing-value diagnostics (check 1): err is nil, want non-nil")
	}
	if observed.Truncated {
		t.Fatal("expected at least two fully observed missing-value diagnostics (check 2): observed.Truncated = true, want false")
	}
	if len(observed.Diagnostics) < 2 {
		t.Fatal("expected at least two fully observed missing-value diagnostics (check 3): len(observed.Diagnostics) < 2 = true, want false")
	}

	locators := make([]clitest.DiagnosticLocator, len(observed.Diagnostics))
	for i := range locators {
		locators[i] = clitest.DiagnosticAt(i)
	}
	complete.Require(t, clitest.FailsWith(clitest.DiagnosticAt(0).Present()), clitest.DiagnosticsExactly(locators...))
	firstCode := observed.Diagnostics[0].Code
	complete.Require(t, clitest.FailsWith(clitest.DiagnosticAt(0).Present()), clitest.DiagnosticAt(0).Code(firstCode))

	request := cli.InspectionRequest{
		Limits: cli.AnalysisLimits{
			Diagnostics: 1,
		},
	}
	limited := clitest.Inspect(ctx, app, request)
	partial, limitedErr := limited.Inspection()
	if limitedErr == nil {
		t.Fatal("expected genuinely truncated CLI-produced diagnostics (check 1): limitedErr is nil, want non-nil")
	}
	if !partial.Truncated {
		t.Fatal("expected genuinely truncated CLI-produced diagnostics (check 2): partial.Truncated = false, want true")
	}
	if len(partial.Diagnostics) == 0 {
		t.Fatal("expected genuinely truncated CLI-produced diagnostics (check 3): len(partial.Diagnostics) == 0 = true, want false")
	}

	limited.Require(t, clitest.FailsWith(clitest.DiagnosticAt(0).Present()), clitest.DiagnosticAt(0).Code(partial.Diagnostics[0].Code))
	root := clitest.RootCommand()
	if len(partial.Commands[partial.Selection.Command.Root].Rules) != 0 {
		t.Fatalf("invalid missing-rule premise (check 1): len(partial.Commands[partial.Selection.Command.Root].Rules) = %d, want %d", len(partial.Commands[partial.Selection.Command.Root].Rules), 0)
	}
	if len(observed.Commands[observed.Selection.Command.Root].Rules) != 0 {
		t.Fatalf("invalid missing-rule premise (check 2): len(observed.Commands[observed.Selection.Command.Root].Rules) = %d, want %d", len(observed.Commands[observed.Selection.Command.Root].Rules), 0)
	}

	complete.Require(t, clitest.FailsWith(clitest.DiagnosticAt(0).Present()), root.Rule("missing").DoesNotExist(), root.Advisory("missing").DoesNotExist())
	if len(partial.Commands[partial.Selection.Command.Root].Examples) != 0 {
		t.Fatal("unexpected presented examples")
	}
	limited.Require(t, clitest.FailsWith(clitest.DiagnosticAt(0).Present()), root.PresentedExamplesExactly(), root.Rule("missing").DoesNotExist(), root.Advisory("missing").DoesNotExist())
}

func TestCompleteDiagnosticsAndCompletionAreNotTruncated(t *testing.T) {
	t.Parallel()
	definition := cli.Definition[struct{}]{
		Name: "alienctl",
	}
	app := clitest.Compile(t, definition)
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"--missing"},
	}
	inspection := clitest.Inspect(ctx, app, request)
	_, err := inspection.Inspection()
	if err == nil {
		t.Fatal("expected real unknown-flag failure")
	}
	diagnostics := clitest.Diagnostics(err)
	diagnostics.Require(t, clitest.Diagnostic(cli.DiagnosticUnknownFlag).Present())
	completionRequest := cli.CompletionRequest{
		Args: []string{""},
		Cursor: cli.CompletionCursor{
			Argument: 0,
		},
	}
	completion := clitest.Complete(ctx, app, completionRequest)
	observedCompletion, completionErr := completion.Completion()
	if completionErr != nil {
		t.Fatal("expected nontruncated public Completion (check 1): completionErr is non-nil, want nil")
	}
	if observedCompletion.Truncated {
		t.Fatal("expected nontruncated public Completion (check 2): observedCompletion.Truncated = true, want false")
	}
}

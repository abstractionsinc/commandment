package conformance

import (
	"context"
	"errors"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

type traversalUnaryError struct{ err error }

func (traversalUnaryError) Error() string   { return "traversal unary" }
func (e traversalUnaryError) Unwrap() error { return e.err }

type traversalMultiError []error

func (traversalMultiError) Error() string { return "traversal multi" }
func (e traversalMultiError) Unwrap() []error {
	return append([]error(nil), e...)
}

func traversalInspectionErrors(t *testing.T) (error, error) {
	t.Helper()
	definition := cli.Definition[struct{}]{
		Name: "traversal",
		Run:  func(context.Context, *struct{}) error { return nil },
	}
	app := clitest.Compile(t, definition)
	_, first := app.Inspect(t.Context(), cli.InspectionRequest{Args: []string{"--unknown"}})
	_, second := app.Inspect(t.Context(), cli.InspectionRequest{Args: []string{"unexpected"}})
	if first == nil || second == nil {
		t.Fatal("expected independent inspection failures")
	}
	return first, second //nolint:wrapcheck // Fixture causes are composed directly to test diagnostic traversal order.
}

// Discovery keeps representation-independent progress through a deep mixed
// branch, a wide finite sibling prefix, cleanup, and cancellation, while
// canonical diagnostic output remains the discovered payload order.
func TestDiagnosticsFairTraversalComposesCleanupAndCancellation(t *testing.T) {
	t.Parallel()
	first, second := traversalInspectionErrors(t)
	cleanup := errors.New("middleware cleanup")
	deep := first
	for range 200 {
		deep = traversalUnaryError{err: deep}
	}
	wide := make([]error, 1000)
	for index := range wide {
		wide[index] = errors.New("ordinary")
	}
	wide[len(wide)-1] = second
	composed := traversalMultiError{
		deep,
		traversalMultiError(wide),
		cleanup,
		context.Canceled,
	}
	report := cli.Diagnostics(composed)
	if report.Truncated {
		t.Fatal("finite mixed graph falsely truncated")
	}
	if len(report.Diagnostics) != 2 ||
		report.Diagnostics[0].Code != cli.DiagnosticUnknownFlag ||
		report.Diagnostics[1].Code != cli.DiagnosticUnexpectedArgument {
		t.Fatalf("diagnostics = %+v", report.Diagnostics)
	}
	if !errors.Is(composed, cleanup) || !errors.Is(composed, context.Canceled) {
		t.Fatal("traversal dropped an independent non-diagnostic cause")
	}
}

// Operation-owned early diagnostic truncation remains a completeness fact of
// its own; it neither hides already-discovered diagnostics nor discards an
// independent joined diagnostic branch.
func TestDiagnosticsOperationTruncationComposesWithIndependentBranch(t *testing.T) {
	t.Parallel()
	type config struct {
		Output  string
		Verbose bool
	}
	definition := cli.Definition[config]{
		Name: "truncated",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Flags.String(&root.Config.Output).Long("output").ValueForms(cli.FlagValueFormSeparate)
			root.Flags.Bool(&root.Config.Verbose).Long("verbose")
		},
		Run: func(context.Context, *config) error { return nil },
	}
	app := clitest.Compile(t, definition)
	request := cli.InspectionRequest{
		Args:   []string{"--output", "--verbose"},
		Limits: cli.AnalysisLimits{Diagnostics: 1},
	}
	_, truncated := app.Inspect(t.Context(), request)
	if truncated == nil {
		t.Fatal("expected truncated inspection failure")
	}
	_, peer := app.Inspect(t.Context(), cli.InspectionRequest{Args: []string{"--unknown"}})
	if peer == nil {
		t.Fatal("expected peer inspection failure")
	}
	report := cli.Diagnostics(errors.Join(truncated, peer))
	if !report.Truncated {
		t.Fatal("operation-owned truncation was lost")
	}
	if len(report.Diagnostics) != 2 {
		t.Fatalf("diagnostics = %+v, want truncated and independent peer", report.Diagnostics)
	}
}

// A real middleware cleanup failure and independent caller cancellation are
// ordinary returned failures, not frontend diagnostics; a joined diagnostic
// branch is still discovered exactly once.
func TestDiagnosticsRealCleanupAndCancellationDoNotSynthesize(t *testing.T) {
	t.Parallel()
	downstream := errors.New("downstream application failure")
	cleanup := errors.New("middleware cleanup failure")
	middleware := func(ctx context.Context, _ *struct{}, next cli.MiddlewareNext) error {
		err := next(ctx)
		return errors.Join(err, cleanup)
	}
	definition := cli.Definition[struct{}]{
		Name:       "cleanup-cancellation",
		Middleware: []cli.Middleware[struct{}]{middleware},
		Run:        func(context.Context, *struct{}) error { return downstream },
	}
	app := clitest.Compile(t, definition)
	runErr := app.Run(t.Context(), cli.RunRequest{})
	if runErr == nil || !errors.Is(runErr, downstream) || !errors.Is(runErr, cleanup) {
		t.Fatalf("run failure = %v", runErr)
	}
	if report := cli.Diagnostics(runErr); len(report.Diagnostics) != 0 || report.Truncated {
		t.Fatalf("cleanup/cancellation synthesized diagnostics: %+v", report)
	}
	diagnosticErr, _ := traversalInspectionErrors(t)
	joined := errors.Join(runErr, context.Canceled, diagnosticErr)
	report := cli.Diagnostics(joined)
	if len(report.Diagnostics) != 1 || report.Diagnostics[0].Code != cli.DiagnosticUnknownFlag {
		t.Fatalf("joined diagnostics = %+v", report.Diagnostics)
	}
	if !errors.Is(joined, downstream) || !errors.Is(joined, cleanup) || !errors.Is(joined, context.Canceled) {
		t.Fatal("joined real causes were lost")
	}
}

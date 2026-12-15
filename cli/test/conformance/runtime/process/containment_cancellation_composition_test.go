package conformance

import (
	"context"
	"errors"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

type containmentCompositionError struct{ cause error }

func (containmentCompositionError) Error() string   { return "containment wrapper" }
func (w containmentCompositionError) Unwrap() error { return w.cause }

type containmentCancelError struct {
	cause error
	calls *int
}

func (*containmentCancelError) Error() string { return "cancellation proof tail" }
func (t *containmentCancelError) Unwrap() error {
	*t.calls++
	return t.cause
}

// Contained cancellation and cleanup stay separate from a downstream policy:
// unproved containment preserves both branches and application policy order.
func TestContainmentProofComposesCancellationAndCleanup(t *testing.T) {
	t.Parallel()
	downstream := cli.WithExitCode(errors.New("downstream"), 19)
	cleanup := errors.New("middleware cleanup")
	middleware := func(ctx context.Context, _ *struct{}, next cli.MiddlewareNext) error {
		_ = next(ctx)
		returned := errors.Join(context.Canceled, cleanup)
		for range 5000 {
			returned = containmentCompositionError{cause: returned}
		}
		return cli.WithExitCode(returned, 41)
	}
	definition := cli.Definition[struct{}]{
		Name:       "containment-cancellation",
		Middleware: []cli.Middleware[struct{}]{middleware},
		Run:        func(context.Context, *struct{}) error { return downstream }, //nolint:wrapcheck // Fixture returns the exact downstream policy value under test.
	}
	app := clitest.Compile(t, definition)
	result := app.Run(t.Context(), cli.RunRequest{})
	if !errors.Is(result, context.Canceled) || !errors.Is(result, cleanup) {
		t.Fatalf("independent cancellation/cleanup lost: %v", result)
	}
	if code := cli.ExitCode(result); code != 19 {
		t.Fatalf("exit = %d, want downstream canonical policy 19", code)
	}
	aggregate, ok := result.(interface{ Unwrap() []error })
	if !ok {
		t.Fatalf("want preserved branches, got %T", result)
	}
	branches := aggregate.Unwrap()
	if len(branches) != 2 || branches[0] != downstream { //nolint:err113,errorlint // Exact canonical first branch.
		t.Fatalf("canonical branches = %v", branches)
	}
	if code := cli.ExitCode(result); code != 19 {
		t.Fatalf("middleware policy moved downstream selection: %d", code)
	}
}

// The proof tail is never expanded on the final eligible occurrence; an
// ineligible target conserves both cancellation-bearing branches.
func TestContainmentProofTailDoesNotExpandCancellation(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		depth        int
		wantBranches int
	}{{65534, 1}, {65535, 1}, {65536, 2}} {
		calls := 0
		tail := &containmentCancelError{cause: context.Canceled, calls: &calls}
		middleware := func(ctx context.Context, _ *struct{}, next cli.MiddlewareNext) error {
			_ = next(ctx)
			var returned error = tail
			for range test.depth {
				returned = containmentCompositionError{cause: returned}
			}
			return returned
		}
		definition := cli.Definition[struct{}]{
			Name:       "containment-tail-cancellation",
			Middleware: []cli.Middleware[struct{}]{middleware},
			Run:        func(context.Context, *struct{}) error { return tail },
		}
		app := clitest.Compile(t, definition)
		result := app.Run(t.Context(), cli.RunRequest{})
		if !errors.Is(result, context.Canceled) {
			t.Fatalf("depth %d lost cancellation: %v", test.depth, result)
		}
		if calls > 1 {
			t.Fatalf("depth %d expanded the cancellation proof tail %d times", test.depth, calls)
		}
		branches := 1
		if aggregate, ok := result.(interface{ Unwrap() []error }); ok {
			branches = len(aggregate.Unwrap())
		}
		if branches != test.wantBranches {
			t.Fatalf("depth %d branches=%d want=%d result=%v", test.depth, branches, test.wantBranches, result)
		}
	}
}

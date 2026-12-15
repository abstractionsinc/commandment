package conformance

import (
	"context"
	"errors"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestCallerCancellationPreservesOuterApplicationPolicy(t *testing.T) {
	t.Parallel()
	downstream := errors.New("inner handler")
	cleanup := errors.New("inner middleware")
	cancelCause := errors.New("caller cancellation")
	innerMiddleware := func(ctx context.Context, _ *struct{}, next cli.MiddlewareNext) error {
		_ = next(ctx)
		return cleanup
	}
	innerDefinition := cli.Definition[struct{}]{
		Name:       "inner",
		Middleware: []cli.Middleware[struct{}]{innerMiddleware},
		Run:        func(context.Context, *struct{}) error { return downstream },
	}
	inner := clitest.Compile(t, innerDefinition)
	request := cli.RunRequest{}
	innerErr := inner.Run(t.Context(), request)
	if !errors.Is(innerErr, downstream) || !errors.Is(innerErr, cleanup) {
		t.Fatal("fixture did not preserve independent inner failures")
	}
	outer := cli.WithExitCode(innerErr, 41)
	ctx, cancel := context.WithCancelCause(t.Context())
	defer cancel(nil)
	definition := cli.Definition[struct{}]{
		Name: "outer",
		Run: func(context.Context, *struct{}) error {
			cancel(cancelCause)
			return outer //nolint:wrapcheck // Fixture returns the exact outer policy value under test.
		},
	}
	app := clitest.Compile(t, definition)
	result := app.Run(ctx, request)
	if !errors.Is(result, outer) || !errors.Is(result, cancelCause) || cli.ExitCode(result) != 41 {
		t.Fatalf("outer retained=%v caller retained=%v exit=%d", errors.Is(result, outer), errors.Is(result, cancelCause), cli.ExitCode(result))
	}
}

// The guard makes the negative control terminate without a leaked goroutine.
// A bounded framework traversal never reaches this hostile callback's guard.
type guardedCancellationError struct{ calls int }

func (*guardedCancellationError) Error() string { return "cyclic application failure" }
func (e *guardedCancellationError) Unwrap() error {
	e.calls++
	if e.calls > 200000 {
		panic("unbounded error traversal")
	}
	return e
}

func TestCallerCancellationRetainsCyclicApplicationFailure(t *testing.T) {
	t.Parallel()
	primary := &guardedCancellationError{}
	cancelCause := errors.New("caller cancellation")
	ctx, cancel := context.WithCancelCause(t.Context())
	defer cancel(nil)
	definition := cli.Definition[struct{}]{
		Name: "tool",
		Run: func(context.Context, *struct{}) error {
			cancel(cancelCause)
			return primary
		},
	}
	app := clitest.Compile(t, definition)
	request := cli.RunRequest{}
	result := app.Run(ctx, request)
	// Do not call errors.Is on a cyclic application graph.
	aggregate, ok := result.(interface{ Unwrap() []error })
	if !ok {
		t.Fatalf("Run returned %T, want independent branches", result)
	}
	branches := aggregate.Unwrap()
	if len(branches) != 2 || branches[0] != primary || branches[1] != cancelCause { //nolint:err113,errorlint // Exact branch identity and order.
		t.Fatal("primary and cancellation were not independently preserved")
	}
}

func TestCallerCancellationSuppressesOnlyBareRedundantResult(t *testing.T) {
	t.Parallel()
	caller := errors.New("caller cancellation")
	independent := errors.New("independent failure")
	policy := cli.WithExitCode(context.Canceled, 37)
	wrapper := cli.WithExitCode(caller, 41)
	compound := errors.Join(context.Canceled, independent)
	for _, tc := range []struct {
		name     string
		primary  error
		retained bool
		exit     int
	}{
		{"nil", nil, false, 1},
		{"bare", context.Canceled, false, 1},
		{"exact caller", caller, true, 1},
		{"policy", policy, true, 37},
		{"policy contains caller", wrapper, true, 41},
		{"independent", independent, true, 1},
		{"compound", compound, true, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			ctx, cancel := context.WithCancelCause(t.Context())
			defer cancel(nil)
			definition := cli.Definition[struct{}]{Name: "tool", Run: func(context.Context, *struct{}) error { cancel(caller); return tc.primary }}
			app := clitest.Compile(t, definition)
			request := cli.RunRequest{}
			result := app.Run(ctx, request)
			if !errors.Is(result, caller) || cli.ExitCode(result) != tc.exit {
				t.Fatalf("result=%v exit=%d", result, cli.ExitCode(result))
			}
			if tc.primary != nil && errors.Is(result, tc.primary) != tc.retained {
				t.Fatalf("primary retained=%v want=%v", errors.Is(result, tc.primary), tc.retained)
			}
			if !tc.retained && result != caller { //nolint:err113,errorlint // Bare cancellation returns exact authoritative cause.
				t.Fatalf("expected exact caller cause, got %T", result)
			}
			if tc.retained && !errors.Is(tc.primary, caller) {
				branches, ok := result.(interface{ Unwrap() []error })
				if !ok || len(branches.Unwrap()) != 2 || branches.Unwrap()[0] != tc.primary || branches.Unwrap()[1] != caller { //nolint:err113,errorlint // Exact independent branch identities and order.
					t.Fatal("independent branches not retained in order")
				}
			}
		})
	}
}

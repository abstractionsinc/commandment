package conformance

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

type deepPolicyError struct{ cause error }

func (w deepPolicyError) Error() string { return "middleware wrapper" }
func (w deepPolicyError) Unwrap() error { return w.cause }

func TestMiddlewareDeepFiniteWrappingPreservesExplicitPolicy(t *testing.T) {
	t.Parallel()
	for _, depth := range []int{10, 4094, 4095, 5000, 65534} {
		t.Run(strconv.Itoa(depth), func(t *testing.T) {
			t.Parallel()
			cause := errors.New("downstream failure")
			var returned error
			middleware := func(ctx context.Context, _ *struct{}, next cli.MiddlewareNext) error {
				wrapped := next(ctx)
				for range depth {
					wrapped = deepPolicyError{cause: wrapped}
				}
				returned = cli.WithExitCode(wrapped, 41)
				return returned //nolint:wrapcheck // Exact middleware policy identity is the oracle.
			}
			definition := cli.Definition[struct{}]{
				Name:       "tool",
				Middleware: []cli.Middleware[struct{}]{middleware},
				Run:        func(context.Context, *struct{}) error { return cli.WithExitCode(cause, 19) },
			}
			app := clitest.Compile(t, definition)
			request := cli.RunRequest{}
			result := app.Run(t.Context(), request)
			if result != returned { //nolint:err113,errorlint // Exact wrapper identity proves no duplicate branch was added.
				t.Fatalf("Run returned %T instead of exact middleware wrapper %T", result, returned)
			}
			if status := cli.ExitCode(result); status != 41 || !errors.Is(result, cause) {
				t.Fatalf("exit=%d, want 41 with original cause retained", status)
			}
		})
	}
}

func TestMiddlewareIndependentDeepFailurePreservesBothPoliciesInOrder(t *testing.T) {
	t.Parallel()
	downstream := errors.New("downstream")
	cleanup := errors.New("cleanup")
	middleware := func(ctx context.Context, _ *struct{}, next cli.MiddlewareNext) error {
		_ = next(ctx)
		wrapped := cleanup
		for range 5000 {
			wrapped = deepPolicyError{cause: wrapped}
		}
		return cli.WithExitCode(wrapped, 41)
	}
	definition := cli.Definition[struct{}]{
		Name:       "tool",
		Middleware: []cli.Middleware[struct{}]{middleware},
		Run:        func(context.Context, *struct{}) error { return cli.WithExitCode(downstream, 19) },
	}
	app := clitest.Compile(t, definition)
	request := cli.RunRequest{}
	result := app.Run(t.Context(), request)
	if status := cli.ExitCode(result); status != 19 || !errors.Is(result, downstream) || !errors.Is(result, cleanup) {
		t.Fatalf("exit=%d, want 19 with both independent causes retained", status)
	}
}

func TestMiddlewareContainmentProofExhaustionPreservesCanonicalFailures(t *testing.T) {
	t.Parallel()
	for _, depth := range []int{65535, 65536, 131072} {
		t.Run(strconv.Itoa(depth), func(t *testing.T) {
			t.Parallel()
			cause := errors.New("downstream failure")
			downstream := cli.WithExitCode(cause, 19)
			var returned error
			middleware := func(ctx context.Context, _ *struct{}, next cli.MiddlewareNext) error {
				wrapped := next(ctx)
				for range depth {
					wrapped = deepPolicyError{cause: wrapped}
				}
				returned = cli.WithExitCode(wrapped, 41)
				return returned //nolint:wrapcheck // Exact middleware policy identity is the oracle.
			}
			definition := cli.Definition[struct{}]{
				Name:       "tool",
				Middleware: []cli.Middleware[struct{}]{middleware},
				Run:        func(context.Context, *struct{}) error { return downstream }, //nolint:wrapcheck // Exact canonical downstream policy identity is asserted.
			}
			app := clitest.Compile(t, definition)
			request := cli.RunRequest{}
			result := app.Run(t.Context(), request)
			aggregate, ok := result.(interface{ Unwrap() []error })
			if !ok {
				t.Fatalf("Run returned %T after proof exhaustion", result)
			}
			branches := aggregate.Unwrap()
			if len(branches) != 2 || branches[0] != downstream || branches[1] != returned { //nolint:err113,errorlint // Exact independent branch custody.
				t.Fatal("inconclusive containment lost or reordered a branch")
			}
			if status := cli.ExitCode(result); status != 19 {
				t.Fatalf("exit=%d, want canonical downstream policy 19", status)
			}
		})
	}
}

type countedProofError struct {
	cause error
	calls *int
}

func (w *countedProofError) Error() string { return "counted proof tail" }
func (w *countedProofError) Unwrap() error { *w.calls++; return w.cause }

func TestMiddlewareContainmentDoesNotExpandIneligibleProofTail(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		depth, want  int
		tailIsTarget bool
	}{{65534, 1, false}, {65535, 0, true}, {65535, 0, false}} {
		t.Run(fmt.Sprintf("%d/%t", test.depth, test.tailIsTarget), func(t *testing.T) {
			t.Parallel()
			calls := 0
			cause := errors.New("downstream")
			target := cause
			tail := &countedProofError{cause: cause, calls: &calls}
			if test.tailIsTarget {
				target = tail
			}
			definition := cli.Definition[struct{}]{Name: "tool", Run: func(context.Context, *struct{}) error { return target }, Middleware: []cli.Middleware[struct{}]{func(ctx context.Context, _ *struct{}, next cli.MiddlewareNext) error {
				_ = next(ctx)
				var returned error = tail
				for range test.depth {
					returned = deepPolicyError{cause: returned}
				}
				return returned
			}}}
			app := clitest.Compile(t, definition)
			err := app.Run(t.Context(), cli.RunRequest{})
			if err == nil || calls != test.want {
				t.Fatalf("calls=%d want=%d err=%v", calls, test.want, err)
			}
		})
	}
}

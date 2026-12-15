package conformance

import (
	"context"
	"errors"
	"strconv"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

type wideFailureError []error

func (w wideFailureError) Error() string   { return "wide" }
func (w wideFailureError) Unwrap() []error { return w }

type wrappedFailureError struct{ e error }

func (u wrappedFailureError) Error() string { return "unary" }
func (u wrappedFailureError) Unwrap() error { return u.e }
func wideFailure(width int, e error) *wideFailureError {
	w := make(wideFailureError, width)
	w[0] = wrappedFailureError{e: e}
	for i := 1; i < width; i++ {
		w[i] = errors.New("ordinary")
	}
	return &w
}

func TestMiddlewarePreservesExactDownstreamInWideAggregate(t *testing.T) {
	t.Parallel()
	for _, n := range []int{20, 4095} {
		t.Run(strconv.Itoa(n), func(t *testing.T) {
			t.Parallel()
			cause := errors.New("downstream")
			var returned *wideFailureError
			testDefinition := cli.Definition[struct{}]{Name: "tool", Middleware: []cli.Middleware[struct{}]{func(ctx context.Context, _ *struct{}, next cli.MiddlewareNext) error {
				returned = wideFailure(n, next(ctx))
				return returned
			}}, Run: func(context.Context, *struct{}) error { return cause }}
			a := clitest.Compile(t, testDefinition)
			e := a.Run(t.Context(), cli.RunRequest{})
			t.Logf("returned=%T actual=%T same=%v", returned, e, e == returned) //nolint:err113,errorlint // Exact wrapper identity is logged as the oracle.
			if e != returned {                                                  //nolint:err113,errorlint // Exact returned wrapper identity is the oracle.
				t.Fatalf("width %d returned %T instead of exact %T wrapper", n, e, returned)
			}
		})
	}
}

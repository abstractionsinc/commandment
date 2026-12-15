package conformance

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

// A middleware continuation is callback-scoped. Its token expires on every
// callback exit, including a panic that never admitted the next stage.
func TestMiddlewareContinuationExpiresOnEveryExit(t *testing.T) {
	t.Parallel()
	for _, mode := range []string{"normal-error", "panic-before-next", "panic-after-next"} {
		t.Run(mode, func(t *testing.T) {
			t.Parallel()
			var escaped cli.MiddlewareNext
			sentinel := errors.New("middleware sentinel")
			calls := 0
			definition := cli.Definition[struct{}]{
				Name: "middleware-lifetime",
				Middleware: []cli.Middleware[struct{}]{func(ctx context.Context, _ *struct{}, next cli.MiddlewareNext) error {
					escaped = next
					switch mode {
					case "normal-error":
						return sentinel
					case "panic-after-next":
						if err := next(ctx); err != nil {
							t.Fatal(err)
						}
					}
					panic(sentinel)
				}},
				Run: func(context.Context, *struct{}) error {
					calls++
					return nil
				},
			}
			app := clitest.Compile(t, definition)

			var recovered any
			err := func() error {
				defer func() { recovered = recover() }()
				return app.Run(t.Context(), cli.RunRequest{})
			}()
			if mode == "normal-error" {
				if !errors.Is(err, sentinel) || recovered != nil {
					t.Fatalf("normal exit result=%v panic=%v", err, recovered)
				}
			} else if recovered != sentinel {
				t.Fatalf("escaped panic identity = %#v, want sentinel", recovered)
			}

			wantCalls := 0
			if mode == "panic-after-next" {
				wantCalls = 1
			}
			lateErr := escaped(t.Context())
			if calls != wantCalls {
				t.Fatalf("expired continuation admitted work: calls=%d want=%d", calls, wantCalls)
			}
			clitest.Diagnostics(lateErr).Require(t, clitest.Diagnostic(cli.DiagnosticMiddlewareProtocolViolation).Present())
		})
	}
}

// The linked continuation context preserves supplied values, the earlier
// authoritative deadline and the established cancellation cause, including
// cancellation established asynchronously after admission.
func TestMiddlewareContinuationContextCustody(t *testing.T) {
	t.Parallel()
	type contextKey struct{}

	t.Run("already-canceled", func(t *testing.T) {
		t.Parallel()
		cause := errors.New("invocation cancellation")
		authoritative, cancel := context.WithCancelCause(context.Background())
		defer cancel(nil)
		supplied := context.WithValue(context.Background(), contextKey{}, "child")
		calls := 0
		definition := cli.Definition[struct{}]{
			Name: "middleware-canceled",
			Middleware: []cli.Middleware[struct{}]{func(_ context.Context, _ *struct{}, next cli.MiddlewareNext) error {
				cancel(cause)
				return next(supplied)
			}},
			Run: func(ctx context.Context, _ *struct{}) error {
				calls++
				if got := ctx.Value(contextKey{}); got != "child" {
					t.Fatalf("supplied value = %#v", got)
				}
				if !errors.Is(context.Cause(ctx), cause) {
					t.Fatalf("downstream cause = %v, want %v", context.Cause(ctx), cause)
				}
				return nil
			},
		}
		app := clitest.Compile(t, definition)
		if err := app.Run(authoritative, cli.RunRequest{}); err != nil && !errors.Is(err, cause) {
			t.Fatalf("Run error = %v, want established cause %v", err, cause)
		}
		if calls != 1 {
			t.Fatalf("handler calls = %d, want 1", calls)
		}
	})

	t.Run("authoritative-earlier-deadline", func(t *testing.T) {
		t.Parallel()
		deadline := time.Now().Add(time.Hour)
		authoritative, stop := context.WithDeadline(context.Background(), deadline)
		defer stop()
		supplied := context.WithValue(context.Background(), contextKey{}, "child")
		calls := 0
		definition := cli.Definition[struct{}]{
			Name: "middleware-deadline",
			Middleware: []cli.Middleware[struct{}]{func(_ context.Context, _ *struct{}, next cli.MiddlewareNext) error {
				return next(supplied)
			}},
			Run: func(ctx context.Context, _ *struct{}) error {
				calls++
				if got := ctx.Value(contextKey{}); got != "child" {
					t.Fatalf("supplied value = %#v", got)
				}
				got, ok := ctx.Deadline()
				if !ok || !got.Equal(deadline) {
					t.Fatalf("deadline = %v/%t, want %v", got, ok, deadline)
				}
				return nil
			},
		}
		app := clitest.Compile(t, definition)
		if err := app.Run(authoritative, cli.RunRequest{}); err != nil {
			t.Fatal(err)
		}
		if calls != 1 {
			t.Fatalf("handler calls = %d, want 1", calls)
		}
	})

	t.Run("stricter-supplied-deadline", func(t *testing.T) {
		t.Parallel()
		authoritativeDeadline := time.Now().Add(time.Hour)
		authoritative, stop := context.WithDeadline(context.Background(), authoritativeDeadline)
		defer stop()
		want := authoritativeDeadline.Add(-time.Minute)
		supplied := context.WithValue(context.Background(), contextKey{}, "child")
		supplied, release := context.WithDeadline(supplied, want)
		defer release()
		calls := 0
		definition := cli.Definition[struct{}]{
			Name: "middleware-stricter",
			Middleware: []cli.Middleware[struct{}]{func(_ context.Context, _ *struct{}, next cli.MiddlewareNext) error {
				return next(supplied)
			}},
			Run: func(ctx context.Context, _ *struct{}) error {
				calls++
				if got := ctx.Value(contextKey{}); got != "child" {
					t.Fatalf("supplied value = %#v", got)
				}
				got, ok := ctx.Deadline()
				if !ok || !got.Equal(want) {
					t.Fatalf("deadline = %v/%t, want stricter %v", got, ok, want)
				}
				return nil
			},
		}
		app := clitest.Compile(t, definition)
		if err := app.Run(authoritative, cli.RunRequest{}); err != nil {
			t.Fatal(err)
		}
		if calls != 1 {
			t.Fatalf("handler calls = %d, want 1", calls)
		}
	})

	t.Run("asynchronous-exact-cause", func(t *testing.T) {
		t.Parallel()
		cause := errors.New("asynchronous invocation cancellation")
		authoritative, cancel := context.WithCancelCause(context.Background())
		defer cancel(nil)
		supplied := context.WithValue(context.Background(), contextKey{}, "child")
		started := make(chan struct{})
		calls := 0
		definition := cli.Definition[struct{}]{
			Name: "middleware-async",
			Middleware: []cli.Middleware[struct{}]{func(_ context.Context, _ *struct{}, next cli.MiddlewareNext) error {
				go func() {
					<-started
					cancel(cause)
				}()
				return next(supplied)
			}},
			Run: func(ctx context.Context, _ *struct{}) error {
				calls++
				if got := context.Cause(ctx); got != nil {
					t.Fatalf("cause before cancellation = %v, want nil", got)
				}
				close(started)
				<-ctx.Done()
				if !errors.Is(context.Cause(ctx), cause) {
					t.Fatalf("asynchronous cause = %v, want %v", context.Cause(ctx), cause)
				}
				return nil
			},
		}
		app := clitest.Compile(t, definition)
		if err := app.Run(authoritative, cli.RunRequest{}); err != nil && !errors.Is(err, cause) {
			t.Fatalf("Run error = %v, want established cause %v", err, cause)
		}
		if calls != 1 {
			t.Fatalf("handler calls = %d, want 1", calls)
		}
	})
}

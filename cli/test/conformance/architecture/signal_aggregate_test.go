package conformance

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/abstractionsinc/commandment/cli"
)

func TestCompoundCleanupCustody(t *testing.T) {
	t.Parallel()
	for _, primary := range []bool{false, true} {
		for _, nested := range []bool{false, true} {
			t.Run(fmt.Sprintf("primary=%t/nested=%t", primary, nested), func(t *testing.T) {
				t.Parallel()
				watchCause := errors.New("watch update")
				expected := []cli.DiagnosticCode{cli.DiagnosticSignalSourceFailure}
				if nested {
					// A real nested public diagnostic, not a fabricated private payload.
					var cause error
					definition := cli.Definition[struct{}]{Name: "nested", Declare: func(b *cli.CommandBuilder[struct{}]) {
						b.Subcommands.Command(cli.Command[struct{}]{Name: "duplicate"})
						b.Subcommands.Command(cli.Command[struct{}]{Name: "duplicate"})
					}}
					_, cause = cli.Compile(definition)
					if cause == nil {
						t.Fatal("nested compile did not reject")
					}
					for _, d := range cli.Diagnostics(cause).Diagnostics {
						expected = append(expected, d.Code)
					}
					if len(expected) == 1 {
						t.Fatal("nested compile did not retain diagnostics")
					}
					watchCause = cause
				}
				expected = append(expected, cli.DiagnosticSignalOverflow)
				transition := cli.WithExitCode(watchCause, 73)
				rollback := cli.WithExitCode(&cli.SignalSourceOverflowError{Capacity: 2, Buffered: 2}, 74)
				independent := cli.WithExitCode(errors.New("primary policy"), 17)
				var observed error
				var updates, rollbackCloses, handlers int
				def := cli.Definition[struct{}]{Name: "aggregate", Help: cli.HelpConfig{Disabled: true}, Declare: func(b *cli.CommandBuilder[struct{}]) {
					s := b.Signals.Source(cli.SignalWatchSource[string]{Signals: []cli.SignalDescriptor[string]{{Signal: "s", Fidelity: cli.SignalSourceDeliveryFidelityExact}}, Subscribe: func(context.Context, cli.SignalWatchRevision, []string) (cli.SignalSubscription[string], error) {
						events := make(chan cli.SignalSubscriptionEvent[string])
						return cli.SignalSubscription[string]{Events: events, SetWatch: func(context.Context, cli.SignalWatchRevision, []string) error {
							updates++
							if updates == 2 {
								return transition //nolint:wrapcheck // Fixture returns the exact policy-bearing transition failure under test.
							}
							return nil
						}, Close: func() error { close(events); return nil }}, nil
					}}).Signal("s")
					q := b.Signals.Source(cli.SignalSource[string]{Signals: []cli.SignalDescriptor[string]{{Signal: "q", Fidelity: cli.SignalSourceDeliveryFidelityExact}}, Open: func(context.Context) (cli.SignalStream[string], error) {
						return cli.SignalStream[string]{Receive: func(ctx context.Context) (cli.SignalNotification[string], error) {
							<-ctx.Done()
							return cli.SignalNotification[string]{}, context.Cause(ctx)
						}, Close: func() error { rollbackCloses++; return rollback }}, nil //nolint:wrapcheck // Exact rollback policy identity is asserted.
					}}).Signal("q")
					b.Signals.Policy(b.Signals.Match.On(s).During(cli.SignalPhaseResolution, cli.SignalPhaseExecution, cli.SignalPhaseCleanup).Each(), b.Signals.Action.Ignore())
					b.Signals.Policy(b.Signals.Match.On(q).During(cli.SignalPhaseCleanup).Each(), b.Signals.Action.Ignore())
				}, Run: func(context.Context, *struct{}) error { handlers++; return nil }, Middleware: []cli.Middleware[struct{}]{func(ctx context.Context, _ *struct{}, next cli.MiddlewareNext) error {
					if err := next(ctx); err != nil {
						return err
					}
					observed = context.Cause(ctx)
					if primary {
						return independent //nolint:wrapcheck // Fixture returns the exact independent policy failure.
					}
					return observed //nolint:wrapcheck // Fixture returns the exact published compound failure.
				}}}
				app, err := cli.Compile(def)
				if err != nil {
					t.Fatal(err)
				}
				ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
				defer cancel()
				err = app.Run(ctx, cli.RunRequest{})
				if observed == nil || !errors.Is(observed, transition) || !errors.Is(observed, rollback) || !errors.Is(err, observed) {
					t.Errorf("compound cause not retained: observed=%v final=%v updates=%d closes=%d", observed, err, updates, rollbackCloses)
				}
				if handlers != 1 || updates != 2 || rollbackCloses != 1 {
					t.Errorf("handlers=%d updates=%d closes=%d", handlers, updates, rollbackCloses)
				}
				want := 1
				if primary {
					want = 17
					if !errors.Is(err, independent) {
						t.Error("lost independent primary")
					}
				}
				if cli.ExitCode(observed) != 1 || cli.ExitCode(err) != want {
					t.Errorf("context=%d final=%d want final=%d", cli.ExitCode(observed), cli.ExitCode(err), want)
				}
				if !primary && err != observed { //nolint:err113,errorlint // Exact published compound identity is the proposition.
					t.Errorf("final must retain exact published compound as sole failure; got %T %v", err, err)
				}
				codes := make([]cli.DiagnosticCode, 0, len(cli.Diagnostics(err).Diagnostics))
				for _, d := range cli.Diagnostics(err).Diagnostics {
					codes = append(codes, d.Code)
				}
				if !slices.Equal(codes, expected) {
					t.Errorf("diagnostic order/count=%v want=%v", codes, expected)
				}
			})
		}
	}
}

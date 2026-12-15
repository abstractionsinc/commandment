package conformance

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/abstractionsinc/commandment/cli"
)

func TestSignalCauseBeforeProjection(t *testing.T) {
	t.Parallel()
	for _, kind := range []string{"source", "overflow", "action", "action-then-primary-policy"} {
		t.Run(kind, func(t *testing.T) {
			t.Parallel()
			raw := errors.New("callback cause")
			cause := raw
			if kind == "overflow" {
				cause = errors.Join(raw, &cli.SignalSourceOverflowError{Capacity: 2, Buffered: 2})
			}
			original := cli.WithExitCode(cause, 73)
			entered := make(chan struct{})
			var observed error
			def := cli.Definition[struct{}]{Name: "cause", Help: cli.HelpConfig{Disabled: true}, Declare: func(b *cli.CommandBuilder[struct{}]) {
				signal := b.Signals.Source(cli.SignalSource[string]{Signals: []cli.SignalDescriptor[string]{{Signal: "s", Fidelity: cli.SignalSourceDeliveryFidelityExact}}, Open: func(context.Context) (cli.SignalStream[string], error) {
					sent := false
					return cli.SignalStream[string]{Receive: func(ctx context.Context) (cli.SignalNotification[string], error) {
						if !sent {
							sent = true
							select {
							case <-entered:
							case <-ctx.Done():
								return cli.SignalNotification[string]{}, context.Cause(ctx)
							}
							if kind == "source" || kind == "overflow" {
								return cli.SignalNotification[string]{}, original //nolint:wrapcheck // Exact callback policy identity is the oracle.
							}
							return cli.SignalNotification[string]{Signal: "s", Origin: cli.SignalOriginRuntime}, nil
						}
						<-ctx.Done()
						return cli.SignalNotification[string]{}, context.Cause(ctx)
					}}, nil
				}}).Signal("s")
				match := b.Signals.Match.On(signal).During(cli.SignalPhaseExecution).Each()
				if kind == "source" || kind == "overflow" {
					b.Signals.Policy(match, b.Signals.Action.Ignore())
				} else {
					b.Signals.Policy(match, b.Signals.Action.Handle(cli.SignalHandler[struct{}]{
						Name: "fail",
						Handle: func(context.Context, *struct{}, cli.SignalEvent) error {
							return original //nolint:wrapcheck // Exact signal action policy identity is the oracle.
						},
					}))
				}
			}, Run: func(ctx context.Context, _ *struct{}) error {
				close(entered)
				<-ctx.Done()
				observed = context.Cause(ctx)
				if kind == "action-then-primary-policy" {
					return cli.WithExitCode(observed, 17)
				}
				return observed //nolint:wrapcheck // Exact published context cause is the oracle.
			}}
			app, err := cli.Compile(def)
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Minute)
			defer cancel()
			err = app.Run(ctx, cli.RunRequest{})
			if !errors.Is(observed, original) || !errors.Is(err, original) || !errors.Is(err, raw) {
				t.Fatalf("lost identity: observed=%v final=%v", observed, err)
			}
			if got := cli.ExitCode(observed); got != 1 {
				t.Errorf("context cause policy=%d want 1", got)
			}
			want := 1
			if kind == "action-then-primary-policy" {
				want = 17
			}
			if got := cli.ExitCode(err); got != want {
				t.Errorf("final policy=%d want %d", got, want)
			}
			if !errors.Is(err, observed) {
				t.Errorf("final graph lost exact published context cause")
			}
			report := cli.Diagnostics(err)
			if len(report.Diagnostics) != 1 {
				t.Errorf("diagnostics=%+v want one", report.Diagnostics)
			}
		})
	}
}

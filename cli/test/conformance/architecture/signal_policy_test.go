package conformance

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/abstractionsinc/commandment/cli"
)

// The public consumer observes that source failures remain classified at every
// integration boundary without exposing private signal-source internals.
func TestSignalIntegrationPolicyBoundaries(t *testing.T) {
	t.Parallel()
	for _, boundary := range []string{"open", "subscribe", "execution-watch", "cleanup-watch", "late-receive", "close"} {
		for _, overflow := range []bool{false, true} {
			name := boundary + "/ordinary"
			if overflow {
				name = boundary + "/overflow"
			}
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				cause := errors.New("source cause")
				var pressure *cli.SignalSourceOverflowError
				raw := cause
				code := cli.DiagnosticSignalSourceFailure
				if overflow {
					pressure = &cli.SignalSourceOverflowError{Capacity: 3, Buffered: 3}
					raw = errors.Join(cause, pressure)
					code = cli.DiagnosticSignalOverflow
				}
				sourceErr := cli.WithExitCode(raw, 73)
				var handlers, opens, transitions, closes atomic.Int32
				entered := make(chan struct{})
				primary := errors.New("primary cause")
				def := cli.Definition[struct{}]{Name: "source-policy", Help: cli.HelpConfig{Disabled: true}, Declare: func(b *cli.CommandBuilder[struct{}]) {
					desc := []cli.SignalDescriptor[string]{{Signal: "s", Fidelity: cli.SignalSourceDeliveryFidelityExact}}
					var signal cli.Signal
					switch boundary {
					case "subscribe", "execution-watch", "cleanup-watch":
						signal = b.Signals.Source(cli.SignalWatchSource[string]{Signals: desc, Subscribe: func(context.Context, cli.SignalWatchRevision, []string) (cli.SignalSubscription[string], error) {
							opens.Add(1)
							if boundary == "subscribe" {
								return cli.SignalSubscription[string]{}, sourceErr //nolint:wrapcheck // Exact source policy identity is asserted.
							}
							events := make(chan cli.SignalSubscriptionEvent[string])
							return cli.SignalSubscription[string]{Events: events, SetWatch: func(context.Context, cli.SignalWatchRevision, []string) error {
								n := transitions.Add(1)
								if boundary == "execution-watch" || n == 2 {
									return sourceErr //nolint:wrapcheck // Exact source policy identity is asserted.
								}
								return nil
							}, Close: func() error { closes.Add(1); close(events); return nil }}, nil
						}}).Signal("s")
					default:
						signal = b.Signals.Source(cli.SignalSource[string]{Signals: desc, Open: func(context.Context) (cli.SignalStream[string], error) {
							opens.Add(1)
							if boundary == "open" {
								return cli.SignalStream[string]{}, sourceErr //nolint:wrapcheck // Exact source policy identity is asserted.
							}
							return cli.SignalStream[string]{Receive: func(ctx context.Context) (cli.SignalNotification[string], error) {
								close(entered)
								<-ctx.Done()
								if boundary == "late-receive" {
									return cli.SignalNotification[string]{}, sourceErr //nolint:wrapcheck // Exact source policy identity is asserted.
								}
								return cli.SignalNotification[string]{}, context.Cause(ctx)
							}, Close: func() error {
								closes.Add(1)
								if boundary == "close" {
									return sourceErr //nolint:wrapcheck // Exact source policy identity is asserted.
								}
								return nil
							}}, nil
						}}).Signal("s")
					}
					b.Signals.Policy(b.Signals.Match.On(signal).During(cli.SignalPhaseResolution, cli.SignalPhaseExecution, cli.SignalPhaseCleanup).Each(), b.Signals.Action.Ignore())
				}, Run: func(context.Context, *struct{}) error {
					handlers.Add(1)
					if boundary == "late-receive" || boundary == "close" {
						<-entered
					}
					return nil
				}}
				ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
				defer cancel()
				app, err := cli.Compile(def)
				if err != nil {
					t.Fatal(err)
				}
				err = app.Run(ctx, cli.RunRequest{})
				if err == nil || !errors.Is(err, sourceErr) || !errors.Is(err, cause) {
					t.Fatalf("lost source cause: %v", err)
				}
				if got := cli.ExitCode(err); got != 1 {
					t.Errorf("exit=%d want=1", got)
				}
				if got := cli.ExitCode(errors.Join(err, cli.WithExitCode(primary, 17))); got != 17 {
					t.Errorf("independent policy=%d want=17", got)
				}
				wantHandlers, wantCloses := int32(1), int32(1)
				switch boundary {
				case "open", "subscribe":
					wantHandlers, wantCloses = 0, 0
				case "execution-watch":
					wantHandlers = 0
				}
				if handlers.Load() != wantHandlers || closes.Load() != wantCloses || opens.Load() != 1 {
					t.Errorf("handlers=%d closes=%d opens=%d want=%d,%d,1", handlers.Load(), closes.Load(), opens.Load(), wantHandlers, wantCloses)
				}
				report := cli.Diagnostics(err)
				if len(report.Diagnostics) != 1 || report.Diagnostics[0].Code != code {
					t.Fatalf("diagnostics=%+v want=%v", report.Diagnostics, code)
				}
				if overflow {
					detail := report.Diagnostics[0].SignalOverflow
					if detail == nil || detail.Boundary != cli.SignalOverflowBoundarySource || detail.Capacity != 3 || detail.Buffered != 3 || !errors.Is(err, pressure) {
						t.Errorf("overflow=%+v", detail)
					}
				}
				t.Logf("source cause preserved; diagnostic=%s handlers=%d closes=%d", code, handlers.Load(), closes.Load())
			})
		}
	}
}

func TestPrimaryAndSignalClosePolicy(t *testing.T) {
	t.Parallel()
	cause := errors.New("primary")
	cleanup := errors.New("cleanup")
	primary := cli.WithExitCode(cause, 17)
	source := cli.WithExitCode(cleanup, 73)
	for _, hasSignal := range []bool{false, true} {
		def := cli.Definition[struct{}]{Name: "primary", Run: func(context.Context, *struct{}) error { return primary }} //nolint:wrapcheck // Exact primary policy identity is asserted.
		if hasSignal {
			def.Declare = func(b *cli.CommandBuilder[struct{}]) {
				signal := b.Signals.Source(cli.SignalSource[string]{Signals: []cli.SignalDescriptor[string]{{Signal: "s", Fidelity: cli.SignalSourceDeliveryFidelityExact}}, Open: func(context.Context) (cli.SignalStream[string], error) {
					return cli.SignalStream[string]{Receive: func(ctx context.Context) (cli.SignalNotification[string], error) {
						<-ctx.Done()
						return cli.SignalNotification[string]{}, context.Cause(ctx)
					}, Close: func() error { return source }}, nil //nolint:wrapcheck // Exact source policy identity is asserted.
				}}).Signal("s")
				b.Signals.Policy(b.Signals.Match.On(signal).Each(), b.Signals.Action.Ignore())
			}
		}
		app, err := cli.Compile(def)
		if err != nil {
			t.Fatal(err)
		}
		err = app.Run(t.Context(), cli.RunRequest{})
		if cli.ExitCode(err) != 17 || !errors.Is(err, primary) || !errors.Is(err, cause) {
			t.Fatalf("primary=%v status=%d", err, cli.ExitCode(err))
		}
		if !hasSignal && err != primary { //nolint:err113,errorlint // Exact primary identity must survive without signal cleanup.
			t.Fatalf("primary changed: %v", err)
		}
		if hasSignal {
			if !errors.Is(err, source) {
				t.Fatal("source cause lost")
			}
			branches, ok := err.(interface{ Unwrap() []error })
			if !ok {
				t.Fatalf("aggregate=%T", err)
			}
			ordered := branches.Unwrap()
			if len(ordered) != 2 || ordered[0] != primary || !errors.Is(ordered[1], source) { //nolint:err113,errorlint // Exact canonical primary branch order is the proposition.
				t.Fatalf("canonical branches=%v", ordered)
			}
		}
	}
}

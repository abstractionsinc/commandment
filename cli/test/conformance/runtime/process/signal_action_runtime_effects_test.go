package conformance

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

// Distinct public signal actions must not collapse into one generic dispatch
// behavior. Send and host-terminal Abort have separate exact runtime witnesses.
func TestSignalIgnoreCancelAndForwardHaveDistinctRuntimeEffects(t *testing.T) {
	t.Parallel()

	for _, kind := range []string{"ignore", "cancel", "forward"} {
		t.Run(kind, func(t *testing.T) {
			t.Parallel()
			source, control := clitest.SignalSource(clitest.SignalSourceOptions[string]{
				Signals: []cli.SignalDescriptor[string]{exactStringSignal("action", 0)},
			})
			started := make(chan struct{})
			handled := make(chan cli.SignalEvent, 1)
			forwarded := make(chan cli.SignalDelivery, 1)
			var semantic cli.Signal
			definition := cli.Definition[struct{}]{
				Name: "signal-action-effects",
				Declare: func(root *cli.CommandBuilder[struct{}]) {
					semantic = root.Signals.Source(source).Signal("action")
					match := func() cli.SignalMatch[struct{}] {
						return root.Signals.Match.On(semantic).During(cli.SignalPhaseExecution).Each()
					}
					observer := cli.SignalHandler[struct{}]{
						Name: "observed-after-action",
						Handle: func(_ context.Context, _ *struct{}, event cli.SignalEvent) error {
							handled <- event
							return nil
						},
					}
					switch kind {
					case "ignore":
						// Reaching the downstream policy proves the Ignore
						// action was admitted and completed without canceling Run.
						root.Signals.Policy(root.Signals.Match.On(semantic).During(cli.SignalPhaseExecution).Each().ContinueMatching(), root.Signals.Action.Ignore())
						root.Signals.Policy(match(), root.Signals.Action.Handle(observer))
					case "cancel":
						// A successful Cancel still executes the next action
						// in the same admitted sequence.
						root.Signals.Policy(match(), root.Signals.Action.Cancel().ThenHandle(observer))
					case "forward":
						target := cli.SignalTarget[struct{}]{
							Name: "forward-receiver",
							Deliver: func(_ context.Context, _ *struct{}, delivery cli.SignalDelivery) error {
								forwarded <- delivery
								return nil
							},
						}
						root.Signals.Policy(match(), root.Signals.Action.Forward(target))
					}
				},
				Run: func(ctx context.Context, _ *struct{}) error {
					close(started)
					<-ctx.Done()
					return context.Cause(ctx)
				},
			}
			app := clitest.Compile(t, definition)

			// Independently check the compiled action identity; merely
			// observing a later policy does not prove which first action ran.
			first := clitest.RootCommand().SignalPolicyAt(0)
			switch kind {
			case "ignore":
				clitest.Schema(app).Require(t, first.ActionAt(0).Kind(cli.SignalActionIgnore),
					first.ContinuesMatching(),
					clitest.RootCommand().SignalPolicyAt(1).ActionAt(0).Kind(cli.SignalActionHandle))
			case "cancel":
				clitest.Schema(app).Require(t, first.ActionAt(0).Kind(cli.SignalActionCancel),
					first.ActionAt(1).Kind(cli.SignalActionHandle))
			case "forward":
				clitest.Schema(app).Require(t, first.ActionAt(0).Kind(cli.SignalActionForward))
			}

			ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
			defer cancel()
			done := make(chan error, 1)
			go func() { done <- app.Run(ctx, cli.RunRequest{}) }()
			select {
			case <-control.Opened():
			case <-ctx.Done():
				t.Fatal("signal source did not establish")
			}
			select {
			case <-started:
			case <-ctx.Done():
				t.Fatal("Run did not enter execution")
			}
			if err := control.Notify(cli.SignalNotification[string]{Signal: "action", Origin: cli.SignalOriginRuntime}); err != nil {
				t.Fatal(err)
			}
			switch kind {
			case "ignore", "cancel":
				select {
				case event := <-handled:
					if event.Signal != semantic || event.Phase != cli.SignalPhaseExecution || event.BatchSize != 1 {
						t.Fatalf("downstream event = %#v, want exact Execution singleton %v", event, semantic)
					}
				case err := <-done:
					t.Fatalf("Run returned before downstream admitted action: %v", err)
				case <-ctx.Done():
					t.Fatal("downstream signal action did not run")
				}
			case "forward":
				select {
				case delivery := <-forwarded:
					if delivery.Signal != semantic || delivery.Event.Signal != semantic ||
						delivery.Event.Phase != cli.SignalPhaseExecution || delivery.Event.BatchSize != 1 {
						t.Fatalf("Forward delivered %#v, want exact signal %v and Execution singleton", delivery, semantic)
					}
				case err := <-done:
					t.Fatalf("Run returned before Forward target delivery: %v", err)
				case <-ctx.Done():
					t.Fatal("Forward target was not called")
				}
			}

			if kind == "cancel" {
				select {
				case err := <-done:
					if _, ok := errors.AsType[*cli.SignalCancellation](err); !ok {
						t.Fatalf("Cancel result = %v, want SignalCancellation", err)
					}
				case <-ctx.Done():
					t.Fatal("Cancel did not terminate primary execution")
				}
			} else {
				// Unlike Cancel and Abort, neither Ignore nor Forward may
				// terminate an otherwise live Run after a successful action.
				select {
				case err := <-done:
					t.Fatalf("%s unexpectedly terminated Run: %v", kind, err)
				default:
				}
				cancel()
				select {
				case <-done:
				case <-time.After(2 * time.Second):
					t.Fatal("Run did not settle after caller cancellation")
				}
			}
			select {
			case <-control.Closed():
			case <-time.After(2 * time.Second):
				t.Fatal("signal source did not close")
			}
		})
	}
}

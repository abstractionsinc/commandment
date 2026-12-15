package conformance

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/abstractionsinc/commandment/cli"
)

func TestRunPanicClosesOwnedSignalSources(t *testing.T) {
	t.Parallel()
	for _, phase := range []string{"handler", "rule"} {
		t.Run(phase, func(t *testing.T) {
			t.Parallel()
			type config struct{}
			var opens, closes, handlerCalls atomic.Int32
			sentinel := &struct{ phase string }{phase}
			opened := make(chan struct{})
			definition := cli.Definition[config]{
				Name: "tool",
				Declare: func(root *cli.CommandBuilder[config]) {
					source := root.Signals.Source(cli.SignalSource[string]{
						Signals: []cli.SignalDescriptor[string]{{
							Signal: "reload", Fidelity: cli.SignalSourceDeliveryFidelityExact,
						}},
						Open: func(context.Context) (cli.SignalStream[string], error) {
							opens.Add(1)
							close(opened)
							return cli.SignalStream[string]{
								Receive: func(ctx context.Context) (cli.SignalNotification[string], error) {
									<-ctx.Done()
									return cli.SignalNotification[string]{}, ctx.Err()
								},
								Close: func() error { closes.Add(1); return nil },
							}, nil
						},
					})
					when := root.Signals.Match.On(source.Signal("reload")).Each()
					if phase == "rule" {
						when = root.Signals.Match.On(source.Signal("reload")).During(cli.SignalPhaseResolution).Each()
						root.Rule.Check("panic-rule", func(context.Context, *config, cli.Dependencies) (bool, error) {
							select {
							case <-opened:
							case <-time.After(2 * time.Second):
								panic("signal source did not open before Rule callback")
							}
							panic(sentinel)
						})
					}
					root.Signals.Policy(when, root.Signals.Action.Ignore())
				},
				Run: func(context.Context, *config) error {
					handlerCalls.Add(1)
					if phase == "handler" {
						panic(sentinel)
					}
					return nil
				},
			}
			app, err := cli.Compile(definition)
			if err != nil {
				t.Fatal(err)
			}
			var recovered any
			func() {
				defer func() { recovered = recover() }()
				_ = app.Run(t.Context(), cli.RunRequest{})
			}()
			if recovered != sentinel {
				t.Fatalf("panic identity = %#v, want sentinel", recovered)
			}
			if opens.Load() != 1 || closes.Load() != 1 {
				t.Fatalf("source open/close = %d/%d, want 1/1", opens.Load(), closes.Load())
			}
			wantHandler := int32(1)
			if phase == "rule" {
				wantHandler = 0
			}
			if handlerCalls.Load() != wantHandler {
				t.Fatalf("handler calls = %d, want %d", handlerCalls.Load(), wantHandler)
			}
		})
	}
}

package conformance

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

// Advanced subscription admission uses the same exact source-boundary proof as
// ordinary Open and later Receive: the first valid structural carrier wins,
// malformed evidence does not stop discovery, and an exhausted frontier keeps
// ordinary source failure.
func TestSignalOverflowBoundarySharesAdvancedSubscribeAdmission(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name     string
		failure  error
		want     cli.DiagnosticCode
		capacity int
	}{
		{"wrapped valid", wrapSourceOverflow(32), cli.DiagnosticSignalOverflow, 3},
		{"last eligible", wrapSourceOverflow(65535), cli.DiagnosticSignalOverflow, 3},
		{"first ineligible", wrapSourceOverflow(65536), cli.DiagnosticSignalSourceFailure, 0},
		{"malformed before valid", errors.Join(&cli.SignalSourceOverflowError{Capacity: 4, Buffered: 2}, &cli.SignalSourceOverflowError{Capacity: 5, Buffered: 5}), cli.DiagnosticSignalOverflow, 5},
		{"As impersonation", sourceOverflowImpersonatorError{}, cli.DiagnosticSignalSourceFailure, 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			var subscribes, closed int
			source := cli.SignalWatchSource[string]{
				Signals: []cli.SignalDescriptor[string]{{Signal: "watched", Fidelity: cli.SignalSourceDeliveryFidelityExact}},
				Subscribe: func(context.Context, cli.SignalWatchRevision, []string) (cli.SignalSubscription[string], error) {
					subscribes++
					return cli.SignalSubscription[string]{Close: func() error { closed++; return nil }}, test.failure
				},
			}
			definition := cli.Definition[struct{}]{
				Name: "advanced-overflow",
				Declare: func(root *cli.CommandBuilder[struct{}]) {
					watched := root.Signals.Source(source).Signal("watched")
					root.Signals.Policy(root.Signals.Match.On(watched).During(cli.SignalPhaseExecution).Each(), root.Signals.Action.Ignore())
				},
				Run: func(context.Context, *struct{}) error { return nil },
			}
			app := clitest.Compile(t, definition)
			result := app.Run(t.Context(), cli.RunRequest{})
			if subscribes != 1 || closed != 0 || !errors.Is(result, test.failure) {
				t.Fatalf("admission subscribes=%d closed=%d failure=%v want=%v", subscribes, closed, result, test.failure)
			}
			report := cli.Diagnostics(result)
			if len(report.Diagnostics) != 1 || report.Diagnostics[0].Code != test.want {
				t.Fatalf("diagnostics = %+v want %v", report.Diagnostics, test.want)
			}
			detail := report.Diagnostics[0].SignalOverflow
			if test.want == cli.DiagnosticSignalOverflow {
				if detail == nil || detail.Boundary != cli.SignalOverflowBoundarySource || detail.EndpointID != 0 ||
					detail.Capacity != test.capacity || detail.Buffered != test.capacity {
					t.Fatalf("overflow detail = %+v", detail)
				}
			} else if detail != nil {
				t.Fatalf("ordinary failure gained overflow detail: %+v", detail)
			}
		})
	}
}

// An accepted notification and its callback remain authoritative before a
// terminal source overflow; source teardown stays independently observable.
func TestSignalSourceOverflowAfterAcceptedNotificationComposesShutdown(t *testing.T) {
	t.Parallel()
	overflow := &cli.SignalSourceOverflowError{Capacity: 6, Buffered: 6}
	cleanup := errors.New("overflow close failure")
	handled := make(chan struct{})
	var callbacks, closed int
	source := cli.SignalSource[string]{
		Signals: []cli.SignalDescriptor[string]{{Signal: "once", Fidelity: cli.SignalSourceDeliveryFidelityExact}},
		Open: func(context.Context) (cli.SignalStream[string], error) {
			first := true
			return cli.SignalStream[string]{
				Receive: func(ctx context.Context) (cli.SignalNotification[string], error) {
					if first {
						first = false
						return cli.SignalNotification[string]{Signal: "once"}, nil
					}
					select {
					case <-handled:
					case <-ctx.Done():
						return cli.SignalNotification[string]{}, ctx.Err()
					}
					return cli.SignalNotification[string]{}, overflow
				},
				Close: func() error { closed++; return cleanup },
			}, nil
		},
	}
	definition := cli.Definition[struct{}]{
		Name: "overflow-shutdown",
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			once := root.Signals.Source(source).Signal("once")
			root.Signals.Policy(root.Signals.Match.On(once).During(cli.SignalPhaseExecution).Each(), root.Signals.Action.Handle(cli.SignalHandler[struct{}]{
				Name: "accepted",
				Handle: func(context.Context, *struct{}, cli.SignalEvent) error {
					callbacks++
					close(handled)
					return nil
				},
			}))
		},
		Run: func(ctx context.Context, _ *struct{}) error {
			<-ctx.Done()
			return context.Cause(ctx)
		},
	}
	app := clitest.Compile(t, definition)
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	result := app.Run(ctx, cli.RunRequest{})
	if callbacks != 1 || closed != 1 {
		t.Fatalf("accepted callback=%d closes=%d", callbacks, closed)
	}
	if !errors.Is(result, overflow) || !errors.Is(result, cleanup) {
		t.Fatalf("overflow/cleanup composition = %v", result)
	}
	report := cli.Diagnostics(result)
	var found int
	for _, diagnostic := range report.Diagnostics {
		if diagnostic.Code != cli.DiagnosticSignalOverflow || diagnostic.SignalOverflow == nil {
			continue
		}
		found++
		detail := diagnostic.SignalOverflow
		if detail.Boundary != cli.SignalOverflowBoundarySource || detail.EndpointID != 0 ||
			detail.Capacity != 6 || detail.Buffered != 6 {
			t.Fatalf("overflow detail = %+v", detail)
		}
	}
	if found != 1 {
		t.Fatalf("source overflow diagnostics = %d diagnostics=%+v", found, report.Diagnostics)
	}
}

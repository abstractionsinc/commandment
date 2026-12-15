package conformance

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestSignalWatchTransitionPreservesIndependentCancellationFailure(t *testing.T) {
	t.Parallel()
	caller := errors.New("caller cancellation")
	independent := errors.New("watch transition failure")
	wrapped := errors.Join(context.Canceled, independent)
	for _, stage := range []struct {
		name  string
		phase cli.SignalPhase
	}{{"execution", cli.SignalPhaseExecution}, {"cleanup", cli.SignalPhaseCleanup}} {
		phase := stage.phase
		for _, tc := range []struct {
			name     string
			failure  error
			retained bool
		}{
			{"bare", context.Canceled, false},
			{"independent", independent, true},
			{"compound", wrapped, true},
		} {
			t.Run(stage.name+"/"+tc.name, func(t *testing.T) {
				t.Parallel()
				ctx, cancel := context.WithCancelCause(t.Context())
				defer cancel(nil)
				var ran atomic.Bool
				var transitions atomic.Int32
				source := cli.SignalWatchSource[string]{
					Signals: []cli.SignalDescriptor[string]{{Signal: "watched", Fidelity: cli.SignalSourceDeliveryFidelityExact}},
					Subscribe: func(context.Context, cli.SignalWatchRevision, []string) (cli.SignalSubscription[string], error) {
						setWatch := func(context.Context, cli.SignalWatchRevision, []string) error {
							if transitions.Add(1) == 1 && phase == cli.SignalPhaseCleanup {
								return nil
							}
							cancel(caller)
							return tc.failure
						}
						events := make(chan cli.SignalSubscriptionEvent[string])
						subscription := cli.SignalSubscription[string]{SetWatch: setWatch, Events: events, Close: func() error { close(events); return nil }}
						return subscription, nil
					},
				}
				definition := cli.Definition[struct{}]{
					Name: "watch-cancellation",
					Declare: func(root *cli.CommandBuilder[struct{}]) {
						watched := root.Signals.Source(source).Signal("watched")
						root.Signals.Policy(root.Signals.Match.On(watched).During(cli.SignalPhaseResolution, cli.SignalPhaseExecution, cli.SignalPhaseCleanup).Each(), root.Signals.Action.Ignore())
					},
					Run: func(context.Context, *struct{}) error { ran.Store(true); return nil },
				}
				app := clitest.Compile(t, definition)
				request := cli.RunRequest{}
				result := app.Run(ctx, request)
				if !errors.Is(result, caller) || errors.Is(result, tc.failure) != tc.retained {
					t.Fatalf("caller retained=%v callback retained=%v want=%v error=%v", errors.Is(result, caller), errors.Is(result, tc.failure), tc.retained, result)
				}
				if tc.retained {
					branches, ok := result.(interface{ Unwrap() []error })
					if !ok {
						t.Fatalf("expected independent aggregate, got %T", result)
					}
					ordered := branches.Unwrap()
					if len(ordered) < 2 || !errors.Is(ordered[0], tc.failure) || ordered[len(ordered)-1] != caller { //nolint:err113,errorlint // Exact canonical caller slot.
						t.Fatal("callback failure must precede caller cancellation")
					}
				}
				if ran.Load() != (phase == cli.SignalPhaseCleanup) {
					t.Fatalf("handler ran=%v phase=%v", ran.Load(), phase)
				}
			})
		}
	}
}

func TestSignalSourceRetainsSettledReceiveFailureOnCancellation(t *testing.T) {
	t.Parallel()
	caller := errors.New("caller cancellation")
	live := errors.New("independent live source failure")
	cleanup := errors.New("independent source cleanup failure")
	for _, tc := range []struct {
		name    string
		failure error
		retain  bool
	}{
		{"bare", context.Canceled, false},
		{"policy wrapper", cli.WithExitCode(context.Canceled, 37), true},
		{"independent", live, true},
		{"compound", errors.Join(context.Canceled, live), true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			ctx, cancel := context.WithCancelCause(t.Context())
			defer cancel(nil)
			entered := make(chan struct{})
			release := make(chan struct{})
			var closed atomic.Int32
			source := cli.SignalSource[string]{
				Signals: []cli.SignalDescriptor[string]{{Signal: "watched", Fidelity: cli.SignalSourceDeliveryFidelityExact}},
				Open: func(context.Context) (cli.SignalStream[string], error) {
					stream := cli.SignalStream[string]{
						Receive: func(ctx context.Context) (cli.SignalNotification[string], error) {
							close(entered)
							<-ctx.Done()
							<-release
							return cli.SignalNotification[string]{}, tc.failure
						},
						Close: func() error { closed.Add(1); close(release); return cleanup },
					}
					return stream, nil
				},
			}
			definition := cli.Definition[struct{}]{
				Name: "receive-cancellation",
				Declare: func(root *cli.CommandBuilder[struct{}]) {
					watched := root.Signals.Source(source).Signal("watched")
					root.Signals.Policy(root.Signals.Match.On(watched).During(cli.SignalPhaseExecution).Each(), root.Signals.Action.Ignore())
				},
				Run: func(context.Context, *struct{}) error { <-entered; cancel(caller); return nil },
			}
			app := clitest.Compile(t, definition)
			request := cli.RunRequest{}
			result := app.Run(ctx, request)
			if !errors.Is(result, caller) || !errors.Is(result, cleanup) || errors.Is(result, tc.failure) != tc.retain || closed.Load() != 1 {
				t.Fatalf("caller=%v cleanup=%v live=%v want live=%v close=%d", errors.Is(result, caller), errors.Is(result, cleanup), errors.Is(result, tc.failure), tc.retain, closed.Load())
			}
			branches, ok := result.(interface{ Unwrap() []error })
			if !ok {
				t.Fatalf("want ordered aggregate, got %T", result)
			}
			ordered := branches.Unwrap()
			want := 2
			if tc.retain {
				want = 3
			}
			if len(ordered) != want || !errors.Is(ordered[want-2], cleanup) || ordered[want-1] != caller { //nolint:err113,errorlint // Exact caller slot.
				t.Fatalf("wrong source/cleanup/caller order: %v", ordered)
			}
			if tc.retain && !errors.Is(ordered[0], tc.failure) {
				t.Fatal("live failure must precede cleanup")
			}
		})
	}
}

type sourceFailureError struct{ calls int }

func (*sourceFailureError) Error() string { return "cyclic source failure" }
func (e *sourceFailureError) Unwrap() error {
	e.calls++
	if e.calls > 200000 {
		panic("unbounded source failure discovery")
	}
	return e
}

type sourceOverflowError struct{ cause error }

func (*sourceOverflowError) Error() string   { return "source wrapper" }
func (e *sourceOverflowError) Unwrap() error { return e.cause }
func wrapSourceOverflow(depth int) error {
	var failure error = &cli.SignalSourceOverflowError{Capacity: 3, Buffered: 3}
	for range depth {
		failure = &sourceOverflowError{cause: failure}
	}
	return failure
}

type sourceOverflowImpersonatorError struct{}

func (sourceOverflowImpersonatorError) Error() string { return "not a structural overflow" }
func (sourceOverflowImpersonatorError) As(target any) bool {
	if value, ok := target.(**cli.SignalSourceOverflowError); ok {
		*value = &cli.SignalSourceOverflowError{Capacity: 7, Buffered: 7}
		return true
	}
	return false
}

func TestSignalSourceFailureDiscoveryPreservesExactStructuralEvidence(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name     string
		failure  error
		code     cli.DiagnosticCode
		capacity int
	}{
		{"wrapped overflow", errors.Join(errors.New("independent detail"), &cli.SignalSourceOverflowError{Capacity: 3, Buffered: 3}), cli.DiagnosticSignalOverflow, 3},
		{"invalid overflow", &cli.SignalSourceOverflowError{Capacity: 3, Buffered: 2}, cli.DiagnosticSignalSourceFailure, 0},
		{"valid after invalid", errors.Join(&cli.SignalSourceOverflowError{Capacity: 3, Buffered: 2}, &cli.SignalSourceOverflowError{Capacity: 4, Buffered: 4}), cli.DiagnosticSignalOverflow, 4},
		{"deep overflow", wrapSourceOverflow(4096), cli.DiagnosticSignalOverflow, 3},
		{"last eligible", wrapSourceOverflow(65535), cli.DiagnosticSignalOverflow, 3},
		{"first ineligible", wrapSourceOverflow(65536), cli.DiagnosticSignalSourceFailure, 0},
		{"spoof", sourceOverflowImpersonatorError{}, cli.DiagnosticSignalSourceFailure, 0},
		{"cycle", &sourceFailureError{}, cli.DiagnosticSignalSourceFailure, 0},
		{"cyclic sibling", errors.Join(&sourceFailureError{}, &cli.SignalSourceOverflowError{Capacity: 4, Buffered: 4}), cli.DiagnosticSignalOverflow, 4},
		{"fair first evidence", errors.Join(wrapSourceOverflow(128), &cli.SignalSourceOverflowError{Capacity: 4, Buffered: 4}), cli.DiagnosticSignalOverflow, 4},
		{"canonical first evidence", errors.Join(wrapSourceOverflow(2), &cli.SignalSourceOverflowError{Capacity: 4, Buffered: 4}), cli.DiagnosticSignalOverflow, 3},
		{"unknown counts", &cli.SignalSourceOverflowError{}, cli.DiagnosticSignalOverflow, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			caller := errors.New("caller cancellation")
			ctx, cancel := context.WithCancelCause(t.Context())
			defer cancel(nil)
			entered := make(chan struct{})
			source := cli.SignalSource[string]{
				Signals: []cli.SignalDescriptor[string]{{Signal: "watched", Fidelity: cli.SignalSourceDeliveryFidelityExact}},
				Open: func(context.Context) (cli.SignalStream[string], error) {
					stream := cli.SignalStream[string]{Receive: func(ctx context.Context) (cli.SignalNotification[string], error) {
						close(entered)
						<-ctx.Done()
						return cli.SignalNotification[string]{}, tc.failure
					}}
					return stream, nil
				},
			}
			definition := cli.Definition[struct{}]{
				Name: "structural-source-failure",
				Declare: func(root *cli.CommandBuilder[struct{}]) {
					watched := root.Signals.Source(source).Signal("watched")
					root.Signals.Policy(root.Signals.Match.On(watched).During(cli.SignalPhaseExecution).Each(), root.Signals.Action.Ignore())
				},
				Run: func(context.Context, *struct{}) error { <-entered; cancel(caller); return nil },
			}
			app := clitest.Compile(t, definition)
			request := cli.RunRequest{}
			result := app.Run(ctx, request)
			// Use bounded diagnostics and exact aggregate inspection instead of
			// unbounded application matching against the cyclic negative control.
			report := cli.Diagnostics(result)
			if len(report.Diagnostics) != 1 || report.Diagnostics[0].Code != tc.code {
				t.Fatalf("diagnostics=%v want %v", report.Diagnostics, tc.code)
			}
			detail := report.Diagnostics[0].SignalOverflow
			if tc.code == cli.DiagnosticSignalOverflow {
				if detail == nil || detail.Boundary != cli.SignalOverflowBoundarySource || detail.EndpointID != 0 || detail.Capacity != tc.capacity || detail.Buffered != tc.capacity {
					t.Fatalf("wrong overflow evidence: %+v", detail)
				}
			} else if detail != nil {
				t.Fatalf("ordinary failure has overflow evidence: %+v", detail)
			}
			branches, ok := result.(interface{ Unwrap() []error })
			if !ok {
				t.Fatalf("expected independent aggregate, got %T", result)
			}
			ordered := branches.Unwrap()
			if len(ordered) != 2 || ordered[1] != caller { //nolint:err113,errorlint // Exact canonical caller branch.
				t.Fatal("caller cause missing or out of order")
			}
			if tc.name != "cycle" && !errors.Is(ordered[0], tc.failure) {
				t.Fatal("source cause lost")
			}
		})
	}
}

func TestAdvancedSourceRetainsTerminalFailureDuringClose(t *testing.T) {
	t.Parallel()
	caller := errors.New("caller cancellation")
	live := errors.New("terminal advanced source failure")
	cleanup := errors.New("advanced Close failure")
	for _, tc := range []struct {
		name    string
		failure error
		retain  bool
	}{
		{"bare", context.Canceled, false},
		{"independent", live, true},
		{"compound", errors.Join(context.Canceled, live), true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			ctx, cancel := context.WithCancelCause(t.Context())
			defer cancel(nil)
			var closed atomic.Int32
			source := cli.SignalWatchSource[string]{
				Signals: []cli.SignalDescriptor[string]{{Signal: "watched", Fidelity: cli.SignalSourceDeliveryFidelityExact}},
				Subscribe: func(_ context.Context, revision cli.SignalWatchRevision, _ []string) (cli.SignalSubscription[string], error) {
					events := make(chan cli.SignalSubscriptionEvent[string], 1)
					setWatch := func(_ context.Context, next cli.SignalWatchRevision, _ []string) error { revision = next; return nil }
					subscription := cli.SignalSubscription[string]{SetWatch: setWatch, Events: events, Close: func() error {
						closed.Add(1)
						events <- cli.SignalSubscriptionEvent[string]{Kind: cli.SignalSubscriptionEventFailure, Revision: revision, Err: tc.failure}
						close(events)
						return cleanup
					}}
					return subscription, nil
				},
			}
			definition := cli.Definition[struct{}]{
				Name: "advanced-cancellation",
				Declare: func(root *cli.CommandBuilder[struct{}]) {
					watched := root.Signals.Source(source).Signal("watched")
					root.Signals.Policy(root.Signals.Match.On(watched).During(cli.SignalPhaseExecution).Each(), root.Signals.Action.Ignore())
				},
				Run: func(context.Context, *struct{}) error { cancel(caller); return nil },
			}
			app := clitest.Compile(t, definition)
			request := cli.RunRequest{}
			result := app.Run(ctx, request)
			if !errors.Is(result, caller) || !errors.Is(result, cleanup) || errors.Is(result, tc.failure) != tc.retain || closed.Load() != 1 {
				t.Fatalf("cause preservation failed: live=%v close=%v caller=%v closed=%d", errors.Is(result, tc.failure), errors.Is(result, cleanup), errors.Is(result, caller), closed.Load())
			}
			branches, ok := result.(interface{ Unwrap() []error })
			if !ok {
				t.Fatalf("expected ordered branches, got %T", result)
			}
			ordered := branches.Unwrap()
			want := 2
			if tc.retain {
				want = 3
			}
			if len(ordered) != want || !errors.Is(ordered[want-2], cleanup) || ordered[want-1] != caller { //nolint:err113,errorlint // Exact caller slot.
				t.Fatalf("wrong source/cleanup/caller order: %v", ordered)
			}
			if tc.retain && !errors.Is(ordered[0], tc.failure) {
				t.Fatal("terminal source failure must precede cleanup")
			}
		})
	}
}

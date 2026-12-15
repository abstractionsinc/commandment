package conformance

import (
	"context"
	"errors"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestAdvancedSignalSourceUsesTypedWatchAndSameReraiseLaw(t *testing.T) {
	t.Parallel()
	source, control := clitest.SignalWatchSource(clitest.SignalWatchSourceOptions[string]{
		Signals: []cli.SignalDescriptor[string]{
			exactStringSignal(signalSignalNativeTerminate, cli.SignalSourceCapabilityReraise),
		},
	})
	var semantic cli.Signal
	definition := cli.Definition[declarativeSignalConfig]{
		Name: "advanced-reraise",
		Declare: func(root *cli.CommandBuilder[declarativeSignalConfig]) {
			registered := root.Signals.Source(source)
			semantic = registered.Signal(signalSignalNativeTerminate)
			root.Signals.Policy(
				root.Signals.Match.On(semantic).During(cli.SignalPhaseExecution).Each(),
				root.Signals.Action.Reraise(),
			)
		},
		Run: func(ctx context.Context, _ *declarativeSignalConfig) error {
			<-ctx.Done()
			return ctx.Err()
		},
	}
	app := clitest.Compile(t, definition)
	done := make(chan error, 1)
	go func() { done <- app.Run(t.Context(), cli.RunRequest{}) }()
	watchCtx, cancelWatch := context.WithTimeout(t.Context(), 2*time.Second)
	watch, present, watchErr := control.WatchStates(watchCtx, 0)
	cancelWatch()
	if watchErr != nil || !present {
		t.Fatalf("advanced signal source did not subscribe: %t, %v", present, watchErr)
	}
	if watch.Revision == 0 || !slices.Equal(watch.Signals, []string{signalSignalNativeTerminate}) {
		t.Fatalf("initial watch = %#v", watch)
	}
	if err := control.Notify(
		cli.SignalNotification[string]{
			Signal: signalSignalNativeTerminate,
			Origin: cli.SignalOriginRuntime,
		},
	); err != nil {
		t.Fatal(err)
	}
	observeCtx, cancelObserve := context.WithTimeout(t.Context(), 2*time.Second)
	got, ok, observeErr := control.Reraises(observeCtx, 0)
	cancelObserve()
	if observeErr != nil || !ok || got != signalSignalNativeTerminate {
		t.Fatalf("advanced source-native Reraise = %q, %t, %v", got, ok, observeErr)
	}
	err := <-done
	var termination *cli.SignalTermination
	if !errors.As(err, &termination) || termination.Signal != semantic {
		t.Fatalf("Run() error = %#v, want semantic SignalTermination", err)
	}
	select {
	case <-control.Closed():
	case <-time.After(2 * time.Second):
		t.Fatal("advanced signal source did not close")
	}
}

func TestSignalSourceReraiseDeclarationValidation(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		source cli.SignalSource[string]
	}{
		{
			name: "advertised without callback",
			source: cli.SignalSource[string]{
				Signals: []cli.SignalDescriptor[string]{exactStringSignal("a", cli.SignalSourceCapabilityReraise)},
				Open: func(context.Context) (cli.SignalStream[string], error) {
					stream := cli.SignalStream[string]{
						Receive: func(ctx context.Context) (cli.SignalNotification[string], error) {
							<-ctx.Done()
							return cli.SignalNotification[string]{}, ctx.Err()
						},
					}
					return stream, nil
				},
			},
		},
		{
			name: "callback without advertisement",
			source: cli.SignalSource[string]{
				Signals: []cli.SignalDescriptor[string]{exactStringSignal("a", 0)},
				Open: func(context.Context) (cli.SignalStream[string], error) {
					stream := cli.SignalStream[string]{
						Receive: func(ctx context.Context) (cli.SignalNotification[string], error) {
							<-ctx.Done()
							return cli.SignalNotification[string]{}, ctx.Err()
						},
					}
					return stream, nil
				},
				Reraise: func(context.Context, string) error { return nil },
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			definition := cli.Definition[declarativeSignalConfig]{
				Name: "invalid-source",
				Declare: func(root *cli.CommandBuilder[declarativeSignalConfig]) {
					root.Signals.Source(test.source)
				},
			}
			_, err := cli.Compile(definition)
			if err == nil {
				t.Fatal("Compile accepted invalid Reraise source declaration")
			}
			clitest.Diagnostics(err).Require(t, clitest.Diagnostic(cli.DiagnosticInvalidDeclaration).Present())
		})
	}
}

func TestSignalReraisePolicyRejectsMixedCapabilitiesAtCompile(t *testing.T) {
	t.Parallel()
	source := cli.SignalSource[string]{
		Signals: []cli.SignalDescriptor[string]{
			exactStringSignal("reraisable", cli.SignalSourceCapabilityReraise),
			exactStringSignal("plain", 0),
		},
		Open: func(context.Context) (cli.SignalStream[string], error) {
			stream := cli.SignalStream[string]{
				Receive: func(ctx context.Context) (cli.SignalNotification[string], error) {
					<-ctx.Done()
					return cli.SignalNotification[string]{}, ctx.Err()
				},
			}
			return stream, nil
		},
		Reraise: func(context.Context, string) error { return nil },
	}
	definition := cli.Definition[declarativeSignalConfig]{
		Name: "mixed-reraise",
		Declare: func(root *cli.CommandBuilder[declarativeSignalConfig]) {
			registered := root.Signals.Source(source)
			root.Signals.Policy(
				root.Signals.Match.On(registered.Signal("reraisable"), registered.Signal("plain")).Each(),
				root.Signals.Action.Reraise(),
			)
		},
	}
	_, err := cli.Compile(definition)
	if err == nil {
		t.Fatal("Compile accepted Reraise selector containing a non-reraisable signal")
	}
	clitest.Diagnostics(err).Require(t, clitest.Diagnostic(cli.DiagnosticInvalidDeclaration).Present())
}

func TestProviderReraisePolicyRejectsAtomicBatchBeforeActivation(t *testing.T) {
	t.Parallel()
	source := cli.SignalSource[string]{
		Signals: []cli.SignalDescriptor[string]{
			exactStringSignal("reraisable", cli.SignalSourceCapabilityReraise),
			exactStringSignal("plain", 0),
		},
		Open: func(context.Context) (cli.SignalStream[string], error) {
			stream := cli.SignalStream[string]{
				Receive: func(ctx context.Context) (cli.SignalNotification[string], error) {
					<-ctx.Done()
					return cli.SignalNotification[string]{}, ctx.Err()
				},
			}
			return stream, nil
		},
		Reraise: func(context.Context, string) error { return nil },
	}
	definition := cli.Definition[declarativeSignalConfig]{
		Name: "provider-reraise",
		Declare: func(root *cli.CommandBuilder[declarativeSignalConfig]) {
			registered := root.Signals.Source(source)
			plain := registered.Signal("plain")
			root.Subcommands.CommandsFrom(
				func(_ context.Context, batch *cli.CommandBatch[declarativeSignalConfig]) error {
					batch.Command(cli.Command[declarativeSignalConfig]{
						Name: signalSignalNativeDynamic,
						Declare: func(command *cli.CommandBuilder[declarativeSignalConfig]) {
							command.Signals.Policy(
								command.Signals.Match.On(plain).Each(),
								command.Signals.Action.Reraise(),
							)
						},
					})
					return nil
				},
			)
		},
	}
	app := clitest.Compile(t, definition)
	inspection, err := app.Inspect(t.Context(), cli.InspectionRequest{})
	if err == nil || inspection.Status != cli.InspectionStatusRejected {
		t.Fatalf("Inspect() = status %v err %v, want rejected provider batch", inspection.Status, err)
	}
	if len(inspection.Selection.Command.Path) != 1 {
		t.Fatalf("rejected provider batch changed active command path: %#v", inspection.Selection.Command)
	}
}

// The public execution/cleanup phase handoff is the observable SetWatch
// transition. Keep both source owners in one application, with a newly
// required ordinary source only in Cleanup.
func signalTransitionApp(t *testing.T, advanced cli.SignalWatchSource[string], ordinary cli.SignalSource[string]) cli.Application {
	t.Helper()
	definition := cli.Definition[struct{}]{Name: "alienctl", Declare: func(root *cli.CommandBuilder[struct{}]) {
		watched := root.Signals.Source(advanced).Signal("watched")
		late := root.Signals.Source(ordinary).Signal("late")
		root.Signals.Policy(root.Signals.Match.On(watched).During(cli.SignalPhaseExecution, cli.SignalPhaseCleanup).Each(), root.Signals.Action.Ignore())
		root.Signals.Policy(root.Signals.Match.On(late).During(cli.SignalPhaseCleanup).Each(), root.Signals.Action.Ignore())
	}, Run: func(context.Context, *struct{}) error { return nil }}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatal(err)
	}
	return app
}

func passiveSignalSubscription(setWatch cli.SignalSetWatch[string], closeFn cli.SignalClose) cli.SignalSubscription[string] {
	events := make(chan cli.SignalSubscriptionEvent[string])
	return cli.SignalSubscription[string]{SetWatch: setWatch, Events: events, Close: func() error {
		close(events)
		if closeFn != nil {
			return closeFn()
		}
		return nil
	}}
}

func TestSignalWatchFailedRepeatedSetWatchPreservesOldRevision(t *testing.T) {
	t.Parallel()
	rejected := errors.New("watch transition rejected")
	var firstRevision, proposedRevision cli.SignalWatchRevision
	var opened, closed atomic.Int32
	advanced := cli.SignalWatchSource[string]{Signals: []cli.SignalDescriptor[string]{sourceSignalDescriptor("watched")}, Subscribe: func(_ context.Context, revision cli.SignalWatchRevision, _ []string) (cli.SignalSubscription[string], error) {
		firstRevision = revision
		return passiveSignalSubscription(func(_ context.Context, next cli.SignalWatchRevision, _ []string) error {
			proposedRevision = next
			return rejected
		}, nil), nil
	}}
	ordinary := cli.SignalSource[string]{Signals: []cli.SignalDescriptor[string]{sourceSignalDescriptor("late")}, Open: func(context.Context) (cli.SignalStream[string], error) {
		opened.Add(1)
		return cancellableSignalStream(func() error { closed.Add(1); return nil }), nil
	}}
	app := signalTransitionApp(t, advanced, ordinary)
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	err := app.Run(ctx, cli.RunRequest{})
	if !errors.Is(err, rejected) || firstRevision == 0 || proposedRevision <= firstRevision || opened.Load() != 1 || closed.Load() != 1 {
		t.Fatalf("transition err=%v revisions=%d -> %d opened=%d closed=%d", err, firstRevision, proposedRevision, opened.Load(), closed.Load())
	}
}

func TestSignalWatchTransitionRollbackRetainsCleanupFailure(t *testing.T) {
	t.Parallel()
	rejected := errors.New("advanced watch transition rejected")
	cleanup := errors.New("fresh source close failure")
	var opened, closed atomic.Int32
	advanced := cli.SignalWatchSource[string]{Signals: []cli.SignalDescriptor[string]{sourceSignalDescriptor("watched")}, Subscribe: func(context.Context, cli.SignalWatchRevision, []string) (cli.SignalSubscription[string], error) {
		return passiveSignalSubscription(func(context.Context, cli.SignalWatchRevision, []string) error { return rejected }, nil), nil
	}}
	ordinary := cli.SignalSource[string]{Signals: []cli.SignalDescriptor[string]{sourceSignalDescriptor("late")}, Open: func(context.Context) (cli.SignalStream[string], error) {
		opened.Add(1)
		return cancellableSignalStream(func() error {
			closed.Add(1)
			return cleanup
		}), nil
	}}
	app := signalTransitionApp(t, advanced, ordinary)
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	err := app.Run(ctx, cli.RunRequest{})
	if !errors.Is(err, rejected) || !errors.Is(err, cleanup) {
		t.Fatalf("transition lost primary or cleanup cause: %v", err)
	}
	if gotOpen, gotClose := opened.Load(), closed.Load(); gotOpen != 1 || gotClose != 1 {
		t.Fatalf("transition stream lifecycle opened=%d closed=%d, want one of each", gotOpen, gotClose)
	}
}

func TestSignalWatchSetWatchCannotRegisterReaderAfterClose(t *testing.T) {
	t.Parallel()
	entered, release := make(chan struct{}), make(chan struct{})
	var opened, closed atomic.Int32
	advanced := cli.SignalWatchSource[string]{Signals: []cli.SignalDescriptor[string]{sourceSignalDescriptor("watched")}, Subscribe: func(context.Context, cli.SignalWatchRevision, []string) (cli.SignalSubscription[string], error) {
		return passiveSignalSubscription(func(ctx context.Context, _ cli.SignalWatchRevision, _ []string) error {
			close(entered)
			<-release
			return ctx.Err()
		}, nil), nil
	}}
	ordinary := cli.SignalSource[string]{Signals: []cli.SignalDescriptor[string]{sourceSignalDescriptor("late")}, Open: func(context.Context) (cli.SignalStream[string], error) {
		opened.Add(1)
		return cancellableSignalStream(func() error { closed.Add(1); return nil }), nil
	}}
	app := signalTransitionApp(t, advanced, ordinary)
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- app.Run(ctx, cli.RunRequest{}) }()
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		cancel()
		t.Fatal("cleanup SetWatch was not reached")
	}
	cancel()
	close(release)
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("cancellation during SetWatch=%v", err)
		}
		if opened.Load() != 1 || closed.Load() != 1 {
			t.Fatalf("abandoned ordinary stream opened=%d closed=%d", opened.Load(), closed.Load())
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Run did not close after in-flight SetWatch")
	}
}

func TestSignalWatchCloseJoinsInFlightOpen(t *testing.T) {
	t.Parallel()
	entered, release := make(chan struct{}), make(chan struct{})
	cleanup := errors.New("late Open stream close failure")
	advanced := cli.SignalWatchSource[string]{Signals: []cli.SignalDescriptor[string]{sourceSignalDescriptor("watched")}, Subscribe: func(context.Context, cli.SignalWatchRevision, []string) (cli.SignalSubscription[string], error) {
		return passiveSignalSubscription(func(context.Context, cli.SignalWatchRevision, []string) error { return nil }, nil), nil
	}}
	ordinary := cli.SignalSource[string]{Signals: []cli.SignalDescriptor[string]{sourceSignalDescriptor("late")}, Open: func(context.Context) (cli.SignalStream[string], error) {
		close(entered)
		<-release
		return cancellableSignalStream(func() error { return cleanup }), nil
	}}
	app := signalTransitionApp(t, advanced, ordinary)
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- app.Run(ctx, cli.RunRequest{}) }()
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		cancel()
		t.Fatal("late source Open was not reached")
	}
	cancel()
	close(release)
	select {
	case err := <-done:
		if !errors.Is(err, cleanup) {
			t.Fatalf("in-flight Open cleanup cause=%v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Close did not join in-flight Open")
	}
}

func TestSignalWatchCloseJoinsInFlightSubscribe(t *testing.T) {
	t.Parallel()
	entered, release := make(chan struct{}), make(chan struct{})
	cleanup := errors.New("late Subscribe close failure")
	first := cli.SignalSource[string]{
		Signals: []cli.SignalDescriptor[string]{sourceSignalDescriptor("watched")},
		Open:    func(context.Context) (cli.SignalStream[string], error) { return cancellableSignalStream(nil), nil },
	}
	late := cli.SignalWatchSource[string]{Signals: []cli.SignalDescriptor[string]{sourceSignalDescriptor("late")}, Subscribe: func(context.Context, cli.SignalWatchRevision, []string) (cli.SignalSubscription[string], error) {
		close(entered)
		<-release
		return passiveSignalSubscription(func(context.Context, cli.SignalWatchRevision, []string) error { return nil }, func() error { return cleanup }), nil
	}}
	definition := cli.Definition[struct{}]{Name: "alienctl", Declare: func(root *cli.CommandBuilder[struct{}]) {
		early := root.Signals.Source(first).Signal("watched")
		later := root.Signals.Source(late).Signal("late")
		root.Signals.Policy(root.Signals.Match.On(early).During(cli.SignalPhaseExecution).Each(), root.Signals.Action.Ignore())
		root.Signals.Policy(root.Signals.Match.On(later).During(cli.SignalPhaseCleanup).Each(), root.Signals.Action.Ignore())
	}, Run: func(context.Context, *struct{}) error { return nil }}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- app.Run(ctx, cli.RunRequest{}) }()
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		cancel()
		t.Fatal("late Subscribe was not reached")
	}
	cancel()
	close(release)
	select {
	case err := <-done:
		if !errors.Is(err, cleanup) {
			t.Fatalf("in-flight Subscribe cleanup cause=%v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Close did not join in-flight Subscribe")
	}
}

// A subscription event carries the revision that governed its source-side
// acceptance. A later, already accepted revision cannot be followed by an
// older revision, even when the signal and policy are otherwise identical.
func TestSignalWatchRejectsRegressiveReceivedRevisionBeforeLateDispatch(t *testing.T) {
	t.Parallel()
	type config struct{}
	events := make(chan cli.SignalSubscriptionEvent[string], 3)
	initial := make(chan cli.SignalWatchRevision, 1)
	transition := make(chan cli.SignalWatchRevision, 1)
	handled := make(chan cli.SignalEvent, 3)
	var closed atomic.Int32
	source := newWatchSourceFixture("watched", events, initial, transition, &closed)
	definition := cli.Definition[config]{
		Name: "revision-order", Help: cli.HelpConfig{Disabled: true},
		Declare: func(root *cli.CommandBuilder[config]) {
			watched := root.Signals.Source(source).Signal("watched")
			handler := cli.SignalHandler[config]{Name: "record", Handle: func(_ context.Context, _ *config, event cli.SignalEvent) error {
				handled <- event
				return nil
			}}
			// Resolution permits Ignore/Cancel, not Handle. Keep the source
			// watched across both phases through separate valid policies.
			root.Signals.Policy(root.Signals.Match.On(watched).During(cli.SignalPhaseResolution).Each(), root.Signals.Action.Ignore())
			root.Signals.Policy(root.Signals.Match.On(watched).During(cli.SignalPhaseExecution).Each(), root.Signals.Action.Handle(handler))
		},
		Run: func(ctx context.Context, _ *config) error { <-ctx.Done(); return ctx.Err() },
	}
	app := clitest.Compile(t, definition)
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- app.Run(ctx, cli.RunRequest{}) }()
	var first, second cli.SignalWatchRevision
	select {
	case first = <-initial:
	case <-ctx.Done():
		t.Fatal("advanced source did not subscribe")
	}
	select {
	case second = <-transition:
	case <-ctx.Done():
		t.Fatal("advanced source did not establish execution watch")
	}
	if first == 0 || second <= first {
		t.Fatalf("watch revisions %d -> %d, want a monotonic transition", first, second)
	}
	notify := func(revision cli.SignalWatchRevision) {
		events <- cli.SignalSubscriptionEvent[string]{
			Kind: cli.SignalSubscriptionEventNotification, Revision: revision,
			Notification: cli.SignalNotification[string]{Signal: "watched", Origin: cli.SignalOriginRuntime},
		}
	}
	// The first notification is known to have been dispatched before the
	// regressive event is even emitted. No elapsed-time batch assumption is used.
	notify(second)
	select {
	case event := <-handled:
		if event.Phase != cli.SignalPhaseExecution || event.BatchSize != 1 {
			t.Fatalf("accepted event = %#v, want one execution occurrence", event)
		}
	case err := <-done:
		t.Fatalf("Run ended before accepted event was handled: %v", err)
	case <-ctx.Done():
		t.Fatal("first accepted signal was not dispatched")
	}
	notify(first)
	notify(second) // must not dispatch after terminal revision rejection
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("Run accepted a regressive received-watch revision")
		}
		found := false
		for _, diagnostic := range cli.Diagnostics(err).Diagnostics {
			if diagnostic.Code == cli.DiagnosticSignalSourceFailure {
				found = true
			}
		}
		if !found {
			t.Fatalf("regressive revision error = %v; diagnostics = %#v, want signal-source-failure", err, cli.Diagnostics(err).Diagnostics)
		}
	case <-ctx.Done():
		t.Fatal("regressive revision did not terminate Run")
	}
	if closed.Load() != 1 {
		t.Fatalf("subscription Close calls = %d, want one", closed.Load())
	}
	select {
	case late := <-handled:
		t.Fatalf("dispatched signal after regressive revision: %#v", late)
	default:
	}
}

// An advanced subscription reports source overflow through its terminal event,
// not through an endpoint or routing overflow. Events queued after that
// terminal boundary must not be dispatched, even at the accepted revision.
func TestSignalWatchSourceOverflowRetainsBoundaryAndStopsLateDispatch(t *testing.T) {
	t.Parallel()
	overflow := &cli.SignalSourceOverflowError{Capacity: 3, Buffered: 3}
	events := make(chan cli.SignalSubscriptionEvent[string], 3)
	initial := make(chan cli.SignalWatchRevision, 1)
	transition := make(chan cli.SignalWatchRevision, 1)
	handled := make(chan cli.SignalEvent, 2)
	var closed atomic.Int32
	var watchedSignal cli.Signal
	source := newWatchSourceFixture("overflow", events, initial, transition, &closed)
	definition := cli.Definition[struct{}]{
		Name: "advanced-overflow", Help: cli.HelpConfig{Disabled: true},
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			watchedSignal = root.Signals.Source(source).Signal("overflow")
			root.Signals.Policy(root.Signals.Match.On(watchedSignal).During(cli.SignalPhaseResolution).Each(), root.Signals.Action.Ignore())
			root.Signals.Policy(root.Signals.Match.On(watchedSignal).During(cli.SignalPhaseExecution).Each(), root.Signals.Action.Handle(cli.SignalHandler[struct{}]{
				Name: "observe", Handle: func(_ context.Context, _ *struct{}, event cli.SignalEvent) error {
					handled <- event
					return nil
				},
			}))
		},
		Run: func(ctx context.Context, _ *struct{}) error { <-ctx.Done(); return ctx.Err() },
	}
	app := clitest.Compile(t, definition)
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- app.Run(ctx, cli.RunRequest{}) }()
	var first, second cli.SignalWatchRevision
	select {
	case first = <-initial:
	case <-ctx.Done():
		t.Fatal("advanced overflow subscription did not open")
	}
	select {
	case second = <-transition:
	case <-ctx.Done():
		t.Fatal("execution watch was not committed")
	}
	if first == 0 || second <= first {
		t.Fatalf("watch revisions = %d -> %d; want increasing revisions", first, second)
	}
	notify := cli.SignalSubscriptionEvent[string]{
		Kind: cli.SignalSubscriptionEventNotification, Revision: second,
		Notification: cli.SignalNotification[string]{Signal: "overflow", Origin: cli.SignalOriginRuntime},
	}
	events <- notify
	select {
	case event := <-handled:
		if event.Signal != watchedSignal || event.Phase != cli.SignalPhaseExecution || event.BatchSize != 1 {
			t.Fatalf("first accepted watch event = %#v", event)
		}
	case err := <-done:
		t.Fatalf("Run completed before the first accepted notification: %v", err)
	case <-ctx.Done():
		t.Fatal("first accepted notification was not handled")
	}
	events <- cli.SignalSubscriptionEvent[string]{Kind: cli.SignalSubscriptionEventFailure, Revision: second, Err: overflow}
	events <- notify // queued after terminal failure; it must not dispatch
	select {
	case err := <-done:
		if !errors.Is(err, overflow) {
			t.Fatalf("Run lost advanced source overflow: %v", err)
		}
		found := false
		for _, diagnostic := range cli.Diagnostics(err).Diagnostics {
			if diagnostic.Code != cli.DiagnosticSignalOverflow {
				continue
			}
			got := diagnostic.SignalOverflow
			if got == nil || got.Boundary != cli.SignalOverflowBoundarySource || got.EndpointID != 0 || got.Capacity != 3 || got.Buffered != 3 {
				t.Fatalf("advanced source overflow diagnostic = %#v, want source/zero-endpoint/3/3", diagnostic)
			}
			found = true
		}
		if !found {
			t.Fatalf("advanced source overflow had no structured overflow diagnostic: %#v", cli.Diagnostics(err).Diagnostics)
		}
	case <-ctx.Done():
		t.Fatal("terminal advanced source overflow did not settle Run")
	}
	if got := closed.Load(); got != 1 {
		t.Fatalf("advanced subscription Close calls = %d, want 1", got)
	}
	select {
	case late := <-handled:
		t.Fatalf("advanced source dispatched notification after overflow: %#v", late)
	default:
	}
}

// A failed final Execution watch transition must not expose the prepared
// endpoint or execution configuration to application middleware or Run.
// Private binding restoration is owned by the internal endpoint lifecycle.
func TestSignalWatchRejectedExecutionTransitionPreventsEndpointHandoff(t *testing.T) {
	t.Parallel()
	type config struct{ Events <-chan cli.SignalEvent }
	rejected := errors.New("execution watch transition rejected")
	var subscribed, transitioned, closed, enteredMiddleware, enteredRun atomic.Int32
	source := cli.SignalWatchSource[string]{
		Signals: []cli.SignalDescriptor[string]{sourceSignalDescriptor("watched")},
		Subscribe: func(_ context.Context, revision cli.SignalWatchRevision, watched []string) (cli.SignalSubscription[string], error) {
			if revision == 0 || !slices.Equal(watched, []string{"watched"}) {
				return cli.SignalSubscription[string]{}, errors.New("invalid initial Resolution watch")
			}
			subscribed.Add(1)
			return passiveSignalSubscription(func(_ context.Context, next cli.SignalWatchRevision, selected []string) error {
				if next <= revision || !slices.Equal(selected, []string{"watched"}) {
					return errors.New("invalid proposed Execution watch")
				}
				transitioned.Add(1)
				return rejected
			}, func() error { closed.Add(1); return nil }), nil
		},
	}
	definition := cli.Definition[config]{
		Name: "rejected-endpoint-handoff",
		Middleware: []cli.Middleware[config]{func(ctx context.Context, _ *config, next cli.MiddlewareNext) error {
			enteredMiddleware.Add(1)
			return next(ctx)
		}},
		Declare: func(root *cli.CommandBuilder[config]) {
			watched := root.Signals.Source(source).Signal("watched")
			endpoint := root.Signals.Endpoint(&root.Config.Events)
			root.Signals.Policy(
				root.Signals.Match.On(watched).During(cli.SignalPhaseResolution).Each(),
				root.Signals.Action.Ignore(),
			)
			root.Signals.Policy(
				root.Signals.Match.On(watched).During(cli.SignalPhaseExecution).Each(),
				root.Signals.Action.Emit(endpoint),
			)
		},
		Run: func(context.Context, *config) error {
			enteredRun.Add(1)
			return nil
		},
	}
	app := clitest.Compile(t, definition)
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	err := app.Run(ctx, cli.RunRequest{})
	if !errors.Is(err, rejected) {
		t.Fatalf("Run lost failed final watch transition: %v", err)
	}
	if subscribed.Load() != 1 || transitioned.Load() != 1 || closed.Load() != 1 {
		t.Fatalf("subscription lifecycle subscribed=%d transitioned=%d closed=%d; want each once",
			subscribed.Load(), transitioned.Load(), closed.Load())
	}
	if enteredMiddleware.Load() != 0 || enteredRun.Load() != 0 {
		t.Fatalf("failed transition exposed Execution: middleware=%d Run=%d",
			enteredMiddleware.Load(), enteredRun.Load())
	}
}

func providerCapabilitySignalSource(opens *atomic.Int32) cli.SignalSource[string] {
	return cli.SignalSource[string]{
		Signals: []cli.SignalDescriptor[string]{
			exactStringSignal("reraisable", cli.SignalSourceCapabilityReraise),
			exactStringSignal("plain", 0),
		},
		Open: func(context.Context) (cli.SignalStream[string], error) {
			opens.Add(1)
			return cancellableSignalStream(nil), nil
		},
		Reraise: func(context.Context, string) error { return nil },
	}
}

// A provider-produced malformed source-capability policy rejects the whole
// staged batch atomically: no valid sibling declaration from that batch is
// published, no source is opened, and execution is never admitted.
func TestProviderMalformedSignalCapabilityRejectsWholeBatchAtomically(t *testing.T) {
	t.Parallel()
	var opens, middlewares, handlers atomic.Int32
	source := providerCapabilitySignalSource(&opens)
	definition := cli.Definition[declarativeSignalConfig]{
		Name: "provider-atomic",
		Help: cli.HelpConfig{Disabled: true},
		Middleware: []cli.Middleware[declarativeSignalConfig]{func(ctx context.Context, _ *declarativeSignalConfig, next cli.MiddlewareNext) error {
			middlewares.Add(1)
			return next(ctx)
		}},
		Declare: func(root *cli.CommandBuilder[declarativeSignalConfig]) {
			registered := root.Signals.Source(source)
			reraisable := registered.Signal("reraisable")
			plain := registered.Signal("plain")
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[declarativeSignalConfig]) error {
				batch.Command(cli.Command[declarativeSignalConfig]{
					Name: "valid-sibling",
					Declare: func(child *cli.CommandBuilder[declarativeSignalConfig]) {
						child.Signals.Policy(
							child.Signals.Match.On(reraisable).Each(),
							child.Signals.Action.Ignore(),
						)
					},
				})
				batch.Command(cli.Command[declarativeSignalConfig]{
					Name: "malformed",
					Declare: func(child *cli.CommandBuilder[declarativeSignalConfig]) {
						child.Signals.Policy(
							child.Signals.Match.On(plain).Each(),
							child.Signals.Action.Reraise(),
						)
					},
				})
				return nil
			})
		},
		Run: func(context.Context, *declarativeSignalConfig) error {
			handlers.Add(1)
			return nil
		},
	}
	app := clitest.Compile(t, definition)
	inspection, err := app.Inspect(t.Context(), cli.InspectionRequest{})
	if err == nil || inspection.Status != cli.InspectionStatusRejected {
		t.Fatalf("Inspect() = status %v err %v, want rejected provider batch", inspection.Status, err)
	}
	if len(inspection.Selection.Command.Path) != 1 {
		t.Fatalf("rejected provider batch changed active command path: %#v", inspection.Selection.Command)
	}
	for _, command := range inspection.Commands {
		if command.Name == "valid-sibling" || command.Name == "malformed" {
			t.Fatalf("rejected provider batch published command %q", command.Name)
		}
	}
	if opens.Load() != 0 {
		t.Fatalf("rejected provider batch opened a signal source %d times", opens.Load())
	}
	runErr := app.Run(t.Context(), cli.RunRequest{})
	if runErr == nil {
		t.Fatal("Run() accepted a provider batch with a malformed source-capability policy")
	}
	if middlewares.Load() != 0 || handlers.Load() != 0 || opens.Load() != 0 {
		t.Fatalf("rejected provider batch entered execution: middleware=%d handler=%d opens=%d",
			middlewares.Load(), handlers.Load(), opens.Load())
	}
}

// A matching malformed static signal policy is rejected at Compile with the
// same invalid-declaration classification as the provider atomic rejection, and
// neither path opens the source or publishes a policy.
func TestMalformedStaticSignalPolicyRejectsAtCompileWithProviderParity(t *testing.T) {
	t.Parallel()
	var staticOpens atomic.Int32
	staticSource := providerCapabilitySignalSource(&staticOpens)
	definition := cli.Definition[declarativeSignalConfig]{
		Name: "static-malformed",
		Declare: func(root *cli.CommandBuilder[declarativeSignalConfig]) {
			registered := root.Signals.Source(staticSource)
			plain := registered.Signal("plain")
			root.Signals.Policy(
				root.Signals.Match.On(plain).Each(),
				root.Signals.Action.Reraise(),
			)
		},
	}
	_, staticErr := cli.Compile(definition)
	if staticErr == nil {
		t.Fatal("Compile accepted a static Reraise policy selecting a signal without the Reraise capability")
	}
	clitest.Diagnostics(staticErr).Require(t, clitest.Diagnostic(cli.DiagnosticInvalidDeclaration).Present())
	if staticOpens.Load() != 0 {
		t.Fatalf("static Compile opened a signal source %d times", staticOpens.Load())
	}

	var providerOpens atomic.Int32
	providerSource := providerCapabilitySignalSource(&providerOpens)
	var plain cli.Signal
	appDefinition := cli.Definition[declarativeSignalConfig]{
		Name: "provider-malformed",
		Declare: func(root *cli.CommandBuilder[declarativeSignalConfig]) {
			plain = root.Signals.Source(providerSource).Signal("plain")
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[declarativeSignalConfig]) error {
				batch.Command(cli.Command[declarativeSignalConfig]{
					Name: "dynamic",
					Declare: func(child *cli.CommandBuilder[declarativeSignalConfig]) {
						child.Signals.Policy(
							child.Signals.Match.On(plain).Each(),
							child.Signals.Action.Reraise(),
						)
					},
				})
				return nil
			})
		},
	}
	app := clitest.Compile(t, appDefinition)
	inspection, err := app.Inspect(t.Context(), cli.InspectionRequest{})
	if err == nil || inspection.Status != cli.InspectionStatusRejected {
		t.Fatalf("Inspect() = status %v err %v, want rejected provider batch", inspection.Status, err)
	}
	if len(inspection.ExecutionAdmission.SignalPolicies) != 0 || len(inspection.SignalPolicies) != 0 {
		t.Fatalf("rejected provider batch published signal policy: admission=%v policies=%v",
			inspection.ExecutionAdmission.SignalPolicies, inspection.SignalPolicies)
	}
	if providerOpens.Load() != 0 {
		t.Fatalf("provider rejection opened a signal source %d times", providerOpens.Load())
	}
}

func newWatchSourceFixture(
	signal string,
	events chan cli.SignalSubscriptionEvent[string],
	initial, transition chan cli.SignalWatchRevision,
	closed *atomic.Int32,
) cli.SignalWatchSource[string] {
	return cli.SignalWatchSource[string]{
		Signals: []cli.SignalDescriptor[string]{sourceSignalDescriptor(signal)},
		Subscribe: func(_ context.Context, revision cli.SignalWatchRevision, watched []string) (cli.SignalSubscription[string], error) {
			if !slices.Equal(watched, []string{signal}) {
				return cli.SignalSubscription[string]{}, errors.New("initial watched set is incorrect")
			}
			initial <- revision
			return cli.SignalSubscription[string]{
				Events: events,
				SetWatch: func(_ context.Context, next cli.SignalWatchRevision, watched []string) error {
					if !slices.Equal(watched, []string{signal}) {
						return errors.New("transition watched set is incorrect")
					}
					transition <- next
					return nil
				},
				Close: func() error {
					// The producer may still have an accepted event queued when
					// Close begins; Close is the lifecycle observation, so it does
					// not race a channel close against the producer.
					closed.Add(1)
					return nil
				},
			}, nil
		},
	}
}

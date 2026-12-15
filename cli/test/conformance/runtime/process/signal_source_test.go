package conformance

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

// receiveSignalObservation bounds an expected asynchronous observation so an
// implementation regression fails locally instead of awaiting the Go test timeout.
func receiveSignalObservation[T any](t *testing.T, label string, events <-chan T) T {
	t.Helper()
	select {
	case value, ok := <-events:
		if !ok {
			t.Fatalf("%s channel closed without an observation", label)
		}
		return value
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for %s", label)
		var zero T
		return zero
	}
}

// awaitSignalReadiness accepts a one-shot event channel closed on success.
// It is deliberately separate from receiveSignalObservation, which requires
// an actual value and rejects a closed value channel.
func awaitSignalReadiness(t *testing.T, label string, ready <-chan struct{}) {
	t.Helper()
	select {
	case <-ready:
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for %s", label)
	}
}

func exactStringSignal(name string, capabilities cli.SignalSourceCapabilities) cli.SignalDescriptor[string] {
	descriptor := cli.SignalDescriptor[string]{
		Signal:       name,
		Capabilities: capabilities,
		Fidelity:     cli.SignalSourceDeliveryFidelityExact,
	}
	return descriptor
}

func TestSignalSourceScopedIdentityIsStableDistinctAndClosed(t *testing.T) {
	t.Parallel()
	passive := func(context.Context) (cli.SignalStream[string], error) {
		stream := cli.SignalStream[string]{
			Receive: func(ctx context.Context) (cli.SignalNotification[string], error) {
				<-ctx.Done()
				return cli.SignalNotification[string]{}, ctx.Err()
			},
		}
		return stream, nil
	}
	var firstA, firstAgain, secondA cli.Signal
	definition := cli.Definition[declarativeSignalConfig]{
		Name: "identity",
		Declare: func(root *cli.CommandBuilder[declarativeSignalConfig]) {
			first := root.Signals.Source(cli.SignalSource[string]{
				Signals: []cli.SignalDescriptor[string]{exactStringSignal("a", 0)},
				Open:    passive,
			})
			second := root.Signals.Source(cli.SignalSource[string]{
				Signals: []cli.SignalDescriptor[string]{exactStringSignal("a", 0)},
				Open:    passive,
			})
			firstA = first.Signal("a")
			firstAgain = first.Signal("a")
			secondA = second.Signal("a")
			root.Signals.Policy(root.Signals.Match.On(firstA).Each(), root.Signals.Action.Ignore())
		},
	}
	app := clitest.Compile(t, definition)
	_ = app
	if firstA != firstAgain {
		t.Fatal("repeated lookup in one source registration changed semantic identity")
	}
	if firstA == secondA {
		t.Fatal("equal native values in distinct source registrations shared semantic identity")
	}

	appDefinition := cli.Definition[declarativeSignalConfig]{
		Name: "unknown",
		Declare: func(root *cli.CommandBuilder[declarativeSignalConfig]) {
			source := root.Signals.Source(cli.SignalSource[string]{
				Signals: []cli.SignalDescriptor[string]{exactStringSignal("known", 0)},
				Open:    passive,
			})
			_ = source.Signal("unknown")
		},
	}
	_, err := cli.Compile(appDefinition)
	if err == nil {
		t.Fatal("Compile accepted lookup of an undeclared source-domain signal")
	}
	clitest.Diagnostics(err).Require(t, clitest.Diagnostic(cli.DiagnosticInvalidDeclaration).Present())
}

func TestSignalSourceDescriptorsAreSnapshottedAndInspectionIsStatic(t *testing.T) {
	t.Parallel()
	var opens atomic.Int32
	descriptors := []cli.SignalDescriptor[string]{exactStringSignal(signalSignalNativeInterrupt, 0)}
	var semantic cli.Signal
	definition := cli.Definition[declarativeSignalConfig]{
		Name: "snapshot",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[declarativeSignalConfig]) {
			registered := root.Signals.Source(cli.SignalSource[string]{
				Signals: descriptors,
				Open: func(context.Context) (cli.SignalStream[string], error) {
					opens.Add(1)
					return cli.SignalStream[string]{}, fmt.Errorf(
						"must not open during inspect: %w",
						errors.ErrUnsupported,
					)
				},
			})
			semantic = registered.Signal(signalSignalNativeInterrupt)
			descriptors[0].Signal = signalSignalNativeMutated
			root.Signals.Policy(root.Signals.Match.On(semantic).Each(), root.Signals.Action.Ignore())
		},
	}
	app := clitest.Compile(t, definition)
	inspection, err := app.Inspect(t.Context(), cli.InspectionRequest{})
	if err != nil || inspection.Status != cli.InspectionStatusReady {
		t.Fatalf("Inspect() = status %v err %v", inspection.Status, err)
	}
	if opens.Load() != 0 {
		t.Fatalf("Inspect opened static signal source %d times", opens.Load())
	}
	if len(inspection.ExecutionAdmission.SignalPolicies) != 1 ||
		!slices.Contains(inspection.SignalSource.ResolvedSignals, semantic) {
		t.Fatalf("static signal projection lost snapshotted semantic identity: %#v", inspection.SignalSource)
	}
}

func TestOrdinarySignalSourceRunsAndReraisesNativeDomainValue(t *testing.T) {
	t.Parallel()
	source, control := clitest.SignalSource(clitest.SignalSourceOptions[string]{
		Signals: []cli.SignalDescriptor[string]{exactStringSignal("reload", cli.SignalSourceCapabilityReraise)},
	})
	var semantic cli.Signal
	definition := cli.Definition[declarativeSignalConfig]{
		Name: "ordinary-reraise",
		Declare: func(root *cli.CommandBuilder[declarativeSignalConfig]) {
			registered := root.Signals.Source(source)
			semantic = registered.Signal("reload")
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
	select {
	case <-control.Opened():
	case <-time.After(2 * time.Second):
		t.Fatal("ordinary signal source did not open")
	}
	if err := control.Notify(
		cli.SignalNotification[string]{
			Signal: "reload",
			Origin: cli.SignalOriginRuntime,
		},
	); err != nil {
		t.Fatal(err)
	}
	observeCtx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	got, ok, observeErr := control.Reraises(observeCtx, 0)
	cancel()
	if observeErr != nil || !ok || got != "reload" {
		t.Fatalf("source-native Reraise = %q, %t, %v; want reload", got, ok, observeErr)
	}
	err := <-done
	var termination *cli.SignalTermination
	if !errors.As(err, &termination) || termination.Signal != semantic {
		t.Fatalf("Run() error = %#v, want semantic SignalTermination", err)
	}
	select {
	case <-control.Closed():
	case <-time.After(2 * time.Second):
		t.Fatal("ordinary signal source did not close")
	}
}

func TestMultipleDeclaredSignalSourcesShareOneInvocationRuntime(t *testing.T) {
	t.Parallel()
	firstSource, firstControl := clitest.SignalSource(clitest.SignalSourceOptions[string]{
		Signals: []cli.SignalDescriptor[string]{exactStringSignal(signalSignalNativeFirst, 0)},
	})
	secondSource, secondControl := clitest.SignalSource(clitest.SignalSourceOptions[int]{
		Signals: []cli.SignalDescriptor[int]{{
			Signal:   2,
			Fidelity: cli.SignalSourceDeliveryFidelityExact,
		}},
	})
	seen := make(chan cli.Signal, 2)
	var firstSemantic, secondSemantic cli.Signal
	definition := cli.Definition[declarativeSignalConfig]{
		Name: "multi-source",
		Declare: func(root *cli.CommandBuilder[declarativeSignalConfig]) {
			first := root.Signals.Source(firstSource).Signal(signalSignalNativeFirst)
			second := root.Signals.Source(secondSource).Signal(2)
			firstSemantic, secondSemantic = first, second
			handler := cli.SignalHandler[declarativeSignalConfig]{
				Name: "record",
				Handle: func(_ context.Context, _ *declarativeSignalConfig, event cli.SignalEvent) error {
					seen <- event.Signal
					return nil
				},
			}
			root.Signals.Policy(
				root.Signals.Match.On(first).During(cli.SignalPhaseExecution).Each(),
				root.Signals.Action.Handle(handler),
			)
			root.Signals.Policy(
				root.Signals.Match.On(second).During(cli.SignalPhaseExecution).Each(),
				root.Signals.Action.Handle(handler),
			)
		},
		Run: func(ctx context.Context, _ *declarativeSignalConfig) error {
			<-ctx.Done()
			return nil
		},
	}
	app := clitest.Compile(t, definition)
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- app.Run(ctx, cli.RunRequest{}) }()
	for _, opened := range []<-chan struct{}{firstControl.Opened(), secondControl.Opened()} {
		select {
		case <-opened:
		case <-time.After(2 * time.Second):
			t.Fatal("declared signal source was not activated")
		}
	}
	if err := firstControl.Notify(cli.SignalNotification[string]{
		Signal: signalSignalNativeFirst,
	}); err != nil {
		t.Fatal(err)
	}
	if err := secondControl.Notify(cli.SignalNotification[int]{
		Signal: 2,
	}); err != nil {
		t.Fatal(err)
	}
	observed := make([]cli.Signal, 0, 2)
	deadline := time.After(2 * time.Second)
	for len(observed) < 2 {
		select {
		case signal := <-seen:
			observed = append(observed, signal)
		case runErr := <-done:
			chain := []string{}
			for current := runErr; current != nil; current = errors.Unwrap(current) {
				chain = append(chain, fmt.Sprintf("%T: %s", current, current.Error()))
			}
			t.Fatalf("Run exited before both source notifications were dispatched: %#v", chain)
		case <-deadline:
			t.Fatalf("canonical dispatcher did not observe both source domains: %#v", observed)
		}
	}
	// Independent sources have no semantic order before frontend
	// acceptance, so this test asserts delivery of both source-scoped
	// identities without claiming a pre-acceptance cross-source total order.
	// Bounded operation-wide ordering is covered separately by
	// TestSignalSourceLocalOrderDefinesBoundedOperationAcceptanceOrder.
	seenSignals := make(map[cli.Signal]bool, len(observed))
	for _, signal := range observed {
		seenSignals[signal] = true
	}
	if len(seenSignals) != 2 || !seenSignals[firstSemantic] || !seenSignals[secondSemantic] {
		t.Fatalf("cross-source delivery = %v, want %v and %v", observed, firstSemantic, secondSemantic)
	}
	cancel()
	if err := <-done; err != nil && !errors.Is(err, context.Canceled) {
		t.Fatalf("Run() after caller cancellation = %v", err)
	}
}

func sourceSignalDescriptor(id string) cli.SignalDescriptor[string] {
	return cli.SignalDescriptor[string]{
		Signal:   id,
		Fidelity: cli.SignalSourceDeliveryFidelityExact,
	}
}

func cancellableSignalStream(closeFn func() error) cli.SignalStream[string] {
	return cli.SignalStream[string]{Receive: func(ctx context.Context) (cli.SignalNotification[string], error) {
		<-ctx.Done()
		return cli.SignalNotification[string]{}, ctx.Err()
	}, Close: closeFn}
}

func signalSourcesApp(t *testing.T, ordinary ...cli.SignalSource[string]) cli.Application {
	t.Helper()
	definition := cli.Definition[struct{}]{Name: "alienctl", Declare: func(root *cli.CommandBuilder[struct{}]) {
		for _, source := range ordinary {
			registered := root.Signals.Source(source)
			for _, descriptor := range source.Signals {
				id := registered.Signal(descriptor.Signal)
				root.Signals.Policy(root.Signals.Match.On(id).During(cli.SignalPhaseExecution).Each(), root.Signals.Action.Ignore())
			}
		}
	}, Run: func(ctx context.Context, _ *struct{}) error { <-ctx.Done(); return ctx.Err() }}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatal(err)
	}
	return app
}

// errorLeaves returns terminal error identities in joined preorder. A failed
// resource release must contribute one leaf even when several cleanup callers
// join the same activation outcome.
func errorLeaves(err error) []error {
	if err == nil {
		return nil
	}
	if joined, ok := err.(interface{ Unwrap() []error }); ok {
		var result []error
		for _, child := range joined.Unwrap() {
			result = append(result, errorLeaves(child)...)
		}
		return result
	}
	if child := errors.Unwrap(err); child != nil {
		return errorLeaves(child)
	}
	return []error{err}
}

func TestSignalSourceOverflowClassifiesOpenAdmissionByBoundary(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name         string
		failure      error
		wantOverflow bool
		capacity     int
		buffered     int
	}{
		{"valid wrapped carrier", fmt.Errorf("source open: %w", &cli.SignalSourceOverflowError{Capacity: 7, Buffered: 7}), true, 7, 7},
		{"valid joined carrier", errors.Join(errors.New("independent open detail"), &cli.SignalSourceOverflowError{Capacity: 4, Buffered: 4}), true, 4, 4},
		{"malformed carrier", &cli.SignalSourceOverflowError{Capacity: 7, Buffered: 5}, false, 0, 0},
		{"ordinary failure", errors.New("source open failed"), false, 0, 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			source := cli.SignalSource[string]{
				Signals: []cli.SignalDescriptor[string]{sourceSignalDescriptor("open-failure")},
				Open: func(context.Context) (cli.SignalStream[string], error) {
					return cli.SignalStream[string]{}, test.failure
				},
			}
			app := signalSourcesApp(t, source)
			ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
			defer cancel()
			err := app.Run(ctx, cli.RunRequest{})
			if !errors.Is(err, test.failure) {
				t.Fatalf("Run() error = %v, want preserved %v", err, test.failure)
			}
			var overflowDiagnostics, sourceFailureDiagnostics int
			for _, diagnostic := range cli.Diagnostics(err).Diagnostics {
				switch diagnostic.Code {
				default:
					t.Fatalf("unexpected diagnostic code %s", diagnostic.Code)
				case cli.DiagnosticSignalOverflow:
					overflowDiagnostics++
					state := diagnostic.SignalOverflow
					if state == nil || state.Boundary != cli.SignalOverflowBoundarySource || state.EndpointID != 0 {
						t.Fatalf("source overflow detail = %#v", state)
					}
					if state.Capacity != test.capacity || state.Buffered != test.buffered {
						t.Fatalf("source overflow counts = %d/%d, want %d/%d", state.Capacity, state.Buffered, test.capacity, test.buffered)
					}
				case cli.DiagnosticSignalSourceFailure:
					sourceFailureDiagnostics++
				}
			}
			if test.wantOverflow {
				if overflowDiagnostics != 1 || sourceFailureDiagnostics != 0 {
					t.Fatalf("overflow=%d source-failure=%d, want 1/0", overflowDiagnostics, sourceFailureDiagnostics)
				}
			} else if overflowDiagnostics != 0 || sourceFailureDiagnostics == 0 {
				t.Fatalf("overflow=%d source-failure=%d, want 0/positive", overflowDiagnostics, sourceFailureDiagnostics)
			}
		})
	}
}

func TestSignalWatchInitialRollbackPublishesCleanupOnce(t *testing.T) {
	t.Parallel()
	primary := errors.New("later signal source activation failed")
	cleanup := errors.New("previous source cleanup failed")
	var opened, closed atomic.Int32
	first := cli.SignalSource[string]{Signals: []cli.SignalDescriptor[string]{sourceSignalDescriptor("first")}, Open: func(context.Context) (cli.SignalStream[string], error) {
		opened.Add(1)
		return cancellableSignalStream(func() error { closed.Add(1); return cleanup }), nil
	}}
	second := cli.SignalSource[string]{
		Signals: []cli.SignalDescriptor[string]{sourceSignalDescriptor("second")},
		Open:    func(context.Context) (cli.SignalStream[string], error) { return cli.SignalStream[string]{}, primary },
	}
	app := signalSourcesApp(t, first, second)
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	err := app.Run(ctx, cli.RunRequest{})
	if opened.Load() != 1 || closed.Load() != 1 {
		t.Fatalf("rollback lifecycle opened=%d closed=%d, want one of each", opened.Load(), closed.Load())
	}
	leaves := errorLeaves(err)
	if len(leaves) != 2 || leaves[0] != primary || leaves[1] != cleanup { //nolint:err113,errorlint // Exact leaf identity and order is the proposition.
		t.Fatalf("rollback leaves=%v, want [%v %v]", leaves, primary, cleanup)
	}
}

func TestSignalSourceInvalidSuccessRetainsCleanupError(t *testing.T) {
	t.Parallel()
	cleanup := errors.New("invalid stream Close failure")
	t.Run("ordinary", func(t *testing.T) {
		t.Parallel()
		var closes atomic.Int32
		source := cli.SignalSource[string]{Signals: []cli.SignalDescriptor[string]{sourceSignalDescriptor("ordinary")}, Open: func(context.Context) (cli.SignalStream[string], error) {
			return cli.SignalStream[string]{
				Close: func() error { closes.Add(1); return cleanup },
			}, nil
		}}
		app := signalSourcesApp(t, source)
		ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
		defer cancel()
		err := app.Run(ctx, cli.RunRequest{})
		if !errors.Is(err, cleanup) || closes.Load() != 1 {
			t.Fatalf("invalid stream close error=%v closes=%d", err, closes.Load())
		}
	})
	t.Run("advanced", func(t *testing.T) {
		t.Parallel()
		var closes atomic.Int32
		source := cli.SignalWatchSource[string]{Signals: []cli.SignalDescriptor[string]{sourceSignalDescriptor("advanced")}, Subscribe: func(context.Context, cli.SignalWatchRevision, []string) (cli.SignalSubscription[string], error) {
			return cli.SignalSubscription[string]{
				Close: func() error { closes.Add(1); return cleanup },
			}, nil
		}}
		definition := cli.Definition[struct{}]{Name: "alienctl", Declare: func(root *cli.CommandBuilder[struct{}]) {
			id := root.Signals.Source(source).Signal("advanced")
			root.Signals.Policy(root.Signals.Match.On(id).During(cli.SignalPhaseExecution).Each(), root.Signals.Action.Ignore())
		}, Run: func(ctx context.Context, _ *struct{}) error { <-ctx.Done(); return ctx.Err() }}
		app, err := cli.Compile(definition)
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
		defer cancel()
		err = app.Run(ctx, cli.RunRequest{})
		if !errors.Is(err, cleanup) || closes.Load() != 1 {
			t.Fatalf("invalid advanced subscription close error=%v closes=%d", err, closes.Load())
		}
	})
}

func TestSignalWatchInitialRollbackRetainsCleanupFailure(t *testing.T) {
	t.Parallel()
	primary := errors.New("later signal source activation failed")
	cleanup := errors.New("previous source cleanup failed")
	var opened, closed atomic.Int32
	first := cli.SignalSource[string]{Signals: []cli.SignalDescriptor[string]{sourceSignalDescriptor("first")}, Open: func(context.Context) (cli.SignalStream[string], error) {
		opened.Add(1)
		return cancellableSignalStream(func() error { closed.Add(1); return cleanup }), nil
	}}
	second := cli.SignalSource[string]{
		Signals: []cli.SignalDescriptor[string]{sourceSignalDescriptor("second")},
		Open:    func(context.Context) (cli.SignalStream[string], error) { return cli.SignalStream[string]{}, primary },
	}
	app := signalSourcesApp(t, first, second)
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	err := app.Run(ctx, cli.RunRequest{})
	if !errors.Is(err, primary) || !errors.Is(err, cleanup) || opened.Load() != 1 || closed.Load() != 1 {
		t.Fatalf("rollback primary=%v opened=%d closed=%d", err, opened.Load(), closed.Load())
	}
}

func TestSignalWatchInitialActivationFailureClosesEarlierSources(t *testing.T) {
	t.Parallel()
	failed := errors.New("second source failed")
	var opened, closed atomic.Int32
	first := cli.SignalSource[string]{Signals: []cli.SignalDescriptor[string]{sourceSignalDescriptor("first")}, Open: func(context.Context) (cli.SignalStream[string], error) {
		opened.Add(1)
		return cancellableSignalStream(func() error { closed.Add(1); return nil }), nil
	}}
	second := cli.SignalSource[string]{
		Signals: []cli.SignalDescriptor[string]{sourceSignalDescriptor("second")},
		Open:    func(context.Context) (cli.SignalStream[string], error) { return cli.SignalStream[string]{}, failed },
	}
	app := signalSourcesApp(t, first, second)
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	err := app.Run(ctx, cli.RunRequest{})
	if !errors.Is(err, failed) || opened.Load() != 1 || closed.Load() != 1 {
		t.Fatalf("error=%v opened=%d closed=%d", err, opened.Load(), closed.Load())
	}
}

func TestSignalOverflowPreservesCauseCleanupAndCancelsPrimary(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name     string
		capacity int
		buffered int
	}{
		{name: "known source occupancy", capacity: 4, buffered: 4},
		{name: "unavailable source occupancy"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			overflow := &cli.SignalSourceOverflowError{Capacity: tc.capacity, Buffered: tc.buffered}
			cleanup := errors.New("overflow stream close failed")
			var opened, closed atomic.Int32
			source := cli.SignalSource[string]{Signals: []cli.SignalDescriptor[string]{sourceSignalDescriptor("overflow")}, Open: func(context.Context) (cli.SignalStream[string], error) {
				opened.Add(1)
				return cli.SignalStream[string]{Receive: func(context.Context) (cli.SignalNotification[string], error) {
					return cli.SignalNotification[string]{}, overflow
				}, Close: func() error { closed.Add(1); return cleanup }}, nil
			}}
			var handlerCalls atomic.Int32
			definition := cli.Definition[struct{}]{Name: "source-overflow", Declare: func(root *cli.CommandBuilder[struct{}]) {
				id := root.Signals.Source(source).Signal("overflow")
				root.Signals.Policy(root.Signals.Match.On(id).During(cli.SignalPhaseExecution).Each(), root.Signals.Action.Ignore())
			}, Run: func(ctx context.Context, _ *struct{}) error {
				handlerCalls.Add(1)
				<-ctx.Done()
				return context.Cause(ctx)
			}}
			app := clitest.Compile(t, definition)
			ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
			defer cancel()
			err := app.Run(ctx, cli.RunRequest{})
			if !errors.Is(err, overflow) || !errors.Is(err, cleanup) || opened.Load() != 1 || closed.Load() != 1 {
				t.Fatalf("overflow/cleanup: err=%v open=%d close=%d", err, opened.Load(), closed.Load())
			}
			// Source backpressure is distinct from endpoint/controller queue pressure.
			// Zero/zero means the source did not disclose its buffering capacity.
			var found int
			for _, diagnostic := range cli.Diagnostics(err).Diagnostics {
				if diagnostic.Code != cli.DiagnosticSignalOverflow {
					continue
				}
				found++
				state := diagnostic.SignalOverflow
				if state == nil || state.Boundary != cli.SignalOverflowBoundarySource || state.EndpointID != 0 ||
					state.Capacity != tc.capacity || state.Buffered != tc.buffered {
					t.Fatalf("source overflow = %#v, want boundary=source endpoint=0 capacity=%d buffered=%d", state, tc.capacity, tc.buffered)
				}
			}
			if found != 1 {
				t.Fatalf("source overflow diagnostics = %d, want one", found)
			}
			if handlerCalls.Load() > 1 {
				t.Fatalf("overflow caused repeated business execution: %d", handlerCalls.Load())
			}
		})
	}
}

func TestSignalSiblingInvocationsHaveIndependentCancelAndResourceRelease(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		type invocationKey struct{}
		type runResource struct {
			events chan cli.SignalNotification[string]
			closed chan struct{}
		}
		type openedResource struct {
			identity string
			resource *runResource
		}
		opened := make(chan openedResource, 2)
		source := cli.SignalSource[string]{Signals: []cli.SignalDescriptor[string]{sourceSignalDescriptor("wake")}, Open: func(ctx context.Context) (cli.SignalStream[string], error) {
			identity, _ := ctx.Value(invocationKey{}).(string)
			resource := &runResource{events: make(chan cli.SignalNotification[string], 1), closed: make(chan struct{})}
			observation := openedResource{
				identity: identity,
				resource: resource,
			}
			opened <- observation
			return cli.SignalStream[string]{Receive: func(ctx context.Context) (cli.SignalNotification[string], error) {
				select {
				case event := <-resource.events:
					return event, nil
				case <-ctx.Done():
					return cli.SignalNotification[string]{}, ctx.Err()
				}
			}, Close: func() error { close(resource.closed); return nil }}, nil
		}}
		notified := make(chan string, 2)
		runStarted := make(chan string, 2)
		definition := cli.Definition[struct{}]{Name: "independent-runs", Declare: func(root *cli.CommandBuilder[struct{}]) {
			id := root.Signals.Source(source).Signal("wake")
			root.Signals.Policy(root.Signals.Match.On(id).During(cli.SignalPhaseExecution).Each(), root.Signals.Action.Handle(cli.SignalHandler[struct{}]{Name: "observe", Handle: func(ctx context.Context, _ *struct{}, _ cli.SignalEvent) error {
				identity, _ := ctx.Value(invocationKey{}).(string)
				notified <- identity
				return nil
			}}))
		}, Run: func(ctx context.Context, _ *struct{}) error {
			identity, _ := ctx.Value(invocationKey{}).(string)
			runStarted <- identity
			<-ctx.Done()
			return nil
		}}
		app := clitest.Compile(t, definition)
		makeRun := func(identity string) (context.CancelFunc, <-chan error) {
			ctx, cancel := context.WithCancel(context.WithValue(t.Context(), invocationKey{}, identity))
			done := make(chan error, 1)
			go func() { done <- app.Run(ctx, cli.RunRequest{}) }()
			return cancel, done
		}
		cancelA, doneA := makeRun("A")
		cancelB, doneB := makeRun("B")
		defer cancelA()
		defer cancelB()
		resources := make(map[string]*runResource, 2)
		for range 2 {
			observation := receiveSignalObservation(t, "resource opening", opened)
			resources[observation.identity] = observation.resource
		}
		a, b := resources["A"], resources["B"]
		if a == nil || b == nil {
			t.Fatal("independent resources not opened")
		}

		started := make(map[string]bool)
		for len(started) != 2 {
			select {
			case identity := <-runStarted:
				started[identity] = true
			case <-time.After(2 * time.Second):
				t.Fatal("both business executions not admitted")
			}
		}
		a.events <- cli.SignalNotification[string]{Signal: "wake"}
		select {
		case got := <-notified:
			if got != "A" {
				t.Fatalf("A event reached %q", got)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("A event not delivered")
		}
		cancelA()
		select {
		case <-doneA:
		case <-time.After(2 * time.Second):
			t.Fatal("A did not close")
		}
		select {
		case <-a.closed:
		case <-time.After(2 * time.Second):
			t.Fatal("A leaked resource")
		}
		synctest.Wait()
		select {
		case <-b.closed:
			t.Fatal("A cancellation closed B resource")
		default:
		}
		b.events <- cli.SignalNotification[string]{Signal: "wake"}
		select {
		case got := <-notified:
			if got != "B" {
				t.Fatalf("B event reached %q", got)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("B event not delivered after A closed")
		}
		cancelB()
		select {
		case <-doneB:
		case <-time.After(2 * time.Second):
			t.Fatal("B did not close")
		}
		select {
		case <-b.closed:
		case <-time.After(2 * time.Second):
			t.Fatal("B leaked resource")
		}
	})
}

func TestReraiseUsesSourceNativeValueWithoutReenteringIngress(t *testing.T) {
	t.Parallel()
	var delivered, reraiseCalls atomic.Int32
	var nativeValue string
	source := cli.SignalSource[string]{
		Signals: []cli.SignalDescriptor[string]{{
			Signal:       "reload",
			Fidelity:     cli.SignalSourceDeliveryFidelityExact,
			Capabilities: cli.SignalSourceCapabilityReraise,
		}},
		Open: func(context.Context) (cli.SignalStream[string], error) {
			return cli.SignalStream[string]{
				Receive: func(ctx context.Context) (cli.SignalNotification[string], error) {
					if delivered.CompareAndSwap(0, 1) {
						return cli.SignalNotification[string]{Signal: "reload", Origin: cli.SignalOriginRuntime}, nil
					}
					<-ctx.Done()
					return cli.SignalNotification[string]{}, ctx.Err()
				},
				Close: func() error { return nil },
			}, nil
		},
		Reraise: func(_ context.Context, value string) error {
			reraiseCalls.Add(1)
			nativeValue = value
			return nil
		},
	}
	var semantic cli.Signal
	definition := cli.Definition[struct{}]{
		Name: "reraise-ingress",
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			registered := root.Signals.Source(source)
			semantic = registered.Signal("reload")
			root.Signals.Policy(
				root.Signals.Match.On(semantic).During(cli.SignalPhaseExecution).Each(),
				root.Signals.Action.Reraise(),
			)
		},
		Run: func(ctx context.Context, _ *struct{}) error {
			<-ctx.Done()
			return ctx.Err()
		},
	}
	app := clitest.Compile(t, definition)
	err := app.Run(t.Context(), cli.RunRequest{})
	var termination *cli.SignalTermination
	if !errors.As(err, &termination) || termination.Signal != semantic {
		t.Fatalf("Run() error = %#v, want semantic SignalTermination", err)
	}
	if delivered.Load() != 1 || reraiseCalls.Load() != 1 || nativeValue != "reload" {
		t.Fatalf("ingress notifications=%d reraise calls=%d native=%q, want 1/1/reload", delivered.Load(), reraiseCalls.Load(), nativeValue)
	}
}

type signalLiveConfig struct {
	Marker      string
	FromSignal  string
	FromHandler string
}

// An execution-phase signal callback receives the same handed-off *config
// instance as same-scope middleware and the application handler. Mutation
// through either owner is observable through the other, and callback/handler
// overlap is application-owned under ordinary Go synchronization.
func TestExecutionSignalHandlerSharesLiveConfigurationAcrossMiddlewareAndHandler(t *testing.T) {
	t.Parallel()
	type config = signalLiveConfig
	source, control := clitest.SignalSource(clitest.SignalSourceOptions[string]{
		Signals: []cli.SignalDescriptor[string]{exactStringSignal("live", 0)},
	})
	middlewareConfigs := make(chan *config, 1)
	signalConfigs := make(chan *config, 2)
	signalEvents := make(chan cli.SignalEvent, 2)
	runConfigs := make(chan *config, 1)
	runActive := make(chan struct{})
	firstObserved := make(chan struct{})
	secondMayRun := make(chan struct{})
	secondObserved := make(chan struct{})
	var callbacks, mismatches atomic.Int32
	record := cli.SignalHandler[config]{
		Name: "live",
		Handle: func(_ context.Context, cfg *config, event cli.SignalEvent) error {
			signalConfigs <- cfg
			signalEvents <- event
			switch callbacks.Add(1) {
			case 1:
				// Run is still blocked in its handler; this callback observes
				// the handler's mutation and mutates the same instance back.
				select {
				case <-runActive:
				case <-t.Context().Done():
					return t.Context().Err()
				}
				if cfg.Marker != "handler-start" {
					mismatches.Add(1)
				}
				cfg.FromSignal = "first"
				close(firstObserved)
			case 2:
				select {
				case <-secondMayRun:
				case <-t.Context().Done():
					return t.Context().Err()
				}
				if cfg.FromHandler != "handler-mutation" {
					mismatches.Add(1)
				}
				cfg.FromSignal = "second"
				close(secondObserved)
			default:
				mismatches.Add(1)
			}
			return nil
		},
	}
	var semantic cli.Signal
	definition := cli.Definition[config]{
		Name: "live-config",
		Middleware: []cli.Middleware[config]{func(ctx context.Context, cfg *config, next cli.MiddlewareNext) error {
			middlewareConfigs <- cfg
			return next(ctx)
		}},
		Declare: func(root *cli.CommandBuilder[config]) {
			semantic = root.Signals.Source(source).Signal("live")
			root.Signals.Policy(
				root.Signals.Match.On(semantic).During(cli.SignalPhaseExecution).Each(),
				root.Signals.Action.Handle(record),
			)
		},
		Run: func(_ context.Context, cfg *config) error {
			runConfigs <- cfg
			cfg.Marker = "handler-start"
			close(runActive)
			select {
			case <-firstObserved:
			case <-t.Context().Done():
				return t.Context().Err()
			}
			if cfg.FromSignal != "first" {
				mismatches.Add(1)
			}
			cfg.FromHandler = "handler-mutation"
			close(secondMayRun)
			select {
			case <-secondObserved:
			case <-t.Context().Done():
				return t.Context().Err()
			}
			if cfg.FromSignal != "second" {
				mismatches.Add(1)
			}
			return nil
		},
	}
	app := clitest.Compile(t, definition)
	done := make(chan error, 1)
	go func() { done <- app.Run(t.Context(), cli.RunRequest{}) }()
	select {
	case <-control.Opened():
	case <-time.After(2 * time.Second):
		t.Fatal("live-config source did not open")
	}
	middlewareConfig := receiveSignalObservation(t, "middleware configuration", middlewareConfigs)
	runConfig := receiveSignalObservation(t, "Run configuration", runConfigs)
	if err := control.Notify(cli.SignalNotification[string]{Signal: "live"}); err != nil {
		t.Fatal(err)
	}
	select {
	case <-firstObserved:
	case <-time.After(2 * time.Second):
		t.Fatal("first execution signal callback did not observe the live handler configuration")
	}
	if err := control.Notify(cli.SignalNotification[string]{Signal: "live"}); err != nil {
		t.Fatal(err)
	}
	select {
	case <-secondObserved:
	case <-time.After(2 * time.Second):
		t.Fatal("second execution signal callback did not observe the handler mutation")
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Run() error = %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Run did not return")
	}
	firstSignalConfig := receiveSignalObservation(t, "first callback configuration", signalConfigs)
	secondSignalConfig := receiveSignalObservation(t, "second callback configuration", signalConfigs)
	if middlewareConfig != runConfig || firstSignalConfig != middlewareConfig || secondSignalConfig != middlewareConfig {
		t.Fatalf(
			"configuration identity middleware=%p handler=%p signal1=%p signal2=%p, want one live instance",
			middlewareConfig,
			runConfig,
			firstSignalConfig,
			secondSignalConfig,
		)
	}
	if got := mismatches.Load(); got != 0 {
		t.Fatalf("cross-owner configuration observations mismatched %d times", got)
	}
	firstEvent := receiveSignalObservation(t, "first event", signalEvents)
	secondEvent := receiveSignalObservation(t, "second event", signalEvents)
	if firstEvent.Signal != semantic || secondEvent.Signal != semantic ||
		firstEvent.Phase != cli.SignalPhaseExecution || secondEvent.Phase != cli.SignalPhaseExecution ||
		firstEvent.FirstOccurrence != 1 || secondEvent.FirstOccurrence != 2 {
		t.Fatalf("live-config events = %#v then %#v, want execution occurrences 1 and 2", firstEvent, secondEvent)
	}
}

// Two simultaneously emitted source notifications are accepted while the
// application handler is blocked. Application signal callbacks remain
// serialized (maximum concurrency one) even though they overlap Run code.
func TestConcurrentSignalEventsSerializeApplicationCallbacksWhileOverlappingRun(t *testing.T) {
	t.Parallel()
	type config = declarativeSignalConfig
	source, control := clitest.SignalSource(clitest.SignalSourceOptions[string]{
		Signals: []cli.SignalDescriptor[string]{exactStringSignal("serial", 0)},
	})
	var active, maxActive, callbacks, overlaps atomic.Int32
	var runBlocked atomic.Bool
	entered := make(chan struct{}, 2)
	release := make(chan struct{}, 2)
	completed := make(chan struct{}, 2)
	runEntered := make(chan struct{})
	releaseRun := make(chan struct{})
	var releaseRunOnce sync.Once
	finishRun := func() { releaseRunOnce.Do(func() { close(releaseRun) }) }
	t.Cleanup(func() {
		finishRun()
		for range 2 {
			select {
			case release <- struct{}{}:
			default:
			}
		}
	})
	record := cli.SignalHandler[config]{
		Name: "serial",
		Handle: func(context.Context, *config, cli.SignalEvent) error {
			callbacks.Add(1)
			current := active.Add(1)
			for {
				maximum := maxActive.Load()
				if current <= maximum || maxActive.CompareAndSwap(maximum, current) {
					break
				}
			}
			if runBlocked.Load() {
				overlaps.Add(1)
			}
			entered <- struct{}{}
			<-release
			active.Add(-1)
			completed <- struct{}{}
			return nil
		},
	}
	var semantic cli.Signal
	definition := cli.Definition[config]{
		Name: "serial-callbacks",
		Declare: func(root *cli.CommandBuilder[config]) {
			semantic = root.Signals.Source(source).Signal("serial")
			root.Signals.Policy(
				root.Signals.Match.On(semantic).During(cli.SignalPhaseExecution).Each(),
				root.Signals.Action.Handle(record),
			)
		},
		Run: func(context.Context, *config) error {
			runBlocked.Store(true)
			close(runEntered)
			<-releaseRun
			runBlocked.Store(false)
			return nil
		},
	}
	app := clitest.Compile(t, definition)
	done := make(chan error, 1)
	go func() { done <- app.Run(t.Context(), cli.RunRequest{}) }()
	select {
	case <-control.Opened():
	case <-time.After(2 * time.Second):
		t.Fatal("serial-callback source did not open")
	}
	select {
	case <-runEntered:
	case <-time.After(2 * time.Second):
		t.Fatal("application handler did not enter")
	}
	start := make(chan struct{})
	notifyResults := make(chan error, 2)
	for range 2 {
		go func() {
			<-start
			notifyResults <- control.Notify(cli.SignalNotification[string]{Signal: "serial"})
		}()
	}
	close(start)
	for range 2 {
		if err := receiveSignalObservation(t, "simultaneous Notify acknowledgement", notifyResults); err != nil {
			t.Fatalf("simultaneous Notify() error = %v", err)
		}
	}
	// Both notifications are pending while the first application callback is
	// still blocked; releasing them one at a time keeps the callback count
	// observable without relying on elapsed time.
	for i := range 2 {
		select {
		case <-entered:
		case <-time.After(2 * time.Second):
			t.Fatalf("application signal callback %d did not start", i+1)
		}
		release <- struct{}{}
	}
	for range 2 {
		select {
		case <-completed:
		case <-time.After(2 * time.Second):
			t.Fatal("application signal callback did not complete")
		}
	}
	finishRun()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Run() error = %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Run did not return")
	}
	if got := callbacks.Load(); got != 2 {
		t.Fatalf("application signal callbacks = %d, want 2", got)
	}
	if got := maxActive.Load(); got != 1 {
		t.Fatalf("maximum concurrent application signal callbacks = %d, want 1", got)
	}
	if got := overlaps.Load(); got != 2 {
		t.Fatalf("application signal callbacks overlapping blocked Run code = %d, want 2", got)
	}
}

// Source delivery fidelity classifies how an integration forms accepted
// notifications, but no accepted notification may be silently lost. An Exact
// source preserves every occurrence distinctly; an accepted Coalesced source
// still preserves every accepted occurrence in the fixed aggregation window.
// Fidelity is not the Commandment SignalBacklogCapacity routing bound.
func TestSignalSourceFidelityClassificationPreservesAcceptedNotificationCounts(t *testing.T) {
	t.Parallel()
	exactDescriptor := cli.SignalDescriptor[string]{
		Signal:   "exact",
		Fidelity: cli.SignalSourceDeliveryFidelityExact,
	}
	coalescedDescriptor := cli.SignalDescriptor[string]{
		Signal:   "coalesced",
		Fidelity: cli.SignalSourceDeliveryFidelityCoalesced,
	}
	if exactDescriptor.Fidelity == coalescedDescriptor.Fidelity {
		t.Fatal("Exact and Coalesced source classifications are not distinguishable")
	}
	// Fidelity is source-descriptor metadata, not semantic identity: equal
	// native values registered through distinct source scopes remain distinct
	// cli.Signal identities regardless of their declared classification.
	var exactIdentity, coalescedIdentity cli.Signal
	passiveOpen := func(context.Context) (cli.SignalStream[string], error) {
		return cli.SignalStream[string]{Receive: func(ctx context.Context) (cli.SignalNotification[string], error) {
			<-ctx.Done()
			return cli.SignalNotification[string]{}, ctx.Err()
		}}, nil
	}
	definition := cli.Definition[declarativeSignalConfig]{
		Name: "fidelity-identity",
		Declare: func(root *cli.CommandBuilder[declarativeSignalConfig]) {
			exactIdentity = root.Signals.Source(cli.SignalSource[string]{
				Signals: []cli.SignalDescriptor[string]{{Signal: "same", Fidelity: cli.SignalSourceDeliveryFidelityExact}},
				Open:    passiveOpen,
			}).Signal("same")
			coalescedIdentity = root.Signals.Source(cli.SignalSource[string]{
				Signals: []cli.SignalDescriptor[string]{{Signal: "same", Fidelity: cli.SignalSourceDeliveryFidelityCoalesced}},
				Open:    passiveOpen,
			}).Signal("same")
		},
	}
	clitest.Compile(t, definition)
	if exactIdentity == coalescedIdentity {
		t.Fatal("equal native values in distinct source scopes shared semantic identity")
	}

	t.Run("exact preserves every occurrence distinctly", func(t *testing.T) {
		t.Parallel()
		type config = declarativeSignalConfig
		source, control := clitest.SignalSource(clitest.SignalSourceOptions[string]{
			Signals: []cli.SignalDescriptor[string]{exactDescriptor},
		})
		runEntered := make(chan struct{})
		finishRun := make(chan struct{})
		collected := make(chan cli.SignalEvent, 3)
		var semantic cli.Signal
		definition := cli.Definition[config]{
			Name: "exact-fidelity",
			Declare: func(root *cli.CommandBuilder[config]) {
				semantic = root.Signals.Source(source).Signal("exact")
				root.Signals.Policy(
					root.Signals.Match.On(semantic).During(cli.SignalPhaseExecution).Each(),
					root.Signals.Action.Handle(cli.SignalHandler[config]{
						Name: "record",
						Handle: func(_ context.Context, _ *config, event cli.SignalEvent) error {
							collected <- event
							return nil
						},
					}),
				)
			},
			Run: func(context.Context, *config) error {
				close(runEntered)
				<-finishRun
				return nil
			},
		}
		app := clitest.Compile(t, definition)
		done := make(chan error, 1)
		go func() { done <- app.Run(t.Context(), cli.RunRequest{}) }()
		<-control.Opened()
		<-runEntered
		times := []time.Time{time.Unix(10, 0), time.Unix(20, 0), time.Unix(30, 0)}
		for i, observedAt := range times {
			if err := control.Notify(cli.SignalNotification[string]{
				Signal:     "exact",
				Origin:     cli.SignalOriginRuntime,
				ObservedAt: observedAt,
			}); err != nil {
				t.Fatal(err)
			}
			select {
			case event := <-collected:
				if event.Signal != semantic || event.Phase != cli.SignalPhaseExecution ||
					event.BatchSize != 1 || event.FirstOccurrence != i+1 || event.LastOccurrence != i+1 ||
					!event.ObservedAt.Equal(observedAt) || !event.FirstObservedAt.Equal(observedAt) {
					t.Fatalf("exact occurrence %d = %#v, want distinct execution occurrence at %v", i+1, event, observedAt)
				}
			case <-time.After(2 * time.Second):
				t.Fatalf("exact occurrence %d was not accepted", i+1)
			}
		}
		close(finishRun)
		if err := <-done; err != nil {
			t.Fatalf("Run() error = %v", err)
		}
	})

	t.Run("coalesced preserves every accepted occurrence in its window", func(t *testing.T) {
		t.Parallel()
		synctest.Test(t, func(t *testing.T) {
			source, control := clitest.SignalSource(clitest.SignalSourceOptions[string]{
				Signals: []cli.SignalDescriptor[string]{coalescedDescriptor},
			})
			executionEntered := make(chan struct{})
			finishExecution := make(chan struct{})
			cleanupEntered := make(chan struct{})
			releaseDeferred := make(chan struct{})
			acknowledged := make(chan cli.SignalEvent, 3)
			collected := make(chan cli.SignalEvent, 1)
			middleware := func(ctx context.Context, _ *struct{}, next cli.MiddlewareNext) error {
				release := cli.DeferSignalActions(ctx)
				err := next(ctx)
				close(cleanupEntered)
				<-releaseDeferred
				release()
				return err
			}
			var semantic cli.Signal
			definition := cli.Definition[struct{}]{ //nolint:dupl // Independent coalesced fixture shares definition scaffolding; policy and assertions differ.
				Name:       "coalesced-fidelity",
				Help:       cli.HelpConfig{Disabled: true},
				Middleware: []cli.Middleware[struct{}]{middleware},
				Declare: func(root *cli.CommandBuilder[struct{}]) {
					semantic = root.Signals.Source(source).Signal("coalesced")
					root.Signals.Policy(
						root.Signals.Match.On(semantic).During(cli.SignalPhaseExecution).Each().ContinueMatching(),
						root.Signals.Action.Handle(cli.SignalHandler[struct{}]{
							Name: "acknowledge",
							Handle: func(_ context.Context, _ *struct{}, event cli.SignalEvent) error {
								acknowledged <- event
								return nil
							},
						}),
					)
					root.Signals.Policy(
						root.Signals.Match.On(semantic).During(cli.SignalPhaseExecution).Deferred().Coalesce(),
						root.Signals.Action.Handle(cli.SignalHandler[struct{}]{
							Name: "record",
							Handle: func(_ context.Context, _ *struct{}, event cli.SignalEvent) error {
								collected <- event
								return nil
							},
						}),
					)
				},
				Run: func(context.Context, *struct{}) error {
					close(executionEntered)
					<-finishExecution
					return nil
				},
			}
			app := clitest.Compile(t, definition)
			done := make(chan error, 1)
			go func() { done <- app.Run(t.Context(), cli.RunRequest{}) }()
			<-control.Opened()
			<-executionEntered
			times := []time.Time{time.Unix(10, 0), time.Unix(20, 0), time.Unix(30, 0)}
			for i, observedAt := range times {
				if err := control.Notify(cli.SignalNotification[string]{
					Signal:     "coalesced",
					Origin:     cli.SignalOriginRuntime,
					ObservedAt: observedAt,
				}); err != nil {
					t.Fatal(err)
				}
				acked := <-acknowledged
				if acked.Signal != semantic || acked.FirstOccurrence != i+1 || acked.BatchSize != 1 {
					t.Fatalf("accepted coalesced notification %d = %#v, want distinct occurrence %d", i+1, acked, i+1)
				}
			}
			synctest.Wait()
			select {
			case early := <-collected:
				t.Fatalf("deferred coalesced window dispatched before release: %#v", early)
			default:
			}
			close(finishExecution)
			<-cleanupEntered
			synctest.Wait()
			close(releaseDeferred)
			if err := <-done; err != nil {
				t.Fatalf("Run() error = %v", err)
			}
			synctest.Wait()
			select {
			case event := <-collected:
				if event.Signal != semantic || event.BatchSize != 3 || event.FirstOccurrence != 1 ||
					event.LastOccurrence != 3 || !event.FirstObservedAt.Equal(times[0]) ||
					!event.LastObservedAt.Equal(times[2]) {
					t.Fatalf("coalesced window = %#v, want all three accepted occurrences", event)
				}
			case <-time.After(2 * time.Second):
				t.Fatal("coalesced window was not dispatched after release")
			}
			select {
			case extra := <-collected:
				t.Fatalf("unexpected extra coalesced window = %#v", extra)
			default:
			}
		})
	})

	t.Run("unknown fidelity rejects at compile", func(t *testing.T) {
		t.Parallel()
		source := cli.SignalSource[string]{
			Signals: []cli.SignalDescriptor[string]{{Signal: "unknown"}},
			Open: func(context.Context) (cli.SignalStream[string], error) {
				return cli.SignalStream[string]{}, nil
			},
		}
		definition := cli.Definition[declarativeSignalConfig]{
			Name: "unknown-fidelity",
			Declare: func(root *cli.CommandBuilder[declarativeSignalConfig]) {
				registered := root.Signals.Source(source).Signal("unknown")
				root.Signals.Policy(root.Signals.Match.On(registered).Each(), root.Signals.Action.Ignore())
			},
		}
		_, err := cli.Compile(definition)
		if err == nil {
			t.Fatal("Compile accepted a source descriptor without valid delivery fidelity")
		}
		clitest.Diagnostics(err).Require(t, clitest.Diagnostic(cli.DiagnosticInvalidDeclaration).Present())
	})
}

// Source overflow is recognized structurally, projected at the Source
// boundary with zero endpoint identity, and carries the source-supplied exact
// occupancy or the documented zero/zero unavailable marker. Error text and
// internally inconsistent occupancy never become source-overflow diagnostics.
func TestSignalSourceOverflowUsesStructuredSourceBoundaryAndExactCounts(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name         string
		failure      error
		wantOverflow bool
		wantCause    bool
		capacity     int
		buffered     int
	}{
		{
			name:         "exact occupancy",
			failure:      fmt.Errorf("ordinary source stream: %w", &cli.SignalSourceOverflowError{Capacity: 4, Buffered: 4}),
			wantOverflow: true,
			wantCause:    true,
			capacity:     4,
			buffered:     4,
		},
		{
			name:         "unavailable occupancy",
			failure:      &cli.SignalSourceOverflowError{},
			wantOverflow: true,
			wantCause:    true,
		},
		{
			// Inconsistent occupancy is not an accepted source-overflow
			// carrier. The runtime rejects it as a generic source failure; the
			// malformed carrier is not required to survive as a public cause.
			name:    "inconsistent occupancy is source failure",
			failure: &cli.SignalSourceOverflowError{Capacity: 4, Buffered: 2},
		},
		{
			name:      "overflow text is not structural",
			failure:   errors.New("commandment: signal source overflow"),
			wantCause: true,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			var opened, closed atomic.Int32
			source := cli.SignalSource[string]{
				Signals: []cli.SignalDescriptor[string]{sourceSignalDescriptor("overflow")},
				Open: func(context.Context) (cli.SignalStream[string], error) {
					opened.Add(1)
					return cli.SignalStream[string]{
						Receive: func(context.Context) (cli.SignalNotification[string], error) {
							return cli.SignalNotification[string]{}, test.failure
						},
						Close: func() error {
							closed.Add(1)
							return nil
						},
					}, nil
				},
			}
			app := signalSourcesApp(t, source)
			ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
			defer cancel()
			err := app.Run(ctx, cli.RunRequest{})
			if err == nil {
				t.Fatal("Run() returned nil for a terminal source failure")
			}
			if test.wantCause && !errors.Is(err, test.failure) {
				t.Fatalf("Run() error = %v, want preserved source failure %v", err, test.failure)
			}
			if opened.Load() != 1 || closed.Load() != 1 {
				t.Fatalf("source open/close = %d/%d, want 1/1", opened.Load(), closed.Load())
			}
			var found int
			for _, diagnostic := range cli.Diagnostics(err).Diagnostics {
				if diagnostic.Code != cli.DiagnosticSignalOverflow || diagnostic.SignalOverflow == nil {
					continue
				}
				found++
				state := diagnostic.SignalOverflow
				if state.Boundary != cli.SignalOverflowBoundarySource {
					t.Fatalf("overflow boundary = %v, want only Source (not Endpoint/Routing)", state.Boundary)
				}
				if state.EndpointID != 0 {
					t.Fatalf("source overflow endpoint identity = %d, want 0", state.EndpointID)
				}
				if state.Capacity != test.capacity || state.Buffered != test.buffered {
					t.Fatalf("source overflow counts = %d/%d, want %d/%d", state.Capacity, state.Buffered, test.capacity, test.buffered)
				}
			}
			want := 0
			if test.wantOverflow {
				want = 1
			}
			if found != want {
				t.Fatalf("source-boundary overflow diagnostics = %d, want %d", found, want)
			}
		})
	}
}

// Deferral tokens compose by outstanding count and gate only deferred
// policies. Non-deferred policies and source acceptance continue while the
// tokens are held, and repeated release is harmless.
func TestDeferSignalActionsTokensComposeAndGateOnlyDeferredActions(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		source, control := clitest.SignalSource(clitest.SignalSourceOptions[string]{
			Signals: []cli.SignalDescriptor[string]{exactStringSignal("gated", 0)},
		})
		executionEntered := make(chan struct{})
		finishExecution := make(chan struct{})
		tokens := make(chan [2]func(), 1)
		acknowledged := make(chan cli.SignalEvent, 2)
		deferred := make(chan cli.SignalEvent, 2)
		middleware := func(ctx context.Context, _ *struct{}, next cli.MiddlewareNext) error {
			// Both tokens belong to the same admitted Run and compose by
			// outstanding count. The test owns the release order while Run is
			// still blocked in its application handler.
			first := cli.DeferSignalActions(ctx)
			second := cli.DeferSignalActions(ctx)
			tokens <- [2]func(){first, second}
			return next(ctx)
		}
		var semantic cli.Signal
		definition := cli.Definition[struct{}]{ //nolint:dupl // Independent token fixture shares definition scaffolding; policy and assertions differ.
			Name:       "deferral-tokens",
			Help:       cli.HelpConfig{Disabled: true},
			Middleware: []cli.Middleware[struct{}]{middleware},
			Declare: func(root *cli.CommandBuilder[struct{}]) {
				semantic = root.Signals.Source(source).Signal("gated")
				root.Signals.Policy(
					root.Signals.Match.On(semantic).During(cli.SignalPhaseExecution).Each().ContinueMatching(),
					root.Signals.Action.Handle(cli.SignalHandler[struct{}]{
						Name: "acknowledge",
						Handle: func(_ context.Context, _ *struct{}, event cli.SignalEvent) error {
							acknowledged <- event
							return nil
						},
					}),
				)
				root.Signals.Policy(
					root.Signals.Match.On(semantic).During(cli.SignalPhaseExecution).Deferred().Each(),
					root.Signals.Action.Handle(cli.SignalHandler[struct{}]{
						Name: "deferred",
						Handle: func(_ context.Context, _ *struct{}, event cli.SignalEvent) error {
							deferred <- event
							return nil
						},
					}),
				)
			},
			Run: func(context.Context, *struct{}) error {
				close(executionEntered)
				<-finishExecution
				return nil
			},
		}
		app := clitest.Compile(t, definition)
		done := make(chan error, 1)
		go func() { done <- app.Run(t.Context(), cli.RunRequest{}) }()
		<-control.Opened()
		<-executionEntered
		releases := <-tokens
		for i := range 2 {
			if err := control.Notify(cli.SignalNotification[string]{Signal: "gated"}); err != nil {
				t.Fatal(err)
			}
			acked := <-acknowledged
			if acked.FirstOccurrence != i+1 || acked.BatchSize != 1 {
				t.Fatalf("accepted occurrence %d = %#v, want acceptance during deferral", i+1, acked)
			}
		}
		synctest.Wait()
		select {
		case event := <-deferred:
			t.Fatalf("deferred action dispatched with two tokens outstanding: %#v", event)
		default:
		}
		releases[1]()
		releases[1]() // idempotent release
		synctest.Wait()
		select {
		case event := <-deferred:
			t.Fatalf("deferred action dispatched with one token outstanding: %#v", event)
		default:
		}
		releases[0]()
		releases[0]() // idempotent release
		synctest.Wait()
		close(finishExecution)
		if err := <-done; err != nil {
			t.Fatalf("Run() error = %v", err)
		}
		synctest.Wait()
		first := <-deferred
		second := <-deferred
		if first.FirstOccurrence != 1 || second.FirstOccurrence != 2 ||
			first.BatchSize != 1 || second.BatchSize != 1 ||
			first.Phase != cli.SignalPhaseExecution || second.Phase != cli.SignalPhaseExecution {
			t.Fatalf("deferred order = %#v then %#v, want execution occurrences 1 then 2", first, second)
		}
		// Releases after runtime closure are inert no-ops, not second effects.
		releases[0]()
		releases[1]()
	})
}

func requireSignalDeferralPanic(ctx context.Context, t *testing.T, label string) {
	t.Helper()
	defer func() {
		if recover() == nil {
			t.Fatalf("%s: DeferSignalActions did not reject the context", label)
		}
	}()
	_ = cli.DeferSignalActions(ctx)
}

// DeferSignalActions rejects non-Run, pre-admission analysis, and stale
// post-Run contexts as programmer misuse.
func TestDeferSignalActionsRejectsNonRunPreAdmissionAndStaleContexts(t *testing.T) {
	t.Parallel()
	t.Run("non-run context", func(t *testing.T) {
		t.Parallel()
		requireSignalDeferralPanic(context.Background(), t, "non-run context")
	})
	t.Run("pre-admission analysis context", func(t *testing.T) {
		t.Parallel()
		var providerCalls atomic.Int32
		var panicked atomic.Bool
		definition := cli.Definition[declarativeSignalConfig]{
			Name: "pre-admission-deferral",
			Declare: func(root *cli.CommandBuilder[declarativeSignalConfig]) {
				root.Subcommands.CommandsFrom(func(ctx context.Context, batch *cli.CommandBatch[declarativeSignalConfig]) error {
					providerCalls.Add(1)
					func() {
						defer func() { panicked.Store(recover() != nil) }()
						_ = cli.DeferSignalActions(ctx)
					}()
					batch.Command(cli.Command[declarativeSignalConfig]{Name: "dynamic"})
					return nil
				})
			},
		}
		app := clitest.Compile(t, definition)
		clitest.Inspect(t.Context(), app, cli.InspectionRequest{}).Require(t, clitest.InspectionReady())
		if providerCalls.Load() == 0 {
			t.Fatal("analysis provider did not run")
		}
		if !panicked.Load() {
			t.Fatal("DeferSignalActions accepted a pre-admission analysis context")
		}
	})
	t.Run("stale execution context", func(t *testing.T) {
		t.Parallel()
		type config = declarativeSignalConfig
		source, _ := clitest.SignalSource(clitest.SignalSourceOptions[string]{
			Signals: []cli.SignalDescriptor[string]{exactStringSignal("stale", 0)},
		})
		executionContext := make(chan context.Context, 1)
		var semantic cli.Signal
		definition := cli.Definition[config]{
			Name: "stale-deferral",
			Help: cli.HelpConfig{Disabled: true},
			Middleware: []cli.Middleware[config]{func(ctx context.Context, _ *config, next cli.MiddlewareNext) error {
				executionContext <- ctx
				return next(ctx)
			}},
			Declare: func(root *cli.CommandBuilder[config]) {
				semantic = root.Signals.Source(source).Signal("stale")
				root.Signals.Policy(
					root.Signals.Match.On(semantic).During(cli.SignalPhaseExecution).Each(),
					root.Signals.Action.Ignore(),
				)
			},
			Run: func(context.Context, *config) error { return nil },
		}
		app := clitest.Compile(t, definition)
		if err := app.Run(t.Context(), cli.RunRequest{}); err != nil {
			t.Fatalf("Run() error = %v", err)
		}
		stale := <-executionContext
		requireSignalDeferralPanic(stale, t, "stale execution context")
	})
}

// Each source preserves its own local notification order. Bounded
// acknowledgements define the operation-wide accepted sequence without
// claiming any pre-acceptance total order across independent sources.
func TestSignalSourceLocalOrderDefinesBoundedOperationAcceptanceOrder(t *testing.T) {
	t.Parallel()
	type step struct {
		source int
		at     time.Time
	}
	type observation struct {
		signal cli.Signal
		at     time.Time
	}
	scenarios := []struct {
		name  string
		steps []step
	}{
		{
			name: "interleaved first source leading",
			steps: []step{
				{source: 0, at: time.Unix(10, 0)},
				{source: 1, at: time.Unix(20, 0)},
				{source: 0, at: time.Unix(30, 0)},
				{source: 1, at: time.Unix(40, 0)},
			},
		},
		{
			name: "interleaved second source leading",
			steps: []step{
				{source: 1, at: time.Unix(20, 0)},
				{source: 0, at: time.Unix(10, 0)},
				{source: 1, at: time.Unix(40, 0)},
				{source: 0, at: time.Unix(30, 0)},
			},
		},
	}
	for _, scenario := range scenarios {
		t.Run(scenario.name, func(t *testing.T) {
			t.Parallel()
			type config = declarativeSignalConfig
			firstSource, firstControl := clitest.SignalSource(clitest.SignalSourceOptions[string]{
				Signals: []cli.SignalDescriptor[string]{exactStringSignal("first", 0)},
			})
			secondSource, secondControl := clitest.SignalSource(clitest.SignalSourceOptions[int]{
				Signals: []cli.SignalDescriptor[int]{{Signal: 2, Fidelity: cli.SignalSourceDeliveryFidelityExact}},
			})
			accepted := make(chan observation, len(scenario.steps))
			runEntered := make(chan struct{})
			finishRun := make(chan struct{})
			var finishOnce sync.Once
			releaseRun := func() { finishOnce.Do(func() { close(finishRun) }) }
			t.Cleanup(releaseRun)
			var firstSemantic, secondSemantic cli.Signal
			definition := cli.Definition[config]{
				Name: "multisource-order",
				Declare: func(root *cli.CommandBuilder[config]) {
					firstSemantic = root.Signals.Source(firstSource).Signal("first")
					secondSemantic = root.Signals.Source(secondSource).Signal(2)
					record := cli.SignalHandler[config]{
						Name: "record",
						Handle: func(_ context.Context, _ *config, event cli.SignalEvent) error {
							accepted <- observation{signal: event.Signal, at: event.ObservedAt}
							return nil
						},
					}
					root.Signals.Policy(
						root.Signals.Match.On(firstSemantic).During(cli.SignalPhaseExecution).Each(),
						root.Signals.Action.Handle(record),
					)
					root.Signals.Policy(
						root.Signals.Match.On(secondSemantic).During(cli.SignalPhaseExecution).Each(),
						root.Signals.Action.Handle(record),
					)
				},
				Run: func(_ context.Context, _ *config) error {
					close(runEntered)
					<-finishRun
					return nil
				},
			}
			app := clitest.Compile(t, definition)
			ctx, cancel := context.WithCancel(t.Context())
			done := make(chan error, 1)
			go func() { done <- app.Run(ctx, cli.RunRequest{}) }()
			awaitSignalReadiness(t, "first signal source opening", firstControl.Opened())
			awaitSignalReadiness(t, "second signal source opening", secondControl.Opened())
			awaitSignalReadiness(t, "Run entry", runEntered)
			observations := make([]observation, 0, len(scenario.steps))
			for _, step := range scenario.steps {
				switch step.source {
				case 0:
					if err := firstControl.Notify(cli.SignalNotification[string]{
						Signal: "first", Origin: cli.SignalOriginRuntime, ObservedAt: step.at,
					}); err != nil {
						t.Fatal(err)
					}
				case 1:
					if err := secondControl.Notify(cli.SignalNotification[int]{
						Signal: 2, Origin: cli.SignalOriginRuntime, ObservedAt: step.at,
					}); err != nil {
						t.Fatal(err)
					}
				}
				// Bounded acknowledgement: the next source emission begins only
				// after this notification has crossed canonical acceptance.
				select {
				case got := <-accepted:
					wantSignal := firstSemantic
					if step.source == 1 {
						wantSignal = secondSemantic
					}
					if got.signal != wantSignal || !got.at.Equal(step.at) {
						t.Fatalf("accepted observation = %#v, want source %d at %v", got, step.source, step.at)
					}
					observations = append(observations, got)
				case <-time.After(2 * time.Second):
					t.Fatalf("notification from source %d was not accepted", step.source)
				}
			}
			select {
			case extra := <-accepted:
				t.Fatalf("unexpected extra accepted notification = %#v", extra)
			default:
			}
			releaseRun()
			cancel()
			if err := receiveSignalObservation(t, "Run completion", done); err != nil && !errors.Is(err, context.Canceled) {
				t.Fatalf("Run() after cancellation = %v", err)
			}
			// Verify each source's local order from the acknowledged sequence.
			var firstTimes, secondTimes []time.Time
			for _, got := range observations {
				if got.signal == firstSemantic {
					firstTimes = append(firstTimes, got.at)
				} else {
					secondTimes = append(secondTimes, got.at)
				}
			}
			if len(firstTimes) != 2 || len(secondTimes) != 2 {
				t.Fatalf("acknowledged source observations = first %v second %v, want two each", firstTimes, secondTimes)
			}
			if !slices.IsSortedFunc(firstTimes, time.Time.Compare) || !slices.IsSortedFunc(secondTimes, time.Time.Compare) {
				t.Fatalf("per-source local order regressed: first=%v second=%v", firstTimes, secondTimes)
			}
		})
	}
}

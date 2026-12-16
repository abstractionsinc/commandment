package clitest_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestSignalSourceIntegratesWithPublicSignalRuntime(t *testing.T) {
	t.Parallel()
	type config struct{ Events <-chan cli.SignalEvent }
	descriptor := cli.SignalDescriptor[string]{
		Signal:   "reload",
		Fidelity: cli.SignalSourceDeliveryFidelityExact,
	}
	sourceOptions := clitest.SignalSourceOptions[string]{
		Signals: []cli.SignalDescriptor[string]{descriptor},
	}
	source, control := clitest.SignalSource(sourceOptions)
	received := make(chan cli.SignalEvent, 1)
	run := func(ctx context.Context, configuration *config) error {
		select {
		case event := <-configuration.Events:
			received <- event
			return nil
		case <-ctx.Done():
			return context.Cause(ctx)
		case <-time.After(2 * time.Second):
			return errors.New("signal endpoint delivery timed out")
		}
	}
	declare := func(root *cli.CommandBuilder[config]) {
		registered := root.Signals.Source(source)
		endpoint := root.Signals.Endpoint(&root.Config.Events)
		match := root.Signals.Match.On(registered.Signal("reload")).During(cli.SignalPhaseExecution).Each()
		plan := root.Signals.Action.Emit(endpoint)
		root.Signals.Policy(match, plan)
	}
	definition := cli.Definition[config]{
		Name:    "signal-integration",
		Run:     run,
		Declare: declare,
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	runDone := make(chan error, 1)
	testCtx := t.Context()
	go func() { runDone <- app.Run(testCtx, cli.RunRequest{}) }()
	select {
	case <-control.Opened():
	case <-time.After(2 * time.Second):
		t.Fatal("clitest.SignalSource was not opened for execution")
	}
	observedAt := time.Unix(10, 0)
	value := cli.SignalNotification[string]{
		Signal:     "reload",
		Origin:     cli.SignalOriginRuntime,
		ObservedAt: observedAt,
	}
	if err := control.Notify(value); err != nil {
		t.Fatalf("Notify: %v", err)
	}
	select {
	case err := <-runDone:
		if err != nil {
			t.Fatalf("Run: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Run did not complete after signal endpoint delivery")
	}
	select {
	case event := <-received:
		if event.BatchSize != 1 {
			t.Fatal("emitted signal event (check 1): event.BatchSize != 1 = true, want false")
		}
		if event.FirstOccurrence != 1 {
			t.Fatal("emitted signal event (check 2): event.FirstOccurrence != 1 = true, want false")
		}
		if event.LastOccurrence != 1 {
			t.Fatal("emitted signal event (check 3): event.LastOccurrence != 1 = true, want false")
		}

	default:
		t.Fatal("Run completed without exposing the routed signal event")
	}
	select {
	case <-control.Closed():
	case <-time.After(2 * time.Second):
		t.Fatal("clitest.SignalSource did not close after Run")
	}
}

func TestSignalSourceInstancesRetainSeparateLifetimes(t *testing.T) {
	t.Parallel()
	options := clitest.SignalSourceOptions[string]{
		Signals: []cli.SignalDescriptor[string]{{
			Signal:   "first",
			Fidelity: cli.SignalSourceDeliveryFidelityExact,
		}},
	}
	first, firstControl := clitest.SignalSource(options)
	secondOptions := clitest.SignalSourceOptions[string]{
		Signals: []cli.SignalDescriptor[string]{{
			Signal:   "second",
			Fidelity: cli.SignalSourceDeliveryFidelityExact,
		}},
	}
	second, secondControl := clitest.SignalSource(secondOptions)
	testCtx := t.Context()
	firstStream, err := first.Open(testCtx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := firstStream.Close(); err != nil {
			t.Error(err)
		}
	}()
	select {
	case <-firstControl.Opened():
	default:
		t.Fatal("first fixture not opened")
	}
	select {
	case <-secondControl.Opened():
		t.Fatal("second fixture opened with first")
	default:
	}
	secondStream, err := second.Open(testCtx)
	if err != nil {
		t.Fatal(err)
	}
	if err := firstControl.Notify(cli.SignalNotification[string]{
		Signal: "first",
	}); err != nil {
		t.Fatal(err)
	}
	if err := secondControl.Notify(cli.SignalNotification[string]{
		Signal: "second",
	}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(testCtx, time.Second)
	defer cancel()
	{
		got, err := firstStream.Receive(ctx)
		if err != nil {
			t.Fatal("first delivery (check 1): err is non-nil, want nil")
		}
		if got.Signal != "first" {
			t.Fatal("first delivery (check 2): got.Signal != \"first\" = true, want false")
		}
	}

	{
		got, err := secondStream.Receive(ctx)
		if err != nil {
			t.Fatal("second delivery (check 1): err is non-nil, want nil")
		}
		if got.Signal != "second" {
			t.Fatal("second delivery (check 2): got.Signal != \"second\" = true, want false")
		}
	}

	if err := secondStream.Close(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-secondControl.Closed():
	default:
		t.Fatal("second fixture did not close")
	}
	select {
	case <-firstControl.Closed():
		t.Fatal("first fixture closed with second")
	default:
	}
}

const (
	fixtureSignalInterrupt = "interrupt"
	fixtureSignalMutated   = "mutated"
	fixtureSignalTerminate = "terminate"
)

func fixtureDescriptor(signal string, reraisable bool) cli.SignalDescriptor[string] {
	capabilities := cli.SignalSourceCapabilities(0)
	if reraisable {
		capabilities |= cli.SignalSourceCapabilityReraise
	}
	descriptor := cli.SignalDescriptor[string]{
		Signal:       signal,
		Capabilities: capabilities,
		Fidelity:     cli.SignalSourceDeliveryFidelityExact,
	}
	return descriptor
}

func TestSignalSourceFixtureOrdinaryLifecycleAndRetainedReraiseHistory(t *testing.T) {
	t.Parallel()
	wantClose := fmt.Errorf("close: %w", errors.ErrUnsupported)
	descriptor := fixtureDescriptor(fixtureSignalInterrupt, true)
	options := clitest.SignalSourceOptions[string]{
		Signals:    []cli.SignalDescriptor[string]{descriptor},
		CloseError: wantClose,
	}
	source, control := clitest.SignalSource(options)
	testCtx := t.Context()
	stream, err := source.Open(testCtx)
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-control.Opened():
	case <-time.After(time.Second):
		t.Fatal("ordinary source did not report Opened")
	}
	sentNotification := cli.SignalNotification[string]{
		Signal: fixtureSignalInterrupt,
	}
	if err := control.Notify(sentNotification); err != nil {
		t.Fatal(err)
	}
	notification, err := stream.Receive(testCtx)
	if err != nil {
		t.Fatal("Receive() (check 1): err is non-nil, want nil")
	}
	if notification.Signal != fixtureSignalInterrupt {
		t.Fatal("Receive() (check 2): notification.Signal != fixtureSignalInterrupt = true, want false")
	}

	if err := source.Reraise(testCtx, fixtureSignalInterrupt); err != nil {
		t.Fatal(err)
	}
	if err := source.Reraise(testCtx, fixtureSignalInterrupt); err != nil {
		t.Fatal(err)
	}
	for index := range 2 {
		testCtx := t.Context()
		ctx, cancel := context.WithTimeout(testCtx, time.Second)
		got, ok, err := control.Reraises(ctx, index)
		cancel()
		if err != nil {
			t.Fatal("Reraises( (check 1): err is non-nil, want nil")
		}
		if !ok {
			t.Fatal("Reraises( (check 2): ok = false, want true")
		}
		if got != fixtureSignalInterrupt {
			t.Fatal("Reraises( (check 3): got != fixtureSignalInterrupt = true, want false")
		}
	}
	if err := stream.Close(); !errors.Is(err, wantClose) {
		t.Fatalf("Close() = %v, want %v", err, wantClose)
	}
	select {
	case <-control.Closed():
	case <-time.After(time.Second):
		t.Fatal("ordinary source did not report Closed")
	}
}

func TestSignalSourceFixtureReceiveAcknowledgesExactCancellation(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name   string
		queued bool
	}{
		{
			name:   "canceled-empty",
			queued: false,
		},
		{
			name:   "queued-failure",
			queued: true,
		},
	}
	for _, scenario := range cases {
		t.Run(scenario.name, func(t *testing.T) {
			t.Parallel()
			options := clitest.SignalSourceOptions[string]{
				Signals: []cli.SignalDescriptor[string]{fixtureDescriptor(fixtureSignalInterrupt, false)},
			}
			source, control := clitest.SignalSource(options)
			testCtx := t.Context()
			stream, err := source.Open(testCtx)
			if err != nil {
				t.Fatal(err)
			}
			cause := errors.New("receive cancellation")
			live := errors.New("independent live source failure")
			if scenario.queued {
				if err := control.Fail(live); err != nil {
					t.Fatal(err)
				}
			}
			ctx, cancel := context.WithCancelCause(testCtx)
			cancel(cause)
			_, err = stream.Receive(ctx)
			want := cause
			if scenario.queued {
				want = live
			}
			if err != want { //nolint:errorlint,err113 // The fixture owns the exact acknowledgment or injected failure.
				t.Fatalf("queued=%t: Receive error=%v, want exact %v", scenario.queued, err, want)
			}
			if err := stream.Close(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestSignalSourceFixtureOrdinaryFailureIsOrderedAfterNotifications(t *testing.T) {
	t.Parallel()
	wantFailure := fmt.Errorf("source failed: %w", errors.ErrUnsupported)
	descriptor := fixtureDescriptor(fixtureSignalInterrupt, false)
	options := clitest.SignalSourceOptions[string]{
		Signals: []cli.SignalDescriptor[string]{descriptor},
	}
	source, control := clitest.SignalSource(options)
	ctx := t.Context()
	stream, err := source.Open(ctx)
	if err != nil {
		t.Fatal(err)
	}
	notification := cli.SignalNotification[string]{
		Signal: fixtureSignalInterrupt,
	}
	if err := control.Notify(notification); err != nil {
		t.Fatal(err)
	}
	if err := control.Fail(wantFailure); err != nil {
		t.Fatal(err)
	}
	got, err := stream.Receive(ctx)
	if err != nil {
		t.Fatal("first Receive() (check 1): err is non-nil, want nil")
	}
	if got.Signal != fixtureSignalInterrupt {
		t.Fatal("first Receive() (check 2): got.Signal != fixtureSignalInterrupt = true, want false")
	}

	if _, err := stream.Receive(ctx); !errors.Is(err, wantFailure) {
		t.Fatalf("second Receive() = %v, want %v", err, wantFailure)
	}
	_ = stream.Close()
}

func TestSignalWatchSourceFixtureRecordsDetachedWatchStates(t *testing.T) {
	t.Parallel()
	descriptors := []cli.SignalDescriptor[string]{
		fixtureDescriptor(fixtureSignalInterrupt, false),
		fixtureDescriptor(fixtureSignalTerminate, false),
	}
	options := clitest.SignalWatchSourceOptions[string]{
		Signals: descriptors,
	}
	source, control := clitest.SignalWatchSource(options)
	initial := []string{fixtureSignalInterrupt}
	testCtx := t.Context()
	subscription, err := source.Subscribe(testCtx, 1, initial)
	if err != nil {
		t.Fatal(err)
	}
	initial[0] = fixtureSignalMutated
	next := []string{fixtureSignalTerminate}
	if err := subscription.SetWatch(testCtx, 2, next); err != nil {
		t.Fatal(err)
	}
	next[0] = fixtureSignalMutated
	want := []clitest.SignalWatchState[string]{
		{
			Revision: 1,
			Signals:  []string{fixtureSignalInterrupt},
		},
		{
			Revision: 2,
			Signals:  []string{fixtureSignalTerminate},
		},
	}
	for index, expected := range want {
		testCtx := t.Context()
		ctx, cancel := context.WithTimeout(testCtx, time.Second)
		got, ok, err := control.WatchStates(ctx, index)
		cancel()
		if err != nil {
			t.Fatal("WatchStates( (check 1): err is non-nil, want nil")
		}
		if !ok {
			t.Fatal("WatchStates( (check 2): ok = false, want true")
		}
		if got.Revision != expected.Revision {
			t.Fatal("WatchStates( (check 3): got.Revision != expected.Revision = true, want false")
		}
		if !slices.Equal(got.Signals, expected.Signals) {
			t.Fatal("WatchStates( (check 4): !slices.Equal(got.Signals, expected.Signals) = true, want false")
		}

		got.Signals[0] = "caller-mutated"
	}
	if err := subscription.Close(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-control.Closed():
	case <-time.After(time.Second):
		t.Fatal("advanced source did not report Closed")
	}
}

func TestSignalWatchSourceFixtureEventsAndReraiseUseNativeDomain(t *testing.T) {
	t.Parallel()
	descriptor := fixtureDescriptor(fixtureSignalTerminate, true)
	options := clitest.SignalWatchSourceOptions[string]{
		Signals: []cli.SignalDescriptor[string]{descriptor},
	}
	source, control := clitest.SignalWatchSource(options)
	initial := []string{fixtureSignalTerminate}
	testCtx := t.Context()
	subscription, err := source.Subscribe(testCtx, 1, initial)
	if err != nil {
		t.Fatal(err)
	}
	notification := cli.SignalNotification[string]{
		Signal: fixtureSignalTerminate,
	}
	if err := control.Notify(notification); err != nil {
		t.Fatal(err)
	}
	select {
	case event := <-subscription.Events:
		if event.Kind != cli.SignalSubscriptionEventNotification {
			t.Fatalf("event (check 1): event.Kind = %v, want %v", event.Kind, cli.SignalSubscriptionEventNotification)
		}
		if event.Revision != 1 {
			t.Fatalf("event (check 2): event.Revision = %v, want %v", event.Revision, 1)
		}
		if event.Notification.Signal != fixtureSignalTerminate {
			t.Fatal("event (check 3): event.Notification.Signal != fixtureSignalTerminate = true, want false")
		}

	case <-time.After(time.Second):
		t.Fatal("advanced notification not delivered")
	}
	if err := source.Reraise(testCtx, fixtureSignalTerminate); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(testCtx, time.Second)
	got, ok, err := control.Reraises(ctx, 0)
	cancel()
	if err != nil {
		t.Fatal("Reraises(0) (check 1): err is non-nil, want nil")
	}
	if !ok {
		t.Fatal("Reraises(0) (check 2): ok = false, want true")
	}
	if got != fixtureSignalTerminate {
		t.Fatal("Reraises(0) (check 3): got != fixtureSignalTerminate = true, want false")
	}

	if err := subscription.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestSignalSourceFixtureConstructorsSnapshotDescriptors(t *testing.T) {
	t.Parallel()
	descriptors := []cli.SignalDescriptor[string]{fixtureDescriptor(fixtureSignalInterrupt, false)}
	ordinaryOptions := clitest.SignalSourceOptions[string]{
		Signals: descriptors,
	}
	advancedOptions := clitest.SignalWatchSourceOptions[string]{
		Signals: descriptors,
	}
	ordinary, _ := clitest.SignalSource(ordinaryOptions)
	advanced, _ := clitest.SignalWatchSource(advancedOptions)
	descriptors[0].Signal = fixtureSignalMutated
	if ordinary.Signals[0].Signal != fixtureSignalInterrupt {
		t.Fatal("fixture constructors did not snapshot descriptors (check 1): ordinary.Signals[0].Signal != fixtureSignalInterrupt = true, want false")
	}
	if advanced.Signals[0].Signal != fixtureSignalInterrupt {
		t.Fatal("fixture constructors did not snapshot descriptors (check 2): advanced.Signals[0].Signal != fixtureSignalInterrupt = true, want false")
	}
}

func TestSignalSourceFixtureInvalidObservationMethodsPanic(t *testing.T) {
	t.Parallel()

	operations := []struct {
		name string
		run  func()
	}{
		{
			name: "ordinary opened",
			run:  func() { var control clitest.SignalSourceControl[string]; _ = control.Opened() },
		},
		{
			name: "ordinary reraises",
			run: func() {
				var control clitest.SignalSourceControl[string]
				ctx := t.Context()
				_, _, _ = control.Reraises(ctx, 0)
			},
		},
		{
			name: "ordinary closed",
			run:  func() { var control clitest.SignalSourceControl[string]; _ = control.Closed() },
		},
		{
			name: "advanced watch changes",
			run: func() {
				var control clitest.SignalWatchSourceControl[string]
				ctx := t.Context()
				_, _, _ = control.WatchStates(ctx, 0)
			},
		},
		{
			name: "advanced reraises",
			run: func() {
				var control clitest.SignalWatchSourceControl[string]
				ctx := t.Context()
				_, _, _ = control.Reraises(ctx, 0)
			},
		},
		{
			name: "advanced closed",
			run:  func() { var control clitest.SignalWatchSourceControl[string]; _ = control.Closed() },
		},
	}

	for _, operation := range operations {
		t.Run(operation.name, func(t *testing.T) {
			t.Parallel()
			defer func() {
				recovered := recover()
				recoveredErr, ok := recovered.(error)
				if !ok || recoveredErr == nil {
					t.Fatalf("invalid fixture operation panic = %#v, want an error", recovered)
				}
			}()
			operation.run()
		})
	}
}

func TestSignalSourceFixtureDescriptorSnapshotOwnsReraiseCapability(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name       string
		reraisable bool
	}{
		{
			name:       "without-native-reraise",
			reraisable: false,
		},
		{
			name:       "with-native-reraise",
			reraisable: true,
		},
	}
	for _, scenario := range cases {
		t.Run(scenario.name, func(t *testing.T) {
			t.Parallel()
			descriptors := []cli.SignalDescriptor[string]{fixtureDescriptor(fixtureSignalInterrupt, scenario.reraisable)}
			ordinaryOptions := clitest.SignalSourceOptions[string]{
				Signals: descriptors,
			}
			advancedOptions := clitest.SignalWatchSourceOptions[string]{
				Signals: descriptors,
			}
			ordinary, _ := clitest.SignalSource(ordinaryOptions)
			advanced, _ := clitest.SignalWatchSource(advancedOptions)

			want := scenario.reraisable
			if (ordinary.Reraise != nil) != want {
				t.Fatalf("ordinary Reraise presence = %t, snapshot capability = %t", ordinary.Reraise != nil, want)
			}

			if (advanced.Reraise != nil) != want {
				t.Fatalf("advanced Reraise presence = %t, snapshot capability = %t", advanced.Reraise != nil, want)
			}
		})
	}
}

func TestAdvancedSignalEventTransferAndAbandonment(t *testing.T) {
	t.Parallel()
	source, control := clitest.SignalWatchSource(clitest.SignalWatchSourceOptions[int]{})
	ctx := t.Context()
	subscription, err := source.Subscribe(ctx, 1, []int{7})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := subscription.Close(); err != nil {
			t.Errorf("close signal subscription: %v", err)
		}
	})
	for range 256 {
		sender := new(cli.SignalSender)
		if err := control.Notify(cli.SignalNotification[int]{
			Signal: 7,
			Sender: sender,
		}); err != nil {
			t.Fatal(err)
		}
		select {
		case event := <-subscription.Events:
			if event.Revision != 1 || event.Notification.Signal != 7 || event.Notification.Sender == nil || event.Notification.Sender == sender {
				t.Fatalf("wrong event transfer: %#v", event)
			}
		case <-t.Context().Done():
			contextErr := t.Context().Err()
			t.Fatal(contextErr)
		}
	}
	if err := control.Notify(cli.SignalNotification[int]{
		Signal: 7,
		Sender: new(cli.SignalSender),
	}); err != nil {
		t.Fatal(err)
	}
	if err := subscription.Close(); err != nil {
		t.Fatal(err)
	}
	timer := time.NewTimer(3 * time.Second)
	defer timer.Stop()
	for {
		select {
		case _, ok := <-subscription.Events:
			if !ok {
				return
			}
		case <-timer.C:
			t.Fatal("live event stream failed to close")
		}
	}
}

func indexedReraiseDescriptor() cli.SignalDescriptor[int] {
	descriptor := cli.SignalDescriptor[int]{
		Signal:       17,
		Capabilities: cli.SignalSourceCapabilityReraise,
		Fidelity:     cli.SignalSourceDeliveryFidelityExact,
	}
	return descriptor
}

// No fixture-owned observation goroutine is started. Every one of these
// callers returns on cancellation even if no native callback will ever run.
func TestIndexedNativeObservationCancelManyAbandonedCallers(t *testing.T) {
	t.Parallel()
	for _, advanced := range []bool{false, true} {
		t.Run(fmt.Sprintf("advanced=%v", advanced), func(t *testing.T) {
			t.Parallel()
			const abandoned = 128
			for i := range abandoned {
				var observe func(context.Context, int) (int, bool, error)
				if advanced {
					options := clitest.SignalWatchSourceOptions[int]{
						Signals: []cli.SignalDescriptor[int]{indexedReraiseDescriptor()},
					}
					source, control := clitest.SignalWatchSource(options)
					if source.Reraise == nil {
						t.Fatal("native callback capability missing")
					}
					observe = control.Reraises
				} else {
					options := clitest.SignalSourceOptions[int]{
						Signals: []cli.SignalDescriptor[int]{indexedReraiseDescriptor()},
					}
					source, control := clitest.SignalSource(options)
					if source.Reraise == nil {
						t.Fatal("native callback capability missing")
					}
					observe = control.Reraises
				}
				testCtx := t.Context()
				ctx, cancel := context.WithCancelCause(testCtx)
				cause := fmt.Errorf("abandoned caller %d", i)
				settled := make(chan error, 1)
				go func() {
					_, ok, err := observe(ctx, 0)
					if ok {
						settled <- errors.New("canceled unread index was present")
						return
					}
					settled <- err
				}()
				cancel(cause)
				select {
				case err := <-settled:
					if !errors.Is(err, cause) {
						t.Fatalf("caller %d cancellation = %v; want cause", i, err)
					}
				case <-time.After(3 * time.Second):
					t.Fatalf("caller %d left an unowned wait", i)
				}
			}
		})
	}
}

// A pre-Close waiter may give up without losing any accepted watch revision.
// This schedule also disproves bounded buffers and producer-side backpressure.
func TestIndexedWatchAbandonRetainsAllRevisionsAndDetachedCursors(t *testing.T) {
	t.Parallel()
	source, control := clitest.SignalWatchSource(clitest.SignalWatchSourceOptions[int]{})
	initial := []int{17, 18}
	testCtx := t.Context()
	subscription, err := source.Subscribe(testCtx, 1, initial)
	if err != nil {
		t.Fatal(err)
	}
	initial[0] = -1
	ctx, cancel := context.WithCancelCause(testCtx)
	cause := errors.New("watch reader abandoned before Close")
	settled := make(chan error, 1)
	go func() {
		_, ok, err := control.WatchStates(ctx, 300)
		if ok {
			settled <- errors.New("unexpected future watch revision")
			return
		}
		settled <- err
	}()
	cancel(cause)
	select {
	case err := <-settled:
		if !errors.Is(err, cause) {
			t.Fatalf("abandoned watch context cause = %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("abandoned watch observation did not return")
	}
	assertFixtureOperationCompletes(t, func() error {
		for revision := 2; revision <= 301; revision++ {
			watch := []int{revision, revision + 1000}
			testCtx := t.Context()
			if err := subscription.SetWatch(testCtx, cli.SignalWatchRevision(revision), watch); err != nil {
				return fmt.Errorf("set watch revision %d: %w", revision, err)
			}
			watch[0] = -1
		}
		return subscription.Close()
	})
	for index := range 301 {
		testCtx := t.Context()
		watch, ok, err := control.WatchStates(testCtx, index)
		if err != nil {
			t.Fatal("watch[ (check 1): err is non-nil, want nil")
		}
		if !ok {
			t.Fatal("watch[ (check 2): ok = false, want true")
		}

		wantRevision := cli.SignalWatchRevision(index + 1)
		if watch.Revision != wantRevision {
			t.Fatalf("watch[%d] revision = %d, want %d", index, watch.Revision, wantRevision)
		}
		if index == 0 {
			if !slices.Equal(watch.Signals, []int{17, 18}) {
				t.Fatalf("initial watch mutated: %#v", watch)
			}
		} else if !slices.Equal(watch.Signals, []int{index + 1, index + 1001}) {
			t.Fatalf("watch[%d] mutated: %#v", index, watch)
		}
		watch.Signals[0] = -77
	}
	first, ok, err := control.WatchStates(testCtx, 0)
	if err != nil {
		t.Fatal("independent replay after mutation (check 1): err is non-nil, want nil")
	}
	if !ok {
		t.Fatal("independent replay after mutation (check 2): ok = false, want true")
	}
	if !slices.Equal(first.Signals, []int{17, 18}) {
		t.Fatal("independent replay after mutation (check 3): !slices.Equal(first.Signals, []int{17, 18}) = true, want false")
	}

	controlCtx := t.Context()
	_, ok, err = control.WatchStates(controlCtx, 301)
	if err != nil {
		t.Fatal("exhausted watch index (check 1): err is non-nil, want nil")
	}
	if ok {
		t.Fatal("exhausted watch index (check 2): ok = true, want false")
	}
}

func TestIndexedObservationCancelCauseIndexAndAbsenceDistinctions(t *testing.T) {
	t.Parallel()
	options := clitest.SignalSourceOptions[int]{
		Signals: []cli.SignalDescriptor[int]{indexedReraiseDescriptor()},
	}
	ordinary, ordinaryControl := clitest.SignalSource(options)
	advancedOptions := clitest.SignalWatchSourceOptions[int]{
		Signals: []cli.SignalDescriptor[int]{indexedReraiseDescriptor()},
	}
	advanced, advancedControl := clitest.SignalWatchSource(advancedOptions)
	for _, observe := range []struct {
		name string
		read func(context.Context, int) (int, bool, error)
	}{
		{
			name: "ordinary",
			read: ordinaryControl.Reraises,
		},
		{
			name: "advanced",
			read: advancedControl.Reraises,
		},
	} {
		t.Run(observe.name, func(t *testing.T) {
			t.Parallel()
			testCtx := t.Context()
			if _, ok, err := observe.read(testCtx, -1); ok || err == nil {
				t.Fatalf("negative index = %t, %v", ok, err)
			}
			ctx, cancel := context.WithCancelCause(testCtx)
			cause := errors.New("observation canceled")
			cancel(cause)
			{
				_, ok, err := observe.read(ctx, 0)
				if ok {
					t.Fatal("canceled unavailable index (check 1): ok = true, want false")
				}
				if !errors.Is(err, cause) {
					t.Fatal("canceled unavailable index (check 2): !errors.Is(err, cause) = true, want false")
				}
			}
		})
	}
	testCtx := t.Context()
	stream, err := ordinary.Open(testCtx)
	if err != nil {
		t.Fatal(err)
	}
	if err := stream.Close(); err != nil {
		t.Fatal(err)
	}
	subscription, err := advanced.Subscribe(testCtx, 1, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := subscription.Close(); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancelCause(testCtx)
	cause := errors.New("not native EOF")
	cancel(cause)
	{
		_, ok, err := ordinaryControl.Reraises(ctx, 0)
		if ok {
			t.Fatal("ordinary Close implied Reraise EOF (check 1): ok = true, want false")
		}
		if !errors.Is(err, cause) {
			t.Fatal("ordinary Close implied Reraise EOF (check 2): !errors.Is(err, cause) = true, want false")
		}
	}

	{
		_, ok, err := advancedControl.Reraises(ctx, 0)
		if ok {
			t.Fatal("advanced Close implied Reraise EOF (check 1): ok = true, want false")
		}
		if !errors.Is(err, cause) {
			t.Fatal("advanced Close implied Reraise EOF (check 2): !errors.Is(err, cause) = true, want false")
		}
	}

	if _, ok, err := advancedControl.WatchStates(testCtx, -1); ok || err == nil {
		t.Fatalf("negative watch index = %t, %v", ok, err)
	}
	watch, ok, err := advancedControl.WatchStates(testCtx, 0)
	if err != nil {
		t.Fatal("initial watch after Close (check 1): err is non-nil, want nil")
	}
	if !ok {
		t.Fatal("initial watch after Close (check 2): ok = false, want true")
	}
	if watch.Revision != 1 {
		t.Fatalf("initial watch after Close (check 3): watch.Revision = %v, want %v", watch.Revision, 1)
	}

	observedCtx := t.Context()
	_, ok, err = advancedControl.WatchStates(observedCtx, 1)
	if err != nil {
		t.Fatal("exhausted watch (check 1): err is non-nil, want nil")
	}
	if ok {
		t.Fatal("exhausted watch (check 2): ok = true, want false")
	}

	noNative, noNativeControl := clitest.SignalSource(clitest.SignalSourceOptions[int]{})
	if noNative.Reraise != nil {
		t.Fatal("noncapable fixture unexpectedly exported native callback")
	}
	{
		_, ok, err := noNativeControl.Reraises(testCtx, 0)
		if err != nil {
			t.Fatal("no-native absence (check 1): err is non-nil, want nil")
		}
		if ok {
			t.Fatal("no-native absence (check 2): ok = true, want false")
		}
	}
}

// Each read must atomically inspect history and subscribe to its wake
// generation. A concurrent producer can never slip between those steps.
func TestIndexedObservationConcurrentPublicationAndWaiting(t *testing.T) {
	t.Parallel()
	for iteration := range 128 {
		options := clitest.SignalWatchSourceOptions[int]{
			Signals: []cli.SignalDescriptor[int]{indexedReraiseDescriptor()},
		}
		source, control := clitest.SignalWatchSource(options)
		testCtx := t.Context()
		subscription, err := source.Subscribe(testCtx, 1, []int{1})
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(testCtx, 3*time.Second)
		out := make(chan error, 2)
		go func() {
			watch, ok, err := control.WatchStates(ctx, 1)
			if err == nil && (!ok || watch.Revision != 2) {
				err = errors.New("missing published watch revision")
			}
			out <- err
		}()
		go func() {
			value, ok, err := control.Reraises(ctx, 0)
			if err == nil && (!ok || value != iteration) {
				err = errors.New("missing published native callback")
			}
			out <- err
		}()
		if err := subscription.SetWatch(testCtx, 2, []int{2}); err != nil {
			t.Fatal(err)
		}
		if err := source.Reraise(testCtx, iteration); err != nil {
			t.Fatal(err)
		}
		for range 2 {
			if err := <-out; err != nil {
				t.Fatalf("iteration %d missing wake: %v", iteration, err)
			}
		}
		cancel()
		if err := subscription.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

func observeNativeReraiseTest(t *testing.T, observe func(context.Context, int) (int, bool, error), index int) (int, bool) {
	t.Helper()
	testCtx := t.Context()
	ctx, cancel := context.WithTimeout(testCtx, time.Second)
	defer cancel()
	got, ok, err := observe(ctx, index)
	if err != nil {
		t.Fatalf("native Reraise observation at index %d: %v", index, err)
	}
	return got, ok
}

// Source-native callbacks remain observable across source Close: the CLI
// shutdown process may dispatch an accepted Reraise after closing the source.
func TestNativeReraiseLateAfterCloseRetainsHistory(t *testing.T) {
	t.Parallel()
	descriptor := cli.SignalDescriptor[int]{
		Signal:       17,
		Capabilities: cli.SignalSourceCapabilityReraise,
		Fidelity:     cli.SignalSourceDeliveryFidelityExact,
	}
	for _, advanced := range []bool{false, true} {
		for _, observedEarly := range []bool{false, true} {
			label := fmt.Sprintf("advanced=%v/observed-early=%v", advanced, observedEarly)
			t.Run(label, func(t *testing.T) {
				t.Parallel()
				var observe func(context.Context, int) (int, bool, error)
				var closeSource func() error
				var native func(context.Context, int) error
				if advanced {
					options := clitest.SignalWatchSourceOptions[int]{
						Signals: []cli.SignalDescriptor[int]{descriptor},
					}
					source, control := clitest.SignalWatchSource(options)
					ctx := t.Context()
					subscription, err := source.Subscribe(ctx, 1, []int{17})
					if err != nil {
						t.Fatal(err)
					}
					observe, closeSource, native = control.Reraises, subscription.Close, source.Reraise
				} else {
					options := clitest.SignalSourceOptions[int]{
						Signals: []cli.SignalDescriptor[int]{descriptor},
					}
					source, control := clitest.SignalSource(options)
					ctx := t.Context()
					stream, err := source.Open(ctx)
					if err != nil {
						t.Fatal(err)
					}
					observe, closeSource, native = control.Reraises, stream.Close, source.Reraise
				}
				var index int
				if observedEarly {
					ctx := t.Context()
					if err := native(ctx, 11); err != nil {
						t.Fatal(err)
					}
					if got, ok := observeNativeReraiseTest(t, observe, index); !ok || got != 11 {
						t.Fatalf("first value = (%d,%t), want (11,true)", got, ok)
					}
					index++
				}
				if err := closeSource(); err != nil {
					t.Fatal(err)
				}
				// A successful callback after Close is the synchronization frontier.
				ctx := t.Context()
				if err := native(ctx, 17); err != nil {
					t.Fatal(err)
				}
				if got, ok := observeNativeReraiseTest(t, observe, index); !ok || got != 17 {
					t.Fatalf("late successful native callback = (%d,%t)", got, ok)
				}
				// Unlike one consuming channel, each indexed reader can replay
				// the same accepted record independently.
				if got, ok := observeNativeReraiseTest(t, observe, index); !ok || got != 17 {
					t.Fatalf("independent replay = (%d,%t)", got, ok)
				}
			})
		}
	}
}

func TestNativeReraiseLateAfterCloseErrorAndCancellation(t *testing.T) {
	t.Parallel()
	expected := errors.New("native callback failure")
	descriptor := cli.SignalDescriptor[int]{
		Signal:       17,
		Capabilities: cli.SignalSourceCapabilityReraise,
		Fidelity:     cli.SignalSourceDeliveryFidelityExact,
	}
	for _, advanced := range []bool{false, true} {
		t.Run(fmt.Sprintf("advanced=%v", advanced), func(t *testing.T) {
			t.Parallel()
			var observe func(context.Context, int) (int, bool, error)
			var closeSource func() error
			var native func(context.Context, int) error
			if advanced {
				options := clitest.SignalWatchSourceOptions[int]{
					Signals:      []cli.SignalDescriptor[int]{descriptor},
					ReraiseError: expected,
				}
				s, c := clitest.SignalWatchSource(options)
				ctx := t.Context()
				subscription, e := s.Subscribe(ctx, 1, []int{17})
				if e != nil {
					t.Fatal(e)
				}
				observe, closeSource, native = c.Reraises, subscription.Close, s.Reraise
			} else {
				options := clitest.SignalSourceOptions[int]{
					Signals:      []cli.SignalDescriptor[int]{descriptor},
					ReraiseError: expected,
				}
				s, c := clitest.SignalSource(options)
				ctx := t.Context()
				stream, e := s.Open(ctx)
				if e != nil {
					t.Fatal(e)
				}
				observe, closeSource, native = c.Reraises, stream.Close, s.Reraise
			}
			if e := closeSource(); e != nil {
				t.Fatal(e)
			}
			ctx := t.Context()
			if e := native(ctx, 17); !errors.Is(e, expected) {
				t.Fatalf("callback error = %v, want %v", e, expected)
			}
			if got, ok := observeNativeReraiseTest(t, observe, 0); !ok || got != 17 {
				t.Fatalf("error-path record = (%d,%t)", got, ok)
			}
			canceled, cancel := context.WithCancelCause(ctx)
			cause := errors.New("native cancellation")
			cancel(cause)
			if e := native(canceled, 18); !errors.Is(e, cause) {
				t.Fatalf("callback cancellation cause = %v", e)
			}
			// The next successful record at index 1 proves the canceled
			// callback inserted no earlier observation.
			if e := native(ctx, 19); !errors.Is(e, expected) {
				t.Fatalf("sentinel callback error = %v, want %v", e, expected)
			}
			if got, ok := observeNativeReraiseTest(t, observe, 1); !ok || got != 19 {
				t.Fatalf("record after canceled callback = (%d,%t), want (19,true)", got, ok)
			}
		})
	}
}

// A caller may cancel its own wait without detaching an observer worker.
// Native callback acceptance and source Close never depend on a reader.
func TestNativeReraiseCloseAndUnreadHistoryNeverBlockProducer(t *testing.T) {
	t.Parallel()
	for _, advanced := range []bool{false, true} {
		for _, startBeforeClose := range []bool{false, true} {
			name := fmt.Sprintf("advanced=%v/started-before-close=%v", advanced, startBeforeClose)
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				descriptor := cli.SignalDescriptor[int]{
					Signal:       1,
					Capabilities: cli.SignalSourceCapabilityReraise,
					Fidelity:     cli.SignalSourceDeliveryFidelityExact,
				}
				var native func(context.Context, int) error
				var closeSource func() error
				var observe func(context.Context, int) (int, bool, error)
				if advanced {
					options := clitest.SignalWatchSourceOptions[int]{
						Signals: []cli.SignalDescriptor[int]{descriptor},
					}
					source, control := clitest.SignalWatchSource(options)
					testCtx := t.Context()
					subscription, err := source.Subscribe(testCtx, 1, []int{1})
					if err != nil {
						t.Fatal(err)
					}
					native, closeSource, observe = source.Reraise, subscription.Close, control.Reraises
				} else {
					options := clitest.SignalSourceOptions[int]{
						Signals: []cli.SignalDescriptor[int]{descriptor},
					}
					source, control := clitest.SignalSource(options)
					testCtx := t.Context()
					stream, err := source.Open(testCtx)
					if err != nil {
						t.Fatal(err)
					}
					native, closeSource, observe = source.Reraise, stream.Close, control.Reraises
				}
				if startBeforeClose {
					testCtx := t.Context()
					ctx, cancel := context.WithCancelCause(testCtx)
					cause := errors.New("abandoned observation")
					completed := make(chan error, 1)
					go func() {
						_, _, err := observe(ctx, 0)
						completed <- err
					}()
					cancel(cause)
					select {
					case err := <-completed:
						if !errors.Is(err, cause) {
							t.Fatalf("canceled wait = %v; want cause %v", err, cause)
						}
					case <-time.After(time.Second):
						t.Fatal("caller cancellation did not settle blocked wait")
					}
				}
				assertFixtureOperationCompletes(t, func() error {
					for i := 1; i <= 128; i++ {
						testCtx := t.Context()
						if err := native(testCtx, i); err != nil {
							return err
						}
					}
					return closeSource()
				})
				assertFixtureOperationCompletes(t, func() error {
					for i := 129; i <= 256; i++ {
						testCtx := t.Context()
						if err := native(testCtx, i); err != nil {
							return err
						}
					}
					return closeSource()
				})
				for i := 1; i <= 256; i++ {
					got, ok := observeNativeReraiseTest(t, observe, i-1)
					if !ok || got != i {
						t.Fatalf("retained entry %d = (%d, %t)", i, got, ok)
					}
				}
				// 256+1 catches capped queues and guards post-drain callbacks.
				testCtx := t.Context()
				if err := native(testCtx, 257); err != nil {
					t.Fatal(err)
				}
				if got, ok := observeNativeReraiseTest(t, observe, 256); !ok || got != 257 {
					t.Fatalf("late callback after drained history = (%d, %t)", got, ok)
				}
			})
		}
	}
}

// Without a native callback capability there is no producer that could ever
// supply retained Reraise history. Observation must not retain a waiting runner.
func TestSignalFixtureWithoutNativeReraiseReturnsDefiniteAbsence(t *testing.T) {
	t.Parallel()
	for _, advanced := range []bool{false, true} {
		for _, descriptors := range []struct {
			name    string
			signals []cli.SignalDescriptor[int]
		}{
			{
				name: "nil descriptors",
			},
			{
				name:    "empty descriptors",
				signals: []cli.SignalDescriptor[int]{},
			},
			{
				name: "non-reraisable descriptors",
				signals: []cli.SignalDescriptor[int]{
					{
						Signal: 5,
					},
					{
						Signal: 7,
					},
				},
			},
		} {
			t.Run(fmt.Sprintf("advanced=%t/%s", advanced, descriptors.name), func(t *testing.T) {
				t.Parallel()
				var observe func(context.Context, int) (int, bool, error)
				if advanced {
					options := clitest.SignalWatchSourceOptions[int]{
						Signals: descriptors.signals,
					}
					source, control := clitest.SignalWatchSource(options)
					if source.Reraise != nil {
						t.Fatal("advanced fixture exposed unsupported native Reraise")
					}
					observe = control.Reraises
				} else {
					options := clitest.SignalSourceOptions[int]{
						Signals: descriptors.signals,
					}
					source, control := clitest.SignalSource(options)
					if source.Reraise != nil {
						t.Fatal("ordinary fixture exposed unsupported native Reraise")
					}
					observe = control.Reraises
				}
				// A fixture without native capability must establish absence
				// synchronously, without a waiting observation worker.
				for _, index := range []int{0, 7} {
					ctx := t.Context()
					got, ok, err := observe(ctx, index)
					if got != 0 {
						t.Fatal("unsupported Reraises( (check 1): got != 0 = true, want false")
					}
					if ok {
						t.Fatal("unsupported Reraises( (check 2): ok = true, want false")
					}
					if err != nil {
						t.Fatal("unsupported Reraises( (check 3): err is non-nil, want nil")
					}
				}
			})
		}
	}
}

func signalDescriptor[K comparable](signal K, capabilities cli.SignalSourceCapabilities) cli.SignalDescriptor[K] {
	descriptor := cli.SignalDescriptor[K]{
		Signal:       signal,
		Capabilities: capabilities,
		Fidelity:     cli.SignalSourceDeliveryFidelityExact,
	}
	return descriptor
}

// Both constructors retain the declared source domain rather than aliasing the
// caller's slice, and native Reraise availability follows the retained
// capability declaration instead of being manufactured.
func TestSignalFixturesSnapshotDescriptorDomainAndNativeCapability(t *testing.T) {
	t.Parallel()
	want := cli.SignalDescriptor[string]{
		Signal:       "interrupt",
		Classes:      cli.SignalClassInterrupt,
		Reserved:     true,
		Capabilities: cli.SignalSourceCapabilityReraise | cli.SignalSourceCapabilitySender,
		Fidelity:     cli.SignalSourceDeliveryFidelityExact,
	}
	descriptors := []cli.SignalDescriptor[string]{want}
	ordinaryOptions := clitest.SignalSourceOptions[string]{
		Signals: descriptors,
	}
	advancedOptions := clitest.SignalWatchSourceOptions[string]{
		Signals: descriptors,
	}
	ordinary, _ := clitest.SignalSource(ordinaryOptions)
	advanced, _ := clitest.SignalWatchSource(advancedOptions)
	descriptors[0] = cli.SignalDescriptor[string]{
		Signal:   "mutated",
		Fidelity: cli.SignalSourceDeliveryFidelityCoalesced,
	}
	if len(ordinary.Signals) != 1 || ordinary.Signals[0] != want {
		t.Fatalf("ordinary Signals = %#v, want %#v", ordinary.Signals, []cli.SignalDescriptor[string]{want})
	}
	if len(advanced.Signals) != 1 || advanced.Signals[0] != want {
		t.Fatalf("advanced Signals = %#v, want %#v", advanced.Signals, []cli.SignalDescriptor[string]{want})
	}
	if ordinary.Reraise == nil {
		t.Fatal("ordinary fixture omitted declared native Reraise capability")
	}
	if advanced.Reraise == nil {
		t.Fatal("advanced fixture omitted declared native Reraise capability")
	}
	nonCapable := []cli.SignalDescriptor[string]{signalDescriptor("plain", 0)}
	options := clitest.SignalSourceOptions[string]{
		Signals: nonCapable,
	}
	ordinaryPlain, _ := clitest.SignalSource(options)
	advancedPlainOptions := clitest.SignalWatchSourceOptions[string]{
		Signals: nonCapable,
	}
	advancedPlain, _ := clitest.SignalWatchSource(advancedPlainOptions)
	nonCapable[0].Capabilities = cli.SignalSourceCapabilityReraise
	if ordinaryPlain.Reraise != nil {
		t.Fatal("ordinary fixture exported Reraise without a retained capability")
	}
	if advancedPlain.Reraise != nil {
		t.Fatal("advanced fixture exported Reraise without a retained capability")
	}
}

// An injected Open failure is the caller's exact error and is not a partially
// established source: Opened remains unpublished while a successful Open
// publishes it before returning.
func TestSignalSourceOpenFailureIsExactAndDoesNotPublishOpened(t *testing.T) {
	t.Parallel()
	openFailure := fmt.Errorf("fixture open failure: %w", errors.ErrUnsupported)
	descriptor := signalDescriptor("interrupt", 0)
	failingOptions := clitest.SignalSourceOptions[string]{
		Signals:   []cli.SignalDescriptor[string]{descriptor},
		OpenError: openFailure,
	}
	failing, failingControl := clitest.SignalSource(failingOptions)
	ctx := t.Context()
	stream, err := failing.Open(ctx)
	if !errors.Is(err, openFailure) {
		t.Fatalf("failed Open() error = %v, want %v", err, openFailure)
	}
	if stream.Receive != nil || stream.Close != nil {
		t.Fatalf("failed Open() returned stream %#v, want zero stream", stream)
	}
	select {
	case <-failingControl.Opened():
		t.Fatal("failed Open() published Opened")
	default:
	}
	successfulOptions := clitest.SignalSourceOptions[string]{
		Signals: []cli.SignalDescriptor[string]{descriptor},
	}
	successful, successfulControl := clitest.SignalSource(successfulOptions)
	successfulStream, err := successful.Open(ctx)
	if err != nil {
		t.Fatalf("successful Open() error = %v", err)
	}
	select {
	case <-successfulControl.Opened():
	default:
		t.Fatal("successful Open() did not publish Opened")
	}
	if err := successfulStream.Close(); err != nil {
		t.Fatalf("successful Close() error = %v", err)
	}
}

// Notify is meaningful only for an established ordinary stream. The nil
// terminal failure is rejected without ending the stream, and accepted
// notifications detach the caller's sender metadata.
func TestSignalSourceNotifyRequiresEstablishedStreamAndSnapshotsNotification(t *testing.T) {
	t.Parallel()
	descriptor := signalDescriptor("interrupt", 0)
	options := clitest.SignalSourceOptions[string]{
		Signals: []cli.SignalDescriptor[string]{descriptor},
	}
	source, control := clitest.SignalSource(options)
	earlyNotification := cli.SignalNotification[string]{
		Signal: "interrupt",
	}
	if err := control.Notify(earlyNotification); err == nil {
		t.Fatal("Notify before Open succeeded")
	}
	failure := errors.New("early terminal failure")
	if err := control.Fail(failure); err == nil {
		t.Fatal("Fail before Open succeeded")
	}
	ctx := t.Context()
	stream, err := source.Open(ctx)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	if err := control.Fail(nil); err == nil {
		t.Fatal("Fail(nil) succeeded")
	}
	observedAt := time.Unix(100, 0)
	sender := &cli.SignalSender{
		ProcessID: 41,
	}
	notification := cli.SignalNotification[string]{
		Signal:     "interrupt",
		Origin:     cli.SignalOriginProcess,
		Sender:     sender,
		ObservedAt: observedAt,
	}
	if err := control.Notify(notification); err != nil {
		t.Fatalf("Notify after Open error = %v", err)
	}
	if err := control.Notify(notification); err != nil {
		t.Fatal(err)
	}
	sender.ProcessID = 99
	got, err := stream.Receive(ctx)
	if err != nil {
		t.Fatalf("Receive() error = %v", err)
	}
	if got.Signal != "interrupt" {
		t.Fatal("Receive() (check 1): got.Signal != \"interrupt\" = true, want false")
	}
	if got.Origin != cli.SignalOriginProcess {
		t.Fatal("Receive() (check 2): got.Origin != cli.SignalOriginProcess = true, want false")
	}

	if !got.ObservedAt.Equal(observedAt) {
		t.Fatalf("Receive() observed time = %v, want %v", got.ObservedAt, observedAt)
	}
	if got.Sender == nil || got.Sender.ProcessID != 41 {
		t.Fatalf("Receive() sender = %#v, want snapshot ProcessID 41", got.Sender)
	}
	got.Sender.ProcessID = -1
	next, err := stream.Receive(ctx)
	if err != nil {
		t.Fatal("second notification: operation returned an error")
	}
	if next.Sender == nil || next.Sender.ProcessID != 41 {
		t.Fatal("second notification: expected sender process ID 41")
	}

	if err := stream.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
}

// Opened reports only successful establishment and Closed reports only the
// Close callback, each observable synchronously at its public boundary.
func TestSignalSourceOpenedAndClosedTrackEstablishmentAndTeardown(t *testing.T) {
	t.Parallel()
	closeFailure := fmt.Errorf("fixture close failure: %w", errors.ErrUnsupported)
	descriptor := signalDescriptor("interrupt", 0)
	options := clitest.SignalSourceOptions[string]{
		Signals:    []cli.SignalDescriptor[string]{descriptor},
		CloseError: closeFailure,
	}
	source, control := clitest.SignalSource(options)
	select {
	case <-control.Opened():
		t.Fatal("Opened published before Open")
	default:
	}
	select {
	case <-control.Closed():
		t.Fatal("Closed published before Open")
	default:
	}
	ctx := t.Context()
	stream, err := source.Open(ctx)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	select {
	case <-control.Opened():
	default:
		t.Fatal("successful Open() did not publish Opened")
	}
	select {
	case <-control.Closed():
		t.Fatal("Open() published Closed")
	default:
	}
	if err := stream.Close(); !errors.Is(err, closeFailure) {
		t.Fatalf("Close() error = %v, want %v", err, closeFailure)
	}
	select {
	case <-control.Closed():
	default:
		t.Fatal("Close() did not publish Closed")
	}
}

// A terminal failure is delivered after every previously accepted queued
// notification, preserves the exact failure identity once, and rejects later
// stimulus with an error distinct from the failure itself.
func TestSignalSourceFailureOrdersQueueBeforeExactTerminalError(t *testing.T) {
	t.Parallel()
	failure := fmt.Errorf("terminal source failure: %w", errors.ErrUnsupported)
	descriptor := signalDescriptor("interrupt", 0)
	options := clitest.SignalSourceOptions[string]{
		Signals: []cli.SignalDescriptor[string]{descriptor},
	}
	source, control := clitest.SignalSource(options)
	ctx := t.Context()
	stream, err := source.Open(ctx)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	for _, signal := range []string{"first", "second"} {
		notification := cli.SignalNotification[string]{
			Signal: signal,
		}
		if err := control.Notify(notification); err != nil {
			t.Fatalf("Notify(%q) error = %v", signal, err)
		}
	}
	if err := control.Fail(failure); err != nil {
		t.Fatalf("Fail() error = %v", err)
	}
	if err := control.Notify(cli.SignalNotification[string]{
		Signal: "late",
	}); err == nil {
		t.Fatal("Notify after terminal failure succeeded")
	}
	if err := control.Fail(failure); err == nil {
		t.Fatal("second Fail after terminal failure succeeded")
	}
	for _, want := range []string{"first", "second"} {
		ctx := t.Context()
		got, err := stream.Receive(ctx)
		if err != nil {
			t.Fatal("queued Receive() (check 1): err is non-nil, want nil")
		}
		if got.Signal != want {
			t.Fatal("queued Receive() (check 2): got.Signal != want = true, want false")
		}
	}
	got, err := stream.Receive(ctx)
	if got.Signal != "" {
		t.Fatal("terminal Receive() (check 1): got.Signal != \"\" = true, want false")
	}
	if !errors.Is(err, failure) {
		t.Fatal("terminal Receive() (check 2): !errors.Is(err, failure) = true, want false")
	}

	if _, err := stream.Receive(ctx); err == nil || errors.Is(err, failure) {
		t.Fatalf("post-terminal Receive() error = %v, want a distinct terminal error", err)
	}
	if err := stream.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
}

// Close is not a failure: it preserves already queued delivery and then ends
// the ordinary stream with cancellation rather than repeating an injected error.
func TestSignalSourceClosePreservesQueuedDeliveryAndEndsWithCancellation(t *testing.T) {
	t.Parallel()
	closeFailure := fmt.Errorf("close fixture failure: %w", errors.ErrUnsupported)
	descriptor := signalDescriptor("interrupt", 0)
	options := clitest.SignalSourceOptions[string]{
		Signals:    []cli.SignalDescriptor[string]{descriptor},
		CloseError: closeFailure,
	}
	source, control := clitest.SignalSource(options)
	ctx := t.Context()
	stream, err := source.Open(ctx)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	for _, signal := range []string{"first", "second"} {
		notification := cli.SignalNotification[string]{
			Signal: signal,
		}
		if err := control.Notify(notification); err != nil {
			t.Fatalf("Notify(%q) error = %v", signal, err)
		}
	}
	if err := stream.Close(); !errors.Is(err, closeFailure) {
		t.Fatalf("Close() error = %v, want %v", err, closeFailure)
	}
	select {
	case <-control.Closed():
	default:
		t.Fatal("Close() did not publish Closed")
	}
	if err := control.Notify(cli.SignalNotification[string]{
		Signal: "late",
	}); err == nil {
		t.Fatal("Notify after Close succeeded")
	}
	for _, want := range []string{"first", "second"} {
		ctx := t.Context()
		got, err := stream.Receive(ctx)
		if err != nil {
			t.Fatal("queued Receive() (check 1): err is non-nil, want nil")
		}
		if got.Signal != want {
			t.Fatal("queued Receive() (check 2): got.Signal != want = true, want false")
		}
	}
	if _, err := stream.Receive(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("post-drain Receive() error = %v, want context.Canceled", err)
	}
}

// A capable ordinary source retains every native callback, including callbacks
// after Close, while Close does not exhaust the future native observation.
func TestSignalSourceNativeReraiseHistorySurvivesClose(t *testing.T) {
	t.Parallel()
	callbackFailure := fmt.Errorf("native callback failure: %w", errors.ErrUnsupported)
	descriptor := signalDescriptor("interrupt", cli.SignalSourceCapabilityReraise)
	options := clitest.SignalSourceOptions[string]{
		Signals:      []cli.SignalDescriptor[string]{descriptor},
		ReraiseError: callbackFailure,
	}
	source, control := clitest.SignalSource(options)
	testCtx := t.Context()
	stream, err := source.Open(testCtx)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	for _, signal := range []string{"first", "second"} {
		testCtx := t.Context()
		if err := source.Reraise(testCtx, signal); !errors.Is(err, callbackFailure) {
			t.Fatalf("Reraise(%q) error = %v, want %v", signal, err, callbackFailure)
		}
	}
	for index, want := range []string{"first", "second"} {
		testCtx := t.Context()
		got, ok, err := control.Reraises(testCtx, index)
		if err != nil {
			t.Fatal("Reraises( (check 1): err is non-nil, want nil")
		}
		if !ok {
			t.Fatal("Reraises( (check 2): ok = false, want true")
		}
		if got != want {
			t.Fatal("Reraises( (check 3): got != want = true, want false")
		}
	}
	if err := stream.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
	if err := source.Reraise(testCtx, "late"); !errors.Is(err, callbackFailure) {
		t.Fatalf("late Reraise() error = %v, want %v", err, callbackFailure)
	}
	for range 2 {
		testCtx := t.Context()
		got, ok, err := control.Reraises(testCtx, 2)
		if err != nil {
			t.Fatal("retained late Reraises(2) (check 1): err is non-nil, want nil")
		}
		if !ok {
			t.Fatal("retained late Reraises(2) (check 2): ok = false, want true")
		}
		if got != "late" {
			t.Fatal("retained late Reraises(2) (check 3): got != \"late\" = true, want false")
		}
	}
	cause := errors.New("future native callback never occurred")
	ctx, cancel := context.WithCancelCause(testCtx)
	cancel(cause)
	{
		_, ok, err := control.Reraises(ctx, 3)
		if ok {
			t.Fatal("future Reraises after Close (check 1): ok = true, want false")
		}
		if !errors.Is(err, cause) {
			t.Fatal("future Reraises after Close (check 2): !errors.Is(err, cause) = true, want false")
		}
	}

	if _, ok, err := control.Reraises(testCtx, -1); ok || err == nil {
		t.Fatalf("negative Reraises index = %t, %v; want an error", ok, err)
	}
}

// The advanced source applies the same post-Close native callback law after its
// subscription is torn down.
func TestSignalWatchSourceNativeReraiseHistorySurvivesClose(t *testing.T) {
	t.Parallel()
	descriptor := signalDescriptor("terminate", cli.SignalSourceCapabilityReraise)
	options := clitest.SignalWatchSourceOptions[string]{
		Signals: []cli.SignalDescriptor[string]{descriptor},
	}
	source, control := clitest.SignalWatchSource(options)
	testCtx := t.Context()
	subscription, err := source.Subscribe(testCtx, 1, []string{"terminate"})
	if err != nil {
		t.Fatalf("Subscribe() error = %v", err)
	}
	if err := source.Reraise(testCtx, "before"); err != nil {
		t.Fatalf("Reraise(before) error = %v", err)
	}
	if err := subscription.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
	if err := source.Reraise(testCtx, "after"); err != nil {
		t.Fatalf("Reraise(after) error = %v", err)
	}
	want := []string{"before", "after"}
	for index, signal := range want {
		testCtx := t.Context()
		got, ok, err := control.Reraises(testCtx, index)
		if err != nil {
			t.Fatal("Reraises( (check 1): err is non-nil, want nil")
		}
		if !ok {
			t.Fatal("Reraises( (check 2): ok = false, want true")
		}
		if got != signal {
			t.Fatal("Reraises( (check 3): got != signal = true, want false")
		}
	}
	cause := errors.New("future advanced native callback never occurred")
	ctx, cancel := context.WithCancelCause(testCtx)
	cancel(cause)
	{
		_, ok, err := control.Reraises(ctx, len(want))
		if ok {
			t.Fatal("future Reraises after Close (check 1): ok = true, want false")
		}
		if !errors.Is(err, cause) {
			t.Fatal("future Reraises after Close (check 2): !errors.Is(err, cause) = true, want false")
		}
	}
}

// Without a declared native capability there is no producer that could ever
// supply history, so indexed observation is a definite synchronous absence.
func TestSignalFixturesWithoutNativeCapabilityReportDefiniteAbsence(t *testing.T) {
	t.Parallel()
	descriptors := []cli.SignalDescriptor[string]{signalDescriptor("plain", 0)}
	options := clitest.SignalSourceOptions[string]{
		Signals: descriptors,
	}
	ordinary, ordinaryControl := clitest.SignalSource(options)
	advancedOptions := clitest.SignalWatchSourceOptions[string]{
		Signals: descriptors,
	}
	advanced, advancedControl := clitest.SignalWatchSource(advancedOptions)
	if ordinary.Reraise != nil || advanced.Reraise != nil {
		t.Fatal("fixture exported Reraise for a source with no declared capability")
	}
	for _, observation := range []struct {
		name    string
		observe func(context.Context, int) (string, bool, error)
	}{
		{
			name:    "ordinary",
			observe: ordinaryControl.Reraises,
		},
		{
			name:    "advanced",
			observe: advancedControl.Reraises,
		},
	} {
		t.Run(observation.name, func(t *testing.T) {
			t.Parallel()
			testCtx := t.Context()
			ctx, cancel := context.WithCancelCause(testCtx)
			failure := errors.New("no native callback can occur")
			cancel(failure)
			for _, index := range []int{0, 7} {
				got, ok, err := observation.observe(ctx, index)
				if got != "" {
					t.Fatal("Reraises( (check 1): got != \"\" = true, want false")
				}
				if ok {
					t.Fatal("Reraises( (check 2): ok = true, want false")
				}
				if err != nil {
					t.Fatal("Reraises( (check 3): err is non-nil, want nil")
				}
			}
		})
	}
}

// WatchStates retains only successfully accepted revisions: zero, equal and
// older revisions are rejected without entering history, and both accepted and
// returned signal slices are detached.
func TestSignalWatchSourceWatchStatesTrackMonotonicAcceptedRevisions(t *testing.T) {
	t.Parallel()
	descriptor := signalDescriptor("interrupt", 0)
	options := clitest.SignalWatchSourceOptions[string]{
		Signals: []cli.SignalDescriptor[string]{descriptor},
	}
	source, control := clitest.SignalWatchSource(options)
	initial := []string{"interrupt"}
	ctx := t.Context()
	subscription, err := source.Subscribe(ctx, 2, initial)
	if err != nil {
		t.Fatalf("Subscribe() error = %v", err)
	}
	initial[0] = "caller-mutated"
	if err := subscription.SetWatch(ctx, 0, []string{"interrupt"}); err == nil {
		t.Fatal("SetWatch accepted revision zero")
	}
	if err := subscription.SetWatch(ctx, 2, []string{"interrupt"}); err == nil {
		t.Fatal("SetWatch accepted an equal revision")
	}
	next := []string{"terminate", "reload"}
	if err := subscription.SetWatch(ctx, 4, next); err != nil {
		t.Fatalf("SetWatch(revision 4) error = %v", err)
	}
	next[0] = "caller-mutated"
	first, ok, err := control.WatchStates(ctx, 0)
	if err != nil {
		t.Fatal("WatchStates(0) (check 1): err is non-nil, want nil")
	}
	if !ok {
		t.Fatal("WatchStates(0) (check 2): ok = false, want true")
	}
	if first.Revision != 2 {
		t.Fatalf("WatchStates(0) (check 3): first.Revision = %v, want %v", first.Revision, 2)
	}
	if !slices.Equal(first.Signals, []string{"interrupt"}) {
		t.Fatal("WatchStates(0) (check 4): !slices.Equal(first.Signals, []string{\"interrupt\"}) = true, want false")
	}

	second, ok, err := control.WatchStates(ctx, 1)
	if err != nil {
		t.Fatal("WatchStates(1) (check 1): err is non-nil, want nil")
	}
	if !ok {
		t.Fatal("WatchStates(1) (check 2): ok = false, want true")
	}
	if second.Revision != 4 {
		t.Fatalf("WatchStates(1) (check 3): second.Revision = %v, want %v", second.Revision, 4)
	}
	if !slices.Equal(second.Signals, []string{"terminate", "reload"}) {
		t.Fatal("WatchStates(1) (check 4): !slices.Equal(second.Signals, []string{\"terminate\", \"reload\"}) = true, want false")
	}

	second.Signals[0] = "caller-mutated"
	again, ok, err := control.WatchStates(ctx, 1)
	if err != nil {
		t.Fatal("replayed WatchStates(1) (check 1): err is non-nil, want nil")
	}
	if !ok {
		t.Fatal("replayed WatchStates(1) (check 2): ok = false, want true")
	}
	if again.Revision != 4 {
		t.Fatalf("replayed WatchStates(1) (check 3): again.Revision = %v, want %v", again.Revision, 4)
	}
	if !slices.Equal(again.Signals, []string{"terminate", "reload"}) {
		t.Fatal("replayed WatchStates(1) (check 4): !slices.Equal(again.Signals, []string{\"terminate\", \"reload\"}) = true, want false")
	}

	if err := subscription.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
	{
		_, ok, err := control.WatchStates(ctx, 2)
		if err != nil {
			t.Fatal("WatchStates(2) after Close (check 1): err is non-nil, want nil")
		}
		if ok {
			t.Fatal("WatchStates(2) after Close (check 2): ok = true, want false")
		}
	}
}

// An injected SetWatch failure accepts no revision, so the failed transition is
// absent from retained history even though the initial revision is retained.
func TestSignalWatchSourceFailedUpdateDoesNotEnterWatchHistory(t *testing.T) {
	t.Parallel()
	setWatchFailure := fmt.Errorf("set watch failure: %w", errors.ErrUnsupported)
	descriptor := signalDescriptor("interrupt", 0)
	options := clitest.SignalWatchSourceOptions[string]{
		Signals:       []cli.SignalDescriptor[string]{descriptor},
		SetWatchError: setWatchFailure,
	}
	source, control := clitest.SignalWatchSource(options)
	ctx := t.Context()
	subscription, err := source.Subscribe(ctx, 1, []string{"interrupt"})
	if err != nil {
		t.Fatalf("Subscribe() error = %v", err)
	}
	if err := subscription.SetWatch(ctx, 2, []string{"terminate"}); !errors.Is(err, setWatchFailure) {
		t.Fatalf("SetWatch() error = %v, want %v", err, setWatchFailure)
	}
	if err := subscription.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
	initial, ok, err := control.WatchStates(ctx, 0)
	if err != nil {
		t.Fatal("WatchStates(0) (check 1): err is non-nil, want nil")
	}
	if !ok {
		t.Fatal("WatchStates(0) (check 2): ok = false, want true")
	}
	if initial.Revision != 1 {
		t.Fatalf("WatchStates(0) (check 3): initial.Revision = %v, want %v", initial.Revision, 1)
	}
	if !slices.Equal(initial.Signals, []string{"interrupt"}) {
		t.Fatal("WatchStates(0) (check 4): !slices.Equal(initial.Signals, []string{\"interrupt\"}) = true, want false")
	}

	{
		_, ok, err := control.WatchStates(ctx, 1)
		if err != nil {
			t.Fatal("failed update retained at WatchStates(1) (check 1): err is non-nil, want nil")
		}
		if ok {
			t.Fatal("failed update retained at WatchStates(1) (check 2): ok = true, want false")
		}
	}
}

// An injected Subscribe failure establishes no stream and no watch history, so
// stimulus is rejected and an unavailable index remains pending, not absent.
func TestSignalWatchSourceSubscribeFailureEstablishesNoHistory(t *testing.T) {
	t.Parallel()
	subscribeFailure := fmt.Errorf("subscribe failure: %w", errors.ErrUnsupported)
	descriptor := signalDescriptor("interrupt", 0)
	options := clitest.SignalWatchSourceOptions[string]{
		Signals:        []cli.SignalDescriptor[string]{descriptor},
		SubscribeError: subscribeFailure,
	}
	source, control := clitest.SignalWatchSource(options)
	testCtx := t.Context()
	_, err := source.Subscribe(testCtx, 1, []string{"interrupt"})
	if !errors.Is(err, subscribeFailure) {
		t.Fatalf("Subscribe() error = %v, want %v", err, subscribeFailure)
	}
	if err := control.Notify(cli.SignalNotification[string]{
		Signal: "interrupt",
	}); err == nil {
		t.Fatal("Notify succeeded after failed Subscribe")
	}
	failure := errors.New("terminal failure")
	if err := control.Fail(failure); err == nil {
		t.Fatal("Fail succeeded after failed Subscribe")
	}
	cause := errors.New("failed subscription has no watch history")
	ctx, cancel := context.WithCancelCause(testCtx)
	cancel(cause)
	{
		_, ok, err := control.WatchStates(ctx, 0)
		if ok {
			t.Fatal("WatchStates(0) after failed Subscribe (check 1): ok = true, want false")
		}
		if !errors.Is(err, cause) {
			t.Fatal("WatchStates(0) after failed Subscribe (check 2): !errors.Is(err, cause) = true, want false")
		}
	}
}

// Every revision accepted before Close remains readable in increasing revision
// order after Close, even with no earlier observation, and returned state is
// detached from both the caller's slices and later reads.
func TestSignalWatchSourceRetainedHistorySurvivesCloseInOrder(t *testing.T) {
	t.Parallel()
	descriptor := signalDescriptor(0, 0)
	options := clitest.SignalWatchSourceOptions[int]{
		Signals: []cli.SignalDescriptor[int]{descriptor},
	}
	source, control := clitest.SignalWatchSource(options)
	initial := []int{1, 2}
	ctx := t.Context()
	subscription, err := source.Subscribe(ctx, 1, initial)
	if err != nil {
		t.Fatalf("Subscribe() error = %v", err)
	}
	initial[0] = -1
	for revision := cli.SignalWatchRevision(2); revision <= 4; revision++ {
		watch := []int{int(revision), int(revision) + 10}
		ctx := t.Context()
		if err := subscription.SetWatch(ctx, revision, watch); err != nil {
			t.Fatalf("SetWatch(%d) error = %v", revision, err)
		}
		watch[0] = -1
	}
	if err := subscription.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
	want := []clitest.SignalWatchState[int]{
		{
			Revision: 1,
			Signals:  []int{1, 2},
		},
		{
			Revision: 2,
			Signals:  []int{2, 12},
		},
		{
			Revision: 3,
			Signals:  []int{3, 13},
		},
		{
			Revision: 4,
			Signals:  []int{4, 14},
		},
	}
	for index, expected := range want {
		ctx := t.Context()
		got, ok, err := control.WatchStates(ctx, index)
		if err != nil {
			t.Fatal("WatchStates( (check 1): err is non-nil, want nil")
		}
		if !ok {
			t.Fatal("WatchStates( (check 2): ok = false, want true")
		}
		if got.Revision != expected.Revision {
			t.Fatal("WatchStates( (check 3): got.Revision != expected.Revision = true, want false")
		}
		if !slices.Equal(got.Signals, expected.Signals) {
			t.Fatal("WatchStates( (check 4): !slices.Equal(got.Signals, expected.Signals) = true, want false")
		}

		got.Signals[0] = -99
	}
	replayed, ok, err := control.WatchStates(ctx, 1)
	if err != nil {
		t.Fatal("replayed WatchStates(1) (check 1): err is non-nil, want nil")
	}
	if !ok {
		t.Fatal("replayed WatchStates(1) (check 2): ok = false, want true")
	}
	if replayed.Revision != 2 {
		t.Fatalf("replayed WatchStates(1) (check 3): replayed.Revision = %v, want %v", replayed.Revision, 2)
	}
	if !slices.Equal(replayed.Signals, []int{2, 12}) {
		t.Fatal("replayed WatchStates(1) (check 4): !slices.Equal(replayed.Signals, []int{2, 12}) = true, want false")
	}

	{
		_, ok, err := control.WatchStates(ctx, len(want))
		if err != nil {
			t.Fatal("WatchStates( (check 1): err is non-nil, want nil")
		}
		if ok {
			t.Fatal("WatchStates( (check 2): ok = true, want false")
		}
	}
}

// A canceled caller waiting for an unavailable indexed record receives its own
// cause, while an already retained record remains observable and negative
// indexes are rejected.
func TestSignalIndexedObservationCancellationPreservesCauseAndRecords(t *testing.T) {
	t.Parallel()
	descriptor := signalDescriptor(17, cli.SignalSourceCapabilityReraise)
	options := clitest.SignalSourceOptions[int]{
		Signals: []cli.SignalDescriptor[int]{descriptor},
	}
	_, ordinaryControl := clitest.SignalSource(options)
	advancedOptions := clitest.SignalWatchSourceOptions[int]{
		Signals: []cli.SignalDescriptor[int]{descriptor},
	}
	advanced, advancedControl := clitest.SignalWatchSource(advancedOptions)
	cause := errors.New("caller canceled a pending indexed observation")
	testCtx := t.Context()
	ctx, cancel := context.WithCancelCause(testCtx)
	cancel(cause)
	{
		_, ok, err := ordinaryControl.Reraises(ctx, 0)
		if ok {
			t.Fatal("pending ordinary Reraises (check 1): ok = true, want false")
		}
		if !errors.Is(err, cause) {
			t.Fatal("pending ordinary Reraises (check 2): !errors.Is(err, cause) = true, want false")
		}
	}

	{
		_, ok, err := advancedControl.WatchStates(ctx, 0)
		if ok {
			t.Fatal("pending WatchStates (check 1): ok = true, want false")
		}
		if !errors.Is(err, cause) {
			t.Fatal("pending WatchStates (check 2): !errors.Is(err, cause) = true, want false")
		}
	}

	if _, err := advanced.Subscribe(testCtx, 1, []int{17}); err != nil {
		t.Fatalf("Subscribe() error = %v", err)
	}
	watch, ok, err := advancedControl.WatchStates(ctx, 0)
	if err != nil {
		t.Fatal("retained WatchStates(0) with canceled context (check 1): err is non-nil, want nil")
	}
	if !ok {
		t.Fatal("retained WatchStates(0) with canceled context (check 2): ok = false, want true")
	}
	if watch.Revision != 1 {
		t.Fatalf("retained WatchStates(0) with canceled context (check 3): watch.Revision = %v, want %v", watch.Revision, 1)
	}
	if !slices.Equal(watch.Signals, []int{17}) {
		t.Fatal("retained WatchStates(0) with canceled context (check 4): !slices.Equal(watch.Signals, []int{17}) = true, want false")
	}

	if _, ok, err := advancedControl.WatchStates(testCtx, -1); ok || err == nil {
		t.Fatalf("negative WatchStates index = %t, %v; want an error", ok, err)
	}
}

// The advanced event feed carries the accepted revision and terminal failure
// identity, ends on that failure, and still requires an explicit Close that
// publishes Closed and retains watch history.
func TestSignalWatchSourceEventsCarryRevisionTerminalFailureAndClose(t *testing.T) {
	t.Parallel()
	failure := fmt.Errorf("terminal watch failure: %w", errors.ErrUnsupported)
	closeFailure := fmt.Errorf("watch close failure: %w", errors.ErrUnsupported)
	descriptor := signalDescriptor("interrupt", 0)
	options := clitest.SignalWatchSourceOptions[string]{
		Signals:    []cli.SignalDescriptor[string]{descriptor},
		CloseError: closeFailure,
	}
	source, control := clitest.SignalWatchSource(options)
	if err := control.Notify(cli.SignalNotification[string]{
		Signal: "interrupt",
	}); err == nil {
		t.Fatal("Notify before Subscribe succeeded")
	}
	if err := control.Fail(failure); err == nil {
		t.Fatal("Fail before Subscribe succeeded")
	}
	ctx := t.Context()
	subscription, err := source.Subscribe(ctx, 3, []string{"interrupt"})
	if err != nil {
		t.Fatalf("Subscribe() error = %v", err)
	}
	if err := control.Fail(nil); err == nil {
		t.Fatal("Fail(nil) succeeded")
	}
	sender := &cli.SignalSender{
		ProcessID: 17,
		UserID:    18,
		Code:      19,
	}
	observedAt := time.Unix(100, 42)
	notification := cli.SignalNotification[string]{
		Signal:     "interrupt",
		Origin:     cli.SignalOriginProcess,
		Sender:     sender,
		ObservedAt: observedAt,
	}
	if err := control.Notify(notification); err != nil {
		t.Fatalf("Notify() error = %v", err)
	}
	if err := control.Notify(notification); err != nil {
		t.Fatal(err)
	}
	sender.ProcessID = 99
	if err := control.Fail(failure); err != nil {
		t.Fatalf("Fail() error = %v", err)
	}
	if err := control.Notify(notification); err == nil {
		t.Fatal("Notify after terminal failure succeeded")
	}
	if err := subscription.SetWatch(ctx, 4, []string{"terminate"}); err == nil {
		t.Fatal("SetWatch after terminal failure succeeded")
	}
	for range 2 {
		select {
		case event, open := <-subscription.Events:
			got := event.Notification
			if !open {
				t.Fatal("notification event: open = false, want true")
			}
			if event.Kind != cli.SignalSubscriptionEventNotification {
				t.Fatalf("notification event: event.Kind = %v, want %v", event.Kind, cli.SignalSubscriptionEventNotification)
			}
			if event.Revision != 3 {
				t.Fatalf("notification event: event.Revision = %v, want %v", event.Revision, 3)
			}
			if got.Signal != "interrupt" {
				t.Fatal("notification event: got.Signal != \"interrupt\" = true, want false")
			}
			if got.Origin != cli.SignalOriginProcess {
				t.Fatal("notification event: got.Origin != cli.SignalOriginProcess = true, want false")
			}
			if !got.ObservedAt.Equal(observedAt) {
				t.Fatal("notification event: !got.ObservedAt.Equal(observedAt) = true, want false")
			}
			wantSender := cli.SignalSender{
				ProcessID: 17,
				UserID:    18,
				Code:      19,
			}
			if got.Sender == nil || *got.Sender != wantSender {
				t.Fatal("notification event: sender differs from expected sender")
			}

			got.Sender.ProcessID = -1
		case <-time.After(2 * time.Second):
			t.Fatal("advanced notification event did not arrive")
		}
	}
	select {
	case event, open := <-subscription.Events:
		if !open {
			t.Fatal("terminal event (check 1): open = false, want true")
		}
		if event.Kind != cli.SignalSubscriptionEventFailure {
			t.Fatalf("terminal event (check 2): event.Kind = %v, want %v", event.Kind, cli.SignalSubscriptionEventFailure)
		}
		if event.Revision != 3 {
			t.Fatalf("terminal event (check 3): event.Revision = %v, want %v", event.Revision, 3)
		}
		if !errors.Is(event.Err, failure) {
			t.Fatal("terminal event (check 4): !errors.Is(event.Err, failure) = true, want false")
		}

	case <-time.After(2 * time.Second):
		t.Fatal("advanced terminal event did not arrive")
	}
	select {
	case event, open := <-subscription.Events:
		if open {
			t.Fatalf("event after terminal failure = %#v", event)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("advanced event feed did not end after terminal failure")
	}
	select {
	case <-control.Closed():
		t.Fatal("terminal failure published Closed without Close")
	default:
	}
	if err := subscription.Close(); !errors.Is(err, closeFailure) {
		t.Fatalf("Close() error = %v, want %v", err, closeFailure)
	}
	select {
	case <-control.Closed():
	default:
		t.Fatal("Close() did not publish Closed")
	}
	watch, ok, err := control.WatchStates(ctx, 0)
	if err != nil {
		t.Fatal("WatchStates(0) after terminal failure and Close (check 1): err is non-nil, want nil")
	}
	if !ok {
		t.Fatal("WatchStates(0) after terminal failure and Close (check 2): ok = false, want true")
	}
	if watch.Revision != 3 {
		t.Fatalf("WatchStates(0) after terminal failure and Close (check 3): watch.Revision = %v, want %v", watch.Revision, 3)
	}
	if !slices.Equal(watch.Signals, []string{"interrupt"}) {
		t.Fatal("WatchStates(0) after terminal failure and Close (check 4): !slices.Equal(watch.Signals, []string{\"interrupt\"}) = true, want false")
	}

	{
		_, ok, err := control.WatchStates(ctx, 1)
		if err != nil {
			t.Fatal("failed post-terminal revision entered history (check 1): err is non-nil, want nil")
		}
		if ok {
			t.Fatal("failed post-terminal revision entered history (check 2): ok = true, want false")
		}
	}
}

// A bounded deadline detects a wedged production operation, rather than
// attempting to control scheduling with sleeps.
func assertFixtureOperationCompletes(t *testing.T, operation func() error) {
	t.Helper()
	done := make(chan error, 1)
	go func() {
		done <- operation()
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("fixture production operation blocked by unread history")
	}
}

func requireWatchHistory(t *testing.T, observe func(context.Context, int) (clitest.SignalWatchState[int], bool, error), expected []clitest.SignalWatchState[int]) {
	t.Helper()
	for index, want := range expected {
		testCtx := t.Context()
		ctx, cancel := context.WithTimeout(testCtx, 3*time.Second)
		got, ok, err := observe(ctx, index)
		cancel()
		if err != nil {
			t.Fatal("watch revision (check 1): err is non-nil, want nil")
		}
		if !ok {
			t.Fatal("watch revision (check 2): ok = false, want true")
		}
		if got.Revision != want.Revision {
			t.Fatal("watch revision (check 3): got.Revision != want.Revision = true, want false")
		}
		if !slices.Equal(got.Signals, want.Signals) {
			t.Fatal("watch revision (check 4): !slices.Equal(got.Signals, want.Signals) = true, want false")
		}
	}
	testCtx := t.Context()
	ctx, cancel := context.WithTimeout(testCtx, 3*time.Second)
	defer cancel()
	_, ok, err := observe(ctx, len(expected))
	if err != nil {
		t.Fatal("extra watch revision after Close (check 1): err is non-nil, want nil")
	}
	if ok {
		t.Fatal("extra watch revision after Close (check 2): ok = true, want false")
	}
}

func requireReraiseHistory(t *testing.T, observe func(context.Context, int) (int, bool, error), expected []int) {
	t.Helper()
	for index, want := range expected {
		testCtx := t.Context()
		ctx, cancel := context.WithTimeout(testCtx, 3*time.Second)
		got, ok, err := observe(ctx, index)
		cancel()
		if err != nil {
			t.Fatal("reraise (check 1): err is non-nil, want nil")
		}
		if !ok {
			t.Fatal("reraise (check 2): ok = false, want true")
		}
		if got != want {
			t.Fatal("reraise (check 3): got != want = true, want false")
		}
	}
	// A capable source has no terminal Reraise observation index at Close.
}

func TestSignalWatchFixtureRetainsAllPreCloseRevisions(t *testing.T) {
	t.Parallel()
	for _, startAfterClose := range []bool{false, true} {
		name := "observe-before-close"
		if startAfterClose {
			name = "observe-after-close"
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			source, control := clitest.SignalWatchSource(clitest.SignalWatchSourceOptions[int]{})
			initial := []int{5, 6}
			ctx := t.Context()
			subscription, err := source.Subscribe(ctx, 1, initial)
			if err != nil {
				t.Fatal(err)
			}
			initial[0] = -1
			updates := []struct {
				revision cli.SignalWatchRevision
				watch    []int
			}{
				{
					revision: 2,
					watch:    []int{2, 102},
				},
				{
					revision: 3,
					watch:    []int{3, 103},
				},
			}
			for _, update := range updates {
				assertFixtureOperationCompletes(t, func() error {
					ctx := t.Context()
					return subscription.SetWatch(ctx, update.revision, update.watch)
				})
				update.watch[0] = -1
			}
			if !startAfterClose {
				ctx := t.Context()
				watch, ok, err := control.WatchStates(ctx, 0)
				if err != nil {
					t.Fatal("first pre-Close observation (check 1): err is non-nil, want nil")
				}
				if !ok {
					t.Fatal("first pre-Close observation (check 2): ok = false, want true")
				}
				if watch.Revision != 1 {
					t.Fatalf("first pre-Close observation (check 3): watch.Revision = %v, want %v", watch.Revision, 1)
				}
			}
			assertFixtureOperationCompletes(t, subscription.Close)
			requireWatchHistory(t, control.WatchStates, []clitest.SignalWatchState[int]{
				{
					Revision: 1,
					Signals:  []int{5, 6},
				},
				{
					Revision: 2,
					Signals:  []int{2, 102},
				},
				{
					Revision: 3,
					Signals:  []int{3, 103},
				},
			})
			if err := subscription.SetWatch(ctx, 4, []int{4}); err == nil {
				t.Fatal("SetWatch after Close accepted a new revision")
			}
			{
				_, ok, err := control.WatchStates(ctx, 3)
				if err != nil {
					t.Fatal("rejected post-Close watch was retained (check 1): err is non-nil, want nil")
				}
				if ok {
					t.Fatal("rejected post-Close watch was retained (check 2): ok = true, want false")
				}
			}
		})
	}
}

func TestSignalFixtureRetainsOrdinaryAndAdvancedReraisesAfterClose(t *testing.T) {
	t.Parallel()
	for _, advanced := range []bool{false, true} {
		for _, startAfterClose := range []bool{false, true} {
			name := "ordinary-before"
			if advanced {
				name = "advanced-before"
			}
			if startAfterClose {
				name += "-after-close"
			}
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				descriptor := cli.SignalDescriptor[int]{
					Signal:       42,
					Capabilities: cli.SignalSourceCapabilityReraise,
					Fidelity:     cli.SignalSourceDeliveryFidelityExact,
				}
				var observe func(context.Context, int) (int, bool, error)
				var closeFixture func() error
				var reraise func(int) error
				if advanced {
					options := clitest.SignalWatchSourceOptions[int]{
						Signals: []cli.SignalDescriptor[int]{descriptor},
					}
					source, control := clitest.SignalWatchSource(options)
					ctx := t.Context()
					subscription, err := source.Subscribe(ctx, 1, []int{42})
					if err != nil {
						t.Fatal(err)
					}
					observe = control.Reraises
					closeFixture = subscription.Close
					reraise = func(value int) error {
						ctx := t.Context()
						return source.Reraise(ctx, value)
					}
				} else {
					options := clitest.SignalSourceOptions[int]{
						Signals: []cli.SignalDescriptor[int]{descriptor},
					}
					source, control := clitest.SignalSource(options)
					ctx := t.Context()
					stream, err := source.Open(ctx)
					if err != nil {
						t.Fatal(err)
					}
					observe = control.Reraises
					closeFixture = stream.Close
					reraise = func(value int) error {
						ctx := t.Context()
						return source.Reraise(ctx, value)
					}
				}
				for _, value := range []int{5, 6, 7} {
					assertFixtureOperationCompletes(t, func() error { return reraise(value) })
				}
				if !startAfterClose {
					ctx := t.Context()
					got, ok, err := observe(ctx, 0)
					if err != nil {
						t.Fatal("first pre-Close native observation (check 1): err is non-nil, want nil")
					}
					if !ok {
						t.Fatal("first pre-Close native observation (check 2): ok = false, want true")
					}
					if got != 5 {
						t.Fatal("first pre-Close native observation (check 3): got != 5 = true, want false")
					}
				}
				assertFixtureOperationCompletes(t, closeFixture)
				requireReraiseHistory(t, observe, []int{5, 6, 7})
			})
		}
	}
}

func TestSignalFixtureConcurrentRevisionRecordingDoesNotWaitForObserver(t *testing.T) {
	t.Parallel()
	source, control := clitest.SignalWatchSource(clitest.SignalWatchSourceOptions[int]{})
	ctx := t.Context()
	subscription, err := source.Subscribe(ctx, 1, []int{1})
	if err != nil {
		t.Fatal(err)
	}
	first, ok, err := control.WatchStates(ctx, 0)
	if err != nil {
		t.Fatal("initial watch (check 1): err is non-nil, want nil")
	}
	if !ok {
		t.Fatal("initial watch (check 2): ok = false, want true")
	}
	if first.Revision != 1 {
		t.Fatalf("initial watch (check 3): first.Revision = %v, want %v", first.Revision, 1)
	}

	assertFixtureOperationCompletes(t, func() error {
		for revision := cli.SignalWatchRevision(2); revision <= 64; revision++ {
			ctx := t.Context()
			if err := subscription.SetWatch(ctx, revision, []int{42}); err != nil {
				return fmt.Errorf("set watch revision %d: %w", revision, err)
			}
		}
		return subscription.Close()
	})
	expected := make([]clitest.SignalWatchState[int], 0, 64)
	for revision := 1; revision <= 64; revision++ {
		signals := []int{42}
		if revision == 1 {
			signals = []int{1}
		}
		expected = append(expected, clitest.SignalWatchState[int]{
			Revision: cli.SignalWatchRevision(revision),
			Signals:  signals,
		})
	}
	requireWatchHistory(t, control.WatchStates, expected)
}

func TestSignalFixtureLiveEventsMayEndOnOwnerClose(t *testing.T) {
	t.Parallel()
	source, control := clitest.SignalWatchSource(clitest.SignalWatchSourceOptions[int]{})
	ctx := t.Context()
	subscription, err := source.Subscribe(ctx, 1, []int{1})
	if err != nil {
		t.Fatal(err)
	}
	notification := cli.SignalNotification[int]{
		Signal: 1,
	}
	if err := control.Notify(notification); err != nil {
		t.Fatal(err)
	}
	// An event is queued, but no consumer has read it. The native producer
	// cannot depend on that abandoned receiver in order to terminate.
	assertFixtureOperationCompletes(t, subscription.Close)
	select {
	case <-control.Closed():
	case <-time.After(3 * time.Second):
		t.Fatal("fixture Close did not publish Closed while Events was unread")
	}
	// Events are a live production feed, not retained proof history. An event
	// can race with Close, but the producer must eventually terminate.
	select {
	case _, open := <-subscription.Events:
		if open {
			select {
			case _, more := <-subscription.Events:
				if more {
					t.Fatal("extra live event after closure")
				}
			case <-time.After(3 * time.Second):
				t.Fatal("live event producer did not stop after Close")
			}
		}
	case <-time.After(3 * time.Second):
		t.Fatal("live Events stream did not terminate")
	}
}

func TestSignalFixtureOrdinaryReceiveDrainsQueuedNotificationsAfterClose(t *testing.T) {
	t.Parallel()
	source, control := clitest.SignalSource(clitest.SignalSourceOptions[int]{})
	ctx := t.Context()
	stream, err := source.Open(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, signal := range []int{8, 9} {
		notification := cli.SignalNotification[int]{
			Signal: signal,
		}
		if err := control.Notify(notification); err != nil {
			t.Fatal(err)
		}
	}
	assertFixtureOperationCompletes(t, stream.Close)
	assertFixtureOperationCompletes(t, stream.Close)
	for _, want := range []int{8, 9} {
		ctx := t.Context()
		got, err := stream.Receive(ctx)
		if err != nil {
			t.Fatal("queued Receive() (check 1): err is non-nil, want nil")
		}
		if got.Signal != want {
			t.Fatal("queued Receive() (check 2): got.Signal != want = true, want false")
		}
	}
	if _, err := stream.Receive(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("Receive after queued drain = %v; want context.Canceled", err)
	}
}

func TestSignalFixtureAdvancedTerminalEventClosesLiveFeed(t *testing.T) {
	t.Parallel()
	source, control := clitest.SignalWatchSource(clitest.SignalWatchSourceOptions[int]{})
	ctx := t.Context()
	subscription, err := source.Subscribe(ctx, 1, []int{1})
	if err != nil {
		t.Fatal(err)
	}
	failure := errors.New("terminal test event")
	if err := control.Fail(failure); err != nil {
		t.Fatal(err)
	}
	select {
	case got, open := <-subscription.Events:
		if !open {
			t.Fatal("terminal event (check 1): open = false, want true")
		}
		if got.Kind != cli.SignalSubscriptionEventFailure {
			t.Fatalf("terminal event (check 2): got.Kind = %v, want %v", got.Kind, cli.SignalSubscriptionEventFailure)
		}
		if !errors.Is(got.Err, failure) {
			t.Fatal("terminal event (check 3): !errors.Is(got.Err, failure) = true, want false")
		}

	case <-time.After(3 * time.Second):
		t.Fatal("terminal event did not arrive before Close")
	}
	select {
	case _, open := <-subscription.Events:
		if open {
			t.Fatal("terminal live feed continued after failure")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("terminal live feed did not close")
	}
	assertFixtureOperationCompletes(t, subscription.Close)
	assertFixtureOperationCompletes(t, subscription.Close)
}

func TestSignalFixtureProducersTerminateAfterOwnerClose(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		options := clitest.SignalWatchSourceOptions[int]{}
		source, control := clitest.SignalWatchSource(options)
		ctx := t.Context()
		subscription, err := source.Subscribe(ctx, 1, []int{1})
		if err != nil {
			t.Fatal(err)
		}
		notification := cli.SignalNotification[int]{
			Signal: 1,
		}
		if err := control.Notify(notification); err != nil {
			t.Fatal(err)
		}
		// Let the live producer reach the unread event. Close must let every
		// bubble goroutine exit without a reader draining Events.
		synctest.Wait()
		if err := subscription.Close(); err != nil {
			t.Fatal(err)
		}
	})
}

package clitest_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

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

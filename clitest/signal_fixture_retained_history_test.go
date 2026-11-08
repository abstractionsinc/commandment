package clitest

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/abstractionsinc/commandment/cli"
)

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

func requireWatchHistory(t *testing.T, observe func(context.Context, int) (SignalWatchState[int], bool, error), expected []SignalWatchState[int]) {
	t.Helper()
	for index, want := range expected {
		ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
		got, ok, err := observe(ctx, index)
		cancel()
		if err != nil || !ok || got.Revision != want.Revision || !slices.Equal(got.Signals, want.Signals) {
			t.Fatalf("watch revision %d = %#v, %t, %v; want %#v", index, got, ok, err, want)
		}
	}
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	got, ok, err := observe(ctx, len(expected))
	if err != nil || ok {
		t.Fatalf("extra watch revision after Close: %#v, %t, %v", got, ok, err)
	}
}

func requireReraiseHistory(t *testing.T, observe func(context.Context, int) (int, bool, error), expected []int) {
	t.Helper()
	for index, want := range expected {
		ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
		got, ok, err := observe(ctx, index)
		cancel()
		if err != nil || !ok || got != want {
			t.Fatalf("reraise %d = %d, %t, %v; want %d", index, got, ok, err, want)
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
			source, control := SignalWatchSource(SignalWatchSourceOptions[int]{})
			initial := []int{5, 6}
			subscription, err := source.Subscribe(t.Context(), 1, initial)
			if err != nil {
				t.Fatal(err)
			}
			initial[0] = -1
			updates := []struct {
				revision cli.SignalWatchRevision
				watch    []int
			}{
				{revision: 2, watch: []int{2, 102}},
				{revision: 3, watch: []int{3, 103}},
			}
			for _, update := range updates {
				assertFixtureOperationCompletes(t, func() error {
					return subscription.SetWatch(t.Context(), update.revision, update.watch)
				})
				update.watch[0] = -1
			}
			if !startAfterClose {
				watch, ok, err := control.WatchStates(t.Context(), 0)
				if err != nil || !ok || watch.Revision != 1 {
					t.Fatalf("first pre-Close observation = %#v, %t, %v", watch, ok, err)
				}
			}
			assertFixtureOperationCompletes(t, subscription.Close)
			requireWatchHistory(t, control.WatchStates, []SignalWatchState[int]{
				{Revision: 1, Signals: []int{5, 6}},
				{Revision: 2, Signals: []int{2, 102}},
				{Revision: 3, Signals: []int{3, 103}},
			})
			if err := subscription.SetWatch(t.Context(), 4, []int{4}); err == nil {
				t.Fatal("SetWatch after Close accepted a new revision")
			}
			if _, ok, err := control.WatchStates(t.Context(), 3); err != nil || ok {
				t.Fatalf("rejected post-Close watch was retained: %t, %v", ok, err)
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
					source, control := SignalWatchSource(SignalWatchSourceOptions[int]{
						Signals: []cli.SignalDescriptor[int]{descriptor},
					})
					subscription, err := source.Subscribe(t.Context(), 1, []int{42})
					if err != nil {
						t.Fatal(err)
					}
					observe = control.Reraises
					closeFixture = subscription.Close
					reraise = func(value int) error { return source.Reraise(t.Context(), value) }
				} else {
					source, control := SignalSource(SignalSourceOptions[int]{
						Signals: []cli.SignalDescriptor[int]{descriptor},
					})
					stream, err := source.Open(t.Context())
					if err != nil {
						t.Fatal(err)
					}
					observe = control.Reraises
					closeFixture = stream.Close
					reraise = func(value int) error { return source.Reraise(t.Context(), value) }
				}
				for _, value := range []int{5, 6, 7} {
					assertFixtureOperationCompletes(t, func() error { return reraise(value) })
				}
				if !startAfterClose {
					got, ok, err := observe(t.Context(), 0)
					if err != nil || !ok || got != 5 {
						t.Fatalf("first pre-Close native observation = %d, %t, %v", got, ok, err)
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
	source, control := SignalWatchSource(SignalWatchSourceOptions[int]{})
	subscription, err := source.Subscribe(t.Context(), 1, []int{1})
	if err != nil {
		t.Fatal(err)
	}
	first, ok, err := control.WatchStates(t.Context(), 0)
	if err != nil || !ok || first.Revision != 1 {
		t.Fatalf("initial watch = %#v, %t, %v", first, ok, err)
	}
	assertFixtureOperationCompletes(t, func() error {
		for revision := cli.SignalWatchRevision(2); revision <= 64; revision++ {
			if err := subscription.SetWatch(t.Context(), revision, []int{42}); err != nil {
				return fmt.Errorf("set watch revision %d: %w", revision, err)
			}
		}
		return subscription.Close()
	})
	expected := make([]SignalWatchState[int], 0, 64)
	for revision := 1; revision <= 64; revision++ {
		signals := []int{42}
		if revision == 1 {
			signals = []int{1}
		}
		expected = append(expected, SignalWatchState[int]{
			Revision: cli.SignalWatchRevision(revision),
			Signals:  signals,
		})
	}
	requireWatchHistory(t, control.WatchStates, expected)
}

func TestSignalFixtureLiveEventsMayEndOnOwnerClose(t *testing.T) {
	t.Parallel()
	source, control := SignalWatchSource(SignalWatchSourceOptions[int]{})
	subscription, err := source.Subscribe(t.Context(), 1, []int{1})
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
	source, control := SignalSource(SignalSourceOptions[int]{})
	stream, err := source.Open(t.Context())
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
		got, err := stream.Receive(t.Context())
		if err != nil || got.Signal != want {
			t.Fatalf("queued Receive() = %#v, %v; want signal %d", got, err, want)
		}
	}
	if _, err := stream.Receive(t.Context()); !errors.Is(err, context.Canceled) {
		t.Fatalf("Receive after queued drain = %v; want context.Canceled", err)
	}
}

func TestSignalFixtureAdvancedTerminalEventClosesLiveFeed(t *testing.T) {
	t.Parallel()
	source, control := SignalWatchSource(SignalWatchSourceOptions[int]{})
	subscription, err := source.Subscribe(t.Context(), 1, []int{1})
	if err != nil {
		t.Fatal(err)
	}
	failure := errors.New("terminal test event")
	if err := control.Fail(failure); err != nil {
		t.Fatal(err)
	}
	select {
	case got, open := <-subscription.Events:
		if !open || got.Kind != cli.SignalSubscriptionEventFailure || !errors.Is(got.Err, failure) {
			t.Fatalf("terminal event = %#v, open=%v", got, open)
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

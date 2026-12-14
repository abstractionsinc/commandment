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

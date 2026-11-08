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
// The old channel API had no cancellation ownership for 128 abandoned fixtures.
func TestIndexedNativeObservationCancelManyAbandonedCallers(t *testing.T) {
	t.Parallel()
	for _, advanced := range []bool{false, true} {
		t.Run(fmt.Sprintf("advanced=%v", advanced), func(t *testing.T) {
			t.Parallel()
			const abandoned = 128
			for i := range abandoned {
				var observe func(context.Context, int) (int, bool, error)
				if advanced {
					source, control := SignalWatchSource(SignalWatchSourceOptions[int]{
						Signals: []cli.SignalDescriptor[int]{indexedReraiseDescriptor()},
					})
					if source.Reraise == nil {
						t.Fatal("native callback capability missing")
					}
					observe = control.Reraises
				} else {
					source, control := SignalSource(SignalSourceOptions[int]{
						Signals: []cli.SignalDescriptor[int]{indexedReraiseDescriptor()},
					})
					if source.Reraise == nil {
						t.Fatal("native callback capability missing")
					}
					observe = control.Reraises
				}
				ctx, cancel := context.WithCancelCause(t.Context())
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
	source, control := SignalWatchSource(SignalWatchSourceOptions[int]{})
	initial := []int{17, 18}
	subscription, err := source.Subscribe(t.Context(), 1, initial)
	if err != nil {
		t.Fatal(err)
	}
	initial[0] = -1
	ctx, cancel := context.WithCancelCause(t.Context())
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
			if err := subscription.SetWatch(t.Context(), cli.SignalWatchRevision(revision), watch); err != nil {
				return fmt.Errorf("set watch revision %d: %w", revision, err)
			}
			watch[0] = -1
		}
		return subscription.Close()
	})
	for index := range 301 {
		watch, ok, err := control.WatchStates(t.Context(), index)
		if err != nil || !ok {
			t.Fatalf("watch[%d] unavailable: %t, %v", index, ok, err)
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
	first, ok, err := control.WatchStates(t.Context(), 0)
	if err != nil || !ok || !slices.Equal(first.Signals, []int{17, 18}) {
		t.Fatalf("independent replay after mutation = %#v, %t, %v", first, ok, err)
	}
	_, ok, err = control.WatchStates(t.Context(), 301)
	if err != nil || ok {
		t.Fatalf("exhausted watch index = %t, %v; want definite absence", ok, err)
	}
}

func TestIndexedObservationCancelCauseIndexAndAbsenceDistinctions(t *testing.T) {
	t.Parallel()
	ordinary, ordinaryControl := SignalSource(SignalSourceOptions[int]{
		Signals: []cli.SignalDescriptor[int]{indexedReraiseDescriptor()},
	})
	advanced, advancedControl := SignalWatchSource(SignalWatchSourceOptions[int]{
		Signals: []cli.SignalDescriptor[int]{indexedReraiseDescriptor()},
	})
	for _, observe := range []struct {
		name string
		read func(context.Context, int) (int, bool, error)
	}{
		{name: "ordinary", read: ordinaryControl.Reraises},
		{name: "advanced", read: advancedControl.Reraises},
	} {
		t.Run(observe.name, func(t *testing.T) {
			t.Parallel()
			if _, ok, err := observe.read(t.Context(), -1); ok || err == nil {
				t.Fatalf("negative index = %t, %v", ok, err)
			}
			ctx, cancel := context.WithCancelCause(t.Context())
			cause := errors.New("observation canceled")
			cancel(cause)
			if _, ok, err := observe.read(ctx, 0); ok || !errors.Is(err, cause) {
				t.Fatalf("canceled unavailable index = %t, %v; want incomplete", ok, err)
			}
		})
	}
	stream, err := ordinary.Open(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if err := stream.Close(); err != nil {
		t.Fatal(err)
	}
	subscription, err := advanced.Subscribe(t.Context(), 1, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := subscription.Close(); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancelCause(t.Context())
	cause := errors.New("not native EOF")
	cancel(cause)
	if _, ok, err := ordinaryControl.Reraises(ctx, 0); ok || !errors.Is(err, cause) {
		t.Fatalf("ordinary Close implied Reraise EOF: %t, %v", ok, err)
	}
	if _, ok, err := advancedControl.Reraises(ctx, 0); ok || !errors.Is(err, cause) {
		t.Fatalf("advanced Close implied Reraise EOF: %t, %v", ok, err)
	}
	if _, ok, err := advancedControl.WatchStates(t.Context(), -1); ok || err == nil {
		t.Fatalf("negative watch index = %t, %v", ok, err)
	}
	watch, ok, err := advancedControl.WatchStates(t.Context(), 0)
	if err != nil || !ok || watch.Revision != 1 {
		t.Fatalf("initial watch after Close = %#v, %t, %v", watch, ok, err)
	}
	_, ok, err = advancedControl.WatchStates(t.Context(), 1)
	if err != nil || ok {
		t.Fatalf("exhausted watch = %t, %v", ok, err)
	}
	noNative, noNativeControl := SignalSource(SignalSourceOptions[int]{})
	if noNative.Reraise != nil {
		t.Fatal("noncapable fixture unexpectedly exported native callback")
	}
	if _, ok, err := noNativeControl.Reraises(t.Context(), 0); err != nil || ok {
		t.Fatalf("no-native absence = %t, %v", ok, err)
	}
}

// Each read must atomically inspect history and subscribe to its wake
// generation. A concurrent producer can never slip between those steps.
func TestIndexedObservationConcurrentPublicationAndWaiting(t *testing.T) {
	t.Parallel()
	for iteration := range 128 {
		source, control := SignalWatchSource(SignalWatchSourceOptions[int]{
			Signals: []cli.SignalDescriptor[int]{indexedReraiseDescriptor()},
		})
		subscription, err := source.Subscribe(t.Context(), 1, []int{1})
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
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
		if err := subscription.SetWatch(t.Context(), 2, []int{2}); err != nil {
			t.Fatal(err)
		}
		if err := source.Reraise(t.Context(), iteration); err != nil {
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

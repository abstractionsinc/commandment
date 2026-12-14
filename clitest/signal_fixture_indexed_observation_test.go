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

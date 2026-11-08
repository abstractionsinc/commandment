package clitest

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/abstractionsinc/commandment/cli"
)

func observeNativeReraiseTest(t *testing.T, observe func(context.Context, int) (int, bool, error), index int) (int, bool) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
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
					options := SignalWatchSourceOptions[int]{
						Signals: []cli.SignalDescriptor[int]{descriptor},
					}
					source, control := SignalWatchSource(options)
					subscription, err := source.Subscribe(t.Context(), 1, []int{17})
					if err != nil {
						t.Fatal(err)
					}
					observe, closeSource, native = control.Reraises, subscription.Close, source.Reraise
				} else {
					options := SignalSourceOptions[int]{
						Signals: []cli.SignalDescriptor[int]{descriptor},
					}
					source, control := SignalSource(options)
					stream, err := source.Open(t.Context())
					if err != nil {
						t.Fatal(err)
					}
					observe, closeSource, native = control.Reraises, stream.Close, source.Reraise
				}
				index := 0
				if observedEarly {
					if err := native(t.Context(), 11); err != nil {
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
				if err := native(t.Context(), 17); err != nil {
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
				options := SignalWatchSourceOptions[int]{
					Signals:      []cli.SignalDescriptor[int]{descriptor},
					ReraiseError: expected,
				}
				s, c := SignalWatchSource(options)
				subscription, e := s.Subscribe(t.Context(), 1, []int{17})
				if e != nil {
					t.Fatal(e)
				}
				observe, closeSource, native = c.Reraises, subscription.Close, s.Reraise
			} else {
				options := SignalSourceOptions[int]{
					Signals:      []cli.SignalDescriptor[int]{descriptor},
					ReraiseError: expected,
				}
				s, c := SignalSource(options)
				stream, e := s.Open(t.Context())
				if e != nil {
					t.Fatal(e)
				}
				observe, closeSource, native = c.Reraises, stream.Close, s.Reraise
			}
			if e := closeSource(); e != nil {
				t.Fatal(e)
			}
			if e := native(t.Context(), 17); !errors.Is(e, expected) {
				t.Fatalf("callback error = %v, want %v", e, expected)
			}
			if got, ok := observeNativeReraiseTest(t, observe, 0); !ok || got != 17 {
				t.Fatalf("error-path record = (%d,%t)", got, ok)
			}
			canceled, cancel := context.WithCancelCause(t.Context())
			cause := errors.New("native cancellation")
			cancel(cause)
			if e := native(canceled, 18); !errors.Is(e, cause) {
				t.Fatalf("callback cancellation cause = %v", e)
			}
			// The next successful record at index 1 proves the canceled
			// callback inserted no earlier observation.
			if e := native(t.Context(), 19); !errors.Is(e, expected) {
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
					options := SignalWatchSourceOptions[int]{
						Signals: []cli.SignalDescriptor[int]{descriptor},
					}
					source, control := SignalWatchSource(options)
					subscription, err := source.Subscribe(t.Context(), 1, []int{1})
					if err != nil {
						t.Fatal(err)
					}
					native, closeSource, observe = source.Reraise, subscription.Close, control.Reraises
				} else {
					options := SignalSourceOptions[int]{
						Signals: []cli.SignalDescriptor[int]{descriptor},
					}
					source, control := SignalSource(options)
					stream, err := source.Open(t.Context())
					if err != nil {
						t.Fatal(err)
					}
					native, closeSource, observe = source.Reraise, stream.Close, control.Reraises
				}
				if startBeforeClose {
					ctx, cancel := context.WithCancelCause(t.Context())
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
						if err := native(t.Context(), i); err != nil {
							return err
						}
					}
					return closeSource()
				})
				assertFixtureOperationCompletes(t, func() error {
					for i := 129; i <= 256; i++ {
						if err := native(t.Context(), i); err != nil {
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
				if err := native(t.Context(), 257); err != nil {
					t.Fatal(err)
				}
				if got, ok := observeNativeReraiseTest(t, observe, 256); !ok || got != 257 {
					t.Fatalf("late callback after drained history = (%d, %t)", got, ok)
				}
			})
		}
	}
}

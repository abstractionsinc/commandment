package cli

import (
	"context"
	"os"
	"os/signal"
	"slices"
	"sync"
	"time"
)

type processSignalOperation uint8

const (
	signalSubscribeContext processSignalOperation = iota + 1
	signalWatchContext
	signalFindProcess
	signalHostReraise
)

// processSignalError owns the host signal operation, independently of the
// watched signal's speculative/accepted invocation state.
type processSignalError struct {
	operation processSignalOperation
	cause     error
}

func (e processSignalError) Error() string {
	var operation string
	switch e.operation {
	case signalSubscribeContext:
		operation = "process signal subscription context"
	case signalWatchContext:
		operation = "set process signal watch context"
	case signalFindProcess:
		operation = "find current process for signal reraise"
	case signalHostReraise:
		operation = "reraise process signal"
	default:
		panic("cli: invalid host signal failure operation")
	}
	return operation + ": " + e.cause.Error()
}

func (e processSignalError) Unwrap() error { return e.cause }

const (
	processSignalEventCapacity = 64
	processSignalRawCapacity   = 64
)

func processSignalSourceValue() SignalWatchSource[os.Signal] {
	platform := processPlatformSignalDescriptors()
	descriptors := make([]SignalDescriptor[os.Signal], 1, 1+len(platform))
	descriptors[0] = SignalDescriptor[os.Signal]{
		Signal:       os.Interrupt,
		Classes:      SignalClassInterrupt,
		Capabilities: SignalSourceCapabilityOrigin | SignalSourceCapabilityReraise,
		Fidelity:     SignalSourceDeliveryFidelityCoalesced,
	}
	descriptors = append(descriptors, platform...)
	reraise := func(_ context.Context, signal os.Signal) error {
		return processSignalReraise(signal)
	}
	signalWatchSource := SignalWatchSource[os.Signal]{
		Signals:   descriptors,
		Subscribe: processSignalSubscribe,
		Reraise:   reraise,
	}

	return signalWatchSource
}

func registerProcessSignalSource(draft *applicationDraft) (signalSourceScope[os.Signal], bool) {
	if draft == nil {
		return signalSourceScope[os.Signal]{}, false
	}
	before := len(draft.signalSources)
	source := processSignalSourceValue()
	sourceDefinition := source.signalSourceDefinition()
	scope := registerSignalSource(draft, nil, sourceDefinition)
	if !scope.valid {
		return scope, false
	}
	draft.signalSources[before].process = true
	return scope, true
}

func processSignalSubscribe(ctx context.Context, revision SignalWatchRevision, watched []os.Signal) (SignalSubscription[os.Signal], error) {
	if ctx == nil {
		return SignalSubscription[os.Signal]{}, context.Canceled
	}
	if revision == 0 {
		return SignalSubscription[os.Signal]{}, context.Canceled
	}
	if err := ctx.Err(); err != nil {
		cause := context.Cause(ctx)
		failure := processSignalError{
			operation: signalSubscribeContext,
			cause:     cause,
		}
		return SignalSubscription[os.Signal]{}, failure
	}
	subscription := &processSignalSubscription{
		revision: revision,
		events:   make(chan SignalSubscriptionEvent[os.Signal], processSignalEventCapacity),
		raw:      make(chan os.Signal, processSignalRawCapacity),
		done:     make(chan struct{}),
		stop:     make(chan struct{}),
	}
	subscription.setWatchLocked(watched)
	go subscription.run()
	signalSubscription := SignalSubscription[os.Signal]{
		SetWatch: subscription.SetWatch,
		Events:   subscription.events,
		Close:    subscription.Close,
	}
	return signalSubscription, nil
}

type processSignalSubscription struct {
	mu sync.Mutex

	revision SignalWatchRevision
	watched  []os.Signal
	raw      chan os.Signal
	events   chan SignalSubscriptionEvent[os.Signal]
	done     chan struct{}
	stop     chan struct{}

	closed    bool
	closeOnce sync.Once
}

// SetWatch applies the SignalSubscription watched-state transition contract to the
// process adapter. A successful call establishes the supplied revision boundary.
func (s *processSignalSubscription) SetWatch(ctx context.Context, revision SignalWatchRevision, watched []os.Signal) error {
	if ctx == nil {
		return context.Canceled
	}
	if revision == 0 {
		return context.Canceled
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return context.Canceled
	}
	if err := ctx.Err(); err != nil {
		cause := context.Cause(ctx)
		failure := processSignalError{
			operation: signalWatchContext,
			cause:     cause,
		}
		return failure
	}
	s.revision = revision
	s.setWatchLocked(watched)
	return nil
}

func (s *processSignalSubscription) setWatchLocked(watched []os.Signal) {
	signal.Stop(s.raw)
	s.watched = slices.Replace(s.watched, 0, len(s.watched), watched...)
	if len(watched) != 0 {
		signal.Notify(s.raw, watched...)
	}
}

// run owns the process adapter's source event loop for one subscription and
// closes the ordered event stream when that subscription stops.
func (s *processSignalSubscription) run() {
	defer close(s.events)
	defer close(s.done)
	for {
		select {
		case <-s.stop:
			return
		case signal := <-s.raw:
			s.mu.Lock()
			if s.closed {
				s.mu.Unlock()
				return
			}
			revision := s.revision
			watched := slices.Contains(s.watched, signal)
			s.mu.Unlock()
			if !watched {
				continue
			}
			observedAt := time.Now()
			event := SignalSubscriptionEvent[os.Signal]{
				Kind:     SignalSubscriptionEventNotification,
				Revision: revision,
				Notification: SignalNotification[os.Signal]{
					Signal:     signal,
					Origin:     SignalOriginProcess,
					ObservedAt: observedAt,
				},
			}
			select {
			case s.events <- event:
			case <-s.stop:
				return
			}
		}
	}
}

// Close ends the process adapter subscription according to SignalSubscription.Close.
// It is idempotent and leaves Events as the same closed channel.
func (s *processSignalSubscription) Close() error {
	if s == nil {
		return nil
	}
	s.closeOnce.Do(func() {
		s.mu.Lock()
		s.closed = true
		signal.Stop(s.raw)
		close(s.stop)
		s.mu.Unlock()
	})
	<-s.done
	return nil
}

func processSignalAbort(code int) error {
	os.Exit(code)
	return nil
}

package shelltest

import (
	"slices"
	"sync"
	"testing"
)

// InterpretFunc maps one settled shell observation into provider-owned semantics.
type InterpretFunc[R any] func(Observation) (R, error)

// Observation is a callback-scoped immutable settled view supplied to InterpretFunc. Its zero value
// is invalid. Observation values are noncomparable and must not be retained after InterpretFunc
// returns. Slice-returning methods return defensive copies.
type Observation struct {
	_       [0]func()
	settled *settledObservation
}

type settledObservation struct {
	mu sync.Mutex

	active bool
	uses   int

	version string
	lines   []string
}

// Version returns the verified runtime version for this settled observation.
func (o Observation) Version() string {
	settled := o.acquire()
	version := settled.version
	settled.release()
	return version
}

// EditorInput returns the settled editor buffer when the engine can establish one truthfully. The current engine has no independent settled-editor-buffer oracle.
func (o Observation) EditorInput() (Input, bool) {
	settled := o.acquire()
	settled.release()
	return Input{}, false
}

// ScreenLines returns a defensive copy of normalized semantic screen lines captured at the held completion boundary. Nil means unavailable; nonnil empty means an observed empty screen.
func (o Observation) ScreenLines() []string {
	settled := o.acquire()
	lines := slices.Clone(settled.lines)
	settled.release()
	return lines
}

func (o Observation) acquire() *settledObservation {
	if o.settled == nil {
		panic("shelltest: invalid Observation")
	}
	settled := o.settled
	settled.mu.Lock()
	if !settled.active {
		settled.mu.Unlock()
		panic("shelltest: Observation used outside Interpret callback")
	}
	settled.uses++
	settled.mu.Unlock()
	return settled
}

func (s *settledObservation) release() {
	s.mu.Lock()
	s.uses--
	s.mu.Unlock()
}

func (s *settledObservation) expire() bool {
	s.mu.Lock()
	s.active = false
	crossedBoundary := s.uses != 0
	s.mu.Unlock()
	return crossedBoundary
}

func interpret[R any](t testing.TB, fn InterpretFunc[R], version string, lines []string) R {
	t.Helper()
	settled := &settledObservation{
		active:  true,
		version: version,
		lines:   lines,
	}
	view := Observation{
		settled: settled,
	}
	var result R
	var err error
	func() {
		defer func() {
			if crossed := settled.expire(); crossed {
				panic("shelltest: Observation use crossed Interpret callback boundary")
			}
		}()
		result, err = fn(view)
	}()
	if err != nil {
		t.Fatalf("shelltest: interpret settled observation: %v", err)
	}
	return result
}

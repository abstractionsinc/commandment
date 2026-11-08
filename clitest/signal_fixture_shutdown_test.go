package clitest

import (
	"testing"
	"time"

	"github.com/abstractionsinc/commandment/cli"
)

// Live production events can be discarded when their owner closes. Retained
// observation streams cannot discard accepted records merely to force an
// abandoned reader's goroutine to exit: their existing receive-only channel
// API has no observer cancellation and history may grow without bound.
func TestSignalFixtureProducersTerminateAfterOwnerClose(t *testing.T) {
	t.Parallel()
	state := &advancedSignalFixtureState[int]{
		closed:       make(chan struct{}),
		events:       make(chan cli.SignalSubscriptionEvent[int]),
		eventHistory: []cli.SignalSubscriptionEvent[int]{{Kind: cli.SignalSubscriptionEventFailure}},
		closedState:  true,
	}
	close(state.closed)
	done := make(chan struct{})
	go func() {
		defer close(done)
		state.runEventStream()
	}()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("live Events producer blocked on abandoned output after Close")
	}
}

// The three former abandoned-observer cases are replaced by the bounded Close,
// complete history and terminal-drain controls in signal_fixture_retained_history_test.go.

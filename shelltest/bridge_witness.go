package shelltest

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"strings"
)

// operationFailureLocked selects an established bridge operation outcome.
// Cleanup deliberately does not use this predicate: it must drain failed owners.
func (b *bridge) operationFailureLocked() error {
	if b.failure != nil {
		return b.failure
	}
	if b.panicked {
		return errApplicationCompletionPanic
	}
	return nil
}

func (b *bridge) operationFailure() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.operationFailureLocked()
}

// prepareArm materializes the epoch before the controller commits the
// actual accepted cutoff. No publication lock covers entropy or file I/O.
func (b *bridge) prepareArm() (string, error) {
	var epoch [16]byte
	rand.Read(epoch[:])
	value := hex.EncodeToString(epoch[:])
	source := strings.NewReader(value)
	if err := createWorkspaceFile(b.workspace, b.armMarker, source); err != nil {
		return "", err
	}
	return value, nil
}

func (b *bridge) markWitness() {
	b.mu.Lock()
	if b.phase != bridgeAwaitingCompletion {
		b.mu.Unlock()
		return
	}
	b.phase = bridgeWitnessed
	b.mu.Unlock()
	b.notify()
}

// witnessedLocked describes a completed qualifying application exchange.
func (b *bridge) witnessedLocked() bool {
	return b.phase == bridgeWitnessed
}

// connectionsDrainedLocked describes the complete admitted connection set.
func (b *bridge) connectionsDrainedLocked() bool {
	return len(b.connections) == 0
}

func (b *bridge) waitWitness(ctx context.Context, term *terminal) error {
	return b.wait(ctx, term, waitCompletionWitness, b.witnessedLocked)
}

// waitDrained waits for the bridge's admitted
// connections to drain while the terminal process shares ownership of the
// outcome.
func (b *bridge) waitDrained(ctx context.Context, term *terminal) error {
	return b.wait(ctx, term, waitBridgeConnections, b.connectionsDrainedLocked)
}

// wait selects a bridge publication or satisfied predicate before a terminal
// fallback. The readiness predicate executes under b.mu and has no separate
// failure policy. A terminal fallback gets one final bridge observation.
func (b *bridge) wait(ctx context.Context, term *terminal, step proofStep, readyLocked func() bool) error {
	readDone := term.readDone
	var fallback error
	for {
		b.mu.Lock()
		err := b.operationFailureLocked()
		var ready bool
		if err == nil {
			ready = readyLocked()
		}
		b.mu.Unlock()
		if err != nil {
			return err
		}
		if ready {
			return nil
		}
		if fallback != nil {
			return fallback
		}
		fallback = term.waitFailure(ctx, step)
		if fallback != nil {
			// Recheck the bridge before selecting the terminal publication.
			continue
		}
		select {
		case <-b.changed:
		case <-readDone:
			readDone = nil
		case <-term.faultReady:
		case <-term.process.observationDone:
		case <-ctx.Done():
		}
	}
}

func (b *bridge) waitAcceptDone(ctx context.Context) error {
	if awaitDone(ctx, b.acceptDone) {
		return nil
	}
	cause := context.Cause(ctx)
	failure := bridgeTransportError{
		operation: waitBridgeAcceptLoop,
		cause:     cause,
	}
	return failure
}

func (b *bridge) settle() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if err := b.operationFailureLocked(); err != nil {
		return err
	}
	if b.phase != bridgeSealing {
		return errBridgeNotSealing
	}
	if !b.boundary.acknowledged {
		return errBoundaryNotAcknowledged
	}
	if !b.connectionsDrainedLocked() {
		return errBridgeHandlersActive
	}
	return nil
}

// armLocked publishes the causal cutoff under the common action grant.
func (b *bridge) armLocked(epoch string) {
	b.arm = bridgeArm{
		epoch:  epoch,
		cutoff: b.lastAccepted,
	}
	b.phase = bridgeAwaitingCompletion
}

var (
	errBridgeNotSealing        = errors.New("shelltest: application bridge is not sealing")
	errBoundaryNotAcknowledged = errors.New("shelltest: completion boundary release not acknowledged")
	errBridgeHandlersActive    = errors.New("shelltest: application bridge handlers remain active")
)

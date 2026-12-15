package shelltest

import (
	"context"
	"crypto/rand"
	"errors"
	"maps"
	"net"
	"slices"
	"sync"

	"github.com/abstractionsinc/commandment/cli"
)

const (
	bridgeCapabilityBytes = 32
	bridgeConnectionLimit = 64
)

type bridgeCapability [bridgeCapabilityBytes]byte

var (
	errApplicationPanicked        = errors.New("shelltest: application completion panicked")
	errApplicationCompletionPanic = &bridgeError{
		error: errApplicationPanicked,
	}
)

type bridgePhase uint8

const (
	bridgeBeforeCompletion bridgePhase = iota
	bridgeAwaitingCompletion
	bridgeWitnessed
	bridgeSealing
)

type bridgeArm struct {
	epoch  string
	cutoff uint64
}

type bridgeBoundary struct {
	marker       string
	armed        bool
	cutoff       uint64
	gate         net.Conn
	release      [boundaryReleaseSize]byte
	released     bool
	acknowledged bool
}

type bridge struct {
	cancel                context.CancelFunc
	listener              net.Listener
	bootstrap             bridgeBootstrap
	activationEnvironment string
	activationValue       string
	app                   cli.Application
	acceptDone            chan struct{}
	changed               chan struct{}
	mu                    sync.Mutex
	phase                 bridgePhase
	lastAccepted          uint64
	arm                   bridgeArm
	boundary              bridgeBoundary
	workspace             string
	armMarker             string
	failure               *bridgeError
	additional            []error
	listenerReleaseErr    error
	closing               bool
	panicked              bool
	panicValue            any
	connections           map[net.Conn]struct{}
}

func startBridge(parent context.Context, app cli.Application, generation cli.ShellCompletionGeneration) (*bridge, error) {
	var config net.ListenConfig
	listener, err := config.Listen(parent, "tcp4", bridgeHost+":0")
	if err != nil {
		failure := bridgeTransportError{
			operation: listenBridge,
			cause:     err,
		}
		return nil, failure
	}
	address := listener.Addr()
	endpoint := address.String()
	bootstrap := bridgeBootstrap{
		endpoint: endpoint,
	}
	rand.Read(bootstrap.capability[:])
	ctx, cancel := context.WithCancel(parent)
	b := &bridge{
		cancel:                cancel,
		listener:              listener,
		bootstrap:             bootstrap,
		activationEnvironment: generation.ActivationEnvironment,
		activationValue:       generation.ActivationValue,
		app:                   app,
		acceptDone:            make(chan struct{}),
		changed:               make(chan struct{}, 1),
		connections:           make(map[net.Conn]struct{}),
	}
	go b.accept(ctx)
	return b, nil
}

// stoppingLocked excludes successful sealing: already admitted handlers may finish.
func (b *bridge) stoppingLocked() bool {
	if b.closing {
		return true
	}
	err := b.operationFailureLocked()
	return err != nil
}

func (b *bridge) accept(ctx context.Context) {
	defer close(b.acceptDone)
	for {
		connection, err := b.listener.Accept()
		if err != nil {
			b.mu.Lock()
			closing := b.closing || b.phase == bridgeSealing
			b.mu.Unlock()
			if closing && errors.Is(err, net.ErrClosed) {
				return
			}
			failure := bridgeTransportError{
				operation: acceptBridgeSession,
				cause:     err,
			}
			b.recordFailure(failure)
			return
		}
		b.mu.Lock()
		if b.stoppingLocked() {
			b.mu.Unlock()
			b.closeConnection(connection)
			return
		}
		if b.lastAccepted == ^uint64(0) {
			b.mu.Unlock()
			b.closeConnection(connection)
			b.recordFailure(errAcceptanceExhausted)
			return
		}
		b.lastAccepted++
		sequence := b.lastAccepted
		if len(b.connections) >= bridgeConnectionLimit {
			b.mu.Unlock()
			b.closeConnection(connection)
			continue
		}
		b.connections[connection] = struct{}{}
		b.mu.Unlock()
		b.notify()
		go b.handle(ctx, connection, sequence)
	}
}

// beginCleanup fences and locally closes the bridge before stopping the
// terminal/helper process. Local closure is a native acknowledgement, not a
// failure inferred merely from the ambient operation context.
func (b *bridge) beginCleanup() {
	b.mu.Lock()
	b.closing = true
	keys := maps.Keys(b.connections)
	connections := slices.Collect(keys)
	b.mu.Unlock()
	b.listenerReleaseErr = b.listener.Close()
	if errors.Is(b.listenerReleaseErr, net.ErrClosed) {
		b.listenerReleaseErr = nil
	}
	for _, connection := range connections {
		b.closeConnection(connection)
	}
	b.cancel()
}

// finishCleanup waits for admitted resources, then transfers every independently
// published bridge outcome except the exact publication already selected by
// the operation's stop.
func (b *bridge) finishCleanup(ctx context.Context, selected *bridgeError) bridgeOutcome {
	acceptErr := b.waitAcceptDone(ctx)
	drainErr := b.waitConnectionsDrained(ctx)
	result := bridgeOutcome{
		accept: acceptErr,
		drain:  drainErr,
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	result.primary = b.failure
	if result.primary == selected {
		result.primary = nil
	}
	result.additional = slices.Clone(b.additional)
	result.listener = b.listenerReleaseErr
	return result
}

// bridgeOutcome keeps the primary publication identity separate from
// later independent publications and transport outcomes.
type bridgeOutcome struct {
	primary    *bridgeError
	additional []error
	listener   error
	accept     error
	drain      error
}

func (o bridgeOutcome) failure() error {
	const cleanupSlots = 4
	parts := make([]error, 0, len(o.additional)+cleanupSlots)
	if o.primary != nil {
		parts = append(parts, o.primary)
	}
	parts = append(parts, o.additional...)
	parts = append(parts, o.listener, o.accept, o.drain)
	return errors.Join(parts...)
}

// bridgeError identifies one publication, independently of its cause.
type bridgeError struct{ error }

func (e *bridgeError) Unwrap() error { return e.error }

// selection carries the exact publication identity into cleanup.
func (e *bridgeError) selection() failureSelection {
	result := failureSelection{
		bridge: e,
	}
	return result
}

func (b *bridge) closeConnection(connection net.Conn) {
	if err := connection.Close(); err != nil && !errors.Is(err, net.ErrClosed) {
		failure := bridgeTransportError{
			operation: closeBridgeConnection,
			cause:     err,
		}
		b.recordFailure(failure)
	}
}

func (b *bridge) recordTransportFailure(err error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closing && errors.Is(err, net.ErrClosed) {
		return
	}
	b.recordFailureLocked(err)
}

func (b *bridge) recovered() (any, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.panicValue, b.panicked
}

func (b *bridge) recordFailure(err error) {
	b.mu.Lock()
	b.recordFailureLocked(err)
	b.mu.Unlock()
}

// recordFailureLocked fences future admissions, bounding retained outcomes by
// the already admitted handlers and the resource owner. Existing handlers
// retain their independent outcomes until drained.
func (b *bridge) recordFailureLocked(err error) {
	failure := &bridgeError{
		error: err,
	}
	if b.failure == nil {
		b.failure = failure
	} else {
		b.additional = append(b.additional, failure)
	}
	b.notify()
}

func (b *bridge) recordPanic(value any) {
	b.mu.Lock()
	if b.panicked {
		b.mu.Unlock()
		return
	}
	b.panicked = true
	b.panicValue = value
	b.mu.Unlock()
	b.notify()
}

// waitConnectionsDrained waits for connection release even after an operation failure.
// The synchronized count has precedence over cancellation at the same check;
// published independent failures are transferred by cleanup, not by this wait.
func (b *bridge) waitConnectionsDrained(ctx context.Context) error {
	for {
		b.mu.Lock()
		drained := b.connectionsDrainedLocked()
		cause := context.Cause(ctx)
		b.mu.Unlock()
		if drained {
			return nil
		}
		if cause != nil {
			failure := bridgeTransportError{
				operation: waitBridge,
				cause:     cause,
			}
			return failure
		}
		select {
		case <-b.changed:
		case <-ctx.Done():
		}
	}
}

func (b *bridge) notify() {
	select {
	case b.changed <- struct{}{}:
	default:
	}
}

var errAcceptanceExhausted = errors.New("shelltest: application bridge acceptance counter exhausted")

type bridgeTransportOperation string

const (
	listenBridge bridgeTransportOperation = "listen for application bridge"

	acceptBridgeSession        bridgeTransportOperation = "accept application bridge session"
	closeBridgeConnection      bridgeTransportOperation = "close application bridge connection"
	waitBridge                 bridgeTransportOperation = "wait for application bridge"
	boundBridgeAdmission       bridgeTransportOperation = "bound application bridge admission"
	boundBridgeRequest         bridgeTransportOperation = "bound application bridge request"
	readBridgeRequest          bridgeTransportOperation = "read application bridge request"
	boundBridgeResponse        bridgeTransportOperation = "bound application bridge response"
	writeBridgeResponse        bridgeTransportOperation = "write application bridge response"
	boundBridgeAcknowledgement bridgeTransportOperation = "bound application bridge acknowledgement"
	readBridgeAcknowledgement  bridgeTransportOperation = "read application bridge acknowledgement"
	boundHelperClose           bridgeTransportOperation = "bound application helper close"
	closeHelperTransport       bridgeTransportOperation = "application helper transport did not close cleanly"

	waitBridgeAcceptLoop bridgeTransportOperation = "wait for application bridge accept loop"
	sealBridgeListener   bridgeTransportOperation = "seal application bridge listener"
)

type bridgeTransportError struct {
	operation bridgeTransportOperation
	cause     error
}

func (e bridgeTransportError) Error() string {
	return failureText(string(e.operation), "", e.cause)
}

func (e bridgeTransportError) Unwrap() error { return e.cause }

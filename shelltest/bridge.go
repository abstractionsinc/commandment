package shelltest

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"io"
	"maps"
	"net"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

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

func (b *bridge) handle(ctx context.Context, connection net.Conn, sequence uint64) {
	defer func() {
		b.closeConnection(connection)
		b.mu.Lock()
		delete(b.connections, connection)
		b.mu.Unlock()
		b.notify()
	}()
	admissionTime := time.Now()
	admissionDeadline := admissionTime.Add(bridgeAdmissionTimeout)
	if err := connection.SetDeadline(admissionDeadline); err != nil {
		failure := bridgeTransportError{
			operation: boundBridgeAdmission,
			cause:     err,
		}
		b.recordTransportFailure(failure)
		return
	}
	var presented bridgeCapability
	if _, err := io.ReadFull(connection, presented[:]); err != nil {
		return
	}
	if subtle.ConstantTimeCompare(presented[:], b.bootstrap.capability[:]) != 1 {
		return
	}

	// The raw connection has closure custody, but authentication alone
	// does not authorize a new exchange after a failure or admission fence.
	b.mu.Lock()
	admitted := !b.stoppingLocked()
	if admitted {
		admitted = context.Cause(ctx) == nil
	}
	if admitted && b.phase == bridgeSealing {
		b.recordFailureLocked(errExchangeRacedSealing)
		admitted = false
	}
	b.mu.Unlock()
	if !admitted {
		return
	}

	requestTime := time.Now()
	requestDeadline := requestTime.Add(bridgeRequestTimeout)
	if err := connection.SetReadDeadline(requestDeadline); err != nil {
		failure := bridgeTransportError{
			operation: boundBridgeRequest,
			cause:     err,
		}
		b.recordTransportFailure(failure)
		return
	}
	payload, err := readRequestFrame(connection)
	if err != nil {
		failure := bridgeTransportError{
			operation: readBridgeRequest,
			cause:     err,
		}
		b.recordTransportFailure(failure)
		return
	}
	if len(payload) > 0 && payload[0] == boundaryGateVersion {
		b.receiveBoundaryGate(ctx, connection, sequence, payload[1:])
		return
	}
	request, err := decodeHelperRequest(payload)
	if err != nil {
		b.recordFailure(err)
		return
	}

	if len(request.args) != 1 {
		b.recordFailure(errHelperTransportArguments)
		return
	}
	adapter, err := decodeAdapterRequest(request.stdin)
	if err != nil {
		b.recordFailure(err)
		return
	}
	environ, err := b.admitEnvironment(request.environ)
	if err != nil {
		b.recordFailure(err)
		return
	}
	completionRequest, err := adapter.completionRequest(environ, request.workingDirectory)
	if err != nil {
		b.recordFailure(err)
		return
	}

	// An authenticated exchange admitted before a successful seal may finish.
	// A newly granted application callback, unlike raw transport ownership,
	// must still respect an independently published failure or cleanup fence.
	admission := b.grantCallback(ctx, sequence, request.encodedEpoch)
	if admission == callbackDenied {
		return
	}

	var completion cli.Completion
	var completionErr error
	var completed bool
	func() {
		defer func() {
			if completed {
				return
			}
			value := recover()
			b.recordPanic(value)
		}()
		completion, completionErr = b.app.Complete(ctx, completionRequest)
		completed = true
	}()
	if !completed {
		return
	}

	failed := completionErr != nil
	response := adapter.response(completion, failed)
	responseBytes, err := response.encode(adapter.responseCodec)
	if err != nil {
		failure := responseEncodingError{
			cause: err,
		}
		b.recordFailure(failure)
		return
	}
	responseTime := time.Now()
	responseDeadline := responseTime.Add(bridgeResponseTimeout)
	if err := connection.SetWriteDeadline(responseDeadline); err != nil {
		failure := bridgeTransportError{
			operation: boundBridgeResponse,
			cause:     err,
		}
		b.recordTransportFailure(failure)
		return
	}
	if err := writeBridgeFrame(connection, responseBytes, bridgeResponseFrameLimit); err != nil {
		failure := bridgeTransportError{
			operation: writeBridgeResponse,
			cause:     err,
		}
		b.recordTransportFailure(failure)
		return
	}
	ackTime := time.Now()
	ackDeadline := ackTime.Add(bridgeAckTimeout)
	if err := connection.SetReadDeadline(ackDeadline); err != nil {
		failure := bridgeTransportError{
			operation: boundBridgeAcknowledgement,
			cause:     err,
		}
		b.recordTransportFailure(failure)
		return
	}
	ack, err := readBridgeFrame(connection, bridgeAckFrameLimit)
	if err != nil {
		failure := bridgeTransportError{
			operation: readBridgeAcknowledgement,
			cause:     err,
		}
		b.recordTransportFailure(failure)
		return
	}
	if !bytes.Equal(ack, []byte{1}) {
		b.recordFailure(errInvalidBridgeAcknowledgement)
		return
	}
	closeTime := time.Now()
	closeDeadline := closeTime.Add(bridgeAckTimeout)
	if err := connection.SetReadDeadline(closeDeadline); err != nil {
		failure := bridgeTransportError{
			operation: boundHelperClose,
			cause:     err,
		}
		b.recordTransportFailure(failure)
		return
	}
	closed, closeErr := observePeerClose(connection)
	if !closed {
		failure := bridgeTransportError{
			operation: closeHelperTransport,
			cause:     closeErr,
		}
		b.recordTransportFailure(failure)
		return
	}

	if admission == callbackWitnessEligible {
		b.markWitness()
	}
}

// admitEnvironment consumes the bridge-owned activation declaration. The
// application receives the process environment without that control binding.
func (b *bridge) admitEnvironment(environ []string) ([]string, error) {
	value, present := environmentValue(environ, b.activationEnvironment)
	if !present {
		return nil, errActivationMismatch
	}
	if value != b.activationValue {
		return nil, errActivationMismatch
	}
	semantic := removeEnvironment(environ, b.activationEnvironment)
	return semantic, nil
}

type callbackAdmission uint8

const (
	callbackDenied callbackAdmission = iota
	callbackAdmitted
	callbackWitnessEligible
)

// grantCallback distinguishes permission to invoke the application from causal witness eligibility.
func (b *bridge) grantCallback(ctx context.Context, sequence uint64, epoch string) callbackAdmission {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.stoppingLocked() {
		return callbackDenied
	}
	if context.Cause(ctx) != nil {
		return callbackDenied
	}
	switch b.phase {
	case bridgeAwaitingCompletion, bridgeWitnessed:
	default:
		return callbackAdmitted
	}
	if epoch != b.arm.epoch {
		return callbackAdmitted
	}
	if sequence <= b.arm.cutoff {
		return callbackAdmitted
	}
	return callbackWitnessEligible
}

var (
	errExchangeRacedSealing         = errors.New("shelltest: authenticated helper exchange raced bridge sealing")
	errHelperTransportArguments     = errors.New("shelltest: completion helper received transport arguments")
	errInvalidBridgeAcknowledgement = errors.New("shelltest: invalid application bridge acknowledgement")
)

type responseEncodingError struct {
	cause error
}

func (e responseEncodingError) Error() string {
	return failureText("encode shell completion response", "", e.cause)
}

func (e responseEncodingError) Unwrap() error { return e.cause }

const (
	boundaryDirectory       = "boundary"
	boundaryBootstrapPrefix = "commandment-shelltest-boundary-v1\n"
)

// The gate frame consists of the private version byte, fixed-size marker,
// and optional bounded failure text. It carries no presentation or verdict.
const (
	boundaryGateFrameLimit = 1 + boundaryMarkerSize + failureDetailLimit
	boundaryGateVersion    = 2
	boundaryReleaseSize    = 16
)

func (b *bridge) armBoundaryLocked() error {
	if b.phase != bridgeWitnessed {
		return errInvalidBoundaryArm
	}
	if b.boundary.armed {
		return errInvalidBoundaryArm
	}
	b.boundary.cutoff = b.lastAccepted
	b.boundary.armed = true
	return nil
}

// heldGateLocked describes the actual admission and gate frontier. Only the
// bridge owner can decide it; the operation consumes the result.
func (b *bridge) heldGateLocked() bool {
	if b.phase != bridgeSealing {
		return false
	}
	if b.boundary.gate == nil {
		return false
	}
	select {
	case <-b.acceptDone:
	default:
		return false
	}
	return b.onlyGateLocked()
}

func (b *bridge) gateReadyLocked() bool {
	return b.boundary.gate != nil
}

func (b *bridge) onlyGateLocked() bool {
	_, live := b.connections[b.boundary.gate]
	return live && len(b.connections) == 1
}

// heldGate establishes the final held-resource identity after accept and exchange drain.
func (b *bridge) heldGate() (net.Conn, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if err := b.operationFailureLocked(); err != nil {
		return nil, err
	}
	if !b.heldGateLocked() {
		return nil, errHeldGateMissing
	}
	return b.boundary.gate, nil
}

func (b *bridge) verifyHeldLocked(gate net.Conn) error {
	if b.boundary.gate != gate {
		return errHeldEditorUnavailable
	}
	if !b.heldGateLocked() {
		return errHeldEditorUnavailable
	}
	if b.boundary.released {
		return errHeldEditorUnavailable
	}
	return nil
}

func (b *bridge) sealLocked() error {
	if b.phase != bridgeWitnessed {
		return errHeldGateMissing
	}
	if b.boundary.gate == nil {
		return errHeldGateMissing
	}
	b.phase = bridgeSealing
	return nil
}

// sealListener performs the admitted native listener close. It does not
// terminate already-admitted exchanges or replace the later teardown close.
func (b *bridge) sealListener() error {
	if err := b.listener.Close(); err != nil && !errors.Is(err, net.ErrClosed) {
		failure := bridgeTransportError{
			operation: sealBridgeListener,
			cause:     err,
		}
		b.mu.Lock()
		defer b.mu.Unlock()
		b.recordFailureLocked(failure)
		return b.failure
	}
	b.notify()
	return nil
}

func (b *bridge) prepareBoundary() error {
	path := boundaryHelperPath + ".armed"
	source := strings.NewReader(b.boundary.marker)
	return createWorkspaceFile(b.workspace, path, source)
}

func (b *bridge) materializeBoundary(marker string) error {
	executable, err := os.Executable()
	if err != nil {
		failure := boundaryGateError{
			operation: resolveBoundaryHelper,
			cause:     err,
		}
		return failure
	}
	if err := copyWorkspaceExecutable(b.workspace, boundaryHelperPath, executable); err != nil {
		return err
	}
	encoded := b.bootstrap.encode()
	data := make([]byte, 0, len(boundaryBootstrapPrefix)+len(marker)+1+len(encoded))
	data = append(data, boundaryBootstrapPrefix...)
	data = append(data, marker...)
	data = append(data, '\n')
	data = append(data, encoded...)
	b.mu.Lock()
	b.boundary.marker = marker
	b.mu.Unlock()
	path := boundaryHelperPath + bootstrapSuffix
	source := bytes.NewReader(data)
	return createWorkspaceFile(b.workspace, path, source)
}

func runBoundaryHelper(payload []byte) int {
	if len(os.Args) != 1 {
		helperDiagnostic("boundary arguments", nil)
		return helperUsageExitCode
	}
	markerBytes, encoded, ok := bytes.Cut(payload, []byte{'\n'})
	if !ok {
		return helperUsageExitCode
	}
	nonce, ok := bytes.CutPrefix(markerBytes, []byte(boundaryMarkerPrefix))
	if !ok {
		return helperUsageExitCode
	}
	if len(nonce) != boundaryNonceSize*2 {
		return helperUsageExitCode
	}
	var token [boundaryNonceSize]byte
	if _, err := hex.Decode(token[:], nonce); err != nil {
		return helperUsageExitCode
	}
	marker := string(markerBytes)
	bootstrap, err := decodeBridgeBootstrap(encoded)
	if err != nil {
		helperDiagnostic("boundary bootstrap", err)
		return helperUsageExitCode
	}
	var failure string
	executable, err := os.Executable()
	if err == nil {
		err = verifyBoundaryGrant(executable+".armed", marker)
	}
	// The helper only announces and holds the editor boundary.
	if err != nil {
		detail := err.Error()
		failure = boundedFailureDetail(detail)
	}
	if err := holdBoundary(bootstrap, marker, failure); err != nil {
		helperDiagnostic("boundary gate", err)
		return helperUsageExitCode
	}
	if failure != "" {
		detail := "shelltest: " + failure
		writeHelperDiagnostic("boundary grant", detail)
		return helperUsageExitCode
	}
	return 0
}

// verifyBoundaryGrant acquires and verifies the bounded operation token.
// The private file is created by the parent before probing.
func verifyBoundaryGrant(path, marker string) error {
	file, err := os.Open(path) //nolint:gosec // Path is the private executable sidecar.
	if err != nil {
		failure := boundaryGateError{
			operation: openBoundaryGrant,
			cause:     err,
		}
		return failure
	}
	size := len(marker)
	reader := io.LimitReader(file, int64(size)+1)
	data, readErr := io.ReadAll(reader)
	closeErr := file.Close()
	if readErr != nil {
		readErr = boundaryGateError{
			operation: readBoundaryGrantData,
			cause:     readErr,
		}
	}
	if closeErr != nil {
		closeErr = boundaryGateError{
			operation: closeBoundaryGrant,
			cause:     closeErr,
		}
	}
	if err := errors.Join(readErr, closeErr); err != nil {
		return err
	}
	if len(data) != size {
		return errInvalidBoundaryGrantSize
	}
	if string(data) != marker {
		return errInvalidBoundaryGrant
	}
	return nil
}

func holdBoundary(bootstrap bridgeBootstrap, marker, failure string) error {
	data := make([]byte, 1, 1+len(marker)+len(failure))
	data[0] = boundaryGateVersion
	data = append(data, marker...)
	data = append(data, failure...)
	parent := context.Background()
	ctx, cancel := context.WithTimeout(parent, bridgeDialTimeout)
	defer cancel()
	var dialer net.Dialer
	conn, err := dialer.DialContext(ctx, "tcp4", bootstrap.endpoint)
	if err != nil {
		failure := boundaryGateError{
			operation: connectBoundaryGate,
			cause:     err,
		}
		return failure
	}
	now := time.Now()
	deadline := now.Add(bridgeRequestTimeout)
	err = conn.SetWriteDeadline(deadline)
	if err == nil {
		err = writeAll(conn, bootstrap.capability[:])
	}
	if err == nil {
		err = writeBridgeFrame(conn, data, boundaryGateFrameLimit)
	}
	if err == nil {
		now := time.Now()
		deadline := now.Add(completionSettlementTimeout + bridgeCleanupTimeout)
		err = conn.SetReadDeadline(deadline)
	}
	var release [boundaryReleaseSize]byte
	if err == nil {
		_, err = io.ReadFull(conn, release[:])
	}
	if err == nil {
		now := time.Now()
		deadline := now.Add(bridgeAckTimeout)
		err = conn.SetWriteDeadline(deadline)
	}
	if err == nil {
		err = writeAll(conn, release[:])
	}
	closeErr := conn.Close()
	if closeErr != nil {
		closeErr = boundaryGateError{
			operation: closeBoundaryConnection,
			cause:     closeErr,
		}
	}
	if err == nil {
		return closeErr
	}
	if closeErr == nil {
		return err
	}
	return errors.Join(err, closeErr)
}

func (b *bridge) receiveBoundaryGate(ctx context.Context, conn net.Conn, sequence uint64, payload []byte) {
	if len(payload) < boundaryMarkerSize {
		b.recordFailure(errInvalidBoundaryGate)
		return
	}
	marker, report := string(payload[:boundaryMarkerSize]), string(payload[boundaryMarkerSize:])
	if err := conn.SetDeadline(time.Time{}); err != nil {
		b.recordTransportFailure(err)
		return
	}
	b.mu.Lock()
	if b.stoppingLocked() {
		b.mu.Unlock()
		return
	}
	if context.Cause(ctx) != nil {
		b.mu.Unlock()
		return
	}
	if err := b.admitGateLocked(conn, sequence, marker, report); err != nil {
		b.recordFailureLocked(err)
		b.mu.Unlock()
		return
	}
	b.mu.Unlock()
	b.notify()
	var ack [boundaryReleaseSize]byte
	_, err := io.ReadFull(conn, ack[:])
	b.mu.Lock()
	released := b.boundary.released
	release := b.boundary.release
	closing := b.closing
	b.mu.Unlock()
	if err != nil {
		if closing && errors.Is(err, net.ErrClosed) {
			return
		}
		failure := boundaryGateError{
			operation: acknowledgeBoundaryRelease,
			cause:     err,
		}
		b.recordFailure(failure)
		return
	}
	if !released {
		failure := boundaryGateError{
			operation: acknowledgeBoundaryRelease,
		}
		b.recordFailure(failure)
		return
	}
	if subtle.ConstantTimeCompare(ack[:], release[:]) != 1 {
		failure := boundaryGateError{
			operation: acknowledgeBoundaryRelease,
		}
		b.recordFailure(failure)
		return
	}
	now := time.Now()
	deadline := now.Add(bridgeAckTimeout)
	if err := conn.SetReadDeadline(deadline); err != nil {
		b.recordTransportFailure(err)
		return
	}
	closed, closeErr := observePeerClose(conn)
	if !closed {
		failure := boundaryGateError{
			operation: closeBoundaryGate,
			cause:     closeErr,
		}
		b.recordTransportFailure(failure)
		return
	}
	b.mu.Lock()
	b.boundary.acknowledged = true
	b.mu.Unlock()
	b.notify()
}

// admitGateLocked establishes the single gate for the armed operation.
func (b *bridge) admitGateLocked(conn net.Conn, sequence uint64, marker, report string) error {
	if !b.boundary.armed {
		return errBoundaryOutsideArm
	}
	if sequence <= b.boundary.cutoff {
		return errBoundaryOutsideArm
	}
	if marker != b.boundary.marker {
		return errBoundaryOutsideArm
	}
	if b.phase != bridgeWitnessed {
		return errBoundaryOutsideArm
	}
	if report != "" {
		failure := boundaryPeerError{
			report: report,
		}
		return failure
	}
	if b.boundary.gate != nil {
		return errDuplicateBoundaryGate
	}
	b.boundary.gate = conn
	return nil
}

var (
	errInvalidBoundaryGrant     = errors.New("shelltest: invalid completion boundary grant")
	errInvalidBoundaryGrantSize = errors.New("shelltest: invalid completion boundary grant size")
	errInvalidBoundaryGate      = errors.New("shelltest: invalid completion boundary gate")
	errBoundaryOutsideArm       = errors.New("shelltest: completion boundary gate outside armed operation")
	errDuplicateBoundaryGate    = errors.New("shelltest: duplicate boundary gate")
)

type boundaryGateOperation string

const (
	resolveBoundaryHelper      boundaryGateOperation = "resolve completion boundary helper"
	openBoundaryGrant          boundaryGateOperation = "open boundary grant"
	readBoundaryGrantData      boundaryGateOperation = "read boundary grant"
	closeBoundaryGrant         boundaryGateOperation = "close boundary grant"
	connectBoundaryGate        boundaryGateOperation = "connect boundary gate"
	acknowledgeBoundaryRelease boundaryGateOperation = "completion boundary gate did not acknowledge release"
	closeBoundaryGate          boundaryGateOperation = "completion boundary gate did not close cleanly"
	closeBoundaryConnection    boundaryGateOperation = "close completion boundary connection"

	boundBoundaryRelease boundaryGateOperation = "bound boundary gate release"
	releaseBoundaryGate  boundaryGateOperation = "release boundary gate"
	captureBoundary      boundaryGateOperation = "controller boundary capture"
)

type boundaryGateError struct {
	operation boundaryGateOperation
	cause     error
}

func (e boundaryGateError) Error() string {
	return failureText(string(e.operation), "", e.cause)
}

func (e boundaryGateError) Unwrap() error { return e.cause }

type boundaryPeerError struct {
	report string
}

func (e boundaryPeerError) Error() string {
	return "shelltest: completion boundary gate failed: " + e.report
}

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

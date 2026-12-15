package shelltest

import (
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"io"
	"net"
	"os"
	"strings"
	"time"
)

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

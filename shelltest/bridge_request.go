package shelltest

import (
	"bytes"
	"context"
	"crypto/subtle"
	"errors"
	"io"
	"net"
	"time"

	"github.com/abstractionsinc/commandment/cli"
)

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

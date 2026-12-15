package shelltest

import (
	"context"
	"crypto/rand"
	"errors"
	"net"
	"runtime"
	"time"
)

const (
	boundaryProbeLimit   = 64
	boundaryMarkerPrefix = "777;commandment-shelltest;"
	boundaryNonceSize    = 16
	boundaryMarkerSize   = len(boundaryMarkerPrefix) + 2*boundaryNonceSize
)

// completionBoundary contains the detached declaration. Its marker is the OSC payload.
type completionBoundary struct{ probe, marker string }

type terminalBoundary struct {
	completionBoundary

	frame        string
	armed        bool
	startedArmed bool
	matched      int
	seen         bool
	premature    bool
	lines        []string
}

// observeBoundary runs under output.mu at the exact complete marker position.
func (o *terminalOutput) observeBoundary() {
	if !o.boundary.armed {
		o.boundary.premature = true
		return
	}
	if !o.boundary.startedArmed {
		o.boundary.premature = true
		return
	}
	if o.boundary.seen {
		return
	}
	o.boundary.seen = true
	if o.state == terminalGround {
		o.boundary.lines = o.lines()
	}
}

// consumeStream locates the controller delimiter in the ordered byte stream,
// independently of the presentation parser's ability to recognize a control
// sequence. Parse through each delimiter before taking its detached snapshot.
// The parser treats the complete private OSC as presentation-neutral; an
// unfinished or contradictory surrounding control leaves presentation unavailable.
func (o *terminalOutput) consumeStream(data []byte) [][]byte {
	frame := o.boundary.frame
	var replies [][]byte
	var start int
	for index, value := range data {
		// ESC occurs only at the start of the private delimiter. It is also
		// the only possible overlapping prefix after a mismatch.
		if value == terminalEscapeByte {
			o.boundary.matched = 1
			o.boundary.startedArmed = o.boundary.armed
			continue
		}
		if o.boundary.matched == 0 {
			continue
		}
		if value != frame[o.boundary.matched] {
			o.boundary.matched = 0
			continue
		}
		o.boundary.matched++
		if o.boundary.matched != len(frame) {
			continue
		}
		parsed := o.consume(data[start : index+1])
		replies = append(replies, parsed...)
		start = index + 1
		o.observeBoundary()
		o.boundary.matched = 0
	}
	parsed := o.consume(data[start:])
	replies = append(replies, parsed...)
	return replies
}

// heldEditor retains the established gate while the controller owns release.
type heldEditor struct {
	control completion
	gate    net.Conn
}

func (c completion) holdEditor(ctx context.Context) (*heldEditor, error) {
	bridge, terminal := c.bridge, c.terminal
	if err := bridge.prepareBoundary(); err != nil {
		return nil, err
	}
	if err := c.writeEditor(ctx, sendBoundaryProbe, terminal.output.boundary.probe, bridge.armBoundaryLocked); err != nil {
		return nil, err
	}
	if err := bridge.wait(ctx, terminal, waitCompletionBoundary, bridge.gateReadyLocked); err != nil {
		return nil, err
	}
	if err := c.awaitAuthorization(ctx, sealBridgeAdmission, bridge.sealLocked); err != nil {
		return nil, err
	}
	if err := bridge.sealListener(); err != nil {
		return nil, err
	}
	if err := bridge.waitAcceptDone(ctx); err != nil {
		return nil, err
	}
	if err := bridge.wait(ctx, terminal, drainHeldExchanges, bridge.onlyGateLocked); err != nil {
		return nil, err
	}
	gate, err := bridge.heldGate()
	if err != nil {
		return nil, err
	}
	held := &heldEditor{
		control: c,
		gate:    gate,
	}
	return held, nil
}

type capturedEditor struct {
	held  *heldEditor
	lines []string
}

// capture acquires presentation while the editor is held. The Unix marker
// belongs to this controller write, not the earlier editor probe. A completed
// capture, including unavailable presentation, is distinct from capture
// readiness.
func (h *heldEditor) capture(ctx context.Context) (*capturedEditor, error) {
	control := h.control
	bridge, terminal := control.bridge, control.terminal
	out := terminal.output
	readDone := terminal.readDone
	transition := func() error {
		if err := control.bridge.verifyHeldLocked(h.gate); err != nil {
			return err
		}
		if out.boundary.premature {
			return errPrematureBoundaryMarker
		}
		if out.boundary.armed {
			return errPrematureBoundaryMarker
		}
		if out.boundary.seen {
			return errPrematureBoundaryMarker
		}
		out.boundary.armed = true
		return nil
	}
	authorize := func(writeCtx context.Context) error {
		return control.awaitAuthorization(writeCtx, captureHeldEditor, transition)
	}
	var captured bool
	var nativeLines []string
	for {
		out.mu.Lock()
		ready := !out.repliesPending && out.replyFailure == nil
		seen, premature, lines := out.boundary.seen, out.boundary.premature, out.boundary.lines

		out.mu.Unlock()
		// Readiness authorizes an action only after the independent owners
		// settle the applicable failure. One bridge publication check follows
		// the terminal snapshot; a completed frame cannot bypass it.
		var fallback error
		if premature {
			fallback = errPrematureBoundaryMarker
		} else {
			fallback = terminal.waitFailure(ctx, captureHeldEditor)
		}
		bridge.mu.Lock()
		err := bridge.operationFailureLocked()
		bridge.mu.Unlock()
		if err != nil {
			return nil, err
		}
		if fallback != nil {
			return nil, fallback
		}
		if ready && !captured {
			nativeLines, err = terminal.process.captureHeld(ctx, out.boundary.frame, authorize)
			if err != nil {
				failure := boundaryGateError{
					operation: captureBoundary,
					cause:     err,
				}
				return nil, failure
			}
			captured = true
			continue
		}
		if ready {
			observed := seen
			if runtime.GOOS == windowsOS {
				observed = true
				lines = nativeLines
			}
			if observed {
				capture := &capturedEditor{
					held:  h,
					lines: lines,
				}
				return capture, nil
			}
		}
		select {
		case <-bridge.changed:
		case <-out.changed:
		case <-readDone:
			readDone = nil
		case <-terminal.faultReady:
		case <-terminal.process.observationDone:
		case <-ctx.Done():
		}
	}
}

func (c *capturedEditor) release(ctx context.Context) error {
	var release [boundaryReleaseSize]byte
	rand.Read(release[:])
	control := c.held.control
	gate := c.held.gate
	authorize := func() error {
		if err := control.bridge.verifyHeldLocked(gate); err != nil {
			return err
		}
		out := control.terminal.output
		if !out.boundary.armed {
			return errMissingCapture
		}
		if out.boundary.premature {
			return errMissingCapture
		}
		control.bridge.boundary.release = release
		control.bridge.boundary.released = true
		return nil
	}
	for {
		// A known failure does not authorize preparation. The final grant
		// still rechecks every owner after the potentially failing deadline.
		if err := control.bridge.operationFailure(); err != nil {
			return err
		}
		now := time.Now()
		deadline := now.Add(bridgeAckTimeout)
		if err := gate.SetDeadline(deadline); err != nil {
			// A held gate cannot close locally before release without an
			// already published handler failure or panic. The closed TCP
			// endpoint is then derivative, not another independent error.
			if errors.Is(err, net.ErrClosed) {
				if published := control.bridge.operationFailure(); published != nil {
					return published
				}
			}
			failure := boundaryGateError{
				operation: boundBoundaryRelease,
				cause:     err,
			}
			return failure
		}
		err := control.authorize(ctx, releaseHeldBoundary, authorize)
		if err == errTerminalRepliesPending { //nolint:err113,errorlint // Do not retry a compound failure.
			control.waitChange(ctx)
			continue
		}
		if err != nil {
			return stepFailure(releaseHeldBoundary, err)
		}
		if err := writeAll(gate, release[:]); err != nil {
			failure := boundaryGateError{
				operation: releaseBoundaryGate,
				cause:     err,
			}
			return failure
		}
		return nil
	}
}

var (
	errHeldGateMissing         = errors.New("shelltest: held gate not established")
	errMissingCapture          = errors.New("shelltest: missing completed capture evidence")
	errInvalidBoundaryArm      = errors.New("shelltest: invalid completion boundary arm")
	errPrematureBoundaryMarker = errors.New("shelltest: completion boundary marker preceded controller capture")
)

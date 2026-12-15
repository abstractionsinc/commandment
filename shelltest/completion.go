package shelltest

import (
	"context"
	"errors"
)

// completion owns progression, not the independently published
// bridge, terminal and native facts. Each new effect consumes predecessor
// evidence at one coherent authorization point.
type completion struct {
	bridge   *bridge
	terminal *terminal
}

var (
	errTerminalRepliesPending  = errors.New("terminal replies pending")
	errEditorCheckpointChanged = errors.New("verified editor checkpoint changed before action")
	errBridgeAdmissionClosed   = errors.New("application bridge admission closed")
	errEditorInputClosed       = errors.New("invalid editor action frontier")
	errHeldEditorUnavailable   = errors.New("held admission frontier not established")
)

func (c completion) run(ctx context.Context, input Input) ([]string, error) {
	proof, err := c.enter(ctx, input)
	if err != nil {
		return nil, err
	}
	epoch, err := c.bridge.prepareArm()
	if err != nil {
		return nil, err
	}
	if err := c.dispatchTab(ctx, proof, epoch); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, completionSettlementTimeout)
	defer cancel()
	if err := c.bridge.waitWitness(ctx, c.terminal); err != nil {
		return nil, err
	}
	held, err := c.holdEditor(ctx)
	if err != nil {
		return nil, err
	}
	capture, err := held.capture(ctx)
	if err != nil {
		return nil, err
	}
	if err := capture.release(ctx); err != nil {
		return nil, err
	}
	if err := c.bridge.waitDrained(ctx, c.terminal); err != nil {
		return nil, err
	}
	if err := c.bridge.settle(); err != nil {
		return nil, err
	}
	return capture.lines, nil
}

type proofStep string

const (
	enterEditorInput       proofStep = "enter shell editor input"
	moveEditorCursor       proofStep = "move shell editor cursor"
	dispatchCompletion     proofStep = "send shell completion action"
	sendBoundaryProbe      proofStep = "send completion boundary probe"
	sealBridgeAdmission    proofStep = "seal application bridge"
	captureHeldEditor      proofStep = "capture held editor"
	releaseHeldBoundary    proofStep = "authorize completion boundary release"
	waitStartupQuiet       proofStep = "wait for shell startup quiet/alive"
	waitInputQuiet         proofStep = "wait for shell input quiet/alive"
	settleEditorCursor     proofStep = "settle editor cursor"
	refreshEditorProof     proofStep = "refresh verified editor checkpoint"
	waitCompletionWitness  proofStep = "wait for application bridge completion witness"
	waitCompletionBoundary proofStep = "wait for completion boundary"
	drainHeldExchanges     proofStep = "drain application exchanges at completion boundary"
	waitBridgeConnections  proofStep = "wait for application bridge connections"
)

// authorize runs the step-specific transition under the common publication locks.
// The transition must not perform native I/O or acquire another lock.
func (c completion) authorize(ctx context.Context, step proofStep, transition func() error) error {
	bridge, terminal := c.bridge, c.terminal
	bridge.mu.Lock()
	defer bridge.mu.Unlock()
	if err := bridge.operationFailureLocked(); err != nil {
		return err
	}
	if bridge.closing {
		return errBridgeAdmissionClosed
	}
	out := terminal.output
	out.mu.Lock()
	defer out.mu.Unlock()
	terminal.readMu.Lock()
	defer terminal.readMu.Unlock()
	faults := terminalFaults{
		read:  terminal.readErr,
		reply: out.replyFailure,
	}
	if faults.failed() {
		tail := out.diagnosticTailLocked()
		detail := terminalDiagnosticDetail(tail)
		failure := &terminalStepError{
			step:   step,
			detail: detail,
			faults: faults,
		}
		return failure
	}
	if cause := context.Cause(ctx); cause != nil {
		return cause //nolint:wrapcheck // The settled step owns context; retain the authorization cause.
	}
	finished, observationErr := terminal.process.observation()
	if finished {
		exited := observationErr == nil
		tail := out.diagnosticTailLocked()
		detail := terminalDiagnosticDetail(tail)
		failure := &terminalStepError{
			step:    step,
			detail:  detail,
			exited:  exited,
			process: observationErr,
		}
		return failure
	}
	if terminal.closing {
		return errTerminalProofClosed
	}
	if out.repliesPending {
		return errTerminalRepliesPending
	}
	return transition()
}

// verifyEditorLocked verifies the generation that established actual placement.
func (c completion) verifyEditorLocked(generation uint64) error {
	if c.bridge.phase != bridgeBeforeCompletion {
		return errEditorInputClosed
	}
	if c.terminal.output.generation != generation {
		return errEditorCheckpointChanged
	}
	return nil
}

func (c completion) waitChange(ctx context.Context) {
	select {
	case <-c.bridge.changed:
	case <-c.terminal.output.changed:
	case <-c.terminal.faultReady:
	case <-c.terminal.process.observationDone:
	case <-ctx.Done():
	}
}

func (c completion) awaitAuthorization(ctx context.Context, step proofStep, transition func() error) error {
	for {
		err := c.authorize(ctx, step, transition)
		if err != errTerminalRepliesPending { //nolint:err113,errorlint // Only the exact retry result is safe; a compound error must not be discarded.
			return stepFailure(step, err)
		}
		c.waitChange(ctx)
	}
}

func (c completion) writeEditor(ctx context.Context, step proofStep, data string, transition func() error) error {
	// Hold the native input lane across the grant and the actual effect.
	// If a terminal reply is pending, release the lane before waiting.
	authorize := func(writeCtx context.Context) error {
		return c.authorize(writeCtx, step, transition)
	}
	bytes := []byte(data)
	for {
		outcome := c.terminal.input.write(ctx, bytes, authorize)
		// Retry only a sole pre-effect refusal, not a native or compound failure.
		switch outcome.soleRefusal() {
		case errEditorCheckpointChanged: //nolint:errorlint // Exact refusal identity.
			return errEditorCheckpointChanged
		case errTerminalRepliesPending:
			c.waitChange(ctx)
			continue
		}
		err := outcome.failure()
		// A refused grant can carry the selected terminal publication. Its
		// step already identifies this step, even with a native interruption.
		if _, selected := outcome.refusal.(*terminalStepError); selected { //nolint:errorlint // Exact authorization publication, not descendant matching.
			return err
		}
		return stepFailure(step, err)
	}
}

// stepFailure adds context at the settled step, not at each predicate.
func stepFailure(step proofStep, err error) error {
	if err == nil {
		return nil
	}
	if err == errEditorCheckpointChanged || err == errTerminalRepliesPending { //nolint:err113,errorlint // Preserve exact publication and retry identities.
		return err
	}
	switch err.(type) { //nolint:errorlint // An exact publication already owns its identity and context.
	case *bridgeError, *terminalStepError:
		return err
	}
	failure := completionStepError{
		step:  step,
		cause: err,
	}
	return failure
}

type completionStepError struct {
	step  proofStep
	cause error
}

func (e completionStepError) Error() string {
	return failureText(string(e.step), "", e.cause)
}

func (e completionStepError) Unwrap() error { return e.cause }

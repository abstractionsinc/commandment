package shelltest

import (
	"cmp"
	"context"
	"errors"
	"os"
	"strconv"
	"sync"
	"time"
)

const (
	terminalQuietPeriod    = 1500 * time.Millisecond
	terminalStepTimeout    = 10 * time.Second
	terminalCleanupTimeout = 5 * time.Second
	terminalDrainTimeout   = 10 * time.Second
	terminalReadBufferSize = 32 << 10
	exitObserveGrace       = 10 * time.Millisecond
)

type terminalReadMode uint8

const (
	drainOutput terminalReadMode = iota
	interpretOutput
)

type terminal struct {
	process    *terminalProcess
	input      *terminalWriter
	output     *terminalOutput
	readDone   chan struct{}
	readMu     sync.Mutex
	readErr    error
	faultReady chan struct{}
	faultOnce  sync.Once
	closing    bool
	endReplies context.CancelCauseFunc
}

func startTerminal(parent context.Context, executable string, args []string, workspace string, environment []string, boundary completionBoundary) (*terminal, error) {
	process, err := startTerminalProcess(parent, executable, args, workspace, environment)
	if process == nil {
		failure := terminalLifetimeError{
			operation: startEditor,
			cause:     err,
		}
		return nil, failure
	}
	term := &terminal{
		process:    process,
		readDone:   make(chan struct{}),
		faultReady: make(chan struct{}),
	}
	if err != nil {
		// A partial native terminal still owns its output. Drain it without
		// interpreting presentation while the controller releases resources.
		// In particular, ConPTY closure may require an active reader.
		go term.readOutput(parent, drainOutput)
		failure := terminalLifetimeError{
			operation: startEditor,
			cause:     err,
		}
		return term, failure
	}
	input := process.inputFile()
	term.input = &terminalWriter{
		gate: make(chan struct{}, 1),
		file: input,
	}
	geometry := terminalGeometry{
		available:    true,
		autowrap:     true,
		scrollBottom: terminalRows - 1,
	}
	frame := "\x1b]" + boundary.marker + "\x07"
	boundaryState := terminalBoundary{
		completionBoundary: boundary,
		frame:              frame,
	}
	output := &terminalOutput{
		changed:          make(chan struct{}, 1),
		boundary:         boundaryState,
		terminalGeometry: geometry,
	}
	term.output = output
	replyCtx, endReplies := context.WithCancelCause(parent)
	term.endReplies = endReplies
	go term.readOutput(replyCtx, interpretOutput)
	return term, nil
}

func (t *terminal) readOutput(ctx context.Context, mode terminalReadMode) {
	defer close(t.readDone)
	var buffer [terminalReadBufferSize]byte
	for {
		count, err := t.process.Read(buffer[:])
		if count != 0 && mode == interpretOutput {
			if writeErr := t.consumeOutput(ctx, buffer[:count]); writeErr != nil {
				mode = drainOutput
				t.notifyFault()
			}
		}
		if err != nil {
			t.setReadError(err)
			return
		}
	}
}

var errTerminalProofClosed = errors.New("terminal proof closed")

// Closure and parsing share the output/read publication frontier. Bytes
// arriving after proof closes are drained, not new presentation or query
// obligations. Existing independent parser and native faults remain owned.
func (t *terminal) consumeOutput(ctx context.Context, data []byte) error {
	output := t.output
	output.mu.Lock()
	t.readMu.Lock()
	closed := t.closing
	t.readMu.Unlock()
	if closed {
		output.mu.Unlock()
		return nil
	}
	replies, err := output.consumeReadLocked(data)
	output.mu.Unlock()
	output.notify()
	if err != nil {
		return err
	}
	if len(replies) != 0 {
		defer output.finishReplies()
	}
	for _, reply := range replies {
		if len(reply) > terminalQueryResponseLimit {
			err = errQueryResponseLimit
		} else {
			outcome := t.input.write(ctx, reply, t.authorizeReply)
			if outcome.proofEnded() {
				return nil
			}
			err = outcome.failure()
		}
		if err != nil {
			output.replyFailed(err)
			return err
		}
	}
	return nil
}

func (t *terminal) authorizeReply(ctx context.Context) error {
	t.readMu.Lock()
	defer t.readMu.Unlock()
	if t.closing {
		return errTerminalProofClosed
	}
	if cause := context.Cause(ctx); cause != nil {
		failure := terminalLifetimeError{
			operation: authorizeReply,
			cause:     cause,
		}
		return failure
	}
	return nil
}

func (t *terminal) waitQuiet(parent context.Context, step proofStep) (uint64, error) {
	ctx, cancel := context.WithTimeout(parent, terminalStepTimeout)
	defer cancel()
	generation := t.output.currentGeneration()
	timer := time.NewTimer(terminalQuietPeriod)
	defer timer.Stop()
	for {
		if err := t.waitFailure(ctx, step); err != nil {
			return 0, err
		}
		select {
		case <-t.output.changed:
			generation = t.output.currentGeneration()
			timer.Reset(terminalQuietPeriod)
		case <-timer.C:
			if err := t.waitFailure(ctx, step); err != nil {
				return 0, err
			}
			current, settled := t.output.quietState()
			if current != generation || !settled {
				generation = current
				timer.Reset(terminalQuietPeriod)
				continue
			}
			return generation, nil
		case <-t.faultReady:
		case <-t.process.observationDone:
		case <-ctx.Done():
		}
	}
}

func (t *terminal) waitFailure(ctx context.Context, step proofStep) error {
	if err := t.stepFailure(step); err != nil {
		return err
	}
	if cause := context.Cause(ctx); cause != nil {
		tail := t.diagnostics()
		failure := terminalWaitError{
			step:  step,
			tail:  tail,
			cause: cause,
		}
		return failure
	}
	return nil
}

type terminalWaitError struct {
	step  proofStep
	tail  string
	cause error
}

func (e terminalWaitError) Error() string {
	return failureText(string(e.step), e.tail, e.cause)
}

func (e terminalWaitError) Unwrap() error { return e.cause }

// beginCleanup ends the active proof without touching native resources.
// Read publication and teardown authorization share the same lock.
func (t *terminal) beginCleanup() {
	if t.output != nil {
		t.output.mu.Lock()
		defer t.output.mu.Unlock()
	}
	t.readMu.Lock()
	t.closing = true
	t.readMu.Unlock()
	if t.endReplies != nil {
		t.endReplies(errTerminalProofClosed)
	}
}

func (t *terminal) cleanup(parent context.Context, selected terminalSelection, operationFailed bool) terminalOutcome {
	terminateCtx, cancelTerminate := context.WithTimeout(parent, terminalCleanupTimeout)
	defer cancelTerminate()
	// Observe an exit already in progress at the release frontier before an
	// owned kill can hide it. The grace is bounded and does not delay a live
	// terminal indefinitely.
	select {
	case <-t.process.observationDone:
	case <-time.After(exitObserveGrace):
	}
	// Every applicable cleanup attempt runs. Independent resource outcomes are
	// preserved together rather than treated as sequential success gates.
	releaseErr := t.process.terminate()
	result := terminalOutcome{
		release: releaseErr,
	}
	if !t.process.awaitSettlement(terminateCtx) {
		cause := context.Cause(terminateCtx)
		result.terminateWait = terminalLifetimeError{
			operation: terminateEditor,
			cause:     cause,
		}
	}
	result.close = t.process.closeTerminal()
	select {
	case <-t.readDone:
	default:
		drainCtx, cancelDrain := context.WithTimeout(parent, terminalDrainTimeout)
		defer cancelDrain()
		if !awaitDone(drainCtx, t.readDone) {
			cause := context.Cause(drainCtx)
			result.drain = terminalLifetimeError{
				operation: drainEditor,
				cause:     cause,
			}
		}
	}
	result.process = t.process.outcome()
	result.faults = t.faults()
	// Suppress only the exact owner slots the operation already selected.
	// Bits describe source identity; they never depend on error text or type.
	if selected&terminalSelectRead != 0 {
		result.faults.read = nil
	}
	if selected&terminalSelectReply != 0 {
		result.faults.reply = nil
	}
	if selected&terminalSelectObservation != 0 {
		result.process.observation = nil
	}
	// Keep the existing reconciliation order: an independent earlier exit
	// is reported even when the selected proof failure did not describe it.
	if !operationFailed {
		return result
	}
	if !result.process.exitedBeforeRelease {
		return result
	}
	if result.process.exit != nil {
		return result
	}
	if result.process.observation != nil {
		return result
	}
	if selected&terminalSelectExit == 0 {
		result.process.exit = errExitBeforeProof
	}
	return result
}

// terminalSelection records which terminal owner facts the operation's
// selected stop already represents. Cleanup consumes these source slots to
// suppress duplicate reports; it never infers identity from error text, type
// assertions, or ambient cancellation.
type terminalSelection uint8

const (
	terminalSelectRead terminalSelection = 1 << iota
	terminalSelectReply
	terminalSelectObservation
	terminalSelectExit
)

// terminalOutcome keeps every independently published terminal/native
// fact in its own slot. A nil slot means that owner published no failure.
type terminalOutcome struct {
	process processOutcome
	faults  terminalFaults

	release       error
	terminateWait error
	close         error
	drain         error
}

func (o terminalOutcome) failure() error {
	p, f := o.process, o.faults
	return errors.Join(p.observation, p.exit, p.settlement, o.release, o.terminateWait, o.close, o.drain, f.read, f.reply)
}

// processOutcome keeps native observation, independent exit status and
// final resource release distinct. A successful termination request does not
// establish a successful settlement.
type processOutcome struct {
	observation         error
	exit                error
	settlement          error
	exitedBeforeRelease bool
}

// terminalFaults retains independently published, immutable fault slots.
type (
	terminalFaults    struct{ read, reply error }
	terminalStepError struct {
		step    proofStep
		detail  string
		faults  terminalFaults
		exited  bool
		process error
	}
)

// failed reports whether either terminal owner published a fault.
func (f terminalFaults) failed() bool {
	return f.read != nil || f.reply != nil
}

// selection exposes the exact terminal source slots represented by
// this failure. The operation consumes the result without inspecting the
// private error shape.
func (e *terminalStepError) selection() failureSelection {
	var selection terminalSelection
	if e.faults.read != nil {
		selection |= terminalSelectRead
	}
	if e.faults.reply != nil {
		selection |= terminalSelectReply
	}
	if e.process != nil {
		selection |= terminalSelectObservation
	}
	if e.exited {
		selection |= terminalSelectExit
	}
	result := failureSelection{
		terminal: selection,
	}
	return result
}

func (e *terminalStepError) Error() string {
	detail := e.detail
	if e.exited {
		if detail != "" {
			detail += ": "
		}
		detail += exitBeforeProofText
	}
	cause := e.Unwrap()
	return failureText(string(e.step), detail, cause)
}

func (e *terminalStepError) Unwrap() error {
	return errors.Join(e.faults.read, e.faults.reply, e.process)
}

func (t *terminal) faults() terminalFaults {
	var reply error
	if t.output != nil {
		reply = t.output.failure()
	}
	readErr := t.readError()
	faults := terminalFaults{
		read:  readErr,
		reply: reply,
	}
	return faults
}

func (t *terminal) stepFailure(step proofStep) error {
	faults := t.faults()
	finished, observationErr := t.process.observation()
	if !faults.failed() && !finished {
		return nil
	}
	detail := t.diagnostics()
	failure := &terminalStepError{
		step:   step,
		detail: detail,
		faults: faults,
	}
	if finished {
		failure.process = observationErr
		failure.exited = failure.process == nil
	}
	return failure
}

func (t *terminal) diagnostics() string {
	if t.output == nil {
		return ""
	}
	tail := t.output.diagnosticTail()
	return terminalDiagnosticDetail(tail)
}

func terminalDiagnosticDetail(tail string) string {
	if tail == "" {
		return ""
	}
	quoted := strconv.Quote(tail)
	return "terminal-tail=" + quoted
}

type terminalWriter struct {
	gate chan struct{}
	file *os.File
}

// writeOutcome retains authorization refusal separately from native
// preparation or effect failure. Refusal and native are mutually exclusive;
// interruption and cancellation can independently accompany either.
type writeOutcome struct {
	refusal      error
	native       error
	cancellation error
	interruption error
}

// hasAdditionalFailure distinguishes independently published cancellation
// or interruption from the primary write outcome.
func (o writeOutcome) hasAdditionalFailure() bool {
	if o.cancellation != nil {
		return true
	}
	return o.interruption != nil
}

func (o writeOutcome) soleRefusal() error {
	if o.hasAdditionalFailure() {
		return nil
	}
	return o.refusal
}

// Only the exact local proof-end refusal is derivative. In particular, a
// compound error retaining an independent native write or interruption
// failure must not disappear because it also contains the close cause.
func (o writeOutcome) proofEnded() bool {
	if o.hasAdditionalFailure() {
		return false
	}
	err := cmp.Or(o.refusal, o.native)
	if err == errTerminalProofClosed { //nolint:errorlint,err113 // Exact identity, not containment.
		return true
	}
	failure, ok := err.(terminalWriteError) //nolint:errorlint // Only the direct wrapper can establish this local close alone.
	if !ok {
		return false
	}
	return failure.cause == errTerminalProofClosed //nolint:errorlint,err113 // Exact identity, not containment.
}

func (o writeOutcome) failure() error {
	if !o.hasAdditionalFailure() {
		return cmp.Or(o.refusal, o.native) //nolint:wrapcheck // Preserves exact refusal or native error identity.
	}
	return errors.Join(o.cancellation, o.refusal, o.native, o.interruption)
}

func (w *terminalWriter) write(parent context.Context, data []byte, authorize func(context.Context) error) writeOutcome {
	ctx, cancel := context.WithTimeout(parent, terminalWriteTimeout)
	defer cancel()
	select {
	case w.gate <- struct{}{}:
		defer func() { <-w.gate }()
	case <-ctx.Done():
		cause := context.Cause(ctx)
		failure := terminalLifetimeError{
			operation: acquireInputWriter,
			cause:     cause,
		}
		outcome := writeOutcome{
			native: failure,
		}
		return outcome
	}
	return writeTerminal(ctx, w.file, data, "terminal input", authorize)
}

// writeTerminal bounds a native file write independently of the process
// lifetime. Both input and held-capture output can be interrupted without
// terminating the editor or manufacturing remote bridge failures.
func writeTerminal(ctx context.Context, stream *os.File, data []byte, subject string, authorize func(context.Context) error) writeOutcome {
	if cause := context.Cause(ctx); cause != nil {
		failure := terminalWriteError{
			operation: writeTerminalData,
			stream:    subject,
			cause:     cause,
		}
		outcome := writeOutcome{
			native: failure,
		}
		return outcome
	}
	deadline, _ := ctx.Deadline()
	if err := stream.SetWriteDeadline(deadline); err != nil {
		failure := terminalWriteError{
			operation: boundTerminalWrite,
			stream:    subject,
			cause:     err,
		}
		outcome := writeOutcome{
			native: failure,
		}
		return outcome
	}
	done := make(chan struct{})
	var interruptErr error
	interrupt := func() {
		defer close(done)
		now := time.Now()
		interruptErr = stream.SetWriteDeadline(now)
	}
	stop := context.AfterFunc(ctx, interrupt)
	var outcome writeOutcome
	outcome.refusal = authorize(ctx)
	if outcome.refusal == nil {
		if err := writeAll(stream, data); err != nil {
			outcome.native = terminalWriteError{
				operation: writeTerminalData,
				stream:    subject,
				cause:     err,
			}
		}
	}
	if !stop() {
		<-done
	}
	primary := cmp.Or(outcome.refusal, outcome.native)
	if errors.Is(primary, os.ErrDeadlineExceeded) {
		outcome.cancellation = context.Cause(ctx)
	}
	if interruptErr != nil {
		outcome.interruption = terminalWriteError{
			operation: interruptTerminalWrite,
			stream:    subject,
			cause:     interruptErr,
		}
	}
	return outcome
}

func (t *terminal) notifyFault() {
	publish := func() { close(t.faultReady) }
	t.faultOnce.Do(publish)
}

func (t *terminal) setReadError(err error) {
	t.readMu.Lock()
	if t.closing {
		if isTerminalClosure(err) || errors.Is(err, os.ErrClosed) {
			t.readMu.Unlock()
			return
		}
	}
	if t.readErr == nil {
		t.readErr = err
	}
	t.readMu.Unlock()
	t.notifyFault()
}

func (t *terminal) readError() error {
	t.readMu.Lock()
	defer t.readMu.Unlock()
	return t.readErr
}

const exitBeforeProofText = "shell process exited before terminal proof completed"

var (
	errExitBeforeProof    = errors.New("shelltest: " + exitBeforeProofText)
	errQueryResponseLimit = errors.New("shelltest: terminal query response exceeds limit")
)

type terminalWriteOperation uint8

const (
	writeTerminalData terminalWriteOperation = iota
	boundTerminalWrite
	interruptTerminalWrite
)

type terminalWriteError struct {
	operation terminalWriteOperation
	stream    string
	cause     error
}

func (e terminalWriteError) Error() string {
	var subject string
	switch e.operation {
	case writeTerminalData:
		subject = "write " + e.stream
	case boundTerminalWrite:
		subject = "bound " + e.stream + " write"
	case interruptTerminalWrite:
		subject = "interrupt " + e.stream
	default:
		panic("shelltest: invalid terminal write operation")
	}
	return failureText(subject, "", e.cause)
}

func (e terminalWriteError) Unwrap() error { return e.cause }

type terminalLifetimeOperation string

const (
	startEditor        terminalLifetimeOperation = "start real shell editor"
	authorizeReply     terminalLifetimeOperation = "authorize terminal reply"
	terminateEditor    terminalLifetimeOperation = "terminate real shell editor"
	drainEditor        terminalLifetimeOperation = "drain real shell editor output"
	acquireInputWriter terminalLifetimeOperation = "acquire terminal input writer"
)

type terminalLifetimeError struct {
	operation terminalLifetimeOperation
	cause     error
}

func (e terminalLifetimeError) Error() string {
	return failureText(string(e.operation), "", e.cause)
}

func (e terminalLifetimeError) Unwrap() error { return e.cause }

package cli

import (
	"context"
	"errors"
	"sync"
	"time"
)

var (
	errSignalRuntimeState              = errors.New("signal runtime is in an invalid state")
	errSignalRuntimeTerminal           = errors.New("signal runtime reached a terminal signal outcome")
	errSignalActionGenerationExhausted = errors.New("signal action generation exhausted")
)

type signalRuntimeResult struct {
	TerminalOutcome    signalTerminalOutcome
	HasTerminalOutcome bool
	ActionFailures     []error
	RuntimeFailures    []error
}

type signalRuntimeBarrierKind uint8

const (
	signalRuntimeBarrierInvalid signalRuntimeBarrierKind = iota
	signalRuntimeBarrierAcceptedThrough
	signalRuntimeBarrierTransitionPhase
	signalRuntimeBarrierDispatchableThrough
)

type signalRuntimeBarrier struct {
	kind     signalRuntimeBarrierKind
	sequence uint64
	phase    SignalPhase
	done     chan error
}

type signalDelayedArm struct {
	id          uint64
	policyID    SignalPolicyID
	actionIndex int
	batch       signalDeliveryBatch
	action      signalDispatchAction
	timer       *time.Timer
	done        sync.Once
}

// signalRuntime owns one invocation's source stream, signal routing,
// serial dispatcher, delayed escalation timers, dynamic deferral count, and
// committed endpoint resources. It owns one terminal action-admission gate.
type signalRuntime struct {
	mu              sync.Mutex
	admissionSerial sync.Mutex

	watch  *signalWatch
	intake *signalIntake
	// Action policy is immutable after preparation; the callback context and
	// terminal outcome belong to this invocation's action admission lifetime.
	dispatchPolicies map[SignalPolicyID]signalDispatchPolicy
	callbackContext  context.Context //nolint:containedctx // Retained across asynchronous invocation-owned Dispatch callbacks.
	cancelCallbacks  context.CancelCauseFunc
	terminal         signalTerminalOutcome
	dispatchClosed   bool
	routing          *signalRouting
	endpoints        *signalEndpointPreparation

	cancelPrimary func(error)

	started             bool
	discard             bool
	shutdownSettling    bool
	admissionClosed     bool
	actionBusy          bool
	actionGeneration    uint64
	completedGeneration uint64
	deferCount          uint64

	transitioning     bool
	releaseTransition bool
	barrier           *signalRuntimeBarrier

	shutdownCause  error
	actionFailures []error

	nextArm uint64
	arms    map[uint64]*signalDelayedArm
	armWG   sync.WaitGroup

	wake         chan struct{}
	sourceDone   chan struct{}
	dispatchDone chan struct{}

	sourceCloseOnce sync.Once
	sourceCloseDone chan struct{}
	sourceCloseErr  error

	dispatcherCloseOnce sync.Once
	dispatcherCloseDone chan struct{}

	primaryCancelOnce sync.Once
}

func prepareSignalRuntime(callbackParent context.Context, watch *signalWatch, intake *signalIntake, policies []signalDispatchPolicy, endpoints *signalEndpointPreparation, cancelPrimary func(error)) (*signalRuntime, context.Context, error) {
	if callbackParent == nil {
		return nil, nil, errSignalRuntimeState
	}
	if watch == nil {
		return nil, nil, errSignalRuntimeState
	}
	if intake == nil {
		return nil, nil, errSignalRuntimeState
	}
	indexed, err := indexSignalDispatchPolicies(policies)
	if err != nil {
		return nil, nil, err
	}
	callbackCtx, cancelCallbacks := context.WithCancelCause(callbackParent)
	runtime := &signalRuntime{
		watch:               watch,
		intake:              intake,
		dispatchPolicies:    indexed,
		callbackContext:     callbackCtx,
		cancelCallbacks:     cancelCallbacks,
		endpoints:           endpoints,
		cancelPrimary:       cancelPrimary,
		arms:                make(map[uint64]*signalDelayedArm),
		wake:                make(chan struct{}, 1),
		sourceDone:          make(chan struct{}),
		dispatchDone:        make(chan struct{}),
		sourceCloseDone:     make(chan struct{}),
		dispatcherCloseDone: make(chan struct{}),
	}
	routing, err := prepareSignalRouting(indexed, runtime.admitBatch)
	if err != nil {
		cancelCallbacks(err)
		return nil, nil, err
	}
	runtime.routing = routing
	return runtime, callbackCtx, nil
}

// SetEndpoints attaches the already atomically committed Execution endpoint
// preparation to the invocation runtime. It may be called once after a
// Resolution-only runtime has already started.
func (rt *signalRuntime) SetEndpoints(endpoints *signalEndpointPreparation) error {
	if rt == nil || endpoints == nil {
		return errSignalRuntimeState
	}
	rt.mu.Lock()
	defer rt.mu.Unlock()
	if rt.endpoints != nil {
		return errSignalRuntimeState
	}
	rt.endpoints = endpoints
	return nil
}

func (rt *signalRuntime) Start(ctx context.Context) error {
	if rt == nil {
		return errSignalRuntimeState
	}
	rt.mu.Lock()
	if rt.started {
		rt.mu.Unlock()
		return errSignalRuntimeState
	}
	rt.started = true
	rt.mu.Unlock()
	go rt.readSource()
	go rt.dispatchAccepted(ctx)
	return nil
}

func (rt *signalRuntime) readSource() {
	defer close(rt.sourceDone)
	defer rt.signalWake()

	handleEvent := func(event signalWatchEvent) {
		rt.mu.Lock()
		closed := rt.admissionClosed
		routingSnapshot := signalRoutingSnapshot{
			Blocked:            rt.actionBusy,
			Generation:         rt.actionGeneration,
			Deferred:           rt.deferCount != 0,
			TransitionDeferred: rt.transitioning,
		}
		if closed && event.kind == signalWatchEventNotification {
			rt.mu.Unlock()
			return
		}
		err := rt.intake.accept(event, routingSnapshot)
		rt.mu.Unlock()
		rt.signalWake()
		if err == nil {
			return
		}

		if _, ok := err.(*signalRoutingOverflowError); ok { //nolint:errorlint // Exact intake-owned routing overflow.
			rt.beginTerminalShutdown(err)
			return
		}
		// Source failure/protocol failure stops source acceptance but preserves
		// already accepted notifications for ordered settlement.
		rt.requestSourceClose(err)
	}
	rt.watch.ReadEvents(handleEvent)
}

func (rt *signalRuntime) dispatchAccepted(ctx context.Context) {
	defer close(rt.dispatchDone)
	defer func() {
		rt.mu.Lock()
		cause := rt.shutdownCause
		rt.mu.Unlock()
		rt.requestDispatcherClose(cause)
		<-rt.dispatcherCloseDone
	}()

	for {
		for {
			event, ok := rt.intake.Next()
			if !ok {
				break
			}
			rt.mu.Lock()
			discard := rt.discard
			rt.mu.Unlock()
			if discard {
				continue
			}

			if err := rt.routing.Accept(ctx, event); err != nil {
				rt.recordRoutingError(err)
			}
			if rt.dispatchTerminal() {
				return
			}
		}

		if terminal := rt.intake.Terminal(); terminal != nil {
			rt.requestSourceClose(terminal)
		}

		rt.mu.Lock()
		closed := rt.admissionClosed
		deferred := rt.deferCount != 0
		busy := rt.actionBusy
		completedGeneration := rt.completedGeneration
		releaseTransition := rt.releaseTransition
		if releaseTransition {
			rt.releaseTransition = false
		}
		rt.mu.Unlock()

		if releaseTransition {
			if err := rt.routing.ReleaseTransition(ctx); err != nil {
				rt.recordRoutingError(err)
			}
		}

		switch {
		case closed:
			rt.routing.CloseAdmission()
		case !busy:
			if err := rt.routing.FlushBlockedThrough(ctx, completedGeneration); err != nil {
				rt.recordRoutingError(err)
			}
			if !deferred {
				if err := rt.routing.FlushDeferred(ctx); err != nil {
					rt.recordRoutingError(err)
				}
			}
		}

		rt.settleBarrier(ctx)

		if rt.dispatchTerminal() {
			return
		}

		pendingWindows := rt.routing.PendingWindows()
		pendingIntake := rt.intake.Pending()
		if terminal := rt.intake.Terminal(); terminal != nil &&
			rt.sourceFinished() && pendingIntake == 0 && pendingWindows == 0 {
			rt.beginTerminalShutdown(terminal)
			return
		}
		if rt.sourceFinished() && pendingIntake == 0 {
			if pendingWindows == 0 || closed {
				return
			}
		}

		select {
		case <-rt.wake:
		case <-rt.sourceDone:
		}
	}
}

func (rt *signalRuntime) recordRoutingError(err error) {
	if err == nil {
		return
	}
	if aggregate, ok := err.(*orderedError); ok { //nolint:errorlint // Only an owned routing aggregate may be flattened.
		for _, branch := range aggregate.Unwrap() {
			rt.recordRoutingError(branch)
		}
		return
	}
	if _, ok := err.(*signalDispatchActionFailureError); ok { //nolint:errorlint // admitBatch owns the exact failure.
		return
	}
	rt.mu.Lock()
	rt.actionFailures = append(rt.actionFailures, err)
	rt.mu.Unlock()
	rt.beginTerminalShutdown(err)
}

func (rt *signalRuntime) dispatchTerminal() bool {
	if terminal, ok := rt.terminalOutcome(); ok {
		_ = terminal
		rt.beginTerminalShutdown(errSignalRuntimeTerminal)
		return true
	}
	return false
}

func (rt *signalRuntime) admitBatch(policyID SignalPolicyID, batch signalDeliveryBatch) (bool, error) {
	rt.admissionSerial.Lock()
	defer rt.admissionSerial.Unlock()
	admitted, err := rt.beginActionAdmission()
	if err != nil {
		rt.recordActionAdmissionFailure(err)
		return false, nil
	}
	if !admitted {
		return false, nil
	}
	continueMatching, err := rt.DispatchBatch(policyID, batch)
	rt.endActionAdmission()
	if err != nil {
		rt.mu.Lock()
		rt.actionFailures = append(rt.actionFailures, err)
		rt.mu.Unlock()
	}
	if terminal, ok := rt.terminalOutcome(); ok {
		_ = terminal
		rt.beginTerminalShutdown(errSignalRuntimeTerminal)
		return false, err
	}
	if err != nil {
		rt.beginTerminalShutdown(err)
		return false, err
	}
	return continueMatching, nil
}

func (rt *signalRuntime) beginActionAdmission() (bool, error) {
	rt.mu.Lock()
	if rt.admissionClosed {
		rt.mu.Unlock()
		return false, nil
	}
	if rt.actionGeneration == ^uint64(0) {
		rt.closeAdmissionLocked(errSignalActionGenerationExhausted)
		rt.mu.Unlock()
		rt.signalWake()
		return false, errSignalActionGenerationExhausted
	}
	rt.actionGeneration++
	rt.actionBusy = true
	rt.mu.Unlock()
	return true, nil
}

func (rt *signalRuntime) recordActionAdmissionFailure(err error) {
	if err == nil {
		return
	}
	rt.mu.Lock()
	rt.actionFailures = append(rt.actionFailures, err)
	rt.mu.Unlock()
	rt.beginTerminalShutdown(err)
}

func (rt *signalRuntime) endActionAdmission() {
	rt.mu.Lock()
	rt.actionBusy = false
	rt.completedGeneration = rt.actionGeneration
	rt.mu.Unlock()
	rt.signalWake()
}

func (rt *signalRuntime) armEscalation(batch signalDeliveryBatch, policyID SignalPolicyID, actionIndex int, delay time.Duration, action signalDispatchAction) error {
	rt.mu.Lock()
	if rt.admissionClosed || rt.shutdownSettling {
		rt.mu.Unlock()
		return nil
	}
	rt.nextArm++
	if rt.nextArm == 0 {
		rt.mu.Unlock()
		return errSignalDispatchEscalation
	}
	arm := &signalDelayedArm{
		id:          rt.nextArm,
		policyID:    policyID,
		actionIndex: actionIndex,
		batch:       batch,
		action:      action,
	}
	rt.arms[arm.id] = arm
	rt.armWG.Add(1)
	onDelay := func() { rt.fireEscalation(arm) }
	arm.timer = time.AfterFunc(delay, onDelay)
	rt.mu.Unlock()
	return nil
}

func (rt *signalRuntime) fireEscalation(arm *signalDelayedArm) {
	defer arm.done.Do(rt.armWG.Done)
	rt.admissionSerial.Lock()
	defer rt.admissionSerial.Unlock()

	rt.mu.Lock()
	delete(rt.arms, arm.id)
	closed := rt.admissionClosed || rt.shutdownSettling
	rt.mu.Unlock()
	if closed {
		return
	}
	admitted, admissionErr := rt.beginActionAdmission()
	if admissionErr != nil {
		rt.recordActionAdmissionFailure(admissionErr)
		return
	}
	if !admitted {
		return
	}
	err := rt.DispatchEscalation(arm.policyID, arm.actionIndex, arm.batch, arm.action)
	rt.endActionAdmission()
	if err != nil {
		rt.mu.Lock()
		rt.actionFailures = append(rt.actionFailures, err)
		rt.mu.Unlock()
	}
	if rt.dispatchTerminal() {
		return
	}
	if err != nil {
		rt.beginTerminalShutdown(err)
	}
}

// beginExecutionTransitionGate closes application action admission for newly
// accepted notifications while preserving source/watch acceptance. It waits
// until every notification accepted before the gate and every action derived
// from that frontier has settled.
func (rt *signalRuntime) beginExecutionTransitionGate(ctx context.Context) error {
	if rt == nil {
		return errSignalRuntimeState
	}
	rt.mu.Lock()
	if rt.admissionClosed || rt.transitioning || rt.barrier != nil {
		rt.mu.Unlock()
		return errSignalRuntimeState
	}
	rt.transitioning = true
	frontier := rt.intake.acceptedThrough()
	rt.mu.Unlock()

	barrier := &signalRuntimeBarrier{
		kind:     signalRuntimeBarrierAcceptedThrough,
		sequence: frontier,
		done:     make(chan error, 1),
	}
	return rt.waitBarrier(ctx, barrier)
}

// drainTransitionPhase releases and settles transition-gated work belonging to
// the named pre-handoff phase while leaving later-phase application actions
// gated.
func (rt *signalRuntime) drainTransitionPhase(ctx context.Context, phase SignalPhase) error {
	if rt == nil {
		return errSignalRuntimeState
	}
	if !phase.valid() {
		return errSignalRuntimeState
	}
	rt.mu.Lock()
	valid := rt.transitioning && !rt.admissionClosed && rt.barrier == nil
	rt.mu.Unlock()
	if !valid {
		return errSignalRuntimeState
	}
	barrier := &signalRuntimeBarrier{
		kind:  signalRuntimeBarrierTransitionPhase,
		phase: phase,
		done:  make(chan error, 1),
	}
	return rt.waitBarrier(ctx, barrier)
}

// drainDispatchableThrough settles accepted work through sequence that is already
// dispatch-eligible at terminal shutdown. Delayed escalations are intentionally
// excluded: an arm that has not begun action admission when shutdown starts is
// not admitted merely because earlier source input was accepted.
func (rt *signalRuntime) drainDispatchableThrough(ctx context.Context, sequence uint64) error {
	if rt == nil {
		return errSignalRuntimeState
	}
	barrier := &signalRuntimeBarrier{
		kind:     signalRuntimeBarrierDispatchableThrough,
		sequence: sequence,
		done:     make(chan error, 1),
	}
	return rt.waitBarrier(ctx, barrier)
}

func (rt *signalRuntime) waitBarrier(ctx context.Context, barrier *signalRuntimeBarrier) error {
	if barrier == nil || barrier.done == nil {
		return errSignalRuntimeState
	}
	rt.mu.Lock()
	if rt.admissionClosed || rt.barrier != nil {
		cause := rt.shutdownCause
		rt.mu.Unlock()
		if cause != nil {
			return cause
		}
		return errSignalRuntimeState
	}
	rt.barrier = barrier
	rt.mu.Unlock()
	rt.signalWake()

	select {
	case err := <-barrier.done:
		return err
	case <-rt.dispatchDone:
		rt.mu.Lock()
		if rt.barrier == barrier {
			rt.barrier = nil
		}
		busy := rt.actionBusy
		cause := rt.shutdownCause
		rt.mu.Unlock()
		if barrier.kind == signalRuntimeBarrierDispatchableThrough && !busy &&
			rt.intake.pendingThrough(barrier.sequence) == 0 &&
			rt.routing.PendingThrough(barrier.sequence) == 0 {
			return nil
		}
		if cause != nil {
			return cause
		}
		return errSignalRuntimeState
	case <-ctx.Done():
		rt.mu.Lock()
		if rt.barrier == barrier {
			rt.barrier = nil
		}
		rt.mu.Unlock()
		rt.signalWake()
		return context.Cause(ctx) //nolint:wrapcheck // Preserve the settlement barrier's originating cancellation cause.
	}
}

func (rt *signalRuntime) settleBarrier(ctx context.Context) {
	rt.mu.Lock()
	barrier := rt.barrier
	closed := rt.admissionClosed
	cause := rt.shutdownCause
	busy := rt.actionBusy
	rt.mu.Unlock()
	if barrier == nil {
		return
	}
	if closed {
		rt.completeBarrier(barrier, cause)
		return
	}

	var ready bool
	switch barrier.kind {
	case signalRuntimeBarrierAcceptedThrough:
		rt.mu.Lock()
		armsPending := rt.hasArmsThroughLocked(barrier.sequence)
		rt.mu.Unlock()
		ready = !busy && !armsPending && rt.intake.pendingThrough(barrier.sequence) == 0 &&
			rt.routing.PendingThrough(barrier.sequence) == 0

	case signalRuntimeBarrierTransitionPhase:
		if err := rt.routing.FlushTransitionPhase(ctx, barrier.phase); err != nil {
			rt.recordRoutingError(err)
			rt.completeBarrier(barrier, err)
			return
		}
		rt.mu.Lock()
		armsPending := rt.hasArmsInPhaseLocked(barrier.phase)
		busy = rt.actionBusy
		rt.mu.Unlock()
		ready = !busy && !armsPending && rt.intake.pendingPhase(barrier.phase) == 0 &&
			rt.routing.PendingTransitionPhase(barrier.phase) == 0

	case signalRuntimeBarrierDispatchableThrough:
		ready = !busy && rt.intake.pendingThrough(barrier.sequence) == 0 &&
			rt.routing.PendingThrough(barrier.sequence) == 0

	default:
		rt.completeBarrier(barrier, errSignalRuntimeState)
		return
	}

	if ready {
		rt.completeBarrier(barrier, nil)
	}
}

func (rt *signalRuntime) completeBarrier(barrier *signalRuntimeBarrier, err error) {
	if err == nil {
		rt.mu.Lock()
		if rt.admissionClosed {
			err = rt.shutdownCause
		}
		rt.mu.Unlock()
	}
	rt.mu.Lock()
	if rt.barrier != barrier {
		rt.mu.Unlock()
		return
	}
	rt.barrier = nil
	rt.mu.Unlock()
	if err == nil {
		barrier.done <- nil
		return
	}
	barrier.done <- err
}

func (rt *signalRuntime) hasArmsThroughLocked(sequence uint64) bool {
	for _, arm := range rt.arms {
		for _, occurrence := range arm.batch.occurrences {
			event := occurrence.event
			if event.sequence <= sequence {
				return true
			}
		}
	}
	return false
}

func (rt *signalRuntime) hasArmsInPhaseLocked(phase SignalPhase) bool {
	for _, arm := range rt.arms {
		for _, occurrence := range arm.batch.occurrences {
			event := occurrence.event
			if event.Phase() == phase {
				return true
			}
		}
	}
	return false
}

// commitExecutionTransitionGate is the infallible post-handoff release. Actual
// application action dispatch resumes on the runtime goroutine after the Run
// owner has already published Execution phase and handed off configuration.
func (rt *signalRuntime) commitExecutionTransitionGate() {
	if rt == nil {
		panic("cli: invalid Signal Execution transition gate")
	}
	rt.mu.Lock()
	if !rt.transitioning || rt.barrier != nil {
		rt.mu.Unlock()
		panic("cli: invalid Signal Execution transition gate")
	}
	rt.transitioning = false
	if !rt.admissionClosed {
		rt.releaseTransition = true
	}
	rt.mu.Unlock()
	rt.signalWake()
}

// Defer acquires one independent dispatch-only token. The returned release is
// idempotent. Tokens acquired after terminal closure are inert.
func (rt *signalRuntime) Defer() func() {
	if rt == nil {
		return func() {}
	}
	rt.mu.Lock()
	if rt.admissionClosed {
		rt.mu.Unlock()
		return func() {}
	}
	rt.deferCount++
	rt.mu.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			rt.mu.Lock()
			if rt.admissionClosed || rt.deferCount == 0 {
				rt.mu.Unlock()
				return
			}
			rt.deferCount--
			becameEligible := rt.deferCount == 0
			rt.mu.Unlock()
			if becameEligible {
				rt.signalWake()
			}
		})
	}
}

// Fail begins terminal runtime shutdown for an externally owned live-runtime
// transition failure (for example a failed semantic phase watch commit). The
// caller remains responsible for recording the failure in its canonical
// SignalRuntime settlement branch.
func (rt *signalRuntime) Fail(cause error) {
	if rt == nil || cause == nil {
		return
	}
	rt.beginTerminalShutdown(cause)
}

func (rt *signalRuntime) sourceFinished() bool {
	select {
	case <-rt.sourceDone:
		return true
	default:
		return false
	}
}

func (rt *signalRuntime) signalWake() {
	select {
	case rt.wake <- struct{}{}:
	default:
	}
}

func (rt *signalRuntime) closeAdmission(cause error) {
	rt.mu.Lock()
	rt.closeAdmissionLocked(cause)
	rt.mu.Unlock()
	rt.signalWake()
}

func (rt *signalRuntime) closeAdmissionLocked(cause error) {
	if rt.shutdownCause == nil && cause != nil {
		rt.shutdownCause = cause
	}
	if rt.admissionClosed {
		return
	}
	rt.admissionClosed = true
	rt.discard = true
	for id, arm := range rt.arms {
		delete(rt.arms, id)
		if arm.timer != nil && arm.timer.Stop() {
			arm.done.Do(rt.armWG.Done)
		}
	}
}

func (rt *signalRuntime) beginTerminalShutdown(cause error) {
	if cause == nil {
		cause = errSignalRuntimeTerminal
	}
	rt.closeAdmission(cause)
	rt.mu.Lock()
	settledCause := rt.shutdownCause
	rt.mu.Unlock()
	rt.primaryCancelOnce.Do(func() {
		if rt.cancelPrimary != nil {
			rt.cancelPrimary(settledCause)
		}
	})
	rt.requestSourceClose(settledCause)
	rt.requestDispatcherClose(settledCause)
}

func (rt *signalRuntime) requestSourceClose(cause error) {
	if rt == nil {
		return
	}
	rt.mu.Lock()
	if rt.shutdownCause == nil && cause != nil {
		rt.shutdownCause = cause
	}
	rt.mu.Unlock()
	rt.sourceCloseOnce.Do(func() {
		go func() {
			err := rt.watch.Close()
			rt.mu.Lock()
			rt.sourceCloseErr = err
			rt.mu.Unlock()
			close(rt.sourceCloseDone)
			rt.signalWake()
		}()
	})
}

func (rt *signalRuntime) requestDispatcherClose(cause error) {
	if rt == nil {
		return
	}
	rt.dispatcherCloseOnce.Do(func() {
		rt.cancelCallbacks(cause)
		go func() {
			rt.admissionSerial.Lock()
			rt.closeDispatch(cause)
			rt.admissionSerial.Unlock()
			close(rt.dispatcherCloseDone)
		}()
	})
}

// Shutdown establishes the terminal source frontier before closing action-sequence
// admission. Work accepted through that frontier is allowed one final dispatch
// opportunity only when dynamic deferral has already been fully released.
// Unreleased deferred work and unadmitted delayed escalations remain inert.
func (rt *signalRuntime) Shutdown(ctx context.Context, cause error) (signalRuntimeResult, error) {
	if rt == nil {
		return signalRuntimeResult{}, errSignalRuntimeState
	}
	rt.mu.Lock()
	started := rt.started
	rt.shutdownSettling = true
	for id, arm := range rt.arms {
		if arm.timer != nil && arm.timer.Stop() {
			delete(rt.arms, id)
			arm.done.Do(rt.armWG.Done)
		}
	}
	rt.mu.Unlock()

	rt.requestSourceClose(cause)
	<-rt.sourceCloseDone
	if started {
		<-rt.sourceDone

		rt.mu.Lock()
		drainDispatchable := !rt.admissionClosed && rt.deferCount == 0 &&
			!rt.transitioning && rt.barrier == nil
		rt.mu.Unlock()
		if drainDispatchable {
			frontier := rt.intake.acceptedThrough()
			// Terminal shutdown owns closure even if the final drain loses a race
			// with another terminal condition. The detached context exists only for
			// this bounded pre-close settlement frontier.
			drainCtx := context.WithoutCancel(ctx)
			_ = rt.drainDispatchableThrough(drainCtx, frontier)
		}
	}
	rt.closeAdmission(cause)
	rt.requestDispatcherClose(cause)
	if started {
		rt.signalWake()
		<-rt.dispatchDone
	} else {
		<-rt.dispatcherCloseDone
	}
	rt.armWG.Wait()

	rt.mu.Lock()
	endpoints := rt.endpoints
	sourceCloseErr := rt.sourceCloseErr
	rt.mu.Unlock()

	var endpointErr error
	if endpoints != nil {
		endpointErr = endpoints.Close()
	}
	result := rt.Result()
	sourceFailures := rt.watch.settledSourceFailures()
	result.RuntimeFailures = appendErrors(result.RuntimeFailures, sourceFailures)
	return result, joinOrdered(sourceCloseErr, endpointErr)
}

func (rt *signalRuntime) Result() signalRuntimeResult {
	if rt == nil {
		return signalRuntimeResult{}
	}
	rt.mu.Lock()
	actions := append([]error(nil), rt.actionFailures...)
	rt.mu.Unlock()

	runtimeFailures := rt.intake.Failures()
	terminal, hasTerminal := rt.terminalOutcome()
	result := signalRuntimeResult{
		TerminalOutcome:    terminal,
		HasTerminalOutcome: hasTerminal,
		ActionFailures:     actions,
		RuntimeFailures:    runtimeFailures,
	}

	return result
}

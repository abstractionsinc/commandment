package cli

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"time"
)

var (
	errSignalOccurrenceOrder     = errors.New("signal occurrences are not strictly increasing")
	errSignalOccurrenceExhausted = errors.New("signal occurrence counter exhausted")
	errSignalAggregationInvalid  = errors.New("signal aggregation mode is invalid")
)

// runSignalAggregation is the runtime spelling of the canonical semantic
// aggregation value. Execution owns window formation, not a second aggregation
// vocabulary.
type runSignalAggregation = SignalAggregation

const (
	signalAggregationInvalid      = SignalAggregationUnknown
	runSignalAggregationEach      = SignalAggregationEach
	runSignalAggregationCoalesced = SignalAggregationCoalesced
	runSignalAggregationLatest    = SignalAggregationLatest
)

// runSignalOccurrence binds one accepted source notification to the deterministic
// policy-counter occurrence assigned at the semantic routing boundary.
type runSignalOccurrence struct {
	event      signalAcceptedNotification
	occurrence uint64
}

// signalDeliveryBatch is one explicitly bounded routing-state delivery
// group. Coalesced and Latest deliberately retain the complete accepted event
// set here; later public projection/action adaptation can select the exact
// representative required by the frozen policy without losing source facts.
type signalDeliveryBatch struct {
	aggregation runSignalAggregation
	occurrences []runSignalOccurrence
}

// buildSignalDeliveryBatches applies only the declared aggregation rule to an
// already-selected routing-state window. It never drains a channel, waits
// for time, inspects scheduler state, or invents source notifications.
func buildSignalDeliveryBatches(aggregation runSignalAggregation, window []runSignalOccurrence) ([]signalDeliveryBatch, error) {
	if !aggregation.valid() {
		return nil, errSignalAggregationInvalid
	}
	if len(window) == 0 {
		return nil, nil
	}
	copied := slices.Clone(window)
	if !strictlyIncreasingSignalOccurrences(copied) {
		return nil, errSignalOccurrenceOrder
	}

	switch aggregation {
	case runSignalAggregationEach:
		result := make([]signalDeliveryBatch, len(copied))
		for i := range copied {
			result[i] = signalDeliveryBatch{
				aggregation: runSignalAggregationEach,
				occurrences: []runSignalOccurrence{copied[i]},
			}
		}
		return result, nil
	case runSignalAggregationCoalesced, runSignalAggregationLatest:
		batch := signalDeliveryBatch{
			aggregation: aggregation,
			occurrences: copied,
		}
		return []signalDeliveryBatch{batch}, nil
	default:
		return nil, errSignalAggregationInvalid
	}
}

func strictlyIncreasingSignalOccurrences(window []runSignalOccurrence) bool {
	if len(window) == 0 {
		return false
	}
	var previous uint64
	for i, occurrence := range window {
		if i != 0 && occurrence.occurrence <= previous {
			return false
		}
		previous = occurrence.occurrence
	}
	return true
}

var (
	errSignalDispatchInvalidPolicyIdentity   = errors.New("signal dispatcher received an invalid policy identity")
	errSignalDispatchDuplicatePolicyIdentity = errors.New("signal dispatcher received a duplicate policy identity")
)

var (
	errSignalDispatchClosed            = errors.New("signal dispatcher is closed")
	errSignalDispatchInvalidEvent      = errors.New("signal dispatcher received an invalid accepted event")
	errSignalDispatchMissingPolicy     = errors.New("signal dispatcher is missing an accepted policy")
	errSignalDispatchInvalidAction     = errors.New("signal dispatcher received an invalid action")
	errSignalDispatchEscalation        = errors.New("signal escalation scheduling failed")
	errSignalDispatchCancelUnavailable = errors.New("signal primary cancellation is unavailable")
)

type signalDispatchMissingPolicyError struct {
	policyID SignalPolicyID
}

func (e signalDispatchMissingPolicyError) Error() string {
	return fmt.Sprintf("%s: policy %d", errSignalDispatchMissingPolicy, uint32(e.policyID))
}

func (e signalDispatchMissingPolicyError) Unwrap() error { return errSignalDispatchMissingPolicy }

type signalDispatchActionKind uint8

const (
	signalDispatchActionInvalid signalDispatchActionKind = iota
	signalDispatchActionCallback
	signalDispatchActionCancel
	signalDispatchActionAbort
	signalDispatchActionReraise
)

// Dispatch uses one accepted action kind and its validated callback. The
// callback captures the prepared configuration; no unobserved generic C is
// carried through the dispatch path.
type signalDispatchAction struct {
	actionKind signalDispatchActionKind
	run        func(context.Context, signalDeliveryBatch) error
}

func (a signalDispatchAction) valid() bool {
	switch a.actionKind {
	case signalDispatchActionCancel:
		return a.run == nil
	case signalDispatchActionCallback, signalDispatchActionAbort, signalDispatchActionReraise:
		return a.run != nil
	default:
		return false
	}
}

type signalDispatchEscalation struct {
	Action      signalDispatchAction
	Delay       time.Duration
	ActionIndex int
}

type signalDispatchPolicy struct {
	ID          SignalPolicyID
	Counter     SignalCounterID
	Match       func(context.Context, signalAcceptedNotification) (bool, error)
	Occurrence  func(uint64) bool
	Aggregation runSignalAggregation
	Deferred    bool

	Immediate        []signalDispatchAction
	Escalation       *signalDispatchEscalation
	ContinueMatching bool
}

type signalDispatchActionFailureError struct {
	PolicyID SignalPolicyID
	Index    int
	Kind     signalDispatchActionKind
	Batch    signalDeliveryBatch
	Err      error
}

func (f *signalDispatchActionFailureError) Error() string {
	if f == nil {
		return "signal action failed"
	}
	if overflow, ok := f.Err.(*signalEndpointOverflowError); ok { //nolint:errorlint // Exact endpoint owner.
		return signalEndpointOverflowErrorText(overflow.Capacity, overflow.Buffered)
	}
	return signalActionErrorText(f.Index)
}

func (f *signalDispatchActionFailureError) Unwrap() error {
	if f == nil {
		return nil
	}
	return f.Err
}

type signalPolicyMatchFailureError struct {
	PolicyID SignalPolicyID
	Err      error
}

func (f *signalPolicyMatchFailureError) Error() string {
	if f == nil {
		return "signal policy evaluation failed"
	}
	return fmt.Sprintf("signal policy evaluation failed: policy %d", uint32(f.PolicyID))
}

func (f *signalPolicyMatchFailureError) Unwrap() error {
	if f == nil {
		return nil
	}
	return f.Err
}

type signalCancellationCauseError struct {
	PolicyID SignalPolicyID
	Batch    signalDeliveryBatch
}

func (c *signalCancellationCauseError) Error() string { return "signal canceled primary execution" }

type signalTerminalOutcome struct {
	Batch       signalDeliveryBatch
	PolicyID    SignalPolicyID
	ActionIndex int
	Kind        signalDispatchActionKind
}

func indexSignalDispatchPolicies(policies []signalDispatchPolicy) (map[SignalPolicyID]signalDispatchPolicy, error) {
	indexed := make(map[SignalPolicyID]signalDispatchPolicy, len(policies))
	for _, policy := range policies {
		if !policy.ID.present() {
			return nil, errSignalDispatchInvalidPolicyIdentity
		}
		if _, duplicate := indexed[policy.ID]; duplicate {
			return nil, errSignalDispatchDuplicatePolicyIdentity
		}
		for _, action := range policy.Immediate {
			if !action.valid() {
				return nil, errSignalDispatchInvalidAction
			}
		}
		if policy.Escalation != nil && !policy.Escalation.Action.valid() {
			return nil, errSignalDispatchInvalidAction
		}
		indexed[policy.ID] = cloneSignalDispatchPolicy(policy)
	}
	return indexed, nil
}

func cloneSignalDispatchPolicy(policy signalDispatchPolicy) signalDispatchPolicy {
	clone := policy
	clone.Immediate = append([]signalDispatchAction(nil), policy.Immediate...)
	if policy.Escalation == nil {
		return clone
	}
	clone.Escalation = new(*policy.Escalation)
	return clone
}

// DispatchBatch executes one already-matched, occurrence-selected, immutable
// routing batch. It performs no selector interpretation, counting, or window
// formation. The returned bool is the policy's ContinueMatching result after a
// successful nonterminal sequence.
func (rt *signalRuntime) DispatchBatch(policyID SignalPolicyID, batch signalDeliveryBatch) (bool, error) {
	if rt == nil {
		return false, errSignalDispatchInvalidEvent
	}
	rt.mu.Lock()
	if rt.dispatchClosed {
		rt.mu.Unlock()
		return false, errSignalDispatchClosed
	}
	ctx := rt.callbackContext
	policy, ok := rt.dispatchPolicies[policyID]
	rt.mu.Unlock()
	if !ok {
		failure := signalDispatchMissingPolicyError{
			policyID: policyID,
		}
		return false, failure
	}
	terminal, err := rt.executePolicyBatch(ctx, batch, policy)
	if err != nil {
		return false, err
	}
	if terminal {
		return false, err
	}
	return policy.ContinueMatching, nil
}

// DispatchEscalation executes one previously armed delayed action through the
// same serial application-callback lane as immediate Signal actions.
func (rt *signalRuntime) DispatchEscalation(policyID SignalPolicyID, actionIndex int, batch signalDeliveryBatch, action signalDispatchAction) error {
	if rt == nil {
		return errSignalDispatchInvalidEvent
	}
	rt.mu.Lock()
	if rt.dispatchClosed {
		rt.mu.Unlock()
		return errSignalDispatchClosed
	}
	ctx := rt.callbackContext
	rt.mu.Unlock()
	_, err := rt.executeActionBatch(ctx, batch, policyID, actionIndex, action)
	return err
}

func (rt *signalRuntime) executePolicyBatch(ctx context.Context, batch signalDeliveryBatch, policy signalDispatchPolicy) (bool, error) {
	for index, action := range policy.Immediate {
		if rt.isClosed() {
			return true, nil
		}
		if index > 0 && context.Cause(ctx) != nil {
			return true, nil //nolint:nilerr // Cancellation/close terminates remaining policy work; the lifecycle owner retains the cause.
		}
		terminal, err := rt.executeActionBatch(ctx, batch, policy.ID, index, action)
		if err != nil {
			return terminal, err
		}
		if terminal {
			return true, nil
		}
	}
	if policy.Escalation == nil {
		return false, nil
	}
	if rt.isClosed() || context.Cause(ctx) != nil {
		return true, nil //nolint:nilerr // Cancellation/close terminates escalation work; the lifecycle owner retains the cause.
	}
	escalation := policy.Escalation
	index := escalation.ActionIndex
	if index < 0 {
		index = len(policy.Immediate)
	}
	action := escalation.Action
	kind := action.actionKind
	delay := escalation.Delay
	if delay <= 0 {
		failure := signalDispatchActionFailure(policy.ID, index, kind, batch, errSignalDispatchEscalation)
		return false, failure
	}
	err := rt.armEscalation(batch, policy.ID, index, delay, action)
	if err != nil {
		failure := signalDispatchActionFailure(policy.ID, index, kind, batch, err)
		return false, failure
	}
	return false, nil
}

func (rt *signalRuntime) executeActionBatch(ctx context.Context, batch signalDeliveryBatch, policyID SignalPolicyID, index int, action signalDispatchAction) (bool, error) {
	kind := action.actionKind
	var terminal bool
	switch kind {
	case signalDispatchActionInvalid:
		failure := signalDispatchActionFailure(policyID, index, kind, batch, errSignalDispatchInvalidAction)
		return false, failure
	case signalDispatchActionCallback:
	case signalDispatchActionCancel:
		if rt.cancelPrimary == nil {
			failure := signalDispatchActionFailure(policyID, index, kind, batch, errSignalDispatchCancelUnavailable)
			return false, failure
		}
		cause := &signalCancellationCauseError{
			Batch: batch,
		}
		rt.cancelPrimary(cause)
		return false, nil
	case signalDispatchActionAbort, signalDispatchActionReraise:
		terminal = true
		outcome := signalTerminalOutcome{
			Batch:       batch,
			PolicyID:    policyID,
			ActionIndex: index,
			Kind:        kind,
		}
		rt.mu.Lock()
		if rt.terminal.Kind == signalDispatchActionInvalid {
			rt.terminal = outcome
		}
		rt.mu.Unlock()
	}
	err := action.run(ctx, batch)
	if cause := context.Cause(ctx); cause != nil {
		err = suppressConsequentialCancellation(err, cause, cause)
	}
	if err != nil {
		failure := signalDispatchActionFailure(policyID, index, kind, batch, err)
		return terminal, failure
	}
	return terminal, nil
}

func signalDispatchActionFailure(policyID SignalPolicyID, index int, kind signalDispatchActionKind, batch signalDeliveryBatch, err error) *signalDispatchActionFailureError {
	failure := &signalDispatchActionFailureError{
		PolicyID: policyID,
		Index:    index,
		Kind:     kind,
		Batch:    batch,
		Err:      err,
	}
	return failure
}

func (rt *signalRuntime) isClosed() bool {
	if rt == nil {
		return true
	}
	rt.mu.Lock()
	defer rt.mu.Unlock()
	return rt.dispatchClosed
}

func (rt *signalRuntime) terminalOutcome() (signalTerminalOutcome, bool) {
	if rt == nil {
		return signalTerminalOutcome{}, false
	}
	rt.mu.Lock()
	defer rt.mu.Unlock()
	if rt.terminal.Kind == signalDispatchActionInvalid {
		return signalTerminalOutcome{}, false
	}
	return rt.terminal, true
}

func (rt *signalRuntime) closeDispatch(cause error) {
	if rt == nil {
		return
	}
	rt.mu.Lock()
	if !rt.dispatchClosed {
		rt.dispatchClosed = true
		rt.cancelCallbacks(cause)
	}
	rt.mu.Unlock()
}

var (
	errSignalRoutingClosed           = errors.New("signal routing admission is closed")
	errSignalRoutingInvalidPolicy    = errors.New("signal routing received an invalid policy")
	errSignalRoutingOccurrenceUpdate = errors.New("signal routing occurrence update failed")
)

// signalActionSequenceAdmission is the single semantic action-sequence admission
// boundary. It returns whether matching may continue to later policies for the
// represented notification(s). The caller owns serial action execution and
// terminal admission closure.
type signalActionSequenceAdmission func(SignalPolicyID, signalDeliveryBatch) (bool, error)

type signalRoutingCursor struct {
	accepted signalAcceptedNotification
	policies []SignalPolicyID
	index    int
	counts   map[SignalCounterID]uint64
}

type deferral struct {
	dispatch   bool
	transition bool
}

func (d deferral) active() bool {
	return d.dispatch || d.transition
}

type signalWindow struct {
	policy     signalDispatchPolicy
	revision   SignalWatchRevision
	phase      SignalPhase
	generation uint64
	deferred   deferral
	closed     bool

	occurrences []runSignalOccurrence
	events      []*signalRoutingCursor
}

func (w *signalWindow) firstSequence() uint64 {
	if w == nil || len(w.occurrences) == 0 {
		return 0
	}
	event := w.occurrences[0].event
	return event.sequence
}

// signalRouting owns semantic policy progression, shared occurrence
// identity, routing-state aggregation windows, and dispatch-only deferral.
// It intentionally owns no endpoint queues, timers, goroutines, or source
// subscription state.
type signalRouting struct {
	policies map[SignalPolicyID]signalDispatchPolicy
	counts   map[SignalCounterID]uint64
	admit    signalActionSequenceAdmission

	windows []*signalWindow
	open    map[SignalPolicyID]*signalWindow
	closed  bool
}

// prepareSignalRouting uses the runtime's already validated, detached and
// immutable policy index. The routing loop reads matching and counter fields;
// action admission reads the same policy's actions without another map copy.
func prepareSignalRouting(policies map[SignalPolicyID]signalDispatchPolicy, admit signalActionSequenceAdmission) (*signalRouting, error) {
	if admit == nil {
		return nil, errSignalRoutingInvalidPolicy
	}
	for _, policy := range policies {
		if !policy.ID.present() {
			return nil, errSignalRoutingInvalidPolicy
		}
		if !policy.Counter.present() {
			return nil, errSignalRoutingInvalidPolicy
		}
		if policy.Match == nil {
			return nil, errSignalRoutingInvalidPolicy
		}
		if policy.Occurrence == nil {
			return nil, errSignalRoutingInvalidPolicy
		}
		if !policy.Aggregation.valid() {
			return nil, errSignalRoutingInvalidPolicy
		}
	}
	result := &signalRouting{
		policies: policies,
		counts:   make(map[SignalCounterID]uint64),
		admit:    admit,
		open:     make(map[SignalPolicyID]*signalWindow),
	}
	return result, nil
}

// Accept routes one already accepted notification. blocked/deferred state is
// snapshotted on SignalAcceptedNotification at the source/frontend acceptance
// boundary, so later goroutine scheduling cannot change window membership.
func (r *signalRouting) Accept(ctx context.Context, accepted signalAcceptedNotification) error {
	if r == nil || r.closed {
		return errSignalRoutingClosed
	}
	if !accepted.watch.Valid() {
		return errSignalDispatchInvalidEvent
	}
	state := &signalRoutingCursor{
		accepted: accepted,
		policies: accepted.watch.acceptance.policies,
		counts:   make(map[SignalCounterID]uint64),
	}
	return r.route(ctx, state)
}

func (r *signalRouting) route(ctx context.Context, state *signalRoutingCursor) error {
	for state.index < len(state.policies) {
		policyID := state.policies[state.index]
		state.index++
		policy, ok := r.policies[policyID]
		if !ok {
			return errSignalDispatchMissingPolicy
		}
		matched, err := policy.Match(ctx, state.accepted)
		if err != nil {
			result := &signalPolicyMatchFailureError{
				PolicyID: policy.ID,
				Err:      err,
			}

			return result
		}
		if !matched {
			continue
		}

		occurrence, ok := state.counts[policy.Counter]
		if !ok {
			occurrence = r.counts[policy.Counter]
			if occurrence == ^uint64(0) {
				return errors.Join(errSignalRoutingOccurrenceUpdate, errSignalOccurrenceExhausted)
			}
			occurrence++
			r.counts[policy.Counter] = occurrence
			state.counts[policy.Counter] = occurrence
		}
		if !policy.Occurrence(occurrence) {
			continue
		}

		routed := runSignalOccurrence{
			event:      state.accepted,
			occurrence: occurrence,
		}
		blocked, generation := state.accepted.DispatchBlocked()
		deferred := policy.Deferred && state.accepted.routing.Deferred
		waiting := deferral{
			dispatch:   deferred,
			transition: state.accepted.routing.TransitionDeferred,
		}
		waitingActive := waiting.active()
		blocked, generation, err = r.signalWindowState(policy.ID, blocked, waitingActive, generation)
		if err != nil {
			return err
		}
		if blocked || waiting.active() {
			r.appendWindow(policy, routed, state, waiting, generation)
			return nil
		}

		batches, err := buildSignalDeliveryBatches(policy.Aggregation, []runSignalOccurrence{routed})
		if err != nil {
			return err
		}
		continueMatching, err := r.admit(policy.ID, batches[0])
		if err != nil {
			return err
		}
		if !continueMatching {
			return err
		}
	}
	return nil
}

func (r *signalRouting) signalWindowState(policyID SignalPolicyID, blocked, deferred bool, generation uint64) (bool, uint64, error) {
	if blocked || deferred {
		return blocked, generation, nil
	}
	pendingGeneration, pending := r.pendingGeneration(policyID)
	if !pending {
		return blocked, generation, nil
	}
	blocked = true
	if pendingGeneration > generation {
		return blocked, pendingGeneration, nil
	}
	generation++
	if generation == 0 {
		return false, 0, errSignalOccurrenceExhausted
	}
	return blocked, generation, nil
}

func (r *signalRouting) pendingGeneration(policyID SignalPolicyID) (uint64, bool) {
	var generation uint64
	var found bool
	for _, window := range r.windows {
		if window == nil {
			continue
		}
		if len(window.occurrences) == 0 {
			continue
		}
		if window.policy.ID != policyID {
			continue
		}
		if window.deferred.dispatch || window.deferred.transition {
			continue
		}
		if !found || window.generation > generation {
			generation = window.generation
			found = true
		}
	}
	return generation, found
}

func (r *signalRouting) appendWindow(policy signalDispatchPolicy, occurrence runSignalOccurrence, state *signalRoutingCursor, deferred deferral, generation uint64) {
	event := occurrence.event
	current := r.open[policy.ID]
	if current != nil && !current.matches(event, policy, deferred, generation) {
		current.closed = true
		delete(r.open, policy.ID)
		current = nil
	}
	if current == nil {
		eventPhase := event.Phase()
		current = &signalWindow{
			policy:     policy,
			revision:   occurrence.event.watch.revision,
			phase:      eventPhase,
			generation: generation,
			deferred:   deferred,
		}
		r.windows = append(r.windows, current)
		r.open[policy.ID] = current
	}
	current.occurrences = append(current.occurrences, occurrence)
	current.events = append(current.events, state)
}

func (w *signalWindow) matches(event signalAcceptedNotification, policy signalDispatchPolicy, deferred deferral, generation uint64) bool {
	if w == nil {
		return false
	}
	if w.closed {
		return false
	}
	if w.policy.ID != policy.ID {
		return false
	}
	if w.policy.Counter != policy.Counter {
		return false
	}
	phase := event.Phase()
	if w.revision != event.watch.revision {
		return false
	}
	if w.phase != phase {
		return false
	}
	if w.deferred != deferred {
		return false
	}
	// Dynamic deferral spans action generations. Dispatcher contention does not.
	return deferred.active() || w.generation == generation
}

// FlushBlockedThrough closes and admits non-deferred windows whose action
// generation has already completed. Windows belonging to a later generation
// remain open until that generation reaches its semantic eligibility boundary.
func (r *signalRouting) FlushBlockedThrough(ctx context.Context, completedGeneration uint64) error {
	if r == nil || r.closed {
		return nil
	}
	for _, window := range r.windows {
		if !window.deferred.dispatch && !window.deferred.transition && window.generation <= completedGeneration {
			window.closed = true
			if r.open[window.policy.ID] == window {
				delete(r.open, window.policy.ID)
			}
		}
	}
	return r.flush(ctx, false)
}

// FlushDeferred closes all deferred windows at the authoritative final token
// release boundary, then admits them in accepted-source order.
func (r *signalRouting) FlushDeferred(ctx context.Context) error {
	if r == nil || r.closed {
		return nil
	}
	for _, window := range r.windows {
		if window.deferred.dispatch && !window.deferred.transition {
			window.closed = true
			delete(r.open, window.policy.ID)
		}
	}
	return r.flush(ctx, true)
}

// FlushTransitionPhase releases transition-gated windows for one pre-handoff
// phase. Other transition-gated phases remain queued until the irreversible
// execution handoff releases the transition gate.
func (r *signalRouting) FlushTransitionPhase(ctx context.Context, phase SignalPhase) error {
	if r == nil || r.closed || !phase.valid() {
		return nil
	}
	for _, window := range r.windows {
		if window == nil {
			continue
		}
		if !window.deferred.transition {
			continue
		}
		if window.phase != phase {
			continue
		}
		window.deferred.transition = false
		if !window.deferred.dispatch {
			window.closed = true
			if r.open[window.policy.ID] == window {
				delete(r.open, window.policy.ID)
			}
		}
	}
	return r.flush(ctx, false)
}

// ReleaseTransition removes the internal execution-transition gate. Dynamic
// DeferSignalActions ownership remains independent: dynamically deferred windows stay
// queued until the final dynamic token release.
func (r *signalRouting) ReleaseTransition(ctx context.Context) error {
	if r == nil || r.closed {
		return nil
	}
	for _, window := range r.windows {
		if window == nil || !window.deferred.transition {
			continue
		}
		window.deferred.transition = false
		if !window.deferred.dispatch {
			window.closed = true
			if r.open[window.policy.ID] == window {
				delete(r.open, window.policy.ID)
			}
		}
	}
	return r.flush(ctx, false)
}

func (r *signalRouting) flush(ctx context.Context, includeDeferred bool) error {
	for {
		var ready []*signalWindow
		for _, window := range r.windows {
			if window == nil || len(window.occurrences) == 0 || !window.closed || window.deferred.transition ||
				window.deferred.dispatch && !includeDeferred {
				continue
			}
			ready = append(ready, window)
		}
		if len(ready) == 0 {
			r.compactWindows()
			return nil
		}
		compareReady := func(left, right *signalWindow) int {
			leftSequence := left.firstSequence()
			rightSequence := right.firstSequence()
			return cmp.Compare(leftSequence, rightSequence)
		}
		slices.SortStableFunc(ready, compareReady)
		window := ready[0]
		if err := r.flushWindow(ctx, window); err != nil {
			r.removeWindow(window)
			return err
		}
		r.removeWindow(window)
	}
}

func (r *signalRouting) flushWindow(ctx context.Context, window *signalWindow) error {
	batches, err := buildSignalDeliveryBatches(window.policy.Aggregation, window.occurrences)
	if err != nil {
		return err
	}
	bySequence := make(map[uint64]*signalRoutingCursor, len(window.events))
	for _, event := range window.events {
		bySequence[event.accepted.sequence] = event
	}
	var failures []error
	for _, batch := range batches {
		continueMatching, dispatchErr := r.admit(window.policy.ID, batch)
		for _, occurrence := range batch.occurrences {
			occurrenceEvent := occurrence.event
			state := bySequence[occurrenceEvent.sequence]
			if state == nil {
				continue
			}
			if dispatchErr != nil {
				continue
			}
			if !continueMatching {
				continue
			}
			if err := r.route(ctx, state); err != nil {
				dispatchErr = err
			}
		}
		if dispatchErr == nil {
			continue
		}
		failures = append(failures, dispatchErr)

		// Every/Each conserves every represented occurrence even when one
		// already-admitted action sequence fails. Only a terminal admission
		// boundary (including endpoint overflow) may prevent a later batch
		// from starting.
		var overflow bool
		if action, ok := dispatchErr.(*signalDispatchActionFailureError); ok { //nolint:errorlint // Exact dispatch-owned failure.
			_, overflow = action.Err.(*signalEndpointOverflowError) //nolint:errorlint // Exact endpoint owner.
		}
		if exactErrorIdentity(dispatchErr, errSignalRuntimeTerminal) || overflow {
			break
		}
	}
	return joinOrdered(failures...)
}

func (r *signalRouting) removeWindow(target *signalWindow) {
	for i, window := range r.windows {
		if window != target {
			continue
		}
		r.windows = slices.Delete(r.windows, i, i+1)
		break
	}
	if r.open[target.policy.ID] == target {
		delete(r.open, target.policy.ID)
	}
}

func (r *signalRouting) compactWindows() {
	discard := func(window *signalWindow) bool {
		return window == nil || len(window.occurrences) == 0
	}
	r.windows = slices.DeleteFunc(r.windows, discard)
}

func (r *signalRouting) PendingThrough(sequence uint64) int {
	if r == nil || r.closed || sequence == 0 {
		return 0
	}
	var pending int
	for _, window := range r.windows {
		if window == nil {
			continue
		}
		for _, occurrence := range window.occurrences {
			occurrenceEvent := occurrence.event
			if occurrenceEvent.sequence <= sequence {
				pending++
			}
		}
	}
	return pending
}

func (r *signalRouting) PendingTransitionPhase(phase SignalPhase) int {
	if r == nil || r.closed || !phase.valid() {
		return 0
	}
	var pending int
	for _, window := range r.windows {
		if window == nil {
			continue
		}
		if !window.deferred.transition {
			continue
		}
		if window.phase != phase {
			continue
		}
		pending += len(window.occurrences)
	}
	return pending
}

// CloseAdmission is the terminal boundary. Pending windows are discarded and
// later flush/release attempts are inert.
func (r *signalRouting) CloseAdmission() {
	if r == nil || r.closed {
		return
	}
	r.closed = true
	for i := range r.windows {
		r.windows[i] = nil
	}
	r.windows = nil
	clear(r.open)
}

func (r *signalRouting) PendingWindows() int {
	if r == nil || r.closed {
		return 0
	}
	return len(r.windows)
}

package cli

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"sync"
	"time"
)

var (
	errSignalEndpointInvalidCapacity = errors.New("signal endpoint capacity must be positive")
	errSignalEndpointClosed          = errors.New("signal endpoint is closed")
	errSignalEndpointInvalidBinding  = errors.New("signal endpoint binding is invalid")
	errSignalEndpointDuplicate       = errors.New("signal endpoint binding is duplicated")
	errSignalEndpointState           = errors.New("signal endpoint preparation is in an invalid state")
)

// signalEndpointOverflowError reports private endpoint pressure. The caller adds
// policy/action/event context at the dispatch boundary.
type signalEndpointOverflowError struct {
	Capacity int
	Buffered int
}

func (o *signalEndpointOverflowError) Error() string {
	if o == nil {
		return "signal endpoint overflow"
	}
	return fmt.Sprintf("signal endpoint overflow: capacity %d, buffered %d", o.Capacity, o.Buffered)
}

// runSignalEndpoint is a bounded frontend-owned producer. Delivery never waits
// for application backlog capacity; overflow is explicit. Close and Deliver
// are synchronized so shutdown cannot race a send into a closed channel.
type runSignalEndpoint[T any] struct {
	mu sync.RWMutex

	channel chan T
	closed  bool
}

func openSignalEndpoint[T any](capacity int) (*runSignalEndpoint[T], error) {
	if capacity <= 0 {
		return nil, errSignalEndpointInvalidCapacity
	}
	endpoint := &runSignalEndpoint[T]{
		channel: make(chan T, capacity),
	}
	return endpoint, nil
}

func (e *runSignalEndpoint[T]) Receive() <-chan T {
	if e == nil {
		return nil
	}
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.channel
}

func (e *runSignalEndpoint[T]) Deliver(value T) error {
	if e == nil {
		return errSignalEndpointClosed
	}

	e.mu.RLock()
	defer e.mu.RUnlock()
	if e.closed {
		return errSignalEndpointClosed
	}
	select {
	case e.channel <- value:
		return nil
	default:
		failure := &signalEndpointOverflowError{
			Capacity: cap(e.channel),
			Buffered: len(e.channel),
		}
		return failure
	}
}

func (e *runSignalEndpoint[T]) Close() {
	if e == nil {
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.closed {
		return
	}
	e.closed = true
	close(e.channel)
}

// signalEndpointBinding is an execution-plan adapter for one deduplicated
// endpoint destination. Install runs only while configuration is frontend-
// private. Restore is used only if final watch publication fails. Close owns
// the private producer/resource and must not depend on the application field
// still containing the installed endpoint value.
type signalEndpointBinding struct {
	ID      SignalEndpointID
	Install func()
	Restore func()
	Close   func()
}

func (b signalEndpointBinding) valid() bool {
	if !b.ID.present() {
		return false
	}
	if b.Install == nil {
		return false
	}
	if b.Restore == nil {
		return false
	}
	return b.Close != nil
}

type signalEndpointPreparationState uint8

const (
	signalEndpointPreparationInvalid signalEndpointPreparationState = iota
	signalEndpointPreparationPrepared
	signalEndpointPreparationTransitioning
	signalEndpointPreparationCommitted
	signalEndpointPreparationRolledBack
	signalEndpointPreparationClosed
)

// signalEndpointPreparation owns one complete endpoint set between private
// configuration preparation and execution handoff.
type signalEndpointPreparation struct {
	mu sync.Mutex

	bindings  []signalEndpointBinding
	state     signalEndpointPreparationState
	closeOnce sync.Once
	closeDone chan struct{}
}

func prepareSignalEndpoints(bindings []signalEndpointBinding) (*signalEndpointPreparation, error) {
	copied := append([]signalEndpointBinding(nil), bindings...)
	seen := make(map[SignalEndpointID]struct{}, len(copied))
	for _, binding := range copied {
		if !binding.valid() {
			return nil, errSignalEndpointInvalidBinding
		}
		if _, duplicate := seen[binding.ID]; duplicate {
			return nil, errSignalEndpointDuplicate
		}
		seen[binding.ID] = struct{}{}
	}

	for _, binding := range copied {
		binding.Install()
	}
	result := &signalEndpointPreparation{
		bindings:  copied,
		state:     signalEndpointPreparationPrepared,
		closeDone: make(chan struct{}),
	}
	return result, nil
}

func (p *signalEndpointPreparation) beginTransition() error {
	if p == nil {
		return errSignalEndpointState
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.state != signalEndpointPreparationPrepared {
		return errSignalEndpointState
	}
	p.state = signalEndpointPreparationTransitioning
	return nil
}

func (p *signalEndpointPreparation) commitTransition() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.state != signalEndpointPreparationTransitioning {
		panic("run: signal endpoint preparation lost transition ownership")
	}
	p.state = signalEndpointPreparationCommitted
}

func (p *signalEndpointPreparation) rollbackTransition() {
	p.mu.Lock()
	if p.state != signalEndpointPreparationTransitioning {
		p.mu.Unlock()
		panic("run: signal endpoint preparation lost transition ownership")
	}
	p.state = signalEndpointPreparationRolledBack
	bindings := append([]signalEndpointBinding(nil), p.bindings...)
	p.mu.Unlock()

	for _, binding := range slices.Backward(bindings) {
		binding.Restore()
	}
	p.closeBindings(bindings)
}

// Rollback restores private configuration and closes all prepared producers.
// It is legal only before execution handoff.
func (p *signalEndpointPreparation) Rollback() error {
	if p == nil {
		return errSignalEndpointState
	}
	p.mu.Lock()
	if p.state != signalEndpointPreparationPrepared {
		p.mu.Unlock()
		return errSignalEndpointState
	}
	p.state = signalEndpointPreparationRolledBack
	bindings := append([]signalEndpointBinding(nil), p.bindings...)
	p.mu.Unlock()

	for _, binding := range slices.Backward(bindings) {
		binding.Restore()
	}
	p.closeBindings(bindings)
	return nil
}

// Close closes committed endpoint producers exactly once without restoring
// application-owned configuration fields after handoff.
func (p *signalEndpointPreparation) Close() error {
	if p == nil {
		return nil
	}
	p.mu.Lock()
	switch p.state {
	case signalEndpointPreparationCommitted:
		p.state = signalEndpointPreparationClosed
		bindings := append([]signalEndpointBinding(nil), p.bindings...)
		p.mu.Unlock()
		p.closeBindings(bindings)
		return nil
	case signalEndpointPreparationClosed, signalEndpointPreparationRolledBack:
		bindings := append([]signalEndpointBinding(nil), p.bindings...)
		p.mu.Unlock()
		p.closeBindings(bindings)
		return nil
	default:
		p.mu.Unlock()
		return errSignalEndpointState
	}
}

func (p *signalEndpointPreparation) closeBindings(bindings []signalEndpointBinding) {
	p.closeOnce.Do(func() {
		for _, binding := range bindings {
			binding.Close()
		}
		close(p.closeDone)
	})
	<-p.closeDone
}

// commitSignalExecutionWatch performs the final endpoint/watch atomicity seam:
// endpoints are already installed while config is private; failed watch
// publication restores/closes them; successful publication commits them before
// the caller resumes normal dispatch or hands configuration to application code.
func commitSignalExecutionWatch(ctx context.Context, watch *signalWatch, watched []Signal, acceptance signalAcceptanceSnapshot, endpoints *signalEndpointPreparation) (signalWatchState, error) {
	if watch == nil || endpoints == nil {
		return signalWatchState{}, errSignalEndpointState
	}
	if err := endpoints.beginTransition(); err != nil {
		return signalWatchState{}, err
	}
	state, err := watch.Transition(ctx, watched, acceptance)
	if err != nil {
		endpoints.rollbackTransition()
		return state, err
	}
	endpoints.commitTransition()
	return state, nil
}

type runSignals struct {
	runtime *signalRuntime
	watch   *signalWatch
	plan    resolvedSignalPlan
	model   *model
	values  valueAnalysis
	sources []compiledSignalSource

	cancelPrimary context.CancelCauseFunc

	endpointProducers map[SignalEndpointID]*runSignalEndpoint[SignalEvent]

	callbackSerial     sync.Mutex
	mu                 sync.Mutex
	cancellation       error
	primaryCancelCause error
	phaseFailures      []error // Projected once by the phase-transition owner.
	phase              SignalPhase
	cleanupStarted     bool
	closed             bool
}

type signalDeferralContextKey struct{}

type runSignalPreparation struct {
	state     *runSignals
	supported bool
}

type preparedSignalExecution struct {
	state   *runSignals
	release func()
}

func (p *preparedSignalExecution) commit() {
	if p == nil {
		panic("cli: invalid prepared Signal Execution transition")
	}
	if p.state == nil {
		panic("cli: invalid prepared Signal Execution transition")
	}
	if p.release == nil {
		panic("cli: invalid prepared Signal Execution transition")
	}
	p.state.mu.Lock()
	if p.state.closed || p.state.phase != SignalPhaseExecution {
		p.state.mu.Unlock()
		panic("cli: Signal Execution actions released before Execution phase")
	}
	p.state.mu.Unlock()

	release := p.release
	p.release = nil
	p.state = nil
	release()
}

func (s *runSignals) enterExecutionPhase() {
	if s == nil {
		panic("cli: nil Run Signal state")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.phase != SignalPhaseResolution {
		panic("cli: invalid Signal Execution phase transition")
	}
	s.phase = SignalPhaseExecution
}

func prepareRunSignals(ctx context.Context, snapshot *runState, selection commandSelection, selectedProfiles map[CommandID]GrammarProfileID, values valueAnalysis) (runSignalPreparation, context.Context, context.Context, error) {
	model := snapshot.invocation.analysis.model
	sources := snapshot.signalSources
	base, ok := buildSignalPlan(model, selection, selectedProfiles, values)
	if !ok {
		return runSignalPreparation{}, nil, nil, nil
	}
	if !base.hasActivePolicy() {
		preparation := runSignalPreparation{
			supported: true,
		}
		return preparation, nil, nil, nil
	}
	description := snapshot.invocation.signalDescription
	hostCapabilities := availableSignalHostCapabilities(snapshot)
	resolved, err := description.resolvePlan(base, hostCapabilities)
	if err != nil {
		preparation := runSignalPreparation{
			supported: true,
		}
		failure := signalRunAdmissionFailure(snapshot.invocation, DiagnosticSignalSourceFailure, err)
		return preparation, nil, nil, failure
	}
	if !resolved.compatibility.compatible() {
		preparation := runSignalPreparation{
			supported: true,
		}
		failure := signalRunAdmissionFailure(snapshot.invocation, DiagnosticIncompatibleSignalSource, nil)
		return preparation, nil, nil, failure
	}

	activePolicyIDs := resolved.activePolicyIDs(SignalPhaseResolution)
	acceptance, err := acceptSignalAcceptanceSnapshot(SignalPhaseResolution, activePolicyIDs)
	if err != nil {
		return runSignalPreparation{}, nil, nil, err
	}
	phaseWatch := resolved.watchByPhase[SignalPhaseResolution]
	adaptedSources := adaptSignalSources(sources)
	watch, err := prepareSignalWatch(ctx, phaseWatch, acceptance, adaptedSources)
	if err != nil {
		preparation := runSignalPreparation{
			supported: true,
		}
		failure := projectSignalSourceFailure(snapshot.invocation, err)
		return preparation, nil, nil, failure
	}
	intake, err := prepareSignalIntake(watch, SignalBacklogCapacity)
	if err != nil {
		failures := settleUnstartedSignalWatch(snapshot.invocation, watch, err)
		return runSignalPreparation{}, nil, nil, failures
	}
	primaryCtx, cancelPrimary := context.WithCancelCause(ctx)
	state := &runSignals{
		watch:             watch,
		plan:              resolved,
		model:             model,
		values:            values,
		sources:           append([]compiledSignalSource(nil), sources...),
		cancelPrimary:     cancelPrimary,
		endpointProducers: make(map[SignalEndpointID]*runSignalEndpoint[SignalEvent]),
		phase:             SignalPhaseResolution,
	}
	policies := state.buildDispatchPolicies(snapshot)
	signalCallbackParent := context.WithValue(ctx, signalDeferralContextKey{}, state)
	runtime, signalCallbackCtx, err := prepareSignalRuntime(signalCallbackParent, watch, intake, policies, nil, state.cancelPrimaryFromRuntime)
	if err != nil {
		cancelPrimary(err)
		failures := settleUnstartedSignalWatch(snapshot.invocation, watch, err)
		return runSignalPreparation{}, nil, nil, failures
	}
	state.runtime = runtime
	preparation := runSignalPreparation{
		state:     state,
		supported: true,
	}
	return preparation, primaryCtx, signalCallbackCtx, nil
}

// settleUnstartedSignalWatch joins the source before projecting its settled
// failures. The preparation error remains the leading internal failure.
func settleUnstartedSignalWatch(operation *invocation, watch *signalWatch, preparationErr error) error {
	cleanup := watch.Close()
	failures := []error{preparationErr}
	for _, failure := range watch.settledSourceFailures() {
		projected := projectSignalSourceFailure(operation, failure)
		failures = append(failures, projected)
	}
	if cleanup != nil {
		projected := projectSignalSourceFailure(operation, cleanup)
		failures = append(failures, projected)
	}
	return joinOrdered(failures...)
}

func (s *runSignals) buildDispatchPolicies(snapshot *runState) []signalDispatchPolicy {
	result := make([]signalDispatchPolicy, 0, len(s.plan.policies))
	for _, planned := range s.plan.policies {
		if !planned.active {
			continue
		}
		configuration, ok := snapshot.configurations.configuration(planned.record.command)
		if !ok {
			panic("cli: accepted Signal policy has no execution configuration")
		}
		counter, ok := planned.record.Counter()
		if !ok {
			panic("cli: accepted Signal policy has no counter")
		}
		definition := planned.definition
		occurrence := definition.occurrence
		minimumOccurrence := uint64(occurrence.minimum) //nolint:gosec // Definition admission in buildSignalPlan establishes nonnegative bounds.
		maximumOccurrence := uint64(occurrence.maximum) //nolint:gosec // Definition admission in buildSignalPlan establishes nonnegative bounds.
		selector := definition.selector
		var signals map[Signal]struct{}
		if len(planned.resolvedSignals) != 0 {
			signals = make(map[Signal]struct{}, len(planned.resolvedSignals))
			for _, signal := range planned.resolvedSignals {
				signals[signal] = struct{}{}
			}
		}
		var origins map[SignalOrigin]struct{}
		if len(selector.origins) != 0 {
			origins = make(map[SignalOrigin]struct{}, len(selector.origins))
			for _, origin := range selector.origins {
				origins[origin] = struct{}{}
			}
		}
		var excludedOrigins map[SignalOrigin]struct{}
		if len(selector.excludedOrigins) != 0 {
			excludedOrigins = make(map[SignalOrigin]struct{}, len(selector.excludedOrigins))
			for _, origin := range selector.excludedOrigins {
				excludedOrigins[origin] = struct{}{}
			}
		}
		matchSignal := func(callbackCtx context.Context, event signalAcceptedNotification) (bool, error) {
			notification := event.notification
			if _, ok := signals[notification.signal]; !ok {
				return false, nil
			}
			origin := notification.origin
			if len(origins) != 0 {
				if _, ok := origins[origin]; !ok {
					return false, nil
				}
			}
			if _, excluded := excludedOrigins[origin]; excluded {
				return false, nil
			}
			return s.senderPermitted(callbackCtx, selector, configuration, notification)
		}
		matchOccurrence := func(count uint64) bool {
			if count < minimumOccurrence {
				return false
			}
			return maximumOccurrence == 0 || count <= maximumOccurrence
		}
		policy := signalDispatchPolicy{
			ID:               planned.record.meta.id,
			Counter:          counter,
			Match:            matchSignal,
			Occurrence:       matchOccurrence,
			Aggregation:      definition.aggregation,
			Deferred:         definition.deferred,
			ContinueMatching: definition.continueMatching,
		}
		actions := definition.actions
		for index, action := range actions {
			if !action.Delayed() {
				adapted, ok := s.dispatchAction(snapshot, action, configuration, Signal{})
				if !ok {
					panic("cli: accepted Signal action cannot bind for Run")
				}
				policy.Immediate = append(policy.Immediate, adapted)
				continue
			}
			if index != len(actions)-1 {
				panic("cli: accepted delayed Signal action is not terminal")
			}
			delay, ok := s.resolveActionDelay(action)
			if !ok {
				panic("cli: accepted delayed Signal action has unresolved delay")
			}
			var fixedSignal Signal
			if _, present := action.SignalValue(); present {
				fixedSignal, ok = s.resolveActionSignal(action)
				if !ok {
					panic("cli: accepted delayed Signal action has unresolved signal")
				}
			}
			adapted, ok := s.dispatchAction(snapshot, action, configuration, fixedSignal)
			if !ok {
				panic("cli: accepted delayed Signal action cannot bind for Run")
			}
			policy.Escalation = &signalDispatchEscalation{
				Action:      adapted,
				Delay:       delay,
				ActionIndex: index,
			}
		}
		result = append(result, policy)
	}
	return result
}

func (s *runSignals) senderPermitted(ctx context.Context, selector signalSelectorDefinition, configuration any, notification signalNotification) (bool, error) {
	if selector.excludedSender == "" {
		return true, nil
	}
	sender := notification.Sender()
	if sender == nil {
		return true, nil
	}
	matchSender := selector.excludedSenderTarget.matchesSender
	if matchSender == nil {
		panic("cli: accepted Signal sender exclusion has no matcher")
	}
	s.callbackSerial.Lock()
	matched, err := matchSender(ctx, configuration, *sender)
	s.callbackSerial.Unlock()
	if cause := context.Cause(ctx); cause != nil {
		err = suppressConsequentialCancellation(err, cause, cause)
		return false, err
	}
	if err != nil {
		return false, err
	}
	if matched {
		return false, nil
	}
	return true, nil
}

func (s *runSignals) dispatchAction(snapshot *runState, action signalActionDefinition, configuration any, fixedSignal Signal) (signalDispatchAction, bool) {
	handler := func(ctx context.Context, batch signalDeliveryBatch) error {
		event, ok := projectSignalDeliveryEvent(batch)
		if !ok {
			panic("cli: accepted Signal delivery batch cannot project an event")
		}
		s.callbackSerial.Lock()
		defer s.callbackSerial.Unlock()
		switch action.Kind() {
		case signalActionKindIgnore:
			return nil
		case signalActionKindHandle:
			handler := action.Handler()
			return handler(ctx, configuration, event)
		case signalActionKindForward:
			delivery := SignalDelivery{
				Event:  event,
				Signal: event.Signal,
			}
			target := action.Target()
			return target.deliver(ctx, configuration, delivery)
		case signalActionKindSend:
			signal := fixedSignal
			if !signal.valid() {
				var ok bool
				signal, ok = s.resolveActionSignal(action)
				if !ok {
					panic("cli: accepted Signal send action has unresolved signal")
				}
			}
			delivery := SignalDelivery{
				Event:  event,
				Signal: signal,
			}
			target := action.Target()
			return target.deliver(ctx, configuration, delivery)
		case signalActionKindEmit:
			endpointID, present := action.Endpoint()
			endpoint := s.endpointProducers[endpointID]
			if !present || endpoint == nil {
				panic("cli: accepted Signal emit action has no prepared endpoint")
			}
			return endpoint.Deliver(event)
		default:
			panic("cli: accepted Signal action has invalid kind")
		}
	}

	switch action.Kind() {
	case signalActionKindCancel:
		dispatch := signalDispatchAction{
			actionKind: signalDispatchActionCancel,
		}
		return dispatch, true
	case signalActionKindAbort:
		if snapshot.abort == nil {
			return signalDispatchAction{}, false
		}
		abortRun := func(context.Context, signalDeliveryBatch) error {
			s.callbackSerial.Lock()
			defer s.callbackSerial.Unlock()
			exitCode := action.ExitCode()
			return snapshot.abort(exitCode)
		}
		dispatch := signalDispatchAction{
			actionKind: signalDispatchActionAbort,
			run:        abortRun,
		}
		return dispatch, true
	case signalActionKindReraise:
		reraiseRun := func(ctx context.Context, batch signalDeliveryBatch) error {
			s.callbackSerial.Lock()
			defer s.callbackSerial.Unlock()
			event, ok := projectSignalDeliveryEvent(batch)
			if !ok {
				panic("cli: accepted Signal reraise batch cannot project an event")
			}
			source, ok := sourceForSignal(s.sources, event.Signal)
			if !ok || source.reraise == nil {
				panic("cli: accepted Signal reraise action has no source capability")
			}
			return source.reraise(ctx, event.Signal)
		}
		dispatch := signalDispatchAction{
			actionKind: signalDispatchActionReraise,
			run:        reraiseRun,
		}
		return dispatch, true
	case signalActionKindIgnore, signalActionKindHandle, signalActionKindForward,
		signalActionKindSend, signalActionKindEmit:
		dispatch := signalDispatchAction{
			actionKind: signalDispatchActionCallback,
			run:        handler,
		}
		return dispatch, true
	default:
		return signalDispatchAction{}, false
	}
}

func (s *runSignals) resolveActionSignal(action signalActionDefinition) (Signal, bool) {
	if destination, present := action.SignalValue(); present {
		resolution, ok := s.values.Destinations[destination]
		if !ok || resolution.State != destinationStateResolved {
			return Signal{}, false
		}
		signal, ok := resolution.Value.(Signal)
		return signal, ok && signal.valid()
	}
	signal := action.Signal()
	return signal, signal.valid()
}

func (s *runSignals) resolveActionDelay(action signalActionDefinition) (time.Duration, bool) {
	if destination, present := action.DelayValue(); present {
		resolution, ok := s.values.Destinations[destination]
		if !ok || resolution.State != destinationStateResolved {
			return 0, false
		}
		delay, ok := resolution.Value.(time.Duration)
		return delay, ok && delay > 0
	}
	delay := action.Delay()
	return delay, delay > 0
}

func projectSignalDeliveryEvent(batch signalDeliveryBatch) (SignalEvent, bool) {
	first := batch.occurrences[0]
	last := batch.occurrences[len(batch.occurrences)-1]
	representative := first.event
	if batch.aggregation == runSignalAggregationLatest {
		representative = last.event
	}
	notification := representative.notification
	origin := notification.origin
	if !origin.valid() {
		return SignalEvent{}, false
	}
	phase := representative.Phase()
	if !phase.valid() {
		return SignalEvent{}, false
	}
	sender := notification.Sender()
	firstOccurrence := first.occurrence
	lastOccurrence := last.occurrence
	if firstOccurrence > uint64(math.MaxInt) || lastOccurrence > uint64(math.MaxInt) {
		return SignalEvent{}, false
	}
	batchSize := len(batch.occurrences)
	event := SignalEvent{
		Signal:          notification.signal,
		Origin:          origin,
		Sender:          sender,
		Phase:           phase,
		ObservedAt:      notification.observedAt,
		FirstObservedAt: first.event.notification.observedAt,
		LastObservedAt:  last.event.notification.observedAt,
		FirstOccurrence: int(firstOccurrence),
		LastOccurrence:  int(lastOccurrence),
		BatchSize:       batchSize,
	}
	return event, true
}

func (s *runSignals) cancelPrimaryFromRuntime(cause error) {
	if s == nil || cause == nil {
		return
	}
	signalCause, ok := cause.(*signalCancellationCauseError) //nolint:errorlint // Exact runtime-owned cancellation.
	if ok {
		event, ok := projectSignalDeliveryEvent(signalCause.Batch)
		if ok {
			cancellation := &SignalCancellation{
				Event: event,
			}
			s.mu.Lock()
			if s.cancellation == nil {
				s.cancellation = cancellation
			}
			s.mu.Unlock()
			s.cancelPrimaryWithCause(cancellation)
			return
		}
	}
	s.cancelPrimaryWithCause(cause)
}

func (s *runSignals) cancelPrimaryWithCause(cause error) {
	s.mu.Lock()
	shouldCancel := s.primaryCancelCause == nil
	if shouldCancel {
		s.primaryCancelCause = cause
	}
	s.mu.Unlock()
	if shouldCancel {
		s.cancelPrimary(cause)
	}
}

func (s *runSignals) prepareExecutionTransition(ctx context.Context, run *runState) (preparedSignalExecution, error) {
	if s == nil {
		panic("cli: invalid Run Signal Execution transition owner")
	}
	if s.runtime == nil {
		panic("cli: invalid Run Signal Execution transition owner")
	}
	if s.watch == nil {
		panic("cli: invalid Run Signal Execution transition owner")
	}
	if err := s.runtime.beginExecutionTransitionGate(ctx); err != nil {
		return preparedSignalExecution{}, err
	}

	bindings := make([]signalEndpointBinding, 0, len(s.plan.endpoints))
	created := make([]*runSignalEndpoint[SignalEvent], 0, len(s.plan.endpoints))
	closeCreated := func() {
		for _, endpoint := range created {
			endpoint.Close()
		}
	}
	for _, endpointID := range s.plan.endpoints {
		record, ok := s.model.SignalEndpoint(endpointID)
		if !ok {
			closeCreated()
			panic("cli: accepted Signal endpoint cannot resolve")
		}
		binding, ok := record.Binding()
		if !ok {
			closeCreated()
			panic("cli: accepted Signal endpoint has no binding")
		}
		configuration, ok := run.configurations.configuration(record.command)
		if !ok || configuration == nil {
			closeCreated()
			panic("cli: accepted Signal endpoint has no execution configuration")
		}
		original, ok := binding.Read(configuration)
		if !ok {
			closeCreated()
			panic("cli: accepted Signal endpoint binding cannot read configuration")
		}
		endpoint, err := openSignalEndpoint[SignalEvent](SignalBacklogCapacity)
		if err != nil {
			closeCreated()
			return preparedSignalExecution{}, err
		}
		receive := endpoint.Receive()
		installed, ok := record.Adapt(receive)
		if !ok {
			endpoint.Close()
			closeCreated()
			panic("cli: accepted Signal endpoint cannot adapt producer")
		}
		created = append(created, endpoint)
		s.endpointProducers[endpointID] = endpoint
		installBinding := func() {
			if !binding.Write(configuration, installed) {
				panic("cli: signal endpoint binding lost typed relationship")
			}
		}
		restoreBinding := func() {
			if !binding.Write(configuration, original) {
				panic("cli: signal endpoint binding lost typed relationship")
			}
		}
		composite := signalEndpointBinding{
			ID:      endpointID,
			Install: installBinding,
			Restore: restoreBinding,
			Close:   endpoint.Close,
		}
		bindings = append(bindings, composite)
	}
	preparation, err := prepareSignalEndpoints(bindings)
	if err != nil {
		closeCreated()
		return preparedSignalExecution{}, err
	}
	activeExecutionPolicies := s.plan.activePolicyIDs(SignalPhaseExecution)
	acceptance, err := acceptSignalAcceptanceSnapshot(SignalPhaseExecution, activeExecutionPolicies)
	if err != nil {
		_ = preparation.Rollback()
		return preparedSignalExecution{}, err
	}
	watched := s.plan.watchByPhase[SignalPhaseExecution]
	_, err = commitSignalExecutionWatch(ctx, s.watch, watched, acceptance, preparation)
	if err != nil {
		return preparedSignalExecution{}, err
	}
	if err := s.runtime.SetEndpoints(preparation); err != nil {
		panic("cli: committed Signal Execution endpoints cannot attach to runtime")
	}
	if err := s.runtime.drainTransitionPhase(ctx, SignalPhaseResolution); err != nil {
		return preparedSignalExecution{}, err
	}
	prepared := preparedSignalExecution{
		state:   s,
		release: s.runtime.commitExecutionTransitionGate,
	}
	return prepared, nil
}

// retainTransitionFailure preserves a settled transition failure even if caller
// cancellation wins admission. Runtime barrier failures already owned by the
// runtime are not recorded a second time.
func (s *runSignals) retainTransitionFailure(ctx context.Context, operation *invocation, err error) {
	if ctx.Err() != nil {
		if redundantCancellationValue(ctx, err) || exactErrorIdentity(err, errSignalWatchClosed) {
			return
		}
	}
	result := s.runtime.Result()
	for _, failure := range slices.Concat(result.ActionFailures, result.RuntimeFailures) {
		if exactBranchContains(failure, err) {
			return
		}
	}
	failure := projectSignalRuntimeFailure(operation, err)
	s.mu.Lock()
	s.phaseFailures = append(s.phaseFailures, failure)
	s.mu.Unlock()
}

func (s *runSignals) beginCleanup(ctx context.Context, operation *invocation) {
	if s == nil || s.runtime == nil {
		return
	}
	s.mu.Lock()
	if s.closed || s.phase == SignalPhaseCleanup || s.cleanupStarted {
		s.mu.Unlock()
		return
	}
	s.cleanupStarted = true
	s.mu.Unlock()

	if ctx.Err() != nil {
		return
	}
	result := s.runtime.Result()
	if result.HasTerminalOutcome {
		return
	}
	if len(result.ActionFailures) != 0 {
		return
	}
	if len(result.RuntimeFailures) != 0 {
		return
	}

	cleanupPolicyIDs := s.plan.activePolicyIDs(SignalPhaseCleanup)
	acceptance, err := acceptSignalAcceptanceSnapshot(SignalPhaseCleanup, cleanupPolicyIDs)
	if err == nil {
		cleanupWatch := s.plan.watchByPhase[SignalPhaseCleanup]
		_, err = s.watch.Transition(ctx, cleanupWatch, acceptance)
	}
	if err != nil {
		if exactErrorIdentity(err, errSignalWatchClosed) {
			return
		}
		if ctx.Err() != nil && redundantCancellationValue(ctx, err) {
			return
		}
	}
	// Settle the diagnostic shape before retaining or publishing the phase
	// failure. The exact projected compound is the cancellation cause and
	// the final settlement branch, not two independently built aggregates.
	if err != nil {
		err = projectSignalRuntimeFailure(operation, err)
	}
	s.mu.Lock()
	if err != nil {
		s.phaseFailures = append(s.phaseFailures, err)
	} else {
		s.phase = SignalPhaseCleanup
	}
	s.mu.Unlock()
	if err != nil {
		// Fail synchronously cancels primary execution through state callbacks.
		// Never invoke it while state.mu is held.
		s.runtime.Fail(err)
	}
}

func (s *runSignals) executionContext(primaryCtx context.Context) context.Context {
	return context.WithValue(primaryCtx, signalDeferralContextKey{}, s)
}

func deferSignals(ctx context.Context) func() {
	state, ok := ctx.Value(signalDeferralContextKey{}).(*runSignals)
	if !ok {
		panic("cli: DeferSignalActions requires an active Run Execution/Cleanup context")
	}
	if state == nil {
		panic("cli: DeferSignalActions requires an active Run Execution/Cleanup context")
	}
	if state.runtime == nil {
		panic("cli: DeferSignalActions requires an active Run Execution/Cleanup context")
	}
	state.mu.Lock()
	phase := state.phase
	closed := state.closed
	state.mu.Unlock()
	if closed {
		panic("cli: DeferSignalActions requires an active Run Execution/Cleanup context")
	}
	if phase != SignalPhaseExecution && phase != SignalPhaseCleanup {
		panic("cli: DeferSignalActions requires an active Run Execution/Cleanup context")
	}
	return state.runtime.Defer()
}

// closeIfUnsettled guarantees that an acquired signal runtime is torn down
// when ordinary Go panic unwinding skips the returned-error settlement path.
// It does not convert or recover a panic, nor project cleanup into an error.
func (s *runSignals) closeIfUnsettled(ctx context.Context) {
	if s == nil || s.runtime == nil {
		return
	}
	s.mu.Lock()
	closeNeeded := !s.closed
	s.closed = true
	s.mu.Unlock()
	if closeNeeded {
		_, _ = s.runtime.Shutdown(ctx, nil)
	}
}

func (s *runSignals) settle(ctx context.Context, operation *invocation, primary error) runFailures {
	set := runFailures{
		primary: primary,
	}
	if s == nil || s.runtime == nil {
		return set
	}
	s.mu.Lock()
	s.closed = true
	s.mu.Unlock()
	result, cleanupErr := s.runtime.Shutdown(ctx, primary)
	for _, failure := range result.ActionFailures {
		projected := projectSignalActionFailure(operation, s.model, s.plan.base, failure)
		set.signalActionFailures = append(set.signalActionFailures, projected)
	}
	for _, failure := range result.RuntimeFailures {
		projected := projectSignalRuntimeFailure(operation, failure)
		set.signalRuntimeFailures = append(set.signalRuntimeFailures, projected)
	}
	s.mu.Lock()
	phaseFailures := append([]error(nil), s.phaseFailures...)
	cancellation := s.cancellation
	cancelCause := s.primaryCancelCause
	s.mu.Unlock()
	set.signalRuntimeFailures = append(set.signalRuntimeFailures, phaseFailures...)
	if cleanupErr != nil {
		projected := projectSignalRuntimeFailure(operation, cleanupErr)
		set.lifecycleCleanupFailures = append(set.lifecycleCleanupFailures, projected)
	}
	if result.HasTerminalOutcome {
		set.terminal = s.terminalError(result.TerminalOutcome)
	}
	if cancellation != nil {
		set.signalActionFailures = append(set.signalActionFailures, cancellation)
	}
	if cancelCause != nil {
		// Preserve the failure-population boundaries used by the bounded containment proof.
		actionFailures := errors.Join(set.signalActionFailures...)
		runtimeFailures := errors.Join(set.signalRuntimeFailures...)
		preserved := errors.Join(set.terminal, actionFailures, runtimeFailures)
		set.primary = suppressConsequentialCancellation(set.primary, cancelCause, preserved)
	}
	return set
}

func (s *runSignals) terminalError(terminal signalTerminalOutcome) error {
	for _, policy := range s.plan.base.policies {
		if policy.record.meta.id != terminal.PolicyID {
			continue
		}
		if terminal.ActionIndex < 0 {
			continue
		}
		actions := policy.definition.actions
		if terminal.ActionIndex >= len(actions) {
			panic("cli: terminal Signal action index exceeds accepted policy")
		}
		action := actions[terminal.ActionIndex]
		switch terminal.Kind {
		case signalDispatchActionAbort:
			code := action.ExitCode()
			failure := abortError{
				code: code,
			}
			return failure
		case signalDispatchActionReraise:
			event, ok := projectSignalDeliveryEvent(terminal.Batch)
			if !ok {
				panic("cli: terminal Signal batch cannot project an event")
			}
			failure := TerminatedBy(event.Signal)
			return failure
		case signalDispatchActionInvalid, signalDispatchActionCallback, signalDispatchActionCancel:
		}
	}
	panic("cli: terminal Signal outcome does not match an accepted action")
}

// signalIntegrationCause preserves a settled signal integration cause without
// admitting nested application policy into invocation exit selection.
func signalIntegrationCause(code DiagnosticCode, cause error) error {
	if cause == nil {
		return nil
	}
	failure := &integrationFailureError{
		message: "commandment: " + string(code),
		err:     cause,
	}
	return failure
}

func signalRunAdmissionFailure(operation *invocation, code DiagnosticCode, cause error) error {
	payload := operation.analysis.diagnosticPayload(operation, false)
	payload.Diagnostics = []diagnostic{{
		Code: string(code),
	}}
	integrationCause := signalIntegrationCause(code, cause)
	return retainDiagnosticFailure(payload, integrationCause)
}

func projectSignalActionFailure(operation *invocation, model *model, plan signalPlan, failure error) error {
	actionFailure, ok := failure.(*signalDispatchActionFailureError) //nolint:errorlint // Exact dispatch-owned failure.
	if !ok {
		return signalRunAdmissionFailure(operation, DiagnosticSignalActionFailure, failure)
	}
	for _, policy := range plan.policies {
		if policy.record.meta.id != actionFailure.PolicyID {
			continue
		}
		actions := policy.definition.actions
		if actionFailure.Index < 0 || actionFailure.Index >= len(actions) {
			break
		}
		action := actions[actionFailure.Index]
		publicAction, err := projectSignalAction(action, model.destinationSensitive)
		if err != nil {
			break
		}
		event, ok := projectSignalDeliveryEvent(actionFailure.Batch)
		if !ok {
			break
		}
		if endpointOverflow, ok := actionFailure.Err.(*signalEndpointOverflowError); ok { //nolint:errorlint // Exact endpoint owner.
			endpointID, present := action.Endpoint()
			if !present {
				break
			}
			payload := operation.analysis.diagnosticPayload(operation, false)
			signalAction := buildDiagnosticSignalActionFailure(actionFailure.PolicyID, actionFailure.Index, action, publicAction, event)
			overflow := &diagnosticSignalOverflowFailure{
				Boundary:   diagnosticSignalOverflowEndpoint,
				EndpointID: endpointID,
				Capacity:   endpointOverflow.Capacity,
				Buffered:   endpointOverflow.Buffered,
			}
			payload.Diagnostics = []diagnostic{
				{
					Code:           string(DiagnosticSignalOverflow),
					SignalAction:   signalAction,
					SignalOverflow: overflow,
				},
			}
			return retainDiagnosticFailure(payload, actionFailure)
		}
		payload := operation.analysis.diagnosticPayload(operation, false)
		signalAction := buildDiagnosticSignalActionFailure(actionFailure.PolicyID, actionFailure.Index, action, publicAction, event)
		payload.Diagnostics = []diagnostic{
			{
				Code:         string(DiagnosticSignalActionFailure),
				SignalAction: signalAction,
			},
		}
		return retainDiagnosticFailure(payload, actionFailure)
	}
	return signalRunAdmissionFailure(operation, DiagnosticSignalActionFailure, failure)
}

// discoverSignalSourceOverflow classifies a source failure using the separately
// bounded structural evidence contract. The first valid carrier in the fair
// schedule wins. Exhaustion retains the original cause as source failure.
func discoverSignalSourceOverflow(failure error) *SignalSourceOverflowError {
	const maximumOverflowEvidenceOccurrences = 1 << 16
	var overflow *SignalSourceOverflowError
	visit := func(current error, _ int) errorVisit {
		candidate, ok := current.(*SignalSourceOverflowError) //nolint:errorlint // Exact structural evidence.
		if !ok {
			return errorVisitDescend
		}
		if !validSignalSourceOverflow(candidate) {
			return errorVisitDescend
		}
		overflow = candidate
		return errorVisitStop
	}
	walkErrorBranches(failure, maximumOverflowEvidenceOccurrences, errorTraversalProof, visit)
	return overflow
}

// signalSourceFailureError retains classification at the callback owner. Its
// exact identity is also the integration policy boundary.
type signalSourceFailureError struct {
	cause       error
	overflow    SignalSourceOverflowError
	hasOverflow bool
}

func (f *signalSourceFailureError) Error() string {
	if f.hasOverflow {
		return "commandment: " + string(DiagnosticSignalOverflow)
	}
	return "commandment: " + string(DiagnosticSignalSourceFailure)
}

func (f *signalSourceFailureError) Unwrap() error { return f.cause }

func ownSignalSourceFailure(cause error) error {
	if cause == nil {
		return nil
	}
	failure := &signalSourceFailureError{
		cause: cause,
	}
	if overflow := discoverSignalSourceOverflow(cause); overflow != nil {
		failure.overflow = *overflow
		failure.hasOverflow = true
	}
	return failure
}

func projectSignalSourceFailure(operation *invocation, failure error) error {
	// Only framework-owned source aggregates are flattened. Application
	// aggregates remain intact inside the source carrier.
	if aggregate, ok := failure.(*orderedError); ok { //nolint:errorlint // Exact owner.
		projected := make([]error, len(aggregate.errors))
		for i, branch := range aggregate.errors {
			projected[i] = projectSignalSourceFailure(operation, branch)
		}
		return joinOrdered(projected...)
	}
	if source, ok := failure.(*signalSourceFailureError); ok { //nolint:errorlint // Exact owner.
		payload := operation.analysis.diagnosticPayload(operation, false)
		d := diagnostic{
			Code: string(DiagnosticSignalSourceFailure),
		}
		if source.hasOverflow {
			d.Code = string(DiagnosticSignalOverflow)
			d.SignalOverflow = &diagnosticSignalOverflowFailure{
				Boundary: diagnosticSignalOverflowSource,
				Capacity: source.overflow.Capacity,
				Buffered: source.overflow.Buffered,
			}
		}
		payload.Diagnostics = []diagnostic{d}
		return retainDiagnosticFailure(payload, source)
	}
	// Framework-owned admission/protocol failures have no source callback
	// payload. Never infer source pressure from an unrelated runtime cause.
	return signalRunAdmissionFailure(operation, DiagnosticSignalSourceFailure, failure)
}

func projectSignalRuntimeFailure(operation *invocation, failure error) error {
	if overflow, ok := failure.(*signalRoutingOverflowError); ok { //nolint:errorlint // Exact runtime-owned routing overflow.
		payload := operation.analysis.diagnosticPayload(operation, false)
		payload.Diagnostics = []diagnostic{{
			Code: string(DiagnosticSignalOverflow),
			SignalOverflow: &diagnosticSignalOverflowFailure{
				Boundary: diagnosticSignalOverflowRouting,
				Capacity: overflow.Capacity,
				Buffered: overflow.Buffered,
			},
		}}
		return retainDiagnosticFailure(payload, overflow)
	}
	return projectSignalSourceFailure(operation, failure)
}

func buildDiagnosticSignalActionFailure(policyID SignalPolicyID, index int, input signalActionDefinition, publicAction SignalAction, event SignalEvent) *diagnosticSignalActionFailure {
	var kind diagnosticSignalActionKind
	switch input.Kind() {
	case signalActionKindIgnore:
		kind = diagnosticSignalActionIgnore
	case signalActionKindCancel:
		kind = diagnosticSignalActionCancel
	case signalActionKindHandle:
		kind = diagnosticSignalActionHandle
	case signalActionKindForward:
		kind = diagnosticSignalActionForward
	case signalActionKindSend:
		kind = diagnosticSignalActionSend
	case signalActionKindAbort:
		kind = diagnosticSignalActionAbort
	case signalActionKindReraise:
		kind = diagnosticSignalActionReraise
	case signalActionKindEmit:
		kind = diagnosticSignalActionEmit
	case signalActionKindUnknown:
	}
	endpoint, _ := input.Endpoint()
	signalValue, _ := input.SignalValue()
	delayValue, _ := input.DelayValue()
	name := input.Name()
	signal := input.Signal()
	delayed := input.Delayed()
	delay := input.Delay()
	exitCode := input.ExitCode()
	diagnosticEvent := buildDiagnosticSignalEvent(event)
	action := diagnosticSignalAction{
		Kind:           kind,
		Name:           name,
		EndpointID:     endpoint,
		Signal:         signal,
		SignalValue:    signalValue,
		SignalRedacted: publicAction.SignalRedacted,
		Delayed:        delayed,
		Delay:          delay,
		DelayValue:     delayValue,
		DelayRedacted:  publicAction.DelayRedacted,
		ExitCode:       exitCode,
		Sensitive:      input.sensitive,
	}
	failure := &diagnosticSignalActionFailure{
		PolicyID: policyID,
		Index:    index,
		Action:   action,
		Event:    diagnosticEvent,
		Phase:    event.Phase,
	}

	return failure
}

func buildDiagnosticSignalEvent(input SignalEvent) diagnosticSignalEvent {
	var sender *SignalSender
	if input.Sender != nil {
		sender = &SignalSender{
			ProcessID: input.Sender.ProcessID,
			UserID:    input.Sender.UserID,
			Code:      input.Sender.Code,
		}
	}
	event := diagnosticSignalEvent{
		Signal:          input.Signal,
		Origin:          input.Origin,
		Sender:          sender,
		Phase:           input.Phase,
		ObservedAt:      input.ObservedAt,
		FirstObservedAt: input.FirstObservedAt,
		LastObservedAt:  input.LastObservedAt,
		FirstOccurrence: input.FirstOccurrence,
		LastOccurrence:  input.LastOccurrence,
		BatchSize:       input.BatchSize,
	}

	return event
}

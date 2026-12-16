package cli

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"sync"
)

type signalAcceptanceSnapshot struct {
	phase    SignalPhase
	policies []SignalPolicyID
}

func acceptSignalAcceptanceSnapshot(phase SignalPhase, policies []SignalPolicyID) (signalAcceptanceSnapshot, error) {
	if !phase.valid() {
		return signalAcceptanceSnapshot{}, errInvalidSignalAcceptanceSnapshot
	}
	copied := append([]SignalPolicyID(nil), policies...)
	seen := make(map[SignalPolicyID]struct{}, len(copied))
	for _, policy := range copied {
		if !policy.present() {
			return signalAcceptanceSnapshot{}, errInvalidSignalAcceptanceSnapshot
		}
		if _, duplicate := seen[policy]; duplicate {
			return signalAcceptanceSnapshot{}, errInvalidSignalAcceptanceSnapshot
		}
		seen[policy] = struct{}{}
	}
	snapshot := signalAcceptanceSnapshot{
		phase:    phase,
		policies: copied,
	}
	return snapshot, nil
}

func (s signalAcceptanceSnapshot) Valid() bool { return s.phase.valid() }

type signalWatchEventKind uint8

const (
	signalWatchEventInvalid signalWatchEventKind = iota
	signalWatchEventNotification
	signalWatchEventFailure
)

// A watch event is a validated, disjoint notification or source failure.
// The tag is private and only the accepting constructors create live events;
// inactive fields are checked so malformed package-local values cannot pass
// an acceptance boundary.
type signalWatchEvent struct {
	kind         signalWatchEventKind
	revision     SignalWatchRevision
	notification signalNotification
	err          error
}

func acceptSignalWatchNotification(revision SignalWatchRevision, notification signalNotification) (signalWatchEvent, error) {
	if !revision.valid() {
		return signalWatchEvent{}, errInvalidSignalWatchEvent
	}
	if !notification.Valid() {
		return signalWatchEvent{}, errInvalidSignalWatchEvent
	}
	event := signalWatchEvent{
		kind:         signalWatchEventNotification,
		revision:     revision,
		notification: notification,
	}
	return event, nil
}

func acceptSignalWatchFailure(err error) (signalWatchEvent, error) {
	if err == nil {
		return signalWatchEvent{}, errInvalidSignalWatchEvent
	}
	event := signalWatchEvent{
		kind: signalWatchEventFailure,
		err:  err,
	}
	return event, nil
}

func (e signalWatchEvent) Valid() bool {
	switch e.kind {
	case signalWatchEventNotification:
		return e.revision.valid() && e.notification.Valid() && e.err == nil
	case signalWatchEventFailure:
		return !e.revision.valid() && e.notification == (signalNotification{}) && e.err != nil
	default:
		return false
	}
}

func (e signalWatchEvent) Revision() SignalWatchRevision {
	if e.kind == signalWatchEventNotification {
		return e.revision
	}
	return 0
}

func (e signalWatchEvent) Notification() signalNotification {
	if e.kind == signalWatchEventNotification {
		return e.notification
	}
	return signalNotification{}
}

func (e signalWatchEvent) Err() error {
	if e.kind == signalWatchEventFailure {
		return e.err
	}
	return nil
}

var (
	errSignalIntakeInvalidCapacity = errors.New("signal intake capacity must be positive")
	errSignalIntakeNilWatch        = errors.New("signal intake requires a signal watch")
	errSignalIntakeTerminal        = errors.New("signal intake is terminal")
	errSignalWatchSource           = errors.New("signal watch source failure")
)

// runSignalWatchSourceError reports a source event that cannot belong to the
// authoritative accepted stream for the current watch state.
type runSignalWatchSourceError struct {
	Reason   string
	Revision SignalWatchRevision
}

func (e *runSignalWatchSourceError) Error() string {
	if e == nil {
		return errSignalWatchSource.Error()
	}
	if e.Revision.valid() {
		return fmt.Sprintf("%s: %s (revision %d)", errSignalWatchSource, e.Reason, e.Revision)
	}
	return fmt.Sprintf("%s: %s", errSignalWatchSource, e.Reason)
}

func (e *runSignalWatchSourceError) Unwrap() error { return errSignalWatchSource }

// signalRoutingOverflowError reports exhaustion of the frontend-owned intake
// boundary. It does not describe source-owned or application-endpoint pressure.
type signalRoutingOverflowError struct {
	Capacity int
	Buffered int
}

func (e *signalRoutingOverflowError) Error() string {
	if e == nil {
		return "signal routing overflow"
	}
	return fmt.Sprintf("signal routing overflow: capacity %d, buffered %d", e.Capacity, e.Buffered)
}

// signalRoutingSnapshot is the exact action-admission routing state observed
// at the source/frontend acceptance boundary for one notification.
type signalRoutingSnapshot struct {
	Blocked            bool
	Generation         uint64
	Deferred           bool
	TransitionDeferred bool
}

// signalAcceptedNotification is one source notification admitted to the
// canonical operation stream together with the exact watch acceptance state
// and routing snapshot that governed source acceptance.
type signalAcceptedNotification struct {
	sequence     uint64
	notification signalNotification
	watch        signalWatchState
	routing      signalRoutingSnapshot
}

type signalIntakeEntry struct {
	accepted          signalAcceptedNotification
	revision          SignalWatchRevision
	transitionSettled <-chan struct{}
}

func (a signalAcceptedNotification) Phase() SignalPhase {
	if !a.watch.Valid() {
		return SignalPhaseUnknown
	}
	return a.watch.acceptance.phase
}

func (a signalAcceptedNotification) DispatchBlocked() (bool, uint64) {
	return a.routing.Blocked, a.routing.Generation
}

// signalIntake owns the bounded frontend acceptance queue between the source
// event stream and serialized routing/action execution. It never blocks source
// failure observation on notification backlog availability.
type signalIntake struct {
	mu sync.Mutex

	watch    *signalWatch
	capacity int
	queue    []signalIntakeEntry

	nextSequence   uint64
	lastRevision   SignalWatchRevision
	terminal       error
	failures       []error
	sourceTerminal bool
}

func prepareSignalIntake(watch *signalWatch, capacity int) (*signalIntake, error) {
	if watch == nil {
		return nil, errSignalIntakeNilWatch
	}
	if capacity <= 0 {
		return nil, errSignalIntakeInvalidCapacity
	}
	result := &signalIntake{
		watch:        watch,
		capacity:     capacity,
		nextSequence: 1,
	}
	return result, nil
}

// accept admits one watch event with the exact acceptance-time
// routing snapshot, including whether dispatch-only dynamic deferral was active.
func (i *signalIntake) accept(event signalWatchEvent, routing signalRoutingSnapshot) error {
	if i == nil {
		return errSignalIntakeTerminal
	}

	i.mu.Lock()
	defer i.mu.Unlock()

	if !event.Valid() {
		failure := &runSignalWatchSourceError{
			Reason: "invalid source event",
		}
		return i.failLocked(failure)
	}

	if event.kind == signalWatchEventFailure {
		// Independent live sources can settle terminal failures concurrently.
		// The first failure closes notification admission, not failure custody.
		i.sourceTerminal = true
		cause := event.Err()
		return i.sourceFailureLocked(cause)
	}
	if i.sourceTerminal {
		failure := &runSignalWatchSourceError{
			Reason: "watch event followed terminal source failure",
		}
		return i.failLocked(failure)
	}
	if i.terminal != nil {
		return errors.Join(errSignalIntakeTerminal, i.terminal)
	}

	switch event.kind {
	case signalWatchEventNotification:
		return i.acceptNotificationLocked(event, routing)
	default:
		failure := &runSignalWatchSourceError{
			Reason: "unknown watch event kind",
		}
		return i.failLocked(failure)
	}
}

func (i *signalIntake) acceptNotificationLocked(event signalWatchEvent, routing signalRoutingSnapshot) error {
	revision := event.Revision()
	if i.lastRevision.valid() && revision < i.lastRevision {
		failure := &runSignalWatchSourceError{
			Reason:   "notification revision decreased",
			Revision: revision,
		}
		return i.failLocked(failure)
	}

	watch, published, transitionSettled := i.watch.lookupRevision(revision)
	if !published && transitionSettled == nil {
		failure := &runSignalWatchSourceError{
			Reason:   "notification references an unestablished watch revision",
			Revision: revision,
		}
		return i.failLocked(failure)
	}

	if len(i.queue) >= i.capacity {
		failure := &signalRoutingOverflowError{
			Capacity: i.capacity,
			Buffered: len(i.queue),
		}
		return i.failLocked(failure)
	}
	if i.nextSequence == 0 {
		failure := &runSignalWatchSourceError{
			Reason: "accepted notification sequence exhausted",
		}
		return i.failLocked(failure)
	}

	notification := event.Notification()
	entry := signalIntakeEntry{
		accepted: signalAcceptedNotification{
			sequence:     i.nextSequence,
			notification: notification,
			watch:        watch,
			routing:      routing,
		},
		revision:          revision,
		transitionSettled: transitionSettled,
	}
	i.queue = append(i.queue, entry)
	i.nextSequence++
	i.lastRevision = revision
	return nil
}

func (i *signalIntake) failLocked(err error) error {
	if err == nil {
		err = errSignalWatchSource
	}
	if i.terminal == nil {
		i.terminal = err
	}
	i.failures = append(i.failures, err)
	return err
}

func (i *signalIntake) sourceFailureLocked(err error) error {
	if err == nil {
		err = errSignalWatchSource
	}
	establishedTerminal := i.terminal == nil
	if establishedTerminal {
		i.terminal = err
	}
	i.failures = append(i.failures, err)
	if establishedTerminal {
		return err
	}
	return errors.Join(i.terminal, err)
}

// Next removes the oldest accepted notification. A notification from the exact
// transition currently being established waits here, after source intake, until
// that transition either publishes its watch state or is rejected.
func (i *signalIntake) Next() (signalAcceptedNotification, bool) {
	if i == nil {
		return signalAcceptedNotification{}, false
	}

	for {
		i.mu.Lock()
		if len(i.queue) == 0 {
			i.mu.Unlock()
			return signalAcceptedNotification{}, false
		}

		entry := i.queue[0]
		if entry.transitionSettled == nil {
			i.queue = slices.Delete(i.queue, 0, 1)
			i.mu.Unlock()
			return entry.accepted, true
		}

		sequence := entry.accepted.sequence
		revision := entry.revision
		transitionSettled := entry.transitionSettled
		i.mu.Unlock()

		<-transitionSettled

		i.mu.Lock()
		if len(i.queue) == 0 || i.queue[0].accepted.sequence != sequence {
			i.mu.Unlock()
			continue
		}
		watch, ok := i.watch.StateAt(revision)
		if !ok {
			failure := &runSignalWatchSourceError{
				Reason:   "notification references an unestablished watch revision",
				Revision: revision,
			}
			_ = i.failLocked(failure)
			i.queue = nil
			i.mu.Unlock()
			return signalAcceptedNotification{}, false
		}
		i.queue[0].accepted.watch = watch
		i.queue[0].transitionSettled = nil
		i.mu.Unlock()
	}
}

func (i *signalIntake) acceptedThrough() uint64 {
	if i == nil {
		return 0
	}
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.nextSequence == 0 {
		return ^uint64(0)
	}
	return i.nextSequence - 1
}

func (i *signalIntake) pendingThrough(sequence uint64) int {
	if i == nil || sequence == 0 {
		return 0
	}
	i.mu.Lock()
	defer i.mu.Unlock()
	var pending int
	for _, entry := range i.queue {
		if entry.accepted.sequence <= sequence {
			pending++
		}
	}
	return pending
}

func (i *signalIntake) pendingPhase(phase SignalPhase) int {
	if i == nil || !phase.valid() {
		return 0
	}
	i.mu.Lock()
	defer i.mu.Unlock()
	var pending int
	for _, entry := range i.queue {
		watch := entry.accepted.watch
		if !watch.Valid() {
			resolved, ok := i.watch.StateAt(entry.revision)
			if !ok {
				// An in-flight transition has not published this revision yet. Keep
				// the drain conservative until the transition settles.
				pending++
				continue
			}
			watch = resolved
		}
		if watch.acceptance.phase == phase {
			pending++
		}
	}
	return pending
}

func (i *signalIntake) Pending() int {
	if i == nil {
		return 0
	}
	i.mu.Lock()
	defer i.mu.Unlock()
	return len(i.queue)
}

func (i *signalIntake) Terminal() error {
	if i == nil {
		return errSignalIntakeTerminal
	}
	i.mu.Lock()
	defer i.mu.Unlock()
	return i.terminal
}

// Failures returns the ordered independent intake/source failures observed so
// far. The first entry that established terminal state remains Terminal().
func (i *signalIntake) Failures() []error {
	if i == nil {
		return nil
	}
	i.mu.Lock()
	defer i.mu.Unlock()
	return append([]error(nil), i.failures...)
}

var (
	errSignalWatchClosed            = errors.New("signal watch is closed")
	errSignalWatchNilSubscription   = errors.New("signal source returned a nil subscription")
	errSignalWatchRevisionExhausted = errors.New("signal watch revision exhausted")
)

// signalWatchState is an immutable snapshot of the watched-signal state that is
// authoritative at the frontend/source acceptance boundary.
type signalWatchState struct {
	revision   SignalWatchRevision
	signals    []Signal
	acceptance signalAcceptanceSnapshot
}

func snapshotSignalWatchState(revision SignalWatchRevision, signals []Signal, acceptance signalAcceptanceSnapshot) signalWatchState {
	clonedSignals := cloneSignals(signals)
	state := signalWatchState{
		revision:   revision,
		signals:    clonedSignals,
		acceptance: acceptance,
	}

	return state
}

func (s signalWatchState) Valid() bool {
	return s.revision.valid() && s.acceptance.Valid()
}

// signalWatchSubscribe establishes the one invocation-scoped subscription.
// The concrete subscription already owns source adaptation and shutdown;
// a second protocol interface would have no independent implementation.
type signalWatchSubscribe func(context.Context, SignalWatchRevision, []Signal) (*signalWatchSourceSubscription, error)

// signalWatchTransition tracks one in-flight watched-set transition for the
// invocation-scoped signal watch.
type signalWatchTransition struct {
	revision SignalWatchRevision
	settled  chan struct{}
}

type signalWatch struct {
	// mu protects published watch state and close bookkeeping only. Host calls
	// must never run while mu is held: shutdown must remain able to mark the
	// watch closed and cancel an in-flight transition independently.
	mu sync.Mutex

	// transitionMu serializes SetWatch proposals without coupling host progress
	// to state/close progress. At most one transition can be in the host at once.
	transitionMu sync.Mutex

	subscription     *signalWatchSourceSubscription
	state            signalWatchState
	states           map[SignalWatchRevision]signalWatchState
	nextRevision     SignalWatchRevision
	activeTransition *signalWatchTransition

	closed                 bool
	activeTransitionCancel context.CancelFunc
	closeOnce              sync.Once
	closeErr               error
}

// prepareSignalWatch establishes the initial watch under revision one.
// An empty watched set is valid because later semantic phase transitions may
// activate a nonempty watch while retaining the same invocation subscription.
// The caller must validate effective source/host requirements first.
func prepareSignalWatch(ctx context.Context, initial []Signal, acceptance signalAcceptanceSnapshot, subscribe signalWatchSubscribe) (*signalWatch, error) {
	if subscribe == nil {
		return nil, errSignalWatchNilSubscription
	}
	if !acceptance.Valid() {
		return nil, errInvalidSignalAcceptanceSnapshot
	}

	const initialRevision SignalWatchRevision = 1
	watched := cloneSignals(initial)
	subscriptionWatch := cloneSignals(watched)
	subscription, err := subscribe(ctx, initialRevision, subscriptionWatch)
	if err != nil {
		return nil, err
	}
	if subscription == nil {
		return nil, errSignalWatchNilSubscription
	}

	initialState := signalWatchState{
		revision:   initialRevision,
		signals:    watched,
		acceptance: acceptance,
	}
	result := &signalWatch{
		subscription: subscription,
		state:        initialState,
		states: map[SignalWatchRevision]signalWatchState{
			initialRevision: initialState,
		},
		nextRevision: initialRevision + 1,
	}
	return result, nil
}

// State returns a detached snapshot of the last successfully established watch.
func (w *signalWatch) State() signalWatchState {
	if w == nil {
		return signalWatchState{}
	}

	w.mu.Lock()
	defer w.mu.Unlock()
	return snapshotSignalWatchState(w.state.revision, w.state.signals, w.state.acceptance)
}

// StateAt returns the detached watch state for one successfully established
// revision. Failed proposal revisions are absent. Established revisions remain
// available through shutdown so delayed accepted notifications can retain their
// original source-acceptance identity.
func (w *signalWatch) StateAt(revision SignalWatchRevision) (signalWatchState, bool) {
	state, ok, _ := w.lookupRevision(revision)
	return state, ok
}

func (w *signalWatch) lookupRevision(revision SignalWatchRevision) (signalWatchState, bool, <-chan struct{}) {
	if w == nil || !revision.valid() {
		return signalWatchState{}, false, nil
	}

	w.mu.Lock()
	defer w.mu.Unlock()
	state, ok := w.states[revision]
	if ok {
		return snapshotSignalWatchState(state.revision, state.signals, state.acceptance), true, nil
	}
	if w.activeTransition != nil && w.activeTransition.revision == revision {
		return signalWatchState{}, false, w.activeTransition.settled
	}
	return signalWatchState{}, false, nil
}

// Transition requests one new watch revision. A failed transition does not
// change the authoritative state. Proposal revisions are never reused.
func (w *signalWatch) Transition(ctx context.Context, watched []Signal, acceptance signalAcceptanceSnapshot) (signalWatchState, error) {
	if w == nil {
		return signalWatchState{}, errSignalWatchClosed
	}

	if !acceptance.Valid() {
		return signalWatchState{}, errInvalidSignalAcceptanceSnapshot
	}

	w.transitionMu.Lock()
	defer w.transitionMu.Unlock()

	w.mu.Lock()
	if w.closed {
		w.mu.Unlock()
		return signalWatchState{}, errSignalWatchClosed
	}
	if w.nextRevision == 0 {
		w.mu.Unlock()
		return signalWatchState{}, errSignalWatchRevisionExhausted
	}

	proposalRevision := w.nextRevision
	if proposalRevision == SignalWatchRevision(math.MaxUint64) {
		w.nextRevision = 0
	} else {
		w.nextRevision++
	}
	proposal := cloneSignals(watched)
	subscription := w.subscription
	transitionCtx, transitionCancel := context.WithCancel(ctx)
	activeTransition := &signalWatchTransition{
		revision: proposalRevision,
		settled:  make(chan struct{}),
	}
	w.activeTransition = activeTransition
	w.activeTransitionCancel = transitionCancel
	w.mu.Unlock()

	// SetWatch is host-owned and may block until its context is canceled. Never
	// hold watch.mu here: Close must be able to cancel this exact call.
	setWatchSignals := cloneSignals(proposal)
	err := subscription.SetWatch(transitionCtx, proposalRevision, setWatchSignals)
	transitionCancel()

	w.mu.Lock()
	w.activeTransitionCancel = nil
	authoritative := snapshotSignalWatchState(w.state.revision, w.state.signals, w.state.acceptance)
	if !w.closed && err == nil {
		w.state = signalWatchState{
			revision:   proposalRevision,
			signals:    proposal,
			acceptance: acceptance,
		}
		w.states[proposalRevision] = w.state
		authoritative = snapshotSignalWatchState(w.state.revision, w.state.signals, w.state.acceptance)
	}
	w.activeTransition = nil
	close(activeTransition.settled)
	closed := w.closed
	w.mu.Unlock()

	if closed {
		// Close prevents publication, not observation of an independent
		// failure already returned by the host transition.
		if err != nil && !redundantCancellationValue(transitionCtx, err) && !exactErrorIdentity(err, errSignalWatchClosed) {
			return authoritative, err
		}
		return authoritative, errSignalWatchClosed
	}
	if err != nil {
		return authoritative, err
	}
	return authoritative, nil
}

// ReadEvents drains the canonical source stream until the owned subscription
// closes. The callback must return promptly; it is invoked in source order.
// Runtime shutdown may call Close concurrently, which closes the underlying
// source before this method returns.
func (w *signalWatch) ReadEvents(accept func(signalWatchEvent)) {
	if w == nil || accept == nil {
		return
	}

	w.mu.Lock()
	subscription := w.subscription
	w.mu.Unlock()
	if subscription == nil {
		return
	}
	subscription.ReadEvents(accept)
}

// settledSourceFailures is available after Close joins all source readers.
// These failures belong to source settlement, not lifecycle cleanup.
func (w *signalWatch) settledSourceFailures() []error {
	return append([]error(nil), w.subscription.lateFailures...)
}

// Close shuts down the owned subscription exactly once. Concurrent or repeated
// calls observe the same underlying close result.
func (w *signalWatch) Close() error {
	if w == nil {
		return nil
	}

	w.mu.Lock()
	w.closed = true
	transitionCancel := w.activeTransitionCancel
	subscription := w.subscription
	w.mu.Unlock()

	// Cancellation is deliberately reachable without transitionMu. A pending
	// host SetWatch must never prevent shutdown from delivering its cancellation.
	if transitionCancel != nil {
		transitionCancel()
	}
	w.closeOnce.Do(func() {
		err := subscription.Close()
		w.mu.Lock()
		w.closeErr = err
		w.mu.Unlock()
	})

	w.mu.Lock()
	defer w.mu.Unlock()
	return w.closeErr
}

func cloneSignals(signals []Signal) []Signal {
	return append([]Signal(nil), signals...)
}

type signalWatchSourceSubscription struct {
	afterDone func(func()) func() bool
	cancel    context.CancelFunc

	mu           sync.Mutex
	transitionMu sync.Mutex     // Host transitions are serialized, never run under mu.
	inflight     sync.WaitGroup // Every admitted transition, including external establishment.
	lateFailures []error        // Terminal reader results not published before cancellation.
	sources      []compiledSignalSource
	watch        map[Signal]struct{}
	revision     SignalWatchRevision
	active       map[uint64]*signalSourceActivation
	closing      []*signalSourceActivation // Rollback-owned releases joined but not republished by Close.
	events       chan signalWatchEvent
	wg           sync.WaitGroup
	closed       bool
	closeOnce    sync.Once
	closeErr     error
}

// Accepted activations own one mutually exclusive stream protocol and its
// cancellation/drain lifetime; a source cannot be both ordinary and advanced.
type signalSourceActivationPayload interface {
	read(ctx context.Context, subscription *signalWatchSourceSubscription, closed <-chan struct{}) error
	close() error
}

type (
	ordinarySignalSourceActivation struct{ stream erasedOrdinarySignalStream }
	advancedSignalSourceActivation struct {
		subscription erasedAdvancedSignalSubscription
	}
)

func (v ordinarySignalSourceActivation) read(ctx context.Context, subscription *signalWatchSourceSubscription, _ <-chan struct{}) error {
	return subscription.readOrdinary(ctx, v.stream.receive)
}

func (v advancedSignalSourceActivation) read(ctx context.Context, subscription *signalWatchSourceSubscription, closed <-chan struct{}) error {
	return subscription.readAdvanced(ctx, v.subscription.next, closed)
}

func (v ordinarySignalSourceActivation) close() error {
	if v.stream.close != nil {
		return v.stream.close()
	}
	return nil
}

func (v advancedSignalSourceActivation) close() error {
	if v.subscription.close != nil {
		return v.subscription.close()
	}
	return nil
}

type signalSourceActivation struct {
	payload   signalSourceActivationPayload
	ctx       context.Context //nolint:containedctx // An accepted activation owns exactly this receive lifetime and cancels it on release.
	cancel    context.CancelFunc
	closeOnce sync.Once
	closeDone chan struct{}
	closeErr  error
	readErr   error // Reader-owned until the subscription joins its goroutine.
}

func (a *signalSourceActivation) read(subscription *signalWatchSourceSubscription) {
	a.readErr = a.payload.read(a.ctx, subscription, a.closeDone)
}

func adaptSignalSources(sources []compiledSignalSource) signalWatchSubscribe {
	copied := append([]compiledSignalSource(nil), sources...)
	return func(ctx context.Context, revision SignalWatchRevision, watched []Signal) (*signalWatchSourceSubscription, error) {
		subscriptionCtx, cancel := context.WithCancel(ctx)
		afterDone := func(f func()) func() bool { return context.AfterFunc(subscriptionCtx, f) }
		subscription := &signalWatchSourceSubscription{
			afterDone: afterDone,
			cancel:    cancel,
			sources:   copied,
			watch:     make(map[Signal]struct{}),
			revision:  revision,
			active:    make(map[uint64]*signalSourceActivation),
			events:    make(chan signalWatchEvent, SignalBacklogCapacity),
		}
		if err := subscription.applyWatch(ctx, revision, watched, true); err != nil {
			cancel()
			closeErr := subscription.Close()
			return nil, joinOrdered(err, closeErr)
		}
		return subscription, nil
	}
}

func (s *signalWatchSourceSubscription) SetWatch(ctx context.Context, revision SignalWatchRevision, watched []Signal) error {
	if s == nil {
		return errSignalWatchClosed
	}
	return s.applyWatch(ctx, revision, watched, false)
}

// applyWatch establishes external source state without holding mu across host
// callbacks. Admission of the resulting readers is atomic with publishing the
// watch state and with Close's admission barrier.
func (s *signalWatchSourceSubscription) applyWatch(ctx context.Context, revision SignalWatchRevision, watched []Signal, initial bool) error {
	// Admission is atomic with Close's terminal barrier. Close waits for the
	// whole transition, not only readers already registered in active.
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return errSignalWatchClosed
	}
	s.inflight.Add(1)
	s.mu.Unlock()
	defer s.inflight.Done()

	// Serializing host transitions never holds the state mutex or blocks Close's
	// cancellation; a queued call rechecks closed after this lock is acquired.
	s.transitionMu.Lock()
	defer s.transitionMu.Unlock()
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return errSignalWatchClosed
	}
	s.mu.Unlock()

	desired := make(map[Signal]struct{}, len(watched))
	for _, signal := range watched {
		if !signal.valid() {
			return errInvalidSignalSourceDeclaration
		}
		desired[signal] = struct{}{}
	}

	// A failed transition must release the new sources which were never
	// admitted as readers. If Close won the barrier, it owns their cleanup.
	newlyActivated := make(map[uint64]struct{})
	var readersToStart []*signalSourceActivation
	for i := range s.sources {
		source := s.sources[i]
		subset := sourceWatch(source, desired)
		if len(subset) == 0 {
			continue
		}
		s.mu.Lock()
		if s.closed {
			s.mu.Unlock()
			abandonErr := s.abandonActivations(newlyActivated)
			return joinOrdered(errSignalWatchClosed, abandonErr)
		}
		activation := s.active[source.id]
		s.mu.Unlock()
		if activation == nil {
			var err error
			activation, err = s.activate(ctx, source, revision, subset)
			if err != nil {
				abandonErr := s.abandonActivations(newlyActivated)
				return joinOrdered(err, abandonErr)
			}
			s.mu.Lock()
			// Close joins inflight before taking its final resource inventory.
			// Keep even a late-created activation registered for Close to own.
			s.active[source.id] = activation
			closed := s.closed
			s.mu.Unlock()
			newlyActivated[source.id] = struct{}{}
			if closed {
				return errSignalWatchClosed
			}
			readersToStart = append(readersToStart, activation)
		}
	}

	// Host transitions may block or call application code. Do not hold mu.
	if !initial {
		if err := s.updateAdvancedWatches(ctx, revision, desired, newlyActivated); err != nil {
			abandonErr := s.abandonActivations(newlyActivated)
			return joinOrdered(err, abandonErr)
		}
	}

	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		abandonErr := s.abandonActivations(newlyActivated)
		return joinOrdered(errSignalWatchClosed, abandonErr)
	}
	s.watch = desired
	s.revision = revision
	// These registrations must happen before Close can observe closed and
	// enter Wait. wg.Go launches the reader; no host callback runs inline.
	for _, activation := range readersToStart {
		s.startReader(activation)
	}
	s.mu.Unlock()
	return nil
}

// abandonActivations claims uncommitted sources when an attempted watch
// transition fails. Once Close has set closed, it is the sole cleanup owner.
// Rollback removes the claimed activations from the admitted inventory under
// the same lock and retains them for teardown to join without republishing.
func (s *signalWatchSourceSubscription) abandonActivations(fresh map[uint64]struct{}) error {
	if len(fresh) == 0 {
		return nil
	}
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil // Close owns the admitted resource inventory.
	}
	activations := make(map[uint64]*signalSourceActivation, len(fresh))
	for id := range fresh {
		activation := s.active[id]
		if activation == nil {
			continue
		}
		activations[id] = activation
		delete(s.active, id)
		s.closing = append(s.closing, activation)
	}
	s.mu.Unlock()
	ids := make([]uint64, 0, len(activations))
	for id := range activations {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	var errs []error
	for _, id := range ids {
		if err := activations[id].close(); err != nil {
			errs = append(errs, err)
		}
	}
	return joinOrdered(errs...)
}

func (s *signalWatchSourceSubscription) updateAdvancedWatches(ctx context.Context, revision SignalWatchRevision, desired map[Signal]struct{}, newlyActivated map[uint64]struct{}) error {
	for i := range s.sources {
		source := s.sources[i]
		if _, fresh := newlyActivated[source.id]; fresh {
			continue
		}
		s.mu.Lock()
		activation := s.active[source.id]
		s.mu.Unlock()
		if activation == nil {
			continue
		}
		advanced, ok := activation.payload.(advancedSignalSourceActivation)
		if !ok {
			continue
		}
		subset := sourceWatch(source, desired)
		if advanced.subscription.setWatch == nil {
			if len(subset) != 0 {
				return errInvalidSignalSourceDeclaration
			}
			continue
		}
		if err := advanced.subscription.setWatch(ctx, revision, subset); err != nil {
			if ctx.Err() != nil && redundantCancellationValue(ctx, err) {
				return err
			}
			return ownSignalSourceFailure(err)
		}
	}
	return nil
}

func sourceWatch(source compiledSignalSource, desired map[Signal]struct{}) []Signal {
	result := make([]Signal, 0, len(source.descriptors))
	for _, descriptor := range source.descriptors {
		if _, ok := desired[descriptor.signal]; ok {
			result = append(result, descriptor.signal)
		}
	}
	return result
}

func (s *signalWatchSourceSubscription) activate(ctx context.Context, source compiledSignalSource, revision SignalWatchRevision, watched []Signal) (*signalSourceActivation, error) {
	// Closing the subscription cancels an in-flight host establishment request,
	// while its eventual successful resource is still joined by Close.
	establishCtx, cancelEstablish := context.WithCancel(ctx)
	stop := s.afterDone(cancelEstablish)
	defer func() { stop(); cancelEstablish() }()
	lifecycleCtx, lifecycleCancel := s.activationContext(establishCtx)
	activation := &signalSourceActivation{
		ctx:       lifecycleCtx,
		cancel:    lifecycleCancel,
		closeDone: make(chan struct{}),
	}
	switch sourceProtocol := source.payload.(type) {
	case ordinaryCompiledSignalSource:
		stream, err := sourceProtocol.open(establishCtx)
		if err != nil {
			lifecycleCancel()
			if establishCtx.Err() != nil && redundantCancellationValue(establishCtx, err) {
				return nil, err
			}
			failure := ownSignalSourceFailure(err)
			return nil, failure
		}
		activation.payload = ordinarySignalSourceActivation{
			stream: stream,
		}
		return activation, nil
	case advancedCompiledSignalSource:
		advanced, err := sourceProtocol.subscribe(establishCtx, revision, watched)
		if err != nil {
			lifecycleCancel()
			if establishCtx.Err() != nil && redundantCancellationValue(establishCtx, err) {
				return nil, err
			}
			failure := ownSignalSourceFailure(err)
			return nil, failure
		}
		activation.payload = advancedSignalSourceActivation{
			subscription: advanced,
		}
		return activation, nil
	default:
		lifecycleCancel()
		return nil, errInvalidSignalSourceDeclaration
	}
}

func (s *signalWatchSourceSubscription) activationContext(ctx context.Context) (context.Context, context.CancelFunc) {
	detachedCtx := context.WithoutCancel(ctx)
	lifecycleCtx, cancel := context.WithCancel(detachedCtx)
	stop := s.afterDone(cancel)
	return lifecycleCtx, func() {
		stop()
		cancel()
	}
}

func (s *signalWatchSourceSubscription) startReader(activation *signalSourceActivation) {
	s.wg.Go(func() { activation.read(s) })
}

func (s *signalWatchSourceSubscription) readOrdinary(ctx context.Context, receive func(context.Context) (SignalNotification[Signal], error)) error {
	for {
		notification, err := receive(ctx)
		if err != nil {
			return s.publishFailure(ctx, err)
		}
		s.mu.Lock()
		_, watched := s.watch[notification.Signal]
		revision := s.revision
		s.mu.Unlock()
		if !watched {
			continue
		}
		canonical, err := adaptErasedSignalNotification(notification)
		if err != nil {
			return s.publishFailure(ctx, err)
		}
		event, err := acceptSignalWatchNotification(revision, canonical)
		if err != nil {
			return s.publishFailure(ctx, err)
		}
		if !s.publish(ctx, event) {
			return nil
		}
	}
}

func (s *signalWatchSourceSubscription) readAdvanced(ctx context.Context, next func(<-chan struct{}) (erasedAdvancedSignalEvent, bool), closed <-chan struct{}) error {
	for {
		event, ok := next(closed)
		if !ok {
			break
		}
		switch event.kind {
		case SignalSubscriptionEventNotification:
			if ctx.Err() != nil {
				continue
			}
			canonical, err := adaptErasedSignalNotification(event.notification)
			if err != nil {
				return s.publishFailure(ctx, err)
			}
			notification, err := acceptSignalWatchNotification(event.revision, canonical)
			if err != nil {
				return s.publishFailure(ctx, err)
			}
			if !s.publish(ctx, notification) {
				// Close owns the channel's terminal boundary. Drain remaining
				// notifications without admission, but retain a terminal failure.
				continue
			}
		case SignalSubscriptionEventFailure:
			if event.err == nil {
				failure := signalWatchSourceError("malformed failure event", event.revision)
				return s.publishFailure(ctx, failure)
			}
			return s.publishFailure(ctx, event.err)
		default:
			failure := signalWatchSourceError("unknown watch event kind", event.revision)
			return s.publishFailure(ctx, failure)
		}
	}
	if ctx.Err() == nil {
		failure := signalWatchSourceError("signal subscription event stream closed without terminal failure or Close", 0)
		return s.publishFailure(ctx, failure)
	}
	return nil
}

func (s *signalWatchSourceSubscription) publish(ctx context.Context, event signalWatchEvent) bool {
	select {
	case s.events <- event:
		return true
	case <-ctx.Done():
		return false
	}
}

// publishFailure returns an independent settled failure when cancellation
// prevents publication. Close joins the reader and transfers that result in
// source order; it must not wait for space in the notification channel.
func (s *signalWatchSourceSubscription) publishFailure(ctx context.Context, err error) error {
	if err == nil || (ctx.Err() != nil && redundantCancellationValue(ctx, err)) {
		return nil
	}
	err = ownSignalSourceFailure(err)
	if ctx.Err() != nil {
		return err
	}
	failure, failureErr := acceptSignalWatchFailure(err)
	if failureErr != nil {
		return joinOrdered(err, failureErr)
	}
	if !s.publish(ctx, failure) {
		return err
	}
	return nil
}

func (s *signalWatchSourceSubscription) ReadEvents(accept func(signalWatchEvent)) {
	if s == nil || accept == nil {
		return
	}
	for event := range s.events {
		accept(event)
	}
}

func (s *signalWatchSourceSubscription) Close() error {
	if s == nil {
		return nil
	}
	s.closeOnce.Do(func() {
		type closeResult struct {
			id         uint64
			activation *signalSourceActivation
			err        error
		}
		compareClose := func(a, b closeResult) int { return cmp.Compare(a.id, b.id) }
		seen := make(map[*signalSourceActivation]struct{})
		collectLocked := func() []closeResult {
			var batch []closeResult
			for id, activation := range s.active {
				if _, already := seen[activation]; already {
					continue
				}
				seen[activation] = struct{}{}
				batch = append(batch, closeResult{
					id:         id,
					activation: activation,
				})
			}
			return batch
		}
		closeBatch := func(batch []closeResult) {
			slices.SortFunc(batch, compareClose)
			for index := range batch {
				batch[index].err = batch[index].activation.close()
			}
		}

		s.mu.Lock()
		s.closed = true
		// Close already-admitted resources promptly: a host transition may be
		// waiting for an existing stream to close before it can return.
		initial := collectLocked()
		rollback := append([]*signalSourceActivation(nil), s.closing...)
		s.closing = nil
		s.mu.Unlock()

		s.cancel()
		closeBatch(initial)
		// Rollback already owns and publishes these release outcomes. Close
		// joins their drain without republishing or moving the failure slot.
		for _, activation := range rollback {
			_ = activation.close()
		}
		// Close existing sources before waiting for admitted host transitions.
		s.inflight.Wait()

		s.mu.Lock()
		late := collectLocked()
		s.mu.Unlock()
		closeBatch(late)

		// Different host schedules may move an activation between batches.
		finished := slices.Concat(initial, late)
		slices.SortFunc(finished, compareClose)
		var errs []error
		for _, entry := range finished {
			if entry.err != nil {
				errs = append(errs, entry.err)
			}
		}
		s.wg.Wait()
		for _, entry := range finished {
			s.lateFailures = appendError(s.lateFailures, entry.activation.readErr)
		}
		close(s.events)
		s.closeErr = joinOrdered(errs...)
	})
	return s.closeErr
}

func (a *signalSourceActivation) close() error {
	if a == nil {
		return nil
	}
	a.closeOnce.Do(func() {
		defer close(a.closeDone)
		if a.cancel != nil {
			a.cancel()
		}
		if a.payload != nil {
			closeErr := a.payload.close()
			a.closeErr = ownSignalSourceFailure(closeErr)
		}
	})
	return a.closeErr
}

func adaptErasedSignalNotification(input SignalNotification[Signal]) (signalNotification, error) {
	notification, err := acceptSignalNotification(input.Signal, input.Origin, input.Sender, input.ObservedAt)
	if err != nil {
		return signalNotification{}, signalWatchSourceError("invalid signal notification", 0)
	}
	return notification, nil
}

func validSignalSourceOverflow(overflow *SignalSourceOverflowError) bool {
	if overflow == nil {
		return false
	}
	if overflow.Capacity == 0 && overflow.Buffered == 0 {
		return true
	}
	return overflow.Capacity > 0 && overflow.Buffered == overflow.Capacity
}

func signalWatchSourceError(reason string, revision SignalWatchRevision) error {
	failure := &runSignalWatchSourceError{
		Reason:   reason,
		Revision: revision,
	}
	return failure
}

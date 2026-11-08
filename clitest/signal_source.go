package clitest

import (
	"context"
	"errors"
	"sync"

	"github.com/abstractionsinc/commandment/cli"
)

// SignalSourceOptions configures the ordinary deterministic Signal source fixture.
// Signals is snapshotted by SignalSource.
type SignalSourceOptions[K comparable] struct {
	Signals      []cli.SignalDescriptor[K]
	OpenError    error
	CloseError   error
	ReraiseError error
}

// SignalSourceControl controls and observes one ordinary Signal source fixture.
// Its zero value is invalid; obtain it from SignalSource.
type SignalSourceControl[K comparable] struct {
	state *ordinarySignalFixtureState[K]
}

// SignalWatchSourceOptions configures the advanced deterministic Signal source fixture.
// Signals is snapshotted by SignalWatchSource.
type SignalWatchSourceOptions[K comparable] struct {
	Signals        []cli.SignalDescriptor[K]
	SubscribeError error
	SetWatchError  error
	CloseError     error
	ReraiseError   error
}

// SignalWatchSourceControl controls and observes one advanced Signal source fixture.
// Its zero value is invalid; obtain it from SignalWatchSource.
type SignalWatchSourceControl[K comparable] struct {
	state *advancedSignalFixtureState[K]
}

// SignalWatchState is a detached complete observation of one successfully accepted advanced watched state.
type SignalWatchState[K comparable] struct {
	Revision cli.SignalWatchRevision
	Signals  []K
}

// SignalSource returns an ordinary production carrier plus its isolated test control.
// Definition code should receive only the returned cli.SignalSource value.
func SignalSource[K comparable](options SignalSourceOptions[K]) (cli.SignalSource[K], *SignalSourceControl[K]) {
	state := &ordinarySignalFixtureState[K]{
		openErr:    options.OpenError,
		closeErr:   options.CloseError,
		reraiseErr: options.ReraiseError,
		wake:       make(chan struct{}, 1),
		opened:     make(chan struct{}),
		closed:     make(chan struct{}),
		reraises:   newSignalFixtureHistory[K](),
	}
	control := &SignalSourceControl[K]{
		state: state,
	}
	signals := append([]cli.SignalDescriptor[K](nil), options.Signals...)
	state.reraisable = signalDescriptorsReraisable(signals)
	if !state.reraisable {
		state.reraises.finish()
	}
	source := cli.SignalSource[K]{
		Signals: signals,
		Open:    state.open,
	}
	if state.reraisable {
		source.Reraise = state.reraise
	}
	return source, control
}

// SignalWatchSource returns an advanced production carrier plus its isolated test control.
func SignalWatchSource[K comparable](options SignalWatchSourceOptions[K]) (cli.SignalWatchSource[K], *SignalWatchSourceControl[K]) {
	state := &advancedSignalFixtureState[K]{
		subscribeErr: options.SubscribeError,
		setWatchErr:  options.SetWatchError,
		closeErr:     options.CloseError,
		reraiseErr:   options.ReraiseError,
		eventWake:    make(chan struct{}, 1),
		watches:      newSignalFixtureHistory[SignalWatchState[K]](),
		reraises:     newSignalFixtureHistory[K](),
		closed:       make(chan struct{}),
	}
	control := &SignalWatchSourceControl[K]{
		state: state,
	}
	signals := append([]cli.SignalDescriptor[K](nil), options.Signals...)
	state.reraisable = signalDescriptorsReraisable(signals)
	if !state.reraisable {
		state.reraises.finish()
	}
	source := cli.SignalWatchSource[K]{
		Signals:   signals,
		Subscribe: state.subscribe,
	}
	if state.reraisable {
		source.Reraise = state.reraise
	}
	return source, control
}

// Opened closes after the fixture's Open callback succeeds.
func (c *SignalSourceControl[K]) Opened() <-chan struct{} {
	state, err := c.ordinaryState()
	if err != nil {
		panic(err)
	}
	return state.opened
}

// Notify appends one source-local notification for the established stream.
func (c *SignalSourceControl[K]) Notify(notification cli.SignalNotification[K]) error {
	state, err := c.ordinaryState()
	if err != nil {
		return err
	}
	record := ordinarySignalRecord[K]{
		notification: cloneSignalNotification(notification),
	}
	return state.enqueue(record)
}

// Fail terminates the live source with failure after all previously accepted notifications.
func (c *SignalSourceControl[K]) Fail(failure error) error {
	if failure == nil {
		return errSignalSourceFailureRequired
	}
	state, err := c.ordinaryState()
	if err != nil {
		return err
	}
	record := ordinarySignalRecord[K]{
		err: failure,
	}
	return state.enqueue(record)
}

// Reraises observes a zero-based retained native Reraise record at index.
// The caller owns any wait and may cancel it through ctx. A false result with
// no error proves no native capability; source Close cannot exhaust a capable
// source because accepted native callbacks may arrive afterward.
func (c *SignalSourceControl[K]) Reraises(ctx context.Context, index int) (K, bool, error) {
	state, err := c.ordinaryState()
	if err != nil {
		panic(err)
	}
	return state.reraises.observe(ctx, index)
}

// Closed closes after the established stream's Close callback is invoked.
func (c *SignalSourceControl[K]) Closed() <-chan struct{} {
	state, err := c.ordinaryState()
	if err != nil {
		panic(err)
	}
	return state.closed
}

func (c *SignalSourceControl[K]) ordinaryState() (*ordinarySignalFixtureState[K], error) {
	if c == nil || c.state == nil {
		return nil, errInvalidSignalSourceFixture
	}
	return c.state, nil
}

// Notify appends a notification under the currently accepted watch revision.
func (c *SignalWatchSourceControl[K]) Notify(notification cli.SignalNotification[K]) error {
	state, err := c.advancedState()
	if err != nil {
		return err
	}
	event := cli.SignalSubscriptionEvent[K]{
		Kind:         cli.SignalSubscriptionEventNotification,
		Notification: cloneSignalNotification(notification),
	}
	return state.enqueueEvent(event)
}

// Fail appends the terminal source failure under the currently accepted watch revision.
func (c *SignalWatchSourceControl[K]) Fail(failure error) error {
	if failure == nil {
		return errSignalSourceFailureRequired
	}
	state, err := c.advancedState()
	if err != nil {
		return err
	}
	event := cli.SignalSubscriptionEvent[K]{
		Kind: cli.SignalSubscriptionEventFailure,
		Err:  failure,
	}
	return state.enqueueEvent(event)
}

// WatchStates observes one zero-based retained Subscribe/SetWatch revision.
// The caller owns any wait. After Close, a missing index is definitely exhausted.
// Returned Signals are detached from fixture history and previous observations.
func (c *SignalWatchSourceControl[K]) WatchStates(ctx context.Context, index int) (SignalWatchState[K], bool, error) {
	state, err := c.advancedState()
	if err != nil {
		panic(err)
	}
	watch, ok, err := state.watches.observe(ctx, index)
	if !ok || err != nil {
		return SignalWatchState[K]{}, ok, err
	}
	return cloneSignalWatchState(watch), true, nil
}

// Reraises observes the indexed native Reraise history without a detached worker.
// Source Close does not exhaust native callback history on a capable source.
func (c *SignalWatchSourceControl[K]) Reraises(ctx context.Context, index int) (K, bool, error) {
	state, err := c.advancedState()
	if err != nil {
		panic(err)
	}
	return state.reraises.observe(ctx, index)
}

// Closed closes after the advanced subscription Close callback is invoked.
func (c *SignalWatchSourceControl[K]) Closed() <-chan struct{} {
	state, err := c.advancedState()
	if err != nil {
		panic(err)
	}
	return state.closed
}

func (c *SignalWatchSourceControl[K]) advancedState() (*advancedSignalFixtureState[K], error) {
	if c == nil || c.state == nil {
		return nil, errInvalidSignalSourceFixture
	}
	return c.state, nil
}

type signalFixtureContextError struct {
	operation string
	cause     error
}

var (
	errInvalidSignalSourceFixture       = errors.New("clitest: invalid signal source fixture")
	errSignalSourceAlreadyOpened        = errors.New("clitest: signal source fixture already opened")
	errSignalSourceAlreadySubscribed    = errors.New("clitest: signal source fixture already subscribed")
	errSignalSourceInvalidInitialWatch  = errors.New("clitest: signal source fixture initial watch is invalid")
	errSignalSourceInvalidWatchRevision = errors.New("clitest: signal source fixture watch revision is invalid")
	errSignalSourceClosed               = errors.New("clitest: signal source fixture is closed")
	errSignalSourceTerminal             = errors.New("clitest: signal source fixture is terminal")
	errSignalSourceNotEstablished       = errors.New("clitest: signal source fixture is not established")
	errSignalSourceFailureRequired      = errors.New("clitest: signal source fixture failure is nil")
	errSignalFixtureInvalidHistoryIndex = errors.New("clitest: signal source fixture history index is negative")
)

type ordinarySignalRecord[K comparable] struct {
	notification cli.SignalNotification[K]
	err          error
}

type ordinarySignalFixtureState[K comparable] struct {
	mu sync.Mutex

	openErr     error
	closeErr    error
	reraiseErr  error
	established bool
	closedState bool
	terminal    bool
	queue       []ordinarySignalRecord[K]
	wake        chan struct{}
	opened      chan struct{}
	closed      chan struct{}

	reraisable bool
	reraises   *signalFixtureHistory[K]
}

type advancedSignalFixtureState[K comparable] struct {
	mu sync.Mutex

	subscribeErr error
	setWatchErr  error
	closeErr     error
	reraiseErr   error
	subscribed   bool
	closedState  bool
	terminal     bool
	revision     cli.SignalWatchRevision

	eventHistory []cli.SignalSubscriptionEvent[K]
	eventWake    chan struct{}
	events       chan cli.SignalSubscriptionEvent[K]

	watches *signalFixtureHistory[SignalWatchState[K]]

	reraisable bool
	reraises   *signalFixtureHistory[K]

	closed chan struct{}
}

// signalFixtureHistory owns ordered retained observations and wake generations.
// The producer never waits for a consumer. Observe waits only in the calling
// goroutine, so abandoning a completed call leaves no fixture-side work.
type signalFixtureHistory[T any] struct {
	mu        sync.Mutex
	records   []T
	changed   chan struct{}
	exhausted bool
}

func newSignalFixtureHistory[T any]() *signalFixtureHistory[T] {
	history := &signalFixtureHistory[T]{
		changed: make(chan struct{}),
	}
	return history
}

func (history *signalFixtureHistory[T]) record(value T) {
	history.mu.Lock()
	history.records = append(history.records, value)
	close(history.changed)
	history.changed = make(chan struct{})
	history.mu.Unlock()
}

func (history *signalFixtureHistory[T]) finish() {
	history.mu.Lock()
	if !history.exhausted {
		history.exhausted = true
		close(history.changed)
	}
	history.mu.Unlock()
}

func (history *signalFixtureHistory[T]) observe(ctx context.Context, index int) (T, bool, error) {
	var zero T
	if index < 0 {
		return zero, false, errSignalFixtureInvalidHistoryIndex
	}
	for {
		history.mu.Lock()
		if index < len(history.records) {
			value := history.records[index]
			history.mu.Unlock()
			return value, true, nil
		}
		if history.exhausted {
			history.mu.Unlock()
			return zero, false, nil
		}
		changed := history.changed
		history.mu.Unlock()
		select {
		case <-ctx.Done():
			failure := signalFixtureContextError{
				operation: "observe",
				cause:     context.Cause(ctx),
			}
			return zero, false, failure
		case <-changed:
		}
	}
}

func signalFixtureWake(wake chan struct{}) {
	select {
	case wake <- struct{}{}:
	default:
	}
}

func cloneSignalSubscriptionEvent[K comparable](input cli.SignalSubscriptionEvent[K]) cli.SignalSubscriptionEvent[K] {
	result := input
	result.Notification = cloneSignalNotification(input.Notification)
	return result
}

func cloneSignalNotification[K comparable](input cli.SignalNotification[K]) cli.SignalNotification[K] {
	result := input
	if input.Sender != nil {
		result.Sender = new(*input.Sender)
	}
	return result
}

func cloneSignalWatchState[K comparable](input SignalWatchState[K]) SignalWatchState[K] {
	result := SignalWatchState[K]{
		Revision: input.Revision,
		Signals:  append([]K(nil), input.Signals...),
	}
	return result
}

func signalDescriptorsReraisable[K comparable](descriptors []cli.SignalDescriptor[K]) bool {
	for _, descriptor := range descriptors {
		if descriptor.Capabilities&cli.SignalSourceCapabilityReraise != 0 {
			return true
		}
	}
	return false
}

func (err signalFixtureContextError) Error() string {
	return err.operation + " signal source fixture: " + err.cause.Error()
}

func (err signalFixtureContextError) Unwrap() error { return err.cause }

func (state *ordinarySignalFixtureState[K]) open(ctx context.Context) (cli.SignalStream[K], error) {
	var stream cli.SignalStream[K]
	if err := context.Cause(ctx); err != nil {
		failure := signalFixtureContextError{
			operation: "open",
			cause:     err,
		}
		return cli.SignalStream[K]{}, failure
	}
	state.mu.Lock()
	defer state.mu.Unlock()
	if state.established {
		return cli.SignalStream[K]{}, errSignalSourceAlreadyOpened
	}
	if state.openErr != nil {
		return cli.SignalStream[K]{}, state.openErr
	}
	state.established = true
	close(state.opened)
	stream = cli.SignalStream[K]{
		Receive: state.receive,
		Close:   state.close,
	}
	return stream, nil
}

func (state *ordinarySignalFixtureState[K]) receive(ctx context.Context) (cli.SignalNotification[K], error) {
	for {
		state.mu.Lock()
		if len(state.queue) != 0 {
			record := state.queue[0]
			clear(state.queue[:1])
			state.queue = state.queue[1:]
			state.mu.Unlock()
			if record.err != nil {
				return cli.SignalNotification[K]{}, record.err
			}
			return cloneSignalNotification(record.notification), nil
		}
		if state.closedState {
			state.mu.Unlock()
			return cli.SignalNotification[K]{}, context.Canceled
		}
		if state.terminal {
			state.mu.Unlock()
			return cli.SignalNotification[K]{}, errSignalSourceTerminal
		}
		wake := state.wake
		state.mu.Unlock()
		select {
		case <-ctx.Done():
			failure := signalFixtureContextError{
				operation: "receive",
				cause:     context.Cause(ctx),
			}
			return cli.SignalNotification[K]{}, failure
		case <-wake:
		}
	}
}

func (state *ordinarySignalFixtureState[K]) enqueue(record ordinarySignalRecord[K]) error {
	state.mu.Lock()
	defer state.mu.Unlock()
	if !state.established {
		return errSignalSourceNotEstablished
	}
	if state.closedState {
		return errSignalSourceClosed
	}
	if state.terminal {
		return errSignalSourceTerminal
	}
	state.queue = append(state.queue, record)
	if record.err != nil {
		state.terminal = true
	}
	signalFixtureWake(state.wake)
	return nil
}

func (state *ordinarySignalFixtureState[K]) close() error {
	state.mu.Lock()
	if !state.closedState {
		state.closedState = true
		close(state.closed)
		signalFixtureWake(state.wake)
	}
	err := state.closeErr
	state.mu.Unlock()
	return err
}

func (state *ordinarySignalFixtureState[K]) reraise(ctx context.Context, signal K) error {
	if err := context.Cause(ctx); err != nil {
		failure := signalFixtureContextError{
			operation: "reraise",
			cause:     err,
		}
		return failure
	}
	state.mu.Lock()
	state.reraises.record(signal)
	err := state.reraiseErr
	state.mu.Unlock()
	return err
}

func (state *advancedSignalFixtureState[K]) subscribe(ctx context.Context, revision cli.SignalWatchRevision, signals []K) (cli.SignalSubscription[K], error) {
	var subscription cli.SignalSubscription[K]
	if err := context.Cause(ctx); err != nil {
		failure := signalFixtureContextError{
			operation: "subscribe",
			cause:     err,
		}
		return cli.SignalSubscription[K]{}, failure
	}
	if revision == 0 {
		return cli.SignalSubscription[K]{}, errSignalSourceInvalidInitialWatch
	}
	state.mu.Lock()
	defer state.mu.Unlock()
	if state.subscribed {
		return cli.SignalSubscription[K]{}, errSignalSourceAlreadySubscribed
	}
	if state.subscribeErr != nil {
		return cli.SignalSubscription[K]{}, state.subscribeErr
	}
	state.subscribed = true
	state.revision = revision
	state.events = make(chan cli.SignalSubscriptionEvent[K])
	state.recordWatchLocked(revision, signals)
	go state.runEventStream()
	subscription = cli.SignalSubscription[K]{
		SetWatch: state.setWatch,
		Events:   state.events,
		Close:    state.close,
	}
	return subscription, nil
}

func (state *advancedSignalFixtureState[K]) setWatch(ctx context.Context, revision cli.SignalWatchRevision, signals []K) error {
	if err := context.Cause(ctx); err != nil {
		failure := signalFixtureContextError{
			operation: "set watch",
			cause:     err,
		}
		return failure
	}
	state.mu.Lock()
	defer state.mu.Unlock()
	if !state.subscribed {
		return errSignalSourceNotEstablished
	}
	if state.closedState {
		return errSignalSourceClosed
	}
	if state.terminal {
		return errSignalSourceTerminal
	}
	if revision == 0 || revision <= state.revision {
		return errSignalSourceInvalidWatchRevision
	}
	if state.setWatchErr != nil {
		return state.setWatchErr
	}
	state.revision = revision
	state.recordWatchLocked(revision, signals)
	return nil
}

func (state *advancedSignalFixtureState[K]) enqueueEvent(event cli.SignalSubscriptionEvent[K]) error {
	state.mu.Lock()
	defer state.mu.Unlock()
	if !state.subscribed {
		return errSignalSourceNotEstablished
	}
	if state.closedState {
		return errSignalSourceClosed
	}
	if state.terminal {
		return errSignalSourceTerminal
	}
	event.Revision = state.revision
	event.Notification = cloneSignalNotification(event.Notification)
	state.eventHistory = append(state.eventHistory, event)
	if event.Kind == cli.SignalSubscriptionEventFailure {
		state.terminal = true
	}
	signalFixtureWake(state.eventWake)
	return nil
}

func (state *advancedSignalFixtureState[K]) runEventStream() {
	defer close(state.events)
	index := 0
	for {
		state.mu.Lock()
		if index < len(state.eventHistory) {
			event := cloneSignalSubscriptionEvent(state.eventHistory[index])
			index++
			out := state.events
			state.mu.Unlock()
			select {
			case out <- event:
			case <-state.closed:
				return
			}
			continue
		}
		if state.closedState || state.terminal {
			state.mu.Unlock()
			return
		}
		wake := state.eventWake
		state.mu.Unlock()
		<-wake
	}
}

func (state *advancedSignalFixtureState[K]) close() error {
	state.mu.Lock()
	if !state.closedState {
		state.closedState = true
		close(state.closed)
		signalFixtureWake(state.eventWake)
		state.watches.finish()
	}
	err := state.closeErr
	state.mu.Unlock()
	return err
}

func (state *advancedSignalFixtureState[K]) recordWatchLocked(revision cli.SignalWatchRevision, signals []K) {
	watchState := SignalWatchState[K]{
		Revision: revision,
		Signals:  append([]K(nil), signals...),
	}
	state.watches.record(watchState)
}

func (state *advancedSignalFixtureState[K]) reraise(ctx context.Context, signal K) error {
	if err := context.Cause(ctx); err != nil {
		failure := signalFixtureContextError{
			operation: "reraise",
			cause:     err,
		}
		return failure
	}
	state.mu.Lock()
	state.reraises.record(signal)
	err := state.reraiseErr
	state.mu.Unlock()
	return err
}

package clitest

import (
	"context"
	"errors"
	"slices"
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
	stream *signalStreamFixture[K]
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
	subscription *signalSubscriptionFixture[K]
}

// SignalWatchState is a detached complete observation of one successfully accepted advanced watched state.
type SignalWatchState[K comparable] struct {
	Revision cli.SignalWatchRevision
	Signals  []K
}

// SignalSource returns an ordinary production carrier plus its isolated test control.
// Definition code should receive only the returned cli.SignalSource value.
func SignalSource[K comparable](options SignalSourceOptions[K]) (cli.SignalSource[K], *SignalSourceControl[K]) {
	signals := slices.Clone(options.Signals)
	reraisable := signalDescriptorsReraisable(signals)
	var reraiseChanged chan struct{}
	if reraisable {
		reraiseChanged = make(chan struct{})
	}
	reraises := &signalHistory[K]{
		changed: reraiseChanged,
	}
	stream := &signalStreamFixture[K]{
		openErr:    options.OpenError,
		closeErr:   options.CloseError,
		reraiseErr: options.ReraiseError,
		wake:       make(chan struct{}, 1),
		opened:     make(chan struct{}),
		closed:     make(chan struct{}),
		reraises:   reraises,
	}
	control := &SignalSourceControl[K]{
		stream: stream,
	}
	source := cli.SignalSource[K]{
		Signals: signals,
		Open:    stream.open,
	}
	if reraisable {
		source.Reraise = stream.reraise
	}
	return source, control
}

// SignalWatchSource returns an advanced production carrier plus its isolated test control.
func SignalWatchSource[K comparable](options SignalWatchSourceOptions[K]) (cli.SignalWatchSource[K], *SignalWatchSourceControl[K]) {
	signals := slices.Clone(options.Signals)
	reraisable := signalDescriptorsReraisable(signals)
	var reraiseChanged chan struct{}
	if reraisable {
		reraiseChanged = make(chan struct{})
	}
	watches := &signalHistory[SignalWatchState[K]]{
		changed: make(chan struct{}),
	}
	reraises := &signalHistory[K]{
		changed: reraiseChanged,
	}
	subscription := &signalSubscriptionFixture[K]{
		subscribeErr: options.SubscribeError,
		setWatchErr:  options.SetWatchError,
		closeErr:     options.CloseError,
		reraiseErr:   options.ReraiseError,
		eventWake:    make(chan struct{}, 1),
		watches:      watches,
		reraises:     reraises,
		closed:       make(chan struct{}),
	}
	control := &SignalWatchSourceControl[K]{
		subscription: subscription,
	}
	source := cli.SignalWatchSource[K]{
		Signals:   signals,
		Subscribe: subscription.subscribe,
	}
	if reraisable {
		source.Reraise = subscription.reraise
	}
	return source, control
}

// Opened closes after the fixture's Open callback succeeds.
func (c *SignalSourceControl[K]) Opened() <-chan struct{} {
	stream, err := c.requireStream()
	if err != nil {
		panic(err)
	}
	return stream.opened
}

// Notify appends one source-local notification for the established stream.
func (c *SignalSourceControl[K]) Notify(notification cli.SignalNotification[K]) error {
	stream, err := c.requireStream()
	if err != nil {
		return err
	}
	record := signalStreamRecord[K]{
		notification: notification,
	}
	return stream.enqueue(record)
}

// Fail terminates the live source with failure after all previously accepted notifications.
func (c *SignalSourceControl[K]) Fail(failure error) error {
	if failure == nil {
		return errNilSignalFailure
	}
	stream, err := c.requireStream()
	if err != nil {
		return err
	}
	record := signalStreamRecord[K]{
		err: failure,
	}
	return stream.enqueue(record)
}

// Reraises observes a zero-based retained native Reraise record at index.
// The caller owns any wait and may cancel it through ctx. A false result with
// no error proves no native capability; source Close cannot exhaust a capable
// source because accepted native callbacks may arrive afterward.
func (c *SignalSourceControl[K]) Reraises(ctx context.Context, index int) (K, bool, error) {
	stream, err := c.requireStream()
	if err != nil {
		panic(err)
	}
	return stream.reraises.observe(ctx, index)
}

// Closed closes after the established stream's Close callback is invoked.
func (c *SignalSourceControl[K]) Closed() <-chan struct{} {
	stream, err := c.requireStream()
	if err != nil {
		panic(err)
	}
	return stream.closed
}

func (c *SignalSourceControl[K]) requireStream() (*signalStreamFixture[K], error) {
	if c == nil || c.stream == nil {
		return nil, errInvalidSignalFixture
	}
	return c.stream, nil
}

// Notify appends a notification under the currently accepted watch revision.
func (c *SignalWatchSourceControl[K]) Notify(notification cli.SignalNotification[K]) error {
	subscription, err := c.requireSubscription()
	if err != nil {
		return err
	}
	event := cli.SignalSubscriptionEvent[K]{
		Kind:         cli.SignalSubscriptionEventNotification,
		Notification: notification,
	}
	return subscription.enqueueEvent(event)
}

// Fail appends the terminal source failure under the currently accepted watch revision.
func (c *SignalWatchSourceControl[K]) Fail(failure error) error {
	if failure == nil {
		return errNilSignalFailure
	}
	subscription, err := c.requireSubscription()
	if err != nil {
		return err
	}
	event := cli.SignalSubscriptionEvent[K]{
		Kind: cli.SignalSubscriptionEventFailure,
		Err:  failure,
	}
	return subscription.enqueueEvent(event)
}

// WatchStates observes one zero-based retained Subscribe/SetWatch revision.
// The caller owns any wait. After Close, a missing index is definitely exhausted.
// Returned Signals are detached from fixture history and previous observations.
func (c *SignalWatchSourceControl[K]) WatchStates(ctx context.Context, index int) (SignalWatchState[K], bool, error) {
	subscription, err := c.requireSubscription()
	if err != nil {
		panic(err)
	}
	watch, ok, err := subscription.watches.observe(ctx, index)
	if !ok {
		return SignalWatchState[K]{}, ok, err
	}
	detached := cloneSignalWatchState(watch)
	return detached, true, nil
}

// Reraises observes the indexed native Reraise history without a detached worker.
// Source Close does not exhaust native callback history on a capable source.
func (c *SignalWatchSourceControl[K]) Reraises(ctx context.Context, index int) (K, bool, error) {
	subscription, err := c.requireSubscription()
	if err != nil {
		panic(err)
	}
	return subscription.reraises.observe(ctx, index)
}

// Closed closes after the advanced subscription Close callback is invoked.
func (c *SignalWatchSourceControl[K]) Closed() <-chan struct{} {
	subscription, err := c.requireSubscription()
	if err != nil {
		panic(err)
	}
	return subscription.closed
}

func (c *SignalWatchSourceControl[K]) requireSubscription() (*signalSubscriptionFixture[K], error) {
	if c == nil || c.subscription == nil {
		return nil, errInvalidSignalFixture
	}
	return c.subscription, nil
}

type signalContextError struct {
	operation string
	cause     error
}

var (
	errInvalidSignalFixture = errors.New("clitest: invalid signal source fixture")
	errAlreadyOpened        = errors.New("clitest: signal source fixture already opened")
	errAlreadySubscribed    = errors.New("clitest: signal source fixture already subscribed")
	errInvalidInitialWatch  = errors.New("clitest: signal source fixture initial watch is invalid")
	errInvalidWatchRevision = errors.New("clitest: signal source fixture watch revision is invalid")
	errSignalClosed         = errors.New("clitest: signal source fixture is closed")
	errSignalTerminal       = errors.New("clitest: signal source fixture is terminal")
	errSignalUnestablished  = errors.New("clitest: signal source fixture is not established")
	errNilSignalFailure     = errors.New("clitest: signal source fixture failure is nil")
	errInvalidHistoryIndex  = errors.New("clitest: signal source fixture history index is negative")
)

type signalFixturePhase uint8

const (
	signalFixtureIdle signalFixturePhase = iota
	signalFixtureLive
	signalFixtureTerminal
	signalFixtureClosed
)

type signalStreamRecord[K comparable] struct {
	notification cli.SignalNotification[K]
	err          error
}

type signalStreamFixture[K comparable] struct {
	mu sync.Mutex

	openErr    error
	closeErr   error
	reraiseErr error
	phase      signalFixturePhase
	queue      []signalStreamRecord[K]
	wake       chan struct{}
	opened     chan struct{}
	closed     chan struct{}

	reraises *signalHistory[K]
}

type signalSubscriptionFixture[K comparable] struct {
	mu     sync.Mutex
	worker sync.WaitGroup

	subscribeErr error
	setWatchErr  error
	closeErr     error
	reraiseErr   error
	phase        signalFixturePhase
	revision     cli.SignalWatchRevision

	pendingEvents []cli.SignalSubscriptionEvent[K]
	eventWake     chan struct{}
	events        chan cli.SignalSubscriptionEvent[K]

	watches  *signalHistory[SignalWatchState[K]]
	reraises *signalHistory[K]

	closed chan struct{}
}

// signalHistory owns ordered retained observations and wake generations.
// A nil changed channel marks an exhausted history. The producer never waits
// for a consumer, and observe waits only in the calling goroutine.
type signalHistory[T any] struct {
	mu      sync.Mutex
	records []T
	changed chan struct{}
}

func (h *signalHistory[T]) record(value T) {
	h.mu.Lock()
	if h.changed == nil {
		h.mu.Unlock()
		panic("clitest: signal source fixture recorded history after exhaustion")
	}
	h.records = append(h.records, value)
	close(h.changed)
	h.changed = make(chan struct{})
	h.mu.Unlock()
}

func (h *signalHistory[T]) finish() {
	h.mu.Lock()
	if h.changed != nil {
		close(h.changed)
		h.changed = nil
	}
	h.mu.Unlock()
}

func (h *signalHistory[T]) observe(ctx context.Context, index int) (T, bool, error) {
	var zero T
	if index < 0 {
		return zero, false, errInvalidHistoryIndex
	}
	for {
		h.mu.Lock()
		if index < len(h.records) {
			value := h.records[index]
			h.mu.Unlock()
			return value, true, nil
		}
		changed := h.changed
		h.mu.Unlock()
		if changed == nil {
			return zero, false, nil
		}
		select {
		case <-ctx.Done():
			cause := context.Cause(ctx)
			failure := signalContextError{
				operation: "observe",
				cause:     cause,
			}
			return zero, false, failure
		case <-changed:
		}
	}
}

func wake(ch chan<- struct{}) {
	select {
	case ch <- struct{}{}:
	default:
	}
}

func cloneSignalNotification[K comparable](input cli.SignalNotification[K]) cli.SignalNotification[K] {
	result := input
	if input.Sender != nil {
		result.Sender = new(*input.Sender)
	}
	return result
}

func cloneSignalWatchState[K comparable](input SignalWatchState[K]) SignalWatchState[K] {
	signals := slices.Clone(input.Signals)
	result := SignalWatchState[K]{
		Revision: input.Revision,
		Signals:  signals,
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

func (e signalContextError) Error() string {
	return e.operation + " signal source fixture: " + e.cause.Error()
}

func (e signalContextError) Unwrap() error { return e.cause }

func (s *signalStreamFixture[K]) open(ctx context.Context) (cli.SignalStream[K], error) {
	if err := context.Cause(ctx); err != nil {
		failure := signalContextError{
			operation: "open",
			cause:     err,
		}
		return cli.SignalStream[K]{}, failure
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.phase != signalFixtureIdle {
		return cli.SignalStream[K]{}, errAlreadyOpened
	}
	if s.openErr != nil {
		return cli.SignalStream[K]{}, s.openErr
	}
	s.phase = signalFixtureLive
	close(s.opened)
	stream := cli.SignalStream[K]{
		Receive: s.receive,
		Close:   s.close,
	}
	return stream, nil
}

func (s *signalStreamFixture[K]) receive(ctx context.Context) (cli.SignalNotification[K], error) {
	for {
		s.mu.Lock()
		if len(s.queue) != 0 {
			record := s.queue[0]
			clear(s.queue[:1])
			s.queue = s.queue[1:]
			if len(s.queue) == 0 {
				s.queue = nil
			}
			s.mu.Unlock()
			if record.err != nil {
				return cli.SignalNotification[K]{}, record.err
			}
			// Removing the record transfers its detached notification to the caller.
			return record.notification, nil
		}
		if s.phase == signalFixtureClosed {
			s.mu.Unlock()
			return cli.SignalNotification[K]{}, context.Canceled
		}
		if s.phase == signalFixtureTerminal {
			s.mu.Unlock()
			return cli.SignalNotification[K]{}, errSignalTerminal
		}
		wake := s.wake
		s.mu.Unlock()
		select {
		case <-ctx.Done():
			// Receive is acknowledging the supplied lifecycle cancellation,
			// not reporting another independently failed source operation.
			cause := context.Cause(ctx)
			return cli.SignalNotification[K]{}, cause //nolint:wrapcheck // Receive must return the exact lifecycle cancellation cause, not an independent source failure.
		case <-wake:
		}
	}
}

func (s *signalStreamFixture[K]) enqueue(record signalStreamRecord[K]) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch s.phase {
	case signalFixtureIdle:
		return errSignalUnestablished
	case signalFixtureClosed:
		return errSignalClosed
	case signalFixtureTerminal:
		return errSignalTerminal
	case signalFixtureLive:
	}
	record.notification = cloneSignalNotification(record.notification)
	s.queue = append(s.queue, record)
	if record.err != nil {
		s.phase = signalFixtureTerminal
	}
	wake(s.wake)
	return nil
}

func (s *signalStreamFixture[K]) close() error {
	s.mu.Lock()
	if s.phase != signalFixtureClosed {
		s.phase = signalFixtureClosed
		close(s.closed)
		wake(s.wake)
	}
	err := s.closeErr
	s.mu.Unlock()
	return err
}

func (s *signalStreamFixture[K]) reraise(ctx context.Context, signal K) error {
	if err := context.Cause(ctx); err != nil {
		failure := signalContextError{
			operation: "reraise",
			cause:     err,
		}
		return failure
	}
	s.reraises.record(signal)
	return s.reraiseErr
}

func (s *signalSubscriptionFixture[K]) subscribe(ctx context.Context, revision cli.SignalWatchRevision, signals []K) (cli.SignalSubscription[K], error) {
	if err := context.Cause(ctx); err != nil {
		failure := signalContextError{
			operation: "subscribe",
			cause:     err,
		}
		return cli.SignalSubscription[K]{}, failure
	}
	if revision == 0 {
		return cli.SignalSubscription[K]{}, errInvalidInitialWatch
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.phase != signalFixtureIdle {
		return cli.SignalSubscription[K]{}, errAlreadySubscribed
	}
	if s.subscribeErr != nil {
		return cli.SignalSubscription[K]{}, s.subscribeErr
	}
	s.phase = signalFixtureLive
	s.revision = revision
	s.events = make(chan cli.SignalSubscriptionEvent[K])
	s.recordWatchLocked(revision, signals)
	s.worker.Go(s.runEventStream)
	subscription := cli.SignalSubscription[K]{
		SetWatch: s.setWatch,
		Events:   s.events,
		Close:    s.close,
	}
	return subscription, nil
}

func (s *signalSubscriptionFixture[K]) setWatch(ctx context.Context, revision cli.SignalWatchRevision, signals []K) error {
	if err := context.Cause(ctx); err != nil {
		failure := signalContextError{
			operation: "set watch",
			cause:     err,
		}
		return failure
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	switch s.phase {
	case signalFixtureIdle:
		return errSignalUnestablished
	case signalFixtureClosed:
		return errSignalClosed
	case signalFixtureTerminal:
		return errSignalTerminal
	case signalFixtureLive:
	}
	if revision <= s.revision {
		return errInvalidWatchRevision
	}
	if s.setWatchErr != nil {
		return s.setWatchErr
	}
	s.revision = revision
	s.recordWatchLocked(revision, signals)
	return nil
}

func (s *signalSubscriptionFixture[K]) enqueueEvent(event cli.SignalSubscriptionEvent[K]) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch s.phase {
	case signalFixtureIdle:
		return errSignalUnestablished
	case signalFixtureClosed:
		return errSignalClosed
	case signalFixtureTerminal:
		return errSignalTerminal
	case signalFixtureLive:
	}
	event.Revision = s.revision
	event.Notification = cloneSignalNotification(event.Notification)
	s.pendingEvents = append(s.pendingEvents, event)
	if event.Kind == cli.SignalSubscriptionEventFailure {
		s.phase = signalFixtureTerminal
	}
	wake(s.eventWake)
	return nil
}

func (s *signalSubscriptionFixture[K]) runEventStream() {
	defer func() {
		s.mu.Lock()
		s.pendingEvents = nil
		s.mu.Unlock()
		close(s.events)
	}()
	for {
		s.mu.Lock()
		if len(s.pendingEvents) != 0 {
			event := s.pendingEvents[0]
			clear(s.pendingEvents[:1])
			s.pendingEvents = s.pendingEvents[1:]
			if len(s.pendingEvents) == 0 {
				s.pendingEvents = nil
			}
			out := s.events
			s.mu.Unlock()
			select {
			case out <- event:
			case <-s.closed:
				return
			}
			continue
		}
		if s.phase == signalFixtureClosed || s.phase == signalFixtureTerminal {
			s.mu.Unlock()
			return
		}
		wake := s.eventWake
		s.mu.Unlock()
		<-wake
	}
}

func (s *signalSubscriptionFixture[K]) close() error {
	s.mu.Lock()
	if s.phase != signalFixtureClosed {
		s.phase = signalFixtureClosed
		close(s.closed)
		wake(s.eventWake)
		s.watches.finish()
	}
	err := s.closeErr
	s.mu.Unlock()
	s.worker.Wait()
	return err
}

func (s *signalSubscriptionFixture[K]) recordWatchLocked(revision cli.SignalWatchRevision, signals []K) {
	copied := slices.Clone(signals)
	watchState := SignalWatchState[K]{
		Revision: revision,
		Signals:  copied,
	}
	s.watches.record(watchState)
}

func (s *signalSubscriptionFixture[K]) reraise(ctx context.Context, signal K) error {
	if err := context.Cause(ctx); err != nil {
		failure := signalContextError{
			operation: "reraise",
			cause:     err,
		}
		return failure
	}
	s.reraises.record(signal)
	return s.reraiseErr
}

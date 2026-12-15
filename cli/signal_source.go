package cli

import (
	"context"
	"errors"
)

// signalSourceDescriptionError retains the underlying rejected host source
// description with its compile-time acceptance boundary.
type signalSourceDescriptionError struct{ cause error }

func (e signalSourceDescriptionError) Error() string {
	return "compile signal source description: " + e.cause.Error()
}

func (e signalSourceDescriptionError) Unwrap() error { return e.cause }

const signalClassMask = SignalClassInterrupt | SignalClassTerminate

const signalSourceCapabilityMask = SignalSourceCapabilityOrigin |
	SignalSourceCapabilitySender |
	SignalSourceCapabilityReraise

type signalDescriptor struct {
	signal       Signal
	classes      SignalClass
	reserved     bool
	capabilities SignalSourceCapabilities
	fidelity     SignalSourceDeliveryFidelity
}

func acceptSignalDescriptor(signal Signal, classes SignalClass, reserved bool, capabilities SignalSourceCapabilities, fidelity SignalSourceDeliveryFidelity) (signalDescriptor, error) {
	result := signalDescriptor{
		signal:       signal,
		classes:      classes,
		reserved:     reserved,
		capabilities: capabilities,
		fidelity:     fidelity,
	}
	if !result.Valid() {
		return signalDescriptor{}, errInvalidSignalSourceDescription
	}
	return result, nil
}

func (d signalDescriptor) Valid() bool {
	if !d.signal.valid() {
		return false
	}
	return validSignalDescriptorMetadata(d.classes, d.capabilities, d.fidelity)
}

type signalDescription struct {
	order    []Signal
	bySignal map[Signal]signalDescriptor
}

const signalHostCapabilityMask = SignalHostCapabilityAbort

func (d signalDescription) compatibility(requirement signalRequirement, host SignalHostCapabilities) (signalCompatibility, error) {
	if host&^signalHostCapabilityMask != 0 {
		return signalCompatibility{}, errInvalidSignalSourceDescription
	}
	compatibility := signalCompatibility{
		availableHostCapabilities: host,
	}
	for _, signal := range requirement.signals {
		descriptor, ok := d.bySignal[signal]
		if !ok {
			compatibility.missingSignals = append(compatibility.missingSignals, signal)
			continue
		}
		compatibility.resolvedSignals = append(compatibility.resolvedSignals, signal)
		compatibility.missingSourceCapabilities |= requirement.sourceCapabilities &^ descriptor.capabilities
	}
	compatibility.missingHostCapabilities = requirement.hostCapabilities &^ host
	return compatibility, nil
}

// signalRequirement is the already-derived effective source/host requirement
// for one activation frontier. Policy interpretation owns derivation; this value
// only carries the settled signals and capability bits into compatibility
// validation.
type signalRequirement struct {
	signals            []Signal
	sourceCapabilities SignalSourceCapabilities
	hostCapabilities   SignalHostCapabilities
}

func acceptSignalRequirement(signals []Signal, sourceCapabilities SignalSourceCapabilities, hostCapabilities SignalHostCapabilities) (signalRequirement, error) {
	if sourceCapabilities&^signalSourceCapabilityMask != 0 {
		return signalRequirement{}, errInvalidSignalRequirement
	}
	if hostCapabilities&^signalHostCapabilityMask != 0 {
		return signalRequirement{}, errInvalidSignalRequirement
	}
	copied := append([]Signal(nil), signals...)
	for i, signal := range copied {
		if !signal.valid() {
			return signalRequirement{}, errInvalidSignalRequirement
		}
		for j := range i {
			if copied[j] == signal {
				return signalRequirement{}, errInvalidSignalRequirement
			}
		}
	}
	result := signalRequirement{
		signals:            copied,
		sourceCapabilities: sourceCapabilities,
		hostCapabilities:   hostCapabilities,
	}
	return result, nil
}

type signalCompatibility struct {
	resolvedSignals           []Signal
	missingSignals            []Signal
	missingSourceCapabilities SignalSourceCapabilities
	availableHostCapabilities SignalHostCapabilities
	missingHostCapabilities   SignalHostCapabilities
}

var errInvalidSignalSourceDeclaration = errors.New("cli: invalid signal source declaration")

type signalSourceInput[K comparable] interface {
	signalSourceDefinition() signalSourceDefinition[K]
}

type signalSourceDefinition[K comparable] struct {
	descriptors []SignalDescriptor[K]
	open        SignalOpen[K]
	subscribe   SignalSubscribe[K]
	reraise     SignalReraise[K]
	advanced    bool
}

func (s SignalSource[K]) signalSourceDefinition() signalSourceDefinition[K] {
	definition := signalSourceDefinition[K]{
		descriptors: s.Signals,
		open:        s.Open,
		reraise:     s.Reraise,
	}

	return definition
}

func (s SignalWatchSource[K]) signalSourceDefinition() signalSourceDefinition[K] {
	definition := signalSourceDefinition[K]{
		descriptors: s.Signals,
		subscribe:   s.Subscribe,
		reraise:     s.Reraise,
		advanced:    true,
	}

	return definition
}

type signalSourceScope[K comparable] struct {
	session *declarationSession
	values  map[K]Signal
	valid   bool
}

// Signal returns the Commandment semantic identity already established for k by
// this exact source registration. Unknown k invalidates the enclosing declaration.
func (s signalSourceScope[K]) Signal(k K) Signal {
	if !s.valid || s.session == nil {
		return Signal{}
	}
	signal, ok := s.values[k]
	if ok {
		return signal
	}
	s.session.useApplication(func(application *applicationDraft, _ *declarationDraft, _ commandRef) {
		application.invalidSignalDeclaration = true
	})
	return Signal{}
}

// Source installs one static signal source declaration into the root Definition.
// The returned source-scoped value performs lookup only; it never creates identities lazily.
func (s *Signals[C]) Source[K comparable, S signalSourceInput[K]](source S) signalSourceScope[K] {
	if s == nil || s.session == nil {
		return signalSourceScope[K]{}
	}
	definition := source.signalSourceDefinition()
	var scope signalSourceScope[K]
	s.session.useApplication(func(application *applicationDraft, draft *declarationDraft, command commandRef) {
		if draft == nil || command != draft.root {
			application.invalidSignalDeclaration = true
			return
		}
		scope = registerSignalSource(application, s.session, definition)
	})
	return scope
}

type erasedOrdinarySignalStream struct {
	receive func(context.Context) (SignalNotification[Signal], error)
	close   SignalClose
}

type erasedAdvancedSignalEvent struct {
	kind         SignalSubscriptionEventKind
	revision     SignalWatchRevision
	notification SignalNotification[Signal]
	err          error
}

type erasedAdvancedSignalSubscription struct {
	setWatch func(context.Context, SignalWatchRevision, []Signal) error
	next     func(<-chan struct{}) (erasedAdvancedSignalEvent, bool)
	close    SignalClose
}

// Accepted signal sources have exactly one host activation protocol. A stream
// returned by either protocol has its own distinct runtime lifetime.
type compiledSignalSourcePayload interface{ compiledSignalSourcePayload() }

type ordinaryCompiledSignalSource struct {
	open func(context.Context) (erasedOrdinarySignalStream, error)
}

type advancedCompiledSignalSource struct {
	subscribe func(context.Context, SignalWatchRevision, []Signal) (erasedAdvancedSignalSubscription, error)
}

func (ordinaryCompiledSignalSource) compiledSignalSourcePayload() {}
func (advancedCompiledSignalSource) compiledSignalSourcePayload() {}

type compiledSignalSource struct {
	id          uint64
	process     bool
	descriptors []signalDescriptor
	payload     compiledSignalSourcePayload
	reraise     func(context.Context, Signal) error
}

func registerSignalSource[K comparable](application *applicationDraft, session *declarationSession, definition signalSourceDefinition[K]) signalSourceScope[K] {
	result := signalSourceScope[K]{
		session: session,
	}
	advancedMissingActivation := definition.advanced && definition.subscribe == nil
	ordinaryMissingActivation := !definition.advanced && definition.open == nil
	if application == nil || len(definition.descriptors) == 0 || advancedMissingActivation || ordinaryMissingActivation {
		if application != nil {
			application.invalidSignalDeclaration = true
		}
		return result
	}

	descriptors := append([]SignalDescriptor[K](nil), definition.descriptors...)
	values := make(map[K]Signal, len(descriptors))
	native := make(map[Signal]K, len(descriptors))
	canonical := make([]signalDescriptor, 0, len(descriptors))
	var reraisable int
	for _, descriptor := range descriptors {
		if _, duplicate := values[descriptor.Signal]; duplicate ||
			!validSignalDescriptorMetadata(descriptor.Classes, descriptor.Capabilities, descriptor.Fidelity) {
			application.invalidSignalDeclaration = true
			return result
		}
		application.nextSignalID++
		semantic := Signal{
			id: application.nextSignalID,
		}
		values[descriptor.Signal] = semantic
		native[semantic] = descriptor.Signal
		if descriptor.Capabilities&SignalSourceCapabilityReraise != 0 {
			reraisable++
		}
		adapted, err := acceptSignalDescriptor(semantic, descriptor.Classes, descriptor.Reserved, descriptor.Capabilities, descriptor.Fidelity)
		if err != nil {
			application.invalidSignalDeclaration = true
			return result
		}
		canonical = append(canonical, adapted)
	}
	if (definition.reraise == nil) != (reraisable == 0) {
		application.invalidSignalDeclaration = true
		return result
	}

	record := compiledSignalSource{
		id:          uint64(len(application.signalSources) + 1),
		descriptors: canonical,
	}
	if definition.reraise != nil {
		reraiser := definition.reraise
		record.reraise = func(ctx context.Context, signal Signal) error {
			value, ok := native[signal]
			if !ok {
				return errInvalidSignalSourceDeclaration
			}
			return reraiser(ctx, value)
		}
	}
	if definition.advanced {
		subscribe := advancedSignalSourceSubscribe(definition.subscribe, values, native)
		record.payload = advancedCompiledSignalSource{
			subscribe: subscribe,
		}
	} else {
		open := ordinarySignalSourceOpen(definition.open, values)
		record.payload = ordinaryCompiledSignalSource{
			open: open,
		}
	}
	application.signalSources = append(application.signalSources, record)
	result.values = values
	result.valid = true
	return result
}

func ordinarySignalSourceOpen[K comparable](open SignalOpen[K], values map[K]Signal) func(context.Context) (erasedOrdinarySignalStream, error) {
	return func(ctx context.Context) (erasedOrdinarySignalStream, error) {
		stream, err := open(ctx)
		if err != nil {
			return erasedOrdinarySignalStream{}, err
		}
		if stream.Receive == nil {
			if stream.Close != nil {
				closeErr := stream.Close()
				failure := errors.Join(errInvalidSignalSourceDeclaration, closeErr)
				return erasedOrdinarySignalStream{}, failure
			}
			return erasedOrdinarySignalStream{}, errInvalidSignalSourceDeclaration
		}
		receive := func(ctx context.Context) (SignalNotification[Signal], error) {
			notification, receiveErr := stream.Receive(ctx)
			if receiveErr != nil {
				return SignalNotification[Signal]{}, receiveErr
			}
			semantic, ok := values[notification.Signal]
			if !ok {
				return SignalNotification[Signal]{}, errInvalidSignalSourceDeclaration
			}
			sender := cloneSignalSender(notification.Sender)
			signalNotification := SignalNotification[Signal]{
				Signal:     semantic,
				Origin:     notification.Origin,
				Sender:     sender,
				ObservedAt: notification.ObservedAt,
			}
			return signalNotification, nil
		}
		result := erasedOrdinarySignalStream{
			receive: receive,
			close:   stream.Close,
		}
		return result, nil
	}
}

func advancedSignalSourceSubscribe[K comparable](subscribe SignalSubscribe[K], values map[K]Signal, native map[Signal]K) func(context.Context, SignalWatchRevision, []Signal) (erasedAdvancedSignalSubscription, error) {
	return func(callCtx context.Context, revision SignalWatchRevision, watched []Signal) (erasedAdvancedSignalSubscription, error) {
		nativeWatch, ok := nativeSignalWatch(watched, native)
		if !ok {
			return erasedAdvancedSignalSubscription{}, errInvalidSignalSourceDeclaration
		}
		subscription, err := subscribe(callCtx, revision, nativeWatch)
		if err != nil {
			return erasedAdvancedSignalSubscription{}, err
		}
		if subscription.Events == nil {
			if subscription.Close != nil {
				closeErr := subscription.Close()
				failure := errors.Join(errInvalidSignalSourceDeclaration, closeErr)
				return erasedAdvancedSignalSubscription{}, failure
			}
			return erasedAdvancedSignalSubscription{}, errInvalidSignalSourceDeclaration
		}
		setWatch := advancedSignalSetWatch(subscription.SetWatch, native)
		next := advancedSignalEventReader(subscription.Events, values)
		result := erasedAdvancedSignalSubscription{
			setWatch: setWatch,
			next:     next,
			close:    subscription.Close,
		}
		return result, nil
	}
}

// advancedSignalEventReader adapts the source-owned channel in the activation's
// single reader. After host Close settles, drain already available events but
// never wait for new work. Cancellation alone is not a terminal error cutoff.
func advancedSignalEventReader[K comparable](source <-chan SignalSubscriptionEvent[K], values map[K]Signal) func(<-chan struct{}) (erasedAdvancedSignalEvent, bool) {
	return func(closed <-chan struct{}) (erasedAdvancedSignalEvent, bool) {
		var event SignalSubscriptionEvent[K]
		var ok bool
		select {
		case event, ok = <-source:
		case <-closed:
			select {
			case event, ok = <-source:
			default:
				return erasedAdvancedSignalEvent{}, false
			}
		}
		if !ok {
			return erasedAdvancedSignalEvent{}, false
		}
		erased := erasedAdvancedSignalEvent{
			kind:     event.Kind,
			revision: event.Revision,
			err:      event.Err,
		}
		if event.Kind == SignalSubscriptionEventNotification {
			semantic, found := values[event.Notification.Signal]
			if !found {
				erased = erasedAdvancedSignalEvent{
					kind: SignalSubscriptionEventFailure,
					err:  errInvalidSignalSourceDeclaration,
				}
			} else {
				sender := cloneSignalSender(event.Notification.Sender)
				erased.notification = SignalNotification[Signal]{
					Signal:     semantic,
					Origin:     event.Notification.Origin,
					Sender:     sender,
					ObservedAt: event.Notification.ObservedAt,
				}
			}
		}
		return erased, true
	}
}

func advancedSignalSetWatch[K comparable](set SignalSetWatch[K], native map[Signal]K) func(context.Context, SignalWatchRevision, []Signal) error {
	if set == nil {
		return nil
	}
	return func(ctx context.Context, revision SignalWatchRevision, watched []Signal) error {
		translated, ok := nativeSignalWatch(watched, native)
		if !ok {
			return errInvalidSignalSourceDeclaration
		}
		return set(ctx, revision, translated)
	}
}

func nativeSignalWatch[K comparable](signals []Signal, native map[Signal]K) ([]K, bool) {
	result := make([]K, 0, len(signals))
	for _, signal := range signals {
		value, ok := native[signal]
		if !ok {
			return nil, false
		}
		result = append(result, value)
	}
	return result, true
}

func validSignalDescriptorMetadata(classes SignalClass, capabilities SignalSourceCapabilities, fidelity SignalSourceDeliveryFidelity) bool {
	if classes&^signalClassMask != 0 {
		return false
	}
	if capabilities&^signalSourceCapabilityMask != 0 {
		return false
	}
	return fidelity == SignalSourceDeliveryFidelityExact || fidelity == SignalSourceDeliveryFidelityCoalesced
}

func cloneSignalSender(sender *SignalSender) *SignalSender {
	if sender == nil {
		return nil
	}
	return new(*sender)
}

func freezeCompiledSignalSources(sources []compiledSignalSource) []compiledSignalSource {
	result := append([]compiledSignalSource(nil), sources...)
	for i := range result {
		result[i].descriptors = append([]signalDescriptor(nil), result[i].descriptors...)
	}
	return result
}

func availableSignalSources(sources []compiledSignalSource, includeProcess bool) []compiledSignalSource {
	result := make([]compiledSignalSource, 0, len(sources))
	for _, source := range sources {
		if source.process && !includeProcess {
			continue
		}
		result = append(result, source)
	}
	return result
}

func describeSignalSources(sources []compiledSignalSource) (signalDescription, error) {
	var total int
	for _, source := range sources {
		total += len(source.descriptors)
	}
	if total == 0 {
		return signalDescription{}, nil
	}
	order := make([]Signal, 0, total)
	bySignal := make(map[Signal]signalDescriptor, total)
	for _, source := range sources {
		for _, descriptor := range source.descriptors {
			if !descriptor.Valid() {
				err := signalSourceDescriptionError{
					cause: errInvalidSignalSourceDescription,
				}
				return signalDescription{}, err
			}
			if _, duplicate := bySignal[descriptor.signal]; duplicate {
				err := signalSourceDescriptionError{
					cause: errInvalidSignalSourceDescription,
				}
				return signalDescription{}, err
			}
			bySignal[descriptor.signal] = descriptor
			order = append(order, descriptor.signal)
		}
	}
	description := signalDescription{
		order:    order,
		bySignal: bySignal,
	}
	return description, nil
}

func sourceForSignal(sources []compiledSignalSource, signal Signal) (compiledSignalSource, bool) {
	for _, source := range sources {
		for _, descriptor := range source.descriptors {
			if descriptor.signal == signal {
				return source, true
			}
		}
	}
	return compiledSignalSource{}, false
}

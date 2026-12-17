package cli

import (
	"context"
	"errors"
	"io"
	"iter"
	"slices"
	"sync"
	"time"
)

type executionConfigurations struct {
	values    map[CommandID]any
	handedOff bool
}

func prepareExecutionConfigurations(model *model, path []CommandID) (*executionConfigurations, bool) {
	if len(path) == 0 {
		return nil, false
	}
	values := make(map[CommandID]any, len(path))
	for _, command := range path {
		if !command.present() {
			return nil, false
		}
		if _, duplicate := values[command]; duplicate {
			return nil, false
		}
		record, ok := model.Command(command)
		if !ok {
			return nil, false
		}
		configuration, ok := record.newConfiguration()
		if !ok {
			return nil, false
		}
		values[command] = configuration
	}
	configurations := &executionConfigurations{
		values: values,
	}
	return configurations, true
}

func (c *executionConfigurations) configuration(command CommandID) (any, bool) {
	if c == nil {
		return nil, false
	}
	if c.handedOff {
		return nil, false
	}
	if !command.present() {
		return nil, false
	}
	configuration, ok := c.values[command]
	return configuration, ok && configuration != nil
}

func (c *executionConfigurations) handoff() {
	if c == nil || c.handedOff {
		panic("cli: invalid execution configuration handoff")
	}
	c.handedOff = true
	c.values = nil
}

// Handler is the selected command's innermost application execution callback. It receives the
// invocation-local live configuration after execution access is realized and returns an ordinary
// application error.
type Handler[C any] func(context.Context, *C) error

// MiddlewareNext synchronously admits the next execution stage. It is non-nil, one-shot,
// callback-scoped, and must not be retained or invoked concurrently or after its middleware
// returns.
type MiddlewareNext = func(context.Context) error

// Middleware is application execution middleware over the invocation-local live configuration.
// Declaration order is outer-to-inner, and a middleware either calls next exactly once and returns
// after it settles or returns a non-nil application error without calling next.
type Middleware[C any] func(context.Context, *C, MiddlewareNext) error

func (s *staticAcceptance) stageExecution(rootExecution commandExecution) {
	if s == nil {
		panic("cli: nil static acceptance state")
	}
	var rootAccess []accessDefinition
	accessByCommand := make([][]accessDefinition, len(s.plan.records))
	for index := range len(s.plan.records) {
		record := s.plan.records[index]
		if record.kind != declarationRecordAccess {
			continue
		}
		access := s.plan.draft.accesses.entries[record.familyIndex].value
		value := accessDefinition{
			kind:    access.kind,
			source:  access.source,
			target:  access.target,
			prepare: access.prepare,
		}
		if record.commandIndex == -1 {
			rootAccess = append(rootAccess, value)
			continue
		}
		if record.commandIndex < 0 || record.commandIndex >= len(s.plan.records) {
			panic("cli: validated static access has invalid command index")
		}
		accessByCommand[record.commandIndex] = append(accessByCommand[record.commandIndex], value)
	}
	if len(rootAccess) != 0 {
		access, valid := prepareExecutionAccess(rootAccess, s)
		if !valid {
			panic("cli: validated root access cannot be accepted")
		}
		s.candidate.CommandAccess(s.root, access, 0)
	}
	for index, declarations := range accessByCommand {
		if len(declarations) == 0 {
			continue
		}
		command := s.mustCommand(index)
		access, valid := prepareExecutionAccess(declarations, s)
		if !valid {
			panic("cli: validated command access cannot be accepted")
		}
		position := s.plan.positionFor(index)
		s.candidate.CommandAccess(command, access, position)
	}
	s.candidate.CommandExecution(s.root, rootExecution, 0)
	for index := range len(s.plan.records) {
		record := s.plan.records[index]
		if record.kind != declarationRecordCommand {
			continue
		}
		command := s.mustCommand(index)
		value := s.plan.draft.commands.entries[record.familyIndex].value
		execution := acceptCommandExecution(value.middleware, value.handler)
		position := s.plan.positionFor(index)
		s.candidate.CommandExecution(command, execution, position)
	}
}

type commandHandler func(context.Context, any) error

type commandMiddleware func(context.Context, any, func(context.Context) error) error

// commandExecution is the immutable erased execution composition declared for
// one exact command. It preserves declaration order and exact typed callback
// behavior without making mutable configuration semantic authority.
type commandExecution struct {
	middleware []commandMiddleware
	handler    commandHandler
}

func acceptCommandExecution(middleware []commandMiddleware, handler commandHandler) commandExecution {
	for _, middleware := range middleware {
		if middleware == nil {
			panic("semantic: nil command middleware")
		}
	}
	execution := commandExecution{
		middleware: append([]commandMiddleware(nil), middleware...),
		handler:    handler,
	}
	return execution
}

func (e commandExecution) Handler() (commandHandler, bool) {
	return e.handler, e.handler != nil
}

func (e commandExecution) Runnable() bool { return e.handler != nil }

func (p preparedExecution) run(ctx context.Context, onCleanup func()) error {
	if ctx == nil || p.handler == nil {
		panic("cli: invalid prepared execution")
	}

	var cleanupOnce sync.Once
	beginCleanup := func() {
		if onCleanup != nil {
			cleanupOnce.Do(onCleanup)
		}
	}
	downstream := func(callCtx context.Context) error {
		err := p.handler(callCtx)
		beginCleanup()
		return err
	}
	for _, middleware := range slices.Backward(p.middleware) {
		next := downstream
		downstream = func(callCtx context.Context) error {
			return executePreparedMiddleware(callCtx, middleware, next, beginCleanup, p.presentation)
		}
	}
	return downstream(ctx)
}

func executePreparedMiddleware(ctx context.Context, middleware boundMiddleware, downstream func(context.Context) error, beginCleanup func(), presentation *frameworkPresentationState) error {
	state := prepareContinuationState(presentation)
	next := func(supplied context.Context) error {
		return state.call(ctx, supplied, downstream)
	}
	var called bool
	var downstreamErr, protocolErr error
	middlewareErr := func() error {
		// Settlement is callback-scoped, not normal-return-scoped. Expiring the
		// continuation before panic unwinds prevents a retained token from
		// admitting work after the callback has exited.
		defer func() {
			called, downstreamErr, protocolErr = state.finish()
		}()
		return middleware(ctx, next)
	}()
	if !called && beginCleanup != nil {
		beginCleanup()
	}
	if !called && middlewareErr == nil && protocolErr == nil {
		protocolErr = middlewareProtocolFailure(presentation)
	}
	return preserveMiddlewareErrors(protocolErr, downstreamErr, middlewareErr)
}

// continuationState owns one middleware continuation token. The erased live
// execution path is the only chain executor; this state enforces exactly-once,
// non-nil-context, no-escape, and unwind-settlement semantics.
type continuationState struct {
	mu sync.Mutex

	presentation  *frameworkPresentationState
	used          bool
	active        bool
	expired       bool
	called        bool
	downstreamErr error
	protocolErr   error
	done          chan struct{}
}

func prepareContinuationState(presentation *frameworkPresentationState) *continuationState {
	state := &continuationState{
		presentation: presentation,
		done:         make(chan struct{}),
	}
	return state
}

func (s *continuationState) call(authoritative, supplied context.Context, downstream func(context.Context) error) error {
	s.mu.Lock()
	if s.expired {
		err := s.recordViolationLocked()
		s.mu.Unlock()
		return err
	}
	if s.used {
		err := s.recordViolationLocked()
		s.mu.Unlock()
		return err
	}
	s.used = true
	if supplied == nil {
		err := s.recordViolationLocked()
		s.mu.Unlock()
		return err
	}
	s.active = true
	s.called = true
	s.mu.Unlock()

	linked, release := linkCancellation(authoritative, supplied)
	var err error
	defer func() {
		release()
		s.mu.Lock()
		s.active = false
		close(s.done)
		s.mu.Unlock()
	}()
	err = downstream(linked)
	s.mu.Lock()
	s.downstreamErr = err
	s.mu.Unlock()
	return err
}

func (s *continuationState) finish() (bool, error, error) {
	s.mu.Lock()
	s.expired = true
	active := s.active
	if active {
		_ = s.recordViolationLocked()
	}
	s.mu.Unlock()

	// If middleware returned while an admitted downstream call is still active,
	// settle that work before determining the invocation result.
	if active {
		<-s.done
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	return s.called, s.downstreamErr, s.protocolErr
}

func (s *continuationState) recordViolationLocked() error {
	if s.protocolErr == nil {
		s.protocolErr = middlewareProtocolFailure(s.presentation)
	}
	return s.protocolErr
}

// errMiddlewareProtocol identifies malformed continuation use without
// constructing a separate private error type for each occurrence.
var errMiddlewareProtocol = errors.New("commandment: middleware protocol violation")

func middlewareProtocolFailure(presentation *frameworkPresentationState) error {
	failure := payload{
		Diagnostics: []diagnostic{{
			Code:             string(DiagnosticMiddlewareProtocolViolation),
			Message:          "middleware protocol violation",
			FrameworkMessage: true,
		}},
		Presentation: presentation,
	}
	return retainDiagnosticFailure(failure, errMiddlewareProtocol)
}

// continuationDeadline exposes an earlier authoritative deadline on a context
// whose values and cancellation remain those of the supplied child. The actual
// cancellation still comes from the authoritative context; this wrapper adds
// deadline metadata only and introduces no second timer.
type continuationDeadline struct {
	context.Context //nolint:containedctx // Context wrapper exposing an earlier authoritative deadline.

	deadline time.Time
}

func (c continuationDeadline) Deadline() (time.Time, bool) { return c.deadline, true }

func linkCancellation(authoritative, supplied context.Context) (context.Context, func()) {
	ctx, cancel := context.WithCancelCause(supplied)
	propagate := func() {
		// Cancel with the cause actually established by the authoritative
		// context. A bare cancellation remains context.Canceled; do not invent
		// an application cause for it.
		cause := context.Cause(authoritative)
		cancel(cause)
	}
	stop := context.AfterFunc(authoritative, propagate)
	if authoritative.Err() != nil {
		// An invocation may already be canceled when a middleware admits its
		// next stage. Apply that established fact before downstream observes the
		// linked context.
		propagate()
	}
	linked := ctx
	if deadline, ok := authoritative.Deadline(); ok {
		suppliedDeadline, suppliedHasDeadline := supplied.Deadline()
		if !suppliedHasDeadline || deadline.Before(suppliedDeadline) {
			linked = continuationDeadline{
				Context:  ctx,
				deadline: deadline,
			}
		}
	}
	return linked, func() {
		stop()
		cancel(nil)
	}
}

func preserveMiddlewareErrors(protocol, downstream, middleware error) error {
	var independent []error
	if protocol != nil {
		independent = append(independent, protocol)
	}
	if downstream != nil {
		if middleware == nil {
			independent = append(independent, downstream)
			return joinOrdered(independent...)
		}
		if exactBranchContains(middleware, downstream) {
			independent = append(independent, middleware)
			return joinOrdered(independent...)
		}
		independent = append(independent, downstream, middleware)
		return joinOrdered(independent...)
	}
	if middleware != nil {
		independent = append(independent, middleware)
	}
	return joinOrdered(independent...)
}

// exactBranchContains proves branch identity only through exact comparable
// error values reachable by ordinary single/multi-unwrapping. Custom Is
// equivalence is intentionally insufficient to erase a preserved branch.
func exactBranchContains(root, target error) bool {
	if root == nil || target == nil {
		return false
	}
	// This is the separate containment proof allowance, not ExitCode eligibility.
	const maximumContainmentOccurrences = 65536
	var found bool
	visit := func(current error, _ int) errorVisit {
		if exactErrorIdentity(current, target) {
			found = true
			return errorVisitStop
		}
		return errorVisitDescend
	}
	walkErrorBranches(root, maximumContainmentOccurrences, errorTraversalProof, visit)
	return found
}

type boundMiddleware func(context.Context, MiddlewareNext) error

type preparedExecution struct {
	middleware   []boundMiddleware
	handler      func(context.Context) error
	presentation *frameworkPresentationState
}

func prepareExecutionAccess(declarations []accessDefinition, resolver destinationAcceptanceResolver) (executionAccess, bool) {
	var access executionAccess
	for _, declaration := range declarations {
		if !declaration.target.Valid() {
			return executionAccess{}, false
		}
		if !declaration.kind.isValue() {
			continue
		}
		if resolver == nil {
			return executionAccess{}, false
		}
		source, ok := resolver.ValueID(declaration.source)
		if !ok || !source.present() {
			return executionAccess{}, false
		}
		if access.overlaps(declaration.target) {
			access.invalid = true
		}
		binding := acceptExecutionAccessValue(source, declaration.target, declaration.prepare)
		switch declaration.kind {
		case accessDeclarationValue:
			access.values = append(access.values, binding)
		case accessDeclarationOptionalValue:
			access.optionalValues = append(access.optionalValues, binding)
		case accessDeclarationValueState:
			access.valueStates = append(access.valueStates, binding)
		case accessDeclarationInvalid,
			accessDeclarationLocale,
			accessDeclarationCommandSelection,
			accessDeclarationCommandPath,
			accessDeclarationWorkingDirectory,
			accessDeclarationStdin,
			accessDeclarationStdout,
			accessDeclarationStderr:
		}
	}
	for _, declaration := range declarations {
		if declaration.kind.isFacility() {
			access = access.bindFacility(declaration.kind, declaration.target)
		}
	}
	return access, true
}

type accessDefinition struct {
	kind    accessDeclarationKind
	source  destinationIdentity
	target  configurationBinding
	prepare executionAccessPrepare
}

// OptionalValue distinguishes a present value from semantic absence; Present remains true even when
// Value is a Go zero value or nil.
type OptionalValue[T any] struct {
	Value   T
	Present bool
}

// ExecutionAccess is the detached declaration summary of passive access a command requires before
// application execution. Value ID slices retain deterministic canonical order within their
// categories; its zero value means no declared access.
type ExecutionAccess struct {
	Values         []ValueID
	OptionalValues []ValueID
	ValueStates    []ValueID

	Locale           bool
	CommandSelection bool
	CommandPath      bool
	WorkingDirectory bool

	Stdin  bool
	Stdout bool
	Stderr bool
}

// accessCapability is the command-scoped fluent surface behind CommandBuilder.Access. Its methods
// declare values or invocation facilities to populate into the command configuration atomically
// before middleware or handlers begin.
type accessCapability[C any] struct {
	config  *C
	session *declarationSession
	profile grammarProfileCaseRef
}

type accessDeclarationKind uint8

const (
	accessDeclarationInvalid accessDeclarationKind = iota
	accessDeclarationValue
	accessDeclarationOptionalValue
	accessDeclarationValueState
	accessDeclarationLocale
	accessDeclarationCommandSelection
	accessDeclarationCommandPath
	accessDeclarationWorkingDirectory
	accessDeclarationStdin
	accessDeclarationStdout
	accessDeclarationStderr
)

func (k accessDeclarationKind) valid() bool {
	return k.isValue() || k.isFacility()
}

func (k accessDeclarationKind) isValue() bool {
	switch k {
	case accessDeclarationValue, accessDeclarationOptionalValue, accessDeclarationValueState:
		return true
	case accessDeclarationInvalid,
		accessDeclarationLocale,
		accessDeclarationCommandSelection,
		accessDeclarationCommandPath,
		accessDeclarationWorkingDirectory,
		accessDeclarationStdin,
		accessDeclarationStdout,
		accessDeclarationStderr:
		return false
	default:
		return false
	}
}

func (k accessDeclarationKind) isFacility() bool {
	switch k {
	case accessDeclarationLocale,
		accessDeclarationCommandSelection,
		accessDeclarationCommandPath,
		accessDeclarationWorkingDirectory,
		accessDeclarationStdin,
		accessDeclarationStdout,
		accessDeclarationStderr:
		return true
	case accessDeclarationInvalid,
		accessDeclarationValue,
		accessDeclarationOptionalValue,
		accessDeclarationValueState:
		return false
	default:
		return false
	}
}

func (k accessDeclarationKind) requiresStrictAncestor() bool {
	return k == accessDeclarationValue || k == accessDeclarationOptionalValue
}

// Value declares a required execution dependency on source and snapshots its finalized value into
// target before application execution.
func (a accessCapability[C]) Value[O, T any](source destinationLike[O, T], target *T) {
	prepare := func(raw any, present bool) (any, bool) {
		if !present {
			return nil, false
		}
		typed, ok := raw.(T)
		if !ok {
			return nil, false
		}
		return snapshotMutableValue(typed), true
	}
	handle := destinationHandleOf(source)
	a.stageValue(accessDeclarationValue, handle, target, prepare)
}

// OptionalValue declares absence-tolerant access to source. Resolved absence produces Present
// false; a real value produces Present true, while source failure or blocking remains failure or
// blocking.
func (a accessCapability[C]) OptionalValue[O, T any](source destinationLike[O, T], target *OptionalValue[T]) {
	prepare := func(raw any, present bool) (any, bool) {
		if !present {
			return OptionalValue[T]{}, true
		}
		typed, ok := raw.(T)
		if !ok {
			return nil, false
		}
		snapshot, ok := snapshotMutableValue(typed).(T)
		if !ok {
			return nil, false
		}
		value := OptionalValue[T]{
			Value:   snapshot,
			Present: true,
		}
		return value, true
	}
	handle := destinationHandleOf(source)
	a.stageValue(accessDeclarationOptionalValue, handle, target, prepare)
}

// ValueState declares observational access to the finalized state of source without creating a
// resolution dependency or changing scheduling.
func (a accessCapability[C]) ValueState[O, T any](source destinationLike[O, T], target *OptionalValue[ValueState]) {
	prepare := func(raw any, present bool) (any, bool) {
		if !present {
			return OptionalValue[ValueState]{}, true
		}
		state, ok := raw.(ValueState)
		if !ok {
			return nil, false
		}
		value := OptionalValue[ValueState]{
			Value:   state,
			Present: true,
		}
		return value, true
	}
	handle := destinationHandleOf(source)
	a.stageValue(accessDeclarationValueState, handle, target, prepare)
}

// Locale populates target with the finalized effective invocation locale before application
// execution.
func (a accessCapability[C]) Locale(target *Locale) {
	a.stageFacility(accessDeclarationLocale, target)
}

// CommandSelection populates target with a detached snapshot of the finalized effective command
// selection.
func (a accessCapability[C]) CommandSelection(target *CommandSelection) {
	a.stageFacility(accessDeclarationCommandSelection, target)
}

// CommandPath populates target with a detached canonical command name path,
// including the application name, before application execution.
func (a accessCapability[C]) CommandPath(target *[]string) {
	a.stageFacility(accessDeclarationCommandPath, target)
}

// WorkingDirectory populates target with the effective invocation-relative working directory.
func (a accessCapability[C]) WorkingDirectory(target *string) {
	a.stageFacility(accessDeclarationWorkingDirectory, target)
}

// Stdin populates target with the effective borrowed invocation input facility; it does not
// strengthen the facility's existing nil or lifetime guarantees.
func (a accessCapability[C]) Stdin(target *io.Reader) {
	a.stageFacility(accessDeclarationStdin, target)
}

// Stdout populates target with the effective borrowed invocation output facility; it does not
// strengthen the facility's existing nil or lifetime guarantees.
func (a accessCapability[C]) Stdout(target *io.Writer) {
	a.stageFacility(accessDeclarationStdout, target)
}

// Stderr populates target with the effective borrowed invocation error-output facility; it does not
// strengthen the facility's existing nil or lifetime guarantees.
func (a accessCapability[C]) Stderr(target *io.Writer) {
	a.stageFacility(accessDeclarationStderr, target)
}

func (a accessCapability[C]) stageValue[T any](kind accessDeclarationKind, source *destinationHandle, target *T, prepare executionAccessPrepare) {
	binding, ok := bindConfigurationStorage(a.config, target)
	valid := ok
	if valid {
		valid = source != nil
	}
	if valid {
		valid = prepare != nil
	}
	access := accessDraft{
		kind:    kind,
		target:  binding,
		prepare: prepare,
		valid:   valid,
	}
	a.session.stageAccess(a.profile, access, source)
}

func (a accessCapability[C]) stageFacility[T any](kind accessDeclarationKind, target *T) {
	binding, ok := bindConfigurationStorage(a.config, target)
	access := accessDraft{
		kind:   kind,
		target: binding,
		valid:  ok,
	}
	a.session.stageAccess(a.profile, access, nil)
}

func (s *declarationSession) stageAccess(profile grammarProfileCaseRef, access accessDraft, source *destinationHandle) {
	draft, command, release := s.acquire()
	defer release()
	if source != nil {
		identity, ok := draft.captureDestination(source)
		access.source = identity
		if access.valid {
			access.valid = ok
		}
	}
	access.position = draft.nextPosition()
	access.command = command
	access.profile = profile
	draft.accesses.append(draft, access)
}

func (d *declarationDraft) captureDestination(destination *destinationHandle) (destinationIdentity, bool) {
	if d == nil || destination == nil {
		return nil, false
	}
	identity := destination.currentIdentity()
	switch identity := identity.(type) {
	case stagedDestinationIdentity:
		if _, ok := d.destinations.resolve(d, identity.ref); ok {
			return identity, true
		}
		if id, ok := d.localBindings.resolve(identity.ref); ok {
			binding := destinationBinding{
				birth: identity.ref,
				scope: d.scope,
				id:    id,
			}
			return binding, true
		}
		return nil, false
	case acceptedDestinationIdentity:
		if !identity.id.present() || !d.scope.includes(identity.scope) {
			return nil, false
		}
		if d.localBindings != nil {
			if !d.localBindings.contains(destinationBinding(identity)) {
				return nil, false
			}
			binding := destinationBinding{
				birth: identity.birth,
				scope: d.scope,
				id:    identity.id,
			}
			return binding, true
		}
		return destinationBinding(identity), true
	default:
		return nil, false
	}
}

// executionAccessPrepare adapts one exact erased execution-access value relationship.
// Source semantic identity and target typed storage binding are both fixed at
// compilation; no runtime lookup rediscovers either relationship.
type executionAccessPrepare func(value any, present bool) (any, bool)

type executionAccessValue struct {
	source  ValueID
	target  configurationBinding
	prepare executionAccessPrepare
}

func acceptExecutionAccessValue(source ValueID, target configurationBinding, prepare executionAccessPrepare) executionAccessValue {
	result := executionAccessValue{
		source:  source,
		target:  target,
		prepare: prepare,
	}
	if !result.Valid() {
		panic("semantic: invalid execution access value")
	}
	return result
}

func (v executionAccessValue) Prepare(raw any, present bool) (any, bool) {
	if !v.Valid() {
		return nil, false
	}
	return v.prepare(raw, present)
}

func (v executionAccessValue) Valid() bool {
	if !v.source.present() {
		return false
	}
	if !v.target.Valid() {
		return false
	}
	return v.prepare != nil
}

// executionAccess is the immutable private declaration/realization plan for one
// command. Facility bindings intentionally remain separate because no public
// heterogeneous declaration order exists across access categories.
type executionAccess struct {
	values         []executionAccessValue
	optionalValues []executionAccessValue
	valueStates    []executionAccessValue

	locale           configurationBinding
	commandSelection configurationBinding
	commandPath      configurationBinding
	workingDirectory configurationBinding
	stdin            configurationBinding
	stdout           configurationBinding
	stderr           configurationBinding
	invalid          bool
}

func (a executionAccess) snapshot() executionAccess {
	a.values = append([]executionAccessValue(nil), a.values...)
	a.optionalValues = append([]executionAccessValue(nil), a.optionalValues...)
	a.valueStates = append([]executionAccessValue(nil), a.valueStates...)
	return a
}

// bindFacility selects the actual facility slot and applies the one overlap
// invariant to that declaration before replacing its staged binding.
func (a executionAccess) bindFacility(kind accessDeclarationKind, binding configurationBinding) executionAccess {
	var slot *configurationBinding
	switch kind {
	case accessDeclarationLocale:
		slot = &a.locale
	case accessDeclarationCommandSelection:
		slot = &a.commandSelection
	case accessDeclarationCommandPath:
		slot = &a.commandPath
	case accessDeclarationWorkingDirectory:
		slot = &a.workingDirectory
	case accessDeclarationStdin:
		slot = &a.stdin
	case accessDeclarationStdout:
		slot = &a.stdout
	case accessDeclarationStderr:
		slot = &a.stderr
	default:
		panic("cli: invalid execution facility")
	}
	if slot.Valid() || a.overlaps(binding) {
		a.invalid = true
	}
	*slot = binding
	return a
}

func (a executionAccess) project() ExecutionAccess {
	localeValid := a.locale.Valid()
	commandSelectionValid := a.commandSelection.Valid()
	workingDirectoryValid := a.workingDirectory.Valid()
	stdinValid := a.stdin.Valid()
	stdoutValid := a.stdout.Valid()
	stderrValid := a.stderr.Valid()
	result := ExecutionAccess{
		Locale:           localeValid,
		CommandSelection: commandSelectionValid,
		CommandPath:      a.commandPath.Valid(),
		WorkingDirectory: workingDirectoryValid,
		Stdin:            stdinValid,
		Stdout:           stdoutValid,
		Stderr:           stderrValid,
	}
	if len(a.values) > 0 {
		result.Values = make([]ValueID, len(a.values))
		for i, value := range a.values {
			result.Values[i] = value.source
		}
	}
	if len(a.optionalValues) > 0 {
		result.OptionalValues = make([]ValueID, len(a.optionalValues))
		for i, value := range a.optionalValues {
			result.OptionalValues[i] = value.source
		}
	}
	if len(a.valueStates) > 0 {
		result.ValueStates = make([]ValueID, len(a.valueStates))
		for i, value := range a.valueStates {
			result.ValueStates[i] = value.source
		}
	}
	return result
}

func (a executionAccess) Valid() bool { return !a.invalid }

// bindings streams the canonical category order; a scalar overlap query
// does not need a detached binding population.
func (a executionAccess) bindings() iter.Seq[configurationBinding] {
	iterate := func(yield func(configurationBinding) bool) {
		for _, values := range [][]executionAccessValue{a.values, a.optionalValues, a.valueStates} {
			for _, value := range values {
				if !yield(value.target) {
					return
				}
			}
		}
		for _, binding := range []configurationBinding{a.locale, a.commandSelection, a.commandPath, a.workingDirectory, a.stdin, a.stdout, a.stderr} {
			if binding.Valid() && !yield(binding) {
				return
			}
		}
	}
	return iterate
}

func (a executionAccess) overlaps(binding configurationBinding) bool {
	for existing := range a.bindings() {
		if existing.overlaps(binding) {
			return true
		}
	}
	return false
}

func (a executionAccess) Empty() bool {
	if len(a.values) != 0 || len(a.optionalValues) != 0 || len(a.valueStates) != 0 {
		return false
	}
	if a.locale.Valid() || a.commandSelection.Valid() || a.commandPath.Valid() || a.workingDirectory.Valid() {
		return false
	}
	if a.stdin.Valid() || a.stdout.Valid() || a.stderr.Valid() {
		return false
	}
	return true
}

var errExecutionAccessPreparation = errors.New("cli: execution access preparation failed")

type executionAccessWrite struct {
	configuration any
	binding       configurationBinding
	value         any
}

// realizeExecutionAccess prepares every declared passive execution projection
// from finalized invocation truth before mutating application-visible
// configuration storage. Only after the complete selected-path plan is
// prepared successfully are the staged writes committed.
func realizeExecutionAccess(snapshot *runState, model *model, grammar grammarResult, values valueAnalysis) (Locale, error) {
	selection := grammar.Selection.public()
	selector, err := resolvedLocaleSelector(model, grammar, values)
	if err != nil {
		return "", errExecutionAccessPreparation
	}
	application := model.Application()
	locale, err := selectEffectiveLocale(string(snapshot.invocation.input.locale), string(selector), application.localization.source)
	if err != nil {
		return "", errExecutionAccessPreparation
	}

	workingDirectory := snapshot.invocation.input.workingDirectory

	var writes []executionAccessWrite
	for _, command := range grammar.Selection.Path {
		record, ok := model.Command(command)
		if !ok {
			return "", errExecutionAccessPreparation
		}
		configuration, ok := snapshot.configurations.configuration(command)
		if !ok {
			return "", errExecutionAccessPreparation
		}

		for _, destination := range model.DestinationsForCommand(command) {
			resolution, resolved := values.Destinations[destination.meta.id]
			if !resolved || resolution.State != destinationStateResolved {
				continue
			}
			binding, ok := destination.Binding()
			if !ok {
				return "", errExecutionAccessPreparation
			}
			definition, ok := destination.Definition()
			if !ok {
				return "", errExecutionAccessPreparation
			}
			value, ok := definition.Snapshot(resolution.Value)
			if !ok {
				return "", errExecutionAccessPreparation
			}
			write := executionAccessWrite{
				configuration: configuration,
				binding:       binding,
				value:         value,
			}
			writes = append(writes, write)
		}

		access := record.access
		if access.Empty() {
			continue
		}

		for _, item := range access.values {
			resolution, ok := values.Destinations[item.source]
			if !ok || resolution.State != destinationStateResolved {
				return "", errExecutionAccessPreparation
			}
			value, ok := item.Prepare(resolution.Value, true)
			if !ok {
				return "", errExecutionAccessPreparation
			}
			writes = appendExecutionFacilityWrite(writes, configuration, item.target, value)
		}

		for _, item := range access.optionalValues {
			resolution, ok := values.Destinations[item.source]
			if !ok {
				return "", errExecutionAccessPreparation
			}
			var raw any
			var present bool
			switch resolution.State {
			case destinationStateResolved:
				raw, present = resolution.Value, true
			case destinationStateAbsent, destinationStateInactive:
				// Resolved semantic absence is the only tolerated missing value.
			case destinationStateFailed,
				destinationStateBlocked,
				destinationStateInvalid:
				return "", errExecutionAccessPreparation
			default:
				return "", errExecutionAccessPreparation
			}
			value, ok := item.Prepare(raw, present)
			if !ok {
				return "", errExecutionAccessPreparation
			}
			writes = appendExecutionFacilityWrite(writes, configuration, item.target, value)
		}

		for _, item := range access.valueStates {
			record, ok := model.Destination(item.source)
			if !ok {
				return "", errExecutionAccessPreparation
			}
			state, ok := prepareValueState(record, values)
			if !ok {
				return "", errExecutionAccessPreparation
			}
			value, ok := item.Prepare(state, true)
			if !ok {
				return "", errExecutionAccessPreparation
			}
			writes = appendExecutionFacilityWrite(writes, configuration, item.target, value)
		}

		if access.locale.Valid() {
			writes = appendExecutionFacilityWrite(writes, configuration, access.locale, Locale(locale))
		}
		if access.commandSelection.Valid() {
			selectionCopy := cloneCommandSelection(selection)
			writes = appendExecutionFacilityWrite(writes, configuration, access.commandSelection, selectionCopy)
		}
		if access.commandPath.Valid() {
			path := append([]string{application.name}, model.pathNames(selection.Selected)...)
			writes = appendExecutionFacilityWrite(writes, configuration, access.commandPath, path)
		}
		if access.workingDirectory.Valid() {
			writes = appendExecutionFacilityWrite(writes, configuration, access.workingDirectory, workingDirectory)
		}
		if access.stdin.Valid() {
			writes = appendExecutionFacilityWrite(writes, configuration, access.stdin, snapshot.stdin)
		}
		if access.stdout.Valid() {
			writes = appendExecutionFacilityWrite(writes, configuration, access.stdout, snapshot.stdout)
		}
		if access.stderr.Valid() {
			writes = appendExecutionFacilityWrite(writes, configuration, access.stderr, snapshot.stderr)
		}
	}

	for _, write := range writes {
		if !write.binding.Accepts(write.configuration, write.value) {
			return "", errExecutionAccessPreparation
		}
	}
	for _, write := range writes {
		if !write.binding.Write(write.configuration, write.value) {
			panic("cli: validated execution access write failed")
		}
	}
	return Locale(locale), nil
}

func appendExecutionFacilityWrite(writes []executionAccessWrite, configuration any, binding configurationBinding, value any) []executionAccessWrite {
	write := executionAccessWrite{
		configuration: configuration,
		binding:       binding,
		value:         value,
	}
	return append(writes, write)
}

package cli

import (
	"context"
	"errors"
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

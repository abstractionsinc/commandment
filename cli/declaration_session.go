package cli

import (
	"errors"
	"sync"
)

var errBuilderMisuse = errors.New("cli: builder misuse")

type declarationSessionState uint8

const (
	declarationSessionPrepared declarationSessionState = iota
	declarationSessionActive
	declarationSessionSuspended
	declarationSessionClosed
)

type declarationSession struct {
	mu   sync.Mutex
	uses sync.WaitGroup

	application *applicationDraft
	draft       *declarationDraft
	batch       *providerBatchDraft
	command     commandRef

	state declarationSessionState
	inUse bool
}

type builderAbort struct {
	cause error
}

func abortBuilder(cause error) {
	if cause == nil {
		panic("cli: nil builder abort")
	}
	panic(builderAbort{
		cause: cause,
	})
}

func panicBuilderMisuse() { abortBuilder(errBuilderMisuse) }

func (d *applicationDraft) prepareSession(command commandRef) *declarationSession {
	if d == nil {
		panic("cli: nil application draft")
	}
	if _, ok := d.declarations.commands.resolve(&d.declarations, command); !ok {
		panic("cli: invalid declaration command")
	}
	session := &declarationSession{
		application: d,
		draft:       &d.declarations,
		command:     command,
		state:       declarationSessionPrepared,
	}
	return session
}

func (s *declarationSession) prepareChild(command commandRef) *declarationSession {
	if s == nil {
		panic("cli: nil declaration session")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state != declarationSessionSuspended {
		panic("cli: invalid child declaration transition")
	}
	if s.draft == nil {
		panic("cli: suspended declaration session has no draft")
	}
	if _, ok := s.draft.commands.resolve(s.draft, command); !ok {
		panic("cli: invalid child declaration command")
	}
	session := &declarationSession{
		application: s.application,
		draft:       s.draft,
		batch:       s.batch,
		command:     command,
		state:       declarationSessionPrepared,
	}
	return session
}

func (s *declarationSession) activate() {
	if s == nil {
		panic("cli: nil declaration session")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state != declarationSessionPrepared {
		panic("cli: invalid declaration session transition")
	}
	if s.draft == nil {
		panic("cli: prepared declaration session has no draft")
	}
	s.state = declarationSessionActive
}

func (s *declarationSession) close() bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	retainedUse := s.inUse
	s.state = declarationSessionClosed
	s.mu.Unlock()
	s.uses.Wait()
	s.mu.Lock()
	s.inUse = false
	s.application = nil
	s.draft = nil
	s.batch = nil
	s.command = commandRef{}
	s.mu.Unlock()
	return retainedUse
}

func (s *declarationSession) invoke(callback func()) (cause error) {
	s.activate()
	defer func() {
		recovered := recover()
		retainedUse := s.close()
		switch recovered := recovered.(type) {
		case nil:
		case builderAbort:
			cause = recovered.cause
		default:
			panic(recovered)
		}
		if cause == nil && retainedUse {
			cause = errBuilderMisuse
		}
	}()
	callback()
	return nil
}

func (s *declarationSession) acquire() (*declarationDraft, commandRef, func()) {
	if s == nil {
		panicBuilderMisuse()
	}
	s.mu.Lock()
	if s.state != declarationSessionActive || s.inUse {
		s.mu.Unlock()
		panicBuilderMisuse()
	}
	if s.draft == nil {
		s.mu.Unlock()
		panic("cli: active declaration session has no draft")
	}
	s.inUse = true
	s.uses.Add(1)
	draft := s.draft
	command := s.command
	s.mu.Unlock()
	release := func() {
		s.mu.Lock()
		s.inUse = false
		s.mu.Unlock()
		s.uses.Done()
	}
	return draft, command, release
}

func (s *declarationSession) use(callback func(*declarationDraft, commandRef)) {
	draft, command, release := s.acquire()
	defer release()
	callback(draft, command)
}

func (s *declarationSession) useCondition(callback func(*declarationDraft)) {
	if s == nil {
		panicBuilderMisuse()
	}
	s.mu.Lock()
	live := s.state == declarationSessionActive || s.state == declarationSessionSuspended
	if !live || s.inUse {
		s.mu.Unlock()
		panicBuilderMisuse()
	}
	if s.draft == nil {
		s.mu.Unlock()
		panic("cli: live declaration session has no draft")
	}
	s.inUse = true
	s.uses.Add(1)
	draft := s.draft
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		s.inUse = false
		s.mu.Unlock()
		s.uses.Done()
	}()
	callback(draft)
}

func (s *declarationSession) useApplication(callback func(*applicationDraft, *declarationDraft, commandRef)) {
	if s == nil {
		panicBuilderMisuse()
	}
	s.mu.Lock()
	if s.state != declarationSessionActive || s.inUse {
		s.mu.Unlock()
		panicBuilderMisuse()
	}
	if s.application == nil || s.draft == nil {
		s.mu.Unlock()
		panicBuilderMisuse()
	}
	s.inUse = true
	s.uses.Add(1)
	application := s.application
	draft := s.draft
	command := s.command
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		s.inUse = false
		s.mu.Unlock()
		s.uses.Done()
	}()
	callback(application, draft, command)
}

func (s *declarationSession) suspend() (*declarationDraft, commandRef, func()) {
	if s == nil {
		panicBuilderMisuse()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state != declarationSessionActive || s.inUse {
		panicBuilderMisuse()
	}
	if s.draft == nil {
		panic("cli: active declaration session has no draft")
	}
	s.state = declarationSessionSuspended
	draft := s.draft
	command := s.command
	resume := func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.state == declarationSessionSuspended {
			s.state = declarationSessionActive
		}
	}
	return draft, command, resume
}

func (d *providerBatchDraft) prepareSession() *declarationSession {
	if d == nil {
		panic("cli: nil provider batch draft")
	}
	if !d.provider.present() {
		panic("cli: invalid provider batch identity")
	}
	if !d.parent.present() {
		panic("cli: invalid provider batch identity")
	}
	if !d.scope.valid() {
		panic("cli: invalid provider batch identity")
	}
	if d.scope.operation == nil {
		panic("cli: invalid provider batch identity")
	}
	d.declarations.scope = d.scope
	if d.declarations.identity == nil {
		d.declarations.identity = &draftIdentity{}
	}
	session := &declarationSession{
		draft: &d.declarations,
		batch: d,
		state: declarationSessionPrepared,
	}
	return session
}

func (s *declarationSession) acquireProvider() (*declarationDraft, *providerBatchDraft, commandRef, func()) {
	if s == nil {
		panicBuilderMisuse()
	}
	s.mu.Lock()
	if s.state != declarationSessionActive || s.inUse {
		s.mu.Unlock()
		panicBuilderMisuse()
	}
	if s.draft == nil {
		s.mu.Unlock()
		panic("cli: active provider session has no declaration draft")
	}
	if s.batch == nil {
		s.mu.Unlock()
		panic("cli: active provider session has no provider batch")
	}
	if &s.batch.declarations != s.draft {
		s.mu.Unlock()
		panic("cli: provider session transaction mismatch")
	}
	s.inUse = true
	s.uses.Add(1)
	declarations := s.draft
	batch := s.batch
	command := s.command
	s.mu.Unlock()
	release := func() {
		s.mu.Lock()
		s.inUse = false
		s.mu.Unlock()
		s.uses.Done()
	}
	return declarations, batch, command, release
}

func (s *declarationSession) useProvider(callback func(*declarationDraft, *providerBatchDraft, commandRef)) {
	declarations, batch, command, release := s.acquireProvider()
	defer release()
	callback(declarations, batch, command)
}

func (s *declarationSession) suspendProvider() (*declarationDraft, *providerBatchDraft, func()) {
	if s == nil {
		panicBuilderMisuse()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state != declarationSessionActive || s.inUse {
		panicBuilderMisuse()
	}
	if s.draft == nil {
		panic("cli: active provider session has no declaration draft")
	}
	if s.batch == nil {
		panic("cli: active provider session has no provider batch")
	}
	if &s.batch.declarations != s.draft {
		panic("cli: provider session transaction mismatch")
	}
	s.state = declarationSessionSuspended
	declarations := s.draft
	batch := s.batch
	resume := func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.state == declarationSessionSuspended {
			s.state = declarationSessionActive
		}
	}
	return declarations, batch, resume
}

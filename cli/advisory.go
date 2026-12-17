package cli

import "context"

// AdvisoryDeclaration identifies one staged application Advisory. Subject grants structured
// presentation and provenance authority; DependsOn is valid only for detector dependencies. The
// zero value is invalid; copies identify the same Advisory and are valid only in the owning
// declaration callback.
type AdvisoryDeclaration[C any] struct {
	state    *declarationSession
	advisory advisoryDraftRef
}

// Subject declares that destination is a semantic subject of this Advisory, authorizing
// presentation/provenance and declared-state observation for that destination.
func (d AdvisoryDeclaration[C]) Subject[D, T any](destination destinationLike[D, T]) AdvisoryDeclaration[C] {
	handle := destinationHandleOf(destination)
	d.state.advisorySubject(d.advisory, handle, advisoryDirectiveSubject, "")
	return d
}

// MessageArgument binds a named placeholder in the Advisory message to a declared
// scalar subject. The finalized, safely representable value is substituted after
// localization. Sensitive values are never exposed.
func (d AdvisoryDeclaration[C]) MessageArgument[D, T any](name string, destination destinationLike[D, T]) AdvisoryDeclaration[C] {
	d.state.advisorySubject(d.advisory, destinationHandleOf(destination), advisoryDirectiveMessageArgument, name)
	return d
}

// AdvisoryMessageArgument records a named message placeholder and its subject.
type AdvisoryMessageArgument struct {
	Name        string
	Destination ValueID
}

// DependsOn declares a detector dependency; it is valid only for an Advisory created by Detect.
func (d AdvisoryDeclaration[C]) DependsOn(dependency Dependency) AdvisoryDeclaration[C] {
	d.state.advisoryDependency(d.advisory, dependency)
	return d
}

type advisoryCapability[C any] struct {
	session *declarationSession
	profile grammarProfileCaseRef
}

// Always declares an Advisory that applies whenever its owning command reaches Advisory evaluation.
func (a advisoryCapability[C]) Always(advisory Advisory) AdvisoryDeclaration[C] {
	value := advisoryDraft{
		kind:     AdvisoryKindAlways,
		advisory: advisory,
		valid:    true,
	}
	return a.stage(value)
}

// When declares an Advisory controlled by the structural condition.
func (a advisoryCapability[C]) When(condition Condition, advisory Advisory) AdvisoryDeclaration[C] {
	value := advisoryDraft{
		kind:      AdvisoryKindConditional,
		advisory:  advisory,
		condition: condition,
	}
	return a.stage(value)
}

// Detect declares an Advisory whose read-only analysis callback decides applicability; true, nil
// matches and any non-nil error is Advisory evaluation failure.
func (a advisoryCapability[C]) Detect(predicate AdvisoryPredicate[C], advisory Advisory) AdvisoryDeclaration[C] {
	callback := eraseAdvisoryPredicate(predicate)
	value := advisoryDraft{
		kind:     AdvisoryKindDetector,
		advisory: advisory,
		callback: callback,
		valid:    callback != nil,
	}
	return a.stage(value)
}

func (a advisoryCapability[C]) stage(value advisoryDraft) AdvisoryDeclaration[C] {
	draft, command, release := a.session.acquire()
	defer release()

	if value.kind == AdvisoryKindConditional {
		value.valid = value.condition.state.validFor(draft.identity)
	}

	value.position = draft.nextPosition()
	value.command = command
	value.profile = a.profile

	ref := draft.advisories.append(draft, value)
	declaration := AdvisoryDeclaration[C]{
		state:    a.session,
		advisory: ref,
	}

	return declaration
}

func eraseAdvisoryPredicate[C any](predicate AdvisoryPredicate[C]) authoringAdvisoryCallback {
	if predicate == nil {
		return nil
	}
	return func(ctx context.Context, raw any, dependencies Dependencies) (bool, error) {
		config, ok := raw.(*C)
		if !ok {
			panic("cli: invalid advisory callback configuration")
		}
		if config == nil {
			panic("cli: invalid advisory callback configuration")
		}
		return predicate(ctx, config, dependencies)
	}
}

func (s *declarationSession) advisorySubject(advisory advisoryDraftRef, destination *destinationHandle, kind advisoryDirectiveKind, name string) {
	draft, command, release := s.acquire()
	defer release()

	owner, found := draft.advisories.resolve(draft, advisory)
	directive := advisoryDirectiveDraft{
		command:  command,
		advisory: advisory,
		kind:     kind,
		name:     name,
	}
	if found {
		if destination != nil {
			directive.destination, directive.valid = draft.captureDestination(destination)
		}
		directive.profile = owner.profile
	}
	directive.position = draft.nextPosition()
	draft.advisoryDirectives.append(draft, directive)
}

func (s *declarationSession) advisoryDependency(advisory advisoryDraftRef, dependency Dependency) {
	draft, command, release := s.acquire()
	defer release()

	owner, found := draft.advisories.resolve(draft, advisory)
	directive := advisoryDirectiveDraft{
		command:  command,
		advisory: advisory,
		kind:     advisoryDirectiveDependency,
	}
	if found {
		destination, optional := dependencyTarget(dependency)
		directive.optional = optional
		directive.destination, directive.valid = draft.captureDestination(destination)
		directive.profile = owner.profile
	}
	directive.position = draft.nextPosition()
	draft.advisoryDirectives.append(draft, directive)
}

type authoringAdvisoryCallback func(context.Context, any, Dependencies) (bool, error)

type advisoryDirectiveKind uint8

const (
	advisoryDirectiveInvalid advisoryDirectiveKind = iota
	advisoryDirectiveSubject
	advisoryDirectiveMessageArgument
	advisoryDirectiveDependency
)

type advisoryCallback func(context.Context, any, Dependencies) (bool, error)

// The accepted Advisory owns one variant. Invalid-capable authoring drafts
// remain separate from these immutable, mutually exclusive payloads.
type advisoryPayload interface{ advisoryPayload() }

type (
	advisoryAlways      struct{}
	advisoryConditional struct{ activation condition }
	advisoryDetector    struct {
		dependencies []dependencyRequirement
		callback     advisoryCallback
	}
)

func (advisoryAlways) advisoryPayload()      {}
func (advisoryConditional) advisoryPayload() {}
func (advisoryDetector) advisoryPayload()    {}

type advisoryDefinition struct {
	code             string
	severity         uint8
	message          string
	reason           string
	hint             string
	subjects         []ValueID
	messageArguments []AdvisoryMessageArgument
	payload          advisoryPayload
}

func (d advisoryDefinition) snapshot() advisoryDefinition {
	d.subjects = append([]ValueID(nil), d.subjects...)
	d.messageArguments = append([]AdvisoryMessageArgument(nil), d.messageArguments...)
	switch payload := d.payload.(type) {
	case advisoryConditional:
		payload.activation = payload.activation.snapshot()
		d.payload = payload
	case advisoryDetector:
		payload.dependencies = append([]dependencyRequirement(nil), payload.dependencies...)
		d.payload = payload
	}
	return d
}

func acceptAdvisory(content Advisory, subjects []ValueID, messageArguments []AdvisoryMessageArgument, payload advisoryPayload) advisoryDefinition {
	definition := advisoryDefinition{
		code:             string(content.Code),
		severity:         uint8(content.Severity),
		message:          content.Message,
		reason:           content.Reason,
		hint:             content.Hint,
		subjects:         subjects,
		messageArguments: messageArguments,
		payload:          payload,
	}
	if !definition.Valid() {
		panic("semantic: invalid Advisory definition")
	}
	return definition
}

func (d advisoryDefinition) Valid() bool {
	if d.code == "" {
		return false
	}
	if !NoticeSeverity(d.severity).valid() {
		return false
	}
	if d.message == "" {
		return false
	}
	for _, subject := range d.subjects {
		if !subject.present() {
			return false
		}
	}
	switch payload := d.payload.(type) {
	case advisoryAlways:
		return true
	case advisoryConditional:
		return payload.activation.Valid()
	case advisoryDetector:
		if payload.callback == nil {
			return false
		}
		for _, dependency := range payload.dependencies {
			if !dependency.destination.present() {
				return false
			}
		}
		return true
	default:
		return false
	}
}

func (d advisoryDefinition) Kind() AdvisoryKind {
	switch d.payload.(type) {
	case advisoryAlways:
		return AdvisoryKindAlways
	case advisoryConditional:
		return AdvisoryKindConditional
	case advisoryDetector:
		return AdvisoryKindDetector
	default:
		return AdvisoryKindUnknown
	}
}

func (d advisoryDefinition) Activation() (condition, bool) {
	payload, ok := d.payload.(advisoryConditional)
	if !ok {
		return condition{}, false
	}
	return payload.activation, true
}

// dependencies returns the immutable requirements retained by a detector.
// Other Advisory variants have no callback dependencies.
func (d advisoryDefinition) dependencies() []dependencyRequirement {
	payload, ok := d.payload.(advisoryDetector)
	if !ok {
		return nil
	}
	return payload.dependencies
}

func (d advisoryDefinition) Evaluate(ctx context.Context, config any, dependencies Dependencies) (bool, error) {
	payload, ok := d.payload.(advisoryDetector)
	if !ok || payload.callback == nil {
		panic("semantic: Advisory has no callback")
	}
	return payload.callback(ctx, config, dependencies)
}

type advisoryRecord struct {
	meta       recordMeta[advisoryID]
	command    CommandID
	definition advisoryDefinition
}

func acceptAdvisoryRecord(id advisoryID, command CommandID, position declarationPosition) advisoryRecord {
	mustCommand(command)
	meta := acceptRecordMeta(id, position)
	record := advisoryRecord{
		meta:    meta,
		command: command,
	}
	return record
}

// AdvisoryCode is the application-defined machine classification of an Advisory.
// It remains distinct from the normalized NoticeCode used for delivery.
type AdvisoryCode string

// Advisory describes valid but noteworthy invocation semantics. Message is required;
// Severity is Information or Warning; Reason and Hint are optional source-first
// presentation. An Advisory normalizes to NoticeAdvisory while retaining Code.
type Advisory struct {
	Code     AdvisoryCode
	Severity NoticeSeverity
	Message  string
	Reason   string
	Hint     string
}

// AdvisoryPredicate evaluates an advisory detector over read-only analysis state.
// true, nil matches; false, nil does not; any non-nil error becomes
// DiagnosticAdvisoryEvaluationFailure.
type AdvisoryPredicate[C any] func(context.Context, *C, Dependencies) (bool, error)

func validAdvisoryArgumentName(name string) bool {
	if name == "" {
		return false
	}
	for i, character := range name {
		if character >= 'a' && character <= 'z' || character >= 'A' && character <= 'Z' || character == '_' {
			continue
		}
		if i != 0 && character >= '0' && character <= '9' {
			continue
		}
		return false
	}
	return true
}

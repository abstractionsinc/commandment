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
func (declaration AdvisoryDeclaration[C]) Subject[D, T any](destination destinationLike[D, T]) AdvisoryDeclaration[C] {
	stageAdvisorySubjectDirective(declaration.state, declaration.advisory, destinationHandleOf(destination))
	return declaration
}

// DependsOn declares a detector dependency; it is valid only for an Advisory created by Detect.
func (declaration AdvisoryDeclaration[C]) DependsOn(dependency Dependency) AdvisoryDeclaration[C] {
	stageAdvisoryDirective(declaration.state, declaration.advisory, advisoryDirectiveDependency, dependency)
	return declaration
}

type advisoryCapability[C any] struct {
	session *declarationSession
	profile grammarProfileCaseRef
}

// Always declares an Advisory that applies whenever its owning command reaches Advisory evaluation.
func (advisoryCapability advisoryCapability[C]) Always(advisory Advisory) AdvisoryDeclaration[C] {
	value := advisoryDraft{
		kind:     AdvisoryKindAlways,
		advisory: advisory,
		valid:    true,
	}
	return stageAdvisory[C](advisoryCapability.session, advisoryCapability.profile, value)
}

// When declares an Advisory controlled by the structural condition.
func (advisoryCapability advisoryCapability[C]) When(condition Condition, advisory Advisory) AdvisoryDeclaration[C] {
	valid := advisoryCapability.session != nil && condition.state != nil && condition.state.valid &&
		condition.state.owner != nil
	value := advisoryDraft{
		kind:      AdvisoryKindConditional,
		advisory:  advisory,
		condition: condition,
		valid:     valid,
	}
	return stageAdvisory[C](advisoryCapability.session, advisoryCapability.profile, value)
}

// Detect declares an Advisory whose read-only analysis callback decides applicability; true, nil
// matches and any non-nil error is Advisory evaluation failure.
func (advisoryCapability advisoryCapability[C]) Detect(predicate AdvisoryPredicate[C], advisory Advisory) AdvisoryDeclaration[C] {
	callback := eraseAdvisoryPredicate(predicate)
	value := advisoryDraft{
		kind:     AdvisoryKindDetector,
		advisory: advisory,
		callback: callback,
		valid:    callback != nil,
	}
	return stageAdvisory[C](advisoryCapability.session, advisoryCapability.profile, value)
}

func stageAdvisory[C any](session *declarationSession, profile grammarProfileCaseRef, value advisoryDraft) AdvisoryDeclaration[C] {
	if session == nil {
		panicBuilderMisuse()
	}

	var ref advisoryDraftRef
	session.use(func(draft *declarationDraft, command commandRef) {
		if value.condition.state != nil {
			value.valid = value.valid && value.condition.state.valid && value.condition.state.owner == draft.identity
		}
		record := advisoryDraft{
			position:  draft.nextPosition(),
			command:   command,
			profile:   profile,
			kind:      value.kind,
			advisory:  value.advisory,
			condition: value.condition,
			callback:  value.callback,
			valid:     value.valid,
		}
		ref = draft.advisories.append(draft, record)
	})
	declaration := AdvisoryDeclaration[C]{
		state:    session,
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
		if !ok || config == nil {
			panic("cli: invalid advisory callback configuration")
		}
		return predicate(ctx, config, dependencies)
	}
}

func stageAdvisorySubjectDirective(session *declarationSession, advisory advisoryDraftRef, destination *destinationHandle) {
	if session == nil {
		panicBuilderMisuse()
	}

	session.use(func(draft *declarationDraft, command commandRef) {
		owner, ownerOK := draft.advisories.resolve(draft, advisory)
		directive := advisoryDirectiveDraft{
			advisory: advisory,
			kind:     advisoryDirectiveSubject,
		}
		if ownerOK && destination != nil {
			directive.destination, directive.valid = captureAuthoringDestinationIdentity(draft, destination)
		}
		profile := grammarProfileCaseRef{}
		if ownerOK {
			profile = owner.profile
		}
		record := advisoryDirectiveDraft{
			position:    draft.nextPosition(),
			command:     command,
			profile:     profile,
			advisory:    advisory,
			kind:        directive.kind,
			destination: directive.destination,
			optional:    directive.optional,
			valid:       directive.valid,
		}
		draft.advisoryDirectives.append(draft, record)
	})
}

func stageAdvisoryDirective(session *declarationSession, advisory advisoryDraftRef, kind advisoryDirectiveKind, dependency Dependency) {
	if session == nil {
		panicBuilderMisuse()
	}

	session.use(func(draft *declarationDraft, command commandRef) {
		owner, ownerOK := draft.advisories.resolve(draft, advisory)
		directive := advisoryDirectiveDraft{
			advisory: advisory,
			kind:     kind,
		}
		if ownerOK {
			destination, optional := dependencyTarget(dependency)
			directive.optional = optional
			directive.destination, directive.valid = captureAuthoringDestinationIdentity(draft, destination)
		}
		profile := grammarProfileCaseRef{}
		if ownerOK {
			profile = owner.profile
		}
		record := advisoryDirectiveDraft{
			position:    draft.nextPosition(),
			command:     command,
			profile:     profile,
			advisory:    advisory,
			kind:        directive.kind,
			destination: directive.destination,
			optional:    directive.optional,
			valid:       directive.valid,
		}
		draft.advisoryDirectives.append(draft, record)
	})
}

type authoringAdvisoryCallback func(context.Context, any, Dependencies) (bool, error)

type advisoryDirectiveKind uint8

const (
	advisoryDirectiveInvalid advisoryDirectiveKind = iota
	advisoryDirectiveSubject
	advisoryDirectiveDependency
)

type advisoryCallback func(context.Context, any, Dependencies) (bool, error)

// The accepted Advisory owns one variant. Invalid-capable authoring drafts
// remain separate from these immutable, mutually exclusive payloads.
type advisoryPayload interface{ isAdvisoryPayload() }

type (
	advisoryAlways      struct{}
	advisoryConditional struct{ activation condition }
	advisoryDetector    struct {
		dependencies []dependencyRequirement
		callback     advisoryCallback
	}
)

func (advisoryAlways) isAdvisoryPayload()      {}
func (advisoryConditional) isAdvisoryPayload() {}
func (advisoryDetector) isAdvisoryPayload()    {}

type advisoryDefinition struct {
	code     string
	severity uint8
	message  string
	reason   string
	hint     string
	subjects []ValueID
	payload  advisoryPayload
}

type advisoryContent struct {
	Code     string
	Severity uint8
	Message  string
	Reason   string
	Hint     string
}

func acceptAlwaysAdvisoryDefinition(content advisoryContent, subjects []ValueID) advisoryDefinition {
	definition := advisoryDefinition{
		code:     content.Code,
		severity: content.Severity,
		message:  content.Message,
		reason:   content.Reason,
		hint:     content.Hint,
		subjects: subjects,
		payload:  advisoryAlways{},
	}
	return finalizeAdvisoryDefinition(definition)
}

func acceptConditionalAdvisoryDefinition(content advisoryContent, activation condition, subjects []ValueID) advisoryDefinition {
	payload := advisoryConditional{
		activation: activation,
	}
	definition := advisoryDefinition{
		code:     content.Code,
		severity: content.Severity,
		message:  content.Message,
		reason:   content.Reason,
		hint:     content.Hint,
		subjects: subjects,
		payload:  payload,
	}
	return finalizeAdvisoryDefinition(definition)
}

func acceptDetectorAdvisoryDefinition(content advisoryContent, subjects []ValueID, dependencies []dependencyRequirement, callback advisoryCallback) advisoryDefinition {
	payload := advisoryDetector{
		dependencies: append([]dependencyRequirement(nil), dependencies...),
		callback:     callback,
	}
	definition := advisoryDefinition{
		code:     content.Code,
		severity: content.Severity,
		message:  content.Message,
		reason:   content.Reason,
		hint:     content.Hint,
		subjects: subjects,
		payload:  payload,
	}
	return finalizeAdvisoryDefinition(definition)
}

func finalizeAdvisoryDefinition(definition advisoryDefinition) advisoryDefinition {
	definition.subjects = append([]ValueID(nil), definition.subjects...)
	if !definition.Valid() {
		panic("semantic: invalid Advisory definition")
	}
	return definition
}

func (definition advisoryDefinition) Valid() bool {
	if definition.code == "" || (definition.severity != 1 && definition.severity != 2) || definition.message == "" {
		return false
	}
	for _, subject := range definition.subjects {
		if !subject.present() {
			return false
		}
	}
	switch payload := definition.payload.(type) {
	case advisoryAlways:
		return true
	case advisoryConditional:
		return payload.activation.Valid()
	case advisoryDetector:
		if payload.callback == nil {
			return false
		}
		for _, dependency := range payload.dependencies {
			if !dependency.Destination().present() {
				return false
			}
		}
		return true
	default:
		return false
	}
}

func (definition advisoryDefinition) Kind() AdvisoryKind {
	switch definition.payload.(type) {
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

func (definition advisoryDefinition) Code() string    { return definition.code }
func (definition advisoryDefinition) Severity() uint8 { return definition.severity }
func (definition advisoryDefinition) Message() string { return definition.message }
func (definition advisoryDefinition) Reason() string  { return definition.reason }
func (definition advisoryDefinition) Hint() string    { return definition.hint }

func (definition advisoryDefinition) Activation() (condition, bool) {
	payload, ok := definition.payload.(advisoryConditional)
	if !ok {
		return condition{}, false
	}
	return payload.activation, true
}

func (definition advisoryDefinition) Subjects() []ValueID {
	return append([]ValueID(nil), definition.subjects...)
}

func (definition advisoryDefinition) Dependencies() []dependencyRequirement {
	payload, ok := definition.payload.(advisoryDetector)
	if !ok {
		return nil
	}
	return append([]dependencyRequirement(nil), payload.dependencies...)
}

func (definition advisoryDefinition) Evaluate(ctx context.Context, config any, dependencies Dependencies) (bool, error) {
	payload, ok := definition.payload.(advisoryDetector)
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
	record := advisoryRecord{
		meta:    acceptRecordMeta(id, position),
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

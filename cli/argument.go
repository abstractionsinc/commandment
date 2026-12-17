package cli

import (
	"slices"
	"strings"
	"unicode"
)

type argumentTermAcceptanceInput struct {
	formIndex                   int
	destinationIndex            int
	kind                        argumentTermKind
	name                        string
	count                       CountRange
	tokenLanguage               any
	literal                     string
	completion                  authoringCompletion
	optional                    bool
	allocation                  argumentAllocationPreference
	hyphenValues                HyphenValueMode
	hyphenValuesSet             bool
	description                 string
	descriptionSet              bool
	hidden                      bool
	release                     ReleaseLifecycle
	releaseSet                  bool
	sourceSensitive             bool
	endOfOptions                bool
	delegated                   bool
	preferSubcommands           bool
	wrapperHelpSet              bool
	wrapperHelpDestinationIndex int
	wrapperHelpSpellings        []string
}

func (p declarationPlan) term(record declarationRecord) (argumentTermAcceptanceInput, bool) {
	source := p.draft
	if source == nil {
		return argumentTermAcceptanceInput{}, false
	}
	if record.kind != declarationRecordArgumentTerm {
		return argumentTermAcceptanceInput{}, false
	}
	value := source.argumentTerms.entries[record.familyIndex].value
	formIndex, formOK := p.indexes.argumentForms[value.form]
	destinationIndex := -1
	destinationOK := value.kind == argumentTermLiteral
	if value.destination.valid() {
		destinationIndex, destinationOK = p.indexes.destinations[value.destination]
	}
	if !value.valid {
		return argumentTermAcceptanceInput{}, false
	}
	if !formOK {
		return argumentTermAcceptanceInput{}, false
	}
	if !destinationOK {
		return argumentTermAcceptanceInput{}, false
	}
	var completion authoringCompletion
	if value.completion.declared {
		frozen, complete := value.completion.freeze(source)
		if !complete {
			return argumentTermAcceptanceInput{}, false
		}
		completion = frozen
	} else {
		completion = value.completion.snapshot()
	}
	wrapperHelpDestinationIndex := -1
	if value.wrapperHelpSet {
		var wrapperOK bool
		wrapperHelpDestinationIndex, wrapperOK = p.indexes.destinations[value.wrapperHelpDestination]
		if !wrapperOK {
			return argumentTermAcceptanceInput{}, false
		}
	}
	result := argumentTermAcceptanceInput{
		formIndex:                   formIndex,
		destinationIndex:            destinationIndex,
		kind:                        value.kind,
		name:                        value.name,
		count:                       value.count,
		tokenLanguage:               value.tokenLanguage,
		literal:                     value.literal,
		completion:                  completion,
		optional:                    value.optional,
		allocation:                  value.allocation,
		hyphenValues:                value.hyphenValues,
		hyphenValuesSet:             value.hyphenValuesSet,
		description:                 value.description,
		descriptionSet:              value.descriptionSet,
		hidden:                      value.hidden,
		release:                     value.release,
		releaseSet:                  value.releaseSet,
		sourceSensitive:             value.sourceSensitive,
		endOfOptions:                value.endOfOptions,
		delegated:                   value.delegated,
		preferSubcommands:           value.preferSubcommands,
		wrapperHelpSet:              value.wrapperHelpSet,
		wrapperHelpDestinationIndex: wrapperHelpDestinationIndex,
		wrapperHelpSpellings:        slices.Clone(value.wrapperHelpSpellings),
	}
	return result, true
}

// Arguments declares positional grammar for one command. Declarations made directly on Arguments
// belong to the implicit argument form; Form opens an explicit form. It is valid only during the
// owning command declaration callback; its zero value and retained, concurrent, or post-callback
// use are invalid.
type Arguments[C any] struct {
	Config *C

	session   *declarationSession
	profile   grammarProfileCaseRef
	authoring *argumentAuthoringState
}

// ArgumentFormBuilder declares the terms of one explicit positional argument form. Config is the
// owning command configuration. The builder is callback-scoped; its zero value and retained,
// concurrent, or post-callback use are invalid.
type ArgumentFormBuilder[C any] struct {
	Config *C

	session *declarationSession
	profile grammarProfileCaseRef
	form    argumentFormDraftRef
}

// Form starts one explicit positional argument form. The callback is authoring-scoped, and its
// terms are recorded in declaration order.
func (a *Arguments[C]) Form(declare func(*ArgumentFormBuilder[C])) ArgumentFormDeclaration[C] {
	if a == nil {
		panicBuilderMisuse()
	}
	if a.session == nil {
		panicBuilderMisuse()
	}
	if a.authoring == nil {
		panicBuilderMisuse()
	}

	previousMode := a.authoring.mode
	validMode := previousMode == argumentAuthoringModeUnset || previousMode == argumentAuthoringModeExplicit
	if previousMode == argumentAuthoringModeUnset {
		a.authoring.mode = argumentAuthoringModeExplicit
	}

	var form argumentFormDraftRef
	if declare == nil {
		a.session.use(func(draft *declarationDraft, command commandRef) {
			form = stageArgumentFormOnDraft(a.session, a.profile, draft, command, false)
		})
		result := ArgumentFormDeclaration[C]{
			state: a.session,
			form:  form,
		}
		return result
	}

	draft, command, resume := a.session.suspend()
	defer resume()

	contribution := draft.beginContribution(a.session.application)
	defer contribution.rollback()
	defer func() {
		if !contribution.closed {
			a.authoring.mode = previousMode
		}
	}()

	form = stageArgumentFormOnDraft(a.session, a.profile, draft, command, validMode)
	result := ArgumentFormDeclaration[C]{
		state: a.session,
		form:  form,
	}
	child := a.session.prepareChild(command)
	builder := ArgumentFormBuilder[C]{
		Config:  a.Config,
		session: child,
		profile: a.profile,
		form:    form,
	}
	if cause := child.invoke(func() {
		declare(&builder)
	}); cause != nil {
		abortBuilder(cause)
	}
	if contribution.rejected() {
		result.form = argumentFormDraftRef{}
		return result
	}

	contribution.commit()
	return result
}

// Value declares a positional value parsed by language and bound to storage.
func (a *Arguments[C]) Value[T any](storage *T, name string, language ValueLanguage[T]) ArgumentDeclaration[C, T] {
	form := a.implicitForm()
	return form.Value(storage, name, language)
}

// ValueFor declares a positional value that contributes to an existing typed destination.
func (a *Arguments[C]) ValueFor[T any](destination destinationLike[C, T], name string) ArgumentDeclaration[C, T] {
	form := a.implicitForm()
	return form.ValueFor(destination, name)
}

// Sequence declares a positional sequence whose accepted element count is constrained by count and
// whose values preserve input order.
func (a *Arguments[C]) Sequence[T any](destination destinationLike[C, []T], name string, count CountRange) ArgumentDeclaration[C, []T] {
	form := a.implicitForm()
	return form.Sequence(destination, name, count)
}

// Tokens declares a positional value parsed from a TokenLanguage.
func (a *Arguments[C]) Tokens[T any](destination destinationLike[C, T], name string, language TokenLanguage[T]) ArgumentDeclaration[C, T] {
	form := a.implicitForm()
	return form.Tokens(destination, name, language)
}

// Literal declares a fixed positional token that produces no destination value.
func (a *Arguments[C]) Literal(token string) ArgumentLiteralDeclaration[C] {
	form := a.implicitForm()
	return form.Literal(token)
}

// Remainder declares a positional term that captures remaining tokens into the destination,
// subject to count.
func (a *Arguments[C]) Remainder(destination destinationLike[C, []string], name string, count CountRange) ArgumentDeclaration[C, []string] {
	form := a.implicitForm()
	return form.Remainder(destination, name, count)
}

// PassThrough declares a positional term that passes consumed tokens through to the destination,
// subject to count.
func (a *Arguments[C]) PassThrough(destination destinationLike[C, []string], name string, count CountRange) ArgumentDeclaration[C, []string] {
	form := a.implicitForm()
	return form.PassThrough(destination, name, count)
}

type delegatedArguments[C any] struct {
	config *C
	state  *declarationSession
	form   argumentFormDraftRef
	term   argumentTermDraftRef
}

// Delegate declares a zero-or-more terminal pass-through argument with immediate ownership of all
// tokens following command selection.
func (a *Arguments[C]) Delegate(destination destinationLike[C, []string], name string) delegatedArguments[C] {
	if a == nil || a.session == nil || a.authoring == nil {
		panicBuilderMisuse()
	}
	validMode := a.authoring.mode == argumentAuthoringModeUnset
	if validMode {
		a.authoring.mode = argumentAuthoringModeDelegated
	}
	handle := destinationHandleOf(destination)
	count := Count.AtLeast(0)
	var formRef argumentFormDraftRef
	var termRef argumentTermDraftRef
	a.session.use(func(draft *declarationDraft, command commandRef) {
		formRef = stageArgumentFormOnDraft(a.session, a.profile, draft, command, validMode)
		destinationRef, destOK := draft.stagedDestinationRef(handle)
		term := argumentTermDraft{
			kind:      argumentTermPassThrough,
			name:      name,
			count:     count,
			delegated: true,
			valid:     validMode && handle != nil && destOK && formRef.ownedBy(draft.identity),
		}
		position := draft.nextPosition()
		termRef = draft.stageArgumentTerm(command, a.profile, formRef, position, term, destinationRef)
	})
	result := delegatedArguments[C]{
		config: a.Config,
		state:  a.session,
		form:   formRef,
		term:   termRef,
	}
	return result
}

// WrapperHelp records exact initial tail spellings that set storage to true without removing or
// rewriting the first delegated token.
func (d delegatedArguments[C]) WrapperHelp(storage *bool, spellings ...string) {
	if d.state == nil || !d.term.issued() {
		panicBuilderMisuse()
	}
	binding, boundOK := bindConfigurationStorage(d.config, storage)
	boolValue := Value.Bool()
	normalized, err := normalizeValueLanguage[bool](boolValue)
	if err != nil {
		panic(err)
	}
	definition, complete, uses := normalized.scalarDefinition()
	destination := destinationDraft{
		kind:               destinationDeclarationValue,
		storage:            storage,
		binding:            binding,
		languageValid:      true,
		definition:         definition,
		definitionComplete: complete,
		domainUses:         uses,
		valid:              storage != nil && boundOK,
	}
	destination.valid = validEmbeddedDestinationDraft(destination)
	copiedSpellings := slices.Clone(spellings)
	validSpellings := validWrapperHelpSpellings(copiedSpellings)
	d.state.use(func(draft *declarationDraft, _ commandRef) {
		if !d.term.ownedBy(draft.identity) {
			panic("cli: issued delegated argument reference changed owner")
		}
		record, ok := draft.argumentTerms.resolve(draft, d.term)
		if !ok {
			panic("cli: issued delegated argument draft cannot resolve")
		}
		if record.wrapperHelpSet || !record.delegated || !validSpellings || !destination.valid {
			record.valid = false
			return
		}
		position := draft.nextPosition()
		destRef, _ := d.state.stageDestinationAt(record.profile, position, destination)
		record.wrapperHelpSet = true
		record.wrapperHelpDestination = destRef
		record.wrapperHelpSpellings = copiedSpellings
	})
}

// PreferSubcommands allows canonical child command continuations before delegated tail transfer.
func (d delegatedArguments[C]) PreferSubcommands() {
	applyPrefer := func(term *argumentTermDraft) {
		if !term.delegated || term.preferSubcommands {
			term.valid = false
			return
		}
		term.preferSubcommands = true
	}
	mutateArgumentTerm(d.state, d.term, applyPrefer)
}

// DelegateCompletionBy attaches semantic completion delegation to this delegated argument.
func (d delegatedArguments[C]) DelegateCompletionBy(delegate CompletionDelegator[C], options ...SourceOption) argumentDelegationCompletion[C] {
	authoring := delegationCompletionAuthoring(delegate, nil, options)
	setArgumentAuthoringCompletion(d.state, d.term, authoring)
	completion := argumentDelegationCompletion[C]{
		state: d.state,
		term:  d.term,
	}
	return completion
}

// CompleteBy attaches a semantic result producer for an authoritative delegated tail.
// It is mutually exclusive with DelegateCompletionBy on this declaration.
func (d delegatedArguments[C]) CompleteBy(complete DelegatedCompleter[C], options ...SourceOption) argumentDelegationCompletion[C] {
	authoring := delegatedResultCompletionAuthoring(complete, options)
	setArgumentAuthoringCompletion(d.state, d.term, authoring)
	return argumentDelegationCompletion[C]{state: d.state, term: d.term}
}

func validWrapperHelpSpellings(spellings []string) bool {
	if len(spellings) == 0 {
		return false
	}
	seen := make(map[string]struct{}, len(spellings))
	for _, spelling := range spellings {
		if spelling == "--" || !isHyphenLeadingToken(spelling) {
			return false
		}
		if strings.ContainsRune(spelling, '\x00') || strings.ContainsRune(spelling, '=') || strings.IndexFunc(spelling, unicode.IsSpace) >= 0 {
			return false
		}
		if _, duplicate := seen[spelling]; duplicate {
			return false
		}
		seen[spelling] = struct{}{}
	}
	return true
}

// String declares a string positional value using the built-in string language.
func (a *Arguments[C]) String(storage *string, name string) ArgumentDeclaration[C, string] {
	form := a.implicitForm()
	return form.String(storage, name)
}

// Int declares an integer positional value using the built-in integer language.
func (a *Arguments[C]) Int(storage *int, name string) ArgumentDeclaration[C, int] {
	form := a.implicitForm()
	return form.Int(storage, name)
}

// Strings declares an ordered sequence of string positional values constrained by count.
func (a *Arguments[C]) Strings(storage *[]string, name string, count CountRange) ArgumentDeclaration[C, []string] {
	form := a.implicitForm()
	return form.Strings(storage, name, count)
}

// Value declares a positional value parsed by language and bound to storage.
func (f *ArgumentFormBuilder[C]) Value[T any](storage *T, name string, language ValueLanguage[T]) ArgumentDeclaration[C, T] {
	normalized, err := normalizeValueLanguage(language)
	count := Count.Exactly(1)
	term := argumentTermDraft{
		kind:  argumentTermValue,
		name:  name,
		count: count,
	}
	destination := destinationDraft{
		kind: destinationDeclarationValue,
	}
	if err == nil {
		destination.languageValid = true
		destination.definition, destination.definitionComplete, destination.domainUses = normalized.scalarDefinition()
	}
	return f.embedded(storage, term, destination)
}

// ValueFor declares a positional value that contributes to an existing typed destination.
func (f *ArgumentFormBuilder[C]) ValueFor[T any](destination destinationLike[C, T], name string) ArgumentDeclaration[C, T] {
	count := Count.Exactly(1)
	term := argumentTermDraft{
		kind:  argumentTermValue,
		name:  name,
		count: count,
	}
	return f.attached(destination, term)
}

// Sequence declares a positional sequence whose accepted element count is constrained by count and
// whose values preserve input order.
func (f *ArgumentFormBuilder[C]) Sequence[T any](destination destinationLike[C, []T], name string, count CountRange) ArgumentDeclaration[C, []T] {
	term := argumentTermDraft{
		kind:  argumentTermSequence,
		name:  name,
		count: count,
	}
	return f.attached(destination, term)
}

// Tokens declares a positional value parsed from a TokenLanguage.
func (f *ArgumentFormBuilder[C]) Tokens[T any](destination destinationLike[C, T], name string, language TokenLanguage[T]) ArgumentDeclaration[C, T] {
	term := argumentTermDraft{
		kind: argumentTermTokens,
		name: name,
	}
	normalized, err := normalizeTokenLanguage(language)
	if err == nil {
		term.count = normalized.count
		term.tokenLanguage = normalized
	}
	return f.attached(destination, term)
}

// Literal declares a fixed positional token that produces no destination value.
func (f *ArgumentFormBuilder[C]) Literal(token string) ArgumentLiteralDeclaration[C] {
	if f == nil {
		panicBuilderMisuse()
	}
	if f.session == nil {
		panicBuilderMisuse()
	}
	if !f.form.valid() {
		panicBuilderMisuse()
	}
	count := Count.Exactly(1)
	term := argumentTermDraft{
		kind:    argumentTermLiteral,
		literal: token,
		count:   count,
		valid:   true,
	}
	var ref argumentTermDraftRef
	f.session.use(func(draft *declarationDraft, command commandRef) {
		term.valid = term.valid && f.form.ownedBy(draft.identity)
		position := draft.nextPosition()
		ref = draft.stageArgumentTerm(command, f.profile, f.form, position, term, destinationRef{})
	})
	declaration := ArgumentLiteralDeclaration[C]{
		state: f.session,
		term:  ref,
	}
	return declaration
}

// Remainder declares a positional term that captures remaining tokens into the destination,
// subject to count.
func (f *ArgumentFormBuilder[C]) Remainder(destination destinationLike[C, []string], name string, count CountRange) ArgumentDeclaration[C, []string] {
	term := argumentTermDraft{
		kind:  argumentTermRemainder,
		name:  name,
		count: count,
	}
	return f.attached(destination, term)
}

// PassThrough declares a positional term that passes consumed tokens through to the destination,
// subject to count.
func (f *ArgumentFormBuilder[C]) PassThrough(destination destinationLike[C, []string], name string, count CountRange) ArgumentDeclaration[C, []string] {
	term := argumentTermDraft{
		kind:  argumentTermPassThrough,
		name:  name,
		count: count,
	}
	return f.attached(destination, term)
}

// String declares a string positional value using the built-in string language.
func (f *ArgumentFormBuilder[C]) String(storage *string, name string) ArgumentDeclaration[C, string] {
	language := Value.String()
	return f.Value(storage, name, language)
}

// Int declares an integer positional value using the built-in integer language.
func (f *ArgumentFormBuilder[C]) Int(storage *int, name string) ArgumentDeclaration[C, int] {
	language := Value.Int()
	return f.Value(storage, name, language)
}

// Strings declares an ordered sequence of string positional values constrained by count.
func (f *ArgumentFormBuilder[C]) Strings(storage *[]string, name string, count CountRange) ArgumentDeclaration[C, []string] {
	language := Value.String()
	normalized, err := normalizeValueLanguage[string](language)
	if err != nil {
		panic(err)
	}
	definition, complete, uses := normalized.sequenceDefinition()
	term := argumentTermDraft{
		kind:  argumentTermSequence,
		name:  name,
		count: count,
	}
	destination := destinationDraft{
		kind:               destinationDeclarationSequence,
		languageValid:      true,
		definition:         definition,
		definitionComplete: complete,
		domainUses:         uses,
	}
	return f.embedded(storage, term, destination)
}

// HyphenValueMode selects how a value-producing flag or positional argument may consume tokens
// that begin with a hyphen.
type HyphenValueMode uint8

const (
	// HyphenValueUnknown is the unspecified hyphen-value mode and is not a valid explicit policy.
	HyphenValueUnknown HyphenValueMode = iota
	// HyphenValueDisallow prevents a value-producing term from consuming hyphen-prefixed tokens as
	// values.
	HyphenValueDisallow
	// HyphenValueNegativeNumbers permits hyphen-prefixed tokens only when they are valid negative
	// numbers for the supported signed-integer language.
	HyphenValueNegativeNumbers
	// HyphenValueAllow permits hyphen-prefixed tokens to be consumed as values.
	HyphenValueAllow
)

type argumentAuthoringState struct {
	mode         argumentAuthoringMode
	implicitForm argumentFormDraftRef
}

type argumentAuthoringMode uint8

const (
	argumentAuthoringModeUnset argumentAuthoringMode = iota
	argumentAuthoringModeImplicit
	argumentAuthoringModeExplicit
	argumentAuthoringModeDelegated
)

func (a *Arguments[C]) implicitForm() *ArgumentFormBuilder[C] {
	if a == nil {
		panicBuilderMisuse()
	}
	if a.session == nil {
		panicBuilderMisuse()
	}
	if a.authoring == nil {
		panicBuilderMisuse()
	}

	if !a.authoring.implicitForm.valid() {
		validMode := a.authoring.mode == argumentAuthoringModeUnset || a.authoring.mode == argumentAuthoringModeImplicit
		if a.authoring.mode == argumentAuthoringModeUnset {
			a.authoring.mode = argumentAuthoringModeImplicit
		}
		a.session.use(func(draft *declarationDraft, command commandRef) {
			a.authoring.implicitForm = stageArgumentFormOnDraft(a.session, a.profile, draft, command, validMode)
		})
	}

	builder := ArgumentFormBuilder[C]{
		Config:  a.Config,
		session: a.session,
		profile: a.profile,
		form:    a.authoring.implicitForm,
	}

	return &builder
}

// attached stages a term that contributes to an existing destination. The
// typed public authoring operation establishes the term's actual variant.
func (f *ArgumentFormBuilder[C]) attached[T any](destination destinationLike[C, T], term argumentTermDraft) ArgumentDeclaration[C, T] {
	if f == nil {
		panicBuilderMisuse()
	}
	if f.session == nil {
		panicBuilderMisuse()
	}
	if !f.form.valid() {
		panicBuilderMisuse()
	}
	handle := destinationHandleOf(destination)
	term.valid = handle != nil && term.count.valid
	var ref argumentTermDraftRef
	f.session.use(func(draft *declarationDraft, command commandRef) {
		destinationRef, ok := draft.stagedDestinationRef(handle)
		term.valid = term.valid && f.form.ownedBy(draft.identity) && ok
		position := draft.nextPosition()
		ref = draft.stageArgumentTerm(command, f.profile, f.form, position, term, destinationRef)
	})
	bound := Destination[C, T]{
		handle: handle,
	}
	declaration := ArgumentDeclaration[C, T]{
		state:       f.session,
		destination: bound,
		term:        ref,
	}
	return declaration
}

// embedded establishes the destination's configuration binding and stages the
// term and its destination at one declaration position.
func (f *ArgumentFormBuilder[C]) embedded[T any](storage *T, term argumentTermDraft, destination destinationDraft) ArgumentDeclaration[C, T] {
	if f == nil {
		panicBuilderMisuse()
	}
	if f.session == nil {
		panicBuilderMisuse()
	}
	if !f.form.valid() {
		panicBuilderMisuse()
	}
	binding, ok := bindConfigurationStorage(f.Config, storage)
	destination.storage = storage
	destination.binding = binding
	destination.valid = storage != nil && ok
	term.valid = term.count.valid && validEmbeddedDestinationDraft(destination)
	var ref argumentTermDraftRef
	var handle *destinationHandle
	f.session.use(func(draft *declarationDraft, command commandRef) {
		position := draft.nextPosition()
		term.valid = term.valid && f.form.ownedBy(draft.identity)
		var destinationRef destinationRef
		destinationRef, handle = f.session.stageDestinationAt(f.profile, position, destination)
		ref = draft.stageArgumentTerm(command, f.profile, f.form, position, term, destinationRef)
	})
	bound := Destination[C, T]{
		handle: handle,
	}
	declaration := ArgumentDeclaration[C, T]{
		state:       f.session,
		destination: bound,
		term:        ref,
	}
	return declaration
}

// AvailableWhen sets the structural availability condition for this argument form; unavailable
// forms are excluded before downstream selection and execution.
func (d ArgumentFormDeclaration[C]) AvailableWhen(condition Condition) ArgumentFormDeclaration[C] {
	if !d.form.valid() {
		panicBuilderMisuse()
	}
	target := authoringArgumentFormConditionTarget{
		reference: d.form,
	}
	stageAvailabilityCondition(d.state, grammarProfileCaseRef{}, target, condition)
	return d
}

// VisibleWhen sets the presentation visibility condition for this argument form without changing
// whether an otherwise available form may be selected.
func (d ArgumentFormDeclaration[C]) VisibleWhen(condition Condition) ArgumentFormDeclaration[C] {
	if !d.form.valid() {
		panicBuilderMisuse()
	}
	target := authoringArgumentFormConditionTarget{
		reference: d.form,
	}
	stageVisibilityCondition(d.state, grammarProfileCaseRef{}, target, condition)
	return d
}

// Selects declares the destination value selected when this argument form is the effective form.
func (d ArgumentFormDeclaration[C]) Selects[T any](destination destinationLike[C, T], value T) ArgumentFormDeclaration[C] {
	if !d.form.valid() || d.state == nil {
		panicBuilderMisuse()
	}
	handle := destinationHandleOf(destination)
	stageArgumentFormSelection(d.state, d.form, handle, value)
	return d
}

func mutateArgumentTerm(session *declarationSession, ref argumentTermDraftRef, mutate func(*argumentTermDraft)) {
	if session == nil || !ref.issued() {
		panicBuilderMisuse()
	}

	session.use(func(draft *declarationDraft, _ commandRef) {
		if !ref.ownedBy(draft.identity) {
			panic("cli: issued argument reference changed owner")
		}
		record, ok := draft.argumentTerms.resolve(draft, ref)
		if !ok {
			panic("cli: issued argument draft cannot resolve")
		}
		mutate(record)
	})
}

func (d ArgumentDeclaration[C, T]) destinationFor(*C, *T) {}

func (d ArgumentDeclaration[C, T]) destinationHandle() *destinationHandle {
	return d.destination.destinationHandle()
}

// ArgumentDeclaration identifies one staged value-producing positional argument and preserves its
// typed Destination. Visibility, availability, replacement, and destination relationships are
// configured through this declaration. The zero value is invalid; copies identify the same
// declaration, and retained, concurrent, or cross-scope use is builder lifecycle misuse.
type ArgumentDeclaration[C, T any] struct {
	state       *declarationSession
	destination Destination[C, T]
	term        argumentTermDraftRef
}

// ArgumentFormDeclaration identifies one staged explicit positional argument form and may
// participate in replacement relationships within its owning scope. The zero value is invalid;
// copies identify the same declaration, and retained, concurrent, or cross-scope use is builder
// lifecycle misuse.
type ArgumentFormDeclaration[C any] struct {
	state *declarationSession
	form  argumentFormDraftRef
}

// ArgumentLiteralDeclaration identifies one staged literal positional term and may participate in
// replacement relationships within its owning scope. The zero value is invalid; copies identify
// the same declaration, and retained, concurrent, or cross-scope use is builder lifecycle misuse.
type ArgumentLiteralDeclaration[C any] struct {
	state *declarationSession
	term  argumentTermDraftRef
}

// Destination returns the typed destination produced by this positional argument.
func (d ArgumentDeclaration[C, T]) Destination() Destination[C, T] {
	return d.destination
}

// VisibleWhen makes the flag visible only when condition holds without changing the declaration
// identity.
func (d FlagDeclaration[C, T]) VisibleWhen(condition Condition) FlagDeclaration[C, T] {
	if !d.flag.valid() {
		panicBuilderMisuse()
	}
	target := authoringFlagConditionTarget{
		reference: d.flag,
	}
	stageVisibilityCondition(d.state, grammarProfileCaseRef{}, target, condition)
	return d
}

// AvailableWhen makes the positional argument structurally available only when condition holds.
func (d ArgumentDeclaration[C, T]) AvailableWhen(condition Condition) ArgumentDeclaration[C, T] {
	if !d.term.valid() {
		panicBuilderMisuse()
	}
	target := authoringArgumentTermConditionTarget{
		reference: d.term,
	}
	stageAvailabilityCondition(d.state, grammarProfileCaseRef{}, target, condition)
	return d
}

// VisibleWhen makes the positional argument visible only when condition holds without changing its
// declaration identity.
func (d ArgumentDeclaration[C, T]) VisibleWhen(condition Condition) ArgumentDeclaration[C, T] {
	if !d.term.valid() {
		panicBuilderMisuse()
	}
	target := authoringArgumentTermConditionTarget{
		reference: d.term,
	}
	stageVisibilityCondition(d.state, grammarProfileCaseRef{}, target, condition)
	return d
}

// Greedy selects greedy token allocation for the positional term.
func (d ArgumentDeclaration[C, T]) Greedy() ArgumentDeclaration[C, T] {
	return d.argumentAllocation(argumentAllocationGreedy)
}

// Minimal selects minimal token allocation for the positional term.
func (d ArgumentDeclaration[C, T]) Minimal() ArgumentDeclaration[C, T] {
	return d.argumentAllocation(argumentAllocationMinimal)
}

func (d ArgumentDeclaration[C, T]) argumentAllocation(allocation argumentAllocationPreference) ArgumentDeclaration[C, T] {
	applyAllocation := func(term *argumentTermDraft) {
		if term.allocation != argumentAllocationUnspecified {
			term.valid = false
			return
		}
		term.allocation = allocation
	}
	mutateArgumentTerm(d.state, d.term, applyAllocation)
	return d
}

// HyphenValues sets how hyphen-prefixed tokens may be consumed by this positional term.
func (d ArgumentDeclaration[C, T]) HyphenValues(mode HyphenValueMode) ArgumentDeclaration[C, T] {
	applyHyphenValues := func(term *argumentTermDraft) {
		if term.hyphenValuesSet {
			term.valid = false
			return
		}
		term.hyphenValuesSet = true
		term.hyphenValues = mode
	}
	mutateArgumentTerm(d.state, d.term, applyHyphenValues)
	return d
}

// Description sets presentation text for the positional term.
func (d ArgumentDeclaration[C, T]) Description(text string) ArgumentDeclaration[C, T] {
	applyDescription := func(term *argumentTermDraft) {
		if term.descriptionSet {
			term.valid = false
			return
		}
		term.descriptionSet = true
		term.description = text
	}
	mutateArgumentTerm(d.state, d.term, applyDescription)
	return d
}

// Hidden omits the positional term from ordinary presentation.
func (d ArgumentDeclaration[C, T]) Hidden() ArgumentDeclaration[C, T] {
	applyHidden := func(term *argumentTermDraft) {
		if term.hidden {
			term.valid = false
			return
		}
		term.hidden = true
	}
	mutateArgumentTerm(d.state, d.term, applyHidden)
	return d
}

// Release attaches the declared release lifecycle to the positional term.
func (d ArgumentDeclaration[C, T]) Release(lifecycle ReleaseLifecycle) ArgumentDeclaration[C, T] {
	applyRelease := func(term *argumentTermDraft) {
		if term.releaseSet {
			term.valid = false
			return
		}
		term.releaseSet = true
		term.release = lifecycle
	}
	mutateArgumentTerm(d.state, d.term, applyRelease)
	return d
}

// Sensitive marks values produced by this positional term as sensitive.
func (d ArgumentDeclaration[C, T]) Sensitive() ArgumentDeclaration[C, T] {
	applySensitive := func(term *argumentTermDraft) {
		if term.sourceSensitive {
			term.valid = false
			return
		}
		term.sourceSensitive = true
	}
	mutateArgumentTerm(d.state, d.term, applySensitive)
	return d
}

// EndOfOptions makes this literal transfer subsequent tokens out of option recognition.
func (d ArgumentLiteralDeclaration[C]) EndOfOptions() ArgumentLiteralDeclaration[C] {
	applyEndOfOptions := func(term *argumentTermDraft) {
		if term.endOfOptions {
			term.valid = false
			return
		}
		term.endOfOptions = true
	}
	mutateArgumentTerm(d.state, d.term, applyEndOfOptions)
	return d
}

// argumentAllocationPreference resolves otherwise-ambiguous positional token
// allocation. Zero means no preference.
type argumentAllocationPreference uint8

const (
	argumentAllocationUnspecified argumentAllocationPreference = iota
	argumentAllocationGreedy
	argumentAllocationMinimal
)

type argumentTermKind uint8

const (
	argumentTermInvalid argumentTermKind = iota
	argumentTermValue
	argumentTermSequence
	argumentTermTokens
	argumentTermLiteral
	argumentTermRemainder
	argumentTermPassThrough
)

func stageArgumentFormLifecycle(session *declarationSession, target argumentFormDraftRef, lifecycle ReleaseLifecycle) {
	if session == nil || !target.valid() {
		panicBuilderMisuse()
	}

	session.use(func(draft *declarationDraft, command commandRef) {
		profile := grammarProfileCaseRef{}
		if source, ok := draft.argumentForms.resolve(draft, target); ok {
			profile = source.profile
		}
		position := draft.nextPosition()
		valid := target.ownedBy(draft.identity)
		record := lifecycleDirectiveDraft{
			position: position,
			command:  command,
			profile:  profile,
			target: authoringArgumentFormLifecycleTarget{
				reference: target,
			},
			lifecycle: lifecycle,
			valid:     valid,
		}
		draft.lifecycleDirectives.append(draft, record)
	})
}

func stageArgumentTermLifecycle(session *declarationSession, target argumentTermDraftRef, lifecycle ReleaseLifecycle) {
	if session == nil || !target.valid() {
		panicBuilderMisuse()
	}

	session.use(func(draft *declarationDraft, command commandRef) {
		profile := grammarProfileCaseRef{}
		if source, ok := draft.argumentTerms.resolve(draft, target); ok {
			profile = source.profile
		}
		position := draft.nextPosition()
		valid := target.ownedBy(draft.identity)
		record := lifecycleDirectiveDraft{
			position: position,
			command:  command,
			profile:  profile,
			target: authoringArgumentTermLifecycleTarget{
				reference: target,
			},
			lifecycle: lifecycle,
			valid:     valid,
		}
		draft.lifecycleDirectives.append(draft, record)
	})
}

func stageArgumentFormOnDraft(session *declarationSession, profile grammarProfileCaseRef, draft *declarationDraft, command commandRef, valid bool) argumentFormDraftRef {
	if session == nil || draft == nil {
		return argumentFormDraftRef{}
	}
	if session.draft != draft {
		panic("cli: declaration session draft mismatch")
	}

	position := draft.nextPosition()
	record := argumentFormDraft{
		position: position,
		command:  command,
		profile:  profile,
		valid:    valid,
	}
	return draft.argumentForms.append(draft, record)
}

func (d *declarationDraft) stageArgumentTerm(command commandRef, profile grammarProfileCaseRef, form argumentFormDraftRef, position declarationPosition, term argumentTermDraft, destination destinationRef) argumentTermDraftRef {
	if d == nil {
		panic("cli: nil declaration draft")
	}
	term.position = position
	term.command = command
	term.profile = profile
	term.form = form
	term.destination = destination
	term.completion = term.completion.snapshot()
	return d.argumentTerms.append(d, term)
}

func stageArgumentFormSelection(session *declarationSession, form argumentFormDraftRef, destination *destinationHandle, value any) {
	if session == nil || !form.valid() {
		panicBuilderMisuse()
	}
	if destination == nil {
		return
	}

	session.use(func(draft *declarationDraft, command commandRef) {
		formRecord, formOK := draft.argumentForms.resolve(draft, form)
		relation, relationOK := draft.captureDestination(destination)
		profile := grammarProfileCaseRef{}
		if formOK {
			profile = formRecord.profile
		}
		position := draft.nextPosition()
		snapshotValue := snapshotMutableValue(value)
		record := argumentFormSelectionDraft{
			position:    position,
			command:     command,
			profile:     profile,
			form:        form,
			destination: relation,
			value:       snapshotValue,
			valid:       formOK && relationOK,
		}
		draft.argumentFormSelections.append(draft, record)
	})
}

type argumentTermPayload interface{ argumentTermPayload() }

type literalArgumentTerm struct {
	text         string
	endOfOptions bool
}
type destinationArgumentTerm struct {
	kind                   ArgumentTermKind
	destination            ValueID
	hyphenValues           HyphenValueMode
	delegated              bool
	preferSubcommands      bool
	wrapperHelpDestination ValueID
	wrapperHelpSpellings   []string
}
type tokensArgumentTerm struct {
	destination  ValueID
	hyphenValues HyphenValueMode
	name         string
	syntax       []string
	language     tokenLanguage
}

func (literalArgumentTerm) argumentTermPayload()     {}
func (destinationArgumentTerm) argumentTermPayload() {}
func (tokensArgumentTerm) argumentTermPayload()      {}

type argumentTermGrammar struct {
	id         ArgumentTermID
	disabled   bool
	count      semanticCountRange
	allocation argumentAllocationPreference
	payload    argumentTermPayload
	position   declarationPosition
}

type argumentTermGrammarInput struct {
	ID                   ArgumentTermID
	Kind                 ArgumentTermKind
	Destination          ValueID
	HasDestination       bool
	Count                semanticCountRange
	Literal              string
	Allocation           argumentAllocationPreference
	EndOfOptions         bool
	HyphenValues         HyphenValueMode
	TokenName            string
	TokenSyntax          []string
	TokenLanguage        tokenLanguage
	Delegated            bool
	PreferSubcommands    bool
	WrapperHelpSpellings []string
	Position             declarationPosition
}

func (m HyphenValueMode) valid() bool {
	switch m {
	case HyphenValueDisallow, HyphenValueNegativeNumbers, HyphenValueAllow:
		return true
	default:
		return false
	}
}

func (m HyphenValueMode) normalized() HyphenValueMode {
	if m == HyphenValueUnknown {
		return HyphenValueDisallow
	}
	return m
}

func (p argumentAllocationPreference) valid() bool {
	switch p {
	case argumentAllocationUnspecified, argumentAllocationGreedy, argumentAllocationMinimal:
		return true
	default:
		return false
	}
}

func (i argumentTermGrammarInput) valid() bool {
	if !i.ID.present() {
		return false
	}
	if !i.Count.valid() {
		return false
	}
	hyphen := i.HyphenValues.normalized()
	if !hyphen.valid() {
		return false
	}
	if !i.Allocation.valid() {
		return false
	}
	if i.Kind != ArgumentTermLiteral {
		if !i.HasDestination {
			return false
		}
		if !i.Destination.present() {
			return false
		}
		if i.Literal != "" {
			return false
		}
		if i.EndOfOptions {
			return false
		}
	}
	switch i.Kind {
	case ArgumentTermLiteral:
		if i.HasDestination {
			return false
		}
		if i.Literal == "" {
			return false
		}
		if i.Count.minimum != 1 {
			return false
		}
		maximum, bounded := i.Count.Maximum()
		if !bounded {
			return false
		}
		if maximum != 1 {
			return false
		}
		if i.Allocation != argumentAllocationUnspecified {
			return false
		}
		return hyphen == HyphenValueDisallow
	case ArgumentTermValue, ArgumentTermRemainder, ArgumentTermPassThrough:
		if i.TokenName != "" {
			return false
		}
		return len(i.TokenSyntax) == 0
	case ArgumentTermTokens:
		if i.TokenName == "" {
			return false
		}
		if !i.TokenLanguage.Valid() {
			return true
		}
		return i.TokenLanguage.Name() == i.TokenName
	default:
		return false
	}
}

func acceptArgumentTermGrammar(input argumentTermGrammarInput) argumentTermGrammar {
	hyphen := input.HyphenValues.normalized()
	var payload argumentTermPayload
	switch input.Kind {
	case ArgumentTermLiteral:
		payload = literalArgumentTerm{
			text:         input.Literal,
			endOfOptions: input.EndOfOptions,
		}
	case ArgumentTermTokens:
		payload = tokensArgumentTerm{
			destination:  input.Destination,
			hyphenValues: hyphen,
			name:         input.TokenName,
			syntax:       append([]string(nil), input.TokenSyntax...),
			language:     input.TokenLanguage,
		}
	default:
		payload = destinationArgumentTerm{
			kind:                 input.Kind,
			destination:          input.Destination,
			hyphenValues:         hyphen,
			delegated:            input.Delegated,
			preferSubcommands:    input.PreferSubcommands,
			wrapperHelpSpellings: slices.Clone(input.WrapperHelpSpellings),
		}
	}
	grammar := argumentTermGrammar{
		id:         input.ID,
		count:      input.Count,
		allocation: input.Allocation,
		payload:    payload,
		position:   input.Position,
	}
	return grammar
}

func (t argumentTermGrammar) Enabled() bool { return !t.disabled }

func (t argumentTermGrammar) Kind() ArgumentTermKind {
	switch payload := t.payload.(type) {
	case literalArgumentTerm:
		return ArgumentTermLiteral
	case tokensArgumentTerm:
		return ArgumentTermTokens
	case destinationArgumentTerm:
		return payload.kind
	default:
		return ArgumentTermUnknown
	}
}

func (t argumentTermGrammar) Destination() (ValueID, bool) {
	switch payload := t.payload.(type) {
	case tokensArgumentTerm:
		return payload.destination, true
	case destinationArgumentTerm:
		return payload.destination, true
	default:
		return 0, false
	}
}

func (t argumentTermGrammar) Literal() string {
	payload, _ := t.payload.(literalArgumentTerm)
	return payload.text
}

func (t argumentTermGrammar) EndOfOptions() bool {
	payload, _ := t.payload.(literalArgumentTerm)
	return payload.endOfOptions
}

func (t argumentTermGrammar) HyphenValues() HyphenValueMode {
	switch payload := t.payload.(type) {
	case destinationArgumentTerm:
		return payload.hyphenValues
	case tokensArgumentTerm:
		return payload.hyphenValues
	default:
		return HyphenValueDisallow
	}
}

func (t argumentTermGrammar) TokenName() string {
	payload, _ := t.payload.(tokensArgumentTerm)
	return payload.name
}

func (t argumentTermGrammar) TokenLanguage() (tokenLanguage, bool) {
	payload, ok := t.payload.(tokensArgumentTerm)
	if !ok {
		return tokenLanguage{}, false
	}
	return payload.language, payload.language.Valid()
}

func (t argumentTermGrammar) TokenSyntax() []string {
	payload, _ := t.payload.(tokensArgumentTerm)
	return append([]string(nil), payload.syntax...)
}

func (t argumentTermGrammar) Delegated() bool {
	payload, ok := t.payload.(destinationArgumentTerm)
	return ok && payload.delegated
}

func (t argumentTermGrammar) PreferSubcommands() bool {
	payload, ok := t.payload.(destinationArgumentTerm)
	return ok && payload.delegated && payload.preferSubcommands
}

func (t argumentTermGrammar) WrapperHelp() (ValueID, []string, bool) {
	payload, ok := t.payload.(destinationArgumentTerm)
	if !ok || !payload.delegated || !payload.wrapperHelpDestination.present() || len(payload.wrapperHelpSpellings) == 0 {
		return 0, nil, false
	}
	return payload.wrapperHelpDestination, slices.Clone(payload.wrapperHelpSpellings), true
}

type argumentFormGrammar struct {
	id       ArgumentFormID
	command  CommandID
	profile  GrammarProfileID
	terms    []argumentTermGrammar
	position declarationPosition
	enabled  bool
}

func cloneArgumentTermGrammars(input []argumentTermGrammar) []argumentTermGrammar {
	result := append([]argumentTermGrammar(nil), input...)
	for i := range result {
		switch payload := result[i].payload.(type) {
		case tokensArgumentTerm:
			payload.syntax = append([]string(nil), payload.syntax...)
			result[i].payload = payload
		case destinationArgumentTerm:
			if len(payload.wrapperHelpSpellings) != 0 {
				payload.wrapperHelpSpellings = slices.Clone(payload.wrapperHelpSpellings)
				result[i].payload = payload
			}
		}
	}
	return result
}

func cloneArgumentFormGrammars(input []argumentFormGrammar) []argumentFormGrammar {
	result := append([]argumentFormGrammar(nil), input...)
	for i := range result {
		result[i].terms = cloneArgumentTermGrammars(input[i].terms)
	}
	return result
}

func (f argumentFormGrammar) Terms() []argumentTermGrammar {
	return append([]argumentTermGrammar(nil), f.terms...)
}

type argumentFormSelection struct {
	destination ValueID
	value       any
}

func acceptArgumentFormSelection(destination ValueID, value any) argumentFormSelection {
	mustDestination(destination)
	selection := argumentFormSelection{
		destination: destination,
		value:       value,
	}
	return selection
}

type argumentFormRecord struct {
	meta       recordMeta[ArgumentFormID]
	command    CommandID
	selections []argumentFormSelection
	lifecycle  ReleaseLifecycle
}

func acceptArgumentFormRecord(id ArgumentFormID, command CommandID, position declarationPosition) argumentFormRecord {
	mustCommand(command)
	meta := acceptRecordMeta(id, position)
	record := argumentFormRecord{
		meta:    meta,
		command: command,
	}
	return record
}

func (r argumentFormRecord) Selections() []argumentFormSelection {
	return append([]argumentFormSelection(nil), r.selections...)
}

type argumentTermRecord struct {
	meta            recordMeta[ArgumentTermID]
	form            ArgumentFormID
	destination     ValueID
	presentation    presentation
	name            string
	sourceSensitive bool
	lifecycle       ReleaseLifecycle
	completion      completionDeclaration
}

func acceptArgumentTermRecord(id ArgumentTermID, form ArgumentFormID, position declarationPosition) argumentTermRecord {
	if !form.present() {
		panic("semantic: invalid argument-form identity")
	}
	meta := acceptRecordMeta(id, position)
	record := argumentTermRecord{
		meta: meta,
		form: form,
	}
	return record
}

func acceptArgumentValueTermRecord(id ArgumentTermID, form ArgumentFormID, destination ValueID, position declarationPosition) argumentTermRecord {
	mustDestination(destination)
	record := acceptArgumentTermRecord(id, form, position)
	record.destination = destination
	return record
}

func (r argumentTermRecord) Completion() (completionDeclaration, bool) {
	return r.completion, r.completion.Valid()
}

func (r argumentTermRecord) Destination() (ValueID, bool) {
	return r.destination, r.destination.present()
}

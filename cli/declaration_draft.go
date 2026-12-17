package cli

import (
	"context"
	"errors"
	"slices"
	"sync"
)

type declarationRecordKind uint8

const (
	declarationRecordInvalid declarationRecordKind = iota
	declarationRecordDestination
	declarationRecordValueDirective
	declarationRecordDialectDirective
	declarationRecordFlag
	declarationRecordFlagSpelling
	declarationRecordFlagSpellingDirective
	declarationRecordArgumentForm
	declarationRecordArgumentTerm
	declarationRecordArgumentFormSelection
	declarationRecordCommand
	declarationRecordConditionPolicy
	declarationRecordLifecycleDirective
	declarationRecordGrammarProfileSwitch
	declarationRecordGrammarProfileCase
	declarationRecordRule
	declarationRecordRuleDirective
	declarationRecordAdvisory
	declarationRecordAdvisoryDirective
	declarationRecordNoticeSuppression
	declarationRecordShortcut
	declarationRecordShortcutDirective
	declarationRecordProvider
	declarationRecordSignalClear
	declarationRecordSignalPolicy
	declarationRecordHelpGroup
	declarationRecordReplacement
	declarationRecordAccess
)

var errInvalidMiddlewareDeclaration = errors.New("cli: invalid middleware declaration")

type draftIdentity struct {
	_ byte
}

type draftRef[T any] struct {
	draft      *draftIdentity
	index      int
	generation uint64
}

func (r draftRef[T]) valid() bool {
	return r.draft != nil && r.index >= 0 && r.generation != 0
}

func (r draftRef[T]) issued() bool {
	return r.valid()
}

func (r draftRef[T]) ownedBy(owner *draftIdentity) bool {
	return owner != nil && r.valid() && r.draft == owner
}

type draftEntry[T any] struct {
	generation uint64
	value      T
}

type declarationFamily[T any] struct {
	entries []draftEntry[T]
}

func (f *declarationFamily[T]) append(draft *declarationDraft, value T) draftRef[T] {
	if draft == nil {
		panic("cli: nil declaration draft")
	}
	if draft.identity == nil {
		draft.identity = &draftIdentity{}
	}
	draft.generation++
	if draft.generation == 0 {
		panic("cli: declaration reference generation exhausted")
	}
	ref := draftRef[T]{
		draft:      draft.identity,
		index:      len(f.entries),
		generation: draft.generation,
	}
	f.entries = append(f.entries, draftEntry[T]{
		generation: ref.generation,
		value:      value,
	})
	return ref
}

func (f *declarationFamily[T]) resolve(draft *declarationDraft, ref draftRef[T]) (*T, bool) {
	if draft == nil {
		return nil, false
	}
	if !ref.valid() {
		return nil, false
	}
	if ref.draft != draft.identity {
		return nil, false
	}
	if ref.index >= len(f.entries) {
		return nil, false
	}
	entry := &f.entries[ref.index]
	if entry.generation != ref.generation {
		return nil, false
	}
	return &entry.value, true
}

func (f *declarationFamily[T]) mustResolve(draft *declarationDraft, ref draftRef[T]) *T {
	value, ok := f.resolve(draft, ref)
	if !ok {
		panic("cli: issued declaration reference cannot resolve")
	}
	return value
}

type (
	commandRef      = draftRef[commandDraft]
	destinationRef  = draftRef[destinationDraft]
	flagRef         = draftRef[flagDraft]
	flagSpellingRef = draftRef[flagSpellingDraft]
)

type declarationDraft struct {
	localBindings *destinationMembership
	identity      *draftIdentity
	scope         identityScope
	position      declarationPosition
	generation    uint64

	root commandRef

	commands      declarationFamily[commandDraft]
	destinations  declarationFamily[destinationDraft]
	flags         declarationFamily[flagDraft]
	flagSpellings declarationFamily[flagSpellingDraft]

	valueDirectives        declarationFamily[valueDirectiveDraft]
	dialectDirectives      declarationFamily[dialectDirectiveDraft]
	flagSpellingDirectives declarationFamily[flagSpellingDirectiveDraft]
	argumentForms          declarationFamily[argumentFormDraft]
	argumentTerms          declarationFamily[argumentTermDraft]
	argumentFormSelections declarationFamily[argumentFormSelectionDraft]
	conditionPolicies      declarationFamily[conditionPolicyDraft]
	lifecycleDirectives    declarationFamily[lifecycleDirectiveDraft]
	grammarProfileSwitches declarationFamily[grammarProfileSwitchDraft]
	grammarProfileCases    declarationFamily[grammarProfileCaseDraft]
	rules                  declarationFamily[ruleDraft]
	ruleDirectives         declarationFamily[ruleDirectiveDraft]
	advisories             declarationFamily[advisoryDraft]
	advisoryDirectives     declarationFamily[advisoryDirectiveDraft]
	noticeSuppressions     declarationFamily[noticeSuppressionDraft]
	shortcuts              declarationFamily[shortcutDraft]
	shortcutDirectives     declarationFamily[shortcutDirectiveDraft]
	providers              declarationFamily[commandProviderDraft]
	signalEndpoints        declarationFamily[signalEndpointDraft]
	signalClears           declarationFamily[signalClearDraft]
	signalPolicies         declarationFamily[signalPolicyDraft]
	helpGroups             declarationFamily[helpGroupDraft]
	replacements           declarationFamily[replacementDraft]
	accesses               declarationFamily[accessDraft]

	actions         authoringIntrinsicActions
	shellCompletion shellCompletionDraft

	rejections []declarationRejection
}

type declarationRejection struct {
	position declarationPosition
	cause    error
}

type declarationRejectionError struct {
	rejections []declarationRejection
}

func (e declarationRejectionError) Error() string { return "cli: declarations rejected" }

func (e declarationRejectionError) Unwrap() []error {
	causes := make([]error, len(e.rejections))
	for index, rejection := range e.rejections {
		causes[index] = rejection.cause
	}
	return causes
}

func (d *declarationDraft) nextPosition() declarationPosition {
	if d == nil {
		panic("cli: nil declaration draft")
	}
	d.position++
	if d.position == 0 {
		panic("cli: declaration position exhausted")
	}
	return d.position
}

func (d *declarationDraft) reject(position declarationPosition, cause error) {
	if d == nil {
		panic("cli: nil declaration draft")
	}
	if cause == nil {
		panic("cli: nil declaration rejection")
	}
	d.rejections = append(d.rejections, declarationRejection{
		position: position,
		cause:    cause,
	})
}

func (d *declarationDraft) rejectionError() error {
	if d == nil || len(d.rejections) == 0 {
		return nil
	}
	retainedRejections := slices.Clone(d.rejections)
	failure := declarationRejectionError{
		rejections: retainedRejections,
	}
	return failure
}

type declarationContribution struct {
	draft          *declarationDraft
	snapshot       declarationDraft
	rejectionCount int
	application    *applicationDraft
	signalSources  []compiledSignalSource
	signalInvalid  bool
	closed         bool
}

func (d *declarationDraft) beginContribution(application *applicationDraft) declarationContribution {
	if d == nil {
		panic("cli: nil declaration draft")
	}
	result := declarationContribution{
		draft:          d,
		snapshot:       *d,
		rejectionCount: len(d.rejections),
		application:    application,
	}
	if application != nil {
		result.signalSources = application.signalSources
		result.signalInvalid = application.invalidSignalDeclaration
	}
	return result
}

func (c *declarationContribution) rejected() bool {
	return c == nil || c.draft == nil || len(c.draft.rejections) != c.rejectionCount
}

func (c *declarationContribution) commit() {
	if c == nil {
		panic("cli: nil declaration contribution")
	}
	if c.closed {
		panic("cli: declaration contribution already closed")
	}
	c.closed = true
}

func (c *declarationContribution) rollback() {
	if c == nil {
		return
	}
	if c.closed {
		return
	}
	if c.draft == nil {
		return
	}
	draft := c.draft
	position := draft.position
	generation := draft.generation
	rejections := draft.rejections
	*draft = c.snapshot
	draft.position = position
	draft.generation = generation
	draft.rejections = rejections
	if c.application != nil {
		if len(c.application.signalSources) > len(c.signalSources) {
			clear(c.application.signalSources[len(c.signalSources):])
		}
		c.application.signalSources = c.signalSources
		c.application.invalidSignalDeclaration = c.signalInvalid
		// Do not reuse exported Signal identities from a rejected callback.
		// application.nextSignalID remains monotonic across rollbacks.
	}
	c.closed = true
}

// commandParent holds exactly one staged or accepted parent identity.
// The two forms exist because static and provider declarations resolve
// their parent against different identity authorities.
type commandParent struct {
	staged   commandRef
	accepted CommandID
}

func (p commandParent) valid() bool {
	stagedValid := p.staged.valid()
	acceptedPresent := p.accepted.present()
	return stagedValid != acceptedPresent
}

type commandDraft struct {
	position  declarationPosition
	parent    commandParent
	profile   grammarProfileCaseRef
	helpGroup helpGroupRef

	name        string
	aliases     []CommandAlias
	description Description
	examples    []Example
	hidden      bool
	defaults    commandDefaultDraft
	release     ReleaseLifecycle

	makeConfig        func() any
	middleware        []commandMiddleware
	requireSubcommand bool
	handler           commandHandler
	intrinsic         bool
}

type destinationDraft struct {
	position declarationPosition
	command  commandRef
	profile  grammarProfileCaseRef
	handle   *destinationHandle

	kind               destinationDeclarationKind
	storage            any
	languageValid      bool
	sensitive          bool
	computation        authoringValueComputation
	binding            configurationBinding
	domainUses         []authoringDomainUse
	definition         destinationDefinition
	definitionComplete bool
	intrinsic          bool
	valid              bool
}

type flagDraft struct {
	position    declarationPosition
	command     commandRef
	profile     grammarProfileCaseRef
	helpGroup   helpGroupRef
	destination destinationRef

	producer   flagProducerKind
	completion authoringCompletion

	tokenLanguage       any
	keyedEntriesParser  KeyedEntriesParser
	tokenCount          CountRange
	occurrences         CountRange
	occurrencesSet      bool
	valuesPerOccurrence CountRange
	valuesSet           bool
	delimiter           string
	delimiterSet        bool
	terminator          string
	terminatorSet       bool
	hyphenValues        HyphenValueMode
	hyphenValuesSet     bool
	placement           FlagPlacement
	placementSet        bool
	required            bool
	valueName           string
	valueNameSet        bool
	description         string
	descriptionSet      bool
	hidden              bool
	localeSelector      bool
	release             ReleaseLifecycle
	releaseSet          bool
	valid               bool
}

type flagSpellingDraft struct {
	position declarationPosition
	flag     flagRef

	kind  flagSpellingKind
	text  string
	valid bool
}

func compileMiddleware[C any](middleware []Middleware[C]) ([]commandMiddleware, error) {
	result := make([]commandMiddleware, len(middleware))
	for index, middleware := range middleware {
		if middleware == nil {
			return nil, errInvalidMiddlewareDeclaration
		}
		typed := middleware
		result[index] = func(ctx context.Context, configuration any, next func(context.Context) error) error {
			config, ok := configuration.(*C)
			if !ok || config == nil {
				panic("cli: invalid middleware configuration")
			}
			return typed(ctx, config, next)
		}
	}
	return result, nil
}

func compileHandler[C any](handler Handler[C]) commandHandler {
	if handler == nil {
		return nil
	}
	typed := handler
	return func(ctx context.Context, configuration any) error {
		config, ok := configuration.(*C)
		if !ok || config == nil {
			panic("cli: invalid command handler configuration")
		}
		return typed(ctx, config)
	}
}

func stageRoot[C any](draft *applicationDraft, requireSubcommand bool, run Handler[C]) commandRef {
	if draft == nil {
		panic("cli: nil application draft")
	}
	handler := compileHandler(run)
	position := draft.declarations.nextPosition()
	retainedMiddleware := slices.Clone(draft.middleware)
	root := commandDraft{
		position:          position,
		name:              draft.name,
		requireSubcommand: requireSubcommand,
		makeConfig: func() any {
			return new(C)
		},
		middleware: retainedMiddleware,
		handler:    handler,
	}
	ref := draft.declarations.commands.append(&draft.declarations, root)
	draft.declarations.root = ref
	if requireSubcommand && handler != nil {
		draft.declarations.reject(position, errInvalidAuthoringTransaction)
	}
	return ref
}

func stageCommand[C any](draft *declarationDraft, parent commandParent, command Command[C]) commandRef {
	if draft == nil {
		panic("cli: nil declaration draft")
	}
	position := draft.nextPosition()
	middleware, err := compileMiddleware(command.Middleware)
	if err != nil {
		draft.reject(position, err)
	}
	handler := compileHandler(command.Run)
	retainedAliases := slices.Clone(command.Aliases)
	retainedExamples := slices.Clone(command.Examples)
	staged := commandDraft{
		position:          position,
		parent:            parent,
		name:              command.Name,
		aliases:           retainedAliases,
		description:       command.Description,
		examples:          retainedExamples,
		hidden:            command.Hidden,
		release:           command.Release,
		requireSubcommand: command.RequireSubcommand,
		makeConfig: func() any {
			return new(C)
		},
		middleware: middleware,
		handler:    handler,
	}
	ref := draft.commands.append(draft, staged)
	if command.Name == "" {
		draft.reject(position, errInvalidAuthoringTransaction)
	}
	if command.RequireSubcommand && handler != nil {
		draft.reject(position, errInvalidAuthoringTransaction)
	}
	return ref
}

// The declaration draft stores callback-time semantics directly. Each record
// has one mutable owner: its declarationFamily entry. Immutable application
// acceptance happens only in applicationDraft.commit.

type valueDirectiveDraft struct {
	position declarationPosition
	command  commandRef
	profile  grammarProfileCaseRef

	kind             valueDirectiveKind
	destination      destinationIdentity
	value            any
	computation      authoringValueComputation
	policies         []ResolutionPolicy
	name             string
	sensitive        bool
	environmentShape environmentInputShape
	delimiter        string
	valid            bool
}

type dialectDirectiveDraft struct {
	position declarationPosition
	command  commandRef
	profile  grammarProfileCaseRef

	kind          dialectDirectiveKind
	flagOrder     FlagOrder
	clustering    ShortFlagClustering
	matching      NameMatching
	normalization NameNormalization
	dashless      DashlessFlagMode
	tokens        []string
	enabled       bool
	placement     FlagPlacement
	valid         bool
}

type flagSpellingDirectiveDraft struct {
	position declarationPosition
	command  commandRef
	profile  grammarProfileCaseRef
	spelling flagSpellingRef

	kind          flagSpellingDirectiveKind
	forms         []FlagValueForm
	value         any
	sourceOptions []SourceOption
	lifecycle     ReleaseLifecycle
	valid         bool
}

type argumentFormDraft struct {
	position declarationPosition
	command  commandRef
	profile  grammarProfileCaseRef
	valid    bool
}

type argumentTermDraft struct {
	position    declarationPosition
	command     commandRef
	profile     grammarProfileCaseRef
	form        argumentFormDraftRef
	destination destinationRef

	kind          argumentTermKind
	name          string
	count         CountRange
	tokenLanguage any
	literal       string
	completion    authoringCompletion

	optional               bool
	allocation             argumentAllocationPreference
	hyphenValues           HyphenValueMode
	hyphenValuesSet        bool
	description            string
	descriptionSet         bool
	hidden                 bool
	release                ReleaseLifecycle
	releaseSet             bool
	sourceSensitive        bool
	endOfOptions           bool
	delegated              bool
	preferSubcommands      bool
	wrapperHelpSet         bool
	wrapperHelpDestination destinationRef
	wrapperHelpSpellings   []string
	valid                  bool
}

type argumentFormSelectionDraft struct {
	position    declarationPosition
	command     commandRef
	profile     grammarProfileCaseRef
	form        argumentFormDraftRef
	destination destinationIdentity
	value       any
	valid       bool
}

type conditionPolicyDraft struct {
	position declarationPosition
	command  commandRef
	profile  grammarProfileCaseRef

	target    authoringConditionTarget
	effect    ConditionEffect
	condition Condition
	valid     bool
}

type lifecycleDirectiveDraft struct {
	position declarationPosition
	command  commandRef
	profile  grammarProfileCaseRef

	target    authoringLifecycleTarget
	lifecycle ReleaseLifecycle
	valid     bool
}

type grammarProfileSwitchDraft struct {
	position declarationPosition
	command  commandRef

	selector destinationIdentity
	equal    valueEquality
	valid    bool
}

type grammarProfileCaseDraft struct {
	position  declarationPosition
	command   commandRef
	switchRef grammarProfileSwitchRef

	value       any
	defaultCase bool
	valid       bool
}

type ruleDraft struct {
	position declarationPosition
	command  commandRef
	profile  grammarProfileCaseRef

	kind             RuleKind
	code             RuleCode
	activation       RuleCondition
	destinations     []destinationIdentity
	operands         []any
	count            CountRange
	pattern          string
	callbackKind     ruleCallbackKind
	callback         authoringRuleCallback
	builtinPredicate authoringBuiltinRulePredicate
	valid            bool
}

type ruleDirectiveDraft struct {
	position declarationPosition
	command  commandRef
	profile  grammarProfileCaseRef
	rule     ruleDraftRef

	kind        ruleDirectiveKind
	destination destinationIdentity
	optional    bool
	valid       bool
}

type advisoryDraft struct {
	position declarationPosition
	command  commandRef
	profile  grammarProfileCaseRef

	kind      AdvisoryKind
	advisory  Advisory
	condition Condition
	callback  authoringAdvisoryCallback
	valid     bool
}

type advisoryDirectiveDraft struct {
	position declarationPosition
	command  commandRef
	profile  grammarProfileCaseRef
	advisory advisoryDraftRef

	kind        advisoryDirectiveKind
	name        string
	destination destinationIdentity
	optional    bool
	valid       bool
}

type noticeSuppressionDraft struct {
	position declarationPosition
	command  commandRef
	profile  grammarProfileCaseRef

	condition Condition
	match     NoticeMatch
	valid     bool
}

type shortcutDraft struct {
	position declarationPosition
	command  commandRef
	profile  grammarProfileCaseRef

	name        string
	description Description
	examples    []Example
	args        []string
	appendArgs  []string
	hidden      bool
	release     ReleaseLifecycle
	valid       bool
}

type shortcutDirectiveDraft struct {
	position declarationPosition
	command  commandRef
	profile  grammarProfileCaseRef
	shortcut shortcutDraftRef

	kind          commandShortcutDirectiveKind
	destination   destinationIdentity
	value         any
	sourceOptions []SourceOption
	replacement   shortcutDraftRef
	valid         bool
}

type commandProviderDraft struct {
	position  declarationPosition
	command   commandRef
	profile   grammarProfileCaseRef
	helpGroup helpGroupRef

	dependencies []authoringDestinationDependency
	provide      commandProviderFunc
	discovery    bool
	valid        bool
}

type signalEndpointDraft struct {
	binding configurationBinding
	adapt   signalEndpointAdapter
	valid   bool
}

type signalClearDraft struct {
	position declarationPosition
	command  commandRef
	profile  grammarProfileCaseRef
	valid    bool
}

type signalPolicyDraft struct {
	position declarationPosition
	command  commandRef
	profile  grammarProfileCaseRef

	match *authoringSignalMatch
	plan  *signalActionPlanState
	valid bool
}

type helpGroupDraft struct {
	position declarationPosition
	command  commandRef
	profile  grammarProfileCaseRef

	family helpGroupFamily
	title  string
	order  HelpGroupOrder
	valid  bool
}

type replacementDraft struct {
	position declarationPosition
	command  commandRef
	profile  grammarProfileCaseRef

	source authoringReplacementTarget
	target authoringReplacementTarget
	valid  bool
}

type accessDraft struct {
	position declarationPosition
	command  commandRef
	profile  grammarProfileCaseRef

	kind    accessDeclarationKind
	source  destinationIdentity
	target  configurationBinding
	prepare executionAccessPrepare
	valid   bool
}

type (
	valueDirectiveRef       = draftRef[valueDirectiveDraft]
	argumentFormDraftRef    = draftRef[argumentFormDraft]
	argumentTermDraftRef    = draftRef[argumentTermDraft]
	grammarProfileSwitchRef = draftRef[grammarProfileSwitchDraft]
	grammarProfileCaseRef   = draftRef[grammarProfileCaseDraft]
	ruleDraftRef            = draftRef[ruleDraft]
	advisoryDraftRef        = draftRef[advisoryDraft]
	shortcutDraftRef        = draftRef[shortcutDraft]
	signalEndpointDraftRef  = draftRef[signalEndpointDraft]
	helpGroupRef            = draftRef[helpGroupDraft]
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

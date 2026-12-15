package cli

import (
	"context"
	"errors"
	"math"
	"slices"
	"time"
)

var errInvalidProviderBatch = errors.New("cli: invalid provider batch")

type providerCallbackError struct {
	cause error
}

func (e providerCallbackError) Error() string { return e.cause.Error() }
func (e providerCallbackError) Unwrap() error { return e.cause }

type providerBatchRejectionError struct {
	cause  error
	output *diagnosticProviderOutput
}

func (providerBatchRejectionError) Error() string { return "cli: invalid provider batch" }

func (e providerBatchRejectionError) Unwrap() error { return e.cause }

func (providerBatchRejectionError) Is(target error) bool {
	return target == errInvalidProviderBatch
}

func rejectProviderBatch(cause error, output *diagnosticProviderOutput) error {
	if cause == nil {
		cause = errInvalidProviderBatch
	}
	failure := providerBatchRejectionError{
		cause:  cause,
		output: output,
	}
	return failure
}

type providerCommandTarget interface {
	providerCommandTarget()
}

type stagedCommandTarget struct {
	command commandRef
}

func (stagedCommandTarget) providerCommandTarget() {}

type pathTarget struct {
	path CommandPath
}

func (pathTarget) providerCommandTarget() {}

func (pathTarget) batchCommandTarget() {}

type batchContributionDraft interface {
	batchContributionDraft()
}

type commandContributionDraft struct {
	position declarationPosition
	last     declarationPosition
	command  commandRef
	source   []SourceOption
}

func (commandContributionDraft) batchContributionDraft() {}

type aliasContributionDraft struct {
	position declarationPosition
	target   providerCommandTarget
	alias    CommandAlias
	source   []SourceOption
}

func (aliasContributionDraft) batchContributionDraft() {}

type shortcutDefaultDraft interface {
	shortcutDefaultDraft()
}

type destinationDefaultDraft struct {
	destination destinationIdentity
	value       any
	source      []SourceOption
}

func (destinationDefaultDraft) shortcutDefaultDraft() {}

type shortcutContributionDraft struct {
	position declarationPosition
	target   providerCommandTarget
	shortcut CommandShortcut
	source   []SourceOption
	defaults []shortcutDefaultDraft

	replacement shortcutRef
}

func (*shortcutContributionDraft) batchContributionDraft() {}

type shortcutRef uint32

func shortcutRefAt(index int) shortcutRef {
	if index < 0 || index >= math.MaxUint32 {
		panic("cli: invalid shortcut index")
	}
	return shortcutRef(index + 1)
}

func (r shortcutRef) valid() bool { return r != 0 }

func (r shortcutRef) index() int {
	if !r.valid() {
		panic("cli: invalid shortcut reference")
	}
	return int(r - 1)
}

type batchRef[T any] struct {
	index uint32
}

func batchRefAt[T any](index int) batchRef[T] {
	if index < 0 || index >= math.MaxUint32 {
		panic("cli: invalid provider batch reference")
	}
	ref := batchRef[T]{
		index: uint32(index + 1),
	}
	return ref
}

func (r batchRef[T]) valid() bool { return r.index != 0 }

func (r batchRef[T]) sliceIndex() int {
	if !r.valid() {
		panic("cli: invalid provider batch reference")
	}
	return int(r.index - 1)
}

type batchCommand struct {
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
}

type batchDestinationDependency struct {
	destination batchDestinationTarget
	optional    bool
}

type batchValueComputation struct {
	dependencies []batchDestinationDependency
	source       semanticProducerSource
}

type batchCompletion struct {
	kind         completionDeclarationKind
	dependencies []batchDestinationDependency
	source       semanticProducerSource
	native       nativeCompletion
	declared     bool
}

type batchDynamicValueDomain struct {
	commandIndex int
	dependencies []batchDestinationDependency
}

type batchValueDomain struct {
	entries []domainEntrySemantics
	dynamic *batchDynamicValueDomain
}

type batchDomainUse struct {
	domain batchValueDomainRef
	kind   ValueDomainUseKind
}

type batchDestination struct {
	birth       destinationRef
	sensitive   bool
	computation batchValueComputation
	binding     configurationBinding
	domainUses  []batchDomainUse
	definition  destinationDefinition
}

type batchFlag struct {
	destination batchDestinationRef
	producer    flagProducerKind

	completion batchCompletion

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
}

type batchFlagSpelling struct {
	flag batchFlagRef
	kind flagSpellingKind
	text string
}

type batchArgumentTerm struct {
	form        batchArgumentFormRef
	destination batchDestinationRef

	kind          argumentTermKind
	name          string
	count         CountRange
	tokenLanguage any
	literal       string
	completion    batchCompletion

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
	wrapperHelpDestination batchDestinationRef
	wrapperHelpSpellings   []string
}

type batchProvider struct {
	dependencies []batchDestinationDependency
	discovery    bool
}

type batchValueDirective struct {
	kind             valueDirectiveKind
	destination      destinationIdentity
	value            any
	computation      batchValueComputation
	policies         []ResolutionPolicy
	name             string
	sensitive        bool
	environmentShape environmentInputShape
	delimiter        string
}

type batchFlagSpellingDirective struct {
	spelling      batchFlagSpellingRef
	kind          flagSpellingDirectiveKind
	forms         []FlagValueForm
	value         any
	sourceOptions []SourceOption
	lifecycle     ReleaseLifecycle
}

type batchArgumentForm struct{}

type batchArgumentFormSelection struct {
	form        batchArgumentFormRef
	destination destinationIdentity
	value       any
}

type batchConditionTargetKind uint8

const (
	batchConditionTargetInvalid batchConditionTargetKind = iota
	batchConditionTargetCommand
	batchConditionTargetFlag
	batchConditionTargetArgumentForm
	batchConditionTargetArgumentTerm
)

type batchConditionTarget struct {
	kind         batchConditionTargetKind
	command      batchCommandRef
	flag         batchFlagRef
	argumentForm batchArgumentFormRef
	argumentTerm batchArgumentTermRef
}

type batchConditionPolicy struct {
	target    batchConditionTarget
	effect    ConditionEffect
	condition Condition
}

type batchLifecycleTargetKind uint8

const (
	batchLifecycleTargetInvalid batchLifecycleTargetKind = iota
	batchLifecycleTargetEnvironment
	batchLifecycleTargetArgumentForm
	batchLifecycleTargetArgumentTerm
)

type batchLifecycleTarget struct {
	kind         batchLifecycleTargetKind
	environment  batchValueDirectiveRef
	argumentForm batchArgumentFormRef
	argumentTerm batchArgumentTermRef
}

type batchLifecycleDirective struct {
	target    batchLifecycleTarget
	lifecycle ReleaseLifecycle
}

type batchGrammarProfileSwitch struct {
	selector destinationIdentity
	equal    valueEquality
}

type batchGrammarProfileCase struct {
	switchRef   batchGrammarProfileSwitchRef
	value       any
	defaultCase bool
}

type batchRule struct {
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
}

type batchRuleDirective struct {
	rule        batchRuleRef
	kind        ruleDirectiveKind
	destination destinationIdentity
	optional    bool
}

type batchAdvisory struct {
	kind      AdvisoryKind
	advisory  Advisory
	condition Condition
	callback  authoringAdvisoryCallback
}

type batchAdvisoryDirective struct {
	advisory    batchAdvisoryRef
	kind        advisoryDirectiveKind
	destination destinationIdentity
	optional    bool
}

type batchNoticeSuppression struct {
	condition Condition
	match     NoticeMatch
}

type batchShortcut struct {
	name        string
	description Description
	examples    []Example
	args        []string
	appendArgs  []string
	hidden      bool
	release     ReleaseLifecycle
}

type batchShortcutDirective struct {
	shortcut      batchShortcutRef
	kind          commandShortcutDirectiveKind
	destination   destinationIdentity
	value         any
	sourceOptions []SourceOption
	replacement   batchShortcutRef
}

type batchSignalClear struct{}

type batchSignalCounterLineage struct{ _ byte }

type batchSignalEndpoint struct {
	binding configurationBinding
	adapt   signalEndpointAdapter
}

type batchSignalAction struct {
	kind        signalActionKind
	name        string
	handler     signalHandlerCallback
	target      authoringSignalTarget
	signal      Signal
	signalValue destinationIdentity
	endpoint    batchSignalEndpointRef
	delayed     bool
	delay       time.Duration
	delayValue  destinationIdentity
	exitCode    int
}

type batchSignalPolicy struct {
	match   signalMatchData
	lineage *batchSignalCounterLineage
	actions []batchSignalAction
}

type batchHelpGroup struct {
	family helpGroupFamily
	title  string
	order  HelpGroupOrder
}

type batchReplacementTarget struct {
	kind  authoringReplacementKind
	index int
}

type batchReplacement struct {
	source batchReplacementTarget
	target batchReplacementTarget
}

type (
	batchCommandRef              = batchRef[batchCommand]
	batchDestinationRef          = batchRef[batchDestination]
	batchValueDirectiveRef       = batchRef[batchValueDirective]
	batchFlagRef                 = batchRef[batchFlag]
	batchFlagSpellingRef         = batchRef[batchFlagSpelling]
	batchArgumentFormRef         = batchRef[batchArgumentForm]
	batchArgumentTermRef         = batchRef[batchArgumentTerm]
	batchGrammarProfileSwitchRef = batchRef[batchGrammarProfileSwitch]
	batchRuleRef                 = batchRef[batchRule]
	batchAdvisoryRef             = batchRef[batchAdvisory]
	batchShortcutRef             = batchRef[batchShortcut]
	batchProviderRef             = batchRef[batchProvider]
	batchValueDomainRef          = batchRef[batchValueDomain]
	batchSignalEndpointRef       = batchRef[batchSignalEndpoint]
)

type batchCommandTarget interface {
	batchCommandTarget()
}

type localCommandTarget struct {
	command batchCommandRef
}

func (localCommandTarget) batchCommandTarget() {}

type batchDestinationTarget interface {
	destinationIdentity
	batchDestinationTarget()
}

type localDestinationTarget struct {
	destination batchDestinationRef
}

func (localDestinationTarget) batchDestinationTarget() {}

func (localDestinationTarget) destinationIdentity() {}

func (destinationBinding) batchDestinationTarget() {}

type batchContribution interface {
	batchContribution()
}

type commandContribution struct {
	command batchCommandRef
	source  []SourceOption
}

func (commandContribution) batchContribution() {}

type aliasContribution struct {
	target batchCommandTarget
	alias  CommandAlias
	source []SourceOption
}

func (aliasContribution) batchContribution() {}

type batchShortcutDefault interface {
	batchShortcutDefault()
}

type destinationDefault struct {
	destination batchDestinationTarget
	value       any
	source      []SourceOption
}

func (destinationDefault) batchShortcutDefault() {}

type flagDefault struct {
	spelling string
	values   []string
	source   []SourceOption
}

func (flagDefault) shortcutDefaultDraft() {}

func (flagDefault) batchShortcutDefault() {}

type shortcutContribution struct {
	target   batchCommandTarget
	shortcut CommandShortcut
	source   []SourceOption
	defaults []batchShortcutDefault

	replacement shortcutRef
}

func (shortcutContribution) batchContribution() {}

type batchDeclarationOrderEntry struct {
	commandIndex          int
	profileIndex          int
	commandHelpGroupIndex int
	flagHelpGroupIndex    int
	kind                  declarationRecordKind
	familyIndex           int
	destination           batchDestinationRef
}

type batchDeclarations struct {
	order []batchDeclarationOrderEntry

	commands      []batchCommand
	destinations  []batchDestination
	flags         []batchFlag
	flagSpellings []batchFlagSpelling
	argumentTerms []batchArgumentTerm
	providers     []batchProvider
	valueDomains  []batchValueDomain

	valueDirectives        []batchValueDirective
	dialectDirectives      []dialectDirectiveDefinition
	flagSpellingDirectives []batchFlagSpellingDirective
	argumentForms          []batchArgumentForm
	argumentFormSelections []batchArgumentFormSelection
	conditionPolicies      []batchConditionPolicy
	lifecycleDirectives    []batchLifecycleDirective
	grammarProfileSwitches []batchGrammarProfileSwitch
	grammarProfileCases    []batchGrammarProfileCase
	rules                  []batchRule
	ruleDirectives         []batchRuleDirective
	advisories             []batchAdvisory
	advisoryDirectives     []batchAdvisoryDirective
	noticeSuppressions     []batchNoticeSuppression
	shortcuts              []batchShortcut
	shortcutDirectives     []batchShortcutDirective
	signalEndpoints        []batchSignalEndpoint
	signalClears           []batchSignalClear
	signalPolicies         []batchSignalPolicy
	helpGroups             []batchHelpGroup
	replacements           []batchReplacement
	accesses               []accessDefinition
}

type batchDestinationBinding struct {
	handle      *destinationHandle
	destination batchDestinationRef
}

type batchValueProducerKey struct {
	destination batchDestinationRef
	index       int
}

type batchCompletionCallbacks struct {
	flags     map[batchFlagRef]completionCallback
	arguments map[batchArgumentTermRef]completionCallback
}

type batchCallbacks struct {
	valueProducers   map[batchValueProducerKey]valueProducer
	completions      batchCompletionCallbacks
	valueDomains     []dynamicDomainEvaluator
	commandProviders map[batchProviderRef]commandProviderFunc
}

type batchWarningDraft struct {
	position    declarationPosition
	entry       string
	code        string
	message     string
	conditional bool
}

type batchDefaultFlagDraft struct {
	position declarationPosition
	target   CommandPath
	spelling string
	values   []string
	source   []SourceOption
}

type batchWarning struct {
	entry       string
	code        string
	message     string
	conditional bool
}

type batchDefaultFlag struct {
	target   CommandPath
	spelling string
	values   []string
	source   []SourceOption
}

type providerBatchDraft struct {
	entriesFirst bool

	provider CommandProviderID
	parent   CommandID
	scope    identityScope
	release  ReleaseScheme

	declarations  declarationDraft
	contributions []batchContributionDraft
	warnings      []batchWarningDraft
	defaultFlags  []batchDefaultFlagDraft

	localization *localizationSnapshot
}

type providerBatch struct {
	entriesFirst bool

	scope identityScope

	declarations  batchDeclarations
	contributions []batchContribution
	warnings      []batchWarning
	defaultFlags  []batchDefaultFlag
	callbacks     batchCallbacks
	bindings      []batchDestinationBinding

	localization *localizationSnapshot
}

// outputLocator describes the exact authored contribution, not a provisional
// semantic identity from a disposable publication candidate.
func (b providerBatch) outputLocator(index int) *diagnosticProviderOutput {
	var kind CommandEntryKind
	var options []SourceOption
	switch contribution := b.contributions[index].(type) {
	case commandContribution:
		kind, options = CommandEntryCanonical, contribution.source
	case aliasContribution:
		kind, options = CommandEntryAlias, contribution.source
	case shortcutContribution:
		kind, options = CommandEntryShortcut, contribution.source
	default:
		panic("cli: invalid provider contribution locator")
	}
	return providerOutputLocator(index, kind, options)
}

// declarationOutput follows the frozen declaration's owning command chain to
// the top-level authored contribution. A batch-level failure has no subject.
func (b providerBatch) declarationOutput(kind declarationRecordKind, familyIndex int) *diagnosticProviderOutput {
	for index, record := range b.declarations.order {
		if record.kind == kind && record.familyIndex == familyIndex {
			return b.recordOutput(index)
		}
	}
	return nil
}

func (b providerBatch) recordOutput(index int) *diagnosticProviderOutput {
	if index < 0 {
		return nil
	}
	for {
		record := b.declarations.order[index]
		if record.commandIndex >= 0 {
			index = record.commandIndex
			continue
		}
		if record.kind != declarationRecordCommand {
			return nil
		}
		for outputIndex, raw := range b.contributions {
			if command, ok := raw.(commandContribution); ok && command.command.sliceIndex() == record.familyIndex {
				return b.outputLocator(outputIndex)
			}
		}
		return nil
	}
}

func providerOutputLocator(index int, kind CommandEntryKind, options []SourceOption) *diagnosticProviderOutput {
	output := &diagnosticProviderOutput{
		Index: index,
		Kind:  kind,
	}
	source, ok := producerSource(options)
	if !ok {
		// Invalid metadata is not a trustworthy source. Preserve only the
		// established contribution coordinate and an explicit protection mark.
		output.Redacted = sourceOptionsSensitive(options)
		return output
	}
	output.Redacted = source.sensitive
	if !output.Redacted {
		output.Key = singleProviderSourceAnnotation(source.annotations, sourceAnnotationKindKey)
		output.Location = singleProviderSourceAnnotation(source.annotations, sourceAnnotationKindLocation)
	}
	return output
}

func singleProviderSourceAnnotation(annotations []sourceAnnotation, kind sourceAnnotationKind) string {
	var value string
	var found bool
	for _, annotation := range annotations {
		if annotation.kind != kind {
			continue
		}
		if found && value != annotation.value {
			return ""
		}
		value = annotation.value
		found = true
	}
	return value
}

// Failed draft contributions retain their authored coordinate without retaining
// invalid declaration handles. Only a successful draft may reach freezing.
func (d *providerBatchDraft) outputLocator(index int) *diagnosticProviderOutput {
	if index < 0 || index >= len(d.contributions) {
		return nil
	}
	switch contribution := d.contributions[index].(type) {
	case commandContributionDraft:
		return providerOutputLocator(index, CommandEntryCanonical, contribution.source)
	case aliasContributionDraft:
		return providerOutputLocator(index, CommandEntryAlias, contribution.source)
	case *shortcutContributionDraft:
		if contribution != nil {
			return providerOutputLocator(index, CommandEntryShortcut, contribution.source)
		}
	}
	return nil
}

func (d *providerBatchDraft) contributionAt(position declarationPosition) int {
	if position == 0 {
		return -1
	}
	for index, raw := range d.contributions {
		switch contribution := raw.(type) {
		case commandContributionDraft:
			if contribution.position <= position && position <= contribution.last {
				return index
			}
		case aliasContributionDraft:
			if contribution.position == position {
				return index
			}
		case *shortcutContributionDraft:
			if contribution != nil && contribution.position == position {
				return index
			}
		}
	}
	return -1
}

// A validated declaration plan identifies ownership even for fluent directives
// authored after another contribution. Positions alone suffice only before
// the plan has established its reference contexts.
func (d *providerBatchDraft) declarationOutput(input declarationPlan, position declarationPosition) *diagnosticProviderOutput {
	if position == 0 {
		return nil
	}
	for _, record := range input.records {
		if record.position != position {
			continue
		}
		for record.commandIndex >= 0 {
			record = input.records[record.commandIndex]
		}
		if record.kind == declarationRecordCommand {
			contributionIndex := d.contributionAt(record.position)
			return d.outputLocator(contributionIndex)
		}
		return nil
	}
	return nil
}

func (d *providerBatchDraft) rejectedOutput() *diagnosticProviderOutput {
	if len(d.declarations.rejections) == 0 {
		return nil
	}
	index := d.contributionAt(d.declarations.rejections[0].position)
	if index < 0 {
		return nil
	}
	for _, rejection := range d.declarations.rejections[1:] {
		if d.contributionAt(rejection.position) != index {
			return nil
		}
	}
	return d.outputLocator(index)
}

func captureProviderBatch[C any](ctx context.Context, call providerCall, provider CommandProvider[C]) (providerBatch, error) {
	var result providerBatch
	if provider == nil {
		failure := rejectProviderBatch(errInvalidProviderBatch, nil)
		return result, failure
	}
	if !call.provider.present() {
		panic("cli: invalid provider call identity")
	}
	if !call.parent.present() {
		panic("cli: invalid provider call identity")
	}
	if !call.scope.valid() {
		panic("cli: invalid provider call identity")
	}
	if call.scope.operation == nil {
		panic("cli: invalid provider call identity")
	}
	configuration, ok := call.config.(*C)
	if !ok || configuration == nil {
		panic("cli: invalid provider configuration")
	}

	draft := providerBatchDraft{
		provider: call.provider,
		parent:   call.parent,
		scope:    call.scope,
		release:  call.release,
	}
	draft.declarations.localBindings = call.localBindings
	session := draft.prepareSession()
	batch := CommandBatch[C]{
		Config:       configuration,
		Dependencies: call.dependencies,
		session:      session,
	}
	var callbackErr error
	cause := session.invoke(func() {
		callbackErr = provider(ctx, &batch)
	})
	if cause != nil {
		return result, cause
	}
	if callbackErr != nil {
		failure := providerCallbackError{
			cause: callbackErr,
		}
		return result, failure
	}
	return draft.freeze()
}

func resolveProviderCommandTarget(session *declarationSession, target CommandTarget) (providerCommandTarget, bool) {
	if session == nil || target == nil {
		return nil, false
	}
	resolved, ok := target.(interface {
		providerCommandTargetFor(session *declarationSession) (providerCommandTarget, bool)
	})
	if !ok {
		return nil, false
	}
	return resolved.providerCommandTargetFor(session)
}

func (p CommandPath) providerCommandTargetFor(_ *declarationSession) (providerCommandTarget, bool) {
	if len(p) == 0 || slices.Contains(p, "") {
		return nil, false
	}
	targetPath := slices.Clone(p)
	target := pathTarget{
		path: targetPath,
	}
	return target, true
}

func (d CommandDeclaration[C]) providerCommandTargetFor(session *declarationSession) (providerCommandTarget, bool) {
	if session == nil {
		return nil, false
	}
	if d.session != session {
		return nil, false
	}
	if !d.command.valid() {
		return nil, false
	}
	target := stagedCommandTarget{
		command: d.command,
	}
	return target, true
}

func providerBatchCommand[C, T any](batch *CommandBatch[C], command Command[T], source []SourceOption) CommandDeclaration[C] {
	if batch == nil || batch.session == nil {
		panicBuilderMisuse()
	}

	declarations, transaction, resume := batch.session.suspendProvider()
	defer resume()

	contribution := declarations.beginContribution(nil)
	declaration := CommandDeclaration[C]{
		session: batch.session,
	}
	defer contribution.rollback()

	parent := commandParent{
		accepted: transaction.parent,
	}
	child := stageCommand(declarations, parent, command)
	declaration.command = child

	if command.Declare != nil {
		childSession := batch.session.prepareChild(child)
		builder := commandBuilder(new(T), childSession, grammarProfileCaseRef{})
		if cause := childSession.invoke(func() {
			command.Declare(builder)
		}); cause != nil {
			abortBuilder(cause)
		}
	}
	staged := declarations.commands.mustResolve(declarations, child)
	sourceCopy := slices.Clone(source)
	contributionDraft := commandContributionDraft{
		position: staged.position,
		last:     declarations.position,
		source:   sourceCopy,
	}
	if contribution.rejected() {
		declaration.command = commandRef{}
	} else {
		contribution.commit()
		contributionDraft.command = child
	}
	transaction.contributions = append(transaction.contributions, contributionDraft)
	return declaration
}

func providerBatchLocalization[C any](batch *CommandBatch[C], localization Localization) {
	if batch == nil || batch.session == nil {
		panicBuilderMisuse()
	}
	batch.session.useProvider(func(declarations *declarationDraft, transaction *providerBatchDraft, _ commandRef) {
		position := declarations.nextPosition()
		if transaction.localization != nil {
			declarations.reject(position, errInvalidProviderBatch)
			return
		}
		snapshot, err := snapshotLocalization(localization)
		if err != nil || !snapshot.enabled {
			declarations.reject(position, errInvalidProviderBatch)
			return
		}
		transaction.localization = &snapshot
	})
}

func providerBatchAlias[C any](batch *CommandBatch[C], target CommandTarget, alias CommandAlias, source []SourceOption) {
	if batch == nil || batch.session == nil {
		panicBuilderMisuse()
	}
	batch.session.useProvider(func(declarations *declarationDraft, transaction *providerBatchDraft, _ commandRef) {
		position := declarations.nextPosition()
		resolved, ok := resolveProviderCommandTarget(batch.session, target)

		sourceCopy := slices.Clone(source)
		contribution := aliasContributionDraft{
			position: position,
			target:   resolved,
			alias:    alias,
			source:   sourceCopy,
		}
		if !ok || alias.Name == "" {
			declarations.reject(position, errInvalidProviderBatch)
		}
		transaction.contributions = append(transaction.contributions, contribution)
	})
}

func providerBatchShortcut[C any](batch *CommandBatch[C], target CommandTarget, shortcut CommandShortcut, source []SourceOption) CommandShortcutBinding {
	if batch == nil || batch.session == nil {
		panicBuilderMisuse()
	}
	binding := CommandShortcutBinding{
		session: batch.session,
	}
	batch.session.useProvider(func(declarations *declarationDraft, transaction *providerBatchDraft, _ commandRef) {
		position := declarations.nextPosition()
		resolved, ok := resolveProviderCommandTarget(batch.session, target)

		shortcutSnapshot := snapshotProviderShortcut(shortcut)
		sourceCopy := slices.Clone(source)
		contribution := &shortcutContributionDraft{
			position: position,
			target:   resolved,
			shortcut: shortcutSnapshot,
			source:   sourceCopy,
		}
		if !ok || shortcut.Name == "" {
			declarations.reject(position, errInvalidProviderBatch)
		}
		if ok {
			binding.shortcut = shortcutRefAt(len(transaction.contributions))
		}
		transaction.contributions = append(transaction.contributions, contribution)
	})
	return binding
}

func providerShortcutTypedDefault[O, T any](binding CommandShortcutBinding, destination destinationLike[O, T], value T, source []SourceOption) CommandShortcutBinding {
	if binding.session == nil {
		panicBuilderMisuse()
	}
	binding.session.useProvider(func(declarations *declarationDraft, transaction *providerBatchDraft, _ commandRef) {
		if !binding.shortcut.valid() {
			return
		}
		shortcut, ok := providerShortcut(transaction, binding.shortcut)
		if !ok {
			panic("cli: issued shortcut reference cannot resolve")
		}
		if destination == nil {
			declarations.reject(shortcut.position, errInvalidProviderBatch)
			return
		}
		handle := destination.destinationHandle()
		identity, ok := declarations.captureDestination(handle)
		if !ok {
			declarations.reject(shortcut.position, errInvalidProviderBatch)
			return
		}
		detached, ok := handle.snapshotValue(value)
		if !ok {
			declarations.reject(shortcut.position, errInvalidProviderBatch)
			return
		}
		sourceSnapshot := slices.Clone(source)
		defaultDraft := destinationDefaultDraft{
			destination: identity,
			value:       detached,
			source:      sourceSnapshot,
		}
		shortcut.defaults = append(shortcut.defaults, defaultDraft)
	})
	return binding
}

func providerShortcutFlagDefault(binding CommandShortcutBinding, spelling string, values []string, source []SourceOption) CommandShortcutBinding {
	if binding.session == nil {
		panicBuilderMisuse()
	}
	binding.session.useProvider(func(declarations *declarationDraft, transaction *providerBatchDraft, _ commandRef) {
		if !binding.shortcut.valid() {
			return
		}
		shortcut, ok := providerShortcut(transaction, binding.shortcut)
		if !ok {
			panic("cli: issued shortcut reference cannot resolve")
		}
		if spelling == "" || len(values) == 0 {
			declarations.reject(shortcut.position, errInvalidProviderBatch)
			return
		}
		valuesSnapshot := slices.Clone(values)
		sourceSnapshot := slices.Clone(source)
		defaultDraft := flagDefault{
			spelling: spelling,
			values:   valuesSnapshot,
			source:   sourceSnapshot,
		}
		shortcut.defaults = append(shortcut.defaults, defaultDraft)
	})
	return binding
}

func providerShortcut(batch *providerBatchDraft, ref shortcutRef) (*shortcutContributionDraft, bool) {
	if batch == nil || !ref.valid() {
		return nil, false
	}
	index := ref.index()
	if index >= len(batch.contributions) {
		return nil, false
	}
	shortcut, ok := batch.contributions[index].(*shortcutContributionDraft)
	return shortcut, ok && shortcut != nil
}

func providerShortcutReplacedBy(binding, target CommandShortcutBinding) {
	if binding.session == nil {
		panicBuilderMisuse()
	}
	binding.session.useProvider(func(declarations *declarationDraft, transaction *providerBatchDraft, _ commandRef) {
		if !binding.shortcut.valid() {
			return
		}
		shortcut, ok := providerShortcut(transaction, binding.shortcut)
		if !ok {
			panic("cli: issued shortcut reference cannot resolve")
		}
		if target.session != binding.session || !target.shortcut.valid() {
			declarations.reject(shortcut.position, errInvalidProviderBatch)
			return
		}
		if _, ok := providerShortcut(transaction, target.shortcut); !ok {
			declarations.reject(shortcut.position, errInvalidProviderBatch)
			return
		}
		shortcut.replacement = target.shortcut
	})
}

func snapshotProviderShortcut(shortcut CommandShortcut) CommandShortcut {
	shortcut.Examples = slices.Clone(shortcut.Examples)
	shortcut.Args = slices.Clone(shortcut.Args)
	shortcut.AppendArgs = slices.Clone(shortcut.AppendArgs)
	return shortcut
}

func providerBatchWarning[C any](batch *CommandBatch[C], entry, code, message string, conditional bool) {
	if batch == nil || batch.session == nil {
		panicBuilderMisuse()
	}
	batch.session.useProvider(func(declarations *declarationDraft, transaction *providerBatchDraft, _ commandRef) {
		position := declarations.nextPosition()
		warning := batchWarningDraft{
			position:    position,
			entry:       entry,
			code:        code,
			message:     message,
			conditional: conditional,
		}
		transaction.warnings = append(transaction.warnings, warning)
	})
}

func providerBatchDefaultFlag[C any](batch *CommandBatch[C], target CommandPath, spelling string, values []string, source []SourceOption) {
	if batch == nil || batch.session == nil {
		panicBuilderMisuse()
	}
	targetSnapshot := slices.Clone(target)
	valuesSnapshot := slices.Clone(values)
	sourceSnapshot := slices.Clone(source)
	batch.session.useProvider(func(declarations *declarationDraft, transaction *providerBatchDraft, _ commandRef) {
		position := declarations.nextPosition()
		flagDefault := batchDefaultFlagDraft{
			position: position,
			target:   targetSnapshot,
			spelling: spelling,
			values:   valuesSnapshot,
			source:   sourceSnapshot,
		}
		transaction.defaultFlags = append(transaction.defaultFlags, flagDefault)
	})
}

func (d *batchDeclarations) appendRecord(record declarationRecord, destination batchDestinationRef) {
	if d == nil || record.familyIndex < 0 {
		panic("cli: invalid provider batch declaration")
	}
	entry := batchDeclarationOrderEntry{
		commandIndex:          record.commandIndex,
		profileIndex:          record.profileIndex,
		commandHelpGroupIndex: record.commandHelpGroupIndex,
		flagHelpGroupIndex:    record.flagHelpGroupIndex,
		kind:                  record.kind,
		familyIndex:           record.familyIndex,
		destination:           destination,
	}
	if entry.destination.valid() && entry.destination.sliceIndex() >= len(d.destinations) {
		panic("cli: provider destination has invalid batch coordinate")
	}
	d.order = append(d.order, entry)
}

func (d *providerBatchDraft) freezeCallbacks(input declarationPlan, domainSources []*valueDomainState) batchCallbacks {
	if d == nil {
		panic("cli: nil provider batch draft")
	}

	callbacks := batchCallbacks{
		valueProducers: make(map[batchValueProducerKey]valueProducer),
		completions: batchCompletionCallbacks{
			flags:     make(map[batchFlagRef]completionCallback),
			arguments: make(map[batchArgumentTermRef]completionCallback),
		},
		commandProviders: make(map[batchProviderRef]commandProviderFunc),
	}
	producerOrdinals := make(map[batchDestinationRef]int)

	for _, record := range input.records {
		switch record.kind {
		case declarationRecordDestination:
			destinationRef := batchRefAt[batchDestination](record.familyIndex)
			destination := d.declarations.destinations.entries[record.familyIndex].value
			switch destination.kind {
			case destinationDeclarationDerived, destinationDeclarationOptionalDerived, destinationDeclarationFactResolved:
				ordinal := producerOrdinals[destinationRef]
				callbacks.valueProducers[batchValueProducerKey{
					destination: destinationRef,
					index:       ordinal,
				}] = freezeBatchValueProducer(destination.computation.evaluate)
				producerOrdinals[destinationRef] = ordinal + 1
			case destinationDeclarationInvalid, destinationDeclarationValue, destinationDeclarationSequence, destinationDeclarationKeyed, destinationDeclarationOpaque, destinationDeclarationFactRequired:
			}

		case declarationRecordFlag:
			flag := d.declarations.flags.entries[record.familyIndex].value
			if flag.completion.declared && flag.completion.callback.present() {
				callbacks.completions.flags[batchRefAt[batchFlag](record.familyIndex)] = acceptCompletionCallback(flag.completion.callback, flag.completion.kind)
			}

		case declarationRecordArgumentTerm:
			argument := d.declarations.argumentTerms.entries[record.familyIndex].value
			if argument.completion.declared && argument.completion.callback.present() {
				callbacks.completions.arguments[batchRefAt[batchArgumentTerm](record.familyIndex)] = acceptCompletionCallback(argument.completion.callback, argument.completion.kind)
			}

		case declarationRecordValueDirective:
			directive := d.declarations.valueDirectives.entries[record.familyIndex].value
			destination, ok := providerBatchDestinationRef(d, directive.destination)
			switch directive.kind {
			case valueDirectiveDefault:
				if !ok {
					panic("cli: provider default destination is not batch-local")
				}
				producerOrdinals[destination]++
			case valueDirectiveComputedDefault, valueDirectiveOptionalComputedDefault:
				if !ok {
					panic("cli: provider computed default destination is not batch-local")
				}
				ordinal := producerOrdinals[destination]
				callbacks.valueProducers[batchValueProducerKey{
					destination: destination,
					index:       ordinal,
				}] = freezeBatchValueProducer(directive.computation.evaluate)
				producerOrdinals[destination] = ordinal + 1
			case valueDirectiveInvalid, valueDirectiveResolution, valueDirectiveEnvironment, valueDirectiveEnvironmentPrefix:
			}

		case declarationRecordProvider:
			provider := d.declarations.providers.entries[record.familyIndex].value
			if provider.provide == nil {
				panic("cli: provider declaration has no callback")
			}
			callbacks.commandProviders[batchRefAt[batchProvider](record.familyIndex)] = provider.provide

		case declarationRecordInvalid, declarationRecordDialectDirective, declarationRecordFlagSpelling, declarationRecordFlagSpellingDirective, declarationRecordArgumentForm, declarationRecordArgumentFormSelection, declarationRecordCommand, declarationRecordConditionPolicy, declarationRecordLifecycleDirective, declarationRecordGrammarProfileSwitch, declarationRecordGrammarProfileCase, declarationRecordRule, declarationRecordRuleDirective, declarationRecordAdvisory, declarationRecordAdvisoryDirective, declarationRecordNoticeSuppression, declarationRecordShortcut, declarationRecordShortcutDirective, declarationRecordSignalClear, declarationRecordSignalPolicy, declarationRecordHelpGroup, declarationRecordReplacement, declarationRecordAccess:
		}
	}

	callbacks.valueDomains = make([]dynamicDomainEvaluator, len(domainSources))
	for index, state := range domainSources {
		callbacks.valueDomains[index] = freezeBatchValueDomainProvider(state)
	}

	return callbacks
}

func providerBatchDestinationRef(draft *providerBatchDraft, identity destinationIdentity) (batchDestinationRef, bool) {
	if draft == nil {
		return batchDestinationRef{}, false
	}
	staged, ok := identity.(stagedDestinationIdentity)
	if !ok {
		return batchDestinationRef{}, false
	}
	if _, ok := draft.declarations.destinations.resolve(&draft.declarations, staged.ref); !ok {
		return batchDestinationRef{}, false
	}
	return batchRefAt[batchDestination](staged.ref.index), true
}

func freezeBatchValueProducer(evaluate authoringValueEvaluator) valueProducer {
	if evaluate == nil {
		panic("cli: provider value producer has no callback")
	}
	return func(ctx context.Context, configuration any, dependencies Dependencies) (valueEvaluation, error) {
		value, present, err := evaluate(ctx, configuration, dependencies)
		if err != nil {
			return valueEvaluation{}, err
		}
		if !present {
			return valueEvaluation{}, nil
		}
		return valuePresent(value), nil
	}
}

func freezeBatchValueDomainProvider(state *valueDomainState) dynamicDomainEvaluator {
	if state == nil {
		panic("cli: provider value domain has no state")
	}
	if state.dynamic == nil {
		return nil
	}
	evaluate := state.dynamic.evaluate
	if evaluate == nil {
		panic("cli: provider dynamic value domain has no callback")
	}
	return evaluate
}

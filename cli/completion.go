package cli

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
)

var errInvalidCompletionAdapterInvocation = errors.New("cli: invalid completion adapter invocation")

type authoringCompletion struct {
	kind         completionDeclarationKind
	callback     completionCallbackDraft
	pending      []destinationDependency
	dependencies []authoringDestinationDependency
	options      []SourceOption
	native       nativeCompletion
	declared     bool
	valid        bool
}

// flagCompletion is the declaration-local continuation returned by semantic flag completion.
// It retains the flag value type while exposing only the operations that refine that same
// completion plus the spelling/dependency operations required to continue authoring the same flag.
type flagCompletion[C, T any] struct {
	state *declarationSession
	flag  flagRef
}

type flagCompletedDeclaration[C, T any] struct {
	state *declarationSession
	flag  flagRef
}

// argumentCompletion is the declaration-local continuation returned by semantic positional
// completion.
type argumentCompletion[C any] struct {
	state *declarationSession
	term  argumentTermDraftRef
}

type argumentCompletedDeclaration[C any] struct {
	state *declarationSession
	term  argumentTermDraftRef
}

// argumentDelegationCompletion is the declaration-local continuation returned by positional
// completion delegation.
type argumentDelegationCompletion[C any] struct {
	state *declarationSession
	term  argumentTermDraftRef
}

// CompleteBy attaches semantic value completion to this flag declaration.
func (d FlagDeclaration[C, T]) CompleteBy(complete ValueCompleter[C], options ...SourceOption) flagCompletion[C, T] {
	authoring := valueCompletionAuthoring(complete, options)
	setFlagAuthoringCompletion(d.state, d.flag, authoring)
	completion := flagCompletion[C, T]{
		state: d.state,
		flag:  d.flag,
	}
	return completion
}

// CompleteTokensBy attaches token-language completion to this flag declaration.
func (d FlagDeclaration[C, T]) CompleteTokensBy(complete TokenLanguageCompleter[C], options ...SourceOption) flagCompletion[C, T] {
	authoring := tokenCompletionAuthoring(complete, options)
	setFlagAuthoringCompletion(d.state, d.flag, authoring)
	completion := flagCompletion[C, T]{
		state: d.state,
		flag:  d.flag,
	}
	return completion
}

// CompleteWith attaches client-native completion to this flag declaration.
func (d FlagDeclaration[C, T]) CompleteWith(native CompletionNativeKind) FlagDeclaration[C, T] {
	authoring := nativeCompletionAuthoring(native)
	setFlagAuthoringCompletion(d.state, d.flag, authoring)
	return d
}

// From replaces the dependencies observed by this flag completion callback.
func (c flagCompletion[C, T]) From(dependencies ...Dependency) flagCompletion[C, T] {
	setFlagCompletionDependencies(c.state, c.flag, dependencies)
	return c
}

// FallbackTo adds client-native completion only when semantic completion contributes no match.
func (c flagCompletion[C, T]) FallbackTo(native CompletionNativeKind) flagCompletedDeclaration[C, T] {
	composeFlagCompletion(c.state, c.flag, native, CompletionNativeOnNoMatch)
	return flagCompletedDeclaration[C, T](c)
}

// CombineWith adds client-native completion alongside semantic completion.
func (c flagCompletion[C, T]) CombineWith(native CompletionNativeKind) flagCompletedDeclaration[C, T] {
	composeFlagCompletion(c.state, c.flag, native, CompletionNativeAlways)
	return flagCompletedDeclaration[C, T](c)
}

// Long continues spelling authoring for the same flag after completion configuration.
func (c flagCompletion[C, T]) Long(name string) FlagSpellingDeclaration[C, T] {
	declaration := c.flagDeclaration()
	return longFlagSpelling(declaration, name)
}

// Short continues spelling authoring for the same flag after completion configuration.
func (c flagCompletion[C, T]) Short(name rune) FlagSpellingDeclaration[C, T] {
	declaration := c.flagDeclaration()
	return shortFlagSpelling(declaration, name)
}

// Literal continues spelling authoring for the same flag after completion configuration.
func (c flagCompletion[C, T]) Literal(spelling string) FlagSpellingDeclaration[C, T] {
	declaration := c.flagDeclaration()
	return literalFlagSpelling(declaration, spelling)
}

// OptionalDependency identifies the flag destination as an optional dependency.
func (c flagCompletion[C, T]) OptionalDependency() Dependency {
	declaration := c.flagDeclaration()
	return declaration.OptionalDependency()
}

func (c flagCompletion[C, T]) flagDeclaration() FlagDeclaration[C, T] {
	var handle *destinationHandle
	if c.state != nil && c.flag.valid() {
		c.state.use(func(draft *declarationDraft, _ commandRef) {
			flag, ok := draft.flags.resolve(draft, c.flag)
			if !ok {
				panic("cli: issued flag draft cannot resolve")
			}
			destination, ok := draft.destinations.resolve(draft, flag.destination)
			if !ok {
				panic("cli: issued flag destination cannot resolve")
			}
			handle = destination.handle
		})
	}
	destination := Destination[C, T]{
		handle: handle,
	}
	declaration := FlagDeclaration[C, T]{
		state:       c.state,
		destination: destination,
		flag:        c.flag,
	}
	return declaration
}

// Long continues spelling authoring for the same flag after native composition.
func (c flagCompletedDeclaration[C, T]) Long(name string) FlagSpellingDeclaration[C, T] {
	declaration := c.flagDeclaration()
	return longFlagSpelling(declaration, name)
}

// Short continues spelling authoring for the same flag after native composition.
func (c flagCompletedDeclaration[C, T]) Short(name rune) FlagSpellingDeclaration[C, T] {
	declaration := c.flagDeclaration()
	return shortFlagSpelling(declaration, name)
}

// Literal continues spelling authoring for the same flag after native composition.
func (c flagCompletedDeclaration[C, T]) Literal(spelling string) FlagSpellingDeclaration[C, T] {
	declaration := c.flagDeclaration()
	return literalFlagSpelling(declaration, spelling)
}

// OptionalDependency identifies the flag destination as an optional dependency.
func (c flagCompletedDeclaration[C, T]) OptionalDependency() Dependency {
	declaration := c.flagDeclaration()
	return declaration.OptionalDependency()
}

func (c flagCompletedDeclaration[C, T]) flagDeclaration() FlagDeclaration[C, T] {
	return flagCompletion[C, T](c).flagDeclaration()
}

// CompleteBy attaches semantic value completion to this positional declaration.
func (d ArgumentDeclaration[C, T]) CompleteBy(complete ValueCompleter[C], options ...SourceOption) argumentCompletion[C] {
	authoring := valueCompletionAuthoring(complete, options)
	setArgumentAuthoringCompletion(d.state, d.term, authoring)
	completion := argumentCompletion[C]{
		state: d.state,
		term:  d.term,
	}
	return completion
}

// CompleteTokensBy attaches token-language completion to this positional declaration.
func (d ArgumentDeclaration[C, T]) CompleteTokensBy(complete TokenLanguageCompleter[C], options ...SourceOption) argumentCompletion[C] {
	authoring := tokenCompletionAuthoring(complete, options)
	setArgumentAuthoringCompletion(d.state, d.term, authoring)
	completion := argumentCompletion[C]{
		state: d.state,
		term:  d.term,
	}
	return completion
}

// CompleteWith attaches client-native completion to this positional declaration.
func (d ArgumentDeclaration[C, T]) CompleteWith(native CompletionNativeKind) ArgumentDeclaration[C, T] {
	authoring := nativeCompletionAuthoring(native)
	setArgumentAuthoringCompletion(d.state, d.term, authoring)
	return d
}

// DelegateCompletionBy attaches semantic completion delegation to this positional declaration.
func (d ArgumentDeclaration[C, T]) DelegateCompletionBy(delegate CompletionDelegator[C], options ...SourceOption) argumentDelegationCompletion[C] {
	authoring := delegationCompletionAuthoring(delegate, nil, options)
	setArgumentAuthoringCompletion(d.state, d.term, authoring)
	completion := argumentDelegationCompletion[C]{
		state: d.state,
		term:  d.term,
	}
	return completion
}

// From replaces the dependencies observed by this positional completion callback.
func (c argumentCompletion[C]) From(dependencies ...Dependency) argumentCompletion[C] {
	setArgumentCompletionDependencies(c.state, c.term, dependencies)
	return c
}

// FallbackTo adds client-native completion only when semantic completion contributes no match.
func (c argumentCompletion[C]) FallbackTo(native CompletionNativeKind) argumentCompletedDeclaration[C] {
	composeArgumentCompletion(c.state, c.term, native, CompletionNativeOnNoMatch)
	return argumentCompletedDeclaration[C](c)
}

// CombineWith adds client-native completion alongside semantic completion.
func (c argumentCompletion[C]) CombineWith(native CompletionNativeKind) argumentCompletedDeclaration[C] {
	composeArgumentCompletion(c.state, c.term, native, CompletionNativeAlways)
	return argumentCompletedDeclaration[C](c)
}

// From replaces the dependencies observed by this positional delegation callback.
func (c argumentDelegationCompletion[C]) From(dependencies ...Dependency) argumentDelegationCompletion[C] {
	setArgumentCompletionDependencies(c.state, c.term, dependencies)
	return c
}

func (c *authoringCompletion) install(value authoringCompletion) bool {
	if c.declared {
		return false
	}
	*c = value.snapshot()
	c.declared = true
	return c.valid
}

func (c *authoringCompletion) replaceDependencies(dependencies []Dependency) bool {
	pending, ok := dependencyDescriptors(dependencies)
	c.pending = pending
	c.dependencies = nil
	if !ok {
		c.valid = false
	}
	return ok
}

func (c *authoringCompletion) compose(native nativeCompletion) bool {
	if !c.declared {
		return false
	}
	if !c.callback.present() {
		return false
	}
	if c.native.Present {
		return false
	}
	c.native = native
	if !native.validSelection() {
		c.valid = false
		return false
	}
	return true
}

func setFlagAuthoringCompletion(state *declarationSession, flag flagRef, completion authoringCompletion) {
	mutate := func(record *flagDraft) {
		if !record.completion.install(completion) {
			record.valid = false
		}
	}
	mutateFlag(state, flag, mutate)
}

func setArgumentAuthoringCompletion(state *declarationSession, term argumentTermDraftRef, completion authoringCompletion) {
	mutate := func(record *argumentTermDraft) {
		if !record.completion.install(completion) {
			record.valid = false
		}
	}
	mutateArgumentTerm(state, term, mutate)
}

func setFlagCompletionDependencies(state *declarationSession, flag flagRef, dependencies []Dependency) {
	mutate := func(record *flagDraft) {
		if !record.completion.declared {
			record.valid = false
			return
		}
		if record.completion.native.Present && !record.completion.callback.present() {
			record.valid = false
			return
		}
		if !record.completion.replaceDependencies(dependencies) {
			record.valid = false
		}
	}
	mutateFlag(state, flag, mutate)
}

func setArgumentCompletionDependencies(state *declarationSession, term argumentTermDraftRef, dependencies []Dependency) {
	mutate := func(record *argumentTermDraft) {
		if !record.completion.declared {
			record.valid = false
			return
		}
		if !record.completion.callback.present() {
			record.valid = false
			return
		}
		if !record.completion.replaceDependencies(dependencies) {
			record.valid = false
		}
	}
	mutateArgumentTerm(state, term, mutate)
}

func composeFlagCompletion(state *declarationSession, flag flagRef, kind CompletionNativeKind, mode CompletionNativeMode) {
	native := nativeCompletion{
		Kind:    kind,
		Mode:    mode,
		Present: true,
	}
	mutate := func(record *flagDraft) {
		if !record.completion.compose(native) {
			record.valid = false
		}
	}
	mutateFlag(state, flag, mutate)
}

func composeArgumentCompletion(state *declarationSession, term argumentTermDraftRef, kind CompletionNativeKind, mode CompletionNativeMode) {
	native := nativeCompletion{
		Kind:    kind,
		Mode:    mode,
		Present: true,
	}
	mutate := func(record *argumentTermDraft) {
		if !record.completion.compose(native) {
			record.valid = false
		}
	}
	mutateArgumentTerm(state, term, mutate)
}

func valueCompletionAuthoring[C any](complete ValueCompleter[C], options []SourceOption) authoringCompletion {
	if complete == nil {
		return authoringCompletion{}
	}
	completion := authoringCompletion{
		kind:    completionDeclarationKindValue,
		options: append([]SourceOption(nil), options...),
		valid:   true,
	}
	completion.callback.value = func(ctx context.Context, rawConfiguration any, request ValueCompletionRequest) (CompletionContribution, error) {
		configuration, ok := rawConfiguration.(*C)
		if !ok {
			return CompletionContribution{}, errInvalidCompletionAdapterInvocation
		}
		return complete(ctx, configuration, request)
	}
	return completion
}

func tokenCompletionAuthoring[C any](complete TokenLanguageCompleter[C], options []SourceOption) authoringCompletion {
	if complete == nil {
		return authoringCompletion{}
	}
	completion := authoringCompletion{
		kind:    completionDeclarationKindTokenLanguage,
		options: append([]SourceOption(nil), options...),
		valid:   true,
	}
	completion.callback.tokenLanguage = func(ctx context.Context, rawConfiguration any, request TokenLanguageCompletionRequest) (CompletionContribution, error) {
		configuration, ok := rawConfiguration.(*C)
		if !ok {
			return CompletionContribution{}, errInvalidCompletionAdapterInvocation
		}
		return complete(ctx, configuration, request)
	}
	return completion
}

func delegationCompletionAuthoring[C any](delegate CompletionDelegator[C], dependencies []Dependency, options []SourceOption) authoringCompletion {
	deps, ok := dependencyDescriptors(dependencies)
	if !ok || delegate == nil {
		return authoringCompletion{}
	}
	callback := completionCallbackDraft{}
	callback.delegation = func(ctx context.Context, rawConfiguration any, request CompletionDelegationRequest) (CompletionDelegation, error) {
		configuration, ok := rawConfiguration.(*C)
		if !ok {
			return CompletionDelegation{}, errInvalidCompletionAdapterInvocation
		}
		return delegate(ctx, configuration, request)
	}
	completion := authoringCompletion{
		kind:     completionDeclarationKindDelegation,
		callback: callback,
		pending:  deps,
		options:  append([]SourceOption(nil), options...),
		valid:    true,
	}

	return completion
}

func delegatedResultCompletionAuthoring[C any](complete DelegatedCompleter[C], options []SourceOption) authoringCompletion {
	if complete == nil {
		return authoringCompletion{}
	}
	callback := completionCallbackDraft{
		delegatedResult: func(ctx context.Context, rawConfiguration any, request CompletionDelegationRequest) (CompletionContribution, error) {
			configuration, ok := rawConfiguration.(*C)
			if !ok {
				return CompletionContribution{}, errInvalidCompletionAdapterInvocation
			}
			return complete(ctx, configuration, request)
		},
	}
	return authoringCompletion{
		kind:     completionDeclarationKindDelegatedResult,
		callback: callback,
		options:  append([]SourceOption(nil), options...),
		valid:    true,
	}
}

func nativeCompletionAuthoring(native CompletionNativeKind) authoringCompletion {
	valid := native.valid()
	selection := nativeCompletion{
		Kind:    native,
		Mode:    CompletionNativeAlways,
		Present: true,
	}
	completion := authoringCompletion{
		kind:   completionDeclarationKindNative,
		native: selection,
		valid:  valid,
	}

	return completion
}

func (c *authoringCompletion) snapshot() authoringCompletion {
	copyValue := *c
	copyValue.pending = append([]destinationDependency(nil), c.pending...)
	copyValue.dependencies = append([]authoringDestinationDependency(nil), c.dependencies...)
	copyValue.options = append([]SourceOption(nil), c.options...)
	return copyValue
}

func (c *authoringCompletion) freeze(draft *declarationDraft) (authoringCompletion, bool) {
	if draft == nil {
		return c.snapshot(), false
	}
	if !c.valid {
		return c.snapshot(), false
	}
	dependencies, ok := draft.freezeDependencies(c.pending)
	frozen := *c
	frozen.pending = nil
	frozen.dependencies = dependencies
	frozen.options = append([]SourceOption(nil), c.options...)
	frozen.valid = ok
	return frozen, ok
}

func (c *authoringCompletion) prepare(resolver destinationAcceptanceResolver) (completionDeclaration, completionCallback, bool) {
	if !c.valid {
		return completionDeclaration{}, completionCallback{}, false
	}
	source, ok := producerSource(c.options)
	if !ok {
		return completionDeclaration{}, completionCallback{}, false
	}
	if len(c.pending) != 0 {
		return completionDeclaration{}, completionCallback{}, false
	}
	resolved, ok := resolveDestinationDependencies(c.dependencies, resolver)
	if !ok {
		return completionDeclaration{}, completionCallback{}, false
	}
	callbackDraft := c.callback
	candidate := completionDeclarationCandidate{
		Kind:         c.kind,
		Callback:     callbackDraft,
		Dependencies: resolved,
		Source:       source,

		Native: c.native,
	}
	if !callbackDraft.present() && c.kind != completionDeclarationKindNative {
		return completionDeclaration{}, completionCallback{}, false
	}
	definition := candidate.accept(acceptanceCallbacksStaged)
	if !definition.Valid() {
		return completionDeclaration{}, completionCallback{}, false
	}
	callback := acceptCompletionCallback(callbackDraft, c.kind)
	return definition, callback, true
}

// CompletionRequest describes one semantic analysis of an incomplete invocation. Args is the
// complete argument-vector representation for the request, Cursor uses byte coordinates, and the
// remaining fields provide host inputs, client capabilities, visibility, locale, and analysis
// bounds without transferring grammar or execution authority to the client.
type CompletionRequest struct {
	// Args is the exact execution-argument lane for direct callers. It is mutually exclusive
	// with ObservedInput.
	Args []string

	// ObservedInput is the completion-time observation lane for shell/editor clients that cannot
	// truthfully claim execution-equivalent argv. It is mutually exclusive with Args/Cursor.
	ObservedInput *CompletionInputObservation

	Cursor  CompletionCursor
	Trigger CompletionTrigger

	Env Env

	WorkingDirectory string
	ResponseFiles    ResponseFileAccess

	Defaults []DefaultProvider
	Facts    []FactProvider

	Locale     Locale
	Visibility CompletionVisibility
	Client     CompletionClient

	Limits AnalysisLimits

	Limit int
}

// CompletionInputFidelity classifies how faithfully one observed completion word represents the
// corresponding execution-time argument value. It is independent of argument-boundary certainty.
type CompletionInputFidelity uint8

const (
	// CompletionInputFidelityUnknown is invalid for an observed word.
	CompletionInputFidelityUnknown CompletionInputFidelity = iota
	// CompletionInputFidelityExact means the observed value is execution-equivalent for that word.
	CompletionInputFidelityExact
	// CompletionInputFidelityLexical means the value is a shell/editor lexical observation.
	CompletionInputFidelityLexical
	// CompletionInputFidelityExpanded means the value reflects some native expansion but is not
	// established as execution-equivalent.
	CompletionInputFidelityExpanded
)

func (f CompletionInputFidelity) valid() bool {
	switch f {
	case CompletionInputFidelityExact, CompletionInputFidelityLexical, CompletionInputFidelityExpanded:
		return true
	default:
		return false
	}
}

// CompletionArgvTopology classifies whether observed word boundaries/cardinality are established
// to map one-to-one to execution argv.
type CompletionArgvTopology uint8

const (
	// CompletionArgvTopologyUnknown is invalid for an observed input.
	CompletionArgvTopologyUnknown CompletionArgvTopology = iota
	// CompletionArgvTopologyExact establishes one-to-one argv topology for the entire observation.
	CompletionArgvTopologyExact
	// CompletionArgvTopologyPrefixExact establishes one-to-one argv topology only for
	// ExactArgvPrefix leading words; later word positions are observation-space only.
	CompletionArgvTopologyPrefixExact
	// CompletionArgvTopologyUncertain establishes no execution-argv topology beyond the empty prefix.
	CompletionArgvTopologyUncertain
)

// CompletionCursorSpace identifies the byte-coordinate system used by an observed completion
// cursor. The semantic engine never silently converts between these spaces.
type CompletionCursorSpace uint8

const (
	// CompletionCursorSpaceUnknown is invalid.
	CompletionCursorSpaceUnknown CompletionCursorSpace = iota
	// CompletionCursorSpaceArgumentBytes uses decoded exact-argument UTF-8 byte coordinates.
	CompletionCursorSpaceArgumentBytes
	// CompletionCursorSpaceObservedWordBytes uses UTF-8 byte coordinates in the reported observed word.
	CompletionCursorSpaceObservedWordBytes
	// CompletionCursorSpaceSourceBytes uses bytes in the shell/editor source buffer and cannot be
	// treated as decoded-argument coordinates without adapter-established conversion.
	CompletionCursorSpaceSourceBytes
)

// CompletionObservedWord is one shell/editor completion-time word observation.
type CompletionObservedWord struct {
	Value    string
	Fidelity CompletionInputFidelity
}

// CompletionObservedCursor locates the cursor in the observed-input coordinate system.
type CompletionObservedCursor struct {
	Word  int
	Byte  int
	Space CompletionCursorSpace
}

// CompletionInputObservation preserves completion-time input truth without fabricating exact argv.
// ExactArgvPrefix is the number of leading observed words whose one-to-one argv topology is
// independently established when Topology is CompletionArgvTopologyPrefixExact.
type CompletionInputObservation struct {
	Words           []CompletionObservedWord
	Topology        CompletionArgvTopology
	ExactArgvPrefix int
	Cursor          CompletionObservedCursor
}

// CompletionCursor identifies the cursor-owned argument and byte offset within that decoded
// argument.
type CompletionCursor struct {
	Argument int
	Byte     int
}

// CompletionVisibility selects the declaration visibility view used for completion. Including
// hidden-but-invocable declarations does not change their declared hidden state or semantic
// visibility.
type CompletionVisibility uint8

const (
	// CompletionVisibilityPublic selects ordinary public completion, excluding declarations hidden
	// from public presentation.
	CompletionVisibilityPublic CompletionVisibility = iota

	// CompletionVisibilityAllInvocable includes hidden-but-invocable declarations without changing
	// their hidden or visibility state.
	CompletionVisibilityAllInvocable
)

// CompletionTriggerKind classifies why a completion request was issued.
type CompletionTriggerKind uint8

const (
	// CompletionTriggerInvoked means completion was explicitly invoked.
	CompletionTriggerInvoked CompletionTriggerKind = iota

	// CompletionTriggerCharacter means completion was triggered by a specific input character recorded
	// in CompletionTrigger.Character.
	CompletionTriggerCharacter

	// CompletionTriggerRefresh means the client requested refresh of an existing completion view.
	CompletionTriggerRefresh
)

// CompletionTrigger records the request trigger. Character is meaningful only for
// CompletionTriggerCharacter.
type CompletionTrigger struct {
	Kind      CompletionTriggerKind
	Character rune
}

// CompletionShell records first-class facts about the shell that is actually running the
// completion client. Family and Version are runtime client metadata; they are not a Completion
// protocol generation and are normally populated by shell integration rather than application
// configuration.
type CompletionShell struct {
	Family  ShellFamily
	Version string
}

// CompletionClient describes the external completion consumer and its matching, ranking, and
// output capabilities. Name, Version, and Shell are client metadata; they are not Completion
// transport generation or semantic grammar state.
type CompletionClient struct {
	Name         string
	Version      string
	Shell        CompletionShell
	Match        CompletionMatchOptions
	Ranking      CompletionRankingMode
	Capabilities CompletionClientCapabilities
}

// CompletionNativeCapabilities declares which client-side native enumeration categories the
// consumer can perform. Native enumeration remains owned by the shell, editor, or completion
// client.
type CompletionNativeCapabilities struct {
	FileExtensions       bool
	DirectoryRoot        bool
	Paths                bool
	Files                bool
	Directories          bool
	Executables          bool
	Users                bool
	Hosts                bool
	EnvironmentVariables bool
}

// CompletionClientCapabilities declares which structured completion features the consumer can
// accept. Capability negotiation may shape presentation data such as match ranges, but it does not
// redefine recognition or semantic candidate generation.
type CompletionClientCapabilities struct {
	Descriptions     bool
	Details          bool
	Groups           bool
	CandidateKinds   bool
	MatchRanges      bool
	CommitCharacters bool
	Messages         bool
	Delegation       bool
	Native           CompletionNativeCapabilities
	RefreshOnInput   bool
}

// CompletionMatchMode selects the maximum textual match class admitted after semantic candidate
// production. The strength ladder is Exact, Prefix, Substring, Fuzzy, Approximate; Unfiltered
// performs no textual filtering.
type CompletionMatchMode uint8

const (
	// CompletionMatchModePrefix admits Exact and Prefix matches.
	CompletionMatchModePrefix CompletionMatchMode = iota

	// CompletionMatchModeExact admits only whole-field Exact matches.
	CompletionMatchModeExact

	// CompletionMatchModeSubstring admits matches through Substring.
	CompletionMatchModeSubstring

	// CompletionMatchModeFuzzy admits matches through ordered noncontiguous Fuzzy matching.
	CompletionMatchModeFuzzy

	// CompletionMatchModeApproximate admits matches through the bounded Approximate class after all
	// stronger classes fail.
	CompletionMatchModeApproximate

	// CompletionMatchModeUnfiltered performs no server-side textual filtering and publishes an unknown
	// match descriptor for retained candidates.
	CompletionMatchModeUnfiltered
)

// CompletionCaseMode selects locale-independent client matching case behavior. Smart uses the
// original query: any Unicode uppercase scalar selects sensitive comparison, otherwise insensitive
// comparison.
type CompletionCaseMode uint8

const (
	// CompletionCaseSmart chooses sensitive matching when the original query contains any Unicode
	// uppercase scalar, otherwise insensitive matching.
	CompletionCaseSmart CompletionCaseMode = iota

	// CompletionCaseSensitive performs matching without case folding.
	CompletionCaseSensitive
	// CompletionCaseInsensitive uses locale-independent Unicode Simple Case Folding.
	CompletionCaseInsensitive
)

// CompletionMatchField identifies a candidate field used for client matching. Without an explicit
// field list, matching checks Value, DisplayText, then SearchTerm; explicit fields retain caller
// preference order.
type CompletionMatchField uint8

const (
	// CompletionMatchFieldUnknown is the zero/unknown match-field classification.
	CompletionMatchFieldUnknown CompletionMatchField = iota
	// CompletionMatchFieldValue matches the candidate insertion Value.
	CompletionMatchFieldValue
	// CompletionMatchFieldDisplayText matches candidate DisplayText.
	CompletionMatchFieldDisplayText
	// CompletionMatchFieldSearchTerm matches SearchTerms in increasing slice order and publishes the
	// selected term index in FieldIndex.
	CompletionMatchFieldSearchTerm
	// CompletionMatchFieldDescription matches candidate Description when explicitly requested.
	CompletionMatchFieldDescription
	// CompletionMatchFieldDetail matches candidate Detail when explicitly requested.
	CompletionMatchFieldDetail
)

// CompletionMatchOptions configures post-generation client matching. Fields are
// preference-ordered, and IgnoreDiacritics uses canonical NFD diacritic removal while preserving
// ranges in original UTF-8 byte coordinates.
type CompletionMatchOptions struct {
	Mode CompletionMatchMode
	Case CompletionCaseMode

	Fields []CompletionMatchField

	IgnoreDiacritics bool
}

// CompletionRankingMode selects deterministic ordering after matching. Ranking may reorder
// eligible candidates and populate Score, but cannot change grammar recognition, matching
// eligibility, target ownership, fallback tiers, or exact declaration identity.
type CompletionRankingMode uint8

const (
	// CompletionRankingModeRelevance orders deterministically by semantic relevance and reports the named
	// relevance algorithm.
	CompletionRankingModeRelevance CompletionRankingMode = iota

	// CompletionRankingModeSource preserves established source and semantic contribution order.
	CompletionRankingModeSource

	// CompletionRankingModeLexical orders deterministically by lexical sort text, falling back to
	// candidate Value.
	CompletionRankingModeLexical

	// CompletionRankingModeUnranked requests no ranking transform and preserves the already-established
	// candidate order.
	CompletionRankingModeUnranked
)

// CompletionRankingAlgorithm identifies the public ranking algorithm applied when the selected
// ranking mode has one. The empty value reports no named algorithm.
type CompletionRankingAlgorithm string

const (
	// CompletionRankingAlgorithmUnknown reports that no public ranking algorithm is named.
	CompletionRankingAlgorithmUnknown CompletionRankingAlgorithm = ""
	// CompletionRankingAlgorithmRelevance identifies Commandment relevance ranking.
	CompletionRankingAlgorithmRelevance CompletionRankingAlgorithm = "relevance"
)

// CompletionTargetKind classifies the semantic owner of the incomplete input at the cursor. Its
// zero value is the unknown/unset classification.
type CompletionTargetKind uint8

const (
	// CompletionTargetUnknown is the zero/unknown target classification.
	CompletionTargetUnknown CompletionTargetKind = iota
	// CompletionTargetCommand identifies command-name completion.
	CompletionTargetCommand
	// CompletionTargetFlag identifies flag-spelling completion.
	CompletionTargetFlag
	// CompletionTargetFlagValue identifies completion of a flag value.
	CompletionTargetFlagValue
	// CompletionTargetArgument identifies positional argument completion.
	CompletionTargetArgument
	// CompletionTargetLiteral identifies a literal argument term.
	CompletionTargetLiteral
	// CompletionTargetTokenLanguage identifies a bounded token-language term whose completer owns only
	// that language input.
	CompletionTargetTokenLanguage
	// CompletionTargetRemainder identifies the authoritative remainder owner.
	CompletionTargetRemainder
	// CompletionTargetPassThrough identifies the authoritative pass-through owner.
	CompletionTargetPassThrough
	// CompletionTargetEndOfOptions identifies the end-of-options boundary.
	CompletionTargetEndOfOptions
	// CompletionTargetResponseFile identifies an incomplete response-file reference; the marker
	// remains Commandment-owned while only the path portion is completed.
	CompletionTargetResponseFile
)

// CompletionTarget identifies one viable semantic completion target and the declaration, spelling,
// form, term, and occurrence facts needed to preserve target ownership through callbacks,
// fallback, native intent, deduplication, and ranking.
type CompletionTarget struct {
	Kind CompletionTargetKind

	Command CommandID

	CommandPath []string

	ValueID        ValueID
	ArgumentFormID ArgumentFormID
	TermIndex      int

	Name     string
	Spelling string

	FlagValueForm FlagValueForm

	Occurrence int
}

// CompletionCandidate is application-authored suggestion content. A nil Replacement uses Value
// as one decoded replacement entry; a nonnil Replacement is an ordered structural replacement
// sequence. Candidate text marked Sensitive is not exposed, and this value does not establish
// exact declaration provenance by itself.
type CompletionCandidate struct {
	Value       string
	Replacement []string

	DisplayText string

	Description string

	Detail string

	Kind CompletionCandidateKind

	GroupID string

	SearchTerms []string

	SortText string

	Priority int

	Recommended bool

	FallbackOnly bool

	LifecycleState LifecycleState

	Spacing CompletionSpacing

	CommitCharacters []rune

	Sensitive bool
}

// CompletionItem is a candidate observation produced by Commandment. Declaration, when
// nonzero, identifies the exact declaration projected by the item; TargetIndexes retain target
// relationships, Match records the selected client match, and Required/Conditional preserve
// composition status. Different nonzero Declaration identities are not equivalent merely
// because candidate text matches.
type CompletionItem struct {
	CompletionCandidate

	Declaration DeclarationIdentity

	TargetIndexes []int

	Match CompletionMatch

	Required bool

	Conditional bool
}

// CompletionMatchKind classifies the textual match selected for an eligible item. Its zero value
// is also the descriptor used for an original empty query or unfiltered matching.
type CompletionMatchKind uint8

const (
	// CompletionMatchKindUnknown is the zero/unknown match classification.
	CompletionMatchKindUnknown CompletionMatchKind = iota
	// CompletionMatchKindExact records whole-field equality.
	CompletionMatchKindExact
	// CompletionMatchKindPrefix records a prefix match selected after Exact was unavailable.
	CompletionMatchKindPrefix
	// CompletionMatchKindSubstring records a substring match selected after stronger classes were
	// unavailable.
	CompletionMatchKindSubstring
	// CompletionMatchKindFuzzy records ordered noncontiguous subsequence matching.
	CompletionMatchKindFuzzy
	// CompletionMatchKindApproximate records bounded edit-distance matching selected only after
	// stronger classes failed.
	CompletionMatchKindApproximate
)

// CompletionMatch records the match selected by Commandment, including field, strength,
// ranking score, field index, original-field UTF-8 byte ranges, and approximate edit count.
// Matching owns every field except Score; ranking may set Score but cannot revise eligibility
// or alignment.
type CompletionMatch struct {
	Kind  CompletionMatchKind
	Field CompletionMatchField

	FieldIndex int

	Score int64

	Ranges []CompletionRange

	Edits int
}

// CompletionRange is a half-open UTF-8 byte range. Completion matching ranges address the original
// selected candidate field rather than normalized comparison text.
type CompletionRange struct {
	Start int
	End   int
}

// CompletionSpan identifies a half-open byte range within one decoded argument entry.
type CompletionSpan struct {
	Argument int
	Start    int
	End      int
}

// ValueCompletionRequest is the canonical client-independent request for one semantic
// value-completion callback. Locale is the effective operation locale; Dependencies
// authorizes only finalized declared State observations, never resolved-value Get. The
// target, prior selection, incomplete text and byte range, working directory, trigger,
// and limit retain their independent completion semantics.
type ValueCompletionRequest struct {
	Target       CompletionTarget
	Selection    CommandSelection
	Locale       Locale
	Dependencies Dependencies

	Text string

	Cursor int

	Replace CompletionRange

	WorkingDirectory string

	Trigger CompletionTrigger

	Limit int
}

// CompletionContribution is one uncommitted semantic completion callback result. It may contribute
// candidates, groups, messages, replacement, spacing, native intent, truncation, and refresh
// behavior for its target; if the callback returns an error, accompanying contribution data is
// ignored.
type CompletionContribution struct {
	Replace *CompletionRange

	Candidates []CompletionCandidate
	Groups     []CompletionGroup
	Messages   []CompletionMessage

	Spacing CompletionSpacing
	Native  *CompletionNativeIntent

	Truncated bool

	RefreshOnInput bool

	// PreserveOrder is valid only for an authoritative delegated result.
	PreserveOrder bool
}

// ValueCompleter performs semantic value completion for one target. It may be invoked
// speculatively and concurrently across viable targets, so it must be deterministic for its
// declared inputs, side-effect-free for speculative analysis, cancellation-aware, and
// read-only with respect to Commandment configuration.
type ValueCompleter[C any] func(context.Context, *C, ValueCompletionRequest) (CompletionContribution, error)

// CompletionCandidateKind classifies candidate presentation/application intent. Candidate kind
// does not establish exact declaration provenance; CompletionItem.Declaration owns that
// Commandment-established relationship.
type CompletionCandidateKind string

const (
	// CompletionCandidateUnknown is the empty/unknown candidate kind.
	CompletionCandidateUnknown CompletionCandidateKind = ""

	// CompletionCandidateValue classifies a semantic value candidate.
	CompletionCandidateValue CompletionCandidateKind = "value"
	// CompletionCandidateCommand classifies a canonical command candidate.
	CompletionCandidateCommand CompletionCandidateKind = "command"
	// CompletionCandidateCommandAlias classifies a lexical command-alias candidate.
	CompletionCandidateCommandAlias CompletionCandidateKind = "command-alias"
	// CompletionCandidateCommandShortcut classifies a command-shortcut candidate.
	CompletionCandidateCommandShortcut CompletionCandidateKind = "command-shortcut"
	// CompletionCandidateAction classifies an intrinsic-action candidate.
	CompletionCandidateAction CompletionCandidateKind = "action"
	// CompletionCandidateFlag classifies a flag candidate.
	CompletionCandidateFlag CompletionCandidateKind = "flag"
	// CompletionCandidateKeyword classifies a keyword candidate, including literal argument terms
	// where applicable.
	CompletionCandidateKeyword CompletionCandidateKind = "keyword"
	// CompletionCandidateFile classifies a file candidate.
	CompletionCandidateFile CompletionCandidateKind = "file"
	// CompletionCandidateDirectory classifies a directory candidate.
	CompletionCandidateDirectory CompletionCandidateKind = "directory"
	// CompletionCandidateExecutable classifies an executable candidate.
	CompletionCandidateExecutable CompletionCandidateKind = "executable"
	// CompletionCandidateResource classifies a resource candidate.
	CompletionCandidateResource CompletionCandidateKind = "resource"
	// CompletionCandidateNamespace classifies a namespace candidate.
	CompletionCandidateNamespace CompletionCandidateKind = "namespace"
	// CompletionCandidateUser classifies a user-name candidate.
	CompletionCandidateUser CompletionCandidateKind = "user"
	// CompletionCandidateHost classifies a host-name candidate.
	CompletionCandidateHost CompletionCandidateKind = "host"
	// CompletionCandidateEnvironmentVariable classifies an environment-variable-name candidate.
	CompletionCandidateEnvironmentVariable CompletionCandidateKind = "environment-variable"
	// CompletionCandidateURL classifies a URL candidate.
	CompletionCandidateURL CompletionCandidateKind = "url"
)

// CompletionGroup describes one presentation group for completion items. Group order and Priority
// participate only in completion presentation/ranking; Sensitive prevents unsafe exposure of group
// text.
type CompletionGroup struct {
	ID       string
	Label    string
	Priority int

	Sensitive bool
}

// CompletionMessageKind classifies a structured completion message. Its zero value is the unknown
// classification.
type CompletionMessageKind uint8

const (
	// CompletionMessageUnknown is the zero/unknown message classification.
	CompletionMessageUnknown CompletionMessageKind = iota
	// CompletionMessageInformation marks informational completion presentation.
	CompletionMessageInformation
	// CompletionMessageWarning marks warning completion presentation.
	CompletionMessageWarning
	// CompletionMessageError marks error completion presentation; it does not by itself mean the
	// Completion operation returned an error.
	CompletionMessageError
)

// CompletionMessage carries structured completion presentation emitted alongside candidates.
// Sensitive messages must not be exposed by library-generated presentation.
type CompletionMessage struct {
	Kind      CompletionMessageKind
	Text      string
	Sensitive bool
}

// CompletionSpacing describes how a client should separate an applied completion from following
// input.
type CompletionSpacing uint8

const (
	// CompletionSpacingDefault requests the client default spacing behavior.
	CompletionSpacingDefault CompletionSpacing = iota
	// CompletionSpacingAppendSpace requests a following space after applying the completion.
	CompletionSpacingAppendSpace
	// CompletionSpacingNoSpace requests no automatically appended space.
	CompletionSpacingNoSpace
)

// CompletionNativeKind identifies an operating-system enumeration category requested from the
// completion client. Commandment describes the intent; the client performs enumeration.
type CompletionNativeKind uint8

const (
	// CompletionNativeUnknown is the zero/unknown native category.
	CompletionNativeUnknown CompletionNativeKind = iota
	// CompletionNativePaths requests client-side path enumeration.
	CompletionNativePaths
	// CompletionNativeFiles requests client-side file enumeration.
	CompletionNativeFiles
	// CompletionNativeDirectories requests client-side directory enumeration.
	CompletionNativeDirectories
	// CompletionNativeExecutables requests client-side executable enumeration.
	CompletionNativeExecutables
	// CompletionNativeUsers requests client-side user-name enumeration.
	CompletionNativeUsers
	// CompletionNativeHosts requests client-side host-name enumeration.
	CompletionNativeHosts
	// CompletionNativeEnvironmentVariables requests client-side environment-variable-name enumeration.
	CompletionNativeEnvironmentVariables
)

func (k CompletionNativeKind) valid() bool {
	return k >= CompletionNativePaths && k <= CompletionNativeEnvironmentVariables
}

// CompletionNativeMode controls whether client-native completion is a target-specific no-match
// fallback or is always combined with semantic output.
type CompletionNativeMode uint8

const (
	// CompletionNativeModeUnknown is the zero/unknown native composition mode.
	CompletionNativeModeUnknown CompletionNativeMode = iota

	// CompletionNativeOnNoMatch activates native completion only for the target-specific semantic
	// no-match fallback condition.
	CompletionNativeOnNoMatch

	// CompletionNativeAlways combines native intent with that target's semantic completion output.
	CompletionNativeAlways
)

func (m CompletionNativeMode) valid() bool {
	return m == CompletionNativeOnNoMatch || m == CompletionNativeAlways
}

// CompletionNativeIntent is callback-authored client-native completion intent for one semantic
// target.
type CompletionNativeIntent struct {
	Kind CompletionNativeKind
	Mode CompletionNativeMode

	// Extensions restrict file candidates to literal suffixes, retaining directory navigation.
	Extensions []string
	// Directory restricts directory enumeration to a literal root, relative to the client working directory.
	Directory string
}

// CompletionNativeRequest is native completion intent produced by Commandment for an exact
// completion target. It preserves composition mode and required/conditional status for the
// client; the client remains responsible for enumeration.
type CompletionNativeRequest struct {
	Kind CompletionNativeKind
	Mode CompletionNativeMode

	// Extensions restrict file candidates to literal suffixes, retaining directory navigation.
	Extensions []string
	// Directory restricts directory enumeration to a literal root, relative to the client working directory.
	Directory string

	TargetIndex int

	Required    bool
	Conditional bool
}

// DelegatedCompleter produces semantic candidates for an authoritative delegated
// argument tail. It is not invoked speculatively for ordinary positional targets.
type DelegatedCompleter[C any] func(context.Context, *C, CompletionDelegationRequest) (CompletionContribution, error)

// CompletionDelegator transfers completion ownership to an external completion system only after
// the effective grammar establishes one authoritative remainder or pass-through owner.
type CompletionDelegator[C any] func(context.Context, *C, CompletionDelegationRequest) (CompletionDelegation, error)

// CompletionDelegationRequest is the canonical client-independent handoff request for delegated
// completion. Locale is the effective operation locale and Dependencies exposes only
// finalized declared State observations with no Get authority. The target, prior command
// selection, argument vector and cursor retain their delegation semantics.
type CompletionDelegationRequest struct {
	Target       CompletionTarget
	Selection    CommandSelection
	Locale       Locale
	Dependencies Dependencies

	Args []string

	Cursor           CompletionCursor
	WorkingDirectory string
}

// CompletionDelegation is the structured handoff to an external completion system. Delegated
// completion is exclusive with semantic candidates and native requests in the final result;
// Sensitive marks handoff arguments that must not leak through diagnostics, tracing, generated
// shell source, or incidental logging.
type CompletionDelegation struct {
	Args   []string
	Cursor CompletionCursor

	Sensitive bool
}

// Completion is the detached semantic result of one completion analysis. It preserves targets and
// selection, replacement coordinates, items and groups, native or delegated handoff, source/origin
// closure for diagnostics and repairs, deterministic ranking metadata, and the effective locale.
// Partial reports incomplete semantic analysis; Truncated reports omitted completion results under
// completion limits; DiagnosticsTruncated independently reports diagnostic-analysis truncation.
// Caller mutation of the detached result does not change the Application.
type Completion struct {
	Locale    Locale
	Targets   []CompletionTarget
	Selection CommandSelection
	Replace   CompletionSpan

	Items  []CompletionItem
	Groups []CompletionGroup

	Spacing  CompletionSpacing
	Messages []CompletionMessage

	NativeRequests []CompletionNativeRequest

	Delegation *CompletionDelegation

	Sources map[InputSourceID]InputSource
	Origins map[InputOriginID]InputOrigin

	Diagnostics          []Diagnostic
	Repairs              []InputRepair
	DiagnosticsTruncated bool

	RankingAlgorithm CompletionRankingAlgorithm
	PreserveOrder    bool

	Partial bool

	Truncated bool

	RefreshOnInput bool
}

type acceptanceCallbackCustody uint8

const (
	acceptanceCallbackCustodyInvalid acceptanceCallbackCustody = iota
	acceptanceCallbacksStaged
	acceptanceCallbacksDetached
)

func (c acceptanceCallbackCustody) detached() bool {
	switch c {
	case acceptanceCallbacksStaged:
		return false
	case acceptanceCallbacksDetached:
		return true
	default:
		panic("cli: invalid acceptance callback custody")
	}
}

type completionDeclarationKind uint8

const (
	completionDeclarationKindUnknown completionDeclarationKind = iota
	completionDeclarationKindValue
	completionDeclarationKindTokenLanguage
	completionDeclarationKindDelegation
	completionDeclarationKindDelegatedResult
	completionDeclarationKindNative
)

func (k completionDeclarationKind) Valid() bool {
	return k >= completionDeclarationKindValue && k <= completionDeclarationKindNative
}

type completionCallbackDraft struct {
	value           func(context.Context, any, ValueCompletionRequest) (CompletionContribution, error)
	tokenLanguage   func(context.Context, any, TokenLanguageCompletionRequest) (CompletionContribution, error)
	delegation      func(context.Context, any, CompletionDelegationRequest) (CompletionDelegation, error)
	delegatedResult func(context.Context, any, CompletionDelegationRequest) (CompletionContribution, error)
}

func (c completionCallbackDraft) present() bool {
	return c.value != nil || c.tokenLanguage != nil || c.delegation != nil || c.delegatedResult != nil
}

func (c completionCallbackDraft) validFor(kind completionDeclarationKind) bool {
	switch kind {
	case completionDeclarationKindValue:
		return c.value != nil && c.tokenLanguage == nil && c.delegation == nil && c.delegatedResult == nil
	case completionDeclarationKindTokenLanguage:
		return c.value == nil && c.tokenLanguage != nil && c.delegation == nil && c.delegatedResult == nil
	case completionDeclarationKindDelegation:
		return c.value == nil && c.tokenLanguage == nil && c.delegation != nil && c.delegatedResult == nil
	case completionDeclarationKindDelegatedResult:
		return c.value == nil && c.tokenLanguage == nil && c.delegation == nil && c.delegatedResult != nil
	case completionDeclarationKindNative:
		return !c.present()
	case completionDeclarationKindUnknown:
		return false
	default:
		return false
	}
}

// Accepted callbacks carry exactly one typed signature. Raw authoring callbacks
// remain malformed-capable until completion acceptance validates their kind.
type acceptedCompletionCallback interface{ acceptedCompletionCallback() }

type (
	valueCompletionCallback           func(context.Context, any, ValueCompletionRequest) (CompletionContribution, error)
	tokenCompletionCallback           func(context.Context, any, TokenLanguageCompletionRequest) (CompletionContribution, error)
	delegationCompletionCallback      func(context.Context, any, CompletionDelegationRequest) (CompletionDelegation, error)
	delegatedResultCompletionCallback func(context.Context, any, CompletionDelegationRequest) (CompletionContribution, error)
)

func (valueCompletionCallback) acceptedCompletionCallback()           {}
func (tokenCompletionCallback) acceptedCompletionCallback()           {}
func (delegationCompletionCallback) acceptedCompletionCallback()      {}
func (delegatedResultCompletionCallback) acceptedCompletionCallback() {}

type completionCallback struct{ accepted acceptedCompletionCallback }

func (c completionCallback) present() bool {
	return c.accepted != nil
}

func (c completionCallback) validFor(kind completionDeclarationKind) bool {
	switch kind {
	case completionDeclarationKindValue:
		_, ok := c.accepted.(valueCompletionCallback)
		return ok
	case completionDeclarationKindTokenLanguage:
		_, ok := c.accepted.(tokenCompletionCallback)
		return ok
	case completionDeclarationKindDelegation:
		_, ok := c.accepted.(delegationCompletionCallback)
		return ok
	case completionDeclarationKindDelegatedResult:
		_, ok := c.accepted.(delegatedResultCompletionCallback)
		return ok
	case completionDeclarationKindNative:
		return c.accepted == nil
	default:
		return false
	}
}

func acceptCompletionCallback(raw completionCallbackDraft, kind completionDeclarationKind) completionCallback {
	if !raw.validFor(kind) {
		return completionCallback{}
	}
	var accepted acceptedCompletionCallback
	switch kind {
	case completionDeclarationKindValue:
		accepted = valueCompletionCallback(raw.value)
	case completionDeclarationKindTokenLanguage:
		accepted = tokenCompletionCallback(raw.tokenLanguage)
	case completionDeclarationKindDelegation:
		accepted = delegationCompletionCallback(raw.delegation)
	case completionDeclarationKindDelegatedResult:
		accepted = delegatedResultCompletionCallback(raw.delegatedResult)
	case completionDeclarationKindUnknown, completionDeclarationKindNative:
		return completionCallback{}
	}
	result := completionCallback{
		accepted: accepted,
	}
	return result
}

func (c completionCallback) Value(ctx context.Context, config any, request ValueCompletionRequest) (CompletionContribution, error) {
	accepted, ok := c.accepted.(valueCompletionCallback)
	if !ok {
		panic("cli: invalid accepted value completion callback")
	}
	return accepted(ctx, config, request)
}

func (c completionCallback) TokenLanguage(ctx context.Context, config any, request TokenLanguageCompletionRequest) (CompletionContribution, error) {
	accepted, ok := c.accepted.(tokenCompletionCallback)
	if !ok {
		panic("cli: invalid accepted token completion callback")
	}
	return accepted(ctx, config, request)
}

func (c completionCallback) Delegation(ctx context.Context, config any, request CompletionDelegationRequest) (CompletionDelegation, error) {
	accepted, ok := c.accepted.(delegationCompletionCallback)
	if !ok {
		panic("cli: invalid accepted delegation completion callback")
	}
	return accepted(ctx, config, request)
}

func (c completionCallback) DelegatedResult(ctx context.Context, config any, request CompletionDelegationRequest) (CompletionContribution, error) {
	accepted, ok := c.accepted.(delegatedResultCompletionCallback)
	if !ok {
		panic("cli: invalid accepted delegated result completion callback")
	}
	return accepted(ctx, config, request)
}

type completionDeclaration struct {
	kind         completionDeclarationKind
	dependencies []dependencyRequirement
	source       semanticProducerSource
	native       nativeCompletion
}

// Native state retains presence independently of its kind and mode so that
// acceptance can reject contradictory authored declarations.
type nativeCompletion struct {
	Kind    CompletionNativeKind
	Mode    CompletionNativeMode
	Present bool
}

func (n nativeCompletion) validFor(kind completionDeclarationKind) bool {
	if !n.Present {
		return n.Kind == CompletionNativeUnknown && n.Mode == CompletionNativeModeUnknown
	}
	if kind == completionDeclarationKindDelegation {
		return false
	}
	return n.validSelection()
}

func (n nativeCompletion) validSelection() bool {
	if !n.Kind.valid() {
		return false
	}
	return n.Mode.valid()
}

// completionDeclarationCandidate can represent malformed authoring inputs.
// Executable custody is established at acceptance, not by construction.
type completionDeclarationCandidate struct {
	Kind         completionDeclarationKind
	Callback     completionCallbackDraft
	Dependencies []dependencyRequirement
	Source       semanticProducerSource
	Native       nativeCompletion
}

func (c completionDeclarationCandidate) accept(custody acceptanceCallbackCustody) completionDeclaration {
	detached := custody.detached()
	if !c.Kind.Valid() {
		return completionDeclaration{}
	}
	callback := c.Callback.present()
	switch {
	case c.Kind == completionDeclarationKindNative:
		if callback || !c.Native.Present {
			return completionDeclaration{}
		}
	case callback:
		if !c.Callback.validFor(c.Kind) {
			return completionDeclaration{}
		}
	case !detached:
		return completionDeclaration{}
	}
	if !c.Native.validFor(c.Kind) {
		return completionDeclaration{}
	}
	dependencies := append([]dependencyRequirement(nil), c.Dependencies...)
	result := completionDeclaration{
		kind:         c.Kind,
		dependencies: dependencies,
		source:       c.Source,
		native:       c.Native,
	}
	return result
}

func (d completionDeclaration) Valid() bool {
	if !d.kind.Valid() {
		return false
	}
	if d.kind == completionDeclarationKindNative && !d.native.Present {
		return false
	}
	if !d.native.validFor(d.kind) {
		return false
	}
	seen := make(map[ValueID]struct{}, len(d.dependencies))
	for _, dependency := range d.dependencies {
		id := dependency.destination
		if !id.present() {
			return false
		}
		if _, duplicate := seen[id]; duplicate {
			return false
		}
		seen[id] = struct{}{}
	}
	return true
}

func (d completionDeclaration) Native() (CompletionNativeKind, CompletionNativeMode, bool) {
	return d.native.Kind, d.native.Mode, d.native.Present
}

func (d completionDeclaration) snapshot() completionDeclaration {
	d.dependencies = append([]dependencyRequirement(nil), d.dependencies...)
	d.source = d.source.snapshot()
	return d
}

type completionContextPhase uint8

const (
	completionBegin completionContextPhase = iota + 1
	completionResponseFile
	completionPendingFlag
)

// completionContextError preserves the phase at which speculative completion
// discovered cancellation and the context's authoritative cause.
type completionContextError struct {
	phase completionContextPhase
	cause error
}

func (e completionContextError) Error() string {
	switch e.phase {
	case completionBegin:
		return "cli: begin completion: " + e.cause.Error()
	case completionResponseFile:
		return "cli: complete response file: " + e.cause.Error()
	case completionPendingFlag:
		return "cli: complete pending flag value: " + e.cause.Error()
	default:
		panic("cli: invalid completion cancellation phase")
	}
}

func (e completionContextError) Unwrap() error { return e.cause }

var errInvalidCompletionRequest = errors.New("cli: invalid completion request")

type completionOperation struct {
	invocation *invocation
	input      completionInput
	// Missing prerequisites have one diagnostic per accepted destination.
	missingFailures map[ValueID]error
	// commonPrefix is the quiescent accepted prefix settled before the fixed
	// Completion tail. The ordinary continuation and every candidate-conditioned
	// continuation fork from this one source; a candidate proof never reads the
	// ordinary branch's substituted input as authority.
	commonPrefix     *branch
	commonPrefixTail int
}

func beginCompletion(app Application, request CompletionRequest) (*completionOperation, error) {
	model := app.mustStaticProgram()
	signalSources := app.availableSignalSources(false)
	args, cursor, err := completionAnalysisInput(request)
	if err != nil {
		return nil, err
	}
	client := request.Client
	client.Match.Fields = append([]CompletionMatchField(nil), request.Client.Match.Fields...)
	completionInput := completionInput{
		cursor:                 cursor,
		analysisCursorArgument: cursor.Argument,
		trigger:                request.Trigger,
		visibility:             request.Visibility,
		client:                 client,
		limit:                  request.Limit,
	}
	if err := validateCompletionInput(args, completionInput); err != nil {
		return nil, err
	}

	requestInput := invocationInput{
		args:             args,
		environment:      request.Env,
		workingDirectory: request.WorkingDirectory,
		responseFiles:    request.ResponseFiles,
		defaults:         request.Defaults,
		facts:            request.Facts,
		locale:           request.Locale,
		limits:           request.Limits,
	}
	input, err := snapshotInvocationInput(requestInput)
	if err != nil {
		return nil, err
	}
	description, err := describeSignalSources(signalSources)
	if err != nil {
		return nil, err
	}
	invocation, err := beginInvocation(model, app.callbacks, app.identity, description, input)
	if err != nil {
		return nil, err
	}
	invocation.supplyMessage = "completion invocation value supply failed"
	operation := &completionOperation{
		invocation: invocation,
		input:      completionInput,
	}
	return operation, nil
}

func (op *completionOperation) completeIncompleteResponseFile(ctx context.Context, prefix grammarPrefixResult, result Completion, visibility ReferenceVisibility, locale Locale) (Completion, bool, error) {
	args := op.invocation.Args()
	path, ok := incompleteResponseFileCompletionPath(args[op.input.analysisCursorArgument])
	if !ok || op.input.cursor.Byte <= 0 {
		return result, false, nil
	}
	grammar, ok := operationGrammarScope(op.invocation, op.invocation.analysis, prefix.Grammar.SelectedProfiles)
	if !ok {
		panic("cli: accepted completion operation has no grammar scope")
	}
	dialect, ok := grammar.Dialect(prefix.Current)
	if !ok {
		panic("cli: accepted completion command has no dialect")
	}
	if !dialect.responseFiles {
		return result, false, nil
	}
	// Response-file completion needs only the current command path and the
	// selected locale. Do not construct a full public Reference for them.
	projector, err := newSyntaxProjection(op.invocation, visibility, locale)
	if err != nil {
		failure := completionRequestFailure(op.invocation, err)
		return result, true, failure
	}
	commandPath, ok := projector.commandPath(prefix.Current)
	if !ok {
		panic("cli: accepted response-file completion command is absent from effective model")
	}
	result.Locale = Locale(projector.locale)
	completed, err := op.completeResponseFile(ctx, prefix.Current, commandPath, result, path)
	return completed, true, err
}

// reconcileCompletionFailures publishes the invocation's single retained
// supply failure alongside independent phase failures.
func reconcileCompletionFailures(invocation *invocation, failures ...error) error {
	supplyFailure := invocation.supplyFailure()
	if supplyFailure == nil {
		return joinOrdered(failures...)
	}
	combined := make([]error, 0, len(failures)+1)
	combined = append(combined, supplyFailure)
	combined = append(combined, failures...)
	return joinOrdered(combined...)
}

func (op *completionOperation) reference(visibility ReferenceVisibility, locale Locale) (Reference, error) {
	options := ReferenceOptions{
		Locale:     locale,
		Visibility: visibility,
		Order:      ReferenceOrderDeclaration,
	}
	return op.invocation.reference(options)
}

func (op *completionOperation) blockedProviderError(model *model, namespaces map[CommandID]providerNamespaceOutcome) error {
	blocked := providerBlockedDependencies(namespaces)
	return op.blocked(model, blocked)
}

func completionGrammarFailure(invocation *invocation, grammar grammarResult) error {
	if !grammar.failed() {
		return nil
	}
	return grammarResultFailure(invocation, grammar)
}

func (op *completionOperation) materializationFailures() []error {
	invocation := op.invocation
	model := invocation.analysis.model
	namespaces := invocation.analysis.providers.outcomes()
	materialization := invocation.materializationFailure(namespaces)
	failures := appendError(nil, materialization)
	if blockedErr := op.blockedProviderError(model, namespaces); blockedErr != nil {
		failures = append(failures, blockedErr)
	}
	return failures
}

func (op *completionOperation) pendingFlag(ctx context.Context, prefix grammarPrefixResult, result Completion, shortcutAppendCount int, tailFailure error, visibility ReferenceVisibility, locale Locale) (Completion, error) {
	invocation := op.invocation
	effectiveModel := op.invocation.analysis.model
	pendingPrefix := prefix
	establishedFailures := appendError(nil, tailFailure)
	if shortcutAppendCount == 0 {
		failures := op.materializationFailures()
		establishedFailures = append(establishedFailures, failures...)
	}
	//nolint:nestif // Pending shortcut settlement stays inline so viability, projection, and failure conservation remain in operation order.
	if shortcutAppendCount != 0 {
		var viable bool
		pendingPrefix, viable = op.shortcutPendingFlag(ctx, prefix)
		failures := op.materializationFailures()
		establishedFailures = append(establishedFailures, failures...)
		result.Selection = pendingPrefix.Grammar.Selection.public()
		if len(pendingPrefix.Grammar.IncompleteNamespaces) != 0 ||
			len(establishedFailures) != 0 {
			result.Partial = true
		}
		if !viable {
			if structuralPresentationNeedsValues(effectiveModel, prefix.Grammar) {
				invocation.analysis.supplyFacts(ctx, invocation, prefix.Grammar.Selection.Path)
			}
			if grammarErr := completionGrammarFailure(invocation, pendingPrefix.Grammar); grammarErr != nil {
				establishedFailures = append(establishedFailures, grammarErr)
			}
			if supplyErr := invocation.supplyFailure(); supplyErr != nil || len(establishedFailures) != 0 {
				result.Partial = true
			}
			return result, reconcileCompletionFailures(invocation, establishedFailures...)
		}
	}
	reference, err := op.reference(visibility, locale)
	if err != nil {
		requestErr := completionRequestFailure(op.invocation, err)
		establishedFailures = append(establishedFailures, requestErr)
		return result, reconcileCompletionFailures(invocation, establishedFailures...)
	}
	result.Locale = reference.Locale
	if structuralPresentationNeedsValues(effectiveModel, pendingPrefix.Grammar) {
		if supplyErr := invocation.finalizeSupplies(ctx, pendingPrefix.Grammar.Selection); supplyErr != nil {
			result.Partial = true
			return result, reconcileCompletionFailures(invocation, establishedFailures...)
		}
	}
	conditionsComplete, conditionErr := applyStructuralConditionsReference(ctx, &reference, effectiveModel, pendingPrefix.Grammar, invocation)
	establishedFailures = appendError(establishedFailures, conditionErr)
	if !conditionsComplete {
		if supplyErr := invocation.supplyFailure(); supplyErr != nil {
			result.Partial = true
			return result, reconcileCompletionFailures(invocation, establishedFailures...)
		}
		result.Partial = true
		return result, reconcileCompletionFailures(invocation, establishedFailures...)
	}
	op.invocation.EnableShortcutDefaults()
	if grammarErr := completionGrammarFailure(invocation, pendingPrefix.Grammar); grammarErr != nil {
		establishedFailures = append(establishedFailures, grammarErr)
	}
	if supplyErr := invocation.supplyFailure(); supplyErr != nil || len(establishedFailures) != 0 {
		result.Partial = true
	}
	completed, completionErr := op.completePendingFlagValue(ctx, effectiveModel, reference, pendingPrefix, result)
	if completionErr != nil {
		establishedFailures = append(establishedFailures, completionErr)
	}
	return completed, reconcileCompletionFailures(invocation, establishedFailures...)
}

func completeApplication(ctx context.Context, app Application, request CompletionRequest) (Completion, error) {
	operation, err := beginCompletion(app, request)
	if err != nil {
		// Rejected native input establishes no admitted operation or result
		// product; it is not a partial completion.
		report := payload{
			Diagnostics: []diagnostic{{
				Code:             string(DiagnosticInvalidCompletionRequest),
				Message:          "invalid completion request",
				FrameworkMessage: true,
			}},
		}
		failure := retainDiagnosticFailure(report, err)
		return Completion{}, failure
	}
	completed, failure := operation.complete(ctx)
	// Temporary cursor allocations may discard grammar results, not failures
	// from callbacks on the accepted branch. Read settled owners without
	// demanding more work. The final budget selects each exact carrier once.
	if state := operation.invocation.analysis; state != nil {
		outcomes := state.providers.outcomes()
		materializationFailure := operation.invocation.materializationFailure(outcomes)
		valueFailure := joinOrdered(state.valueFailures.operational...)
		failure = joinOrdered(failure, materializationFailure, valueFailure)
	}
	// Result completeness and the final selected failure are reconciled once,
	// after independent caller-cancellation composition and before diagnostic
	// budgeting. An admitted but unsuccessful operation never reports a
	// complete result.
	failure = preserveIndependentCallerCancellation(ctx, failure)
	if failure != nil {
		completed.Partial = true
	}
	// All admitted items, including a valid partial product, pass through
	// matching's final ranking/limit boundary exactly once.
	if completed.Locale != "" || len(completed.Items) != 0 {
		finalizeCompletionItems(&completed, operation.input)
	}
	if operation.invocation.analysis != nil {
		return finalizeCompletionDiagnostics(operation.invocation, completed, failure)
	}
	return completed, failure
}

// finalizeCompletionDiagnostics admits the final ordered set of owned analysis
// diagnostics across completion target and materialization phases. The public
// discovery frontier does not govern this operation's budget or artifact.
func finalizeCompletionDiagnostics(operation *invocation, result Completion, failure error) (Completion, error) {
	owner := operation.FrameworkPresentation()
	limit := operation.DiagnosticLimit()
	budget := diagnosticBudget{
		owner: owner,
		limit: limit,
	}
	failure = budget.retain(failure)
	if len(budget.payloads) == 0 {
		return result, failure
	}
	if len(result.Repairs) != 0 || len(result.Diagnostics) != 0 {
		panic("cli: failure report requires an empty diagnostic publication")
	}
	report := budget.reportAfter(operation, result.Sources, result.Origins)
	result.Sources, result.Origins = report.Sources, report.Origins
	result.Repairs, result.Diagnostics = report.Repairs, report.Diagnostics
	result.DiagnosticsTruncated = result.DiagnosticsTruncated || report.Truncated
	return result, failure
}

// prefixResult projects the accepted selection and input context even when
// a later prerequisite prevents candidate production.
func (op *completionOperation) prefixResult(grammar grammarResult) Completion {
	selection := grammar.Selection.public()
	args := op.invocation.Args()
	sources := op.invocation.sources()
	origins := op.invocation.origins()
	result := Completion{
		Selection: selection,
		Replace: CompletionSpan{
			Argument: op.input.cursor.Argument,
			End:      len(args[op.input.analysisCursorArgument]),
		},
		Sources: sources,
		Origins: origins,
	}
	return result
}

func (op *completionOperation) complete(ctx context.Context) (Completion, error) {
	defer func() {
		if op.invocation.analysis != nil {
			op.invocation.finalizePresentation()
		}
	}()
	valueLanguages := (*branch).language
	visibility := ReferenceVisibilityPublic
	if op.input.visibility == CompletionVisibilityAllInvocable {
		visibility = ReferenceVisibilityAll
	}
	invocation := op.invocation
	op.invocation.beginAnalysis()
	shortcutState, err := op.settleShortcut(ctx)
	shortcutAppendCount := shortcutState.trailingAppend
	if err != nil {
		if failedArgument, ok := responseExpansionFailureArgument(err); ok {
			failure := acceptedResponseFailure(op.invocation, err)
			prefix, captured := responseExpansionFailurePrefix(err)
			demands := standardGrammarDemands
			if !captured {
				prefix = analyzeGrammarPrefix(ctx, op.invocation, failedArgument, demands)
			}
			partial := op.partialResult(prefix.Grammar)
			return partial, failure
		}
		return Completion{}, err
	}
	if err := invocation.supplyFailure(); err != nil {
		result := Completion{
			Partial: true,
		}
		if shortcutState.supplyBlocked != nil {
			result = op.prefixResult(*shortcutState.supplyBlocked)
			result.Partial = true
		}
		grammarFailures := invocation.establishedGrammarFailures(shortcutState.supplyBlocked)
		return result, reconcileCompletionFailures(invocation, grammarFailures)
	}
	demands := standardGrammarDemands
	prefix := analyzeGrammarPrefix(ctx, op.invocation, op.input.analysisCursorArgument, demands)
	result := op.prefixResult(prefix.Grammar)
	if err := invocation.supplyFailure(); err != nil {
		result.Partial = true
		grammarFailures := invocation.establishedGrammarFailures(&prefix.Grammar)
		return result, reconcileCompletionFailures(invocation, grammarFailures)
	}
	effectiveModel := op.invocation.analysis.model
	initialMaterializationFailures := op.materializationFailures()
	initialMaterializationFailures = appendError(initialMaterializationFailures, shortcutState.tailFailure)
	if len(prefix.Grammar.IncompleteNamespaces) != 0 || len(initialMaterializationFailures) != 0 {
		result.Partial = true
	}
	selector, err := settleInvocationLocaleSelector(ctx, invocation, prefix.Grammar)
	if err != nil {
		result.Partial = true
		failures := appendError(nil, err)
		failures = appendErrors(failures, initialMaterializationFailures)
		return result, reconcileCompletionFailures(invocation, failures...)
	}
	locale, err := completionResultLocale(effectiveModel, op.invocation.input.locale, selector)
	if err != nil {
		result.Partial = true
		requestErr := completionRequestFailure(op.invocation, err)
		failures := appendError(nil, requestErr)
		grammarFailure := completionGrammarFailure(invocation, prefix.Grammar)
		failures = appendError(failures, grammarFailure)
		failures = appendErrors(failures, initialMaterializationFailures)
		return result, reconcileCompletionFailures(invocation, failures...)
	}
	result.Locale = locale
	op.invocation.FinalizeFrameworkPresentationLocale(string(locale))
	var reference Reference
	var suppressions []structuralSuppression
	if err := ctx.Err(); err != nil {
		result.Partial = true
		cause := context.Cause(ctx)
		failure := completionContextError{
			phase: completionBegin,
			cause: cause,
		}
		failures := appendError(nil, failure)
		grammarFailure := completionGrammarFailure(invocation, prefix.Grammar)
		failures = appendError(failures, grammarFailure)
		failures = appendErrors(failures, initialMaterializationFailures)
		return result, reconcileCompletionFailures(invocation, failures...)
	}
	if prefix.Grammar.failed() {
		result.Partial = true
		grammarErr := grammarResultFailure(op.invocation, prefix.Grammar)
		failures := appendError(nil, grammarErr)
		failures = appendErrors(failures, initialMaterializationFailures)
		return result, reconcileCompletionFailures(invocation, failures...)
	}
	if prefix.TerminalAction() {
		return result, reconcileCompletionFailures(invocation, initialMaterializationFailures...)
	}
	if responseResult, handled, responseErr := op.completeIncompleteResponseFile(ctx, prefix, result, visibility, locale); handled {
		failures := appendError(nil, responseErr)
		failures = appendErrors(failures, initialMaterializationFailures)
		return responseResult, reconcileCompletionFailures(invocation, failures...)
	}
	if prefix.CommandPathOpen() && (prefix.PendingFlagValue == nil || prefix.pendingFlagValueDemandsNamespace(invocation.analysis.model)) {
		demand := grammarNamespaceDemand{
			Command: prefix.Current,
			Grammar: prefix.Grammar,
		}
		invocation.analysis.namespace(ctx, invocation, demand)
		providerOutcomes := invocation.analysis.providers.outcomes()
		if invocation.materializationFailure(providerOutcomes) != nil {
			result.Partial = true
		}
	}
	if prefix.PendingFlagValue != nil {
		return op.pendingFlag(ctx, prefix, result, shortcutAppendCount, shortcutState.tailFailure, visibility, locale)
	}

	// Preserve the pre-cursor explicit syntax window while independently
	// settling the branch that owns the cursor only when no explicit structural
	// owner recognizes it. Defaults consume no input, so this may advance into a
	// child command while parent command candidates remain legitimate edits.
	syntaxPrefixes := []grammarPrefixResult{prefix}
	completionPrefix := prefix
	defaultAnalysis := analyzeCompletionDefaultScope(ctx, op.invocation, prefix, op.input.analysisCursorArgument, op.invocation.analysis.args[op.input.analysisCursorArgument], demands)
	if !defaultAnalysis.Settled {
		result.Partial = true
	} else if !defaultAnalysis.StructuralOwner {
		completionPrefix = defaultAnalysis.Prefix
		if completionPrefix.Current != prefix.Current {
			syntaxPrefixes = append(syntaxPrefixes, completionPrefix)
		}
	}
	var lateFailures []error
	lateFailures = appendError(lateFailures, shortcutState.tailFailure)
	if grammarErr := completionGrammarFailure(op.invocation, defaultAnalysis.Prefix.Grammar); grammarErr != nil {
		lateFailures = append(lateFailures, grammarErr)
	}
	if supplyErr := invocation.supplyFailure(); supplyErr != nil || len(lateFailures) != 0 {
		result.Partial = true
	}

	argumentPrefix := completionPrefix
	var shortcutTail *grammarPrefixResult
	var shortcutTailApplied bool
	//nolint:nestif // Shortcut-tail settlement stays inline so cursor ownership and partiality remain in orchestration order.
	if shortcutAppendCount != 0 && defaultAnalysis.Settled && shortcutState.tailFailure == nil {
		tailPrefix := analyzeGrammarCompletionTail(ctx, op.invocation, op.input.analysisCursorArgument, demands)
		if supplyErr := invocation.supplyFailure(); supplyErr != nil {
			result.Partial = true
			providerOutcomes := invocation.analysis.providers.outcomes()
			materializationErr := invocation.materializationFailure(providerOutcomes)
			lateFailures = appendError(lateFailures, materializationErr)
			return result, reconcileCompletionFailures(invocation, lateFailures...)
		}

		if tailPrefix.Grammar.failed() || tailPrefix.HelpPath() || tailPrefix.TerminalAction() {
			if !completionCursorMaySelectCommand(prefix, op.invocation.analysis.args[op.input.analysisCursorArgument]) {
				// The cursor cannot change command selection, so an invalid complete
				// shortcut suffix is definitive input failure rather than speculative
				// completion state.
				result.Partial = true
				if tailErr := completionGrammarFailure(op.invocation, tailPrefix.Grammar); tailErr != nil {
					lateFailures = append(lateFailures, tailErr)
				}
			}
		} else {
			shortcutTail = &tailPrefix
			syntaxPrefixes = prefixesWithOccurrences(syntaxPrefixes, tailPrefix.FlagOccurrences)
			if !defaultAnalysis.StructuralOwner && tailPrefix.Current == completionPrefix.Current {
				// Cursor ownership stays at the original incomplete frontier. When the
				// fixed suffix remains in that same command scope, its complete flag and
				// positional ownership can also participate in cursor value analysis.
				tailPrefix.FlagsEnabled = completionPrefix.FlagsEnabled
				tailPrefix = adoptGrammarPrefixRoute(tailPrefix, completionPrefix)
				completionPrefix = tailPrefix
				shortcutTail = &tailPrefix
				shortcutTailApplied = true
			}
		}
	}

	if defaultAnalysis.Settled && !defaultAnalysis.StructuralOwner && shortcutState.tailFailure == nil {
		op.demandCompletionDiscovery(ctx, &completionPrefix, demands)
	}

	// Default-scope settlement may demand and atomically accept another provider
	// batch. Observe the final op-effective frontier before any
	// presentation or target callback observes the declaration graph. The common
	// static syntax path projects only candidates that can become Completion
	// output; branches that require structural/value/argument projection retain
	// the complete Reference path below.
	effectiveModel = op.invocation.analysis.model
	providerNamespaces := invocation.analysis.providers.outcomes()
	effectiveGrammar := completionPrefix.Grammar
	if shortcutTail != nil {
		effectiveGrammar = shortcutTail.Grammar
	}
	providerBlockedErr := op.blockedProviderError(effectiveModel, providerNamespaces)
	materializationFailure := invocation.materializationFailure(providerNamespaces)
	lateFailures = appendError(lateFailures, materializationFailure)
	if providerBlockedErr != nil {
		lateFailures = append(lateFailures, providerBlockedErr)
	}
	result.Selection = effectiveGrammar.Selection.public()
	if materializationFailure != nil || len(effectiveGrammar.IncompleteNamespaces) != 0 || providerBlockedErr != nil {
		result.Partial = true
	}

	// Both the no-Reference static fast path and the full Reference path own
	// the same positional cursor decision. Call this only after the respective
	// branch has passed its own presentation and settlement gates.
	analyzeCursor := func() argumentCompletionAnalysis {
		analysis := argumentCompletionAnalysis{
			Grammar: effectiveGrammar,
			Settled: true,
		}
		if !defaultAnalysis.Settled {
			return analysis
		}
		if defaultAnalysis.StructuralOwner {
			return analysis
		}
		if shortcutState.tailFailure != nil {
			return analysis
		}
		cursor := op.input.analysisCursorArgument
		cursorText := op.invocation.analysis.args[cursor]
		cursorPrefix, ok := op.delegatedCursorPrefix(completionPrefix, op.query())
		if !ok {
			return analysis
		}
		search := argumentSearch{
			operation: op.invocation,
			prefix:    cursorPrefix,
			cursor:    cursor,
			text:      cursorText,
			demands:   demands,
			languages: valueLanguages,
		}
		switch {
		case shortcutTailApplied:
			search.prefix = argumentPrefix
			search.fixed = shortcutTail
			search.demands = grammarDemands{
				condition: demands.condition,
			}
		case shortcutTail != nil && shortcutTail.Current != completionPrefix.Current:
			return analysis
		case cursor+1 >= len(op.invocation.analysis.args):
			search.demands = grammarDemands{
				condition: demands.condition,
			}
		}
		analysis = search.complete(ctx)
		return analysis
	}

	// A settled static syntax completion with no active structural
	// presentation and no positional target does not need a whole detached
	// Reference as an intermediate. Project the final candidate records directly
	// from the canonical op view and effective grammar. This keeps the
	// unavoidable detached Θ(output) result while preventing unrelated Schema /
	// Reference families from multiplying fixed-output Completion work.
	//nolint:nestif // Keep static projection inline so its settlement and presentation gates remain visible in one control flow.
	if defaultAnalysis.Settled && !op.needsReference(effectiveGrammar) {
		argumentAnalysis := analyzeCursor()
		if argumentAnalysis.syntaxOnly() {
			if supplyErr := invocation.supplyFailure(); supplyErr != nil {
				result.Partial = true
				return result, reconcileCompletionFailures(invocation, lateFailures...)
			}
			op.invocation.EnableShortcutDefaults()
			projector, projectErr := newSyntaxProjection(op.invocation, visibility, locale)
			if projectErr == nil {
				var candidateFailures completionParserFailures
				result, candidateFailures = op.appendStaticSyntax(ctx, result, projector, syntaxPrefixes, shortcutAppendCount)
				staticErr := candidateFailures.failure()
				if staticErr != nil {
					result.Partial = true
				}

				if staticErr != nil {
					lateFailures = append(lateFailures, staticErr)
				}
				return result, reconcileCompletionFailures(invocation, lateFailures...)
			}
		}
	}

	// An argument frontier can materialize additional effective state.
	// Preserve the old pre-frontier Reference snapshot for that consumer;
	// only syntax-only paths can safely defer its construction.
	var canReadSyntaxDirect bool
	if defaultAnalysis.Settled && !defaultAnalysis.StructuralOwner && !effectiveModel.hasProviders() {
		if grammarView, _, ok := effectiveModel.GrammarSnapshot(); ok {
			canReadSyntaxDirect = !grammarView.hasArgumentForms(completionPrefix.Current) &&
				!grammarView.hasArgumentForms(argumentPrefix.Current)
			for _, current := range syntaxPrefixes {
				if grammarView.hasArgumentForms(current.Current) {
					canReadSyntaxDirect = false
					break
				}
			}
		}
	}
	if !canReadSyntaxDirect {
		var projectErr error
		reference, projectErr = op.reference(visibility, locale)
		if projectErr != nil {
			requestErr := completionRequestFailure(op.invocation, projectErr)
			lateFailures = append(lateFailures, requestErr)
			return result, reconcileCompletionFailures(invocation, lateFailures...)
		}
	}
	// Condition demand is owned by analysis, not public Reference construction.
	if structuralPresentationNeedsValues(effectiveModel, effectiveGrammar) {
		if supplyErr := invocation.finalizeSupplies(ctx, effectiveGrammar.Selection); supplyErr != nil {
			result.Partial = true
			return result, reconcileCompletionFailures(invocation, lateFailures...)
		}
	}
	var conditionsComplete bool
	var conditionErr error
	suppressions, conditionsComplete, conditionErr = observeStructuralSuppressions(ctx, effectiveModel, effectiveGrammar, invocation)
	if !canReadSyntaxDirect {
		for _, item := range suppressions {
			applyStructuralReferenceTargetState(&reference, item.target, item.effect)
		}
	}
	lateFailures = appendError(lateFailures, conditionErr)
	if !conditionsComplete {
		if supplyErr := invocation.supplyFailure(); supplyErr != nil {
			result.Partial = true
			return result, reconcileCompletionFailures(invocation, lateFailures...)
		}
		result.Partial = true
		if conditionErr != nil {
			return result, reconcileCompletionFailures(invocation, lateFailures...)
		}
	}

	argumentAnalysis := analyzeCursor()
	if defaultAnalysis.Settled && !defaultAnalysis.StructuralOwner {
		completionPrefix.Grammar = argumentAnalysis.Grammar
		if !argumentAnalysis.Settled {
			result.Partial = true
		}
	}
	op.invocation.EnableShortcutDefaults()

	var failureGrammar grammarResult
	if argumentAnalysis.Failure.Kind != grammarIssueNone {
		outcomes := invocation.analysis.domains.outcomes()
		domainFailureSet := domainFailures(outcomes)
		domainFailure := domainFailureSet.failure()
		lateFailures = appendError(lateFailures, domainFailure)
		if blocked := argumentAnalysis.Failure.blockedBy; len(blocked) != 0 {
			blockedFailure := op.blocked(invocation.analysis.model, blocked)
			lateFailures = appendError(lateFailures, blockedFailure)
		}
		failureGrammar = grammarDemandSnapshot(argumentAnalysis.Grammar)
		failureGrammar.Issues = []grammarIssue{argumentAnalysis.Failure}
		result.Partial = true
	}

	transferExclusive := len(argumentAnalysis.Targets) == 1 &&
		(argumentAnalysis.Targets[0].Kind == ArgumentTermRemainder || argumentAnalysis.Targets[0].Kind == ArgumentTermPassThrough)

	// The complete Reference remains necessary for positional targets and
	// ambiguous argument analysis. A pure syntax frontier reads its accepted
	// facts directly, applying the same settled condition suppressions.
	var projector staticCompletionSyntaxProjector
	if canReadSyntaxDirect && argumentAnalysis.syntaxOnly() {
		direct, err := newSyntaxProjection(op.invocation, visibility, locale)
		if err == nil {
			direct.applySuppressions(suppressions)
			projector = direct
		}
	}
	if projector == nil {
		if canReadSyntaxDirect {
			// A formerly syntax-only scope may have gained a positional owner
			// during cursor analysis. Preserve the full argument projection.
			var projectErr error
			reference, projectErr = op.reference(visibility, locale)
			if projectErr != nil {
				requestErr := completionRequestFailure(op.invocation, projectErr)
				lateFailures = append(lateFailures, requestErr)
				return result, reconcileCompletionFailures(invocation, lateFailures...)
			}
			for _, item := range suppressions {
				applyStructuralReferenceTargetState(&reference, item.target, item.effect)
			}
		}
		projector = referenceStaticCompletionProjector{
			reference: reference,
		}
	}
	var candidateFailures completionParserFailures
	if !transferExclusive {
		result, candidateFailures = op.appendStaticSyntax(ctx, result, projector, syntaxPrefixes, shortcutAppendCount)
	}
	var argumentFailureErr error
	if argumentAnalysis.Failure.Kind != grammarIssueNone {
		// The ordinary proof and candidate proofs may share a frozen parser
		// failure. Keep the first originating occurrence and add the ordinary
		// observer's context before publishing either proof's failures.
		candidateFailures.reconcileArgumentProof(op.invocation, &failureGrammar)
		argumentFailureErr = grammarResultFailure(op.invocation, failureGrammar)
	}
	staticErr := candidateFailures.failure()
	if staticErr != nil {
		result.Partial = true
	}

	var argumentErr error
	if argumentAnalysis.Settled && (len(argumentAnalysis.Targets) != 0 || argumentAnalysis.Ambiguous) {
		result, argumentErr = op.completeArgumentCursor(ctx, effectiveModel, reference, completionPrefix, result, argumentAnalysis)
	}

	if staticErr != nil {
		lateFailures = append(lateFailures, staticErr)
	}
	if argumentFailureErr != nil {
		lateFailures = append(lateFailures, argumentFailureErr)
	}
	if argumentErr != nil {
		lateFailures = append(lateFailures, argumentErr)
	}
	return result, reconcileCompletionFailures(invocation, lateFailures...)
}

func (op *completionOperation) partialResult(grammar grammarResult) Completion {
	replace := CompletionSpan{
		Argument: op.input.cursor.Argument,
	}
	args := op.invocation.Args()
	if op.input.analysisCursorArgument >= 0 && op.input.analysisCursorArgument < len(args) {
		replace.End = len(args[op.input.analysisCursorArgument])
	}
	// Only the effective locale is observed on this failure path. A detached
	// Reference would otherwise allocate unrelated command/value artifacts.
	locale, err := completionResultLocale(op.invocation.analysis.model, op.invocation.input.locale, "")
	if err != nil {
		locale = ""
	}
	selection := grammar.Selection.public()
	sources := op.invocation.sources()
	origins := op.invocation.origins()
	completion := Completion{
		Partial:   true,
		Locale:    locale,
		Selection: selection,
		Replace:   replace,
		Sources:   sources,
		Origins:   origins,
	}

	return completion
}

func completionCursorCanNameCommand(argument string) bool {
	return argument == "" || argument[0] != '-'
}

func completionCursorMaySelectCommand(prefix grammarPrefixResult, argument string) bool {
	if !prefix.CommandPathOpen() {
		return false
	}
	if prefix.PendingFlagValue != nil {
		return false
	}
	return completionCursorCanNameCommand(argument)
}

func incompleteResponseFileCompletionPath(argument string) (string, bool) {
	if argument == "" || argument[0] != '@' {
		return "", false
	}
	if len(argument) > 1 && argument[1] == '@' {
		return "", false
	}
	return argument[1:], true
}

func (op *completionOperation) completeResponseFile(ctx context.Context, command CommandID, commandPath []string, result Completion, path string) (Completion, error) {
	target := CompletionTarget{
		Kind:        CompletionTargetResponseFile,
		Command:     command,
		CommandPath: append([]string(nil), commandPath...),
	}
	result.Targets = append(result.Targets, target)
	result.Replace.Start = 1
	result.Replace.End = len(path) + 1
	if err := ctx.Err(); err != nil {
		result.Partial = true
		cause := context.Cause(ctx)
		failure := completionContextError{
			phase: completionResponseFile,
			cause: cause,
		}
		return result, failure
	}

	request := ResponseFileCompletionRequest{
		Path:   path,
		Base:   op.invocation.input.workingDirectory,
		Cursor: op.input.cursor.Byte - 1,
		Replace: CompletionRange{
			Start: 0,
			End:   len(path),
		},
		Trigger: op.input.trigger,
		Limit:   op.input.limit,
	}
	contribution, err := responseFileComplete(ctx, op.invocation.input.responseFiles, request)
	if err != nil {
		result.Partial = true
		presentation := op.invocation.FrameworkPresentation()
		report := payload{
			Presentation: presentation,
			Diagnostics: []diagnostic{{
				Code:             string(DiagnosticCompletionFailure),
				Message:          "response-file completion failed",
				FrameworkMessage: true,
			}},
		}
		failure := retainDiagnosticFailure(report, err)
		return result, failure
	}
	result, err = op.admitResponseFile(result, contribution, path)
	if err != nil {
		result.Partial = true
		presentation := op.invocation.FrameworkPresentation()
		report := payload{
			Presentation: presentation,
			Diagnostics: []diagnostic{{
				Code:             string(DiagnosticInvalidCompletionContribution),
				Message:          "invalid response-file completion contribution",
				FrameworkMessage: true,
			}},
		}
		failure := retainDiagnosticFailure(report, err)
		return result, failure
	}

	return result, nil
}

// A pending flag value does not demand an unrelated command namespace by
// grammar ownership alone. A flag with an actual completion declaration still
// observes the selected command's provider publication, so a late provider
// failure remains part of that completion result.
func (p grammarPrefixResult) pendingFlagValueDemandsNamespace(model *model) bool {
	pending := p.PendingFlagValue
	if pending == nil {
		return true
	}
	record, ok := model.Flag(pending.Flag)
	if !ok {
		return false
	}
	if _, hasCompletion := record.Completion(); hasCompletion {
		return true
	}
	return model.hasValueDomain(record.destination)
}

func (op *completionOperation) completePendingFlagValue(ctx context.Context, model *model, reference Reference, prefix grammarPrefixResult, result Completion) (Completion, error) {
	pending := prefix.PendingFlagValue
	if pending == nil {
		panic("cli: missing pending flag value")
	}
	flag, ok := reference.Flags[pending.Flag]
	if !ok {
		panic("cli: accepted pending flag is absent from completion Reference")
	}
	if !flag.Available {
		panic("cli: accepted pending flag is absent from completion Reference")
	}
	spelling, ok := reference.FlagSpellings[pending.Spelling]
	if !ok {
		panic("cli: accepted pending flag spelling is absent from completion Reference")
	}
	if !spelling.Available {
		panic("cli: accepted pending flag spelling is absent from completion Reference")
	}
	path := append([]string(nil), reference.Commands[pending.Command].Path...)
	form := publicFlagValueForm(pending.Form)
	target := CompletionTarget{
		Kind:          CompletionTargetFlagValue,
		Command:       pending.Command,
		CommandPath:   path,
		ValueID:       flag.Destination,
		Name:          flag.ValueName,
		Spelling:      spelling.Spelling.Text,
		FlagValueForm: form,
		Occurrence:    pending.Occurrence,
	}
	result.Targets = append(result.Targets, target)
	var domainFailure error
	finish := func(result Completion, err error) (Completion, error) {
		return result, joinOrdered(domainFailure, err)
	}
	if err := ctx.Err(); err != nil {
		result.Partial = true
		cause := context.Cause(ctx)
		failure := completionContextError{
			phase: completionPendingFlag,
			cause: cause,
		}
		return finish(result, failure)
	}

	record, ok := model.Flag(pending.Flag)
	if !ok {
		panic("cli: accepted pending flag is absent from effective model")
	}
	var domain completionProposal
	domain, domainFailure = op.completeDomainCandidates(ctx, prefix.Grammar, completionProposal{
		Replace: result.Replace,
	}, reference.Locale, pending.Destination)
	result.Partial = result.Partial || domain.Partial
	var ordinaryCount int
	mergeErr := admitContribution(&result, domain, 0, result.Replace)
	if mergeErr != nil {
		presentation := op.invocation.FrameworkPresentation()
		domainReport := payload{
			Presentation: presentation,
			Diagnostics: []diagnostic{{
				Code:             string(DiagnosticInvalidCompletionContribution),
				Message:          "incompatible completion domain contribution",
				FrameworkMessage: true,
			}},
		}
		retainedDomainFailure := retainDiagnosticFailure(domainReport, mergeErr)
		domainFailure = joinOrdered(domainFailure, retainedDomainFailure)
	} else {
		ordinaryCount = len(domain.Items)
	}

	if domainFailure != nil {
		result.Partial = true
	}

	completion, hasCompletion := record.Completion()
	if !hasCompletion {
		return finish(result, nil)
	}
	switch completion.kind {
	case completionDeclarationKindNative:
		nativeKind, nativeMode, hasNative := completion.Native()
		if hasNative && completionNativeSupported(op.input.client.Capabilities.Native, nativeKind) &&
			nativeCompletionTierActive(nativeMode, ordinaryCount, 0) {
			nativeRequest := CompletionNativeRequest{
				Kind:        nativeKind,
				Mode:        nativeMode,
				TargetIndex: 0,
			}
			proposal := completionProposal{
				Replace:        result.Replace,
				NativeRequests: []CompletionNativeRequest{nativeRequest},
			}
			admissionErr := admitContribution(&result, proposal, 0, result.Replace)
			if admissionErr != nil {
				result.Partial = true
				presentation := op.invocation.FrameworkPresentation()
				report := payload{
					Presentation: presentation,
					Diagnostics: []diagnostic{{
						Code:             string(DiagnosticInvalidCompletionContribution),
						Message:          "incompatible native contribution",
						FrameworkMessage: true,
					}},
				}
				retainedFailure := retainDiagnosticFailure(report, admissionErr)
				return finish(result, retainedFailure)
			}
		}
		return finish(result, nil)
	case completionDeclarationKindValue, completionDeclarationKindTokenLanguage:
		if err := op.invocation.finalizeSupplies(ctx, prefix.Grammar.Selection); err != nil {
			result.Partial = true
			return finish(result, nil)
		}
		callback, _ := op.invocation.analysis.callbacks.flagCompletion(record.meta.id)
		if !callback.present() {
			panic("cli: accepted flag completion has no callback")
		}
		requirements := completion.dependencies
		callbackDependencies, callbackValues, ready, dependencyErr := op.dependencies(ctx, prefix, requirements)
		if !ready {
			result.Partial = true
			return finish(result, dependencyErr)
		}
		requirementIDs := dependencyRequirementIDs(requirements)
		configuration, ok := op.invocation.analysis.configurationForDestinations(record.command, requirementIDs, callbackValues.Destinations)
		if !ok {
			panic("cli: accepted pending-flag completion callback has no analysis configuration")
		}
		currentText := op.invocation.analysis.args[op.input.analysisCursorArgument]
		currentReplace := CompletionRange{
			Start: 0,
			End:   len(currentText),
		}
		var contribution CompletionContribution
		var callbackErr error
		if completion.kind == completionDeclarationKindValue {
			ownedSelection := cloneCommandSelection(result.Selection)
			request := ValueCompletionRequest{
				Locale:           reference.Locale,
				Dependencies:     callbackDependencies,
				Target:           target,
				Selection:        ownedSelection,
				Text:             currentText,
				Cursor:           op.input.cursor.Byte,
				Replace:          currentReplace,
				WorkingDirectory: op.invocation.input.workingDirectory,
				Trigger:          op.input.trigger,
				Limit:            op.input.limit,
			}
			contribution, callbackErr = callback.Value(ctx, configuration, request)
		} else {
			target.Kind = CompletionTargetTokenLanguage
			result.Targets[0] = target
			ownedSelection := cloneCommandSelection(result.Selection)
			tokens := pendingFlagValueTokens(op.invocation.analysis.args, pending)
			request := TokenLanguageCompletionRequest{
				Locale:           reference.Locale,
				Dependencies:     callbackDependencies,
				Target:           target,
				Selection:        ownedSelection,
				Tokens:           tokens,
				Text:             currentText,
				Cursor:           op.input.cursor.Byte,
				Replace:          currentReplace,
				WorkingDirectory: op.invocation.input.workingDirectory,
				Trigger:          op.input.trigger,
				Limit:            op.input.limit,
			}
			contribution, callbackErr = callback.TokenLanguage(ctx, configuration, request)
		}
		if callbackErr != nil {
			result.Partial = true
			presentation := op.invocation.FrameworkPresentation()
			report := payload{
				Presentation: presentation,
				Diagnostics: []diagnostic{{
					Code:             string(DiagnosticCompletionFailure),
					Message:          completionCallbackFailedMessage,
					FrameworkMessage: true,
				}},
			}
			retainedFailure := retainDiagnosticFailure(report, callbackErr)
			return finish(result, retainedFailure)
		}
		// The domain and callback own independent proposals, even when both
		// contribute to the same flag target. Do not let callback spacing or
		// presentation overwrite a previously admitted domain edit.
		local := completionProposal{
			Replace: result.Replace,
		}
		local, applyErr := op.valueProposal(local, contribution, completion, ordinaryCount)
		if applyErr == nil {
			applyErr = admitContribution(&result, local, 0, result.Replace)
		}
		if applyErr != nil {
			result.Partial = true
			retainedFailure := op.invalidContribution(applyErr)
			return finish(result, retainedFailure)
		}
		return finish(result, nil)
	default:
		panic("cli: accepted pending-flag completion declaration has invalid kind")
	}
}

func pendingFlagValueTokens(args []string, pending *flagOccurrence) []string {
	if pending == nil {
		return nil
	}
	for _, index := range pending.ValueIndices {
		if index < 0 || index >= len(args) {
			panic("cli: pending flag value index out of range")
		}
	}
	return occurrenceValueTexts(args, *pending)
}

func completionNativeSupported(capabilities CompletionNativeCapabilities, kind CompletionNativeKind) bool {
	switch kind {
	case CompletionNativePaths:
		return capabilities.Paths
	case CompletionNativeFiles:
		return capabilities.Files
	case CompletionNativeDirectories:
		return capabilities.Directories
	case CompletionNativeExecutables:
		return capabilities.Executables
	case CompletionNativeUsers:
		return capabilities.Users
	case CompletionNativeHosts:
		return capabilities.Hosts
	case CompletionNativeEnvironmentVariables:
		return capabilities.EnvironmentVariables
	default:
		return false
	}
}

func completionRequestFailure(operation *invocation, cause error) error {
	presentation := operation.FrameworkPresentation()
	report := payload{
		Presentation: presentation,
		Diagnostics: []diagnostic{{
			Code:             string(DiagnosticInvalidCompletionRequest),
			Message:          "invalid completion request",
			FrameworkMessage: true,
		}},
	}
	return retainDiagnosticFailure(report, cause)
}

func validateCompletionInput(args []string, input completionInput) error {
	if input.cursor.Argument < 0 || input.cursor.Argument >= len(args) {
		return errInvalidCompletionRequest
	}
	if input.cursor.Byte < 0 || input.cursor.Byte > len(args[input.cursor.Argument]) {
		return errInvalidCompletionRequest
	}
	// The prefix recognizer consumes every preceding argument exactly once and
	// deliberately leaves the complete cursor-owned argument uncommitted. The
	// byte cursor may therefore sit anywhere inside that argument; target-local
	// matching and callbacks receive the full text plus the byte coordinate.
	if input.visibility != CompletionVisibilityPublic && input.visibility != CompletionVisibilityAllInvocable {
		return errInvalidCompletionRequest
	}
	if input.trigger.Kind < CompletionTriggerInvoked || input.trigger.Kind > CompletionTriggerRefresh {
		return errInvalidCompletionRequest
	}
	if input.trigger.Kind == CompletionTriggerCharacter && input.trigger.Character == 0 {
		return errInvalidCompletionRequest
	}
	if input.trigger.Kind != CompletionTriggerCharacter && input.trigger.Character != 0 {
		return errInvalidCompletionRequest
	}
	if input.client.Match.Mode < CompletionMatchModePrefix ||
		input.client.Match.Mode > CompletionMatchModeUnfiltered {
		return errInvalidCompletionRequest
	}
	if input.client.Match.Case < CompletionCaseSmart || input.client.Match.Case > CompletionCaseInsensitive {
		return errInvalidCompletionRequest
	}
	seenFields := make(map[CompletionMatchField]struct{}, len(input.client.Match.Fields))
	for _, field := range input.client.Match.Fields {
		if field < CompletionMatchFieldValue || field > CompletionMatchFieldDetail {
			return errInvalidCompletionRequest
		}
		if _, duplicate := seenFields[field]; duplicate {
			return errInvalidCompletionRequest
		}
		seenFields[field] = struct{}{}
	}
	if input.client.Ranking < CompletionRankingModeRelevance ||
		input.client.Ranking > CompletionRankingModeUnranked {
		return errInvalidCompletionRequest
	}
	if input.client.Shell.Family == "" && input.client.Shell.Version != "" {
		return errInvalidCompletionRequest
	}
	if input.limit < 0 {
		return errInvalidCompletionRequest
	}
	return nil
}

func prefixesWithOccurrences(prefixes []grammarPrefixResult, occurrences map[FlagID]int) []grammarPrefixResult {
	if len(prefixes) == 0 || len(occurrences) == 0 {
		return prefixes
	}
	result := append([]grammarPrefixResult(nil), prefixes...)
	for index := range result {
		result[index].FlagOccurrences = make(map[FlagID]int, len(occurrences))
		maps.Copy(result[index].FlagOccurrences, occurrences)
	}
	return result
}

type staticCompletionSyntaxProjector interface {
	commandPath(command CommandID) ([]string, bool)
	// commandItem and flagItem construct the complete semantic candidate. They
	// do not consult client capabilities; matching and projection happen only
	// after semantic admission.
	commandItem(candidate completionSyntaxCandidate, targetIndex int) (CompletionItem, bool)
	flagItem(candidate completionSyntaxCandidate, targetIndex int) (CompletionItem, bool)
}

type referenceStaticCompletionProjector struct {
	reference Reference
}

func (p referenceStaticCompletionProjector) commandPath(command CommandID) ([]string, bool) {
	projected, ok := p.reference.Commands[command]
	if !ok {
		return nil, false
	}
	return append([]string(nil), projected.Path...), true
}

func (p referenceStaticCompletionProjector) commandItem(candidate completionSyntaxCandidate, targetIndex int) (CompletionItem, bool) {
	return staticCommandCompletionItem(p.reference, candidate, targetIndex)
}

func (p referenceStaticCompletionProjector) flagItem(candidate completionSyntaxCandidate, targetIndex int) (CompletionItem, bool) {
	return staticFlagCompletionItem(p.reference, candidate, targetIndex)
}

func (op *completionOperation) appendStaticSyntax(ctx context.Context, result Completion, projector staticCompletionSyntaxProjector, prefixes []grammarPrefixResult, fixedTailCount int) (Completion, completionParserFailures) {
	seenCommands := make(map[CommandEntryID]struct{})
	seenCommandActions := make(map[ActionEntryID]struct{})
	seenFlags := make(map[FlagSpellingID]struct{})
	seenFlagActions := make(map[ActionEntryID]struct{})
	query := op.query()
	matcher := prepareMatcher(op.input, query)
	scratch := matchScratch{}
	var candidateFailures completionParserFailures
	appendCandidates := func(prefix grammarPrefixResult, kind CompletionTargetKind, candidates []completionSyntaxCandidate, project func(completionSyntaxCandidate, int) (CompletionItem, bool)) {
		if len(candidates) == 0 {
			return
		}
		path, ok := projector.commandPath(prefix.Current)
		if !ok {
			return
		}
		targetIndex := len(result.Targets)
		target := CompletionTarget{
			Kind:        kind,
			Command:     prefix.Current,
			CommandPath: path,
		}
		result.Targets = append(result.Targets, target)
		for _, candidate := range candidates {
			semantic, ok := project(candidate, targetIndex)
			if ok {
				semantic, ok = matchCompletionItem(semantic, matcher, &scratch)
			}
			if ok && fixedTailCount != 0 {
				proof := op.proveFixedTail(ctx, semantic.Value, fixedTailCount)
				ok = proof.viable
				for _, observation := range proof.parsers {
					candidateFailures.observe(observation)
				}
				candidateFailures.errors = appendError(candidateFailures.errors, proof.failure)
			}
			if !ok {
				continue
			}
			if op.input.client.Capabilities.Groups {
				semantic.GroupID = staticCompletionGroupID(op.invocation, prefix.Grammar, prefix.Current, path, candidate)
			}
			item := projectCompletionCandidate(semantic.CompletionCandidate, op.input.client)
			item.Declaration = semantic.Declaration
			item.TargetIndexes = semantic.TargetIndexes
			item.Match = semantic.Match
			item.Required = semantic.Required
			item.Conditional = semantic.Conditional
			if item.GroupID != "" {
				result = appendStaticCompletionGroup(result, item.GroupID)
			}
			result.Items = append(result.Items, item)
		}
	}
	for _, prefix := range prefixes {
		syntax := analyzeCompletionSyntax(op.invocation, prefix)
		commandOrder := make([]completionSyntaxCandidate, 0, len(syntax.CommandOrder))
		for _, candidate := range syntax.CommandOrder {
			switch candidate.kind {
			case completionSyntaxCandidateCommandEntry:
				if _, seen := seenCommands[candidate.CommandEntry()]; seen {
					continue
				}
				seenCommands[candidate.CommandEntry()] = struct{}{}
			case completionSyntaxCandidateCommandAction:
				if _, seen := seenCommandActions[candidate.ActionEntry()]; seen {
					continue
				}
				seenCommandActions[candidate.ActionEntry()] = struct{}{}
			default:
				continue
			}
			commandOrder = append(commandOrder, candidate)
		}
		appendCandidates(prefix, CompletionTargetCommand, commandOrder, projector.commandItem)

		flagOrder := make([]completionSyntaxCandidate, 0, len(syntax.FlagOrder))
		for _, candidate := range syntax.FlagOrder {
			switch candidate.kind {
			case completionSyntaxCandidateFlagSpelling:
				if _, seen := seenFlags[candidate.FlagSpelling()]; seen {
					continue
				}
				seenFlags[candidate.FlagSpelling()] = struct{}{}
			case completionSyntaxCandidateFlagAction:
				if _, seen := seenFlagActions[candidate.ActionEntry()]; seen {
					continue
				}
				seenFlagActions[candidate.ActionEntry()] = struct{}{}
			default:
				continue
			}
			flagOrder = append(flagOrder, candidate)
		}
		appendCandidates(prefix, CompletionTargetFlag, flagOrder, projector.flagItem)
	}
	return result, candidateFailures
}

type fixedTailProof struct {
	viable  bool
	failure error
	parsers []parserObservation
}

//nolint:nonamedreturns // Defer finalizes proof from detached child branch.
func (op *completionOperation) proveFixedTail(ctx context.Context, candidate string, fixedTailCount int) (proof fixedTailProof) {
	if op.invocation == nil {
		return proof
	}
	if candidate == "" {
		return proof
	}
	if op.input.analysisCursorArgument < 0 || op.input.analysisCursorArgument >= len(op.invocation.analysis.args) {
		return proof
	}
	// Every candidate-conditioned continuation forks from the one quiescent
	// accepted prefix. It never reads the ordinary branch's substituted input
	// or publications as authority.
	parent := op.commonPrefix
	if parent == nil {
		parent = op.invocation.analysis
	}
	child := parent.forkDetached()
	defer func() {
		if child.supplyErr != nil {
			proof.viable = false
			proof.failure = joinOrdered(proof.failure, child.supplyErr)
		}
		// A hypothetical continuation owns proof, not accepted input. Keep
		// operational failures, including those established by prerequisite
		// settlement, without publishing ordinary input defects from this view.
		values := child.dependencySnapshot()
		var provenance payload
		for _, issue := range values.Issues {
			if issue.operationalFailure() {
				_ = child.retainValueFailure(op.invocation, child.model, values, issue, &provenance)
			}
		}
		namespaces := child.providers.outcomes()
		providers := providerMaterializationFailures(namespaces)
		domainOutcomes := child.domains.outcomes()
		domains := domainFailures(domainOutcomes)
		providerFailure := joinOrdered(providers.direct...)
		domainFailure := joinOrdered(domains.direct...)
		valueFailure := joinOrdered(child.valueFailures.operational...)
		proof.failure = joinOrdered(proof.failure, providerFailure, domainFailure, valueFailure)
	}()
	// The fork owns the original authored suffix and the cursor slot.
	if op.commonPrefix != nil && op.commonPrefixTail > 0 {
		fixedTailCount = op.commonPrefixTail
	}
	cursor := op.input.analysisCursorArgument
	if cursor >= len(child.args) {
		return proof
	}
	// Retain the authored slot as an ancestry anchor. The candidate has
	// a separate evaluation occurrence and no authored byte correspondence.
	child.args[cursor] = candidate
	child.provenance.argumentBindings[cursor].occurrence = op.invocation.allocateInputOccurrence()
	demands := standardGrammarDemands
	model := child.model
	materializedNamespaces := child.providers.outcomes()
	namespace := func(_ *branch, _ context.Context, _ *invocation, demand grammarNamespaceDemand) grammarNamespaceMaterialization {
		ownerRecords := providerRecordsForOwner(model, demand.Command)
		providers := effectiveProviderRecords(ownerRecords, demand.Command, demand.Grammar.SelectedProfiles)
		if materialized, ok := materializedNamespaces[demand.Command]; ok &&
			materialized.matchesProviderSet(providers) {
			materialization := grammarNamespaceMaterialization{
				Complete: materialized.complete,
			}
			return materialization
		}
		materialization := grammarNamespaceMaterialization{
			Complete: len(providers) == 0,
		}
		return materialization
	}
	demands.namespace = namespace
	ownedInput := ownedGrammarInput(child, cursor)
	cursorScanner := newPrefixScanner(ctx, op.invocation, child, ownedInput, grammarTokenIndex{}, demands)
	frontier := inputFrontier{
		cursor:         cursorScanner,
		trailingAppend: fixedTailCount,
		complete:       true,
		detached:       true,
	}
	if _, err := frontier.settleRange(op.invocation, cursor, len(child.args)); err != nil {
		proof.failure = responseFileDiagnosticFailure(op.invocation, err)
		return proof
	}
	input := ownedGrammarInput(child, len(child.args))
	analysis := child.analyze(ctx, op.invocation, input, demands, nil)
	// A rejected speculative input is not an accepted invocation defect. A
	// parser that actually failed, however, makes its candidate proof indeterminate.
	for _, issue := range analysis.Issues {
		for _, observation := range issue.parserFailures {
			parserFailureObservation := observeCompletionParser(op.invocation, child, issue.Command, observation)
			proof.parsers = append(proof.parsers, parserFailureObservation)
		}
	}
	if len(proof.parsers) != 0 {
		return proof
	}
	if len(analysis.IncompleteNamespaces) != 0 {
		// A candidate whose fixed-tail proof could not settle a demanded
		// namespace has not been proved. It cannot be published as valid.
		return proof
	}
	if len(analysis.Issues) == 0 {
		proof.viable = true
		return proof
	}
	for _, issue := range analysis.Issues {
		// Only a defect attached to the substituted cursor token or an already
		// present complete token after it disproves this candidate. A requirement
		// reported at the end boundary can still be satisfied by later residual
		// input inserted before the immutable fixed suffix.
		tokenIndex, present := issue.TokenIndex.value()
		if !present {
			continue
		}
		if tokenIndex < op.input.analysisCursorArgument || tokenIndex >= len(input.args) {
			continue
		}
		return proof
	}
	proof.viable = true
	return proof
}

// Keep the frozen originating outcome independent of the observer's detached
// context. Only publish after every candidate proof has reported its context.
type parserObservation struct {
	evaluation *conversionReceipt
	context    payload
	cause      error
}

func observeCompletionParser(operation *invocation, state *branch, command CommandID, observation argumentFailureObservation) parserObservation {
	path := state.model.pathNames(command)
	origins := projectOriginIDs(observation.origins)
	source := state.commonOriginSource(observation.origins)
	sensitive := argumentFailureSensitive(state, observation)
	item := diagnostic{
		Code:             string(DiagnosticInputParserFailure),
		Message:          "completion fixed-tail parser failed",
		FrameworkMessage: true,
		Command:          command,
		CommandPath:      path,
		Origins:          origins,
		Source:           sourceID(source.value),
		Sensitive:        sensitive,
	}
	if len(observation.terms) == 1 {
		item.Declaration = diagnosticDeclaration{
			kind: DeclarationKindArgumentTerm,
			id:   uint32(observation.terms[0]),
		}
	}
	context := state.diagnosticPayload(operation, false)
	context.Diagnostics = []diagnostic{item}
	result := parserObservation{
		evaluation: observation.evaluation,
		context:    context,
		cause:      observation.err,
	}
	return result
}

type completionParserFailures struct {
	errors []error
}

func (f *completionParserFailures) observe(observation parserObservation) {
	failure := retainDiagnosticFailure(observation.context, observation.cause)
	if observation.evaluation != nil {
		failure.evaluation = observation.evaluation
	}
	f.errors = append(f.errors, failure)
}

// reconcileArgumentProof keeps the ordinary grammar aggregate for independent
// failures. A shared evaluation is not another originating failure merely
// because one of its observers uses a different proof purpose.
func (f *completionParserFailures) reconcileArgumentProof(operation *invocation, grammar *grammarResult) {
	if len(f.errors) == 0 {
		return
	}
	if len(grammar.Issues) != 1 {
		return
	}
	issue := &grammar.Issues[0]
	if issue.Kind != grammarIssueArgumentFormFailure || len(issue.parserFailures) == 0 {
		return
	}
	presentation := operation.FrameworkPresentation()
	failure := f.failure()
	observed := collectEvaluationFailures(presentation, failure)
	var remaining argumentFailures
	for _, observation := range issue.parserFailures {
		if observation.evaluation != nil && len(observed[observation.evaluation]) != 0 {
			parserFailureObservation := observeCompletionParser(operation, operation.analysis, issue.Command, observation)
			f.observe(parserFailureObservation)
		} else {
			remaining.add([]argumentFailureObservation{observation})
		}
	}
	if len(remaining.observations) == len(issue.parserFailures) {
		return
	}
	if len(remaining.observations) == 0 {
		// Independently settled materialization and prerequisite failures are
		// retained by their owners, outside this grammar aggregate.
		grammar.Issues = nil
		return
	}
	issue.parserFailures = remaining.observations
	issue.Err = remaining.failure()
	// Only exact participants of the remaining evaluations can identify the
	// aggregate's form. Unattributed failures cannot narrow that identity.
	var forms []ArgumentFormID
	for _, observation := range remaining.observations {
		if len(observation.terms) == 0 {
			return
		}
		for _, term := range observation.terms {
			record, ok := operation.analysis.model.ArgumentTerm(term)
			if !ok {
				panic("cli: parser participant is absent from its observing model")
			}
			if !slices.Contains(forms, record.form) {
				forms = append(forms, record.form)
			}
		}
	}
	issue.Forms = forms
}

func (f *completionParserFailures) failure() error {
	return joinOrdered(f.errors...)
}

func staticCommandCompletionItem(reference Reference, candidate completionSyntaxCandidate, targetIndex int) (CompletionItem, bool) {
	var item CompletionItem
	switch candidate.kind {
	case completionSyntaxCandidateCommandEntry:
		entry, ok := reference.CommandEntries[candidate.CommandEntry()]
		if !ok {
			return CompletionItem{}, false
		}
		if !entry.Visible {
			return CompletionItem{}, false
		}
		kind := CompletionCandidateCommand
		switch entry.Kind {
		case CommandEntryAlias:
			kind = CompletionCandidateCommandAlias
		case CommandEntryShortcut:
			kind = CompletionCandidateCommandShortcut
		case CommandEntryCanonical:
		default:
			return CompletionItem{}, false
		}
		item.CompletionCandidate = CompletionCandidate{
			Value:          entry.Name,
			DisplayText:    entry.Name,
			Kind:           kind,
			SortText:       entry.Name,
			LifecycleState: entry.LifecycleState,
		}
		item.Declaration = DeclarationIdentity{
			Kind:         DeclarationKindCommandEntry,
			CommandEntry: entry.ID,
		}
		item.Description = entry.Description.Short
	case completionSyntaxCandidateCommandAction:
		entry, ok := reference.ActionEntries[candidate.ActionEntry()]
		if !ok {
			return CompletionItem{}, false
		}
		if !entry.Visible {
			return CompletionItem{}, false
		}
		if entry.Kind != ActionEntryCommand {
			return CompletionItem{}, false
		}
		if entry.Name == "" {
			return CompletionItem{}, false
		}
		item.CompletionCandidate = CompletionCandidate{
			Value:          entry.Name,
			DisplayText:    entry.Name,
			Kind:           CompletionCandidateAction,
			SortText:       entry.Name,
			LifecycleState: entry.LifecycleState,
		}
		item.Declaration = DeclarationIdentity{
			Kind:        DeclarationKindActionEntry,
			ActionEntry: entry.ID,
		}
		item.Description = entry.Description.Short
	default:
		return CompletionItem{}, false
	}
	item.TargetIndexes = []int{targetIndex}
	item.Match = CompletionMatch{}
	return item, true
}

func staticFlagCompletionItem(reference Reference, candidate completionSyntaxCandidate, targetIndex int) (CompletionItem, bool) {
	var item CompletionItem
	switch candidate.kind {
	case completionSyntaxCandidateFlagSpelling:
		spelling, ok := reference.FlagSpellings[candidate.FlagSpelling()]
		if !ok {
			return CompletionItem{}, false
		}
		if !spelling.Visible {
			return CompletionItem{}, false
		}
		flag, ok := reference.Flags[spelling.Flag]
		if !ok {
			return CompletionItem{}, false
		}
		if !flag.Visible {
			return CompletionItem{}, false
		}
		item.CompletionCandidate = CompletionCandidate{
			Value:          spelling.Spelling.Text,
			DisplayText:    spelling.Spelling.Text,
			Kind:           CompletionCandidateFlag,
			SortText:       spelling.Spelling.Text,
			LifecycleState: spelling.LifecycleState,
		}
		item.Declaration = DeclarationIdentity{
			Kind:         DeclarationKindFlagSpelling,
			FlagSpelling: spelling.ID,
		}
		item.Description = flag.Description
	case completionSyntaxCandidateFlagAction:
		entry, ok := reference.ActionEntries[candidate.ActionEntry()]
		if !ok {
			return CompletionItem{}, false
		}
		if !entry.Visible {
			return CompletionItem{}, false
		}
		if entry.Kind != ActionEntryFlag {
			return CompletionItem{}, false
		}
		text := actionFlagText(entry)
		if text == "" {
			return CompletionItem{}, false
		}
		item.CompletionCandidate = CompletionCandidate{
			Value:          text,
			DisplayText:    text,
			Kind:           CompletionCandidateAction,
			SortText:       text,
			LifecycleState: entry.LifecycleState,
		}
		item.Declaration = DeclarationIdentity{
			Kind:        DeclarationKindActionEntry,
			ActionEntry: entry.ID,
		}
		item.Description = entry.Description.Short
	default:
		return CompletionItem{}, false
	}
	item.TargetIndexes = []int{targetIndex}
	item.Match = CompletionMatch{}
	return item, true
}

func actionFlagText(entry ActionEntryReference) string {
	switch {
	case entry.Long != "":
		return entry.Long
	case entry.Short != 0:
		return "-" + string(entry.Short)
	case entry.Literal != "":
		return entry.Literal
	default:
		return ""
	}
}

func matchCompletionItem(item CompletionItem, matcher completionMatcher, scratch *matchScratch) (CompletionItem, bool) {
	match, ok := matcher.matchCandidate(item.CompletionCandidate, scratch)
	if !ok {
		return CompletionItem{}, false
	}
	item.Match = match
	return item, true
}

func (op *completionOperation) query() string {
	index := op.input.analysisCursorArgument
	argument := op.invocation.analysis.args[index]
	return argument[:op.input.cursor.Byte]
}

func canonicalizeCompletionResult(result *Completion) {
	if result == nil {
		return
	}
	if len(result.Targets) == 0 {
		result.Targets = nil
	}
	for i := range result.Targets {
		if len(result.Targets[i].CommandPath) == 0 {
			result.Targets[i].CommandPath = nil
		}
	}
	if len(result.Selection.Path) == 0 {
		result.Selection.Path = nil
	}
	if len(result.Selection.Steps) == 0 {
		result.Selection.Steps = nil
	}
	for i := range result.Selection.Steps {
		if len(result.Selection.Steps[i].Commands) == 0 {
			result.Selection.Steps[i].Commands = nil
		}
	}
	if len(result.Items) == 0 {
		result.Items = nil
	}
	for i := range result.Items {
		item := &result.Items[i]
		if len(item.Replacement) == 0 {
			item.Replacement = nil
		}
		if len(item.SearchTerms) == 0 {
			item.SearchTerms = nil
		}
		if len(item.CommitCharacters) == 0 {
			item.CommitCharacters = nil
		}
		if len(item.TargetIndexes) == 0 {
			item.TargetIndexes = nil
		}
		if len(item.Match.Ranges) == 0 {
			item.Match.Ranges = nil
		}
	}
	if len(result.Groups) == 0 {
		result.Groups = nil
	}
	if len(result.Messages) == 0 {
		result.Messages = nil
	}
	if len(result.NativeRequests) == 0 {
		result.NativeRequests = nil
	}
	if result.Delegation != nil && len(result.Delegation.Args) == 0 {
		result.Delegation.Args = nil
	}
	if len(result.Sources) == 0 {
		result.Sources = nil
	}
	if len(result.Origins) == 0 {
		result.Origins = nil
	} else {
		for id, origin := range result.Origins {
			if len(origin.Parents) == 0 {
				origin.Parents = nil
				result.Origins[id] = origin
			}
		}
	}
	if len(result.Diagnostics) == 0 {
		result.Diagnostics = nil
	}
	for i := range result.Diagnostics {
		diagnostic := &result.Diagnostics[i]
		if len(diagnostic.CommandPath) == 0 {
			diagnostic.CommandPath = nil
		}
		if len(diagnostic.Origins) == 0 {
			diagnostic.Origins = nil
		}
		if len(diagnostic.Suggestions) == 0 {
			diagnostic.Suggestions = nil
		}
		if len(diagnostic.Usage) == 0 {
			diagnostic.Usage = nil
		}
		if len(diagnostic.RepairIndexes) == 0 {
			diagnostic.RepairIndexes = nil
		}
		if diagnostic.Rule != nil {
			if len(diagnostic.Rule.Subjects) == 0 {
				diagnostic.Rule.Subjects = nil
			}
			if len(diagnostic.Rule.Operands) == 0 {
				diagnostic.Rule.Operands = nil
			}
		}
	}
	if len(result.Repairs) == 0 {
		result.Repairs = nil
	}
	for i := range result.Repairs {
		repair := &result.Repairs[i]
		if len(repair.Sources) == 0 {
			repair.Sources = nil
		}
		for j := range repair.Sources {
			source := &repair.Sources[j]
			if len(source.TextEdits) == 0 {
				source.TextEdits = nil
			}
			for k := range source.TextEdits {
				if len(source.TextEdits[k].Replacement) == 0 {
					source.TextEdits[k].Replacement = nil
				}
			}
			if len(source.EntryEdits) == 0 {
				source.EntryEdits = nil
			}
			for k := range source.EntryEdits {
				entryEdit := &source.EntryEdits[k]
				if len(entryEdit.Entries) == 0 {
					entryEdit.Entries = nil
				}
				for m := range entryEdit.Entries {
					if len(entryEdit.Entries[m]) == 0 {
						entryEdit.Entries[m] = nil
					}
				}
			}
		}
	}
}

type completionInput struct {
	cursor                 CompletionCursor
	analysisCursorArgument int
	trigger                CompletionTrigger
	visibility             CompletionVisibility
	client                 CompletionClient
	limit                  int
}

func completionAnalysisInput(request CompletionRequest) ([]string, CompletionCursor, error) {
	if request.ObservedInput == nil {
		return append([]string(nil), request.Args...), request.Cursor, nil
	}
	if request.Args != nil {
		return nil, CompletionCursor{}, errInvalidCompletionRequest
	}
	if request.Cursor != (CompletionCursor{}) {
		return nil, CompletionCursor{}, errInvalidCompletionRequest
	}
	input := request.ObservedInput
	if len(input.Words) == 0 || input.Cursor.Word < 0 || input.Cursor.Word >= len(input.Words) {
		return nil, CompletionCursor{}, errInvalidCompletionRequest
	}
	if input.Cursor.Byte < 0 {
		return nil, CompletionCursor{}, errInvalidCompletionRequest
	}
	if (input.Cursor.Space == CompletionCursorSpaceArgumentBytes || input.Cursor.Space == CompletionCursorSpaceObservedWordBytes) && input.Cursor.Byte > len(input.Words[input.Cursor.Word].Value) {
		return nil, CompletionCursor{}, errInvalidCompletionRequest
	}
	for _, word := range input.Words {
		if !word.Fidelity.valid() {
			return nil, CompletionCursor{}, errInvalidCompletionRequest
		}
	}
	var exactPrefix int
	switch input.Topology {
	case CompletionArgvTopologyExact:
		exactPrefix = len(input.Words)
	case CompletionArgvTopologyPrefixExact:
		if input.ExactArgvPrefix < 0 || input.ExactArgvPrefix > len(input.Words) {
			return nil, CompletionCursor{}, errInvalidCompletionRequest
		}
		exactPrefix = input.ExactArgvPrefix
	case CompletionArgvTopologyUncertain:
		if input.ExactArgvPrefix != 0 {
			return nil, CompletionCursor{}, errInvalidCompletionRequest
		}
	default:
		return nil, CompletionCursor{}, errInvalidCompletionRequest
	}

	settledPrefix := exactPrefix
	for i := range exactPrefix {
		if input.Words[i].Fidelity != CompletionInputFidelityExact {
			settledPrefix = i
			break
		}
	}
	analysisWord := min(input.Cursor.Word, settledPrefix)
	if analysisWord >= len(input.Words) {
		return nil, CompletionCursor{}, errInvalidCompletionRequest
	}

	words := input.Words[:analysisWord+1]
	args := make([]string, len(words))
	for i, word := range words {
		args[i] = word.Value
	}
	byteOffset := input.Cursor.Byte
	if analysisWord != input.Cursor.Word {
		byteOffset = len(args[analysisWord])
	}
	if byteOffset > len(args[analysisWord]) {
		return nil, CompletionCursor{}, errInvalidCompletionRequest
	}
	switch input.Cursor.Space {
	case CompletionCursorSpaceArgumentBytes:
		if input.Words[input.Cursor.Word].Fidelity != CompletionInputFidelityExact {
			return nil, CompletionCursor{}, errInvalidCompletionRequest
		}
		if input.Cursor.Word >= exactPrefix {
			return nil, CompletionCursor{}, errInvalidCompletionRequest
		}
	case CompletionCursorSpaceObservedWordBytes:
	case CompletionCursorSpaceSourceBytes:
		if analysisWord != input.Cursor.Word {
			return nil, CompletionCursor{}, errInvalidCompletionRequest
		}
		if input.Cursor.Byte != len(input.Words[input.Cursor.Word].Value) {
			return nil, CompletionCursor{}, errInvalidCompletionRequest
		}
	default:
		return nil, CompletionCursor{}, errInvalidCompletionRequest
	}
	cursor := CompletionCursor{
		Argument: analysisWord,
		Byte:     byteOffset,
	}
	return args, cursor, nil
}

// staticCompletionGroupID projects the canonical static presentation classification for a
// declaration-backed Completion candidate. The returned identity is deliberately non-display:
// canonical command scope and source-language group titles participate in identity, while
// localized Help titles do not. Inherited flags retain the classification of their owning scope.
// Dynamic callback-authored Completion groups remain independent.
func staticCompletionGroupID(operation *invocation, grammar grammarResult, current CommandID, currentPath []string, candidate completionSyntaxCandidate) string {
	if operation == nil || !current.present() {
		return ""
	}
	model := operation.analysis.model
	if !model.Valid() {
		return ""
	}

	switch candidate.kind {
	case completionSyntaxCandidateCommandEntry:
		commandEntry := candidate.CommandEntry()
		record, ok := model.CommandEntry(commandEntry)
		if !ok {
			return ""
		}
		if group, ok := staticCommandHelpGroup(model, grammar, current, record.meta.id); ok {
			return encodeStaticCompletionGroupID("command", HelpGroupDeclared, currentPath, group.profile, group.title)
		}
		return encodeStaticCompletionGroupID("command", HelpGroupDefault, currentPath, 0, "")
	case completionSyntaxCandidateCommandAction:
		return encodeStaticCompletionGroupID("command", HelpGroupDefault, currentPath, 0, "")
	case completionSyntaxCandidateFlagSpelling:
		flagSpelling := candidate.FlagSpelling()
		spelling, ok := model.FlagSpelling(flagSpelling)
		if !ok {
			return ""
		}
		flag, ok := model.Flag(spelling.flag)
		if !ok {
			return ""
		}
		owner := flag.command
		ownerPath := currentPath
		if owner != current {
			ownerPath = model.pathNames(owner)
		}
		if group, ok := staticFlagHelpGroup(model, grammar, owner, flag.meta.id); ok {
			return encodeStaticCompletionGroupID("flag", HelpGroupDeclared, ownerPath, group.profile, group.title)
		}
		return encodeStaticCompletionGroupID("flag", HelpGroupDefault, ownerPath, 0, "")
	case completionSyntaxCandidateFlagAction:
		actionEntry := candidate.ActionEntry()
		record, ok := model.ActionEntry(actionEntry)
		if !ok {
			return ""
		}
		ownerPath := currentPath
		if record.parent != current {
			ownerPath = model.pathNames(record.parent)
		}
		return encodeStaticCompletionGroupID("flag", HelpGroupDefault, ownerPath, 0, "")
	default:
		return ""
	}
}

func staticCommandHelpGroup(model *model, grammar grammarResult, command CommandID, entry CommandEntryID) (helpGroupRecord, bool) {
	provider, fromProvider := model.ProviderForCommandEntry(entry)
	for _, group := range model.HelpGroupsForCommand(command) {
		if group.command != command {
			continue
		}
		if group.Family() != helpGroupFamilyCommand {
			continue
		}
		if !grammarProfileApplies(grammar.SelectedProfiles, command, group.profile) {
			continue
		}
		for _, member := range group.commandEntries() {
			switch member.kind {
			case HelpCommandGroupEntryCommandEntry:
				if member.CommandEntry() == entry {
					return group, true
				}
			case HelpCommandGroupEntryCommandProvider:
				if fromProvider && member.Provider() == provider {
					return group, true
				}
			case HelpCommandGroupEntryUnknown:
			}
		}
	}
	return helpGroupRecord{}, false
}

func staticFlagHelpGroup(model *model, grammar grammarResult, command CommandID, flag FlagID) (helpGroupRecord, bool) {
	for _, group := range model.HelpGroupsForCommand(command) {
		if group.command != command {
			continue
		}
		if group.Family() != helpGroupFamilyFlag {
			continue
		}
		if !grammarProfileApplies(grammar.SelectedProfiles, command, group.profile) {
			continue
		}
		groupFlags := group.flags()
		if slices.Contains(groupFlags, flag) {
			return group, true
		}
	}
	return helpGroupRecord{}, false
}

func encodeStaticCompletionGroupID(family string, kind HelpGroupKind, scope []string, profile GrammarProfileID, sourceTitle string) string {
	var result strings.Builder
	fmt.Fprintf(&result, "commandment:static:%s:%d:%d:%d:", family, kind, profile, len(scope))
	for _, segment := range scope {
		fmt.Fprintf(&result, "%d:%s", len(segment), segment)
	}
	fmt.Fprintf(&result, "%d:%s", len(sourceTitle), sourceTitle)
	return result.String()
}

func appendStaticCompletionGroup(result Completion, id string) Completion {
	if id == "" {
		return result
	}
	for _, group := range result.Groups {
		if group.ID == id {
			return result
		}
	}
	result.Groups = append(result.Groups, CompletionGroup{
		ID: id,
	})
	return result
}

func (op *completionOperation) demandCompletionDiscovery(ctx context.Context, prefix *grammarPrefixResult, demands grammarDemands) {
	if demands.namespace == nil || prefix.delegated || prefix.GenericEndOfOptions.present() {
		return
	}
	query := op.query()
	if !completionCursorMaySelectCommand(*prefix, query) {
		return
	}
	parentProviders := op.invocation.analysis.model.ProvidersForParent(prefix.Current)
	providers := effectiveProviderRecords(parentProviders, prefix.Current, prefix.Grammar.SelectedProfiles)
	var hasDiscovery bool
	for _, provider := range providers {
		if provider.definition.discovery {
			hasDiscovery = true
			break
		}
	}
	if !hasDiscovery {
		return
	}
	view, ok := operationGrammarScope(op.invocation, op.invocation.analysis, prefix.Grammar.SelectedProfiles)
	if !ok {
		return
	}
	dialect, ok := view.Dialect(prefix.Current)
	if !ok || dialect.isEndOfOptions(query) {
		return
	}
	match := matchChild(view, prefix.Current, dialect, query)
	if match.found && match.match == nameMatchKindExact {
		return
	}
	discoveryRequest := grammarNamespaceDemand{
		Command: prefix.Current,
		Grammar: grammarDemandSnapshot(prefix.Grammar),
		Candidate: CommandCandidate{
			Name:    query,
			Partial: true,
		},
		Discovery: true,
	}
	materialization := demands.namespace(op.invocation.analysis, ctx, op.invocation, discoveryRequest)
	if !materialization.Complete {
		prefix.Grammar.IncompleteNamespaces = appendUniqueCommandID(prefix.Grammar.IncompleteNamespaces, prefix.Current)
	}
}

func (op *completionOperation) delegatedCursorPrefix(prefix grammarPrefixResult, cursorText string) (grammarPrefixResult, bool) {
	if !prefix.Selecting() {
		return prefix, true
	}
	grammarScope, ok := operationGrammarScope(op.invocation, op.invocation.analysis, prefix.Grammar.SelectedProfiles)
	if !ok {
		return prefix, true
	}
	term, isDelegated := delegatedTermFor(grammarScope, prefix.Current)
	if !isDelegated || !term.PreferSubcommands() {
		return prefix, true
	}
	dialect, ok := grammarScope.Dialect(prefix.Current)
	if !ok {
		return prefix, false
	}
	if !isHyphenLeadingToken(cursorText) && !dialect.isEndOfOptions(cursorText) {
		query, valid := normalizeName(dialect.commandNormalization, cursorText)
		for _, entry := range grammarScope.CommandEntries(prefix.Current) {
			if entry.kind != CommandEntryCanonical || !commandEntryEnabled(grammarScope, entry) {
				continue
			}
			name, normalized := normalizeName(dialect.commandNormalization, entry.name)
			if valid && normalized && strings.HasPrefix(name, query) {
				return prefix, false
			}
		}
	}
	prefix.route = grammarRouteArguments
	prefix.delegated = true
	prefix.FlagsEnabled = false
	return prefix, true
}

type completionShortcutState struct {
	supplyBlocked  *grammarResult
	tailFailure    error
	trailingAppend int
}

// settleShortcut settles fixed shortcut input around the
// incomplete cursor without changing lexical order. Response references in
// ordinary/prepended input and in the final fixed append suffix share one
// operation-local expansion session; the cursor itself remains unowned while
// the suffix is expanded and later analyzed under canonical target grammar.
func (op *completionOperation) settleShortcut(ctx context.Context) (completionShortcutState, error) {
	if !op.needsShortcutSettlement() {
		return completionShortcutState{}, nil
	}
	invocation := op.invocation
	settled, err := settleInputRange(ctx, invocation, 0, op.input.analysisCursorArgument, grammarTokenIndex{}, false)
	op.input.analysisCursorArgument = settled.stop
	trailingAppend := settled.trailingAppend
	state := completionShortcutState{
		trailingAppend: trailingAppend,
		supplyBlocked:  settled.supplyBlocked,
	}
	if err != nil {
		return state, err
	}
	if trailingAppend == 0 {
		return state, nil
	}
	if state.supplyBlocked != nil {
		return state, nil
	}

	args := invocation.Args()
	tailStart := len(args) - trailingAppend
	// Settle the cursor-demanded facts and immediate namespace on the branch
	// that becomes the common prefix. Candidate discovery may legitimately
	// depend on a provider child already demanded at the cursor, but the fixed
	// tail itself is not inspected here.
	prefix := analyzeGrammarPrefix(ctx, invocation, op.input.analysisCursorArgument, standardGrammarDemands)
	if prefix.CommandPathOpen() && prefix.PendingFlagValue == nil {
		demand := grammarNamespaceDemand{
			Command: prefix.Current,
			Grammar: prefix.Grammar,
		}
		invocation.analysis.namespace(ctx, invocation, demand)
	}
	// Capture the one quiescent accepted prefix before any fixed-tail expansion.
	// Ordinary residual work and every candidate-conditioned proof fork from this
	// exact snapshot, so accepted facts and the input being proved share a
	// source. The operation owns the acquisition ledger; each continuation owns
	// its fixed-tail input, cursor, response accounting and publication.
	op.commonPrefix = invocation.analysis.forkDetached()
	op.commonPrefixTail = trailingAppend
	if !hasResponseMarker(args[tailStart:]) {
		return state, nil
	}

	if !op.ordinaryShortcutCursorPossible(ctx) {
		return state, nil
	}
	// The ordinary continuation forks from the common prefix too; it must not
	// publish its fixed-tail work into the shared prefix.
	invocation.analysis = op.commonPrefix.forkDetached()

	skip := grammarTokenAt(op.input.analysisCursorArgument)
	settled, err = settleInputRange(ctx, invocation, tailStart, len(args), skip, true)
	if err != nil {
		state.tailFailure = acceptedResponseFailure(invocation, err)
		// The failed ordinary continuation is not authority for independent
		// candidate work. Restore a fresh ordinary view from the common
		// prefix; candidate proofs fork from the common prefix directly.
		invocation.analysis = op.commonPrefix.forkDetached()
		return state, nil
	}
	state.trailingAppend = settled.stop - tailStart
	state.supplyBlocked = settled.supplyBlocked
	return state, nil
}

func (op *completionOperation) needsShortcutSettlement() bool {
	if op == nil || op.invocation == nil || op.invocation.analysis == nil || op.input.analysisCursorArgument <= 0 {
		return false
	}
	args := op.invocation.analysis.args
	cursor := min(op.input.analysisCursorArgument, len(args))
	if hasResponseMarker(args[:cursor]) {
		return true
	}
	return op.invocation.analysis.model.maySelectShortcut()
}

// ordinaryShortcutCursorPossible reports whether the cursor can own an ordinary
// residual continuation under its own grammar. It is a structural frontier
// check, not a candidate-selection decision.
func (op *completionOperation) ordinaryShortcutCursorPossible(ctx context.Context) bool {
	prefix := analyzeGrammarPrefix(ctx, op.invocation, op.input.analysisCursorArgument, standardGrammarDemands)
	if prefix.PendingFlagValue != nil {
		return true
	}
	if prefix.HelpPath() || prefix.TerminalAction() {
		return false
	}
	argument := op.invocation.analysis.args[op.input.analysisCursorArgument]
	selected := analyzeCompletionDefaultScope(ctx, op.invocation, prefix, op.input.analysisCursorArgument, argument, standardGrammarDemands)
	if !selected.Settled {
		return false
	}
	if selected.StructuralOwner {
		return false
	}
	prefix = selected.Prefix
	grammar, ok := operationGrammarScope(op.invocation, op.invocation.analysis, prefix.Grammar.SelectedProfiles)
	if !ok {
		return false
	}
	dialect, ok := grammar.Dialect(prefix.Current)
	if !ok {
		return false
	}
	frontier := prefix.argumentFrontier.clone()
	forms := grammar.ArgumentForms(prefix.Current)
	if !frontier.matches(forms) {
		args := op.invocation.Args()
		frontier.rebuild(forms, args, prefix.GenericEndOfOptions)
	}
	window := globalFlagRecognitionWindow(prefix.FlagsEnabled, prefix.route, dialect)
	return frontier.hasCandidate(op.input.analysisCursorArgument, argument, prefix.GenericEndOfOptions, window)
}

func hasResponseMarker(args []string) bool {
	const minimumEscapedArgumentLength = 2
	for _, argument := range args {
		if len(argument) < minimumEscapedArgumentLength {
			continue
		}
		escapedMarker := argument[0] == '\\' && argument[1] == '@'
		responseMarker := argument[0] == '@' || escapedMarker
		if responseMarker {
			return true
		}
	}
	return false
}

func (op *completionOperation) shortcutPendingFlag(ctx context.Context, prefix grammarPrefixResult) (grammarPrefixResult, bool) {
	if prefix.PendingFlagValue == nil {
		return prefix, true
	}
	cursor := op.input.analysisCursorArgument
	if cursor < 0 || cursor >= len(op.invocation.analysis.args) {
		return prefix, true
	}
	pending := *prefix.PendingFlagValue
	// Grammar consumes the fixed suffix with one representative value token.
	// Restore the real pending occurrence before the callback observes it.
	analysis := op.invocation.analysis
	input := ownedGrammarInput(analysis, len(analysis.args))
	binding := op.invocation.syntheticScannerBinding()
	input.substitute(cursor, "shortcut-completion-value", binding)
	continuation := analyzeGrammarArgumentsPrefix(ctx, op.invocation, input, grammarTokenIndex{}, standardGrammarDemands)
	if cursor >= len(continuation.Grammar.Ownership) {
		return continuation, false
	}
	if continuation.Grammar.failed() {
		return continuation, false
	}
	if len(continuation.Grammar.IncompleteNamespaces) != 0 {
		return continuation, false
	}
	owner := continuation.Grammar.Ownership[cursor]
	if owner.Role != tokenRoleFlagValue {
		return continuation, false
	}
	if owner.Flag != pending.Flag || owner.FlagSpelling != pending.Spelling {
		return continuation, false
	}
	if owner.Command != pending.Command || owner.Destination != pending.Destination {
		return continuation, false
	}
	if owner.Form != pending.Form || owner.Occurrence != pending.Occurrence {
		return continuation, false
	}
	continuation.PendingFlagValue = &pending
	return continuation, true
}

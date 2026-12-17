package cli

import (
	"cmp"
	"context"
	"errors"
	"slices"
)

// ReferenceVisibility selects which declarations participate in ordinary visible Reference
// relationships. Canonical records needed to close relationships may remain in the detached
// artifact even when omitted from visible relationships.
type ReferenceVisibility uint8

const (
	// ReferenceVisibilityPublic includes only declarations eligible for public visible relationships,
	// while still permitting hidden canonical closure records when required by an included
	// relationship.
	ReferenceVisibilityPublic ReferenceVisibility = iota
	// ReferenceVisibilityAll includes hidden and public declarations in ordinary visible
	// relationships, subject to release availability.
	ReferenceVisibilityAll
)

// ReferenceOrder selects the deterministic presentation order of commands in
// Reference.CommandOrder without changing semantic identity or topology.
type ReferenceOrder uint8

const (
	// ReferenceOrderDeclaration orders CommandOrder by semantic declaration order.
	ReferenceOrderDeclaration ReferenceOrder = iota
	// ReferenceOrderName traverses the command tree deterministically with sibling commands ordered
	// by name.
	ReferenceOrderName
)

// ReferenceOptions selects locale, release, visibility, and command ordering for a Reference
// projection. The zero value selects public visibility and declaration ordering; empty locale and
// release use the operation defaults. Invalid selections are rejected rather than silently
// normalized.
type ReferenceOptions struct {
	Locale     Locale
	Visibility ReferenceVisibility
	Order      ReferenceOrder
	Release    string
}

// DeclarationOrigin identifies which declaration layer established a projected declaration:
// application authoring, Commandment synthesis, or accepted provider materialization.
type DeclarationOrigin uint8

func (o DeclarationOrigin) valid() bool {
	return o == DeclarationOriginApplication || o == DeclarationOriginFrontend || o == DeclarationOriginProvider
}

const (
	// DeclarationOriginUnknown means the declaration origin is not authoritatively known.
	DeclarationOriginUnknown DeclarationOrigin = iota
	// DeclarationOriginApplication means the declaration originated in application authoring.
	DeclarationOriginApplication
	// DeclarationOriginFrontend means Commandment synthesized the declaration rather than
	// receiving it from application authoring or accepted provider output.
	DeclarationOriginFrontend
	// DeclarationOriginProvider means the declaration was committed from accepted provider output.
	DeclarationOriginProvider
)

// Reference is a detached, generation-ready static presentation of one Application for a
// selected locale and release. It does not execute providers, preserves the Schema
// identity/topology family, and may retain non-visible canonical records needed to close
// included relationships. The zero value is not a valid published snapshot.
type Reference struct {
	Locale           Locale
	EvaluatedRelease string

	Root         CommandID
	CommandOrder []CommandID
	Commands     map[CommandID]CommandReference

	CommandEntries   map[CommandEntryID]CommandEntryReference
	ActionEntries    map[ActionEntryID]ActionEntryReference
	CommandDefaults  map[CommandDefaultID]CommandDefaultReference
	CommandProviders map[CommandProviderID]CommandProviderReference

	Flags              map[FlagID]FlagReference
	FlagSpellings      map[FlagSpellingID]FlagSpellingReference
	ArgumentForms      map[ArgumentFormID]ArgumentFormReference
	ArgumentTerms      map[ArgumentTermID]ArgumentTermReference
	Values             map[ValueID]ValueReference
	Facts              map[ValueID]FactReference
	EnvironmentInputs  map[EnvironmentInputID]EnvironmentInputReference
	ValueDomains       []ValueDomainReference
	ValueDomainEntries map[ValueDomainEntryID]ValueDomainEntryReference

	SignalPolicies  map[SignalPolicyID]SignalPolicyReference
	SignalEndpoints map[SignalEndpointID]SignalEndpoint
}

// CommandShortcutDefaultReference describes one generated shortcut default in a Reference. A
// nonzero Destination selects the typed semantic Value branch; a nonempty Spelling selects the
// lexical Values branch.
type CommandShortcutDefaultReference struct {
	Destination ValueID
	Value       ValueDefault

	Spelling string
	Values   []ValueLiteral
}

// CommandEntryReference is the detached static presentation of a command entry, preserving its
// stable identity, declaration position, lifecycle, target relationship, and visibility state.
type CommandEntryReference struct {
	ID     CommandEntryID
	Parent CommandID
	Kind   CommandEntryKind
	Origin DeclarationOrigin

	DeclarationIndex int
	Profile          GrammarProfileID

	Name       string
	TargetPath []CommandID

	Description Description
	Examples    []Example

	Args       []string
	AppendArgs []string
	Defaults   []CommandShortcutDefaultReference

	Hidden    bool
	Available bool
	Visible   bool

	Release        ReleaseLifecycle
	LifecycleState LifecycleState
	Replacement    *DeclarationReplacement
}

// ActionEntryReference is the detached static presentation of an action entry, preserving its
// stable identity, invocation action, spelling/presentation, lifecycle, and visibility state.
type ActionEntryReference struct {
	ID     ActionEntryID
	Parent CommandID
	Kind   ActionEntryKind
	Action InvocationAction
	Origin DeclarationOrigin

	DeclarationIndex int

	Long    string
	Short   rune
	Literal string
	Name    string

	Placement FlagPlacement

	Description Description
	Hidden      bool
	Available   bool
	Visible     bool

	Release        ReleaseLifecycle
	LifecycleState LifecycleState
	Replacement    *DeclarationReplacement
}

// CommandDefaultReference describes one statically declared default-command relationship,
// including its parent, target, condition, profile, declaration position, and reachability.
type CommandDefaultReference struct {
	ID     CommandDefaultID
	Parent CommandID
	Target CommandID
	Origin DeclarationOrigin

	DeclarationIndex int
	Profile          GrammarProfileID

	Condition    *ConditionExpression
	Reachability Reachability
}

// CommandProviderReference describes one statically declared command provider and its value
// dependencies. Reference does not execute the provider or contain unmaterialized provider output.
type CommandProviderReference struct {
	Discovery bool

	ID     CommandProviderID
	Parent CommandID

	DeclarationIndex int
	Profile          GrammarProfileID

	Dependencies []ValueID
}

// CommandReference is the detached static presentation of one command. Its ID relationships use
// the same semantic command topology as Schema, while text and lifecycle visibility reflect the
// Reference locale/release projection.
type CommandReference struct {
	ID             CommandID
	CanonicalEntry CommandEntryID
	Parent         CommandID
	Children       []CommandID

	Origin DeclarationOrigin

	Name        string
	Path        []string
	Description Description
	Examples    []Example

	Hidden             bool
	Runnable           bool
	RequiresSubcommand bool
	LifecycleState     LifecycleState

	Dialect      *CommandDialect
	Profiles     *GrammarProfileSet
	Usage        []string
	ProfileUsage map[GrammarProfileID][]string
	Help         HelpSchema
	Access       ExecutionAccess

	Flags         []FlagID
	Facts         []ValueID
	ArgumentForms []ArgumentFormID
	Values        []ValueID

	Conditions         []ConditionSchema
	Rules              []RuleSchema
	Advisories         []AdvisoryReference
	NoticeSuppressions []NoticeSuppressionSchema
	SignalPolicies     []SignalPolicyID

	Completion CompletionDeclarationCapabilities

	CommandEntries   []CommandEntryID
	ActionEntries    []ActionEntryID
	CommandDefaults  []CommandDefaultID
	CommandProviders []CommandProviderID
}

// FlagReference is the detached static presentation of one flag, including exact spelling
// relationships, destination, lifecycle, visibility, completion, and sensitivity facts.
type FlagReference struct {
	ID      FlagID
	Command CommandID
	Origin  DeclarationOrigin
	Profile GrammarProfileID

	Destination ValueID
	Spellings   []FlagSpellingID

	ValueName   string
	Description string
	Type        ValueType

	Occurrences         CountRange
	ValuesPerOccurrence CountRange
	Placement           FlagPlacement

	Required       bool
	Hidden         bool
	Sensitive      bool
	LocaleSelector bool

	Completion CompletionDeclarationCapabilities
	Available  bool
	Visible    bool

	Release        ReleaseLifecycle
	LifecycleState LifecycleState
	Replacement    *DeclarationReplacement
}

// FlagSpellingReference is the exact detached spelling record for a flag. Spelling-local
// hidden/lifecycle/replacement facts remain distinct from the parent flag.
type FlagSpellingReference struct {
	ShadowInherited bool

	ID     FlagSpellingID
	Flag   FlagID
	Origin DeclarationOrigin

	Spelling FlagSpelling
	Hidden   bool

	Available bool
	Visible   bool

	Release        ReleaseLifecycle
	LifecycleState LifecycleState
	Replacement    *DeclarationReplacement
}

// ArgumentFormReference is the detached static presentation of one argument form and its ordered
// term relationship, lifecycle, visibility, and reachability.
type ArgumentFormReference struct {
	ID      ArgumentFormID
	Command CommandID
	Origin  DeclarationOrigin
	Profile GrammarProfileID

	Terms []ArgumentTermID

	Available bool
	Visible   bool

	Release        ReleaseLifecycle
	LifecycleState LifecycleState
	Replacement    *DeclarationReplacement
	Reachability   Reachability
}

// ArgumentTermReference is the detached static presentation of one argument term, including
// destination, grammar, sensitivity, completion, lifecycle, and visibility facts.
type ArgumentTermReference struct {
	Delegated         bool
	PreferSubcommands bool
	WrapperHelp       ValueID
	WrapperSpellings  []string

	ID     ArgumentTermID
	Form   ArgumentFormID
	Origin DeclarationOrigin

	Kind        ArgumentTermKind
	Destination ValueID

	Name    string
	Literal string

	Description string
	Type        ValueType
	Count       CountRange

	Optional        bool
	Greedy          bool
	Minimal         bool
	EndOfOptions    bool
	Hidden          bool
	Sensitive       bool
	SourceSensitive bool
	HyphenValues    HyphenValueMode

	TokenLanguage *TokenLanguageSyntax
	Completion    CompletionDeclarationCapabilities
	Available     bool
	Visible       bool

	Release        ReleaseLifecycle
	LifecycleState LifecycleState
	Replacement    *DeclarationReplacement
}

// ValueReference is the static Reference projection of a value declaration, preserving ValueSchema
// semantics while adding release/visibility availability for the selected projection.
type ValueReference struct {
	ValueSchema

	Available bool
	Visible   bool
}

// FactReference is the static Reference projection of a fact declaration and records whether it is
// available for the selected release.
type FactReference struct {
	FactSchema

	Available bool
}

// EnvironmentInputReference is the static Reference projection of a declared environment input and
// records whether it is available for the selected release.
type EnvironmentInputReference struct {
	EnvironmentInputSchema

	Available bool
}

// ValueDomainReference is one ordered static value-domain projection. Domains have no public
// domain ID; exact entries are related by ValueDomainEntryID.
type ValueDomainReference struct {
	Uses    []ValueDomainUse
	Entries []ValueDomainEntryID
}

// ValueDomainEntryReference is the exact detached static presentation of a value-domain entry,
// including canonical-alias identity, lifecycle, replacement, and visibility.
type ValueDomainEntryReference struct {
	ID     ValueDomainEntryID
	Kind   ValueDomainEntryKind
	Origin DeclarationOrigin

	Name      string
	Canonical ValueDomainEntryID

	Description Description
	Hidden      bool
	Available   bool
	Visible     bool

	Release        ReleaseLifecycle
	LifecycleState LifecycleState
	Replacement    *DeclarationReplacement
}

// SignalPolicyReference is the static Reference projection of a signal policy, preserving its
// policy identity and requirements while adding release/visibility availability.
type SignalPolicyReference struct {
	SignalPolicySchema

	Available bool
	Visible   bool
}

// structuralPresentationNeedsValues reports whether the selected presentation
// frontier contains a visibility condition. Availability is intentionally
// excluded: grammar owns its earlier scheduling and may use only phase-legal
// early inputs/Facts.
func structuralPresentationNeedsValues(model *model, grammar grammarResult) bool {
	selected := make(map[CommandID]struct{}, len(grammar.Selection.Path))
	for _, command := range grammar.Selection.Path {
		selected[command] = struct{}{}
	}
	for _, record := range model.ConditionPolicies() {
		if record.effect != ConditionEffectVisibility {
			continue
		}
		if !structuralConditionActive(model, selected, record.target) {
			continue
		}
		owner := structuralConditionOwner(model, record.target)
		if grammarProfileApplies(grammar.SelectedProfiles, owner, record.profile) {
			return true
		}
	}
	return false
}

// structuralSuppression is an invocation-local presentation result, not a
// new semantic authority. It is obtained once from the condition ledger and
// can be applied to either a public Reference or direct Completion candidates.
type structuralSuppression struct {
	target conditionTarget
	effect ConditionEffect
}

// applyStructuralConditionsReference applies one settled condition observation
// to the detached Reference. The condition ledger owns callback demand.
func applyStructuralConditionsReference(ctx context.Context, reference *Reference, model *model, grammar grammarResult, invocation *invocation) (bool, error) {
	if reference == nil || invocation == nil {
		return false, nil
	}
	blocked, complete, err := observeStructuralSuppressions(ctx, model, grammar, invocation)
	for _, item := range blocked {
		applyStructuralReferenceTargetState(reference, item.target, item.effect)
	}
	return complete, err
}

func observeStructuralSuppressions(ctx context.Context, model *model, grammar grammarResult, invocation *invocation) ([]structuralSuppression, bool, error) {
	selected := make(map[CommandID]struct{}, len(grammar.Selection.Path))
	for _, command := range grammar.Selection.Path {
		selected[command] = struct{}{}
	}
	availability := make(map[conditionTarget]conditionOutcome, len(grammar.Conditions))
	for _, observation := range grammar.Conditions {
		if observation.Effect == ConditionEffectAvailability {
			availability[observation.Target] = observation.Outcome
		}
	}
	complete := true
	var blocked []structuralSuppression
	var failures []error
	for _, record := range model.ConditionPolicies() {
		if !structuralConditionActive(model, selected, record.target) {
			continue
		}
		owner := structuralConditionOwner(model, record.target)
		if !grammarProfileApplies(grammar.SelectedProfiles, owner, record.profile) {
			continue
		}
		var materialization grammarConditionMaterialization
		switch record.effect {
		case ConditionEffectAvailability:
			if observed, ok := availability[record.target]; ok {
				materialization.Outcome = observed
			} else {
				demand := grammarConditionDemand{
					Policy:  record,
					Grammar: grammar,
				}
				materialization = invocation.analysis.evaluateGrammarCondition(ctx, invocation, demand)
			}
		case ConditionEffectVisibility:
			demand := grammarConditionDemand{
				Policy:  record,
				Grammar: grammar,
			}
			materialization = invocation.analysis.evaluateGrammarCondition(ctx, invocation, demand)
		default:
			complete = false
			continue
		}
		if materialization.Err != nil {
			failures = append(failures, materialization.Err)
		}
		switch materialization.Outcome {
		case conditionOutcomeSatisfied:
		case conditionOutcomeUnsatisfied:
			suppression := structuralSuppression{
				target: record.target,
				effect: record.effect,
			}
			blocked = append(blocked, suppression)
		default:
			// Completion must not advertise an unresolved declaration. Preserve
			// blocked/failed status through partiality and the causal error.
			suppression := structuralSuppression{
				target: record.target,
				effect: record.effect,
			}
			blocked = append(blocked, suppression)
			complete = false
		}
	}
	return blocked, complete, joinOrdered(failures...)
}

func applyStructuralReferenceTargetState(reference *Reference, target conditionTarget, effect ConditionEffect) {
	apply := func(available, visible *bool) {
		switch effect {
		case ConditionEffectAvailability:
			*available = false
			*visible = false
		case ConditionEffectVisibility:
			*visible = false
		default:
			return
		}
	}
	switch target.Kind() {
	case conditionTargetCommand:
		id := target.Command()
		if _, ok := reference.Commands[id]; !ok {
			return
		}
		// CommandReference does not carry explicit Available/Visible booleans;
		// its ordinary public membership is represented by its entries. Disable
		// all lexical entries targeting the command at this projection boundary.
		for entryID, entry := range reference.CommandEntries {
			if len(entry.TargetPath) == 0 || entry.TargetPath[len(entry.TargetPath)-1] != id {
				continue
			}
			if effect == ConditionEffectAvailability {
				entry.Available = false
			}
			entry.Visible = false
			reference.CommandEntries[entryID] = entry
		}
	case conditionTargetFlag:
		id := target.Flag()
		flag, ok := reference.Flags[id]
		if !ok {
			return
		}
		apply(&flag.Available, &flag.Visible)
		reference.Flags[id] = flag
		for _, spellingID := range flag.Spellings {
			spelling, ok := reference.FlagSpellings[spellingID]
			if !ok {
				continue
			}
			if effect == ConditionEffectAvailability {
				spelling.Available = false
			}
			spelling.Visible = false
			reference.FlagSpellings[spellingID] = spelling
		}
	case conditionTargetArgumentForm:
		id := target.ArgumentForm()
		form, ok := reference.ArgumentForms[id]
		if !ok {
			return
		}
		apply(&form.Available, &form.Visible)
		reference.ArgumentForms[id] = form
	case conditionTargetArgumentTerm:
		id := target.ArgumentTerm()
		term, ok := reference.ArgumentTerms[id]
		if !ok {
			return
		}
		apply(&term.Available, &term.Visible)
		reference.ArgumentTerms[id] = term
	case conditionTargetUnknown:
	}
}

func (p *projectionSource) canonicalPath(ancestor, target CommandID) (commandPath, error) {
	if p == nil {
		return commandPath{}, errInvalidModelTopology
	}
	lookupCanonical := func(parent, target CommandID) (commandEntryGrammar, bool) {
		entryID, ok := p.canonicalEntries[target]
		if !ok {
			return commandEntryGrammar{}, false
		}
		entry, ok := p.entryGrammar[entryID]
		if !ok || entry.kind != CommandEntryCanonical || entry.parent != parent || entry.target != target {
			return commandEntryGrammar{}, false
		}
		return entry, true
	}
	return walkCommandPath(ancestor, target, p.command, lookupCanonical, p.commandEntry)
}

var errInvalidStaticProjectionInput = errors.New("cli: invalid reference options")

func (op *invocation) referenceProjection(options ReferenceOptions) (referenceProjection, error) {
	m := op.analysis.model
	records, grammar, available := m.schemaSnapshot()
	if !available {
		return referenceProjection{}, errInvalidModelTopology
	}
	analysis := analyzeRecordReachability(records, grammar)
	valid := m.Valid()
	application := m.Application()
	source, err := prepareProjectionSource(valid, application, records, grammar, analysis)
	if err != nil {
		return referenceProjection{}, err
	}
	state, err := prepareReferenceProjection(options, source, op.LocalizationForCommand, op.LocalizationForCommandEntry)
	if err != nil {
		return referenceProjection{}, err
	}
	return state, nil
}

func (op *invocation) reference(options ReferenceOptions) (Reference, error) {
	if op == nil {
		return Reference{}, errInvalidStaticProjectionInput
	}
	state, err := op.referenceProjection(options)
	if err != nil {
		return Reference{}, err
	}
	return state.project()
}

func (p program) reference(options ReferenceOptions) (Reference, error) {
	source, err := p.projectionSource()
	if err != nil {
		return Reference{}, err
	}

	state, err := prepareReferenceProjection(options, source, nil, nil)
	if err != nil {
		return Reference{}, err
	}

	return state.project()
}

type commandVisibility struct {
	policy ReferenceVisibility
	known  map[CommandID]bool
}

type referenceProjection struct {
	ordering                  ReferenceOrder
	source                    *projectionSource
	scheme                    ReleaseScheme
	release                   string
	locale                    string
	providerLocalization      func(CommandID) localizationSnapshot
	providerEntryLocalization func(CommandEntryID) localizationSnapshot
	applicationLocalization   localizationSnapshot

	commands         commandVisibility
	records          commandVisibility
	includeHelp      bool
	result           Reference
	commandAvailable map[CommandID]bool
}

func (p *referenceProjection) commandIsAvailable(id CommandID) bool {
	if available, ok := p.commandAvailable[id]; ok {
		return available
	}
	record, ok := p.source.command(id)
	if !ok {
		p.commandAvailable[id] = false
		return false
	}
	if id != p.source.root {
		entry, ok := p.source.commandEntry(p.source.canonicalEntries[id])
		state, err := referenceLifecycleState(p.scheme, entry.lifecycle, p.release)
		if !ok {
			p.commandAvailable[id] = false
			return false
		}
		if err != nil {
			p.commandAvailable[id] = false
			return false
		}
		if !referenceAvailable(state) {
			p.commandAvailable[id] = false
			return false
		}
	}
	parent, hasParent := record.Parent()
	if hasParent {
		if !p.commandIsAvailable(parent) {
			p.commandAvailable[id] = false
			return false
		}
	}
	p.commandAvailable[id] = true
	return true
}

func (p *referenceProjection) visibleCommand(id CommandID) bool {
	return p.visible(id, &p.commands)
}

func (p *referenceProjection) recordCommandVisible(id CommandID) bool {
	if p.records.policy == p.commands.policy {
		return p.visibleCommand(id)
	}
	return p.visible(id, &p.records)
}

func (p *referenceProjection) visible(id CommandID, visibility *commandVisibility) bool {
	if visible, ok := visibility.known[id]; ok {
		return visible
	}
	record, ok := p.source.command(id)
	if !ok {
		visibility.known[id] = false
		return false
	}
	if !p.commandIsAvailable(id) {
		visibility.known[id] = false
		return false
	}
	if visibility.policy == ReferenceVisibilityPublic && record.presentation.hidden {
		visibility.known[id] = false
		return false
	}
	parent, hasParent := record.Parent()
	if hasParent && !p.visible(parent, visibility) {
		visibility.known[id] = false
		return false
	}
	visibility.known[id] = true
	return true
}

func (p *referenceProjection) actionEntryVisible(id ActionEntryID) bool {
	record, ok := p.source.actionEntry(id)
	if !ok {
		return false
	}
	state, err := referenceLifecycleState(p.scheme, record.lifecycle, p.release)
	return err == nil && referenceAvailable(state) &&
		(p.commands.policy == ReferenceVisibilityAll || !record.presentation.hidden)
}

func (p *referenceProjection) flagVisible(id FlagID) bool {
	record, ok := p.source.flag(id)
	if !ok {
		return false
	}
	state, err := referenceLifecycleState(p.scheme, record.lifecycle, p.release)
	return err == nil && referenceAvailable(state) &&
		(p.commands.policy == ReferenceVisibilityAll || !record.presentation.hidden)
}

func (p *referenceProjection) flagSpellingVisible(id FlagSpellingID) bool {
	record, ok := p.source.flagSpelling(id)
	if !ok {
		return false
	}
	state, err := referenceLifecycleState(p.scheme, record.lifecycle, p.release)
	if err != nil || !referenceAvailable(state) {
		return false
	}
	flag, ok := p.source.flag(record.flag)
	return ok && (p.commands.policy == ReferenceVisibilityAll || (!flag.presentation.hidden && !record.hidden))
}

func (p *referenceProjection) formVisible(id ArgumentFormID) bool {
	record, ok := p.source.argumentForm(id)
	if !ok {
		return false
	}
	state, err := referenceLifecycleState(p.scheme, record.lifecycle, p.release)
	return err == nil && referenceAvailable(state)
}

func (p *referenceProjection) argumentTermVisible(id ArgumentTermID) bool {
	record, ok := p.source.argumentTerm(id)
	if !ok {
		return false
	}
	state, err := referenceLifecycleState(p.scheme, record.lifecycle, p.release)
	return err == nil && referenceAvailable(state) &&
		(p.commands.policy == ReferenceVisibilityAll || !record.presentation.hidden)
}

func validateReferenceOptions(options ReferenceOptions) error {
	if options.Visibility != ReferenceVisibilityPublic && options.Visibility != ReferenceVisibilityAll {
		return errInvalidStaticProjectionInput
	}
	if options.Order != ReferenceOrderDeclaration && options.Order != ReferenceOrderName {
		return errInvalidStaticProjectionInput
	}
	return nil
}

func selectReferenceRelease(scheme ReleaseScheme, requested string) (string, error) {
	release := requested
	valid := scheme.valid()
	if release == "" && valid {
		release = scheme.state.current
	}
	if release != "" {
		if !valid {
			return "", errInvalidStaticProjectionInput
		}
		if _, err := scheme.state.resolveOrder(release); err != nil {
			return "", errInvalidStaticProjectionInput
		}
	}
	return release, nil
}

func selectReferenceLocale(options ReferenceOptions, localization localizationSnapshot) (string, error) {
	locale, err := selectEffectiveLocale(string(options.Locale), "", localization.source)
	if err != nil {
		return "", errInvalidStaticProjectionInput
	}
	return locale, nil
}

func prepareReferenceProjectionResult(locale, release string, source *projectionSource) Reference {
	records := source.records
	result := Reference{
		Locale:             Locale(locale),
		EvaluatedRelease:   release,
		Root:               source.root,
		Commands:           make(map[CommandID]CommandReference, len(records.commands)),
		CommandEntries:     make(map[CommandEntryID]CommandEntryReference, len(records.commandEntries)),
		ActionEntries:      make(map[ActionEntryID]ActionEntryReference, len(records.actionEntries)),
		CommandDefaults:    make(map[CommandDefaultID]CommandDefaultReference, len(records.defaults)),
		CommandProviders:   make(map[CommandProviderID]CommandProviderReference, len(records.providers)),
		Flags:              make(map[FlagID]FlagReference, len(records.flags)),
		FlagSpellings:      make(map[FlagSpellingID]FlagSpellingReference, len(records.flagSpellings)),
		ArgumentForms:      make(map[ArgumentFormID]ArgumentFormReference, len(records.argumentForms)),
		ArgumentTerms:      make(map[ArgumentTermID]ArgumentTermReference, len(records.argumentTerms)),
		Values:             make(map[ValueID]ValueReference, len(records.destinations)),
		Facts:              make(map[ValueID]FactReference),
		EnvironmentInputs:  make(map[EnvironmentInputID]EnvironmentInputReference, len(records.environmentInputs)),
		ValueDomains:       make([]ValueDomainReference, len(records.valueDomains)),
		ValueDomainEntries: make(map[ValueDomainEntryID]ValueDomainEntryReference, len(records.domainEntries)),
		SignalPolicies:     make(map[SignalPolicyID]SignalPolicyReference, len(records.signalPolicies)),
		SignalEndpoints:    make(map[SignalEndpointID]SignalEndpoint, len(records.signalEndpoints)),
	}
	return result
}

func prepareReferenceProjection(options ReferenceOptions, source *projectionSource, providerLocalization func(CommandID) localizationSnapshot, providerEntryLocalization func(CommandEntryID) localizationSnapshot) (referenceProjection, error) {
	if err := validateReferenceOptions(options); err != nil {
		return referenceProjection{}, err
	}
	application := source.application
	scheme := application.release
	release, err := selectReferenceRelease(scheme, options.Release)
	if err != nil {
		return referenceProjection{}, err
	}
	localization := application.localization
	locale, err := selectReferenceLocale(options, localization)
	if err != nil {
		return referenceProjection{}, err
	}
	commands := commandVisibility{
		policy: options.Visibility,
		known:  make(map[CommandID]bool, len(source.records.commands)),
	}
	state := referenceProjection{
		commands:                  commands,
		records:                   commands,
		ordering:                  options.Order,
		includeHelp:               true,
		source:                    source,
		scheme:                    scheme,
		release:                   release,
		locale:                    locale,
		providerLocalization:      providerLocalization,
		providerEntryLocalization: providerEntryLocalization,
		applicationLocalization:   localization,
		commandAvailable:          make(map[CommandID]bool, len(source.records.commands)),
	}
	return state, nil
}

func (p *referenceProjection) project() (Reference, error) {
	p.result = prepareReferenceProjectionResult(p.locale, p.release, p.source)
	for _, id := range p.source.commandOrder {
		command, err := p.command(id)
		if err != nil {
			return Reference{}, err
		}
		p.result.Commands[id] = command
	}
	for _, id := range p.source.commandOrder {
		p.commandIsAvailable(id)
		p.visibleCommand(id)
	}
	for id, command := range p.result.Commands {
		p.result.Commands[id] = p.link(command)
	}
	p.result.CommandOrder = p.order()
	if err := p.declarations(); err != nil {
		return Reference{}, err
	}
	if err := p.values(); err != nil {
		return Reference{}, err
	}
	if err := p.signals(); err != nil {
		return Reference{}, err
	}
	return p.result, nil
}

func (p *referenceProjection) commandLocale(command CommandID) localizationSnapshot {
	if p.providerLocalization != nil {
		if localization := p.providerLocalization(command); localization.enabled {
			return localization
		}
	}
	return p.applicationLocalization
}

func (p *referenceProjection) entryLocale(entry CommandEntryID, parent CommandID) localizationSnapshot {
	if p.providerEntryLocalization != nil {
		if localization := p.providerEntryLocalization(entry); localization.enabled {
			return localization
		}
	}
	return p.commandLocale(parent)
}

func (p *referenceProjection) help(commandID CommandID) HelpSchema {
	localization := p.commandLocale(commandID)
	help := p.source.projectHelp(commandID)
	out := HelpSchema{}
	for _, group := range help.CommandGroups {
		projected := group
		projected.Title = referenceText(localization, p.locale, group.Title)
		projected.Entries = nil
		for _, entry := range group.Entries {
			var keep bool
			switch entry.Kind {
			case HelpCommandGroupEntryCommandEntry:
				if record, ok := p.source.commandEntry(entry.CommandEntry); ok {
					keep = p.visibleCommand(record.parent) && p.commandEntryVisible(entry.CommandEntry)
				}
			case HelpCommandGroupEntryCommandProvider:
				_, keep = p.source.providers[entry.Provider]
			case HelpCommandGroupEntryUnknown:
			}
			if keep {
				projected.Entries = append(projected.Entries, entry)
			}
		}
		out.CommandGroups = append(out.CommandGroups, projected)
	}
	for _, group := range help.FlagGroups {
		projected := group
		projected.Title = referenceText(localization, p.locale, group.Title)
		keepFlag := func(id FlagID) bool {
			flag, ok := p.source.flag(id)
			return ok && p.visibleCommand(flag.command) && p.flagVisible(id)
		}
		projected.Flags = filterRetained(group.Flags, keepFlag)
		out.FlagGroups = append(out.FlagGroups, projected)
	}
	return out
}

func (p *referenceProjection) order() []CommandID {
	if p.source.root == 0 || !p.visibleCommand(p.source.root) {
		return nil
	}
	if p.ordering == ReferenceOrderDeclaration {
		out := make([]CommandID, 0, len(p.source.commandOrder))
		for _, id := range p.source.commandOrder {
			if p.visibleCommand(id) {
				out = append(out, id)
			}
		}
		return out
	}
	name := func(id CommandID) string {
		if id == p.source.root {
			return p.source.application.name
		}
		entryID, ok := p.source.canonicalEntries[id]
		if !ok {
			return ""
		}
		return p.source.entryGrammar[entryID].name
	}
	out := make([]CommandID, 0, len(p.source.commandOrder))
	var visit func(CommandID)
	visit = func(id CommandID) {
		if !p.visibleCommand(id) {
			return
		}
		out = append(out, id)
		children := append([]CommandID(nil), p.source.childrenByCommand[id]...)
		compareChildren := func(left, right CommandID) int {
			leftName := name(left)
			rightName := name(right)
			return cmp.Compare(leftName, rightName)
		}
		slices.SortStableFunc(children, compareChildren)
		for _, child := range children {
			visit(child)
		}
	}
	visit(p.source.root)
	return out
}

func (p *referenceProjection) commandEntryVisible(id CommandEntryID) bool {
	record, ok := p.source.commandEntry(id)
	if !ok {
		return false
	}
	entry, ok := p.source.entryGrammar[id]
	if !ok {
		return false
	}
	state, err := p.commandEntry(record, entry, p.commands.policy)
	return err == nil && state.visible
}

func (p *projectionSource) referenceCommandPolicies(commandID CommandID) ([]ConditionSchema, []RuleSchema, []AdvisorySchema, []NoticeSuppressionSchema, error) {
	conditions := make([]ConditionSchema, 0, len(p.conditionPoliciesByCommand[commandID]))
	for _, position := range p.conditionPoliciesByCommand[commandID] {
		record := p.records.conditionPolicies[position]
		identity, owner, err := p.projectConditionTarget(record.target)
		if err != nil {
			return nil, nil, nil, nil, errInvalidModelTopology
		}
		if owner != commandID {
			return nil, nil, nil, nil, errInvalidModelTopology
		}
		expression, err := p.projectConditionExpression(record.condition)
		if err != nil {
			return nil, nil, nil, nil, err
		}
		effect, ok := projectConditionEffect(record.effect)
		if !ok {
			return nil, nil, nil, nil, errInvalidModelTopology
		}
		reachability := p.analysis.Condition(record.target, record.effect, record.position)
		condition := ConditionSchema{
			Target:       identity,
			Effect:       effect,
			Expression:   expression,
			Reachability: reachability,
			Profile:      record.profile,
		}
		conditions = append(conditions, condition)
	}

	rules := make([]RuleSchema, 0, len(p.rulesByCommand[commandID]))
	for _, id := range p.rulesByCommand[commandID] {
		position, ok := p.rules[id]
		if !ok {
			return nil, nil, nil, nil, errInvalidModelTopology
		}
		projected, err := p.projectRule(p.records.rules[position])
		if err != nil {
			return nil, nil, nil, nil, err
		}
		rules = append(rules, projected)
	}

	advisories := make([]AdvisorySchema, 0, len(p.advisoriesByCommand[commandID]))
	for _, id := range p.advisoriesByCommand[commandID] {
		position, ok := p.advisories[id]
		if !ok {
			return nil, nil, nil, nil, errInvalidModelTopology
		}
		projected, err := p.projectAdvisory(p.records.advisories[position])
		if err != nil {
			return nil, nil, nil, nil, err
		}
		advisories = append(advisories, projected)
	}

	suppressions := make([]NoticeSuppressionSchema, 0, len(p.noticeSuppressionsByCommand[commandID]))
	for _, position := range p.noticeSuppressionsByCommand[commandID] {
		record := p.records.noticeSuppressions[position]
		expression, err := p.projectConditionExpression(record.condition)
		if err != nil {
			return nil, nil, nil, nil, err
		}
		match, ok := projectNoticeMatch(record.match)
		if !ok {
			return nil, nil, nil, nil, errInvalidModelTopology
		}
		reachability := p.analysis.NoticeSuppression(record.command, record.position)
		suppression := NoticeSuppressionSchema{
			Command:          record.command,
			Origin:           DeclarationOriginApplication,
			DeclarationIndex: int(record.position),
			Profile:          record.profile,
			Match:            match,
			Condition:        expression,
			Reachability:     reachability,
		}
		suppressions = append(suppressions, suppression)
	}
	return conditions, rules, advisories, suppressions, nil
}

func (p *referenceProjection) command(id CommandID) (CommandReference, error) {
	var facts, values []ValueID
	for _, destinationID := range p.source.destinationsByCommand[id] {
		destination, ok := p.source.destination(destinationID)
		if !ok {
			return CommandReference{}, errInvalidModelTopology
		}
		definition, ok := destination.Definition()
		if !ok {
			return CommandReference{}, errInvalidModelTopology
		}
		switch definition.Kind() {
		case destinationKindFactRequired, destinationKindFactResolved:
			facts = append(facts, destination.meta.id)
		default:
			values = append(values, destination.meta.id)
		}
	}

	record, _ := p.source.command(id)
	path, err := p.source.commandPath(id)
	if err != nil {
		return CommandReference{}, err
	}
	name := p.source.application.name
	var canonicalEntry CommandEntryID
	state := LifecycleStateCurrent
	if id != p.source.root {
		entryID, ok := p.source.canonicalEntries[id]
		if !ok {
			return CommandReference{}, errInvalidModelTopology
		}
		entry, _ := p.source.commandEntry(entryID)
		canonicalEntry = entryID
		name = p.source.entryGrammar[entryID].name
		state, err = referenceLifecycleState(p.scheme, entry.lifecycle, p.release)
		if err != nil {
			return CommandReference{}, errInvalidStaticProjectionInput
		}
	}

	dialect, ok := p.source.grammar.Dialect(id)
	if !ok {
		return CommandReference{}, errInvalidModelTopology
	}
	publicDialect, err := dialect.project()
	if err != nil {
		return CommandReference{}, err
	}
	profiles, hasProfiles, err := p.source.projectGrammarProfileSet(id)
	if err != nil {
		return CommandReference{}, err
	}
	var profileSet *GrammarProfileSet
	if hasProfiles {
		profileSet = &profiles
	}

	conditions, rules, advisories, suppressions, err := p.source.referenceCommandPolicies(id)
	if err != nil {
		return CommandReference{}, err
	}
	presentation := record.presentation
	localization := p.commandLocale(id)
	origin := p.source.declarationOrigin(id)
	description := referenceDescription(localization, p.locale, presentation.description)
	examples := presentation.examples
	localizedExamples := referenceExamples(localization, p.locale, examples)
	runnable := record.execution.Runnable()
	access := record.access.project()
	localizedAdvisories := referenceAdvisories(localization, p.locale, advisories)
	defaults := slices.Clone(p.source.defaultsByParent[id])
	providers := slices.Clone(p.source.providersByParent[id])
	command := CommandReference{
		ID:                 id,
		CanonicalEntry:     canonicalEntry,
		Parent:             record.parent,
		Origin:             origin,
		Name:               name,
		Path:               path,
		Description:        description,
		Examples:           localizedExamples,
		Hidden:             presentation.hidden,
		Runnable:           runnable,
		RequiresSubcommand: record.requireSubcommand,
		Access:             access,
		LifecycleState:     state,
		Dialect:            &publicDialect,
		Profiles:           profileSet,
		Facts:              facts,
		Values:             values,
		Conditions:         conditions,
		Rules:              rules,
		Advisories:         localizedAdvisories,
		NoticeSuppressions: suppressions,
		CommandDefaults:    defaults,
		CommandProviders:   providers,
	}
	return command, nil
}

func (p *referenceProjection) link(command CommandReference) CommandReference {
	id := command.ID
	var flags []FlagID
	for _, flagID := range p.source.flagsByCommand[id] {
		if p.flagVisible(flagID) && p.visibleCommand(id) {
			flags = append(flags, flagID)
		}
	}
	var entries []CommandEntryID
	for _, entryID := range p.source.entriesByParent[id] {
		if p.commandEntryVisible(entryID) && p.visibleCommand(id) {
			entries = append(entries, entryID)
		}
	}
	for _, child := range p.source.childrenByCommand[id] {
		if p.visibleCommand(child) {
			command.Children = append(command.Children, child)
		}
	}
	command.Flags = flags
	for _, formID := range p.source.formsByCommand[id] {
		if p.formVisible(formID) && p.visibleCommand(id) {
			command.ArgumentForms = append(command.ArgumentForms, formID)
		}
	}
	command.SignalPolicies = slices.Clone(p.source.signalPoliciesByCommand[id])
	command.CommandEntries = entries
	for _, entryID := range p.source.actionEntriesByParent[id] {
		if p.actionEntryVisible(entryID) && p.visibleCommand(id) {
			command.ActionEntries = append(command.ActionEntries, entryID)
		}
	}
	keepDefault := func(defaultID CommandDefaultID) bool {
		position, ok := p.source.defaults[defaultID]
		return ok && p.visibleCommand(p.source.records.defaults[position].target)
	}
	command.CommandDefaults = filterRetained(command.CommandDefaults, keepDefault)
	if p.includeHelp {
		command.Help = p.help(id)
	}
	return command
}

func (p *referenceProjection) commandPath(command CommandID, visibility ReferenceVisibility) (commandPathProjection, error) {
	path, err := p.source.canonicalPath(p.source.root, command)
	if err != nil {
		return commandPathProjection{}, err
	}
	return path.projectionState(p.scheme, visibility), nil
}

func (p *referenceProjection) commandEntry(record commandEntryRecord, entry commandEntryGrammar, visibility ReferenceVisibility) (commandEntryProjection, error) {
	if entry.parent != record.parent {
		return commandEntryProjection{}, errInvalidModelTopology
	}
	parent, err := p.commandPath(record.parent, visibility)
	if err != nil {
		return commandEntryProjection{}, err
	}
	var target *commandPathProjection
	if entry.kind == CommandEntryAlias || entry.kind == CommandEntryShortcut {
		projected, err := p.commandPath(entry.target, visibility)
		if err != nil {
			return commandEntryProjection{}, err
		}
		target = &projected
	}
	return projectCommandEntryState(p.scheme, p.release, visibility, record, parent, target)
}

func (p *referenceProjection) declarations() error {
	for _, record := range p.source.records.commandEntries {
		item, err := p.entry(record)
		if err != nil {
			return err
		}
		p.result.CommandEntries[record.meta.id] = item
	}

	for _, record := range p.source.records.actionEntries {
		item, err := p.action(record)
		if err != nil {
			return err
		}
		p.result.ActionEntries[record.meta.id] = item
	}

	for _, record := range p.source.records.defaults {
		item, err := p.defaultEntry(record)
		if err != nil {
			return err
		}
		p.result.CommandDefaults[record.meta.id] = item
	}
	for _, record := range p.source.records.providers {
		p.result.CommandProviders[record.meta.id] = projectProviderReference(record)
	}

	for _, record := range p.source.records.flags {
		item, err := p.flag(record)
		if err != nil {
			return err
		}
		p.result.Flags[record.meta.id] = item
	}

	for _, record := range p.source.records.flagSpellings {
		item, err := p.spelling(record)
		if err != nil {
			return err
		}
		p.result.FlagSpellings[record.meta.id] = item
	}

	for _, record := range p.source.records.argumentForms {
		item, err := p.form(record)
		if err != nil {
			return err
		}
		p.result.ArgumentForms[record.meta.id] = item
	}

	for _, record := range p.source.records.argumentTerms {
		item, err := p.term(record)
		if err != nil {
			return err
		}
		p.result.ArgumentTerms[record.meta.id] = item
	}
	return nil
}

// Value, environment and domain catalogs share destination membership
// topology and are projected before independent signal policy/endpoints.
func (p *referenceProjection) values() error {
	for _, record := range p.source.records.destinations {
		value, fact, isFact, err := p.destination(record)
		if err != nil {
			return err
		}
		if isFact {
			p.result.Facts[record.meta.id] = fact
		}
		p.result.Values[record.meta.id] = value
	}

	for _, record := range p.source.records.environmentInputs {
		item, err := p.environment(record)
		if err != nil {
			return err
		}
		p.result.EnvironmentInputs[record.meta.id] = item
	}

	domains, entries, err := p.domainCatalog()
	if err != nil {
		return err
	}
	p.result.ValueDomains = domains
	p.result.ValueDomainEntries = entries
	return nil
}

func (p *referenceProjection) domainCatalog() ([]ValueDomainReference, map[ValueDomainEntryID]ValueDomainEntryReference, error) {
	domains := make([]ValueDomainReference, len(p.source.records.valueDomains))
	entries := make(map[ValueDomainEntryID]ValueDomainEntryReference, len(p.source.records.domainEntries))
	domainEntryOwners := domainEntryPresentationOwners(p.source.records.valueDomains)
	for i, record := range p.source.records.valueDomains {
		for _, use := range record.uses {
			domains[i].Uses = append(domains[i].Uses, ValueDomainUse{
				Destination: use.destination,
				Kind:        use.kind,
			})
		}
	}
	for _, record := range p.source.records.domainEntries {
		entry, err := p.domainEntry(record, domainEntryOwners)
		if err != nil {
			return nil, nil, err
		}
		entries[entry.ID] = entry
	}
	for i, record := range p.source.records.valueDomains {
		for _, entryID := range record.entries() {
			if entry, ok := entries[entryID]; ok && entry.Available &&
				(p.commands.policy == ReferenceVisibilityAll || !entry.Hidden) {
				domains[i].Entries = append(domains[i].Entries, entryID)
			}
		}
	}

	return domains, entries, nil
}

func (p *referenceProjection) domainEntry(record domainEntryRecord, domainEntryOwners map[ValueDomainEntryID]domainPresentation) (ValueDomainEntryReference, error) {
	id := record.meta.id
	state, err := referenceLifecycleState(p.scheme, record.lifecycle, p.release)
	if err != nil {
		return ValueDomainEntryReference{}, errInvalidStaticProjectionInput
	}
	replacement, present, err := p.source.domainEntryReplacement(record)
	if err != nil {
		return ValueDomainEntryReference{}, err
	}
	if !present {
		replacement = nil
	}
	presentation := domainEntryOwners[id]
	localization := presentation.localizationOr(p.applicationLocalization)
	origin := presentation.originOr(DeclarationOriginApplication)
	available := referenceAvailable(state)
	short := record.Description()
	description := Description{
		Short: short,
	}
	localizedDescription := referenceDescription(localization, p.locale, description)
	visible := available && (p.records.policy == ReferenceVisibilityAll || !record.hidden)
	release := localizedReleaseLifecycle(localization, Locale(p.locale), record.lifecycle)
	kind := record.Kind()
	canonical := record.Canonical()
	entryKind := valueDomainEntryKind(kind)
	entry := ValueDomainEntryReference{
		ID:             id,
		Kind:           entryKind,
		Origin:         origin,
		Name:           record.name,
		Canonical:      canonical,
		Description:    localizedDescription,
		Hidden:         record.hidden,
		Available:      available,
		Visible:        visible,
		Release:        release,
		LifecycleState: state,
		Replacement:    replacement,
	}
	return entry, nil
}

// Signal policy and endpoint references have their own accepted ownership and
// never inherit a value-domain catalog stage merely because both are static.
func (p *referenceProjection) signals() error {
	for _, record := range p.source.records.signalPolicies {
		item, err := p.policy(record)
		if err != nil {
			return err
		}
		p.result.SignalPolicies[record.meta.id] = item
	}
	for _, record := range p.source.records.signalEndpoints {
		p.result.SignalEndpoints[record.meta.id] = p.endpoint(record)
	}
	return nil
}

func referenceShortcutDefaults(source []CommandShortcutDefaultSchema) []CommandShortcutDefaultReference {
	out := make([]CommandShortcutDefaultReference, len(source))
	for i, item := range source {
		defaultValue := cloneValueDefault(item.Value)
		out[i] = CommandShortcutDefaultReference{
			Destination: item.Destination,
			Value:       defaultValue,
			Spelling:    item.Spelling,
			Values:      append([]ValueLiteral(nil), item.Values...),
		}
	}
	return out
}

func referenceAdvisories(localization localizationSnapshot, locale string, source []AdvisorySchema) []AdvisoryReference {
	out := make([]AdvisoryReference, len(source))
	for i, item := range source {
		message := referenceText(localization, locale, item.Message)
		reason := referenceText(localization, locale, item.Reason)
		hint := referenceText(localization, locale, item.Hint)
		out[i] = AdvisoryReference{
			Code:             item.Code,
			Severity:         item.Severity,
			Message:          message,
			Reason:           reason,
			Hint:             hint,
			Command:          item.Command,
			Origin:           item.Origin,
			DeclarationIndex: item.DeclarationIndex,
			Profile:          item.Profile,
			Kind:             item.Kind,
			Activation:       item.Activation,
			Reachability:     item.Reachability,
			Subjects:         append([]ValueID(nil), item.Subjects...),
			MessageArguments: append([]AdvisoryMessageArgument(nil), item.MessageArguments...),
			Dependencies:     append([]ValueID(nil), item.Dependencies...),
		}
	}
	return out
}

func referenceLifecycleState(scheme ReleaseScheme, lifecycle ReleaseLifecycle, release string) (LifecycleState, error) {
	state, err := evaluateLifecycle(scheme, lifecycle, release)
	if err != nil {
		return LifecycleStateUnknown, err
	}
	switch state {
	case LifecycleStateNotIntroduced, LifecycleStateCurrent, LifecycleStateDeprecated, LifecycleStateRemoved:
		return state, nil
	default:
		return LifecycleStateUnknown, errInvalidStaticProjectionInput
	}
}

func referenceAvailable(state LifecycleState) bool {
	return state == LifecycleStateCurrent || state == LifecycleStateDeprecated
}

func referenceText(localization localizationSnapshot, locale, source string) string {
	text, _, err := localization.Resolve(locale, source)
	if err != nil {
		return source
	}
	return text
}

func referenceDescription(localization localizationSnapshot, locale string, source Description) Description {
	short := referenceText(localization, locale, source.Short)
	long := referenceText(localization, locale, source.Long)
	description := Description{
		Short: short,
		Long:  long,
	}
	return description
}

func referenceExamples(localization localizationSnapshot, locale string, source []Example) []Example {
	out := make([]Example, len(source))
	for i, example := range source {
		description := referenceText(localization, locale, example.Description)
		out[i] = Example{
			Description: description,
			CommandLine: example.CommandLine,
		}
	}
	return out
}

func (p *referenceProjection) entry(record commandEntryRecord) (CommandEntryReference, error) {
	id := record.meta.id
	grammar, ok := p.source.entryGrammar[id]
	if !ok {
		return CommandEntryReference{}, errInvalidStaticProjectionInput
	}
	projection, err := p.commandEntry(record, grammar, p.records.policy)
	if err != nil {
		return CommandEntryReference{}, errInvalidStaticProjectionInput
	}
	targetPath := p.source.pathCommandIDs(record.target)
	if len(targetPath) == 0 {
		return CommandEntryReference{}, errInvalidModelTopology
	}
	description := record.presentation.description
	descriptionLocalization := p.entryLocale(id, record.parent)
	if (grammar.kind == CommandEntryAlias || grammar.kind == CommandEntryShortcut) && description == (Description{}) {
		target, ok := p.source.command(record.target)
		if !ok {
			return CommandEntryReference{}, errInvalidModelTopology
		}
		description = target.presentation.description
		descriptionLocalization = p.commandLocale(record.target)
	}
	replacement, _, err := p.source.commandEntryReplacement(record)
	if err != nil {
		return CommandEntryReference{}, err
	}
	origin := p.source.declarationOrigin(record.target)
	localizedDescription := referenceDescription(descriptionLocalization, p.locale, description)
	entryLocale := p.entryLocale(id, record.parent)
	presentationExamples := record.presentation.examples
	examples := referenceExamples(entryLocale, p.locale, presentationExamples)
	visible := projection.visible && (p.records.policy == p.commands.policy || p.recordCommandVisible(record.target))
	release := localizedReleaseLifecycle(entryLocale, Locale(p.locale), record.lifecycle)
	entry := CommandEntryReference{
		ID:               id,
		Parent:           record.parent,
		Kind:             grammar.kind,
		Origin:           origin,
		DeclarationIndex: int(record.meta.position),
		Profile:          record.meta.profile,
		Name:             grammar.name,
		TargetPath:       targetPath,
		Description:      localizedDescription,
		Examples:         examples,
		Hidden:           record.presentation.hidden,
		Available:        projection.available,
		Visible:          visible,
		Release:          release,
		LifecycleState:   projection.lifecycle,
		Replacement:      replacement,
	}
	if record.shortcut != nil {
		entry.Args = slices.Clone(record.shortcut.args)
		entry.AppendArgs = slices.Clone(record.shortcut.appendArgs)
		defaults, err := projectShortcutDefaults(record.shortcut, p.source.destination)
		if err != nil {
			return CommandEntryReference{}, err
		}
		entry.Defaults = referenceShortcutDefaults(defaults)
	}
	return entry, nil
}

func (p *referenceProjection) action(record actionEntryRecord) (ActionEntryReference, error) {
	id := record.meta.id
	state, err := referenceLifecycleState(p.scheme, record.lifecycle, p.release)
	if err != nil {
		return ActionEntryReference{}, errInvalidStaticProjectionInput
	}
	parentLocale := p.commandLocale(record.parent)
	description := referenceDescription(parentLocale, p.locale, record.presentation.description)
	available := referenceAvailable(state) && p.commandIsAvailable(record.parent)
	release := localizedReleaseLifecycle(parentLocale, Locale(p.locale), record.lifecycle)
	entry := ActionEntryReference{
		ID:               id,
		Parent:           record.parent,
		Origin:           record.origin,
		DeclarationIndex: int(record.meta.position),
		Description:      description,
		Hidden:           record.presentation.hidden,
		Available:        available,
		Release:          release,
		LifecycleState:   state,
	}
	entry.Visible = entry.Available && p.recordCommandVisible(record.parent) &&
		(p.records.policy == ReferenceVisibilityAll || !entry.Hidden)
	if grammar, ok := p.source.actionCommandGrammar[id]; ok {
		entry.Kind = ActionEntryCommand
		entry.Action = invocationAction(grammar.action)
		entry.Name = grammar.name
	} else if grammar, ok := p.source.actionFlagGrammar[id]; ok {
		entry.Kind = ActionEntryFlag
		entry.Action = invocationAction(grammar.action)
		entry.Placement = grammar.placement
		switch grammar.kind {
		case FlagSpellingLong:
			entry.Long = grammar.text
		case FlagSpellingShort:
			runes := []rune(grammar.text)
			if len(runes) != 2 || runes[0] != '-' {
				return ActionEntryReference{}, errInvalidModelTopology
			}
			entry.Short = runes[1]
		case FlagSpellingLiteral:
			entry.Literal = grammar.text
		default:
			return ActionEntryReference{}, errInvalidModelTopology
		}
	} else {
		return ActionEntryReference{}, errInvalidModelTopology
	}
	replacement, _, err := p.source.actionEntryReplacement(record)
	entry.Replacement = replacement
	if err != nil {
		return ActionEntryReference{}, err
	}
	return entry, nil
}

func (p *referenceProjection) defaultEntry(record defaultRecord) (CommandDefaultReference, error) {
	reachability := p.source.analysis.Default(record.meta.id)
	item := CommandDefaultReference{
		ID:               record.meta.id,
		Parent:           record.parent,
		Target:           record.target,
		Origin:           DeclarationOriginApplication,
		DeclarationIndex: int(record.meta.position),
		Profile:          record.meta.profile,
		Reachability:     reachability,
	}
	if condition, present := record.Condition(); present {
		projected, err := p.source.projectConditionExpression(condition)
		if err != nil {
			return CommandDefaultReference{}, err
		}
		item.Condition = &projected
	}
	return item, nil
}

func projectProviderReference(record providerRecord) CommandProviderReference {
	dependencies := dependencyIDs(record.definition.dependencies)
	provider := CommandProviderReference{
		Discovery: record.definition.discovery,

		ID:               record.meta.id,
		Parent:           record.parent,
		DeclarationIndex: int(record.meta.position),
		Profile:          record.meta.profile,
		Dependencies:     dependencies,
	}
	return provider
}

func (p *referenceProjection) flag(record flagRecord) (FlagReference, error) {
	id := record.meta.id
	destination, ok := p.source.destination(record.destination)
	if !ok {
		return FlagReference{}, errInvalidModelTopology
	}
	definition, ok := destination.Definition()
	if !ok {
		return FlagReference{}, errInvalidModelTopology
	}
	valueType, ok := definition.ValueType()
	if !ok {
		return FlagReference{}, errInvalidModelTopology
	}
	state, err := referenceLifecycleState(p.scheme, record.lifecycle, p.release)
	if err != nil {
		return FlagReference{}, errInvalidStaticProjectionInput
	}
	completion, present := record.Completion()
	publicCompletion, err := projectCompletion(completion, present)
	if err != nil {
		return FlagReference{}, err
	}
	grammar := p.source.flagGrammar[id]
	identity := flagReplacementIdentity(id)
	replacement, _, err := p.source.genericReplacement(identity, record.lifecycle)
	if err != nil {
		return FlagReference{}, err
	}
	available := referenceAvailable(state)
	if available {
		available = p.commandIsAvailable(record.command)
	}
	var visible bool
	if available {
		if p.recordCommandVisible(record.command) {
			visible = p.records.policy == ReferenceVisibilityAll || !record.presentation.hidden
		}
	}
	origin := p.source.declarationOrigin(record.command)
	spellings := filterRetained(p.source.spellingsByFlag[id], p.flagSpellingVisible)
	commandLocale := p.commandLocale(record.command)
	description := referenceText(commandLocale, p.locale, record.presentation.description.Short)
	occurrences := countRange(grammar.occurrences)
	valuesPerOccurrence := countRange(grammar.valuesPerOccurrence)
	release := localizedReleaseLifecycle(commandLocale, Locale(p.locale), record.lifecycle)
	flag := FlagReference{
		ID:                  id,
		Command:             record.command,
		Origin:              origin,
		Profile:             record.meta.profile,
		Destination:         record.destination,
		Spellings:           spellings,
		ValueName:           record.valueName,
		Description:         description,
		Type:                valueType,
		Occurrences:         occurrences,
		ValuesPerOccurrence: valuesPerOccurrence,
		Placement:           grammar.placement,
		Required:            record.required,
		Hidden:              record.presentation.hidden,
		Sensitive:           destination.sensitive,
		LocaleSelector:      record.localeSelector,
		Completion:          publicCompletion,
		Available:           available,
		Visible:             visible,
		Release:             release,
		LifecycleState:      state,
		Replacement:         replacement,
	}
	return flag, nil
}

func (p *referenceProjection) spelling(record flagSpellingRecord) (FlagSpellingReference, error) {
	id := record.meta.id
	state, err := referenceLifecycleState(p.scheme, record.lifecycle, p.release)
	if err != nil {
		return FlagSpellingReference{}, errInvalidStaticProjectionInput
	}
	grammar := p.source.spellingGrammar[id]
	flag, ok := p.source.flag(record.flag)
	if !ok {
		return FlagSpellingReference{}, errInvalidModelTopology
	}
	destination, ok := p.source.destination(flag.destination)
	if !ok {
		return FlagSpellingReference{}, errInvalidModelTopology
	}
	spelling, err := projectFlagSpelling(grammar, destination)
	if err != nil {
		return FlagSpellingReference{}, err
	}
	flagState, err := referenceLifecycleState(p.scheme, flag.lifecycle, p.release)
	if err != nil {
		return FlagSpellingReference{}, errInvalidStaticProjectionInput
	}
	identity := flagSpellingReplacementIdentity(id)
	replacement, _, err := p.source.genericReplacement(identity, record.lifecycle)
	if err != nil {
		return FlagSpellingReference{}, err
	}
	available := referenceAvailable(state) && referenceAvailable(flagState)
	if available {
		available = p.commandIsAvailable(flag.command)
	}
	var visible bool
	if available {
		if p.recordCommandVisible(flag.command) {
			visible = p.records.policy == ReferenceVisibilityAll || (!flag.presentation.hidden && !record.hidden)
		}
	}
	origin := p.source.declarationOrigin(flag.command)
	commandLocale := p.commandLocale(flag.command)
	release := localizedReleaseLifecycle(commandLocale, Locale(p.locale), record.lifecycle)
	reference := FlagSpellingReference{
		ShadowInherited: grammar.shadowInherited,

		ID:             id,
		Flag:           record.flag,
		Origin:         origin,
		Spelling:       spelling,
		Hidden:         record.hidden,
		Available:      available,
		Visible:        visible,
		Release:        release,
		LifecycleState: state,
		Replacement:    replacement,
	}
	return reference, nil
}

func (p *referenceProjection) form(record argumentFormRecord) (ArgumentFormReference, error) {
	id := record.meta.id
	state, err := referenceLifecycleState(p.scheme, record.lifecycle, p.release)
	if err != nil {
		return ArgumentFormReference{}, errInvalidStaticProjectionInput
	}
	identity := argumentFormReplacementIdentity(id)
	replacement, _, err := p.source.genericReplacement(identity, record.lifecycle)
	if err != nil {
		return ArgumentFormReference{}, err
	}
	available := referenceAvailable(state)
	if available {
		available = p.commandIsAvailable(record.command)
	}
	origin := p.source.declarationOrigin(record.command)
	terms := filterRetained(p.source.termsByForm[id], p.argumentTermVisible)
	visible := available && p.recordCommandVisible(record.command)
	commandLocale := p.commandLocale(record.command)
	release := localizedReleaseLifecycle(commandLocale, Locale(p.locale), record.lifecycle)
	reachability := p.source.analysis.ArgumentForm(id)
	form := ArgumentFormReference{
		ID:             id,
		Command:        record.command,
		Origin:         origin,
		Profile:        record.meta.profile,
		Terms:          terms,
		Available:      available,
		Visible:        visible,
		Release:        release,
		LifecycleState: state,
		Replacement:    replacement,
		Reachability:   reachability,
	}
	return form, nil
}

func (p *referenceProjection) term(record argumentTermRecord) (ArgumentTermReference, error) {
	id := record.meta.id
	state, err := referenceLifecycleState(p.scheme, record.lifecycle, p.release)
	if err != nil {
		return ArgumentTermReference{}, errInvalidStaticProjectionInput
	}
	form, ok := p.source.argumentForm(record.form)
	if !ok {
		return ArgumentTermReference{}, errInvalidModelTopology
	}
	formState, err := referenceLifecycleState(p.scheme, form.lifecycle, p.release)
	if err != nil {
		return ArgumentTermReference{}, errInvalidStaticProjectionInput
	}
	grammar := p.source.termGrammar[id]
	origin := p.source.declarationOrigin(form.command)
	kind := grammar.Kind()
	literal := grammar.Literal()
	formLocale := p.commandLocale(form.command)
	description := referenceText(formLocale, p.locale, record.presentation.description.Short)
	count := countRange(grammar.count)
	optional := grammar.count.minimum == 0
	endOfOptions := grammar.EndOfOptions()
	hyphenValues := grammar.HyphenValues()
	release := localizedReleaseLifecycle(formLocale, Locale(p.locale), record.lifecycle)
	wrapper, spellings, _ := grammar.WrapperHelp()
	item := ArgumentTermReference{
		Delegated:         grammar.Delegated(),
		PreferSubcommands: grammar.PreferSubcommands(),
		WrapperHelp:       wrapper,
		WrapperSpellings:  spellings,

		ID:              id,
		Form:            record.form,
		Origin:          origin,
		Kind:            kind,
		Name:            record.name,
		Literal:         literal,
		Description:     description,
		Count:           count,
		Optional:        optional,
		Greedy:          grammar.allocation == argumentAllocationGreedy,
		Minimal:         grammar.allocation == argumentAllocationMinimal,
		EndOfOptions:    endOfOptions,
		Hidden:          record.presentation.hidden,
		SourceSensitive: record.sourceSensitive,
		HyphenValues:    hyphenValues,
		Release:         release,
		LifecycleState:  state,
	}
	if destinationID, present := record.Destination(); present {
		destination, _ := p.source.destination(destinationID)
		definition, _ := destination.Definition()
		valueType, ok := definition.ValueType()
		if !ok {
			return ArgumentTermReference{}, errInvalidModelTopology
		}
		item.Destination = destinationID
		item.Type = valueType
		item.Sensitive = destination.sensitive
		if item.Kind == ArgumentTermValue && valueType.Kind == ValueKindSequence {
			item.Kind = ArgumentTermSequence
		}
	}
	if grammar.TokenName() != "" {
		fragments := grammar.TokenSyntax()
		item.TokenLanguage = &TokenLanguageSyntax{
			Fragments: fragments,
		}
	}
	completion, present := record.Completion()
	item.Completion, err = projectCompletion(completion, present)
	if err != nil {
		return ArgumentTermReference{}, err
	}
	item.Available = referenceAvailable(state) && referenceAvailable(formState) && p.commandIsAvailable(form.command)
	item.Visible = item.Available && p.recordCommandVisible(form.command) &&
		(p.records.policy == ReferenceVisibilityAll || !item.Hidden)
	identity := argumentTermReplacementIdentity(id)
	replacement, _, err := p.source.genericReplacement(identity, record.lifecycle)
	item.Replacement = replacement
	if err != nil {
		return ArgumentTermReference{}, err
	}
	return item, nil
}

func (p *referenceProjection) environment(record environmentInputRecord) (EnvironmentInputReference, error) {
	state, err := referenceLifecycleState(p.scheme, record.lifecycle, p.release)
	if err != nil {
		return EnvironmentInputReference{}, errInvalidStaticProjectionInput
	}
	artifactState, err := p.source.lifecycleState(record.lifecycle)
	if err != nil {
		return EnvironmentInputReference{}, err
	}
	contribution, ok := valueCandidateContribution(record.contribution)
	if !ok {
		return EnvironmentInputReference{}, errInvalidModelTopology
	}
	identity := environmentInputReplacementIdentity(record.meta.id)
	replacement, _, err := p.source.genericReplacement(identity, record.lifecycle)
	if err != nil {
		return EnvironmentInputReference{}, err
	}
	commandLocale := p.commandLocale(record.command)
	release := localizedReleaseLifecycle(commandLocale, Locale(p.locale), record.lifecycle)
	environment := EnvironmentInputSchema{
		ID:             record.meta.id,
		Command:        record.command,
		Destination:    record.destination,
		Origin:         DeclarationOriginApplication,
		Profile:        record.meta.profile,
		Name:           record.selector,
		Prefix:         record.prefix,
		Contribution:   contribution,
		Delimiter:      record.delimiter,
		Sensitive:      record.sensitive,
		Release:        release,
		LifecycleState: artifactState,
		Replacement:    replacement,
	}
	available := referenceAvailable(state) && p.commandIsAvailable(record.command)
	input := EnvironmentInputReference{
		EnvironmentInputSchema: environment,
		Available:              available,
	}
	return input, nil
}

func (p *referenceProjection) policy(record signalPolicyRecord) (SignalPolicyReference, error) {
	policy, err := p.source.projectSignalPolicy(record, DeclarationOriginApplication)
	if err != nil {
		return SignalPolicyReference{}, err
	}
	commandLocale := p.commandLocale(record.command)
	policy.Hint = referenceText(commandLocale, p.locale, policy.Hint)
	available := p.commandIsAvailable(record.command)
	visible := p.recordCommandVisible(record.command)
	reference := SignalPolicyReference{
		SignalPolicySchema: policy,
		Available:          available,
		Visible:            visible,
	}
	return reference, nil
}

func (p *referenceProjection) endpoint(record signalEndpointRecord) SignalEndpoint {
	policies := append([]SignalPolicyID(nil), p.source.endpointPolicies[record.meta.id]...)
	endpoint := SignalEndpoint{
		ID:       record.meta.id,
		Command:  record.command,
		Origin:   DeclarationOriginApplication,
		Capacity: SignalBacklogCapacity,
		Policies: policies,
	}
	return endpoint
}

func (p *referenceProjection) destination(record destinationRecord) (ValueReference, FactReference, bool, error) {
	environment := p.source.environmentByDestination[record.meta.id]
	origin := p.source.declarationOrigin(record.command)
	value, fact, isFact, err := projectDestinationSchemaRecord(record, environment, origin)
	if err != nil {
		return ValueReference{}, FactReference{}, false, err
	}
	available := p.commandIsAvailable(record.command)
	visible := p.recordCommandVisible(record.command)
	valueReference := ValueReference{
		ValueSchema: value,
		Available:   available,
		Visible:     visible,
	}
	factReference := FactReference{
		FactSchema: fact,
		Available:  available,
	}
	return valueReference, factReference, isFact, nil
}

// Retain the direct migration relation of the exact rejected declaration. The
// existing replacement projection owns canonical presentation and migration facts.
func diagnosticLifecycleReplacement(model *model, code DiagnosticCode, declaration diagnosticDeclaration) *diagnosticReplacement {
	switch code {
	case DiagnosticNotIntroducedCommand, DiagnosticRemovedCommand, DiagnosticNotIntroducedFlag, DiagnosticRemovedFlag,
		DiagnosticNotIntroducedArgument, DiagnosticRemovedArgument, DiagnosticNotIntroducedValue, DiagnosticRemovedValue:
	default:
		return nil
	}
	if declaration.id == 0 {
		return nil
	}
	var generic declarationReplacementIdentity
	var command commandEntryRecord
	var action actionEntryRecord
	var domain domainEntryRecord
	switch declaration.kind {
	case DeclarationKindCommandEntry:
		command, _ = model.CommandEntry(CommandEntryID(declaration.id))
		generic = commandEntryReplacementIdentity(CommandEntryID(declaration.id))
	case DeclarationKindActionEntry:
		action, _ = model.ActionEntry(ActionEntryID(declaration.id))
		if _, ok := action.Replacement(); !ok {
			return nil
		}
	case DeclarationKindValueDomainEntry:
		domain, _ = model.DomainEntry(ValueDomainEntryID(declaration.id))
		if _, ok := domain.Replacement(); !ok {
			return nil
		}
	case DeclarationKindFlag:
		generic = flagReplacementIdentity(FlagID(declaration.id))
	case DeclarationKindFlagSpelling:
		generic = flagSpellingReplacementIdentity(FlagSpellingID(declaration.id))
	case DeclarationKindArgumentForm:
		generic = argumentFormReplacementIdentity(ArgumentFormID(declaration.id))
	case DeclarationKindArgumentTerm:
		generic = argumentTermReplacementIdentity(ArgumentTermID(declaration.id))
	case DeclarationKindEnvironmentInput:
		generic = environmentInputReplacementIdentity(EnvironmentInputID(declaration.id))
	default:
		return nil
	}
	if generic.Valid() {
		_, present := command.Replacement()
		if !present {
			present = model.hasReplacement(generic)
		}
		if !present {
			return nil
		}
	}
	records, grammar, ok := model.schemaSnapshot()
	if !ok {
		panic("cli: diagnostic replacement projection unavailable")
	}
	valid := model.Valid()
	application := model.Application()
	source, err := prepareProjectionSource(valid, application, records, grammar, staticAnalysis{})
	if err != nil {
		panic("cli: diagnostic replacement projection invalid")
	}
	var replacement *DeclarationReplacement
	var present bool
	switch declaration.kind {
	case DeclarationKindCommandEntry:
		replacement, present, err = source.commandEntryReplacement(command)
	case DeclarationKindActionEntry:
		replacement, present, err = source.actionEntryReplacement(action)
	case DeclarationKindValueDomainEntry:
		replacement, present, err = source.domainEntryReplacement(domain)
	default:
		relation, found := source.records.replacementFor(generic)
		if found {
			replacement, err = source.projectRelation(relation)
			present = err == nil
		}
	}
	if err != nil {
		panic("cli: diagnostic replacement projection invalid")
	}
	if !present {
		return nil
	}
	target := privateDiagnosticDeclaration(replacement.Target)
	result := &diagnosticReplacement{
		Target:                          target,
		Presentation:                    replacement.Presentation,
		TargetDeprecatedDuringMigration: replacement.TargetDeprecatedDuringMigration,
	}
	return result
}

type projectionSource struct {
	*staticTopology

	application applicationMetadata
	analysis    staticAnalysis
}

func (p *projectionSource) declarationOrigin(command CommandID) DeclarationOrigin {
	record, ok := p.command(command)
	if !ok {
		panic("cli: declaration owner command is unavailable")
	}
	return record.origin
}

func (p program) projectionSource() (*projectionSource, error) {
	grammar, available := p.EffectiveGrammar()
	if !available {
		return nil, errInvalidModelTopology
	}

	records := p.staticRecords
	valid := p.Valid()
	application := p.Application()
	analysis := analyzeRecordReachability(records, grammar)

	return prepareProjectionSource(valid, application, records, grammar, analysis)
}

func prepareProjectionSource(valid bool, application applicationMetadata, records staticRecords, grammar grammarView, analysis staticAnalysis) (*projectionSource, error) {
	if !valid {
		return nil, errInvalidModelTopology
	}
	topology, err := prepareStaticTopology(records, grammar)
	if err != nil {
		return nil, err
	}
	source := &projectionSource{
		staticTopology: topology,
		application:    application,
		analysis:       analysis,
	}
	return source, nil
}

// filterRetained retains order and returns an independently owned population.
func filterRetained[T any](items []T, keep func(T) bool) []T {
	var retained []T
	for _, item := range items {
		if keep(item) {
			retained = append(retained, item)
		}
	}
	return retained
}

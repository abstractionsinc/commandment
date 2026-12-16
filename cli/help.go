package cli

import (
	"cmp"
	"context"
	"io"
	"maps"
	"slices"
)

// HelpRenderer renders an already-structured HelpPage. The page contains resolved presentation and
// semantic distinctions; TextFormat describes the effective publication writer. A renderer
// does not select locales, perform translation lookup, or recover semantics by parsing text.
type HelpRenderer func(context.Context, HelpPage, TextFormat) (string, error)

// HelpSection identifies one configurable section of Commandment's built-in Help presentation.
type HelpSection uint8

const (
	HelpSectionOverview HelpSection = iota + 1
	HelpSectionUsage
	HelpSectionCommands
	HelpSectionArguments
	HelpSectionFlags
	HelpSectionExamples
)

// DefaultHelpConfig configures Commandment's built-in Help renderer. An empty Sections slice selects all
// standard sections. A nonempty slice selects only the named presentation sections and does not
// change the underlying Help semantic model or HelpPage.
type DefaultHelpConfig struct {
	Sections []HelpSection
}

type helpSectionSet uint8

const standardHelpSectionCount = 6

func helpSections(config DefaultHelpConfig) helpSectionSet {
	if len(config.Sections) == 0 {
		return helpSectionSet((1 << standardHelpSectionCount) - 1)
	}
	var result helpSectionSet
	for _, section := range config.Sections {
		if section >= HelpSectionOverview && section <= HelpSectionExamples {
			result |= 1 << (section - 1)
		}
	}
	return result
}

func (s helpSectionSet) has(section HelpSection) bool {
	if section < HelpSectionOverview || section > HelpSectionExamples {
		return false
	}
	return s&(1<<(section-1)) != 0
}

// DefaultHelp returns Commandment's built-in HelpRenderer configured by config. Configuration is
// snapshotted when the renderer is constructed.
func DefaultHelp(config DefaultHelpConfig) HelpRenderer {
	sections := helpSections(config)
	return func(ctx context.Context, page HelpPage, format TextFormat) (string, error) {
		requiredContext := requireContext(ctx)
		return renderDefaultHelp(requiredContext, page, format, sections)
	}
}

// HelpPageKind classifies the subject of a HelpPage. Its zero value is the unknown classification.
type HelpPageKind uint8

const (
	// HelpPageUnknown is the zero/unknown page kind.
	HelpPageUnknown HelpPageKind = iota
	// HelpPageApplication identifies application-level help.
	HelpPageApplication
	// HelpPageCommand identifies help for a selected command.
	HelpPageCommand
)

// HelpGroupKind classifies the source of a rendered help group. Group kind is presentation
// metadata and does not create a command, policy, provider, localization, or declaration scope.
type HelpGroupKind uint8

const (
	// HelpGroupUnknown is the zero/unknown group kind.
	HelpGroupUnknown HelpGroupKind = iota

	// HelpGroupDeclared identifies an application-declared help group.
	HelpGroupDeclared

	// HelpGroupDefault identifies a compiler-owned default group for otherwise ungrouped entries.
	HelpGroupDefault

	// HelpGroupInherited identifies a group inherited through the effective presentation model.
	HelpGroupInherited
)

// HelpGroupClassification preserves the non-localized declaration coordinates needed to keep a
// static presentation group semantically stable across Help and Completion projection. CommandPath
// is the canonical human-readable declaration scope. Profile and SourceTitle further identify
// application-declared groups; compiler-owned default and inherited classes are distinguished by
// HelpGroupKind and group family. SourceTitle is source-language declaration text, not the
// localized rendered title.
type HelpGroupClassification struct {
	CommandPath []string
	Profile     GrammarProfileID
	SourceTitle string
}

// HelpCommandKind classifies the exact command-entry presentation represented by a HelpCommand.
type HelpCommandKind uint8

const (
	// HelpCommandUnknown is the zero/unknown command-entry kind.
	HelpCommandUnknown HelpCommandKind = iota
	// HelpCommandCanonical identifies a canonical command entry.
	HelpCommandCanonical
	// HelpCommandAlias identifies a lexical command alias.
	HelpCommandAlias
	// HelpCommandShortcut identifies a command shortcut.
	HelpCommandShortcut
	// HelpCommandAction identifies an intrinsic-action command entry.
	HelpCommandAction
)

// HelpCommandGroup is one ordered command presentation group. The group preserves its semantic
// kind, resolved title, presentation ordering policy, and the relative order of surviving command
// entries.
type HelpCommandGroup struct {
	Kind           HelpGroupKind
	Classification HelpGroupClassification
	Title          string
	Order          HelpGroupOrder
	Commands       []HelpCommand
}

// HelpFlagGroup is one ordered flag presentation group. Filtering preserves the relative order of
// surviving entries, and empty groups are not rendered.
type HelpFlagGroup struct {
	Kind           HelpGroupKind
	Classification HelpGroupClassification
	Title          string
	Order          HelpGroupOrder
	Flags          []HelpFlag
}

// HelpPage is a detached structured presentation projection of the effective semantic model for
// one help subject. It preserves selection, lifecycle and visibility-derived presentation, ordered
// command/argument/flag relationships, resolved localization, labels, and page-owned exact-node
// maps that close flag-spelling and value-domain relationships. It is presentation data, not an
// alternate declaration registry or semantic authority; caller mutation does not change the
// Application.
type HelpPage struct {
	Kind      HelpPageKind
	Selection CommandSelection

	ApplicationName string
	Name            string
	Description     Description
	Version         string
	SelectedPath    []string
	// RequestedPath preserves the exact command-entry spellings used to reach this Help subject,
	// including lexical aliases and command shortcuts.
	RequestedPath    []string
	EvaluatedRelease string
	Release          ReleaseLifecycle
	LifecycleState   LifecycleState

	Runnable bool
	Usage    []string
	Examples []Example

	CommandGroups []HelpCommandGroup
	ArgumentForms []HelpArgumentForm
	FlagGroups    []HelpFlagGroup

	FlagSpellings      map[FlagSpellingID]HelpFlagSpelling
	ValueDomainEntries map[ValueDomainEntryID]HelpValueDomainEntry

	Labels HelpLabels
	Locale Locale
}

// HelpCommand records one rendered command, alias, shortcut, or action entry with its exact entry
// kind, declaration origin, target path, resolved description, visibility/runnability, and
// lifecycle state. Entry-local hidden state does not hide the canonical target.
type HelpCommand struct {
	Kind   HelpCommandKind
	Origin DeclarationOrigin

	CommandEntry CommandEntryID
	ActionEntry  ActionEntryID
	TargetPath   []CommandID

	Name        string
	Description Description

	Hidden         bool
	Default        bool
	Runnable       bool
	HasSubcommands bool

	Release        ReleaseLifecycle
	LifecycleState LifecycleState
}

// HelpArgumentForm preserves positional argument presentation in canonical form and term order;
// positional terms are not regrouped into arbitrary help groups.
type HelpArgumentForm struct {
	ID    ArgumentFormID
	Terms []HelpArgumentTerm
}

// HelpArgumentTerm is one positional term presentation record. It preserves syntax, value/count
// rules, visibility and sensitivity, lifecycle, token-language syntax, and ordered finite-domain
// uses needed by the renderer.
type HelpArgumentTerm struct {
	ID   ArgumentTermID
	Kind ArgumentTermKind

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

	TokenLanguage  *TokenLanguageSyntax
	Release        ReleaseLifecycle
	LifecycleState LifecycleState

	ValueDomainUses []HelpValueDomainUse
}

// HelpFlag is one flag or action-flag presentation record. Ordinary semantic flags reference
// ordered exact FlagSpellingID nodes in HelpPage.FlagSpellings; action-entry flags instead carry
// inline ActionSpelling syntax and no independent spelling identity. ValueDomainUses retain
// ordered finite-domain relationships.
type HelpFlag struct {
	Origin DeclarationOrigin

	Flag        FlagID
	ActionEntry ActionEntryID

	FlagSpellings  []FlagSpellingID
	ActionSpelling FlagSpelling

	ValueName   string
	Description string
	OwnerPath   []string

	Occurrences         CountRange
	ValuesPerOccurrence CountRange
	Placement           FlagPlacement

	Required       bool
	Hidden         bool
	Sensitive      bool
	LocaleSelector bool

	Release        ReleaseLifecycle
	LifecycleState LifecycleState

	ValueDomainUses []HelpValueDomainUse
}

// HelpFlagSpelling is a page-owned exact flag-spelling node used by HelpFlag relationships and
// replacement closure. Its hidden/lifecycle/replacement state belongs to the exact spelling and
// does not automatically apply to sibling spellings or the parent flag.
type HelpFlagSpelling struct {
	ID       FlagSpellingID
	Spelling FlagSpelling

	Release        ReleaseLifecycle
	LifecycleState LifecycleState
	Replacement    FlagSpellingID
}

// HelpValueDomainUse records one ordered finite-domain use; Entries resolve through
// HelpPage.ValueDomainEntries.
type HelpValueDomainUse struct {
	Kind    ValueDomainUseKind
	Entries []ValueDomainEntryID
}

// HelpValueDomainEntry is a page-owned exact finite-domain node used for ordered domain
// relationships and canonical/replacement closure. Closure-only nodes do not render merely because
// the map contains them.
type HelpValueDomainEntry struct {
	ID        ValueDomainEntryID
	Kind      ValueDomainEntryKind
	Name      string
	Canonical ValueDomainEntryID

	Description string

	Release        ReleaseLifecycle
	LifecycleState LifecycleState
	Replacement    ValueDomainEntryID
}

// HelpLabels contains the complete resolved localized framework-phrase input used by Help rendering.
// Built-in and custom HelpRenderer implementations receive the same detached labels; labels are
// presentation text and do not define semantic identity.
type HelpLabels struct {
	Usage       string
	Commands    string
	Arguments   string
	Flags       string
	GlobalFlags string
	Aliases     string
	Environment string
	Default     string
	Required    string
	Optional    string
	Deprecated  string

	Examples      string
	Alias         string
	Shortcut      string
	Values        string
	Keys          string
	Syntax        string
	AliasFor      string
	Use           string
	ImplicitValue string
	FixedValue    string
}

// HelpGroupOrder selects the deterministic order used for entries within a help group.
type HelpGroupOrder uint8

const (
	// HelpGroupOrderDeclaration keeps help-group entries in declaration order.
	HelpGroupOrderDeclaration HelpGroupOrder = iota

	// HelpGroupOrderName orders help-group entries by name.
	HelpGroupOrderName
)

type helpGroupDeclaration struct {
	session *declarationSession
	group   helpGroupRef
}

func (d helpGroupDeclaration) OrderByName() helpGroupDeclaration {
	if d.session == nil || !d.group.valid() {
		panicBuilderMisuse()
	}
	d.session.use(func(draft *declarationDraft, _ commandRef) {
		record, ok := draft.helpGroups.resolve(draft, d.group)
		if !ok {
			panic("cli: issued help-group draft cannot resolve")
		}
		record.order = HelpGroupOrderName
	})
	return d
}

func stageHelpGroup(session *declarationSession, profile grammarProfileCaseRef, current helpGroupRef, family helpGroupFamily, title string, callbackPresent bool) (helpGroupRef, bool) {
	if session == nil {
		panicBuilderMisuse()
	}

	var ref helpGroupRef
	var valid bool
	session.use(func(draft *declarationDraft, command commandRef) {
		valid = callbackPresent && family.Valid() && title != "" && !current.valid()
		position := draft.nextPosition()
		record := helpGroupDraft{
			position: position,
			command:  command,
			profile:  profile,
			family:   family,
			title:    title,
			order:    HelpGroupOrderDeclaration,
			valid:    valid,
		}
		ref = draft.helpGroups.append(draft, record)
		if !valid {
			draft.reject(record.position, errInvalidAuthoringTransaction)
		}
	})
	return ref, valid
}

func declareSubcommandHelpGroup[C any](subcommands *Subcommands[C], title string, declare func(*Subcommands[C])) helpGroupDeclaration {
	if subcommands == nil || subcommands.session == nil {
		panicBuilderMisuse()
	}
	group, valid := stageHelpGroup(subcommands.session, subcommands.profile, subcommands.helpGroup, helpGroupFamilyCommand, title, declare != nil)
	if valid {
		grouped := *subcommands
		grouped.helpGroup = group
		declare(&grouped)
	}
	declaration := helpGroupDeclaration{
		session: subcommands.session,
		group:   group,
	}
	return declaration
}

func declareFlagHelpGroup[C any](flags *Flags[C], title string, declare func(*Flags[C])) helpGroupDeclaration {
	if flags == nil || flags.session == nil {
		panicBuilderMisuse()
	}
	group, valid := stageHelpGroup(flags.session, flags.profile, flags.helpGroup, helpGroupFamilyFlag, title, declare != nil)
	if valid {
		grouped := *flags
		grouped.helpGroup = group
		declare(&grouped)
	}
	declaration := helpGroupDeclaration{
		session: flags.session,
		group:   group,
	}
	return declaration
}

type helpGroupAcceptanceKey struct {
	command CommandID
	profile GrammarProfileID
	family  helpGroupFamily
	title   string
}

type helpGroupAcceptanceState struct {
	order    HelpGroupOrder
	position declarationPosition
	entries  []helpCommandGroupEntry
	flags    []FlagID
}

func publishHelpGroups(draft *declarationCandidate, order []helpGroupAcceptanceKey, groups map[helpGroupAcceptanceKey]*helpGroupAcceptanceState) {
	for _, key := range order {
		group := groups[key]
		if group == nil {
			panic("cli: accepted help group is unavailable")
		}
		record := helpGroupRecord{
			command:  key.command,
			profile:  key.profile,
			title:    key.title,
			order:    group.order,
			position: group.position,
		}
		switch key.family {
		case helpGroupFamilyCommand:
			mustCommand(key.command)
			record.payload = commandHelpGroupPayload{
				entries: append([]helpCommandGroupEntry(nil), group.entries...),
			}
		case helpGroupFamilyFlag:
			mustCommand(key.command)
			record.payload = flagHelpGroupPayload{
				flags: append([]FlagID(nil), group.flags...),
			}
		default:
			panic("cli: accepted help group has invalid family")
		}
		draft.HelpGroup(record)
	}
}

func (s *staticAcceptance) stageHelpGroups() error {
	groups := make(map[helpGroupAcceptanceKey]*helpGroupAcceptanceState)
	var groupOrder []helpGroupAcceptanceKey
	for index := range len(s.plan.records) {
		record := s.plan.records[index]
		if record.kind != declarationRecordHelpGroup {
			continue
		}
		if !s.plan.draft.helpGroups.entries[record.familyIndex].value.valid {
			panic("cli: validated help group is invalid")
		}
		command := s.mustCommand(record.commandIndex)
		var profileID GrammarProfileID
		if record.profileIndex >= 0 {
			profile := s.mustProfile(record.profileIndex)
			profileID = profile.id
		}
		key := helpGroupAcceptanceKey{
			command: command.id,
			profile: profileID,
			family:  s.plan.draft.helpGroups.entries[record.familyIndex].value.family,
			title:   s.plan.draft.helpGroups.entries[record.familyIndex].value.title,
		}
		s.slots[index].helpGroupKey = key
		s.slots[index].helpGroupSet = true
		if existing := groups[key]; existing != nil {
			if existing.order != s.plan.draft.helpGroups.entries[record.familyIndex].value.order {
				return errStaticDeclarationRejected
			}
			continue
		}
		position := s.plan.positionFor(index)
		groups[key] = &helpGroupAcceptanceState{
			order:    s.plan.draft.helpGroups.entries[record.familyIndex].value.order,
			position: position,
		}
		groupOrder = append(groupOrder, key)
	}

	for index := range len(s.plan.records) {
		s.commandHelp(index, groups)
		s.flagHelp(index, groups)
	}

	publishHelpGroups(s.candidate, groupOrder, groups)
	return nil
}

func (s *staticAcceptance) commandHelp(index int, groups map[helpGroupAcceptanceKey]*helpGroupAcceptanceState) {
	record := s.plan.records[index]
	if record.commandHelpGroupIndex < 0 {
		return
	}
	groupIndex := record.commandHelpGroupIndex
	if groupIndex >= len(s.plan.records) || !s.slots[groupIndex].helpGroupSet {
		panic("cli: command help-group coordinate is unavailable")
	}
	key := s.slots[groupIndex].helpGroupKey
	group := groups[key]
	if group == nil || key.family != helpGroupFamilyCommand {
		panic("cli: command help-group coordinate has invalid family")
	}
	switch record.kind {
	case declarationRecordCommand:
		entries := s.slots[index].commandEntries
		if len(entries) == 0 {
			panic("cli: accepted command has no help entry identity")
		}
		for _, entry := range entries {
			id := entry.id
			if !id.present() {
				panic("cli: accepted command help entry identity is unavailable")
			}
			member := acceptHelpCommandEntry(id)
			group.entries = append(group.entries, member)
		}
	case declarationRecordProvider:
		provider := s.slots[index].provider
		id := provider.id
		if !id.present() {
			panic("cli: accepted provider identity is unavailable")
		}
		member := acceptHelpProviderEntry(id)
		group.entries = append(group.entries, member)
	case declarationRecordHelpGroup:
	default:
		panic("cli: declaration cannot belong to a command help group")
	}
}

func (s *staticAcceptance) flagHelp(index int, groups map[helpGroupAcceptanceKey]*helpGroupAcceptanceState) {
	record := s.plan.records[index]
	if record.flagHelpGroupIndex < 0 {
		return
	}
	groupIndex := record.flagHelpGroupIndex
	if groupIndex >= len(s.plan.records) || !s.slots[groupIndex].helpGroupSet {
		panic("cli: flag help-group coordinate is unavailable")
	}
	key := s.slots[groupIndex].helpGroupKey
	group := groups[key]
	if group == nil || key.family != helpGroupFamilyFlag {
		panic("cli: flag help-group coordinate has invalid family")
	}
	switch record.kind {
	case declarationRecordFlag:
		flag := s.slots[index].flag
		flagID := flag.id
		if !flagID.present() {
			panic("cli: accepted flag identity is unavailable")
		}
		group.flags = append(group.flags, flagID)
	case declarationRecordFlagSpelling, declarationRecordFlagSpellingDirective, declarationRecordHelpGroup:
	default:
		panic("cli: declaration cannot belong to a flag help group")
	}
}

type helpGroupFamily uint8

const (
	helpGroupFamilyUnknown helpGroupFamily = iota
	helpGroupFamilyCommand
	helpGroupFamilyFlag
)

func (f helpGroupFamily) Valid() bool {
	return f == helpGroupFamilyCommand || f == helpGroupFamilyFlag
}

func (o HelpGroupOrder) valid() bool {
	return o == HelpGroupOrderDeclaration || o == HelpGroupOrderName
}

// A help command-group member identifies one accepted command spelling or
// one provider slot. The other identity must be absent.
type helpCommandGroupEntry struct {
	kind     HelpCommandGroupEntryKind
	command  CommandEntryID
	provider CommandProviderID
}

func acceptHelpCommandEntry(entry CommandEntryID) helpCommandGroupEntry {
	if !entry.present() {
		panic("semantic: invalid help command-entry identity")
	}
	groupEntry := helpCommandGroupEntry{
		kind:    HelpCommandGroupEntryCommandEntry,
		command: entry,
	}
	return groupEntry
}

func acceptHelpProviderEntry(provider CommandProviderID) helpCommandGroupEntry {
	if !provider.present() {
		panic("semantic: invalid help provider identity")
	}
	groupEntry := helpCommandGroupEntry{
		kind:     HelpCommandGroupEntryCommandProvider,
		provider: provider,
	}
	return groupEntry
}

func (e helpCommandGroupEntry) CommandEntry() CommandEntryID {
	if e.kind == HelpCommandGroupEntryCommandEntry {
		return e.command
	}
	return 0
}

func (e helpCommandGroupEntry) Provider() CommandProviderID {
	if e.kind == HelpCommandGroupEntryCommandProvider {
		return e.provider
	}
	return 0
}

func (e helpCommandGroupEntry) Valid() bool {
	switch e.kind {
	case HelpCommandGroupEntryCommandEntry:
		commandPresent := e.command.present()
		providerPresent := e.provider.present()
		return commandPresent && !providerPresent
	case HelpCommandGroupEntryCommandProvider:
		commandPresent := e.command.present()
		providerPresent := e.provider.present()
		return providerPresent && !commandPresent
	default:
		return false
	}
}

// A published Help group has exactly one membership language. The authoring
// accumulation state remains separate until group publication.
type (
	helpGroupPayload        interface{ helpGroupPayload() }
	commandHelpGroupPayload struct{ entries []helpCommandGroupEntry }
	flagHelpGroupPayload    struct{ flags []FlagID }
)

func (commandHelpGroupPayload) helpGroupPayload() {}
func (flagHelpGroupPayload) helpGroupPayload()    {}

type helpGroupRecord struct {
	command  CommandID
	profile  GrammarProfileID
	title    string
	order    HelpGroupOrder
	payload  helpGroupPayload
	position declarationPosition
}

func (r helpGroupRecord) Family() helpGroupFamily {
	switch r.payload.(type) {
	case commandHelpGroupPayload:
		return helpGroupFamilyCommand
	case flagHelpGroupPayload:
		return helpGroupFamilyFlag
	default:
		return helpGroupFamilyUnknown
	}
}

func (r helpGroupRecord) Valid() bool {
	if !r.command.present() {
		return false
	}
	family := r.Family()
	if !family.Valid() {
		return false
	}
	if !r.order.valid() {
		return false
	}
	if r.title == "" {
		return false
	}
	switch payload := r.payload.(type) {
	case commandHelpGroupPayload:
		for _, entry := range payload.entries {
			if !entry.Valid() {
				return false
			}
		}
	case flagHelpGroupPayload:
		for _, flag := range payload.flags {
			if !flag.present() {
				return false
			}
		}
	default:
		return false
	}
	return true
}

func (r helpGroupRecord) commandEntries() []helpCommandGroupEntry {
	payload, ok := r.payload.(commandHelpGroupPayload)
	if !ok {
		return nil
	}
	return payload.entries
}

func (r helpGroupRecord) flags() []FlagID {
	payload, ok := r.payload.(flagHelpGroupPayload)
	if !ok {
		return nil
	}
	return payload.flags
}

type helpRequest struct {
	selection CommandSelection

	requestedPath []string
	profiles      map[CommandID]GrammarProfileID
}

type helpAnalysis struct {
	request helpRequest

	states     map[conditionTarget]helpTargetState
	frontier   helpFrontier
	helpGroups []helpGroupRecord
	defaults   map[CommandDefaultID]conditionOutcome
}

type helpTargetState struct {
	available bool
	visible   bool
}

type helpFrontier struct {
	targets map[conditionTarget]struct{}
	flags   []flagGrammar
	forms   []argumentFormGrammar
}

type helpRelevantFacts struct {
	conditions  []conditionPolicyRecord
	defaults    []defaultRecord
	localeFlags []flagRecord
	helpGroups  []helpGroupRecord
}

func (r *runState) help(ctx context.Context, grammar grammarResult) error {
	if r == nil || r.invocation == nil {
		panic("cli: selected Help action has invalid invocation custody")
	}
	operation := r.invocation
	model := operation.analysis.model
	actions, ok := model.IntrinsicActions()
	if !ok {
		panic("cli: selected Help action has no accepted intrinsic actions")
	}
	help := actions.help
	if !help.Valid() {
		panic("cli: selected Help action has no enabled Help renderer")
	}
	if help.disabled {
		panic("cli: selected Help action has no enabled Help renderer")
	}
	request := deriveHelpRequest(model, grammar)
	return operation.showHelp(ctx, r.stdout, grammar, request, help.Render)
}

func deriveHelpRequest(model *model, grammar grammarResult) helpRequest {
	if !grammar.Selection.Selected.present() || grammar.Selection.ActionKind != intrinsicActionHelp {
		panic("cli: Help request requires an authoritative Help selection")
	}
	profiles := make(map[CommandID]GrammarProfileID, len(grammar.SelectedProfiles))
	maps.Copy(profiles, grammar.SelectedProfiles)
	selection := grammar.Selection.public()
	requestedPath := helpRequestedPath(model, grammar)
	request := helpRequest{
		selection:     selection,
		requestedPath: requestedPath,
		profiles:      profiles,
	}
	return request
}

func (op *invocation) showHelp(ctx context.Context, stdout io.Writer, grammar grammarResult, request helpRequest, renderer HelpRenderer) error {
	if stdout == nil {
		panic("cli: Help selected without an output writer")
	}
	if renderer == nil {
		panic("cli: accepted Help action has no Help renderer")
	}

	analysis, err := op.analyzeHelp(ctx, grammar, request)
	if err != nil {
		return err
	}

	values := op.analysis.dependencySnapshot()
	locale, err := op.selectHelpLocale(grammar, values)
	if err != nil {
		return err
	}
	op.FinalizeFrameworkPresentationLocale(string(locale))

	page, err := op.buildHelpPage(grammar, analysis, locale)
	if err != nil {
		return err
	}

	format := textFormatForWriter(stdout)
	text, err := renderer(ctx, page, format)
	if err != nil {
		failure := helpRenderError{
			cause: err,
		}
		presentation := op.FrameworkPresentation()
		report := payload{
			Presentation: presentation,
			Diagnostics: []diagnostic{{
				Code:             string(DiagnosticHelpRenderingFailure),
				Message:          "help rendering failure",
				FrameworkMessage: true,
			}},
		}
		return retainDiagnosticFailure(report, failure)
	}
	return writeFrameworkOutput(op, stdout, text, "help")
}

func (op *invocation) analyzeHelp(ctx context.Context, grammar grammarResult, request helpRequest) (helpAnalysis, error) {
	var result helpAnalysis
	if op == nil || op.analysis == nil {
		panic("cli: Help analysis requires an invocation analysis")
	}
	if request.selection.Selected != grammar.Selection.Selected {
		panic("cli: Help request does not match authoritative grammar selection")
	}

	if err := op.settleHelpNamespace(ctx, grammar, request); err != nil {
		return result, err
	}

	model := op.analysis.model
	frontier, ok := buildHelpFrontier(model, grammar)
	if !ok {
		panic("cli: authoritative Help target has no Help frontier")
	}
	availability := helpGrammarAvailability(grammar)
	facts := collectHelpRelevantFacts(model, grammar, frontier, op.input.locale == "")
	requirements := helpSemanticRequirements(model, facts, grammar, frontier, availability)
	values, err := op.settleDependencies(ctx, grammar, requirements)
	if err != nil {
		return result, err
	}

	states := evaluateHelpTargetStates(model, facts.conditions, grammar, frontier, availability, values)
	if _, ok := states[commandConditionTarget(request.selection.Selected)]; !ok {
		panic("cli: completed Help analysis lost its authoritative target")
	}
	defaults := evaluateHelpDefaultOutcomes(facts.defaults, grammar, request.selection.Selected, values)

	result = helpAnalysis{
		request:    request,
		states:     states,
		frontier:   frontier,
		helpGroups: facts.helpGroups,
		defaults:   defaults,
	}
	return result, nil
}

func (op *invocation) settleHelpNamespace(ctx context.Context, grammar grammarResult, request helpRequest) error {
	model := op.analysis.model
	records := providerRecordsForOwner(model, request.selection.Selected)
	providers := effectiveProviderRecords(records, request.selection.Selected, request.profiles)
	if len(providers) == 0 {
		return nil
	}
	dependencies := providerDependencyUnion(providers)
	if len(dependencies) != 0 {
		if _, err := op.settleDependencies(ctx, grammar, dependencies); err != nil {
			return err
		}
	}

	demand := grammarNamespaceDemand{
		Command: request.selection.Selected,
		Grammar: grammar,
	}
	namespace := op.analysis.namespace(ctx, op, demand)
	if err := op.supplyFailure(); err != nil {
		return err
	}
	namespaces := op.analysis.providers.outcomes()
	materializationFailure := op.materializationFailure(namespaces)
	if materializationFailure != nil {
		return materializationFailure
	}
	if !namespace.Complete {
		outcome, ok := namespaces[request.selection.Selected]
		if !ok {
			panic("cli: incomplete Help provider namespace has no outcome")
		}
		var blocked []ValueID
		for _, provider := range outcome.results {
			for _, destination := range provider.blockedBy {
				blocked = appendUniqueDestination(blocked, destination)
			}
		}
		if len(blocked) == 0 {
			panic("cli: incomplete Help provider namespace has no blocking dependency")
		}
		dependencySnapshot := op.analysis.dependencySnapshot()
		return blockedDependencyFailure(op, op.analysis.model, dependencySnapshot, blocked)
	}
	return nil
}

func helpGrammarAvailability(grammar grammarResult) map[conditionTarget]conditionOutcome {
	var availability map[conditionTarget]conditionOutcome
	for _, observation := range grammar.Conditions {
		if observation.Effect != ConditionEffectAvailability {
			continue
		}
		if availability == nil {
			availability = make(map[conditionTarget]conditionOutcome)
		}
		availability[observation.Target] = observation.Outcome
	}
	return availability
}

func buildHelpFrontier(model *model, grammar grammarResult) (helpFrontier, bool) {
	grammarModel, ok := model.EffectiveGrammar()
	if !ok {
		return helpFrontier{}, false
	}
	frontier := helpFrontier{
		targets: make(map[conditionTarget]struct{}),
	}
	target := grammar.Selection.Selected
	frontier.targets[commandConditionTarget(target)] = struct{}{}

	for _, entry := range grammarModel.CommandEntries(target) {
		if !entry.enabled || !grammarProfileApplies(grammar.SelectedProfiles, target, entry.profile) {
			continue
		}
		frontier.targets[commandConditionTarget(entry.target)] = struct{}{}
	}
	for _, command := range grammar.Selection.Path {
		for _, flag := range grammarModel.Flags(command) {
			if !flag.Enabled() || !grammarProfileApplies(grammar.SelectedProfiles, command, flag.profile) {
				continue
			}
			if command != target && flag.placement != FlagPlacementSubtree {
				continue
			}
			frontier.flags = append(frontier.flags, flag)
			frontier.targets[flagConditionTarget(flag.id)] = struct{}{}
		}
	}
	for _, form := range grammarModel.ArgumentForms(target) {
		if !form.enabled || !grammarProfileApplies(grammar.SelectedProfiles, target, form.profile) {
			continue
		}
		frontier.forms = append(frontier.forms, form)
		frontier.targets[argumentFormConditionTarget(form.id)] = struct{}{}
		for _, term := range form.terms {
			if !term.Enabled() {
				continue
			}
			frontier.targets[argumentTermConditionTarget(term.id)] = struct{}{}
		}
	}
	return frontier, true
}

func collectHelpRelevantFacts(model *model, grammar grammarResult, frontier helpFrontier, includeLocaleSelector bool) helpRelevantFacts {
	owners := make(map[CommandID]struct{})
	for target := range frontier.targets {
		owner := structuralConditionOwner(model, target)
		if owner.present() {
			owners[owner] = struct{}{}
		}
	}
	conditionOwners := make([]CommandID, 0, len(owners))
	for owner := range owners {
		conditionOwners = append(conditionOwners, owner)
	}
	conditions := model.ConditionPoliciesForCommandsOrdered(conditionOwners)

	defaults := model.DefaultsForParent(grammar.Selection.Selected)
	var localeFlags []flagRecord
	if includeLocaleSelector {
		for _, command := range grammar.Selection.Path {
			commandFlags := model.FlagsForCommand(command)
			localeFlags = append(localeFlags, commandFlags...)
		}
		compareLocaleFlags := func(left, right flagRecord) int {
			return cmp.Compare(left.meta.position, right.meta.position)
		}
		slices.SortStableFunc(localeFlags, compareLocaleFlags)
	}
	helpGroups := model.HelpGroupsForCommand(grammar.Selection.Selected)
	result := helpRelevantFacts{
		conditions:  conditions,
		defaults:    defaults,
		localeFlags: localeFlags,
		helpGroups:  helpGroups,
	}

	return result
}

func helpSemanticRequirements(model *model, facts helpRelevantFacts, grammar grammarResult, frontier helpFrontier, availability map[conditionTarget]conditionOutcome) []dependencyRequirement {
	var requirements requirementSet
	for _, record := range facts.conditions {
		if _, relevant := frontier.targets[record.target]; !relevant {
			continue
		}
		owner := structuralConditionOwner(model, record.target)
		if !grammarProfileApplies(grammar.SelectedProfiles, owner, record.profile) {
			continue
		}
		if record.effect == ConditionEffectAvailability {
			if _, alreadySettled := availability[record.target]; alreadySettled {
				continue
			}
		} else if record.effect != ConditionEffectVisibility {
			continue
		}
		for _, dependency := range record.condition.Dependencies() {
			requirement := acceptDependencyRequirement(dependency, false)
			requirements.add(requirement)
		}
	}
	for _, record := range facts.defaults {
		if record.parent != grammar.Selection.Selected ||
			!grammarProfileApplies(grammar.SelectedProfiles, record.parent, record.meta.profile) {
			continue
		}
		condition, present := record.Condition()
		if !present {
			continue
		}
		for _, dependency := range condition.Dependencies() {
			requirement := acceptDependencyRequirement(dependency, false)
			requirements.add(requirement)
		}
	}
	for _, flag := range facts.localeFlags {
		if !flag.localeSelector ||
			!grammarProfileApplies(grammar.SelectedProfiles, flag.command, flag.meta.profile) {
			continue
		}
		requirement := acceptDependencyRequirement(flag.destination, true)
		requirements.add(requirement)
	}
	return requirements.items
}

func evaluateHelpTargetStates(model *model, conditions []conditionPolicyRecord, grammar grammarResult, frontier helpFrontier, availability map[conditionTarget]conditionOutcome, values valueAnalysis) map[conditionTarget]helpTargetState {
	states := make(map[conditionTarget]helpTargetState, len(frontier.targets))
	for target := range frontier.targets {
		states[target] = helpTargetState{
			available: true,
			visible:   true,
		}
	}
	for _, record := range conditions {
		state, relevant := states[record.target]
		if !relevant {
			continue
		}
		owner := structuralConditionOwner(model, record.target)
		if !grammarProfileApplies(grammar.SelectedProfiles, owner, record.profile) {
			continue
		}
		var outcome conditionOutcome
		switch record.effect {
		case ConditionEffectAvailability:
			var ok bool
			outcome, ok = availability[record.target]
			if !ok {
				outcome = evaluateCondition(record.condition, values)
			}
		case ConditionEffectVisibility:
			outcome = evaluateCondition(record.condition, values)
		default:
			continue
		}
		switch outcome {
		case conditionOutcomeSatisfied:
		case conditionOutcomeUnsatisfied:
			if record.effect == ConditionEffectAvailability {
				state.available = false
				state.visible = false
			} else {
				state.visible = false
			}
		case conditionOutcomeBlocked,
			conditionOutcomeUnsupported,
			conditionOutcomeUnknown:
			panic("cli: completed Help condition analysis is incomplete")
		default:
			panic("cli: completed Help condition analysis has invalid outcome")
		}
		states[record.target] = state
	}
	return states
}

func evaluateHelpDefaultOutcomes(defaults []defaultRecord, grammar grammarResult, target CommandID, values valueAnalysis) map[CommandDefaultID]conditionOutcome {
	var result map[CommandDefaultID]conditionOutcome
	for _, record := range defaults {
		if record.parent != target || !grammarProfileApplies(grammar.SelectedProfiles, target, record.meta.profile) {
			continue
		}
		outcome := conditionOutcomeSatisfied
		if condition, present := record.Condition(); present {
			outcome = evaluateCondition(condition, values)
		}
		switch outcome {
		case conditionOutcomeSatisfied, conditionOutcomeUnsatisfied:
		case conditionOutcomeBlocked,
			conditionOutcomeUnsupported,
			conditionOutcomeUnknown:
			panic("cli: completed Help default analysis is incomplete")
		default:
			panic("cli: completed Help default analysis has invalid outcome")
		}
		if result == nil {
			result = make(map[CommandDefaultID]conditionOutcome)
		}
		result[record.meta.id] = outcome
	}
	return result
}

func helpDefaultTargets(model *model, target CommandID, profiles map[CommandID]GrammarProfileID, outcomes map[CommandDefaultID]conditionOutcome) map[CommandID]struct{} {
	var result map[CommandID]struct{}
	for _, record := range model.DefaultsForParent(target) {
		if !grammarProfileApplies(profiles, target, record.meta.profile) {
			continue
		}
		outcome, ok := outcomes[record.meta.id]
		if !ok {
			panic("cli: completed Help analysis is missing a default outcome")
		}
		if outcome != conditionOutcomeSatisfied {
			continue
		}
		if result == nil {
			result = make(map[CommandID]struct{})
		}
		result[record.target] = struct{}{}
	}
	return result
}

func (op *invocation) selectHelpLocale(grammar grammarResult, values valueAnalysis) (Locale, error) {
	model := op.analysis.model
	selector := Locale("")
	if op.input.locale == "" {
		var err error
		selector, err = resolvedLocaleSelector(model, grammar, values)
		if err != nil {
			presentation := op.FrameworkPresentation()
			localeReport := payload{
				Presentation: presentation,
				Diagnostics: []diagnostic{{
					Code:             string(DiagnosticInvalidValue),
					Message:          "invalid locale selector",
					FrameworkMessage: true,
				}},
			}
			failure := retainDiagnosticFailure(localeReport, err)
			return "", failure
		}
	}
	application := model.Application()
	locale, err := selectEffectiveLocale(string(op.input.locale), string(selector), application.localization.source)
	if err != nil {
		presentation := op.FrameworkPresentation()
		localeReport := payload{
			Presentation: presentation,
			Diagnostics: []diagnostic{{
				Code:             string(DiagnosticInvalidValue),
				Message:          "invalid invocation locale",
				FrameworkMessage: true,
			}},
		}
		failure := retainDiagnosticFailure(localeReport, err)
		return "", failure
	}
	return Locale(locale), nil
}

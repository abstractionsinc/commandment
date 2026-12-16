package cli

import (
	"slices"
	"sync"
)

type lexicalNamespaceKey struct {
	frontier int
	command  CommandID
	profile  GrammarProfileID
}

type commandLexicalMember struct {
	name      string
	entry     commandEntryGrammar
	action    actionCommandGrammar
	lifecycle LifecycleState
}

type commandLexicalNamespace struct {
	entries      []commandEntryGrammar
	actions      []actionCommandGrammar
	entryMembers []commandLexicalMember
	members      []commandLexicalMember
	exactEntries map[string][]int
	exact        map[string][]int
}

type flagLexicalNamespace struct {
	flags   []flagGrammar
	actions []semanticActionFlagGrammar
}

type analysisOperationGrammarScope struct {
	operation  *invocation
	analysis   *branch
	base       grammarView
	generation int
	selected   map[CommandID]GrammarProfileID
}

func analysisEffectiveGrammar(operation *invocation, analysis *branch, base grammarView, generation int, selected map[CommandID]GrammarProfileID) grammarView {
	if operation == nil {
		panic("cli: invalid operation grammar scope")
	}
	if analysis == nil {
		panic("cli: invalid operation grammar scope")
	}
	if base == nil {
		panic("cli: invalid operation grammar scope")
	}
	result := analysisOperationGrammarScope{
		operation:  operation,
		analysis:   analysis,
		base:       base,
		generation: generation,
		selected:   selected,
	}

	return result
}

func (s analysisOperationGrammarScope) lexicalNamespaceKey(command CommandID) lexicalNamespaceKey {
	result := lexicalNamespaceKey{
		frontier: s.generation,
		command:  command,
		profile:  s.selected[command],
	}
	return result
}

func (s analysisOperationGrammarScope) commandLexicalNamespace(parent CommandID) *commandLexicalNamespace {
	build := func() *commandLexicalNamespace {
		entries, actions := lifecycleOwnedCommandGrammar(s.analysis, s.base, s.selected, parent)
		dialect, ok := s.Dialect(parent)
		if !ok {
			namespace := &commandLexicalNamespace{
				entries: entries,
				actions: actions,
			}
			return namespace
		}
		mode := dialect.commandNormalization
		commandEntries := s.base.CommandEntries(parent)
		canonicalLifecycles := s.analysis.model.canonicalLifecycles(commandEntries)
		namespace := &commandLexicalNamespace{
			entries:      entries,
			actions:      actions,
			exactEntries: make(map[string][]int),
			exact:        make(map[string][]int),
		}
		for _, entry := range entries {
			name, valid := normalizeName(mode, entry.name)
			if !valid {
				continue
			}
			life, ok := s.analysis.model.entryLifecycle(s.base, entry, canonicalLifecycles)
			state := LifecycleStateUnknown
			if ok {
				release := s.operation.program.Application().release
				state, _ = evaluateLifecycle(release, life, "")
			}
			member := commandLexicalMember{
				name:      name,
				entry:     entry,
				lifecycle: state,
			}
			namespace.entryMembers = append(namespace.entryMembers, member)
			namespace.members = append(namespace.members, member)
			namespace.exactEntries[name] = append(namespace.exactEntries[name], len(namespace.entryMembers)-1)
			namespace.exact[name] = append(namespace.exact[name], len(namespace.members)-1)
		}
		for _, action := range actions {
			name, valid := normalizeName(mode, action.name)
			if !valid {
				continue
			}
			release := s.operation.program.Application().release
			lifecycle := actionLifecycle(s.analysis, action.id)
			state, _ := evaluateLifecycle(release, lifecycle, "")
			member := commandLexicalMember{
				name:      name,
				action:    action,
				lifecycle: state,
			}
			namespace.members = append(namespace.members, member)
			namespace.exact[name] = append(namespace.exact[name], len(namespace.members)-1)
		}
		return namespace
	}
	namespaceKey := s.lexicalNamespaceKey(parent)
	return s.analysis.grammar.commandNamespace(namespaceKey, build)
}

func (s analysisOperationGrammarScope) flagLexicalNamespace(command CommandID) *flagLexicalNamespace {
	build := func() *flagLexicalNamespace {
		flags, actions := lifecycleOwnedFlagGrammar(s.analysis, s.base, s.selected, command)
		namespace := &flagLexicalNamespace{
			flags:   flags,
			actions: actions,
		}
		return namespace
	}
	namespaceKey := s.lexicalNamespaceKey(command)
	return s.analysis.grammar.flagNamespace(namespaceKey, build)
}

func (s analysisOperationGrammarScope) Root() CommandID { return s.base.Root() }

func (s analysisOperationGrammarScope) Dialect(command CommandID) (dialect, bool) {
	if profile := s.selected[command]; profile.present() {
		if dialect, ok := s.base.ProfileDialect(profile); ok {
			return dialect, true
		}
	}
	return s.base.Dialect(command)
}

func (s analysisOperationGrammarScope) ProfileDialect(profile GrammarProfileID) (dialect, bool) {
	return s.base.ProfileDialect(profile)
}

func (s analysisOperationGrammarScope) Profiles(command CommandID) []GrammarProfileID {
	return s.base.Profiles(command)
}

func (s analysisOperationGrammarScope) CommandEntries(parent CommandID) []commandEntryGrammar {
	namespace := s.commandLexicalNamespace(parent)
	return append([]commandEntryGrammar(nil), namespace.entries...)
}

func (s analysisOperationGrammarScope) ActionCommands(parent CommandID) []actionCommandGrammar {
	namespace := s.commandLexicalNamespace(parent)
	return append([]actionCommandGrammar(nil), namespace.actions...)
}

func (s analysisOperationGrammarScope) ActionFlags(command CommandID) []semanticActionFlagGrammar {
	namespace := s.flagLexicalNamespace(command)
	return append([]semanticActionFlagGrammar(nil), namespace.actions...)
}

func (s analysisOperationGrammarScope) Flags(command CommandID) []flagGrammar {
	namespace := s.flagLexicalNamespace(command)
	return append([]flagGrammar(nil), namespace.flags...)
}

func (s analysisOperationGrammarScope) ArgumentForms(command CommandID) []argumentFormGrammar {
	forms := s.base.ArgumentForms(command)
	result := make([]argumentFormGrammar, 0, len(forms))
	for _, form := range forms {
		if form.profile.present() && s.selected[command] != form.profile {
			continue
		}
		state := argumentFormLifecycleState(s.analysis, form.id)
		if state == LifecycleStateNotIntroduced || state == LifecycleStateRemoved {
			form.enabled = false
			result = append(result, form)
			continue
		}
		terms := form.Terms()
		for i := range terms {
			state := argumentTermLifecycleState(s.analysis, terms[i].id)
			if state == LifecycleStateNotIntroduced || state == LifecycleStateRemoved {
				terms[i].disabled = true
			}
		}
		form.terms = terms
		result = append(result, form)
	}
	return result
}

type availabilityGrammar struct {
	base          grammarView
	commands      map[CommandID]bool
	flags         map[FlagID]bool
	argumentForms map[ArgumentFormID]bool
	argumentTerms map[ArgumentTermID]bool
}

func (g availabilityGrammar) Root() CommandID { return g.base.Root() }

func (g availabilityGrammar) Dialect(command CommandID) (dialect, bool) {
	return g.base.Dialect(command)
}

func (g availabilityGrammar) ProfileDialect(profile GrammarProfileID) (dialect, bool) {
	return g.base.ProfileDialect(profile)
}

func (g availabilityGrammar) Profiles(command CommandID) []GrammarProfileID {
	return g.base.Profiles(command)
}

func (g availabilityGrammar) CommandEntries(parent CommandID) []commandEntryGrammar {
	entries := g.base.CommandEntries(parent)
	if len(g.commands) == 0 {
		return entries
	}
	for i := range entries {
		if enabled, ok := g.commands[entries[i].target]; ok && !enabled {
			entries[i].enabled = false
		}
	}
	return entries
}

func (g availabilityGrammar) ActionCommands(parent CommandID) []actionCommandGrammar {
	return g.base.ActionCommands(parent)
}

func (g availabilityGrammar) ActionFlags(command CommandID) []semanticActionFlagGrammar {
	return g.base.ActionFlags(command)
}

func (g availabilityGrammar) Flags(command CommandID) []flagGrammar {
	flags := g.base.Flags(command)
	if len(g.flags) == 0 {
		return flags
	}
	for i := range flags {
		if enabled, ok := g.flags[flags[i].id]; ok && !enabled {
			flags[i].disabled = true
		}
	}
	return flags
}

func (g availabilityGrammar) ArgumentForms(command CommandID) []argumentFormGrammar {
	forms := g.base.ArgumentForms(command)
	if len(g.argumentForms) == 0 && len(g.argumentTerms) == 0 {
		return forms
	}
	for i := range forms {
		if enabled, ok := g.argumentForms[forms[i].id]; ok && !enabled {
			forms[i].enabled = false
		}
		terms := forms[i].Terms()
		var changed bool
		for j := range terms {
			if enabled, ok := g.argumentTerms[terms[j].id]; ok && !enabled {
				terms[j].disabled = true
				changed = true
			}
		}
		if changed {
			forms[i].terms = terms
		}
	}
	return forms
}

// scope returns the bounded operation grammar read surface for
// the supplied selected-profile state. The returned reader is a lightweight
// view; it owns no publication or parser state.
func operationGrammarScope(operation *invocation, analysis *branch, selected map[CommandID]GrammarProfileID) (grammarView, bool) {
	if operation == nil {
		return nil, false
	}
	if analysis == nil {
		return nil, false
	}
	if analysis.model == nil {
		return nil, false
	}
	base, generation, ok := analysis.model.GrammarSnapshot()
	if !ok {
		return nil, false
	}
	return analysisEffectiveGrammar(operation, analysis, base, generation, selected), true
}

const (
	keyedDestinationDomainUseCapacity = 2

	builtinValueLanguageNameBool   = "bool"
	builtinValueLanguageNameInt    = "int"
	builtinValueLanguageNameUint   = "uint"
	builtinValueLanguageNameString = "string"
)

// CountRange describes a bounded or unbounded count accepted by argument and flag grammar.
// Construct valid ranges with Count; the zero value is not a declared count range.
type CountRange struct {
	minimum   int
	maximum   int
	unbounded bool
	valid     bool
}

// countConstructors is the stateless namespace behind Count and constructs validated count ranges.
type countConstructors struct{}

// Count provides constructors for valid CountRange values.
var Count countConstructors

// Exactly returns a range that accepts exactly n items.
func (countConstructors) Exactly(n int) CountRange {
	return boundedCountRange(n, n)
}

// Between returns an inclusive bounded range from minimum through maximum.
func (countConstructors) Between(minimum, maximum int) CountRange {
	return boundedCountRange(minimum, maximum)
}

// AtLeast returns a range with minimum and no upper bound.
func (countConstructors) AtLeast(minimum int) CountRange {
	return unboundedCountRange(minimum)
}

// AtMost returns a range from zero through maximum.
func (countConstructors) AtMost(maximum int) CountRange {
	return boundedCountRange(0, maximum)
}

// Optional returns the zero-or-one range.
func (countConstructors) Optional() CountRange { return boundedCountRange(0, 1) }

// OneOrMore returns a range requiring at least one item.
func (countConstructors) OneOrMore() CountRange { return unboundedCountRange(1) }

// ZeroOrMore returns an unbounded range beginning at zero.
func (countConstructors) ZeroOrMore() CountRange { return unboundedCountRange(0) }

func boundedCountRange(minimum, maximum int) CountRange {
	if minimum < 0 || maximum < 0 || maximum < minimum {
		return CountRange{}
	}
	countRange := CountRange{
		minimum: minimum,
		maximum: maximum,
		valid:   true,
	}

	return countRange
}

func unboundedCountRange(minimum int) CountRange {
	if minimum < 0 {
		return CountRange{}
	}
	countRange := CountRange{
		minimum:   minimum,
		unbounded: true,
		valid:     true,
	}

	return countRange
}

// Minimum returns the inclusive minimum count.
func (c CountRange) Minimum() int { return c.minimum }

// Maximum returns the inclusive maximum count and reports false when the range is unbounded.
func (c CountRange) Maximum() (int, bool) {
	if c.unbounded {
		return 0, false
	}
	return c.maximum, true
}

// Unbounded reports whether the range has no maximum.
func (c CountRange) Unbounded() bool { return c.unbounded }

// semanticCountRange is a validated bounded-or-unbounded structural cardinality.
type semanticCountRange struct {
	minimum   int
	maximum   int
	unbounded bool
}

func boundedCount(minimum, maximum int) semanticCountRange {
	if minimum < 0 || maximum < minimum {
		panic("semantic: invalid bounded count")
	}
	count := semanticCountRange{
		minimum: minimum,
		maximum: maximum,
	}
	return count
}

func unboundedCount(minimum int) semanticCountRange {
	if minimum < 0 {
		panic("semantic: invalid unbounded count")
	}
	count := semanticCountRange{
		minimum:   minimum,
		unbounded: true,
	}
	return count
}

func (c semanticCountRange) Maximum() (int, bool) { return c.maximum, !c.unbounded }

func (c semanticCountRange) valid() bool {
	if c.minimum < 0 {
		return false
	}
	return c.unbounded || c.maximum >= c.minimum
}

// grammarInput is immutable-constructor input for the static compiled grammar.
// The grammar is a semantic partition of the model, not a second command tree.
type grammarInput struct {
	Root            CommandID
	Dialects        map[CommandID]dialect
	ProfileDialects map[GrammarProfileID]dialect
	ProfileCommands map[GrammarProfileID]CommandID
	ProfileOrder    []GrammarProfileID
	CommandEntries  []commandEntryGrammar
	ActionCommands  []actionCommandGrammar
	ActionFlags     []semanticActionFlagGrammar
	Flags           []flagGrammar
	ArgumentForms   []argumentFormGrammar
}

// grammarView is the bounded read contract shared by immutable static
// grammar and operation-local effective grammar facets. It intentionally omits
// whole-family accessors so bounded consumers do not require whole-state
// reconstruction.
type grammarView interface {
	Root() CommandID
	Dialect(command CommandID) (dialect, bool)
	ProfileDialect(profile GrammarProfileID) (dialect, bool)
	Profiles(command CommandID) []GrammarProfileID
	CommandEntries(command CommandID) []commandEntryGrammar
	ActionCommands(command CommandID) []actionCommandGrammar
	ActionFlags(command CommandID) []semanticActionFlagGrammar
	Flags(command CommandID) []flagGrammar
	ArgumentForms(command CommandID) []argumentFormGrammar
}

type grammarModel struct {
	root                 CommandID
	dialects             map[CommandID]dialect
	profileDialects      map[GrammarProfileID]dialect
	profilesByCommand    map[CommandID][]GrammarProfileID
	commandEntries       []commandEntryGrammar
	actionCommands       []actionCommandGrammar
	actionFlags          []semanticActionFlagGrammar
	flags                []flagGrammar
	argumentForms        []argumentFormGrammar
	entriesByParent      map[CommandID][]commandEntryGrammar
	actionsByParent      map[CommandID][]actionCommandGrammar
	actionFlagsByCommand map[CommandID][]semanticActionFlagGrammar
	flagsByCommand       map[CommandID][]flagGrammar
	formsByCommand       map[CommandID][]argumentFormGrammar
}

func acceptGrammarModel(input grammarInput) grammarModel {
	if !input.Root.present() {
		panic("semantic: invalid grammar root")
	}
	flags := cloneFlagGrammars(input.Flags)
	argumentForms := cloneArgumentFormGrammars(input.ArgumentForms)
	model := grammarModel{
		root:                 input.Root,
		dialects:             make(map[CommandID]dialect, len(input.Dialects)),
		profileDialects:      make(map[GrammarProfileID]dialect, len(input.ProfileDialects)),
		profilesByCommand:    make(map[CommandID][]GrammarProfileID),
		commandEntries:       append([]commandEntryGrammar(nil), input.CommandEntries...),
		actionCommands:       append([]actionCommandGrammar(nil), input.ActionCommands...),
		actionFlags:          append([]semanticActionFlagGrammar(nil), input.ActionFlags...),
		flags:                flags,
		argumentForms:        argumentForms,
		entriesByParent:      make(map[CommandID][]commandEntryGrammar),
		actionsByParent:      make(map[CommandID][]actionCommandGrammar),
		actionFlagsByCommand: make(map[CommandID][]semanticActionFlagGrammar),
		flagsByCommand:       make(map[CommandID][]flagGrammar),
		formsByCommand:       make(map[CommandID][]argumentFormGrammar),
	}
	for id, dialect := range input.Dialects {
		if !id.present() {
			panic("semantic: invalid dialect command identity")
		}
		model.dialects[id] = cloneDialect(dialect)
	}
	for id, dialect := range input.ProfileDialects {
		if !id.present() {
			panic("semantic: invalid grammar-profile identity")
		}
		model.profileDialects[id] = cloneDialect(dialect)
	}
	seenProfiles := make(map[CommandID]map[GrammarProfileID]struct{})
	addProfile := func(command CommandID, profile GrammarProfileID) {
		if !profile.present() {
			return
		}
		seen := seenProfiles[command]
		if seen == nil {
			seen = make(map[GrammarProfileID]struct{})
			seenProfiles[command] = seen
		}
		if _, exists := seen[profile]; exists {
			return
		}
		seen[profile] = struct{}{}
		model.profilesByCommand[command] = append(model.profilesByCommand[command], profile)
	}
	seenProfileOrder := make(map[GrammarProfileID]struct{}, len(input.ProfileOrder))
	for _, profile := range input.ProfileOrder {
		command, ok := input.ProfileCommands[profile]
		if !profile.present() {
			panic("semantic: invalid grammar-profile command")
		}
		if !ok {
			panic("semantic: invalid grammar-profile command")
		}
		if !command.present() {
			panic("semantic: invalid grammar-profile command")
		}
		if _, ok := model.profileDialects[profile]; !ok {
			panic("semantic: grammar-profile command without dialect")
		}
		if _, duplicate := seenProfileOrder[profile]; duplicate {
			panic("semantic: duplicate grammar-profile order")
		}
		seenProfileOrder[profile] = struct{}{}
		addProfile(command, profile)
	}
	if len(seenProfileOrder) != len(input.ProfileCommands) || len(seenProfileOrder) != len(input.ProfileDialects) {
		panic("semantic: incomplete grammar-profile order")
	}
	for _, entry := range model.commandEntries {
		model.entriesByParent[entry.parent] = append(model.entriesByParent[entry.parent], entry)
		addProfile(entry.parent, entry.profile)
	}
	for _, action := range model.actionCommands {
		model.actionsByParent[action.parent] = append(model.actionsByParent[action.parent], action)
	}
	for _, action := range model.actionFlags {
		model.actionFlagsByCommand[action.parent] = append(model.actionFlagsByCommand[action.parent], action)
	}
	for _, flag := range model.flags {
		model.flagsByCommand[flag.command] = append(model.flagsByCommand[flag.command], flag)
		addProfile(flag.command, flag.profile)
	}
	for _, form := range model.argumentForms {
		model.formsByCommand[form.command] = append(model.formsByCommand[form.command], form)
		addProfile(form.command, form.profile)
	}
	return model
}

func cloneDialect(dialect dialect) dialect {
	result := dialect
	result.endOfOptions = append([]string(nil), dialect.endOfOptions...)
	return result
}

func (g grammarModel) Valid() bool { return g.root.present() }

func (g grammarModel) Root() CommandID { return g.root }

func (g grammarModel) Dialect(command CommandID) (dialect, bool) {
	dialect, ok := g.dialects[command]
	return cloneDialect(dialect), ok
}

func (g grammarModel) ProfileDialect(profile GrammarProfileID) (dialect, bool) {
	dialect, ok := g.profileDialects[profile]
	return cloneDialect(dialect), ok
}

func (g grammarModel) Profiles(command CommandID) []GrammarProfileID {
	return append([]GrammarProfileID(nil), g.profilesByCommand[command]...)
}

func (g grammarModel) CommandEntries(parent CommandID) []commandEntryGrammar {
	return append([]commandEntryGrammar(nil), g.entriesByParent[parent]...)
}

func (g grammarModel) ActionCommands(parent CommandID) []actionCommandGrammar {
	return append([]actionCommandGrammar(nil), g.actionsByParent[parent]...)
}

func (g grammarModel) ActionFlags(command CommandID) []semanticActionFlagGrammar {
	return append([]semanticActionFlagGrammar(nil), g.actionFlagsByCommand[command]...)
}

func (g grammarModel) Flags(command CommandID) []flagGrammar {
	return append([]flagGrammar(nil), g.flagsByCommand[command]...)
}

func (g grammarModel) ArgumentForms(command CommandID) []argumentFormGrammar {
	return append([]argumentFormGrammar(nil), g.formsByCommand[command]...)
}

type providerGrammarValue[T any] struct {
	frontier int
	value    T
}

type providerGrammarIndex struct {
	dialects        map[CommandID][]providerGrammarValue[dialect]
	profileDialects map[GrammarProfileID][]providerGrammarValue[dialect]
	profiles        map[CommandID][]providerGrammarValue[GrammarProfileID]
	commandEntries  map[CommandID][]providerGrammarValue[commandEntryGrammar]
	actionCommands  map[CommandID][]providerGrammarValue[actionCommandGrammar]
	actionFlags     map[CommandID][]providerGrammarValue[semanticActionFlagGrammar]
	flags           map[CommandID][]providerGrammarValue[flagGrammar]
	argumentForms   map[CommandID][]providerGrammarValue[argumentFormGrammar]
}

func (i *providerGrammarIndex) empty() bool {
	return i.dialects == nil &&
		i.profileDialects == nil &&
		i.profiles == nil &&
		i.commandEntries == nil &&
		i.actionCommands == nil &&
		i.actionFlags == nil &&
		i.flags == nil &&
		i.argumentForms == nil
}

func appendProviderGrammarValue[K comparable, T any](index map[K][]providerGrammarValue[T], key K, frontier int, value T) map[K][]providerGrammarValue[T] {
	if index == nil {
		index = make(map[K][]providerGrammarValue[T])
	}
	index[key] = append(index[key], providerGrammarValue[T]{
		frontier: frontier,
		value:    value,
	})
	return index
}

func (i *providerGrammarIndex) add(delta grammarDelta, frontier int) {
	if i == nil {
		return
	}
	if frontier <= 0 {
		return
	}
	if delta.Empty() {
		return
	}
	input := delta.Input()
	for command, dialect := range input.Dialects {
		i.dialects = appendProviderGrammarValue(i.dialects, command, frontier, dialect)
	}
	for profile, dialect := range input.ProfileDialects {
		i.profileDialects = appendProviderGrammarValue(i.profileDialects, profile, frontier, dialect)
	}
	for _, profile := range input.ProfileOrder {
		command, ok := input.ProfileCommands[profile]
		if ok {
			i.profiles = appendProviderGrammarValue(i.profiles, command, frontier, profile)
		}
	}
	for _, entry := range input.CommandEntries {
		i.commandEntries = appendProviderGrammarValue(i.commandEntries, entry.parent, frontier, entry)
	}
	for _, action := range input.ActionCommands {
		i.actionCommands = appendProviderGrammarValue(i.actionCommands, action.parent, frontier, action)
	}
	for _, action := range input.ActionFlags {
		i.actionFlags = appendProviderGrammarValue(i.actionFlags, action.parent, frontier, action)
	}
	for _, flag := range input.Flags {
		i.flags = appendProviderGrammarValue(i.flags, flag.command, frontier, flag)
	}
	for _, form := range input.ArgumentForms {
		i.argumentForms = appendProviderGrammarValue(i.argumentForms, form.command, frontier, form)
	}
}

func providerGrammarLatest[T any](values []providerGrammarValue[T], frontier int) (T, bool) {
	for _, value := range slices.Backward(values) {
		if value.frontier <= frontier {
			return value.value, true
		}
	}
	var zero T
	return zero, false
}

func providerGrammarList[T any](base []T, values []providerGrammarValue[T], frontier int) []T {
	result := base
	for _, entry := range values {
		if entry.frontier > frontier {
			break
		}
		result = append(result, entry.value)
	}
	return result
}

// effectiveGrammar is an immutable operation-frontier read facet over the
// compiled static GrammarModel plus accepted provider grammar facts visible
// when the facet is obtained. Canonical provider publications remain authority;
// the effective-declarations index is rebuildable acceleration keyed only by query scope.
type effectiveGrammar struct {
	base               grammarModel
	state              *model
	frontier           int
	hasProviderGrammar bool
}

func (m *model) effectiveGrammarLocked() (effectiveGrammar, bool) {
	base, ok := m.base.Grammar()
	if !ok || !base.Valid() {
		return effectiveGrammar{}, false
	}
	hasProviderGrammar := !m.grammar.empty()
	result := effectiveGrammar{
		base:               base,
		state:              m,
		frontier:           len(m.providers),
		hasProviderGrammar: hasProviderGrammar,
	}
	return result, true
}

func (m *model) GrammarGeneration(grammar grammarView) (int, bool) {
	if m == nil {
		return 0, false
	}
	effective, ok := grammar.(effectiveGrammar)
	if !ok || effective.state != m {
		return 0, false
	}
	return effective.frontier, true
}

func (g effectiveGrammar) Root() CommandID { return g.base.Root() }

func (g effectiveGrammar) Dialect(command CommandID) (dialect, bool) {
	if !g.hasProviderGrammar {
		return g.base.Dialect(command)
	}
	g.state.mu.RLock()
	defer g.state.mu.RUnlock()
	if dialect, ok := providerGrammarLatest(g.state.grammar.dialects[command], g.frontier); ok {
		return dialect, true
	}
	return g.base.Dialect(command)
}

func (g effectiveGrammar) ProfileDialect(profile GrammarProfileID) (dialect, bool) {
	if !g.hasProviderGrammar {
		return g.base.ProfileDialect(profile)
	}
	g.state.mu.RLock()
	defer g.state.mu.RUnlock()
	if dialect, ok := providerGrammarLatest(g.state.grammar.profileDialects[profile], g.frontier); ok {
		return dialect, true
	}
	return g.base.ProfileDialect(profile)
}

func (g effectiveGrammar) Profiles(command CommandID) []GrammarProfileID {
	if !g.hasProviderGrammar {
		return g.base.Profiles(command)
	}
	g.state.mu.RLock()
	defer g.state.mu.RUnlock()
	profiles := g.base.Profiles(command)
	return providerGrammarList(profiles, g.state.grammar.profiles[command], g.frontier)
}

func (g effectiveGrammar) CommandEntries(parent CommandID) []commandEntryGrammar {
	if !g.hasProviderGrammar {
		return g.base.CommandEntries(parent)
	}
	g.state.mu.RLock()
	defer g.state.mu.RUnlock()
	entries := g.base.CommandEntries(parent)
	return providerGrammarList(entries, g.state.grammar.commandEntries[parent], g.frontier)
}

func (g effectiveGrammar) ActionCommands(parent CommandID) []actionCommandGrammar {
	if !g.hasProviderGrammar {
		return g.base.ActionCommands(parent)
	}
	g.state.mu.RLock()
	defer g.state.mu.RUnlock()
	actions := g.base.ActionCommands(parent)
	return providerGrammarList(actions, g.state.grammar.actionCommands[parent], g.frontier)
}

func (g effectiveGrammar) ActionFlags(command CommandID) []semanticActionFlagGrammar {
	if !g.hasProviderGrammar {
		return g.base.ActionFlags(command)
	}
	g.state.mu.RLock()
	defer g.state.mu.RUnlock()
	actionFlags := g.base.ActionFlags(command)
	return providerGrammarList(actionFlags, g.state.grammar.actionFlags[command], g.frontier)
}

func (g effectiveGrammar) Flags(command CommandID) []flagGrammar {
	if !g.hasProviderGrammar {
		return g.base.Flags(command)
	}
	g.state.mu.RLock()
	defer g.state.mu.RUnlock()
	flags := g.base.Flags(command)
	return providerGrammarList(flags, g.state.grammar.flags[command], g.frontier)
}

// firstSpellingLocked reads the same ordered flag population as Flags without
// constructing a detached collection. The caller holds the model read lock.
func (g effectiveGrammar) firstSpellingLocked(command CommandID, id FlagID) (string, bool) {
	for _, flag := range g.base.flagsByCommand[command] {
		if flag.id != id {
			continue
		}
		if len(flag.spellings) != 0 {
			return flag.spellings[0].text, true
		}
	}
	if g.hasProviderGrammar {
		for _, entry := range g.state.grammar.flags[command] {
			if entry.frontier > g.frontier {
				break
			}
			flag := entry.value
			if flag.id != id {
				continue
			}
			if len(flag.spellings) != 0 {
				return flag.spellings[0].text, true
			}
		}
	}
	return "", false
}

func (g effectiveGrammar) hasArgumentForms(command CommandID) bool {
	if len(g.base.formsByCommand[command]) != 0 {
		return true
	}
	if !g.hasProviderGrammar {
		return false
	}
	g.state.mu.RLock()
	defer g.state.mu.RUnlock()
	entries := g.state.grammar.argumentForms[command]
	return len(entries) != 0 && entries[0].frontier <= g.frontier
}

func (g effectiveGrammar) ArgumentForms(command CommandID) []argumentFormGrammar {
	if !g.hasProviderGrammar {
		return g.base.ArgumentForms(command)
	}
	g.state.mu.RLock()
	defer g.state.mu.RUnlock()
	forms := g.base.ArgumentForms(command)
	return providerGrammarList(forms, g.state.grammar.argumentForms[command], g.frontier)
}

type grammarMemo struct {
	mu                       sync.RWMutex
	commandLexicalNamespaces map[lexicalNamespaceKey]*commandLexicalNamespace
	flagLexicalNamespaces    map[lexicalNamespaceKey]*flagLexicalNamespace
	flagFrontiers            map[flagFrontierCacheKey]*flagFrontierSnapshot
}

func (m *grammarMemo) commandNamespace(key lexicalNamespaceKey, build func() *commandLexicalNamespace) *commandLexicalNamespace {
	if m == nil {
		panic("cli: nil analysis grammar cache")
	}
	m.mu.RLock()
	cached := m.commandLexicalNamespaces[key]
	m.mu.RUnlock()
	if cached != nil {
		return cached
	}
	built := build()
	m.mu.Lock()
	if m.commandLexicalNamespaces == nil {
		m.commandLexicalNamespaces = make(map[lexicalNamespaceKey]*commandLexicalNamespace)
	}
	if cached = m.commandLexicalNamespaces[key]; cached == nil {
		m.commandLexicalNamespaces[key] = built
		cached = built
	}
	m.mu.Unlock()
	return cached
}

func (m *grammarMemo) flagNamespace(key lexicalNamespaceKey, build func() *flagLexicalNamespace) *flagLexicalNamespace {
	if m == nil {
		panic("cli: nil analysis grammar cache")
	}
	m.mu.RLock()
	cached := m.flagLexicalNamespaces[key]
	m.mu.RUnlock()
	if cached != nil {
		return cached
	}
	built := build()
	m.mu.Lock()
	if m.flagLexicalNamespaces == nil {
		m.flagLexicalNamespaces = make(map[lexicalNamespaceKey]*flagLexicalNamespace)
	}
	if cached = m.flagLexicalNamespaces[key]; cached == nil {
		m.flagLexicalNamespaces[key] = built
		cached = built
	}
	m.mu.Unlock()
	return cached
}

func (m *grammarMemo) flagFrontier(key flagFrontierCacheKey, build func() *flagFrontierSnapshot) *flagFrontierSnapshot {
	m.mu.RLock()
	cached := m.flagFrontiers[key]
	m.mu.RUnlock()
	if cached != nil {
		return cached
	}
	built := build()
	m.mu.Lock()
	if m.flagFrontiers == nil {
		m.flagFrontiers = make(map[flagFrontierCacheKey]*flagFrontierSnapshot)
	}
	if cached = m.flagFrontiers[key]; cached == nil {
		m.flagFrontiers[key] = built
		cached = built
	}
	m.mu.Unlock()
	return cached
}

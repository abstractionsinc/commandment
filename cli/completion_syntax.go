package cli

import (
	"cmp"
	"context"
	"maps"
	"slices"
	"strings"
)

const completionReferenceScopeCapacityFactor = 2

// syntaxProjection projects only the detached presentation facts that
// can become static Completion output. It is operation-local and derives every
// answer from the canonical semantic view, effective grammar, release law, and
// localization owner; it retains no projected state across operations.
type syntaxProjection struct {
	operation               *invocation
	model                   *model
	grammar                 grammarView
	visibility              ReferenceVisibility
	scheme                  ReleaseScheme
	release                 string
	locale                  string
	applicationLocalization localizationSnapshot
	commands                map[CommandID]syntaxCommand
	grammarScopes           map[CommandID]*syntaxScope
	blockedCommands         map[CommandID]struct{}
	blockedFlags            map[FlagID]struct{}
}

type syntaxScope struct {
	commandEntriesResolved bool
	commandEntries         map[CommandEntryID]commandEntryGrammar
	canonicalEntries       map[CommandID]commandEntryGrammar
	actionCommandsResolved bool
	actionCommands         map[ActionEntryID]actionCommandGrammar
	actionFlagsResolved    bool
	actionFlags            map[ActionEntryID]semanticActionFlagGrammar
	flagsResolved          bool
	flagSpellings          map[FlagSpellingID]string
}

type syntaxCommand struct {
	available bool
	visible   bool
	parent    CommandID
	name      string
}

func completionResultLocale(model *model, requested, selector Locale) (Locale, error) {
	if !model.Valid() {
		return "", errInvalidStaticProjectionInput
	}
	application := model.Application()
	localization := application.localization
	locale, err := selectEffectiveLocale(string(requested), string(selector), localization.source)
	if err != nil {
		return "", errInvalidStaticProjectionInput
	}
	return Locale(locale), nil
}

func newSyntaxProjection(operation *invocation, visibility ReferenceVisibility, requested Locale) (*syntaxProjection, error) {
	invalidVisibility := visibility != ReferenceVisibilityPublic && visibility != ReferenceVisibilityAll
	if operation == nil {
		return nil, errInvalidStaticProjectionInput
	}
	if invalidVisibility {
		return nil, errInvalidStaticProjectionInput
	}
	model := operation.analysis.model
	grammar, ok := model.EffectiveGrammar()
	if !ok {
		panic("cli: accepted completion operation has no effective grammar")
	}
	locale, err := completionResultLocale(model, requested, "")
	if err != nil {
		return nil, err
	}
	application := model.Application()
	scheme := application.release
	release := scheme.current()
	projector := &syntaxProjection{
		operation:               operation,
		model:                   model,
		grammar:                 grammar,
		visibility:              visibility,
		scheme:                  scheme,
		release:                 release,
		locale:                  string(locale),
		applicationLocalization: application.localization,
		commands:                make(map[CommandID]syntaxCommand),
		grammarScopes:           make(map[CommandID]*syntaxScope),
	}
	return projector, nil
}

// applySuppressions retains only the structural facts relevant to syntax
// candidates; form/term suppression is consumed by the argument path instead.
func (p *syntaxProjection) applySuppressions(blocked []structuralSuppression) {
	for _, item := range blocked {
		switch item.target.Kind() {
		case conditionTargetCommand:
			if p.blockedCommands == nil {
				p.blockedCommands = make(map[CommandID]struct{})
			}
			command := item.target.Command()
			p.blockedCommands[command] = struct{}{}
		case conditionTargetFlag:
			if p.blockedFlags == nil {
				p.blockedFlags = make(map[FlagID]struct{})
			}
			flag := item.target.Flag()
			p.blockedFlags[flag] = struct{}{}
		case conditionTargetArgumentForm, conditionTargetArgumentTerm, conditionTargetUnknown:
		}
	}
}

func (p *syntaxProjection) commandLocale(command CommandID) localizationSnapshot {
	if localization := p.operation.LocalizationForCommand(command); localization.enabled {
		return localization
	}
	return p.applicationLocalization
}

func (p *syntaxProjection) entryLocale(entry CommandEntryID, parent CommandID) localizationSnapshot {
	if localization := p.operation.LocalizationForCommandEntry(entry); localization.enabled {
		return localization
	}
	return p.commandLocale(parent)
}

func (p *syntaxProjection) lifecycle(lifecycle ReleaseLifecycle) (LifecycleState, error) {
	return referenceLifecycleState(p.scheme, lifecycle, p.release)
}

func (p *syntaxProjection) grammarScope(command CommandID) *syntaxScope {
	scope := p.grammarScopes[command]
	if scope == nil {
		scope = &syntaxScope{}
		p.grammarScopes[command] = scope
	}
	return scope
}

func (p *syntaxProjection) entries(command CommandID) *syntaxScope {
	scope := p.grammarScope(command)
	if scope.commandEntriesResolved {
		return scope
	}
	scope.commandEntriesResolved = true
	entries := p.grammar.CommandEntries(command)
	for _, entry := range entries {
		if scope.commandEntries == nil {
			scope.commandEntries = make(map[CommandEntryID]commandEntryGrammar, len(entries))
		}
		scope.commandEntries[entry.id] = entry
		if entry.kind == CommandEntryCanonical {
			if scope.canonicalEntries == nil {
				scope.canonicalEntries = make(map[CommandID]commandEntryGrammar)
			}
			scope.canonicalEntries[entry.target] = entry
		}
	}
	return scope
}

func (p *syntaxProjection) actions(command CommandID) *syntaxScope {
	scope := p.grammarScope(command)
	if scope.actionCommandsResolved {
		return scope
	}
	scope.actionCommandsResolved = true
	actions := p.grammar.ActionCommands(command)
	for _, action := range actions {
		if scope.actionCommands == nil {
			scope.actionCommands = make(map[ActionEntryID]actionCommandGrammar, len(actions))
		}
		scope.actionCommands[action.id] = action
	}
	return scope
}

func (p *syntaxProjection) actionFlags(command CommandID) *syntaxScope {
	scope := p.grammarScope(command)
	if scope.actionFlagsResolved {
		return scope
	}
	scope.actionFlagsResolved = true
	actions := p.grammar.ActionFlags(command)
	for _, action := range actions {
		if scope.actionFlags == nil {
			scope.actionFlags = make(map[ActionEntryID]semanticActionFlagGrammar, len(actions))
		}
		scope.actionFlags[action.id] = action
	}
	return scope
}

func (p *syntaxProjection) spellings(command CommandID) *syntaxScope {
	scope := p.grammarScope(command)
	if scope.flagsResolved {
		return scope
	}
	scope.flagsResolved = true
	flags := p.grammar.Flags(command)
	for _, flag := range flags {
		for _, spelling := range flag.spellings {
			if scope.flagSpellings == nil {
				scope.flagSpellings = make(map[FlagSpellingID]string)
			}
			scope.flagSpellings[spelling.id] = spelling.text
		}
	}
	return scope
}

func (p *syntaxProjection) canonicalEntry(command CommandID) (commandEntryGrammar, bool) {
	record, ok := p.model.Command(command)
	if !ok {
		return commandEntryGrammar{}, false
	}
	parent, ok := record.Parent()
	if !ok {
		return commandEntryGrammar{}, false
	}
	scope := p.entries(parent)
	entry, ok := scope.canonicalEntries[command]
	return entry, ok
}

func (p *syntaxProjection) command(command CommandID) (syntaxCommand, bool) {
	if cached, ok := p.commands[command]; ok {
		return cached, true
	}
	record, ok := p.model.Command(command)
	if !ok {
		return syntaxCommand{}, false
	}
	state := syntaxCommand{
		available: true,
		visible:   true,
	}
	parent, hasParent := record.Parent()
	if !hasParent {
		state.visible = p.visibility == ReferenceVisibilityAll || !record.presentation.hidden
		p.commands[command] = state
		return state, true
	}
	parentState, ok := p.command(parent)
	if !ok {
		return syntaxCommand{}, false
	}
	entry, ok := p.canonicalEntry(command)
	if !ok {
		return syntaxCommand{}, false
	}
	entryRecord, ok := p.model.CommandEntry(entry.id)
	if !ok {
		return syntaxCommand{}, false
	}
	lifecycle, err := p.lifecycle(entryRecord.lifecycle)
	if err != nil {
		return syntaxCommand{}, false
	}
	state.available = parentState.available && referenceAvailable(lifecycle)
	visibleToCaller := p.visibility == ReferenceVisibilityAll || !record.presentation.hidden
	state.visible = state.available && parentState.visible && visibleToCaller
	state.parent = parent
	state.name = entry.name
	p.commands[command] = state
	return state, true
}

func (p *syntaxProjection) commandPath(command CommandID) ([]string, bool) {
	if _, ok := p.command(command); !ok {
		return nil, false
	}
	var depth int
	for current := command; current.present(); {
		state, ok := p.commands[current]
		if !ok {
			return nil, false
		}
		if state.name != "" {
			depth++
		}
		current = state.parent
	}
	if depth == 0 {
		return nil, true
	}
	path := make([]string, depth)
	index := depth - 1
	for current := command; current.present(); {
		state := p.commands[current]
		if state.name != "" {
			path[index] = state.name
			index--
		}
		current = state.parent
	}
	return path, true
}

func (p *syntaxProjection) commandEntryGrammar(record commandEntryRecord) (commandEntryGrammar, bool) {
	scope := p.entries(record.parent)
	entry, ok := scope.commandEntries[record.meta.id]
	return entry, ok
}

func (p *syntaxProjection) commandItem(candidate completionSyntaxCandidate, targetIndex int) (CompletionItem, bool) {
	if candidate.kind == completionSyntaxCandidateCommandEntry {
		return p.commandEntryItem(candidate, targetIndex)
	}
	return p.actionSyntaxItem(candidate, targetIndex)
}

func (p *syntaxProjection) commandEntryItem(candidate completionSyntaxCandidate, targetIndex int) (CompletionItem, bool) {
	candidateEntry := candidate.CommandEntry()
	record, ok := p.model.CommandEntry(candidateEntry)
	if !ok {
		return CompletionItem{}, false
	}
	entry, ok := p.commandEntryGrammar(record)
	if !ok {
		return CompletionItem{}, false
	}
	if _, blocked := p.blockedCommands[entry.target]; blocked {
		return CompletionItem{}, false
	}
	projection, err := p.model.projectCommandEntry(p.grammar, p.scheme, p.release, p.visibility, record, entry)
	if err != nil || !projection.visible {
		return CompletionItem{}, false
	}
	state := projection.lifecycle
	kind := CompletionCandidateCommand
	switch entry.kind {
	case CommandEntryAlias:
		kind = CompletionCandidateCommandAlias
	case CommandEntryShortcut:
		kind = CompletionCandidateCommandShortcut
	case CommandEntryCanonical:
	default:
		return CompletionItem{}, false
	}
	item := CompletionItem{
		Value:          entry.name,
		DisplayText:    entry.name,
		Kind:           kind,
		SortText:       entry.name,
		LifecycleState: state,
		Declaration: DeclarationIdentity{
			Kind:         DeclarationKindCommandEntry,
			CommandEntry: record.meta.id,
		},
	}
	description := record.presentation.description
	localization := p.entryLocale(record.meta.id, record.parent)
	if (entry.kind == CommandEntryAlias || entry.kind == CommandEntryShortcut) &&
		description.Short == "" &&
		description.Long == "" {
		if target, ok := p.model.Command(record.target); ok {
			description = target.presentation.description
			localization = p.commandLocale(record.target)
		}
	}
	item.Description = referenceText(localization, p.locale, description.Short)
	item.TargetIndexes = []int{targetIndex}
	item.Match = CompletionMatch{}
	return item, true
}

func (p *syntaxProjection) flagItem(candidate completionSyntaxCandidate, targetIndex int) (CompletionItem, bool) {
	if candidate.kind == completionSyntaxCandidateFlagSpelling {
		return p.flagSpellingItem(candidate, targetIndex)
	}
	return p.actionSyntaxItem(candidate, targetIndex)
}

func (p *syntaxProjection) actionSyntaxItem(candidate completionSyntaxCandidate, targetIndex int) (CompletionItem, bool) {
	candidateAction := candidate.ActionEntry()
	record, ok := p.model.ActionEntry(candidateAction)
	if !ok {
		return CompletionItem{}, false
	}
	parent, ok := p.command(record.parent)
	if !ok {
		return CompletionItem{}, false
	}
	state, err := p.lifecycle(record.lifecycle)
	if err != nil {
		return CompletionItem{}, false
	}
	if !referenceAvailable(state) {
		return CompletionItem{}, false
	}
	if !parent.available {
		return CompletionItem{}, false
	}
	if !parent.visible {
		return CompletionItem{}, false
	}
	if p.visibility == ReferenceVisibilityPublic && record.presentation.hidden {
		return CompletionItem{}, false
	}
	var value string
	switch candidate.kind {
	case completionSyntaxCandidateCommandAction:
		scope := p.actions(record.parent)
		action, exists := scope.actionCommands[record.meta.id]
		if !exists {
			return CompletionItem{}, false
		}
		value = action.name
	case completionSyntaxCandidateFlagAction:
		scope := p.actionFlags(record.parent)
		action, exists := scope.actionFlags[record.meta.id]
		if !exists {
			return CompletionItem{}, false
		}
		value = action.text
	default:
		return CompletionItem{}, false
	}
	return p.actionEntryItem(record, state, value, targetIndex)
}

func (p *syntaxProjection) actionEntryItem(record actionEntryRecord, state LifecycleState, value string, targetIndex int) (CompletionItem, bool) {
	if value == "" {
		return CompletionItem{}, false
	}
	localization := p.commandLocale(record.parent)
	description := referenceText(localization, p.locale, record.presentation.description.Short)
	item := CompletionItem{
		Value:          value,
		DisplayText:    value,
		Description:    description,
		Kind:           CompletionCandidateAction,
		SortText:       value,
		LifecycleState: state,
		Declaration: DeclarationIdentity{
			Kind:        DeclarationKindActionEntry,
			ActionEntry: record.meta.id,
		},
		TargetIndexes: []int{targetIndex},
		Match:         CompletionMatch{},
	}
	return item, true
}

func (p *syntaxProjection) flagSpellingItem(candidate completionSyntaxCandidate, targetIndex int) (CompletionItem, bool) {
	candidateSpelling := candidate.FlagSpelling()
	spellingRecord, ok := p.model.FlagSpelling(candidateSpelling)
	if !ok {
		return CompletionItem{}, false
	}
	flagRecord, ok := p.model.Flag(spellingRecord.flag)
	if !ok {
		return CompletionItem{}, false
	}
	if _, blocked := p.blockedFlags[flagRecord.meta.id]; blocked {
		return CompletionItem{}, false
	}
	parent, ok := p.command(flagRecord.command)
	if !ok {
		return CompletionItem{}, false
	}
	flagState, err := p.lifecycle(flagRecord.lifecycle)
	if err != nil {
		return CompletionItem{}, false
	}
	spellingState, err := p.lifecycle(spellingRecord.lifecycle)
	if err != nil {
		return CompletionItem{}, false
	}
	if !referenceAvailable(flagState) {
		return CompletionItem{}, false
	}
	if !referenceAvailable(spellingState) {
		return CompletionItem{}, false
	}
	if !parent.available {
		return CompletionItem{}, false
	}
	if !parent.visible {
		return CompletionItem{}, false
	}
	if p.visibility == ReferenceVisibilityPublic && (flagRecord.presentation.hidden || spellingRecord.hidden) {
		return CompletionItem{}, false
	}
	scope := p.spellings(flagRecord.command)
	text, ok := scope.flagSpellings[spellingRecord.meta.id]
	if !ok {
		return CompletionItem{}, false
	}
	if text == "" {
		return CompletionItem{}, false
	}
	localization := p.commandLocale(flagRecord.command)
	description := referenceText(localization, p.locale, flagRecord.presentation.description.Short)
	item := CompletionItem{
		Value:          text,
		DisplayText:    text,
		Description:    description,
		Kind:           CompletionCandidateFlag,
		SortText:       text,
		LifecycleState: spellingState,
		Declaration: DeclarationIdentity{
			Kind:         DeclarationKindFlagSpelling,
			FlagSpelling: spellingRecord.meta.id,
		},
		TargetIndexes: []int{targetIndex},
		Match:         CompletionMatch{},
	}
	return item, true
}

func (op *completionOperation) needsReference(grammar grammarResult) bool {
	effectiveModel := op.invocation.analysis.model
	if !effectiveModel.Valid() {
		return true
	}
	selected := make(map[CommandID]struct{}, len(grammar.Selection.Path))
	scopes := make([]CommandID, 0, len(grammar.Selection.Path)*completionReferenceScopeCapacityFactor)
	seenScopes := make(map[CommandID]struct{}, len(grammar.Selection.Path)*completionReferenceScopeCapacityFactor)
	addScope := func(command CommandID) {
		if !command.present() {
			return
		}
		if _, seen := seenScopes[command]; seen {
			return
		}
		seenScopes[command] = struct{}{}
		scopes = append(scopes, command)
	}
	for _, command := range grammar.Selection.Path {
		selected[command] = struct{}{}
		addScope(command)
	}

	effective, ok := effectiveModel.EffectiveGrammar()
	if !ok {
		return true
	}
	for _, parent := range grammar.Selection.Path {
		for _, entry := range effective.CommandEntries(parent) {
			if !entry.enabled || !grammarProfileApplies(grammar.SelectedProfiles, parent, entry.profile) {
				continue
			}
			target, ok := effectiveModel.Command(entry.target)
			if !ok {
				continue
			}
			targetParent, ok := target.Parent()
			if ok && targetParent == parent {
				addScope(target.meta.id)
			}
		}
	}

	for _, command := range scopes {
		for _, record := range effectiveModel.ConditionPoliciesForCommand(command) {
			if !structuralConditionActive(effectiveModel, selected, record.target) {
				continue
			}
			owner := structuralConditionOwner(effectiveModel, record.target)
			if grammarProfileApplies(grammar.SelectedProfiles, owner, record.profile) {
				return true
			}
		}
	}
	return false
}

func completionCursorHasFlagOwner(model grammarView, path []CommandID, dialect dialect, cursorText string, initial bool) bool {
	if dialect.isEndOfOptions(cursorText) {
		return true
	}
	if matchShortCluster(model, path, dialect, cursorText, initial).recognized {
		return true
	}
	return matchFlag(model, path, dialect, cursorText).found
}

// analyzeCompletionSyntax projects the active grammar window for completion
// from an analyzeGrammarPrefix result. It uses the same placement and action
// rules as ordinary recognition and does not match the incomplete token text.
func analyzeCompletionSyntax(operation *invocation, prefix grammarPrefixResult) completionSyntaxCandidates {
	if operation == nil {
		panic("invocation: nil operation")
	}
	model, ok := operation.analysis.model.EffectiveGrammar()
	if !ok {
		panic("invocation: application model has no grammar")
	}
	model = effectiveGrammarScope(operation, operation.analysis, model, prefix.Grammar.SelectedProfiles)
	result := completionSyntaxCandidates{}
	if prefix.Selecting() || prefix.HelpPath() {
		for _, entry := range model.CommandEntries(prefix.Current) {
			if entry.enabled {
				entryCandidate := completionSyntaxCandidate{
					kind:     completionSyntaxCandidateCommandEntry,
					entry:    entry.id,
					Position: entry.position,
				}
				result.CommandOrder = append(result.CommandOrder, entryCandidate)
			}
		}
		if prefix.Selecting() {
			for _, action := range model.ActionCommands(prefix.Current) {
				if action.enabled {
					actionCandidate := completionSyntaxCandidate{
						kind:     completionSyntaxCandidateCommandAction,
						action:   action.id,
						Position: action.position,
					}
					result.CommandOrder = append(result.CommandOrder, actionCandidate)
				}
			}
		}
		compareCommandOrder := func(left, right completionSyntaxCandidate) int {
			return cmp.Compare(left.Position, right.Position)
		}
		slices.SortStableFunc(result.CommandOrder, compareCommandOrder)
	}
	if prefix.HelpPath() || prefix.TerminalAction() {
		return result
	}
	dialect, ok := model.Dialect(prefix.Current)
	if !ok {
		return result
	}
	if !prefix.FlagsEnabled {
		return result
	}
	if prefix.Arguments() && dialect.flagOrder != FlagOrderInterspersed {
		return result
	}
	flags := activeFlags(model, prefix.Grammar.Selection.Path)
	shadowed := shadowedFlagNames(flags, prefix.Current, dialect)
	for _, flag := range flags {
		if maximum, bounded := flag.occurrences.Maximum(); bounded && prefix.FlagOccurrences[flag.id] >= maximum {
			continue
		}
		for _, spelling := range flag.spellings {
			if flag.command != prefix.Current && len(shadowed) != 0 {
				if name, ok := normalizeName(dialect.flagNormalization, spelling.text); ok {
					if _, isShadowed := shadowed[name]; isShadowed {
						continue
					}
				}
			}
			spellingCandidate := completionSyntaxCandidate{
				kind:     completionSyntaxCandidateFlagSpelling,
				flag:     spelling.id,
				Position: spelling.position,
			}
			result.FlagOrder = append(result.FlagOrder, spellingCandidate)
		}
	}
	for _, action := range activeActionFlags(model, prefix.Grammar.Selection.Path) {
		if action.enabled {
			actionCandidate := completionSyntaxCandidate{
				kind:     completionSyntaxCandidateFlagAction,
				action:   action.id,
				Position: action.position,
			}
			result.FlagOrder = append(result.FlagOrder, actionCandidate)
		}
	}
	compareFlagOrder := func(left, right completionSyntaxCandidate) int {
		return cmp.Compare(left.Position, right.Position)
	}
	slices.SortStableFunc(result.FlagOrder, compareFlagOrder)
	return result
}

// analyzeCompletionDefaultScope settles the no-explicit-owner branch at the
// completion cursor. The caller may project incomplete command/flag candidates
// from each prefix in parallel. StructuralOwner reports that the current token
// already has a recognized command/action/flag/end-of-options owner, in which
// case defaults and positional ownership cannot compete with it.
func analyzeCompletionDefaultScope(ctx context.Context, operation *invocation, prefix grammarPrefixResult, tokenIndex int, cursorText string, demands grammarDemands) completionDefaultAnalysis {
	prefixCopy := cloneGrammarPrefix(prefix)
	analysis := completionDefaultAnalysis{
		Prefix:  prefixCopy,
		Settled: true,
	}
	if operation == nil {
		return analysis
	}
	if !prefix.Selecting() {
		return analysis
	}
	if prefix.PendingFlagValue != nil {
		return analysis
	}
	model, ok := operation.analysis.model.EffectiveGrammar()
	if !ok {
		analysis.Settled = false
		return analysis
	}
	demandedNamespaces := make(map[CommandID]struct{})
	current := prefix.Current
	// This completion fork owns one mutable grammar value for the entire
	// default-selection traversal, including namespace/profile retries. Reuse
	// its settlement rather than constructing the same owner on every loop.
	settlement := grammarSettlement{
		ctx:       ctx,
		operation: operation,
		analysis:  operation.analysis,
		grammar:   &analysis.Prefix.Grammar,
		demands:   demands,
	}
	for {
		view := effectiveGrammarScope(operation, operation.analysis, model, analysis.Prefix.Grammar.SelectedProfiles)
		dialect, ok := view.Dialect(current)
		if !ok {
			analysis.Settled = false
			return analysis
		}

		frontier := buildSelectedPathFlagFrontier(view, analysis.Prefix.Grammar.Selection.Path)
		var settled bool
		flagToken := grammarTokenAt(tokenIndex)
		view, settled = settlement.flagAvailability(view, frontier, dialect, cursorText, flagToken, !analysis.Prefix.dashlessClosed)
		if !settled {
			analysis.Settled = false
			return analysis
		}
		if operation.analysis.model.profilePending(current, analysis.Prefix.Grammar.SelectedProfiles) {
			if operation.analysis.model.prefixConsumes(view, analysis.Prefix.Grammar.Selection.Path, dialect, cursorText) {
				analysis.StructuralOwner = true
				return analysis
			}

			selector := operation.analysis.model.profileSelector(current)
			beforeGrammar := grammarDemandSnapshot(analysis.Prefix.Grammar)
			beforeSeed := operation.analysis.dependencySnapshot()
			profileToken := grammarTokenAt(tokenIndex)
			if !settlement.resolveProfile(view, current, profileToken) {
				afterSeed := operation.analysis.dependencySnapshot()
				resolution, present := afterSeed.Destinations[selector]
				if !present || resolution.State == destinationStateAbsent ||
					resolution.State == destinationStateInactive {
					analysis.Prefix.Grammar = beforeGrammar
					operation.analysis.replaceDependencyValues(beforeSeed)
					analysis.Prefix.Current = current
					return analysis
				}
				analysis.Settled = false
				return analysis
			}
			continue
		}

		if analysis.Prefix.FlagsEnabled && completionCursorHasFlagOwner(view, analysis.Prefix.Grammar.Selection.Path, dialect, cursorText, !analysis.Prefix.dashlessClosed) {
			analysis.StructuralOwner = true
			return analysis
		}

		if _, demanded := demandedNamespaces[current]; !demanded && demands.namespace != nil {
			demandedNamespaces[current] = struct{}{}
			demandGrammar := grammarDemandSnapshot(analysis.Prefix.Grammar)
			namespaceDemand := grammarNamespaceDemand{
				Command: current,
				Grammar: demandGrammar,
			}
			state := demands.namespace(operation.analysis, ctx, operation, namespaceDemand)
			if state.Changed {
				refreshed, ok := operation.analysis.model.EffectiveGrammar()
				if !ok {
					analysis.Settled = false
					return analysis
				}
				model = refreshed
			}
			if !state.Complete {
				analysis.Prefix.Grammar.IncompleteNamespaces = appendUniqueCommandID(analysis.Prefix.Grammar.IncompleteNamespaces, current)
				retainDefaultAmbiguity(ctx, operation, &analysis.Prefix.Grammar, current, tokenIndex)
				analysis.Settled = false
				return analysis
			}
		}

		view = effectiveGrammarScope(operation, operation.analysis, model, analysis.Prefix.Grammar.SelectedProfiles)
		dialect, ok = view.Dialect(current)
		if !ok {
			analysis.Settled = false
			return analysis
		}
		commandToken := grammarTokenAt(tokenIndex)
		view, settled = settlement.commandAvailability(view, current, dialect, cursorText, commandToken)
		if !settled {
			analysis.Settled = false
			return analysis
		}
		if match := matchChild(view, current, dialect, cursorText); match.found {
			analysis.StructuralOwner = true
			return analysis
		}

		defaultToken := grammarTokenAt(tokenIndex)
		next, selected := settlement.selectDefaultCommand(view, current, defaultToken)
		if !selected {
			analysis.Settled = false
			return analysis
		}
		if next == current {
			analysis.Prefix.Current = current
			return analysis
		}
		current = next
		analysis.Prefix.dashlessClosed = false
		analysis.Prefix.Current = current
	}
}

// retainDefaultAmbiguity records only a monotonic failure:
// once two already-known defaults are applicable, later namespace materialization
// can add candidates but cannot make those two cease to be ambiguous. The
// recovery evaluator refuses Fact- or dynamic-domain-dependent conditions, so a
// failed namespace demand cannot be guessed through merely to manufacture the
// ambiguity.
func retainDefaultAmbiguity(ctx context.Context, operation *invocation, grammar *grammarResult, command CommandID, tokenIndex int) {
	if operation == nil || grammar == nil {
		return
	}
	probe := grammarDemandSnapshot(*grammar)
	settlement := grammarSettlement{
		ctx:       ctx,
		operation: operation,
		analysis:  operation.analysis,
		grammar:   &probe,
		demands: grammarDemands{
			defaults: (*branch).recoverDefault,
		},
	}
	selection := settlement.evaluateCommandDefaults(command)
	if len(selection.Applicable) <= 1 {
		failure := joinOrdered(selection.Failures...)
		grammar.retainPrerequisiteFailure(operation, failure)
		return
	}
	issueToken := grammarTokenAt(tokenIndex)
	issueFailure := joinOrdered(selection.Failures...)
	issue := grammarIssue{
		Kind:       grammarIssueAmbiguousDefault,
		TokenIndex: issueToken,
		Command:    command,
		Defaults:   append([]CommandDefaultID(nil), selection.Applicable...),
		Err:        issueFailure,
	}
	grammar.appendIssue(operation, issue)
}

// analyzeArgumentCompletion determines positional cursor ownership from the
// same effective grammar used by ordinary invocation analysis. It does not
// claim the incomplete token. Several distinct terms may remain viable; a
// single term reached through incompatible prior allocations is reported as
// ambiguous because its callback-visible token history would otherwise be
// guessed.
type argumentCompletionBranch struct {
	target argumentCompletionTarget
	path   argumentPath
}

// completionTerm classifies a structural path before a Completion candidate
// acquires its detached allocation history. A scalar viability question needs
// neither that history nor the form-local ranking population.
func (p argumentPath) completionTerm(cursorIndex int, cursor string, genericEndOfOptions grammarTokenIndex, global flagRecognitionWindow) (int, bool) {
	if p.term >= len(p.terms) {
		return 0, false
	}
	if !p.mayConsume(cursorIndex, genericEndOfOptions) {
		return 0, false
	}
	term := p.terms[p.term]
	_, maximum, bounded := argumentTermCountBounds(term, ArgumentTermID(0))
	if bounded && p.counts[p.term] >= maximum {
		return 0, false
	}
	window := p.flagWindow(global)
	if term.Kind() == ArgumentTermLiteral {
		literal := term.Literal()
		if !strings.HasPrefix(literal, cursor) {
			return 0, false
		}
	} else if window == flagRecognitionEligible && isHyphenLeadingToken(cursor) && !term.ownsUnknownHyphen(cursor) {
		return 0, false
	}
	for index, declared := range p.form.terms {
		if declared.id == term.id {
			return index, true
		}
	}
	return 0, false
}

func (f *argumentFrontier) hasCandidate(cursorIndex int, cursor string, genericEndOfOptions grammarTokenIndex, global flagRecognitionWindow) bool {
	for _, path := range f.paths {
		for _, variant := range path.variants(ArgumentTermID(0)) {
			if _, ok := variant.completionTerm(cursorIndex, cursor, genericEndOfOptions, global); ok {
				return true
			}
		}
	}
	return false
}

func (f *argumentFrontier) candidates(cursorIndex int, cursor string, genericEndOfOptions grammarTokenIndex, global flagRecognitionWindow) []argumentCompletionBranch {
	var candidates []argumentCompletionBranch
	for _, path := range f.variants() {
		termIndex, ok := path.completionTerm(cursorIndex, cursor, genericEndOfOptions, global)
		if !ok {
			continue
		}
		term := path.terms[path.term]
		count := path.counts[path.term]
		var offset int
		for index := range path.term {
			offset += path.counts[index]
		}
		prior := append([]int(nil), f.indices[offset:offset+count]...)
		destination, _ := term.Destination()
		terms := path.allocate(f.indices)
		allocation := argumentAllocation{
			Form:  path.form.id,
			Terms: terms,
		}
		termKind := term.Kind()
		target := argumentCompletionTarget{
			Form:         path.form.id,
			Term:         term.id,
			TermIndex:    termIndex,
			Kind:         termKind,
			Destination:  destination,
			Element:      count,
			PriorIndices: prior,
			Allocation:   allocation,
		}
		next := path.clone()
		next.counts[next.term]++
		if term.Kind() == ArgumentTermLiteral {
			next.term++
		}
		candidates = append(candidates, argumentCompletionBranch{
			target: target,
			path:   next,
		})
	}
	if len(candidates) == 0 {
		return nil
	}

	// Allocation preference remains form-local. Never rank distinct forms.
	return preferArgumentCompletionBranches(candidates, nil)
}

func preferArgumentCompletionBranches(candidates []argumentCompletionBranch, order []ArgumentFormID) []argumentCompletionBranch {
	byForm := make(map[ArgumentFormID][]argumentCompletionBranch)
	if len(order) == 0 {
		for _, candidate := range candidates {
			if _, ok := byForm[candidate.target.Form]; !ok {
				order = append(order, candidate.target.Form)
			}
			byForm[candidate.target.Form] = append(byForm[candidate.target.Form], candidate)
		}
	} else {
		for _, candidate := range candidates {
			byForm[candidate.target.Form] = append(byForm[candidate.target.Form], candidate)
		}
	}

	var result []argumentCompletionBranch
	for _, formID := range order {
		active := byForm[formID]
		if len(active) > 1 {
			paths := make([]argumentPath, 0, len(active))
			for _, candidate := range active {
				paths = append(paths, candidate.path)
			}
			preferred := preferArgumentPaths(paths)
			filtered := active[:0]
			for _, candidate := range active {
				if slices.ContainsFunc(preferred, candidate.path.equal) {
					filtered = append(filtered, candidate)
				}
			}
			clear(active[len(filtered):])
			active = filtered
		}
		result = append(result, active...)
	}
	return result
}

// argumentSearch owns one positional completion analysis. A fixed tail has
// already been recognized; an ordinary suffix still needs lexical recognition.
type argumentSearch struct {
	operation *invocation
	prefix    grammarPrefixResult
	fixed     *grammarPrefixResult
	cursor    int
	text      string
	demands   grammarDemands
	languages grammarValueLanguageDemandFunc
	result    argumentCompletionAnalysis
	failures  argumentFailures
}

func (a *argumentSearch) complete(ctx context.Context) argumentCompletionAnalysis {
	prefix := a.prefix
	grammar := prefix.Grammar
	end := prefix.GenericEndOfOptions
	if a.fixed != nil {
		grammar = a.fixed.Grammar
		end = a.fixed.GenericEndOfOptions
	}
	resultGrammar := grammarDemandSnapshot(grammar)
	a.result = argumentCompletionAnalysis{
		Grammar: resultGrammar,
		Settled: true,
	}
	if a.operation == nil {
		return a.result
	}
	if prefix.PendingFlagValue != nil {
		return a.result
	}
	if prefix.HelpPath() {
		return a.result
	}
	if prefix.TerminalAction() {
		return a.result
	}
	args := a.operation.Args()
	if a.cursor < 0 || a.cursor >= len(args) {
		return a.result
	}
	if a.fixed != nil && a.fixed.Current != prefix.Current {
		return a.result
	}
	b := a.operation.analysis
	model, ok := b.model.EffectiveGrammar()
	if !ok {
		a.result.Settled = false
		return a.result
	}
	model = effectiveGrammarScope(a.operation, b, model, a.result.Grammar.SelectedProfiles)
	settlement := grammarSettlement{
		ctx:       ctx,
		operation: a.operation,
		analysis:  b,
		grammar:   &a.result.Grammar,
		demands:   a.demands,
	}
	cursorToken := grammarTokenAt(a.cursor)
	model, settled := settlement.argumentAvailability(model, prefix.Current, cursorToken)
	if !settled {
		a.result.Settled = false
		return a.result
	}
	dialect, ok := model.Dialect(prefix.Current)
	if !ok {
		a.result.Settled = false
		return a.result
	}
	frontier := prefix.argumentFrontier.clone()
	forms := model.ArgumentForms(prefix.Current)
	if !frontier.matches(forms) {
		frontier.rebuild(forms, args, end)
	}
	global := globalFlagRecognitionWindow(prefix.FlagsEnabled, prefix.route, dialect)
	branches := frontier.candidates(a.cursor, a.text, end, global)
	switch {
	case a.fixed != nil:
		a.fixedTail(ctx, frontier, forms, branches)
	case a.cursor+1 < len(args):
		a.trailing(ctx, frontier, branches)
	default:
		for _, candidate := range branches {
			a.evaluate(ctx, b, a.result.Grammar, candidate.path.form, candidate.target)
		}
	}
	a.result.Failure.Err = a.failures.failure()
	a.result.Failure.parserFailures = a.failures.observations
	return a.result
}

func (a *argumentSearch) evaluate(ctx context.Context, b *branch, grammar grammarResult, form argumentFormGrammar, target argumentCompletionTarget) {
	outcome := a.operation.evaluateArgumentForm(ctx, b, grammar, a.languages, form, target.Allocation.Terms)
	switch outcome.status() {
	case formAccepted:
		a.admit(target)
	case formRejected:
	case formFailed, formBlocked:
		a.fail(target.Form, outcome)
	default:
		a.result.Settled = false
	}
}

func (a *argumentSearch) fixedTail(ctx context.Context, frontier argumentFrontier, forms []argumentFormGrammar, branches []argumentCompletionBranch) {
	fixed := a.fixed
	args := a.operation.Args()
	var completed []argumentCompletionBranch
	for _, candidate := range branches {
		indices := slices.Clone(frontier.indices)
		indices = append(indices, a.cursor)
		path := candidate.path.clone()
		ownedForms := append([]argumentFormGrammar(nil), forms...)
		candidateFrontier := argumentFrontier{
			indices: indices,
			forms:   ownedForms,
			paths:   []argumentPath{path},
		}
		valid := true
		for _, index := range fixed.argumentFrontier.indices {
			if index <= a.cursor {
				continue
			}
			if !candidateFrontier.consume(args, index, fixed.GenericEndOfOptions, nil) {
				valid = false
				break
			}
		}
		if !valid {
			continue
		}
		for _, path := range candidateFrontier.paths {
			if path.form.id != candidate.target.Form {
				continue
			}
			completed = append(completed, argumentCompletionBranch{
				target: candidate.target,
				path:   path,
			})
		}
	}
	completed = preferArgumentCompletionBranches(completed, nil)
	indices := slices.Clone(frontier.indices)
	indices = append(indices, a.cursor)
	for _, index := range fixed.argumentFrontier.indices {
		if index > a.cursor {
			indices = append(indices, index)
		}
	}
	for _, candidate := range completed {
		target := candidate.target
		terms := candidate.path.allocate(indices)
		allocation := argumentAllocation{
			Form:  target.Form,
			Terms: terms,
		}
		target.Allocation = allocation.without(a.cursor)
		a.evaluate(ctx, a.operation.analysis, a.result.Grammar, candidate.path.form, target)
	}
}

func (a *argumentSearch) trailing(ctx context.Context, frontier argumentFrontier, branches []argumentCompletionBranch) {
	for _, candidate := range branches {
		branch, ok := a.scanner(ctx, frontier, candidate)
		if !ok {
			continue
		}
		branch.scan(grammarScanPrefix)
		if !branch.ownershipCertain {
			continue
		}
		if len(branch.result.Issues) != 0 {
			continue
		}
		if branch.current != a.prefix.Current {
			continue
		}

		for _, path := range branch.argumentFrontier.paths {
			if path.form.id != candidate.target.Form {
				continue
			}
			target := candidate.target
			terms := path.allocate(branch.argumentFrontier.indices)
			allocation := argumentAllocation{
				Form:  target.Form,
				Terms: terms,
			}
			target.Allocation = allocation.without(a.cursor)
			a.evaluate(ctx, branch.analysis, branch.result, path.form, target)
		}
	}
}

func (a *argumentSearch) scanner(ctx context.Context, frontier argumentFrontier, candidate argumentCompletionBranch) (*grammarScanner, bool) {
	model, ok := a.operation.analysis.model.EffectiveGrammar()
	if !ok {
		return nil, false
	}
	scannerInput := ownedGrammarInput(a.operation.analysis, len(a.operation.analysis.args))
	resultGrammar := grammarDemandSnapshot(a.result.Grammar)
	occurrences := cloneFlagOccurrences(a.prefix.FlagOccurrences)
	frontierCopy := frontier.clone()
	pendingFlagValue := cloneFlagOccurrence(a.prefix.PendingFlagValue)
	//nolint:modernize // Explicit embedded value type is required with the other keyed fields.
	scanner := &grammarScanner{
		grammarSettlement: grammarSettlement{
			ctx:       ctx,
			operation: a.operation,
			analysis:  a.operation.analysis,
			demands:   a.demands,
		},
		scannerInput:        scannerInput,
		model:               model,
		result:              resultGrammar,
		current:             a.prefix.Current,
		flagsEnabled:        a.prefix.FlagsEnabled,
		delegated:           a.prefix.delegated,
		dashlessClosed:      true,
		genericEndOfOptions: a.prefix.GenericEndOfOptions,
		route:               grammarRouteArguments,
		occurrences:         occurrences,
		argumentFrontier:    frontierCopy,
		actionIncompatible:  a.prefix.actionIncompatible,
		ownershipCertain:    true,
		pendingFlagValue:    pendingFlagValue,
		index:               a.cursor + 1,
	}
	scanner.grammar = &scanner.result
	scanner.argumentFrontier.paths = []argumentPath{candidate.path}
	scanner.argumentFrontier.indices = append(append([]int(nil), frontier.indices...), a.cursor)
	scanner.ensureOwnership()
	return scanner, true
}

func cloneFlagOccurrences(source map[FlagID]int) map[FlagID]int {
	if len(source) == 0 {
		return nil
	}
	result := make(map[FlagID]int, len(source))
	maps.Copy(result, source)
	return result
}

func (a argumentAllocation) without(excluded int) argumentAllocation {
	result := make([]termAllocation, 0, len(a.Terms))
	for _, owned := range a.Terms {
		indices := make([]int, 0, len(owned.Indices))
		for _, index := range owned.Indices {
			if index != excluded {
				indices = append(indices, index)
			}
		}
		result = append(result, termAllocation{
			Term:    owned.Term,
			Indices: indices,
		})
	}
	a.Terms = result
	return a
}

func (a *argumentSearch) admit(target argumentCompletionTarget) {
	var duplicate int
	var found bool
	for index := range a.result.Targets {
		if a.result.Targets[index].Form == target.Form && a.result.Targets[index].Term == target.Term {
			duplicate = index
			found = true
			break
		}
	}
	if !found {
		a.result.Targets = append(a.result.Targets, target)
		return
	}
	if !equalArgumentCompletionPrior(a.result.Targets[duplicate], target) ||
		!a.result.Targets[duplicate].Allocation.equal(target.Allocation) {
		a.result.Ambiguous = true
	}
}

func (a *argumentSearch) fail(form ArgumentFormID, outcome formOutcome) {
	if a.result.Failure.Kind == grammarIssueNone {
		failureToken := firstIndex(a.prefix.argumentFrontier.indices)
		a.result.Failure = grammarIssue{
			Kind:       grammarIssueArgumentFormFailure,
			TokenIndex: failureToken,
			Command:    a.prefix.Current,
		}
	}
	a.failures.add(outcome.failures)
	for _, dependency := range outcome.blockedBy {
		a.result.Failure.blockedBy = appendUniqueDestination(a.result.Failure.blockedBy, dependency)
	}
	if !slices.Contains(a.result.Failure.Forms, form) {
		a.result.Failure.Forms = append(a.result.Failure.Forms, form)
	}
}

func cloneTermAllocations(allocations []termAllocation) []termAllocation {
	result := make([]termAllocation, len(allocations))
	for i, allocation := range allocations {
		result[i] = termAllocation{
			Term:    allocation.Term,
			Indices: append([]int(nil), allocation.Indices...),
		}
	}
	return result
}

func (a argumentAllocation) equal(right argumentAllocation) bool {
	if a.Form != right.Form || len(a.Terms) != len(right.Terms) {
		return false
	}
	for i := range a.Terms {
		if a.Terms[i].Term != right.Terms[i].Term || len(a.Terms[i].Indices) != len(right.Terms[i].Indices) {
			return false
		}
		for j := range a.Terms[i].Indices {
			if a.Terms[i].Indices[j] != right.Terms[i].Indices[j] {
				return false
			}
		}
	}
	return true
}

func equalArgumentCompletionPrior(left, right argumentCompletionTarget) bool {
	if left.Element != right.Element || len(left.PriorIndices) != len(right.PriorIndices) {
		return false
	}
	for i := range left.PriorIndices {
		if left.PriorIndices[i] != right.PriorIndices[i] {
			return false
		}
	}
	return true
}

// argumentCompletionTarget is one operation-effective argument term that can
// own the incomplete cursor token after the already-consumed positional
// prefix. PriorIndices are exactly the completed tokens owned by this term on
// that candidate path; bounded token-language completion uses them as its only
// prior token view.
type argumentCompletionTarget struct {
	Form         ArgumentFormID
	Term         ArgumentTermID
	TermIndex    int
	Kind         ArgumentTermKind
	Destination  ValueID
	Element      int
	PriorIndices []int

	// Allocation contains the complete positional tokens on this candidate
	// completion path. It deliberately excludes the incomplete cursor token.
	Allocation argumentAllocation
}

type argumentCompletionAnalysis struct {
	Grammar   grammarResult
	Targets   []argumentCompletionTarget
	Failure   grammarIssue
	Ambiguous bool
	Settled   bool
}

func (a argumentCompletionAnalysis) syntaxOnly() bool {
	return a.Settled && !a.Ambiguous && len(a.Targets) == 0 && a.Failure.Kind == grammarIssueNone
}

// completionDefaultAnalysis is the effective command scope reached when the
// cursor token does not have an authoritative explicit command/action owner.
// It follows the same namespace/profile/default selection chain as ordinary
// grammar without claiming the incomplete cursor token.
type completionDefaultAnalysis struct {
	Prefix          grammarPrefixResult
	StructuralOwner bool
	Settled         bool
}

// completionSyntaxCandidateKind identifies one statically recognized declaration kind
// that can remain syntactically viable at a cursor prefix. Presentation,
// lifecycle/visibility filtering, client matching, and completion callbacks are
// intentionally downstream concerns.
type completionSyntaxCandidateKind uint8

const (
	completionSyntaxCandidateUnknown completionSyntaxCandidateKind = iota
	completionSyntaxCandidateCommandEntry
	completionSyntaxCandidateCommandAction
	completionSyntaxCandidateFlagSpelling
	completionSyntaxCandidateFlagAction
)

// One syntax candidate has one declaration identity and its source order.
// A tag distinguishes command actions from flag actions, which share the
// ActionEntryID language but have different grammar consumers.
type completionSyntaxCandidate struct {
	kind     completionSyntaxCandidateKind
	entry    CommandEntryID
	action   ActionEntryID
	flag     FlagSpellingID
	Position declarationPosition
}

func (c completionSyntaxCandidate) CommandEntry() CommandEntryID {
	if c.kind == completionSyntaxCandidateCommandEntry {
		return c.entry
	}
	return 0
}

func (c completionSyntaxCandidate) ActionEntry() ActionEntryID {
	if c.kind == completionSyntaxCandidateCommandAction || c.kind == completionSyntaxCandidateFlagAction {
		return c.action
	}
	return 0
}

func (c completionSyntaxCandidate) FlagSpelling() FlagSpellingID {
	if c.kind == completionSyntaxCandidateFlagSpelling {
		return c.flag
	}
	return 0
}

type completionSyntaxCandidates struct {
	CommandOrder []completionSyntaxCandidate
	FlagOrder    []completionSyntaxCandidate
}

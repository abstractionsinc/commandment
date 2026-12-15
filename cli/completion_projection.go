package cli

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

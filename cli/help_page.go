package cli

import (
	"cmp"
	"slices"
)

type helpProjection struct {
	operation    *invocation
	model        *model
	grammarModel grammarView
	grammar      grammarResult
	states       map[conditionTarget]helpTargetState
	locale       Locale
	scheme       ReleaseScheme
	release      string
	target       CommandID
	scope        []string
	frontier     helpFrontier
	defaults     map[CommandID]struct{}
	providers    helpProviderOrigins
	helpGroups   []helpGroupRecord
	page         HelpPage
}

type helpProviderOrigins struct {
	entries  map[CommandEntryID]struct{}
	batches  map[CommandProviderID][]CommandEntryID
	commands map[CommandID]struct{}
}

func (op *invocation) buildHelpPage(grammar grammarResult, analysis helpAnalysis, locale Locale) (HelpPage, error) {
	if op == nil || op.analysis == nil {
		panic("cli: Help projection requires an invocation analysis")
	}
	if analysis.request.selection.Selected != grammar.Selection.Selected {
		panic("cli: Help projection request does not match authoritative grammar")
	}
	model := op.analysis.model
	grammarModel, ok := model.EffectiveGrammar()
	if !ok {
		panic("cli: completed Help analysis has no effective grammar")
	}
	target := analysis.request.selection.Selected
	targetRecord, ok := model.Command(target)
	if !ok {
		panic("cli: authoritative Help target cannot resolve")
	}
	// Completed analysis already settled every availability/visibility proposition.
	// Locale selection changes presentation, not these accepted target states.
	subject := commandConditionTarget(target)
	targetState, ok := analysis.states[subject]
	if !ok || !targetState.available {
		panic("cli: authoritative Help target is unavailable after completed analysis")
	}

	app := model.Application()
	scheme := app.release
	release := scheme.current()
	scope := model.pathNames(target)
	var version string
	actions, ok := model.IntrinsicActions()
	if ok {
		versionAction := actions.version
		if versionAction.present {
			version = versionAction.text
		}
	}
	name := helpCommandName(model, target)
	runnable := targetRecord.execution.Runnable()
	labels := defaultHelpLabels(app.frameworkLocalization, locale)
	page := HelpPage{
		Kind:               HelpPageCommand,
		Selection:          analysis.request.selection,
		ApplicationName:    app.name,
		Name:               name,
		Version:            version,
		SelectedPath:       append([]string(nil), scope...),
		RequestedPath:      append([]string(nil), analysis.request.requestedPath...),
		EvaluatedRelease:   release,
		Runnable:           runnable,
		FlagSpellings:      make(map[FlagSpellingID]HelpFlagSpelling),
		ValueDomainEntries: make(map[ValueDomainEntryID]HelpValueDomainEntry),
		Locale:             locale,
		Labels:             labels,
	}
	defaults := helpDefaultTargets(model, target, analysis.request.profiles, analysis.defaults)
	projection := helpProjection{
		operation:    op,
		model:        model,
		grammarModel: grammarModel,
		grammar:      grammar,
		states:       analysis.states,
		locale:       locale,
		scheme:       scheme,
		release:      release,
		target:       target,
		scope:        scope,
		frontier:     analysis.frontier,
		defaults:     defaults,
		helpGroups:   analysis.helpGroups,
		page:         page,
	}
	projection.providers = projection.providerOrigins()
	if err := projection.projectTargetPresentation(targetRecord); err != nil {
		return HelpPage{}, err
	}
	projection.page.CommandGroups = projection.commandGroups()
	argumentForms, err := projection.argumentForms()
	if err != nil {
		return HelpPage{}, err
	}
	projection.page.ArgumentForms = argumentForms
	flagGroups, err := projection.flagGroups()
	if err != nil {
		return HelpPage{}, err
	}
	projection.page.FlagGroups = flagGroups
	projection.page.Usage = buildHelpUsage(projection.page)
	return projection.page, nil
}

func (p *helpProjection) projectTargetPresentation(targetRecord commandRecord) error {
	if p.target == p.grammarModel.Root() {
		app := p.model.Application()
		p.page.Kind = HelpPageApplication
		p.page.Name = app.name
		p.page.Description = localizedDescription(app.localization, p.locale, app.description)
		examples := app.examples
		p.page.Examples = localizedExamples(app.localization, p.locale, examples)
		p.page.LifecycleState = LifecycleStateCurrent
		return nil
	}

	localization := p.operation.LocalizationForCommand(p.target)
	p.page.Description = localizedDescription(localization, p.locale, targetRecord.presentation.description)
	examples := targetRecord.presentation.examples
	p.page.Examples = localizedExamples(localization, p.locale, examples)
	canonical, ok := helpCanonicalEntry(p.model, p.grammarModel, p.target)
	if !ok {
		panic("cli: authoritative Help target has no canonical command entry")
	}
	entryRecord, ok := p.model.CommandEntry(canonical.id)
	if !ok {
		panic("cli: authoritative Help canonical command entry cannot resolve")
	}
	state, err := helpLifecycleState(p.scheme, entryRecord.lifecycle, p.release)
	if err != nil {
		return err
	}
	if !referenceAvailable(state) {
		panic("cli: authoritative Help target is unavailable for the evaluated release")
	}
	entryLocalization := p.operation.LocalizationForCommandEntry(canonical.id)
	p.page.Release = localizedReleaseLifecycle(entryLocalization, p.locale, entryRecord.lifecycle)
	p.page.LifecycleState = state
	return nil
}

func helpLifecycleState(scheme ReleaseScheme, lifecycle ReleaseLifecycle, release string) (LifecycleState, error) {
	if !scheme.valid() {
		if lifecycle.IntroducedIn == "" && lifecycle.DeprecatedIn == "" && lifecycle.RemovedIn == "" {
			return LifecycleStateCurrent, nil
		}
		panic("cli: accepted Help lifecycle requires an unavailable release scheme")
	}
	return referenceLifecycleState(scheme, lifecycle, release)
}

func localizedReleaseLifecycle(localization localizationSnapshot, locale Locale, lifecycle ReleaseLifecycle) ReleaseLifecycle {
	result := lifecycle
	result.Reason = referenceText(localization, string(locale), result.Reason)
	return result
}

func localizedDescription(localization localizationSnapshot, locale Locale, description Description) Description {
	short := referenceText(localization, string(locale), description.Short)
	long := referenceText(localization, string(locale), description.Long)
	returnedDescription := Description{
		Short: short,
		Long:  long,
	}
	return returnedDescription
}

func localizedExamples(localization localizationSnapshot, locale Locale, examples []Example) []Example {
	result := make([]Example, len(examples))
	for index, example := range examples {
		localized := referenceText(localization, string(locale), example.Description)
		result[index] = Example{
			Description: localized,
			CommandLine: example.CommandLine,
		}
	}
	return result
}

func helpCanonicalEntry(model *model, grammarModel grammarView, command CommandID) (commandEntryGrammar, bool) {
	record, ok := model.Command(command)
	if !ok {
		return commandEntryGrammar{}, false
	}
	parent, ok := record.Parent()
	if !ok {
		return commandEntryGrammar{}, false
	}
	for _, entry := range grammarModel.CommandEntries(parent) {
		if entry.target == command && entry.kind == CommandEntryCanonical {
			return entry, true
		}
	}
	return commandEntryGrammar{}, false
}

func helpCommandName(model *model, command CommandID) string {
	grammarModel, ok := model.EffectiveGrammar()
	if !ok || command == grammarModel.Root() {
		application := model.Application()
		return application.name
	}
	if entry, ok := helpCanonicalEntry(model, grammarModel, command); ok {
		return entry.name
	}
	return ""
}

func helpCommandPathIDs(model *model, command CommandID) []CommandID {
	grammarModel, ok := model.EffectiveGrammar()
	if !ok {
		panic("cli: completed Help projection cannot resolve required declaration state")
	}
	var reversed []CommandID
	current := command
	for {
		reversed = append(reversed, current)
		if current == grammarModel.Root() {
			break
		}
		record, ok := model.Command(current)
		if !ok {
			panic("cli: completed Help projection cannot resolve required declaration state")
		}
		parent, ok := record.Parent()
		if !ok {
			panic("cli: completed Help projection cannot resolve required declaration state")
		}
		current = parent
	}
	slices.Reverse(reversed)
	return reversed
}

func helpRequestedPath(model *model, grammar grammarResult) []string {
	grammarModel, ok := model.EffectiveGrammar()
	if !ok {
		return nil
	}
	var result []string
	for _, step := range grammar.Selection.Steps {
		if !step.Entry.present() {
			continue
		}
		record, ok := model.CommandEntry(step.Entry)
		if !ok {
			continue
		}
		for _, entry := range grammarModel.CommandEntries(record.parent) {
			if entry.id == step.Entry {
				result = append(result, entry.name)
				break
			}
		}
	}
	return result
}

func (p *helpProjection) providerOrigins() helpProviderOrigins {
	origins := helpProviderOrigins{
		entries:  make(map[CommandEntryID]struct{}),
		batches:  make(map[CommandProviderID][]CommandEntryID),
		commands: make(map[CommandID]struct{}),
	}
	for _, entry := range p.grammarModel.CommandEntries(p.target) {
		provider, ok := p.model.ProviderForCommandEntry(entry.id)
		if !ok {
			continue
		}
		origins.entries[entry.id] = struct{}{}
		origins.batches[provider] = append(origins.batches[provider], entry.id)
	}
	for _, command := range p.grammar.Selection.Path {
		if command == p.grammarModel.Root() {
			continue
		}
		entry, ok := helpCanonicalEntry(p.model, p.grammarModel, command)
		if !ok {
			continue
		}
		if _, ok := p.model.ProviderForCommandEntry(entry.id); ok {
			origins.commands[command] = struct{}{}
		}
	}
	return origins
}

type helpCommandCandidate struct {
	entry    CommandEntryID
	position declarationPosition
	value    HelpCommand
}

func (p *helpProjection) commandGroups() []HelpCommandGroup {
	candidates := make(map[CommandEntryID]helpCommandCandidate)
	var candidateOrder []CommandEntryID
	for _, entry := range p.grammarModel.CommandEntries(p.target) {
		if !entry.enabled || !grammarProfileApplies(p.grammar.SelectedProfiles, p.target, entry.profile) {
			continue
		}
		state := p.states[commandConditionTarget(entry.target)]
		if !state.available {
			continue
		}
		if !state.visible {
			continue
		}
		record, ok := p.model.CommandEntry(entry.id)
		if !ok {
			panic("cli: completed Help projection cannot resolve required declaration state")
		}
		entryProjection, err := p.model.projectCommandEntry(p.grammarModel, p.scheme, p.release, ReferenceVisibilityPublic, record, entry)
		if err != nil || !entryProjection.visible {
			continue
		}
		life := entryProjection.lifecycle
		presentation := record.presentation
		description := presentation.description
		localization := p.operation.LocalizationForCommandEntry(entry.id)
		if description.Short == "" && description.Long == "" {
			if command, ok := p.model.Command(entry.target); ok {
				description = command.presentation.description
				localization = p.operation.LocalizationForCommand(entry.target)
			}
		}
		if entry.kind == CommandEntryCanonical {
			if command, ok := p.model.Command(entry.target); ok && command.presentation.hidden {
				continue
			}
		}
		path := helpCommandPathIDs(p.model, entry.target)
		_, isDefault := p.defaults[entry.target]
		origin := DeclarationOriginApplication
		if _, provider := p.providers.entries[entry.id]; provider {
			origin = DeclarationOriginProvider
		}
		kind := helpCommandKind(entry.kind)
		projectedDescription := localizedDescription(localization, p.locale, description)
		runnable := p.commandRunnable(entry.target)
		hasSubcommands := p.hasSubcommands(entry.target)
		releaseLocalization := p.operation.LocalizationForCommandEntry(entry.id)
		release := localizedReleaseLifecycle(releaseLocalization, p.locale, record.lifecycle)
		candidate := HelpCommand{
			Kind:           kind,
			Origin:         origin,
			CommandEntry:   entry.id,
			TargetPath:     path,
			Name:           entry.name,
			Description:    projectedDescription,
			Default:        isDefault,
			Runnable:       runnable,
			HasSubcommands: hasSubcommands,
			Release:        release,
			LifecycleState: life,
		}
		candidates[entry.id] = helpCommandCandidate{
			entry:    entry.id,
			position: entry.position,
			value:    candidate,
		}
		candidateOrder = append(candidateOrder, entry.id)
	}

	var actions []helpCommandCandidate
	for _, action := range p.grammarModel.ActionCommands(p.target) {
		if !action.enabled {
			continue
		}
		record, ok := p.model.ActionEntry(action.id)
		if !ok {
			continue
		}
		if record.presentation.hidden {
			continue
		}
		life, err := helpLifecycleState(p.scheme, record.lifecycle, p.release)
		if err != nil || !referenceAvailable(life) {
			continue
		}
		localization := p.actionLocalization(record)
		actionDescription := localizedDescription(localization, p.locale, record.presentation.description)
		actionRelease := localizedReleaseLifecycle(localization, p.locale, record.lifecycle)
		candidate := helpCommandCandidate{
			position: action.position,
			value: HelpCommand{
				Kind:           HelpCommandAction,
				Origin:         record.origin,
				ActionEntry:    action.id,
				Name:           action.name,
				Description:    actionDescription,
				Release:        actionRelease,
				LifecycleState: life,
			},
		}
		actions = append(actions, candidate)
	}

	assigned := make(map[CommandEntryID]struct{})
	var groups []HelpCommandGroup
	for _, group := range p.helpGroups {
		if group.command != p.target {
			continue
		}
		if group.Family() != helpGroupFamilyCommand {
			continue
		}
		if !grammarProfileApplies(p.grammar.SelectedProfiles, p.target, group.profile) {
			continue
		}
		commandLocalization := p.operation.LocalizationForCommand(p.target)
		title := referenceText(commandLocalization, string(p.locale), group.title)
		public := HelpCommandGroup{
			Kind: HelpGroupDeclared,
			Classification: HelpGroupClassification{
				CommandPath: append([]string(nil), p.scope...),
				Profile:     group.profile,
				SourceTitle: group.title,
			},
			Title: title,
			Order: group.order,
		}
		for _, item := range group.commandEntries() {
			switch item.kind {
			case HelpCommandGroupEntryCommandEntry:
				candidate, ok := candidates[item.CommandEntry()]
				if !ok {
					continue
				}
				if _, used := assigned[candidate.entry]; used {
					continue
				}
				public.Commands = append(public.Commands, candidate.value)
				assigned[candidate.entry] = struct{}{}
			case HelpCommandGroupEntryCommandProvider:
				for _, entryID := range p.providers.batches[item.Provider()] {
					candidate, ok := candidates[entryID]
					if !ok {
						continue
					}
					if _, used := assigned[entryID]; used {
						continue
					}
					public.Commands = append(public.Commands, candidate.value)
					assigned[entryID] = struct{}{}
				}
			case HelpCommandGroupEntryUnknown:
			}
		}
		if public.Order == HelpGroupOrderName {
			compareCommands := func(left, right HelpCommand) int {
				return cmp.Compare(left.Name, right.Name)
			}
			slices.SortStableFunc(public.Commands, compareCommands)
		}
		if len(public.Commands) != 0 {
			groups = append(groups, public)
		}
	}

	var remaining []helpCommandCandidate
	for _, id := range candidateOrder {
		if _, used := assigned[id]; !used {
			remaining = append(remaining, candidates[id])
		}
	}
	remaining = append(remaining, actions...)
	compareRemaining := func(left, right helpCommandCandidate) int { return cmp.Compare(left.position, right.position) }
	slices.SortStableFunc(remaining, compareRemaining)
	if len(remaining) != 0 {
		group := HelpCommandGroup{
			Kind: HelpGroupDefault,
			Classification: HelpGroupClassification{
				CommandPath: append([]string(nil), p.scope...),
			},
			Title: p.page.Labels.Commands,
			Order: HelpGroupOrderDeclaration,
		}
		for _, candidate := range remaining {
			group.Commands = append(group.Commands, candidate.value)
		}
		groups = append(groups, group)
	}
	return groups
}

func helpCommandKind(kind CommandEntryKind) HelpCommandKind {
	switch kind {
	case CommandEntryCanonical:
		return HelpCommandCanonical
	case CommandEntryAlias:
		return HelpCommandAlias
	case CommandEntryShortcut:
		return HelpCommandShortcut
	default:
		return HelpCommandUnknown
	}
}

func (p *helpProjection) commandRunnable(command CommandID) bool {
	record, ok := p.model.Command(command)
	return ok && record.execution.Runnable()
}

func (p *helpProjection) hasSubcommands(command CommandID) bool {
	for _, entry := range p.grammarModel.CommandEntries(command) {
		if entry.enabled && grammarProfileApplies(p.grammar.SelectedProfiles, command, entry.profile) {
			return true
		}
	}
	providers := providerRecordsForOwner(p.model, command)
	providerRecords := effectiveProviderRecords(providers, command, p.grammar.SelectedProfiles)
	return len(providerRecords) != 0
}

func (p *helpProjection) actionLocalization(record actionEntryRecord) localizationSnapshot {
	if record.origin == DeclarationOriginFrontend {
		return localizationSnapshot{}
	}
	return p.operation.LocalizationForCommand(record.parent)
}

func (p *helpProjection) argumentForms() ([]HelpArgumentForm, error) {
	result := make([]HelpArgumentForm, 0, len(p.frontier.forms))
	for _, form := range p.frontier.forms {
		state := p.states[argumentFormConditionTarget(form.id)]
		if !state.available {
			continue
		}
		if !state.visible {
			continue
		}
		record, ok := p.model.ArgumentForm(form.id)
		if !ok {
			panic("cli: completed Help projection cannot resolve required declaration state")
		}
		life, err := helpLifecycleState(p.scheme, record.lifecycle, p.release)
		if err != nil || !referenceAvailable(life) {
			continue
		}
		public := HelpArgumentForm{
			ID: form.id,
		}
		for _, term := range form.terms {
			if !term.Enabled() {
				continue
			}
			termState := p.states[argumentTermConditionTarget(term.id)]
			if !termState.available {
				continue
			}
			if !termState.visible {
				continue
			}
			termRecord, ok := p.model.ArgumentTerm(term.id)
			if !ok {
				continue
			}
			if termRecord.presentation.hidden {
				continue
			}
			termLife, err := helpLifecycleState(p.scheme, termRecord.lifecycle, p.release)
			if err != nil || !referenceAvailable(termLife) {
				continue
			}
			localization := p.operation.LocalizationForCommand(record.command)
			kind := term.Kind()
			typ, sequence := p.argumentTermValueType(term)
			if sequence {
				kind = ArgumentTermSequence
			}
			literal := term.Literal()
			termDescription := referenceText(localization, string(p.locale), termRecord.presentation.description.Short)
			termCount := countRange(term.count)
			optional := term.count.minimum == 0
			endOfOptions := term.EndOfOptions()
			sensitive := p.termSensitive(term)
			hyphenValues := term.HyphenValues()
			release := localizedReleaseLifecycle(localization, p.locale, termRecord.lifecycle)
			publicTerm := HelpArgumentTerm{
				ID:              term.id,
				Kind:            kind,
				Name:            termRecord.name,
				Literal:         literal,
				Description:     termDescription,
				Type:            typ,
				Count:           termCount,
				Optional:        optional,
				Greedy:          term.allocation == argumentAllocationGreedy,
				Minimal:         term.allocation == argumentAllocationMinimal,
				EndOfOptions:    endOfOptions,
				Hidden:          false,
				Sensitive:       sensitive,
				SourceSensitive: termRecord.sourceSensitive,
				HyphenValues:    hyphenValues,
				Release:         release,
				LifecycleState:  termLife,
			}
			if term.Kind() == ArgumentTermTokens {
				fragments := term.TokenSyntax()
				publicTerm.TokenLanguage = &TokenLanguageSyntax{
					Fragments: fragments,
				}
			}
			if destination, present := term.Destination(); present {
				uses, err := p.valueDomainUses(destination)
				if err != nil {
					return nil, err
				}
				publicTerm.ValueDomainUses = uses
			}
			public.Terms = append(public.Terms, publicTerm)
		}
		result = append(result, public)
	}
	return result, nil
}

func (p *helpProjection) argumentTermValueType(term argumentTermGrammar) (ValueType, bool) {
	destination, present := term.Destination()
	if !present {
		return ValueType{}, false
	}
	record, ok := p.model.Destination(destination)
	if !ok {
		panic("cli: completed Help projection cannot resolve argument destination semantics")
	}
	definition, ok := record.Definition()
	if !ok {
		panic("cli: completed Help projection cannot resolve argument destination semantics")
	}
	valueTypeDef, present := definition.ValueType()
	if !present {
		return ValueType{}, false
	}
	sequence := term.Kind() == ArgumentTermValue &&
		valueTypeDef.Kind == ValueKindSequence
	return valueTypeDef, sequence
}

func (p *helpProjection) termSensitive(term argumentTermGrammar) bool {
	destination, ok := term.Destination()
	if !ok {
		return false
	}
	record, ok := p.model.Destination(destination)
	return ok && record.sensitive
}

type helpFlagCandidate struct {
	scope    int
	position declarationPosition
	value    HelpFlag
}

func (p *helpProjection) flagGroups() ([]HelpFlagGroup, error) {
	local := make(map[FlagID]helpFlagCandidate)
	var localOrder []FlagID
	var localActions []helpFlagCandidate
	var inherited []helpFlagCandidate
	pathRank := make(map[CommandID]int, len(p.grammar.Selection.Path))
	for index, command := range p.grammar.Selection.Path {
		pathRank[command] = index
	}
	var shadowed map[string]struct{}
	targetDialect, hasTargetDialect := p.grammarModel.Dialect(p.target)
	if hasTargetDialect {
		shadowed = shadowedFlagNames(p.frontier.flags, p.target, targetDialect)
	}
	for _, flag := range p.frontier.flags {
		id := flag.id
		state := p.states[flagConditionTarget(id)]
		if !state.available {
			continue
		}
		if !state.visible {
			continue
		}
		record, ok := p.model.Flag(id)
		if !ok {
			continue
		}
		if record.presentation.hidden {
			continue
		}
		life, err := helpLifecycleState(p.scheme, record.lifecycle, p.release)
		if err != nil || !referenceAvailable(life) {
			continue
		}
		spellings, err := p.flagSpellings(flag, shadowed, targetDialect)
		if err != nil {
			return nil, err
		}
		if len(spellings) == 0 {
			continue
		}
		domainUses, err := p.valueDomainUses(record.destination)
		if err != nil {
			return nil, err
		}
		ownerPath := p.model.pathNames(flag.command)
		origin := DeclarationOriginApplication
		if _, provider := p.providers.commands[flag.command]; provider {
			origin = DeclarationOriginProvider
		}
		commandLocalization := p.operation.LocalizationForCommand(flag.command)
		description := referenceText(commandLocalization, string(p.locale), record.presentation.description.Short)
		occurrences := countRange(flag.occurrences)
		valuesPerOccurrence := countRange(flag.valuesPerOccurrence)
		sensitive := p.flagSensitive(record)
		releaseLocalization := p.operation.LocalizationForCommand(flag.command)
		release := localizedReleaseLifecycle(releaseLocalization, p.locale, record.lifecycle)
		candidate := helpFlagCandidate{
			scope:    pathRank[flag.command],
			position: flag.position,
			value: HelpFlag{
				Origin:              origin,
				Flag:                id,
				FlagSpellings:       spellings,
				ValueName:           record.valueName,
				Description:         description,
				OwnerPath:           ownerPath,
				Occurrences:         occurrences,
				ValuesPerOccurrence: valuesPerOccurrence,
				Placement:           flag.placement,
				Required:            record.required,
				Sensitive:           sensitive,
				LocaleSelector:      record.localeSelector,
				Release:             release,
				LifecycleState:      life,
				ValueDomainUses:     domainUses,
			},
		}
		if flag.command == p.target {
			local[id] = candidate
			localOrder = append(localOrder, id)
		} else {
			inherited = append(inherited, candidate)
		}
	}
	for _, command := range p.grammar.Selection.Path {
		for _, action := range p.grammarModel.ActionFlags(command) {
			if !action.enabled {
				continue
			}
			if command != p.target && action.placement != FlagPlacementSubtree {
				continue
			}
			record, ok := p.model.ActionEntry(action.id)
			if !ok {
				continue
			}
			if record.presentation.hidden {
				continue
			}
			life, err := helpLifecycleState(p.scheme, record.lifecycle, p.release)
			if err != nil || !referenceAvailable(life) {
				continue
			}
			localization := p.actionLocalization(record)
			description := referenceText(localization, string(p.locale), record.presentation.description.Short)
			ownerPath := p.model.pathNames(command)
			occurrences := Count.Optional()
			valuesPerOccurrence := Count.Exactly(0)
			release := localizedReleaseLifecycle(localization, p.locale, record.lifecycle)
			candidate := helpFlagCandidate{
				scope:    pathRank[command],
				position: action.position,
				value: HelpFlag{
					Origin:      record.origin,
					ActionEntry: action.id,
					ActionSpelling: FlagSpelling{
						Kind:      action.kind,
						Text:      action.text,
						ValueMode: FlagValueModeNone,
					},
					Description:         description,
					OwnerPath:           ownerPath,
					Occurrences:         occurrences,
					ValuesPerOccurrence: valuesPerOccurrence,
					Placement:           action.placement,
					Release:             release,
					LifecycleState:      life,
				},
			}
			if command == p.target {
				localActions = append(localActions, candidate)
			} else {
				inherited = append(inherited, candidate)
			}
		}
	}

	assigned := make(map[FlagID]struct{})
	var result []HelpFlagGroup
	for _, group := range p.helpGroups {
		if group.command != p.target {
			continue
		}
		if group.Family() != helpGroupFamilyFlag {
			continue
		}
		if !grammarProfileApplies(p.grammar.SelectedProfiles, p.target, group.profile) {
			continue
		}
		commandLocalization := p.operation.LocalizationForCommand(p.target)
		title := referenceText(commandLocalization, string(p.locale), group.title)
		public := HelpFlagGroup{
			Kind: HelpGroupDeclared,
			Classification: HelpGroupClassification{
				CommandPath: append([]string(nil), p.scope...),
				Profile:     group.profile,
				SourceTitle: group.title,
			},
			Title: title,
			Order: group.order,
		}
		for _, id := range group.flags() {
			candidate, ok := local[id]
			if !ok {
				continue
			}
			if _, used := assigned[id]; used {
				continue
			}
			public.Flags = append(public.Flags, candidate.value)
			assigned[id] = struct{}{}
		}
		if public.Order == HelpGroupOrderName {
			sortNames := make(map[FlagID]string, len(public.Flags))
			for _, flag := range public.Flags {
				sortNames[flag.Flag] = helpFlagSortName(flag, p.page.FlagSpellings)
			}
			compareFlags := func(left, right HelpFlag) int {
				return cmp.Compare(sortNames[left.Flag], sortNames[right.Flag])
			}
			slices.SortStableFunc(public.Flags, compareFlags)
		}
		if len(public.Flags) != 0 {
			result = append(result, public)
		}
	}
	var remaining []helpFlagCandidate
	for _, id := range localOrder {
		if _, used := assigned[id]; !used {
			remaining = append(remaining, local[id])
		}
	}
	remaining = append(remaining, localActions...)
	compareRemaining := func(left, right helpFlagCandidate) int { return cmp.Compare(left.position, right.position) }
	slices.SortStableFunc(remaining, compareRemaining)
	if len(remaining) != 0 {
		group := HelpFlagGroup{
			Kind: HelpGroupDefault,
			Classification: HelpGroupClassification{
				CommandPath: append([]string(nil), p.scope...),
			},
			Title: p.page.Labels.Flags,
			Order: HelpGroupOrderDeclaration,
		}
		for _, candidate := range remaining {
			group.Flags = append(group.Flags, candidate.value)
		}
		result = append(result, group)
	}
	compareInherited := func(left, right helpFlagCandidate) int {
		scopeOrder := cmp.Compare(left.scope, right.scope)
		positionOrder := cmp.Compare(left.position, right.position)
		return cmp.Or(scopeOrder, positionOrder)
	}
	slices.SortStableFunc(inherited, compareInherited)
	if len(inherited) != 0 {
		group := HelpFlagGroup{
			Kind: HelpGroupInherited,
			Classification: HelpGroupClassification{
				CommandPath: append([]string(nil), p.scope...),
			},
			Title: p.page.Labels.GlobalFlags,
			Order: HelpGroupOrderDeclaration,
		}
		for _, candidate := range inherited {
			group.Flags = append(group.Flags, candidate.value)
		}
		result = append(result, group)
	}
	return result, nil
}

func (p *helpProjection) flagSensitive(flag flagRecord) bool {
	record, ok := p.model.Destination(flag.destination)
	return ok && record.sensitive
}

func (p *helpProjection) flagSpellings(flag flagGrammar, shadowed map[string]struct{}, targetDialect dialect) ([]FlagSpellingID, error) {
	grammarSpellings := flag.Spellings()
	grammarByID := make(map[FlagSpellingID]flagSpellingGrammar, len(grammarSpellings))
	for _, spelling := range grammarSpellings {
		grammarByID[spelling.id] = spelling
	}
	replacements := make(map[FlagSpellingID]FlagSpellingID)
	for _, replacement := range p.model.ReplacementsForCommand(flag.command) {
		if replacement.source.Kind() != declarationReplacementKindFlagSpelling ||
			replacement.target.Kind() != declarationReplacementKindFlagSpelling {
			continue
		}
		source := replacement.source.FlagSpelling()
		target := replacement.target.FlagSpelling()
		if source.present() && target.present() {
			replacements[source] = target
		}
	}
	result := make([]FlagSpellingID, 0, len(grammarSpellings))
	for _, spelling := range grammarSpellings {
		if flag.command != p.target && len(shadowed) != 0 {
			if name, ok := normalizeName(targetDialect.flagNormalization, spelling.text); ok {
				if _, isShadowed := shadowed[name]; isShadowed {
					continue
				}
			}
		}
		record, ok := p.model.FlagSpelling(spelling.id)
		if !ok {
			panic("cli: completed Help projection cannot resolve required declaration state")
		}
		life, err := helpLifecycleState(p.scheme, record.lifecycle, p.release)
		if err != nil {
			return nil, err
		}
		if !referenceAvailable(life) {
			continue
		}
		if record.hidden {
			continue
		}
		if err := p.ensureFlagSpelling(flag, grammarByID, replacements, spelling.id); err != nil {
			return nil, err
		}
		result = append(result, spelling.id)
	}
	return result, nil
}

func (p *helpProjection) ensureFlagSpelling(flag flagGrammar, grammarByID map[FlagSpellingID]flagSpellingGrammar, replacements map[FlagSpellingID]FlagSpellingID, id FlagSpellingID) error {
	publicID := id
	if _, exists := p.page.FlagSpellings[publicID]; exists {
		return nil
	}
	record, ok := p.model.FlagSpelling(id)
	if !ok || record.flag != flag.id {
		panic("cli: completed Help projection cannot resolve required declaration state")
	}
	spelling, ok := grammarByID[id]
	if !ok || spelling.flag != flag.id {
		panic("cli: completed Help projection cannot resolve required declaration state")
	}
	life, err := helpLifecycleState(p.scheme, record.lifecycle, p.release)
	if err != nil {
		return err
	}
	destination, ok := p.model.Destination(flag.destination)
	if !ok {
		return errInvalidModelTopology
	}
	publicSpelling, err := projectFlagSpelling(spelling, destination)
	if err != nil {
		return err
	}
	replacement := replacements[id]
	localization := p.operation.LocalizationForCommand(flag.command)
	release := localizedReleaseLifecycle(localization, p.locale, record.lifecycle)
	p.page.FlagSpellings[publicID] = HelpFlagSpelling{
		ID:             publicID,
		Spelling:       publicSpelling,
		Release:        release,
		LifecycleState: life,
		Replacement:    replacement,
	}
	if replacement.present() {
		if err := p.ensureFlagSpelling(flag, grammarByID, replacements, replacement); err != nil {
			return err
		}
	}
	return nil
}

func (p *helpProjection) valueDomainUses(destination ValueID) ([]HelpValueDomainUse, error) {
	if !destination.present() {
		return nil, nil
	}
	application := p.model.Application()
	localization := application.localization
	if record, ok := p.model.Destination(destination); ok {
		localization = p.operation.LocalizationForCommand(record.command)
	}
	var result []HelpValueDomainUse
	for _, domain := range p.model.ValueDomains() {
		for _, use := range domain.uses {
			if use.destination != destination {
				continue
			}
			public := HelpValueDomainUse{
				Kind: use.kind,
			}
			for _, entryID := range domain.entries() {
				record, ok := p.model.DomainEntry(entryID)
				if !ok {
					panic("cli: completed Help projection cannot resolve required declaration state")
				}
				life, err := helpLifecycleState(p.scheme, record.lifecycle, p.release)
				if err != nil {
					return nil, err
				}
				if !referenceAvailable(life) {
					continue
				}
				if record.hidden {
					continue
				}
				if err := p.ensureValueDomainEntry(entryID, localization); err != nil {
					return nil, err
				}
				public.Entries = append(public.Entries, entryID)
			}
			result = append(result, public)
		}
	}
	return result, nil
}

func (p *helpProjection) ensureValueDomainEntry(id ValueDomainEntryID, localization localizationSnapshot) error {
	publicID := id
	if _, exists := p.page.ValueDomainEntries[publicID]; exists {
		return nil
	}
	record, ok := p.model.DomainEntry(id)
	if !ok {
		panic("cli: completed Help projection cannot resolve required declaration state")
	}
	life, err := helpLifecycleState(p.scheme, record.lifecycle, p.release)
	if err != nil {
		return err
	}
	canonical := record.Canonical()
	canonicalRecord, ok := p.model.DomainEntry(canonical)
	if !ok {
		panic("cli: completed Help projection cannot resolve required declaration state")
	}
	replacement, hasReplacement := record.Replacement()
	var publicReplacement ValueDomainEntryID
	if hasReplacement {
		publicReplacement = replacement
	}
	recordKind := record.Kind()
	kind := valueDomainEntryKind(recordKind)
	canonicalDescription := canonicalRecord.Description()
	description := referenceText(localization, string(p.locale), canonicalDescription)
	release := localizedReleaseLifecycle(localization, p.locale, record.lifecycle)
	p.page.ValueDomainEntries[publicID] = HelpValueDomainEntry{
		ID:             publicID,
		Kind:           kind,
		Name:           record.name,
		Canonical:      canonical,
		Description:    description,
		Release:        release,
		LifecycleState: life,
		Replacement:    publicReplacement,
	}
	if canonical != id {
		if err := p.ensureValueDomainEntry(canonical, localization); err != nil {
			return err
		}
	}
	if hasReplacement {
		if err := p.ensureValueDomainEntry(replacement, localization); err != nil {
			return err
		}
	}
	return nil
}

func helpFlagSortName(flag HelpFlag, spellings map[FlagSpellingID]HelpFlagSpelling) string {
	if flag.ActionEntry != 0 {
		return flag.ActionSpelling.Text
	}
	for _, kind := range []FlagSpellingKind{FlagSpellingLong, FlagSpellingLiteral, FlagSpellingShort} {
		for _, id := range flag.FlagSpellings {
			spelling, ok := spellings[id]
			if ok && spelling.Spelling.Kind == kind {
				return spelling.Spelling.Text
			}
		}
	}
	return ""
}

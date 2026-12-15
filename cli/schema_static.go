package cli

import (
	"slices"
)

func (p *projectionSource) newSchema() *Schema {
	localization := publicLocalization(p.application.localization)
	commandOrder := slices.Clone(p.commandOrder)
	result := &Schema{
		Localization:       localization,
		Root:               p.root,
		CommandOrder:       commandOrder,
		Commands:           make(map[CommandID]CommandSchema, len(p.records.commands)),
		CommandEntries:     make(map[CommandEntryID]CommandEntrySchema, len(p.records.commandEntries)),
		ActionEntries:      make(map[ActionEntryID]ActionEntrySchema, len(p.records.actionEntries)),
		CommandDefaults:    make(map[CommandDefaultID]CommandDefaultSchema, len(p.records.defaults)),
		CommandProviders:   make(map[CommandProviderID]CommandProviderSchema, len(p.records.providers)),
		Flags:              make(map[FlagID]FlagSchema, len(p.records.flags)),
		FlagSpellings:      make(map[FlagSpellingID]FlagSpellingSchema, len(p.records.flagSpellings)),
		ArgumentForms:      make(map[ArgumentFormID]ArgumentFormSchema, len(p.records.argumentForms)),
		ArgumentTerms:      make(map[ArgumentTermID]ArgumentTermSchema, len(p.records.argumentTerms)),
		Values:             make(map[ValueID]ValueSchema, len(p.records.destinations)),
		Facts:              make(map[ValueID]FactSchema),
		EnvironmentInputs:  make(map[EnvironmentInputID]EnvironmentInputSchema, len(p.records.environmentInputs)),
		ValueDomains:       make([]ValueDomainSchema, 0, len(p.records.valueDomains)),
		ValueDomainEntries: make(map[ValueDomainEntryID]ValueDomainEntrySchema, len(p.records.domainEntries)),
		SignalPolicies:     make(map[SignalPolicyID]SignalPolicySchema, len(p.records.signalPolicies)),
		SignalEndpoints:    make(map[SignalEndpointID]SignalEndpoint, len(p.records.signalEndpoints)),
	}
	result.EvaluatedRelease = p.application.release.current()
	return result
}

func (p *projectionSource) projectSchema() (*Schema, error) {
	result := p.newSchema()
	if err := p.projectCommands(result); err != nil {
		return nil, err
	}
	if err := p.projectCommandEntries(result); err != nil {
		return nil, err
	}
	if err := p.projectActionsAndGrammar(result); err != nil {
		return nil, err
	}
	if err := p.projectValuesAndDomains(result); err != nil {
		return nil, err
	}
	if err := p.projectStaticRelations(result); err != nil {
		return nil, err
	}
	return result, nil
}

func (p *projectionSource) lifecycleState(lifecycle ReleaseLifecycle) (LifecycleState, error) {
	state, err := evaluateLifecycle(p.application.release, lifecycle, "")
	if err != nil {
		return LifecycleStateUnknown, err
	}
	switch state {
	case LifecycleStateNotIntroduced, LifecycleStateCurrent, LifecycleStateDeprecated, LifecycleStateRemoved:
		return state, nil
	default:
		return LifecycleStateUnknown, errInvalidModelTopology
	}
}

func (p *projectionSource) projectCommands(result *Schema) error {
	for _, id := range p.commandOrder {
		flags := slices.Clone(p.flagsByCommand[id])
		entries := slices.Clone(p.entriesByParent[id])
		if err := p.projectCommand(result, id, flags, entries); err != nil {
			return err
		}
	}
	return nil
}

func (p *projectionSource) projectCommand(result *Schema, id CommandID, flags []FlagID, entries []CommandEntryID) error {
	record, _ := p.command(id)
	path, err := p.commandPath(id)
	if err != nil {
		return err
	}
	name := p.application.name
	var canonicalEntry CommandEntryID
	state := LifecycleStateCurrent
	if id != p.root {
		entryID, ok := p.canonicalEntries[id]
		if !ok {
			return errInvalidModelTopology
		}
		entry, _ := p.commandEntry(entryID)
		grammar := p.entryGrammar[entryID]
		canonicalEntry = entryID
		name = grammar.name
		state, err = p.lifecycleState(entry.lifecycle)
		if err != nil {
			return err
		}
	}
	dialect, _ := p.grammar.Dialect(id)
	publicDialect, err := dialect.project()
	if err != nil {
		return err
	}
	profiles, present, err := p.projectGrammarProfileSet(id)
	if err != nil {
		return err
	}
	var profileSet *GrammarProfileSet
	if present {
		profileSet = &profiles
	}
	presentation := record.presentation
	children := slices.Clone(p.childrenByCommand[id])
	origin := p.declarationOrigin(id)
	examples := presentation.Examples()
	runnable := record.execution.Runnable()
	access := record.access.project()
	help := p.projectHelp(id)
	argumentForms := slices.Clone(p.formsByCommand[id])
	signalPolicies := slices.Clone(p.signalPoliciesByCommand[id])
	actionEntries := slices.Clone(p.actionEntriesByParent[id])
	commandDefaults := slices.Clone(p.defaultsByParent[id])
	commandProviders := slices.Clone(p.providersByParent[id])
	result.Commands[id] = CommandSchema{
		ID:                 id,
		CanonicalEntry:     canonicalEntry,
		Parent:             record.parent,
		Children:           children,
		Origin:             origin,
		Name:               name,
		Path:               path,
		Description:        presentation.description,
		Examples:           examples,
		Hidden:             presentation.hidden,
		Runnable:           runnable,
		RequiresSubcommand: record.requireSubcommand,
		LifecycleState:     state,
		Access:             access,
		Dialect:            &publicDialect,
		Profiles:           profileSet,
		Help:               help,
		Flags:              flags,
		ArgumentForms:      argumentForms,
		SignalPolicies:     signalPolicies,
		CommandEntries:     entries,
		ActionEntries:      actionEntries,
		CommandDefaults:    commandDefaults,
		CommandProviders:   commandProviders,
	}
	return nil
}

func (p *projectionSource) projectCommandEntries(result *Schema) error {
	for _, record := range p.records.commandEntries {
		state, err := p.lifecycleState(record.lifecycle)
		if err != nil {
			return err
		}
		grammar := p.entryGrammar[record.meta.id]
		origin := p.declarationOrigin(record.target)
		examples := record.presentation.Examples()
		public := CommandEntrySchema{
			ID:               record.meta.id,
			Parent:           record.parent,
			Kind:             grammar.kind,
			Origin:           origin,
			DeclarationIndex: int(record.meta.position),
			Profile:          record.meta.profile,
			Name:             grammar.name,
			Description:      record.presentation.description,
			Examples:         examples,
			Hidden:           record.presentation.hidden,
			Release:          record.lifecycle,
			LifecycleState:   state,
		}
		if record.shortcut != nil {
			public.Args = slices.Clone(record.shortcut.args)
			public.AppendArgs = slices.Clone(record.shortcut.appendArgs)
			public.Defaults, err = projectShortcutDefaults(record.shortcut, p.destination)
			if err != nil {
				return err
			}
		}
		public.TargetPath = p.pathCommandIDs(record.target)
		result.CommandEntries[record.meta.id] = public
	}
	return nil
}

func (p *projectionSource) pathCommandIDs(target CommandID) []CommandID {
	var reverse []CommandID
	for target.present() {
		reverse = append(reverse, target)
		if target == p.root {
			break
		}
		record, ok := p.command(target)
		if !ok {
			return nil
		}
		parent, ok := record.Parent()
		if !ok {
			return nil
		}
		target = parent
	}
	result := make([]CommandID, len(reverse))
	for index := range reverse {
		result[len(reverse)-1-index] = reverse[index]
	}
	return result
}

func projectShortcutDefaults(shortcut *shortcutDefinition, destination func(ValueID) (destinationRecord, bool)) ([]CommandShortcutDefaultSchema, error) {
	var result []CommandShortcutDefaultSchema
	for _, value := range shortcut.defaults {
		if !value.Valid() {
			return nil, errInvalidModelTopology
		}
		var projected CommandShortcutDefaultSchema
		switch payload := value.payload.(type) {
		case shortcutDestinationDefault:
			record, ok := destination(payload.destination)
			if !ok {
				return nil, errInvalidModelTopology
			}
			sensitive := record.sensitive || value.sensitive
			projectedValue, err := projectValueDefaultRecord(record, payload.value, sensitive)
			if err != nil {
				return nil, err
			}
			projected.Destination = payload.destination
			projected.Value = projectedValue
		case shortcutFlagDefault:
			projected.Spelling = payload.spelling
			sensitive := value.sensitive
			for _, text := range payload.values {
				literal := ValueLiteral{
					Type: ValueType{
						Kind: ValueKindString,
					},
					Text:      text,
					Sensitive: sensitive,
				}
				if sensitive {
					literal.Text = ""
					literal.Redacted = true
				}
				projected.Values = append(projected.Values, literal)
			}
		default:
			return nil, errInvalidModelTopology
		}
		result = append(result, projected)
	}
	return result, nil
}

func (p *projectionSource) projectGrammarProfileSet(command CommandID) (GrammarProfileSet, bool, error) {
	ids := p.profilesByCommand[command]
	if len(ids) == 0 {
		return GrammarProfileSet{}, false, nil
	}
	set := GrammarProfileSet{
		Profiles: make(map[GrammarProfileID]GrammarProfile, len(ids)),
	}
	var selectorLanguage valueLanguage
	var selectorLanguageLoaded bool
	var defaultReachability Reachability
	for _, id := range ids {
		record, ok := p.grammarProfile(id)
		if !ok {
			return GrammarProfileSet{}, false, errInvalidModelTopology
		}
		selector, _ := record.Selector()
		if set.Selector == 0 {
			set.Selector = selector
		} else if set.Selector != selector {
			return GrammarProfileSet{}, false, errInvalidModelTopology
		}
		dialect, _ := record.Dialect()
		publicDialect, err := dialect.project()
		if err != nil {
			return GrammarProfileSet{}, false, err
		}
		var value string
		if !record.defaultCase {
			if !selectorLanguageLoaded {
				destination, _ := p.destination(selector)
				definition, _ := destination.Definition()
				selectorLanguage, _ = definition.Language()
				selectorLanguageLoaded = true
			}
			raw, _ := record.Value()
			value, err = selectorLanguage.Format(raw)
			if err != nil {
				return GrammarProfileSet{}, false, errInvalidModelTopology
			}
		}
		reachability := p.analysis.GrammarProfile(record.meta.id)
		item := GrammarProfile{
			ID:           record.meta.id,
			Value:        value,
			Origin:       DeclarationOriginApplication,
			Reachability: reachability,
			Dialect:      publicDialect,
		}
		set.Profiles[item.ID] = item
		if record.defaultCase {
			if set.Default != 0 {
				return GrammarProfileSet{}, false, errInvalidModelTopology
			}
			set.Default = item.ID
			defaultReachability = reachability
		} else {
			set.Cases = append(set.Cases, item.ID)
		}
	}
	if set.Selector == 0 {
		return GrammarProfileSet{}, false, errInvalidModelTopology
	}
	if set.Default != 0 {
		set.DefaultRedundant = defaultReachability == ReachabilityUnreachable
	}
	return set, true, nil
}

func (p *projectionSource) projectHelp(command CommandID) HelpSchema {
	var result HelpSchema
	for _, position := range p.helpGroupsByCommand[command] {
		group := p.records.helpGroups[position]
		switch group.Family() {
		case helpGroupFamilyUnknown:
			panic("cli: accepted help group has unknown family")
		case helpGroupFamilyCommand:
			projected := HelpCommandGroupSchema{
				Kind:    HelpGroupDeclared,
				Title:   group.title,
				Order:   group.order,
				Profile: group.profile,
			}
			for _, entry := range group.commandEntries() {
				item := HelpCommandGroupEntrySchema{
					Profile: group.profile,
				}
				switch entry.kind {
				case HelpCommandGroupEntryCommandEntry:
					item.Kind = HelpCommandGroupEntryCommandEntry
					item.CommandEntry = entry.CommandEntry()
				case HelpCommandGroupEntryCommandProvider:
					item.Kind = HelpCommandGroupEntryCommandProvider
					item.Provider = entry.Provider()
				default:
					continue
				}
				projected.Entries = append(projected.Entries, item)
			}
			result.CommandGroups = append(result.CommandGroups, projected)
		case helpGroupFamilyFlag:
			members := group.flags()
			flags := append([]FlagID(nil), members...)
			projected := HelpFlagGroupSchema{
				Kind:    HelpGroupDeclared,
				Title:   group.title,
				Order:   group.order,
				Profile: group.profile,
				Flags:   flags,
			}
			result.FlagGroups = append(result.FlagGroups, projected)
		}
	}
	return result
}

func (p *projectionSource) projectActionsAndGrammar(result *Schema) error {
	for _, record := range p.records.actionEntries {
		state, err := p.lifecycleState(record.lifecycle)
		if err != nil {
			return err
		}
		public := ActionEntrySchema{
			ID:               record.meta.id,
			Parent:           record.parent,
			Origin:           record.origin,
			DeclarationIndex: int(record.meta.position),
			Description:      record.presentation.description,
			Hidden:           record.presentation.hidden,
			Release:          record.lifecycle,
			LifecycleState:   state,
		}
		if grammar, ok := p.actionCommandGrammar[record.meta.id]; ok {
			public.Kind = ActionEntryCommand
			public.Action = invocationAction(grammar.action)
			public.Name = grammar.name
			public.Placement = FlagPlacementUnknown
		} else if grammar, ok := p.actionFlagGrammar[record.meta.id]; ok {
			public.Kind = ActionEntryFlag
			public.Action = invocationAction(grammar.action)
			public.Placement = grammar.placement
			switch grammar.kind {
			case FlagSpellingLong:
				public.Long = grammar.text
			case FlagSpellingShort:
				runes := []rune(grammar.text)
				if len(runes) != 2 || runes[0] != '-' {
					return errInvalidModelTopology
				}
				public.Short = runes[1]
			case FlagSpellingLiteral:
				public.Literal = grammar.text
			default:
				return errInvalidModelTopology
			}
		} else {
			return errInvalidModelTopology
		}
		result.ActionEntries[record.meta.id] = public
	}

	for _, record := range p.records.flags {
		destination, _ := p.destination(record.destination)
		definition, _ := destination.Definition()
		valueType, hasValueType := definition.ValueType()
		if !hasValueType {
			return errInvalidModelTopology
		}
		state, err := p.lifecycleState(record.lifecycle)
		if err != nil {
			return err
		}
		completion, present := record.Completion()
		publicCompletion, err := projectCompletion(completion, present)
		if err != nil {
			return err
		}
		grammar := p.flagGrammar[record.meta.id]
		origin := p.declarationOrigin(record.command)
		spellings := slices.Clone(p.spellingsByFlag[record.meta.id])
		occurrences := countRange(grammar.occurrences)
		valuesPerOccurrence := countRange(grammar.valuesPerOccurrence)
		result.Flags[record.meta.id] = FlagSchema{
			ID:                  record.meta.id,
			Command:             record.command,
			Origin:              origin,
			Profile:             record.meta.profile,
			Destination:         record.destination,
			Spellings:           spellings,
			ValueName:           record.valueName,
			Description:         record.presentation.description.Short,
			Type:                valueType,
			Occurrences:         occurrences,
			ValuesPerOccurrence: valuesPerOccurrence,
			Placement:           grammar.placement,
			Required:            record.required,
			Hidden:              record.presentation.hidden,
			Sensitive:           destination.sensitive,
			LocaleSelector:      record.localeSelector,
			Completion:          publicCompletion,
			Release:             record.lifecycle,
			LifecycleState:      state,
		}
	}
	for _, record := range p.records.flagSpellings {
		state, err := p.lifecycleState(record.lifecycle)
		if err != nil {
			return err
		}
		grammar := p.spellingGrammar[record.meta.id]
		flag, ok := p.flag(record.flag)
		if !ok {
			return errInvalidModelTopology
		}
		destination, ok := p.destination(flag.destination)
		if !ok {
			return errInvalidModelTopology
		}
		publicSpelling, err := projectFlagSpelling(grammar, destination)
		if err != nil {
			return err
		}
		origin := p.declarationOrigin(flag.command)
		result.FlagSpellings[record.meta.id] = FlagSpellingSchema{
			ShadowInherited: grammar.shadowInherited,

			ID:             record.meta.id,
			Flag:           record.flag,
			Origin:         origin,
			Spelling:       publicSpelling,
			Hidden:         record.hidden,
			Release:        record.lifecycle,
			LifecycleState: state,
		}
	}

	for _, record := range p.records.argumentForms {
		state, err := p.lifecycleState(record.lifecycle)
		if err != nil {
			return err
		}
		origin := p.declarationOrigin(record.command)
		terms := slices.Clone(p.termsByForm[record.meta.id])
		reachability := p.analysis.ArgumentForm(record.meta.id)
		result.ArgumentForms[record.meta.id] = ArgumentFormSchema{
			ID:             record.meta.id,
			Command:        record.command,
			Origin:         origin,
			Profile:        record.meta.profile,
			Terms:          terms,
			Release:        record.lifecycle,
			LifecycleState: state,
			Reachability:   reachability,
		}
	}
	for _, record := range p.records.argumentTerms {
		state, err := p.lifecycleState(record.lifecycle)
		if err != nil {
			return err
		}
		grammar := p.termGrammar[record.meta.id]
		form, ok := p.argumentForm(record.form)
		if !ok {
			return errInvalidModelTopology
		}
		origin := p.declarationOrigin(form.command)
		kind := grammar.Kind()
		literal := grammar.Literal()
		count := countRange(grammar.count)
		endOfOptions := grammar.EndOfOptions()
		hyphenValues := grammar.HyphenValues()
		wrapper, spellings, _ := grammar.WrapperHelp()
		public := ArgumentTermSchema{
			Delegated:         grammar.Delegated(),
			PreferSubcommands: grammar.PreferSubcommands(),
			WrapperHelp:       wrapper,
			WrapperSpellings:  spellings,

			ID:              record.meta.id,
			Form:            record.form,
			Origin:          origin,
			Kind:            kind,
			Name:            record.name,
			Literal:         literal,
			Description:     record.presentation.description.Short,
			Count:           count,
			EndOfOptions:    endOfOptions,
			Hidden:          record.presentation.hidden,
			SourceSensitive: record.sourceSensitive,
			HyphenValues:    hyphenValues,
			Release:         record.lifecycle,
			LifecycleState:  state,
		}
		public.Optional = grammar.count.minimum == 0
		public.Greedy = grammar.allocation == argumentAllocationGreedy
		public.Minimal = grammar.allocation == argumentAllocationMinimal
		if destinationID, present := record.Destination(); present {
			destination, _ := p.destination(destinationID)
			definition, _ := destination.Definition()
			valueType, ok := definition.ValueType()
			if !ok {
				return errInvalidModelTopology
			}
			public.Destination = destinationID
			public.Type = valueType
			public.Sensitive = destination.sensitive
			if public.Kind == ArgumentTermValue && valueType.Kind == ValueKindSequence {
				public.Kind = ArgumentTermSequence
			}
		}
		if grammar.TokenName() != "" {
			syntax := grammar.TokenSyntax()
			public.TokenLanguage = &TokenLanguageSyntax{
				Fragments: syntax,
			}
		}
		completion, present := record.Completion()
		public.Completion, err = projectCompletion(completion, present)
		if err != nil {
			return err
		}
		result.ArgumentTerms[record.meta.id] = public
	}
	return nil
}

func projectDestinationSchemaRecord(record destinationRecord, environmentInputs []EnvironmentInputID, origin DeclarationOrigin) (ValueSchema, FactSchema, bool, error) {
	definition, ok := record.Definition()
	if !ok {
		return ValueSchema{}, FactSchema{}, false, errInvalidModelTopology
	}
	kind := definition.Kind()
	valueType, hasValueType := definition.ValueType()
	isFact := kind == destinationKindFactRequired || kind == destinationKindFactResolved
	fact := FactSchema{}
	if isFact {
		fact.ID = record.meta.id
		for _, producer := range record.producers {
			if producer.kind == declaredProducerKindFact {
				fact.HasResolver = true
				fact.ResolverSensitive = producer.source.sensitive
				producerDependencies := producer.requirements()
				fact.Dependencies = dependencyIDs(producerDependencies)
			}
		}
	}
	publicKind, ok := projectValueDestinationKind(kind)
	if !ok {
		return ValueSchema{}, FactSchema{}, false, errInvalidModelTopology
	}
	value := ValueSchema{
		ID:                record.meta.id,
		Command:           record.command,
		Origin:            origin,
		Profile:           record.meta.profile,
		Kind:              publicKind,
		HasType:           hasValueType,
		Sensitive:         record.sensitive,
		EnvironmentInputs: append([]EnvironmentInputID(nil), environmentInputs...),
	}
	if hasValueType {
		value.Type = valueType
	}
	switch kind {
	case destinationKindDerived, destinationKindOptionalDerived:
		value.Derived = true
	case destinationKindScalar, destinationKindSequence, destinationKindKeyed, destinationKindOpaque, destinationKindFactRequired, destinationKindFactResolved:
	default:
		return ValueSchema{}, FactSchema{}, false, errInvalidModelTopology
	}
	for _, producer := range record.producers {
		switch producer.kind {
		case declaredProducerKindFact:
			if !isFact {
				return ValueSchema{}, FactSchema{}, false, errInvalidModelTopology
			}
			factDependencies := producer.requirements()
			dependencies := dependencyIDs(factDependencies)
			value.Dependencies = appendUniqueValueIDs(value.Dependencies, dependencies...)
		case declaredProducerKindDefault:
			staticValue, present := producer.Static()
			if !present {
				return ValueSchema{}, FactSchema{}, false, errInvalidModelTopology
			}
			sensitive := record.sensitive
			if !sensitive {
				sensitive = producer.source.sensitive
			}
			projected, err := projectValueDefaultRecord(record, staticValue, sensitive)
			if err != nil {
				return ValueSchema{}, FactSchema{}, false, err
			}
			value.HasStaticDefault = true
			value.StaticDefault = projected
		case declaredProducerKindComputedDefault, declaredProducerKindOptionalComputedDefault:
			value.HasComputedDefault = true
			value.ComputedDefaultSensitive = value.ComputedDefaultSensitive || producer.source.sensitive
			computedDependencies := producer.requirements()
			dependencies := dependencyIDs(computedDependencies)
			value.Dependencies = appendUniqueValueIDs(value.Dependencies, dependencies...)
		case declaredProducerKindDerived, declaredProducerKindOptionalDerived:
			value.Derived = true
			value.DerivationSensitive = value.DerivationSensitive || producer.source.sensitive
			derivedDependencies := producer.requirements()
			dependencies := dependencyIDs(derivedDependencies)
			value.Dependencies = appendUniqueValueIDs(value.Dependencies, dependencies...)
		default:
			return ValueSchema{}, FactSchema{}, false, errInvalidModelTopology
		}
	}
	return value, fact, isFact, nil
}

func (p *projectionSource) projectValuesAndDomains(result *Schema) error {
	for _, record := range p.records.destinations {
		environmentInputs := p.environmentByDestination[record.meta.id]
		origin := p.declarationOrigin(record.command)
		value, fact, isFact, err := projectDestinationSchemaRecord(record, environmentInputs, origin)
		if err != nil {
			return err
		}
		result.Values[record.meta.id] = value
		command := result.Commands[record.command]
		if isFact {
			result.Facts[record.meta.id] = fact
			command.Facts = append(command.Facts, record.meta.id)
		} else {
			command.Values = append(command.Values, record.meta.id)
		}
		result.Commands[record.command] = command
	}

	for _, record := range p.records.environmentInputs {
		state, err := p.lifecycleState(record.lifecycle)
		if err != nil {
			return err
		}
		contribution, ok := valueCandidateContribution(record.contribution)
		if !ok {
			return errInvalidModelTopology
		}
		result.EnvironmentInputs[record.meta.id] = EnvironmentInputSchema{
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
			Release:        record.lifecycle,
			LifecycleState: state,
		}
	}
	domainEntryCommands := make(map[ValueDomainEntryID]CommandID)
	for _, record := range p.records.valueDomains {
		entries := record.Entries()
		public := ValueDomainSchema{
			Entries: entries,
		}
		uses := record.uses
		for _, use := range uses {
			public.Uses = append(public.Uses, ValueDomainUse{
				Destination: use.destination,
				Kind:        use.kind,
			})
		}
		var owner CommandID
		for _, use := range uses {
			destination, ok := p.destination(use.destination)
			if !ok {
				continue
			}
			if owner == 0 {
				owner = destination.command
			} else if owner != destination.command {
				owner = 0
				break
			}
		}
		if owner != 0 {
			for _, entryID := range entries {
				domainEntryCommands[entryID] = owner
			}
		}
		result.ValueDomains = append(result.ValueDomains, public)
	}
	for _, record := range p.records.domainEntries {
		state, err := p.lifecycleState(record.lifecycle)
		if err != nil {
			return err
		}
		origin := DeclarationOriginApplication
		if owner, ok := domainEntryCommands[record.meta.id]; ok {
			origin = p.declarationOrigin(owner)
		}
		entryKind := record.Kind()
		kind := valueDomainEntryKind(entryKind)
		canonical := record.Canonical()
		description := record.Description()
		result.ValueDomainEntries[record.meta.id] = ValueDomainEntrySchema{
			ID:        record.meta.id,
			Kind:      kind,
			Origin:    origin,
			Name:      record.name,
			Canonical: canonical,
			Description: Description{
				Short: description,
			},
			Hidden:         record.hidden,
			Release:        record.lifecycle,
			LifecycleState: state,
		}
	}
	return nil
}

func (p *projectionSource) projectStaticRelations(result *Schema) error {
	for _, record := range p.records.defaults {
		reachability := p.analysis.Default(record.meta.id)
		public := CommandDefaultSchema{
			ID:               record.meta.id,
			Parent:           record.parent,
			Target:           record.target,
			Origin:           DeclarationOriginApplication,
			DeclarationIndex: int(record.meta.position),
			Profile:          record.meta.profile,
			Reachability:     reachability,
		}
		if condition, present := record.Condition(); present {
			projected, err := p.projectConditionExpression(condition)
			if err != nil {
				return err
			}
			public.Condition = &projected
		}
		result.CommandDefaults[record.meta.id] = public
	}
	for _, record := range p.records.providers {
		dependencies := dependencyIDs(record.definition.dependencies)
		result.CommandProviders[record.meta.id] = CommandProviderSchema{
			Discovery: record.definition.discovery,

			ID:               record.meta.id,
			Parent:           record.parent,
			DeclarationIndex: int(record.meta.position),
			Profile:          record.meta.profile,
			Dependencies:     dependencies,
		}
	}
	if err := p.projectPolicies(result); err != nil {
		return err
	}
	if err := p.projectSignals(result); err != nil {
		return err
	}
	return p.projectReplacements(result)
}

func (p *projectionSource) destinationSensitive(id ValueID) (bool, error) {
	record, ok := p.destination(id)
	if !ok {
		return false, errInvalidModelTopology
	}
	return record.sensitive, nil
}

func (p *projectionSource) projectConditionTarget(target conditionTarget) (DeclarationIdentity, CommandID, error) {
	switch target.Kind() {
	case conditionTargetFlag:
		id := target.Flag()
		record, ok := p.flag(id)
		if !ok {
			return DeclarationIdentity{}, 0, errInvalidModelTopology
		}
		identity := DeclarationIdentity{
			Kind: DeclarationKindFlag,
			Flag: id,
		}
		return identity, record.command, nil
	case conditionTargetArgumentForm:
		id := target.ArgumentForm()
		record, ok := p.argumentForm(id)
		if !ok {
			return DeclarationIdentity{}, 0, errInvalidModelTopology
		}
		identity := DeclarationIdentity{
			Kind:         DeclarationKindArgumentForm,
			ArgumentForm: id,
		}
		return identity, record.command, nil
	case conditionTargetArgumentTerm:
		id := target.ArgumentTerm()
		record, ok := p.argumentTerm(id)
		if !ok {
			return DeclarationIdentity{}, 0, errInvalidModelTopology
		}
		form, ok := p.argumentForm(record.form)
		if !ok {
			return DeclarationIdentity{}, 0, errInvalidModelTopology
		}
		identity := DeclarationIdentity{
			Kind:         DeclarationKindArgumentTerm,
			ArgumentTerm: id,
		}
		return identity, form.command, nil
	case conditionTargetCommand:
		commandID := target.Command()
		if _, ok := p.command(commandID); !ok {
			return DeclarationIdentity{}, 0, errInvalidModelTopology
		}
		identity := DeclarationIdentity{
			Kind:    DeclarationKindCommand,
			Command: commandID,
		}
		return identity, commandID, nil
	default:
		return DeclarationIdentity{}, 0, errInvalidModelTopology
	}
}

func (p *projectionSource) projectPolicies(result *Schema) error {
	for _, commandID := range p.commandOrder {
		command := result.Commands[commandID]
		for _, position := range p.conditionPoliciesByCommand[commandID] {
			record := p.records.conditionPolicies[position]
			identity, owner, err := p.projectConditionTarget(record.target)
			if err != nil {
				return errInvalidModelTopology
			}
			if owner != commandID {
				return errInvalidModelTopology
			}
			expression, err := p.projectConditionExpression(record.condition)
			if err != nil {
				return err
			}
			effect, ok := projectConditionEffect(record.effect)
			if !ok {
				return errInvalidModelTopology
			}
			reachability := p.analysis.Condition(record.target, record.effect, record.position)
			condition := ConditionSchema{
				Target:       identity,
				Effect:       effect,
				Expression:   expression,
				Reachability: reachability,
				Profile:      record.profile,
			}
			command.Conditions = append(command.Conditions, condition)
		}
		for _, id := range p.rulesByCommand[commandID] {
			position, ok := p.rules[id]
			if !ok {
				return errInvalidModelTopology
			}
			projected, err := p.projectRule(p.records.rules[position])
			if err != nil {
				return err
			}
			command.Rules = append(command.Rules, projected)
		}
		for _, id := range p.advisoriesByCommand[commandID] {
			position, ok := p.advisories[id]
			if !ok {
				return errInvalidModelTopology
			}
			projected, err := p.projectAdvisory(p.records.advisories[position])
			if err != nil {
				return err
			}
			command.Advisories = append(command.Advisories, projected)
		}
		for _, position := range p.noticeSuppressionsByCommand[commandID] {
			record := p.records.noticeSuppressions[position]
			expression, err := p.projectConditionExpression(record.condition)
			if err != nil {
				return err
			}
			match, ok := projectNoticeMatch(record.match)
			if !ok {
				return errInvalidModelTopology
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
			command.NoticeSuppressions = append(command.NoticeSuppressions, suppression)
		}
		result.Commands[commandID] = command
	}
	return nil
}

func (p *projectionSource) projectRule(record ruleRecord) (RuleSchema, error) {
	definition := record.definition
	kind := definition.Kind()
	if !kind.valid() {
		return RuleSchema{}, errInvalidModelTopology
	}
	code := definition.Code()
	subjects := append([]ValueID(nil), definition.subjects...)
	dependencies := dependencyIDs(definition.dependencies)
	reachability := p.analysis.Rule(record.meta.id)
	result := RuleSchema{
		ID:               record.meta.id,
		DeclarationIndex: int(record.meta.position),
		Profile:          record.meta.profile,
		Kind:             kind,
		Code:             RuleCode(code),
		Subjects:         subjects,
		Dependencies:     dependencies,
		Reachability:     reachability,
	}
	if kind == RuleMatch {
		result.Pattern = definition.Pattern()
	}
	if kind == RuleItemCount || kind == RuleEntryCount {
		count := definition.Count()
		result.Count = countRange(count)
	}
	operands := definition.operands()
	if len(operands) != 0 {
		if len(subjects) == 0 {
			return RuleSchema{}, errInvalidModelTopology
		}
		destination, ok := p.destination(subjects[0])
		if !ok {
			return RuleSchema{}, errInvalidModelTopology
		}
		result.Sensitive = destination.sensitive
		for _, operand := range operands {
			projected, err := projectValueOperandRecord(destination, operand)
			if err != nil {
				return RuleSchema{}, err
			}
			result.Operands = append(result.Operands, projected)
		}
	}
	for _, subject := range subjects {
		sensitive, err := p.destinationSensitive(subject)
		if err != nil {
			return RuleSchema{}, err
		}
		result.Sensitive = result.Sensitive || sensitive
	}
	if activation, present := definition.Activation(); present {
		projected, err := p.projectPolicyConditionExpression(activation)
		if err != nil {
			return RuleSchema{}, err
		}
		result.Activation = &projected
		result.Sensitive = result.Sensitive || projected.Sensitive
	}
	return result, nil
}

func (p *projectionSource) projectAdvisory(record advisoryRecord) (AdvisorySchema, error) {
	definition := record.definition
	kind := definition.Kind()
	if !kind.valid() {
		return AdvisorySchema{}, errInvalidModelTopology
	}
	severity, ok := projectNoticeSeverity(definition.severity)
	if !ok {
		return AdvisorySchema{}, errInvalidModelTopology
	}
	code := AdvisoryCode(definition.code)
	reachability := p.analysis.Advisory(record.meta.id)
	subjects := append([]ValueID(nil), definition.subjects...)
	dependencyRequirements := definition.dependencies()
	dependencies := dependencyIDs(dependencyRequirements)
	result := AdvisorySchema{
		Code:             code,
		Severity:         severity,
		Message:          definition.message,
		Reason:           definition.reason,
		Hint:             definition.hint,
		Command:          record.command,
		Origin:           DeclarationOriginApplication,
		DeclarationIndex: int(record.meta.position),
		Profile:          record.meta.profile,
		Kind:             kind,
		Reachability:     reachability,
		Subjects:         subjects,
		Dependencies:     dependencies,
	}
	if activation, present := definition.Activation(); present {
		projected, err := p.projectConditionExpression(activation)
		if err != nil {
			return AdvisorySchema{}, err
		}
		result.Activation = &projected
	}
	return result, nil
}

func (p *projectionSource) projectSignals(result *Schema) error {
	for _, record := range p.records.signalEndpoints {
		command, ok := result.Commands[record.command]
		if !ok {
			return errInvalidModelTopology
		}
		policies := slices.Clone(p.endpointPolicies[record.meta.id])
		result.SignalEndpoints[record.meta.id] = SignalEndpoint{
			ID:       record.meta.id,
			Command:  record.command,
			Origin:   command.Origin,
			Capacity: SignalBacklogCapacity,
			Policies: policies,
		}
	}
	for _, record := range p.records.signalPolicies {
		command := result.Commands[record.command]
		projected, err := p.projectSignalPolicy(record, command.Origin)
		if err != nil {
			return err
		}
		result.SignalPolicies[record.meta.id] = projected
	}
	return nil
}

func (p *projectionSource) projectReplacements(result *Schema) error {
	for _, relation := range p.records.replacements {
		replacement, err := p.projectRelation(relation)
		if err != nil {
			return err
		}
		if err := result.setReplacement(relation.source, replacement); err != nil {
			return err
		}
	}
	for _, record := range p.records.commandEntries {
		target, present := record.Replacement()
		if !present {
			continue
		}
		replacement, err := p.explicitCommandReplacement(record, target)
		if err != nil {
			return err
		}
		value := result.CommandEntries[record.meta.id]
		value.Replacement = replacement
		result.CommandEntries[record.meta.id] = value
	}
	for _, record := range p.records.actionEntries {
		replacement, present, err := p.actionEntryReplacement(record)
		if err != nil {
			return err
		}
		if present {
			value := result.ActionEntries[record.meta.id]
			value.Replacement = replacement
			result.ActionEntries[record.meta.id] = value
		}
	}
	for _, record := range p.records.domainEntries {
		replacement, present, err := p.domainEntryReplacement(record)
		if err != nil {
			return err
		}
		if present {
			value := result.ValueDomainEntries[record.meta.id]
			value.Replacement = replacement
			result.ValueDomainEntries[record.meta.id] = value
		}
	}
	return nil
}

func (p *projectionSource) actionEntry(id ActionEntryID) (actionEntryRecord, bool) {
	index, ok := p.actionEntries[id]
	if !ok {
		return actionEntryRecord{}, false
	}
	return p.records.actionEntries[index], true
}

func (p *projectionSource) domainEntry(id ValueDomainEntryID) (domainEntryRecord, bool) {
	index, ok := p.domainEntries[id]
	if !ok {
		return domainEntryRecord{}, false
	}
	return p.records.domainEntries[index], true
}

func (s *Schema) setReplacement(source declarationReplacementIdentity, replacement *DeclarationReplacement) error {
	switch source.Kind() {
	case declarationReplacementKindCommandEntry:
		id := source.CommandEntry()
		value, ok := s.CommandEntries[id]
		if !ok {
			return errInvalidModelTopology
		}
		value.Replacement = replacement
		s.CommandEntries[id] = value
	case declarationReplacementKindFlag:
		id := source.Flag()
		value, ok := s.Flags[id]
		if !ok {
			return errInvalidModelTopology
		}
		value.Replacement = replacement
		s.Flags[id] = value
	case declarationReplacementKindFlagSpelling:
		id := source.FlagSpelling()
		value, ok := s.FlagSpellings[id]
		if !ok {
			return errInvalidModelTopology
		}
		value.Replacement = replacement
		s.FlagSpellings[id] = value
	case declarationReplacementKindArgumentForm:
		id := source.ArgumentForm()
		value, ok := s.ArgumentForms[id]
		if !ok {
			return errInvalidModelTopology
		}
		value.Replacement = replacement
		s.ArgumentForms[id] = value
	case declarationReplacementKindArgumentTerm:
		id := source.ArgumentTerm()
		value, ok := s.ArgumentTerms[id]
		if !ok {
			return errInvalidModelTopology
		}
		value.Replacement = replacement
		s.ArgumentTerms[id] = value
	case declarationReplacementKindEnvironmentInput:
		id := source.EnvironmentInput()
		value, ok := s.EnvironmentInputs[id]
		if !ok {
			return errInvalidModelTopology
		}
		value.Replacement = replacement
		s.EnvironmentInputs[id] = value
	default:
		return errInvalidModelTopology
	}
	return nil
}

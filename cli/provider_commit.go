package cli

import "slices"

func providerDestinationConstraintFailure(identity destinationIdentity) error {
	switch identity.(type) {
	case localDestinationTarget:
		panic("cli: validated local provider destination cannot fail publication")
	case destinationBinding:
		return errProviderBatchRejected
	default:
		panic("cli: validated provider destination has invalid publication identity")
	}
}

func (s *batchStaging) resolveDependencies(dependencies []batchDestinationDependency) ([]dependencyRequirement, bool) {
	if s == nil {
		return nil, len(dependencies) == 0
	}
	result := make([]dependencyRequirement, 0, len(dependencies))
	seen := make(map[ValueID]struct{}, len(dependencies))
	for _, dependency := range dependencies {
		id, ok := s.ValueID(dependency.destination)
		if !ok || !id.present() {
			return nil, false
		}
		if _, duplicate := seen[id]; duplicate {
			return nil, false
		}
		seen[id] = struct{}{}
		requirement := acceptDependencyRequirement(id, dependency.optional)
		result = append(result, requirement)
	}

	return result, true
}

func (s *batchStaging) completion(completion batchCompletion) (completionDeclaration, bool) {
	dependencies, ok := s.resolveDependencies(completion.dependencies)
	if !ok {
		return completionDeclaration{}, false
	}
	candidate := completionDeclarationCandidate{
		Kind:         completion.kind,
		Dependencies: dependencies,
		Source:       completion.source,

		Native: completion.native,
	}
	definition := candidate.accept(acceptanceCallbacksDetached)
	return definition, definition.Valid()
}

func (s *batchStaging) producer(kind declaredProducerKind, computation batchValueComputation) (valueProducerRecord, bool) {
	dependencies, ok := s.resolveDependencies(computation.dependencies)
	if !ok {
		return valueProducerRecord{}, false
	}
	producer := acceptValueProducer(kind, dependencies, computation.source)
	return producer, producer.Valid()
}

func (s *batchStaging) stageIntrinsicProducer(value batchDestination, destination acceptanceDestinationRef, position declarationPosition) bool {
	var kind declaredProducerKind
	switch value.definition.Kind() {
	case destinationKindDerived:
		kind = declaredProducerKindDerived
	case destinationKindOptionalDerived:
		kind = declaredProducerKindOptionalDerived
	case destinationKindFactResolved:
		kind = declaredProducerKindFact
	default:
		return true
	}
	producer, ok := s.producer(kind, value.computation)
	if !ok {
		return false
	}
	s.candidate.DestinationProducer(destination, producer, nil, position)
	return true
}

func batchDestinationAcceptanceInput(value batchDestination) destinationAcceptanceInput {
	input := destinationAcceptanceInput{
		sensitive:          value.sensitive,
		binding:            value.binding,
		bindingRequired:    true,
		definition:         value.definition,
		definitionComplete: true,
		definitionFinal:    true,
	}

	return input
}

func (s *batchStaging) flagInput(value batchFlag) flagAcceptanceInput {
	destinationSliceIndex := value.destination.sliceIndex()
	destinationIndex := s.mustRecordIndex(declarationRecordDestination, destinationSliceIndex)
	input := flagAcceptanceInput{
		destinationIndex:    destinationIndex,
		producer:            value.producer,
		tokenLanguage:       value.tokenLanguage,
		keyedEntriesParser:  value.keyedEntriesParser,
		tokenCount:          value.tokenCount,
		occurrences:         value.occurrences,
		occurrencesSet:      value.occurrencesSet,
		valuesPerOccurrence: value.valuesPerOccurrence,
		valuesSet:           value.valuesSet,
		delimiter:           value.delimiter,
		delimiterSet:        value.delimiterSet,
		terminator:          value.terminator,
		terminatorSet:       value.terminatorSet,
		hyphenValues:        value.hyphenValues,
		hyphenValuesSet:     value.hyphenValuesSet,
		placement:           value.placement,
		placementSet:        value.placementSet,
		required:            value.required,
		valueName:           value.valueName,
		valueNameSet:        value.valueNameSet,
		description:         value.description,
		descriptionSet:      value.descriptionSet,
		hidden:              value.hidden,
		localeSelector:      value.localeSelector,
		release:             value.release,
		releaseSet:          value.releaseSet,
	}

	return input
}

func (s *batchStaging) argumentInput(value batchArgumentTerm) argumentTermAcceptanceInput {
	destinationIndex := -1
	if value.destination.valid() {
		destinationSliceIndex := value.destination.sliceIndex()
		destinationIndex = s.mustRecordIndex(declarationRecordDestination, destinationSliceIndex)
	}
	wrapperHelpDestIndex := -1
	if value.wrapperHelpSet && value.wrapperHelpDestination.valid() {
		wrapperSliceIndex := value.wrapperHelpDestination.sliceIndex()
		wrapperHelpDestIndex = s.mustRecordIndex(declarationRecordDestination, wrapperSliceIndex)
	}
	formSliceIndex := value.form.sliceIndex()
	formIndex := s.mustRecordIndex(declarationRecordArgumentForm, formSliceIndex)
	input := argumentTermAcceptanceInput{
		formIndex:                   formIndex,
		destinationIndex:            destinationIndex,
		kind:                        value.kind,
		name:                        value.name,
		count:                       value.count,
		tokenLanguage:               value.tokenLanguage,
		literal:                     value.literal,
		optional:                    value.optional,
		allocation:                  value.allocation,
		hyphenValues:                value.hyphenValues,
		hyphenValuesSet:             value.hyphenValuesSet,
		description:                 value.description,
		descriptionSet:              value.descriptionSet,
		hidden:                      value.hidden,
		release:                     value.release,
		releaseSet:                  value.releaseSet,
		sourceSensitive:             value.sourceSensitive,
		endOfOptions:                value.endOfOptions,
		delegated:                   value.delegated,
		preferSubcommands:           value.preferSubcommands,
		wrapperHelpSet:              value.wrapperHelpSet,
		wrapperHelpDestinationIndex: wrapperHelpDestIndex,
		wrapperHelpSpellings:        slices.Clone(value.wrapperHelpSpellings),
	}

	return input
}

func (s *batchStaging) stageDomains(uses []batchDomainUse, destination acceptanceDestinationRef, position declarationPosition) {
	for _, use := range uses {
		if !use.domain.valid() {
			panic("cli: validated provider batch cannot be published")
		}
		if use.kind == ValueDomainUseUnknown {
			panic("cli: validated provider batch cannot be published")
		}
		domain := s.stageDomain(use.domain)
		s.candidate.ValueDomainUse(domain, destination, use.kind, position)
	}
}

func (s *batchStaging) stageDomain(ref batchValueDomainRef) valueDomainRef {
	if s == nil {
		panic("cli: validated provider batch cannot be published")
	}
	if s.candidate == nil {
		panic("cli: validated provider batch cannot be published")
	}
	if s.declarations == nil {
		panic("cli: validated provider batch cannot be published")
	}
	if !ref.valid() {
		panic("cli: validated provider batch cannot be published")
	}
	declarations := s.declarations
	if domain, exists := s.domains[ref]; exists {
		return domain
	}
	index := ref.sliceIndex()
	if index != s.nextDomain || index >= len(declarations.valueDomains) {
		panic("cli: validated provider value-domain order cannot be published")
	}
	value := declarations.valueDomains[index]
	var domain valueDomainRef
	if value.dynamic == nil {
		entries, err := prepareBatchDomainEntries(s.candidate, value, s.metadata)
		if err != nil {
			panic("cli: validated provider value domain cannot be published")
		}
		domain = s.candidate.ValueDomain(entries, s.presentation)
	} else {
		domain = s.stageDynamicDomain(value.dynamic)
	}
	s.domains[ref] = domain
	s.nextDomain++
	return domain
}

func (s *batchStaging) stageDynamicDomain(value *batchDynamicValueDomain) valueDomainRef {
	if value == nil || value.commandIndex < -1 {
		panic("cli: validated provider batch cannot be published")
	}
	owner := s.mustCommand(value.commandIndex)
	dependencies, ok := s.resolveDependencies(value.dependencies)
	if !ok {
		panic("cli: validated provider batch cannot be published")
	}
	definition := acceptDynamicDomainDefinition(owner.id, dependencies)
	return s.candidate.DynamicValueDomain(definition, nil, s.presentation)
}

func (s *batchStaging) replacementRef(target batchReplacementTarget) replacementRef {
	slot := s.mustSlot(target.index)
	replacement, ok := replacementRefForAcceptedSlot(target.kind, slot)
	if !ok {
		panic("cli: validated provider replacement coordinate cannot resolve")
	}
	return replacement
}

func (s *batchStaging) stageDestination(index int, value batchDestination) acceptanceDestinationRef {
	declarations := s.declarations
	if index < 0 || index >= len(declarations.order) {
		panic("cli: validated provider batch cannot be published")
	}
	record := declarations.order[index]
	owner := s.mustCommand(record.commandIndex)
	input := batchDestinationAcceptanceInput(value)
	definition, valid := input.forRelease(s.metadata.release)
	if !valid {
		panic("cli: validated provider destination cannot be published")
	}
	if !value.binding.Valid() {
		panic("cli: validated provider batch cannot be published")
	}
	position := s.position
	destination := s.candidate.Destination(value.birth, owner, position, definition, value.binding)
	s.candidate.DestinationSensitive(destination, value.sensitive, position)
	s.slots[index].destination = destination
	if record.destination.valid() {
		s.destinations[record.destination] = destination
	}
	if profile, profiled := s.profileForIndex(record.profileIndex); profiled {
		s.candidate.DestinationProfile(destination, profile, position)
	}
	s.stageDomains(value.domainUses, destination, position)
	return destination
}

func (s *batchStaging) stage(rootInitial dialectInput) (int, error) {
	if s == nil {
		panic("cli: validated provider batch cannot be published")
	}
	if s.candidate == nil {
		panic("cli: validated provider batch cannot be published")
	}
	if s.declarations == nil {
		panic("cli: validated provider batch cannot be published")
	}
	if !s.root.id.present() || len(s.slots) != len(s.declarations.order) {
		panic("cli: validated provider batch cannot be published")
	}
	declarations := s.declarations
	s.stageCommands()
	s.stageProfiles(rootInitial)

	for index := range len(declarations.order) {
		record := declarations.order[index]
		position := s.position
		owner := s.mustCommand(record.commandIndex)
		dialect := s.mustDialect(record.commandIndex, record.profileIndex)
		switch record.kind {
		case declarationRecordCommand:
			// Allocated in the command-tree pass above.
		case declarationRecordAccess:
			// Applied after every destination identity is available.
		case declarationRecordShortcut, declarationRecordShortcutDirective:
			// Entry identity is allocated in the command-entry pass; fixed input,
			// defaults, and replacement are attached after destinations exist.
		case declarationRecordDestination:
			value := declarations.destinations[record.familyIndex]
			destination := s.stageDestination(index, value)
			if !s.stageIntrinsicProducer(value, destination, position) {
				panic("cli: validated provider destination producer cannot be published")
			}
		case declarationRecordFlag:
			flagValue := s.flagInput(declarations.flags[record.familyIndex])
			destination := s.mustDestination(flagValue.destinationIndex)
			if declarations.order[flagValue.destinationIndex].commandIndex != record.commandIndex {
				panic("cli: validated provider flag destination belongs to another command")
			}
			flag := s.candidate.Flag(owner, destination, position)
			s.slots[index].flag = flag
			if profile, profiled := s.profileForIndex(record.profileIndex); profiled {
				s.candidate.FlagProfile(flag, profile, position)
			}
			s.candidate.FlagLifecycle(flag, flagValue.release, position)
			flagPresentation, valueName, required, localeSelector := flagPresentation(flagValue)
			s.candidate.FlagPresentation(flag, flagPresentation, valueName, required, localeSelector, position)
			if declarations.flags[record.familyIndex].completion.declared {
				completion, valid := s.completion(declarations.flags[record.familyIndex].completion)
				if !valid {
					panic("cli: validated provider batch cannot be published")
				}
				s.candidate.FlagCompletion(flag, completion, completionCallback{}, position)
			}
			destinationValue := batchDestinationAcceptanceInput(declarations.destinations[declarations.order[flagValue.destinationIndex].familyIndex])
			grammar, valid := prepareFlagGrammar(flagValue, destinationValue, dialect)
			if !valid {
				panic("cli: validated provider batch cannot be published")
			}
			s.candidate.FlagGrammar(flag, grammar)
		case declarationRecordFlagSpelling:
			spellingValue := declarations.flagSpellings[record.familyIndex]
			flagSliceIndex := spellingValue.flag.sliceIndex()
			flagIndex := s.mustRecordIndex(declarationRecordFlag, flagSliceIndex)
			flag := s.mustSlot(flagIndex).flag
			if !flag.id.present() || declarations.order[flagIndex].commandIndex != record.commandIndex {
				panic("cli: validated provider flag spelling owner cannot resolve")
			}
			spelling := s.candidate.FlagSpelling(flag, position)
			s.slots[index].spelling = spelling
			flagValue := s.flagInput(declarations.flags[declarations.order[flagIndex].familyIndex])
			producer := flagValue.producer
			mode, forms, sensitive, valid := prepareFlagSpellingGrammar(spellingValue.kind, producer, s.slots[index].spellingConfig)
			if !valid {
				panic("cli: validated provider batch cannot be published")
			}
			kind, valid := prepareFlagSpellingKind(spellingValue.kind)
			if !valid {
				panic("cli: validated provider batch cannot be published")
			}
			spellingGrammar := flagSpellingGrammar{
				kind:            kind,
				text:            spellingValue.text,
				mode:            mode,
				forms:           forms,
				sensitive:       sensitive,
				shadowInherited: s.slots[index].spellingConfig.shadowInherited,
			}
			s.candidate.FlagSpellingGrammar(spelling, spellingGrammar)
			definitionRef := s.mustDestination(flagValue.destinationIndex)
			definition, definitionOK := s.candidate.definition(definitionRef)
			if !definitionOK {
				panic("cli: validated provider destination definition is unavailable")
			}
			if s.slots[index].spellingConfig.fixed {
				if !validDeclaredContribution(definition, s.slots[index].spellingConfig.fixedValue) {
					panic("cli: validated provider batch cannot be published")
				}
				s.candidate.FlagSpellingFixedValue(spelling, s.slots[index].spellingConfig.fixedValue, s.slots[index].spellingConfig.fixedSensitive)
			} else if producer == flagProducerBool {
				s.candidate.FlagSpellingFixedValue(spelling, true, false)
			}
			if s.slots[index].spellingConfig.implicit {
				if !validDeclaredContribution(definition, s.slots[index].spellingConfig.implicitVal) {
					panic("cli: validated provider batch cannot be published")
				}
				s.candidate.FlagSpellingImplicitValue(spelling, s.slots[index].spellingConfig.implicitVal, s.slots[index].spellingConfig.implicitSensitive)
			}
			if s.slots[index].spellingConfig.hidden {
				s.candidate.FlagSpellingHidden(spelling, position)
			}
			if s.slots[index].spellingConfig.hasRelease {
				s.candidate.FlagSpellingLifecycle(spelling, s.slots[index].spellingConfig.lifecycle, position)
			}
		case declarationRecordFlagSpellingDirective:
			directive := declarations.flagSpellingDirectives[record.familyIndex]
			spellingSliceIndex := directive.spelling.sliceIndex()
			spellingIndex := s.mustRecordIndex(declarationRecordFlagSpelling, spellingSliceIndex)
			spellingSlot := s.mustSlot(spellingIndex)
			if !spellingSlot.spelling.id.present() || declarations.order[spellingIndex].commandIndex != record.commandIndex {
				panic("cli: validated provider spelling directive owner cannot resolve")
			}
		case declarationRecordArgumentForm:
			form := s.candidate.ArgumentForm(owner, position)
			s.slots[index].argumentForm = form
			if profile, profiled := s.profileForIndex(record.profileIndex); profiled {
				s.candidate.ArgumentFormProfile(form, profile, position)
			}
			s.candidate.ArgumentFormGrammar(form)
		case declarationRecordArgumentTerm:
			termValue := s.argumentInput(declarations.argumentTerms[record.familyIndex])
			form := s.mustSlot(termValue.formIndex).argumentForm
			if !form.id.present() || declarations.order[termValue.formIndex].commandIndex != record.commandIndex {
				panic("cli: validated provider argument form cannot resolve")
			}
			var term argumentTermRef
			if termValue.kind == argumentTermLiteral {
				term = s.candidate.ArgumentTerm(form, position)
			} else {
				destination := s.mustDestination(termValue.destinationIndex)
				if declarations.order[termValue.destinationIndex].commandIndex != record.commandIndex {
					panic("cli: validated provider argument destination belongs to another command")
				}
				term = s.candidate.ArgumentValueTerm(form, destination, position)
			}
			s.slots[index].argumentTerm = term
			lifecycle, present := termValue.release, termValue.releaseSet
			if present {
				s.candidate.ArgumentTermLifecycle(term, lifecycle, position)
			}
			presentation := argumentPresentation(termValue)
			s.candidate.ArgumentTermPresentation(term, presentation, termValue.name, termValue.sourceSensitive, position)
			if declarations.argumentTerms[record.familyIndex].completion.declared {
				completion, valid := s.completion(declarations.argumentTerms[record.familyIndex].completion)
				if !valid {
					panic("cli: validated provider batch cannot be published")
				}
				s.candidate.ArgumentTermCompletion(term, completion, completionCallback{}, position)
			}
			destinationValue := destinationAcceptanceInput{}
			if termValue.destinationIndex >= 0 {
				destinationValue = batchDestinationAcceptanceInput(declarations.destinations[declarations.order[termValue.destinationIndex].familyIndex])
			}
			if !prepareArgumentTermGrammar(s.candidate, term, termValue, destinationValue) {
				panic("cli: validated provider batch cannot be published")
			}
		case declarationRecordArgumentFormSelection:
			// Applied after all form and destination identities exist.
		case declarationRecordConditionPolicy:
			// Applied after all declaration and destination identities exist.
		case declarationRecordLifecycleDirective:
			// Applied after all exact declaration identities exist.
		case declarationRecordValueDirective:
			recordValue := declarations.valueDirectives[record.familyIndex]
			destination, exists := s.destinationRef(recordValue.destination)
			if !exists {
				panic("cli: validated provider batch cannot be published")
			}
			if !destination.id.present() {
				panic("cli: validated provider batch cannot be published")
			}
			definition, defined := s.candidate.definition(destination)
			if !defined {
				panic("cli: validated provider batch cannot be published")
			}
			switch recordValue.kind {
			case valueDirectiveEnvironment, valueDirectiveEnvironmentPrefix:
				environmentInput := environmentInputAcceptanceInput{
					kind:             recordValue.kind,
					name:             recordValue.name,
					sensitive:        recordValue.sensitive,
					environmentShape: recordValue.environmentShape,
					delimiter:        recordValue.delimiter,
				}
				syntax, valid := prepareEnvironmentInputSyntax(environmentInput, definition)
				if !valid {
					failure := providerDestinationConstraintFailure(recordValue.destination)
					return index, failure
				}
				environment := s.candidate.EnvironmentInput(owner, destination, position, syntax)
				s.slots[index].environment = environment
				if profile, profiled := s.profileForIndex(record.profileIndex); profiled {
					s.candidate.EnvironmentInputProfile(environment, profile, position)
				}
			case valueDirectiveResolution:
				policy, valid := prepareResolutionPolicy(recordValue.policies, definition)
				if !valid {
					failure := providerDestinationConstraintFailure(recordValue.destination)
					return index, failure
				}
				s.candidate.DestinationResolution(destination, policy, position)
			case valueDirectiveDefault:
				definition, ok := s.candidate.definition(destination)
				if !ok {
					panic("cli: validated provider destination has no definition")
				}
				if !validDeclaredContribution(definition, recordValue.value) {
					failure := providerDestinationConstraintFailure(recordValue.destination)
					return index, failure
				}
				source := semanticProducerSource{
					sensitive: recordValue.sensitive,
				}
				producer := acceptStaticValueProducer(declaredProducerKindDefault, recordValue.value, source)
				if profile, profiled := s.profileForIndex(record.profileIndex); profiled {
					producer.profile = profile.id
				}
				s.candidate.DestinationProducer(destination, producer, nil, position)
			case valueDirectiveComputedDefault, valueDirectiveOptionalComputedDefault:
				kind := declaredProducerKindComputedDefault
				if recordValue.kind == valueDirectiveOptionalComputedDefault {
					kind = declaredProducerKindOptionalComputedDefault
				}
				producer, valid := s.producer(kind, recordValue.computation)
				if !valid {
					panic("cli: validated provider batch cannot be published")
				}
				producer.source.sensitive = producer.source.sensitive || recordValue.sensitive
				if profile, profiled := s.profileForIndex(record.profileIndex); profiled {
					producer.profile = profile.id
				}
				s.candidate.DestinationProducer(destination, producer, nil, position)
			default:
				panic("cli: validated provider batch cannot be published")
			}
		case declarationRecordRule:
			rule := s.candidate.Rule(owner, position)
			s.slots[index].rule = rule
			if profile, profiled := s.profileForIndex(record.profileIndex); profiled {
				s.candidate.RuleProfile(rule, profile, position)
			}
		case declarationRecordRuleDirective:
			// Applied after all destination and Rule identities exist.
		case declarationRecordAdvisory:
			advisory := s.candidate.Advisory(owner, position)
			s.slots[index].advisory = advisory
			if profile, profiled := s.profileForIndex(record.profileIndex); profiled {
				s.candidate.AdvisoryProfile(advisory, profile, position)
			}
		case declarationRecordAdvisoryDirective, declarationRecordNoticeSuppression:
			// Applied after all destination identities exist.
		case declarationRecordProvider:
			provider := s.candidate.Provider(owner, position)
			s.slots[index].provider = provider
			if profile, profiled := s.profileForIndex(record.profileIndex); profiled {
				s.candidate.ProviderProfile(provider, profile, position)
			}
		case declarationRecordSignalClear, declarationRecordSignalPolicy:
			// Applied after destination, condition, and profile identities exist.
		case declarationRecordHelpGroup:
			// Membership is applied after command-entry, provider, and flag identities exist.
		case declarationRecordReplacement:
			// Replacement relationships are applied after every replaceable declaration identity exists.
		case declarationRecordGrammarProfileSwitch, declarationRecordGrammarProfileCase:
			// Profile switch/case identity and dialect are finalized after selector destinations exist.
		case declarationRecordDialectDirective:
			// Already folded into the command/profile fully effective dialect above.
		default:
			panic("cli: validated provider batch cannot be published")
		}
	}

	for index := range len(declarations.order) {
		record := declarations.order[index]
		if record.kind != declarationRecordGrammarProfileCase {
			continue
		}
		recordValue := declarations.grammarProfileCases[record.familyIndex]
		switchSliceIndex := recordValue.switchRef.sliceIndex()
		switchIndex := s.mustRecordIndex(declarationRecordGrammarProfileSwitch, switchSliceIndex)
		if switchIndex < 0 || switchIndex >= len(declarations.order) {
			panic("cli: validated provider batch cannot be published")
		}
		switchRecord := declarations.order[switchIndex]
		profileSwitch := declarations.grammarProfileSwitches[switchRecord.familyIndex]
		selector, ok := s.destinationRef(profileSwitch.selector)
		profile := s.mustProfile(index)
		dialect := s.mustSlot(index).dialect
		if !ok {
			panic("cli: validated provider grammar profile cannot be published")
		}
		if !selector.id.present() {
			panic("cli: validated provider grammar profile cannot be published")
		}
		if recordValue.defaultCase {
			s.candidate.GrammarProfileDefaultCase(profile, selector, recordValue.value, profileSwitch.equal, dialect, s.position)
		} else {
			s.candidate.GrammarProfileCase(profile, selector, recordValue.value, profileSwitch.equal, dialect, s.position)
		}
	}

	for index := range len(declarations.order) {
		record := declarations.order[index]
		if record.kind != declarationRecordArgumentFormSelection {
			continue
		}
		recordValue := declarations.argumentFormSelections[record.familyIndex]
		if recordValue.destination == nil {
			panic("cli: validated provider batch cannot be published")
		}
		formSliceIndex := recordValue.form.sliceIndex()
		formIndex := s.mustRecordIndex(declarationRecordArgumentForm, formSliceIndex)
		form := s.mustSlot(formIndex).argumentForm
		if !form.id.present() {
			panic("cli: validated provider argument form cannot be published")
		}
		destination, ok := s.destinationRef(recordValue.destination)
		if !ok {
			panic("cli: validated provider batch cannot be published")
		}
		if !destination.id.present() {
			panic("cli: validated provider batch cannot be published")
		}
		definition, ok := s.candidate.definition(destination)
		if !ok {
			panic("cli: validated provider form-selection destination has no definition")
		}
		if !validDeclaredContribution(definition, recordValue.value) {
			failure := providerDestinationConstraintFailure(recordValue.destination)
			return index, failure
		}
		s.candidate.ArgumentFormSelection(form, destination, recordValue.value, s.position)
	}

	for index := range len(declarations.order) {
		record := declarations.order[index]
		if record.kind != declarationRecordArgumentTerm {
			continue
		}
		termValue := s.argumentInput(declarations.argumentTerms[record.familyIndex])
		if !termValue.wrapperHelpSet {
			continue
		}
		if termValue.wrapperHelpDestinationIndex < 0 || declarations.order[termValue.wrapperHelpDestinationIndex].commandIndex != record.commandIndex {
			panic("cli: validated provider wrapper-help destination belongs to another command")
		}
		term := s.mustSlot(index).argumentTerm
		wrapperDest := s.mustDestination(termValue.wrapperHelpDestinationIndex)
		s.candidate.ArgumentTermWrapperHelp(term, wrapperDest, termValue.wrapperHelpSpellings)
	}

	s.stageExecution()

	s.stageConditions()

	s.stageShortcuts()
	s.stageProviders()

	s.stagePolicies()
	s.stageSignals()

	s.stageHelpGroups()

	s.stageLifecycles()

	s.stageReplacements()

	if s.nextDomain != len(declarations.valueDomains) {
		panic("cli: validated provider value-domain publication is incomplete")
	}
	return -1, nil
}

func (s *batchStaging) stageCommands() {
	declarations := s.declarations
	for index := range len(declarations.order) {
		record := declarations.order[index]
		if record.kind == declarationRecordShortcut {
			if record.commandIndex < 0 || record.commandIndex >= len(declarations.order) {
				panic("cli: validated provider shortcut has invalid command coordinate")
			}
			target := s.mustCommand(record.commandIndex)
			commandRecord := declarations.order[record.commandIndex]
			if commandRecord.kind != declarationRecordCommand {
				panic("cli: validated provider batch cannot be published")
			}
			parent := s.mustCommand(commandRecord.commandIndex)
			shortcut := declarations.shortcuts[record.familyIndex]
			position := s.position
			entry := s.candidate.CommandEntry(parent, target, position)
			s.candidate.CommandEntryGrammar(entry, CommandEntryShortcut, shortcut.name, true)
			shortcutPresentation := snapshotPresentation(shortcut.description, shortcut.examples, shortcut.hidden)
			s.candidate.CommandEntryPresentation(entry, shortcutPresentation, position)
			s.candidate.CommandEntryLifecycle(entry, shortcut.release, position)
			s.slots[index].shortcutEntry = entry
			s.slots[record.commandIndex].commandEntries = append(s.slots[record.commandIndex].commandEntries, entry)
			continue
		}
		if record.kind != declarationRecordCommand {
			continue
		}
		parent := s.mustCommand(record.commandIndex)
		position := s.position
		value := declarations.commands[record.familyIndex]
		configuration := acceptCommandConfiguration(value.makeConfig)
		command := s.candidate.Command(parent, position, configuration, value.requireSubcommand, DeclarationOriginProvider)
		s.slots[index].command = command
		commandPresentation := snapshotPresentation(value.description, value.examples, value.hidden)
		s.candidate.CommandPresentation(command, commandPresentation, position)
		entry := s.candidate.CommandEntry(parent, command, position)
		s.candidate.CommandEntryGrammar(entry, CommandEntryCanonical, value.name, true)
		s.candidate.CommandEntryPresentation(entry, commandPresentation, position)
		s.candidate.CommandEntryLifecycle(entry, value.release, position)
		s.slots[index].commandEntries = append(s.slots[index].commandEntries, entry)
		for _, alias := range value.aliases {
			aliasEntry := s.candidate.CommandEntry(parent, command, position)
			s.candidate.CommandEntryGrammar(aliasEntry, CommandEntryAlias, alias.Name, true)
			aliasPresentation := snapshotPresentation(alias.Description, nil, alias.Hidden)
			s.candidate.CommandEntryPresentation(aliasEntry, aliasPresentation, position)
			s.candidate.CommandEntryLifecycle(aliasEntry, alias.Release, position)
			s.slots[index].commandEntries = append(s.slots[index].commandEntries, aliasEntry)
		}
		switch value.defaults.state {
		case commandDefaultUnspecified:
		case commandDefaultUnconditional, commandDefaultConditional:
			s.slots[index].defaultRef = s.candidate.Default(parent, command, position)
		default:
			panic("cli: validated provider batch cannot be published")
		}
	}
}

func (s *batchStaging) stageProfiles(rootInitial dialectInput) {
	declarations := s.declarations
	rootDialect := applyProviderDialectDirectives(rootInitial, declarations, -1, -1)
	s.rootDialect = rootDialect
	s.candidate.Dialect(s.root, rootDialect)
	for index := range len(declarations.order) {
		record := declarations.order[index]
		position := s.position
		switch record.kind {
		case declarationRecordGrammarProfileCase:
			var base dialectInput
			if record.commandIndex == -1 {
				base = s.rootDialect
			} else {
				ownerSlot := s.mustSlot(record.commandIndex)
				base = ownerSlot.dialect
			}
			owner := s.mustCommand(record.commandIndex)
			dialect := applyProviderDialectDirectives(base, declarations, record.commandIndex, index)
			s.slots[index].profile = s.candidate.GrammarProfile(owner, position)
			s.slots[index].dialect = dialect
		case declarationRecordCommand:
			var base dialectInput
			switch {
			case record.profileIndex >= 0:
				profileSlot := s.mustSlot(record.profileIndex)
				base = profileSlot.dialect
			case record.commandIndex == -1:
				base = s.rootDialect
			default:
				parentSlot := s.mustSlot(record.commandIndex)
				base = parentSlot.dialect
			}
			dialect := applyProviderDialectDirectives(base, declarations, index, -1)
			s.slots[index].dialect = dialect
			command := s.mustCommand(index)
			s.candidate.Dialect(command, dialect)
			if record.profileIndex >= 0 {
				profile := s.mustProfile(record.profileIndex)
				for _, entry := range s.slots[index].commandEntries {
					s.candidate.CommandEntryProfile(entry, profile, position)
				}
				def := s.slots[index].defaultRef
				if def.id.present() {
					s.candidate.DefaultProfile(def, profile, position)
				}
			}
		default:
			continue
		}
	}

	for index := range len(declarations.order) {
		record := declarations.order[index]
		if record.kind != declarationRecordShortcut || record.profileIndex < 0 {
			continue
		}
		entry := s.slots[index].shortcutEntry
		profile := s.mustProfile(record.profileIndex)
		if !entry.id.present() {
			panic("cli: validated provider shortcut entry cannot resolve")
		}
		s.candidate.CommandEntryProfile(entry, profile, s.position)
	}
}

func (s *batchStaging) stageExecution() {
	if s == nil || s.declarations == nil {
		panic("cli: validated provider batch cannot be published")
	}
	declarations := s.declarations
	var rootAccess []accessDefinition
	accessByCommand := make([][]accessDefinition, len(declarations.order))
	for index := range len(declarations.order) {
		record := declarations.order[index]
		if record.kind != declarationRecordAccess {
			continue
		}
		if record.commandIndex == -1 {
			rootAccess = append(rootAccess, declarations.accesses[record.familyIndex])
			continue
		}
		if record.commandIndex < 0 || record.commandIndex >= len(declarations.order) {
			panic("cli: validated provider batch cannot be published")
		}
		accessByCommand[record.commandIndex] = append(accessByCommand[record.commandIndex], declarations.accesses[record.familyIndex])
	}
	if len(rootAccess) != 0 {
		access, valid := prepareExecutionAccess(rootAccess, s)
		if !valid {
			panic("cli: validated provider batch cannot be published")
		}
		s.candidate.CommandAccess(s.root, access, 0)
	}
	for index, declarations := range accessByCommand {
		if len(declarations) == 0 {
			continue
		}
		command := s.mustCommand(index)
		access, valid := prepareExecutionAccess(declarations, s)
		if !valid {
			panic("cli: validated provider batch cannot be published")
		}
		s.candidate.CommandAccess(command, access, s.position)
	}
	for index := range len(declarations.order) {
		record := declarations.order[index]
		if record.kind != declarationRecordCommand {
			continue
		}
		command := s.mustCommand(index)
		value := declarations.commands[record.familyIndex]
		execution := acceptCommandExecution(value.middleware, value.handler)
		s.candidate.CommandExecution(command, execution, s.position)
	}
}

func (s *batchStaging) stageConditions() {
	declarations := s.declarations
	for index := range len(declarations.order) {
		record := declarations.order[index]
		if record.kind != declarationRecordCommand {
			continue
		}
		value := declarations.commands[record.familyIndex]
		if value.defaults.state != commandDefaultConditional {
			continue
		}
		defaultRef := s.slots[index].defaultRef
		if !defaultRef.id.present() {
			panic("cli: validated provider batch cannot be published")
		}
		condition, valid := prepareCondition(value.defaults.condition, s)
		if !valid {
			panic("cli: validated provider batch cannot be published")
		}
		s.candidate.DefaultCondition(defaultRef, condition, s.position)
	}
	for index := range len(declarations.order) {
		record := declarations.order[index]
		if record.kind != declarationRecordConditionPolicy {
			continue
		}
		value := declarations.conditionPolicies[record.familyIndex]
		condition, valid := prepareCondition(value.condition, s)
		if !valid {
			panic("cli: validated provider batch cannot be published")
		}
		position := s.position
		conditionPolicyIndex := s.candidate.ConditionPolicyCount()
		switch value.target.kind {
		case batchConditionTargetCommand:
			commandSliceIndex := value.target.command.sliceIndex()
			targetIndex := s.mustRecordIndex(declarationRecordCommand, commandSliceIndex)
			command := s.mustCommand(targetIndex)
			s.candidate.CommandCondition(command, value.effect, condition, position)
		case batchConditionTargetFlag:
			flagSliceIndex := value.target.flag.sliceIndex()
			targetIndex := s.mustRecordIndex(declarationRecordFlag, flagSliceIndex)
			slot := s.mustSlot(targetIndex)
			if !slot.flag.id.present() {
				panic("cli: validated provider condition flag target cannot resolve")
			}
			s.candidate.FlagCondition(slot.flag, value.effect, condition, position)
		case batchConditionTargetArgumentForm:
			argumentFormSliceIndex := value.target.argumentForm.sliceIndex()
			targetIndex := s.mustRecordIndex(declarationRecordArgumentForm, argumentFormSliceIndex)
			slot := s.mustSlot(targetIndex)
			if !slot.argumentForm.id.present() {
				panic("cli: validated provider condition argument-form target cannot resolve")
			}
			s.candidate.ArgumentFormCondition(slot.argumentForm, value.effect, condition, position)
		case batchConditionTargetArgumentTerm:
			argumentTermSliceIndex := value.target.argumentTerm.sliceIndex()
			targetIndex := s.mustRecordIndex(declarationRecordArgumentTerm, argumentTermSliceIndex)
			slot := s.mustSlot(targetIndex)
			if !slot.argumentTerm.id.present() {
				panic("cli: validated provider condition argument target cannot resolve")
			}
			s.candidate.ArgumentTermCondition(slot.argumentTerm, value.effect, condition, position)
		default:
			panic("cli: validated provider batch cannot be published")
		}
		if profile, profiled := s.profileForIndex(record.profileIndex); profiled {
			s.candidate.ConditionPolicyProfile(conditionPolicyIndex, profile, position)
		}
	}
}

func (s *batchStaging) stageLifecycles() {
	declarations := s.declarations
	for index := range len(declarations.order) {
		record := declarations.order[index]
		if record.kind != declarationRecordLifecycleDirective {
			continue
		}
		value := declarations.lifecycleDirectives[record.familyIndex]
		position := s.position
		switch value.target.kind {
		case batchLifecycleTargetEnvironment:
			environmentSliceIndex := value.target.environment.sliceIndex()
			targetIndex := s.mustRecordIndex(declarationRecordValueDirective, environmentSliceIndex)
			slot := s.mustSlot(targetIndex)
			if !slot.environment.id.present() {
				panic("cli: validated provider lifecycle environment target cannot resolve")
			}
			s.candidate.EnvironmentInputLifecycle(slot.environment, value.lifecycle, position)
		case batchLifecycleTargetArgumentForm:
			argumentFormSliceIndex := value.target.argumentForm.sliceIndex()
			targetIndex := s.mustRecordIndex(declarationRecordArgumentForm, argumentFormSliceIndex)
			slot := s.mustSlot(targetIndex)
			if !slot.argumentForm.id.present() {
				panic("cli: validated provider lifecycle argument-form target cannot resolve")
			}
			s.candidate.ArgumentFormLifecycle(slot.argumentForm, value.lifecycle, position)
		case batchLifecycleTargetArgumentTerm:
			argumentTermSliceIndex := value.target.argumentTerm.sliceIndex()
			targetIndex := s.mustRecordIndex(declarationRecordArgumentTerm, argumentTermSliceIndex)
			slot := s.mustSlot(targetIndex)
			if !slot.argumentTerm.id.present() {
				panic("cli: validated provider lifecycle argument target cannot resolve")
			}
			s.candidate.ArgumentTermLifecycle(slot.argumentTerm, value.lifecycle, position)
		default:
			panic("cli: validated provider batch cannot be published")
		}
	}
}

func (s *batchStaging) collectSpellings() {
	if s == nil {
		panic("cli: validated provider batch cannot be published")
	}
	if s.declarations == nil {
		panic("cli: validated provider batch cannot be published")
	}
	if len(s.slots) != len(s.declarations.order) {
		panic("cli: validated provider batch cannot be published")
	}
	declarations := s.declarations
	for index := range len(declarations.order) {
		record := declarations.order[index]
		if record.kind != declarationRecordFlagSpellingDirective {
			continue
		}
		directive := declarations.flagSpellingDirectives[record.familyIndex]
		spellingSliceIndex := directive.spelling.sliceIndex()
		spellingIndex := s.mustRecordIndex(declarationRecordFlagSpelling, spellingSliceIndex)
		if spellingIndex < 0 || spellingIndex >= len(s.slots) {
			panic("cli: validated provider batch cannot be published")
		}
		acceptedDirective := spellingDirectiveAcceptanceInput{
			kind:          directive.kind,
			forms:         directive.forms,
			value:         directive.value,
			sourceOptions: directive.sourceOptions,
			lifecycle:     directive.lifecycle,
		}
		config, ok := applySpellingDirective(s.slots[spellingIndex].spellingConfig, acceptedDirective)
		if !ok {
			panic("cli: validated provider spelling directive cannot be applied")
		}
		s.slots[spellingIndex].spellingConfig = config
	}
}

func applyProviderDialectDirectives(initial dialectInput, declarations *batchDeclarations, commandIndex, profileIndex int) dialectInput {
	result := initial
	var endOfOptionsConfigured bool
	for index := range len(declarations.order) {
		record := declarations.order[index]
		if record.kind != declarationRecordDialectDirective {
			continue
		}
		if record.commandIndex != commandIndex {
			continue
		}
		if record.profileIndex != profileIndex {
			continue
		}
		directive := declarations.dialectDirectives[record.familyIndex]
		var ok bool
		result, endOfOptionsConfigured, ok = applyDialectDirective(result, directive, endOfOptionsConfigured)
		if !ok {
			panic("cli: validated provider dialect directive cannot be applied")
		}
	}
	if !validDialectInput(result) {
		panic("cli: validated provider batch cannot be published")
	}
	return result
}

func (s *batchStaging) stageHelpGroups() {
	declarations := s.declarations
	groups := make(map[helpGroupAcceptanceKey]*helpGroupAcceptanceState)
	var groupOrder []helpGroupAcceptanceKey
	for index := range len(declarations.order) {
		record := declarations.order[index]
		if record.kind != declarationRecordHelpGroup {
			continue
		}
		command := s.mustCommand(record.commandIndex)
		var profileID GrammarProfileID
		if record.profileIndex >= 0 {
			profile := s.mustProfile(record.profileIndex)
			profileID = profile.id
		}
		value := declarations.helpGroups[record.familyIndex]
		key := helpGroupAcceptanceKey{
			command: command.id,
			profile: profileID,
			family:  value.family,
			title:   value.title,
		}
		s.slots[index].helpGroupKey = key
		s.slots[index].helpGroupSet = true
		if existing := groups[key]; existing != nil {
			if existing.order != value.order {
				panic("cli: validated provider batch cannot be published")
			}
			continue
		}
		groups[key] = &helpGroupAcceptanceState{
			order:    value.order,
			position: s.position,
		}
		groupOrder = append(groupOrder, key)
	}

	for index := range len(declarations.order) {
		s.commandHelp(index, groups)
		s.flagHelp(index, groups)
	}

	publishHelpGroups(s.candidate, groupOrder, groups)
}

func (s *batchStaging) commandHelp(index int, groups map[helpGroupAcceptanceKey]*helpGroupAcceptanceState) {
	record := s.declarations.order[index]
	declarations := s.declarations
	if record.commandHelpGroupIndex < 0 {
		return
	}
	groupIndex := record.commandHelpGroupIndex
	if groupIndex >= len(declarations.order) || !s.slots[groupIndex].helpGroupSet {
		panic("cli: validated provider batch cannot be published")
	}
	key := s.slots[groupIndex].helpGroupKey
	group := groups[key]
	if group == nil || key.family != helpGroupFamilyCommand {
		panic("cli: validated provider batch cannot be published")
	}
	switch record.kind {
	case declarationRecordCommand:
		entries := s.slots[index].commandEntries
		if len(entries) == 0 {
			panic("cli: validated provider batch cannot be published")
		}
		for _, entry := range entries {
			entryID := entry.id
			if !entryID.present() {
				panic("cli: validated provider batch cannot be published")
			}
			member := acceptHelpCommandEntry(entryID)
			group.entries = append(group.entries, member)
		}
	case declarationRecordProvider:
		provider := s.slots[index].provider
		providerID := provider.id
		if !providerID.present() {
			panic("cli: validated provider batch cannot be published")
		}
		member := acceptHelpProviderEntry(providerID)
		group.entries = append(group.entries, member)
	case declarationRecordHelpGroup:
	default:
		panic("cli: validated provider batch cannot be published")
	}
}

func (s *batchStaging) flagHelp(index int, groups map[helpGroupAcceptanceKey]*helpGroupAcceptanceState) {
	record := s.declarations.order[index]
	declarations := s.declarations
	if record.flagHelpGroupIndex < 0 {
		return
	}
	groupIndex := record.flagHelpGroupIndex
	if groupIndex >= len(declarations.order) || !s.slots[groupIndex].helpGroupSet {
		panic("cli: validated provider batch cannot be published")
	}
	key := s.slots[groupIndex].helpGroupKey
	group := groups[key]
	if group == nil || key.family != helpGroupFamilyFlag {
		panic("cli: validated provider batch cannot be published")
	}
	switch record.kind {
	case declarationRecordFlag:
		flag := s.slots[index].flag
		flagID := flag.id
		if !flagID.present() {
			panic("cli: validated provider batch cannot be published")
		}
		group.flags = append(group.flags, flagID)
	case declarationRecordFlagSpelling, declarationRecordFlagSpellingDirective, declarationRecordHelpGroup:
	default:
		panic("cli: validated provider batch cannot be published")
	}
}

func (s *batchStaging) stagePolicies() {
	if s == nil {
		panic("cli: validated provider batch cannot be published")
	}
	if s.candidate == nil {
		panic("cli: validated provider batch cannot be published")
	}
	if s.declarations == nil {
		panic("cli: validated provider batch cannot be published")
	}
	declarations := s.declarations
	ruleSubjects := make([][]ValueID, len(declarations.order))
	ruleDependencies := make([][]dependencyRequirement, len(declarations.order))

	advisorySubjects := make([][]ValueID, len(declarations.order))
	advisoryMessageArguments := make([][]AdvisoryMessageArgument, len(declarations.order))
	advisoryDependencies := make([][]dependencyRequirement, len(declarations.order))

	for index := range len(declarations.order) {
		record := declarations.order[index]
		switch record.kind {
		case declarationRecordRuleDirective:
			recordValue := declarations.ruleDirectives[record.familyIndex]
			familyIndex := recordValue.rule.sliceIndex()
			ruleIndex := s.mustRecordIndex(declarationRecordRule, familyIndex)
			if ruleIndex < 0 || ruleIndex >= index {
				panic("cli: validated provider batch cannot be published")
			}
			if declarations.order[ruleIndex].commandIndex != record.commandIndex {
				panic("cli: validated provider batch cannot be published")
			}
			if declarations.order[ruleIndex].profileIndex != record.profileIndex {
				panic("cli: validated provider batch cannot be published")
			}
			id, ok := s.ValueID(recordValue.destination)
			if !ok {
				panic("cli: validated provider batch cannot be published")
			}

			switch recordValue.kind {
			case ruleDirectiveSubject:
				ruleSubjects[ruleIndex] = appendUniqueDestination(ruleSubjects[ruleIndex], id)
			case ruleDirectiveDependency:
				requirement := acceptDependencyRequirement(id, recordValue.optional)
				ruleDependencies[ruleIndex] = appendUniqueDependency(ruleDependencies[ruleIndex], requirement)
			case ruleDirectiveGroupDependency:
				ruleSubjects[ruleIndex] = appendUniqueDestination(ruleSubjects[ruleIndex], id)
				requirement := acceptDependencyRequirement(id, recordValue.optional)
				ruleDependencies[ruleIndex] = appendUniqueDependency(ruleDependencies[ruleIndex], requirement)
			default:
				panic("cli: validated provider batch cannot be published")
			}
		case declarationRecordAdvisoryDirective:
			recordValue := declarations.advisoryDirectives[record.familyIndex]
			familyIndex := recordValue.advisory.sliceIndex()
			advisoryIndex := s.mustRecordIndex(declarationRecordAdvisory, familyIndex)
			if advisoryIndex < 0 || advisoryIndex >= index {
				panic("cli: validated provider batch cannot be published")
			}
			if declarations.order[advisoryIndex].commandIndex != record.commandIndex {
				panic("cli: validated provider batch cannot be published")
			}
			if declarations.order[advisoryIndex].profileIndex != record.profileIndex {
				panic("cli: validated provider batch cannot be published")
			}
			id, ok := s.ValueID(recordValue.destination)
			if !ok {
				panic("cli: validated provider batch cannot be published")
			}

			switch recordValue.kind {
			case advisoryDirectiveSubject:
				advisorySubjects[advisoryIndex] = appendUniqueDestination(advisorySubjects[advisoryIndex], id)
			case advisoryDirectiveMessageArgument:
				advisoryMessageArguments[advisoryIndex] = append(advisoryMessageArguments[advisoryIndex], AdvisoryMessageArgument{Name: recordValue.name, Destination: id})
			case advisoryDirectiveDependency:
				requirement := acceptDependencyRequirement(id, recordValue.optional)
				advisoryDependencies[advisoryIndex] = appendUniqueDependency(advisoryDependencies[advisoryIndex], requirement)
			default:
				panic("cli: validated provider batch cannot be published")
			}
		default:
			continue
		}
	}

	for index := range len(declarations.order) {
		record := declarations.order[index]
		position := s.position
		switch record.kind {
		case declarationRecordRule:
			ref := s.slots[index].rule
			if !ref.id.present() {
				panic("cli: validated provider batch cannot be published")
			}
			recordValue := declarations.rules[record.familyIndex]
			subjects := ruleSubjects[index]
			dependencies := ruleDependencies[index]

			for _, relation := range recordValue.destinations {
				id, exists := s.ValueID(relation)
				if !exists {
					panic("cli: validated provider batch cannot be published")
				}

				subjects = appendUniqueDestination(subjects, id)
				requirement := acceptDependencyRequirement(id, false)
				dependencies = appendUniqueDependency(dependencies, requirement)
			}
			var activation *policyCondition
			if recordValue.activation != nil {
				condition, valid := prepareRuleCondition(recordValue.activation, s)
				if !valid {
					panic("cli: validated provider batch cannot be published")
				}
				activation = new(condition)
			}
			var callback ruleCallback
			if recordValue.callback != nil {
				switch recordValue.callbackKind {
				case ruleCallbackCheck, ruleCallbackValidate:
				default:
					panic("cli: validated provider batch cannot be published")
				}
				callback = ruleCallback(recordValue.callback)
			}
			count := semanticCountRange{}
			if recordValue.count.valid {
				if recordValue.count.unbounded {
					count = unboundedCount(recordValue.count.minimum)
				} else {
					count = boundedCount(recordValue.count.minimum, recordValue.count.maximum)
				}
			}
			builtinPredicate := ruleBuiltinPredicate(recordValue.builtinPredicate)
			var payload ruleDefinitionPayload
			if recordValue.kind == RuleCustom {
				payload = prepareCustomRulePayload(string(recordValue.code), recordValue.callbackKind, callback)
			} else {
				payload = prepareBuiltinRulePayload(recordValue.kind, recordValue.operands, count, recordValue.pattern, builtinPredicate)
			}
			definition := ruleDefinition{
				subjects:     subjects,
				dependencies: dependencies,
				activation:   activation,
				payload:      payload,
			}
			accepted := acceptRule(definition)
			s.candidate.RuleDefinition(ref, accepted, position)
		case declarationRecordAdvisory:
			ref := s.slots[index].advisory
			if !ref.id.present() {
				panic("cli: validated provider batch cannot be published")
			}
			recordValue := declarations.advisories[record.familyIndex]
			dependencies := advisoryDependencies[index]
			if recordValue.kind != AdvisoryKindDetector && len(dependencies) != 0 {
				panic("cli: validated provider batch cannot be published")
			}
			var payload advisoryPayload
			switch recordValue.kind {
			case AdvisoryKindAlways:
				if recordValue.callback != nil {
					panic("semantic: invalid Advisory definition")
				}
				payload = advisoryAlways{}
			case AdvisoryKindConditional:
				activation, valid := prepareCondition(recordValue.condition, s)
				if !valid {
					panic("cli: validated provider batch cannot be published")
				}
				if recordValue.callback != nil {
					panic("semantic: invalid Advisory definition")
				}
				payload = advisoryConditional{
					activation: activation,
				}
			case AdvisoryKindDetector:
				payload = advisoryDetector{
					dependencies: dependencies,
					callback:     advisoryCallback(recordValue.callback),
				}
			default:
				panic("semantic: invalid Advisory definition")
			}
			definition := acceptAdvisory(recordValue.advisory, advisorySubjects[index], advisoryMessageArguments[index], payload)
			s.candidate.AdvisoryDefinition(ref, definition, position)
		case declarationRecordNoticeSuppression:
			owner := s.mustCommand(record.commandIndex)
			recordValue := declarations.noticeSuppressions[record.familyIndex]
			condition, valid := prepareCondition(recordValue.condition, s)
			if !valid {
				panic("cli: validated provider batch cannot be published")
			}
			match, valid := prepareNoticeMatch(recordValue.match)
			if !valid {
				panic("cli: validated provider batch cannot be published")
			}
			suppressionIndex := s.candidate.NoticeSuppression(owner, match, condition, position)
			if record.profileIndex >= 0 {
				profile := s.mustProfile(record.profileIndex)
				s.candidate.NoticeSuppressionProfile(suppressionIndex, profile, position)
			}
		default:
			continue
		}
	}
}

func (s *batchStaging) stageProviders() {
	declarations := s.declarations
	for index := range len(declarations.order) {
		record := declarations.order[index]
		if record.kind != declarationRecordProvider {
			continue
		}
		provider := s.slots[index].provider
		if !provider.id.present() {
			panic("cli: validated provider batch cannot be published")
		}
		value := declarations.providers[record.familyIndex]
		dependencies := make([]dependencyRequirement, 0, len(value.dependencies))
		for _, dependency := range value.dependencies {
			id, ok := s.ValueID(dependency.destination)
			if !ok {
				panic("cli: validated provider batch cannot be published")
			}
			requirement := acceptDependencyRequirement(id, dependency.optional)
			dependencies = append(dependencies, requirement)
		}
		definition := acceptProviderDefinition(dependencies, value.discovery)
		s.candidate.ProviderDefinition(provider, definition, nil, s.position)
	}
}

func (s *batchStaging) stageReplacements() {
	declarations := s.declarations
	for index := range len(declarations.order) {
		record := declarations.order[index]
		if record.kind != declarationRecordReplacement {
			continue
		}
		replacement := declarations.replacements[record.familyIndex]
		source := s.replacementRef(replacement.source)
		target := s.replacementRef(replacement.target)
		s.candidate.DeclarationReplacement(source, target, s.position)
	}
}

func (s *batchStaging) stageShortcuts() {
	declarations := s.declarations
	defaults := make([][]shortcutDefault, len(declarations.order))
	replacements := make([]int, len(declarations.order))
	for index := range replacements {
		replacements[index] = -1
	}
	for index := range len(declarations.order) {
		record := declarations.order[index]
		if record.kind != declarationRecordShortcutDirective {
			continue
		}
		recordValue := declarations.shortcutDirectives[record.familyIndex]
		shortcutSliceIndex := recordValue.shortcut.sliceIndex()
		shortcutIndex := s.mustRecordIndex(declarationRecordShortcut, shortcutSliceIndex)
		slot := s.mustSlot(shortcutIndex)
		if !slot.shortcutEntry.id.present() {
			panic("cli: validated provider shortcut directive owner cannot resolve")
		}
		switch recordValue.kind {
		case commandShortcutDirectiveDefault:
			id, ok := s.ValueID(recordValue.destination)
			if !ok {
				panic("cli: validated provider batch cannot be published")
			}
			definition, defined := s.candidate.ExistingDestinationDefinition(id)
			if !defined || !validDeclaredContribution(definition, recordValue.value) {
				panic("cli: validated provider batch cannot be published")
			}
			sensitive, ok := producerSensitivity(recordValue.sourceOptions)
			if !ok {
				panic("cli: validated provider batch cannot be published")
			}
			defaultValue := shortcutDefault{
				payload: shortcutDestinationDefault{
					destination: id,
					value:       recordValue.value,
				},
				sensitive: sensitive,
			}
			defaults[shortcutIndex] = append(defaults[shortcutIndex], defaultValue)
		case commandShortcutDirectiveReplacement:
			if !recordValue.replacement.valid() {
				panic("cli: validated provider batch cannot be published")
			}
			replacementSliceIndex := recordValue.replacement.sliceIndex()
			targetIndex := s.mustRecordIndex(declarationRecordShortcut, replacementSliceIndex)
			target := s.mustSlot(targetIndex)
			if !target.shortcutEntry.id.present() || replacements[shortcutIndex] >= 0 {
				panic("cli: validated provider shortcut replacement cannot resolve")
			}
			replacements[shortcutIndex] = targetIndex
		default:
			panic("cli: validated provider batch cannot be published")
		}
	}

	for index := range len(declarations.order) {
		record := declarations.order[index]
		if record.kind != declarationRecordShortcut {
			continue
		}
		entry := s.slots[index].shortcutEntry
		if !entry.id.present() {
			panic("cli: validated provider batch cannot be published")
		}
		value := declarations.shortcuts[record.familyIndex]
		definition := shortcutDefinition{
			args:       value.args,
			appendArgs: value.appendArgs,
			defaults:   defaults[index],
		}
		if !definition.HasContribution() {
			panic("cli: validated provider batch cannot be published")
		}
		position := s.position
		s.candidate.CommandEntryShortcut(entry, definition, position)
		if targetIndex := replacements[index]; targetIndex >= 0 {
			target := s.slots[targetIndex].shortcutEntry
			if !target.id.present() {
				panic("cli: validated provider batch cannot be published")
			}
			s.candidate.CommandEntryReplacement(entry, target, position)
		}
	}
}

func (s *batchStaging) stageSignals() {
	declarations := s.declarations
	if s.candidate == nil {
		panic("cli: validated provider batch cannot be published")
	}
	counters := make(map[any]signalCounterRef)
	endpoints := make(map[any]signalEndpointRef)

	for index := range len(declarations.order) {
		record := declarations.order[index]
		if record.kind != declarationRecordSignalClear && record.kind != declarationRecordSignalPolicy {
			continue
		}
		position := s.position
		command := s.mustCommand(record.commandIndex)
		var profile grammarProfileRef
		hasProfile := record.profileIndex >= 0
		if hasProfile {
			profile = s.mustProfile(record.profileIndex)
		}
		switch record.kind {
		case declarationRecordSignalClear:
			s.candidate.SignalPolicyScope(command, profile, true, position)
		case declarationRecordSignalPolicy:
			policyValue := batchSignalPolicyAcceptanceInput(declarations, declarations.signalPolicies[record.familyIndex])
			if policyValue.lineage == nil || len(policyValue.actions) == 0 {
				panic("cli: validated provider batch cannot be published")
			}
			policy := s.candidate.SignalPolicy(command, position)
			if hasProfile {
				s.candidate.SignalPolicyProfile(policy, profile, position)
			}
			counter, exists := counters[policyValue.lineage]
			if !exists {
				counter = s.candidate.SignalCounter(policy, position)
				counters[policyValue.lineage] = counter
			} else {
				s.candidate.SignalPolicyCounter(policy, counter, position)
			}

			definition, err := prepareSignalPolicyDefinition(s.candidate, policyValue, command, s, endpoints, position)
			if err != nil {
				panic("cli: validated provider signal policy cannot be published")
			}
			s.candidate.SignalPolicyDefinition(policy, definition, position)
		case declarationRecordInvalid,
			declarationRecordDestination,
			declarationRecordValueDirective,
			declarationRecordDialectDirective,
			declarationRecordFlag,
			declarationRecordFlagSpelling,
			declarationRecordFlagSpellingDirective,
			declarationRecordArgumentForm,
			declarationRecordArgumentTerm,
			declarationRecordArgumentFormSelection,
			declarationRecordCommand,
			declarationRecordConditionPolicy,
			declarationRecordLifecycleDirective,
			declarationRecordGrammarProfileSwitch,
			declarationRecordGrammarProfileCase,
			declarationRecordRule,
			declarationRecordRuleDirective,
			declarationRecordAdvisory,
			declarationRecordAdvisoryDirective,
			declarationRecordNoticeSuppression,
			declarationRecordShortcut,
			declarationRecordShortcutDirective,
			declarationRecordProvider,
			declarationRecordHelpGroup,
			declarationRecordReplacement,
			declarationRecordAccess:
		}
	}
}

type batchRecordCoordinate struct {
	kind        declarationRecordKind
	familyIndex int
}

type batchStaging struct {
	candidate     *declarationCandidate
	metadata      applicationMetadata
	declarations  *batchDeclarations
	slots         []declarationAcceptanceSlot
	root          acceptanceCommandRef
	rootDialect   dialectInput
	presentation  domainPresentation
	domains       map[batchValueDomainRef]valueDomainRef
	nextDomain    int
	destinations  map[batchDestinationRef]acceptanceDestinationRef
	recordIndexes map[batchRecordCoordinate]int
	position      declarationPosition
}

// providerBatchPresentation freezes the publishing provider's own catalog (or
// application fallback) as the presentation authority for domains it authors.
func providerBatchPresentation(batch providerBatch) domainPresentation {
	presentation := domainPresentation{
		origin: DeclarationOriginProvider,
	}
	if batch.localization != nil {
		presentation.localization = cloneLocalizationSnapshot(*batch.localization)
	}
	return presentation
}

func newBatchStaging(candidate *declarationCandidate, declarations *batchDeclarations, root acceptanceCommandRef, position declarationPosition, metadata applicationMetadata) *batchStaging {
	if !root.id.present() || position == 0 {
		panic("cli: invalid provider publication frontier")
	}
	state := &batchStaging{
		candidate:     candidate,
		metadata:      metadata,
		declarations:  declarations,
		slots:         make([]declarationAcceptanceSlot, len(declarations.order)),
		root:          root,
		domains:       make(map[batchValueDomainRef]valueDomainRef, len(declarations.valueDomains)),
		destinations:  make(map[batchDestinationRef]acceptanceDestinationRef, len(declarations.destinations)),
		recordIndexes: make(map[batchRecordCoordinate]int, len(declarations.order)),
		position:      position,
	}
	for index, entry := range declarations.order {
		if entry.kind == declarationRecordInvalid || entry.familyIndex < 0 {
			panic("cli: validated provider publication record is invalid")
		}
		coordinate := batchRecordCoordinate{
			kind:        entry.kind,
			familyIndex: entry.familyIndex,
		}
		if _, duplicate := state.recordIndexes[coordinate]; duplicate {
			panic("cli: validated provider publication record is ambiguous")
		}
		state.recordIndexes[coordinate] = index
	}
	return state
}

func (s *batchStaging) mustRecordIndex(kind declarationRecordKind, familyIndex int) int {
	if s == nil {
		panic("cli: invalid provider publication record coordinate")
	}
	if kind == declarationRecordInvalid {
		panic("cli: invalid provider publication record coordinate")
	}
	if familyIndex < 0 {
		panic("cli: invalid provider publication record coordinate")
	}
	index, ok := s.recordIndexes[batchRecordCoordinate{
		kind:        kind,
		familyIndex: familyIndex,
	}]
	if !ok {
		panic("cli: validated provider publication record cannot resolve")
	}
	return index
}

func (s *batchStaging) mustSlot(index int) *declarationAcceptanceSlot {
	if s == nil {
		panic("cli: validated provider publication coordinate cannot resolve")
	}
	if index < 0 || index >= len(s.slots) {
		panic("cli: validated provider publication coordinate cannot resolve")
	}
	return &s.slots[index]
}

func (s *batchStaging) mustCommand(index int) acceptanceCommandRef {
	if s == nil {
		panic("cli: nil provider publication state")
	}
	if index == -1 {
		if !s.root.id.present() {
			panic("cli: validated provider root command is unavailable")
		}
		return s.root
	}
	command := s.mustSlot(index).command
	if !command.id.present() {
		panic("cli: validated provider command coordinate cannot resolve")
	}
	return command
}

func (s *batchStaging) mustDestination(index int) acceptanceDestinationRef {
	destination := s.mustSlot(index).destination
	if !destination.id.present() {
		panic("cli: validated provider destination coordinate cannot resolve")
	}
	return destination
}

func (s *batchStaging) ValueID(identity destinationIdentity) (ValueID, bool) {
	if s == nil {
		return 0, false
	}
	ref, ok := s.destinationRef(identity)
	return ref.id, ok
}

func (s *batchStaging) destinationRef(identity destinationIdentity) (acceptanceDestinationRef, bool) {
	if s == nil || s.candidate == nil {
		return acceptanceDestinationRef{}, false
	}
	switch identity := identity.(type) {
	case localDestinationTarget:
		ref, ok := s.destinations[identity.destination]
		if !ok {
			return ref, false
		}
		return ref, ref.id.present()
	case destinationBinding:
		if !identity.id.present() {
			return acceptanceDestinationRef{}, false
		}
		if !identity.scope.valid() {
			return acceptanceDestinationRef{}, false
		}
		if !identity.birth.valid() {
			return acceptanceDestinationRef{}, false
		}
		// Import only the exact authored declaration in this candidate's
		// validation scope. Its coordinate also proves the record lookup for
		// subsequent staged operations; a second scan adds no authority.
		for index, record := range s.candidate.input.Destinations {
			if record.meta.id == identity.id && record.birth == identity.birth {
				return issueIndexedStagingRef(s.candidate.owner, identity.id, index), true
			}
		}
		return acceptanceDestinationRef{}, false
	default:
		return acceptanceDestinationRef{}, false
	}
}

func (s *batchStaging) mustProfile(index int) grammarProfileRef {
	profile := s.mustSlot(index).profile
	if !profile.id.present() {
		panic("cli: validated provider profile coordinate cannot resolve")
	}
	return profile
}

func (s *batchStaging) profileForIndex(index int) (grammarProfileRef, bool) {
	if index < 0 {
		return grammarProfileRef{}, false
	}
	return s.mustProfile(index), true
}

func (s *batchStaging) mustDialect(commandIndex, profileIndex int) dialectInput {
	if s == nil {
		panic("cli: nil provider publication state")
	}
	var dialect dialectInput
	switch {
	case profileIndex >= 0:
		dialect = s.mustSlot(profileIndex).dialect
	case commandIndex == -1:
		dialect = s.rootDialect
	default:
		dialect = s.mustSlot(commandIndex).dialect
	}
	if !validDialectInput(dialect) {
		panic("cli: validated provider dialect coordinate cannot resolve")
	}
	return dialect
}

type providerPublicationCoordinates struct {
	commands          []CommandID
	commandEntries    [][]CommandEntryID
	batchCommands     map[batchCommandRef]CommandID
	batchDestinations map[batchDestinationRef]ValueID
	batchFlags        map[batchFlagRef]FlagID
	batchArguments    map[batchArgumentTermRef]ArgumentTermID
	batchProviders    map[batchProviderRef]CommandProviderID
}

func (c providerPublicationCoordinates) command(index int) (CommandID, bool) {
	if index < 0 || index >= len(c.commands) {
		return CommandID(0), false
	}
	if !c.commands[index].present() {
		return CommandID(0), false
	}
	return c.commands[index], true
}

func (c providerPublicationCoordinates) mustBatchCommand(ref batchCommandRef) CommandID {
	id, ok := c.batchCommands[ref]
	if !ok || !id.present() {
		panic("cli: provider publication command coordinate cannot resolve")
	}
	return id
}

func (c providerPublicationCoordinates) mustBatchDestination(ref batchDestinationRef) ValueID {
	id, ok := c.batchDestinations[ref]
	if !ok || !id.present() {
		panic("cli: provider publication destination coordinate cannot resolve")
	}
	return id
}

func (c providerPublicationCoordinates) mustBatchFlag(ref batchFlagRef) FlagID {
	id, ok := c.batchFlags[ref]
	if !ok || !id.present() {
		panic("cli: provider publication flag coordinate cannot resolve")
	}
	return id
}

func (c providerPublicationCoordinates) mustBatchArgument(ref batchArgumentTermRef) ArgumentTermID {
	id, ok := c.batchArguments[ref]
	if !ok || !id.present() {
		panic("cli: provider publication argument coordinate cannot resolve")
	}
	return id
}

func (c providerPublicationCoordinates) mustBatchProvider(ref batchProviderRef) CommandProviderID {
	id, ok := c.batchProviders[ref]
	if !ok || !id.present() {
		panic("cli: provider publication provider coordinate cannot resolve")
	}
	return id
}

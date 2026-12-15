package cli

import (
	"errors"
)

type declarationAcceptanceSlot struct {
	command        acceptanceCommandRef
	commandEntries []commandEntryRef
	shortcutEntry  commandEntryRef
	defaultRef     defaultRef
	destination    acceptanceDestinationRef
	flag           acceptanceFlagRef
	spelling       acceptanceFlagSpellingRef
	environment    environmentInputRef
	argumentForm   argumentFormRef
	argumentTerm   argumentTermRef
	profile        grammarProfileRef
	provider       providerRef
	rule           ruleRef
	advisory       advisoryRef
	dialect        dialectInput
	spellingConfig spellingAcceptanceConfig
	helpGroupKey   helpGroupAcceptanceKey
	helpGroupSet   bool
}

type staticAcceptance struct {
	plan         declarationPlan
	candidate    *declarationCandidate
	metadata     applicationMetadata
	slots        []declarationAcceptanceSlot
	root         acceptanceCommandRef
	rootDialect  dialectInput
	domains      map[*valueDomainState]valueDomainRef
	destinations map[destinationRef]acceptanceDestinationRef
}

func (s *staticAcceptance) slot(index int) (*declarationAcceptanceSlot, bool) {
	if s == nil {
		return nil, false
	}
	if index < 0 || index >= len(s.slots) {
		return nil, false
	}
	return &s.slots[index], true
}

func (s *staticAcceptance) mustSlot(index int) *declarationAcceptanceSlot {
	slot, ok := s.slot(index)
	if !ok {
		panic("cli: static acceptance slot is unavailable")
	}
	return slot
}

func (s *staticAcceptance) mustCommand(index int) acceptanceCommandRef {
	command, ok := s.command(index)
	if !ok {
		panic("cli: static acceptance command is unavailable")
	}
	return command
}

func (s *staticAcceptance) mustDestination(index int) acceptanceDestinationRef {
	destination, ok := s.destination(index)
	if !ok {
		panic("cli: static acceptance destination is unavailable")
	}
	return destination
}

func (s *staticAcceptance) mustProfile(index int) grammarProfileRef {
	profile, ok := s.profile(index)
	if !ok {
		panic("cli: static acceptance grammar profile is unavailable")
	}
	return profile
}

func (s *staticAcceptance) mustDialect(commandIndex, profileIndex int) dialectInput {
	dialect, ok := s.dialect(commandIndex, profileIndex)
	if !ok {
		panic("cli: static acceptance dialect is unavailable")
	}
	return dialect
}

func (s *staticAcceptance) mustDestinationRef(identity destinationIdentity) acceptanceDestinationRef {
	destination, ok := s.destinationRef(identity)
	if !ok {
		panic("cli: static acceptance destination identity is unavailable")
	}
	return destination
}

func (s *staticAcceptance) mustValueID(identity destinationIdentity) ValueID {
	id, ok := s.ValueID(identity)
	if !ok {
		panic("cli: static acceptance destination identity is unavailable")
	}
	return id
}

func (s *staticAcceptance) authoredCommandIndex(ref commandRef) (int, bool) {
	if s == nil || !ref.valid() {
		return 0, false
	}
	index, ok := s.plan.indexes.commands[ref]
	return index, ok
}

func (s *staticAcceptance) command(index int) (acceptanceCommandRef, bool) {
	if s == nil {
		return acceptanceCommandRef{}, false
	}
	if index == -1 {
		return s.root, s.root.id.present()
	}
	slot, ok := s.slot(index)
	if !ok {
		return acceptanceCommandRef{}, false
	}
	return slot.command, slot.command.id.present()
}

func (s *staticAcceptance) destination(index int) (acceptanceDestinationRef, bool) {
	slot, ok := s.slot(index)
	if !ok {
		return acceptanceDestinationRef{}, false
	}
	return slot.destination, slot.destination.id.present()
}

func (s *staticAcceptance) ValueID(identity destinationIdentity) (ValueID, bool) {
	if s == nil {
		return ValueID(0), false
	}
	switch identity := identity.(type) {
	case stagedDestinationIdentity:
		ref, ok := s.destinations[identity.ref]
		if !ok {
			return ValueID(0), false
		}
		refID := ref.id
		if !refID.present() {
			return ValueID(0), false
		}
		return refID, true
	case destinationBinding:
		return identity.id, identity.id.present() && identity.scope.valid()
	default:
		return ValueID(0), false
	}
}

func (s *staticAcceptance) destinationRef(identity destinationIdentity) (acceptanceDestinationRef, bool) {
	if s == nil || s.candidate == nil {
		return acceptanceDestinationRef{}, false
	}
	switch identity := identity.(type) {
	case stagedDestinationIdentity:
		ref, ok := s.destinations[identity.ref]
		if !ok {
			return ref, false
		}
		return ref, ref.id.present()
	case destinationBinding:
		if !identity.id.present() || !identity.scope.valid() {
			return acceptanceDestinationRef{}, false
		}
		ref := s.candidate.DestinationByID(identity.id)
		return ref, ref.id.present()
	default:
		return acceptanceDestinationRef{}, false
	}
}

func (s *staticAcceptance) profile(index int) (grammarProfileRef, bool) {
	slot, ok := s.slot(index)
	if !ok {
		return grammarProfileRef{}, false
	}
	return slot.profile, slot.profile.id.present()
}

func (s *staticAcceptance) dialect(commandIndex, profileIndex int) (dialectInput, bool) {
	if s == nil {
		return dialectInput{}, false
	}
	if profileIndex >= 0 {
		slot, ok := s.slot(profileIndex)
		if !ok {
			return dialectInput{}, false
		}
		return slot.dialect, validDialectInput(slot.dialect)
	}
	if commandIndex == -1 {
		return s.rootDialect, validDialectInput(s.rootDialect)
	}
	slot, ok := s.slot(commandIndex)
	if !ok {
		return dialectInput{}, false
	}
	return slot.dialect, validDialectInput(slot.dialect)
}

func (s *staticAcceptance) profileForIndex(profileIndex int) (grammarProfileRef, bool) {
	if profileIndex < 0 {
		return grammarProfileRef{}, false
	}
	return s.profile(profileIndex)
}

func (s *staticAcceptance) stage(rootInitial dialectInput, rootExecution commandExecution) error {
	if s == nil || s.candidate == nil {
		panic("cli: invalid static acceptance state")
	}
	if !s.root.id.present() || len(s.slots) != len(s.plan.records) {
		panic("cli: invalid static acceptance state")
	}
	if err := s.stageCommands(); err != nil {
		return err
	}
	if err := s.stageProfiles(rootInitial); err != nil {
		return err
	}

	for index := range len(s.plan.records) {
		record := s.plan.records[index]
		position := s.plan.positionFor(index)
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
			destinationValue, valid := s.plan.destinationInput(index)
			if !valid {
				return errStaticDeclarationRejected
			}
			destination, err := s.stageDestination(index, destinationValue)
			if err != nil {
				return err
			}
			if err := s.candidate.intrinsicProducer(s, destinationValue, destination, position); err != nil {
				return err
			}
		case declarationRecordFlag:
			flagValue, valid := s.plan.flag(record)
			if !valid {
				return errStaticDeclarationRejected
			}
			destination := s.mustDestination(flagValue.destinationIndex)
			if s.plan.records[flagValue.destinationIndex].commandIndex != record.commandIndex {
				panic("cli: validated static flag destination belongs to another command")
			}
			flag := s.candidate.Flag(owner, destination, position)
			s.slots[index].flag = flag
			if profile, profiled := s.profileForIndex(record.profileIndex); profiled {
				s.candidate.FlagProfile(flag, profile, position)
			}
			s.candidate.FlagLifecycle(flag, flagValue.release, position)
			flagPresentation, valueName, required, localeSelector := flagPresentation(flagValue)
			s.candidate.FlagPresentation(flag, flagPresentation, valueName, required, localeSelector, position)
			if flagValue.completion.declared {
				completion, callback, valid := flagValue.completion.prepare(s)
				if !valid {
					return errStaticDeclarationRejected
				}
				s.candidate.FlagCompletion(flag, completion, callback, position)
			}
			destinationValue, valid := s.plan.destinationInput(flagValue.destinationIndex)
			if !valid {
				return errStaticDeclarationRejected
			}
			grammar, valid := prepareFlagGrammar(flagValue, destinationValue, dialect)
			if !valid {
				return errStaticDeclarationRejected
			}
			s.candidate.FlagGrammar(flag, grammar)
		case declarationRecordFlagSpelling:
			spellingValue := s.plan.draft.flagSpellings.entries[record.familyIndex].value
			flagIndex, indexed := s.plan.indexes.flags[spellingValue.flag]
			if !indexed {
				panic("cli: validated static flag spelling has no flag record")
			}
			flag := s.mustSlot(flagIndex).flag
			if !flag.id.present() || s.plan.records[flagIndex].commandIndex != record.commandIndex {
				panic("cli: validated static flag spelling has unavailable flag identity")
			}
			spelling := s.candidate.FlagSpelling(flag, position)
			s.slots[index].spelling = spelling
			flagValue, valid := s.plan.flag(s.plan.records[flagIndex])
			if !valid {
				return errStaticDeclarationRejected
			}
			producer := flagValue.producer
			mode, forms, sensitive, valid := prepareFlagSpellingGrammar(spellingValue.kind, producer, s.slots[index].spellingConfig)
			if !valid {
				return errStaticDeclarationRejected
			}
			kind, valid := prepareFlagSpellingKind(spellingValue.kind)
			if !valid {
				return errStaticDeclarationRejected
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
				panic("cli: accepted static destination definition is unavailable")
			}
			if s.slots[index].spellingConfig.fixed {
				if !validDeclaredContribution(definition, s.slots[index].spellingConfig.fixedValue) {
					return errStaticDeclarationRejected
				}
				s.candidate.FlagSpellingFixedValue(spelling, s.slots[index].spellingConfig.fixedValue, s.slots[index].spellingConfig.fixedSensitive)
			} else if producer == flagProducerBool {
				s.candidate.FlagSpellingFixedValue(spelling, true, false)
			}
			if s.slots[index].spellingConfig.implicit {
				if !validDeclaredContribution(definition, s.slots[index].spellingConfig.implicitVal) {
					return errStaticDeclarationRejected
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
			directive := s.plan.draft.flagSpellingDirectives.entries[record.familyIndex].value
			spellingIndex, indexed := s.plan.indexes.flagSpellings[directive.spelling]
			if !indexed {
				panic("cli: validated flag-spelling directive has no spelling record")
			}
			spellingSlot := s.mustSlot(spellingIndex)
			if !spellingSlot.spelling.id.present() || s.plan.records[spellingIndex].commandIndex != record.commandIndex {
				panic("cli: validated flag-spelling directive has unavailable spelling identity")
			}
		case declarationRecordArgumentForm:
			if !s.plan.draft.argumentForms.entries[record.familyIndex].value.valid {
				return errStaticDeclarationRejected
			}
			form := s.candidate.ArgumentForm(owner, position)
			s.slots[index].argumentForm = form
			if profile, profiled := s.profileForIndex(record.profileIndex); profiled {
				s.candidate.ArgumentFormProfile(form, profile, position)
			}
			s.candidate.ArgumentFormGrammar(form)
		case declarationRecordArgumentTerm:
			termValue, valid := s.plan.term(record)
			if !valid {
				return errStaticDeclarationRejected
			}
			form := s.mustSlot(termValue.formIndex).argumentForm
			if !form.id.present() || s.plan.records[termValue.formIndex].commandIndex != record.commandIndex {
				panic("cli: validated static argument term has unavailable form identity")
			}
			var term argumentTermRef
			if termValue.kind == argumentTermLiteral {
				term = s.candidate.ArgumentTerm(form, position)
			} else {
				destination := s.mustDestination(termValue.destinationIndex)
				if s.plan.records[termValue.destinationIndex].commandIndex != record.commandIndex {
					panic("cli: validated static argument destination belongs to another command")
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
			if termValue.completion.declared {
				completion, callback, valid := termValue.completion.prepare(s)
				if !valid {
					return errStaticDeclarationRejected
				}
				s.candidate.ArgumentTermCompletion(term, completion, callback, position)
			}
			destinationValue := destinationAcceptanceInput{}
			if termValue.destinationIndex >= 0 {
				var valid bool
				destinationValue, valid = s.plan.destinationInput(termValue.destinationIndex)
				if !valid {
					return errStaticDeclarationRejected
				}
			}
			if !prepareArgumentTermGrammar(s.candidate, term, termValue, destinationValue) {
				return errStaticDeclarationRejected
			}
		case declarationRecordArgumentFormSelection:
			// Applied after all form and destination identities exist.
		case declarationRecordConditionPolicy:
			// Applied after all declaration and destination identities exist.
		case declarationRecordLifecycleDirective:
			// Applied after all exact declaration identities exist.
		case declarationRecordValueDirective:
			directive := s.plan.draft.valueDirectives.entries[record.familyIndex].value
			destination := s.mustDestinationRef(directive.destination)
			definition, defined := s.candidate.definition(destination)
			if !defined {
				panic("cli: accepted static destination definition is unavailable")
			}
			switch directive.kind {
			case valueDirectiveEnvironment, valueDirectiveEnvironmentPrefix:
				environmentInput, valid := directive.environmentInput()
				if !valid {
					return errStaticDeclarationRejected
				}
				syntax, valid := prepareEnvironmentInputSyntax(environmentInput, definition)
				if !valid {
					return errStaticDeclarationRejected
				}
				environment := s.candidate.EnvironmentInput(owner, destination, position, syntax)
				s.slots[index].environment = environment
				if profile, profiled := s.profileForIndex(record.profileIndex); profiled {
					s.candidate.EnvironmentInputProfile(environment, profile, position)
				}
			case valueDirectiveResolution:
				policy, valid := prepareResolutionPolicy(directive.policies, definition)
				if !valid {
					return errStaticDeclarationRejected
				}
				s.candidate.DestinationResolution(destination, policy, position)
			case valueDirectiveDefault:
				definition, ok := s.candidate.definition(destination)
				if !ok {
					panic("cli: accepted static destination definition is unavailable")
				}
				if !validDeclaredContribution(definition, directive.value) {
					return errStaticDeclarationRejected
				}
				source := semanticProducerSource{
					sensitive: directive.sensitive,
				}
				producer := acceptStaticValueProducer(declaredProducerKindDefault, directive.value, source)
				if profile, profiled := s.profileForIndex(record.profileIndex); profiled {
					producer.profile = profile.id
				}
				s.candidate.DestinationProducer(destination, producer, nil, position)
			case valueDirectiveComputedDefault, valueDirectiveOptionalComputedDefault:
				kind := declaredProducerKindComputedDefault
				if directive.kind == valueDirectiveOptionalComputedDefault {
					kind = declaredProducerKindOptionalComputedDefault
				}
				producer, callback, valid := prepareExecutableValueProducer(kind, directive.computation, s)
				if !valid {
					return errStaticDeclarationRejected
				}
				producer.source.sensitive = producer.source.sensitive || directive.sensitive
				if profile, profiled := s.profileForIndex(record.profileIndex); profiled {
					producer.profile = profile.id
				}
				s.candidate.DestinationProducer(destination, producer, callback, position)
			default:
				return errStaticDeclarationRejected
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
			panic("cli: validated static declaration record kind is unsupported")
		}
	}

	for index := range len(s.plan.records) {
		record := s.plan.records[index]
		if record.kind != declarationRecordGrammarProfileCase {
			continue
		}
		profileCase := s.plan.draft.grammarProfileCases.entries[record.familyIndex].value
		switchIndex, indexed := s.plan.indexes.grammarProfileSwitches[profileCase.switchRef]
		if !indexed {
			panic("cli: validated grammar profile case has no switch record")
		}
		switchRecord := s.plan.records[switchIndex]
		switchDraft := s.plan.draft.grammarProfileSwitches.entries[switchRecord.familyIndex].value
		selector := s.mustDestinationRef(switchDraft.selector)
		profile := s.mustProfile(index)
		dialect := s.mustSlot(index).dialect
		if profileCase.defaultCase {
			position := s.plan.positionFor(index)
			s.candidate.GrammarProfileDefaultCase(profile, selector, profileCase.value, switchDraft.equal, dialect, position)
		} else {
			position := s.plan.positionFor(index)
			s.candidate.GrammarProfileCase(profile, selector, profileCase.value, switchDraft.equal, dialect, position)
		}
	}

	for index := range len(s.plan.records) {
		record := s.plan.records[index]
		if record.kind != declarationRecordArgumentFormSelection {
			continue
		}
		selection := s.plan.draft.argumentFormSelections.entries[record.familyIndex].value
		if !selection.valid || selection.destination == nil {
			panic("cli: validated argument-form selection is invalid")
		}
		formIndex, indexed := s.plan.indexes.argumentForms[selection.form]
		if !indexed {
			panic("cli: validated argument-form selection has no form record")
		}
		form := s.mustSlot(formIndex).argumentForm
		if !form.id.present() {
			panic("cli: accepted argument form identity is unavailable")
		}
		destination := s.mustDestinationRef(selection.destination)
		definition, ok := s.candidate.definition(destination)
		if !ok {
			panic("cli: accepted static destination definition is unavailable")
		}
		if !validDeclaredContribution(definition, selection.value) {
			return errStaticDeclarationRejected
		}
		position := s.plan.positionFor(index)
		s.candidate.ArgumentFormSelection(form, destination, selection.value, position)
	}

	for index := range len(s.plan.records) {
		record := s.plan.records[index]
		if record.kind != declarationRecordArgumentTerm {
			continue
		}
		termValue, valid := s.plan.term(record)
		if !valid || !termValue.wrapperHelpSet {
			continue
		}
		if s.plan.records[termValue.wrapperHelpDestinationIndex].commandIndex != record.commandIndex {
			return errStaticDeclarationRejected
		}
		term := s.mustSlot(index).argumentTerm
		wrapperDest := s.mustDestination(termValue.wrapperHelpDestinationIndex)
		s.candidate.ArgumentTermWrapperHelp(term, wrapperDest, termValue.wrapperHelpSpellings)
	}

	s.stageExecution(rootExecution)

	if err := s.stageConditions(); err != nil {
		return err
	}

	if err := s.stageShortcuts(); err != nil {
		return err
	}
	if err := s.stageProviders(); err != nil {
		return err
	}

	if err := s.stagePolicies(); err != nil {
		return err
	}
	if err := s.stageSignals(); err != nil {
		return err
	}

	if err := s.stageHelpGroups(); err != nil {
		return err
	}

	if err := s.stageLifecycles(); err != nil {
		return err
	}

	if err := s.stageReplacements(); err != nil {
		return err
	}

	actions := s.plan.draft.actions
	actionDefinition, ok := actions.semanticDefinition()
	if !ok {
		return errStaticDeclarationRejected
	}
	s.candidate.IntrinsicActions(actionDefinition)
	if err := prepareIntrinsicActions(s.candidate, s.root, s.rootDialect, actions); err != nil {
		return err
	}

	return nil
}

var errStaticDeclarationRejected = errors.New("cli: static declarations rejected")

type spellingAcceptanceConfig struct {
	forms             []FlagValueForm
	formsSet          bool
	fixed             bool
	implicit          bool
	sensitive         bool
	hidden            bool
	shadowInherited   bool
	hasRelease        bool
	lifecycle         ReleaseLifecycle
	fixedValue        any
	implicitVal       any
	fixedSensitive    bool
	implicitSensitive bool
}

// rootCommandDialectInitial returns the authoritative base dialect for the root
// command. These values are explicit product semantics; they are not inferred
// from Go zero values, enum declaration order, tests, or private constructors.
func rootCommandDialectInitial() dialectInput {
	input := dialectInput{
		CommandMatching:      NameMatchingExact,
		CommandNormalization: NameNormalizationExact,
		FlagMatching:         NameMatchingExact,
		FlagNormalization:    NameNormalizationExact,
		FlagOrder:            FlagOrderBeforeArguments,
		ShortClustering:      ShortFlagClusteringDisabled,
		DashlessFlags:        DashlessFlagModeDisabled,
		DefaultFlagPlacement: FlagPlacementCommand,
		EndOfOptions:         []string{"--"},
		ResponseFiles:        false,
	}

	return input
}

// staticCommitPreparation is the complete prepared static commit state. Every fallible
// acceptance and proof step finishes before its destination identities publish.
type staticCommitPreparation struct {
	program                program
	callbacks              declarationCallbacks
	shellCompletion        shellCompletionCatalog
	destinationAcceptances []destinationAcceptance
}

func (a *staticCommitPreparation) publishDestinations() {
	if a == nil {
		panic("cli: nil static commit preparation")
	}
	for _, destination := range a.destinationAcceptances {
		destination.publish()
	}
}

func prepareStaticCommit(input declarationPlan, metadata applicationMetadata) (staticCommitPreparation, error) {
	source := input.draft
	rootDraft, ok := source.commands.resolve(source, source.root)
	if !ok {
		return staticCommitPreparation{}, errInvalidAuthoringTransaction
	}
	configuration := acceptCommandConfiguration(rootDraft.makeConfig)
	if configuration == nil || configuration.new == nil {
		panic("cli: accepted root command has invalid configuration")
	}
	execution := acceptCommandExecution(rootDraft.middleware, rootDraft.handler)
	rootInitial := rootCommandDialectInitial()
	if !validDialectInput(rootInitial) {
		panic("cli: root command dialect is invalid")
	}
	candidate, identities := prepareStaticCandidate()
	candidate.Application(metadata)
	root := candidate.RootCommand(0, configuration, rootDraft.requireSubcommand)
	examples := metadata.examples
	presentation := snapshotPresentation(metadata.description, examples, false)
	candidate.CommandPresentation(root, presentation, 0)
	state := &staticAcceptance{
		plan:         input,
		candidate:    candidate,
		metadata:     metadata,
		slots:        make([]declarationAcceptanceSlot, len(input.records)),
		root:         root,
		domains:      make(map[*valueDomainState]valueDomainRef),
		destinations: make(map[destinationRef]acceptanceDestinationRef, len(input.destinationRefs)),
	}
	if err := state.collectSpellings(); err != nil {
		return staticCommitPreparation{}, err
	}
	if err := state.stage(rootInitial, execution); err != nil {
		return staticCommitPreparation{}, err
	}
	compiledShell, ok := state.shellCompletion()
	if !ok {
		panic("cli: staged shell-completion identities cannot be accepted")
	}
	if !staticCallbacksValid(candidate) {
		panic("cli: static callback custody is inconsistent")
	}
	callbacks := *candidate.callbacks
	decision := acceptAcceptanceDecision(acceptanceBoundaryStatic, nil)
	model, err := acceptStaticDeclarations(candidate, identities, decision)
	if err != nil {
		return staticCommitPreparation{}, err
	}
	acceptances := state.destinationAcceptances(model)
	result := staticCommitPreparation{
		program:                model,
		callbacks:              callbacks,
		shellCompletion:        compiledShell,
		destinationAcceptances: acceptances,
	}
	return result, nil
}

func (s *staticAcceptance) destinationAcceptances(model program) []destinationAcceptance {
	if s == nil {
		panic("cli: invalid static destination publication state")
	}
	if s.plan.draft == nil {
		panic("cli: invalid static destination publication state")
	}
	if !model.Valid() {
		panic("cli: invalid static destination publication state")
	}
	pending := make([]destinationAcceptance, 0, len(s.plan.destinationRefs))
	scope := s.plan.draft.scope
	for orderIndex, ref := range s.plan.destinationRefs {
		slot := s.mustSlot(orderIndex)
		if !slot.destination.id.present() {
			panic("cli: accepted static destination identity is unavailable")
		}
		record, ok := s.plan.draft.destinations.resolve(s.plan.draft, ref)
		if !ok {
			panic("cli: accepted static destination draft cannot resolve")
		}
		id := slot.destination.id
		accepted, ok := model.Destination(id)
		if !ok || accepted.meta.id != id {
			panic("cli: accepted static destination cannot resolve")
		}
		definition, ok := accepted.Definition()
		if !ok {
			panic("cli: accepted static destination has no definition")
		}
		if record.intrinsic {
			if record.handle != nil {
				panic("cli: intrinsic destination unexpectedly has a public handle")
			}
			continue
		}
		if record.handle == nil {
			panic("cli: accepted destination has no public handle")
		}
		record.handle.snapshot = definition.Snapshot
		identity := acceptedDestinationIdentity{
			birth: accepted.birth,
			scope: scope,
			id:    id,
		}
		acceptance := prepareDestinationAcceptance(record.handle, identity)
		pending = append(pending, acceptance)
	}
	return pending
}

// acceptanceBoundary identifies the acceptance phase whose authoritative facts are in
// use. The same validators can serve static and provider-batch acceptance
// without pretending their available fact universes are identical.
type acceptanceBoundary uint8

const (
	acceptanceBoundaryInvalid acceptanceBoundary = iota
	acceptanceBoundaryStatic
	acceptanceBoundaryProviderBatch
)

// acceptanceDecision is one immutable shared-acceptance decision. It is implementation
// control state only, not a public compiler report or semantic finding model.
type acceptanceDecision struct {
	boundary   acceptanceBoundary
	rejections []rejection
}

// acceptAcceptanceDecision combines deterministic rejection groups produced by the applicable
// shared acceptance services. No group can make a rejected candidate partly
// accepted.
func acceptAcceptanceDecision(boundary acceptanceBoundary, groups ...[]rejection) acceptanceDecision {
	if boundary != acceptanceBoundaryStatic && boundary != acceptanceBoundaryProviderBatch {
		panic("accept: invalid acceptance boundary")
	}
	var rejections []rejection
	for _, group := range groups {
		rejections = append(rejections, group...)
	}
	normalizedRejections := normalizeRejections(rejections)
	decision := acceptanceDecision{
		boundary:   boundary,
		rejections: normalizedRejections,
	}
	return decision
}

func (d acceptanceDecision) Accepted() bool {
	recognizedBoundary := d.boundary == acceptanceBoundaryStatic || d.boundary == acceptanceBoundaryProviderBatch
	return recognizedBoundary && len(d.rejections) == 0
}

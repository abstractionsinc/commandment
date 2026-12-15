package cli

import (
	"cmp"
	"errors"
	"slices"
)

var errInvalidModelTopology = errors.New("application: invalid model topology")

type staticTopology struct {
	records staticRecords
	grammar grammarView

	root         CommandID
	commandOrder []CommandID

	commands          map[CommandID]int
	destinations      map[ValueID]int
	flags             map[FlagID]int
	flagSpellings     map[FlagSpellingID]int
	argumentForms     map[ArgumentFormID]int
	argumentTerms     map[ArgumentTermID]int
	commandEntries    map[CommandEntryID]int
	actionEntries     map[ActionEntryID]int
	defaults          map[CommandDefaultID]int
	providers         map[CommandProviderID]int
	rules             map[RuleID]int
	advisories        map[advisoryID]int
	domainEntries     map[ValueDomainEntryID]int
	environmentInputs map[EnvironmentInputID]int
	grammarProfiles   map[GrammarProfileID]int

	entryGrammar         map[CommandEntryID]commandEntryGrammar
	actionCommandGrammar map[ActionEntryID]actionCommandGrammar
	actionFlagGrammar    map[ActionEntryID]semanticActionFlagGrammar
	flagGrammar          map[FlagID]flagGrammar
	spellingGrammar      map[FlagSpellingID]flagSpellingGrammar
	termGrammar          map[ArgumentTermID]argumentTermGrammar

	childrenByCommand           map[CommandID][]CommandID
	destinationsByCommand       map[CommandID][]ValueID
	flagsByCommand              map[CommandID][]FlagID
	formsByCommand              map[CommandID][]ArgumentFormID
	entriesByParent             map[CommandID][]CommandEntryID
	actionEntriesByParent       map[CommandID][]ActionEntryID
	defaultsByParent            map[CommandID][]CommandDefaultID
	providersByParent           map[CommandID][]CommandProviderID
	rulesByCommand              map[CommandID][]RuleID
	advisoriesByCommand         map[CommandID][]advisoryID
	signalPoliciesByCommand     map[CommandID][]SignalPolicyID
	profilesByCommand           map[CommandID][]GrammarProfileID
	conditionPoliciesByCommand  map[CommandID][]int
	noticeSuppressionsByCommand map[CommandID][]int
	helpGroupsByCommand         map[CommandID][]int
	termsByForm                 map[ArgumentFormID][]ArgumentTermID
	spellingsByFlag             map[FlagID][]FlagSpellingID
	environmentByDestination    map[ValueID][]EnvironmentInputID
	canonicalEntries            map[CommandID]CommandEntryID
	commandPaths                map[CommandID][]string
	endpointPolicies            map[SignalEndpointID][]SignalPolicyID
}

func prepareStaticTopology(records staticRecords, grammar grammarView) (*staticTopology, error) {
	if grammar == nil {
		return nil, errInvalidModelTopology
	}
	if len(records.commands) == 0 {
		return nil, errInvalidModelTopology
	}
	topology := &staticTopology{
		records:                     records,
		grammar:                     grammar,
		commands:                    make(map[CommandID]int, len(records.commands)),
		destinations:                make(map[ValueID]int, len(records.destinations)),
		flags:                       make(map[FlagID]int, len(records.flags)),
		flagSpellings:               make(map[FlagSpellingID]int, len(records.flagSpellings)),
		argumentForms:               make(map[ArgumentFormID]int, len(records.argumentForms)),
		argumentTerms:               make(map[ArgumentTermID]int, len(records.argumentTerms)),
		commandEntries:              make(map[CommandEntryID]int, len(records.commandEntries)),
		actionEntries:               make(map[ActionEntryID]int, len(records.actionEntries)),
		defaults:                    make(map[CommandDefaultID]int, len(records.defaults)),
		providers:                   make(map[CommandProviderID]int, len(records.providers)),
		rules:                       make(map[RuleID]int, len(records.rules)),
		advisories:                  make(map[advisoryID]int, len(records.advisories)),
		domainEntries:               make(map[ValueDomainEntryID]int, len(records.domainEntries)),
		environmentInputs:           make(map[EnvironmentInputID]int, len(records.environmentInputs)),
		grammarProfiles:             make(map[GrammarProfileID]int, len(records.grammarProfiles)),
		entryGrammar:                make(map[CommandEntryID]commandEntryGrammar),
		actionCommandGrammar:        make(map[ActionEntryID]actionCommandGrammar),
		actionFlagGrammar:           make(map[ActionEntryID]semanticActionFlagGrammar),
		flagGrammar:                 make(map[FlagID]flagGrammar),
		spellingGrammar:             make(map[FlagSpellingID]flagSpellingGrammar),
		termGrammar:                 make(map[ArgumentTermID]argumentTermGrammar),
		childrenByCommand:           make(map[CommandID][]CommandID),
		destinationsByCommand:       make(map[CommandID][]ValueID),
		flagsByCommand:              make(map[CommandID][]FlagID),
		formsByCommand:              make(map[CommandID][]ArgumentFormID),
		entriesByParent:             make(map[CommandID][]CommandEntryID),
		actionEntriesByParent:       make(map[CommandID][]ActionEntryID),
		defaultsByParent:            make(map[CommandID][]CommandDefaultID),
		providersByParent:           make(map[CommandID][]CommandProviderID),
		rulesByCommand:              make(map[CommandID][]RuleID),
		advisoriesByCommand:         make(map[CommandID][]advisoryID),
		signalPoliciesByCommand:     make(map[CommandID][]SignalPolicyID),
		profilesByCommand:           make(map[CommandID][]GrammarProfileID),
		conditionPoliciesByCommand:  make(map[CommandID][]int),
		noticeSuppressionsByCommand: make(map[CommandID][]int),
		helpGroupsByCommand:         make(map[CommandID][]int),
		termsByForm:                 make(map[ArgumentFormID][]ArgumentTermID),
		spellingsByFlag:             make(map[FlagID][]FlagSpellingID),
		environmentByDestination:    make(map[ValueID][]EnvironmentInputID),
		canonicalEntries:            make(map[CommandID]CommandEntryID),
		commandPaths:                make(map[CommandID][]string, len(records.commands)),
		endpointPolicies:            make(map[SignalEndpointID][]SignalPolicyID),
	}
	if err := topology.indexAndValidate(); err != nil {
		return nil, err
	}
	return topology, nil
}

func validateAcceptedTopology(records staticRecords, grammar grammarView) error {
	_, err := prepareStaticTopology(records, grammar)
	return err
}

func putRecordIndex[I comparable](index map[I]int, id I, position int) bool {
	if _, exists := index[id]; exists {
		return false
	}
	index[id] = position
	return true
}

func (p *staticTopology) indexAndValidate() error {
	forms, err := p.indexCommandGrammar()
	if err != nil {
		return err
	}
	if err := p.indexDestinations(); err != nil {
		return err
	}
	if err := p.indexInputGrammar(forms); err != nil {
		return err
	}
	if err := p.indexBoundDeclarations(); err != nil {
		return err
	}
	if err := p.indexContextScopes(); err != nil {
		return err
	}
	return p.orderIndexes()
}

func (p *staticTopology) indexCommandGrammar() (map[ArgumentFormID]argumentFormGrammar, error) {
	var rootCount int
	for index, record := range p.records.commands {
		if !record.meta.id.present() {
			return nil, errInvalidModelTopology
		}
		if !putRecordIndex(p.commands, record.meta.id, index) {
			return nil, errInvalidModelTopology
		}
		p.commandOrder = append(p.commandOrder, record.meta.id)
		if parent, ok := record.Parent(); ok {
			p.childrenByCommand[parent] = append(p.childrenByCommand[parent], record.meta.id)
		} else {
			p.root = record.meta.id
			rootCount++
		}
	}
	if rootCount != 1 {
		return nil, errInvalidModelTopology
	}
	formGrammar := make(map[ArgumentFormID]argumentFormGrammar)
	for _, record := range p.records.commands {
		if parent, ok := record.Parent(); ok {
			if _, exists := p.commands[parent]; !exists {
				return nil, errInvalidModelTopology
			}
		}
		if _, ok := p.grammar.Dialect(record.meta.id); !ok {
			return nil, errInvalidModelTopology
		}
		for _, entry := range p.grammar.CommandEntries(record.meta.id) {
			if _, duplicate := p.entryGrammar[entry.id]; duplicate {
				return nil, errInvalidModelTopology
			}
			p.entryGrammar[entry.id] = entry
		}
		for _, entry := range p.grammar.ActionCommands(record.meta.id) {
			if _, duplicate := p.actionCommandGrammar[entry.id]; duplicate {
				return nil, errInvalidModelTopology
			}
			p.actionCommandGrammar[entry.id] = entry
		}
		for _, entry := range p.grammar.ActionFlags(record.meta.id) {
			if _, duplicate := p.actionFlagGrammar[entry.id]; duplicate {
				return nil, errInvalidModelTopology
			}
			p.actionFlagGrammar[entry.id] = entry
		}
		for _, flag := range p.grammar.Flags(record.meta.id) {
			if _, duplicate := p.flagGrammar[flag.id]; duplicate {
				return nil, errInvalidModelTopology
			}
			p.flagGrammar[flag.id] = flag
			for _, spelling := range flag.spellings {
				if _, duplicate := p.spellingGrammar[spelling.id]; duplicate {
					return nil, errInvalidModelTopology
				}
				p.spellingGrammar[spelling.id] = spelling
			}
		}
		for _, form := range p.grammar.ArgumentForms(record.meta.id) {
			if _, duplicate := formGrammar[form.id]; duplicate {
				return nil, errInvalidModelTopology
			}
			formGrammar[form.id] = form
			for _, term := range form.terms {
				if _, duplicate := p.termGrammar[term.id]; duplicate {
					return nil, errInvalidModelTopology
				}
				p.termGrammar[term.id] = term
			}
		}
	}

	return formGrammar, nil
}

func (p *staticTopology) indexDestinations() error {
	for index, record := range p.records.destinations {
		if _, ok := p.commands[record.command]; !ok {
			return errInvalidModelTopology
		}
		if !putRecordIndex(p.destinations, record.meta.id, index) {
			return errInvalidModelTopology
		}
		if _, ok := record.Definition(); !ok {
			return errInvalidModelTopology
		}
		p.destinationsByCommand[record.command] = append(p.destinationsByCommand[record.command], record.meta.id)
	}
	return nil
}

func (p *staticTopology) indexInputGrammar(formGrammar map[ArgumentFormID]argumentFormGrammar) error {
	for index, record := range p.records.actionEntries {
		if _, ok := p.commands[record.parent]; !ok {
			return errInvalidModelTopology
		}
		if !putRecordIndex(p.actionEntries, record.meta.id, index) {
			return errInvalidModelTopology
		}
		commandGrammar, hasCommandGrammar := p.actionCommandGrammar[record.meta.id]
		flagGrammar, hasFlagGrammar := p.actionFlagGrammar[record.meta.id]
		if hasCommandGrammar == hasFlagGrammar {
			return errInvalidModelTopology
		}
		if hasCommandGrammar {
			if commandGrammar.parent != record.parent || commandGrammar.position != record.meta.position {
				return errInvalidModelTopology
			}
		}
		if hasFlagGrammar {
			if flagGrammar.parent != record.parent || flagGrammar.position != record.meta.position {
				return errInvalidModelTopology
			}
		}
		p.actionEntriesByParent[record.parent] = append(p.actionEntriesByParent[record.parent], record.meta.id)
	}
	for index, record := range p.records.commandEntries {
		if _, ok := p.commands[record.parent]; !ok {
			return errInvalidModelTopology
		}
		if _, ok := p.commands[record.target]; !ok {
			return errInvalidModelTopology
		}
		if !putRecordIndex(p.commandEntries, record.meta.id, index) {
			return errInvalidModelTopology
		}
		grammar, ok := p.entryGrammar[record.meta.id]
		if !ok {
			return errInvalidModelTopology
		}
		if grammar.parent != record.parent || grammar.target != record.target || grammar.position != record.meta.position {
			return errInvalidModelTopology
		}
		if grammar.kind == CommandEntryCanonical {
			if _, duplicate := p.canonicalEntries[record.target]; duplicate {
				return errInvalidModelTopology
			}
			p.canonicalEntries[record.target] = record.meta.id
		}
		p.entriesByParent[record.parent] = append(p.entriesByParent[record.parent], record.meta.id)
	}
	for index, record := range p.records.flags {
		destination, ok := p.destination(record.destination)
		if _, commandExists := p.commands[record.command]; !commandExists {
			return errInvalidModelTopology
		}
		if !ok {
			return errInvalidModelTopology
		}
		if destination.command != record.command {
			return errInvalidModelTopology
		}
		if !putRecordIndex(p.flags, record.meta.id, index) {
			return errInvalidModelTopology
		}
		grammar, ok := p.flagGrammar[record.meta.id]
		if !ok {
			return errInvalidModelTopology
		}
		if grammar.command != record.command || grammar.destination != record.destination || grammar.position != record.meta.position {
			return errInvalidModelTopology
		}
		p.flagsByCommand[record.command] = append(p.flagsByCommand[record.command], record.meta.id)
	}
	for index, record := range p.records.flagSpellings {
		if _, ok := p.flags[record.flag]; !ok {
			return errInvalidModelTopology
		}
		if !putRecordIndex(p.flagSpellings, record.meta.id, index) {
			return errInvalidModelTopology
		}
		grammar, ok := p.spellingGrammar[record.meta.id]
		if !ok {
			return errInvalidModelTopology
		}
		if grammar.flag != record.flag || grammar.position != record.meta.position {
			return errInvalidModelTopology
		}
		p.spellingsByFlag[record.flag] = append(p.spellingsByFlag[record.flag], record.meta.id)
	}
	for index, record := range p.records.argumentTerms {
		if !putRecordIndex(p.argumentTerms, record.meta.id, index) {
			return errInvalidModelTopology
		}
		destination, hasDestination := record.Destination()
		if hasDestination {
			if _, ok := p.destinations[destination]; !ok {
				return errInvalidModelTopology
			}
		}
		grammar, ok := p.termGrammar[record.meta.id]
		grammarDestination, grammarHasDestination := grammar.Destination()
		if !ok {
			return errInvalidModelTopology
		}
		if grammar.position != record.meta.position {
			return errInvalidModelTopology
		}
		if grammarHasDestination != hasDestination {
			return errInvalidModelTopology
		}
		if hasDestination && grammarDestination != destination {
			return errInvalidModelTopology
		}
		p.termsByForm[record.form] = append(p.termsByForm[record.form], record.meta.id)
	}
	for form, terms := range p.termsByForm {
		positionOfTerms := func(id ArgumentTermID) declarationPosition {
			record, _ := p.argumentTerm(id)
			return record.meta.position
		}
		sortByDeclarationPosition(terms, positionOfTerms)
		p.termsByForm[form] = terms
	}
	for index, record := range p.records.argumentForms {
		if _, ok := p.commands[record.command]; !ok {
			return errInvalidModelTopology
		}
		if !putRecordIndex(p.argumentForms, record.meta.id, index) {
			return errInvalidModelTopology
		}
		grammar, ok := formGrammar[record.meta.id]
		if !ok {
			return errInvalidModelTopology
		}
		if grammar.command != record.command || grammar.position != record.meta.position {
			return errInvalidModelTopology
		}
		terms := p.termsByForm[record.meta.id]
		grammarTerms := grammar.Terms()
		if len(grammarTerms) != len(terms) {
			return errInvalidModelTopology
		}
		for index, term := range grammarTerms {
			if term.id != terms[index] {
				return errInvalidModelTopology
			}
		}
		p.formsByCommand[record.command] = append(p.formsByCommand[record.command], record.meta.id)
	}
	for _, record := range p.records.argumentTerms {
		form, ok := p.argumentForm(record.form)
		if !ok {
			return errInvalidModelTopology
		}
		if destination, present := record.Destination(); present {
			record, _ := p.destination(destination)
			if record.command != form.command {
				return errInvalidModelTopology
			}
		}
	}
	if len(p.flagGrammar) != len(p.records.flags) {
		return errInvalidModelTopology
	}
	if len(p.spellingGrammar) != len(p.records.flagSpellings) {
		return errInvalidModelTopology
	}
	if len(formGrammar) != len(p.records.argumentForms) {
		return errInvalidModelTopology
	}
	if len(p.termGrammar) != len(p.records.argumentTerms) {
		return errInvalidModelTopology
	}

	return nil
}

func (p *staticTopology) indexBoundDeclarations() error {
	for index, record := range p.records.defaults {
		if _, ok := p.commands[record.parent]; !ok {
			return errInvalidModelTopology
		}
		if _, ok := p.commands[record.target]; !ok {
			return errInvalidModelTopology
		}
		if !putRecordIndex(p.defaults, record.meta.id, index) {
			return errInvalidModelTopology
		}
		p.defaultsByParent[record.parent] = append(p.defaultsByParent[record.parent], record.meta.id)
	}
	for index, record := range p.records.providers {
		if _, ok := p.commands[record.parent]; !ok {
			return errInvalidModelTopology
		}
		if !record.definition.Valid() {
			return errInvalidModelTopology
		}
		if !putRecordIndex(p.providers, record.meta.id, index) {
			return errInvalidModelTopology
		}
		p.providersByParent[record.parent] = append(p.providersByParent[record.parent], record.meta.id)
	}
	for index, record := range p.records.rules {
		if _, ok := p.commands[record.command]; !ok {
			return errInvalidModelTopology
		}
		if !record.definition.Valid() {
			return errInvalidModelTopology
		}
		if !putRecordIndex(p.rules, record.meta.id, index) {
			return errInvalidModelTopology
		}
		p.rulesByCommand[record.command] = append(p.rulesByCommand[record.command], record.meta.id)
	}
	for index, record := range p.records.advisories {
		if _, ok := p.commands[record.command]; !ok {
			return errInvalidModelTopology
		}
		if !record.definition.Valid() {
			return errInvalidModelTopology
		}
		if !putRecordIndex(p.advisories, record.meta.id, index) {
			return errInvalidModelTopology
		}
		p.advisoriesByCommand[record.command] = append(p.advisoriesByCommand[record.command], record.meta.id)
	}
	signalPolicies := make(map[SignalPolicyID]int, len(p.records.signalPolicies))
	for index, record := range p.records.signalPolicies {
		if _, ok := p.commands[record.command]; !ok {
			return errInvalidModelTopology
		}
		if !putRecordIndex(signalPolicies, record.meta.id, index) {
			return errInvalidModelTopology
		}
		p.signalPoliciesByCommand[record.command] = append(p.signalPoliciesByCommand[record.command], record.meta.id)
		if definition, present := record.Definition(); present {
			_, hasCounter := record.Counter()
			if !hasCounter {
				return errInvalidModelTopology
			}
			for _, action := range definition.actions {
				if endpoint, ok := action.Endpoint(); ok {
					p.endpointPolicies[endpoint] = append(p.endpointPolicies[endpoint], record.meta.id)
				}
			}
		}
	}
	for index, record := range p.records.domainEntries {
		if !putRecordIndex(p.domainEntries, record.meta.id, index) {
			return errInvalidModelTopology
		}
	}
	for _, record := range p.records.valueDomains {
		for _, entry := range record.entries() {
			if _, ok := p.domainEntries[entry]; !ok {
				return errInvalidModelTopology
			}
		}
		for _, use := range record.uses {
			if _, ok := p.destinations[use.destination]; !ok {
				return errInvalidModelTopology
			}
		}
	}
	for index, record := range p.records.environmentInputs {
		destination, ok := p.destination(record.destination)
		if _, commandExists := p.commands[record.command]; !commandExists {
			return errInvalidModelTopology
		}
		if !ok {
			return errInvalidModelTopology
		}
		if destination.command != record.command {
			return errInvalidModelTopology
		}
		if !putRecordIndex(p.environmentInputs, record.meta.id, index) {
			return errInvalidModelTopology
		}
		p.environmentByDestination[record.destination] = append(p.environmentByDestination[record.destination], record.meta.id)
	}
	for index, record := range p.records.grammarProfiles {
		if _, ok := p.commands[record.command]; !ok {
			return errInvalidModelTopology
		}
		if !putRecordIndex(p.grammarProfiles, record.meta.id, index) {
			return errInvalidModelTopology
		}
		selector, ok := record.Selector()
		if !ok {
			return errInvalidModelTopology
		}
		destination, ok := p.destination(selector)
		if !ok {
			return errInvalidModelTopology
		}
		if destination.command != record.command {
			return errInvalidModelTopology
		}
		if destination.meta.profile.present() {
			return errInvalidModelTopology
		}
		if err := validateGrammarProfileCase(record, destination); err != nil {
			return err
		}
		if dialect, present := record.Dialect(); !present || !dialectValid(dialect) {
			return errInvalidModelTopology
		}
		p.profilesByCommand[record.command] = append(p.profilesByCommand[record.command], record.meta.id)
	}
	signalEndpoints := make(map[SignalEndpointID]int, len(p.records.signalEndpoints))
	for index, record := range p.records.signalEndpoints {
		if _, ok := p.commands[record.command]; !ok {
			return errInvalidModelTopology
		}
		if !putRecordIndex(signalEndpoints, record.meta.id, index) {
			return errInvalidModelTopology
		}
	}
	signalCounters := make(map[SignalCounterID]int, len(p.records.signalCounters))
	for index, record := range p.records.signalCounters {
		if _, ok := signalPolicies[record.policy]; !ok {
			return errInvalidModelTopology
		}
		if !putRecordIndex(signalCounters, record.meta.id, index) {
			return errInvalidModelTopology
		}
	}

	return nil
}

func validateGrammarProfileCase(record grammarProfileRecord, destination destinationRecord) error {
	if record.defaultCase {
		return nil
	}
	value, present := record.Value()
	definition, defined := destination.Definition()
	if !present {
		return errInvalidModelTopology
	}
	if !defined {
		return errInvalidModelTopology
	}
	if definition.Kind() != destinationKindScalar {
		return errInvalidModelTopology
	}
	language, present := definition.Language()
	if !present {
		return errInvalidModelTopology
	}
	if _, err := language.Format(value); err != nil {
		return errInvalidModelTopology
	}
	return nil
}

func (p *staticTopology) indexContextScopes() error {
	for _, scope := range p.records.signalPolicyScopes {
		if _, ok := p.commands[scope.command]; !ok {
			return errInvalidModelTopology
		}
		if scope.profile.present() {
			profile, ok := p.grammarProfile(scope.profile)
			if !ok {
				return errInvalidModelTopology
			}
			if profile.command != scope.command {
				return errInvalidModelTopology
			}
		}
	}
	for index, group := range p.records.helpGroups {
		if _, ok := p.commands[group.command]; !ok {
			return errInvalidModelTopology
		}
		if !group.Valid() {
			return errInvalidModelTopology
		}
		if group.profile.present() {
			profile, ok := p.grammarProfile(group.profile)
			if !ok {
				return errInvalidModelTopology
			}
			if profile.command != group.command {
				return errInvalidModelTopology
			}
		}
		switch group.Family() {
		case helpGroupFamilyUnknown:
			return errInvalidModelTopology
		case helpGroupFamilyCommand:
			for _, entry := range group.commandEntries() {
				switch entry.kind {
				case HelpCommandGroupEntryCommandEntry:
					commandEntryID := entry.CommandEntry()
					record, ok := p.commandEntry(commandEntryID)
					if !ok || record.parent != group.command {
						return errInvalidModelTopology
					}
				case HelpCommandGroupEntryCommandProvider:
					providerID := entry.Provider()
					record, ok := p.provider(providerID)
					if !ok || record.parent != group.command {
						return errInvalidModelTopology
					}
				default:
					return errInvalidModelTopology
				}
			}
		case helpGroupFamilyFlag:
			for _, flagID := range group.flags() {
				record, ok := p.flag(flagID)
				if !ok {
					return errInvalidModelTopology
				}
				if record.command != group.command {
					return errInvalidModelTopology
				}
			}
		default:
			return errInvalidModelTopology
		}
		p.helpGroupsByCommand[group.command] = append(p.helpGroupsByCommand[group.command], index)
	}
	for index, record := range p.records.conditionPolicies {
		command, ok := p.conditionTargetCommand(record.target)
		if !record.condition.Valid() {
			return errInvalidModelTopology
		}
		if !ok {
			return errInvalidModelTopology
		}
		p.conditionPoliciesByCommand[command] = append(p.conditionPoliciesByCommand[command], index)
	}
	for index, record := range p.records.noticeSuppressions {
		if _, ok := p.commands[record.command]; !ok {
			return errInvalidModelTopology
		}
		if !record.match.Valid() {
			return errInvalidModelTopology
		}
		if !record.condition.Valid() {
			return errInvalidModelTopology
		}
		p.noticeSuppressionsByCommand[record.command] = append(p.noticeSuppressionsByCommand[record.command], index)
	}

	return nil
}

func (p *staticTopology) orderIndexes() error {
	for _, ids := range p.childrenByCommand {
		p.sortCommands(ids)
	}
	for flag, ids := range p.spellingsByFlag {
		positionOfSpelling := func(id FlagSpellingID) declarationPosition {
			record, _ := p.flagSpelling(id)
			return record.meta.position
		}
		sortByDeclarationPosition(ids, positionOfSpelling)
		p.spellingsByFlag[flag] = ids
	}
	for destination, ids := range p.environmentByDestination {
		positionOfEnvironment := func(id EnvironmentInputID) declarationPosition {
			record, _ := p.environmentInput(id)
			return record.meta.position
		}
		sortByDeclarationPosition(ids, positionOfEnvironment)
		p.environmentByDestination[destination] = ids
	}
	for command, ids := range p.profilesByCommand {
		positionOfProfile := func(id GrammarProfileID) declarationPosition {
			record, _ := p.grammarProfile(id)
			return record.meta.position
		}
		sortByDeclarationPosition(ids, positionOfProfile)
		p.profilesByCommand[command] = ids
	}
	p.sortCommands(p.commandOrder)
	for _, id := range p.commandOrder {
		if _, err := p.commandPath(id); err != nil {
			return err
		}
	}
	return nil
}

func dialectValid(value dialect) bool {
	if !value.flagOrder.valid() {
		return false
	}
	if !value.shortClustering.valid() {
		return false
	}
	if !value.flagMatching.valid() {
		return false
	}
	if !value.commandMatching.valid() {
		return false
	}
	if !value.flagNormalization.valid() {
		return false
	}
	if !value.commandNormalization.valid() {
		return false
	}
	if !value.dashlessFlags.valid() {
		return false
	}
	return true
}

func (p *staticTopology) conditionTargetCommand(target conditionTarget) (CommandID, bool) {
	switch target.Kind() {
	case conditionTargetCommand:
		_, ok := p.commands[target.Command()]
		return target.Command(), ok
	case conditionTargetFlag:
		id := target.Flag()
		record, ok := p.flag(id)
		return record.command, ok
	case conditionTargetArgumentForm:
		id := target.ArgumentForm()
		record, ok := p.argumentForm(id)
		return record.command, ok
	case conditionTargetArgumentTerm:
		id := target.ArgumentTerm()
		record, ok := p.argumentTerm(id)
		if !ok {
			return 0, false
		}
		form, ok := p.argumentForm(record.form)
		return form.command, ok
	default:
		return 0, false
	}
}

func (p *staticTopology) sortCommands(ids []CommandID) {
	positionOfIDs := func(id CommandID) declarationPosition {
		record, _ := p.command(id)
		return record.meta.position
	}
	sortByDeclarationPosition(ids, positionOfIDs)
}

func sortByDeclarationPosition[T comparable](values []T, position func(T) declarationPosition) {
	positions := make(map[T]declarationPosition, len(values))
	for _, value := range values {
		positions[value] = position(value)
	}
	compareValues := func(left, right T) int {
		return cmp.Compare(positions[left], positions[right])
	}
	slices.SortStableFunc(values, compareValues)
}

func (p *staticTopology) commandPath(id CommandID) ([]string, error) {
	if path, ok := p.commandPaths[id]; ok {
		return slices.Clone(path), nil
	}
	record, ok := p.command(id)
	if !ok {
		return nil, errInvalidModelTopology
	}
	if id == p.root {
		p.commandPaths[id] = []string{}
		return []string{}, nil
	}
	entryID, ok := p.canonicalEntries[id]
	if !ok {
		return nil, errInvalidModelTopology
	}
	entry, ok := p.commandEntry(entryID)
	if !ok {
		return nil, errInvalidModelTopology
	}
	parent, present := record.Parent()
	if !present {
		return nil, errInvalidModelTopology
	}
	parentPath, err := p.commandPath(parent)
	if err != nil {
		return nil, err
	}
	grammar := p.entryGrammar[entry.meta.id]
	path := slices.Clone(parentPath)
	path = append(path, grammar.name)
	p.commandPaths[id] = slices.Clone(path)
	return path, nil
}

func (p *staticTopology) command(id CommandID) (commandRecord, bool) {
	index, ok := p.commands[id]
	if !ok {
		return commandRecord{}, false
	}
	return p.records.commands[index], true
}

func (p *staticTopology) destination(id ValueID) (destinationRecord, bool) {
	index, ok := p.destinations[id]
	if !ok {
		return destinationRecord{}, false
	}
	return p.records.destinations[index], true
}

func (p *staticTopology) flag(id FlagID) (flagRecord, bool) {
	index, ok := p.flags[id]
	if !ok {
		return flagRecord{}, false
	}
	return p.records.flags[index], true
}

func (p *staticTopology) flagSpelling(id FlagSpellingID) (flagSpellingRecord, bool) {
	index, ok := p.flagSpellings[id]
	if !ok {
		return flagSpellingRecord{}, false
	}
	return p.records.flagSpellings[index], true
}

func (p *staticTopology) argumentForm(id ArgumentFormID) (argumentFormRecord, bool) {
	index, ok := p.argumentForms[id]
	if !ok {
		return argumentFormRecord{}, false
	}
	return p.records.argumentForms[index], true
}

func (p *staticTopology) argumentTerm(id ArgumentTermID) (argumentTermRecord, bool) {
	index, ok := p.argumentTerms[id]
	if !ok {
		return argumentTermRecord{}, false
	}
	return p.records.argumentTerms[index], true
}

func (p *staticTopology) commandEntry(id CommandEntryID) (commandEntryRecord, bool) {
	index, ok := p.commandEntries[id]
	if !ok {
		return commandEntryRecord{}, false
	}
	return p.records.commandEntries[index], true
}

func (p *staticTopology) provider(id CommandProviderID) (providerRecord, bool) {
	index, ok := p.providers[id]
	if !ok {
		return providerRecord{}, false
	}
	return p.records.providers[index], true
}

func (p *staticTopology) grammarProfile(id GrammarProfileID) (grammarProfileRecord, bool) {
	index, ok := p.grammarProfiles[id]
	if !ok {
		return grammarProfileRecord{}, false
	}
	return p.records.grammarProfiles[index], true
}

func (p *staticTopology) environmentInput(id EnvironmentInputID) (environmentInputRecord, bool) {
	index, ok := p.environmentInputs[id]
	if !ok {
		return environmentInputRecord{}, false
	}
	return p.records.environmentInputs[index], true
}

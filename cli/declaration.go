package cli

import (
	"cmp"
	"errors"
	"slices"
)

var errInvalidAuthoringTransaction = errors.New("cli: invalid authoring transaction")

type declarationRecord struct {
	commandIndex          int
	profileIndex          int
	commandHelpGroupIndex int
	flagHelpGroupIndex    int

	kind        declarationRecordKind
	familyIndex int
	position    declarationPosition
}

type declarationIndex struct {
	commands               map[commandRef]int
	destinations           map[destinationRef]int
	valueDirectives        map[valueDirectiveRef]int
	flags                  map[flagRef]int
	flagSpellings          map[flagSpellingRef]int
	argumentForms          map[argumentFormDraftRef]int
	argumentTerms          map[argumentTermDraftRef]int
	grammarProfileSwitches map[grammarProfileSwitchRef]int
	grammarProfileCases    map[grammarProfileCaseRef]int
	rules                  map[ruleDraftRef]int
	advisories             map[advisoryDraftRef]int
	shortcuts              map[shortcutDraftRef]int
	helpGroups             map[helpGroupRef]int
}

type declarationPlan struct {
	draft           *declarationDraft
	records         []declarationRecord
	indexes         declarationIndex
	destinationRefs map[int]destinationRef
	finalPosition   declarationPosition
}

func (r declarationRecord) compare(right declarationRecord) int {
	if order := cmp.Compare(r.position, right.position); order != 0 {
		return order
	}
	if r.kind != right.kind {
		if r.kind == declarationRecordDestination {
			return -1
		}
		if right.kind == declarationRecordDestination {
			return 1
		}
		return cmp.Compare(r.kind, right.kind)
	}
	return cmp.Compare(r.familyIndex, right.familyIndex)
}

func (p declarationPlan) positionFor(index int) declarationPosition {
	if index < 0 {
		return 0
	}
	if index < len(p.records) {
		return p.records[index].position
	}

	position := p.finalPosition
	for current := len(p.records); current <= index; current++ {
		position++
		if position == 0 {
			panic("cli: declaration position exhausted")
		}
	}
	return position
}

func declarationRefAt[T any](draft *declarationDraft, family *declarationFamily[T], index int) draftRef[T] {
	if draft == nil {
		return draftRef[T]{}
	}
	if family == nil {
		return draftRef[T]{}
	}
	if index < 0 {
		return draftRef[T]{}
	}
	if index >= len(family.entries) {
		return draftRef[T]{}
	}
	entry := family.entries[index]
	ref := draftRef[T]{
		draft:      draft.identity,
		index:      index,
		generation: entry.generation,
	}
	return ref
}

func (d *declarationDraft) plan() (declarationPlan, declarationPosition, error) {
	var input declarationPlan
	if d == nil {
		return input, 0, errInvalidAuthoringTransaction
	}
	if d.identity == nil {
		return input, 0, errInvalidAuthoringTransaction
	}

	var records []declarationRecord

	for index, entry := range d.commands.entries {
		ref := declarationRefAt(d, &d.commands, index)
		if ref == d.root {
			continue
		}
		records = append(records, declarationRecord{
			kind:        declarationRecordCommand,
			familyIndex: index,
			position:    entry.value.position,
		})
	}
	for index, entry := range d.destinations.entries {
		records = append(records, declarationRecord{
			kind:        declarationRecordDestination,
			familyIndex: index,
			position:    entry.value.position,
		})
	}
	for index, entry := range d.valueDirectives.entries {
		records = append(records, declarationRecord{
			kind:        declarationRecordValueDirective,
			familyIndex: index,
			position:    entry.value.position,
		})
	}
	for index, entry := range d.dialectDirectives.entries {
		records = append(records, declarationRecord{
			kind:        declarationRecordDialectDirective,
			familyIndex: index,
			position:    entry.value.position,
		})
	}
	for index, entry := range d.flags.entries {
		records = append(records, declarationRecord{
			kind:        declarationRecordFlag,
			familyIndex: index,
			position:    entry.value.position,
		})
	}
	for index, entry := range d.flagSpellings.entries {
		records = append(records, declarationRecord{
			kind:        declarationRecordFlagSpelling,
			familyIndex: index,
			position:    entry.value.position,
		})
	}
	for index, entry := range d.flagSpellingDirectives.entries {
		records = append(records, declarationRecord{
			kind:        declarationRecordFlagSpellingDirective,
			familyIndex: index,
			position:    entry.value.position,
		})
	}
	for index, entry := range d.argumentForms.entries {
		records = append(records, declarationRecord{
			kind:        declarationRecordArgumentForm,
			familyIndex: index,
			position:    entry.value.position,
		})
	}
	for index, entry := range d.argumentTerms.entries {
		records = append(records, declarationRecord{
			kind:        declarationRecordArgumentTerm,
			familyIndex: index,
			position:    entry.value.position,
		})
	}
	for index, entry := range d.argumentFormSelections.entries {
		records = append(records, declarationRecord{
			kind:        declarationRecordArgumentFormSelection,
			familyIndex: index,
			position:    entry.value.position,
		})
	}
	for index, entry := range d.conditionPolicies.entries {
		records = append(records, declarationRecord{
			kind:        declarationRecordConditionPolicy,
			familyIndex: index,
			position:    entry.value.position,
		})
	}
	for index, entry := range d.lifecycleDirectives.entries {
		records = append(records, declarationRecord{
			kind:        declarationRecordLifecycleDirective,
			familyIndex: index,
			position:    entry.value.position,
		})
	}
	for index, entry := range d.grammarProfileSwitches.entries {
		records = append(records, declarationRecord{
			kind:        declarationRecordGrammarProfileSwitch,
			familyIndex: index,
			position:    entry.value.position,
		})
	}
	for index, entry := range d.grammarProfileCases.entries {
		records = append(records, declarationRecord{
			kind:        declarationRecordGrammarProfileCase,
			familyIndex: index,
			position:    entry.value.position,
		})
	}
	for index, entry := range d.rules.entries {
		records = append(records, declarationRecord{
			kind:        declarationRecordRule,
			familyIndex: index,
			position:    entry.value.position,
		})
	}
	for index, entry := range d.ruleDirectives.entries {
		records = append(records, declarationRecord{
			kind:        declarationRecordRuleDirective,
			familyIndex: index,
			position:    entry.value.position,
		})
	}
	for index, entry := range d.advisories.entries {
		records = append(records, declarationRecord{
			kind:        declarationRecordAdvisory,
			familyIndex: index,
			position:    entry.value.position,
		})
	}
	for index, entry := range d.advisoryDirectives.entries {
		records = append(records, declarationRecord{
			kind:        declarationRecordAdvisoryDirective,
			familyIndex: index,
			position:    entry.value.position,
		})
	}
	for index, entry := range d.noticeSuppressions.entries {
		records = append(records, declarationRecord{
			kind:        declarationRecordNoticeSuppression,
			familyIndex: index,
			position:    entry.value.position,
		})
	}
	for index, entry := range d.shortcuts.entries {
		records = append(records, declarationRecord{
			kind:        declarationRecordShortcut,
			familyIndex: index,
			position:    entry.value.position,
		})
	}
	for index, entry := range d.shortcutDirectives.entries {
		records = append(records, declarationRecord{
			kind:        declarationRecordShortcutDirective,
			familyIndex: index,
			position:    entry.value.position,
		})
	}
	for index, entry := range d.providers.entries {
		records = append(records, declarationRecord{
			kind:        declarationRecordProvider,
			familyIndex: index,
			position:    entry.value.position,
		})
	}
	for index, entry := range d.signalClears.entries {
		records = append(records, declarationRecord{
			kind:        declarationRecordSignalClear,
			familyIndex: index,
			position:    entry.value.position,
		})
	}
	for index, entry := range d.signalPolicies.entries {
		records = append(records, declarationRecord{
			kind:        declarationRecordSignalPolicy,
			familyIndex: index,
			position:    entry.value.position,
		})
	}
	for index, entry := range d.helpGroups.entries {
		records = append(records, declarationRecord{
			kind:        declarationRecordHelpGroup,
			familyIndex: index,
			position:    entry.value.position,
		})
	}
	for index, entry := range d.replacements.entries {
		records = append(records, declarationRecord{
			kind:        declarationRecordReplacement,
			familyIndex: index,
			position:    entry.value.position,
		})
	}
	for index, entry := range d.accesses.entries {
		records = append(records, declarationRecord{
			kind:        declarationRecordAccess,
			familyIndex: index,
			position:    entry.value.position,
		})
	}

	slices.SortFunc(records, declarationRecord.compare)
	for index, record := range records {
		if record.position == 0 {
			return input, 0, errInvalidAuthoringTransaction
		}
		if index == 0 {
			continue
		}
		previous := records[index-1]
		if previous.position > record.position {
			return input, record.position, errInvalidAuthoringTransaction
		}
		if previous.position == record.position && !validSharedDeclarationPosition(previous.kind, record.kind) {
			return input, record.position, errInvalidAuthoringTransaction
		}
	}

	indexes := declarationIndex{
		commands:               make(map[commandRef]int),
		destinations:           make(map[destinationRef]int),
		valueDirectives:        make(map[valueDirectiveRef]int),
		flags:                  make(map[flagRef]int),
		flagSpellings:          make(map[flagSpellingRef]int),
		argumentForms:          make(map[argumentFormDraftRef]int),
		argumentTerms:          make(map[argumentTermDraftRef]int),
		grammarProfileSwitches: make(map[grammarProfileSwitchRef]int),
		grammarProfileCases:    make(map[grammarProfileCaseRef]int),
		rules:                  make(map[ruleDraftRef]int),
		advisories:             make(map[advisoryDraftRef]int),
		shortcuts:              make(map[shortcutDraftRef]int),
		helpGroups:             make(map[helpGroupRef]int),
	}
	if d.root.valid() {
		indexes.commands[d.root] = -1
	}
	for order, record := range records {
		switch record.kind {
		case declarationRecordCommand:
			indexes.commands[declarationRefAt(d, &d.commands, record.familyIndex)] = order
		case declarationRecordDestination:
			indexes.destinations[declarationRefAt(d, &d.destinations, record.familyIndex)] = order
		case declarationRecordValueDirective:
			indexes.valueDirectives[declarationRefAt(d, &d.valueDirectives, record.familyIndex)] = order
		case declarationRecordFlag:
			indexes.flags[declarationRefAt(d, &d.flags, record.familyIndex)] = order
		case declarationRecordFlagSpelling:
			indexes.flagSpellings[declarationRefAt(d, &d.flagSpellings, record.familyIndex)] = order
		case declarationRecordArgumentForm:
			indexes.argumentForms[declarationRefAt(d, &d.argumentForms, record.familyIndex)] = order
		case declarationRecordArgumentTerm:
			indexes.argumentTerms[declarationRefAt(d, &d.argumentTerms, record.familyIndex)] = order
		case declarationRecordGrammarProfileSwitch:
			indexes.grammarProfileSwitches[declarationRefAt(d, &d.grammarProfileSwitches, record.familyIndex)] = order
		case declarationRecordGrammarProfileCase:
			indexes.grammarProfileCases[declarationRefAt(d, &d.grammarProfileCases, record.familyIndex)] = order
		case declarationRecordRule:
			indexes.rules[declarationRefAt(d, &d.rules, record.familyIndex)] = order
		case declarationRecordAdvisory:
			indexes.advisories[declarationRefAt(d, &d.advisories, record.familyIndex)] = order
		case declarationRecordShortcut:
			indexes.shortcuts[declarationRefAt(d, &d.shortcuts, record.familyIndex)] = order
		case declarationRecordHelpGroup:
			indexes.helpGroups[declarationRefAt(d, &d.helpGroups, record.familyIndex)] = order
		case declarationRecordInvalid:
			panic("cli: invalid declaration acceptance record")
		case declarationRecordDialectDirective,
			declarationRecordFlagSpellingDirective,
			declarationRecordArgumentFormSelection,
			declarationRecordConditionPolicy,
			declarationRecordLifecycleDirective,
			declarationRecordRuleDirective,
			declarationRecordAdvisoryDirective,
			declarationRecordNoticeSuppression,
			declarationRecordShortcutDirective,
			declarationRecordProvider,
			declarationRecordSignalClear,
			declarationRecordSignalPolicy,
			declarationRecordReplacement,
			declarationRecordAccess:
			// These families carry no cross-record reference that needs a global acceptance index.
		}
	}

	input.draft = d
	input.records = records
	input.indexes = indexes
	input.destinationRefs = make(map[int]destinationRef, len(indexes.destinations))
	input.finalPosition = d.position
	for ref, index := range indexes.destinations {
		input.destinationRefs[index] = ref
	}

	for order := range input.records {
		record, ok := d.acceptanceRecord(input.records[order], indexes)
		if !ok {
			return declarationPlan{}, input.records[order].position, errInvalidAuthoringTransaction
		}
		input.records[order] = record
	}

	if position, err := input.validate(); err != nil {
		return declarationPlan{}, position, err
	}
	return input, 0, nil
}

func validSharedDeclarationPosition(first, second declarationRecordKind) bool {
	if first != declarationRecordDestination {
		return false
	}
	return second == declarationRecordFlag || second == declarationRecordArgumentTerm
}

func (d *declarationDraft) acceptanceRecord(record declarationRecord, indexes declarationIndex) (declarationRecord, bool) {
	record.commandIndex = -1
	record.profileIndex = -1
	record.commandHelpGroupIndex = -1
	record.flagHelpGroupIndex = -1

	setContext := func(command commandRef, profile grammarProfileCaseRef, commandHelp, flagHelp helpGroupRef) bool {
		var ok bool
		record.commandIndex, ok = declarationCommandIndex(d, indexes, command)
		if !ok {
			return false
		}
		if profile.valid() {
			record.profileIndex, ok = indexes.grammarProfileCases[profile]
			if !ok {
				return false
			}
		}
		if commandHelp.valid() {
			record.commandHelpGroupIndex, ok = indexes.helpGroups[commandHelp]
			if !ok {
				return false
			}
		}
		if flagHelp.valid() {
			record.flagHelpGroupIndex, ok = indexes.helpGroups[flagHelp]
			if !ok {
				return false
			}
		}
		return true
	}

	switch record.kind {
	case declarationRecordCommand:
		command := d.commands.entries[record.familyIndex].value
		parent := command.parent
		if !parent.valid() {
			return declarationRecord{}, false
		}
		if parent.staged.valid() {
			if !setContext(parent.staged, command.profile, command.helpGroup, helpGroupRef{}) {
				return declarationRecord{}, false
			}
			break
		}
		{
			record.commandIndex = -1
			if command.profile.valid() {
				profileIndex, ok := indexes.grammarProfileCases[command.profile]
				if !ok {
					return declarationRecord{}, false
				}
				record.profileIndex = profileIndex
			}
			if command.helpGroup.valid() {
				helpIndex, ok := indexes.helpGroups[command.helpGroup]
				if !ok {
					return declarationRecord{}, false
				}
				record.commandHelpGroupIndex = helpIndex
			}
		}
	case declarationRecordFlagSpelling:
		value := d.flagSpellings.entries[record.familyIndex].value
		flag, ok := d.flags.resolve(d, value.flag)
		if !ok {
			return declarationRecord{}, false
		}
		if !setContext(flag.command, flag.profile, helpGroupRef{}, flag.helpGroup) {
			return declarationRecord{}, false
		}
	case declarationRecordGrammarProfileSwitch, declarationRecordGrammarProfileCase:
		var command commandRef
		if record.kind == declarationRecordGrammarProfileSwitch {
			command = d.grammarProfileSwitches.entries[record.familyIndex].value.command
		} else {
			command = d.grammarProfileCases.entries[record.familyIndex].value.command
		}
		if !setContext(command, grammarProfileCaseRef{}, helpGroupRef{}, helpGroupRef{}) {
			return declarationRecord{}, false
		}
	default:
		command, profile, commandHelp, flagHelp, ok := d.acceptanceContext(record)
		if !ok {
			return declarationRecord{}, false
		}
		if !setContext(command, profile, commandHelp, flagHelp) {
			return declarationRecord{}, false
		}
	}

	return record, true
}

func (d *declarationDraft) acceptanceContext(record declarationRecord) (commandRef, grammarProfileCaseRef, helpGroupRef, helpGroupRef, bool) {
	switch record.kind {
	case declarationRecordDestination:
		value := d.destinations.entries[record.familyIndex].value
		return value.command, value.profile, helpGroupRef{}, helpGroupRef{}, true
	case declarationRecordValueDirective:
		value := d.valueDirectives.entries[record.familyIndex].value
		return value.command, value.profile, helpGroupRef{}, helpGroupRef{}, true
	case declarationRecordDialectDirective:
		value := d.dialectDirectives.entries[record.familyIndex].value
		return value.command, value.profile, helpGroupRef{}, helpGroupRef{}, true
	case declarationRecordFlag:
		value := d.flags.entries[record.familyIndex].value
		return value.command, value.profile, helpGroupRef{}, value.helpGroup, true
	case declarationRecordFlagSpellingDirective:
		value := d.flagSpellingDirectives.entries[record.familyIndex].value
		return value.command, value.profile, helpGroupRef{}, helpGroupRef{}, true
	case declarationRecordArgumentForm:
		value := d.argumentForms.entries[record.familyIndex].value
		return value.command, value.profile, helpGroupRef{}, helpGroupRef{}, true
	case declarationRecordArgumentTerm:
		value := d.argumentTerms.entries[record.familyIndex].value
		return value.command, value.profile, helpGroupRef{}, helpGroupRef{}, true
	case declarationRecordArgumentFormSelection:
		value := d.argumentFormSelections.entries[record.familyIndex].value
		return value.command, value.profile, helpGroupRef{}, helpGroupRef{}, true
	case declarationRecordConditionPolicy:
		value := d.conditionPolicies.entries[record.familyIndex].value
		return value.command, value.profile, helpGroupRef{}, helpGroupRef{}, true
	case declarationRecordLifecycleDirective:
		value := d.lifecycleDirectives.entries[record.familyIndex].value
		return value.command, value.profile, helpGroupRef{}, helpGroupRef{}, true
	case declarationRecordRule:
		value := d.rules.entries[record.familyIndex].value
		return value.command, value.profile, helpGroupRef{}, helpGroupRef{}, true
	case declarationRecordRuleDirective:
		value := d.ruleDirectives.entries[record.familyIndex].value
		return value.command, value.profile, helpGroupRef{}, helpGroupRef{}, true
	case declarationRecordAdvisory:
		value := d.advisories.entries[record.familyIndex].value
		return value.command, value.profile, helpGroupRef{}, helpGroupRef{}, true
	case declarationRecordAdvisoryDirective:
		value := d.advisoryDirectives.entries[record.familyIndex].value
		return value.command, value.profile, helpGroupRef{}, helpGroupRef{}, true
	case declarationRecordNoticeSuppression:
		value := d.noticeSuppressions.entries[record.familyIndex].value
		return value.command, value.profile, helpGroupRef{}, helpGroupRef{}, true
	case declarationRecordShortcut:
		value := d.shortcuts.entries[record.familyIndex].value
		return value.command, value.profile, helpGroupRef{}, helpGroupRef{}, true
	case declarationRecordShortcutDirective:
		value := d.shortcutDirectives.entries[record.familyIndex].value
		return value.command, value.profile, helpGroupRef{}, helpGroupRef{}, true
	case declarationRecordProvider:
		value := d.providers.entries[record.familyIndex].value
		return value.command, value.profile, value.helpGroup, helpGroupRef{}, true
	case declarationRecordSignalClear:
		value := d.signalClears.entries[record.familyIndex].value
		return value.command, value.profile, helpGroupRef{}, helpGroupRef{}, true
	case declarationRecordSignalPolicy:
		value := d.signalPolicies.entries[record.familyIndex].value
		return value.command, value.profile, helpGroupRef{}, helpGroupRef{}, true
	case declarationRecordHelpGroup:
		value := d.helpGroups.entries[record.familyIndex].value
		return value.command, value.profile, helpGroupRef{}, helpGroupRef{}, true
	case declarationRecordReplacement:
		value := d.replacements.entries[record.familyIndex].value
		return value.command, value.profile, helpGroupRef{}, helpGroupRef{}, true
	case declarationRecordAccess:
		value := d.accesses.entries[record.familyIndex].value
		return value.command, value.profile, helpGroupRef{}, helpGroupRef{}, true
	default:
		return commandRef{}, grammarProfileCaseRef{}, helpGroupRef{}, helpGroupRef{}, false
	}
}

func (p declarationPlan) conditionTargetIndex(target authoringConditionTarget) (int, bool) {
	switch target := target.(type) {
	case authoringCommandConditionTarget:
		index, ok := p.indexes.commands[target.reference]
		return index, ok
	case authoringFlagConditionTarget:
		index, ok := p.indexes.flags[target.reference]
		return index, ok
	case authoringArgumentFormConditionTarget:
		index, ok := p.indexes.argumentForms[target.reference]
		return index, ok
	case authoringArgumentTermConditionTarget:
		index, ok := p.indexes.argumentTerms[target.reference]
		return index, ok
	default:
		return 0, false
	}
}

func (p declarationPlan) lifecycleTargetIndex(target authoringLifecycleTarget) (int, bool) {
	switch target := target.(type) {
	case authoringEnvironmentLifecycleTarget:
		index, ok := p.indexes.valueDirectives[target.reference]
		return index, ok
	case authoringArgumentFormLifecycleTarget:
		index, ok := p.indexes.argumentForms[target.reference]
		return index, ok
	case authoringArgumentTermLifecycleTarget:
		index, ok := p.indexes.argumentTerms[target.reference]
		return index, ok
	default:
		return 0, false
	}
}

func (p declarationPlan) validate() (declarationPosition, error) {
	draft := p.draft
	if draft == nil {
		return 0, errInvalidAuthoringTransaction
	}
	if !draft.scope.valid() {
		return 0, errInvalidAuthoringTransaction
	}
	if draft.scope.operation == nil && !draft.root.valid() {
		return 0, errInvalidAuthoringTransaction
	}
	if draft.scope.operation != nil && draft.root.valid() {
		return 0, errInvalidAuthoringTransaction
	}
	for index, record := range p.records {
		if record.commandHelpGroupIndex < -1 || record.commandHelpGroupIndex >= index {
			return record.position, errInvalidAuthoringTransaction
		}
		if record.flagHelpGroupIndex < -1 || record.flagHelpGroupIndex >= index {
			return record.position, errInvalidAuthoringTransaction
		}
		if record.commandIndex < -1 || record.commandIndex >= index {
			return record.position, errInvalidAuthoringTransaction
		}
		if record.profileIndex < -1 || record.profileIndex >= index {
			return record.position, errInvalidAuthoringTransaction
		}
		if record.commandIndex >= 0 && p.records[record.commandIndex].kind != declarationRecordCommand {
			return record.position, errInvalidAuthoringTransaction
		}
		if record.profileIndex >= 0 && p.records[record.profileIndex].kind != declarationRecordGrammarProfileCase {
			return record.position, errInvalidAuthoringTransaction
		}
		if !p.validRecord(index) {
			return record.position, errInvalidAuthoringTransaction
		}
	}
	return 0, nil
}

func (p declarationPlan) validRecord(index int) bool {
	record := p.records[index]
	draft := p.draft
	validIndex := func(value int, kind declarationRecordKind) bool {
		if value < 0 || value >= index {
			return false
		}
		return p.records[value].kind == kind
	}
	validRef := func(value int, ok bool, kind declarationRecordKind) bool {
		if !ok {
			return false
		}
		return validIndex(value, kind)
	}
	validDestination := func(identity destinationIdentity) bool {
		switch identity := identity.(type) {
		case stagedDestinationIdentity:
			position, ok := p.destination(identity.ref)
			return validRef(position, ok, declarationRecordDestination)
		case destinationBinding:
			if !identity.id.present() {
				return false
			}
			return draft.scope.includes(identity.scope)
		default:
			return false
		}
	}

	switch record.kind {
	case declarationRecordCommand:
		value := draft.commands.entries[record.familyIndex].value
		if value.name == "" {
			return false
		}
		if value.intrinsic {
			if value.makeConfig != nil {
				return false
			}
			if len(value.middleware) != 0 {
				return false
			}
			return value.handler == nil
		}
		return value.makeConfig != nil
	case declarationRecordDialectDirective, declarationRecordArgumentForm,
		declarationRecordSignalClear, declarationRecordHelpGroup:
		return true
	case declarationRecordShortcut:
		value := draft.shortcuts.entries[record.familyIndex].value
		if !value.valid {
			return false
		}
		return record.commandIndex >= 0
	case declarationRecordDestination:
		value := draft.destinations.entries[record.familyIndex].value
		if value.intrinsic {
			if !value.valid {
				return false
			}
			if value.storage != nil {
				return false
			}
			if value.binding.Valid() {
				return false
			}
			return value.handle == nil
		}
		if !value.valid {
			return false
		}
		if value.storage == nil {
			return false
		}
		if !value.binding.Valid() {
			return false
		}
		return value.handle != nil
	case declarationRecordValueDirective:
		value := draft.valueDirectives.entries[record.familyIndex].value
		if !value.valid {
			return false
		}
		return validDestination(value.destination)
	case declarationRecordAccess:
		value := draft.accesses.entries[record.familyIndex].value
		if !value.valid {
			return false
		}
		if !value.target.Valid() {
			return false
		}
		if value.source == nil {
			return true
		}
		return validDestination(value.source)
	case declarationRecordFlag:
		value := draft.flags.entries[record.familyIndex].value
		position, ok := p.indexes.destinations[value.destination]
		if !value.valid {
			return false
		}
		if !validRef(position, ok, declarationRecordDestination) {
			return false
		}
		return p.records[position].commandIndex == record.commandIndex
	case declarationRecordFlagSpelling:
		value := draft.flagSpellings.entries[record.familyIndex].value
		position, ok := p.indexes.flags[value.flag]
		if !value.valid {
			return false
		}
		return validRef(position, ok, declarationRecordFlag)
	case declarationRecordFlagSpellingDirective:
		value := draft.flagSpellingDirectives.entries[record.familyIndex].value
		position, ok := p.indexes.flagSpellings[value.spelling]
		if !value.valid {
			return false
		}
		return validRef(position, ok, declarationRecordFlagSpelling)
	case declarationRecordArgumentTerm:
		value := draft.argumentTerms.entries[record.familyIndex].value
		formPosition, formOK := p.indexes.argumentForms[value.form]
		if !value.valid {
			return false
		}
		if !validRef(formPosition, formOK, declarationRecordArgumentForm) {
			return false
		}
		if p.records[formPosition].commandIndex != record.commandIndex {
			return false
		}
		if value.kind == argumentTermLiteral {
			return true
		}
		destinationPosition, destinationOK := p.indexes.destinations[value.destination]
		if !validRef(destinationPosition, destinationOK, declarationRecordDestination) {
			return false
		}
		return p.records[destinationPosition].commandIndex == record.commandIndex
	case declarationRecordArgumentFormSelection:
		value := draft.argumentFormSelections.entries[record.familyIndex].value
		formPosition, formOK := p.indexes.argumentForms[value.form]
		if !value.valid {
			return false
		}
		if !validRef(formPosition, formOK, declarationRecordArgumentForm) {
			return false
		}
		return validDestination(value.destination)
	case declarationRecordConditionPolicy:
		value := draft.conditionPolicies.entries[record.familyIndex].value
		if !value.valid {
			return false
		}
		if value.condition.state == nil {
			return false
		}
		return value.condition.state.owner == draft.identity
	case declarationRecordGrammarProfileSwitch:
		value := draft.grammarProfileSwitches.entries[record.familyIndex].value
		if !value.valid {
			return false
		}
		return validDestination(value.selector)
	case declarationRecordGrammarProfileCase:
		value := draft.grammarProfileCases.entries[record.familyIndex].value
		position, ok := p.indexes.grammarProfileSwitches[value.switchRef]
		if !value.valid {
			return false
		}
		return validRef(position, ok, declarationRecordGrammarProfileSwitch)
	case declarationRecordLifecycleDirective:
		return draft.lifecycleDirectives.entries[record.familyIndex].value.valid
	case declarationRecordRule:
		value := draft.rules.entries[record.familyIndex].value
		if !value.valid {
			return false
		}
		for _, destination := range value.destinations {
			if !validDestination(destination) {
				return false
			}
		}
		return true
	case declarationRecordRuleDirective:
		value := draft.ruleDirectives.entries[record.familyIndex].value
		rulePosition, ruleOK := p.indexes.rules[value.rule]
		if !value.valid {
			return false
		}
		if !validRef(rulePosition, ruleOK, declarationRecordRule) {
			return false
		}
		return validDestination(value.destination)
	case declarationRecordAdvisory:
		return draft.advisories.entries[record.familyIndex].value.valid
	case declarationRecordAdvisoryDirective:
		value := draft.advisoryDirectives.entries[record.familyIndex].value
		advisoryPosition, advisoryOK := p.indexes.advisories[value.advisory]
		if !value.valid {
			return false
		}
		if !validRef(advisoryPosition, advisoryOK, declarationRecordAdvisory) {
			return false
		}
		return validDestination(value.destination)
	case declarationRecordNoticeSuppression:
		value := draft.noticeSuppressions.entries[record.familyIndex].value
		if !value.valid {
			return false
		}
		if value.condition.state == nil {
			return false
		}
		return value.condition.state.owner == draft.identity
	case declarationRecordShortcutDirective:
		value := draft.shortcutDirectives.entries[record.familyIndex].value
		shortcutPosition, shortcutOK := p.indexes.shortcuts[value.shortcut]
		if !value.valid {
			return false
		}
		if !validRef(shortcutPosition, shortcutOK, declarationRecordShortcut) {
			return false
		}
		if value.destination != nil && !validDestination(value.destination) {
			return false
		}
		if !value.replacement.valid() {
			return true
		}
		replacementPosition, replacementOK := p.indexes.shortcuts[value.replacement]
		return validRef(replacementPosition, replacementOK, declarationRecordShortcut)
	case declarationRecordProvider:
		return draft.providers.entries[record.familyIndex].value.valid
	case declarationRecordSignalPolicy:
		return validSignalPolicyDraft(draft, draft.signalPolicies.entries[record.familyIndex].value)
	case declarationRecordReplacement:
		value := draft.replacements.entries[record.familyIndex].value
		if !value.valid {
			return false
		}
		sourcePosition, sourceOK := declarationReplacementTargetIndex(value.source, p.indexes)
		targetPosition, targetOK := declarationReplacementTargetIndex(value.target, p.indexes)
		if !sourceOK {
			return false
		}
		if !targetOK {
			return false
		}
		if sourcePosition < 0 || sourcePosition >= index {
			return false
		}
		return targetPosition >= 0 && targetPosition < index
	default:
		return false
	}
}

func declarationCommandIndex(draft *declarationDraft, indexes declarationIndex, command commandRef) (int, bool) {
	if command.valid() {
		index, ok := indexes.commands[command]
		return index, ok
	}
	if draft != nil && !draft.root.valid() {
		return -1, true
	}
	return 0, false
}

func declarationReplacementTargetIndex(target authoringReplacementTarget, indexes declarationIndex) (int, bool) {
	switch target.kind {
	case authoringReplacementCommand:
		index, ok := indexes.commands[replacementDraftRef[commandDraft](target)]
		return index, ok
	case authoringReplacementFlag:
		index, ok := indexes.flags[replacementDraftRef[flagDraft](target)]
		return index, ok
	case authoringReplacementArgument, authoringReplacementArgumentLiteral:
		index, ok := indexes.argumentTerms[replacementDraftRef[argumentTermDraft](target)]
		return index, ok
	case authoringReplacementFlagSpelling:
		index, ok := indexes.flagSpellings[replacementDraftRef[flagSpellingDraft](target)]
		return index, ok
	case authoringReplacementEnvironment:
		index, ok := indexes.valueDirectives[replacementDraftRef[valueDirectiveDraft](target)]
		return index, ok
	case authoringReplacementArgumentForm:
		index, ok := indexes.argumentForms[replacementDraftRef[argumentFormDraft](target)]
		return index, ok
	default:
		return 0, false
	}
}

func (p declarationPlan) destinationInput(index int) (destinationAcceptanceInput, bool) {
	if p.draft == nil {
		return destinationAcceptanceInput{}, false
	}
	if index < 0 || index >= len(p.records) {
		return destinationAcceptanceInput{}, false
	}
	record := p.records[index]
	if record.kind != declarationRecordDestination {
		return destinationAcceptanceInput{}, false
	}
	value := p.draft.destinations.entries[record.familyIndex].value
	return value.acceptance()
}

func (p declarationPlan) destination(ref destinationRef) (int, bool) {
	index, ok := p.indexes.destinations[ref]
	return index, ok
}

func validSignalPolicyDraft(draft *declarationDraft, value signalPolicyDraft) bool {
	match, plan := value.match, value.plan
	if !value.valid {
		return false
	}
	if match == nil {
		return false
	}
	if plan == nil {
		return false
	}
	if !match.valid {
		return false
	}
	if !plan.valid {
		return false
	}
	if plan.pendingDelay {
		return false
	}
	if len(plan.actions) == 0 {
		return false
	}
	owner := match.owner
	if owner == nil {
		return false
	}
	if plan.owner != owner {
		return false
	}
	for _, clause := range match.conditions {
		if clause.condition.state == nil {
			return false
		}
		if !clause.condition.state.valid {
			return false
		}
		if clause.condition.state.owner != owner {
			return false
		}
	}
	phases := match.phases
	if len(phases) == 0 {
		phases = []SignalPhase{SignalPhaseExecution}
	}
	var hasResolution bool
	executionOnly := len(phases) == 1 && phases[0] == SignalPhaseExecution
	for _, phase := range phases {
		if phase == SignalPhaseResolution {
			hasResolution = true
		}
	}
	if hasResolution && match.hasSender {
		return false
	}
	for _, action := range plan.actions {
		if !action.valid {
			return false
		}
		if !action.kind.Valid() {
			return false
		}
		if action.signalValue != nil && !stagedDestinationOwnedBy(action.signalValue, owner) {
			return false
		}
		if action.delayValue != nil && !stagedDestinationOwnedBy(action.delayValue, owner) {
			return false
		}
		if action.delayed && action.delayValue == nil && action.delay <= 0 {
			return false
		}
		if hasResolution && action.kind != signalActionKindIgnore && action.kind != signalActionKindCancel {
			return false
		}
		if action.kind == signalActionKindEmit {
			if !validSignalEmitAction(draft, action, owner, executionOnly) {
				return false
			}
		}
	}
	return true
}

func validSignalEmitAction(draft *declarationDraft, action authoringSignalAction, owner *draftIdentity, executionOnly bool) bool {
	if draft == nil {
		return false
	}
	if !action.endpoint.valid() {
		return false
	}
	if !action.endpoint.ownedBy(owner) {
		return false
	}
	if !executionOnly {
		return false
	}
	if action.delayed {
		return false
	}
	endpoint, ok := draft.signalEndpoints.resolve(draft, action.endpoint)
	if !ok {
		return false
	}
	if !endpoint.valid {
		return false
	}
	if !endpoint.binding.Valid() {
		return false
	}
	if endpoint.adapt == nil {
		return false
	}
	return true
}

func validEmbeddedDestinationDraft(destination destinationDraft) bool {
	if !destination.valid {
		return false
	}
	if destination.storage == nil {
		return false
	}
	switch destination.kind {
	case destinationDeclarationValue, destinationDeclarationSequence, destinationDeclarationKeyed:
		return destination.languageValid
	case destinationDeclarationOpaque:
		return !destination.languageValid && destination.computation.evaluate == nil
	default:
		return false
	}
}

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

// grammarProfilesOverlap reports whether two declaration profiles can be
// simultaneously active in one grammar branch. An unspecified profile is
// common to every branch.
func grammarProfilesOverlap(left, right GrammarProfileID) bool {
	return !left.present() || !right.present() || left == right
}

// conditionTargetProfile resolves the command/profile branch that owns a
// structural condition target.
func conditionTargetProfile(target conditionTarget, commands map[CommandID]commandRecord, flags map[FlagID]flagRecord, forms map[ArgumentFormID]argumentFormRecord, terms []argumentTermRecord) (CommandID, GrammarProfileID, bool) {
	switch target.Kind() {
	case conditionTargetCommand:
		_, ok := commands[target.Command()]
		return target.Command(), GrammarProfileID(0), ok
	case conditionTargetFlag:
		record, ok := flags[target.Flag()]
		return record.command, record.meta.profile, ok
	case conditionTargetArgumentForm:
		record, ok := forms[target.ArgumentForm()]
		return record.command, record.meta.profile, ok
	case conditionTargetArgumentTerm:
		for _, term := range terms {
			if term.meta.id != target.ArgumentTerm() {
				continue
			}
			form, ok := forms[term.form]
			return form.command, form.meta.profile, ok
		}
	case conditionTargetUnknown:
	}
	return CommandID(0), GrammarProfileID(0), false
}

// commandSameOrAncestor reports whether candidate is command or one of its
// ancestors in the validated command tree.
func commandSameOrAncestor(commands map[CommandID]commandRecord, candidate, command CommandID) bool {
	for current := command; current.present(); {
		if current == candidate {
			return true
		}
		record, ok := commands[current]
		if !ok {
			return false
		}
		parent, ok := record.Parent()
		if !ok {
			return false
		}
		current = parent
	}
	return false
}

func (c *declarationCandidate) validate(decision acceptanceDecision) (grammarModel, error) {
	return c.validateWithDeferredNamespace(decision, CommandID(0))
}

// The provider owner namespace is shared settlement authority. An isolated
// batch validates the declaration structure before joining that namespace.
// Provider settlement checks proof invariants separately at the isolated and
// shared batch boundaries; final publication checks all proof invariants.
func (c *declarationCandidate) validateWithDeferredNamespace(decision acceptanceDecision, deferredNamespace CommandID) (grammarModel, error) {
	boundary := decision.boundary
	if boundary != acceptanceBoundaryProviderBatch {
		return grammarModel{}, errAcceptanceBoundary
	}
	rejections := append([]rejection(nil), decision.rejections...)
	rejections = append(rejections, c.preflight...)
	referenceRejections := c.validateReferences(boundary)
	rejections = append(rejections, referenceRejections...)
	if len(rejections) == 0 && !deferredNamespace.present() {
		proofRejections := c.validateProofInvariants()
		rejections = append(rejections, proofRejections...)
	}
	if len(rejections) != 0 {
		combined := acceptAcceptanceDecision(acceptanceBoundaryProviderBatch, rejections)
		failure := rejectionError{
			rejections: combined.rejections,
		}
		return grammarModel{}, failure
	}
	grammar, hasGrammar, grammarRejections := c.buildGrammarNamespace(deferredNamespace)
	if len(grammarRejections) != 0 {
		combined := acceptAcceptanceDecision(acceptanceBoundaryProviderBatch, grammarRejections)
		failure := rejectionError{
			rejections: combined.rejections,
		}
		return grammarModel{}, failure
	}
	if !hasGrammar {
		failure := rejectionError{
			rejections: []rejection{{
				Kind: rejectionStructuralInvalidity,
			}},
		}
		return grammarModel{}, failure
	}
	return grammar, nil
}

type referenceValidationIndex struct {
	roots          int
	commands       map[CommandID]commandRecord
	destinations   map[ValueID]destinationRecord
	flags          map[FlagID]flagRecord
	forms          map[ArgumentFormID]argumentFormRecord
	entryGrammar   map[CommandEntryID]commandEntryGrammar
	commandEntries map[CommandEntryID]commandEntryRecord
	profiles       map[GrammarProfileID]grammarProfileRecord
	policies       map[SignalPolicyID]signalPolicyRecord
	endpoints      map[SignalEndpointID]signalEndpointRecord
	counters       map[SignalCounterID]signalCounterRecord
}

// destinationInScope admits an existing destination of the declaring command
// or an ancestor. Independent strict-ancestor relationships use their own proof.
func (i referenceValidationIndex) destinationInScope(owner CommandID, id ValueID) bool {
	destination, ok := i.destinations[id]
	if !ok {
		return false
	}
	return commandSameOrAncestor(i.commands, destination.command, owner)
}

func (c *declarationCandidate) validateReferences(boundary acceptanceBoundary) []rejection {
	index := referenceValidationIndex{
		commands:       make(map[CommandID]commandRecord, len(c.input.Commands)),
		destinations:   make(map[ValueID]destinationRecord, len(c.input.Destinations)),
		flags:          make(map[FlagID]flagRecord, len(c.input.Flags)),
		forms:          make(map[ArgumentFormID]argumentFormRecord, len(c.input.ArgumentForms)),
		entryGrammar:   make(map[CommandEntryID]commandEntryGrammar),
		commandEntries: make(map[CommandEntryID]commandEntryRecord, len(c.input.CommandEntries)),
		profiles:       make(map[GrammarProfileID]grammarProfileRecord, len(c.input.GrammarProfiles)),
		policies:       make(map[SignalPolicyID]signalPolicyRecord, len(c.input.SignalPolicies)),
		endpoints:      make(map[SignalEndpointID]signalEndpointRecord, len(c.input.SignalEndpoints)),
		counters:       make(map[SignalCounterID]signalCounterRecord, len(c.input.SignalCounters)),
	}
	for _, record := range c.input.Commands {
		index.commands[record.meta.id] = record
		if _, hasParent := record.Parent(); !hasParent {
			index.roots++
		}
	}
	for _, record := range c.input.Destinations {
		index.destinations[record.meta.id] = record
	}
	for _, record := range c.input.Flags {
		index.flags[record.meta.id] = record
	}
	for _, record := range c.input.ArgumentForms {
		index.forms[record.meta.id] = record
	}
	if c.grammar != nil {
		for _, entry := range c.grammar.entries {
			index.entryGrammar[entry.id] = entry
		}
	}
	for _, record := range c.input.CommandEntries {
		index.commandEntries[record.meta.id] = record
	}
	for _, record := range c.input.GrammarProfiles {
		index.profiles[record.meta.id] = record
	}
	for _, record := range c.input.SignalPolicies {
		index.policies[record.meta.id] = record
	}
	for _, record := range c.input.SignalEndpoints {
		index.endpoints[record.meta.id] = record
	}
	for _, record := range c.input.SignalCounters {
		index.counters[record.meta.id] = record
	}

	var rejections []rejection
	rejections = c.validateStructuralReferences(index, rejections)
	rejections = c.validateRelationships(index, rejections)
	rejections = c.validatePolicyReferences(index, rejections)
	rejections = c.validateSignalReferences(index, rejections)
	return c.validateValueAndProfileReferences(index, rejections, boundary)
}

func (c *declarationCandidate) validateStructuralReferences(index referenceValidationIndex, rejections []rejection) []rejection {
	commands := index.commands
	destinations := index.destinations
	flags := index.flags
	forms := index.forms
	if index.roots != 1 {
		rejections = append(rejections, rejection{
			Kind:  rejectionStructuralInvalidity,
			Order: 0,
		})
	}
	for _, record := range c.input.Commands {
		if parent, ok := record.Parent(); ok {
			if _, exists := commands[parent]; !exists {
				structuralRejection := semanticRejection(record.meta.position)
				rejections = append(rejections, structuralRejection)
			}
		}
	}

	for _, record := range c.input.Destinations {
		if _, exists := commands[record.command]; !exists {
			structuralRejection := semanticRejection(record.meta.position)
			rejections = append(rejections, structuralRejection)
		}
	}
	for _, record := range c.input.Commands {
		access := record.access
		if !access.Valid() {
			structuralRejection := semanticRejection(record.meta.position)
			rejections = append(rejections, structuralRejection)
		}
		for binding := range access.bindings() {
			for _, destination := range c.input.Destinations {
				if destination.command == record.meta.id {
					if destinationBinding, ok := destination.Binding(); ok && binding.overlaps(destinationBinding) {
						structuralRejection := semanticRejection(record.meta.position)
						rejections = append(rejections, structuralRejection)
					}
				}
			}
		}
		for _, relationships := range [][]executionAccessValue{access.values, access.optionalValues} {
			for _, relationship := range relationships {
				source, ok := destinations[relationship.source]
				if !ok || source.command == record.meta.id || !commandSameOrAncestor(commands, source.command, record.meta.id) {
					structuralRejection := semanticRejection(record.meta.position)
					rejections = append(rejections, structuralRejection)
				}
			}
		}
		for _, relationship := range access.valueStates {
			if !index.destinationInScope(record.meta.id, relationship.source) {
				structuralRejection := semanticRejection(record.meta.position)
				rejections = append(rejections, structuralRejection)
			}
		}
	}
	destinationProducerRejections := c.validateDestinationProducers(commands, destinations, c.input.Destinations)
	rejections = append(rejections, destinationProducerRejections...)
	for _, record := range c.input.Flags {
		destination, destinationOK := destinations[record.destination]
		_, commandOK := commands[record.command]
		if !destinationOK || !commandOK || destination.command != record.command {
			structuralRejection := semanticRejection(record.meta.position)
			rejections = append(rejections, structuralRejection)
		}
		if completion, present := record.Completion(); present {
			for _, dependency := range completion.dependencies {
				if !index.destinationInScope(record.command, dependency.destination) {
					structuralRejection := semanticRejection(record.meta.position)
					rejections = append(rejections, structuralRejection)
				}
			}
		}
	}
	for _, record := range c.input.FlagSpellings {
		if _, exists := flags[record.flag]; !exists {
			structuralRejection := semanticRejection(record.meta.position)
			rejections = append(rejections, structuralRejection)
		}
	}

	for _, record := range c.input.ArgumentForms {
		if _, exists := commands[record.command]; !exists {
			structuralRejection := semanticRejection(record.meta.position)
			rejections = append(rejections, structuralRejection)
		}
	}
	for _, record := range c.input.ArgumentTerms {
		form, formOK := forms[record.form]
		if !formOK {
			structuralRejection := semanticRejection(record.meta.position)
			rejections = append(rejections, structuralRejection)
			continue
		}
		if ValueID, hasDestination := record.Destination(); hasDestination {
			destination, destinationOK := destinations[ValueID]
			if !destinationOK || destination.command != form.command {
				structuralRejection := semanticRejection(record.meta.position)
				rejections = append(rejections, structuralRejection)
			}
		}
		if completion, present := record.Completion(); present {
			for _, dependency := range completion.dependencies {
				if !index.destinationInScope(form.command, dependency.destination) {
					structuralRejection := semanticRejection(record.meta.position)
					rejections = append(rejections, structuralRejection)
				}
			}
		}
	}

	return rejections
}

// validShortcutDefaultRelationships is shared by declaration acceptance and
// provider settlement after the canonical target is known. A default may
// refer only to a destination in the target's ancestor scope.
func validShortcutDefaultRelationships(definition *shortcutDefinition, target CommandID, commands map[CommandID]commandRecord, destinations map[ValueID]destinationRecord) bool {
	seenDestinations := make(map[ValueID]struct{})
	seenSpellings := make(map[string]struct{})
	for _, value := range definition.defaults {
		switch payload := value.payload.(type) {
		case shortcutDestinationDefault:
			destination, ok := destinations[payload.destination]
			if !ok {
				return false
			}
			if !commandSameOrAncestor(commands, destination.command, target) {
				return false
			}
			if _, duplicate := seenDestinations[payload.destination]; duplicate {
				return false
			}
			seenDestinations[payload.destination] = struct{}{}
		case shortcutFlagDefault:
			if payload.spelling == "" {
				return false
			}
			if len(payload.values) == 0 {
				return false
			}
			if _, duplicate := seenSpellings[payload.spelling]; duplicate {
				return false
			}
			seenSpellings[payload.spelling] = struct{}{}
		default:
			return false
		}
	}
	return true
}

func (c *declarationCandidate) validateRelationships(index referenceValidationIndex, rejections []rejection) []rejection {
	commands := index.commands
	destinations := index.destinations
	flags := index.flags
	forms := index.forms
	entryGrammar := index.entryGrammar
	commandEntries := index.commandEntries
	for _, record := range c.input.CommandEntries {
		if _, ok := commands[record.parent]; !ok {
			recordRejection := semanticRejection(record.meta.position)
			rejections = append(rejections, recordRejection)
		}
		if _, ok := commands[record.target]; !ok {
			recordRejection := semanticRejection(record.meta.position)
			rejections = append(rejections, recordRejection)
		}
		hasShortcut := record.shortcut != nil
		grammarEntry, hasGrammarEntry := entryGrammar[record.meta.id]
		switch {
		case hasShortcut:
			if !hasGrammarEntry || grammarEntry.kind != CommandEntryShortcut ||
				grammarEntry.parent != record.parent ||
				grammarEntry.target != record.target {
				recordRejection := semanticRejection(record.meta.position)
				rejections = append(rejections, recordRejection)
			}
			if !validShortcutDefaultRelationships(record.shortcut, record.target, commands, destinations) {
				recordRejection := semanticRejection(record.meta.position)
				rejections = append(rejections, recordRejection)
			}
		case hasGrammarEntry && grammarEntry.kind == CommandEntryShortcut:
			recordRejection := semanticRejection(record.meta.position)
			rejections = append(rejections, recordRejection)
		}
	}
	for _, record := range c.input.CommandEntries {
		replacement, hasReplacement := record.Replacement()
		if !hasReplacement {
			continue
		}
		target, ok := commandEntries[replacement]
		grammarEntry, grammarOK := entryGrammar[record.meta.id]
		targetGrammar, targetGrammarOK := entryGrammar[replacement]
		if !ok || replacement == record.meta.id || !grammarOK || !targetGrammarOK ||
			grammarEntry.kind != CommandEntryShortcut ||
			targetGrammar.kind != CommandEntryShortcut ||
			target.parent != record.parent {
			recordRejection := semanticRejection(record.meta.position)
			rejections = append(rejections, recordRejection)
		}
	}
	for _, start := range c.input.CommandEntries {
		seen := make(map[CommandEntryID]struct{})
		current := start
		for {
			replacement, ok := current.Replacement()
			if !ok {
				break
			}
			if _, duplicate := seen[current.meta.id]; duplicate {
				startRejection := semanticRejection(start.meta.position)
				rejections = append(rejections, startRejection)
				break
			}
			seen[current.meta.id] = struct{}{}
			next, exists := commandEntries[replacement]
			if !exists {
				break
			}
			current = next
		}
	}
	for _, record := range c.input.ActionEntries {
		if _, ok := commands[record.parent]; !ok {
			recordRejection := semanticRejection(record.meta.position)
			rejections = append(rejections, recordRejection)
		}
	}
	for _, record := range c.input.Defaults {
		parent, parentOK := commands[record.parent]
		target, targetOK := commands[record.target]
		if !parentOK || !targetOK {
			recordRejection := semanticRejection(record.meta.position)
			rejections = append(rejections, recordRejection)
			continue
		}
		targetParent, immediateChild := target.Parent()
		if !immediateChild || targetParent != parent.meta.id {
			recordRejection := semanticRejection(record.meta.position)
			rejections = append(rejections, recordRejection)
		}
		if condition, conditional := record.Condition(); conditional {
			for _, dependency := range condition.Dependencies() {
				destination, ok := destinations[dependency]
				if !ok || !commandSameOrAncestor(commands, destination.command, parent.meta.id) {
					recordRejection := semanticRejection(record.meta.position)
					rejections = append(rejections, recordRejection)
				}
			}
		}
	}

	// Generic exact-declaration replacement relationships are validated as one
	// bounded graph after every referenced declaration family exists. Domain,
	// action-entry, and shortcut replacement keep their family-specific records.
	if len(c.input.Replacements) == 0 {
		return rejections
	}
	spellingByID := make(map[FlagSpellingID]flagSpellingRecord, len(c.input.FlagSpellings))
	for _, record := range c.input.FlagSpellings {
		spellingByID[record.meta.id] = record
	}
	termByID := make(map[ArgumentTermID]argumentTermRecord, len(c.input.ArgumentTerms))
	for _, record := range c.input.ArgumentTerms {
		termByID[record.meta.id] = record
	}
	environmentByID := make(map[EnvironmentInputID]environmentInputRecord, len(c.input.EnvironmentInputs))
	for _, record := range c.input.EnvironmentInputs {
		environmentByID[record.meta.id] = record
	}

	entryKind := func(id CommandEntryID) CommandEntryKind {
		if grammar, ok := entryGrammar[id]; ok {
			return grammar.kind
		}
		return CommandEntryUnknown
	}
	termKind := func(id ArgumentTermID) ArgumentTermKind {
		record, ok := termByID[id]
		if !ok || c.grammar == nil {
			return ArgumentTermUnknown
		}
		for _, grammar := range c.grammar.terms[record.form] {
			if grammar.id == id {
				return grammar.Kind()
			}
		}
		return ArgumentTermUnknown
	}
	subject := func(id declarationReplacementIdentity) (replacementSubject, bool) {
		switch id.Kind() {
		case declarationReplacementKindCommandEntry:
			record, ok := commandEntries[id.CommandEntry()]
			if !ok || entryKind(record.meta.id) != CommandEntryCanonical {
				return replacementSubject{}, false
			}
			value := replacementSubject{
				identity:  id,
				command:   record.parent,
				profile:   record.meta.profile,
				lifecycle: record.lifecycle,
			}
			return value, true
		case declarationReplacementKindFlag:
			record, ok := flags[id.Flag()]
			if !ok {
				return replacementSubject{}, false
			}
			value := replacementSubject{
				identity:  id,
				command:   record.command,
				profile:   record.meta.profile,
				lifecycle: record.lifecycle,
			}
			return value, true
		case declarationReplacementKindFlagSpelling:
			record, ok := spellingByID[id.FlagSpelling()]
			if !ok {
				return replacementSubject{}, false
			}
			flag, ok := flags[record.flag]
			if !ok {
				return replacementSubject{}, false
			}
			result := replacementSubject{
				identity:  id,
				command:   flag.command,
				flag:      record.flag,
				profile:   flag.meta.profile,
				lifecycle: record.lifecycle,
			}
			return result, true
		case declarationReplacementKindArgumentForm:
			record, ok := forms[id.ArgumentForm()]
			if !ok {
				return replacementSubject{}, false
			}
			value := replacementSubject{
				identity:  id,
				command:   record.command,
				profile:   record.meta.profile,
				lifecycle: record.lifecycle,
			}
			return value, true
		case declarationReplacementKindArgumentTerm:
			record, ok := termByID[id.ArgumentTerm()]
			if !ok {
				return replacementSubject{}, false
			}
			form, ok := forms[record.form]
			if !ok {
				return replacementSubject{}, false
			}
			recordTermKind := termKind(record.meta.id)
			result := replacementSubject{
				identity:  id,
				command:   form.command,
				termKind:  recordTermKind,
				profile:   form.meta.profile,
				lifecycle: record.lifecycle,
			}
			return result, true
		case declarationReplacementKindEnvironmentInput:
			record, ok := environmentByID[id.EnvironmentInput()]
			if !ok {
				return replacementSubject{}, false
			}
			value := replacementSubject{
				identity:  id,
				command:   record.command,
				profile:   record.meta.profile,
				lifecycle: record.lifecycle,
			}
			return value, true
		default:
			return replacementSubject{}, false
		}
	}
	seenSource := make(map[declarationReplacementIdentity]struct{})
	edges := make(map[declarationReplacementIdentity]declarationReplacementIdentity)
	scheme := c.application.release
	for _, relation := range c.input.Replacements {
		source, sourceOK := subject(relation.source)
		target, targetOK := subject(relation.target)
		valid := sourceOK && targetOK && source.identity != target.identity &&
			validReplacementProfile(source.profile, target.profile) &&
			validReplacementLifecycle(scheme, source.lifecycle, target.lifecycle)
		if _, duplicate := seenSource[relation.source]; duplicate {
			valid = false
		}
		seenSource[relation.source] = struct{}{}
		if valid {
			switch source.identity.Kind() {
			case declarationReplacementKindCommandEntry:
				valid = target.identity.Kind() == declarationReplacementKindCommandEntry &&
					source.command == target.command
			case declarationReplacementKindFlag:
				if source.command == target.command {
					targetKind := target.identity.Kind()
					switch targetKind {
					case declarationReplacementKindFlag:
						valid = true
					case declarationReplacementKindArgumentTerm:
						targetTermID := target.identity.ArgumentTerm()
						valid = termKind(targetTermID) != ArgumentTermLiteral
					default:
						valid = false
					}
				} else {
					valid = false
				}
			case declarationReplacementKindFlagSpelling:
				valid = target.identity.Kind() == declarationReplacementKindFlagSpelling && source.flag.present() &&
					source.flag == target.flag
			case declarationReplacementKindArgumentTerm:
				if source.termKind == ArgumentTermLiteral {
					valid = target.identity.Kind() == declarationReplacementKindArgumentTerm &&
						target.termKind == ArgumentTermLiteral &&
						source.command == target.command
				} else {
					valid = source.termKind != ArgumentTermUnknown && source.command == target.command &&
						(target.identity.Kind() == declarationReplacementKindFlag || (target.identity.Kind() == declarationReplacementKindArgumentTerm && target.termKind != ArgumentTermLiteral && target.termKind != ArgumentTermUnknown))
				}
			case declarationReplacementKindArgumentForm:
				valid = target.identity.Kind() == declarationReplacementKindArgumentForm &&
					source.command == target.command
			case declarationReplacementKindEnvironmentInput:
				valid = target.identity.Kind() == declarationReplacementKindEnvironmentInput &&
					source.command == target.command
			default:
				valid = false
			}
		}
		if !valid {
			relationRejection := semanticRejection(relation.position)
			rejections = append(rejections, relationRejection)
			continue
		}
		edges[relation.source] = relation.target
	}
	for start := range edges {
		seen := make(map[declarationReplacementIdentity]struct{})
		for current := start; ; {
			if _, duplicate := seen[current]; duplicate {
				position := subjectPosition(start, c.input.Replacements)
				order := uint64(position)
				structuralRejection := rejection{
					Kind:  rejectionStructuralInvalidity,
					Order: order,
				}
				rejections = append(rejections, structuralRejection)
				break
			}
			seen[current] = struct{}{}
			next, ok := edges[current]
			if !ok {
				break
			}
			current = next
		}
	}
	return rejections
}

func (c *declarationCandidate) validateValueAndProfileReferences(index referenceValidationIndex, rejections []rejection, boundary acceptanceBoundary) []rejection {
	commands := index.commands
	destinations := index.destinations
	flags := index.flags
	forms := index.forms
	profiles := index.profiles
	policies := index.policies
	domainRejections := validateValueDomains(commands, destinations, flags, profiles, c.input.DomainEntries, c.input.ValueDomains)
	rejections = append(rejections, domainRejections...)
	localeRejections := c.validateLocaleSelector(destinations, flags, boundary)
	rejections = append(rejections, localeRejections...)
	environmentByDestination := make(map[ValueID][]environmentInputRecord)
	for _, record := range c.input.EnvironmentInputs {
		destination, destinationOK := destinations[record.destination]
		_, commandOK := commands[record.command]
		if !destinationOK || !commandOK || destination.command != record.command {
			structuralRejection := semanticRejection(record.meta.position)
			rejections = append(rejections, structuralRejection)
		}
		if !validEnvironmentInputSyntax(record) {
			structuralRejection := semanticRejection(record.meta.position)
			rejections = append(rejections, structuralRejection)
			continue
		}
		for _, prior := range environmentByDestination[record.destination] {
			if grammarProfilesOverlap(prior.meta.profile, record.meta.profile) && environmentSelectorsOverlap(prior, record) {
				structuralRejection := semanticRejection(record.meta.position)
				rejections = append(rejections, structuralRejection)
				break
			}
		}
		environmentByDestination[record.destination] = append(environmentByDestination[record.destination], record)
	}
	grammarProfileRejections := c.validateGrammarProfiles(commands, destinations, flags, forms)
	rejections = append(rejections, grammarProfileRejections...)
	for _, record := range c.input.SignalCounters {
		if _, ok := policies[record.policy]; !ok {
			structuralRejection := semanticRejection(record.meta.position)
			rejections = append(rejections, structuralRejection)
		}
	}
	return rejections
}

func semanticRejection(position declarationPosition) rejection {
	candidateRejection := rejection{
		Kind:  rejectionStructuralInvalidity,
		Order: uint64(position),
	}
	return candidateRejection
}

// rejectionKind is private implementation vocabulary for deterministic
// acceptance control. It is not a public DiagnosticCode family and does not
// create a generic compiler-finding semantic object.
type rejectionKind uint8

const (
	rejectionNone rejectionKind = iota
	rejectionForeignOrigin
	rejectionForeignScope
	rejectionIllegalScope
	rejectionUnavailablePhase
	rejectionDuplicateDependency
	rejectionDependencyCycle
	rejectionMissingDependencyTarget
	rejectionInvalidNormalization
	rejectionNormalizedCollision
	rejectionInvalidLifecycleInterval
	rejectionStructuralInvalidity
	rejectionProvedInvariantViolation
)

// rejection identifies one deterministic acceptance failure for an existing
// semantic subject/order coordinate supplied by the owning subsystem.
type rejection struct {
	Kind    rejectionKind
	Order   uint64
	Subject uint64
	Related uint64
	command CommandID // exact disposable lexical scope, when retained for provider attribution
}

// normalizeRejections consumes an owned rejection population.
func normalizeRejections(rejections []rejection) []rejection {
	if len(rejections) == 0 {
		return nil
	}
	compareResult := func(left, right rejection) int {
		order := cmp.Compare(left.Order, right.Order)
		kind := cmp.Compare(left.Kind, right.Kind)
		subject := cmp.Compare(left.Subject, right.Subject)
		related := cmp.Compare(left.Related, right.Related)
		command := cmp.Compare(left.command, right.command)
		return cmp.Or(order, kind, subject, related, command)
	}
	slices.SortStableFunc(rejections, compareResult)
	return rejections
}

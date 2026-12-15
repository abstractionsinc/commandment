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

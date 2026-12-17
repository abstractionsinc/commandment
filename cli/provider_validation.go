package cli

import (
	"regexp"
	"slices"
)

// batchValidation checks one planned authoring transaction. The plan and
// draft remain paired throughout declaration, callback and contribution checks.
type batchValidation struct {
	draft *providerBatchDraft
	plan  declarationPlan
}

type providerDialectContext struct {
	command int
	profile int
}

func (v *batchValidation) declarations() (declarationPosition, bool) {
	if v.draft == nil {
		return 0, false
	}
	if v.draft.localization != nil && !v.draft.localization.enabled {
		return 0, false
	}

	spellingConfigs := make(map[flagSpellingRef]spellingAcceptanceConfig)
	dialectContexts := make(map[providerDialectContext]struct{})
	profileCases := make(map[grammarProfileSwitchRef][]grammarProfileCaseDraft)

	for _, record := range v.plan.records {
		switch record.kind {
		case declarationRecordCommand:
			value := v.plan.draft.commands.entries[record.familyIndex].value
			if value.name == "" {
				return record.position, false
			}
			if value.makeConfig == nil {
				return record.position, false
			}
			if !v.validParent(record, value.parent) {
				return record.position, false
			}
			if !v.validLifecycle(value.release) {
				return record.position, false
			}
			for _, alias := range value.aliases {
				if alias.Name == "" {
					return record.position, false
				}
				if !v.validLifecycle(alias.Release) {
					return record.position, false
				}
			}

		case declarationRecordDestination:
			value := v.plan.draft.destinations.entries[record.familyIndex].value
			if value.handle == nil {
				return record.position, false
			}
			if !value.binding.Valid() {
				return record.position, false
			}
			destination, ok := value.acceptance()
			if !ok {
				return record.position, false
			}
			if _, ok := destination.forRelease(v.draft.release); !ok {
				return record.position, false
			}
			if !v.validDomainUses(record.commandIndex, value.domainUses) {
				return record.position, false
			}
			if !v.validComputation(record.commandIndex, value.computation) {
				return record.position, false
			}

		case declarationRecordValueDirective:
			value := v.plan.draft.valueDirectives.entries[record.familyIndex].value
			if !value.valid {
				return record.position, false
			}
			if !v.visible(value.destination, record.commandIndex) {
				return record.position, false
			}
			if !v.validComputation(record.commandIndex, value.computation) {
				return record.position, false
			}
			definition, local, ok := v.localDefinition(value.destination)
			if !ok {
				return record.position, false
			}
			if local && !validBatchValueDirective(value, definition) {
				return record.position, false
			}
			// Definition and producer mutations require a declaration owned by
			// this batch. References in separate environment, form and shortcut
			// records do not modify the previously accepted destination record.
			if !local {
				switch value.kind {
				case valueDirectiveDefault, valueDirectiveComputedDefault, valueDirectiveOptionalComputedDefault, valueDirectiveResolution:
					return record.position, false
				case valueDirectiveInvalid, valueDirectiveEnvironment, valueDirectiveEnvironmentPrefix:
				}
			}

		case declarationRecordDialectDirective:
			value := v.plan.draft.dialectDirectives.entries[record.familyIndex].value
			directive, ok := staticDialectDirectiveDefinition(value)
			if !ok {
				return record.position, false
			}
			context := providerDialectContext{
				command: record.commandIndex,
				profile: record.profileIndex,
			}
			initialDialect := rootCommandDialectInitial()
			_, previouslyConfigured := dialectContexts[context]
			_, configured, ok := applyDialectDirective(initialDialect, directive, previouslyConfigured)
			if !ok {
				return record.position, false
			}
			if configured {
				dialectContexts[context] = struct{}{}
			}

		case declarationRecordFlag:
			value := v.plan.draft.flags.entries[record.familyIndex].value
			if value.releaseSet && !v.validLifecycle(value.release) {
				return record.position, false
			}
			destinationIndex, ok := v.plan.destination(value.destination)
			if !ok {
				return record.position, false
			}
			if v.plan.records[destinationIndex].commandIndex != record.commandIndex {
				return record.position, false
			}
			flag, ok := v.plan.flag(record)
			if !ok {
				return record.position, false
			}
			destination, ok := v.plan.destinationInput(destinationIndex)
			if !ok {
				return record.position, false
			}
			initialDialect := rootCommandDialectInitial()
			if _, ok := prepareFlagGrammar(flag, destination, initialDialect); !ok {
				return record.position, false
			}
			if !v.validCompletion(record.commandIndex, flag.completion) {
				return record.position, false
			}

		case declarationRecordFlagSpelling:
			value := v.plan.draft.flagSpellings.entries[record.familyIndex].value
			flagIndex, ok := v.plan.indexes.flags[value.flag]
			if !ok {
				return record.position, false
			}
			if v.plan.records[flagIndex].commandIndex != record.commandIndex {
				return record.position, false
			}
			if !validBatchSpelling(value) {
				return record.position, false
			}

		case declarationRecordFlagSpellingDirective:
			value := v.plan.draft.flagSpellingDirectives.entries[record.familyIndex].value
			if value.kind == flagSpellingDirectiveRelease && !v.validLifecycle(value.lifecycle) {
				return record.position, false
			}
			directive, ok := value.acceptance()
			if !ok {
				return record.position, false
			}
			config, ok := applySpellingDirective(spellingConfigs[value.spelling], directive)
			if !ok {
				return record.position, false
			}
			spellingConfigs[value.spelling] = config

		case declarationRecordArgumentForm:
			if !v.plan.draft.argumentForms.entries[record.familyIndex].value.valid {
				return record.position, false
			}

		case declarationRecordArgumentTerm:
			value := v.plan.draft.argumentTerms.entries[record.familyIndex].value
			if value.releaseSet && !v.validLifecycle(value.release) {
				return record.position, false
			}
			term, ok := v.plan.term(record)
			if !ok {
				return record.position, false
			}
			formIndex, ok := v.plan.indexes.argumentForms[value.form]
			if !ok {
				return record.position, false
			}
			if v.plan.records[formIndex].commandIndex != record.commandIndex {
				return record.position, false
			}
			if value.destination.valid() {
				destinationIndex, ok := v.plan.destination(value.destination)
				if !ok {
					return record.position, false
				}
				if v.plan.records[destinationIndex].commandIndex != record.commandIndex {
					return record.position, false
				}
			}
			if value.wrapperHelpSet {
				if !value.delegated || !validWrapperHelpSpellings(value.wrapperHelpSpellings) {
					return record.position, false
				}
				wrapperIndex, ok := v.plan.destination(value.wrapperHelpDestination)
				if !ok || v.plan.records[wrapperIndex].commandIndex != record.commandIndex {
					return record.position, false
				}
			}
			if !v.validCompletion(record.commandIndex, term.completion) {
				return record.position, false
			}

		case declarationRecordArgumentFormSelection:
			value := v.plan.draft.argumentFormSelections.entries[record.familyIndex].value
			if !value.valid {
				return record.position, false
			}
			formIndex, ok := v.plan.indexes.argumentForms[value.form]
			if !ok {
				return record.position, false
			}
			if v.plan.records[formIndex].commandIndex != record.commandIndex {
				return record.position, false
			}
			if !v.visible(value.destination, record.commandIndex) {
				return record.position, false
			}
			definition, local, ok := v.localDefinition(value.destination)
			if !ok {
				return record.position, false
			}
			if local && !validDeclaredContribution(definition, value.value) {
				return record.position, false
			}

		case declarationRecordConditionPolicy:
			value := v.plan.draft.conditionPolicies.entries[record.familyIndex].value
			if !v.validConditionPolicy(record, value) {
				return record.position, false
			}

		case declarationRecordLifecycleDirective:
			value := v.plan.draft.lifecycleDirectives.entries[record.familyIndex].value
			if !v.validLifecycle(value.lifecycle) {
				return record.position, false
			}
			if !v.validLifecycleDirective(record, value) {
				return record.position, false
			}

		case declarationRecordGrammarProfileSwitch:
			value := v.plan.draft.grammarProfileSwitches.entries[record.familyIndex].value
			if !value.valid {
				return record.position, false
			}
			if value.equal == nil {
				return record.position, false
			}
			if !v.visible(value.selector, record.commandIndex) {
				return record.position, false
			}

		case declarationRecordGrammarProfileCase:
			value := v.plan.draft.grammarProfileCases.entries[record.familyIndex].value
			if !value.valid {
				return record.position, false
			}
			profileCases[value.switchRef] = append(profileCases[value.switchRef], value)

		case declarationRecordRule:
			value := v.plan.draft.rules.entries[record.familyIndex].value
			if !validRuleDraft(value) {
				return record.position, false
			}
			if !v.validRuleDestinations(record.commandIndex, value) {
				return record.position, false
			}
			if !v.validRuleCondition(record.commandIndex, value.activation) {
				return record.position, false
			}

		case declarationRecordRuleDirective:
			value := v.plan.draft.ruleDirectives.entries[record.familyIndex].value
			if !v.validRuleDirective(record, value) {
				return record.position, false
			}

		case declarationRecordAdvisory:
			value := v.plan.draft.advisories.entries[record.familyIndex].value
			if !validAdvisoryDraft(value) {
				return record.position, false
			}
			if !v.validCondition(record.commandIndex, value.condition.state) {
				return record.position, false
			}

		case declarationRecordAdvisoryDirective:
			value := v.plan.draft.advisoryDirectives.entries[record.familyIndex].value
			if !v.validAdvisoryDirective(record, value) {
				return record.position, false
			}

		case declarationRecordNoticeSuppression:
			value := v.plan.draft.noticeSuppressions.entries[record.familyIndex].value
			if !value.valid {
				return record.position, false
			}
			if !value.match.valid() {
				return record.position, false
			}
			if !v.validCondition(record.commandIndex, value.condition.state) {
				return record.position, false
			}

		case declarationRecordShortcut:
			value := v.plan.draft.shortcuts.entries[record.familyIndex].value
			if !validBatchShortcut(value) {
				return record.position, false
			}
			if !v.validLifecycle(value.release) {
				return record.position, false
			}

		case declarationRecordShortcutDirective:
			value := v.plan.draft.shortcutDirectives.entries[record.familyIndex].value
			if !v.validShortcutDirective(record, value) {
				return record.position, false
			}

		case declarationRecordProvider:
			value := v.plan.draft.providers.entries[record.familyIndex].value
			if !value.valid {
				return record.position, false
			}
			if !v.validDependencies(record.commandIndex, value.dependencies) {
				return record.position, false
			}

		case declarationRecordSignalClear:
			if !v.plan.draft.signalClears.entries[record.familyIndex].value.valid {
				return record.position, false
			}

		case declarationRecordSignalPolicy:
			value := v.plan.draft.signalPolicies.entries[record.familyIndex].value
			if !validSignalPolicyDraft(v.plan.draft, value) {
				return record.position, false
			}
			if !v.validSignalRelations(record.commandIndex, value) {
				return record.position, false
			}

		case declarationRecordHelpGroup:
			value := v.plan.draft.helpGroups.entries[record.familyIndex].value
			if !validBatchHelpGroup(value) {
				return record.position, false
			}

		case declarationRecordReplacement:
			value := v.plan.draft.replacements.entries[record.familyIndex].value
			if !v.validReplacement(value) {
				return record.position, false
			}

		case declarationRecordAccess:
			value := v.plan.draft.accesses.entries[record.familyIndex].value
			if !v.validAccess(record.commandIndex, value) {
				return record.position, false
			}

		case declarationRecordInvalid:
			return record.position, false
		}
	}

	for _, record := range v.plan.records {
		if record.kind != declarationRecordFlagSpelling {
			continue
		}
		spelling := v.plan.draft.flagSpellings.entries[record.familyIndex].value
		flagIndex, ok := v.plan.indexes.flags[spelling.flag]
		if !ok {
			return record.position, false
		}
		index := v.plan.records[flagIndex].familyIndex
		flag := v.plan.draft.flags.entries[index].value
		config := spellingConfigs[declarationRefAt(v.plan.draft, &v.plan.draft.flagSpellings, record.familyIndex)]
		if _, _, _, ok := prepareFlagSpellingGrammar(spelling.kind, flag.producer, config); !ok {
			return record.position, false
		}
		if !config.fixed && !config.implicit {
			continue
		}
		destinationIndex, ok := v.plan.destination(flag.destination)
		if !ok {
			return record.position, false
		}
		destination, ok := v.plan.destinationInput(destinationIndex)
		if !ok {
			return record.position, false
		}
		definition, ok := destination.forRelease(v.draft.release)
		if !ok {
			return record.position, false
		}
		if config.fixed && !validDeclaredContribution(definition, config.fixedValue) {
			return record.position, false
		}
		if config.implicit && !validDeclaredContribution(definition, config.implicitVal) {
			return record.position, false
		}
	}

	if position, ok := v.profileCases(profileCases); !ok {
		return position, false
	}
	if position, ok := v.helpGroups(); !ok {
		return position, false
	}
	if position, ok := v.shortcuts(); !ok {
		return position, false
	}
	return v.replacementGraph()
}

func (v *batchValidation) validDomain(state *valueDomainState) bool {
	if !validValueDomainState(state) {
		return false
	}
	if state.dynamic != nil {
		return true
	}

	effective := make([]bool, len(state.entries))
	for index, entry := range state.entries {
		lifecycle, err := evaluateLifecycle(v.draft.release, entry.lifecycle, "")
		if err != nil {
			return false
		}
		effective[index] = lifecycle == LifecycleStateCurrent || lifecycle == LifecycleStateDeprecated

		switch entry.kind {
		case domainDeclarationValue:
		case domainDeclarationAlias:
			if entry.target < 0 || entry.target >= index {
				return false
			}
			if !effective[entry.target] {
				return false
			}
			if state.entries[entry.target].kind != domainDeclarationValue {
				return false
			}
		default:
			return false
		}
	}

	for index, entry := range state.entries {
		if entry.replacement < 0 {
			continue
		}
		if entry.replacement >= len(state.entries) {
			return false
		}
		if entry.replacement == index {
			return false
		}
		if state.entries[entry.replacement].kind != domainDeclarationValue {
			return false
		}
	}

	return true
}

func (v *batchValidation) validLifecycle(lifecycle ReleaseLifecycle) bool {
	return validateLifecycle(v.draft.release, lifecycle) == nil
}

func (v *batchValidation) localDefinition(identity destinationIdentity) (destinationDefinition, bool, bool) {
	if v.draft == nil {
		return destinationDefinition{}, false, false
	}
	switch identity := identity.(type) {
	case stagedDestinationIdentity:
		destination, ok := v.plan.draft.destinations.resolve(v.plan.draft, identity.ref)
		if !ok {
			return destinationDefinition{}, true, false
		}
		input, ok := destination.acceptance()
		if !ok {
			return destinationDefinition{}, true, false
		}
		definition, ok := input.forRelease(v.draft.release)
		return definition, true, ok
	case destinationBinding:
		return destinationDefinition{}, false, identity.id.present() && v.draft.scope.includes(identity.scope)
	default:
		return destinationDefinition{}, false, false
	}
}

func validBatchValueDirective(value valueDirectiveDraft, definition destinationDefinition) bool {
	switch value.kind {
	case valueDirectiveEnvironment, valueDirectiveEnvironmentPrefix:
		input, ok := value.environmentInput()
		if !ok {
			return false
		}
		_, ok = prepareEnvironmentInputSyntax(input, definition)
		return ok
	case valueDirectiveResolution:
		_, ok := prepareResolutionPolicy(value.policies, definition)
		return ok
	case valueDirectiveDefault:
		return validDeclaredContribution(definition, value.value)
	case valueDirectiveComputedDefault, valueDirectiveOptionalComputedDefault:
		return true
	default:
		return false
	}
}

func (v *batchValidation) validParent(record declarationRecord, parent commandParent) bool {
	if !parent.valid() {
		return false
	}
	if parent.staged.valid() {
		index, ok := v.plan.indexes.commands[parent.staged]
		if !ok {
			return false
		}
		return index == record.commandIndex
	}
	return record.commandIndex == -1 && parent.accepted == v.draft.parent
}

func (v *batchValidation) validRuleDirective(record declarationRecord, value ruleDirectiveDraft) bool {
	if !value.valid {
		return false
	}
	if !v.visible(value.destination, record.commandIndex) {
		return false
	}
	ruleIndex, ok := v.plan.indexes.rules[value.rule]
	if !ok {
		return false
	}
	if ruleIndex < 0 || ruleIndex >= len(v.plan.records) {
		return false
	}
	rule := v.plan.records[ruleIndex]
	if rule.kind != declarationRecordRule {
		return false
	}
	if rule.commandIndex != record.commandIndex {
		return false
	}
	if rule.profileIndex != record.profileIndex {
		return false
	}
	switch value.kind {
	case ruleDirectiveSubject:
		return !value.optional
	case ruleDirectiveDependency, ruleDirectiveGroupDependency:
		return true
	default:
		return false
	}
}

func (v *batchValidation) validAdvisoryDirective(record declarationRecord, value advisoryDirectiveDraft) bool {
	if !value.valid {
		return false
	}
	if !v.visible(value.destination, record.commandIndex) {
		return false
	}
	advisoryIndex, ok := v.plan.indexes.advisories[value.advisory]
	if !ok {
		return false
	}
	if advisoryIndex < 0 || advisoryIndex >= len(v.plan.records) {
		return false
	}
	advisory := v.plan.records[advisoryIndex]
	if advisory.kind != declarationRecordAdvisory {
		return false
	}
	if advisory.commandIndex != record.commandIndex {
		return false
	}
	if advisory.profileIndex != record.profileIndex {
		return false
	}
	switch value.kind {
	case advisoryDirectiveSubject, advisoryDirectiveMessageArgument:
		return !value.optional
	case advisoryDirectiveDependency:
		return true
	default:
		return false
	}
}

func (v *batchValidation) helpGroups() (declarationPosition, bool) {
	if v.draft == nil {
		return 0, false
	}
	type key struct {
		command int
		profile int
		family  helpGroupFamily
		title   string
	}
	orders := make(map[key]HelpGroupOrder)
	for index, record := range v.plan.records {
		if record.kind == declarationRecordHelpGroup {
			value := v.plan.draft.helpGroups.entries[record.familyIndex].value
			current := key{
				command: record.commandIndex,
				profile: record.profileIndex,
				family:  value.family,
				title:   value.title,
			}
			if order, exists := orders[current]; exists && order != value.order {
				return record.position, false
			}
			orders[current] = value.order
		}
		if record.commandHelpGroupIndex >= 0 {
			if !v.validHelpMembership(index, record.commandHelpGroupIndex, helpGroupFamilyCommand) {
				return record.position, false
			}
			switch record.kind {
			case declarationRecordCommand, declarationRecordProvider:
			default:
				return record.position, false
			}
		}
		if record.flagHelpGroupIndex >= 0 {
			if !v.validHelpMembership(index, record.flagHelpGroupIndex, helpGroupFamilyFlag) {
				return record.position, false
			}
			switch record.kind {
			case declarationRecordFlag, declarationRecordFlagSpelling:
			default:
				return record.position, false
			}
		}
	}
	return 0, true
}

func (v *batchValidation) validHelpMembership(memberIndex, groupIndex int, family helpGroupFamily) bool {
	if memberIndex < 0 || memberIndex >= len(v.plan.records) {
		return false
	}
	if groupIndex < 0 || groupIndex >= memberIndex {
		return false
	}
	member := v.plan.records[memberIndex]
	groupRecord := v.plan.records[groupIndex]
	if groupRecord.kind != declarationRecordHelpGroup {
		return false
	}
	if groupRecord.commandIndex != member.commandIndex {
		return false
	}
	if groupRecord.profileIndex != member.profileIndex {
		return false
	}
	group := v.plan.draft.helpGroups.entries[groupRecord.familyIndex].value
	return group.valid && group.family == family
}

func (v *batchValidation) validConditionPolicy(record declarationRecord, value conditionPolicyDraft) bool {
	if !value.valid {
		return false
	}
	if value.effect != ConditionEffectAvailability && value.effect != ConditionEffectVisibility {
		return false
	}
	if !v.validCondition(record.commandIndex, value.condition.state) {
		return false
	}
	targetIndex, ok := v.plan.conditionTargetIndex(value.target)
	if !ok {
		return false
	}
	if targetIndex < 0 || targetIndex >= len(v.plan.records) {
		return false
	}
	target := v.plan.records[targetIndex]
	if target.profileIndex != record.profileIndex {
		return false
	}
	switch value.target.(type) {
	case authoringCommandConditionTarget:
		return target.kind == declarationRecordCommand && targetIndex == record.commandIndex
	case authoringFlagConditionTarget:
		return target.kind == declarationRecordFlag && target.commandIndex == record.commandIndex
	case authoringArgumentFormConditionTarget:
		return target.kind == declarationRecordArgumentForm && target.commandIndex == record.commandIndex
	case authoringArgumentTermConditionTarget:
		return target.kind == declarationRecordArgumentTerm && target.commandIndex == record.commandIndex
	default:
		return false
	}
}

func (v *batchValidation) validLifecycleDirective(record declarationRecord, value lifecycleDirectiveDraft) bool {
	if !value.valid {
		return false
	}
	targetIndex, ok := v.plan.lifecycleTargetIndex(value.target)
	if !ok {
		return false
	}
	if targetIndex < 0 || targetIndex >= len(v.plan.records) {
		return false
	}
	target := v.plan.records[targetIndex]
	if target.commandIndex != record.commandIndex || target.profileIndex != record.profileIndex {
		return false
	}
	switch value.target.(type) {
	case authoringEnvironmentLifecycleTarget:
		return target.kind == declarationRecordValueDirective
	case authoringArgumentFormLifecycleTarget:
		return target.kind == declarationRecordArgumentForm
	case authoringArgumentTermLifecycleTarget:
		return target.kind == declarationRecordArgumentTerm
	default:
		return false
	}
}

func validBatchShortcut(value shortcutDraft) bool {
	return value.valid && value.name != ""
}

func (v *batchValidation) validShortcutDirective(record declarationRecord, value shortcutDirectiveDraft) bool {
	if v.draft == nil {
		return false
	}
	if !value.valid {
		return false
	}
	shortcutIndex, ok := v.plan.indexes.shortcuts[value.shortcut]
	if !ok {
		return false
	}
	if shortcutIndex < 0 || shortcutIndex >= len(v.plan.records) {
		return false
	}
	shortcut := v.plan.records[shortcutIndex]
	if shortcut.kind != declarationRecordShortcut {
		return false
	}
	if shortcut.commandIndex != record.commandIndex {
		return false
	}
	if shortcut.profileIndex != record.profileIndex {
		return false
	}
	switch value.kind {
	case commandShortcutDirectiveDefault:
		if value.destination == nil {
			return false
		}
		if value.replacement.valid() {
			return false
		}
		if !v.visible(value.destination, record.commandIndex) {
			return false
		}
		if _, ok := producerSource(value.sourceOptions); !ok {
			return false
		}
		switch identity := value.destination.(type) {
		case destinationBinding:
			return identity.id.present() && v.draft.scope.includes(identity.scope)
		case stagedDestinationIdentity:
			destinationIndex, ok := v.plan.indexes.destinations[identity.ref]
			if !ok {
				return false
			}
			if destinationIndex < 0 || destinationIndex >= len(v.plan.records) {
				return false
			}
			destinationRecord := v.plan.records[destinationIndex]
			if destinationRecord.kind != declarationRecordDestination {
				return false
			}
			destination, ok := v.plan.destinationInput(destinationIndex)
			if !ok {
				return false
			}
			definition, ok := destination.prepareDefinition()
			return ok && validDeclaredContribution(definition, value.value)
		default:
			return false
		}
	case commandShortcutDirectiveReplacement:
		if value.destination != nil {
			return false
		}
		if !value.replacement.valid() {
			return false
		}
		if len(value.sourceOptions) != 0 {
			return false
		}
		replacementIndex, ok := v.plan.indexes.shortcuts[value.replacement]
		if !ok {
			return false
		}
		if replacementIndex < 0 || replacementIndex >= len(v.plan.records) {
			return false
		}
		if replacementIndex == shortcutIndex {
			return false
		}
		replacement := v.plan.records[replacementIndex]
		return replacement.kind == declarationRecordShortcut && replacement.commandIndex == record.commandIndex
	default:
		return false
	}
}

func (v *batchValidation) shortcuts() (declarationPosition, bool) {
	if v.draft == nil {
		return 0, false
	}
	defaultCount := make(map[int]int)
	replacements := make(map[int]int)
	for _, record := range v.plan.records {
		if record.kind != declarationRecordShortcutDirective {
			continue
		}
		value := v.plan.draft.shortcutDirectives.entries[record.familyIndex].value
		source, ok := v.plan.indexes.shortcuts[value.shortcut]
		if !ok {
			return record.position, false
		}
		switch value.kind {
		case commandShortcutDirectiveDefault:
			defaultCount[source]++
		case commandShortcutDirectiveReplacement:
			target, ok := v.plan.indexes.shortcuts[value.replacement]
			if !ok {
				return record.position, false
			}
			if _, duplicate := replacements[source]; duplicate {
				return record.position, false
			}
			replacements[source] = target
		default:
			return record.position, false
		}
	}
	for index, record := range v.plan.records {
		if record.kind != declarationRecordShortcut {
			continue
		}
		value := v.plan.draft.shortcuts.entries[record.familyIndex].value
		if len(value.args) == 0 && len(value.appendArgs) == 0 && defaultCount[index] == 0 {
			return record.position, false
		}
	}
	for start := range replacements {
		seen := make(map[int]struct{})
		for current := start; ; {
			if _, duplicate := seen[current]; duplicate {
				return 0, false
			}
			seen[current] = struct{}{}
			next, ok := replacements[current]
			if !ok {
				break
			}
			current = next
		}
	}
	return 0, true
}

func validBatchHelpGroup(value helpGroupDraft) bool {
	return value.valid && value.family.Valid() && value.title != "" && value.order.valid()
}

type providerReplacementSubject struct {
	key      batchReplacementTarget
	command  int
	profile  int
	flag     int
	termKind argumentTermKind
}

func (v *batchValidation) validReplacement(value replacementDraft) bool {
	if v.draft == nil {
		return false
	}
	if !value.valid {
		return false
	}
	source, sourceOK := v.replacementSubject(value.source)
	target, targetOK := v.replacementSubject(value.target)
	if !sourceOK {
		return false
	}
	if !targetOK {
		return false
	}
	if source.key == target.key {
		return false
	}
	if !replacementProfileAllowed(source.profile, target.profile) {
		return false
	}
	switch source.key.kind {
	case authoringReplacementCommand:
		return target.key.kind == authoringReplacementCommand && source.command == target.command
	case authoringReplacementFlag:
		return source.command == target.command && (target.key.kind == authoringReplacementFlag || target.key.kind == authoringReplacementArgument && target.termKind != argumentTermLiteral && target.termKind != argumentTermInvalid)
	case authoringReplacementFlagSpelling:
		return target.key.kind == authoringReplacementFlagSpelling && source.flag >= 0 && source.flag == target.flag
	case authoringReplacementArgument, authoringReplacementArgumentLiteral:
		if source.termKind == argumentTermLiteral {
			return target.key.kind == authoringReplacementArgumentLiteral && target.termKind == argumentTermLiteral && source.command == target.command
		}
		return source.termKind != argumentTermInvalid && source.command == target.command && (target.key.kind == authoringReplacementFlag || target.key.kind == authoringReplacementArgument && target.termKind != argumentTermLiteral && target.termKind != argumentTermInvalid)
	case authoringReplacementArgumentForm:
		return target.key.kind == authoringReplacementArgumentForm && source.command == target.command
	case authoringReplacementEnvironment:
		return target.key.kind == authoringReplacementEnvironment && source.command == target.command
	default:
		return false
	}
}

func (v *batchValidation) replacementSubject(target authoringReplacementTarget) (providerReplacementSubject, bool) {
	index, ok := declarationReplacementTargetIndex(target, v.plan.indexes)
	if !ok {
		return providerReplacementSubject{}, false
	}
	if index < 0 || index >= len(v.plan.records) {
		return providerReplacementSubject{}, false
	}
	record := v.plan.records[index]
	subject := providerReplacementSubject{
		key: batchReplacementTarget{
			kind:  target.kind,
			index: index,
		},
		command: record.commandIndex,
		profile: record.profileIndex,
		flag:    -1,
	}
	switch target.kind {
	case authoringReplacementCommand:
		return subject, record.kind == declarationRecordCommand
	case authoringReplacementFlag:
		return subject, record.kind == declarationRecordFlag
	case authoringReplacementFlagSpelling:
		if record.kind != declarationRecordFlagSpelling {
			return providerReplacementSubject{}, false
		}
		value := v.plan.draft.flagSpellings.entries[record.familyIndex].value
		flagIndex, ok := v.plan.indexes.flags[value.flag]
		if !ok {
			return providerReplacementSubject{}, false
		}
		subject.flag = flagIndex
		return subject, true
	case authoringReplacementArgument, authoringReplacementArgumentLiteral:
		if record.kind != declarationRecordArgumentTerm {
			return providerReplacementSubject{}, false
		}
		subject.termKind = v.plan.draft.argumentTerms.entries[record.familyIndex].value.kind
		if target.kind == authoringReplacementArgumentLiteral {
			return subject, subject.termKind == argumentTermLiteral
		}
		return subject, subject.termKind != argumentTermLiteral && subject.termKind != argumentTermInvalid
	case authoringReplacementEnvironment:
		return subject, record.kind == declarationRecordValueDirective
	case authoringReplacementArgumentForm:
		return subject, record.kind == declarationRecordArgumentForm
	default:
		return providerReplacementSubject{}, false
	}
}

func replacementProfileAllowed(source, target int) bool {
	if source < 0 {
		return target < 0
	}
	return target < 0 || source == target
}

func (v *batchValidation) replacementGraph() (declarationPosition, bool) {
	if v.draft == nil {
		return 0, false
	}
	edges := make(map[batchReplacementTarget]batchReplacementTarget)
	for _, record := range v.plan.records {
		if record.kind != declarationRecordReplacement {
			continue
		}
		value := v.plan.draft.replacements.entries[record.familyIndex].value
		source, sourceOK := v.replacementSubject(value.source)
		target, targetOK := v.replacementSubject(value.target)
		if !sourceOK {
			return record.position, false
		}
		if !targetOK {
			return record.position, false
		}
		if _, duplicate := edges[source.key]; duplicate {
			return record.position, false
		}
		edges[source.key] = target.key
	}
	for start := range edges {
		seen := make(map[batchReplacementTarget]struct{})
		for current := start; ; {
			if _, duplicate := seen[current]; duplicate {
				return 0, false
			}
			seen[current] = struct{}{}
			next, ok := edges[current]
			if !ok {
				break
			}
			current = next
		}
	}
	return 0, true
}

func validBatchSpelling(value flagSpellingDraft) bool {
	if !value.valid {
		return false
	}
	switch value.kind {
	case flagSpellingLong:
		return validLongFlagName(value.text)
	case flagSpellingShort:
		return validShortFlagText(value.text)
	case flagSpellingLiteral:
		return validLiteralFlagSpelling(value.text)
	default:
		return false
	}
}

func (v *batchValidation) profileCases(groups map[grammarProfileSwitchRef][]grammarProfileCaseDraft) (declarationPosition, bool) {
	for _, record := range v.plan.records {
		if record.kind != declarationRecordGrammarProfileSwitch {
			continue
		}
		ref := declarationRefAt(v.plan.draft, &v.plan.draft.grammarProfileSwitches, record.familyIndex)
		cases := groups[ref]
		switchValue := v.plan.draft.grammarProfileSwitches.entries[record.familyIndex].value
		if !switchValue.valid {
			return record.position, false
		}
		if switchValue.equal == nil {
			return record.position, false
		}
		var defaultSeen bool
		for index, current := range cases {
			if !current.valid {
				return record.position, false
			}
			if current.defaultCase {
				if defaultSeen {
					return record.position, false
				}
				defaultSeen = true
				continue
			}
			for prior := range index {
				if !cases[prior].defaultCase && switchValue.equal(cases[prior].value, current.value) {
					return record.position, false
				}
			}
		}
	}
	return 0, true
}

func (v *batchValidation) validComputation(commandIndex int, computation authoringValueComputation) bool {
	frozen, ok := computation.freeze(v.plan.draft)
	if !ok {
		return false
	}
	return v.validDependencies(commandIndex, frozen.dependencies)
}

func (v *batchValidation) validCompletion(commandIndex int, completion authoringCompletion) bool {
	if !completion.declared {
		return true
	}
	frozen, ok := completion.freeze(v.plan.draft)
	if !ok {
		return false
	}
	if _, ok := producerSource(frozen.options); !ok {
		return false
	}
	return v.validDependencies(commandIndex, frozen.dependencies)
}

func (v *batchValidation) validDependencies(commandIndex int, dependencies []authoringDestinationDependency) bool {
	seen := make(map[destinationIdentity]struct{}, len(dependencies))
	for _, dependency := range dependencies {
		if !v.visible(dependency.destination, commandIndex) {
			return false
		}
		if _, duplicate := seen[dependency.destination]; duplicate {
			return false
		}
		seen[dependency.destination] = struct{}{}
	}
	return true
}

func (v *batchValidation) visible(identity destinationIdentity, commandIndex int) bool {
	owner, local, valid := v.destinationOwner(identity)
	if !valid || !local {
		return valid
	}
	return v.ancestor(owner, commandIndex)
}

func (v *batchValidation) destinationOwner(identity destinationIdentity) (int, bool, bool) {
	switch identity := identity.(type) {
	case stagedDestinationIdentity:
		index, ok := v.plan.indexes.destinations[identity.ref]
		if !ok {
			return 0, true, false
		}
		if index < 0 || index >= len(v.plan.records) {
			return 0, true, false
		}
		return v.plan.records[index].commandIndex, true, true
	case destinationBinding:
		return -1, false, identity.id.present() && v.draft.scope.includes(identity.scope)
	default:
		return 0, false, false
	}
}

func (v *batchValidation) ancestor(ancestor, command int) bool {
	if ancestor == -1 {
		return true
	}
	for current := command; current >= 0; {
		if current == ancestor {
			return true
		}
		if current >= len(v.plan.records) {
			return false
		}
		if v.plan.records[current].kind != declarationRecordCommand {
			return false
		}
		current = v.plan.records[current].commandIndex
	}
	return false
}

func (v *batchValidation) validDomainUses(commandIndex int, uses []authoringDomainUse) bool {
	for _, use := range uses {
		if !v.validDomain(use.state) {
			return false
		}
		dynamic := use.state.dynamic
		if dynamic == nil {
			continue
		}
		if dynamic.evaluate == nil {
			return false
		}
		if !v.validDependencies(commandIndex, dynamic.dependencies) {
			return false
		}
		if dynamic.ownerCommand.valid() {
			owner, ok := v.plan.indexes.commands[dynamic.ownerCommand]
			if !ok {
				return false
			}
			if !v.ancestor(owner, commandIndex) {
				return false
			}
		}
	}
	return true
}

func (v *batchValidation) validCondition(commandIndex int, state *conditionState) bool {
	if state == nil {
		return true
	}
	if !state.valid {
		return false
	}
	if _, ok := prepareConditionKind(state.kind); !ok {
		return false
	}
	if state.destination != nil && !v.visible(state.destination, commandIndex) {
		return false
	}
	for _, child := range state.children {
		if !v.validCondition(commandIndex, child) {
			return false
		}
	}
	switch state.kind {
	case conditionResolved:
		return state.destination != nil && len(state.operands) == 0 && state.pattern == "" && len(state.children) == 0
	case conditionEqual, conditionNotEqual, conditionGreaterThan, conditionAtLeast, conditionLessThan, conditionAtMost:
		return state.destination != nil && len(state.operands) == 1 && state.pattern == "" && len(state.children) == 0
	case conditionIn, conditionNotIn:
		return state.destination != nil && state.pattern == "" && len(state.children) == 0
	case conditionMatches:
		if state.destination == nil {
			return false
		}
		if len(state.operands) != 0 {
			return false
		}
		if len(state.children) != 0 {
			return false
		}
		_, err := regexp.Compile(state.pattern)
		return err == nil
	case conditionAll, conditionAny:
		return state.destination == nil && len(state.operands) == 0 && state.pattern == "" && len(state.children) != 0
	case conditionNot:
		return state.destination == nil && len(state.operands) == 0 && state.pattern == "" && len(state.children) == 1
	default:
		return false
	}
}

func (v *batchValidation) validRuleCondition(commandIndex int, condition RuleCondition) bool {
	state := ruleConditionStateOf(condition)
	return v.validRuleState(commandIndex, state)
}

func (v *batchValidation) validRuleState(commandIndex int, state *ruleConditionState) bool {
	if state == nil {
		return true
	}
	if !state.valid {
		return false
	}
	if state.structural != nil && !v.validCondition(commandIndex, state.structural) {
		return false
	}
	if state.destination != nil && !v.visible(state.destination, commandIndex) {
		return false
	}
	for _, child := range state.children {
		if !v.validRuleState(commandIndex, child) {
			return false
		}
	}
	return true
}

func (v *batchValidation) validRuleDestinations(commandIndex int, value ruleDraft) bool {
	for _, destination := range value.destinations {
		if !v.visible(destination, commandIndex) {
			return false
		}
	}
	return true
}

func (v *batchValidation) validSignalRelations(commandIndex int, value signalPolicyDraft) bool {
	for _, clause := range value.match.conditions {
		if !v.validCondition(commandIndex, clause.condition.state) {
			return false
		}
	}
	for _, action := range value.plan.actions {
		if action.signalValue != nil {
			signalIdentity := action.signalValue.currentIdentity()
			if !v.visible(signalIdentity, commandIndex) {
				return false
			}
		}
		if action.delayValue != nil {
			delayIdentity := action.delayValue.currentIdentity()
			if !v.visible(delayIdentity, commandIndex) {
				return false
			}
		}
	}
	return true
}

func (v *batchValidation) validAccess(commandIndex int, value accessDraft) bool {
	if !value.valid {
		return false
	}
	if !value.target.Valid() {
		return false
	}
	if !value.kind.valid() {
		return false
	}
	if value.source == nil {
		return !value.kind.isValue()
	}
	owner, local, valid := v.destinationOwner(value.source)
	if !valid || !local {
		return valid
	}
	if !v.ancestor(owner, commandIndex) {
		return false
	}
	if value.kind.requiresStrictAncestor() {
		return owner != commandIndex
	}
	return true
}

func (d *providerBatchDraft) validate(input declarationPlan) error {
	if d == nil {
		panic("cli: nil provider batch draft")
	}
	if !d.provider.present() {
		panic("cli: invalid provider batch identity")
	}
	if !d.parent.present() {
		panic("cli: invalid provider batch identity")
	}
	if !d.scope.valid() {
		panic("cli: invalid provider batch identity")
	}
	if d.scope.operation == nil {
		panic("cli: invalid provider batch identity")
	}
	validation := batchValidation{
		draft: d,
		plan:  input,
	}
	if position, ok := validation.declarations(); !ok {
		output := d.declarationOutput(input, position)
		return rejectProviderBatch(errInvalidProviderBatch, output)
	}
	if position, ok := validation.callbacks(); !ok {
		output := d.declarationOutput(input, position)
		return rejectProviderBatch(errInvalidProviderBatch, output)
	}
	if index, ok := validation.contributions(); !ok {
		locator := d.outputLocator(index)
		return rejectProviderBatch(errInvalidProviderBatch, locator)
	}
	return nil
}

func (v *batchValidation) callbacks() (declarationPosition, bool) {
	if v.draft == nil {
		return 0, false
	}
	for _, record := range v.plan.records {
		switch record.kind {
		case declarationRecordDestination:
			value := v.plan.draft.destinations.entries[record.familyIndex].value
			if !v.validDestinationCallbacks(value) {
				return record.position, false
			}
		case declarationRecordFlag:
			value := v.plan.draft.flags.entries[record.familyIndex].value
			if value.completion.declared {
				completion, ok := value.completion.freeze(v.plan.draft)
				if !ok {
					return record.position, false
				}
				if !completion.callback.validFor(completion.kind) {
					return record.position, false
				}
			}
		case declarationRecordArgumentTerm:
			value := v.plan.draft.argumentTerms.entries[record.familyIndex].value
			if value.completion.declared {
				completion, ok := value.completion.freeze(v.plan.draft)
				if !ok {
					return record.position, false
				}
				if !completion.callback.validFor(completion.kind) {
					return record.position, false
				}
			}
		case declarationRecordValueDirective:
			value := v.plan.draft.valueDirectives.entries[record.familyIndex].value
			switch value.kind {
			case valueDirectiveComputedDefault, valueDirectiveOptionalComputedDefault:
				computation, ok := value.computation.freeze(v.plan.draft)
				if !ok {
					return record.position, false
				}
				if computation.evaluate == nil {
					return record.position, false
				}
			default:
			}
		case declarationRecordProvider:
			value := v.plan.draft.providers.entries[record.familyIndex].value
			if !value.valid {
				return record.position, false
			}
			if value.provide == nil {
				return record.position, false
			}
		case declarationRecordInvalid:
			return record.position, false
		case declarationRecordDialectDirective,
			declarationRecordFlagSpelling,
			declarationRecordFlagSpellingDirective,
			declarationRecordArgumentForm,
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
			declarationRecordSignalClear,
			declarationRecordSignalPolicy,
			declarationRecordHelpGroup,
			declarationRecordReplacement,
			declarationRecordAccess:
			// These declaration families retain no executable callback custody here.
		}
	}
	return 0, true
}

func (v *batchValidation) validDestinationCallbacks(value destinationDraft) bool {
	switch value.kind {
	case destinationDeclarationDerived, destinationDeclarationOptionalDerived, destinationDeclarationFactResolved:
		computation, ok := value.computation.freeze(v.plan.draft)
		if !ok {
			return false
		}
		if computation.evaluate == nil {
			return false
		}
	default:
	}
	return true
}

func (v *batchValidation) contributions() (int, bool) {
	if v.draft == nil {
		return -1, false
	}
	replacements := make(map[int]int)
	for contributionIndex, contribution := range v.draft.contributions {
		switch contribution := contribution.(type) {
		case commandContributionDraft:
			command, ok := v.plan.draft.commands.resolve(v.plan.draft, contribution.command)
			if !ok {
				return contributionIndex, false
			}
			if !command.parent.valid() {
				return contributionIndex, false
			}
			if !validBatchSource(contribution.source) {
				return contributionIndex, false
			}
		case aliasContributionDraft:
			if contribution.alias.Name == "" {
				return contributionIndex, false
			}
			if !v.validLifecycle(contribution.alias.Release) {
				return contributionIndex, false
			}
			if !v.validAliasTarget(contribution.target) {
				return contributionIndex, false
			}
			if !validBatchSource(contribution.source) {
				return contributionIndex, false
			}
		case *shortcutContributionDraft:
			if contribution == nil {
				return contributionIndex, false
			}
			if contribution.shortcut.Name == "" {
				return contributionIndex, false
			}
			if !v.validLifecycle(contribution.shortcut.Release) {
				return contributionIndex, false
			}
			if !v.validShortcutTarget(contribution.target) {
				return contributionIndex, false
			}
			if !validBatchSource(contribution.source) {
				return contributionIndex, false
			}
			if len(contribution.shortcut.Args) == 0 && len(contribution.shortcut.AppendArgs) == 0 && len(contribution.defaults) == 0 {
				target, ok := contribution.target.(pathTarget)
				if !ok || len(target.path) < 2 {
					return contributionIndex, false
				}
			}
			if contribution.replacement.valid() {
				replacementIndex := contribution.replacement.index()
				if replacementIndex >= len(v.draft.contributions) || replacementIndex == contributionIndex {
					return contributionIndex, false
				}
				if _, ok := v.draft.contributions[replacementIndex].(*shortcutContributionDraft); !ok {
					return contributionIndex, false
				}
				replacements[contributionIndex] = replacementIndex
			}
			for _, defaultValue := range contribution.defaults {
				switch defaultValue := defaultValue.(type) {
				case destinationDefaultDraft:
					if !v.validIdentity(defaultValue.destination) {
						return contributionIndex, false
					}
					if !validBatchSource(defaultValue.source) {
						return contributionIndex, false
					}
					if identity, ok := defaultValue.destination.(stagedDestinationIdentity); ok {
						destination, resolved := v.plan.draft.destinations.resolve(v.plan.draft, identity.ref)
						if !resolved {
							return contributionIndex, false
						}
						input, valid := destination.acceptance()
						if !valid {
							return contributionIndex, false
						}
						definition, valid := input.forRelease(v.draft.release)
						if !valid {
							return contributionIndex, false
						}
						if !validDeclaredContribution(definition, defaultValue.value) {
							return contributionIndex, false
						}
					}
				case flagDefault:
					if defaultValue.spelling == "" {
						return contributionIndex, false
					}
					if len(defaultValue.values) == 0 {
						return contributionIndex, false
					}
					if !validBatchSource(defaultValue.source) {
						return contributionIndex, false
					}
				default:
					return contributionIndex, false
				}
			}
		default:
			return contributionIndex, false
		}
	}
	for start := range replacements {
		seen := make(map[int]struct{})
		for current := start; ; {
			if _, duplicate := seen[current]; duplicate {
				return -1, false
			}
			seen[current] = struct{}{}
			next, ok := replacements[current]
			if !ok {
				break
			}
			current = next
		}
	}
	for _, warning := range v.draft.warnings {
		if warning.code == "" || warning.message == "" {
			return -1, false
		}
		if warning.conditional && warning.entry == "" {
			return -1, false
		}
	}
	for _, flagDefault := range v.draft.defaultFlags {
		if len(flagDefault.target) == 0 || slices.Contains(flagDefault.target, "") {
			return -1, false
		}
		if flagDefault.spelling == "" || len(flagDefault.values) == 0 {
			return -1, false
		}
		if !validBatchSource(flagDefault.source) {
			return -1, false
		}
	}
	return -1, true
}

func validBatchSource(options []SourceOption) bool {
	_, ok := producerSource(options)
	return ok
}

func (v *batchValidation) validIdentity(identity destinationIdentity) bool {
	switch identity := identity.(type) {
	case stagedDestinationIdentity:
		if v.draft == nil {
			return false
		}
		if _, ok := v.plan.draft.destinations.resolve(v.plan.draft, identity.ref); !ok {
			return false
		}
		_, ok := v.plan.destination(identity.ref)
		return ok
	case destinationBinding:
		return identity.id.present() && v.plan.draft.scope.includes(identity.scope)
	default:
		return false
	}
}

func (v *batchValidation) validAliasTarget(target providerCommandTarget) bool {
	switch target := target.(type) {
	case stagedCommandTarget:
		return v.validStagedTarget(target)
	case pathTarget:
		return len(target.path) == 1 && target.path[0] != ""
	default:
		return false
	}
}

func (v *batchValidation) validShortcutTarget(target providerCommandTarget) bool {
	switch target := target.(type) {
	case stagedCommandTarget:
		return v.validStagedTarget(target)
	case pathTarget:
		return len(target.path) != 0 && !slices.Contains(target.path, "")
	default:
		return false
	}
}

func (v *batchValidation) validStagedTarget(target stagedCommandTarget) bool {
	if v.draft == nil {
		return false
	}
	if !target.command.valid() {
		return false
	}
	_, ok := v.plan.draft.commands.resolve(v.plan.draft, target.command)
	return ok
}

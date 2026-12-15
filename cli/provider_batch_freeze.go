package cli

import "slices"

func freezeProviderDestinationIdentity(draft *providerBatchDraft, identity destinationIdentity) destinationIdentity {
	if draft == nil {
		panic("cli: nil provider batch draft")
	}
	switch identity := identity.(type) {
	case nil:
		return nil
	case stagedDestinationIdentity:
		if _, ok := draft.declarations.destinations.resolve(&draft.declarations, identity.ref); !ok {
			panic("cli: provider destination identity cannot freeze")
		}
		destinationRef := batchRefAt[batchDestination](identity.ref.index)
		target := localDestinationTarget{
			destination: destinationRef,
		}
		return target
	case destinationBinding:
		return identity
	case localDestinationTarget:
		return identity
	default:
		panic("cli: unsupported provider destination identity")
	}
}

func freezeProviderDestinationTarget(draft *providerBatchDraft, identity destinationIdentity) batchDestinationTarget {
	frozen := freezeProviderDestinationIdentity(draft, identity)
	target, ok := frozen.(batchDestinationTarget)
	if !ok {
		panic("cli: provider destination target cannot freeze")
	}
	return target
}

func freezeProviderDependencies(draft *providerBatchDraft, input []authoringDestinationDependency) []batchDestinationDependency {
	result := make([]batchDestinationDependency, len(input))
	for index, dependency := range input {
		destination := freezeProviderDestinationTarget(draft, dependency.destination)
		result[index] = batchDestinationDependency{
			destination: destination,
			optional:    dependency.optional,
		}
	}
	return result
}

func freezeProviderComputation(draft *providerBatchDraft, input authoringValueComputation) batchValueComputation {
	frozen, ok := input.freeze(&draft.declarations)
	if !ok {
		panic("cli: invalid provider value computation reached freeze")
	}
	dependencies := freezeProviderDependencies(draft, frozen.dependencies)
	source := frozen.source.snapshot()
	computation := batchValueComputation{
		dependencies: dependencies,
		source:       source,
	}

	return computation
}

func freezeProviderCompletion(draft *providerBatchDraft, input authoringCompletion) batchCompletion {
	frozen, ok := input.freeze(&draft.declarations)
	if !ok {
		panic("cli: invalid provider completion reached freeze")
	}
	source, ok := producerSource(frozen.options)
	if !ok {
		panic("cli: invalid provider completion source reached freeze")
	}
	dependencies := freezeProviderDependencies(draft, frozen.dependencies)
	completion := batchCompletion{
		kind:         frozen.kind,
		dependencies: dependencies,
		source:       source,
		native:       frozen.native,
		declared:     frozen.declared,
	}

	return completion
}

func freezeProviderCondition(draft *providerBatchDraft, input Condition) Condition {
	if input.state == nil {
		return Condition{}
	}
	conditionState := freezeProviderConditionState(draft, input.state)
	condition := Condition{
		state: conditionState,
	}
	return condition
}

func freezeProviderConditionState(draft *providerBatchDraft, input *conditionState) *conditionState {
	if input == nil {
		return nil
	}
	state := *input
	state.owner = nil
	state.destination = freezeProviderDestinationIdentity(draft, input.destination)
	state.operands = append([]any(nil), input.operands...)
	state.children = make([]*conditionState, len(input.children))
	for index, child := range input.children {
		state.children[index] = freezeProviderConditionState(draft, child)
	}
	return &state
}

func freezeProviderRuleCondition(draft *providerBatchDraft, input RuleCondition) RuleCondition {
	switch input := input.(type) {
	case nil:
		return nil
	case Condition:
		return freezeProviderCondition(draft, input)
	case validationRuleCondition:
		state := freezeProviderRuleConditionState(draft, input.state)
		condition := validationRuleCondition{
			state: state,
		}
		return condition
	default:
		return input
	}
}

func freezeProviderRuleConditionState(draft *providerBatchDraft, input *ruleConditionState) *ruleConditionState {
	if input == nil {
		return nil
	}
	state := *input
	state.owner = nil
	state.structural = freezeProviderConditionState(draft, input.structural)
	state.destination = freezeProviderDestinationIdentity(draft, input.destination)
	state.producerKinds = slices.Clone(input.producerKinds)
	state.children = make([]*ruleConditionState, len(input.children))
	for index, child := range input.children {
		state.children[index] = freezeProviderRuleConditionState(draft, child)
	}
	return &state
}

type providerValueDomainFreeze struct {
	bySource map[*valueDomainState]batchValueDomainRef
	sources  []*valueDomainState
	frozen   []batchValueDomain
}

func freezeProviderValueDomain(draft *providerBatchDraft, input declarationPlan, state *valueDomainState, domains *providerValueDomainFreeze) batchValueDomainRef {
	if state == nil {
		panic("cli: nil provider value domain reached freeze")
	}
	if domains == nil || domains.bySource == nil {
		panic("cli: invalid provider value-domain freeze")
	}
	if ref, ok := domains.bySource[state]; ok {
		return ref
	}
	domain := batchValueDomain{
		entries: make([]domainEntrySemantics, len(state.entries)),
	}
	for index, entry := range state.entries {
		domain.entries[index] = freezeDomainEntrySemantics(entry)
	}
	if state.dynamic != nil {
		owner := state.dynamic.ownerCommandIndex
		if state.dynamic.ownerCommand.valid() {
			var ok bool
			owner, ok = input.indexes.commands[state.dynamic.ownerCommand]
			if !ok {
				panic("cli: provider dynamic-domain owner cannot freeze")
			}
		}
		dependencies := freezeProviderDependencies(draft, state.dynamic.dependencies)
		domain.dynamic = &batchDynamicValueDomain{
			commandIndex: owner,
			dependencies: dependencies,
		}
	}
	ref := batchRefAt[batchValueDomain](len(domains.frozen))
	domains.bySource[state] = ref
	domains.sources = append(domains.sources, state)
	domains.frozen = append(domains.frozen, domain)
	return ref
}

func freezeProviderDomainUses(draft *providerBatchDraft, input declarationPlan, uses []authoringDomainUse, domains *providerValueDomainFreeze) []batchDomainUse {
	result := make([]batchDomainUse, len(uses))
	for index, use := range uses {
		domain := freezeProviderValueDomain(draft, input, use.state, domains)
		result[index] = batchDomainUse{
			domain: domain,
			kind:   use.kind,
		}
	}
	return result
}

func freezeProviderCommand(draft *providerBatchDraft, value commandDraft) batchCommand {
	defaults := value.defaults
	if defaults.state == commandDefaultConditional {
		defaults.condition = freezeProviderCondition(draft, defaults.condition)
	}
	aliases := slices.Clone(value.aliases)
	examples := slices.Clone(value.examples)
	middleware := slices.Clone(value.middleware)
	command := batchCommand{
		name:              value.name,
		aliases:           aliases,
		description:       value.description,
		examples:          examples,
		hidden:            value.hidden,
		defaults:          defaults,
		release:           value.release,
		makeConfig:        value.makeConfig,
		middleware:        middleware,
		requireSubcommand: value.requireSubcommand,
		handler:           value.handler,
	}

	return command
}

func freezeProviderDestination(draft *providerBatchDraft, input declarationPlan, value destinationDraft, domains *providerValueDomainFreeze) batchDestination {
	accepted, ok := value.acceptance()
	if !ok {
		panic("cli: validated provider destination cannot freeze")
	}
	definition, ok := accepted.forRelease(draft.release)
	if !ok {
		panic("cli: validated provider destination cannot freeze")
	}
	computation := freezeProviderComputation(draft, value.computation)
	domainUses := freezeProviderDomainUses(draft, input, value.domainUses, domains)
	destination := batchDestination{
		sensitive:   value.sensitive,
		computation: computation,
		binding:     value.binding,
		domainUses:  domainUses,
		definition:  definition,
	}

	return destination
}

func freezeProviderValueDirective(draft *providerBatchDraft, value valueDirectiveDraft) batchValueDirective {
	destination := freezeProviderDestinationIdentity(draft, value.destination)
	snapshot := snapshotMutableValue(value.value)
	computation := freezeProviderComputation(draft, value.computation)
	policies := slices.Clone(value.policies)
	directive := batchValueDirective{
		kind:             value.kind,
		destination:      destination,
		value:            snapshot,
		computation:      computation,
		policies:         policies,
		name:             value.name,
		sensitive:        value.sensitive,
		environmentShape: value.environmentShape,
		delimiter:        value.delimiter,
	}

	return directive
}

func freezeProviderDialectDirective(value dialectDirectiveDraft) dialectDirectiveDefinition {
	tokens := slices.Clone(value.tokens)
	directive := dialectDirectiveDefinition{
		kind:          value.kind,
		flagOrder:     value.flagOrder,
		clustering:    value.clustering,
		matching:      value.matching,
		normalization: value.normalization,
		dashless:      value.dashless,
		tokens:        tokens,
		enabled:       value.enabled,
		placement:     value.placement,
	}

	return directive
}

func freezeProviderFlag(draft *providerBatchDraft, value flagDraft) batchFlag {
	var completion batchCompletion
	if value.completion.declared {
		completion = freezeProviderCompletion(draft, value.completion)
	}
	destinationRef := batchRefAt[batchDestination](value.destination.index)
	flag := batchFlag{
		destination: destinationRef,
		producer:    value.producer,
		completion:  completion,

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

	return flag
}

func freezeProviderFlagSpelling(value flagSpellingDraft) batchFlagSpelling {
	flagRef := batchRefAt[batchFlag](value.flag.index)
	spelling := batchFlagSpelling{
		flag: flagRef,
		kind: value.kind,
		text: value.text,
	}
	return spelling
}

func freezeProviderFlagSpellingDirective(value flagSpellingDirectiveDraft) batchFlagSpellingDirective {
	spellingRef := batchRefAt[batchFlagSpelling](value.spelling.index)
	forms := slices.Clone(value.forms)
	snapshot := snapshotMutableValue(value.value)
	sourceOptions := slices.Clone(value.sourceOptions)
	directive := batchFlagSpellingDirective{
		spelling:      spellingRef,
		kind:          value.kind,
		forms:         forms,
		value:         snapshot,
		sourceOptions: sourceOptions,
		lifecycle:     value.lifecycle,
	}

	return directive
}

func freezeProviderArgumentTerm(draft *providerBatchDraft, value argumentTermDraft) batchArgumentTerm {
	destination := batchDestinationRef{}
	if value.destination.valid() {
		destination = batchRefAt[batchDestination](value.destination.index)
	}
	var completion batchCompletion
	if value.completion.declared {
		completion = freezeProviderCompletion(draft, value.completion)
	}
	var wrapperHelpDest batchDestinationRef
	if value.wrapperHelpDestination.valid() {
		wrapperHelpDest = batchRefAt[batchDestination](value.wrapperHelpDestination.index)
	}
	formRef := batchRefAt[batchArgumentForm](value.form.index)
	term := batchArgumentTerm{
		form:          formRef,
		destination:   destination,
		kind:          value.kind,
		name:          value.name,
		count:         value.count,
		tokenLanguage: value.tokenLanguage,
		literal:       value.literal,
		completion:    completion,

		optional:               value.optional,
		allocation:             value.allocation,
		hyphenValues:           value.hyphenValues,
		hyphenValuesSet:        value.hyphenValuesSet,
		description:            value.description,
		descriptionSet:         value.descriptionSet,
		hidden:                 value.hidden,
		release:                value.release,
		releaseSet:             value.releaseSet,
		sourceSensitive:        value.sourceSensitive,
		endOfOptions:           value.endOfOptions,
		delegated:              value.delegated,
		preferSubcommands:      value.preferSubcommands,
		wrapperHelpSet:         value.wrapperHelpSet,
		wrapperHelpDestination: wrapperHelpDest,
		wrapperHelpSpellings:   slices.Clone(value.wrapperHelpSpellings),
	}

	return term
}

func freezeProviderConditionTarget(target authoringConditionTarget) batchConditionTarget {
	switch target := target.(type) {
	case authoringCommandConditionTarget:
		commandRef := batchRefAt[batchCommand](target.reference.index)
		frozenTarget := batchConditionTarget{
			kind:    batchConditionTargetCommand,
			command: commandRef,
		}
		return frozenTarget
	case authoringFlagConditionTarget:
		flagRef := batchRefAt[batchFlag](target.reference.index)
		frozenTarget := batchConditionTarget{
			kind: batchConditionTargetFlag,
			flag: flagRef,
		}
		return frozenTarget
	case authoringArgumentFormConditionTarget:
		argumentFormRef := batchRefAt[batchArgumentForm](target.reference.index)
		frozenTarget := batchConditionTarget{
			kind:         batchConditionTargetArgumentForm,
			argumentForm: argumentFormRef,
		}
		return frozenTarget
	case authoringArgumentTermConditionTarget:
		argumentTermRef := batchRefAt[batchArgumentTerm](target.reference.index)
		frozenTarget := batchConditionTarget{
			kind:         batchConditionTargetArgumentTerm,
			argumentTerm: argumentTermRef,
		}
		return frozenTarget
	default:
		return batchConditionTarget{}
	}
}

func freezeProviderLifecycleTarget(target authoringLifecycleTarget) batchLifecycleTarget {
	switch target := target.(type) {
	case authoringEnvironmentLifecycleTarget:
		environmentRef := batchRefAt[batchValueDirective](target.reference.index)
		frozenTarget := batchLifecycleTarget{
			kind:        batchLifecycleTargetEnvironment,
			environment: environmentRef,
		}
		return frozenTarget
	case authoringArgumentFormLifecycleTarget:
		argumentFormRef := batchRefAt[batchArgumentForm](target.reference.index)
		frozenTarget := batchLifecycleTarget{
			kind:         batchLifecycleTargetArgumentForm,
			argumentForm: argumentFormRef,
		}
		return frozenTarget
	case authoringArgumentTermLifecycleTarget:
		argumentTermRef := batchRefAt[batchArgumentTerm](target.reference.index)
		frozenTarget := batchLifecycleTarget{
			kind:         batchLifecycleTargetArgumentTerm,
			argumentTerm: argumentTermRef,
		}
		return frozenTarget
	default:
		return batchLifecycleTarget{}
	}
}

func freezeProviderRule(draft *providerBatchDraft, value ruleDraft) batchRule {
	destinations := make([]destinationIdentity, len(value.destinations))
	for index, destination := range value.destinations {
		destinations[index] = freezeProviderDestinationIdentity(draft, destination)
	}
	activation := freezeProviderRuleCondition(draft, value.activation)
	rule := batchRule{
		kind:             value.kind,
		code:             value.code,
		activation:       activation,
		destinations:     destinations,
		operands:         append([]any(nil), value.operands...),
		count:            value.count,
		pattern:          value.pattern,
		callbackKind:     value.callbackKind,
		callback:         value.callback,
		builtinPredicate: value.builtinPredicate,
	}

	return rule
}

func freezeProviderShortcut(value shortcutDraft) batchShortcut {
	examples := slices.Clone(value.examples)
	args := slices.Clone(value.args)
	appendArgs := slices.Clone(value.appendArgs)
	shortcut := batchShortcut{
		name:        value.name,
		description: value.description,
		examples:    examples,
		args:        args,
		appendArgs:  appendArgs,
		hidden:      value.hidden,
		release:     value.release,
	}

	return shortcut
}

func freezeProviderReplacementTarget(target authoringReplacementTarget, indexes declarationIndex) batchReplacementTarget {
	index, ok := declarationReplacementTargetIndex(target, indexes)
	if !ok {
		replacementTarget := batchReplacementTarget{
			kind:  target.kind,
			index: -1,
		}
		return replacementTarget
	}
	replacementTarget := batchReplacementTarget{
		kind:  target.kind,
		index: index,
	}
	return replacementTarget
}

func freezeProviderSignalDestination(draft *providerBatchDraft, handle *destinationHandle) destinationIdentity {
	if handle == nil {
		return nil
	}
	identity := handle.currentIdentity()
	return freezeProviderDestinationIdentity(draft, identity)
}

func freezeProviderSignalPolicy(draft *providerBatchDraft, value signalPolicyDraft, lineages map[*signalCounterLineage]*batchSignalCounterLineage) batchSignalPolicy {
	if !validSignalPolicyDraft(&draft.declarations, value) {
		panic("cli: invalid provider signal policy reached freeze")
	}

	match := value.match
	lineage := lineages[match.lineage]
	if lineage == nil {
		lineage = &batchSignalCounterLineage{}
		lineages[match.lineage] = lineage
	}
	conditions := make([]signalConditionClause, len(match.conditions))
	for index, clause := range match.conditions {
		condition := freezeProviderCondition(draft, clause.condition)
		conditions[index] = signalConditionClause{
			condition: condition,
			negated:   clause.negated,
		}
	}
	signals := slices.Clone(match.signals)
	excludedSignals := slices.Clone(match.excludedSignals)
	origins := slices.Clone(match.origins)
	excludedOrigins := slices.Clone(match.excludedOrigins)
	phases := slices.Clone(match.phases)
	matchData := signalMatchData{
		kind:            match.kind,
		signals:         signals,
		excludedSignals: excludedSignals,
		origins:         origins,
		excludedOrigins: excludedOrigins,
		excludedSender:  match.excludedSender,
		hasSender:       match.hasSender,
		phases:          phases,
		conditions:      conditions,
		minimum:         match.minimum,
		maximum:         match.maximum,
		aggregation:     match.aggregation,
		deferred:        match.deferred,
		continueMatch:   match.continueMatch,
		hint:            match.hint,
	}
	plan := value.plan
	actions := make([]batchSignalAction, len(plan.actions))
	for index, action := range plan.actions {
		var endpoint batchSignalEndpointRef
		if action.endpoint.valid() {
			if _, ok := draft.declarations.signalEndpoints.resolve(&draft.declarations, action.endpoint); !ok {
				panic("cli: provider signal endpoint cannot freeze")
			}
			endpoint = batchRefAt[batchSignalEndpoint](action.endpoint.index)
		}
		signalDestination := freezeProviderSignalDestination(draft, action.signalValue)
		delayDestination := freezeProviderSignalDestination(draft, action.delayValue)
		actions[index] = batchSignalAction{
			kind:        action.kind,
			name:        action.name,
			handler:     action.handler,
			target:      action.target,
			signal:      action.signal,
			signalValue: signalDestination,
			endpoint:    endpoint,
			delayed:     action.delayed,
			delay:       action.delay,
			delayValue:  delayDestination,
			exitCode:    action.exitCode,
		}
	}
	policy := batchSignalPolicy{
		match:   matchData,
		lineage: lineage,
		actions: actions,
	}

	return policy
}

func (d *providerBatchDraft) freeze() (providerBatch, error) {
	var batch providerBatch
	if d == nil {
		panic("cli: nil provider batch draft")
	}
	if err := d.declarations.rejectionError(); err != nil {
		output := d.rejectedOutput()
		return batch, rejectProviderBatch(err, output)
	}
	input, position, err := d.declarations.plan()
	if err != nil {
		contribution := d.contributionAt(position)
		output := d.outputLocator(contribution)
		return batch, rejectProviderBatch(err, output)
	}
	if err := d.validate(input); err != nil {
		return batch, err
	}
	declarations, bindings, domainSources := d.freezeDeclarations(input)
	callbacks := d.freezeCallbacks(input, domainSources)
	contributions := d.freezeContributions()
	warnings := make([]batchWarning, len(d.warnings))
	for index, warning := range d.warnings {
		warnings[index] = batchWarning{
			entry:       warning.entry,
			code:        warning.code,
			message:     warning.message,
			conditional: warning.conditional,
		}
	}
	defaultFlags := make([]batchDefaultFlag, len(d.defaultFlags))
	for index, flagDefault := range d.defaultFlags {
		defaultFlags[index] = batchDefaultFlag{
			target:   slices.Clone(flagDefault.target),
			spelling: flagDefault.spelling,
			values:   slices.Clone(flagDefault.values),
			source:   slices.Clone(flagDefault.source),
		}
	}
	var localization *localizationSnapshot
	if d.localization != nil {
		snapshot := cloneLocalizationSnapshot(*d.localization)
		localization = &snapshot
	}
	batch = providerBatch{
		entriesFirst:  d.entriesFirst,
		scope:         d.scope,
		declarations:  declarations,
		contributions: contributions,
		warnings:      warnings,
		defaultFlags:  defaultFlags,
		callbacks:     callbacks,
		bindings:      bindings,
		localization:  localization,
	}
	return batch, nil
}

func (d *providerBatchDraft) freezeDeclarations(input declarationPlan) (batchDeclarations, []batchDestinationBinding, []*valueDomainState) {
	if d == nil {
		panic("cli: nil provider batch draft")
	}

	domains := providerValueDomainFreeze{
		bySource: make(map[*valueDomainState]batchValueDomainRef),
	}
	signalLineages := make(map[*signalCounterLineage]*batchSignalCounterLineage)
	declarations := batchDeclarations{
		order:                  make([]batchDeclarationOrderEntry, 0, len(input.records)),
		commands:               make([]batchCommand, len(d.declarations.commands.entries)),
		destinations:           make([]batchDestination, len(d.declarations.destinations.entries)),
		flags:                  make([]batchFlag, len(d.declarations.flags.entries)),
		flagSpellings:          make([]batchFlagSpelling, len(d.declarations.flagSpellings.entries)),
		argumentTerms:          make([]batchArgumentTerm, len(d.declarations.argumentTerms.entries)),
		providers:              make([]batchProvider, len(d.declarations.providers.entries)),
		valueDirectives:        make([]batchValueDirective, len(d.declarations.valueDirectives.entries)),
		dialectDirectives:      make([]dialectDirectiveDefinition, len(d.declarations.dialectDirectives.entries)),
		flagSpellingDirectives: make([]batchFlagSpellingDirective, len(d.declarations.flagSpellingDirectives.entries)),
		argumentForms:          make([]batchArgumentForm, len(d.declarations.argumentForms.entries)),
		argumentFormSelections: make([]batchArgumentFormSelection, len(d.declarations.argumentFormSelections.entries)),
		conditionPolicies:      make([]batchConditionPolicy, len(d.declarations.conditionPolicies.entries)),
		lifecycleDirectives:    make([]batchLifecycleDirective, len(d.declarations.lifecycleDirectives.entries)),
		grammarProfileSwitches: make([]batchGrammarProfileSwitch, len(d.declarations.grammarProfileSwitches.entries)),
		grammarProfileCases:    make([]batchGrammarProfileCase, len(d.declarations.grammarProfileCases.entries)),
		rules:                  make([]batchRule, len(d.declarations.rules.entries)),
		ruleDirectives:         make([]batchRuleDirective, len(d.declarations.ruleDirectives.entries)),
		advisories:             make([]batchAdvisory, len(d.declarations.advisories.entries)),
		advisoryDirectives:     make([]batchAdvisoryDirective, len(d.declarations.advisoryDirectives.entries)),
		noticeSuppressions:     make([]batchNoticeSuppression, len(d.declarations.noticeSuppressions.entries)),
		shortcuts:              make([]batchShortcut, len(d.declarations.shortcuts.entries)),
		shortcutDirectives:     make([]batchShortcutDirective, len(d.declarations.shortcutDirectives.entries)),
		signalEndpoints:        make([]batchSignalEndpoint, len(d.declarations.signalEndpoints.entries)),
		signalClears:           make([]batchSignalClear, len(d.declarations.signalClears.entries)),
		signalPolicies:         make([]batchSignalPolicy, len(d.declarations.signalPolicies.entries)),
		helpGroups:             make([]batchHelpGroup, len(d.declarations.helpGroups.entries)),
		replacements:           make([]batchReplacement, len(d.declarations.replacements.entries)),
		accesses:               make([]accessDefinition, len(d.declarations.accesses.entries)),
	}

	destinationForOrder := make([]batchDestinationRef, len(input.records))
	for index, entry := range d.declarations.signalEndpoints.entries {
		value := entry.value
		if !value.valid {
			panic("cli: invalid provider signal endpoint reached freeze")
		}
		if !value.binding.Valid() {
			panic("cli: invalid provider signal endpoint reached freeze")
		}
		if value.adapt == nil {
			panic("cli: invalid provider signal endpoint reached freeze")
		}
		declarations.signalEndpoints[index] = batchSignalEndpoint{
			binding: value.binding,
			adapt:   value.adapt,
		}
	}

	bindings := make([]batchDestinationBinding, 0, len(d.declarations.destinations.entries))
	for orderIndex, ref := range input.destinationRefs {
		if ref.index < 0 || ref.index >= len(declarations.destinations) {
			panic("cli: provider destination has invalid typed coordinate")
		}
		destinationForOrder[orderIndex] = batchRefAt[batchDestination](ref.index)
	}
	for index, entry := range d.declarations.destinations.entries {
		declarations.destinations[index] = freezeProviderDestination(d, input, entry.value, &domains)
		if entry.value.handle == nil {
			panic("cli: provider destination missing handle")
		}
		staged, ok := entry.value.handle.currentIdentity().(stagedDestinationIdentity)
		if !ok {
			panic("cli: invalid provider destination birth")
		}
		if !staged.ref.ownedBy(d.declarations.identity) {
			panic("cli: invalid provider destination birth")
		}
		if staged.ref.index != index {
			panic("cli: invalid provider destination birth")
		}
		if staged.ref.generation != entry.generation {
			panic("cli: invalid provider destination birth")
		}
		declarations.destinations[index].birth = staged.ref
		destinationRef := batchRefAt[batchDestination](index)
		binding := batchDestinationBinding{
			handle:      entry.value.handle,
			destination: destinationRef,
		}
		bindings = append(bindings, binding)
	}

	for orderIndex, record := range input.records {
		switch record.kind {
		case declarationRecordCommand:
			declarations.commands[record.familyIndex] = freezeProviderCommand(d, d.declarations.commands.entries[record.familyIndex].value)
		case declarationRecordDestination:
			// Destinations were frozen above so their handles and bindings stay aligned.
		case declarationRecordValueDirective:
			value := d.declarations.valueDirectives.entries[record.familyIndex].value
			declarations.valueDirectives[record.familyIndex] = freezeProviderValueDirective(d, value)
		case declarationRecordDialectDirective:
			value := d.declarations.dialectDirectives.entries[record.familyIndex].value
			declarations.dialectDirectives[record.familyIndex] = freezeProviderDialectDirective(value)
		case declarationRecordFlag:
			declarations.flags[record.familyIndex] = freezeProviderFlag(d, d.declarations.flags.entries[record.familyIndex].value)
		case declarationRecordFlagSpelling:
			declarations.flagSpellings[record.familyIndex] = freezeProviderFlagSpelling(d.declarations.flagSpellings.entries[record.familyIndex].value)
		case declarationRecordFlagSpellingDirective:
			value := d.declarations.flagSpellingDirectives.entries[record.familyIndex].value
			declarations.flagSpellingDirectives[record.familyIndex] = freezeProviderFlagSpellingDirective(value)
		case declarationRecordArgumentForm:
			declarations.argumentForms[record.familyIndex] = batchArgumentForm{}
		case declarationRecordArgumentTerm:
			declarations.argumentTerms[record.familyIndex] = freezeProviderArgumentTerm(d, d.declarations.argumentTerms.entries[record.familyIndex].value)
		case declarationRecordArgumentFormSelection:
			value := d.declarations.argumentFormSelections.entries[record.familyIndex].value
			formRef := batchRefAt[batchArgumentForm](value.form.index)
			destination := freezeProviderDestinationIdentity(d, value.destination)
			snapshot := snapshotMutableValue(value.value)
			declarations.argumentFormSelections[record.familyIndex] = batchArgumentFormSelection{
				form:        formRef,
				destination: destination,
				value:       snapshot,
			}
		case declarationRecordConditionPolicy:
			value := d.declarations.conditionPolicies.entries[record.familyIndex].value
			target := freezeProviderConditionTarget(value.target)
			condition := freezeProviderCondition(d, value.condition)
			declarations.conditionPolicies[record.familyIndex] = batchConditionPolicy{
				target:    target,
				effect:    value.effect,
				condition: condition,
			}
		case declarationRecordLifecycleDirective:
			value := d.declarations.lifecycleDirectives.entries[record.familyIndex].value
			target := freezeProviderLifecycleTarget(value.target)
			declarations.lifecycleDirectives[record.familyIndex] = batchLifecycleDirective{
				target:    target,
				lifecycle: value.lifecycle,
			}
		case declarationRecordGrammarProfileSwitch:
			value := d.declarations.grammarProfileSwitches.entries[record.familyIndex].value
			selector := freezeProviderDestinationIdentity(d, value.selector)
			declarations.grammarProfileSwitches[record.familyIndex] = batchGrammarProfileSwitch{
				selector: selector,
				equal:    value.equal,
			}
		case declarationRecordGrammarProfileCase:
			value := d.declarations.grammarProfileCases.entries[record.familyIndex].value
			switchRef := batchRefAt[batchGrammarProfileSwitch](value.switchRef.index)
			snapshot := snapshotMutableValue(value.value)
			declarations.grammarProfileCases[record.familyIndex] = batchGrammarProfileCase{
				switchRef:   switchRef,
				value:       snapshot,
				defaultCase: value.defaultCase,
			}
		case declarationRecordRule:
			declarations.rules[record.familyIndex] = freezeProviderRule(d, d.declarations.rules.entries[record.familyIndex].value)
		case declarationRecordRuleDirective:
			value := d.declarations.ruleDirectives.entries[record.familyIndex].value
			ruleRef := batchRefAt[batchRule](value.rule.index)
			destination := freezeProviderDestinationIdentity(d, value.destination)
			declarations.ruleDirectives[record.familyIndex] = batchRuleDirective{
				rule:        ruleRef,
				kind:        value.kind,
				destination: destination,
				optional:    value.optional,
			}
		case declarationRecordAdvisory:
			value := d.declarations.advisories.entries[record.familyIndex].value
			condition := freezeProviderCondition(d, value.condition)
			declarations.advisories[record.familyIndex] = batchAdvisory{
				kind:      value.kind,
				advisory:  value.advisory,
				condition: condition,
				callback:  value.callback,
			}
		case declarationRecordAdvisoryDirective:
			value := d.declarations.advisoryDirectives.entries[record.familyIndex].value
			advisoryRef := batchRefAt[batchAdvisory](value.advisory.index)
			destination := freezeProviderDestinationIdentity(d, value.destination)
			declarations.advisoryDirectives[record.familyIndex] = batchAdvisoryDirective{
				advisory:    advisoryRef,
				kind:        value.kind,
				destination: destination,
				optional:    value.optional,
			}
		case declarationRecordNoticeSuppression:
			value := d.declarations.noticeSuppressions.entries[record.familyIndex].value
			condition := freezeProviderCondition(d, value.condition)
			declarations.noticeSuppressions[record.familyIndex] = batchNoticeSuppression{
				condition: condition,
				match:     value.match,
			}
		case declarationRecordShortcut:
			declarations.shortcuts[record.familyIndex] = freezeProviderShortcut(d.declarations.shortcuts.entries[record.familyIndex].value)
		case declarationRecordShortcutDirective:
			value := d.declarations.shortcutDirectives.entries[record.familyIndex].value
			var replacement batchShortcutRef
			if value.replacement.valid() {
				replacement = batchRefAt[batchShortcut](value.replacement.index)
			}
			shortcutRef := batchRefAt[batchShortcut](value.shortcut.index)
			destination := freezeProviderDestinationIdentity(d, value.destination)
			snapshot := snapshotMutableValue(value.value)
			sourceOptions := slices.Clone(value.sourceOptions)
			declarations.shortcutDirectives[record.familyIndex] = batchShortcutDirective{
				shortcut:      shortcutRef,
				kind:          value.kind,
				destination:   destination,
				value:         snapshot,
				sourceOptions: sourceOptions,
				replacement:   replacement,
			}
		case declarationRecordProvider:
			value := d.declarations.providers.entries[record.familyIndex].value
			dependencies := freezeProviderDependencies(d, value.dependencies)
			declarations.providers[record.familyIndex] = batchProvider{
				dependencies: dependencies,
				discovery:    value.discovery,
			}
		case declarationRecordSignalClear:
			declarations.signalClears[record.familyIndex] = batchSignalClear{}
		case declarationRecordSignalPolicy:
			value := d.declarations.signalPolicies.entries[record.familyIndex].value
			declarations.signalPolicies[record.familyIndex] = freezeProviderSignalPolicy(d, value, signalLineages)
		case declarationRecordHelpGroup:
			value := d.declarations.helpGroups.entries[record.familyIndex].value
			declarations.helpGroups[record.familyIndex] = batchHelpGroup{
				family: value.family,
				title:  value.title,
				order:  value.order,
			}
		case declarationRecordReplacement:
			value := d.declarations.replacements.entries[record.familyIndex].value
			source := freezeProviderReplacementTarget(value.source, input.indexes)
			target := freezeProviderReplacementTarget(value.target, input.indexes)
			if source.index < 0 || target.index < 0 {
				panic("cli: validated provider replacement cannot freeze")
			}
			declarations.replacements[record.familyIndex] = batchReplacement{
				source: source,
				target: target,
			}
		case declarationRecordAccess:
			value := d.declarations.accesses.entries[record.familyIndex].value
			source := freezeProviderDestinationIdentity(d, value.source)
			declarations.accesses[record.familyIndex] = accessDefinition{
				kind:    value.kind,
				source:  source,
				target:  value.target,
				prepare: value.prepare,
			}
		default:
			panic("cli: invalid provider declaration record")
		}
		declarations.appendRecord(record, destinationForOrder[orderIndex])
	}
	declarations.valueDomains = domains.frozen
	return declarations, bindings, domains.sources
}

func (d *providerBatchDraft) freezeContributions() []batchContribution {
	result := make([]batchContribution, len(d.contributions))
	for index, contribution := range d.contributions {
		switch contribution := contribution.(type) {
		case commandContributionDraft:
			command := d.freezeCommandRef(contribution.command)
			source := slices.Clone(contribution.source)
			result[index] = commandContribution{
				command: command,
				source:  source,
			}
		case aliasContributionDraft:
			target := d.freezeCommandTarget(contribution.target)
			source := slices.Clone(contribution.source)
			result[index] = aliasContribution{
				target: target,
				alias:  contribution.alias,
				source: source,
			}
		case *shortcutContributionDraft:
			if contribution == nil {
				panic("cli: nil provider shortcut contribution")
			}
			defaults := make([]batchShortcutDefault, len(contribution.defaults))
			for defaultIndex, value := range contribution.defaults {
				switch value := value.(type) {
				case destinationDefaultDraft:
					target := d.freezeDestinationTarget(value.destination)
					source := slices.Clone(value.source)
					defaults[defaultIndex] = destinationDefault{
						destination: target,
						value:       value.value,
						source:      source,
					}
				case flagDefault:
					values := slices.Clone(value.values)
					source := slices.Clone(value.source)
					defaults[defaultIndex] = flagDefault{
						spelling: value.spelling,
						values:   values,
						source:   source,
					}
				default:
					panic("cli: invalid provider shortcut default")
				}
			}
			target := d.freezeCommandTarget(contribution.target)
			shortcut := snapshotProviderShortcut(contribution.shortcut)
			source := slices.Clone(contribution.source)
			result[index] = shortcutContribution{
				target:      target,
				shortcut:    shortcut,
				source:      source,
				defaults:    defaults,
				replacement: contribution.replacement,
			}
		default:
			panic("cli: invalid provider contribution")
		}
	}
	return result
}

func (d *providerBatchDraft) freezeCommandRef(ref commandRef) batchCommandRef {
	if d == nil {
		panic("cli: nil provider batch draft")
	}
	if _, ok := d.declarations.commands.resolve(&d.declarations, ref); !ok {
		panic("cli: provider command reference cannot freeze")
	}
	return batchRefAt[batchCommand](ref.index)
}

func (d *providerBatchDraft) freezeCommandTarget(target providerCommandTarget) batchCommandTarget {
	switch target := target.(type) {
	case stagedCommandTarget:
		command := d.freezeCommandRef(target.command)
		frozenTarget := localCommandTarget{
			command: command,
		}
		return frozenTarget
	case pathTarget:
		path := slices.Clone(target.path)
		frozenTarget := pathTarget{
			path: path,
		}
		return frozenTarget
	default:
		panic("cli: invalid provider command target")
	}
}

func (d *providerBatchDraft) freezeDestinationTarget(target destinationIdentity) batchDestinationTarget {
	switch target := target.(type) {
	case stagedDestinationIdentity:
		if _, ok := d.declarations.destinations.resolve(&d.declarations, target.ref); !ok {
			panic("cli: provider destination target cannot freeze")
		}
		destinationRef := batchRefAt[batchDestination](target.ref.index)
		frozenTarget := localDestinationTarget{
			destination: destinationRef,
		}
		return frozenTarget
	case destinationBinding:
		return target
	default:
		panic("cli: invalid provider destination target")
	}
}

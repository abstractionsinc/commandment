package cli

import (
	"cmp"
	"context"
	"io"
	"maps"
	"slices"
)

type helpRequest struct {
	selection CommandSelection

	requestedPath []string
	profiles      map[CommandID]GrammarProfileID
}

type helpAnalysis struct {
	request helpRequest

	states     map[conditionTarget]helpTargetState
	frontier   helpFrontier
	helpGroups []helpGroupRecord
	defaults   map[CommandDefaultID]conditionOutcome
}

type helpTargetState struct {
	available bool
	visible   bool
}

type helpFrontier struct {
	targets map[conditionTarget]struct{}
	flags   []flagGrammar
	forms   []argumentFormGrammar
}

type helpRelevantFacts struct {
	conditions  []conditionPolicyRecord
	defaults    []defaultRecord
	localeFlags []flagRecord
	helpGroups  []helpGroupRecord
}

func (r *runState) help(ctx context.Context, grammar grammarResult) error {
	if r == nil || r.invocation == nil {
		panic("cli: selected Help action has invalid invocation custody")
	}
	operation := r.invocation
	model := operation.analysis.model
	actions, ok := model.IntrinsicActions()
	if !ok {
		panic("cli: selected Help action has no accepted intrinsic actions")
	}
	help := actions.help
	if !help.Valid() {
		panic("cli: selected Help action has no enabled Help renderer")
	}
	if help.disabled {
		panic("cli: selected Help action has no enabled Help renderer")
	}
	request := deriveHelpRequest(model, grammar)
	return operation.showHelp(ctx, r.stdout, grammar, request, help.Render)
}

func deriveHelpRequest(model *model, grammar grammarResult) helpRequest {
	if !grammar.Selection.Selected.present() || grammar.Selection.ActionKind != intrinsicActionHelp {
		panic("cli: Help request requires an authoritative Help selection")
	}
	profiles := make(map[CommandID]GrammarProfileID, len(grammar.SelectedProfiles))
	maps.Copy(profiles, grammar.SelectedProfiles)
	selection := grammar.Selection.public()
	requestedPath := helpRequestedPath(model, grammar)
	request := helpRequest{
		selection:     selection,
		requestedPath: requestedPath,
		profiles:      profiles,
	}
	return request
}

func (op *invocation) showHelp(ctx context.Context, stdout io.Writer, grammar grammarResult, request helpRequest, renderer HelpRenderer) error {
	if stdout == nil {
		panic("cli: Help selected without an output writer")
	}
	if renderer == nil {
		panic("cli: accepted Help action has no Help renderer")
	}

	analysis, err := op.analyzeHelp(ctx, grammar, request)
	if err != nil {
		return err
	}

	values := op.analysis.dependencySnapshot()
	locale, err := op.selectHelpLocale(grammar, values)
	if err != nil {
		return err
	}
	op.FinalizeFrameworkPresentationLocale(string(locale))

	page, err := op.buildHelpPage(grammar, analysis, locale)
	if err != nil {
		return err
	}

	format := textFormatForWriter(stdout)
	text, err := renderer(ctx, page, format)
	if err != nil {
		failure := helpRenderError{
			cause: err,
		}
		presentation := op.FrameworkPresentation()
		report := payload{
			Presentation: presentation,
			Diagnostics: []diagnostic{{
				Code:             string(DiagnosticHelpRenderingFailure),
				Message:          "help rendering failure",
				FrameworkMessage: true,
			}},
		}
		return retainDiagnosticFailure(report, failure)
	}
	return writeFrameworkOutput(op, stdout, text, "help")
}

func (op *invocation) analyzeHelp(ctx context.Context, grammar grammarResult, request helpRequest) (helpAnalysis, error) {
	var result helpAnalysis
	if op == nil || op.analysis == nil {
		panic("cli: Help analysis requires an invocation analysis")
	}
	if request.selection.Selected != grammar.Selection.Selected {
		panic("cli: Help request does not match authoritative grammar selection")
	}

	if err := op.settleHelpNamespace(ctx, grammar, request); err != nil {
		return result, err
	}

	model := op.analysis.model
	frontier, ok := buildHelpFrontier(model, grammar)
	if !ok {
		panic("cli: authoritative Help target has no Help frontier")
	}
	availability := helpGrammarAvailability(grammar)
	facts := collectHelpRelevantFacts(model, grammar, frontier, op.input.locale == "")
	requirements := helpSemanticRequirements(model, facts, grammar, frontier, availability)
	values, err := op.settleDependencies(ctx, grammar, requirements)
	if err != nil {
		return result, err
	}

	states := evaluateHelpTargetStates(model, facts.conditions, grammar, frontier, availability, values)
	if _, ok := states[commandConditionTarget(request.selection.Selected)]; !ok {
		panic("cli: completed Help analysis lost its authoritative target")
	}
	defaults := evaluateHelpDefaultOutcomes(facts.defaults, grammar, request.selection.Selected, values)

	result = helpAnalysis{
		request:    request,
		states:     states,
		frontier:   frontier,
		helpGroups: facts.helpGroups,
		defaults:   defaults,
	}
	return result, nil
}

func (op *invocation) settleHelpNamespace(ctx context.Context, grammar grammarResult, request helpRequest) error {
	model := op.analysis.model
	records := providerRecordsForOwner(model, request.selection.Selected)
	providers := effectiveProviderRecords(records, request.selection.Selected, request.profiles)
	if len(providers) == 0 {
		return nil
	}
	dependencies := providerDependencyUnion(providers)
	if len(dependencies) != 0 {
		if _, err := op.settleDependencies(ctx, grammar, dependencies); err != nil {
			return err
		}
	}

	demand := grammarNamespaceDemand{
		Command: request.selection.Selected,
		Grammar: grammar,
	}
	namespace := op.analysis.namespace(ctx, op, demand)
	if err := op.supplyFailure(); err != nil {
		return err
	}
	namespaces := op.analysis.providers.outcomes()
	materializationFailure := op.materializationFailure(namespaces)
	if materializationFailure != nil {
		return materializationFailure
	}
	if !namespace.Complete {
		outcome, ok := namespaces[request.selection.Selected]
		if !ok {
			panic("cli: incomplete Help provider namespace has no outcome")
		}
		var blocked []ValueID
		for _, provider := range outcome.results {
			for _, destination := range provider.blockedBy {
				blocked = appendUniqueDestination(blocked, destination)
			}
		}
		if len(blocked) == 0 {
			panic("cli: incomplete Help provider namespace has no blocking dependency")
		}
		dependencySnapshot := op.analysis.dependencySnapshot()
		return blockedDependencyFailure(op, op.analysis.model, dependencySnapshot, blocked)
	}
	return nil
}

func helpGrammarAvailability(grammar grammarResult) map[conditionTarget]conditionOutcome {
	var availability map[conditionTarget]conditionOutcome
	for _, observation := range grammar.Conditions {
		if observation.Effect != ConditionEffectAvailability {
			continue
		}
		if availability == nil {
			availability = make(map[conditionTarget]conditionOutcome)
		}
		availability[observation.Target] = observation.Outcome
	}
	return availability
}

func buildHelpFrontier(model *model, grammar grammarResult) (helpFrontier, bool) {
	grammarModel, ok := model.EffectiveGrammar()
	if !ok {
		return helpFrontier{}, false
	}
	frontier := helpFrontier{
		targets: make(map[conditionTarget]struct{}),
	}
	target := grammar.Selection.Selected
	frontier.targets[commandConditionTarget(target)] = struct{}{}

	for _, entry := range grammarModel.CommandEntries(target) {
		if !entry.enabled || !grammarProfileApplies(grammar.SelectedProfiles, target, entry.profile) {
			continue
		}
		frontier.targets[commandConditionTarget(entry.target)] = struct{}{}
	}
	for _, command := range grammar.Selection.Path {
		for _, flag := range grammarModel.Flags(command) {
			if !flag.Enabled() || !grammarProfileApplies(grammar.SelectedProfiles, command, flag.profile) {
				continue
			}
			if command != target && flag.placement != FlagPlacementSubtree {
				continue
			}
			frontier.flags = append(frontier.flags, flag)
			frontier.targets[flagConditionTarget(flag.id)] = struct{}{}
		}
	}
	for _, form := range grammarModel.ArgumentForms(target) {
		if !form.enabled || !grammarProfileApplies(grammar.SelectedProfiles, target, form.profile) {
			continue
		}
		frontier.forms = append(frontier.forms, form)
		frontier.targets[argumentFormConditionTarget(form.id)] = struct{}{}
		for _, term := range form.terms {
			if !term.Enabled() {
				continue
			}
			frontier.targets[argumentTermConditionTarget(term.id)] = struct{}{}
		}
	}
	return frontier, true
}

func collectHelpRelevantFacts(model *model, grammar grammarResult, frontier helpFrontier, includeLocaleSelector bool) helpRelevantFacts {
	owners := make(map[CommandID]struct{})
	for target := range frontier.targets {
		owner := structuralConditionOwner(model, target)
		if owner.present() {
			owners[owner] = struct{}{}
		}
	}
	conditionOwners := make([]CommandID, 0, len(owners))
	for owner := range owners {
		conditionOwners = append(conditionOwners, owner)
	}
	conditions := model.ConditionPoliciesForCommandsOrdered(conditionOwners)

	defaults := model.DefaultsForParent(grammar.Selection.Selected)
	var localeFlags []flagRecord
	if includeLocaleSelector {
		for _, command := range grammar.Selection.Path {
			commandFlags := model.FlagsForCommand(command)
			localeFlags = append(localeFlags, commandFlags...)
		}
		compareLocaleFlags := func(left, right flagRecord) int {
			return cmp.Compare(left.meta.position, right.meta.position)
		}
		slices.SortStableFunc(localeFlags, compareLocaleFlags)
	}
	helpGroups := model.HelpGroupsForCommand(grammar.Selection.Selected)
	result := helpRelevantFacts{
		conditions:  conditions,
		defaults:    defaults,
		localeFlags: localeFlags,
		helpGroups:  helpGroups,
	}

	return result
}

func helpSemanticRequirements(model *model, facts helpRelevantFacts, grammar grammarResult, frontier helpFrontier, availability map[conditionTarget]conditionOutcome) []dependencyRequirement {
	var requirements requirementSet
	for _, record := range facts.conditions {
		if _, relevant := frontier.targets[record.target]; !relevant {
			continue
		}
		owner := structuralConditionOwner(model, record.target)
		if !grammarProfileApplies(grammar.SelectedProfiles, owner, record.profile) {
			continue
		}
		if record.effect == ConditionEffectAvailability {
			if _, alreadySettled := availability[record.target]; alreadySettled {
				continue
			}
		} else if record.effect != ConditionEffectVisibility {
			continue
		}
		for _, dependency := range record.condition.Dependencies() {
			requirement := acceptDependencyRequirement(dependency, false)
			requirements.add(requirement)
		}
	}
	for _, record := range facts.defaults {
		if record.parent != grammar.Selection.Selected ||
			!grammarProfileApplies(grammar.SelectedProfiles, record.parent, record.meta.profile) {
			continue
		}
		condition, present := record.Condition()
		if !present {
			continue
		}
		for _, dependency := range condition.Dependencies() {
			requirement := acceptDependencyRequirement(dependency, false)
			requirements.add(requirement)
		}
	}
	for _, flag := range facts.localeFlags {
		if !flag.localeSelector ||
			!grammarProfileApplies(grammar.SelectedProfiles, flag.command, flag.meta.profile) {
			continue
		}
		requirement := acceptDependencyRequirement(flag.destination, true)
		requirements.add(requirement)
	}
	return requirements.items
}

func evaluateHelpTargetStates(model *model, conditions []conditionPolicyRecord, grammar grammarResult, frontier helpFrontier, availability map[conditionTarget]conditionOutcome, values valueAnalysis) map[conditionTarget]helpTargetState {
	states := make(map[conditionTarget]helpTargetState, len(frontier.targets))
	for target := range frontier.targets {
		states[target] = helpTargetState{
			available: true,
			visible:   true,
		}
	}
	for _, record := range conditions {
		state, relevant := states[record.target]
		if !relevant {
			continue
		}
		owner := structuralConditionOwner(model, record.target)
		if !grammarProfileApplies(grammar.SelectedProfiles, owner, record.profile) {
			continue
		}
		var outcome conditionOutcome
		switch record.effect {
		case ConditionEffectAvailability:
			var ok bool
			outcome, ok = availability[record.target]
			if !ok {
				outcome = evaluateCondition(record.condition, values)
			}
		case ConditionEffectVisibility:
			outcome = evaluateCondition(record.condition, values)
		default:
			continue
		}
		switch outcome {
		case conditionOutcomeSatisfied:
		case conditionOutcomeUnsatisfied:
			if record.effect == ConditionEffectAvailability {
				state.available = false
				state.visible = false
			} else {
				state.visible = false
			}
		case conditionOutcomeBlocked,
			conditionOutcomeUnsupported,
			conditionOutcomeUnknown:
			panic("cli: completed Help condition analysis is incomplete")
		default:
			panic("cli: completed Help condition analysis has invalid outcome")
		}
		states[record.target] = state
	}
	return states
}

func evaluateHelpDefaultOutcomes(defaults []defaultRecord, grammar grammarResult, target CommandID, values valueAnalysis) map[CommandDefaultID]conditionOutcome {
	var result map[CommandDefaultID]conditionOutcome
	for _, record := range defaults {
		if record.parent != target || !grammarProfileApplies(grammar.SelectedProfiles, target, record.meta.profile) {
			continue
		}
		outcome := conditionOutcomeSatisfied
		if condition, present := record.Condition(); present {
			outcome = evaluateCondition(condition, values)
		}
		switch outcome {
		case conditionOutcomeSatisfied, conditionOutcomeUnsatisfied:
		case conditionOutcomeBlocked,
			conditionOutcomeUnsupported,
			conditionOutcomeUnknown:
			panic("cli: completed Help default analysis is incomplete")
		default:
			panic("cli: completed Help default analysis has invalid outcome")
		}
		if result == nil {
			result = make(map[CommandDefaultID]conditionOutcome)
		}
		result[record.meta.id] = outcome
	}
	return result
}

func helpDefaultTargets(model *model, target CommandID, profiles map[CommandID]GrammarProfileID, outcomes map[CommandDefaultID]conditionOutcome) map[CommandID]struct{} {
	var result map[CommandID]struct{}
	for _, record := range model.DefaultsForParent(target) {
		if !grammarProfileApplies(profiles, target, record.meta.profile) {
			continue
		}
		outcome, ok := outcomes[record.meta.id]
		if !ok {
			panic("cli: completed Help analysis is missing a default outcome")
		}
		if outcome != conditionOutcomeSatisfied {
			continue
		}
		if result == nil {
			result = make(map[CommandID]struct{})
		}
		result[record.target] = struct{}{}
	}
	return result
}

func (op *invocation) selectHelpLocale(grammar grammarResult, values valueAnalysis) (Locale, error) {
	model := op.analysis.model
	selector := Locale("")
	if op.input.locale == "" {
		var err error
		selector, err = resolvedLocaleSelector(model, grammar, values)
		if err != nil {
			presentation := op.FrameworkPresentation()
			localeReport := payload{
				Presentation: presentation,
				Diagnostics: []diagnostic{{
					Code:             string(DiagnosticInvalidValue),
					Message:          "invalid locale selector",
					FrameworkMessage: true,
				}},
			}
			failure := retainDiagnosticFailure(localeReport, err)
			return "", failure
		}
	}
	application := model.Application()
	locale, err := selectEffectiveLocale(string(op.input.locale), string(selector), application.localization.source)
	if err != nil {
		presentation := op.FrameworkPresentation()
		localeReport := payload{
			Presentation: presentation,
			Diagnostics: []diagnostic{{
				Code:             string(DiagnosticInvalidValue),
				Message:          "invalid invocation locale",
				FrameworkMessage: true,
			}},
		}
		failure := retainDiagnosticFailure(localeReport, err)
		return "", failure
	}
	return Locale(locale), nil
}

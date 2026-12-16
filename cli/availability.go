package cli

import (
	"cmp"
	"context"
	"maps"
	"slices"
)

// grammarSettlement owns one bounded grammar analysis's condition, profile and
// default settlement. A scanner embeds this owner for its scan lifetime;
// completion uses its own prefix/fork result and cursor lifetime instead.
// Token positions, dialects, frontiers and grammar views remain independent inputs.
type grammarSettlement struct {
	ctx       context.Context //nolint:containedctx // Bounded grammar settlement lifetime.
	operation *invocation
	analysis  *branch
	grammar   *grammarResult
	demands   grammarDemands
	// establishedOnly prevents a detached recognition probe from demanding work.
	establishedOnly bool
}

// effectiveScope exposes one operation's selected-profile and lifecycle grammar
// through bounded namespace reads. It never reconstructs a complete GrammarModel;
// the underlying application grammar facet is captured at one accepted-provider
// generation so parser caches cannot cross publication frontiers.
func effectiveGrammarScope(operation *invocation, analysis *branch, model grammarView, selected map[CommandID]GrammarProfileID) grammarView {
	var generation int
	if analysis != nil && analysis.model != nil {
		if captured, ok := analysis.model.GrammarGeneration(model); ok {
			generation = captured
		}
	}
	return analysisEffectiveGrammar(operation, analysis, model, generation, selected)
}

// structuralAvailabilityAt settles one effective availability condition exactly
// once for this grammar operation. Unsatisfied preserves declaration identity
// while disabling participation; blocked/unsupported is an analysis failure.
func (s *grammarSettlement) structuralAvailability(target conditionTarget, tokenIndex grammarTokenIndex) (bool, bool) {
	ctx, operation, analysis, grammar, materialize := s.ctx, s.operation, s.analysis, s.grammar, s.demands.condition
	policy, ok := analysis.model.availability(target, grammar.SelectedProfiles)
	if !ok {
		return true, true
	}
	for _, observation := range grammar.Conditions {
		if observation.Target == target && observation.Effect == ConditionEffectAvailability {
			switch observation.Outcome {
			case conditionOutcomeSatisfied:
				return true, true
			case conditionOutcomeUnsatisfied:
				return false, true
			default:
				return false, false
			}
		}
	}
	materialization := grammarConditionMaterialization{
		Outcome: conditionOutcomeUnsupported,
	}
	if materialize != nil && !s.establishedOnly {
		snapshot := grammarDemandSnapshot(*grammar)
		demand := grammarConditionDemand{
			Policy:  policy,
			Grammar: snapshot,
		}
		materialization = materialize(analysis, ctx, operation, demand)
	}
	outcome := materialization.Outcome
	observation := grammarConditionObservation{
		Target:  target,
		Effect:  ConditionEffectAvailability,
		Outcome: outcome,
	}
	grammar.Conditions = append(grammar.Conditions, observation)
	if outcome == conditionOutcomeSatisfied || outcome == conditionOutcomeUnsatisfied || materialization.SupplyBlocked {
		grammar.retainPrerequisiteFailure(operation, materialization.Err)
	}
	switch outcome {
	case conditionOutcomeSatisfied:
		return true, true
	case conditionOutcomeUnsatisfied:
		return false, true
	default:
		// Supply failure already has its callback-owned diagnostic. Preserve
		// the blocked observation without inventing a second grammar failure.
		if materialization.SupplyBlocked {
			return false, false
		}
		command := analysis.model.conditionOwner(target)
		issue := grammarIssue{
			Kind:            grammarIssueConditionEvaluation,
			TokenIndex:      tokenIndex,
			Command:         command,
			ConditionTarget: target,
			Err:             materialization.Err,
		}
		grammar.appendIssue(operation, issue)
		return false, false
	}
}

func (m *model) availability(target conditionTarget, selected map[CommandID]GrammarProfileID) (conditionPolicyRecord, bool) {
	owner := m.conditionOwner(target)
	if !owner.present() {
		return conditionPolicyRecord{}, false
	}
	active := selected[owner]
	matches := func(record conditionPolicyRecord) bool {
		if record.target != target || record.effect != ConditionEffectAvailability {
			return false
		}
		return !record.profile.present() || active == record.profile
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	for _, indexed := range m.base.conditionsByCommand[owner] {
		if matches(indexed.record) {
			return indexed.record, true
		}
	}
	for _, indexed := range m.conditionsByCommand[owner] {
		if matches(indexed.record) {
			return indexed.record, true
		}
	}
	return conditionPolicyRecord{}, false
}

func (s *grammarSettlement) commandAvailability(model grammarView, command CommandID, dialect dialect, token string, tokenIndex grammarTokenIndex) (grammarView, bool) {
	operation, analysis, grammar := s.operation, s.analysis, s.grammar
	// Settle only lexical competitors for this token. Each shortcut keeps its
	// canonical target path ordered so availability stops at the same first
	// unreachable command as ordinary canonical traversal.
	match := matchCommandChild(model, command, dialect, token)
	if !match.found {
		return model, true
	}

	entries := make(map[CommandEntryID]commandEntryGrammar, len(match.entries))
	for _, entry := range model.CommandEntries(command) {
		entries[entry.id] = entry
	}
	paths := make([][]CommandID, 0, len(match.entries))
	for _, id := range match.entries {
		entry, ok := entries[id]
		if !ok {
			issue := grammarIssue{
				Kind:       grammarIssueBlockedExplicitEntry,
				TokenIndex: tokenIndex,
				Command:    command,
				Entries:    match.entries,
			}
			grammar.appendIssue(operation, issue)
			return model, false
		}
		if entry.kind != CommandEntryShortcut {
			paths = append(paths, []CommandID{entry.target})
			continue
		}
		path, err := analysis.model.commandPath(model, command, entry.target)
		if err != nil || len(path.steps) == 0 {
			issue := grammarIssue{
				Kind:       grammarIssueBlockedExplicitEntry,
				TokenIndex: tokenIndex,
				Command:    command,
				Entries:    match.entries,
			}
			grammar.appendIssue(operation, issue)
			return model, false
		}
		commands := path.commands()
		paths = append(paths, commands)
	}
	if len(paths) == 0 {
		return model, true
	}

	states := make(map[CommandID]bool, len(paths))
	for _, path := range paths {
		enabled := true
		for _, target := range path {
			availabilityTarget := commandConditionTarget(target)
			targetEnabled, settled := s.structuralAvailability(availabilityTarget, tokenIndex)
			if !settled {
				return model, false
			}
			if !targetEnabled {
				enabled = false
				break
			}
		}
		terminal := path[len(path)-1]
		if previous, exists := states[terminal]; exists {
			states[terminal] = previous && enabled
		} else {
			states[terminal] = enabled
		}
	}
	availability := availabilityGrammar{
		base:     model,
		commands: states,
	}
	return availability, true
}

func addShortClusterCandidateFlags(candidateIDs map[FlagID]struct{}, cluster shortClusterMatch) {
	if !cluster.recognized {
		return
	}
	for _, member := range cluster.members {
		candidateIDs[member.flag.id] = struct{}{}
	}
	for _, flag := range cluster.candidateFlags {
		candidateIDs[flag] = struct{}{}
	}
}

func (s *grammarSettlement) flagAvailability(model grammarView, frontier selectedPathFlagFrontier, dialect dialect, token string, tokenIndex grammarTokenIndex, initial bool) (grammarView, bool) {
	if len(frontier.active) == 0 {
		return model, true
	}
	candidateIDs := make(map[FlagID]struct{})
	cluster := matchShortClusterFrontier(model, frontier, dialect, token, initial)
	addShortClusterCandidateFlags(candidateIDs, cluster)
	match := matchFlagsFrontier(model, frontier, dialect, token)
	if match.found {
		for _, flag := range match.candidateFlags {
			candidateIDs[flag] = struct{}{}
		}
	}
	if len(candidateIDs) == 0 {
		return model, true
	}
	// Demand competitors in selected-scope and declaration order. The map
	// establishes membership only; neither map iteration nor numeric identity
	// establishes which callback may run before a blocking failure.
	candidates := make([]flagRecord, 0, len(candidateIDs))
	for id := range candidateIDs {
		flag, ok := s.analysis.model.Flag(id)
		if !ok {
			panic("cli: lexical flag candidate has no declaration")
		}
		candidates = append(candidates, flag)
	}
	positions := make(map[CommandID]int, len(s.grammar.Selection.Path))
	for i, command := range s.grammar.Selection.Path {
		if _, present := positions[command]; !present {
			positions[command] = i + 1
		}
	}
	compareCandidates := func(left, right flagRecord) int {
		if left.command != right.command {
			return cmp.Compare(positions[left.command], positions[right.command])
		}
		return cmp.Compare(left.meta.position, right.meta.position)
	}
	slices.SortFunc(candidates, compareCandidates)
	states := make(map[FlagID]bool, len(candidates))
	for _, flag := range candidates {
		availabilityTarget := flagConditionTarget(flag.meta.id)
		enabled, settled := s.structuralAvailability(availabilityTarget, tokenIndex)
		if !settled {
			return model, false
		}
		states[flag.meta.id] = enabled
	}
	availability := availabilityGrammar{
		base:  model,
		flags: states,
	}
	return availability, true
}

func (s *grammarScanner) applyRequiredFlagAvailability(model grammarView, tokenIndex grammarTokenIndex) (grammarView, bool) {
	// Requiredness is itself a grammar consequence. An unused flag whose
	// availability is conditional must settle before missing-occurrence
	// diagnostics are emitted; an unavailable declaration is not a missing one.
	targets := make(map[FlagID]bool)
	for _, command := range s.requiredFlagPath() {
		for _, flag := range model.Flags(command) {
			if !flag.Enabled() || flag.occurrences.minimum == 0 {
				continue
			}
			availabilityTarget := flagConditionTarget(flag.id)
			enabled, settled := s.structuralAvailability(availabilityTarget, tokenIndex)
			if !settled {
				return model, false
			}
			targets[flag.id] = enabled
		}
	}
	if len(targets) == 0 {
		return model, true
	}
	available := availabilityGrammar{
		base:  model,
		flags: targets,
	}
	return available, true
}

func (s *grammarSettlement) argumentAvailability(model grammarView, command CommandID, tokenIndex grammarTokenIndex) (grammarView, bool) {
	formStates := make(map[ArgumentFormID]bool)
	termStates := make(map[ArgumentTermID]bool)
	for _, form := range model.ArgumentForms(command) {
		target := argumentFormConditionTarget(form.id)
		enabled, settled := s.structuralAvailability(target, tokenIndex)
		if !settled {
			return model, false
		}
		formStates[form.id] = enabled
		for _, term := range form.terms {
			termTarget := argumentTermConditionTarget(term.id)
			termEnabled, termSettled := s.structuralAvailability(termTarget, tokenIndex)
			if !termSettled {
				return model, false
			}
			termStates[term.id] = termEnabled
		}
	}
	if len(formStates) == 0 && len(termStates) == 0 {
		return model, true
	}
	result := availabilityGrammar{
		base:          model,
		argumentForms: formStates,
		argumentTerms: termStates,
	}
	return result, true
}

func flagAvailabilityProfiled(policy conditionPolicyRecord, flag FlagID) bool {
	if policy.effect != ConditionEffectAvailability {
		return false
	}
	if policy.target.Kind() != conditionTargetFlag || policy.target.Flag() != flag {
		return false
	}
	return policy.profile.present()
}

func (m *model) flagDependsOnProfile(flag FlagID) bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	record, ok := m.flags[flag]
	if !ok {
		record, ok = m.base.flags[flag]
	}
	if ok {
		for _, indexed := range m.base.conditionsByCommand[record.command] {
			if flagAvailabilityProfiled(indexed.record, flag) {
				return true
			}
		}
		for _, indexed := range m.conditionsByCommand[record.command] {
			if flagAvailabilityProfiled(indexed.record, flag) {
				return true
			}
		}
		return false
	}
	for _, policy := range m.base.conditionPolicies {
		if flagAvailabilityProfiled(policy, flag) {
			return true
		}
	}
	for _, entries := range m.conditionsByCommand {
		for _, indexed := range entries {
			if flagAvailabilityProfiled(indexed.record, flag) {
				return true
			}
		}
	}
	return false
}

func (m *model) profilePending(command CommandID, selected map[CommandID]GrammarProfileID) bool {
	if selected[command].present() {
		return false
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	return len(m.base.profilesByCommand[command]) != 0 || len(m.profilesByCommand[command]) != 0
}

func firstProfileSelector(profiles []grammarProfileRecord) ValueID {
	for _, profile := range profiles {
		if selector, ok := profile.Selector(); ok {
			return selector
		}
	}
	return ValueID(0)
}

func (m *model) profileSelector(command CommandID) ValueID {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if selector := firstProfileSelector(m.base.profilesByCommand[command]); selector.present() {
		return selector
	}
	return firstProfileSelector(m.profilesByCommand[command])
}

func (m *model) prefixCluster(cluster shortClusterMatch) (bool, bool) {
	if !cluster.recognized {
		return false, false
	}
	if len(cluster.ambiguous) != 0 || cluster.invalid {
		return true, true // Let the ordinary recognizer publish the exact rejection.
	}
	for _, member := range cluster.members {
		if m.flagDependsOnProfile(member.flag.id) || !profilePrefixFlagFixed(member.flag, member.spelling, member.suffix != "") {
			return false, true
		}
	}
	return true, true
}

func (m *model) prefixConsumes(model grammarView, path []CommandID, dialect dialect, token string) bool {
	if dialect.isEndOfOptions(token) {
		return false
	}
	if dialect.shortClustering == ShortFlagClusteringEnabled {
		cluster := matchShortCluster(model, path, dialect, token, false)
		if consumable, recognized := m.prefixCluster(cluster); recognized {
			return consumable
		}
	}
	match := matchFlag(model, path, dialect, token)
	if match.found && match.flag.id.present() && m.flagDependsOnProfile(match.flag.id) {
		return false
	}
	if !match.found || match.action.id.present() {
		return false
	}
	if match.ambiguous {
		return true // Structural ambiguity is diagnosed before profile selection.
	}
	return profilePrefixFlagFixed(match.flag, match.spelling, match.form == flagValueFormAssigned || match.form == flagValueFormJoined)
}

func profilePrefixFlagFixed(flag flagGrammar, spelling flagSpellingGrammar, attached bool) bool {
	if spelling.mode == FlagValueModeNone {
		return true
	}
	if spelling.mode == FlagValueModeOptional && !attached && clusterMemberContinues(spelling, "") {
		return true
	}
	if spelling.mode != FlagValueModeRequired && (spelling.mode != FlagValueModeOptional || !attached) {
		return false
	}
	if flag.tokenLanguageName != "" {
		return false
	}
	if _, ok := flag.Delimiter(); ok {
		return false
	}
	if _, ok := flag.Terminator(); ok {
		return false
	}
	minimum := flag.valuesPerOccurrence.minimum
	maximum, bounded := flag.valuesPerOccurrence.Maximum()
	if !bounded || minimum != maximum {
		return false
	}
	if attached {
		return minimum == 1
	}
	return true
}

// resolveGrammarProfile resolves the selector through the ordinary scalar
// candidate precedence using only the producer families authorized before
// profile-dependent ownership: already-owned explicit flag input, environment,
// and a static default. The resulting selector observation is stored as the
// operation dependency seed so downstream value analysis does not re-resolve it.
func (s *grammarSettlement) resolveProfile(model grammarView, command CommandID, tokenIndex grammarTokenIndex) bool {
	ctx, operation, branch, grammar := s.ctx, s.operation, s.analysis, s.grammar
	profiles := branch.model.GrammarProfilesForCommand(command)
	if len(profiles) == 0 {
		return true
	}
	if s.establishedOnly {
		return grammar.SelectedProfiles[command].present()
	}
	selector := firstProfileSelector(profiles)
	record, ok := branch.model.Destination(selector)
	if !ok {
		issue := grammarIssue{
			Kind:       grammarIssueProfileSelection,
			TokenIndex: tokenIndex,
			Command:    command,
		}
		grammar.appendIssue(operation, issue)
		return false
	}
	analysis := branch.dependencySnapshot()
	analysis.Unsupported = false
	selectedCommands := make(map[CommandID]struct{}, len(grammar.Selection.Path))
	for _, selectedCommand := range grammar.Selection.Path {
		selectedCommands[selectedCommand] = struct{}{}
	}
	include := map[ValueID]struct{}{selector: {}}
	builder := valuePlanBuilder{
		state:    branch,
		profiles: grammar.SelectedProfiles,
		selected: selectedCommands,
		include:  include,
		plans:    make(map[ValueID][]valueCandidatePlan),
		analysis: &analysis,
	}
	builder.addGrammar(ctx, model, *grammar)
	builder.addEnvironment(operation)
	node := prepareValueSettlementNode(record, grammar.SelectedProfiles, nil)
	nodes := []valueSettlementNode{node}
	settleValueDestinations(ctx, operation, branch, model, *grammar, nodes, builder.plans, &analysis)
	branch.replaceDependencyValues(analysis)
	resolution, ok := analysis.Destinations[selector]
	if analysis.Unsupported || !ok || resolution.State != destinationStateResolved {
		issue := grammarIssue{
			Kind:       grammarIssueProfileSelection,
			TokenIndex: tokenIndex,
			Command:    command,
		}
		grammar.appendIssue(operation, issue)
		return false
	}
	var selected, fallback GrammarProfileID
	for _, profile := range profiles {
		if profile.defaultCase {
			fallback = profile.meta.id
			continue
		}
		_, present := profile.Value()
		if present && profile.MatchesValue(resolution.Value) {
			selected = profile.meta.id
			break
		}
	}
	if !selected.present() {
		selected = fallback
	}
	if selected.present() {
		if grammar.SelectedProfiles == nil {
			grammar.SelectedProfiles = make(map[CommandID]GrammarProfileID)
		}
		grammar.SelectedProfiles[command] = selected
		return true
	}
	issue := grammarIssue{
		Kind:       grammarIssueProfileSelection,
		TokenIndex: tokenIndex,
		Command:    command,
	}
	grammar.appendIssue(operation, issue)
	return false
}

func grammarDemandSnapshot(result grammarResult) grammarResult {
	snapshot := result
	snapshot.input = result.input.prefix(len(result.input.args))
	snapshot.Selection.Path = append([]CommandID(nil), result.Selection.Path...)
	snapshot.Selection.Steps = append([]selectionStep(nil), result.Selection.Steps...)
	for index := range snapshot.Selection.Steps {
		snapshot.Selection.Steps[index].Commands = append([]CommandID(nil), result.Selection.Steps[index].Commands...)
	}
	snapshot.Ownership = append([]tokenOwnership(nil), result.Ownership...)
	snapshot.Occurrences = append([]flagOccurrence(nil), result.Occurrences...)
	for index := range snapshot.Occurrences {
		snapshot.Occurrences[index].ValueIndices = append([]int(nil), result.Occurrences[index].ValueIndices...)
	}
	snapshot.Issues = append([]grammarIssue(nil), result.Issues...)
	snapshot.prerequisiteFailures = slices.Clone(result.prerequisiteFailures)
	snapshot.diagnosticAdmission.ranges = maps.Clone(result.diagnosticAdmission.ranges)
	snapshot.Conditions = append([]grammarConditionObservation(nil), result.Conditions...)
	for index := range snapshot.Issues {
		snapshot.Issues[index].Entries = append([]CommandEntryID(nil), result.Issues[index].Entries...)
		snapshot.Issues[index].Actions = append([]ActionEntryID(nil), result.Issues[index].Actions...)
		snapshot.Issues[index].Flags = append([]FlagSpellingID(nil), result.Issues[index].Flags...)
		snapshot.Issues[index].FlagDeclarations = append([]FlagID(nil), result.Issues[index].FlagDeclarations...)
		snapshot.Issues[index].Forms = append([]ArgumentFormID(nil), result.Issues[index].Forms...)
	}
	snapshot.IncompleteNamespaces = append([]CommandID(nil), result.IncompleteNamespaces...)
	snapshot.SelectedProfiles = nil
	if len(result.SelectedProfiles) != 0 {
		snapshot.SelectedProfiles = make(map[CommandID]GrammarProfileID, len(result.SelectedProfiles))
		maps.Copy(snapshot.SelectedProfiles, result.SelectedProfiles)
	}
	snapshot.DefaultSelections = nil
	if len(result.DefaultSelections) != 0 {
		snapshot.DefaultSelections = make(map[CommandID]defaultSelection, len(result.DefaultSelections))
		for command, selection := range result.DefaultSelections {
			selection.Candidates = append([]CommandDefaultID(nil), selection.Candidates...)
			selection.Applicable = append([]CommandDefaultID(nil), selection.Applicable...)
			selection.Blocked = append([]CommandDefaultID(nil), selection.Blocked...)
			snapshot.DefaultSelections[command] = selection
		}
	}
	snapshot.DefaultConditions = nil
	if len(result.DefaultConditions) != 0 {
		snapshot.DefaultConditions = make(map[CommandDefaultID]conditionOutcome, len(result.DefaultConditions))
		maps.Copy(snapshot.DefaultConditions, result.DefaultConditions)
	}
	snapshot.Tokens = nil
	snapshot.Arguments = argumentAllocation{}
	snapshot.ArgumentForms = nil
	snapshot.tokenOverrides = nil
	return snapshot
}

func appendUniqueCommandID(values []CommandID, value CommandID) []CommandID {
	if slices.Contains(values, value) {
		return values
	}
	return append(values, value)
}

func cloneFlagOccurrence(occurrence *flagOccurrence) *flagOccurrence {
	if occurrence == nil {
		return nil
	}
	cloned := *occurrence
	cloned.ValueIndices = append([]int(nil), occurrence.ValueIndices...)
	return &cloned
}

func (s *grammarScanner) automaticHelp() {
	if s.operation == nil || s.result.Selection.ActionSelected() {
		return
	}
	actions, ok := s.analysis.model.IntrinsicActions()
	if !ok {
		return
	}
	help := actions.help
	if !help.Valid() {
		return
	}
	if help.disabled {
		return
	}
	if len(s.args) == 0 && help.whenEmpty {
		s.result.Selection.ActionKind = intrinsicActionHelp
		s.result.Selection.ActionTrigger = actionTriggerEmpty
		return
	}
	command, ok := s.analysis.model.Command(s.current)
	if !ok {
		return
	}
	if command.execution.Runnable() {
		return
	}
	s.result.Selection.ActionKind = intrinsicActionHelp
	s.result.Selection.ActionTrigger = actionTriggerStructural
}

func (s *grammarScanner) defaultNamespace(tokenIndex grammarTokenIndex) bool {
	if s.demands.namespace == nil {
		return true
	}
	if _, demanded := s.demandedNamespaces[s.current]; demanded {
		return true
	}
	if s.establishedOnly {
		return !s.analysis.model.hasApplicableProvider(s.current, s.result.SelectedProfiles)
	}
	if s.demandedNamespaces == nil {
		s.demandedNamespaces = make(map[CommandID]struct{})
	}
	s.demandedNamespaces[s.current] = struct{}{}
	snapshot := grammarDemandSnapshot(s.result)
	demand := grammarNamespaceDemand{
		Command: s.current,
		Grammar: snapshot,
	}
	state := s.demands.namespace(s.analysis, s.ctx, s.operation, demand)
	if state.Changed {
		refreshed, ok := s.analysis.model.EffectiveGrammar()
		if !ok {
			issue := grammarIssue{
				Kind:       grammarIssueMissingDialect,
				TokenIndex: tokenIndex,
				Command:    s.current,
			}
			s.appendIssue(issue)
			return false
		}
		s.model = refreshed
	}
	if state.Complete {
		return true
	}
	s.result.IncompleteNamespaces = appendUniqueCommandID(s.result.IncompleteNamespaces, s.current)
	return false
}

func (s *grammarScanner) settleDefaults(tokenIndex grammarTokenIndex) bool {
	for {
		if s.analysis.model.profilePending(s.current, s.result.SelectedProfiles) {
			view := effectiveGrammarScope(s.operation, s.analysis, s.model, s.result.SelectedProfiles)
			if !s.resolveProfile(view, s.current, tokenIndex) {
				return false
			}
		}

		if !s.defaultNamespace(tokenIndex) {
			return false
		}

		view := effectiveGrammarScope(s.operation, s.analysis, s.model, s.result.SelectedProfiles)
		next, selected := s.selectDefaultCommand(view, s.current, tokenIndex)
		if !selected {
			return false
		}
		if next == s.current {
			return true
		}
		s.current = next
	}
}

func cloneGrammarPrefix(prefix grammarPrefixResult) grammarPrefixResult {
	cloned := prefix
	cloned.Grammar = grammarDemandSnapshot(prefix.Grammar)
	if len(prefix.FlagOccurrences) != 0 {
		cloned.FlagOccurrences = make(map[FlagID]int, len(prefix.FlagOccurrences))
		maps.Copy(cloned.FlagOccurrences, prefix.FlagOccurrences)
	}
	cloned.PendingFlagValue = cloneFlagOccurrence(prefix.PendingFlagValue)
	return cloned
}

func (s *grammarScanner) recordUnevaluatedDefaults() {
	if _, exists := s.result.DefaultSelections[s.current]; exists {
		return
	}
	selection := defaultSelection{
		Status: defaultSelectionNotEvaluated,
	}
	for _, record := range s.analysis.model.DefaultsForParent(s.current) {
		if grammarProfileApplies(s.result.SelectedProfiles, s.current, record.meta.profile) {
			selection.Candidates = append(selection.Candidates, record.meta.id)
		}
	}
	if s.result.DefaultSelections == nil {
		s.result.DefaultSelections = make(map[CommandID]defaultSelection)
	}
	s.result.DefaultSelections[s.current] = selection
}

func (s *grammarSettlement) evaluateCommandDefaults(command CommandID) defaultSelection {
	ctx, operation, analysis, result, materialize := s.ctx, s.operation, s.analysis, s.grammar, s.demands.defaults
	if existing, ok := result.DefaultSelections[command]; ok {
		return existing
	}
	selection := defaultSelection{
		Status: defaultSelectionNone,
	}
	var supplyBlocked int
	for _, record := range analysis.model.DefaultsForParent(command) {
		if !grammarProfileApplies(result.SelectedProfiles, command, record.meta.profile) {
			continue
		}
		selection.Candidates = append(selection.Candidates, record.meta.id)
		outcome := conditionOutcomeSatisfied
		if _, conditional := record.Condition(); conditional {
			materialization := grammarConditionMaterialization{
				Outcome: conditionOutcomeUnsupported,
			}
			if materialize != nil && !s.establishedOnly {
				snapshot := grammarDemandSnapshot(*result)
				demand := grammarDefaultDemand{
					Default: record,
					Grammar: snapshot,
				}
				materialization = materialize(analysis, ctx, operation, demand)
			}
			outcome = materialization.Outcome
			if materialization.SupplyBlocked {
				supplyBlocked++
			}
			if materialization.Err != nil {
				selection.Failures = append(selection.Failures, materialization.Err)
			}
			if result.DefaultConditions == nil {
				result.DefaultConditions = make(map[CommandDefaultID]conditionOutcome)
			}
			result.DefaultConditions[record.meta.id] = outcome
		}
		switch outcome {
		case conditionOutcomeSatisfied:
			selection.Applicable = append(selection.Applicable, record.meta.id)
		case conditionOutcomeUnsatisfied:
		case conditionOutcomeBlocked, conditionOutcomeUnsupported, conditionOutcomeUnknown:
			selection.Blocked = append(selection.Blocked, record.meta.id)
		}
	}
	switch {
	case len(selection.Applicable) > 1:
		selection.Status = defaultSelectionAmbiguous
	case len(selection.Blocked) != 0:
		selection.Status = defaultSelectionBlocked
		selection.SupplyBlocked = supplyBlocked == len(selection.Blocked)
	case len(selection.Applicable) == 1:
		selection.Status = defaultSelectionSelected
		selection.Selected = selection.Applicable[0]
	default:
		selection.Status = defaultSelectionNone
	}
	if result.DefaultSelections == nil {
		result.DefaultSelections = make(map[CommandID]defaultSelection)
	}
	result.DefaultSelections[command] = selection
	return selection
}

func (s *grammarSettlement) selectDefaultCommand(model grammarView, command CommandID, tokenIndex grammarTokenIndex) (CommandID, bool) {
	operation, analysis, result := s.operation, s.analysis, s.grammar
	selection := s.evaluateCommandDefaults(command)
	switch selection.Status {
	case defaultSelectionNone:
		failures := joinOrdered(selection.Failures...)
		result.retainPrerequisiteFailure(operation, failures)
		return command, true
	case defaultSelectionAmbiguous:
		failures := joinOrdered(selection.Failures...)
		issue := grammarIssue{
			Kind:       grammarIssueAmbiguousDefault,
			TokenIndex: tokenIndex,
			Command:    command,
			Defaults:   append([]CommandDefaultID(nil), selection.Applicable...),
			Err:        failures,
		}
		result.appendIssue(operation, issue)
		return command, false
	case defaultSelectionBlocked:
		if selection.SupplyBlocked {
			failures := joinOrdered(selection.Failures...)
			result.retainPrerequisiteFailure(operation, failures)
			return command, false
		}
		failures := joinOrdered(selection.Failures...)
		issue := grammarIssue{
			Kind:       grammarIssueBlockedDefault,
			TokenIndex: tokenIndex,
			Command:    command,
			Defaults:   append([]CommandDefaultID(nil), selection.Blocked...),
			Err:        failures,
		}
		result.appendIssue(operation, issue)
		return command, false
	case defaultSelectionSelected:
		failures := joinOrdered(selection.Failures...)
		result.retainPrerequisiteFailure(operation, failures)
		record, ok := analysis.model.Default(selection.Selected)
		if !ok {
			issue := grammarIssue{
				Kind:       grammarIssueBlockedDefault,
				TokenIndex: tokenIndex,
				Command:    command,
				Defaults:   []CommandDefaultID{selection.Selected},
			}
			result.appendIssue(operation, issue)
			return command, false
		}
		next := record.target
		availabilityTarget := commandConditionTarget(next)
		enabled, settled := s.structuralAvailability(availabilityTarget, tokenIndex)
		if !settled {
			return command, false
		}
		if !enabled || !defaultTargetLifecycleCurrent(analysis, model, command, next) {
			selection.Status = defaultSelectionBlocked
			selection.Blocked = appendUniqueDefaultID(selection.Blocked, selection.Selected)
			selection.Selected = CommandDefaultID(0)
			result.DefaultSelections[command] = selection
			issue := grammarIssue{
				Kind:       grammarIssueBlockedDefault,
				TokenIndex: tokenIndex,
				Command:    command,
				Defaults:   []CommandDefaultID{record.meta.id},
			}
			result.appendIssue(operation, issue)
			return command, false
		}
		previous := command
		result.Selection.Selected = next
		result.Selection.Path = append(result.Selection.Path, next)
		result.Selection.Steps = append(result.Selection.Steps, selectionStep{
			Default:  record.meta.id,
			Commands: []CommandID{previous, next},
		})
		return next, true
	default:
		return command, false
	}
}

func appendUniqueDefaultID(values []CommandDefaultID, id CommandDefaultID) []CommandDefaultID {
	if slices.Contains(values, id) {
		return values
	}
	return append(values, id)
}

func defaultTargetLifecycleCurrent(analysis *branch, model grammarView, parent, target CommandID) bool {
	var found bool
	for _, entry := range model.CommandEntries(parent) {
		if entry.kind != CommandEntryCanonical || entry.target != target {
			continue
		}
		found = true
		switch commandEntryLifecycleState(analysis, entry.id) {
		case LifecycleStateCurrent, LifecycleStateDeprecated:
			return true
		case LifecycleStateUnknown,
			LifecycleStateNotIntroduced,
			LifecycleStateRemoved:
		}
	}
	return !found
}

func finalizedGrammarResult(args []string, result grammarResult) grammarResult {
	// A deferred form decision can establish an issue on earlier input than
	// an issue found while scanning. Project the established issues in input
	// order; stable order retains declaration order at the same boundary.
	compareIssues := func(left, right grammarIssue) int {
		leftIndex, leftPresent := left.TokenIndex.value()
		rightIndex, rightPresent := right.TokenIndex.value()
		if leftPresent != rightPresent {
			if leftPresent {
				return -1
			}
			return 1
		}
		return cmp.Compare(leftIndex, rightIndex)
	}
	slices.SortStableFunc(result.Issues, compareIssues)
	finalizeTokenObservations(args, &result)
	return result
}

func appendMissingFlagOccurrences(result *grammarResult, operation *invocation, model grammarView, path []CommandID, occurrences map[FlagID]int) {
	for _, command := range path {
		for _, flag := range model.Flags(command) {
			if !flag.Enabled() {
				continue
			}
			if occurrences[flag.id] >= flag.occurrences.minimum {
				continue
			}
			issue := grammarIssue{
				Kind:             grammarIssueMissingFlagOccurrence,
				Command:          command,
				FlagDeclarations: []FlagID{flag.id},
			}
			if !result.appendIssue(operation, issue) {
				return
			}
		}
	}
}

func (r *grammarResult) appendIssue(operation *invocation, issue grammarIssue) bool {
	// A deferred issue can precede an already-established issue in input order.
	// Retain both facts; the final projection selects the ordered diagnostics.
	r.Issues = append(r.Issues, issue)
	var count int
	if grammarIssueOwnsDiagnostic(issue) {
		count = 1
		if issue.Kind == grammarIssueRejectedArgumentForm {
			if rejections, ok := normalizedInputRejections(issue.Err); ok {
				count = len(rejections)
			}
		}
	}
	limit := operation.DiagnosticLimit()
	omitted := r.admitDiagnostics(limit, count)
	omitted = r.countPrerequisiteDiagnostics(operation, issue.Err) || omitted
	r.Truncated = r.Truncated || omitted
	return !omitted
}

// A decisive condition can retain a failed prerequisite without losing its
// established grammar truth. Such failures prevent frontend success but do
// not make subsequent dependency or lexical recognition unsupported.
func (r *grammarResult) retainPrerequisiteFailure(operation *invocation, failure error) {
	if failure == nil {
		return
	}
	r.prerequisiteFailures = append(r.prerequisiteFailures, failure)
	r.Truncated = r.countPrerequisiteDiagnostics(operation, failure) || r.Truncated
}

func (r *grammarResult) failed() bool {
	return len(r.Issues) != 0 || len(r.prerequisiteFailures) != 0
}

func (r *grammarResult) admitDiagnostics(limit, count int) bool {
	_, omitted := r.diagnosticAdmission.admit(limit, count)
	return omitted
}

// Count exact operation-owned diagnostic observations. A repeated settlement
// consumes no second recovery slot. Do not inspect application error methods.
func (r *grammarResult) countPrerequisiteDiagnostics(operation *invocation, failure error) bool {
	switch owned := failure.(type) { //nolint:errorlint // Exact private carriers only.
	case *orderedError:
		var omitted bool
		for _, child := range owned.errors {
			omitted = r.countPrerequisiteDiagnostics(operation, child) || omitted
		}
		return omitted
	case *diagnosticFailureError:
		if owned.payload.Presentation != operation.FrameworkPresentation() {
			return false
		}
		limit := operation.DiagnosticLimit()
		_, repeated, omitted := r.diagnosticAdmission.observe(limit, owned)
		if repeated {
			return false
		}
		return r.countPrerequisiteDiagnostics(operation, owned.cause) || owned.payload.Truncated || omitted
	default:
		return false
	}
}

// Form materialization failure is a grammar status, not a parser failure.
// The domain or dependency owner publishes its own diagnostic and cause.
func grammarIssueOwnsDiagnostic(issue grammarIssue) bool {
	return issue.Kind != grammarIssueArgumentFormFailure || issue.Err != nil
}

func grammarDiagnosticLimitReached(result *grammarResult, limit int) bool {
	return limit > 0 && result.diagnosticAdmission.count >= limit
}

func claimToken(result *grammarResult, index int, ownership tokenOwnership) {
	if index < 0 || index >= len(result.Ownership) {
		panic("invocation: token ownership index out of range")
	}
	if result.Ownership[index].Role != tokenRoleUnowned {
		panic("invocation: token ownership assigned twice")
	}
	ownership.Origin = result.Ownership[index].Origin
	result.Ownership[index] = ownership
}

func (d dialect) isEndOfOptions(token string) bool {
	return slices.Contains(d.endOfOptions, token)
}

func finalizeTokenObservations(args []string, result *grammarResult) {
	observations := make([]tokenObservation, 0, len(result.Ownership))
	for index, ownership := range result.Ownership {
		if override := result.tokenOverrides[index]; len(override) != 0 {
			observations = append(observations, override...)
			continue
		}
		text := args[index]
		observation := tokenObservation{
			Text:          text,
			Origin:        ownership.Origin,
			PhysicalIndex: index,
			Start:         0,
			End:           len(text),
			Ownership:     ownership,
		}
		observations = append(observations, observation)
	}
	result.Tokens = observations
	result.tokenOverrides = nil
}

type lifecycleOwner struct {
	index int
	state LifecycleState
	life  ReleaseLifecycle
}

// lifecycleOwnedCommandGrammar applies the release-time temporal owner rule only
// to one command lexical namespace after profile selection. Inactive winning
// owners remain present so recognition can emit precise lifecycle diagnostics.
func lifecycleOwnedCommandGrammar(analysis *branch, model grammarView, selected map[CommandID]GrammarProfileID, command CommandID) ([]commandEntryGrammar, []actionCommandGrammar) {
	if analysis == nil || model == nil {
		return nil, nil
	}
	dialect, ok := selectedGrammarDialect(model, selected, command)
	if !ok {
		return nil, nil
	}
	mode := dialect.commandNormalization
	type member struct {
		entry   *commandEntryGrammar
		action  *actionCommandGrammar
		life    ReleaseLifecycle
		missing bool
	}
	groups := make(map[string][]member)
	entries := model.CommandEntries(command)
	canonicalLifecycles := analysis.model.canonicalLifecycles(entries)
	profileEntries := make([]commandEntryGrammar, 0, len(entries))
	for i := range entries {
		if entries[i].profile.present() && selected[command] != entries[i].profile {
			continue
		}
		profileEntries = append(profileEntries, entries[i])
	}
	actions := model.ActionCommands(command)
	for i := range profileEntries {
		name, valid := normalizeName(mode, profileEntries[i].name)
		if !valid {
			continue
		}
		life, ok := analysis.model.entryLifecycle(model, profileEntries[i], canonicalLifecycles)
		groups[name] = append(groups[name], member{
			entry:   &profileEntries[i],
			life:    life,
			missing: !ok,
		})
	}
	for i := range actions {
		name, valid := normalizeName(mode, actions[i].name)
		if !valid {
			continue
		}
		actionLife := actionLifecycle(analysis, actions[i].id)
		groupMember := member{
			action: &actions[i],
			life:   actionLife,
		}
		groups[name] = append(groups[name], groupMember)
	}
	entryKeep := make(map[CommandEntryID]struct{})
	actionKeep := make(map[ActionEntryID]struct{})
	for _, group := range groups {
		owners := make([]lifecycleOwner, 0, len(group))
		for i, item := range group {
			state := LifecycleStateUnknown
			if !item.missing {
				release := analysis.model.Application().release
				state, _ = evaluateLifecycle(release, item.life, "")
			}
			owner := lifecycleOwner{
				index: i,
				state: state,
				life:  item.life,
			}
			owners = append(owners, owner)
		}
		release := analysis.model.Application().release
		for _, index := range chooseLifecycleOwners(release, owners) {
			item := group[index]
			if item.entry != nil {
				entryKeep[item.entry.id] = struct{}{}
			} else {
				actionKeep[item.action.id] = struct{}{}
			}
		}
	}
	keptEntries := make([]commandEntryGrammar, 0, len(profileEntries))
	for _, entry := range profileEntries {
		if _, ok := entryKeep[entry.id]; ok {
			keptEntries = append(keptEntries, entry)
		}
	}
	keptActions := make([]actionCommandGrammar, 0, len(actions))
	for _, action := range actions {
		if _, ok := actionKeep[action.id]; ok {
			keptActions = append(keptActions, action)
		}
	}
	return keptEntries, keptActions
}

// lifecycleOwnedFlagGrammar applies the same lexical-owner rule to one
// command's flag spelling/action namespace.
func lifecycleOwnedFlagGrammar(analysis *branch, model grammarView, selected map[CommandID]GrammarProfileID, command CommandID) ([]flagGrammar, []semanticActionFlagGrammar) {
	if analysis == nil || model == nil {
		return nil, nil
	}
	dialect, ok := selectedGrammarDialect(model, selected, command)
	if !ok {
		return nil, nil
	}
	mode := dialect.flagNormalization
	type member struct {
		spelling *flagSpellingGrammar
		action   *semanticActionFlagGrammar
		life     ReleaseLifecycle
	}
	groups := make(map[string][]member)
	flags := model.Flags(command)
	profileFlags := make([]flagGrammar, 0, len(flags))
	for _, flag := range flags {
		if flag.profile.present() && selected[command] != flag.profile {
			continue
		}
		profileFlags = append(profileFlags, flag)
	}
	for fi := range profileFlags {
		spellings := profileFlags[fi].spellings
		for si := range spellings {
			name, valid := normalizeName(mode, spellings[si].text)
			if !valid {
				continue
			}
			life := effectiveFlagSpellingLifecycle(analysis, profileFlags[fi].id, spellings[si].id)
			groups[name] = append(groups[name], member{
				spelling: &spellings[si],
				life:     life,
			})
		}
	}
	actions := model.ActionFlags(command)
	for i := range actions {
		name, valid := normalizeName(mode, actions[i].text)
		if !valid {
			continue
		}
		life := actionLifecycle(analysis, actions[i].id)
		groups[name] = append(groups[name], member{
			action: &actions[i],
			life:   life,
		})
	}
	spellingKeep := make(map[FlagSpellingID]struct{})
	actionKeep := make(map[ActionEntryID]struct{})
	for _, group := range groups {
		owners := make([]lifecycleOwner, 0, len(group))
		for i, item := range group {
			application := analysis.model.Application()
			state, _ := evaluateLifecycle(application.release, item.life, "")
			owner := lifecycleOwner{
				index: i,
				state: state,
				life:  item.life,
			}
			owners = append(owners, owner)
		}
		application := analysis.model.Application()
		for _, index := range chooseLifecycleOwners(application.release, owners) {
			item := group[index]
			if item.spelling != nil {
				spellingKeep[item.spelling.id] = struct{}{}
			} else {
				actionKeep[item.action.id] = struct{}{}
			}
		}
	}
	keptFlags := make([]flagGrammar, 0, len(profileFlags))
	for _, flag := range profileFlags {
		var spellings []flagSpellingGrammar
		for _, spelling := range flag.spellings {
			if _, ok := spellingKeep[spelling.id]; ok {
				spellings = append(spellings, spelling)
			}
		}
		if len(spellings) != 0 {
			flag.spellings = spellings
			keptFlags = append(keptFlags, flag)
		}
	}
	keptActions := make([]semanticActionFlagGrammar, 0, len(actions))
	for _, action := range actions {
		if _, ok := actionKeep[action.id]; ok {
			keptActions = append(keptActions, action)
		}
	}
	return keptFlags, keptActions
}

func selectedGrammarDialect(model grammarView, selected map[CommandID]GrammarProfileID, command CommandID) (dialect, bool) {
	if profile := selected[command]; profile.present() {
		if dialect, ok := model.ProfileDialect(profile); ok {
			return dialect, true
		}
	}
	return model.Dialect(command)
}

func chooseLifecycleOwners(scheme ReleaseScheme, owners []lifecycleOwner) []int {
	if len(owners) <= 1 {
		if len(owners) == 1 {
			return []int{owners[0].index}
		}
		return nil
	}
	var active, removed, future []lifecycleOwner
	for _, owner := range owners {
		switch owner.state {
		case LifecycleStateCurrent, LifecycleStateDeprecated:
			active = append(active, owner)
		case LifecycleStateRemoved:
			removed = append(removed, owner)
		case LifecycleStateNotIntroduced:
			future = append(future, owner)
		default:
			active = append(active, owner) // invalid should have been rejected; preserve ambiguity fail-closed.
		}
	}
	if len(active) != 0 {
		return ownerIndices(active)
	}
	if len(removed) != 0 {
		compareRemoved := func(left, right lifecycleOwner) int {
			return -compareReleaseBoundary(scheme, left.life.RemovedIn, right.life.RemovedIn)
		}
		slices.SortStableFunc(removed, compareRemoved)
		best := removed[0]
		result := []int{best.index}
		for _, candidate := range removed[1:] {
			if compareReleaseBoundary(scheme, candidate.life.RemovedIn, best.life.RemovedIn) == 0 {
				result = append(result, candidate.index)
			}
		}
		return result
	}
	compareFuture := func(left, right lifecycleOwner) int {
		return compareReleaseBoundary(scheme, left.life.IntroducedIn, right.life.IntroducedIn)
	}
	slices.SortStableFunc(future, compareFuture)
	if len(future) == 0 {
		return nil
	}
	best := future[0]
	result := []int{best.index}
	for _, candidate := range future[1:] {
		if compareReleaseBoundary(scheme, candidate.life.IntroducedIn, best.life.IntroducedIn) == 0 {
			result = append(result, candidate.index)
		}
	}
	return result
}

func ownerIndices(values []lifecycleOwner) []int {
	result := make([]int, len(values))
	for i, v := range values {
		result[i] = v.index
	}
	return result
}

func compareReleaseBoundary(scheme ReleaseScheme, left, right string) int {
	if left == right {
		return 0
	}
	if left == "" {
		return -1
	}
	if right == "" {
		return 1
	}
	cmp, err := scheme.compare(left, right)
	if err != nil {
		return 0
	}
	return cmp
}

func (m *model) entryLifecycle(view grammarView, entry commandEntryGrammar, canonicalLifecycles map[CommandID]ReleaseLifecycle) (ReleaseLifecycle, bool) {
	record, ok := m.CommandEntry(entry.id)
	if !ok {
		return ReleaseLifecycle{}, false
	}
	life := record.lifecycle
	switch entry.kind {
	case CommandEntryCanonical:
		return life, true
	case CommandEntryAlias:
		if canonical, ok := canonicalLifecycles[entry.target]; ok {
			release := m.Application().release
			return intersectEffectiveReleaseLifecycles(release, life, canonical), true
		}
		if canonical, ok := m.canonicalLifecycle(view, entry.target); ok {
			release := m.Application().release
			return intersectEffectiveReleaseLifecycles(release, life, canonical), true
		}
		return ReleaseLifecycle{}, false
	case CommandEntryShortcut:
		path, err := m.commandPath(view, entry.parent, entry.target)
		if err != nil || len(path.steps) == 0 {
			return ReleaseLifecycle{}, false
		}
		release := m.Application().release
		canonical := path.lifecycle(release)
		return intersectEffectiveReleaseLifecycles(release, life, canonical), true
	default:
		return ReleaseLifecycle{}, false
	}
}

func (m *model) canonicalLifecycles(entries []commandEntryGrammar) map[CommandID]ReleaseLifecycle {
	result := make(map[CommandID]ReleaseLifecycle)
	for _, entry := range entries {
		if entry.kind != CommandEntryCanonical {
			continue
		}
		if _, exists := result[entry.target]; exists {
			continue
		}
		if record, ok := m.CommandEntry(entry.id); ok {
			result[entry.target] = record.lifecycle
		}
	}
	return result
}

func (m *model) canonicalLifecycle(view grammarView, target CommandID) (ReleaseLifecycle, bool) {
	if view == nil {
		return ReleaseLifecycle{}, false
	}
	command, ok := m.Command(target)
	if !ok {
		return ReleaseLifecycle{}, false
	}
	parent, ok := command.Parent()
	if !ok {
		return ReleaseLifecycle{}, false
	}
	for _, entry := range view.CommandEntries(parent) {
		if entry.target == target && entry.kind == CommandEntryCanonical {
			if record, exists := m.CommandEntry(entry.id); exists {
				return record.lifecycle, true
			}
		}
	}
	return ReleaseLifecycle{}, false
}

func actionLifecycle(analysis *branch, id ActionEntryID) ReleaseLifecycle {
	if r, ok := analysis.model.ActionEntry(id); ok {
		return r.lifecycle
	}
	return ReleaseLifecycle{}
}

func effectiveFlagSpellingLifecycle(analysis *branch, flag FlagID, spelling FlagSpellingID) ReleaseLifecycle {
	fr, fok := analysis.model.Flag(flag)
	sr, sok := analysis.model.FlagSpelling(spelling)
	if !fok || !sok {
		return ReleaseLifecycle{}
	}
	application := analysis.model.Application()
	return intersectEffectiveReleaseLifecycles(application.release, fr.lifecycle, sr.lifecycle)
}

func commandEntryLifecycleState(analysis *branch, id CommandEntryID) LifecycleState {
	grammar, ok := analysis.model.EffectiveGrammar()
	if !ok {
		return LifecycleStateUnknown
	}
	record, ok := analysis.model.CommandEntry(id)
	if !ok {
		return LifecycleStateUnknown
	}
	for _, entry := range grammar.CommandEntries(record.parent) {
		if entry.id == id {
			life, ok := analysis.model.entryLifecycle(grammar, entry, nil)
			if !ok {
				return LifecycleStateUnknown
			}
			release := analysis.model.Application().release
			state, _ := evaluateLifecycle(release, life, "")
			return state
		}
	}
	return LifecycleStateUnknown
}

func actionEntryLifecycleState(analysis *branch, id ActionEntryID) LifecycleState {
	application := analysis.model.Application()
	life := actionLifecycle(analysis, id)
	state, _ := evaluateLifecycle(application.release, life, "")
	return state
}

func flagSpellingLifecycleState(analysis *branch, flag FlagID, spelling FlagSpellingID) LifecycleState {
	application := analysis.model.Application()
	life := effectiveFlagSpellingLifecycle(analysis, flag, spelling)
	state, _ := evaluateLifecycle(application.release, life, "")
	return state
}

func argumentFormLifecycleState(analysis *branch, id ArgumentFormID) LifecycleState {
	if r, ok := analysis.model.ArgumentForm(id); ok {
		application := analysis.model.Application()
		state, _ := evaluateLifecycle(application.release, r.lifecycle, "")
		return state
	}
	return LifecycleStateUnknown
}

func argumentTermLifecycleState(analysis *branch, id ArgumentTermID) LifecycleState {
	if r, ok := analysis.model.ArgumentTerm(id); ok {
		application := analysis.model.Application()
		state, _ := evaluateLifecycle(application.release, r.lifecycle, "")
		return state
	}
	return LifecycleStateUnknown
}

func commandMatchLifecycleIssue(analysis *branch, match childMatch) grammarIssueKind {
	state := LifecycleStateCurrent
	switch {
	case match.lifecycleKnown:
		state = match.lifecycle
	case match.action.present():
		state = actionEntryLifecycleState(analysis, match.action)
	case match.entry.id.present():
		state = commandEntryLifecycleState(analysis, match.entry.id)
	}
	switch state {
	case LifecycleStateNotIntroduced:
		return grammarIssueNotIntroducedCommand
	case LifecycleStateRemoved:
		return grammarIssueRemovedCommand
	case LifecycleStateUnknown:
		return grammarIssueBlockedExplicitEntry
	default:
		return grammarIssueNone
	}
}

func flagMatchLifecycleIssue(analysis *branch, match flagMatch) grammarIssueKind {
	if match.action.id.present() {
		switch actionEntryLifecycleState(analysis, match.action.id) {
		case LifecycleStateNotIntroduced:
			return grammarIssueNotIntroducedFlag
		case LifecycleStateRemoved:
			return grammarIssueRemovedFlag
		default:
			return grammarIssueNone
		}
	}
	return flagSpellingLifecycleIssue(analysis, match.flag.id, match.spelling.id)
}

func flagSpellingLifecycleIssue(analysis *branch, flag FlagID, spelling FlagSpellingID) grammarIssueKind {
	switch flagSpellingLifecycleState(analysis, flag, spelling) {
	case LifecycleStateNotIntroduced:
		return grammarIssueNotIntroducedFlag
	case LifecycleStateRemoved:
		return grammarIssueRemovedFlag
	default:
		return grammarIssueNone
	}
}

func unavailableArgumentLifecycleIssue(analysis *branch, forms []argumentFormGrammar, ids []ArgumentFormID) (grammarIssueKind, ArgumentTermID) {
	selected := make(map[ArgumentFormID]struct{}, len(ids))
	for _, id := range ids {
		selected[id] = struct{}{}
	}
	kind := grammarIssueNone
	var exactTerm ArgumentTermID
	var inactiveTerms int
	for _, form := range forms {
		if _, ok := selected[form.id]; !ok {
			continue
		}
		state := argumentFormLifecycleState(analysis, form.id)
		if state == LifecycleStateCurrent || state == LifecycleStateDeprecated {
			state = LifecycleStateUnknown
			for _, term := range form.terms {
				termState := argumentTermLifecycleState(analysis, term.id)
				if termState == LifecycleStateNotIntroduced ||
					termState == LifecycleStateRemoved {
					if state == LifecycleStateUnknown {
						state = termState
					} else if state != termState {
						// A mixed unavailable form has no singular lifecycle class.
						return grammarIssueNone, 0
					}
					inactiveTerms++
					exactTerm = term.id
				}
			}
		}
		var candidate grammarIssueKind
		switch state {
		case LifecycleStateNotIntroduced:
			candidate = grammarIssueNotIntroducedArgument
		case LifecycleStateRemoved:
			candidate = grammarIssueRemovedArgument
		default:
			return grammarIssueNone, 0
		}
		if kind == grammarIssueNone {
			kind = candidate
		} else if kind != candidate {
			return grammarIssueNone, 0
		}
	}
	if len(ids) != 1 || inactiveTerms != 1 {
		exactTerm = 0
	}
	return kind, exactTerm
}

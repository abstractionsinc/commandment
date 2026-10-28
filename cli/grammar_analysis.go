package cli

import (
	"context"
	"maps"
)

type grammarTokenIndex struct {
	index int
	set   bool
}

func grammarTokenAt(index int) grammarTokenIndex {
	if index < 0 {
		panic("invocation: negative grammar token index")
	}
	return grammarTokenIndex{
		index: index,
		set:   true,
	}
}

func (index grammarTokenIndex) present() bool { return index.set }

func (index grammarTokenIndex) value() (int, bool) { return index.index, index.set }

type grammarScanMode uint8

const (
	grammarScanComplete grammarScanMode = iota
	grammarScanPrefix
	grammarScanStreaming
)

type tokenScanFlow uint8

const (
	tokenScanFallThrough tokenScanFlow = iota
	tokenScanContinue
	tokenScanStop
)

type grammarDemands struct {
	namespace grammarNamespaceDemandFunc
	condition grammarConditionDemandFunc
	defaults  grammarDefaultDemandFunc
}

// standardGrammarDemands is immutable package data; callers copy it before customization.
var standardGrammarDemands = grammarDemands{ //nolint:gochecknoglobals // Intentional immutable package data.
	namespace: (*invocation).materializeGrammarNamespaceAt,
	condition: (*invocation).evaluateGrammarConditionAt,
	defaults:  (*invocation).evaluateDefaultCommandAt,
}

// analyzeGrammar performs command/flag recognition, fixed positional
// allocation, and the conversion-aware form classification required to commit
// one positional form. Conversion cannot revise the structural allocations.
func analyzeGrammar(ctx context.Context, operation *invocation) grammarResult {
	if operation == nil {
		panic("invocation: nil operation")
	}
	return analyzeGrammarAt(ctx, operation, operation.Args(), grammarDemands{}, nil)
}

func analyzeCommittedGrammar(ctx context.Context, operation *invocation) (grammarResult, error) {
	if operation == nil || operation.analysis == nil {
		panic("invocation: nil committed grammar operation")
	}
	if _, err := settleResponseRange(ctx, operation, operation.analysis, 0, len(operation.analysis.args), grammarTokenIndex{}); err != nil {
		return grammarResult{}, err
	}
	if err := settleCommittedShortcuts(ctx, operation); err != nil {
		return grammarResult{}, err
	}
	result := analyzeGrammarAt(ctx, operation, operation.Args(), standardGrammarDemands, (*invocation).materializeGrammarValueLanguageAt)
	operation.EnableShortcutDefaults()
	return result, nil
}

func analyzeGrammarArguments(ctx context.Context, operation *invocation, args []string, demands grammarDemands, valueLanguages grammarValueLanguageDemandFunc) grammarResult {
	if operation == nil {
		panic("invocation: nil operation")
	}
	seed := operationDependencySeed(operation.analysis)
	defer storeOperationDependencySeed(operation.analysis, seed)
	return analyzeGrammarAt(ctx, operation, append([]string(nil), args...), demands, valueLanguages)
}

func analyzeGrammarPrefix(ctx context.Context, operation *invocation, argument int, demands grammarDemands) grammarPrefixResult {
	if operation == nil {
		panic("invocation: nil operation")
	}
	args := operation.Args()
	if argument < 0 || argument > len(args) {
		panic("invocation: grammar prefix argument out of range")
	}
	return analyzeGrammarPrefixArguments(ctx, operation, args[:argument], grammarTokenIndex{}, demands)
}

// analyzeGrammarArgumentsPrefix evaluates a detached provisional argument
// prefix. Completion may supply skipArgument when one cursor-owned incomplete
// token must remain structurally unowned while later fixed input is settled.
func analyzeGrammarArgumentsPrefix(ctx context.Context, operation *invocation, args []string, skipArgument grammarTokenIndex, demands grammarDemands) grammarPrefixResult {
	if operation == nil {
		panic("invocation: nil operation")
	}
	seed := operationDependencySeed(operation.analysis)
	defer storeOperationDependencySeed(operation.analysis, seed)
	detached := append([]string(nil), args...)
	if skipped, present := skipArgument.value(); present && skipped >= len(detached) {
		skipArgument = grammarTokenIndex{}
	}
	return analyzeGrammarPrefixArguments(ctx, operation, detached, skipArgument, demands)
}

// analyzeGrammarCompletionTail consumes the complete operation argument stream
// while leaving one incomplete cursor argument unowned. It exists so Completion
// can settle fixed input that follows the cursor through the ordinary recognizer
// without relocating that fixed input ahead of residual user input. Final
// positional allocation remains deferred.
func analyzeGrammarCompletionTail(ctx context.Context, operation *invocation, cursorArgument int, demands grammarDemands) grammarPrefixResult {
	if operation == nil {
		panic("invocation: nil operation")
	}
	seed := operationDependencySeed(operation.analysis)
	defer storeOperationDependencySeed(operation.analysis, seed)
	args := operation.Args()
	if cursorArgument < 0 || cursorArgument >= len(args) {
		panic("invocation: completion cursor argument out of range")
	}
	return analyzeGrammarPrefixArguments(ctx, operation, args, grammarTokenAt(cursorArgument), demands)
}

func analyzeGrammarPrefixArguments(ctx context.Context, operation *invocation, args []string, skipArgument grammarTokenIndex, demands grammarDemands) grammarPrefixResult {
	scanner := prepareGrammarScanner(ctx, operation, operation.analysis, args, skipArgument, demands)
	scanner.scan(grammarScanPrefix)
	return grammarPrefixFromScanner(scanner)
}

func terminalMissingFlagValue(issues []grammarIssue) bool {
	for _, issue := range issues {
		if issue.Kind == grammarIssueMissingFlagValue {
			return true
		}
	}
	return false
}

type grammarRescan struct {
	token        grammarTokenIndex
	conditionLen int
}

type grammarScanner struct {
	ctx       context.Context //nolint:containedctx // grammarScanner owns one bounded grammar scan lifetime.
	operation *invocation
	analysis  *analysisState
	args      []string
	demands   grammarDemands
	model     grammarView
	result    grammarResult

	current             CommandID
	flagsEnabled        bool
	genericEndOfOptions grammarTokenIndex
	route               grammarRoute
	occurrences         map[FlagID]int
	argumentFrontier    argumentFrontier
	actionIncompatible  grammarTokenIndex
	ownershipCertain    bool
	pendingFlagValue    *flagOccurrence
	demandedNamespaces  map[CommandID]struct{}
	index               int
	rescan              grammarRescan
	skipArgument        grammarTokenIndex

	flagFrontier      selectedPathFlagFrontier
	flagFrontierValid bool
}

func prepareGrammarScanner(ctx context.Context, operation *invocation, analysis *analysisState, args []string, skipArgument grammarTokenIndex, demands grammarDemands) *grammarScanner {
	if operation == nil || analysis == nil {
		panic("invocation: nil operation")
	}
	model, ok := analysis.effectiveModel.EffectiveGrammar()
	if !ok {
		panic("invocation: application model has no grammar")
	}
	scanner := &grammarScanner{
		ctx:       ctx,
		operation: operation,
		analysis:  analysis,
		args:      args,
		demands:   demands,
		model:     model,
		result: grammarResult{
			Selection: commandSelection{
				Root:     model.Root(),
				Selected: model.Root(),
				Path:     []CommandID{model.Root()},
			},
		},
		current:          model.Root(),
		flagsEnabled:     true,
		route:            grammarRouteSelecting,
		ownershipCertain: true,
		skipArgument:     skipArgument,
	}
	scanner.ensureOwnership()
	if enabled, settled := structuralAvailabilityAt(
		ctx,
		operation,
		analysis,
		&scanner.result,
		demands.condition,
		commandConditionTarget(scanner.current),
		grammarTokenIndex{},
	); !settled {
		scanner.ownershipCertain = false
	} else if !enabled {
		grammarIssueValue := grammarIssue{
			Kind: grammarIssueUnavailableCommand,

			Command:         scanner.current,
			ConditionTarget: commandConditionTarget(scanner.current),
		}
		appendGrammarIssue(&scanner.result, operation.input.limits.Diagnostics, grammarIssueValue)
		scanner.ownershipCertain = false
	}
	return scanner
}

func (scanner *grammarScanner) ensureOwnership() {
	if len(scanner.result.Ownership) >= len(scanner.args) {
		return
	}
	start := len(scanner.result.Ownership)
	scanner.result.Ownership = append(scanner.result.Ownership, make([]tokenOwnership, len(scanner.args)-start)...)
	for index := start; index < len(scanner.args); index++ {
		origin, _ := scanner.analysis.argumentOrigin(index)
		scanner.result.Ownership[index].Origin = origin.ID()
	}
}

func (scanner *grammarScanner) refreshOrigins() {
	for index := range scanner.result.Ownership {
		origin, ok := scanner.analysis.argumentOrigin(index)
		if ok {
			scanner.result.Ownership[index].Origin = origin.ID()
		}
	}
}

func cloneGrammarScannerResult(result grammarResult) grammarResult {
	cloned := grammarDemandSnapshot(result)
	if len(result.tokenOverrides) != 0 {
		cloned.tokenOverrides = make(map[int][]tokenObservation, len(result.tokenOverrides))
		for index, observations := range result.tokenOverrides {
			cloned.tokenOverrides[index] = append([]tokenObservation(nil), observations...)
		}
	}
	return cloned
}

func (scanner *grammarScanner) clone() grammarScanner {
	cloned := *scanner
	cloned.args = append([]string(nil), scanner.args...)
	cloned.result = cloneGrammarScannerResult(scanner.result)
	if len(scanner.occurrences) != 0 {
		cloned.occurrences = make(map[FlagID]int, len(scanner.occurrences))
		maps.Copy(cloned.occurrences, scanner.occurrences)
	}
	cloned.argumentFrontier = scanner.argumentFrontier.clone()
	cloned.pendingFlagValue = cloneFlagOccurrence(scanner.pendingFlagValue)
	cloned.flagFrontier = scanner.flagFrontier.clone()
	if len(scanner.demandedNamespaces) != 0 {
		cloned.demandedNamespaces = make(map[CommandID]struct{}, len(scanner.demandedNamespaces))
		for command := range scanner.demandedNamespaces {
			cloned.demandedNamespaces[command] = struct{}{}
		}
	}
	return cloned
}

type commandNamespaceSettlement struct {
	view              grammarView
	dialect           dialect
	match             childMatch
	namespaceComplete bool
	settled           bool
}

func (scanner *grammarScanner) settleCurrentCommandNamespace(view grammarView, dialect dialect, token string, matchChildPolicy func(grammarView, CommandID, dialect, string) childMatch) commandNamespaceSettlement {
	settlement := commandNamespaceSettlement{
		view:              view,
		dialect:           dialect,
		namespaceComplete: true,
		settled:           true,
	}
	settlement.view, settlement.settled = applyCommandAvailabilityAt(scanner.ctx, scanner.operation, scanner.analysis, &scanner.result, scanner.demands.condition, settlement.view, scanner.current, settlement.dialect, token, grammarTokenAt(scanner.index))
	if !settlement.settled {
		return settlement
	}
	settlement.match = matchChildPolicy(settlement.view, scanner.current, settlement.dialect, token)
	if scanner.demands.namespace == nil {
		return settlement
	}
	providers := effectiveProviderRecords(scanner.analysis.effectiveModel.ProvidersForParent(scanner.current), scanner.current, scanner.result.SelectedProfiles)
	if len(providers) == 0 {
		return settlement
	}
	if _, alreadyDemanded := scanner.demandedNamespaces[scanner.current]; alreadyDemanded {
		return settlement
	}
	if scanner.demandedNamespaces == nil {
		scanner.demandedNamespaces = make(map[CommandID]struct{})
	}
	scanner.demandedNamespaces[scanner.current] = struct{}{}
	materialization := scanner.demands.namespace(scanner.operation, scanner.ctx, scanner.analysis, grammarNamespaceDemand{
		Command: scanner.current,
		Grammar: grammarDemandSnapshot(scanner.result),
	})
	settlement.namespaceComplete = materialization.Complete
	if !materialization.Complete {
		scanner.result.IncompleteNamespaces = appendUniqueCommandID(scanner.result.IncompleteNamespaces, scanner.current)
	}
	if !materialization.Changed {
		return settlement
	}

	refreshed, ok := scanner.analysis.effectiveModel.EffectiveGrammar()
	if !ok {
		grammarIssueValue := grammarIssue{
			Kind:       grammarIssueMissingDialect,
			TokenIndex: grammarTokenAt(scanner.index),
			Command:    scanner.current,
		}
		appendGrammarIssue(&scanner.result, scanner.operation.input.limits.Diagnostics, grammarIssueValue)
		settlement.settled = false
		return settlement
	}
	scanner.model = refreshed
	scanner.flagFrontierValid = false
	source := grammarOperationSource{
		operation: scanner.operation,
		analysis:  scanner.analysis,
	}
	settlement.view = source.effectiveScope(refreshed, scanner.result.SelectedProfiles)
	settlement.dialect, ok = settlement.view.Dialect(scanner.current)
	if !ok {
		grammarIssueValue := grammarIssue{
			Kind:       grammarIssueMissingDialect,
			TokenIndex: grammarTokenAt(scanner.index),
			Command:    scanner.current,
		}
		appendGrammarIssue(&scanner.result, scanner.operation.input.limits.Diagnostics, grammarIssueValue)
		settlement.settled = false
		return settlement
	}
	settlement.view, settlement.settled = applyCommandAvailabilityAt(scanner.ctx, scanner.operation, scanner.analysis, &scanner.result, scanner.demands.condition, settlement.view, scanner.current, settlement.dialect, token, grammarTokenAt(scanner.index))
	if !settlement.settled {
		return settlement
	}
	settlement.match = matchChildPolicy(settlement.view, scanner.current, settlement.dialect, token)
	return settlement
}

func (scanner *grammarScanner) scanFlagToken(view grammarView, dialect dialect, mode grammarScanMode, conditionLenBeforeToken int) tokenScanFlow {
	var cluster shortClusterMatch
	if dialect.ShortClustering() == ShortFlagClusteringEnabled {
		cluster = matchShortClusterFrontier(view, scanner.flagFrontier, dialect, scanner.args[scanner.index])
	}
	if cluster.recognized {
		allowIncomplete := mode != grammarScanComplete
		plan, certain := planShortCluster(scanner.analysis, scanner.args, scanner.current, view, scanner.result.Selection.Path, dialect, scanner.index, cluster, scanner.occurrences, allowIncomplete)
		if !certain {
			if plan.issue.Kind != grammarIssueNone {
				appendGrammarIssue(&scanner.result, scanner.operation.input.limits.Diagnostics, plan.issue)
			}
			scanner.ownershipCertain = false
			return tokenScanStop
		}
		if mode == grammarScanStreaming && plan.pending {
			scanner.rescan = grammarRescan{
				token:        grammarTokenAt(scanner.index),
				conditionLen: conditionLenBeforeToken,
			}
			return tokenScanStop
		}
		scanner.commitShortCluster(plan)
		return tokenScanContinue
	}

	match := matchFlagSetsFrontier(view, scanner.flagFrontier, dialect, scanner.args[scanner.index])
	if match.ambiguous {
		grammarIssueValue := grammarIssue{
			Kind:       grammarIssueAmbiguousFlag,
			TokenIndex: grammarTokenAt(scanner.index),
			Command:    scanner.current,
			Flags:      match.candidates,
			Actions:    match.actions,
		}
		appendGrammarIssue(&scanner.result, scanner.operation.input.limits.Diagnostics, grammarIssueValue)
		scanner.ownershipCertain = false
		return tokenScanStop
	}
	if !match.found {
		return tokenScanFallThrough
	}
	if kind := flagMatchLifecycleIssue(scanner.analysis, match); kind != grammarIssueNone {
		grammarIssueValue := grammarIssue{
			Kind:       kind,
			TokenIndex: grammarTokenAt(scanner.index),
			Command:    scanner.current,
			Flags:      match.candidates,
			Actions:    match.actions,
		}
		appendGrammarIssue(&scanner.result, scanner.operation.input.limits.Diagnostics, grammarIssueValue)
		scanner.ownershipCertain = false
		return tokenScanStop
	}
	if !match.enabled {
		grammarIssueValue := grammarIssue{
			Kind:       grammarIssueUnavailableFlag,
			TokenIndex: grammarTokenAt(scanner.index),
			Command:    scanner.current,
			Flags:      match.candidates,
			Actions:    match.actions,
		}
		appendGrammarIssue(&scanner.result, scanner.operation.input.limits.Diagnostics, grammarIssueValue)
		scanner.ownershipCertain = false
		return tokenScanStop
	}
	if match.action.id.present() {
		ownership := tokenOwnership{
			Role:        tokenRoleAction,
			Command:     scanner.current,
			ActionEntry: match.action.id,
			Match:       match.match,
		}
		claimToken(&scanner.result, scanner.index, ownership)
		scanner.result.Selection.Action = match.action.id
		scanner.result.Selection.ActionKind = match.action.action
		firstPositional := firstIndex(scanner.argumentFrontier.indices)
		if scanner.route == grammarRouteArguments && firstPositional.present() && !scanner.actionIncompatible.present() {
			scanner.actionIncompatible = firstPositional
		}
		scanner.route = grammarRouteTerminalAction
		scanner.index++
		return tokenScanContinue
	}

	count := scanner.occurrences[match.flag.id]
	if maximum, bounded := match.flag.occurrences.Maximum(); bounded && count >= maximum {
		grammarIssueValue := grammarIssue{
			Kind:       grammarIssueTooManyFlagOccurrences,
			TokenIndex: grammarTokenAt(scanner.index),
			Command:    scanner.current,
			Flags:      []FlagSpellingID{match.spelling.id},
		}
		appendGrammarIssue(&scanner.result, scanner.operation.input.limits.Diagnostics, grammarIssueValue)
		scanner.ownershipCertain = false
		return tokenScanStop
	}
	occurrence, next, issue, issueIndex := planFlagOccurrence(scanner.args, scanner.index, scanner.current, view, scanner.result.Selection.Path, dialect, match)
	if issue == grammarIssueMissingFlagValue && mode != grammarScanComplete && next == len(scanner.args) {
		if mode == grammarScanStreaming {
			scanner.rescan = grammarRescan{
				token:        grammarTokenAt(scanner.index),
				conditionLen: conditionLenBeforeToken,
			}
			return tokenScanStop
		}
		occurrence.Occurrence = count
		scanner.claimFlagOccurrence(match, occurrence, count)
		scanner.pendingFlagValue = cloneFlagOccurrence(&occurrence)
		scanner.index = next
		return tokenScanContinue
	}
	if issue != grammarIssueNone {
		grammarIssueValue := grammarIssue{
			Kind:       issue,
			TokenIndex: issueIndex,
			Command:    scanner.current,
			Flags:      []FlagSpellingID{match.spelling.id},
		}
		if !appendGrammarIssue(&scanner.result, scanner.operation.input.limits.Diagnostics, grammarIssueValue) {
			scanner.ownershipCertain = false
			return tokenScanStop
		}
		if recoverableFlagOccurrenceIssue(issue, next, scanner.args, view, scanner.result.Selection.Path, dialect) {
			scanner.claimRejectedFlagOccurrence(match, occurrence, count)
			if grammarDiagnosticLimitReached(&scanner.result, scanner.operation.input.limits.Diagnostics) {
				scanner.result.Truncated = true
				scanner.ownershipCertain = false
				return tokenScanStop
			}
			scanner.index = next
			return tokenScanContinue
		}
		scanner.ownershipCertain = false
		return tokenScanStop
	}

	occurrence.Occurrence = count
	scanner.claimFlagOccurrence(match, occurrence, count)
	if occurrence.TerminatorIndex.present() {
		ownership := tokenOwnership{
			Role:         tokenRoleFlagTerminator,
			Command:      scanner.current,
			Flag:         match.flag.id,
			FlagSpelling: match.spelling.id,
			Destination:  match.flag.destination,
			Form:         match.form,
			Occurrence:   count,
		}
		if terminatorIndex, present := occurrence.TerminatorIndex.value(); present {
			claimToken(&scanner.result, terminatorIndex, ownership)
		}
	}
	if scanner.occurrences == nil {
		scanner.occurrences = make(map[FlagID]int)
	}
	scanner.occurrences[match.flag.id] = count + 1
	scanner.result.Occurrences = append(scanner.result.Occurrences, occurrence)
	scanner.index = next
	if grammarProfileSelectorAt(scanner.analysis, scanner.current) == match.flag.destination && grammarProfilePendingAt(scanner.analysis, scanner.current, scanner.result.SelectedProfiles) {
		if !resolveGrammarProfileAt(scanner.ctx, scanner.operation, scanner.analysis, &scanner.result, view, scanner.args, scanner.current, grammarTokenAt(occurrence.TokenIndex)) {
			scanner.ownershipCertain = false
			return tokenScanStop
		}
		scanner.flagFrontierValid = false
	}
	return tokenScanContinue
}

func (scanner *grammarScanner) commitShortCluster(plan shortClusterPlan) {
	index := scanner.index
	physicalOrigin, _ := scanner.analysis.argumentOrigin(index)
	observations := make([]tokenObservation, 0, len(plan.members))
	scanner.pendingFlagValue = nil
	lastMemberIndex := len(plan.members) - 1
	for memberIndex, planned := range plan.members {
		member := planned.member
		occurrence := planned.occurrence
		memberPending := plan.pending && memberIndex == lastMemberIndex
		if memberPending {
			pendingOccurrence := occurrence
			scanner.pendingFlagValue = cloneFlagOccurrence(&pendingOccurrence)
		}

		ownership := tokenOwnership{
			Role:         tokenRoleFlag,
			Command:      occurrence.Command,
			Flag:         member.flag.id,
			FlagSpelling: member.spelling.id,
			Destination:  member.flag.destination,
			Match:        nameMatchKindExact,
			Form:         occurrence.Form,
			Occurrence:   occurrence.Occurrence,
		}
		spanRefValue := spanRef{
			Source: scanner.operation.ArgumentSource(),
			Entry:  index,
			Start:  member.start,
			End:    member.end,
		}
		origin := scanner.operation.AddDerivedOrigin(spanRefValue, []originRef{physicalOrigin}, scanner.operation.originSensitive(physicalOrigin.ID()))
		ownership.Origin = origin.ID()
		observation := tokenObservation{
			Text:          member.spelling.text,
			Origin:        origin.ID(),
			PhysicalIndex: index,
			Start:         member.start,
			End:           member.end,
			Ownership:     ownership,
		}
		observations = append(observations, observation)
		if !memberPending {
			if scanner.occurrences == nil {
				scanner.occurrences = make(map[FlagID]int)
			}
			scanner.occurrences[member.flag.id] = occurrence.Occurrence + 1
			scanner.result.Occurrences = append(scanner.result.Occurrences, occurrence)
		}
		if memberIndex == 0 {
			physical := ownership
			physical.Origin = scanner.result.Ownership[index].Origin
			scanner.result.Ownership[index] = physical
		}
	}

	if scanner.result.tokenOverrides == nil {
		scanner.result.tokenOverrides = make(map[int][]tokenObservation)
	}
	scanner.result.tokenOverrides[index] = observations
	last := plan.members[len(plan.members)-1]
	if last.member.spelling.mode != FlagValueModeNone {
		occurrence := last.occurrence
		elementOffset := occurrence.separateValueElementOffset()
		for element, valueIndex := range occurrence.ValueIndices {
			ownership := tokenOwnership{
				Role:         tokenRoleFlagValue,
				Command:      occurrence.Command,
				Flag:         last.member.flag.id,
				FlagSpelling: last.member.spelling.id,
				Destination:  last.member.flag.destination,
				Form:         occurrence.Form,
				Occurrence:   occurrence.Occurrence,
				Element:      elementOffset + element,
			}
			claimToken(&scanner.result, valueIndex, ownership)
		}
		if occurrence.TerminatorIndex.present() {
			ownership := tokenOwnership{
				Role:         tokenRoleFlagTerminator,
				Command:      occurrence.Command,
				Flag:         last.member.flag.id,
				FlagSpelling: last.member.spelling.id,
				Destination:  last.member.flag.destination,
				Form:         occurrence.Form,
				Occurrence:   occurrence.Occurrence,
			}
			if terminatorIndex, present := occurrence.TerminatorIndex.value(); present {
				claimToken(&scanner.result, terminatorIndex, ownership)
			}
		}
	}
	scanner.index = plan.next
}

func (scanner *grammarScanner) claimFlagOccurrence(match flagMatch, occurrence flagOccurrence, count int) {
	ownership := tokenOwnership{
		Role:         tokenRoleFlag,
		Command:      scanner.current,
		Flag:         match.flag.id,
		FlagSpelling: match.spelling.id,
		Destination:  match.flag.destination,
		Match:        match.match,
		Form:         match.form,
		Occurrence:   count,
	}
	claimToken(&scanner.result, occurrence.TokenIndex, ownership)
	elementOffset := occurrence.separateValueElementOffset()
	for element, valueIndex := range occurrence.ValueIndices {
		valueOwnership := tokenOwnership{
			Role:         tokenRoleFlagValue,
			Command:      scanner.current,
			Flag:         match.flag.id,
			FlagSpelling: match.spelling.id,
			Destination:  match.flag.destination,
			Form:         match.form,
			Occurrence:   count,
			Element:      elementOffset + element,
		}
		claimToken(&scanner.result, valueIndex, valueOwnership)
	}
}

func (scanner *grammarScanner) claimRejectedFlagOccurrence(match flagMatch, occurrence flagOccurrence, count int) {
	ownership := tokenOwnership{
		Role:         tokenRoleFlag,
		Command:      scanner.current,
		Flag:         match.flag.id,
		FlagSpelling: match.spelling.id,
		Destination:  match.flag.destination,
		Match:        match.match,
		Occurrence:   count,
	}
	claimToken(&scanner.result, scanner.index, ownership)
	elementOffset := occurrence.separateValueElementOffset()
	for element, valueIndex := range occurrence.ValueIndices {
		valueOwnership := tokenOwnership{
			Role:         tokenRoleFlagValue,
			Command:      scanner.current,
			Flag:         match.flag.id,
			FlagSpelling: match.spelling.id,
			Destination:  match.flag.destination,
			Occurrence:   count,
			Element:      elementOffset + element,
		}
		claimToken(&scanner.result, valueIndex, valueOwnership)
	}
	if occurrence.TerminatorIndex.present() {
		terminatorOwnership := tokenOwnership{
			Role:         tokenRoleFlagTerminator,
			Command:      scanner.current,
			Flag:         match.flag.id,
			FlagSpelling: match.spelling.id,
			Destination:  match.flag.destination,
			Occurrence:   count,
		}
		terminatorIndex, _ := occurrence.TerminatorIndex.value()
		claimToken(&scanner.result, terminatorIndex, terminatorOwnership)
	}
}

func (scanner *grammarScanner) scanHelpPathToken(view grammarView, dialect dialect, token string) tokenScanFlow {
	settlement := scanner.settleCurrentCommandNamespace(view, dialect, token, matchCommandChild)
	if !settlement.settled {
		scanner.ownershipCertain = false
		return tokenScanStop
	}
	match := settlement.match
	if match.ambiguous {
		grammarIssueValue := grammarIssue{
			Kind:       grammarIssueAmbiguousName,
			TokenIndex: grammarTokenAt(scanner.index),
			Command:    scanner.current,
			Entries:    match.entries,
		}
		appendGrammarIssue(&scanner.result, scanner.operation.input.limits.Diagnostics, grammarIssueValue)
		scanner.ownershipCertain = false
		return tokenScanStop
	}
	if !match.found {
		if !settlement.namespaceComplete {
			scanner.ownershipCertain = false
			return tokenScanStop
		}
		grammarIssueValue := grammarIssue{
			Kind:       grammarIssueUnexpectedInput,
			TokenIndex: grammarTokenAt(scanner.index),
			Command:    scanner.current,
		}
		appendGrammarIssue(&scanner.result, scanner.operation.input.limits.Diagnostics, grammarIssueValue)
		scanner.ownershipCertain = false
		return tokenScanStop
	}
	if kind := commandMatchLifecycleIssue(scanner.analysis, match); kind != grammarIssueNone {
		grammarIssueValue := grammarIssue{
			Kind:       kind,
			TokenIndex: grammarTokenAt(scanner.index),
			Command:    scanner.current,
			Entries:    match.entries,
			Actions:    match.actions,
		}
		appendGrammarIssue(&scanner.result, scanner.operation.input.limits.Diagnostics, grammarIssueValue)
		scanner.ownershipCertain = false
		return tokenScanStop
	}
	if !match.enabled {
		grammarIssueValue := grammarIssue{
			Kind:       grammarIssueBlockedExplicitEntry,
			TokenIndex: grammarTokenAt(scanner.index),
			Command:    scanner.current,
			Entries:    match.entries,
		}
		appendGrammarIssue(&scanner.result, scanner.operation.input.limits.Diagnostics, grammarIssueValue)
		scanner.ownershipCertain = false
		return tokenScanStop
	}
	markDefaultsNotEvaluatedAt(scanner.analysis, &scanner.result, scanner.current)
	ownership := tokenOwnership{
		Role:         tokenRoleCommand,
		Command:      scanner.current,
		CommandEntry: match.entry.id,
		Match:        match.match,
	}
	claimToken(&scanner.result, scanner.index, ownership)
	previous := scanner.current
	contribution, ok := commandEntrySelectionPath(scanner.analysis, settlement.view, scanner.current, match.entry)
	if !ok {
		grammarIssueValue := grammarIssue{
			Kind:       grammarIssueBlockedExplicitEntry,
			TokenIndex: grammarTokenAt(scanner.index),
			Command:    scanner.current,
			Entries:    match.entries,
		}
		appendGrammarIssue(&scanner.result, scanner.operation.input.limits.Diagnostics, grammarIssueValue)
		scanner.ownershipCertain = false
		return tokenScanStop
	}
	scanner.current = match.entry.target
	scanner.result.Selection.Selected = scanner.current
	scanner.result.Selection.Path = append(scanner.result.Selection.Path, contribution...)
	if scanner.flagFrontierValid {
		for _, command := range contribution {
			scanner.flagFrontier.extend(settlement.view, command)
		}
	}
	stepCommands := make([]CommandID, 1, len(contribution)+1)
	stepCommands[0] = previous
	stepCommands = append(stepCommands, contribution...)
	selectionStepValue := selectionStep{
		Entry:    match.entry.id,
		Input:    scanner.result.Ownership[scanner.index].Origin,
		Commands: stepCommands,
	}
	scanner.result.Selection.Steps = append(scanner.result.Selection.Steps, selectionStepValue)
	scanner.index++
	return tokenScanContinue
}

func (scanner *grammarScanner) scanSelectingToken(view grammarView, dialect dialect, token string) tokenScanFlow {
	settlement := scanner.settleCurrentCommandNamespace(view, dialect, token, matchChild)
	if !settlement.settled {
		scanner.ownershipCertain = false
		return tokenScanStop
	}
	match := settlement.match
	if match.ambiguous {
		grammarIssueValue := grammarIssue{
			Kind:       grammarIssueAmbiguousName,
			TokenIndex: grammarTokenAt(scanner.index),
			Command:    scanner.current,
			Entries:    match.entries,
			Actions:    match.actions,
		}
		appendGrammarIssue(&scanner.result, scanner.operation.input.limits.Diagnostics, grammarIssueValue)
		scanner.ownershipCertain = false
		return tokenScanStop
	}
	if match.found {
		return scanner.acceptSelectingMatch(settlement.view, match)
	}
	if !settlement.namespaceComplete {
		scanner.ownershipCertain = false
		return tokenScanStop
	}
	next, selected := selectDefaultCommandAt(scanner.ctx, scanner.operation, scanner.analysis, &scanner.result, scanner.demands.defaults, scanner.demands.condition, settlement.view, scanner.current, grammarTokenAt(scanner.index))
	if !selected {
		scanner.ownershipCertain = false
		return tokenScanStop
	}
	if next == scanner.current {
		return tokenScanFallThrough
	}
	scanner.current = next
	if scanner.flagFrontierValid {
		scanner.flagFrontier.extend(settlement.view, scanner.current)
	}
	return tokenScanContinue
}

func (scanner *grammarScanner) acceptSelectingMatch(view grammarView, match childMatch) tokenScanFlow {
	if kind := commandMatchLifecycleIssue(scanner.analysis, match); kind != grammarIssueNone {
		grammarIssueValue := grammarIssue{
			Kind:       kind,
			TokenIndex: grammarTokenAt(scanner.index),
			Command:    scanner.current,
			Entries:    match.entries,
			Actions:    match.actions,
		}
		appendGrammarIssue(&scanner.result, scanner.operation.input.limits.Diagnostics, grammarIssueValue)
		scanner.ownershipCertain = false
		return tokenScanStop
	}
	if !match.enabled {
		grammarIssueValue := grammarIssue{
			Kind:       grammarIssueBlockedExplicitEntry,
			TokenIndex: grammarTokenAt(scanner.index),
			Command:    scanner.current,
			Entries:    match.entries,
			Actions:    match.actions,
		}
		appendGrammarIssue(&scanner.result, scanner.operation.input.limits.Diagnostics, grammarIssueValue)
		scanner.ownershipCertain = false
		return tokenScanStop
	}
	if match.action.present() {
		markDefaultsNotEvaluatedAt(scanner.analysis, &scanner.result, scanner.current)
		ownership := tokenOwnership{
			Role:        tokenRoleAction,
			Command:     scanner.current,
			ActionEntry: match.action,
			Match:       match.match,
		}
		claimToken(&scanner.result, scanner.index, ownership)
		scanner.result.Selection.Action = match.action
		scanner.result.Selection.ActionKind = match.actionKind
		scanner.index++
		scanner.route = grammarRouteTerminalAction
		if match.actionKind == intrinsicActionHelp {
			scanner.route = grammarRouteHelpPath
		}
		return tokenScanContinue
	}
	markDefaultsNotEvaluatedAt(scanner.analysis, &scanner.result, scanner.current)
	ownership := tokenOwnership{
		Role:         tokenRoleCommand,
		Command:      scanner.current,
		CommandEntry: match.entry.id,
		Match:        match.match,
	}
	claimToken(&scanner.result, scanner.index, ownership)
	previous := scanner.current
	contribution, ok := commandEntrySelectionPath(scanner.analysis, view, scanner.current, match.entry)
	if !ok {
		grammarIssueValue := grammarIssue{
			Kind:       grammarIssueBlockedExplicitEntry,
			TokenIndex: grammarTokenAt(scanner.index),
			Command:    scanner.current,
			Entries:    match.entries,
		}
		appendGrammarIssue(&scanner.result, scanner.operation.input.limits.Diagnostics, grammarIssueValue)
		scanner.ownershipCertain = false
		return tokenScanStop
	}
	scanner.current = match.entry.target
	scanner.result.Selection.Selected = scanner.current
	scanner.result.Selection.Path = append(scanner.result.Selection.Path, contribution...)
	if scanner.flagFrontierValid {
		for _, command := range contribution {
			scanner.flagFrontier.extend(view, command)
		}
	}
	stepCommands := make([]CommandID, 1, len(contribution)+1)
	stepCommands[0] = previous
	stepCommands = append(stepCommands, contribution...)
	selectionStepValue := selectionStep{
		Entry:    match.entry.id,
		Input:    scanner.result.Ownership[scanner.index].Origin,
		Commands: stepCommands,
	}
	scanner.result.Selection.Steps = append(scanner.result.Selection.Steps, selectionStepValue)
	scanner.index++
	return tokenScanContinue
}

func (scanner *grammarScanner) scan(mode grammarScanMode) {
	scanner.ensureOwnership()
scanLoop:
	for scanner.ownershipCertain && scanner.index < len(scanner.args) {
		if rescanIndex, pending := scanner.rescan.token.value(); pending && scanner.index == rescanIndex {
			if scanner.rescan.conditionLen <= len(scanner.result.Conditions) {
				scanner.result.Conditions = scanner.result.Conditions[:scanner.rescan.conditionLen]
			}
			scanner.rescan = grammarRescan{}
		}
		if skipped, present := scanner.skipArgument.value(); present && scanner.index == skipped {
			scanner.index++
			continue
		}
		view := grammarOperationSource{
			operation: scanner.operation,
			analysis:  scanner.analysis,
		}.effectiveScope(scanner.model, scanner.result.SelectedProfiles)
		dialect, ok := view.Dialect(scanner.current)
		if !ok {
			issue := grammarIssue{
				Kind:       grammarIssueMissingDialect,
				TokenIndex: grammarTokenAt(scanner.index),
				Command:    scanner.current,
			}
			appendGrammarIssue(&scanner.result, scanner.operation.input.limits.Diagnostics, issue)
			scanner.ownershipCertain = false
			break
		}
		token := scanner.args[scanner.index]
		conditionLenBeforeToken := len(scanner.result.Conditions)
		if !scanner.flagFrontierValid {
			scanner.flagFrontier = buildSelectedPathFlagFrontier(view, scanner.result.Selection.Path)
			scanner.flagFrontierValid = true
		}
		var settled bool
		view, settled = applyFlagAvailabilityWithFrontierAt(scanner.ctx, scanner.operation, scanner.analysis, &scanner.result, scanner.demands.condition, view, scanner.flagFrontier, dialect, token, grammarTokenAt(scanner.index))
		if !settled {
			scanner.ownershipCertain = false
			break
		}
		if grammarProfilePendingAt(scanner.analysis, scanner.current, scanner.result.SelectedProfiles) && !profilePrefixCanConsumeAt(scanner.analysis, view, scanner.result.Selection.Path, dialect, token) {
			if !resolveGrammarProfileAt(scanner.ctx, scanner.operation, scanner.analysis, &scanner.result, view, scanner.args, scanner.current, grammarTokenAt(scanner.index)) {
				scanner.ownershipCertain = false
				break
			}
			scanner.flagFrontierValid = false
			continue
		}
		if scanner.route == grammarRouteTerminalAction {
			if action, match, ok := scanner.terminalAction(view, dialect, token); ok {
				if scanner.result.Selection.ActionSelected() {
					appendActionConflictIssue(
						&scanner.result,
						scanner.operation.input.limits.Diagnostics,
						scanner.current,
						firstActionInput(scanner.result.Ownership, scanner.result.Selection.Action),
						scanner.result.Selection.Action,
					)
					scanner.result.Selection.Action = 0
					scanner.result.Selection.ActionKind = intrinsicActionInvalid
					scanner.result.Selection.ActionTrigger = actionTriggerNone
				}
				ownership := tokenOwnership{
					Role:        tokenRoleAction,
					Command:     scanner.current,
					ActionEntry: action,
					Match:       match,
				}
				claimToken(&scanner.result, scanner.index, ownership)
				appendActionConflictIssue(&scanner.result, scanner.operation.input.limits.Diagnostics, scanner.current, grammarTokenAt(scanner.index), action)
			} else if !scanner.actionIncompatible.present() {
				scanner.actionIncompatible = grammarTokenAt(scanner.index)
			}
			scanner.index++
			continue
		}
		if scanner.route == grammarRouteHelpPath {
			if scanner.scanHelpPathToken(view, dialect, token) == tokenScanContinue {
				continue
			}
			break
		}
		if scanner.route == grammarRouteArguments { //nolint:nestif // Argument-route scanning keeps flag-window, frontier adjudication, and terminal transfer in one scanner-owned decision path.
			var frontierSettled bool
			view, frontierSettled = scanner.ensureArgumentFrontier(view, grammarTokenAt(scanner.index))
			if !frontierSettled {
				scanner.ownershipCertain = false
				break
			}

			globalWindow := globalFlagRecognitionWindow(scanner.flagsEnabled, scanner.route, dialect)
			tokenKind := lexicalFrontierOrdinary
			if globalWindow != flagRecognitionTransferred && isEndOfOptions(dialect, token) {
				tokenKind = lexicalFrontierGenericEndOfOptions
			} else {
				var knownFlag bool
				switch globalWindow {
				case flagRecognitionEligible:
					if dialect.ShortClustering() == ShortFlagClusteringEnabled {
						knownFlag = matchShortClusterFrontier(view, scanner.flagFrontier, dialect, token).recognized
					}
					if !knownFlag {
						knownFlag = matchFlagSetsFrontier(view, scanner.flagFrontier, dialect, token).found
					}
				case flagRecognitionPlacementClosed:
					knownFlag = matchSelectedFlagsFrontier(view, scanner.flagFrontier, dialect, token).found
				case flagRecognitionTransferred:
				}
				if knownFlag {
					tokenKind = lexicalFrontierKnownFlag
				} else if isUnknownHyphenFlagToken(token) {
					tokenKind = lexicalFrontierUnknownHyphen
				}
			}

			decision := scanner.argumentFrontier.lexicalDecision(scanner.args, scanner.index, scanner.genericEndOfOptions, globalWindow, tokenKind)
			if mode == grammarScanComplete {
				decision = resolveCompleteLexicalFrontierDecision(decision, scanner.args, scanner.index, scanner.genericEndOfOptions)
			}
			action, single := decision.only()
			if !single && len(decision.actions) != 0 {
				appendGrammarIssue(&scanner.result, scanner.operation.input.limits.Diagnostics, grammarIssue{
					Kind:       grammarIssueAmbiguousOwnership,
					TokenIndex: grammarTokenAt(scanner.index),
					Command:    scanner.current,
				})
				scanner.ownershipCertain = false
				break
			}
			if !single {
				action = lexicalFrontierActionPositional
			}

			switch action {
			case lexicalFrontierActionEndOfOptions:
				if paths := decision.transitions[lexicalFrontierActionEndOfOptions]; len(paths) != 0 {
					scanner.argumentFrontier.paths = paths
				} else {
					scanner.argumentFrontier.retain(func(path argumentStructuralPath) bool {
						return !argumentPathTransferred(path)
					})
				}
				claimToken(&scanner.result, scanner.index, tokenOwnership{
					Role:    tokenRoleEndOfOptions,
					Command: scanner.current,
				})
				scanner.flagsEnabled = false
				scanner.genericEndOfOptions = grammarTokenAt(scanner.index)
				scanner.index++
				continue
			case lexicalFrontierActionFlag:
				if paths := decision.transitions[lexicalFrontierActionFlag]; len(paths) != 0 {
					scanner.argumentFrontier.paths = paths
				} else {
					scanner.argumentFrontier.retain(func(path argumentStructuralPath) bool {
						return !argumentPathTransferred(path)
					})
				}
				flow := scanner.scanFlagToken(view, dialect, mode, conditionLenBeforeToken)
				if scanner.route == grammarRouteTerminalAction {
					scanner.argumentFrontier = argumentFrontier{}
				}
				if flow == tokenScanStop {
					break scanLoop
				}
				if flow == tokenScanContinue {
					continue
				}
			case lexicalFrontierActionMisplacedFlag:
				known := matchSelectedFlagsFrontier(view, scanner.flagFrontier, dialect, token)
				if known.ambiguous {
					appendGrammarIssue(&scanner.result, scanner.operation.input.limits.Diagnostics, grammarIssue{
						Kind:       grammarIssueAmbiguousFlag,
						TokenIndex: grammarTokenAt(scanner.index),
						Command:    scanner.current,
						Flags:      known.candidates,
					})
				} else {
					appendGrammarIssue(&scanner.result, scanner.operation.input.limits.Diagnostics, grammarIssue{
						Kind:       grammarIssueMisplacedFlag,
						TokenIndex: grammarTokenAt(scanner.index),
						Command:    scanner.current,
						Flags:      []FlagSpellingID{known.spelling.id},
					})
				}
				scanner.ownershipCertain = false
				break scanLoop
			case lexicalFrontierActionUnknownFlag:
				if !appendGrammarIssue(&scanner.result, scanner.operation.input.limits.Diagnostics, grammarIssue{
					Kind:       grammarIssueUnknownFlag,
					TokenIndex: grammarTokenAt(scanner.index),
					Command:    scanner.current,
				}) {
					scanner.ownershipCertain = false
					break scanLoop
				}
				if isUnknownAssignedFlagToken(token) {
					if grammarDiagnosticLimitReached(&scanner.result, scanner.operation.input.limits.Diagnostics) && scanner.index+1 < len(scanner.args) {
						scanner.result.Truncated = true
						scanner.ownershipCertain = false
						break scanLoop
					}
					scanner.index++
					continue
				}
				scanner.ownershipCertain = false
				break scanLoop
			case lexicalFrontierActionPositional:
				if transitions := decision.transitions[lexicalFrontierActionPositional]; len(transitions) != 0 {
					scanner.argumentFrontier.paths = transitions
				} else {
					scanner.argumentFrontier.paths = nil
				}
				scanner.argumentFrontier.indices = append(scanner.argumentFrontier.indices, scanner.index)
				scanner.index++
				continue
			case lexicalFrontierActionPassThrough:
				scanner.argumentFrontier.paths = decision.transitions[lexicalFrontierActionPassThrough]
				scanner.argumentFrontier.indices = append(scanner.argumentFrontier.indices, scanner.index)
				for next := scanner.index + 1; next < len(scanner.args); next++ {
					if !scanner.argumentFrontier.consume(scanner.args, next, scanner.genericEndOfOptions, func(_ argumentStructuralPath, term argumentTermGrammar) bool {
						return term.kind == ArgumentTermPassThrough
					}) {
						break
					}
				}
				scanner.flagsEnabled = false
				scanner.index = len(scanner.args)
				continue
			case lexicalFrontierActionNone:
			}
		}

		if scanner.flagsEnabled && isEndOfOptions(dialect, token) {
			claimToken(&scanner.result, scanner.index, tokenOwnership{
				Role:    tokenRoleEndOfOptions,
				Command: scanner.current,
			})
			scanner.flagsEnabled = false
			scanner.genericEndOfOptions = grammarTokenAt(scanner.index)
			scanner.index++
			continue
		}

		flagAllowed := scanner.flagsEnabled && (scanner.route != grammarRouteArguments || dialect.FlagOrder() == FlagOrderInterspersed)
		if flagAllowed {
			flow := scanner.scanFlagToken(view, dialect, mode, conditionLenBeforeToken)
			if flow == tokenScanStop {
				break scanLoop
			}
			if flow == tokenScanContinue {
				continue
			}
		}

		if scanner.flagsEnabled {
			known := matchSelectedFlagsFrontier(view, scanner.flagFrontier, dialect, token)
			if known.ambiguous {
				grammarIssueValue := grammarIssue{
					Kind:       grammarIssueAmbiguousFlag,
					TokenIndex: grammarTokenAt(scanner.index),
					Command:    scanner.current,
					Flags:      known.candidates,
				}
				appendGrammarIssue(&scanner.result, scanner.operation.input.limits.Diagnostics, grammarIssueValue)
				scanner.ownershipCertain = false
				break
			}
			if known.found {
				issue := grammarIssue{
					Kind:       grammarIssueMisplacedFlag,
					TokenIndex: grammarTokenAt(scanner.index),
					Command:    scanner.current,
					Flags:      []FlagSpellingID{known.spelling.id},
				}
				appendGrammarIssue(&scanner.result, scanner.operation.input.limits.Diagnostics, issue)
				scanner.ownershipCertain = false
				break
			}
		}

		if scanner.route == grammarRouteSelecting {
			flow := scanner.scanSelectingToken(view, dialect, token)
			if flow == tokenScanStop {
				break
			}
			if flow == tokenScanContinue {
				continue
			}
		}

		scanner.route = grammarRouteArguments
		argumentView := grammarOperationSource{
			operation: scanner.operation,
			analysis:  scanner.analysis,
		}.effectiveScope(scanner.model, scanner.result.SelectedProfiles)
		_, settled = scanner.ensureArgumentFrontier(argumentView, grammarTokenAt(scanner.index))
		if !settled {
			scanner.ownershipCertain = false
			break
		}
		tokenKind := lexicalFrontierOrdinary
		if isUnknownHyphenFlagToken(token) {
			tokenKind = lexicalFrontierUnknownHyphen
		}
		decision := scanner.argumentFrontier.lexicalDecision(scanner.args, scanner.index, scanner.genericEndOfOptions, globalFlagRecognitionWindow(scanner.flagsEnabled, grammarRouteSelecting, dialect), tokenKind)
		if mode == grammarScanComplete {
			decision = resolveCompleteLexicalFrontierDecision(decision, scanner.args, scanner.index, scanner.genericEndOfOptions)
		}
		action, single := decision.only()
		if !single && len(decision.actions) != 0 {
			appendGrammarIssue(&scanner.result, scanner.operation.input.limits.Diagnostics, grammarIssue{
				Kind:       grammarIssueAmbiguousOwnership,
				TokenIndex: grammarTokenAt(scanner.index),
				Command:    scanner.current,
			})
			scanner.ownershipCertain = false
			break
		}
		if !single {
			action = lexicalFrontierActionPositional
		}
		switch action {
		case lexicalFrontierActionUnknownFlag:
			if !appendGrammarIssue(&scanner.result, scanner.operation.input.limits.Diagnostics, grammarIssue{
				Kind:       grammarIssueUnknownFlag,
				TokenIndex: grammarTokenAt(scanner.index),
				Command:    scanner.current,
			}) {
				scanner.ownershipCertain = false
				break scanLoop
			}
			if isUnknownAssignedFlagToken(token) {
				scanner.index++
				continue
			}
			scanner.ownershipCertain = false
			break scanLoop
		case lexicalFrontierActionPassThrough:
			scanner.argumentFrontier.paths = decision.transitions[lexicalFrontierActionPassThrough]
			scanner.argumentFrontier.indices = append(scanner.argumentFrontier.indices, scanner.index)
			for next := scanner.index + 1; next < len(scanner.args); next++ {
				if !scanner.argumentFrontier.consume(scanner.args, next, scanner.genericEndOfOptions, func(_ argumentStructuralPath, term argumentTermGrammar) bool {
					return term.kind == ArgumentTermPassThrough
				}) {
					break
				}
			}
			scanner.flagsEnabled = false
			scanner.index = len(scanner.args)
			continue
		default:
			if transitions := decision.transitions[lexicalFrontierActionPositional]; len(transitions) != 0 {
				scanner.argumentFrontier.paths = transitions
			} else {
				scanner.argumentFrontier.paths = nil
			}
			scanner.argumentFrontier.indices = append(scanner.argumentFrontier.indices, scanner.index)
			scanner.index++
		}
	}
}

func (scanner *grammarScanner) terminalAction(view grammarView, dialect dialect, token string) (ActionEntryID, nameMatchKind, bool) {
	flag := matchActionFlagsFrontier(scanner.flagFrontier, dialect, token)
	if flag.found && !flag.ambiguous && flag.enabled && flagMatchLifecycleIssue(scanner.analysis, flag) == grammarIssueNone {
		return flag.action.id, flag.match, true
	}
	command := matchChild(view, scanner.current, dialect, token)
	if command.found && !command.ambiguous && command.action.present() && command.enabled && commandMatchLifecycleIssue(scanner.analysis, command) == grammarIssueNone {
		return command.action, command.match, true
	}
	return 0, nameMatchKindNone, false
}

func firstActionInput(tokens []tokenOwnership, action ActionEntryID) grammarTokenIndex {
	for index, token := range tokens {
		if token.ActionEntry == action {
			return grammarTokenAt(index)
		}
	}
	return grammarTokenIndex{}
}

func appendActionConflictIssue(result *grammarResult, limit int, command CommandID, input grammarTokenIndex, action ActionEntryID) {
	if !input.present() || !action.present() {
		return
	}
	issue := grammarIssue{
		Kind:       grammarIssueActionConflict,
		TokenIndex: input,
		Command:    command,
		Actions:    []ActionEntryID{action},
	}
	appendGrammarIssue(result, limit, issue)
}

func commandEntrySelectionPath(analysis *analysisState, grammar grammarView, parent CommandID, entry commandEntryGrammar) ([]CommandID, bool) {
	if entry.kind != CommandEntryShortcut {
		return []CommandID{entry.target}, true
	}
	path, err := canonicalCommandPath(analysis.effectiveModel, grammar, parent, entry.target)
	if err != nil || len(path) == 0 {
		return nil, false
	}
	commands := make([]CommandID, len(path))
	for i, step := range path {
		commands[i] = step.Command
	}
	return commands, true
}

func grammarPrefixFromScanner(scanner *grammarScanner) grammarPrefixResult {
	result := finalizedGrammarResult(scanner.args, cloneGrammarScannerResult(scanner.result))
	var occurrences map[FlagID]int
	if len(scanner.occurrences) != 0 {
		occurrences = make(map[FlagID]int, len(scanner.occurrences))
		maps.Copy(occurrences, scanner.occurrences)
	}
	value := grammarPrefixResult{
		Grammar:             result,
		Current:             scanner.current,
		FlagsEnabled:        scanner.flagsEnabled,
		GenericEndOfOptions: scanner.genericEndOfOptions,
		FlagOccurrences:     occurrences,
		PendingFlagValue:    cloneFlagOccurrence(scanner.pendingFlagValue),
		argumentFrontier:    scanner.argumentFrontier.clone(),
		route:               scanner.route,
		actionIncompatible:  scanner.actionIncompatible,
	}

	return value
}

// grammarPrefixCursor incrementally advances the same canonical grammar scanner
// used by AnalyzeGrammar*. It is operation-local and exists only to avoid
// replaying already-settled prefixes at response-recognition boundaries.
type grammarPrefixCursor struct {
	scanner *grammarScanner
}

func prepareOperationGrammarPrefixCursorAt(ctx context.Context, operation *invocation, analysis *analysisState, argument int, skipArgument grammarTokenIndex) *grammarPrefixCursor {
	if operation == nil || analysis == nil {
		panic("invocation: nil operation")
	}
	if argument < 0 || argument > len(analysis.args) {
		panic("invocation: grammar prefix argument out of range")
	}
	detached := append([]string(nil), analysis.args[:argument]...)
	scanner := prepareGrammarScanner(ctx, operation, analysis, detached, skipArgument, standardGrammarDemands)
	cursor := &grammarPrefixCursor{
		scanner: scanner,
	}
	scanner.scan(grammarScanStreaming)
	return cursor
}

func prepareGrammarArgumentsPrefixCursor(ctx context.Context, operation *invocation, args []string, skipArgument grammarTokenIndex, demands grammarDemands) *grammarPrefixCursor {
	detached := append([]string(nil), args...)
	scanner := prepareGrammarScanner(ctx, operation, operation.analysis, detached, skipArgument, demands)
	cursor := &grammarPrefixCursor{
		scanner: scanner,
	}
	scanner.scan(grammarScanStreaming)
	return cursor
}

func (cursor *grammarPrefixCursor) Prefix() grammarPrefixResult {
	if cursor == nil || cursor.scanner == nil {
		panic("invocation: nil grammar prefix cursor")
	}
	if cursor.scanner.index == len(cursor.scanner.args) {
		return grammarPrefixFromScanner(cursor.scanner)
	}
	preview := cursor.scanner.clone()
	preview.scan(grammarScanPrefix)
	return grammarPrefixFromScanner(&preview)
}

func (cursor *grammarPrefixCursor) Append(text string) {
	if cursor == nil || cursor.scanner == nil {
		panic("invocation: nil grammar prefix cursor")
	}
	cursor.scanner.args = append(cursor.scanner.args, text)
	cursor.scanner.scan(grammarScanStreaming)
}

// Ready reports whether the settled prefix has enough canonical grammar truth
// for response recognition. It deliberately exposes no mutable scanner state.
func (cursor *grammarPrefixCursor) Ready() bool {
	if cursor == nil || cursor.scanner == nil {
		return false
	}
	return cursor.scanner.ownershipCertain && len(cursor.scanner.result.Issues) == 0 &&
		len(cursor.scanner.result.IncompleteNamespaces) == 0
}

// Dialect returns the current operation-effective dialect without cloning the
// growing prefix result. Callers must check Ready first.
func (cursor *grammarPrefixCursor) Dialect() (dialect, bool) {
	if !cursor.Ready() || cursor.scanner.route == grammarRouteTerminalAction {
		return dialect{}, false
	}
	grammar, ok := grammarOperationSource{
		operation: cursor.scanner.operation,
		analysis:  cursor.scanner.analysis,
	}.scope(cursor.scanner.result.SelectedProfiles)
	if !ok {
		return dialect{}, false
	}
	return grammar.Dialect(cursor.scanner.current)
}

func (cursor *grammarPrefixCursor) RefreshCommittedOrigins() {
	if cursor == nil || cursor.scanner == nil {
		return
	}
	cursor.scanner.refreshOrigins()
}

func analyzeGrammarAt(ctx context.Context, operation *invocation, args []string, demands grammarDemands, valueLanguages grammarValueLanguageDemandFunc) grammarResult {
	analysis := operation.analysis
	scanner := prepareGrammarScanner(ctx, operation, analysis, args, grammarTokenIndex{}, demands)
	scanner.scan(grammarScanComplete)

	boundary := grammarTokenAt(len(args))
	if scanner.ownershipCertain && grammarProfilePendingAt(scanner.analysis, scanner.current, scanner.result.SelectedProfiles) {
		view := grammarOperationSource{
			operation: operation,
			analysis:  analysis,
		}.effectiveScope(scanner.model, scanner.result.SelectedProfiles)
		if !resolveGrammarProfileAt(ctx, operation, analysis, &scanner.result, view, args, scanner.current, boundary) {
			scanner.ownershipCertain = false
		}
	}
	if scanner.ownershipCertain && !scanner.result.Selection.Action.present() && scanner.route == grammarRouteSelecting {
		if !scanner.settleDefaultChainAtBoundary(boundary) {
			scanner.ownershipCertain = false
		}
		if scanner.ownershipCertain {
			activateAutomaticHelpAtBoundaryAt(operation, analysis, &scanner.result, scanner.current, len(args) == 0)
		}
	}

	if !scanner.ownershipCertain || terminalMissingFlagValue(scanner.result.Issues) {
		return finalizedGrammarResult(args, scanner.result)
	}
	if scanner.result.Selection.ActionSelected() || scanner.route == grammarRouteTerminalAction {
		if scanner.route == grammarRouteTerminalAction && scanner.actionIncompatible.present() {
			issue := grammarIssue{
				Kind:       grammarIssueUnexpectedInput,
				TokenIndex: scanner.actionIncompatible,
				Command:    scanner.current,
			}
			appendGrammarIssue(&scanner.result, operation.input.limits.Diagnostics, issue)
		}
		return finalizedGrammarResult(args, scanner.result)
	}

	view := grammarOperationSource{
		operation: operation,
		analysis:  analysis,
	}.effectiveScope(scanner.model, scanner.result.SelectedProfiles)
	var settled bool
	view, settled = scanner.ensureArgumentFrontier(view, firstIndex(scanner.argumentFrontier.indices))
	if !settled {
		scanner.ownershipCertain = false
		return finalizedGrammarResult(args, scanner.result)
	}
	allocation, formEvaluations, issue := scanner.allocateArgumentFrontier(valueLanguages, view.ArgumentForms(scanner.current))
	scanner.result.ArgumentForms = formEvaluations
	issueIndex, issuePresent := issue.TokenIndex.value()
	if issue.Kind == grammarIssueNoArgumentForm && !issue.ArgumentTerm.present() && issue.TokenIndex == firstIndex(scanner.argumentFrontier.indices) && issuePresent && issueIndex < len(args) && commandHasSelectableChildren(analysis.effectiveModel, view, scanner.current) {
		probe := newArgumentFrontier(view.ArgumentForms(scanner.current))
		tokenKind := lexicalFrontierOrdinary
		if isUnknownHyphenFlagToken(args[issueIndex]) {
			tokenKind = lexicalFrontierUnknownHyphen
		}
		global := flagRecognitionEligible
		if endOfOptions, present := scanner.genericEndOfOptions.value(); present && endOfOptions < issueIndex {
			global = flagRecognitionTransferred
		}
		decision := probe.lexicalDecision(args, issueIndex, scanner.genericEndOfOptions, global, tokenKind)
		decision = resolveCompleteLexicalFrontierDecision(decision, args, issueIndex, scanner.genericEndOfOptions)
		_, positionalOwner := decision.actions[lexicalFrontierActionPositional]
		_, passThroughOwner := decision.actions[lexicalFrontierActionPassThrough]
		if !positionalOwner && !passThroughOwner {
			issue.Kind = grammarIssueUnknownCommand
		}
	}
	if issue.Kind == grammarIssueUnavailableArgument {
		if lifecycleKind := unavailableArgumentLifecycleIssue(analysis, view.ArgumentForms(scanner.current), issue.Forms); lifecycleKind != grammarIssueNone {
			issue.Kind = lifecycleKind
		}
	}
	if issue.Kind != grammarIssueNone {
		issue.Command = scanner.current
		appendGrammarIssue(&scanner.result, operation.input.limits.Diagnostics, issue)
		return finalizedGrammarResult(args, scanner.result)
	}
	scanner.result.Arguments = allocation
	claimArgumentAllocation(&scanner.result, view, allocation)
	view, settled = scanner.applyRequiredFlagAvailability(view, boundary)
	if !settled {
		scanner.ownershipCertain = false
		return finalizedGrammarResult(args, scanner.result)
	}
	appendMissingFlagOccurrences(&scanner.result, operation.input.limits.Diagnostics, view, scanner.result.Selection.Path, scanner.occurrences)
	return finalizedGrammarResult(args, scanner.result)
}

func commandHasSelectableChildren(model *effectiveModel, view grammarView, command CommandID) bool {
	for _, entry := range view.CommandEntries(command) {
		target, ok := model.Command(entry.target)
		if !ok {
			continue
		}
		if target.origin != DeclarationOriginFrontend {
			return true
		}
	}
	return false
}

type tokenRole uint8

const (
	tokenRoleUnowned tokenRole = iota
	tokenRoleCommand
	tokenRoleAction
	tokenRoleFlag
	tokenRoleFlagValue
	tokenRoleFlagTerminator
	tokenRolePositional
	tokenRoleLiteral
	tokenRoleTokenLanguage
	tokenRoleEndOfOptions
	tokenRoleResponseFile
	tokenRoleRemainder
	tokenRolePassThrough
)

type nameMatchKind uint8

const (
	nameMatchKindNone nameMatchKind = iota
	nameMatchKindExact
	nameMatchKindUniquePrefix
)

// tokenOwnership is the private single-assignment ownership result for one
// invocation argument token. Attached flag values remain owned by the flag
// token; separate flag values receive TokenRoleFlagValue.
type tokenOwnership struct {
	Role         tokenRole
	Command      CommandID
	CommandEntry CommandEntryID
	ActionEntry  ActionEntryID
	Flag         FlagID
	FlagSpelling FlagSpellingID
	ArgumentForm ArgumentFormID
	ArgumentTerm ArgumentTermID
	Destination  ValueID
	Origin       InputOriginID
	Match        nameMatchKind
	Form         flagValueForm
	Occurrence   int
	Element      int
}

// tokenObservation is the smallest lexical unit that receives independent
// semantic ownership. Physical input entries remain separate so compound
// entries such as short-flag clusters can project several authoritative token
// observations without fabricating one owner for the original argv entry.
type tokenObservation struct {
	Text          string
	Origin        InputOriginID
	PhysicalIndex int
	Start         int
	End           int
	Ownership     tokenOwnership
}

type selectionStep struct {
	Entry    CommandEntryID
	Default  CommandDefaultID
	Input    InputOriginID
	Commands []CommandID
}

type actionTrigger uint8

const (
	actionTriggerNone actionTrigger = iota
	actionTriggerEmpty
	actionTriggerStructural
)

type commandSelection struct {
	Root          CommandID
	Selected      CommandID
	Path          []CommandID
	Steps         []selectionStep
	Action        ActionEntryID
	ActionKind    intrinsicAction
	ActionTrigger actionTrigger
}

func (selection commandSelection) ActionSelected() bool {
	return selection.ActionKind != intrinsicActionInvalid
}

type flagOccurrenceForm uint8

const (
	flagOccurrenceFormNone flagOccurrenceForm = iota
	flagOccurrenceFormImplicit
	flagOccurrenceFormSeparate
	flagOccurrenceFormJoined
	flagOccurrenceFormAssigned
)

type flagOccurrence struct {
	Occurrence      int
	Flag            FlagID
	Spelling        FlagSpellingID
	Command         CommandID
	Destination     ValueID
	TokenIndex      int
	ValueIndices    []int
	TerminatorIndex grammarTokenIndex
	Attached        string
	Match           nameMatchKind
	Form            flagValueForm
	OccurrenceForm  flagOccurrenceForm
}

func (occurrence flagOccurrence) attachedValue() (string, bool) {
	switch occurrence.OccurrenceForm {
	case flagOccurrenceFormJoined, flagOccurrenceFormAssigned:
		return occurrence.Attached, true
	case flagOccurrenceFormNone, flagOccurrenceFormImplicit, flagOccurrenceFormSeparate:
		return "", false
	default:
		return "", false
	}
}

func (occurrence flagOccurrence) separateValueElementOffset() int {
	if _, ok := occurrence.attachedValue(); ok {
		return 1
	}
	return 0
}

type argumentAllocation struct {
	Form  ArgumentFormID
	Terms []termAllocation
}

type argumentFormEvaluationStatus uint8

const (
	argumentFormEvaluationUnknown argumentFormEvaluationStatus = iota
	argumentFormEvaluationNoMatch
	argumentFormEvaluationRejected
	argumentFormEvaluationAccepted
	argumentFormEvaluationAmbiguousAllocation
	argumentFormEvaluationFailed
)

type argumentFormEvaluation struct {
	Form       ArgumentFormID
	Status     argumentFormEvaluationStatus
	Allocation []termAllocation
	Err        error
}

type termAllocation struct {
	Term    ArgumentTermID
	Indices []int
}

type grammarIssueKind uint8

const (
	grammarIssueNone grammarIssueKind = iota
	grammarIssueMissingDialect
	grammarIssueAmbiguousName
	grammarIssueBlockedExplicitEntry
	grammarIssueAmbiguousFlag
	grammarIssueMisplacedFlag
	grammarIssueUnknownFlag
	grammarIssueUnknownCommand
	grammarIssueMissingFlagValue
	grammarIssuePrematureFlagTerminator
	grammarIssueTooManyFlagOccurrences
	grammarIssueMissingFlagOccurrence
	grammarIssueAmbiguousOwnership
	grammarIssueNoArgumentForm
	grammarIssueAmbiguousArgumentForm
	grammarIssueAmbiguousFormAllocation
	grammarIssueRejectedArgumentForm
	grammarIssueArgumentFormFailure
	grammarIssueUnexpectedInput
	grammarIssueActionConflict
	grammarIssueProfileSelection
	grammarIssueUnavailableCommand
	grammarIssueUnavailableFlag
	grammarIssueUnavailableArgument
	grammarIssueNotIntroducedCommand
	grammarIssueNotIntroducedFlag
	grammarIssueNotIntroducedArgument
	grammarIssueRemovedCommand
	grammarIssueRemovedFlag
	grammarIssueRemovedArgument
	grammarIssueConditionEvaluation
	grammarIssueAmbiguousDefault
	grammarIssueBlockedDefault
)

type grammarIssue struct {
	Kind             grammarIssueKind
	TokenIndex       grammarTokenIndex
	Command          CommandID
	Entries          []CommandEntryID
	Actions          []ActionEntryID
	Flags            []FlagSpellingID
	FlagDeclarations []FlagID
	Forms            []ArgumentFormID
	ArgumentTerm     ArgumentTermID
	Defaults         []CommandDefaultID
	ConditionTarget  conditionTarget
	Err              error
}

// grammarNamespaceMaterialization reports the result of one demand for a
// command's dynamic child namespace. Changed means the operation-effective
// application model may have advanced and grammar must refresh its model.
// Complete means no provider output capable of changing this namespace remains
// unresolved for this operation.
type grammarNamespaceMaterialization struct {
	Changed  bool
	Complete bool
}

// grammarNamespaceDemand is the authoritative structural prefix available at
// the instant one dynamic child namespace becomes demanded. Grammar contains
// only ownership already committed before the unresolved child token; it does
// not include or guess ownership for that token or later input.
type grammarNamespaceDemand struct {
	Command CommandID
	Grammar grammarResult
}

// grammarNamespaceDemandFunc materializes one dynamic namespace demand against
// the current grammar execution owners. Grammar invokes it while command
// selection is open whenever applicable providers must settle before
// authoritative recognition of the immediate namespace.
type grammarNamespaceDemandFunc func(*invocation, context.Context, *analysisState, grammarNamespaceDemand) grammarNamespaceMaterialization

// grammarConditionDemand identifies one structural availability condition at
// the exact grammar frontier before its target may influence recognition or
// ownership. The demand function must resolve only dependencies legal at that
// frontier; it must not reparse or revise already-owned input.
type grammarConditionDemand struct {
	Policy  conditionPolicyRecord
	Grammar grammarResult
}

// grammarConditionMaterialization carries one structural condition outcome and
// any causal semantic failure that prevented ordinary evaluation.
type grammarConditionMaterialization struct {
	Outcome conditionOutcome
	Err     error
}

// grammarConditionDemandFunc evaluates one structural availability condition
// against the current grammar execution owners. Satisfied means the declaration
// participates, Unsatisfied means it is known but unavailable, and
// Blocked/Unsupported are analysis failures rather than false conditions.
type grammarConditionDemandFunc func(*invocation, context.Context, *analysisState, grammarConditionDemand) grammarConditionMaterialization

// grammarDefaultDemand identifies one effective command-default relationship at
// the exact selection point before parent positional ownership. The demand function
// may settle only the condition dependencies legal at that frontier.
type grammarDefaultDemand struct {
	Default defaultRecord
	Grammar grammarResult
}

// grammarDefaultDemandFunc evaluates a conditional default relationship against
// the current grammar execution owners. Unconditional defaults are handled
// directly by grammar and never call it.
type grammarDefaultDemandFunc func(*invocation, context.Context, *analysisState, grammarDefaultDemand) grammarConditionMaterialization

// grammarValueLanguageDemand identifies a destination whose invocation-scoped
// scalar language must be materialized after one positional form's structural
// allocation is frozen and before that allocation is classified by conversion.
type grammarValueLanguageDemand struct {
	Destination ValueID
	Grammar     grammarResult
}

// grammarValueLanguageMaterialization reports whether the operation-effective
// destination language is ready. Err preserves domain failure/cancellation.
type grammarValueLanguageMaterialization struct {
	Ready bool
	Err   error
}

// grammarValueLanguageDemandFunc realizes an invocation-scoped destination
// language against the current grammar execution owners without changing the
// already-frozen positional allocation.
type grammarValueLanguageDemandFunc func(*invocation, context.Context, *analysisState, grammarValueLanguageDemand) grammarValueLanguageMaterialization

type defaultSelectionStatus uint8

const (
	defaultSelectionUnknown defaultSelectionStatus = iota
	defaultSelectionNotEvaluated
	defaultSelectionNone
	defaultSelectionSelected
	defaultSelectionAmbiguous
	defaultSelectionBlocked
)

type defaultSelection struct {
	Status     defaultSelectionStatus
	Candidates []CommandDefaultID
	Applicable []CommandDefaultID
	Blocked    []CommandDefaultID
	Selected   CommandDefaultID
	Failures   []error
}

type grammarConditionObservation struct {
	Target  conditionTarget
	Effect  ConditionEffect
	Outcome conditionOutcome
}

type grammarResult struct {
	Selection            commandSelection
	Ownership            []tokenOwnership
	Tokens               []tokenObservation
	Occurrences          []flagOccurrence
	Arguments            argumentAllocation
	ArgumentForms        []argumentFormEvaluation
	Issues               []grammarIssue
	IncompleteNamespaces []CommandID
	SelectedProfiles     map[CommandID]GrammarProfileID
	Conditions           []grammarConditionObservation
	DefaultSelections    map[CommandID]defaultSelection
	DefaultConditions    map[CommandDefaultID]conditionOutcome
	Truncated            bool

	tokenOverrides map[int][]tokenObservation
}

type grammarRoute uint8

const (
	grammarRouteSelecting grammarRoute = iota
	grammarRouteHelpPath
	grammarRouteArguments
	grammarRouteTerminalAction
)

type flagRecognitionWindow uint8

const (
	flagRecognitionEligible flagRecognitionWindow = iota
	flagRecognitionPlacementClosed
	flagRecognitionTransferred
)

func globalFlagRecognitionWindow(flagsEnabled bool, route grammarRoute, dialect dialect) flagRecognitionWindow {
	if !flagsEnabled {
		return flagRecognitionTransferred
	}
	if route == grammarRouteArguments && dialect.FlagOrder() == FlagOrderBeforeArguments {
		return flagRecognitionPlacementClosed
	}
	return flagRecognitionEligible
}

func argumentPathFlagRecognitionWindow(global flagRecognitionWindow, path argumentStructuralPath) flagRecognitionWindow {
	if global == flagRecognitionTransferred || argumentPathTransferred(path) {
		return flagRecognitionTransferred
	}
	return global
}

type lexicalFrontierTokenKind uint8

const (
	lexicalFrontierOrdinary lexicalFrontierTokenKind = iota
	lexicalFrontierGenericEndOfOptions
	lexicalFrontierKnownFlag
	lexicalFrontierUnknownHyphen
)

type lexicalFrontierAction uint8

const (
	lexicalFrontierActionNone lexicalFrontierAction = iota
	lexicalFrontierActionPositional
	lexicalFrontierActionPassThrough
	lexicalFrontierActionFlag
	lexicalFrontierActionMisplacedFlag
	lexicalFrontierActionEndOfOptions
	lexicalFrontierActionUnknownFlag
)

type lexicalFrontierDecision struct {
	actions     map[lexicalFrontierAction]struct{}
	transitions map[lexicalFrontierAction][]argumentStructuralPath
}

func (decision *lexicalFrontierDecision) add(action lexicalFrontierAction, target *argumentStructuralPath) {
	if decision.actions == nil {
		decision.actions = make(map[lexicalFrontierAction]struct{})
	}
	decision.actions[action] = struct{}{}
	if target == nil {
		return
	}
	if decision.transitions == nil {
		decision.transitions = make(map[lexicalFrontierAction][]argumentStructuralPath)
	}
	decision.transitions[action] = appendUniqueArgumentPath(decision.transitions[action], *target)
}

func (decision *lexicalFrontierDecision) only() (lexicalFrontierAction, bool) {
	if len(decision.actions) != 1 {
		return lexicalFrontierActionNone, false
	}
	for action := range decision.actions {
		return action, true
	}
	return lexicalFrontierActionNone, false
}

func (frontier *argumentFrontier) lexicalDecision(args []string, index int, genericEndOfOptions grammarTokenIndex, global flagRecognitionWindow, tokenKind lexicalFrontierTokenKind) lexicalFrontierDecision {
	var decision lexicalFrontierDecision
	variants := frontier.variants()
	if len(variants) == 0 {
		switch tokenKind {
		case lexicalFrontierGenericEndOfOptions:
			if global != flagRecognitionTransferred {
				decision.add(lexicalFrontierActionEndOfOptions, nil)
			}
		case lexicalFrontierKnownFlag:
			switch global {
			case flagRecognitionEligible:
				decision.add(lexicalFrontierActionFlag, nil)
			case flagRecognitionPlacementClosed:
				decision.add(lexicalFrontierActionMisplacedFlag, nil)
			case flagRecognitionTransferred:
			}
		case lexicalFrontierUnknownHyphen:
			if global == flagRecognitionEligible {
				decision.add(lexicalFrontierActionUnknownFlag, nil)
			}
		case lexicalFrontierOrdinary:
		}
		return decision
	}
	for _, path := range variants {
		window := argumentPathFlagRecognitionWindow(global, path)
		switch tokenKind {
		case lexicalFrontierOrdinary:
		case lexicalFrontierGenericEndOfOptions:
			if window != flagRecognitionTransferred {
				decision.add(lexicalFrontierActionEndOfOptions, &path)
				continue
			}
		case lexicalFrontierKnownFlag:
			switch window {
			case flagRecognitionEligible:
				decision.add(lexicalFrontierActionFlag, &path)
				continue
			case flagRecognitionPlacementClosed:
				decision.add(lexicalFrontierActionMisplacedFlag, &path)
				continue
			case flagRecognitionTransferred:
			}
		case lexicalFrontierUnknownHyphen:
			if window == flagRecognitionEligible {
				transition, ok := argumentVariantTokenTransition(path, ArgumentTermID(0), args, index, genericEndOfOptions, func(_ argumentStructuralPath, term argumentTermGrammar) bool {
					return argumentTermCanOwnUnknownHyphen(term, args[index])
				})
				if !ok {
					decision.add(lexicalFrontierActionUnknownFlag, &path)
					continue
				}
				action := lexicalFrontierActionPositional
				if transition.term.kind == ArgumentTermPassThrough {
					action = lexicalFrontierActionPassThrough
				}
				decision.add(action, &transition.target)
				continue
			}
		}
		transition, ok := argumentVariantTokenTransition(path, ArgumentTermID(0), args, index, genericEndOfOptions, nil)
		if !ok {
			continue
		}
		action := lexicalFrontierActionPositional
		if transition.term.kind == ArgumentTermPassThrough {
			action = lexicalFrontierActionPassThrough
		}
		decision.add(action, &transition.target)
	}
	return decision
}

type lexicalFrontierAlternative struct {
	action lexicalFrontierAction
	path   argumentStructuralPath
}

// resolveCompleteLexicalFrontierDecision uses fixed remaining input only to
// discard structural histories that provably cannot complete. Allocation
// preference is then applied within each argument form before incompatible
// external lexical actions are exposed to the scanner.
func resolveCompleteLexicalFrontierDecision(decision lexicalFrontierDecision, args []string, index int, genericEndOfOptions grammarTokenIndex) lexicalFrontierDecision {
	if len(decision.actions) <= 1 || len(decision.transitions) == 0 {
		return decision
	}

	byForm := make(map[ArgumentFormID][]lexicalFrontierAlternative)
	var order []ArgumentFormID
	for action, paths := range decision.transitions {
		for _, path := range paths {
			postBoundary := genericEndOfOptions
			if action == lexicalFrontierActionEndOfOptions {
				postBoundary = grammarTokenAt(index)
			}
			if !argumentPathMayCompleteWithSuffix(path, args, index+1, postBoundary) {
				continue
			}
			if _, ok := byForm[path.form.id]; !ok {
				order = append(order, path.form.id)
			}
			byForm[path.form.id] = append(byForm[path.form.id], lexicalFrontierAlternative{
				action: action,
				path:   path,
			})
		}
	}
	if len(byForm) == 0 {
		return decision
	}

	var hasStructuralOwner bool
	for _, form := range order {
		alternatives := byForm[form]
		if lexicalFrontierAlternativesDiverge(alternatives) {
			paths := make([]argumentStructuralPath, 0, len(alternatives))
			for _, alternative := range alternatives {
				paths = append(paths, alternative.path)
			}
			preferred := preferArgumentPaths(paths)
			filtered := alternatives[:0]
			for _, alternative := range alternatives {
				for _, path := range preferred {
					if sameArgumentPath(alternative.path, path) {
						filtered = append(filtered, alternative)
						break
					}
				}
			}
			alternatives = filtered
			byForm[form] = alternatives
		}
		for _, alternative := range alternatives {
			if alternative.action == lexicalFrontierActionPositional || alternative.action == lexicalFrontierActionPassThrough {
				hasStructuralOwner = true
				break
			}
		}
	}

	var resolved lexicalFrontierDecision
	for _, form := range order {
		for _, alternative := range byForm[form] {
			if hasStructuralOwner && (alternative.action == lexicalFrontierActionMisplacedFlag || alternative.action == lexicalFrontierActionUnknownFlag) {
				continue
			}
			path := alternative.path
			resolved.add(alternative.action, &path)
		}
	}
	if len(resolved.actions) == 0 {
		return decision
	}
	return resolved
}

func lexicalFrontierAlternativesDiverge(alternatives []lexicalFrontierAlternative) bool {
	if len(alternatives) <= 1 {
		return false
	}
	action := alternatives[0].action
	for _, alternative := range alternatives[1:] {
		if alternative.action != action {
			return true
		}
	}
	return false
}

func argumentTermCanOwnUnknownHyphen(term argumentTermGrammar, token string) bool {
	switch term.kind {
	case ArgumentTermLiteral:
		return term.literal == token
	case ArgumentTermRemainder, ArgumentTermPassThrough:
		return true
	case ArgumentTermValue, ArgumentTermTokens:
		return hyphenValueAllowed(term.hyphenValues, token)
	case ArgumentTermUnknown, ArgumentTermSequence:
		return false
	}
	return false
}

func (scanner *grammarScanner) ensureArgumentFrontier(view grammarView, tokenIndex grammarTokenIndex) (grammarView, bool) {
	available, settled := applyArgumentAvailabilityAt(scanner.ctx, scanner.operation, scanner.analysis, &scanner.result, scanner.demands.condition, view, scanner.current, tokenIndex)
	if !settled {
		return view, false
	}
	forms := available.ArgumentForms(scanner.current)
	if !scanner.argumentFrontier.matches(forms) {
		scanner.argumentFrontier.rebuild(forms, scanner.args, scanner.genericEndOfOptions)
	}
	return available, true
}

// grammarPrefixResult is the structural state after consuming a strict argv
// prefix without applying end-of-invocation completeness requirements. It is
// used by incomplete-input operations such as Completion so they share the
// ordinary grammar recognizer rather than reconstructing command/flag state.
type grammarPrefixResult struct {
	Grammar             grammarResult
	Current             CommandID
	FlagsEnabled        bool
	GenericEndOfOptions grammarTokenIndex
	FlagOccurrences     map[FlagID]int
	PendingFlagValue    *flagOccurrence
	argumentFrontier    argumentFrontier

	route              grammarRoute
	actionIncompatible grammarTokenIndex
}

func (prefix grammarPrefixResult) Selecting() bool {
	return prefix.route == grammarRouteSelecting
}

func (prefix grammarPrefixResult) HelpPath() bool {
	return prefix.route == grammarRouteHelpPath
}

func (prefix grammarPrefixResult) Arguments() bool {
	return prefix.route == grammarRouteArguments
}

func (prefix grammarPrefixResult) TerminalAction() bool {
	return prefix.route == grammarRouteTerminalAction
}

func (prefix grammarPrefixResult) CommandPathOpen() bool {
	return prefix.Selecting() || prefix.HelpPath()
}

func adoptGrammarPrefixRoute(prefix, source grammarPrefixResult) grammarPrefixResult {
	prefix.route = source.route
	return prefix
}

// argumentCompletionTarget is one operation-effective argument term that can
// own the incomplete cursor token after the already-consumed positional
// prefix. PriorIndices are exactly the completed tokens owned by this term on
// that candidate path; bounded token-language completion uses them as its only
// prior token view.
type argumentCompletionTarget struct {
	Form         ArgumentFormID
	Term         ArgumentTermID
	TermIndex    int
	Kind         ArgumentTermKind
	Destination  ValueID
	Element      int
	PriorIndices []int

	// Allocation contains the complete positional tokens on this candidate
	// completion path. It deliberately excludes the incomplete cursor token.
	Allocation argumentAllocation
}

type argumentCompletionAnalysis struct {
	Grammar   grammarResult
	Targets   []argumentCompletionTarget
	Failure   grammarIssue
	Ambiguous bool
	Settled   bool
}

// completionDefaultAnalysis is the effective command scope reached when the
// cursor token does not have an authoritative explicit command/action owner.
// It follows the same namespace/profile/default selection chain as ordinary
// grammar without claiming the incomplete cursor token.
type completionDefaultAnalysis struct {
	Prefix          grammarPrefixResult
	StructuralOwner bool
	Settled         bool
}

// completionSyntaxCandidateKind identifies one statically recognized declaration kind
// that can remain syntactically viable at a cursor prefix. Presentation,
// lifecycle/visibility filtering, client matching, and completion callbacks are
// intentionally downstream concerns.
type completionSyntaxCandidateKind uint8

const (
	completionSyntaxCandidateUnknown completionSyntaxCandidateKind = iota
	completionSyntaxCandidateCommandEntry
	completionSyntaxCandidateCommandAction
	completionSyntaxCandidateFlagSpelling
	completionSyntaxCandidateFlagAction
)

type completionSyntaxCandidate struct {
	Kind         completionSyntaxCandidateKind
	CommandEntry CommandEntryID
	ActionEntry  ActionEntryID
	FlagSpelling FlagSpellingID
	Position     declarationPosition
}

type completionSyntaxCandidates struct {
	CommandEntries []CommandEntryID
	CommandActions []ActionEntryID
	FlagSpellings  []FlagSpellingID
	FlagActions    []ActionEntryID

	CommandOrder []completionSyntaxCandidate
	FlagOrder    []completionSyntaxCandidate
}

func checkedUint32FromInt(value int) uint32 {
	if value < 0 {
		panic("invocation: negative integer conversion")
	}
	converted := uint64(value)
	if converted > uint64(^uint32(0)) {
		panic("invocation: integer conversion overflow")
	}
	return uint32(converted)
}

func checkedUint64FromInt(value int) uint64 {
	if value < 0 {
		panic("invocation: negative integer conversion")
	}
	return uint64(value)
}

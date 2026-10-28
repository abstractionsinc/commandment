package cli

import (
	"cmp"
	"context"
	"maps"
	"slices"
	"strings"
)

func completionCursorHasFlagOwner(model grammarView, path []CommandID, dialect dialect, cursorText string) bool {
	if isEndOfOptions(dialect, cursorText) {
		return true
	}
	if dialect.ShortClustering() == ShortFlagClusteringEnabled && matchShortCluster(model, path, dialect, cursorText).recognized {
		return true
	}
	return matchFlag(model, path, dialect, cursorText).found
}

// analyzeCompletionSyntax projects the active grammar window for completion
// from an analyzeGrammarPrefix result. It uses the same placement and action
// rules as ordinary recognition and does not match the incomplete token text.
func analyzeCompletionSyntax(operation *invocation, prefix grammarPrefixResult) completionSyntaxCandidates {
	if operation == nil {
		panic("invocation: nil operation")
	}
	model, ok := operation.analysis.effectiveModel.EffectiveGrammar()
	if !ok {
		panic("invocation: application model has no grammar")
	}
	model = grammarOperationSource{
		operation: operation,
		analysis:  operation.analysis,
	}.effectiveScope(model, prefix.Grammar.SelectedProfiles)
	result := completionSyntaxCandidates{}
	if prefix.Selecting() || prefix.HelpPath() {
		for _, entry := range model.CommandEntries(prefix.Current) {
			if entry.enabled {
				result.CommandEntries = append(result.CommandEntries, entry.id)
				entryCandidate := completionSyntaxCandidate{
					Kind:         completionSyntaxCandidateCommandEntry,
					CommandEntry: entry.id,
					Position:     entry.position,
				}
				result.CommandOrder = append(result.CommandOrder, entryCandidate)
			}
		}
		if prefix.Selecting() {
			for _, action := range model.ActionCommands(prefix.Current) {
				if action.enabled {
					result.CommandActions = append(result.CommandActions, action.id)
					actionCandidate := completionSyntaxCandidate{
						Kind:        completionSyntaxCandidateCommandAction,
						ActionEntry: action.id,
						Position:    action.position,
					}
					result.CommandOrder = append(result.CommandOrder, actionCandidate)
				}
			}
		}
		slices.SortStableFunc(result.CommandOrder, func(left, right completionSyntaxCandidate) int {
			return cmp.Compare(left.Position, right.Position)
		})
	}
	if prefix.HelpPath() || prefix.TerminalAction() {
		return result
	}
	dialect, ok := model.Dialect(prefix.Current)
	if !ok {
		return result
	}
	flagAllowed := prefix.FlagsEnabled &&
		(!prefix.Arguments() || dialect.FlagOrder() == FlagOrderInterspersed)
	if !flagAllowed {
		return result
	}
	for _, flag := range activeFlags(model, prefix.Grammar.Selection.Path) {
		if maximum, bounded := flag.occurrences.Maximum(); bounded && prefix.FlagOccurrences[flag.id] >= maximum {
			continue
		}
		for _, spelling := range flag.Spellings() {
			result.FlagSpellings = append(result.FlagSpellings, spelling.id)
			spellingCandidate := completionSyntaxCandidate{
				Kind:         completionSyntaxCandidateFlagSpelling,
				FlagSpelling: spelling.id,
				Position:     spelling.position,
			}
			result.FlagOrder = append(result.FlagOrder, spellingCandidate)
		}
	}
	for _, action := range activeActionFlags(model, prefix.Grammar.Selection.Path) {
		if action.enabled {
			result.FlagActions = append(result.FlagActions, action.id)
			actionCandidate := completionSyntaxCandidate{
				Kind:        completionSyntaxCandidateFlagAction,
				ActionEntry: action.id,
				Position:    action.position,
			}
			result.FlagOrder = append(result.FlagOrder, actionCandidate)
		}
	}
	slices.SortStableFunc(result.FlagOrder, func(left, right completionSyntaxCandidate) int {
		return cmp.Compare(left.Position, right.Position)
	})
	return result
}

// analyzeCompletionDefaultScope settles the no-explicit-owner branch at the
// completion cursor. The caller may project incomplete command/flag candidates
// from each prefix in parallel. StructuralOwner reports that the current token
// already has a recognized command/action/flag/end-of-options owner, in which
// case defaults and positional ownership cannot compete with it.
func analyzeCompletionDefaultScope(ctx context.Context, operation *invocation, prefix grammarPrefixResult, tokenIndex int, cursorText string, demands grammarDemands) completionDefaultAnalysis {
	analysis := completionDefaultAnalysis{
		Prefix:  cloneGrammarPrefix(prefix),
		Settled: true,
	}
	if operation == nil || !prefix.Selecting() || prefix.PendingFlagValue != nil {
		return analysis
	}
	model, ok := operation.analysis.effectiveModel.EffectiveGrammar()
	if !ok {
		analysis.Settled = false
		return analysis
	}
	demandedNamespaces := make(map[CommandID]struct{})
	current := prefix.Current
	for {
		view := grammarOperationSource{
			operation: operation,
			analysis:  operation.analysis,
		}.effectiveScope(model, analysis.Prefix.Grammar.SelectedProfiles)
		dialect, ok := view.Dialect(current)
		if !ok {
			analysis.Settled = false
			return analysis
		}

		var settled bool
		view, settled = applyFlagAvailabilityAt(
			ctx,
			operation,
			operation.analysis,
			&analysis.Prefix.Grammar,
			demands.condition,
			view,
			analysis.Prefix.Grammar.Selection.Path,
			dialect,
			cursorText,
			grammarTokenAt(tokenIndex),
		)
		if !settled {
			analysis.Settled = false
			return analysis
		}
		if grammarProfilePending(operation, current, analysis.Prefix.Grammar.SelectedProfiles) {
			if profilePrefixCanConsume(
				operation,
				view,
				analysis.Prefix.Grammar.Selection.Path,
				dialect,
				cursorText,
			) {
				analysis.StructuralOwner = true
				return analysis
			}

			selector := grammarProfileSelector(operation, current)
			beforeGrammar := grammarDemandSnapshot(analysis.Prefix.Grammar)
			beforeSeed := operationDependencySeed(operation.analysis)
			if !resolveGrammarProfileAt(
				ctx,
				operation,
				operation.analysis,
				&analysis.Prefix.Grammar,
				view,
				operation.Args(),
				current,
				grammarTokenAt(tokenIndex),
			) {
				afterSeed := operationDependencySeed(operation.analysis)
				resolution, present := afterSeed.Destinations[selector]
				if !present || resolution.State == destinationStateAbsent ||
					resolution.State == destinationStateInactive {
					analysis.Prefix.Grammar = beforeGrammar
					storeOperationDependencySeed(operation.analysis, beforeSeed)
					analysis.Prefix.Current = current
					return analysis
				}
				analysis.Settled = false
				return analysis
			}
			continue
		}

		if analysis.Prefix.FlagsEnabled && completionCursorHasFlagOwner(view, analysis.Prefix.Grammar.Selection.Path, dialect, cursorText) {
			analysis.StructuralOwner = true
			return analysis
		}

		if _, demanded := demandedNamespaces[current]; !demanded && demands.namespace != nil {
			demandedNamespaces[current] = struct{}{}
			state := demands.namespace(operation, ctx, operation.analysis, grammarNamespaceDemand{
				Command: current,
				Grammar: grammarDemandSnapshot(analysis.Prefix.Grammar),
			})
			if state.Changed {
				refreshed, ok := operation.analysis.effectiveModel.EffectiveGrammar()
				if !ok {
					analysis.Settled = false
					return analysis
				}
				model = refreshed
			}
			if !state.Complete {
				analysis.Prefix.Grammar.IncompleteNamespaces = appendUniqueCommandID(
					analysis.Prefix.Grammar.IncompleteNamespaces,
					current,
				)
				preserveCompletionKnownDefaultAmbiguity(
					ctx,
					operation,
					&analysis.Prefix.Grammar,
					current,
					tokenIndex,
				)
				analysis.Settled = false
				return analysis
			}
		}

		view = grammarOperationSource{
			operation: operation,
			analysis:  operation.analysis,
		}.effectiveScope(model, analysis.Prefix.Grammar.SelectedProfiles)
		dialect, ok = view.Dialect(current)
		if !ok {
			analysis.Settled = false
			return analysis
		}
		view, settled = applyCommandAvailabilityAt(
			ctx,
			operation,
			operation.analysis,
			&analysis.Prefix.Grammar,
			demands.condition,
			view,
			current,
			dialect,
			cursorText,
			grammarTokenAt(tokenIndex),
		)
		if !settled {
			analysis.Settled = false
			return analysis
		}
		if match := matchChild(view, current, dialect, cursorText); match.found {
			analysis.StructuralOwner = true
			return analysis
		}

		next, selected := selectDefaultCommandAt(
			ctx,
			operation,
			operation.analysis,
			&analysis.Prefix.Grammar,
			demands.defaults,
			demands.condition,
			view,
			current,
			grammarTokenAt(tokenIndex),
		)
		if !selected {
			analysis.Settled = false
			return analysis
		}
		if next == current {
			analysis.Prefix.Current = current
			return analysis
		}
		current = next
		analysis.Prefix.Current = current
	}
}

// preserveCompletionKnownDefaultAmbiguity records only a monotonic failure:
// once two already-known defaults are applicable, later namespace materialization
// can add candidates but cannot make those two cease to be ambiguous. The
// recovery evaluator refuses Fact- or dynamic-domain-dependent conditions, so a
// failed namespace demand cannot be guessed through merely to manufacture the
// ambiguity.
func preserveCompletionKnownDefaultAmbiguity(ctx context.Context, operation *invocation, grammar *grammarResult, command CommandID, tokenIndex int) {
	if operation == nil || grammar == nil {
		return
	}
	probe := grammarDemandSnapshot(*grammar)
	selection := evaluateCommandDefaultsAt(
		ctx,
		operation,
		operation.analysis,
		&probe,
		(*invocation).evaluateDefaultCommandWithoutSupplyAt,
		command,
	)
	if len(selection.Applicable) <= 1 {
		return
	}
	issue := grammarIssue{
		Kind:       grammarIssueAmbiguousDefault,
		TokenIndex: grammarTokenAt(tokenIndex),
		Command:    command,
		Defaults:   append([]CommandDefaultID(nil), selection.Applicable...),
	}
	appendGrammarIssue(grammar, operation.input.limits.Diagnostics, issue)
}

// analyzeArgumentCompletion determines positional cursor ownership from the
// same effective grammar used by ordinary invocation analysis. It does not
// claim the incomplete token. Several distinct terms may remain viable; a
// single term reached through incompatible prior allocations is reported as
// ambiguous because its callback-visible token history would otherwise be
// guessed.
type argumentCompletionBranch struct {
	target argumentCompletionTarget
	path   argumentStructuralPath
}

func argumentFrontierCompletionBranches(frontier argumentFrontier, cursorIndex int, cursor string, genericEndOfOptions grammarTokenIndex, global flagRecognitionWindow) []argumentCompletionBranch {
	var candidates []argumentCompletionBranch
	for _, path := range frontier.variants() {
		if path.term >= len(path.terms) || !argumentTermMayConsumeAt(path, cursorIndex, genericEndOfOptions) {
			continue
		}
		term := path.terms[path.term]
		_, maximum, bounded := argumentTermCountBounds(term, ArgumentTermID(0))
		count := path.counts[path.term]
		if bounded && count >= maximum {
			continue
		}
		window := argumentPathFlagRecognitionWindow(global, path)
		if term.kind == ArgumentTermLiteral {
			if !strings.HasPrefix(term.literal, cursor) {
				continue
			}
		} else if window == flagRecognitionEligible && isUnknownHyphenFlagToken(cursor) && !argumentTermCanOwnUnknownHyphen(term, cursor) {
			continue
		}

		var termIndex int
		var termFound bool
		for index, declared := range path.form.Terms() {
			if declared.id == term.id {
				termIndex = index
				termFound = true
				break
			}
		}
		if !termFound {
			continue
		}
		var offset int
		for index := range path.term {
			offset += path.counts[index]
		}
		prior := append([]int(nil), frontier.indices[offset:offset+count]...)
		destination, _ := term.Destination()
		target := argumentCompletionTarget{
			Form:         path.form.id,
			Term:         term.id,
			TermIndex:    termIndex,
			Kind:         term.kind,
			Destination:  destination,
			Element:      count,
			PriorIndices: prior,
			Allocation: argumentAllocation{
				Form:  path.form.id,
				Terms: argumentPathAllocation(path, frontier.indices),
			},
		}
		next := cloneArgumentPath(path)
		next.counts[next.term]++
		if term.kind == ArgumentTermLiteral {
			next.term++
		}
		candidates = append(candidates, argumentCompletionBranch{
			target: target,
			path:   next,
		})
	}
	if len(candidates) == 0 {
		return nil
	}

	// Allocation preference remains form-local. Never rank distinct forms.
	return preferArgumentCompletionBranches(candidates, nil)
}

func preferArgumentCompletionBranches(candidates []argumentCompletionBranch, order []ArgumentFormID) []argumentCompletionBranch {
	byForm := make(map[ArgumentFormID][]argumentCompletionBranch)
	if len(order) == 0 {
		for _, candidate := range candidates {
			if _, ok := byForm[candidate.target.Form]; !ok {
				order = append(order, candidate.target.Form)
			}
			byForm[candidate.target.Form] = append(byForm[candidate.target.Form], candidate)
		}
	} else {
		for _, candidate := range candidates {
			byForm[candidate.target.Form] = append(byForm[candidate.target.Form], candidate)
		}
	}

	var result []argumentCompletionBranch
	for _, formID := range order {
		active := byForm[formID]
		if len(active) > 1 {
			paths := make([]argumentStructuralPath, 0, len(active))
			for _, candidate := range active {
				paths = append(paths, candidate.path)
			}
			preferred := preferArgumentPaths(paths)
			filtered := active[:0]
			for _, candidate := range active {
				for _, path := range preferred {
					if sameArgumentPath(candidate.path, path) {
						filtered = append(filtered, candidate)
						break
					}
				}
			}
			active = filtered
		}
		result = append(result, active...)
	}
	return result
}

func argumentFrontierCompletionTargets(frontier argumentFrontier, cursorIndex int, cursor string, genericEndOfOptions grammarTokenIndex, global flagRecognitionWindow) []argumentCompletionTarget {
	branches := argumentFrontierCompletionBranches(frontier, cursorIndex, cursor, genericEndOfOptions, global)
	result := make([]argumentCompletionTarget, 0, len(branches))
	for _, branch := range branches {
		result = append(result, branch.target)
	}
	return result
}

func analyzeArgumentCompletion(ctx context.Context, operation *invocation, prefix grammarPrefixResult, cursorText string, materialize grammarConditionDemandFunc, valueLanguages grammarValueLanguageDemandFunc) argumentCompletionAnalysis {
	result := argumentCompletionAnalysis{
		Grammar: grammarDemandSnapshot(prefix.Grammar),
		Settled: true,
	}
	if operation == nil || prefix.PendingFlagValue != nil || prefix.HelpPath() || prefix.TerminalAction() {
		return result
	}
	model, ok := operation.analysis.effectiveModel.EffectiveGrammar()
	if !ok {
		result.Settled = false
		return result
	}
	model = grammarOperationSource{
		operation: operation,
		analysis:  operation.analysis,
	}.effectiveScope(model, result.Grammar.SelectedProfiles)
	model, settled := applyArgumentAvailabilityAt(
		ctx,
		operation,
		operation.analysis,
		&result.Grammar,
		materialize,
		model,
		prefix.Current,
		grammarTokenAt(len(operation.Args())-1),
	)
	if !settled {
		result.Settled = false
		return result
	}
	dialect, ok := model.Dialect(prefix.Current)
	if !ok {
		result.Settled = false
		return result
	}
	frontier := prefix.argumentFrontier.clone()
	forms := model.ArgumentForms(prefix.Current)
	if !frontier.matches(forms) {
		frontier.rebuild(forms, operation.Args(), prefix.GenericEndOfOptions)
	}
	global := globalFlagRecognitionWindow(prefix.FlagsEnabled, prefix.route, dialect)
	for _, target := range argumentFrontierCompletionTargets(frontier, len(operation.Args())-1, cursorText, prefix.GenericEndOfOptions, global) {
		var form argumentFormGrammar
		for _, candidate := range forms {
			if candidate.id == target.Form {
				form = candidate
				break
			}
		}
		status, _, err := operation.evaluateArgumentForm(ctx, result.Grammar, valueLanguages, form, target.Allocation.Terms, operation.Args())
		switch status {
		case argumentFormEvaluationAccepted:
		case argumentFormEvaluationRejected:
			continue
		case argumentFormEvaluationFailed:
			recordArgumentCompletionFailure(&result, prefix, target.Form, err)
			continue
		default:
			result.Settled = false
			continue
		}
		appendArgumentCompletionTarget(&result, target)
	}
	return result
}

// analyzeArgumentCompletionWithFixedTail determines positional cursor ownership
// after shortcut fixed input has already been applied through the ordinary
// scanner and semantic owners. The fixed suffix is not rescanned after the
// provisional cursor: its lexical effects are already authoritative shortcut
// input. Positional structure still inserts the cursor at its original decoded
// coordinate and uses the shared argument transition law for every complete
// positional token that follows it.
func analyzeArgumentCompletionWithFixedTail(ctx context.Context, operation *invocation, prefix, fixed grammarPrefixResult, cursorArgument int, cursorText string, condition grammarConditionDemandFunc, valueLanguages grammarValueLanguageDemandFunc) argumentCompletionAnalysis {
	result := argumentCompletionAnalysis{
		Grammar: grammarDemandSnapshot(fixed.Grammar),
		Settled: true,
	}
	if operation == nil || cursorArgument < 0 || cursorArgument >= len(operation.Args()) ||
		prefix.PendingFlagValue != nil || prefix.HelpPath() || prefix.TerminalAction() || fixed.Current != prefix.Current {
		return result
	}
	model, ok := operation.analysis.effectiveModel.EffectiveGrammar()
	if !ok {
		result.Settled = false
		return result
	}
	model = grammarOperationSource{
		operation: operation,
		analysis:  operation.analysis,
	}.effectiveScope(model, result.Grammar.SelectedProfiles)
	model, settled := applyArgumentAvailabilityAt(
		ctx,
		operation,
		operation.analysis,
		&result.Grammar,
		condition,
		model,
		prefix.Current,
		grammarTokenAt(cursorArgument),
	)
	if !settled {
		result.Settled = false
		return result
	}
	dialect, ok := model.Dialect(prefix.Current)
	if !ok {
		result.Settled = false
		return result
	}

	forms := model.ArgumentForms(prefix.Current)
	frontier := prefix.argumentFrontier.clone()
	if !frontier.matches(forms) {
		frontier.rebuild(forms, operation.Args(), fixed.GenericEndOfOptions)
	}
	global := globalFlagRecognitionWindow(prefix.FlagsEnabled, prefix.route, dialect)
	branches := argumentFrontierCompletionBranches(
		frontier,
		cursorArgument,
		cursorText,
		fixed.GenericEndOfOptions,
		global,
	)
	if len(branches) == 0 {
		return result
	}

	var completed []argumentCompletionBranch
	for _, candidate := range branches {
		candidateFrontier := argumentFrontier{
			indices: append(append([]int(nil), frontier.indices...), cursorArgument),
			forms:   append([]argumentFormGrammar(nil), forms...),
			paths:   []argumentStructuralPath{cloneArgumentPath(candidate.path)},
		}
		valid := true
		for _, index := range fixed.argumentFrontier.indices {
			if index <= cursorArgument {
				continue
			}
			if !candidateFrontier.consume(operation.Args(), index, fixed.GenericEndOfOptions, nil) {
				valid = false
				break
			}
		}
		if !valid {
			continue
		}
		for _, path := range candidateFrontier.paths {
			if path.form.id != candidate.target.Form {
				continue
			}
			completed = append(completed, argumentCompletionBranch{
				target: candidate.target,
				path:   path,
			})
		}
	}
	completed = preferArgumentCompletionBranches(completed, nil)
	for _, candidate := range completed {
		target := candidate.target
		indices := append(append([]int(nil), frontier.indices...), cursorArgument)
		for _, index := range fixed.argumentFrontier.indices {
			if index > cursorArgument {
				indices = append(indices, index)
			}
		}
		target.Allocation = argumentAllocation{
			Form:  target.Form,
			Terms: argumentAllocationWithoutIndex(argumentPathAllocation(candidate.path, indices), cursorArgument),
		}
		status, _, err := operation.evaluateArgumentForm(
			ctx,
			result.Grammar,
			valueLanguages,
			candidate.path.form,
			target.Allocation.Terms,
			operation.Args(),
		)
		switch status {
		case argumentFormEvaluationAccepted:
		case argumentFormEvaluationRejected:
			continue
		case argumentFormEvaluationFailed:
			recordArgumentCompletionFailure(&result, prefix, target.Form, err)
			continue
		default:
			result.Settled = false
			continue
		}
		appendArgumentCompletionTarget(&result, target)
	}
	return result
}

// analyzeArgumentCompletionWithTrailingInput determines positional cursor
// ownership when ordinary complete user input follows the incomplete cursor.
// Each candidate begins from the exact pre-cursor scanner/frontier snapshot,
// provisionally advances only that candidate's structural ownership, then
// replays the immutable suffix through the ordinary scanner. The cursor itself
// never enters semantic value conversion merely to choose its owner.
func analyzeArgumentCompletionWithTrailingInput(ctx context.Context, operation *invocation, prefix grammarPrefixResult, cursorArgument int, cursorText string, demands grammarDemands, valueLanguages grammarValueLanguageDemandFunc) argumentCompletionAnalysis {
	result := argumentCompletionAnalysis{
		Grammar: grammarDemandSnapshot(prefix.Grammar),
		Settled: true,
	}
	if operation == nil || cursorArgument < 0 || cursorArgument >= len(operation.Args()) ||
		prefix.PendingFlagValue != nil || prefix.HelpPath() || prefix.TerminalAction() {
		return result
	}
	model, ok := operation.analysis.effectiveModel.EffectiveGrammar()
	if !ok {
		result.Settled = false
		return result
	}
	model = grammarOperationSource{
		operation: operation,
		analysis:  operation.analysis,
	}.effectiveScope(model, result.Grammar.SelectedProfiles)
	model, settled := applyArgumentAvailabilityAt(
		ctx,
		operation,
		operation.analysis,
		&result.Grammar,
		demands.condition,
		model,
		prefix.Current,
		grammarTokenAt(cursorArgument),
	)
	if !settled {
		result.Settled = false
		return result
	}
	dialect, ok := model.Dialect(prefix.Current)
	if !ok {
		result.Settled = false
		return result
	}

	frontier := prefix.argumentFrontier.clone()
	forms := model.ArgumentForms(prefix.Current)
	if !frontier.matches(forms) {
		frontier.rebuild(forms, operation.Args(), prefix.GenericEndOfOptions)
	}
	global := globalFlagRecognitionWindow(prefix.FlagsEnabled, prefix.route, dialect)
	branches := argumentFrontierCompletionBranches(
		frontier,
		cursorArgument,
		cursorText,
		prefix.GenericEndOfOptions,
		global,
	)
	for _, candidate := range branches {
		branch, ok := completionScannerFromPrefix(ctx, operation, prefix, result.Grammar, frontier, candidate, cursorArgument, demands)
		if !ok {
			continue
		}
		branch.scan(grammarScanPrefix)
		if !branch.ownershipCertain || len(branch.result.Issues) != 0 || branch.current != prefix.Current {
			continue
		}

		for _, path := range branch.argumentFrontier.paths {
			if path.form.id != candidate.target.Form {
				continue
			}
			target := candidate.target
			target.Allocation = argumentAllocation{
				Form:  target.Form,
				Terms: argumentAllocationWithoutIndex(argumentPathAllocation(path, branch.argumentFrontier.indices), cursorArgument),
			}
			status, _, err := operation.evaluateArgumentForm(
				ctx,
				branch.result,
				valueLanguages,
				path.form,
				target.Allocation.Terms,
				operation.Args(),
			)
			switch status {
			case argumentFormEvaluationAccepted:
			case argumentFormEvaluationRejected:
				continue
			case argumentFormEvaluationFailed:
				recordArgumentCompletionFailure(&result, prefix, target.Form, err)
				continue
			default:
				result.Settled = false
				continue
			}
			appendArgumentCompletionTarget(&result, target)
		}
	}
	return result
}

func completionScannerFromPrefix(ctx context.Context, operation *invocation, prefix grammarPrefixResult, grammar grammarResult, frontier argumentFrontier, candidate argumentCompletionBranch, cursorArgument int, demands grammarDemands) (*grammarScanner, bool) {
	model, ok := operation.analysis.effectiveModel.EffectiveGrammar()
	if !ok {
		return nil, false
	}
	scanner := &grammarScanner{
		ctx:                 ctx,
		operation:           operation,
		analysis:            operation.analysis,
		args:                operation.Args(),
		demands:             demands,
		model:               model,
		result:              grammarDemandSnapshot(grammar),
		current:             prefix.Current,
		flagsEnabled:        prefix.FlagsEnabled,
		genericEndOfOptions: prefix.GenericEndOfOptions,
		route:               grammarRouteArguments,
		occurrences:         cloneFlagOccurrences(prefix.FlagOccurrences),
		argumentFrontier:    frontier.clone(),
		actionIncompatible:  prefix.actionIncompatible,
		ownershipCertain:    true,
		pendingFlagValue:    cloneFlagOccurrence(prefix.PendingFlagValue),
		index:               cursorArgument + 1,
	}
	scanner.argumentFrontier.paths = []argumentStructuralPath{candidate.path}
	scanner.argumentFrontier.indices = append(append([]int(nil), frontier.indices...), cursorArgument)
	scanner.ensureOwnership()
	return scanner, true
}

func cloneFlagOccurrences(source map[FlagID]int) map[FlagID]int {
	if len(source) == 0 {
		return nil
	}
	result := make(map[FlagID]int, len(source))
	maps.Copy(result, source)
	return result
}

func argumentAllocationWithoutIndex(allocation []termAllocation, excluded int) []termAllocation {
	result := make([]termAllocation, 0, len(allocation))
	for _, owned := range allocation {
		indices := make([]int, 0, len(owned.Indices))
		for _, index := range owned.Indices {
			if index != excluded {
				indices = append(indices, index)
			}
		}
		result = append(result, termAllocation{
			Term:    owned.Term,
			Indices: indices,
		})
	}
	return result
}

func appendArgumentCompletionTarget(result *argumentCompletionAnalysis, target argumentCompletionTarget) {
	var duplicate int
	var found bool
	for index := range result.Targets {
		if result.Targets[index].Form == target.Form && result.Targets[index].Term == target.Term {
			duplicate = index
			found = true
			break
		}
	}
	if !found {
		result.Targets = append(result.Targets, target)
		return
	}
	if !equalArgumentCompletionPrior(result.Targets[duplicate], target) ||
		!equalArgumentAllocation(result.Targets[duplicate].Allocation, target.Allocation) {
		result.Ambiguous = true
	}
}

func recordArgumentCompletionFailure(result *argumentCompletionAnalysis, prefix grammarPrefixResult, form ArgumentFormID, err error) {
	if result.Failure.Kind == grammarIssueNone {
		result.Failure = grammarIssue{
			Kind:       grammarIssueArgumentFormFailure,
			TokenIndex: firstIndex(prefix.argumentFrontier.indices),
			Command:    prefix.Current,
			Err:        err,
		}
	}
	if !slices.Contains(result.Failure.Forms, form) {
		result.Failure.Forms = append(result.Failure.Forms, form)
	}
}

func cloneTermAllocations(allocations []termAllocation) []termAllocation {
	result := make([]termAllocation, len(allocations))
	for i, allocation := range allocations {
		result[i] = termAllocation{
			Term:    allocation.Term,
			Indices: append([]int(nil), allocation.Indices...),
		}
	}
	return result
}

func equalArgumentAllocation(left, right argumentAllocation) bool {
	if left.Form != right.Form || len(left.Terms) != len(right.Terms) {
		return false
	}
	for i := range left.Terms {
		if left.Terms[i].Term != right.Terms[i].Term || len(left.Terms[i].Indices) != len(right.Terms[i].Indices) {
			return false
		}
		for j := range left.Terms[i].Indices {
			if left.Terms[i].Indices[j] != right.Terms[i].Indices[j] {
				return false
			}
		}
	}
	return true
}

func equalArgumentCompletionPrior(left, right argumentCompletionTarget) bool {
	if left.Element != right.Element || len(left.PriorIndices) != len(right.PriorIndices) {
		return false
	}
	for i := range left.PriorIndices {
		if left.PriorIndices[i] != right.PriorIndices[i] {
			return false
		}
	}
	return true
}

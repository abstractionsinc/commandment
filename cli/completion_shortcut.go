package cli

import "context"

type completionShortcutSettlement struct {
	changed        bool
	processedDelta int
	trailingAppend int
}

type completionShortcutState struct {
	trailingAppend                  int
	candidateSensitiveResponseFiles bool
}

type completionResponseFileLoadKey struct {
	path string
	base string
}

type completionResponseFileLoadResult struct {
	snapshot responseFileSnapshot
	err      error
}

type completionResponseFileLoadCache struct {
	values map[completionResponseFileLoadKey]completionResponseFileLoadResult
}

func (cache *completionResponseFileLoadCache) load(access ResponseFileAccess, sourceBytes int) analysisResponseFileLoad {
	baseLoad := responseFileLoad(access, sourceBytes)
	if baseLoad == nil {
		return nil
	}
	if cache.values == nil {
		cache.values = make(map[completionResponseFileLoadKey]completionResponseFileLoadResult)
	}
	return func(ctx context.Context, path, base string) (responseFileSnapshot, error) {
		key := completionResponseFileLoadKey{
			path: path,
			base: base,
		}
		if cached, ok := cache.values[key]; ok {
			return cloneCompletionResponseFileSnapshot(cached.snapshot), cached.err
		}
		snapshot, err := baseLoad(ctx, path, base)
		cache.values[key] = completionResponseFileLoadResult{
			snapshot: cloneCompletionResponseFileSnapshot(snapshot),
			err:      err,
		}
		return cloneCompletionResponseFileSnapshot(snapshot), err
	}
}

func cloneCompletionResponseFileSnapshot(snapshot responseFileSnapshot) responseFileSnapshot {
	snapshot.Content = append([]byte(nil), snapshot.Content...)
	return snapshot
}

// settleCompletionShortcutPrefix settles fixed shortcut input around the
// incomplete cursor without changing lexical order. Response references in
// ordinary/prepended input and in the final fixed append suffix share one
// operation-local expansion session; the cursor itself remains unowned while
// the suffix is expanded and later analyzed under canonical target grammar.
func settleCompletionShortcutPrefix(ctx context.Context, operation *completionOperation) (completionShortcutState, error) {
	if !completionPrefixNeedsShortcutSettlement(operation) {
		return completionShortcutState{}, nil
	}
	invocation := operation.invocation
	expanded := make(map[InputOriginID]struct{})
	trailingAppend := 0
	for processed := 0; processed < operation.input.analysisCursorArgument; {
		stop := processed + 1
		settledStop, err := settleResponseRange(ctx, operation.invocation, operation.invocation.analysis, processed, stop, grammarTokenIndex{})
		delta := settledStop - stop
		operation.input.analysisCursorArgument += delta
		if err != nil {
			state := completionShortcutState{
				trailingAppend: trailingAppend,
			}
			return state, err
		}
		processed = settledStop

		for {
			settlement, err := settleNextCompletionShortcut(ctx, operation, invocation, expanded, trailingAppend, processed)
			if err != nil {
				state := completionShortcutState{
					trailingAppend: trailingAppend,
				}
				return state, err
			}
			trailingAppend = settlement.trailingAppend
			if !settlement.changed {
				break
			}
			processed += settlement.processedDelta
		}
	}

	state := completionShortcutState{
		trailingAppend: trailingAppend,
	}
	if trailingAppend == 0 {
		return state, nil
	}

	args := invocation.Args()
	tailStart := len(args) - trailingAppend
	if !completionShortcutTailHasResponseFileSensitiveToken(args[tailStart:]) {
		return state, nil
	}

	if completionShortcutTailNeedsCandidateSensitiveResponseFiles(ctx, operation, trailingAppend) {
		state.candidateSensitiveResponseFiles = true
		return state, nil
	}

	settledStop, err := settleResponseRange(ctx, operation.invocation, operation.invocation.analysis, tailStart, len(args), grammarTokenAt(operation.input.analysisCursorArgument))
	if err != nil {
		return state, err
	}
	state.trailingAppend = settledStop - tailStart
	return state, nil
}

func completionPrefixNeedsShortcutSettlement(operation *completionOperation) bool {
	if operation == nil || operation.invocation == nil || operation.input.analysisCursorArgument <= 0 {
		return false
	}
	args := operation.invocation.Args()
	cursor := min(operation.input.analysisCursorArgument, len(args))
	if completionShortcutTailHasResponseFileSensitiveToken(args[:cursor]) {
		return true
	}
	return shortcutSettlementPossible(operation.invocation)
}

func completionShortcutTailNeedsCandidateSensitiveResponseFiles(ctx context.Context, operation *completionOperation, trailingAppend int) bool {
	if operation == nil || operation.invocation == nil || trailingAppend <= 0 ||
		operation.input.analysisCursorArgument < 0 || operation.input.analysisCursorArgument >= len(operation.invocation.Args()) {
		return false
	}
	invocation := operation.invocation
	args := invocation.Args()
	tailStart := len(args) - trailingAppend
	if tailStart < 0 || !completionShortcutTailHasResponseFileSensitiveToken(args[tailStart:]) {
		return false
	}
	prefix := analyzeGrammarPrefix(ctx, operation.invocation, operation.input.analysisCursorArgument, standardGrammarDemands)
	cursor := args[operation.input.analysisCursorArgument]
	if completionCursorMaySelectCommand(prefix, cursor) {
		invocation.materializeGrammarNamespace(ctx, grammarNamespaceDemand{
			Command: prefix.Current,
			Grammar: prefix.Grammar,
		})
		prefix = analyzeGrammarPrefix(ctx, operation.invocation, operation.input.analysisCursorArgument, standardGrammarDemands)
	}
	syntax := analyzeCompletionSyntax(operation.invocation, prefix)
	model := operation.invocation.analysis.effectiveModel
	grammar, ok := model.EffectiveGrammar()
	if !ok {
		return false
	}
	matcher := prepareCompletionMatcher(operation.input, completionMatchQuery(operation))
	matches := func(value string) bool {
		candidate := CompletionCandidate{
			Value: value,
		}
		_, matched := matcher.matchCandidate(candidate, nil)
		return matched
	}
	for _, candidate := range syntax.CommandOrder {
		if candidate.Kind() != completionSyntaxCandidateCommandEntry {
			continue
		}
		for _, entry := range grammar.CommandEntries(prefix.Current) {
			if entry.id == candidate.CommandEntry() && matches(entry.name) {
				return true
			}
		}
	}
	commands := append([]CommandID(nil), prefix.Grammar.Selection.Path...)
	if len(commands) == 0 || commands[len(commands)-1] != prefix.Current {
		commands = append(commands, prefix.Current)
	}
	for _, candidate := range syntax.FlagOrder {
		switch candidate.Kind() {
		case completionSyntaxCandidateFlagAction:
			for _, command := range commands {
				for _, action := range grammar.ActionFlags(command) {
					if action.id == candidate.ActionEntry() && matches(action.text) {
						return true
					}
				}
			}
		case completionSyntaxCandidateFlagSpelling:
			for _, command := range commands {
				for _, flag := range grammar.Flags(command) {
					profileSelector := false
					for _, profile := range model.GrammarProfilesForCommand(flag.command) {
						selector, present := profile.Selector()
						if present && selector == flag.destination {
							profileSelector = true
							break
						}
					}
					if !profileSelector {
						continue
					}
					for _, spelling := range flag.Spellings() {
						if spelling.id == candidate.FlagSpelling() && matches(spelling.text) {
							return true
						}
					}
				}
			}
		default:
			continue
		}
	}
	return false
}

func completionShortcutTailHasResponseFileSensitiveToken(args []string) bool {
	for _, argument := range args {
		if len(argument) >= 2 && (argument[0] == '@' || (argument[0] == '\\' && argument[1] == '@')) {
			return true
		}
	}
	return false
}

func analyzeShortcutPendingFlagCompletion(ctx context.Context, operation *completionOperation, prefix grammarPrefixResult, invocation *invocation) (grammarPrefixResult, bool) {
	if prefix.PendingFlagValue == nil || operation.input.analysisCursorArgument < 0 ||
		operation.input.analysisCursorArgument >= len(operation.invocation.Args()) {
		return prefix, true
	}
	pending := *prefix.PendingFlagValue
	args := operation.invocation.Args()
	// Grammar needs one complete representative token at the value-owned cursor
	// in order to consume the immutable fixed suffix. The representative is
	// never converted or published; the real pending occurrence is restored
	// before the completion callback observes the request.
	args[operation.input.analysisCursorArgument] = "shortcut-completion-value"
	var demands grammarDemands
	if invocation != nil {
		demands = standardGrammarDemands
	}
	branch := analyzeGrammarArgumentsPrefix(ctx, operation.invocation, args, grammarTokenIndex{}, demands)
	cursor := operation.input.analysisCursorArgument
	if cursor >= len(branch.Grammar.Ownership) || len(branch.Grammar.Issues) != 0 ||
		len(branch.Grammar.IncompleteNamespaces) != 0 {
		return branch, false
	}
	owner := branch.Grammar.Ownership[cursor]
	if owner.Role != tokenRoleFlagValue ||
		owner.Flag != pending.Flag || owner.FlagSpelling != pending.Spelling ||
		owner.Command != pending.Command || owner.Destination != pending.Destination ||
		owner.Form != pending.Form || owner.Occurrence != pending.Occurrence {
		return branch, false
	}
	branch.PendingFlagValue = &pending
	return branch, true
}

// settleNextCompletionShortcut applies the first not-yet-expanded shortcut
// selected within the already-processed lexical frontier. Prefixes are
// inspected through the ordinary grammar analyzer, so shortcut recognition and
// the canonical target remain the same semantic selection operation.
func settleNextCompletionShortcut(ctx context.Context, operation *completionOperation, invocation *invocation, expanded map[InputOriginID]struct{}, trailingAppend, processed int) (completionShortcutSettlement, error) {
	cursor := operation.input.analysisCursorArgument
	if processed > cursor {
		processed = cursor
	}
	for boundary := 1; boundary <= processed; boundary++ {
		prefix := analyzeGrammarPrefix(ctx, operation.invocation, boundary, standardGrammarDemands)
		if code, err := invocation.supplyFailure(); err != nil {
			return completionShortcutSettlement{}, operationDiagnosticFailure(operation.invocation, code, "invocation value supply failed", err)
		}
		selection, ok := selectedShortcutFromPrefix(operation.invocation, prefix, expanded, boundary, cursor)
		if !ok {
			continue
		}
		residualEnd := len(operation.invocation.Args()) - trailingAppend
		prepend := selection.definition.Args()
		appendArgs := selection.definition.AppendArgs()
		_, err := operation.invocation.ApplyShortcut(selection, residualEnd)
		if err != nil {
			panic("cli: accepted completion shortcut state is inconsistent")
		}
		expanded[selection.input] = struct{}{}
		cursor += len(prepend)
		processedDelta := len(prepend)

		// Fixed prepend argv is lexically before every later residual token, so
		// expand that generated range immediately through the shared response
		// session. Fixed append argv remains physically after the residual cursor;
		// settleCompletionShortcutPrefix expands the final trailing range only
		// after all shortcut splices are complete, while leaving the cursor unowned.
		prependStart := selection.selectorIndex + 1
		prependStop := prependStart + len(prepend)
		if len(prepend) != 0 {
			settledStop, expandErr := settleResponseRange(ctx, operation.invocation, operation.invocation.analysis, prependStart, prependStop, grammarTokenIndex{})
			delta := settledStop - prependStop
			cursor += delta
			processedDelta += delta
			if expandErr != nil {
				operation.input.analysisCursorArgument = cursor
				return completionShortcutSettlement{}, expandErr
			}
		}
		operation.input.analysisCursorArgument = cursor
		result := completionShortcutSettlement{
			changed:        true,
			processedDelta: processedDelta,
			trailingAppend: trailingAppend + len(appendArgs),
		}
		return result, nil
	}
	settlement := completionShortcutSettlement{
		trailingAppend: trailingAppend,
	}
	return settlement, nil
}

package cli

import "context"

type completionShortcutState struct {
	supplyBlocked  *grammarResult
	tailFailure    error
	trailingAppend int
}

// settleShortcut settles fixed shortcut input around the
// incomplete cursor without changing lexical order. Response references in
// ordinary/prepended input and in the final fixed append suffix share one
// operation-local expansion session; the cursor itself remains unowned while
// the suffix is expanded and later analyzed under canonical target grammar.
func (op *completionOperation) settleShortcut(ctx context.Context) (completionShortcutState, error) {
	if !op.needsShortcutSettlement() {
		return completionShortcutState{}, nil
	}
	invocation := op.invocation
	settled, err := settleInputRange(ctx, invocation, 0, op.input.analysisCursorArgument, grammarTokenIndex{}, false)
	op.input.analysisCursorArgument = settled.stop
	trailingAppend := settled.trailingAppend
	state := completionShortcutState{
		trailingAppend: trailingAppend,
		supplyBlocked:  settled.supplyBlocked,
	}
	if err != nil {
		return state, err
	}
	if trailingAppend == 0 {
		return state, nil
	}
	if state.supplyBlocked != nil {
		return state, nil
	}

	args := invocation.Args()
	tailStart := len(args) - trailingAppend
	// Settle the cursor-demanded facts and immediate namespace on the branch
	// that becomes the common prefix. Candidate discovery may legitimately
	// depend on a provider child already demanded at the cursor, but the fixed
	// tail itself is not inspected here.
	prefix := analyzeGrammarPrefix(ctx, invocation, op.input.analysisCursorArgument, standardGrammarDemands)
	if prefix.CommandPathOpen() && prefix.PendingFlagValue == nil {
		demand := grammarNamespaceDemand{
			Command: prefix.Current,
			Grammar: prefix.Grammar,
		}
		invocation.analysis.namespace(ctx, invocation, demand)
	}
	// Capture the one quiescent accepted prefix before any fixed-tail expansion.
	// Ordinary residual work and every candidate-conditioned proof fork from this
	// exact snapshot, so accepted facts and the input being proved share a
	// source. The operation owns the acquisition ledger; each continuation owns
	// its fixed-tail input, cursor, response accounting and publication.
	op.commonPrefix = invocation.analysis.forkDetached()
	op.commonPrefixTail = trailingAppend
	if !hasResponseMarker(args[tailStart:]) {
		return state, nil
	}

	if !op.ordinaryShortcutCursorPossible(ctx) {
		return state, nil
	}
	// The ordinary continuation forks from the common prefix too; it must not
	// publish its fixed-tail work into the shared prefix.
	invocation.analysis = op.commonPrefix.forkDetached()

	skip := grammarTokenAt(op.input.analysisCursorArgument)
	settled, err = settleInputRange(ctx, invocation, tailStart, len(args), skip, true)
	if err != nil {
		state.tailFailure = acceptedResponseFailure(invocation, err)
		// The failed ordinary continuation is not authority for independent
		// candidate work. Restore a fresh ordinary view from the common
		// prefix; candidate proofs fork from the common prefix directly.
		invocation.analysis = op.commonPrefix.forkDetached()
		return state, nil
	}
	state.trailingAppend = settled.stop - tailStart
	state.supplyBlocked = settled.supplyBlocked
	return state, nil
}

func (op *completionOperation) needsShortcutSettlement() bool {
	if op == nil || op.invocation == nil || op.invocation.analysis == nil || op.input.analysisCursorArgument <= 0 {
		return false
	}
	args := op.invocation.analysis.args
	cursor := min(op.input.analysisCursorArgument, len(args))
	if hasResponseMarker(args[:cursor]) {
		return true
	}
	return op.invocation.analysis.model.maySelectShortcut()
}

// ordinaryShortcutCursorPossible reports whether the cursor can own an ordinary
// residual continuation under its own grammar. It is a structural frontier
// check, not a candidate-selection decision.
func (op *completionOperation) ordinaryShortcutCursorPossible(ctx context.Context) bool {
	prefix := analyzeGrammarPrefix(ctx, op.invocation, op.input.analysisCursorArgument, standardGrammarDemands)
	if prefix.PendingFlagValue != nil {
		return true
	}
	if prefix.HelpPath() || prefix.TerminalAction() {
		return false
	}
	argument := op.invocation.analysis.args[op.input.analysisCursorArgument]
	selected := analyzeCompletionDefaultScope(ctx, op.invocation, prefix, op.input.analysisCursorArgument, argument, standardGrammarDemands)
	if !selected.Settled {
		return false
	}
	if selected.StructuralOwner {
		return false
	}
	prefix = selected.Prefix
	grammar, ok := operationGrammarScope(op.invocation, op.invocation.analysis, prefix.Grammar.SelectedProfiles)
	if !ok {
		return false
	}
	dialect, ok := grammar.Dialect(prefix.Current)
	if !ok {
		return false
	}
	frontier := prefix.argumentFrontier.clone()
	forms := grammar.ArgumentForms(prefix.Current)
	if !frontier.matches(forms) {
		args := op.invocation.Args()
		frontier.rebuild(forms, args, prefix.GenericEndOfOptions)
	}
	window := globalFlagRecognitionWindow(prefix.FlagsEnabled, prefix.route, dialect)
	return frontier.hasCandidate(op.input.analysisCursorArgument, argument, prefix.GenericEndOfOptions, window)
}

func hasResponseMarker(args []string) bool {
	const minimumEscapedArgumentLength = 2
	for _, argument := range args {
		if len(argument) < minimumEscapedArgumentLength {
			continue
		}
		escapedMarker := argument[0] == '\\' && argument[1] == '@'
		responseMarker := argument[0] == '@' || escapedMarker
		if responseMarker {
			return true
		}
	}
	return false
}

func (op *completionOperation) shortcutPendingFlag(ctx context.Context, prefix grammarPrefixResult) (grammarPrefixResult, bool) {
	if prefix.PendingFlagValue == nil {
		return prefix, true
	}
	cursor := op.input.analysisCursorArgument
	if cursor < 0 || cursor >= len(op.invocation.analysis.args) {
		return prefix, true
	}
	pending := *prefix.PendingFlagValue
	// Grammar consumes the fixed suffix with one representative value token.
	// Restore the real pending occurrence before the callback observes it.
	analysis := op.invocation.analysis
	input := ownedGrammarInput(analysis, len(analysis.args))
	binding := op.invocation.syntheticScannerBinding()
	input.substitute(cursor, "shortcut-completion-value", binding)
	continuation := analyzeGrammarArgumentsPrefix(ctx, op.invocation, input, grammarTokenIndex{}, standardGrammarDemands)
	if cursor >= len(continuation.Grammar.Ownership) {
		return continuation, false
	}
	if continuation.Grammar.failed() {
		return continuation, false
	}
	if len(continuation.Grammar.IncompleteNamespaces) != 0 {
		return continuation, false
	}
	owner := continuation.Grammar.Ownership[cursor]
	if owner.Role != tokenRoleFlagValue {
		return continuation, false
	}
	if owner.Flag != pending.Flag || owner.FlagSpelling != pending.Spelling {
		return continuation, false
	}
	if owner.Command != pending.Command || owner.Destination != pending.Destination {
		return continuation, false
	}
	if owner.Form != pending.Form || owner.Occurrence != pending.Occurrence {
		return continuation, false
	}
	continuation.PendingFlagValue = &pending
	return continuation, true
}

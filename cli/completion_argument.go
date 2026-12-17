package cli

import (
	"cmp"
	"context"
	"slices"
)

// completeArgumentCursor resolves every viable positional target independently.
// The incomplete cursor contribution never enters value analysis. Each target
// is evaluated into an isolated local result and only then merged, preserving
// target-local fallback/atomicity while retaining valid peer targets on failure.
func (op *completionOperation) completeArgumentCursor(ctx context.Context, model *model, reference Reference, prefix grammarPrefixResult, result Completion, analysis argumentCompletionAnalysis) (Completion, error) {
	if !analysis.Settled {
		result.Partial = true
		return result, nil
	}
	if analysis.Ambiguous {
		result.Partial = true
		presentation := op.invocation.FrameworkPresentation()
		report := payload{
			Presentation: presentation,
			Diagnostics: []diagnostic{{
				Code:             string(DiagnosticAmbiguousCompletionTarget),
				Message:          "ambiguous completion target",
				FrameworkMessage: true,
			}},
		}
		failure := retainDiagnosticFailure(report, nil)
		return result, failure
	}
	if len(analysis.Targets) == 0 {
		return result, nil
	}

	type targetWork struct {
		targetIndex int
		projection  projectedArgumentCompletionTarget
		prefix      grammarPrefixResult
	}

	work := make([]targetWork, 0, len(analysis.Targets))
	for _, semanticTarget := range analysis.Targets {
		projection, ok := projectArgumentCompletionTarget(model, reference, prefix.Current, semanticTarget)
		if !ok {
			continue
		}
		targetIndex := len(result.Targets)
		result.Targets = append(result.Targets, projection.public)
		targetPrefix := prefix
		if semanticTarget.Allocation.Form.present() {
			targetPrefix.Grammar.Arguments = semanticTarget.Allocation
		}
		work = append(work, targetWork{
			targetIndex: targetIndex,
			projection:  projection,
			prefix:      targetPrefix,
		})
	}
	compareWork := func(left, right targetWork) int {
		positionOrder := cmp.Compare(left.projection.term.meta.position, right.projection.term.meta.position)
		targetOrder := cmp.Compare(left.targetIndex, right.targetIndex)
		return cmp.Or(positionOrder, targetOrder)
	}
	slices.SortStableFunc(work, compareWork)

	baseReplace := result.Replace
	var failures []error
	for _, targetWork := range work {
		semanticTarget := targetWork.projection.semantic
		projection := targetWork.projection
		targetIndex := targetWork.targetIndex

		local := completionProposal{
			Replace: baseReplace,
		}
		targetPrefix := targetWork.prefix
		var targetErr error
		var ordinaryCount int
		if semanticTarget.Kind == ArgumentTermValue {
			local, targetErr = op.completeDomainCandidates(ctx, targetPrefix.Grammar, local, reference.Locale, semanticTarget.Destination)
			result.Partial = result.Partial || local.Partial
			if targetErr != nil {
				result.Partial = true
				failures = append(failures, targetErr)
			}
			mergeErr := admitContribution(&result, local, targetIndex, baseReplace)
			if mergeErr != nil {
				result.Partial = true
				presentation := op.invocation.FrameworkPresentation()
				domainReport := payload{
					Presentation: presentation,
					Diagnostics: []diagnostic{{
						Code:             string(DiagnosticInvalidCompletionContribution),
						Message:          "incompatible completion domain contribution",
						FrameworkMessage: true,
					}},
				}
				retainedFailure := retainDiagnosticFailure(domainReport, mergeErr)
				failures = append(failures, retainedFailure)
			} else {
				// Only admitted domain items have target-local fallback authority.
				ordinaryCount = len(local.Items)
			}
			// A failed target domain retains its own failure and committed
			// entries. An independent callback producer still runs; only its
			// declared prerequisite closure may block it.
			local = completionProposal{
				Replace: baseReplace,
			}
		}
		switch semanticTarget.Kind {
		case ArgumentTermLiteral:
			local = completeLiteralArgumentTarget(local, op, projection)
		default:
			local, targetErr = op.completeArgumentTarget(ctx, reference, targetPrefix, result.Selection, local, projection, ordinaryCount, len(analysis.Targets) == 1)
		}
		// The local result is a committed prefix, not the failed callback's
		// draft. Merge the accepted portion through the normal transaction.
		if targetErr != nil {
			result.Partial = true
			failures = append(failures, targetErr)
			if local.Delegation != nil {
				panic("cli: failed completion target returned delegation")
			}
		}
		result.Partial = result.Partial || local.Partial
		if local.Delegation != nil {
			// Delegation is legal only after one authoritative transfer owner and
			// is exclusive with every semantic/native result in this operation.
			if len(analysis.Targets) != 1 || len(result.Items) != 0 || len(result.NativeRequests) != 0 ||
				len(result.Targets) != 1 {
				result.Partial = true
				presentation := op.invocation.FrameworkPresentation()
				delegationReport := payload{
					Presentation: presentation,
					Diagnostics: []diagnostic{{
						Code:             string(DiagnosticUnsupportedCompletionDelegation),
						Message:          "completion delegation is not exclusive",
						FrameworkMessage: true,
					}},
				}
				failure := retainDiagnosticFailure(delegationReport, nil)
				failures = append(failures, failure)
				continue
			}
			result.Delegation = cloneCompletionDelegation(local.Delegation)
			return result, joinOrdered(failures...)
		}
		mergeErr := admitContribution(&result, local, targetIndex, baseReplace)
		if mergeErr != nil {
			result.Partial = true
			presentation := op.invocation.FrameworkPresentation()
			targetReport := payload{
				Presentation: presentation,
				Diagnostics: []diagnostic{{
					Code:             string(DiagnosticInvalidCompletionContribution),
					Message:          "incompatible completion target contribution",
					FrameworkMessage: true,
				}},
			}
			failure := retainDiagnosticFailure(targetReport, mergeErr)
			failures = append(failures, failure)
		}
	}
	return result, joinOrdered(failures...)
}

type projectedArgumentCompletionTarget struct {
	semantic   argumentCompletionTarget
	public     CompletionTarget
	term       argumentTermRecord
	form       argumentFormRecord
	publicTerm ArgumentTermReference
}

func projectArgumentCompletionTarget(model *model, reference Reference, command CommandID, target argumentCompletionTarget) (projectedArgumentCompletionTarget, bool) {
	term, ok := model.ArgumentTerm(target.Term)
	if !ok {
		return projectedArgumentCompletionTarget{}, false
	}
	form, ok := model.ArgumentForm(target.Form)
	if !ok {
		return projectedArgumentCompletionTarget{}, false
	}
	if form.command != command {
		return projectedArgumentCompletionTarget{}, false
	}
	publicTerm, ok := reference.ArgumentTerms[target.Term]
	if !ok {
		return projectedArgumentCompletionTarget{}, false
	}
	if !publicTerm.Available {
		return projectedArgumentCompletionTarget{}, false
	}
	publicForm, ok := reference.ArgumentForms[target.Form]
	if !ok {
		return projectedArgumentCompletionTarget{}, false
	}
	if !publicForm.Available {
		return projectedArgumentCompletionTarget{}, false
	}
	publicCommand, ok := reference.Commands[command]
	if !ok {
		return projectedArgumentCompletionTarget{}, false
	}
	kind := CompletionTargetArgument
	switch target.Kind {
	case ArgumentTermLiteral:
		kind = CompletionTargetLiteral
		if publicTerm.EndOfOptions {
			kind = CompletionTargetEndOfOptions
		}
	case ArgumentTermTokens:
		kind = CompletionTargetTokenLanguage
	case ArgumentTermRemainder:
		kind = CompletionTargetRemainder
	case ArgumentTermPassThrough:
		kind = CompletionTargetPassThrough
	case ArgumentTermValue:
	default:
		return projectedArgumentCompletionTarget{}, false
	}
	result := projectedArgumentCompletionTarget{
		semantic: target,
		public: CompletionTarget{
			Kind:           kind,
			Command:        publicCommand.ID,
			CommandPath:    append([]string(nil), publicCommand.Path...),
			ValueID:        publicTerm.Destination,
			ArgumentFormID: publicForm.ID,
			TermIndex:      target.TermIndex,
			Name:           publicTerm.Name,
			Spelling:       publicTerm.Literal,
			Occurrence:     target.Element,
		},
		term:       term,
		form:       form,
		publicTerm: publicTerm,
	}
	return result, true
}

func completeLiteralArgumentTarget(local completionProposal, operation *completionOperation, projection projectedArgumentCompletionTarget) completionProposal {
	term := projection.publicTerm
	if term.Literal == "" {
		return local
	}
	candidate := CompletionCandidate{
		Value:          term.Literal,
		DisplayText:    term.Literal,
		Description:    term.Description,
		Kind:           CompletionCandidateKeyword,
		LifecycleState: term.LifecycleState,
	}
	query := operation.query()
	matcher := prepareMatcher(operation.input, query)
	scratch := matchScratch{}
	match, ok := matcher.matchCandidate(candidate, &scratch)
	if !ok {
		return local
	}
	item := projectCompletionCandidate(candidate, operation.input.client)
	item.Declaration = DeclarationIdentity{
		Kind:         DeclarationKindArgumentTerm,
		ArgumentTerm: term.ID,
	}
	item.TargetIndexes = []int{0}
	item.Match = match
	local.Items = append(local.Items, item)
	return local
}

func (op *completionOperation) completeArgumentTarget(ctx context.Context, reference Reference, prefix grammarPrefixResult, selection CommandSelection, local completionProposal, projection projectedArgumentCompletionTarget, ordinaryCount int, authoritativeSingleTarget bool) (completionProposal, error) {
	target := projection.semantic
	publicTarget := projection.public
	term := projection.term
	form := projection.form
	completion, hasCompletion := term.Completion()
	if !hasCompletion {
		return local, nil
	}

	if completion.kind == completionDeclarationKindNative {
		nativeKind, nativeMode, ok := completion.Native()
		if ok && completionNativeSupported(op.input.client.Capabilities.Native, nativeKind) &&
			nativeCompletionTierActive(nativeMode, ordinaryCount+len(local.Items), 0) {
			nativeRequest := CompletionNativeRequest{
				Kind:        nativeKind,
				Mode:        nativeMode,
				TargetIndex: 0,
			}
			local.NativeRequests = append(local.NativeRequests, nativeRequest)
		}
		return local, nil
	}

	if err := op.invocation.finalizeSupplies(ctx, prefix.Grammar.Selection); err != nil {
		// The invocation owner retains and publishes this failure once.
		local.Partial = true
		return local, nil //nolint:nilerr // Supply failure is retained and published once by the invocation owner.
	}

	callback, _ := op.invocation.analysis.callbacks.argumentCompletion(term.meta.id)
	if !callback.present() {
		panic("cli: accepted argument completion has no callback")
	}

	requirements := completion.dependencies

	callbackDependencies, callbackValues, ready, dependencyErr := op.dependencies(ctx, prefix, requirements)
	if !ready {
		local.Partial = true
		return local, dependencyErr
	}
	requirementIDs := dependencyRequirementIDs(requirements)
	configuration, ok := op.invocation.analysis.configurationForDestinations(form.command, requirementIDs, callbackValues.Destinations)
	if !ok {
		panic("cli: accepted completion callback has no analysis configuration")
	}
	currentText := op.invocation.analysis.args[op.input.analysisCursorArgument]
	currentReplace := CompletionRange{
		Start: 0,
		End:   len(currentText),
	}

	switch completion.kind {
	case completionDeclarationKindValue:
		ownedSelection := cloneCommandSelection(selection)
		request := ValueCompletionRequest{
			Locale:           reference.Locale,
			Dependencies:     callbackDependencies,
			Target:           publicTarget,
			Selection:        ownedSelection,
			Text:             currentText,
			Cursor:           op.input.cursor.Byte,
			Replace:          currentReplace,
			WorkingDirectory: op.invocation.input.workingDirectory,
			Trigger:          op.input.trigger,
			Limit:            op.input.limit,
		}
		contribution, err := callback.Value(ctx, configuration, request)
		if err != nil {
			presentation := op.invocation.FrameworkPresentation()
			report := payload{
				Presentation: presentation,
				Diagnostics: []diagnostic{{
					Code:             string(DiagnosticCompletionFailure),
					Message:          completionCallbackFailedMessage,
					FrameworkMessage: true,
				}},
			}
			failure := retainDiagnosticFailure(report, err)
			return local, failure
		}
		applied, err := op.valueProposal(local, contribution, completion, ordinaryCount)
		if err != nil {
			failure := op.invalidContribution(err)
			return local, failure
		}
		return applied, nil

	case completionDeclarationKindTokenLanguage:
		tokens := make([]string, 0, len(target.PriorIndices))
		args := op.invocation.Args()
		for _, index := range target.PriorIndices {
			if index < 0 || index >= len(args) {
				panic("cli: accepted token-language completion target index is out of range")
			}
			tokens = append(tokens, args[index])
		}
		ownedSelection := cloneCommandSelection(selection)
		nativeRequest := TokenLanguageCompletionRequest{
			Locale:           reference.Locale,
			Dependencies:     callbackDependencies,
			Target:           publicTarget,
			Selection:        ownedSelection,
			Tokens:           tokens,
			Text:             currentText,
			Cursor:           op.input.cursor.Byte,
			Replace:          currentReplace,
			WorkingDirectory: op.invocation.input.workingDirectory,
			Trigger:          op.input.trigger,
			Limit:            op.input.limit,
		}
		contribution, err := callback.TokenLanguage(ctx, configuration, nativeRequest)
		if err != nil {
			presentation := op.invocation.FrameworkPresentation()
			report := payload{
				Presentation: presentation,
				Diagnostics: []diagnostic{{
					Code:             string(DiagnosticCompletionFailure),
					Message:          completionCallbackFailedMessage,
					FrameworkMessage: true,
				}},
			}
			failure := retainDiagnosticFailure(report, err)
			return local, failure
		}
		applied, err := op.valueProposal(local, contribution, completion, ordinaryCount)
		if err != nil {
			failure := op.invalidContribution(err)
			return local, failure
		}
		return applied, nil

	case completionDeclarationKindDelegation, completionDeclarationKindDelegatedResult:
		if !authoritativeSingleTarget ||
			(target.Kind != ArgumentTermRemainder && target.Kind != ArgumentTermPassThrough) {
			presentation := op.invocation.FrameworkPresentation()
			report := payload{
				Presentation: presentation,
				Diagnostics: []diagnostic{{
					Code:             string(DiagnosticUnsupportedCompletionDelegation),
					Message:          "completion delegation lacks one authoritative transfer owner",
					FrameworkMessage: true,
				}},
			}
			failure := retainDiagnosticFailure(report, nil)
			return local, failure
		}
		args := make([]string, 0, len(target.PriorIndices)+1)
		operationArgs := op.invocation.Args()
		for _, index := range target.PriorIndices {
			if index < 0 || index >= len(operationArgs) {
				panic("cli: accepted delegation completion target index is out of range")
			}
			args = append(args, operationArgs[index])
		}
		args = append(args, currentText)
		ownedSelection := cloneCommandSelection(selection)
		delegationRequest := CompletionDelegationRequest{
			Locale:           reference.Locale,
			Dependencies:     callbackDependencies,
			Target:           publicTarget,
			Selection:        ownedSelection,
			WorkingDirectory: op.invocation.input.workingDirectory,
			Args:             append([]string(nil), args...),
			Cursor: CompletionCursor{
				Argument: len(args) - 1,
				Byte:     op.input.cursor.Byte,
			},
		}
		if completion.kind == completionDeclarationKindDelegatedResult {
			contribution, err := callback.DelegatedResult(ctx, configuration, delegationRequest)
			if err != nil {
				presentation := op.invocation.FrameworkPresentation()
				report := payload{Presentation: presentation, Diagnostics: []diagnostic{{
					Code: string(DiagnosticCompletionFailure), Message: completionCallbackFailedMessage, FrameworkMessage: true,
				}}}
				return local, retainDiagnosticFailure(report, err)
			}
			applied, err := op.valueProposal(local, contribution, completion, ordinaryCount)
			if err != nil {
				return local, op.invalidContribution(err)
			}
			return applied, nil
		}
		delegation, err := callback.Delegation(ctx, configuration, delegationRequest)
		if err != nil {
			presentation := op.invocation.FrameworkPresentation()
			report := payload{
				Presentation: presentation,
				Diagnostics: []diagnostic{{
					Code:             string(DiagnosticCompletionFailure),
					Message:          "completion delegation failed",
					FrameworkMessage: true,
				}},
			}
			failure := retainDiagnosticFailure(report, err)
			return local, failure
		}
		if !validCompletionDelegation(delegation) {
			presentation := op.invocation.FrameworkPresentation()
			report := payload{
				Presentation: presentation,
				Diagnostics: []diagnostic{{
					Code:             string(DiagnosticInvalidCompletionContribution),
					Message:          "invalid completion delegation",
					FrameworkMessage: true,
				}},
			}
			failure := retainDiagnosticFailure(report, errInvalidCompletionContribution)
			return local, failure
		}
		local.Delegation = cloneCompletionDelegation(&delegation)
		return local, nil
	default:
		panic("cli: accepted completion declaration has invalid kind")
	}
}

func validCompletionDelegation(delegation CompletionDelegation) bool {
	if delegation.Cursor.Argument < 0 || delegation.Cursor.Argument >= len(delegation.Args) {
		return false
	}
	return delegation.Cursor.Byte >= 0 && delegation.Cursor.Byte <= len(delegation.Args[delegation.Cursor.Argument])
}

func cloneCompletionDelegation(delegation *CompletionDelegation) *CompletionDelegation {
	if delegation == nil {
		return nil
	}
	clone := *delegation
	clone.Args = append([]string(nil), delegation.Args...)
	return &clone
}

// completeDomainCandidates settles only the target's domain demand and
// projects the entries that the authoritative model actually accepted. Static
// entries do not require invocation supplies; failure of dynamic demand does
// not erase another accepted domain source. Readiness remains separate from
// the committed candidate prefix and the retained failure.
func (op *completionOperation) completeDomainCandidates(ctx context.Context, grammar grammarResult, result completionProposal, locale Locale, destination ValueID) (completionProposal, error) {
	invocation := op.invocation
	model := invocation.analysis.model
	if !model.hasValueDomain(destination) {
		return result, nil
	}
	ready := true
	var failure error
	if model.hasDynamicDomain(destination) {
		if err := invocation.finalizeSupplies(ctx, grammar.Selection); err != nil {
			ready = false
		} else {
			outcomes := invocation.analysis.materializeTargetDomains(ctx, invocation, grammar, destination)
			model = invocation.analysis.model
			domainFailure := domainFailures(outcomes)
			failure = domainFailure.failure()
			if blocked := domainBlockers(outcomes); len(blocked) != 0 {
				blockedFailure := op.blocked(model, blocked)
				failure = joinOrdered(failure, blockedFailure)
				ready = false
			}
		}
	}
	result, projectionErr := appendCompletionDomainCandidates(result, op, model, locale, destination)
	ready = ready && failure == nil && projectionErr == nil
	result.Partial = result.Partial || !ready
	return result, joinOrdered(failure, projectionErr)
}

// appendCompletionDomainCandidates reads only the accepted domain sources used
// by this destination. It does not allocate a full Reference or hold an
// operation snapshot across a domain publication transition.
func appendCompletionDomainCandidates(result completionProposal, operation *completionOperation, model *model, locale Locale, destination ValueID) (completionProposal, error) {
	domains := model.ValueDomains()
	owners := domainEntryPresentationOwners(domains)
	application := model.Application()
	scheme := application.release
	release := scheme.current()
	query := operation.query()
	matcher := prepareMatcher(operation.input, query)
	scratch := matchScratch{}
	for _, domain := range domains {
		var used bool
		for _, use := range domain.uses {
			if use.destination == destination {
				used = true
				break
			}
		}
		if !used {
			continue
		}
		for _, entryID := range domain.entries() {
			entry, ok := model.DomainEntry(entryID)
			if !ok {
				continue
			}
			state, err := referenceLifecycleState(scheme, entry.lifecycle, release)
			if err != nil {
				return result, errInvalidStaticProjectionInput
			}
			if !referenceAvailable(state) {
				continue
			}
			if operation.input.visibility != CompletionVisibilityAllInvocable && entry.hidden {
				continue
			}
			localization := application.localization
			if presentation, ok := owners[entryID]; ok {
				localization = presentation.localizationOr(localization)
			}
			entryDescription := entry.Description()
			description := referenceText(localization, string(locale), entryDescription)
			candidate := CompletionCandidate{
				Value:          entry.name,
				DisplayText:    entry.name,
				Description:    description,
				Kind:           CompletionCandidateValue,
				LifecycleState: state,
			}
			match, ok := matcher.matchCandidate(candidate, &scratch)
			if !ok {
				continue
			}
			item := projectCompletionCandidate(candidate, operation.input.client)
			item.Declaration = DeclarationIdentity{
				Kind:             DeclarationKindValueDomainEntry,
				ValueDomainEntry: entryID,
			}
			item.TargetIndexes = []int{0}
			item.Match = match
			result.Items = append(result.Items, item)
		}
	}
	return result, nil
}

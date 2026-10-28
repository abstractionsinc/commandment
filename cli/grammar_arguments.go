package cli

import (
	"context"
	"slices"
)

type formMatch struct {
	form       argumentFormGrammar
	allocation []termAllocation
}

type argumentFormClassification struct {
	form          ArgumentFormID
	allocation    []termAllocation
	status        argumentFormEvaluationStatus
	rejectionTerm ArgumentTermID
	err           error
}

func reduceArgumentFormClassifications(classifications []argumentFormClassification, tokenIndex grammarTokenIndex) (argumentAllocation, grammarIssue) {
	accepted := make([]argumentFormClassification, 0, len(classifications))
	var rejected []ArgumentFormID
	var failed []ArgumentFormID
	var firstRejected error
	var firstRejectedTerm ArgumentTermID
	var firstRejectedSet bool
	var failures []error
	for _, classification := range classifications {
		switch classification.status {
		case argumentFormEvaluationAccepted:
			accepted = append(accepted, classification)
		case argumentFormEvaluationRejected:
			rejected = append(rejected, classification.form)
			if !firstRejectedSet {
				firstRejectedSet = true
				firstRejected = classification.err
				firstRejectedTerm = classification.rejectionTerm
			}
		case argumentFormEvaluationFailed:
			failed = append(failed, classification.form)
			failures = appendError(failures, classification.err)
		case argumentFormEvaluationUnknown, argumentFormEvaluationNoMatch, argumentFormEvaluationAmbiguousAllocation:
		}
	}
	if len(failed) != 0 {
		result := grammarIssue{
			Kind:       grammarIssueArgumentFormFailure,
			TokenIndex: tokenIndex,
			Forms:      failed,
			Err:        joinOrdered(failures...),
		}
		return argumentAllocation{}, result
	}
	if len(accepted) > 1 {
		ids := make([]ArgumentFormID, len(accepted))
		for i, classification := range accepted {
			ids[i] = classification.form
		}
		result := grammarIssue{
			Kind:       grammarIssueAmbiguousArgumentForm,
			TokenIndex: tokenIndex,
			Forms:      ids,
		}
		return argumentAllocation{}, result
	}
	if len(accepted) == 1 {
		allocation := argumentAllocation{
			Form:  accepted[0].form,
			Terms: cloneTermAllocations(accepted[0].allocation),
		}
		return allocation, grammarIssue{}
	}
	if len(rejected) != 0 {
		result := grammarIssue{
			Kind:         grammarIssueRejectedArgumentForm,
			TokenIndex:   tokenIndex,
			Forms:        rejected,
			ArgumentTerm: firstRejectedTerm,
			Err:          firstRejected,
		}
		return argumentAllocation{}, result
	}
	issue := grammarIssue{
		Kind:       grammarIssueNoArgumentForm,
		TokenIndex: tokenIndex,
	}
	return argumentAllocation{}, issue
}

func (scanner *grammarScanner) allocateArgumentFrontier(valueLanguages grammarValueLanguageDemandFunc, forms []argumentFormGrammar) (argumentAllocation, []argumentFormEvaluation, grammarIssue) {
	pathsByForm := make(map[ArgumentFormID][]argumentStructuralPath)
	for _, path := range scanner.argumentFrontier.paths {
		for _, candidate := range argumentPathCompletionVariants(path, ArgumentTermID(0)) {
			if candidate.term == len(candidate.terms) {
				pathsByForm[candidate.form.id] = appendUniqueArgumentPath(pathsByForm[candidate.form.id], candidate)
			}
		}
	}
	var matches []formMatch
	evaluations := make([]argumentFormEvaluation, 0, len(forms))
	for _, form := range forms {
		if !form.enabled {
			continue
		}
		paths := pathsByForm[form.id]
		if len(paths) == 0 {
			evaluations = append(evaluations, argumentFormEvaluation{
				Form:   form.id,
				Status: argumentFormEvaluationNoMatch,
			})
			continue
		}
		selected, ambiguous := selectCompleteArgumentPath(paths)
		allocation := argumentPathAllocation(selected, scanner.argumentFrontier.indices)
		if ambiguous {
			evaluations = append(evaluations, argumentFormEvaluation{
				Form:       form.id,
				Status:     argumentFormEvaluationAmbiguousAllocation,
				Allocation: cloneTermAllocations(allocation),
			})
			continue
		}
		matches = append(matches, formMatch{
			form:       form,
			allocation: allocation,
		})
	}
	if len(matches) == 0 {
		return argumentAllocation{}, evaluations, noArgumentFormMatchIssue(forms, scanner.args, scanner.argumentFrontier.indices, evaluations)
	}

	classifications := make([]argumentFormClassification, 0, len(matches))
	for _, match := range matches {
		status, rejectionTerm, err := scanner.operation.evaluateArgumentForm(scanner.ctx, scanner.result, valueLanguages, match.form, match.allocation, scanner.args)
		evaluations = append(evaluations, argumentFormEvaluation{
			Form:       match.form.id,
			Status:     status,
			Allocation: cloneTermAllocations(match.allocation),
			Err:        err,
		})
		classifications = append(classifications, argumentFormClassification{
			form:          match.form.id,
			allocation:    match.allocation,
			status:        status,
			rejectionTerm: rejectionTerm,
			err:           err,
		})
	}
	allocation, issue := reduceArgumentFormClassifications(classifications, firstIndex(scanner.argumentFrontier.indices))
	return allocation, evaluations, issue
}

func noArgumentFormMatchIssue(forms []argumentFormGrammar, args []string, indices []int, evaluations []argumentFormEvaluation) grammarIssue {
	var unavailable []ArgumentFormID
	for _, form := range forms {
		if form.enabled && allArgumentTermsEnabled(form) {
			continue
		}
		probe := form
		probe.enabled = true
		terms := probe.Terms()
		for index := range terms {
			terms[index].disabled = false
		}
		probe.terms = append([]argumentTermGrammar(nil), terms...)
		if _, match, ambiguous := matchForm(probe, args, indices); match || ambiguous {
			unavailable = append(unavailable, form.id)
		}
	}
	if len(unavailable) != 0 {
		result := grammarIssue{
			Kind:       grammarIssueUnavailableArgument,
			TokenIndex: firstIndex(indices),
			Forms:      unavailable,
		}

		return result
	}
	if len(indices) == 0 && len(forms) == 0 {
		return grammarIssue{}
	}
	var ambiguous []ArgumentFormID
	for _, evaluation := range evaluations {
		if evaluation.Status == argumentFormEvaluationAmbiguousAllocation {
			ambiguous = append(ambiguous, evaluation.Form)
		}
	}
	if len(ambiguous) != 0 {
		result := grammarIssue{
			Kind:       grammarIssueAmbiguousFormAllocation,
			TokenIndex: firstIndex(indices),
			Forms:      ambiguous,
		}

		return result
	}
	if term, ok := uniquelyMissingArgumentTerm(forms, args, indices); ok {
		issue := grammarIssue{
			Kind:         grammarIssueNoArgumentForm,
			ArgumentTerm: term,
		}
		return issue
	}
	issue := grammarIssue{
		Kind:       grammarIssueNoArgumentForm,
		TokenIndex: firstExcessArgumentIndex(forms, args, indices),
	}
	return issue
}

func uniquelyMissingArgumentTerm(forms []argumentFormGrammar, args []string, indices []int) (ArgumentTermID, bool) {
	var candidate ArgumentTermID
	var bestLiteralMatches int
	var bestSet bool
	for _, form := range forms {
		if !form.enabled || !allArgumentTermsEnabled(form) {
			continue
		}
		for _, term := range form.Terms() {
			if !term.Enabled() || term.count.Minimum() == 0 {
				continue
			}
			_, matched, _ := matchFormWithTermDeficit(form, term.id, args, indices)
			if !matched {
				continue
			}
			var literalMatches int
			for _, candidateTerm := range form.Terms() {
				if candidateTerm.Enabled() && candidateTerm.kind == ArgumentTermLiteral && candidateTerm.id != term.id {
					literalMatches++
				}
			}
			switch {
			case !bestSet || literalMatches > bestLiteralMatches:
				candidate = term.id
				bestLiteralMatches = literalMatches
				bestSet = true
			case literalMatches == bestLiteralMatches && candidate != term.id:
				candidate = ArgumentTermID(0)
			}
		}
	}
	return candidate, candidate.present()
}

func firstExcessArgumentIndex(forms []argumentFormGrammar, args []string, indices []int) grammarTokenIndex {
	for prefix := range slices.Backward(indices) {
		for _, form := range forms {
			if !form.enabled || !allArgumentTermsEnabled(form) {
				continue
			}
			_, matched, ambiguous := matchForm(form, args, indices[:prefix])
			if matched && !ambiguous {
				return grammarTokenAt(indices[prefix])
			}
		}
	}
	return firstIndex(indices)
}

func (operation *invocation) evaluateArgumentForm(ctx context.Context, grammar grammarResult, valueLanguages grammarValueLanguageDemandFunc, form argumentFormGrammar, allocation []termAllocation, args []string) (argumentFormEvaluationStatus, ArgumentTermID, error) {
	analysis := operation.analysis
	terms := make(map[ArgumentTermID]argumentTermGrammar, len(form.Terms()))
	for _, term := range form.Terms() {
		terms[term.id] = term
	}
	var rejected bool
	var rejection error
	var rejectionTerm ArgumentTermID
	var rejectionSet bool
	var failure error
	for _, owned := range allocation {
		term, ok := terms[owned.Term]
		if !ok {
			return argumentFormEvaluationFailed, ArgumentTermID(0), errInvalidValueLanguageInput
		}
		texts := make([]string, len(owned.Indices))
		for i, index := range owned.Indices {
			if index < 0 || index >= len(args) {
				return argumentFormEvaluationFailed, ArgumentTermID(0), errInvalidValueLanguageInput
			}
			texts[i] = args[index]
		}
		switch term.kind {
		case ArgumentTermLiteral,
			ArgumentTermRemainder,
			ArgumentTermPassThrough:
			continue
		case ArgumentTermTokens:
			language, ok := term.TokenLanguage()
			if !ok {
				return argumentFormEvaluationFailed, ArgumentTermID(0), errInvalidValueLanguageInput
			}
			outcome := operation.evaluateArgumentTokenLanguage(ctx, analysis, term.id, language, owned.Indices, texts)
			switch outcome.Kind() {
			case conversionOutcomeAccepted:
			case conversionOutcomeRejected:
				rejected = true
				if !rejectionSet {
					rejectionSet = true
					rejection = outcome.Err()
					rejectionTerm = owned.Term
				}
			default:
				if failure == nil {
					failure = outcome.Err()
				}
			}
		case ArgumentTermValue:
			if len(texts) == 0 {
				continue
			}
			destination, ok := term.Destination()
			if !ok {
				continue
			}
			definition, ok := analysisDestinationDefinition(analysis, destination)
			if !ok {
				continue
			}
			language, ok := definition.Language()
			if !ok {
				continue
			}
			language, ready, materializationErr := operation.materializeArgumentValueLanguage(
				ctx, analysis, grammar, valueLanguages, destination, language,
			)
			if materializationErr != nil {
				if failure == nil {
					failure = materializationErr
				}
				continue
			}
			if !ready {
				continue
			}
			for i, text := range texts {
				outcome := operation.evaluateValueLanguage(analysis, destination, language, text, owned.Indices[i])
				switch outcome.Kind() {
				case conversionOutcomeAccepted:
				case conversionOutcomeRejected:
					rejected = true
					if !rejectionSet {
						rejectionSet = true
						rejection = outcome.Err()
						rejectionTerm = owned.Term
					}
				default:
					if failure == nil {
						failure = outcome.Err()
					}
				}
			}
		case ArgumentTermUnknown, ArgumentTermSequence:
		}
	}
	if failure != nil {
		return argumentFormEvaluationFailed, ArgumentTermID(0), failure
	}
	if rejected {
		return argumentFormEvaluationRejected, rejectionTerm, rejection
	}
	return argumentFormEvaluationAccepted, ArgumentTermID(0), nil
}

func (operation *invocation) materializeArgumentValueLanguage(ctx context.Context, analysis *analysisState, grammar grammarResult, materialize grammarValueLanguageDemandFunc, destination ValueID, language valueLanguage) (valueLanguage, bool, error) {
	if !language.DynamicDomain() {
		return language, true, nil
	}
	if materialize == nil {
		return language, false, nil
	}
	state := materialize(operation, ctx, analysis, grammarValueLanguageDemand{
		Destination: destination,
		Grammar:     grammarDemandSnapshot(grammar),
	})
	if state.Err != nil {
		return language, false, state.Err
	}
	if !state.Ready {
		return language, false, errInvalidValueLanguageInput
	}
	definition, ok := analysisDestinationDefinition(analysis, destination)
	if !ok {
		return language, false, errInvalidValueLanguageInput
	}
	materialized, ok := definition.Language()
	if !ok || materialized.DynamicDomain() {
		return language, false, errInvalidValueLanguageInput
	}
	return materialized, true, nil
}

func allArgumentTermsEnabled(form argumentFormGrammar) bool {
	for _, term := range form.Terms() {
		if !term.Enabled() {
			return false
		}
	}
	return true
}

func firstIndex(indices []int) grammarTokenIndex {
	if len(indices) == 0 {
		return grammarTokenIndex{}
	}
	return grammarTokenAt(indices[0])
}

type argumentFrontier struct {
	indices []int
	forms   []argumentFormGrammar
	paths   []argumentStructuralPath
}

func newArgumentFrontier(forms []argumentFormGrammar) argumentFrontier {
	frontier := argumentFrontier{}
	frontier.reset(forms)
	return frontier
}

func (frontier *argumentFrontier) reset(forms []argumentFormGrammar) {
	frontier.forms = append(frontier.forms[:0], forms...)
	frontier.paths = frontier.paths[:0]
	for _, form := range forms {
		if !form.enabled {
			continue
		}
		declared := form.Terms()
		terms := make([]argumentTermGrammar, 0, len(declared))
		for _, term := range declared {
			if term.Enabled() {
				terms = append(terms, term)
			}
		}
		frontier.paths = append(frontier.paths, argumentStructuralPath{
			form:   form,
			terms:  terms,
			counts: make([]int, len(terms)),
		})
	}
}

func (frontier *argumentFrontier) matches(forms []argumentFormGrammar) bool {
	if len(frontier.forms) != len(forms) {
		return false
	}
	for index, form := range forms {
		current := frontier.forms[index]
		if current.id != form.id || current.enabled != form.enabled || len(current.terms) != len(form.terms) {
			return false
		}
		for termIndex, term := range form.terms {
			stored := current.terms[termIndex]
			if stored.id != term.id || stored.disabled != term.disabled {
				return false
			}
		}
	}
	return true
}

func (frontier *argumentFrontier) clone() argumentFrontier {
	cloned := argumentFrontier{
		indices: append([]int(nil), frontier.indices...),
		forms:   append([]argumentFormGrammar(nil), frontier.forms...),
		paths:   make([]argumentStructuralPath, 0, len(frontier.paths)),
	}
	for _, path := range frontier.paths {
		cloned.paths = append(cloned.paths, cloneArgumentPath(path))
	}
	return cloned
}

func (frontier *argumentFrontier) rebuild(forms []argumentFormGrammar, args []string, genericEndOfOptions grammarTokenIndex) {
	indices := append([]int(nil), frontier.indices...)
	frontier.reset(forms)
	frontier.indices = nil
	for _, index := range indices {
		if frontier.consume(args, index, genericEndOfOptions, nil) {
			continue
		}
		frontier.paths = nil
		frontier.indices = indices
		return
	}
}

type argumentPathTransition struct {
	source argumentStructuralPath
	term   argumentTermGrammar
	target argumentStructuralPath
}

type argumentPathPredicate func(argumentStructuralPath, argumentTermGrammar) bool

func (frontier *argumentFrontier) tokenTransitions(args []string, index int, genericEndOfOptions grammarTokenIndex, allow argumentPathPredicate) []argumentPathTransition {
	result := make([]argumentPathTransition, 0, len(frontier.paths))
	for _, path := range frontier.paths {
		result = append(result, argumentPathTokenTransitions(path, ArgumentTermID(0), args, index, genericEndOfOptions, allow)...)
	}
	return result
}

func (frontier *argumentFrontier) transitions(args []string, index int, genericEndOfOptions grammarTokenIndex, allow argumentPathPredicate) []argumentStructuralPath {
	var next []argumentStructuralPath
	for _, transition := range frontier.tokenTransitions(args, index, genericEndOfOptions, allow) {
		next = appendUniqueArgumentPath(next, transition.target)
	}
	return next
}

func (frontier *argumentFrontier) consume(args []string, index int, genericEndOfOptions grammarTokenIndex, allow argumentPathPredicate) bool {
	next := frontier.transitions(args, index, genericEndOfOptions, allow)
	if len(next) == 0 {
		return false
	}
	frontier.paths = next
	frontier.indices = append(frontier.indices, index)
	return true
}

func consumeArgumentPathWhere(path argumentStructuralPath, deficient ArgumentTermID, args []string, argumentIndex int, genericEndOfOptions grammarTokenIndex, allow argumentPathPredicate) []argumentStructuralPath {
	var result []argumentStructuralPath
	for _, transition := range argumentPathTokenTransitions(path, deficient, args, argumentIndex, genericEndOfOptions, allow) {
		result = appendUniqueArgumentPath(result, transition.target)
	}
	return result
}

func argumentPathTokenTransitions(path argumentStructuralPath, deficient ArgumentTermID, args []string, argumentIndex int, genericEndOfOptions grammarTokenIndex, allow argumentPathPredicate) []argumentPathTransition {
	var result []argumentPathTransition
	for _, candidate := range argumentPathVariants(path, deficient) {
		transition, ok := argumentVariantTokenTransition(candidate, deficient, args, argumentIndex, genericEndOfOptions, allow)
		if ok {
			result = append(result, transition)
		}
	}
	return result
}

func argumentVariantTokenTransition(candidate argumentStructuralPath, deficient ArgumentTermID, args []string, argumentIndex int, genericEndOfOptions grammarTokenIndex, allow argumentPathPredicate) (argumentPathTransition, bool) {
	if candidate.term >= len(candidate.terms) {
		return argumentPathTransition{}, false
	}
	term := candidate.terms[candidate.term]
	if allow != nil && !allow(candidate, term) {
		return argumentPathTransition{}, false
	}
	_, maximum, bounded := argumentTermCountBounds(term, deficient)
	count := candidate.counts[candidate.term]
	if bounded && count >= maximum {
		return argumentPathTransition{}, false
	}
	if !argumentTermMayConsumeAt(candidate, argumentIndex, genericEndOfOptions) {
		return argumentPathTransition{}, false
	}
	if term.kind == ArgumentTermLiteral && args[argumentIndex] != term.literal {
		return argumentPathTransition{}, false
	}
	next := cloneArgumentPath(candidate)
	next.counts[next.term]++
	if term.kind == ArgumentTermLiteral {
		next.term++
	}
	transition := argumentPathTransition{
		source: candidate,
		term:   term,
		target: next,
	}
	return transition, true
}

func (frontier *argumentFrontier) variants() []argumentStructuralPath {
	var result []argumentStructuralPath
	for _, path := range frontier.paths {
		for _, candidate := range argumentPathVariants(path, ArgumentTermID(0)) {
			result = appendUniqueArgumentPath(result, candidate)
		}
	}
	return result
}

func (frontier *argumentFrontier) retain(keep func(argumentStructuralPath) bool) {
	paths := frontier.paths[:0]
	for _, path := range frontier.paths {
		if keep(path) {
			paths = append(paths, path)
		}
	}
	frontier.paths = paths
}

type argumentStructuralPath struct {
	form   argumentFormGrammar
	terms  []argumentTermGrammar
	term   int
	counts []int
}

func matchForm(form argumentFormGrammar, args []string, indices []int) ([]termAllocation, bool, bool) {
	return matchFormAtBoundary(form, ArgumentTermID(0), args, indices, grammarTokenIndex{})
}

func matchFormWithTermDeficit(form argumentFormGrammar, deficient ArgumentTermID, args []string, indices []int) ([]termAllocation, bool, bool) {
	return matchFormAtBoundary(form, deficient, args, indices, grammarTokenIndex{})
}

func matchFormAtBoundary(form argumentFormGrammar, deficient ArgumentTermID, args []string, indices []int, genericEndOfOptions grammarTokenIndex) ([]termAllocation, bool, bool) {
	paths := argumentFormPrefixPaths(form, deficient, args, indices, genericEndOfOptions)
	complete := make([]argumentStructuralPath, 0, len(paths))
	for _, path := range paths {
		for _, candidate := range argumentPathCompletionVariants(path, deficient) {
			if candidate.term == len(candidate.terms) {
				complete = appendUniqueArgumentPath(complete, candidate)
			}
		}
	}
	if len(complete) == 0 {
		return nil, false, false
	}
	selected, ambiguous := selectCompleteArgumentPath(complete)
	return argumentPathAllocation(selected, indices), true, ambiguous
}

func argumentFormPrefixPaths(form argumentFormGrammar, deficient ArgumentTermID, args []string, indices []int, genericEndOfOptions grammarTokenIndex) []argumentStructuralPath {
	if !form.enabled {
		return nil
	}
	declared := form.Terms()
	terms := make([]argumentTermGrammar, 0, len(declared))
	for _, term := range declared {
		if term.Enabled() {
			terms = append(terms, term)
		}
	}
	paths := []argumentStructuralPath{{
		form:   form,
		terms:  terms,
		counts: make([]int, len(terms)),
	}}
	for _, index := range indices {
		var next []argumentStructuralPath
		for _, path := range paths {
			for _, candidate := range consumeArgumentPath(path, deficient, args, index, genericEndOfOptions) {
				next = appendUniqueArgumentPath(next, candidate)
			}
		}
		paths = next
		if len(paths) == 0 {
			break
		}
	}
	return paths
}

func argumentPathCompletionVariants(path argumentStructuralPath, deficient ArgumentTermID) []argumentStructuralPath {
	result := argumentPathVariants(path, deficient)
	for _, candidate := range append([]argumentStructuralPath(nil), result...) {
		if candidate.term >= len(candidate.terms) {
			continue
		}
		term := candidate.terms[candidate.term]
		if term.kind != ArgumentTermRemainder && term.kind != ArgumentTermPassThrough {
			continue
		}
		minimum, _, _ := argumentTermCountBounds(term, deficient)
		if candidate.counts[candidate.term] < minimum {
			continue
		}
		next := cloneArgumentPath(candidate)
		next.term++
		result = appendUniqueArgumentPath(result, next)
	}
	return result
}

func argumentPathVariants(path argumentStructuralPath, deficient ArgumentTermID) []argumentStructuralPath {
	result := []argumentStructuralPath{path}
	current := path
	for current.term < len(current.terms) {
		term := current.terms[current.term]
		minimum, _, _ := argumentTermCountBounds(term, deficient)
		if term.kind == ArgumentTermRemainder || term.kind == ArgumentTermPassThrough || current.counts[current.term] < minimum {
			break
		}
		current = cloneArgumentPath(current)
		current.term++
		result = appendUniqueArgumentPath(result, current)
	}
	return result
}

func consumeArgumentPath(path argumentStructuralPath, deficient ArgumentTermID, args []string, argumentIndex int, genericEndOfOptions grammarTokenIndex) []argumentStructuralPath {
	return consumeArgumentPathWhere(path, deficient, args, argumentIndex, genericEndOfOptions, nil)
}

func argumentTermCountBounds(term argumentTermGrammar, deficient ArgumentTermID) (int, int, bool) {
	if term.kind == ArgumentTermLiteral && term.id == deficient {
		return 0, 0, true
	}
	minimum := term.count.Minimum()
	maximum, bounded := term.count.Maximum()
	if term.id == deficient {
		maximum = minimum - 1
		minimum = 0
		bounded = true
	}
	return minimum, maximum, bounded
}

func argumentTermMayConsumeAt(path argumentStructuralPath, argumentIndex int, genericEndOfOptions grammarTokenIndex) bool {
	endOfOptions, present := genericEndOfOptions.value()
	if !present {
		return true
	}
	var passThrough int
	var hasPassThrough bool
	for index, term := range path.terms {
		if term.kind == ArgumentTermPassThrough {
			passThrough = index
			hasPassThrough = true
			break
		}
	}
	if !hasPassThrough {
		return true
	}
	if argumentIndex < endOfOptions {
		return path.term < passThrough
	}
	if argumentIndex > endOfOptions {
		return path.term == passThrough
	}
	return false
}

func cloneArgumentPath(path argumentStructuralPath) argumentStructuralPath {
	cloned := path
	cloned.counts = append([]int(nil), path.counts...)
	return cloned
}

func sameArgumentPath(left, right argumentStructuralPath) bool {
	if left.form.id != right.form.id || left.term != right.term || len(left.counts) != len(right.counts) {
		return false
	}
	for index := range left.counts {
		if left.counts[index] != right.counts[index] {
			return false
		}
	}
	return true
}

func appendUniqueArgumentPath(paths []argumentStructuralPath, candidate argumentStructuralPath) []argumentStructuralPath {
	for _, path := range paths {
		if sameArgumentPath(path, candidate) {
			return paths
		}
	}
	return append(paths, candidate)
}

// preferArgumentPaths applies declaration allocation preference only among
// structural histories of one argument form. Distinct forms are never ranked
// by Greedy or Minimal.
func preferArgumentPaths(paths []argumentStructuralPath) []argumentStructuralPath {
	remaining := append([]argumentStructuralPath(nil), paths...)
	if len(remaining) <= 1 {
		return remaining
	}
	form := remaining[0].form.id
	for _, path := range remaining[1:] {
		if path.form.id != form {
			return remaining
		}
	}
	for termIndex, term := range remaining[0].terms {
		minimum := remaining[0].counts[termIndex]
		maximum := minimum
		for _, path := range remaining[1:] {
			count := path.counts[termIndex]
			if count < minimum {
				minimum = count
			}
			if count > maximum {
				maximum = count
			}
		}
		if minimum == maximum {
			continue
		}
		var selected int
		switch term.allocation {
		case semanticArgumentAllocationGreedy:
			selected = maximum
		case semanticArgumentAllocationMinimal:
			selected = minimum
		default:
			return remaining
		}
		filtered := remaining[:0]
		for _, path := range remaining {
			if path.counts[termIndex] == selected {
				filtered = append(filtered, path)
			}
		}
		remaining = filtered
		if len(remaining) <= 1 {
			return remaining
		}
	}
	return remaining
}

func selectCompleteArgumentPath(paths []argumentStructuralPath) (argumentStructuralPath, bool) {
	remaining := preferArgumentPaths(paths)
	return remaining[0], len(remaining) > 1
}

// argumentPathMayCompleteWithSuffix is an optimistic structural feasibility
// test for fixed complete input. Suffix tokens may be skipped because another
// lexical owner could legitimately consume them. A false result therefore
// proves that the path cannot complete; a true result does not claim that it
// will complete under lexical orchestration.
func argumentPathMayCompleteWithSuffix(path argumentStructuralPath, args []string, start int, genericEndOfOptions grammarTokenIndex) bool {
	paths := []argumentStructuralPath{path}
	for index := start; index < len(args); index++ {
		if argumentPathsContainComplete(paths) {
			return true
		}
		next := append([]argumentStructuralPath(nil), paths...)
		for _, current := range paths {
			for _, transition := range argumentPathTokenTransitions(current, ArgumentTermID(0), args, index, genericEndOfOptions, nil) {
				next = appendUniqueArgumentPath(next, transition.target)
			}
		}
		paths = next
	}
	return argumentPathsContainComplete(paths)
}

func argumentPathsContainComplete(paths []argumentStructuralPath) bool {
	for _, path := range paths {
		for _, candidate := range argumentPathCompletionVariants(path, ArgumentTermID(0)) {
			if candidate.term == len(candidate.terms) {
				return true
			}
		}
	}
	return false
}

func argumentPathAllocation(path argumentStructuralPath, indices []int) []termAllocation {
	allocation := make([]termAllocation, 0, len(path.terms))
	var offset int
	for index, term := range path.terms {
		count := path.counts[index]
		allocation = append(allocation, termAllocation{
			Term:    term.id,
			Indices: append([]int(nil), indices[offset:offset+count]...),
		})
		offset += count
	}
	return allocation
}

func argumentPathTransferred(path argumentStructuralPath) bool {
	for index, term := range path.terms {
		if path.counts[index] == 0 {
			continue
		}
		if term.endOfOptions || term.kind == ArgumentTermRemainder {
			return true
		}
	}
	return false
}

func claimArgumentAllocation(result *grammarResult, model grammarView, allocation argumentAllocation) {
	if !allocation.Form.present() {
		return
	}
	var form argumentFormGrammar
	for _, candidate := range model.ArgumentForms(result.Selection.Selected) {
		if candidate.id == allocation.Form {
			form = candidate
			break
		}
	}
	termByID := make(map[ArgumentTermID]argumentTermGrammar)
	for _, term := range form.Terms() {
		termByID[term.id] = term
	}
	for _, termAllocation := range allocation.Terms {
		term := termByID[termAllocation.Term]
		role := tokenRolePositional
		switch term.kind {
		case ArgumentTermLiteral:
			role = tokenRoleLiteral
			if term.endOfOptions {
				role = tokenRoleEndOfOptions
			}
		case ArgumentTermTokens:
			role = tokenRoleTokenLanguage
		case ArgumentTermRemainder:
			role = tokenRoleRemainder
		case ArgumentTermPassThrough:
			role = tokenRolePassThrough
		case ArgumentTermUnknown, ArgumentTermSequence, ArgumentTermValue:
		}
		destination, _ := term.Destination()
		for element, index := range termAllocation.Indices {
			ownership := tokenOwnership{
				Role:         role,
				Command:      result.Selection.Selected,
				ArgumentForm: allocation.Form,
				ArgumentTerm: term.id,
				Destination:  destination,
				Element:      element,
			}
			claimToken(result, index, ownership)
		}
	}
}

package cli

import (
	"context"
	"slices"
)

type formMatch struct {
	form       argumentFormGrammar
	allocation []termAllocation
}

// argumentFailureObservation retains the conversion owner's occurrence identity.
// Independent evaluations may return the same application error.
type argumentFailureObservation struct {
	evaluation *conversionReceipt
	terms      []ArgumentTermID
	origins    []InputOriginID
	err        error
}

// argumentFailures collects first observations in semantic order. A failure
// before conversion admission has no frozen evaluation to deduplicate.
type argumentFailures struct {
	seen         map[*conversionReceipt]int
	observations []argumentFailureObservation
}

func (f *argumentFailures) add(observations []argumentFailureObservation) {
	for _, observation := range observations {
		if observation.evaluation == nil {
			if observation.err != nil {
				f.observations = append(f.observations, observation)
			}
			continue
		}
		if index, duplicate := f.seen[observation.evaluation]; duplicate {
			previous := &f.observations[index]
			for _, term := range observation.terms {
				if !slices.Contains(previous.terms, term) {
					previous.terms = append(previous.terms, term)
				}
			}
			for _, origin := range observation.origins {
				if !slices.Contains(previous.origins, origin) {
					previous.origins = append(previous.origins, origin)
				}
			}
			continue
		}
		if f.seen == nil {
			f.seen = make(map[*conversionReceipt]int)
		}
		f.seen[observation.evaluation] = len(f.observations)
		if observation.err != nil {
			f.observations = append(f.observations, observation)
		}
	}
}

func (f *argumentFailures) failure() error {
	causes := make([]error, len(f.observations))
	for index, observation := range f.observations {
		causes[index] = observation.err
	}
	return joinOrdered(causes...)
}

type formClassification struct {
	formOutcome

	form       ArgumentFormID
	allocation []termAllocation
}

type formRejection struct {
	term ArgumentTermID
	err  error
}

// formOutcome retains every independently established
// operational failure in canonical term and occurrence order.
type formOutcome struct {
	evaluated             bool
	materializationFailed bool
	rejection             *formRejection
	failures              []argumentFailureObservation
	blockedBy             []ValueID
}

func (o formOutcome) status() formStatus {
	switch {
	case !o.evaluated:
		return formUnknown
	case o.materializationFailed || len(o.failures) != 0:
		return formFailed
	case o.rejection != nil:
		return formRejected
	case len(o.blockedBy) != 0:
		return formBlocked
	default:
		return formAccepted
	}
}

func reduceArgumentFormClassifications(classifications []formClassification, tokenIndex grammarTokenIndex) (argumentAllocation, grammarIssue) {
	accepted := make([]formClassification, 0, len(classifications))
	var rejected []ArgumentFormID
	var failed []ArgumentFormID
	var blocked []ArgumentFormID
	var firstRejected *formRejection
	var failures argumentFailures
	var blockedBy []ValueID
	for _, classification := range classifications {
		for _, dependency := range classification.blockedBy {
			blockedBy = appendUniqueDestination(blockedBy, dependency)
		}
		switch classification.status() {
		case formAccepted:
			accepted = append(accepted, classification)
		case formRejected:
			rejected = append(rejected, classification.form)
			if firstRejected == nil {
				firstRejected = classification.rejection
			}
		case formBlocked:
			blocked = append(blocked, classification.form)
		case formFailed:
			failed = append(failed, classification.form)
			failures.add(classification.failures)
		case formUnknown, formNoMatch, formAmbiguousAllocation:
		}
	}
	if len(failed) != 0 || len(blocked) != 0 {
		cause := failures.failure()
		result := grammarIssue{
			Kind:           grammarIssueArgumentFormFailure,
			TokenIndex:     tokenIndex,
			Forms:          append(failed, blocked...),
			Err:            cause,
			parserFailures: failures.observations,
			blockedBy:      blockedBy,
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
		terms := cloneTermAllocations(accepted[0].allocation)
		allocation := argumentAllocation{
			Form:  accepted[0].form,
			Terms: terms,
		}
		return allocation, grammarIssue{}
	}
	if len(rejected) != 0 {
		result := grammarIssue{
			Kind:         grammarIssueRejectedArgumentForm,
			TokenIndex:   tokenIndex,
			Forms:        rejected,
			ArgumentTerm: firstRejected.term,
			Err:          firstRejected.err,
		}
		return argumentAllocation{}, result
	}
	issue := grammarIssue{
		Kind:       grammarIssueNoArgumentForm,
		TokenIndex: tokenIndex,
	}
	return argumentAllocation{}, issue
}

func (s *grammarScanner) allocateArgumentFrontier(valueLanguages grammarValueLanguageDemandFunc, forms []argumentFormGrammar) (argumentAllocation, []argumentFormEvaluation, grammarIssue) {
	pathsByForm := make(map[ArgumentFormID][]argumentPath)
	for _, path := range s.argumentFrontier.paths {
		for _, candidate := range path.completeVariants(ArgumentTermID(0)) {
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
				Status: formNoMatch,
			})
			continue
		}
		selected, ambiguous := selectCompleteArgumentPath(paths)
		allocation := selected.allocate(s.argumentFrontier.indices)
		if ambiguous {
			evaluations = append(evaluations, argumentFormEvaluation{
				Form:   form.id,
				Status: formAmbiguousAllocation,
			})
			continue
		}
		matches = append(matches, formMatch{
			form:       form,
			allocation: allocation,
		})
	}
	if len(matches) == 0 {
		return argumentAllocation{}, evaluations, noArgumentFormMatchIssue(forms, s.args, s.argumentFrontier.indices, evaluations)
	}

	classifications := make([]formClassification, 0, len(matches))
	for _, match := range matches {
		outcome := s.operation.evaluateArgumentForm(s.ctx, s.analysis, s.result, valueLanguages, match.form, match.allocation)
		status := outcome.status()
		evaluation := argumentFormEvaluation{
			Form:   match.form.id,
			Status: status,
		}
		evaluations = append(evaluations, evaluation)
		classifications = append(classifications, formClassification{
			form:        match.form.id,
			allocation:  match.allocation,
			formOutcome: outcome,
		})
	}
	first := firstIndex(s.argumentFrontier.indices)
	allocation, issue := reduceArgumentFormClassifications(classifications, first)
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
		probe.terms = terms
		if match, ambiguous := probe.match(args, indices, ArgumentTermID(0)); match || ambiguous {
			unavailable = append(unavailable, form.id)
		}
	}
	if len(unavailable) != 0 {
		tokenIndex := firstIndex(indices)
		result := grammarIssue{
			Kind:       grammarIssueUnavailableArgument,
			TokenIndex: tokenIndex,
			Forms:      unavailable,
		}

		return result
	}
	if len(indices) == 0 && len(forms) == 0 {
		return grammarIssue{}
	}
	var ambiguous []ArgumentFormID
	for _, evaluation := range evaluations {
		if evaluation.Status == formAmbiguousAllocation {
			ambiguous = append(ambiguous, evaluation.Form)
		}
	}
	if len(ambiguous) != 0 {
		tokenIndex := firstIndex(indices)
		result := grammarIssue{
			Kind:       grammarIssueAmbiguousFormAllocation,
			TokenIndex: tokenIndex,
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
	excessIndex := firstExcessArgumentIndex(forms, args, indices)
	issue := grammarIssue{
		Kind:       grammarIssueNoArgumentForm,
		TokenIndex: excessIndex,
	}
	return issue
}

func uniquelyMissingArgumentTerm(forms []argumentFormGrammar, args []string, indices []int) (ArgumentTermID, bool) {
	var candidate ArgumentTermID
	var bestLiteralMatches int
	var bestSet bool
	for _, form := range forms {
		if !form.enabled {
			continue
		}
		if !allArgumentTermsEnabled(form) {
			continue
		}
		for _, term := range form.terms {
			if !term.Enabled() || term.count.minimum == 0 {
				continue
			}
			matched, _ := form.match(args, indices, term.id)
			if !matched {
				continue
			}
			var literalMatches int
			for _, candidateTerm := range form.terms {
				if candidateTerm.Enabled() && candidateTerm.Kind() == ArgumentTermLiteral && candidateTerm.id != term.id {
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
			if !form.enabled {
				continue
			}
			if !allArgumentTermsEnabled(form) {
				continue
			}
			matched, ambiguous := form.match(args, indices[:prefix], ArgumentTermID(0))
			if matched && !ambiguous {
				tokenIndex := grammarTokenAt(indices[prefix])
				return tokenIndex
			}
		}
	}
	return firstIndex(indices)
}

func (op *invocation) evaluateArgumentForm(ctx context.Context, analysis *branch, grammar grammarResult, valueLanguages grammarValueLanguageDemandFunc, form argumentFormGrammar, allocation []termAllocation) formOutcome {
	input := grammar.input
	args := input.args
	declared := form.terms
	terms := make(map[ArgumentTermID]argumentTermGrammar, len(declared))
	for _, term := range declared {
		terms[term.id] = term
	}
	var materializationFailed bool
	var blockedBy []ValueID
	var rejection *formRejection
	var failures []argumentFailureObservation
	invalid := func() formOutcome {
		failure := argumentFailureObservation{
			err: errInvalidValueLanguageInput,
		}
		failures = append(failures, failure)
		outcome := formOutcome{
			evaluated: true,
			failures:  failures,
		}
		return outcome
	}
	for _, owned := range allocation {
		term, ok := terms[owned.Term]
		if !ok {
			return invalid()
		}
		texts := make([]string, len(owned.Indices))
		for i, index := range owned.Indices {
			if index < 0 || index >= len(args) {
				return invalid()
			}
			texts[i] = args[index]
		}
		switch term.Kind() {
		case ArgumentTermLiteral,
			ArgumentTermRemainder,
			ArgumentTermPassThrough:
			continue
		case ArgumentTermTokens:
			language, ok := term.TokenLanguage()
			if !ok {
				return invalid()
			}
			coordinates, ok := argumentConversionRange(input, owned.Indices)
			if !ok {
				return invalid()
			}
			convert := analysis.bindTokens(ctx, shortcutDefaultOccurrence{}, language, texts, coordinates)
			outcome, frozen := convert()
			switch outcome.kind {
			case conversionOutcomeAccepted:
			case conversionOutcomeRejected:
				if rejection == nil {
					rejection = &formRejection{
						term: owned.Term,
						err:  outcome.err,
					}
				}
			default:
				origins := indicesOrigins(input, owned.Indices)
				failure := argumentFailureObservation{
					evaluation: frozen,
					terms:      []ArgumentTermID{owned.Term},
					origins:    origins,
					err:        outcome.err,
				}
				failures = append(failures, failure)
			}
		case ArgumentTermValue:
			if len(texts) == 0 {
				continue
			}
			destination, ok := term.Destination()
			if !ok {
				continue
			}
			definition, ok := analysis.model.destinationDefinition(destination)
			if !ok {
				continue
			}
			language, ok := definition.Language()
			if !ok {
				continue
			}
			language, materialization, materializationErr := op.materializeArgumentValueLanguage(ctx, analysis, grammar, valueLanguages, destination, language)
			if materializationErr != nil {
				failure := argumentFailureObservation{
					err: materializationErr,
				}
				failures = append(failures, failure)
				continue
			}
			switch materialization.status {
			case dynamicDomainOutcomeReady:
			case dynamicDomainOutcomeUnknown:
				// Structural proof without semantic demand authority.
				continue
			case dynamicDomainOutcomeBlocked:
				for _, dependency := range materialization.blockedBy {
					blockedBy = appendUniqueDestination(blockedBy, dependency)
				}
				continue
			case dynamicDomainOutcomeInvalid, dynamicDomainOutcomeFailed, dynamicDomainOutcomeCanceled:
				materializationFailed = true
				continue
			}
			coordinates, ok := argumentConversionRange(input, owned.Indices)
			if !ok {
				return invalid()
			}
			for i, coordinate := range coordinates {
				convert := analysis.bindArgumentValue(destination, language, coordinate)
				outcome, frozen := convert()
				switch outcome.kind {
				case conversionOutcomeAccepted:
				case conversionOutcomeRejected:
					if rejection == nil {
						rejection = &formRejection{
							term: owned.Term,
							err:  outcome.err,
						}
					}
				default:
					origins := indicesOrigins(input, []int{owned.Indices[i]})
					failure := argumentFailureObservation{
						evaluation: frozen,
						terms:      []ArgumentTermID{owned.Term},
						origins:    origins,
						err:        outcome.err,
					}
					failures = append(failures, failure)
				}
			}
		case ArgumentTermUnknown, ArgumentTermSequence:
		}
	}
	// A definitive rejection discharges this form's unresolved requirements.
	// An independent operational failure still prevents unique selection.
	if rejection != nil {
		blockedBy = nil
	}
	outcome := formOutcome{
		evaluated:             true,
		materializationFailed: materializationFailed,
		rejection:             rejection,
		failures:              failures,
		blockedBy:             blockedBy,
	}
	return outcome
}

func (op *invocation) materializeArgumentValueLanguage(ctx context.Context, analysis *branch, grammar grammarResult, materialize grammarValueLanguageDemandFunc, destination ValueID, language valueLanguage) (valueLanguage, dynamicDomainOutcome, error) {
	if !language.DynamicDomain() {
		outcome := dynamicDomainOutcome{
			status: dynamicDomainOutcomeReady,
		}
		return language, outcome, nil
	}
	if materialize == nil {
		return language, dynamicDomainOutcome{}, nil
	}
	snapshot := grammarDemandSnapshot(grammar)
	demand := grammarValueLanguageDemand{
		Destination: destination,
		Grammar:     snapshot,
	}
	state := materialize(analysis, ctx, op, demand)
	if state.status == dynamicDomainOutcomeUnknown {
		return language, dynamicDomainOutcome{}, errInvalidValueLanguageInput
	}
	if state.status != dynamicDomainOutcomeReady {
		return language, state, nil
	}
	definition, ok := analysis.model.destinationDefinition(destination)
	if !ok {
		return language, dynamicDomainOutcome{}, errInvalidValueLanguageInput
	}
	materialized, ok := definition.Language()
	if !ok || materialized.DynamicDomain() {
		return language, dynamicDomainOutcome{}, errInvalidValueLanguageInput
	}
	return materialized, state, nil
}

func allArgumentTermsEnabled(form argumentFormGrammar) bool {
	for _, term := range form.terms {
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
	tokenIndex := grammarTokenAt(indices[0])
	return tokenIndex
}

type argumentFrontier struct {
	indices []int
	forms   []argumentFormGrammar
	paths   []argumentPath
}

func newArgumentFrontier(forms []argumentFormGrammar) argumentFrontier {
	frontier := argumentFrontier{}
	frontier.reset(forms)
	return frontier
}

func (f *argumentFrontier) reset(forms []argumentFormGrammar) {
	f.forms = slices.Replace(f.forms, 0, len(f.forms), forms...)
	clear(f.paths)
	f.paths = f.paths[:0]
	for _, form := range forms {
		if !form.enabled {
			continue
		}
		declared := form.terms
		terms := make([]argumentTermGrammar, 0, len(declared))
		for _, term := range declared {
			if term.Enabled() {
				terms = append(terms, term)
			}
		}
		f.paths = append(f.paths, argumentPath{
			form:   form,
			terms:  terms,
			counts: make([]int, len(terms)),
		})
	}
}

func (f *argumentFrontier) matches(forms []argumentFormGrammar) bool {
	if len(f.forms) != len(forms) {
		return false
	}
	for index, form := range forms {
		current := f.forms[index]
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

func (f *argumentFrontier) clone() argumentFrontier {
	cloned := argumentFrontier{
		indices: append([]int(nil), f.indices...),
		forms:   append([]argumentFormGrammar(nil), f.forms...),
		paths:   make([]argumentPath, 0, len(f.paths)),
	}
	for _, path := range f.paths {
		pathClone := path.clone()
		cloned.paths = append(cloned.paths, pathClone)
	}
	return cloned
}

func (f *argumentFrontier) rebuild(forms []argumentFormGrammar, args []string, genericEndOfOptions grammarTokenIndex) {
	indices := append([]int(nil), f.indices...)
	f.reset(forms)
	f.indices = nil
	for _, index := range indices {
		if f.consume(args, index, genericEndOfOptions, nil) {
			continue
		}
		f.paths = nil
		f.indices = indices
		return
	}
}

type argumentPathTransition struct {
	term   argumentTermGrammar
	target argumentPath
}

type argumentPathPredicate func(argumentPath, argumentTermGrammar) bool

func (f *argumentFrontier) tokenTransitions(args []string, index int, genericEndOfOptions grammarTokenIndex, allow argumentPathPredicate) []argumentPathTransition {
	result := make([]argumentPathTransition, 0, len(f.paths))
	for _, path := range f.paths {
		pathTransitions := path.transitions(ArgumentTermID(0), args, index, genericEndOfOptions, allow)
		result = append(result, pathTransitions...)
	}
	return result
}

func (f *argumentFrontier) transitions(args []string, index int, genericEndOfOptions grammarTokenIndex, allow argumentPathPredicate) []argumentPath {
	var next []argumentPath
	for _, transition := range f.tokenTransitions(args, index, genericEndOfOptions, allow) {
		next = appendUniqueArgumentPath(next, transition.target)
	}
	return next
}

func (f *argumentFrontier) consume(args []string, index int, genericEndOfOptions grammarTokenIndex, allow argumentPathPredicate) bool {
	next := f.transitions(args, index, genericEndOfOptions, allow)
	if len(next) == 0 {
		return false
	}
	f.paths = next
	f.indices = append(f.indices, index)
	return true
}

func (p argumentPath) consume(deficient ArgumentTermID, args []string, argumentIndex int) []argumentPath {
	var result []argumentPath
	for _, transition := range p.transitions(deficient, args, argumentIndex, grammarTokenIndex{}, nil) {
		result = appendUniqueArgumentPath(result, transition.target)
	}
	return result
}

func (p argumentPath) transitions(deficient ArgumentTermID, args []string, argumentIndex int, genericEndOfOptions grammarTokenIndex, allow argumentPathPredicate) []argumentPathTransition {
	var result []argumentPathTransition
	for _, candidate := range p.variants(deficient) {
		transition, ok := candidate.transition(deficient, args, argumentIndex, genericEndOfOptions, allow)
		if ok {
			result = append(result, transition)
		}
	}
	return result
}

func (p argumentPath) transition(deficient ArgumentTermID, args []string, argumentIndex int, genericEndOfOptions grammarTokenIndex, allow argumentPathPredicate) (argumentPathTransition, bool) {
	if p.term >= len(p.terms) {
		return argumentPathTransition{}, false
	}
	term := p.terms[p.term]
	if allow != nil && !allow(p, term) {
		return argumentPathTransition{}, false
	}
	_, maximum, bounded := argumentTermCountBounds(term, deficient)
	count := p.counts[p.term]
	if bounded && count >= maximum {
		return argumentPathTransition{}, false
	}
	if !p.mayConsume(argumentIndex, genericEndOfOptions) {
		return argumentPathTransition{}, false
	}
	if term.Kind() == ArgumentTermLiteral && args[argumentIndex] != term.Literal() {
		return argumentPathTransition{}, false
	}
	next := p.clone()
	next.counts[next.term]++
	if term.Kind() == ArgumentTermLiteral {
		next.term++
	}
	transition := argumentPathTransition{
		term:   term,
		target: next,
	}
	return transition, true
}

func (f *argumentFrontier) variants() []argumentPath {
	var result []argumentPath
	for _, path := range f.paths {
		for _, candidate := range path.variants(ArgumentTermID(0)) {
			result = appendUniqueArgumentPath(result, candidate)
		}
	}
	return result
}

func (f *argumentFrontier) retainActive(paths []argumentPath) {
	if len(paths) != 0 {
		f.paths = paths
		return
	}
	f.paths = slices.DeleteFunc(f.paths, argumentPath.transferred)
}

type argumentPath struct {
	form   argumentFormGrammar
	terms  []argumentTermGrammar
	term   int
	counts []int
}

func (f argumentFormGrammar) match(args []string, indices []int, deficient ArgumentTermID) (bool, bool) {
	paths := f.prefixPaths(deficient, args, indices)

	complete := make([]argumentPath, 0, len(paths))
	for _, path := range paths {
		for _, candidate := range path.completeVariants(deficient) {
			if candidate.term == len(candidate.terms) {
				complete = appendUniqueArgumentPath(complete, candidate)
			}
		}
	}
	if len(complete) == 0 {
		return false, false
	}
	_, ambiguous := selectCompleteArgumentPath(complete)
	return true, ambiguous
}

func (f argumentFormGrammar) prefixPaths(deficient ArgumentTermID, args []string, indices []int) []argumentPath {
	if !f.enabled {
		return nil
	}
	declared := f.terms
	terms := make([]argumentTermGrammar, 0, len(declared))
	for _, term := range declared {
		if term.Enabled() {
			terms = append(terms, term)
		}
	}
	paths := []argumentPath{{
		form:   f,
		terms:  terms,
		counts: make([]int, len(terms)),
	}}
	for _, index := range indices {
		var next []argumentPath
		for _, path := range paths {
			for _, candidate := range path.consume(deficient, args, index) {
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

func (p argumentPath) completeVariants(deficient ArgumentTermID) []argumentPath {
	result := p.variants(deficient)
	for _, candidate := range append([]argumentPath(nil), result...) {
		if candidate.term >= len(candidate.terms) {
			continue
		}
		term := candidate.terms[candidate.term]
		if term.Kind() != ArgumentTermRemainder && term.Kind() != ArgumentTermPassThrough {
			continue
		}
		minimum, _, _ := argumentTermCountBounds(term, deficient)
		if candidate.counts[candidate.term] < minimum {
			continue
		}
		next := candidate.clone()
		next.term++
		result = appendUniqueArgumentPath(result, next)
	}
	return result
}

func (p argumentPath) variants(deficient ArgumentTermID) []argumentPath {
	result := []argumentPath{p}
	current := p
	for current.term < len(current.terms) {
		term := current.terms[current.term]
		minimum, _, _ := argumentTermCountBounds(term, deficient)
		if term.Kind() == ArgumentTermRemainder || term.Kind() == ArgumentTermPassThrough || current.counts[current.term] < minimum {
			break
		}
		current = current.clone()
		current.term++
		result = appendUniqueArgumentPath(result, current)
	}
	return result
}

func argumentTermCountBounds(term argumentTermGrammar, deficient ArgumentTermID) (int, int, bool) {
	if term.Kind() == ArgumentTermLiteral && term.id == deficient {
		return 0, 0, true
	}
	minimum := term.count.minimum
	maximum, bounded := term.count.Maximum()
	if term.id == deficient {
		maximum = minimum - 1
		minimum = 0
		bounded = true
	}
	return minimum, maximum, bounded
}

func (p argumentPath) mayConsume(argumentIndex int, genericEndOfOptions grammarTokenIndex) bool {
	endOfOptions, present := genericEndOfOptions.value()
	if !present {
		return true
	}
	var passThrough int
	var hasPassThrough bool
	for index, term := range p.terms {
		if term.Kind() == ArgumentTermPassThrough {
			passThrough = index
			hasPassThrough = true
			break
		}
	}
	if !hasPassThrough {
		return true
	}
	if argumentIndex < endOfOptions {
		return p.term < passThrough
	}
	if argumentIndex > endOfOptions {
		return p.term == passThrough
	}
	return false
}

func (p argumentPath) clone() argumentPath {
	cloned := p
	cloned.counts = append([]int(nil), p.counts...)
	return cloned
}

func (p argumentPath) equal(right argumentPath) bool {
	if p.form.id != right.form.id || p.term != right.term || len(p.counts) != len(right.counts) {
		return false
	}
	for index := range p.counts {
		if p.counts[index] != right.counts[index] {
			return false
		}
	}
	return true
}

func appendUniqueArgumentPath(paths []argumentPath, candidate argumentPath) []argumentPath {
	for _, path := range paths {
		if path.equal(candidate) {
			return paths
		}
	}
	return append(paths, candidate)
}

// preferArgumentPaths applies declaration allocation preference only among
// structural histories of one argument form. Distinct forms are never ranked
// by Greedy or Minimal.
func preferArgumentPaths(paths []argumentPath) []argumentPath {
	remaining := append([]argumentPath(nil), paths...)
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
		case argumentAllocationGreedy:
			selected = maximum
		case argumentAllocationMinimal:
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
		clear(remaining[len(filtered):])
		remaining = filtered
		if len(remaining) <= 1 {
			return remaining
		}
	}
	return remaining
}

func selectCompleteArgumentPath(paths []argumentPath) (argumentPath, bool) {
	remaining := preferArgumentPaths(paths)
	return remaining[0], len(remaining) > 1
}

// mayComplete is an optimistic structural feasibility
// test for fixed complete input. Suffix tokens may be skipped because another
// lexical owner could legitimately consume them. A false result therefore
// proves that the path cannot complete; a true result does not claim that it
// will complete under lexical orchestration.
func (p argumentPath) mayComplete(args []string, start int, genericEndOfOptions grammarTokenIndex) bool {
	paths := []argumentPath{p}
	for index := start; index < len(args); index++ {
		if argumentPathsContainComplete(paths) {
			return true
		}
		next := append([]argumentPath(nil), paths...)
		for _, current := range paths {
			for _, transition := range current.transitions(ArgumentTermID(0), args, index, genericEndOfOptions, nil) {
				next = appendUniqueArgumentPath(next, transition.target)
			}
		}
		paths = next
	}
	return argumentPathsContainComplete(paths)
}

func argumentPathsContainComplete(paths []argumentPath) bool {
	for _, path := range paths {
		for _, candidate := range path.completeVariants(ArgumentTermID(0)) {
			if candidate.term == len(candidate.terms) {
				return true
			}
		}
	}
	return false
}

func (p argumentPath) allocate(indices []int) []termAllocation {
	allocation := make([]termAllocation, 0, len(p.terms))
	var offset int
	for index, term := range p.terms {
		count := p.counts[index]
		allocation = append(allocation, termAllocation{
			Term:    term.id,
			Indices: append([]int(nil), indices[offset:offset+count]...),
		})
		offset += count
	}
	return allocation
}

func (p argumentPath) transferred() bool {
	for index, term := range p.terms {
		if p.counts[index] == 0 {
			continue
		}
		if term.EndOfOptions() || term.Kind() == ArgumentTermRemainder {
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
	for _, term := range form.terms {
		termByID[term.id] = term
	}
	for _, termAllocation := range allocation.Terms {
		term := termByID[termAllocation.Term]
		role := tokenRolePositional
		switch term.Kind() {
		case ArgumentTermLiteral:
			role = tokenRoleLiteral
			if term.EndOfOptions() {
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

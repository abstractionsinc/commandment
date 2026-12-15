package cli

import (
	"maps"
	"slices"
)

// The materialization owner seals one diagnostic carrier with its failed
// outcome. Response promotion and repeated consumers retain this exact error.
// Apply the diagnostic budget only when publishing the invocation's failures.
func (op *invocation) materializationDiagnosticFailure(model *model, item diagnostic, cause error) error {
	if item.Command.present() {
		item.CommandPath = model.pathNames(item.Command)
	}
	presentation := op.FrameworkPresentation()
	failure := payload{
		Presentation: presentation,
		Diagnostics:  []diagnostic{item},
	}
	return retainDiagnosticFailure(failure, cause)
}

// establishedGrammarFailures publishes accepted materialization, prerequisite,
// and grammar observations without demanding more work after a terminal failure.
func (op *invocation) establishedGrammarFailures(grammar *grammarResult) error {
	providerOutcomes := op.analysis.providers.outcomes()
	materialization := op.materializationFailure(providerOutcomes)
	state := op.analysis
	dependencySnapshot := state.dependencySnapshot()
	dependencies := state.settledValueFailures(op, state.model, dependencySnapshot)
	var grammarFailure error
	if grammar != nil {
		grammarFailure = grammarResultFailure(op, *grammar)
	}
	return joinOrdered(materialization, dependencies, grammarFailure)
}

func (op *invocation) budgetFailure(failure error) error {
	presentation := op.FrameworkPresentation()
	limit := op.DiagnosticLimit()
	budget := diagnosticBudget{
		owner: presentation,
		limit: limit,
	}
	return budget.retain(failure)
}

func (op *invocation) retainDiagnosticFailure(failure payload, cause error) error {
	limit := op.DiagnosticLimit()
	retained, omitted := diagnosticRetention(limit, 0, len(failure.Diagnostics))
	failure.Diagnostics = failure.Diagnostics[:retained]
	failure.Truncated = failure.Truncated || omitted
	return retainDiagnosticFailure(failure, cause)
}

func diagnosticRetention(limit, used, available int) (int, bool) {
	remaining := max(limit-used, 0)
	retained := min(available, remaining)
	return retained, retained < available
}

// Diagnostic admission counts exact owned occurrences, not host causes.
// Recovery and publication use independent admissions: recovery bounds work;
// publication selects the canonical order and records participant indexes.
type diagnosticRange struct {
	start, end int
}

type diagnosticAdmission struct {
	count  int
	ranges map[diagnosticOccurrence]diagnosticRange
}

func (a *diagnosticAdmission) admit(limit, available int) (diagnosticRange, bool) {
	retained, omitted := diagnosticRetention(limit, a.count, available)
	span := diagnosticRange{
		start: a.count,
		end:   a.count + retained,
	}
	a.count = span.end
	return span, omitted
}

func (a *diagnosticAdmission) observe(limit int, failure *diagnosticFailureError) (diagnosticRange, bool, bool) {
	if span, ok := a.ranges[failure.occurrence()]; ok {
		return span, true, false
	}
	span, omitted := a.admit(limit, len(failure.payload.Diagnostics))
	if a.ranges == nil {
		a.ranges = make(map[diagnosticOccurrence]diagnosticRange)
	}
	a.ranges[failure.occurrence()] = span
	return span, false, omitted
}

type diagnosticBudget struct {
	owner       *frameworkPresentationState
	limit       int
	payloads    []payload
	admission   diagnosticAdmission
	evaluations map[diagnosticOccurrence]*diagnosticFailureError
}

func (b *diagnosticBudget) retain(failure error) error {
	b.evaluations = reconcileFailures(b.owner, failure)
	_, retained := b.retainOwned(failure)
	return retained
}

// Translate failures into the existing artifact namespace. Accepted input
// identities converge; disjoint records allocate after the accepted IDs.
func (b *diagnosticBudget) reportAfter(operation *invocation, sources map[InputSourceID]InputSource, origins map[InputOriginID]InputOrigin) DiagnosticReport {
	if len(b.payloads) == 0 {
		diagnosticReport := DiagnosticReport{
			Sources: sources,
			Origins: origins,
		}
		return diagnosticReport
	}
	builder := newReportBuilder()
	builder.retainInput(operation.analysis, sources, origins)
	owned, err := builder.build(b.payloads)
	if err != nil {
		errorText := err.Error()
		panic("cli: invalid invocation diagnostic payload: " + errorText)
	}
	report := owned.public()
	if sources == nil && len(report.Sources) != 0 {
		sources = make(map[InputSourceID]InputSource, len(report.Sources))
	}
	if origins == nil && len(report.Origins) != 0 {
		origins = make(map[InputOriginID]InputOrigin, len(report.Origins))
	}
	maps.Copy(sources, report.Sources)
	maps.Copy(origins, report.Origins)
	report.Sources, report.Origins = sources, origins
	return report
}

// Return whether an owned occurrence changed; identity comparison alone
// cannot establish that a noncomparable application cause was unchanged.
func (b *diagnosticBudget) retainOwned(failure error) (bool, error) {
	switch owned := failure.(type) { //nolint:errorlint // Exact owned carrier classification.
	case *orderedError:
		var branches []error
		for index, branch := range owned.errors {
			branchChanged, retained := b.retainOwned(branch)
			if !branchChanged {
				if branches != nil {
					branches[index] = branch
				}
				continue
			}
			if branches == nil {
				branches = slices.Clone(owned.errors)
			}
			branches[index] = retained
		}
		if branches != nil {
			return true, joinOrdered(branches...)
		}
	case inputParserFailureError:
		if owned.key != nil || owned.evaluation != nil {
			owned.key = nil
			owned.evaluation = nil
			return true, owned
		}
	case *inputRejectionError:
		if owned.key != nil {
			detached := *owned
			detached.key = nil
			return true, &detached
		}
	case *diagnosticFailureError:
		if owned.payload.Presentation != b.owner {
			return false, failure
		}
		if canonical := b.evaluations[owned.occurrence()]; canonical != nil {
			owned = canonical
		}
		span, repeated, omitted := b.admission.observe(b.limit, owned)
		if repeated {
			return true, nil
		}
		admitted := owned.payload
		admitted.Diagnostics = admitted.Diagnostics[:span.end-span.start]
		admitted.Truncated = admitted.Truncated || omitted
		b.payloads = append(b.payloads, admitted)
		// A grammar failure can retain an already-owned value diagnostic as
		// its cause. Select those nested owned occurrences in the same budget.
		// Do not call application-owned Unwrap methods or cross a foreign
		// presentation boundary.
		changed, cause := b.retainOwned(owned.cause)
		// The published error needs the application cause, not the operation's
		// memo key or the frozen evaluation record. Keep the parser-failure
		// boundary while releasing its private evaluation coordinate.
		if omitted || changed || owned.evaluation != nil {
			failure := retainDiagnosticFailure(admitted, cause)
			return true, failure
		}
	}
	return false, failure
}

// reconcileFailures collects the observing payloads that actually
// reach publication. A speculative evaluation that did not reach the error
// tree has no diagnostic authority. Reconcile before budgeting so a later
// observer can restrict a singular field or require redaction of an earlier one.
func collectEvaluationFailures(owner *frameworkPresentationState, failure error) map[diagnosticOccurrence][]*diagnosticFailureError {
	groups := make(map[diagnosticOccurrence][]*diagnosticFailureError)
	seen := make(map[*diagnosticFailureError]struct{})
	var visit func(error)
	visit = func(err error) {
		switch node := err.(type) { //nolint:errorlint // Only owned carriers participate.
		case *orderedError:
			for _, child := range node.errors {
				visit(child)
			}
		case *diagnosticFailureError:
			if node.payload.Presentation != owner {
				return
			}
			if _, exists := seen[node]; exists {
				return
			}
			seen[node] = struct{}{}
			if node.evaluation != nil {
				groups[node.evaluation] = append(groups[node.evaluation], node)
			}
			visit(node.cause)
		}
	}
	visit(failure)
	return groups
}

func reconcileFailures(owner *frameworkPresentationState, failure error) map[diagnosticOccurrence]*diagnosticFailureError {
	groups := collectEvaluationFailures(owner, failure)
	var result map[diagnosticOccurrence]*diagnosticFailureError
	for evaluation, group := range groups {
		if len(group) <= 1 {
			continue
		}
		contexts := make([]payload, len(group))
		for i, observer := range group {
			contexts[i] = observer.payload
		}
		report, err := buildDiagnosticReport(contexts)
		if err != nil {
			errorText := err.Error()
			panic("cli: invalid evaluation failure provenance: " + errorText)
		}
		// Raw callback failures carry a single diagnostic, possibly omitted
		// by the local bound. No rejection or repair is an evaluation failure.
		if len(report.Diagnostics) == 0 {
			continue
		}
		item := report.Diagnostics[0]
		for _, other := range report.Diagnostics[1:] {
			if item.Declaration != other.Declaration {
				item.Declaration = diagnosticDeclaration{}
				item.Replacement = nil
			}
			if item.Subject != other.Subject {
				item.Subject = ""
			}
			if item.Source != other.Source {
				item.Source = 0
			}
			if item.Span == nil || other.Span == nil || *item.Span != *other.Span {
				item.Span = nil
			}
			if item.Command != other.Command {
				item.Command = 0
				item.CommandPath = nil
			}
			if !slices.Equal(item.CommandPath, other.CommandPath) {
				item.CommandPath = nil
			}
			if item.ProducerKind != other.ProducerKind {
				item.ProducerKind = ""
			}
			if item.Tier != other.Tier {
				item.Tier = ""
			}
			if item.Disposition != other.Disposition {
				item.Disposition = ""
			}
			if item.Input != other.Input {
				item.Input = ""
			}
			if !slices.Equal(item.Expected, other.Expected) {
				item.Expected = nil
			}
			if !slices.Equal(item.Suggestions, other.Suggestions) {
				item.Suggestions = nil
			}
			item.Sensitive = item.Sensitive || other.Sensitive
			item.InputRedacted = item.InputRedacted || other.InputRedacted
			for _, origin := range other.Origins {
				if !slices.Contains(item.Origins, origin) {
					item.Origins = append(item.Origins, origin)
				}
			}
		}
		if item.Sensitive {
			item.Input = ""
			item.InputRedacted = true
			item.Expected = nil
			item.Suggestions = nil
		}
		failurePayload := payload{
			Diagnostics:  []diagnostic{item},
			Sources:      report.Sources,
			Origins:      report.Origins,
			Presentation: report.presentation,
			Truncated:    report.Truncated,
		}
		canonical := retainDiagnosticFailure(failurePayload, group[0].cause)
		canonical.evaluation = evaluation
		if result == nil {
			result = make(map[diagnosticOccurrence]*diagnosticFailureError)
		}
		result[evaluation] = canonical
	}
	return result
}

func (b *branch) diagnosticPayload(operation *invocation, truncated bool) payload {
	presentation := operation.FrameworkPresentation()
	payload := payload{
		Sources:      make(map[sourceID]source),
		Origins:      make(map[originID]origin),
		Truncated:    truncated,
		Presentation: presentation,
	}
	env := operation.input.environment
	for _, inputSource := range b.sourcesSnapshot() {
		id := sourceID(inputSource.id.value)
		sourceKind := inputSource.Kind()
		sourceRevision := inputSource.Revision()
		sourceKey := inputSource.Key()
		sourceLocation := inputSource.Location()
		commandShortcut := inputSource.CommandShortcut()
		projected := source{
			scope:           inputSource.scope,
			ID:              id,
			Kind:            sourceKind,
			Revision:        sourceRevision,
			Key:             sourceKey,
			Location:        sourceLocation,
			Sensitive:       inputSource.sensitive,
			CommandShortcut: commandShortcut,
		}
		if text, ok := inputSource.FlatText(); ok {
			projected.FlatText = new(text)
		}
		switch inputSource.id {
		case b.provenance.argumentSource.id:
			// Origins and the revision address the original invocation input,
			// not the branch's expanded grammar tokens.
			projected.Entries = slices.Clone(operation.input.args)
		case b.provenance.environmentSource.id:
			projected.Entries = make([]string, len(env))
			for i, entry := range env {
				projected.Entries[i] = entry.Name + "=" + entry.Value
			}
		default:
			if inputSource.Kind() == InputKindShortcut {
				projected.Entries = slices.Clone(b.provenance.shortcutInputEntries[inputSource.id])
			}
		}
		payload.Sources[id] = projected
	}
	for _, inputOrigin := range b.originsSnapshot() {
		id := originID(inputOrigin.id.value)
		originSpan := inputOrigin.span
		parents := make([]originID, len(inputOrigin.parents))
		for i, parent := range inputOrigin.parents {
			parents[i] = originID(parent.value)
		}
		spanValue := span{
			Source: sourceID(originSpan.Source.value),
			Entry:  originSpan.Entry,
			Start: analysisPosition{
				Offset: originSpan.Start,
			},
			End: analysisPosition{
				Offset: originSpan.End,
			},
		}
		payload.Origins[id] = origin{
			scope:     inputOrigin.scope,
			ID:        id,
			Span:      spanValue,
			Parents:   parents,
			Sensitive: inputOrigin.sensitive,
		}
	}
	return payload
}

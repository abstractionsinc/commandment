package cli

import (
	"context"
	"slices"
)

// inspectApplication runs one Inspection over the canonical invocation and analysis owners.
// When a downstream semantic fact cannot be established authoritatively, Inspection reports
// InspectionStatusIncomplete rather than treating a zero or Unknown projection as Ready.
func inspectApplication(ctx context.Context, app Application, request InspectionRequest) (Inspection, error) {
	// Every rejected analysis path reports the same terminal inspection status.
	rejected := Inspection{
		Status: InspectionStatusRejected,
	}
	operation, err := beginInspection(app, request)
	if err != nil {
		report := payload{
			Diagnostics: []diagnostic{{
				Code:             string(DiagnosticInvalidValue),
				Message:          "invalid inspection request",
				FrameworkMessage: true,
			}},
		}
		failure := retainDiagnosticFailure(report, err)
		return rejected, failure
	}
	operation.invocation.beginAnalysis()
	defer func() {
		operation.invocation.finalizePresentation()
	}()

	grammar, err := analyzeCommittedGrammar(ctx, operation.invocation)
	if err != nil {
		failure := acceptedResponseFailure(operation.invocation, err)
		var acceptedGrammar *grammarResult
		if prefix, ok := responseExpansionFailurePrefix(err); ok {
			acceptedGrammar = &prefix.Grammar
		}
		return operation.earlyFailure(acceptedGrammar, failure)
	}
	if supplyErr := operation.invocation.supplyFailure(); supplyErr != nil {
		grammarFailures := operation.invocation.establishedGrammarFailures(&grammar)
		failure := joinOrdered(supplyErr, grammarFailures)
		return operation.earlyFailure(&grammar, failure)
	}

	selector, err := settleInvocationLocaleSelector(ctx, operation.invocation, grammar)
	if err != nil {
		return operation.earlyFailure(&grammar, err)
	}
	application := operation.invocation.program.Application()
	locale, err := selectEffectiveLocale(string(operation.invocation.input.locale), string(selector), application.localization.source)
	if err != nil {
		presentation := operation.invocation.FrameworkPresentation()
		localeReport := payload{
			Presentation: presentation,
			Diagnostics: []diagnostic{{
				Code:             string(DiagnosticInvalidValue),
				Message:          "invalid invocation locale",
				FrameworkMessage: true,
			}},
		}
		retained := retainDiagnosticFailure(localeReport, err)
		grammarFailures := operation.invocation.establishedGrammarFailures(&grammar)
		failure := joinOrdered(retained, grammarFailures)
		return operation.earlyFailure(&grammar, failure)
	}
	operation.invocation.FinalizeFrameworkPresentationLocale(locale)

	providerNamespaces := operation.invocation.analysis.providers.outcomes()
	materializationFailure := operation.invocation.materializationFailure(providerNamespaces)
	var demandedDomains []int
	var supplyFailure error
	grammarComplete := !grammar.failed() && len(grammar.IncompleteNamespaces) == 0
	if materializationFailure == nil && grammarComplete && !grammar.Selection.ActionSelected() {
		demanded, _, err := operation.invocation.prepareValues(ctx, grammar)
		if err != nil {
			supplyFailure = err
		} else {
			demandedDomains = demanded
			materializationFailure = operation.invocation.materializationFailure(providerNamespaces)
		}
	}
	// All declaration publication permitted by this inspection frontier has
	// settled. Construct the catalog once from the effective model.
	domainOutcomes := operation.invocation.analysis.domains.outcomes()

	catalog, profiles, err := operation.invocation.inspectionCatalog(Locale(locale), &grammar)
	if err != nil {
		return Inspection{}, err
	}
	operation.result = catalog
	operation.profileProjection = profiles
	result := &operation.result
	result.Locale = Locale(locale)
	result.Selection.Command = grammar.Selection.public()
	result.Selection.Action = projectGrammarActionSelection(grammar, result)
	result.Sources = operation.invocation.sources()
	result.Origins = operation.invocation.origins()
	result.Tokens = projectGrammarTokens(operation.invocation, grammar, result)
	result.Truncated = grammar.Truncated
	applyGrammarPresence(result, grammar)
	applySelectedGrammarProfiles(result, grammar)
	applyDefaultCommandSelections(result, grammar)
	applyArgumentFormSelection(result, grammar)
	effectiveModel := operation.invocation.analysis.model
	applyStructuralConditionInspection(result, effectiveModel, grammar, valueAnalysis{}, false)

	publications := operation.invocation.ProviderPublications()
	applyProviderMaterialization(result, effectiveModel, providerNamespaces, publications)
	// Early exits retain provider feedback even when policy cannot run.
	beforeWarnings := len(result.Notices)
	result.Notices = append(result.Notices, projectProviderWarningNoticeInspections(operation.invocation, grammar, policyAnalysis{})...)
	if materializationFailure != nil || grammar.failed() {
		dependencyValues := operation.invocation.analysis.dependencySnapshot()
		projectValueAnalysis(result, effectiveModel, dependencyValues)
		dependencyFailure := operation.invocation.analysis.settledValueFailures(operation.invocation, effectiveModel, dependencyValues)
		grammarFailure := grammarResultFailure(operation.invocation, grammar)
		// Grammar owns its failure order unless the materialization frontier
		// established a separate failure first.
		failure := joinOrdered(grammarFailure, dependencyFailure)
		blocked := func(issue grammarIssue) bool {
			return len(issue.blockedBy) != 0
		}
		if materializationFailure != nil || slices.ContainsFunc(grammar.Issues, blocked) {
			failure = joinOrdered(materializationFailure, dependencyFailure, grammarFailure)
		}
		failure = operation.publishAcceptedFailure(failure, dependencyValues)
		return operation.finish(false), failure
	}
	if len(grammar.IncompleteNamespaces) != 0 {
		dependencyValues := operation.invocation.analysis.dependencySnapshot()
		_, err := operation.projectSettledValues(effectiveModel, dependencyValues)
		return operation.finish(false), err
	}

	switch result.Selection.Action.Selected {
	case InvocationActionHelp, InvocationActionVersion:
		result.ExecutionAdmission.Status = ExecutionAdmissionNotApplicable
		return operation.finish(true), nil
	case InvocationActionRun:
	case InvocationActionUnknown:
		return operation.finish(false), nil
	default:
		panic("cli: invalid Inspection action selection")
	}

	if supplyFailure != nil {
		failure := operation.publishAcceptedFailure(supplyFailure, valueAnalysis{})
		return operation.finish(false), failure
	}

	if !dynamicDomainOutcomesComplete(domainOutcomes, demandedDomains) {
		dependencyValues := operation.invocation.analysis.dependencySnapshot()
		_, err := operation.projectSettledValues(effectiveModel, dependencyValues)
		return operation.finish(false), err
	}

	valueAnalysis := operation.invocation.analysis.resolveValues(ctx, operation.invocation, grammar)
	valuesComplete, err := operation.projectSettledValues(effectiveModel, valueAnalysis)
	if err != nil {
		return operation.finish(false), err
	}
	if !valuesComplete {
		return operation.finish(false), nil
	}

	structuralComplete := applyStructuralConditionInspection(result, effectiveModel, grammar, valueAnalysis, true)
	if !structuralComplete {
		return operation.finish(false), nil
	}
	if !inspectionPostValueComplete(effectiveModel, grammar) {
		return operation.finish(false), nil
	}

	policyAnalysis := analyzePolicy(ctx, operation.invocation, grammar.Selection, grammar.SelectedProfiles, valueAnalysis)
	result.Notices = result.Notices[:beforeWarnings]
	policyStart := len(result.Diagnostics)
	policyDiagnostics, policyCause := applyPolicyAnalysis(result, operation.invocation, Locale(locale), valueAnalysis, policyAnalysis)
	result.Diagnostics = append(result.Diagnostics, policyDiagnostics...)
	lifecycleNotices := projectLifecycleNoticeInspections(operation.invocation, Locale(locale), grammar, valueAnalysis, policyAnalysis)
	result.Notices = append(result.Notices, lifecycleNotices...)
	providerWarnings := projectProviderWarningNoticeInspections(operation.invocation, grammar, policyAnalysis)
	result.Notices = append(result.Notices, providerWarnings...)
	result.Truncated = result.Truncated || policyAnalysis.Truncated
	if policyAnalysis.Unsupported {
		return operation.finish(false), nil
	}
	if policyAnalysis.Blocked || len(policyDiagnostics) != 0 {
		operation.block(policyStart, len(result.Diagnostics))
		return operation.finish(false), policyDiagnosticFailure(operation.invocation, policyDiagnostics, policyAnalysis.Truncated, policyCause)
	}

	if ctx.Err() != nil {
		return operation.finish(false), nil
	}

	signalStart := len(result.Diagnostics)
	signalDiagnostics, signalsComplete, signalCause := applySignalInspection(result, operation, grammar.Selection, grammar.SelectedProfiles, valueAnalysis)
	result.Diagnostics = append(result.Diagnostics, signalDiagnostics...)
	if len(signalDiagnostics) != 0 {
		operation.block(signalStart, len(result.Diagnostics))
		return operation.finish(false), signalInspectionDiagnosticFailure(operation.invocation, signalDiagnostics, signalCause)
	}
	if !signalsComplete {
		return operation.finish(false), nil
	}

	projectStaticExecution(result, effectiveModel, grammar.Selection)
	return operation.finish(true), nil
}

// Project the value facts already settled at the current invocation frontier.
func (o *inspectionOperation) projectSettledValues(model *model, analysis valueAnalysis) (bool, error) {
	result := &o.result
	complete := projectValueAnalysis(result, model, analysis) && !valueAnalysisIncomplete(analysis)
	// This phase owns one bulk value payload. No earlier diagnostic can
	// coexist with the successful grammar/materialization frontier.
	if len(result.Diagnostics) != 0 {
		panic("cli: ordinary value projection follows published failure diagnostics")
	}
	diagnostics, truncated := applyValueDiagnostics(result, o.invocation, model, analysis)
	result.Truncated = result.Truncated || truncated
	if len(diagnostics) != 0 || truncated {
		diagnosticValues := o.invocation.analysis.diagnosticPayload(o.invocation, result.Truncated)
		failure := valueDiagnosticFailure(diagnosticValues, model, analysis, diagnostics)
		return false, o.publishAcceptedFailure(failure, valueAnalysis{})
	}
	return complete, nil
}

// Publish exact retained diagnostics and their participant relationships in
// the accepted input namespace, after one ordered budget selection.
func (o *inspectionOperation) publishAcceptedFailure(failure error, values valueAnalysis) error {
	owner := o.invocation.FrameworkPresentation()
	limit := o.invocation.DiagnosticLimit()
	budget := diagnosticBudget{
		owner: owner,
		limit: limit,
	}
	failure = budget.retain(failure)
	result := &o.result
	sources := o.invocation.sources()
	origins := o.invocation.origins()
	report := budget.reportAfter(o.invocation, sources, origins)
	result.Diagnostics = report.Diagnostics
	result.Repairs = report.Repairs
	result.Truncated = result.Truncated || report.Truncated
	result.Sources, result.Origins = report.Sources, report.Origins
	attachValueDiagnostics(result, o.invocation.analysis, values, budget.admission.ranges)
	o.blocked = false
	o.block(0, len(result.Diagnostics))
	return failure
}

func (o *inspectionOperation) block(start, end int) {
	if o == nil || end <= start {
		return
	}
	if o.blocked {
		if start != o.blockingEnd {
			panic("cli: noncontiguous inspection blocking diagnostics")
		}
		o.blockingEnd = end
		return
	}
	o.blocked = true
	o.blockingStart = start
	o.blockingEnd = end
}

func (o *inspectionOperation) finish(ready bool) Inspection {
	if o == nil {
		panic("cli: nil inspection operation")
	}
	if o.profileProjection {
		finishInspectionDomainCatalog(&o.result)
	}
	completeInspectionEligibility(&o.result)
	if o.blocked {
		o.result.Status = InspectionStatusRejected
		o.result.ExecutionAdmission.Status = ExecutionAdmissionBlocked
		o.result.ExecutionAdmission.BlockingDiagnosticIndexes = o.result.ExecutionAdmission.BlockingDiagnosticIndexes[:0]
		for index := o.blockingStart; index < o.blockingEnd; index++ {
			o.result.ExecutionAdmission.BlockingDiagnosticIndexes = append(o.result.ExecutionAdmission.BlockingDiagnosticIndexes, index)
		}
		return o.result
	}
	if ready {
		o.result.Status = InspectionStatusReady
		return o.result
	}
	o.result.Status = InspectionStatusIncomplete
	return o.result
}

func dynamicDomainOutcomesComplete(outcomes map[int]dynamicDomainOutcome, demanded []int) bool {
	for _, index := range demanded {
		outcome, ok := outcomes[index]
		if !ok || outcome.status != dynamicDomainOutcomeReady {
			return false
		}
	}
	return true
}

func applyProviderMaterialization(result *Inspection, model *model, namespaces map[CommandID]providerNamespaceOutcome, publications []providerPublication) {
	providerCommands := make(map[CommandID]struct{})
	acceptedEntries := acceptedProviderEntries(publications)
	for owner, materialized := range namespaces {
		if command, ok := result.Commands[owner]; ok {
			if materialized.complete {
				command.NamespaceCompleteness = CommandNamespaceComplete
			} else {
				command.NamespaceCompleteness = CommandNamespaceIncomplete
			}
			result.Commands[owner] = command
		}
		for _, outcome := range materialized.results {
			provider, ok := result.CommandProviders[outcome.provider]
			if !ok {
				continue
			}
			switch outcome.status {
			case providerOutcomeReady:
				provider.Outcome = CommandProviderOutcomeAccepted
				provider.EntriesBeforeFlags = outcome.batch.entriesFirst
			case providerOutcomeBuilderMisuse, providerOutcomeRejected:
				provider.Outcome = CommandProviderOutcomeRejected
			case providerOutcomeInvalid:
				provider.Outcome = CommandProviderOutcomeInvalid
			case providerOutcomeFailed:
				provider.Outcome = CommandProviderOutcomeFailed
			case providerOutcomeCanceled:
				provider.Outcome = CommandProviderOutcomeCanceled
			case providerOutcomeBlocked:
				provider.Outcome = CommandProviderOutcomeBlocked
			default:
				provider.Outcome = CommandProviderOutcomeUnknown
			}
			if outcome.batch.localization != nil {
				localization := publicLocalization(*outcome.batch.localization)
				provider.Localization = &localization
			}
			entries := acceptedEntries[outcome.provider]
			if outcome.status != providerOutcomeReady {
				entries = nil
			}
			provider.CommandEntries = nil
			for _, entry := range entries {
				if projected, exists := result.CommandEntries[entry]; exists {
					provider.CommandEntries = append(provider.CommandEntries, entry)
					projected.Provider = outcome.provider
					projected.Origin = DeclarationOriginProvider
					result.CommandEntries[entry] = projected
					if projected.Kind == CommandEntryCanonical && len(projected.TargetPath) != 0 {
						providerCommands[projected.TargetPath[len(projected.TargetPath)-1]] = struct{}{}
					}
				}
			}
			result.CommandProviders[outcome.provider] = provider
		}
	}
	if model != nil {
		for id, command := range result.Commands {
			if command.NamespaceCompleteness != CommandNamespaceUnresolved {
				continue
			}
			var hasOrdinary bool
			for _, provider := range model.ProvidersForParent(id) {
				if !provider.definition.discovery {
					hasOrdinary = true
					break
				}
			}
			if !hasOrdinary {
				command.NamespaceCompleteness = CommandNamespaceComplete
				result.Commands[id] = command
			}
		}
	}
	markProviderDeclarationOrigins(result, providerCommands)
}

func markProviderDeclarationOrigins(result *Inspection, providerCommands map[CommandID]struct{}) {
	if result == nil || len(providerCommands) == 0 {
		return
	}
	changed := true
	for changed {
		changed = false
		for id, command := range result.Commands {
			if _, already := providerCommands[id]; already {
				continue
			}
			if _, parentDynamic := providerCommands[command.Parent]; parentDynamic {
				providerCommands[id] = struct{}{}
				changed = true
			}
		}
	}
	for id := range providerCommands {
		command, ok := result.Commands[id]
		if !ok {
			continue
		}
		command.Origin = DeclarationOriginProvider
		for index := range command.Advisories {
			command.Advisories[index].Origin = DeclarationOriginProvider
		}
		for index := range command.NoticeSuppressions {
			command.NoticeSuppressions[index].Origin = DeclarationOriginProvider
		}
		result.Commands[id] = command
	}
	for id, entry := range result.CommandEntries {
		if _, dynamic := providerCommands[entry.Parent]; dynamic {
			entry.Origin = DeclarationOriginProvider
			result.CommandEntries[id] = entry
		}
	}
	for id, item := range result.CommandDefaults {
		if _, dynamic := providerCommands[item.Parent]; dynamic {
			item.Origin = DeclarationOriginProvider
			result.CommandDefaults[id] = item
		}
	}
	providerFlags := make(map[FlagID]struct{})
	for id, flag := range result.Flags {
		if _, dynamic := providerCommands[flag.Command]; dynamic {
			flag.Origin = DeclarationOriginProvider
			result.Flags[id] = flag
			providerFlags[id] = struct{}{}
		}
	}
	for id, spelling := range result.FlagSpellings {
		if _, dynamic := providerFlags[spelling.Flag]; dynamic {
			spelling.Origin = DeclarationOriginProvider
			result.FlagSpellings[id] = spelling
		}
	}
	providerForms := make(map[ArgumentFormID]struct{})
	for id, form := range result.ArgumentForms {
		if _, dynamic := providerCommands[form.Command]; dynamic {
			form.Origin = DeclarationOriginProvider
			result.ArgumentForms[id] = form
			providerForms[id] = struct{}{}
		}
	}
	for id, term := range result.ArgumentTerms {
		if _, dynamic := providerForms[term.Form]; dynamic {
			term.Origin = DeclarationOriginProvider
			result.ArgumentTerms[id] = term
		}
	}
	for id, policy := range result.SignalPolicies {
		if _, dynamic := providerCommands[policy.Command]; dynamic {
			policy.Origin = DeclarationOriginProvider
			result.SignalPolicies[id] = policy
		}
	}
}

func cloneValueOperands(input []ValueOperand) []ValueOperand {
	if input == nil {
		return nil
	}
	result := make([]ValueOperand, len(input))
	for i, operand := range input {
		result[i].Sensitive = operand.Sensitive
		if operand.Literal != nil {
			result[i].Literal = new(*operand.Literal)
		}
	}
	return result
}

type inspectionOperation struct {
	invocation    *invocation
	signalSources []compiledSignalSource

	signalCapabilities SignalHostCapabilities

	result            Inspection
	profileProjection bool

	blocked       bool
	blockingStart int
	blockingEnd   int
}

func beginInspection(app Application, request InspectionRequest) (*inspectionOperation, error) {
	model := app.mustStaticProgram()
	signalSources := app.availableSignalSources(false)
	requestInput := invocationInput{
		args:             request.Args,
		environment:      request.Env,
		workingDirectory: request.WorkingDirectory,
		responseFiles:    request.ResponseFiles,
		defaults:         request.Defaults,
		facts:            request.Facts,
		locale:           request.Locale,
		limits:           request.Limits,
	}
	input, err := snapshotInvocationInput(requestInput)
	if err != nil {
		return nil, err
	}
	description, err := describeSignalSources(signalSources)
	if err != nil {
		return nil, err
	}
	invocation, err := beginInvocation(model, app.callbacks, app.identity, description, input)
	if err != nil {
		return nil, err
	}
	operation := &inspectionOperation{
		invocation:         invocation,
		signalSources:      append([]compiledSignalSource(nil), signalSources...),
		signalCapabilities: request.SignalHostCapabilities,
	}
	return operation, nil
}

// inspectionAfterEarlyFailure projects accepted facts at an early analysis
// failure, before the normal Inspection catalog has been constructed. It does
// not restart grammar analysis or redemand callbacks. A supplied grammar must
// describe the accepted frontier, never a rejected response child.
// Presentation uses source text because locale selection may not have settled.
func (o *inspectionOperation) earlyFailure(grammar *grammarResult, failure error) (Inspection, error) {
	invocation := o.invocation
	sources := invocation.sources()
	origins := invocation.origins()
	result := Inspection{
		Status:  InspectionStatusRejected,
		Sources: sources,
		Origins: origins,
	}
	var values valueAnalysis
	catalog, profiles, err := invocation.inspectionCatalog(Locale("C"), grammar)
	if err == nil {
		result = catalog
		result.Status = InspectionStatusRejected
		result.Sources = invocation.sources()
		result.Origins = invocation.origins()
		if grammar != nil {
			result.Selection.Command = grammar.Selection.public()
			result.Selection.Action = projectGrammarActionSelection(*grammar, &result)
			result.Tokens = projectGrammarTokens(invocation, *grammar, &result)
			result.Truncated = grammar.Truncated
			applyGrammarPresence(&result, *grammar)
			applySelectedGrammarProfiles(&result, *grammar)
			applyDefaultCommandSelections(&result, *grammar)
			applyArgumentFormSelection(&result, *grammar)
			applyStructuralConditionInspection(&result, invocation.analysis.model, *grammar, valueAnalysis{}, false)
		}
		providerNamespaces := invocation.analysis.providers.outcomes()
		publications := invocation.ProviderPublications()
		applyProviderMaterialization(&result, invocation.analysis.model, providerNamespaces, publications)
		values = invocation.analysis.dependencySnapshot()
		projectValueAnalysis(&result, invocation.analysis.model, values)
	}
	// Merge failure provenance into the accepted artifact namespace without
	// discarding spans or confusing a rejected source with accepted input.
	owner := invocation.FrameworkPresentation()
	limit := invocation.DiagnosticLimit()
	budget := diagnosticBudget{
		owner: owner,
		limit: limit,
	}
	failure = budget.retain(failure)
	if len(result.Repairs) != 0 || len(result.Diagnostics) != 0 {
		panic("cli: failure report requires an empty diagnostic publication")
	}
	report := budget.reportAfter(invocation, result.Sources, result.Origins)
	result.Sources, result.Origins = report.Sources, report.Origins
	result.Repairs, result.Diagnostics = report.Repairs, report.Diagnostics
	result.Truncated = result.Truncated || report.Truncated
	attachValueDiagnostics(&result, invocation.analysis, values, budget.admission.ranges)
	if err == nil && profiles {
		finishInspectionDomainCatalog(&result)
	}
	completeInspectionEligibility(&result)
	result.ExecutionAdmission.Status = ExecutionAdmissionBlocked
	for index := range result.Diagnostics {
		result.ExecutionAdmission.BlockingDiagnosticIndexes = append(result.ExecutionAdmission.BlockingDiagnosticIndexes, index)
	}

	return result, failure
}

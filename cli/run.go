package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
)

// runOutputError retains the selected frontend subject and writer failure.
type runOutputError struct {
	subject string
	cause   error
}

func (e runOutputError) Error() string {
	return "write " + e.subject + " output: " + e.cause.Error()
}

func (e runOutputError) Unwrap() error { return e.cause }

type runVersionRenderError struct{ cause error }

func (e runVersionRenderError) Error() string {
	return "render version output: " + e.cause.Error()
}

func (e runVersionRenderError) Unwrap() error { return e.cause }

type presentedFailureError struct{ err error }

func (e *presentedFailureError) Error() string { return e.err.Error() }

func (e *presentedFailureError) Unwrap() error { return e.err }

func writeFrameworkOutput(operation *invocation, writer io.Writer, text, subject string) error {
	if _, err := io.WriteString(writer, text); err != nil {
		failure := runOutputError{
			subject: subject,
			cause:   err,
		}
		presentation := operation.FrameworkPresentation()
		report := payload{
			Presentation: presentation,
			Diagnostics: []diagnostic{{
				Code:             string(DiagnosticOutputWriteFailure),
				Message:          subject + " output write failure",
				FrameworkMessage: true,
			}},
		}
		return retainDiagnosticFailure(report, failure)
	}
	return nil
}

// executeSelectedFrontendAction dispatches frontend-owned actions before
// value, policy, and execution preparation so they do not demand unrelated
// application runtime machinery.
func (r *runState) action(ctx context.Context, grammar grammarResult) error {
	invocation := r.invocation
	model := invocation.analysis.model
	switch grammar.Selection.ActionKind {
	case intrinsicActionHelp:
		err := r.help(ctx, grammar)
		if err != nil {
			return err
		}
		if grammar.Selection.ActionTrigger != actionTriggerStructural {
			return err
		}
		selected, ok := model.Command(grammar.Selection.Selected)
		if !ok {
			return nil
		}
		if !selected.requireSubcommand {
			return nil
		}
		failure := subcommandRequiredDiagnosticFailure(invocation, grammar.Selection.Selected)
		presented := &presentedFailureError{
			err: failure,
		}
		return presented
	case intrinsicActionVersion:
		return r.version(ctx)
	default:
		panic("cli: selected frontend action has invalid intrinsic kind")
	}
}

func (r *runState) version(ctx context.Context) error {
	model := r.invocation.analysis.model
	actions, ok := model.IntrinsicActions()
	if !ok {
		panic("cli: selected Version action has no accepted intrinsic actions")
	}
	version := actions.version
	if !version.present {
		panic("cli: selected Version action is not enabled")
	}
	if version.disabled {
		panic("cli: selected Version action is not enabled")
	}
	if r.stdout == nil {
		panic("cli: Version selected without an output writer")
	}
	format := textFormatForWriter(r.stdout)
	versionText := version.text
	document := document{
		Blocks: []blockPayload{
			literalLineBlock{
				Lines: []string{versionText},
			},
		},
	}
	text, err := render(ctx, document, format)
	if err != nil {
		failure := runVersionRenderError{
			cause: err,
		}
		return failure
	}
	return writeFrameworkOutput(r.invocation, r.stdout, text, "version")
}

func (r *runState) exportCompletion(grammar grammarResult, catalog shellCompletionCatalog) error {
	model := r.invocation.analysis.model
	if r.stdout == nil {
		panic("cli: shell completion export selected without an output writer")
	}
	destination := catalog.ShellDestination()
	shell, ok := frontendDestinationToken(grammar, destination)
	if !ok {
		panic("cli: selected shell completion export has no shell destination value")
	}
	provider, ok := catalog.Provider(shell)
	if !ok {
		presentation := r.invocation.FrameworkPresentation()
		report := payload{
			Presentation: presentation,
			Diagnostics: []diagnostic{{
				Code:             string(DiagnosticInvalidValue),
				Message:          "invalid shell completion provider",
				FrameworkMessage: true,
			}},
		}
		return retainDiagnosticFailure(report, errInvalidShellCompletionProvider)
	}
	var version string
	for _, occurrence := range grammar.Occurrences {
		if occurrence.Flag != catalog.VersionFlag() {
			continue
		}
		if attached, ok := occurrence.attachedValue(); ok {
			version = attached
			break
		}
		for _, index := range occurrence.ValueIndices {
			for _, token := range grammar.Tokens {
				if token.PhysicalIndex == index && token.Ownership.Flag == occurrence.Flag &&
					token.Ownership.Role == tokenRoleFlagValue {
					version = token.Text
					break
				}
			}
		}
	}
	applicationName := model.Application().name
	text, err := provider.generate(applicationName, version)
	if err != nil {
		code := DiagnosticCompletionScriptGenerationFailure
		message := "shell completion generation failed"
		if provider.family != "" {
			code = DiagnosticInvalidValue
			message = "invalid shell completion generation target"
		}
		presentation := r.invocation.FrameworkPresentation()
		report := payload{
			Presentation: presentation,
			Diagnostics: []diagnostic{{
				Code:             string(code),
				Message:          message,
				FrameworkMessage: true,
			}},
		}
		return retainDiagnosticFailure(report, err)
	}
	return writeFrameworkOutput(r.invocation, r.stdout, text, "shell completion")
}

func frontendDestinationToken(grammar grammarResult, destination ValueID) (string, bool) {
	for _, token := range grammar.Tokens {
		if token.Ownership.Destination == destination && token.Ownership.Role == tokenRolePositional {
			return token.Text, true
		}
	}
	return "", false
}

func policyFailureDetails(model *model, analysis policyAnalysis) ([]Diagnostic, error) {
	var diagnostics []Diagnostic
	var causes []error
	for _, id := range analysis.RuleOrder {
		runtime, ok := analysis.Rules[id]
		if !ok {
			continue
		}
		record, ok := model.Rule(id)
		if !ok {
			return nil, errInvalidModelTopology
		}
		committed := analysis.RuleDiagnosticCounts[id]
		var err error
		diagnostics, causes, err = appendRuleOutcomeDiagnostics(model, record, runtime.Outcome, committed, diagnostics, causes)
		if err != nil {
			return nil, err
		}
	}
	for _, id := range analysis.AdvisoryOrder {
		runtime, ok := analysis.Advisories[id]
		if !ok || runtime.Status != advisoryEvaluationFailed {
			continue
		}
		record, ok := model.Advisory(id)
		if !ok {
			return nil, errInvalidModelTopology
		}
		if _, ok := analysis.AdvisoryDiagnostics[id]; ok {
			code := AdvisoryCode(record.definition.code)
			path := model.pathNames(record.command)
			item := Diagnostic{
				Code:         DiagnosticAdvisoryEvaluationFailure,
				AdvisoryCode: code,
				Command:      record.command,
				CommandPath:  path,
			}
			diagnostics = append(diagnostics, item)
		}
		if runtime.Err != nil {
			causes = append(causes, runtime.Err)
		}
	}
	return diagnostics, errors.Join(causes...)
}

func appendRuleOutcomeDiagnostics(model *model, record ruleRecord, outcome ruleOutcome, committed int, diagnostics []Diagnostic, causes []error) ([]Diagnostic, []error, error) {
	definition := record.definition
	switch outcome.Kind {
	case ruleOutcomeViolated:
		for index, violation := range outcome.Violations {
			if index >= committed {
				break
			}
			diagnostic, err := policyRuleDiagnostic(model, record.meta.id, definition, violation)
			if err != nil {
				return nil, nil, err
			}
			diagnostics = append(diagnostics, diagnostic)
		}
	case ruleOutcomeEvaluationFailed:
		if committed != 0 {
			diagnostic, err := policyRuleFailureDiagnostic(model, record.meta.id, DiagnosticRuleEvaluationFailure, definition)
			if err != nil {
				return nil, nil, err
			}
			diagnostics = append(diagnostics, diagnostic)
		}
		if outcome.Err != nil {
			causes = append(causes, outcome.Err)
		}
	case ruleOutcomeInvalidResult:
		if committed != 0 {
			diagnostic, err := policyRuleFailureDiagnostic(model, record.meta.id, DiagnosticInvalidRuleResult, definition)
			if err != nil {
				return nil, nil, err
			}
			diagnostics = append(diagnostics, diagnostic)
		}
		if outcome.Err != nil {
			causes = append(causes, outcome.Err)
		}
	case ruleOutcomeInvalid, ruleOutcomeSatisfied, ruleOutcomeUpstreamBlocked:
	}
	return diagnostics, causes, nil
}

func runApplication(ctx context.Context, app Application, signalSources []compiledSignalSource, request RunRequest) (returned error) {
	defer func() {
		returned = preserveIndependentCallerCancellation(ctx, returned)
	}()
	run, err := beginRun(app, signalSources, request)
	if err != nil {
		report := payload{
			Diagnostics: []diagnostic{{
				Code:             string(DiagnosticInvalidValue),
				Message:          "invalid invocation",
				FrameworkMessage: true,
			}},
		}
		return retainDiagnosticFailure(report, err)
	}
	op := run.invocation
	shellCompletion := app.shellCompletion
	op.beginAnalysis()
	defer func() {
		// A nonempty request locale is already the highest-precedence locale and
		// can safely establish presentation context for failures that occur before
		// ordinary execution-access realization. With an empty request locale,
		// the application locale selector may still participate later; do not
		// guess a fallback locale for failures that prevent that selection.
		if op.input.locale != "" {
			op.finalizePresentation()
		}
	}()
	grammar, err := analyzeCommittedGrammar(ctx, op)
	if err != nil {
		failure := acceptedResponseFailure(op, err)
		return op.budgetFailure(failure)
	}
	if err := op.supplyFailure(); err != nil {
		established := op.establishedGrammarFailures(&grammar)
		failure := joinOrdered(err, established)
		return op.budgetFailure(failure)
	}
	providerNamespaces := op.analysis.providers.outcomes()
	materializationFailure := op.materializationFailure(providerNamespaces)
	var blockedDomains []ValueID
	for _, issue := range grammar.Issues {
		for _, dependency := range issue.blockedBy {
			blockedDomains = appendUniqueDestination(blockedDomains, dependency)
		}
	}
	if materializationFailure != nil || (grammar.failed() && len(blockedDomains) != 0) {
		return runGrammarMaterializationFailure(op, grammar, materializationFailure, blockedDomains)
	}
	if len(grammar.IncompleteNamespaces) != 0 {
		if failure := op.establishedGrammarFailures(&grammar); failure != nil {
			return op.budgetFailure(failure)
		}
		dependencyValues := op.analysis.dependencySnapshot()
		return runProviderNamespaceBlockedFailure(op, op.analysis.model, dependencyValues, providerNamespaces, grammar.IncompleteNamespaces)
	}
	if shellCompletion.Selected(grammar.Selection.Selected) && !grammar.Selection.ActionSelected() {
		if grammar.failed() || grammar.Truncated {
			failure := grammarResultFailure(op, grammar)
			return op.budgetFailure(failure)
		}
		return run.exportCompletion(grammar, shellCompletion)
	}
	if grammar.failed() {
		warningFailures := run.deliverProviderWarnings(ctx, grammar, policyAnalysis{})
		failure := grammarResultFailure(op, grammar)
		return op.budgetFailure(joinOrdered(append([]error{failure}, warningFailures...)...))
	}
	if grammar.Selection.ActionSelected() {
		warningFailures := run.deliverProviderWarnings(ctx, grammar, policyAnalysis{})
		failure := run.action(ctx, grammar)
		return op.budgetFailure(joinOrdered(append([]error{failure}, warningFailures...)...))
	}
	demandedDomains, domainOutcomes, err := op.prepareValues(ctx, grammar)
	if err != nil {
		warnings := run.deliverProviderWarnings(ctx, grammar, policyAnalysis{})
		return op.budgetFailure(joinOrdered(err, joinOrdered(warnings...)))
	}
	failures := domainFailures(domainOutcomes)
	domainFailure := failures.failure()
	if domainFailure != nil {
		return op.budgetFailure(domainFailure)
	}
	if !dynamicDomainOutcomesComplete(domainOutcomes, demandedDomains) {
		dependencyValues := op.analysis.dependencySnapshot()
		diagnostics, valueTruncated := valueDiagnostics(op, op.analysis, op.analysis.model, dependencyValues, nil)
		if len(diagnostics) != 0 {
			report := op.analysis.diagnosticPayload(op, grammar.Truncated || valueTruncated)
			failure := valueDiagnosticFailure(report, op.analysis.model, dependencyValues, diagnostics)
			return op.budgetFailure(failure)
		}
		return runDynamicDomainBlockedFailure(op, op.analysis.model, dependencyValues, domainOutcomes, demandedDomains)
	}
	effectiveModel := op.analysis.model
	values := op.analysis.resolveValues(ctx, op, grammar)
	diagnostics, valueTruncated := valueDiagnostics(op, op.analysis, effectiveModel, values, nil)
	if len(diagnostics) != 0 {
		warningFailures := run.deliverProviderWarnings(ctx, grammar, policyAnalysis{})
		report := op.analysis.diagnosticPayload(op, grammar.Truncated || valueTruncated)
		failure := valueDiagnosticFailure(report, effectiveModel, values, diagnostics)
		return op.budgetFailure(joinOrdered(append([]error{failure}, warningFailures...)...))
	}
	if values.Unsupported {
		panic("cli: finalized Run value analysis is unsupported")
	}
	if blocked := runBlockedValueDestinations(values); len(blocked) != 0 {
		return blockedDependencyFailure(op, effectiveModel, values, blocked)
	}
	if !inspectionPostValueComplete(effectiveModel, grammar) {
		panic("cli: finalized Run selection is absent from effective model")
	}

	return run.execute(ctx, grammar, values)
}

func (r *runState) execute(ctx context.Context, grammar grammarResult, values valueAnalysis) error {
	effectiveModel := r.invocation.analysis.model
	configurations, ok := prepareExecutionConfigurations(effectiveModel, grammar.Selection.Path)
	if !ok {
		panic("cli: finalized Run path cannot create execution configurations")
	}
	r.configurations = configurations
	signalPreparation, primaryCtx, signalCallbackCtx, signalErr := prepareRunSignals(ctx, r, grammar.Selection, grammar.SelectedProfiles, values)
	if !signalPreparation.supported {
		panic("cli: finalized Run signal plan is unsupported")
	}
	if signalErr != nil {
		return signalErr
	}
	signalState := signalPreparation.state
	r.signals = signalState
	if signalState != nil {
		// Framework-owned signal resources must close during panic unwinding too.
		// Normal failure settlement closes them first; the deferred path is inert.
		defer signalState.closeIfUnsettled(ctx)
	}
	analysisCtx := ctx
	if signalState != nil {
		if err := signalState.runtime.Start(signalCallbackCtx); err != nil {
			return finalizeRunFailures(ctx, signalState, r.invocation, err, nil)
		}
		analysisCtx = primaryCtx
	}

	policy := analyzePolicy(analysisCtx, r.invocation, grammar.Selection, grammar.SelectedProfiles, values)
	if policy.Blocked {
		warningFailures := r.deliverProviderWarnings(analysisCtx, grammar, policy)
		diagnostics, cause := policyFailureDetails(effectiveModel, policy)
		failure := policyDiagnosticFailure(r.invocation, diagnostics, policy.Truncated, cause)
		return finalizeRunFailures(ctx, signalState, r.invocation, failure, warningFailures)
	}
	if analysisCtx.Err() != nil {
		cause := context.Cause(analysisCtx)
		return finalizeRunFailures(ctx, signalState, r.invocation, cause, nil)
	}
	if policy.Unsupported {
		panic("cli: finalized Run policy is unsupported")
	}
	locale, err := realizeExecutionAccess(r, effectiveModel, grammar, values)
	if err != nil {
		return finalizeRunFailures(ctx, signalState, r.invocation, err, nil)
	}
	r.invocation.FinalizeFrameworkPresentationLocale(string(locale))
	if signalState != nil && primaryCtx.Err() != nil {
		cause := context.Cause(primaryCtx)
		return finalizeRunFailures(ctx, signalState, r.invocation, cause, nil)
	}
	attempts, err := r.invocation.advisoryAttempts(locale, values, policy)
	if err != nil {
		panic("cli: finalized advisory Notice projection is inconsistent")
	}
	lifecycleAttempts := r.invocation.lifecycleAttempts(locale, grammar, values, policy)
	for index := range lifecycleAttempts {
		lifecycleAttempts[index].Index += len(policy.Notices)
	}
	attempts = append(attempts, lifecycleAttempts...)
	if signalState != nil && primaryCtx.Err() != nil {
		cause := context.Cause(primaryCtx)
		return finalizeRunFailures(ctx, signalState, r.invocation, cause, nil)
	}

	selected, ok := effectiveModel.Command(grammar.Selection.Selected)
	if !ok {
		panic("cli: finalized Run selection has no effective command")
	}
	handler, ok := selected.execution.Handler()
	if !ok {
		warningFailures := r.deliverProviderWarnings(analysisCtx, grammar, policy)
		failure := notRunnableCommandDiagnosticFailure(r.invocation, grammar.Selection.Selected)
		if selected.requireSubcommand {
			failure = subcommandRequiredDiagnosticFailure(r.invocation, grammar.Selection.Selected)
		}
		return finalizeRunFailures(ctx, signalState, r.invocation, failure, warningFailures)
	}
	handlerConfiguration, ok := r.configurations.configuration(grammar.Selection.Selected)
	if !ok {
		panic("cli: selected Run command has no execution configuration")
	}

	var middleware []boundMiddleware
	for _, command := range grammar.Selection.Path {
		record, ok := effectiveModel.Command(command)
		if !ok {
			panic("cli: finalized Run path contains no effective command")
		}
		configuration, ok := r.configurations.configuration(command)
		if !ok {
			panic("cli: selected Run path command has no execution configuration")
		}
		for _, callback := range record.execution.middleware {
			bound := func(callCtx context.Context, next MiddlewareNext) error {
				return callback(callCtx, configuration, next)
			}
			middleware = append(middleware, bound)
		}
	}
	handlerCall := func(callCtx context.Context) error {
		return handler(callCtx, handlerConfiguration)
	}
	presentation := r.invocation.FrameworkPresentation()
	prepared := preparedExecution{
		middleware:   middleware,
		handler:      handlerCall,
		presentation: presentation,
	}

	var preparedSignals preparedSignalExecution
	if signalState != nil {
		if primaryCtx.Err() != nil {
			cause := context.Cause(primaryCtx)
			return finalizeRunFailures(ctx, signalState, r.invocation, cause, nil)
		}
		preparedSignals, err = signalState.prepareExecutionTransition(primaryCtx, r)
		if err != nil {
			signalState.retainTransitionFailure(primaryCtx, r.invocation, err)
			cause := context.Cause(primaryCtx)
			return finalizeRunFailures(ctx, signalState, r.invocation, cause, nil)
		}
	}
	if signalState != nil && primaryCtx.Err() != nil {
		cause := context.Cause(primaryCtx)
		return finalizeRunFailures(ctx, signalState, r.invocation, cause, nil)
	}

	r.configurations.handoff()
	if signalState != nil {
		signalState.enterExecutionPhase()
		preparedSignals.commit()
	}

	noticeCtx := ctx
	if signalState != nil {
		noticeCtx = primaryCtx
	}
	var noticeFailures []error
	if r.notify != nil && !r.providerWarningsDelivered {
		providerAttempts := r.invocation.providerWarningAttempts(grammar, policy)
		offset := len(policy.Notices) + len(lifecycleAttempts)
		for index := range providerAttempts {
			providerAttempts[index].Index += offset
		}
		attempts = append(attempts, providerAttempts...)
		r.providerWarningsDelivered = true
		noticeFailures = deliverNotices(noticeCtx, r.invocation, r.notify, attempts)
	} else {
		noticeFailures = deliverNotices(noticeCtx, r.invocation, r.notify, attempts)
		warningFailures := r.deliverProviderWarnings(noticeCtx, grammar, policy)
		noticeFailures = append(noticeFailures, warningFailures...)
	}

	executionCtx := ctx
	var beginCleanup func()
	if signalState != nil {
		executionCtx = signalState.executionContext(primaryCtx)
		beginCleanup = func() { signalState.beginCleanup(ctx, r.invocation) }
	}
	err = prepared.run(executionCtx, beginCleanup)
	if signalState != nil {
		// No-middleware execution reaches cleanup through the handler wrapper;
		// this call is an idempotent safety net for pre-handler protocol exits.
		signalState.beginCleanup(ctx, r.invocation)
	}
	return finalizeRunFailures(ctx, signalState, r.invocation, err, noticeFailures)
}

func runProviderNamespaceBlockedFailure(operation *invocation, model *model, values valueAnalysis, namespaces map[CommandID]providerNamespaceOutcome, incomplete []CommandID) error {
	var blocked []ValueID
	for _, owner := range incomplete {
		outcome, ok := namespaces[owner]
		if !ok {
			panic("cli: incomplete provider namespace has no settled outcome")
		}
		for _, provider := range outcome.results {
			if provider.status != providerOutcomeBlocked {
				continue
			}
			for _, destination := range provider.blockedBy {
				blocked = appendUniqueDestination(blocked, destination)
			}
		}
	}
	if len(blocked) != 0 {
		return blockedDependencyFailure(operation, model, values, blocked)
	}

	payload := operation.analysis.diagnosticPayload(operation, false)
	seen := make(map[CommandID]struct{}, len(incomplete))
	for _, command := range incomplete {
		if !command.present() {
			panic("cli: incomplete provider namespace has invalid command identity")
		}
		if _, duplicate := seen[command]; duplicate {
			continue
		}
		seen[command] = struct{}{}
		path := model.pathNames(command)
		item := diagnostic{
			Code:        string(DiagnosticCommandTargetBlocked),
			Command:     command,
			CommandPath: path,
		}
		payload.Diagnostics = append(payload.Diagnostics, item)
	}
	if len(payload.Diagnostics) == 0 {
		panic("cli: provider namespace is incomplete without a blocking cause")
	}
	return operation.retainDiagnosticFailure(payload, nil)
}

func runDynamicDomainBlockedFailure(operation *invocation, model *model, values valueAnalysis, outcomes map[int]dynamicDomainOutcome, demanded []int) error {
	var blocked []ValueID
	for _, index := range demanded {
		outcome, ok := outcomes[index]
		if !ok {
			panic("cli: demanded dynamic domain has no settled outcome")
		}
		if outcome.status == dynamicDomainOutcomeReady {
			continue
		}
		if outcome.status != dynamicDomainOutcomeBlocked {
			panic("cli: demanded dynamic domain is incomplete without a blocked outcome")
		}
		for _, destination := range outcome.blockedBy {
			blocked = appendUniqueDestination(blocked, destination)
		}
	}
	if len(blocked) == 0 {
		panic("cli: blocked dynamic domain has no blocking dependency")
	}
	return blockedDependencyFailure(operation, model, values, blocked)
}

func runBlockedValueDestinations(values valueAnalysis) []ValueID {
	var blocked []ValueID
	for _, issue := range values.Issues {
		switch issue.Kind {
		case valueIssueNone, valueIssueInvalidInput, valueIssueResolutionConflict, valueIssueProducerFailure:
		case valueIssueProducerBlocked:
			blocked = appendUniqueDestination(blocked, issue.Destination)
		case valueIssueUnsupported:
			panic("cli: finalized Run value analysis contains unsupported state")
		}
	}
	for destination, resolution := range values.Destinations {
		if resolution.State == destinationStateBlocked && len(resolution.BlockedBy) == 0 {
			blocked = appendUniqueDestination(blocked, destination)
		}
	}
	return blocked
}

// blockedDependencyLeaves retains the actual causal missing declarations, not
// the consumers that could not settle because of them.
func blockedDependencyLeaves(values valueAnalysis, blocked []ValueID) []ValueID {
	seen := make(map[ValueID]struct{})
	var leaves []ValueID
	var visit func(ValueID)
	visit = func(destination ValueID) {
		if _, duplicate := seen[destination]; duplicate {
			return
		}
		seen[destination] = struct{}{}

		resolution, resolved := values.Destinations[destination]
		if resolved && resolution.State == destinationStateBlocked && len(resolution.BlockedBy) != 0 {
			for _, upstream := range resolution.BlockedBy {
				visit(upstream)
			}
			return
		}
		if resolved {
			switch resolution.State {
			case destinationStateResolved:
				return
			case destinationStateFailed, destinationStateInvalid:
				panic("cli: blocked Run dependency reached an unprojected failed destination")
			case destinationStateAbsent, destinationStateInactive, destinationStateBlocked:
			default:
				panic("cli: blocked Run dependency has invalid destination state")
			}
		}
		leaves = append(leaves, destination)
	}
	for _, destination := range blocked {
		visit(destination)
	}
	if len(leaves) == 0 {
		panic("cli: blocked Run semantic state has no causal diagnostic")
	}
	return leaves
}

func missingDependencyDiagnostic(model *model, destination ValueID) diagnostic {
	record, ok := model.Destination(destination)
	if !ok {
		panic("cli: blocked Run dependency is absent from effective model")
	}
	definition, ok := record.Definition()
	if !ok {
		panic("cli: blocked Run dependency has no destination definition")
	}
	code := DiagnosticMissingValue
	if definition.Kind() == destinationKindFactRequired {
		code = DiagnosticMissingFact
	}
	path := model.pathNames(record.command)
	item := diagnostic{
		Code:        string(code),
		Command:     record.command,
		CommandPath: path,
	}
	return item
}

func blockedDependencyFailure(operation *invocation, model *model, values valueAnalysis, blocked []ValueID) error {
	payload := operation.analysis.diagnosticPayload(operation, false)
	for _, destination := range blockedDependencyLeaves(values, blocked) {
		item := missingDependencyDiagnostic(model, destination)
		payload.Diagnostics = append(payload.Diagnostics, item)
	}
	return operation.retainDiagnosticFailure(payload, nil)
}

func finalizeRunFailures(ctx context.Context, signals *runSignals, operation *invocation, primary error, noticeFailures []error) error {
	set := runFailures{
		primary:        primary,
		noticeFailures: append([]error(nil), noticeFailures...),
	}
	if signals != nil {
		set = signals.settle(ctx, operation, set.primary)
		set.noticeFailures = append([]error(nil), noticeFailures...)
	}
	// The outer Run boundary owns independent caller cancellation, after
	// settled integration and cleanup failures. Keep the cause available to
	// shutdown above without assigning it the primary-operation slot.
	if ctx.Err() != nil && redundantCancellationValue(ctx, set.primary) {
		set.primary = nil
	}
	return set.Error()
}

func subcommandRequiredDiagnosticFailure(operation *invocation, command CommandID) error {
	presentation := operation.FrameworkPresentation()
	path := operation.analysis.model.pathNames(command)
	failurePayload := payload{
		Diagnostics: []diagnostic{{
			Code:             string(DiagnosticSubcommandRequired),
			Message:          "subcommand required",
			FrameworkMessage: true,
			Command:          command,
			CommandPath:      path,
		}},
		Presentation: presentation,
	}
	return retainDiagnosticFailure(failurePayload, nil)
}

func notRunnableCommandDiagnosticFailure(operation *invocation, command CommandID) error {
	presentation := operation.FrameworkPresentation()
	path := operation.analysis.model.pathNames(command)
	failurePayload := payload{
		Diagnostics: []diagnostic{{
			Code:             string(DiagnosticNotRunnableCommand),
			Message:          "selected command is not runnable",
			FrameworkMessage: true,
			Command:          command,
			CommandPath:      path,
		}},
		Presentation: presentation,
	}
	return retainDiagnosticFailure(failurePayload, nil)
}

// Retain the already-established materialization, dependency and grammar
// failures without repeating domain causes or resetting the operation budget.
func runGrammarMaterializationFailure(operation *invocation, grammar grammarResult, materializationFailure error, blocked []ValueID) error {
	var failures []error
	if materializationFailure != nil {
		failures = append(failures, materializationFailure)
	} else if len(blocked) != 0 {
		values := operation.analysis.dependencySnapshot()
		model := operation.analysis.model
		if failure := operation.analysis.settledValueFailures(operation, model, values); failure != nil {
			failures = append(failures, failure)
		} else {
			failure := blockedDependencyFailure(operation, model, values, blocked)
			failures = append(failures, failure)
		}
	}
	grammarFailure := grammarResultFailure(operation, grammar)
	failures = appendError(failures, grammarFailure)
	joined := joinOrdered(failures...)
	return operation.budgetFailure(joined)
}

// runFailures records already-settled returned failures in canonical
// cross-domain precedence. It is private implementation vocabulary, not a
// public business-failure model.
type runFailures struct {
	terminal                 error
	primary                  error
	noticeFailures           []error
	signalActionFailures     []error
	signalRuntimeFailures    []error
	lifecycleCleanupFailures []error
}

// Error returns nil, one original error, or a private ordered multi-error. The
// first branch is always the highest-precedence surviving branch.
func (s runFailures) Error() error {
	var ordered []error
	ordered = appendError(ordered, s.terminal)
	ordered = appendError(ordered, s.primary)
	ordered = appendErrors(ordered, s.noticeFailures)
	ordered = appendErrors(ordered, s.signalActionFailures)
	ordered = appendErrors(ordered, s.signalRuntimeFailures)
	ordered = appendErrors(ordered, s.lifecycleCleanupFailures)
	return joinOrdered(ordered...)
}

type orderedError struct {
	errors []error
}

func (e *orderedError) Error() string {
	if e == nil || len(e.errors) == 0 || e.errors[0] == nil {
		return ""
	}
	return e.errors[0].Error()
}

// Format preserves the highest-precedence ordinary error owner. %+v uses the
// bounded Commandment developer/debug projection only when the leading branch
// is itself the exact private Diagnostic owner.
func (e *orderedError) Format(state fmt.State, verb rune) {
	if verb == 'v' && state.Flag('+') && e != nil && len(e.errors) != 0 &&
		ownsDiagnosticPresentation(e.errors[0]) && writeDiagnosticDebug(state, e) {
		return
	}
	message := e.Error()
	formatErrorString(state, verb, message)
}

func (e *orderedError) Unwrap() []error {
	if e == nil {
		return nil
	}
	return append([]error(nil), e.errors...)
}

func joinOrdered(errors ...error) error {
	filtered := make([]error, 0, len(errors))
	for _, err := range errors {
		if err != nil {
			filtered = append(filtered, err)
		}
	}
	switch len(filtered) {
	case 0:
		return nil
	case 1:
		return filtered[0]
	default:
		failure := &orderedError{
			errors: filtered,
		}
		return failure
	}
}

func appendError(dst []error, err error) []error {
	if err != nil {
		dst = append(dst, err)
	}
	return dst
}

func appendErrors(dst, errors []error) []error {
	for _, err := range errors {
		dst = appendError(dst, err)
	}
	return dst
}

// suppressConsequentialCancellation removes a callback cancellation only when
// the execution owner can prove both sides of the causal relationship: the
// authoritative cancellation cause is already preserved, and the callback
// result is an exact redundant cancellation value. A wrapper may carry
// independent diagnostic, policy, or application information even when its
// only leaf is cancellation. Neither descent nor custom matching proves that
// the wrapper is redundant.
func suppressConsequentialCancellation(primary, authoritativeCause, preservedCause error) error {
	if primary == nil || authoritativeCause == nil || preservedCause == nil {
		return primary
	}
	if !exactErrorIdentity(primary, authoritativeCause) && !exactErrorIdentity(primary, context.Canceled) {
		return primary
	}
	if exactBranchContains(preservedCause, authoritativeCause) {
		return nil
	}
	return primary
}

// redundantCancellationValue uses the settled context's exact cancellation
// values, never descendant matching, to authorize suppression of a bare result.
func redundantCancellationValue(ctx context.Context, err error) bool {
	cause := context.Cause(ctx)
	if exactErrorIdentity(err, cause) {
		return true
	}
	contextErr := ctx.Err()
	return exactErrorIdentity(err, contextErr)
}

// preserveIndependentCallerCancellation returns caller cancellation when it is
// the sole returned failure, or appends it after an already-selected primary
// failure unless that exact cause is already reachable in the primary tree.
// The primary failure remains the highest-precedence branch.
func preserveIndependentCallerCancellation(ctx context.Context, primary error) error {
	if ctx == nil || ctx.Err() == nil {
		return primary
	}
	cause := context.Cause(ctx)
	if cause == nil {
		cause = ctx.Err()
	}
	if exactBranchContains(primary, cause) {
		return primary
	}
	if redundantCancellationValue(ctx, primary) {
		primary = nil
	}
	if primary == nil {
		return cause //nolint:wrapcheck // A sole caller cancellation cause must preserve exact identity.
	}
	if ordered, ok := primary.(*orderedError); ok { //nolint:errorlint // Only the outer owned aggregate may be flattened.
		branches := ordered.Unwrap()
		branches = append(branches, cause)
		return joinOrdered(branches...)
	}
	return joinOrdered(primary, cause)
}

// runState owns one Run frontend lifetime. Semantic analysis remains owned by
// invocation.analysis; execution configurations and live Signals are created only
// after the selected frontend action has committed to business execution.
type runState struct {
	invocation *invocation

	configurations *executionConfigurations
	signals        *runSignals

	signalSources []compiledSignalSource

	stdin  io.Reader
	stdout io.Writer
	stderr io.Writer

	abort                     func(int) error
	notify                    NoticeHandler
	providerWarningsDelivered bool
}

func (r *runState) deliverProviderWarnings(ctx context.Context, grammar grammarResult, policy policyAnalysis) []error {
	if r == nil || r.providerWarningsDelivered {
		return nil
	}
	r.providerWarningsDelivered = true
	attempts := r.invocation.providerWarningAttempts(grammar, policy)
	if len(attempts) == 0 {
		return nil
	}
	if r.notify != nil {
		return deliverNotices(ctx, r.invocation, r.notify, attempts)
	}
	if r.stderr == nil {
		return nil
	}
	var failures []error
	for _, attempt := range attempts {
		text := attempt.Notice.Message
		if !strings.HasSuffix(text, "\n") {
			text += "\n"
		}
		if _, err := io.WriteString(r.stderr, text); err != nil {
			failure := wrapNoticeDeliveryFailure(r.invocation, attempt, err)
			failures = append(failures, failure)
		}
	}
	return failures
}

func beginRun(app Application, signalSources []compiledSignalSource, request RunRequest) (*runState, error) {
	model := app.program
	frontendExport := app.shellCompletion.publishedIdentity().command
	record := invocationInput{
		frontendExport:   frontendExport,
		args:             request.Args,
		environment:      request.Env,
		workingDirectory: request.WorkingDirectory,
		responseFiles:    request.ResponseFiles,
		defaults:         request.Defaults,
		facts:            request.Facts,
		locale:           request.Locale,
		limits:           request.Limits,
	}
	input, err := snapshotInvocationInput(record)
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

	run := &runState{
		invocation:    invocation,
		signalSources: append([]compiledSignalSource(nil), signalSources...),
		stdin:         request.Stdin,
		stdout:        request.Stdout,
		stderr:        request.Stderr,
		abort:         request.Signals.Abort,
		notify:        request.Notify,
	}

	return run, nil
}

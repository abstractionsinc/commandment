package cli

import (
	"context"
	"errors"
	"sync"
)

// supplyConfiguration builds the phase-visible configuration used by invocation
// supplies, which do not declare a dependency set.
func (b *branch) supplyConfiguration(command CommandID, values map[ValueID]destinationResolution) (any, bool) {
	if b == nil || !command.present() {
		return nil, false
	}
	var authorized []ValueID
	for _, destination := range b.model.DestinationsForCommand(command) {
		authorized = append(authorized, destination.meta.id)
	}
	return b.configurationForDestinations(command, authorized, values)
}

// configurationForDestinations projects only the callback's authorized read
// set. A settled prerequisite or peer dependency does not itself authorize
// observation. Ancestor dependencies remain available through Dependencies,
// not through another command's typed configuration.
func (b *branch) configurationForDestinations(command CommandID, authorized []ValueID, values map[ValueID]destinationResolution) (any, bool) {
	if b == nil || !command.present() {
		return nil, false
	}
	model := b.model
	record, ok := model.Command(command)
	if !ok {
		return nil, false
	}
	configuration, ok := record.newConfiguration()
	if !ok {
		return nil, false
	}
	for _, id := range authorized {
		destination, ok := model.Destination(id)
		if !ok {
			return nil, false
		}
		if destination.command != command {
			continue
		}
		resolution, resolved := values[id]
		if !resolved || resolution.State != destinationStateResolved {
			continue
		}
		binding, ok := destination.Binding()
		if !ok {
			return nil, false
		}
		definition, ok := destination.Definition()
		if !ok {
			return nil, false
		}
		value, ok := definition.Snapshot(resolution.Value)
		if !ok {
			return nil, false
		}
		if !binding.Write(configuration, value) {
			return nil, false
		}
	}
	return configuration, true
}

// Materialization publishes already-sealed causes in canonical order. Keep
// direct provider/domain failures ahead of independent prerequisite failures.
// No consumer reconstructs diagnostics from a settled outcome's status.
type materializationFailures struct {
	direct        []error
	prerequisites []error
}

func (f materializationFailures) failure() error {
	return joinOrdered(append(f.direct, f.prerequisites...)...)
}

func (op *invocation) materializationFailure(namespaces map[CommandID]providerNamespaceOutcome) error {
	providers := providerMaterializationFailures(namespaces)
	outcomes := op.analysis.domains.outcomes()
	domains := domainFailures(outcomes)
	providerFailures := joinOrdered(providers.direct...)
	domainFailures := joinOrdered(domains.direct...)
	domainPrerequisites := joinOrdered(domains.prerequisites...)
	providerPrerequisites := joinOrdered(providers.prerequisites...)
	return joinOrdered(providerFailures, domainFailures, domainPrerequisites, providerPrerequisites)
}

func (b *branch) supplyFacts(ctx context.Context, op *invocation, path []CommandID) bool {
	if b.supplyErr != nil {
		return false
	}
	err := b.settleFacts(ctx, op, path)
	if err != nil {
		b.supplyErr = err
		return false
	}
	return true
}

func (b *branch) supplyDefaults(ctx context.Context, op *invocation, selection commandSelection) bool {
	if b.supplyErr != nil {
		return false
	}
	err := b.settleDefaults(ctx, op, selection)
	if err != nil {
		b.supplyErr = err
		return false
	}
	return true
}

func (b *branch) namespace(ctx context.Context, op *invocation, demand grammarNamespaceDemand) grammarNamespaceMaterialization {
	if !b.supplyFacts(ctx, op, demand.Grammar.Selection.Path) {
		return grammarNamespaceMaterialization{}
	}
	materialized := b.materializeNamespace(ctx, op, demand)
	materialization := grammarNamespaceMaterialization{
		Changed:  materialized.changed,
		Complete: materialized.complete,
	}
	return materialization
}

func (b *branch) evaluateGrammarCondition(ctx context.Context, op *invocation, demand grammarConditionDemand) grammarConditionMaterialization {
	if !b.supplyFacts(ctx, op, demand.Grammar.Selection.Path) {
		materialization := grammarConditionMaterialization{
			Outcome:       conditionOutcomeUnsupported,
			SupplyBlocked: true,
		}
		return materialization
	}
	dependencies := demand.Policy.condition.Dependencies()
	requirements := make([]dependencyRequirement, len(dependencies))
	for index, destination := range dependencies {
		requirements[index] = acceptDependencyRequirement(destination, false)
	}
	return b.evaluateCondition(ctx, op, demand.Grammar, demand.Policy.condition, requirements)
}

func defaultConditionRequirements(record defaultRecord) (condition, []dependencyRequirement, bool) {
	value, conditional := record.Condition()
	if !conditional {
		return condition{}, nil, false
	}
	dependencies := value.Dependencies()
	requirements := make([]dependencyRequirement, len(dependencies))
	for index, destination := range dependencies {
		requirements[index] = acceptDependencyRequirement(destination, false)
	}
	return value, requirements, true
}

func (b *branch) evaluateCondition(ctx context.Context, op *invocation, grammar grammarResult, value condition, requirements []dependencyRequirement) grammarConditionMaterialization {
	dependencies := b.dependencies(ctx, op, grammar, requirements)
	outcome := evaluateCondition(value, dependencies.Values)
	failure := joinOrdered(dependencies.ValueFailure, dependencies.DomainFailure)
	materialization := grammarConditionMaterialization{
		Outcome: outcome,
		Err:     failure,
	}
	return materialization
}

// recoverDefault is the recovery evaluator used after
// namespace materialization cannot complete. It only observes dependency state
// that can be analyzed without demanding Facts or dynamic domains, so
// Completion may preserve a default ambiguity that is already independently
// provable without guessing through the failed materialization.
func (b *branch) recoverDefault(ctx context.Context, op *invocation, demand grammarDefaultDemand) grammarConditionMaterialization {
	value, requirements, conditional := defaultConditionRequirements(demand.Default)
	if !conditional {
		materialization := grammarConditionMaterialization{
			Outcome: conditionOutcomeSatisfied,
		}
		return materialization
	}
	suppliedFacts := b.suppliedFactDestinations()
	destinations, domains := dependencyDemandClosure(b.model, demand.Grammar, requirements, suppliedFacts)
	if dependencyDestinationsNeedFacts(b.model, destinations) || len(domains) != 0 {
		materialization := grammarConditionMaterialization{
			Outcome: conditionOutcomeUnsupported,
		}
		return materialization
	}
	return b.evaluateCondition(ctx, op, demand.Grammar, value, requirements)
}

func (b *branch) evaluateDefaultCondition(ctx context.Context, op *invocation, demand grammarDefaultDemand) grammarConditionMaterialization {
	if !b.supplyFacts(ctx, op, demand.Grammar.Selection.Path) {
		materialization := grammarConditionMaterialization{
			Outcome:       conditionOutcomeUnsupported,
			SupplyBlocked: true,
		}
		return materialization
	}
	value, requirements, conditional := defaultConditionRequirements(demand.Default)
	if !conditional {
		materialization := grammarConditionMaterialization{
			Outcome: conditionOutcomeSatisfied,
		}
		return materialization
	}
	return b.evaluateCondition(ctx, op, demand.Grammar, value, requirements)
}

func (op *invocation) finalizeSupplies(ctx context.Context, selection commandSelection) error {
	analysis := op.analysis
	if analysis.supplyErr != nil {
		return analysis.supplyErr
	}
	if analysis.supplyFacts(ctx, op, selection.Path) {
		analysis.supplyDefaults(ctx, op, selection)
	}
	return analysis.supplyErr
}

func (op *invocation) supplyFailure() error {
	return op.analysis.supplyErr
}

func (op *invocation) supplyError(code DiagnosticCode, cause error) error {
	presentation := op.FrameworkPresentation()
	report := payload{
		Presentation: presentation,
		Diagnostics: []diagnostic{{
			Code:             string(code),
			Message:          op.supplyMessage,
			FrameworkMessage: true,
		}},
	}
	return retainDiagnosticFailure(report, cause)
}

// Input IDs are dense within one branch. The allocation scope also qualifies
// the identity of records born in that branch, even after they are inherited
// by another branch. Retained provenance uses pointer equality only; it never
// reads or mutates these counters.
type inputCounters struct {
	source identityCounter
	origin identityCounter
}

type operationIDs struct {
	*declarationIdentities

	inputs *inputCounters
}

func (id operationIDs) allocateSource() InputSourceID {
	if id.inputs == nil {
		panic("semantic: invalid operation identity scope")
	}
	next := id.inputs.source.allocate()
	source := InputSourceID{
		value: next,
	}
	return source
}

func (id operationIDs) allocateOrigin() InputOriginID {
	if id.inputs == nil {
		panic("semantic: invalid operation identity scope")
	}
	next := id.inputs.origin.allocate()
	origin := InputOriginID{
		value: next,
	}
	return origin
}

func allocateOperationIDs(baseline staticIdentityBaseline) operationIDs {
	identities := restoreDeclarationIdentities(baseline)
	ds := operationIDs{
		declarationIdentities: identities,
		inputs:                &inputCounters{},
	}
	return ds
}

func (id operationIDs) ForkDeclarations() operationIDs {
	declaration := *id.mustState()
	declaration.sealed = false
	identities := &declaration
	ds := operationIDs{
		declarationIdentities: identities,
		inputs:                id.inputs,
	}
	return ds
}

func (id operationIDs) declarationCommitStates(fork operationIDs) (*declarationIdentities, *declarationIdentities) {
	target := id.mutableState()
	source := fork.mustState()
	if source.sealed {
		panic("semantic: sealed declaration identity transaction")
	}
	return target, source
}

func (id operationIDs) CommitDeclarations(fork operationIDs) {
	target, source := id.declarationCommitStates(fork)
	*target = *source
}

var errInvalidAnalysisLimits = errors.New("cli: invalid analysis limits")

// normalizeAnalysisLimits validates the operation-wide public limit set.
// Diagnostics retain their default; response-file zeros impose no ceiling.
// Negative values reject the operation before analysis begins.
func normalizeAnalysisLimits(input AnalysisLimits) (AnalysisLimits, error) {
	if input.Diagnostics < 0 {
		return AnalysisLimits{}, errInvalidAnalysisLimits
	}
	if input.Diagnostics == 0 {
		input.Diagnostics = DefaultDiagnosticLimit
	}
	if err := validateResponseFileLimits(input.ResponseFiles); err != nil {
		return AnalysisLimits{}, errInvalidAnalysisLimits
	}
	return input, nil
}

// AnalysisLimits bounds invocation analysis work. Diagnostics zero uses its
// package default; each response-file zero imposes no ceiling. Negative
// fields invalidate the invocation.
type AnalysisLimits struct {
	Diagnostics   int
	ResponseFiles ResponseFileLimits
}

// DefaultDiagnosticLimit is the diagnostic bound used when
// AnalysisLimits.Diagnostics is zero. A report is marked truncated only when
// eligible diagnostic work is actually omitted by the bound.
const DefaultDiagnosticLimit = 20

type shortcutState struct {
	defaults []shortcutDefaultContribution
	enabled  bool
}

type branch struct {
	ids       operationIDs
	model     *model
	callbacks declarationCallbacks

	provenance invocationProvenance
	responses  *responseFileSession
	shortcuts  shortcutState

	args          []string
	batchDefaults []selectedFlagDefault
	valueSupplies []valueSupply
	supplies      supplies

	providers providerState
	domains   dynamicDomainState

	dependencyMu     sync.Mutex
	dependencyValues valueAnalysis
	valueFailures    valueFailureMemo
	conversions      *conversionEvaluations
	producers        *producerEvaluations
	grammar          grammarMemo
	work             analysisWorkGate

	pendingDestinationAcceptances []destinationAcceptance
	candidateIDs                  *valueCandidateSequence

	supplyErr error
}

// beginAnalysis establishes the one mutable semantic authority for an invocation.
func (op *invocation) beginAnalysis() {
	if op == nil {
		panic("invocation: nil operation")
	}
	if op.analysis != nil {
		panic("invocation: analysis already started")
	}

	responses := prepareResponseFileSession(op.input.limits.ResponseFiles)
	ids := allocateOperationIDs(op.program.baseline)
	model := newModel(op.program)
	callbacks := cloneDeclarationCallbacks(op.callbacks)
	analysis := &branch{
		ids:          ids,
		candidateIDs: new(valueCandidateSequence),
		conversions:  new(conversionEvaluations),
		producers:    new(producerEvaluations),
		model:        model,
		callbacks:    callbacks,
		responses:    responses,
		args:         append([]string(nil), op.input.args...),
	}
	analysis.supplies = supplies{
		defaults: append([]DefaultProvider(nil), op.input.defaults...),
		facts:    append([]FactProvider(nil), op.input.facts...),
		factDone: make(map[CommandID]struct{}),
	}
	op.analysis = analysis
	op.initializeInputSources()
}

func (b *branch) argsSnapshot() []string {
	if b == nil {
		return nil
	}
	return append([]string(nil), b.args...)
}

func (op *invocation) Args() []string {
	if op == nil {
		return nil
	}
	return op.analysis.argsSnapshot()
}

type analysisWorkGate struct {
	mu sync.Mutex

	active int
	frozen bool
}

func (g *analysisWorkGate) enter() func() {
	if g == nil {
		panic("cli: nil analysis work gate")
	}

	g.mu.Lock()
	if g.frozen {
		g.mu.Unlock()
		panic("cli: semantic work entered frozen analysis snapshot")
	}
	g.active++
	g.mu.Unlock()

	var released bool
	return func() {
		g.mu.Lock()
		defer g.mu.Unlock()

		if released {
			panic("cli: invalid analysis work release")
		}
		if g.active <= 0 {
			panic("cli: invalid analysis work release")
		}

		released = true
		g.active--
	}
}

func (g *analysisWorkGate) freezeForResponse() {
	if g == nil {
		panic("cli: nil analysis work gate")
	}

	g.mu.Lock()
	defer g.mu.Unlock()

	if g.frozen {
		panic("cli: response fork requires quiescent analysis snapshot")
	}
	if g.active != 0 {
		panic("cli: response fork requires quiescent analysis snapshot")
	}

	g.frozen = true
}

func (g *analysisWorkGate) quiescent() bool {
	if g == nil {
		return false
	}

	g.mu.Lock()
	defer g.mu.Unlock()

	return g.active == 0
}

// callbackReturnedCancellation reports whether a materialization callback's
// returned error itself carries cancellation provenance. Ambient context state
// is not causal evidence for classifying an independent callback failure.
func callbackReturnedCancellation(ctx context.Context, err error) bool {
	var cause error
	if ctx != nil {
		cause = context.Cause(ctx)
	}
	const maximumErrorChainNodes = 4096
	for visited := 0; err != nil && visited < maximumErrorChainNodes; visited++ {
		if exactErrorIdentity(err, context.Canceled) || exactErrorIdentity(err, context.DeadlineExceeded) || (cause != nil && exactErrorIdentity(err, cause)) {
			return true
		}
		if _, compound := err.(interface{ Unwrap() []error }); compound {
			return false
		}
		one, ok := err.(interface{ Unwrap() error })
		if !ok || visited+1 == maximumErrorChainNodes {
			return false
		}
		err = one.Unwrap()
	}
	return false
}

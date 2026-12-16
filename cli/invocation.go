package cli

import (
	"context"
	"errors"
	"io"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
)

// errInvalidEnvironmentEntry is the fixed parse failure for a missing '='.
var errInvalidEnvironmentEntry = errors.New("cli: malformed environment entry")

// Env is an explicit environment snapshot for an invocation. Entry order is
// preserved; use EnvFromMap when a deterministic name-sorted projection of a map
// is desired.
type Env []EnvEntry

// EnvEntry is one environment name/value pair supplied to invocation analysis.
type EnvEntry struct {
	Name  string
	Value string
}

// EnvFromEnviron converts name=value entries to Env in input order. It returns an
// error when any entry has no '=' separator.
func EnvFromEnviron(entries []string) (Env, error) {
	environment := make(Env, 0, len(entries))
	for _, entry := range entries {
		name, value, found := strings.Cut(entry, "=")
		if !found {
			return nil, errInvalidEnvironmentEntry
		}
		environment = append(environment, EnvEntry{
			Name:  name,
			Value: value,
		})
	}
	return environment, nil
}

// EnvFromMap converts a map to Env in deterministic lexical name order.
func EnvFromMap(values map[string]string) Env {
	names := make([]string, 0, len(values))
	for name := range values {
		names = append(names, name)
	}
	slices.Sort(names)
	environment := make(Env, 0, len(names))
	for _, name := range names {
		environment = append(environment, EnvEntry{
			Name:  name,
			Value: values[name],
		})
	}
	return environment
}

// RunRequest supplies one explicit in-process execution. Its slices and host
// capabilities belong to that operation; absent optional capabilities remain
// absent rather than being read implicitly from the process. WorkingDirectory,
// environment, streams, signals, notice delivery, locale, and analysis limits
// are therefore caller-owned invocation inputs.
type RunRequest struct {
	Args []string
	Env  Env

	// WorkingDirectory is the invocation-relative working-directory value. An empty
	// value remains empty; Run does not read the process working directory.
	WorkingDirectory string
	ResponseFiles    ResponseFileAccess
	Defaults         []DefaultProvider
	Facts            []FactProvider

	Stdin  io.Reader
	Stdout io.Writer
	Stderr io.Writer

	Signals SignalHost
	Notify  NoticeHandler

	Locale Locale
	Limits AnalysisLimits
}

// InspectionRequest supplies the explicit host and input state used to analyze
// an invocation without executing it. SignalHostCapabilities carries only
// invocation-owned host capability facts; no live signal runtime is started.
type InspectionRequest struct {
	Args []string
	Env  Env

	// WorkingDirectory is the invocation-relative working-directory value. An empty
	// value remains empty; Inspect does not read the process working directory.
	WorkingDirectory string
	ResponseFiles    ResponseFileAccess
	Defaults         []DefaultProvider
	Facts            []FactProvider

	SignalHostCapabilities SignalHostCapabilities

	Locale Locale
	Limits AnalysisLimits
}

func cloneCommandSelection(selection CommandSelection) CommandSelection {
	selection.Path = append([]CommandID(nil), selection.Path...)
	selection.Steps = append([]CommandSelectionStep(nil), selection.Steps...)
	for index := range selection.Steps {
		selection.Steps[index].Commands = append([]CommandID(nil), selection.Steps[index].Commands...)
	}
	return selection
}

var errInvalidInvocationProvider = errors.New("cli: invalid invocation provider")

var errInvalidEnvironment = errors.New("invalid prepared environment input")

// invocationInput is the detached cross-frontend semantic input retained for one invocation.
// Frontend-only process, completion, and inspection capabilities remain with their frontend owners.
type invocationInput struct {
	frontendExport   CommandID // Run-owned exact frontend export identity.
	args             []string
	environment      []EnvEntry
	workingDirectory string
	responseFiles    ResponseFileAccess
	defaults         []DefaultProvider
	facts            []FactProvider
	locale           Locale
	limits           AnalysisLimits
}

func (p typedDefaultProvider[C]) validDefaultProvider() bool { return p.provide != nil }

func (p typedFactProvider[C]) validFactProvider() bool { return p.provide != nil }

func snapshotInvocationInput(input invocationInput) (invocationInput, error) {
	normalized, err := normalizeAnalysisLimits(input.limits)
	if err != nil {
		return invocationInput{}, err
	}
	defaultSnapshot := append([]DefaultProvider(nil), input.defaults...)
	factSnapshot := append([]FactProvider(nil), input.facts...)
	if !validDefaultProviderList(defaultSnapshot) {
		return invocationInput{}, errInvalidInvocationProvider
	}
	if !validFactProviderList(factSnapshot) {
		return invocationInput{}, errInvalidInvocationProvider
	}
	input.args = append([]string(nil), input.args...)
	input.environment = append([]EnvEntry(nil), input.environment...)
	input.defaults = defaultSnapshot
	input.facts = factSnapshot
	input.limits = normalized
	return input, nil
}

func validDefaultProviderList(providers []DefaultProvider) bool {
	for _, provider := range providers {
		if provider == nil {
			return false
		}
		state, ok := provider.(defaultProviderRunner)
		if !ok || !state.validDefaultProvider() {
			return false
		}
	}
	return true
}

func validFactProviderList(providers []FactProvider) bool {
	for _, provider := range providers {
		if provider == nil {
			return false
		}
		state, ok := provider.(factProviderRunner)
		if !ok || !state.validFactProvider() {
			return false
		}
	}
	return true
}

func validEnvironmentEntry(entry EnvEntry) bool {
	if entry.Name == "" || strings.ContainsAny(entry.Name, "=\x00") {
		return false
	}
	return !strings.ContainsRune(entry.Value, '\x00')
}

type invocation struct {
	// factEvaluations is the operation-owned fact-provider evaluation store. It
	// is keyed by the exact command declaration, provider and established fact
	// configuration observation, so equivalent branch views reuse one evaluation
	// while different observations evaluate independently.
	factEvaluations map[factEvaluationKey][]factEvaluation
	supplyMessage   string

	// Operation-owned validated domain snapshots keyed by declaration birth and
	// the exact authorized observation. Branch-local entry identities and
	// publication remain per view.
	domainEvaluations domainEvaluations

	// responseFailureMu protects operation-owned failure wrappers keyed by exact
	// acquisition or lexical admission. The receipt itself never stores a
	// branch-local failure.
	responseFailureMu sync.Mutex
	responseFailures  map[responseFailureEvent]error
	inputOccurrence   atomic.Uint64
	scope             identityScope

	program   program
	callbacks declarationCallbacks
	input     invocationInput

	signalDescription signalDescription
	presentation      *frameworkPresentationState

	publication publicationBarrier
	analysis    *branch
}

// beginInvocation creates the stable operation shell without starting semantic analysis.
func beginInvocation(base program, callbacks declarationCallbacks, identity *applicationIdentity, signalDescription signalDescription, input invocationInput) (*invocation, error) {
	if !base.Valid() {
		panic("invocation: invalid application declarations")
	}
	if identity == nil {
		panic("invocation: invalid application identity")
	}
	for _, entry := range input.environment {
		if !validEnvironmentEntry(entry) {
			return nil, errInvalidEnvironment
		}
	}

	application := base.Application()
	presentation := prepareFrameworkPresentationState(application.frameworkLocalization, application.name)
	operation := &invocation{
		scope: identityScope{
			application: identity,
			operation:   &operationIdentity{},
		},
		program:           base,
		supplyMessage:     "invocation value supply failed",
		callbacks:         callbacks,
		input:             input,
		signalDescription: signalDescription,
		presentation:      presentation,
	}

	return operation, nil
}

func (op *invocation) DiagnosticLimit() int { return op.input.limits.Diagnostics }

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

// publicationBarrier serializes one invocation's prepare/commit composition.
// The model mutex protects derived index state, and per-key slots protect one
// demand; neither protects the declaration-identity fork from a concurrent
// prepare. Host callbacks never run while this barrier is held.
type publicationBarrier struct {
	mu sync.RWMutex
}

type providerCommit struct {
	analysis     *branch
	identities   operationIDs
	publication  providerPublication
	callbacks    declarationCallbacks
	destinations []destinationAcceptance
	outcome      providerNamespaceOutcome
}

type dynamicDomainCommit struct {
	analysis    *branch
	identities  operationIDs
	publication dynamicDomainPublication
	outcome     dynamicDomainOutcome
}

func (op *invocation) prepareProviderPublication(analysis *branch, owner CommandID) (operationIDs, *declarationCandidate, bool) {
	if op == nil {
		return operationIDs{}, nil, false
	}
	if analysis == nil {
		return operationIDs{}, nil, false
	}
	if analysis.model == nil {
		return operationIDs{}, nil, false
	}
	if !owner.present() {
		return operationIDs{}, nil, false
	}
	if analysis != op.analysis {
		return analysis.prepareProvider(owner)
	}
	op.publication.mu.RLock()
	defer op.publication.mu.RUnlock()
	if analysis != op.analysis {
		return operationIDs{}, nil, false
	}
	return analysis.prepareProvider(owner)
}

func (b *branch) prepareProvider(owner CommandID) (operationIDs, *declarationCandidate, bool) {
	identities := b.ids.ForkDeclarations()
	scope, ok := b.model.ProviderPublicationScope(owner)
	if !ok {
		return operationIDs{}, nil, false
	}
	draft := newPublicationCandidate(scope.Records, scope.Grammar, scope.Application, identities)
	return identities, draft, true
}

func (op *invocation) prepareDynamicDomainPublication(analysis *branch, index int) (operationIDs, *declarationCandidate, int, bool) {
	if op == nil {
		return operationIDs{}, nil, 0, false
	}
	if analysis == nil {
		return operationIDs{}, nil, 0, false
	}
	if analysis.model == nil {
		return operationIDs{}, nil, 0, false
	}
	if index < 0 {
		return operationIDs{}, nil, 0, false
	}
	if analysis != op.analysis {
		return analysis.prepareDomain(index)
	}
	op.publication.mu.RLock()
	defer op.publication.mu.RUnlock()
	if analysis != op.analysis {
		return operationIDs{}, nil, 0, false
	}
	return analysis.prepareDomain(index)
}

func (b *branch) prepareDomain(index int) (operationIDs, *declarationCandidate, int, bool) {
	identities := b.ids.ForkDeclarations()
	scope, localIndex, ok := b.model.DynamicDomainPublicationScope(index)
	if !ok {
		return operationIDs{}, nil, 0, false
	}
	draft := newPublicationCandidate(scope.Records, scope.Grammar, scope.Application, identities)
	return identities, draft, localIndex, true
}

// Publication slots are single-writer once claimed. Reject an invalid slot
// before changing the accepted model, identities, or public destinations.
func (s *providerNamespaceSlot) requireRunning() {
	if s == nil {
		panic("cli: nil provider slot")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.phase != providerSlotRunning || s.done == nil {
		panic("cli: provider slot is not running")
	}
}

func (s *dynamicDomainSlot) requireRunning() {
	if s == nil {
		panic("cli: nil dynamic-domain slot")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.phase != dynamicDomainSlotRunning || s.done == nil {
		panic("cli: dynamic-domain slot is not running")
	}
}

func (b *branch) applyProvider(commit providerCommit) {
	if b == nil {
		panic("invocation: invalid provider commit target")
	}
	if b != commit.analysis {
		panic("invocation: invalid provider commit target")
	}
	if b.model == nil {
		panic("invocation: invalid provider commit target")
	}
	// Validate identity scope and callback custody before any accepted write.
	b.ids.declarationCommitStates(commit.identities)
	callbacks := cloneDeclarationCallbacks(b.callbacks)
	callbacks.merge(commit.callbacks)
	for _, destination := range commit.destinations {
		destination.validate()
	}
	b.model.CommitProvider(commit.publication)
	b.ids.CommitDeclarations(commit.identities)
	b.callbacks = callbacks
}

func (b *branch) applyDomain(commit dynamicDomainCommit) {
	if b == nil {
		panic("invocation: invalid dynamic-domain commit target")
	}
	if b != commit.analysis {
		panic("invocation: invalid dynamic-domain commit target")
	}
	if b.model == nil {
		panic("invocation: invalid dynamic-domain commit target")
	}
	b.ids.declarationCommitStates(commit.identities)
	b.model.CommitDynamicDomain(commit.publication)
	b.ids.CommitDeclarations(commit.identities)
}

func (op *invocation) publishProvider(slot *providerNamespaceSlot, commit providerCommit) {
	if op == nil {
		panic("invocation: invalid provider commit")
	}
	if slot == nil {
		panic("invocation: invalid provider commit")
	}
	if commit.analysis == nil {
		panic("invocation: invalid provider commit")
	}
	op.publication.mu.Lock()
	defer op.publication.mu.Unlock()
	if op.analysis != commit.analysis {
		panic("invocation: provider commit parent is no longer current")
	}
	slot.requireRunning()
	commit.analysis.applyProvider(commit)
	for _, destination := range commit.destinations {
		destination.publish()
	}
	slot.settle(commit.outcome, false, nil)
}

func (op *invocation) publishDomain(slot *dynamicDomainSlot, commit dynamicDomainCommit) {
	if op == nil {
		panic("invocation: invalid dynamic-domain commit")
	}
	if slot == nil {
		panic("invocation: invalid dynamic-domain commit")
	}
	if commit.analysis == nil {
		panic("invocation: invalid dynamic-domain commit")
	}
	op.publication.mu.Lock()
	defer op.publication.mu.Unlock()
	if op.analysis != commit.analysis {
		panic("invocation: dynamic-domain commit parent is no longer current")
	}
	slot.requireRunning()
	commit.analysis.applyDomain(commit)
	slot.settle(commit.outcome, false, nil)
}

func (b *branch) publishProvider(slot *providerNamespaceSlot, commit providerCommit) {
	if b == nil {
		panic("invocation: invalid private provider commit")
	}
	if slot == nil {
		panic("invocation: invalid private provider commit")
	}
	slot.requireRunning()
	b.applyProvider(commit)
	b.pendingDestinationAcceptances = append(b.pendingDestinationAcceptances, commit.destinations...)
	slot.settle(commit.outcome, false, nil)
}

func (b *branch) publishDomain(slot *dynamicDomainSlot, commit dynamicDomainCommit) {
	if b == nil {
		panic("invocation: invalid private dynamic-domain commit")
	}
	if slot == nil {
		panic("invocation: invalid private dynamic-domain commit")
	}
	slot.requireRunning()
	b.applyDomain(commit)
	slot.settle(commit.outcome, false, nil)
}

func (op *invocation) finalizePresentation() {
	if op == nil || !op.analysis.model.Valid() {
		return
	}
	requested := op.input.locale
	model := op.analysis.model
	presentation := op.FrameworkPresentation()
	_, finalized := presentation.Locale()
	if finalized {
		return
	}
	application := model.Application()
	locale, err := selectEffectiveLocale(string(requested), "", application.localization.source)
	if err != nil {
		return
	}
	op.FinalizeFrameworkPresentationLocale(locale)
}

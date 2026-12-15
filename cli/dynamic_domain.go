package cli

import (
	"context"
	"maps"
	"math"
	"slices"
	"sync"
)

// dynamicDomainPublicationError owns the failure to accept one fully validated
// value-domain publication after its provider callback settled.
type dynamicDomainPublicationError struct{ cause error }

func (e dynamicDomainPublicationError) Error() string {
	return "invocation: accept dynamic-domain publication: " + e.cause.Error()
}

func (e dynamicDomainPublicationError) Unwrap() error { return e.cause }

type dynamicDomainOutcomeStatus uint8

const (
	dynamicDomainOutcomeUnknown dynamicDomainOutcomeStatus = iota
	dynamicDomainOutcomeReady
	dynamicDomainOutcomeInvalid
	dynamicDomainOutcomeFailed
	dynamicDomainOutcomeBlocked
	dynamicDomainOutcomeCanceled
)

// dynamicDomainCallbackFailure classifies one callback error. An independent
// callback error is its own cause. The operation publishes independent
// caller cancellation once, after collecting materialization outcomes.
func dynamicDomainCallbackFailure(ctx context.Context, err error) (dynamicDomainOutcomeStatus, error) {
	status := dynamicDomainOutcomeFailed
	if callback, ok := err.(dynamicDomainCallbackError); ok { //nolint:errorlint // Exact callback origin.
		err = callback.cause
		if callbackReturnedCancellation(ctx, err) {
			status = dynamicDomainOutcomeCanceled
		}
	} else if exactErrorIdentity(err, errInvalidDynamicValueDomain) {
		status = dynamicDomainOutcomeInvalid
	}
	return status, err
}

type dynamicDomainOutcome struct {
	status dynamicDomainOutcomeStatus
	// The owner of the failed evaluation or publication seals this error.
	err               error
	dependencyFailure error
	entries           []ValueDomainEntryID
	blockedBy         []ValueID
}

// domainObservation identifies the exact authorized configuration observation a
// domain callback was permitted to read: the declared dependency destinations,
// their settled state and their immutable settlement populations.
type domainObservation struct {
	destination ValueID
	present     bool
	state       analysisDestinationState
	population  *settlementPopulation
}

func observeDomainDependencies(requirements []dependencyRequirement, values valueAnalysis) []domainObservation {
	observations := make([]domainObservation, len(requirements))
	for index, requirement := range requirements {
		id := requirement.destination
		observation := domainObservation{
			destination: id,
		}
		if resolution, ok := values.Destinations[id]; ok {
			observation.present = true
			observation.state = resolution.State
			observation.population = resolution.population
		}
		observations[index] = observation
	}
	return observations
}

func sameDomainObservation(a, b []domainObservation) bool {
	if len(a) != len(b) {
		return false
	}
	for index := range a {
		if a[index].destination != b[index].destination || a[index].present != b[index].present {
			return false
		}
		if !a[index].present {
			continue
		}
		if a[index].state != b[index].state || !a[index].population.sameObservation(b[index].population) {
			return false
		}
	}
	return true
}

// domainUseObservation records the effective override population for one
// destination use. A chained dynamic domain that changes a use definition
// changes this identity even when the declared dependency observation is equal.
type domainUseObservation struct {
	destination ValueID
	domains     []*preparedDomain
}

func observeDomainUses(model *model, domain valueDomainRecord) []domainUseObservation {
	declared := domain.uses
	uses := make([]domainUseObservation, 0, len(declared))
	for _, use := range declared {
		domains := model.settlementDomainPublications(use.destination)
		uses = append(uses, domainUseObservation{
			destination: use.destination,
			domains:     domains,
		})
	}
	return uses
}

func sameDomainUses(a, b []domainUseObservation) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].destination != b[i].destination || !slices.EqualFunc(a[i].domains, b[i].domains, (*preparedDomain).sameObservation) {
			return false
		}
	}
	return true
}

// One evaluation owns the authorized read set. Preparation belongs to the
// observing prior-use state, not the callback observation.
type domainEvaluation struct {
	status   dynamicDomainOutcomeStatus
	entries  []domainEntrySemantics
	language valueLanguage
	err      error
}

type domainReceipt struct {
	observation  []domainObservation
	result       func() domainEvaluation
	preparations []*domainPreparation
}

type domainPreparation struct {
	uses   []domainUseObservation
	result func() (map[ValueID]destinationDefinition, error)
}

// prepareDomainEffectiveDefinitions derives every use's effective language from
// one validated domain snapshot. Formatter work therefore happens once per
// observation, not once per candidate view.
// domainEvaluations owns shared originating observations and use-specific
// preparations. Callbacks execute after releasing the receipt map lock.
type domainEvaluations struct {
	mu       sync.Mutex
	receipts map[*domainEvaluationIdentity][]*domainReceipt
}

func (e *domainEvaluations) evaluate(identity *domainEvaluationIdentity, observation []domainObservation, evaluate func() domainEvaluation) *domainReceipt {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.receipts == nil {
		e.receipts = make(map[*domainEvaluationIdentity][]*domainReceipt)
	}
	receipts := e.receipts[identity]
	for _, receipt := range receipts {
		if sameDomainObservation(receipt.observation, observation) {
			return receipt
		}
	}
	result := sync.OnceValue(evaluate)
	receipt := &domainReceipt{
		observation: observation,
		result:      result,
	}
	e.receipts[identity] = append(receipts, receipt)
	return receipt
}

func (e *domainEvaluations) prepare(evaluation *domainReceipt, uses []domainUseObservation, prepare func() (map[ValueID]destinationDefinition, error)) *domainPreparation {
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, receipt := range evaluation.preparations {
		if sameDomainUses(receipt.uses, uses) {
			return receipt
		}
	}
	result := sync.OnceValues(prepare)
	receipt := &domainPreparation{
		uses:   uses,
		result: result,
	}
	evaluation.preparations = append(evaluation.preparations, receipt)
	return receipt
}

func prepareDomainEffectiveDefinitions(model *model, domain valueDomainRecord, language valueLanguage) (map[ValueID]destinationDefinition, bool) {
	uses := domain.uses
	if len(uses) == 0 {
		return nil, true
	}
	definitions := make(map[ValueID]destinationDefinition, len(uses))
	for _, use := range uses {
		record, ok := model.Destination(use.destination)
		if !ok {
			return nil, false
		}
		definition, ok := definitions[use.destination]
		if !ok {
			definition, ok = record.Definition()
			if !ok {
				return nil, false
			}
		}
		effective, ok := materializedValueDomainDefinition(definition, use.kind, language)
		if !ok {
			return nil, false
		}
		definitions[use.destination] = effective
	}
	return definitions, true
}

type dynamicDomainSlotPhase uint8

const (
	dynamicDomainSlotUnstarted dynamicDomainSlotPhase = iota
	dynamicDomainSlotRunning
	dynamicDomainSlotSettled
)

type dynamicDomainSlot struct {
	mu sync.Mutex

	phase      dynamicDomainSlotPhase
	done       chan struct{}
	outcome    dynamicDomainOutcome
	panicked   bool
	panicValue any
}

type dynamicDomainState struct {
	mu sync.Mutex

	slots map[int]*dynamicDomainSlot
}

func (s *dynamicDomainState) slot(index int) *dynamicDomainSlot {
	if s == nil {
		panic("cli: nil dynamic-domain state")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.slots == nil {
		s.slots = make(map[int]*dynamicDomainSlot)
	}
	slot := s.slots[index]
	if slot == nil {
		slot = &dynamicDomainSlot{}
		s.slots[index] = slot
	}
	return slot
}

func (b *branch) materializeDomain(ctx context.Context, op *invocation, grammar grammarResult, index int) dynamicDomainOutcome {
	b.materializeDomains(ctx, op, grammar, []int{index})
	outcome, ok := b.domains.settledOutcome(index)
	if !ok {
		panic("cli: demanded dynamic domain has no settled outcome")
	}
	return outcome
}

// Read a settled slot without creating work or concealing a callback panic.
func (s *dynamicDomainState) settledOutcome(index int) (dynamicDomainOutcome, bool) {
	s.mu.Lock()
	slot := s.slots[index]
	s.mu.Unlock()
	if slot == nil {
		return dynamicDomainOutcome{}, false
	}
	slot.mu.Lock()
	defer slot.mu.Unlock()
	if slot.phase != dynamicDomainSlotSettled {
		return dynamicDomainOutcome{}, false
	}
	if slot.panicked {
		panic(slot.panicValue)
	}
	return slot.outcome.clone(), true
}

func (s *dynamicDomainState) block(index int, blockedBy []ValueID) {
	slot := s.slot(index)
	slot.mu.Lock()
	defer slot.mu.Unlock()
	if slot.phase != dynamicDomainSlotUnstarted {
		return
	}
	clonedBlockedBy := slices.Clone(blockedBy)
	slot.outcome = dynamicDomainOutcome{
		status:    dynamicDomainOutcomeBlocked,
		blockedBy: clonedBlockedBy,
	}
	slot.phase = dynamicDomainSlotSettled
}

func (b *branch) settleDomain(ctx context.Context, op *invocation, grammar grammarResult, index int) dynamicDomainOutcome {
	if op == nil || b == nil {
		panic("cli: invalid dynamic-domain demand")
	}
	release := b.work.enter()
	defer release()

	slot := b.domains.slot(index)

	slot.mu.Lock()
	var leader bool
	switch slot.phase {
	case dynamicDomainSlotUnstarted:
		slot.phase = dynamicDomainSlotRunning
		slot.done = make(chan struct{})
		leader = true
	case dynamicDomainSlotRunning:
	case dynamicDomainSlotSettled:
	default:
		slot.mu.Unlock()
		panic("cli: invalid dynamic-domain slot phase")
	}
	done := slot.done
	slot.mu.Unlock()

	if leader {
		var outcome dynamicDomainOutcome
		var commit *dynamicDomainCommit
		var panicked bool
		var panicValue any
		func() {
			defer func() {
				if recovered := recover(); recovered != nil {
					panicked = true
					panicValue = recovered
				}
			}()
			outcome, commit = b.evaluateDomain(ctx, op, grammar, index)
		}()

		switch {
		case panicked:
			slot.settle(outcome, true, panicValue)
		case commit != nil && b == op.analysis:
			op.publishDomain(slot, *commit)
		case commit != nil:
			b.publishDomain(slot, *commit)
		default:
			slot.settle(outcome, false, nil)
		}
	} else if done != nil {
		<-done
	}

	slot.mu.Lock()
	outcome := slot.outcome.clone()
	panicked := slot.panicked
	panicValue := slot.panicValue
	slot.mu.Unlock()
	if panicked {
		panic(panicValue)
	}
	return outcome
}

func (s *dynamicDomainSlot) settle(outcome dynamicDomainOutcome, panicked bool, panicValue any) {
	if s == nil {
		panic("cli: nil dynamic-domain slot")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.phase != dynamicDomainSlotRunning || s.done == nil {
		panic("cli: dynamic-domain slot is not running")
	}
	s.outcome = outcome.clone()
	s.panicked = panicked
	s.panicValue = panicValue
	s.phase = dynamicDomainSlotSettled
	close(s.done)
}

func (o dynamicDomainOutcome) clone() dynamicDomainOutcome {
	cloned := o
	cloned.entries = append([]ValueDomainEntryID(nil), o.entries...)
	cloned.blockedBy = append([]ValueID(nil), o.blockedBy...)
	return cloned
}

func (b *branch) language(ctx context.Context, op *invocation, demand grammarValueLanguageDemand) dynamicDomainOutcome {
	index, ok := b.model.dynamicDomain(demand.Destination)
	if !ok {
		return dynamicDomainOutcome{}
	}
	return b.materializeDomain(ctx, op, demand.Grammar, index)
}

func (m *model) domainIndexes(destination ValueID) []int {
	if m == nil {
		panic("cli: nil effective model for dynamic-domain demand")
	}

	// Each value domain is demanded once, even when it declares repeated uses
	// of the same destination. Both the base and provider indexes follow
	// published value-domain order.
	indexes := m.ValueDomainIndexesForDestination(destination)
	return slices.Compact(indexes)
}

// materializeTargetDomains demands only the target's domain
// sources. Retain their settled prerequisite outcomes as well as the direct
// outcomes so a blocked target cannot replace an upstream failure's cause.
func (b *branch) materializeTargetDomains(ctx context.Context, op *invocation, grammar grammarResult, destination ValueID) map[int]dynamicDomainOutcome {
	if op == nil || b == nil {
		panic("cli: invalid destination dynamic-domain demand")
	}

	model := b.model
	indexes := model.domainIndexes(destination)
	var outcomes map[int]dynamicDomainOutcome
	for _, index := range indexes {
		domain, ok := model.ValueDomain(index)
		if !ok {
			panic("cli: demanded value domain cannot resolve")
		}
		definition, dynamic := domain.DynamicDefinition()
		if !dynamic {
			continue
		}
		suppliedDestinations := b.suppliedFactDestinations()
		_, predecessors := dependencyDemandClosure(model, grammar, definition.dependencies, suppliedDestinations)
		outcome := b.materializeDomain(ctx, op, grammar, index)
		if outcomes == nil {
			outcomes = make(map[int]dynamicDomainOutcome)
		}
		outcomes[index] = outcome
		// A previously settled target does not authorize new prerequisite
		// demand. Read only the outcomes actually established by the scheduler.
		settled := b.domains.settledOutcomes(predecessors)
		maps.Copy(outcomes, settled)
	}
	return outcomes
}

func (s *dynamicDomainState) settledOutcomes(indexes []int) map[int]dynamicDomainOutcome {
	var outcomes map[int]dynamicDomainOutcome
	for _, index := range indexes {
		if outcome, ok := s.settledOutcome(index); ok {
			if outcomes == nil {
				outcomes = make(map[int]dynamicDomainOutcome, len(indexes))
			}
			outcomes[index] = outcome
		}
	}
	return outcomes
}

func (s *dynamicDomainState) outcomes() map[int]dynamicDomainOutcome {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	slots := make(map[int]*dynamicDomainSlot, len(s.slots))
	maps.Copy(slots, s.slots)
	s.mu.Unlock()

	outcomes := make(map[int]dynamicDomainOutcome, len(slots))
	for index, slot := range slots {
		slot.mu.Lock()
		if slot.phase == dynamicDomainSlotSettled {
			outcomes[index] = slot.outcome.clone()
		}
		slot.mu.Unlock()
	}
	return outcomes
}

func (b *branch) evaluateDomain(ctx context.Context, op *invocation, grammar grammarResult, index int) (dynamicDomainOutcome, *dynamicDomainCommit) {
	result := dynamicDomainOutcome{
		status: dynamicDomainOutcomeBlocked,
	}
	model := b.model
	domain, ok := model.ValueDomain(index)
	if !ok {
		panic("cli: demanded dynamic value domain cannot resolve")
	}
	// Publication failures belong to this branch. A failed frozen evaluation
	// instead retains the exact diagnostic established by its receipt.
	fail := func(status dynamicDomainOutcomeStatus, cause error) (dynamicDomainOutcome, *dynamicDomainCommit) {
		result.status = status
		result.err = op.domainFailure(model, index, status, cause)
		return result, nil
	}
	definition, dynamic := domain.DynamicDefinition()
	if !dynamic {
		result.status = dynamicDomainOutcomeReady
		result.entries = domain.Entries()
		return result, nil
	}
	if err := ctx.Err(); err != nil {
		cause := context.Cause(ctx)
		return fail(dynamicDomainOutcomeCanceled, cause)
	}
	requirements := definition.dependencies
	dependencyAnalysis := b.dependencies(ctx, op, grammar, requirements)
	result.dependencyFailure = dependencyAnalysis.ValueFailure
	requireDependencyScope(op.scope, model)
	if dependencyAnalysis.Values.Unsupported || !dependencyAnalysis.Values.requirementsReady(requirements) {
		result.blockedBy = blockedDependencyIDs(requirements, dependencyAnalysis.Values)
		if len(result.blockedBy) == 0 {
			panic("cli: dynamic-domain dependency analysis is not ready without a blocking dependency")
		}
		return result, nil
	}
	authorized := dependencyRequirementIDs(requirements)
	dependencies := dependencyAnalysis.Values.dependencyView(op.scope, model, authorized)
	configuration, ok := b.configurationForDestinations(definition.owner, authorized, dependencyAnalysis.Values.Destinations)
	if !ok {
		panic("cli: accepted dynamic-domain owner has no analysis configuration")
	}
	callback, callbackOK := b.callbacks.valueDomain(index)
	if !callbackOK {
		panic("cli: accepted dynamic value domain has no callback")
	}
	observation := observeDomainDependencies(requirements, dependencyAnalysis.Values)
	evaluate := func() domainEvaluation {
		state, err := callback(ctx, configuration, dependencies)
		if err != nil {
			status, cause := dynamicDomainCallbackFailure(ctx, err)
			failure := op.domainFailure(model, index, status, cause)
			outcome := domainEvaluation{
				status: status,
				err:    failure,
			}
			return outcome
		}
		if !validValueDomainState(state) || state.dynamic != nil {
			panic("cli: accepted dynamic value-domain callback returned invalid state without an error")
		}
		invalid := func() domainEvaluation {
			failure := op.domainFailure(model, index, dynamicDomainOutcomeInvalid, errInvalidDynamicValueDomain)
			outcome := domainEvaluation{
				status: dynamicDomainOutcomeInvalid,
				err:    failure,
			}
			return outcome
		}
		entries := freezeDomainEntries(state)
		metadata := model.Application()
		if err := validateDomainEntrySemantics(entries, metadata); err != nil {
			return invalid()
		}
		language, ok := eraseAdmittedEffectiveDomainValueLanguage(state, metadata.release)
		if !ok {
			return invalid()
		}
		outcome := domainEvaluation{
			status:   dynamicDomainOutcomeReady,
			entries:  entries,
			language: language,
		}
		return outcome
	}
	evaluation := op.domainEvaluations.evaluate(definition.evaluationIdentity, observation, evaluate)
	observed := evaluation.result()
	if observed.status != dynamicDomainOutcomeReady {
		result.status, result.err = observed.status, observed.err
		return result, nil
	}

	// Equal callback observations can require different prepared definitions.
	uses := observeDomainUses(model, domain)
	prepare := func() (map[ValueID]destinationDefinition, error) {
		effective, ok := prepareDomainEffectiveDefinitions(model, domain, observed.language)
		if !ok {
			failure := op.domainFailure(model, index, dynamicDomainOutcomeInvalid, errInvalidDynamicValueDomain)
			return nil, failure
		}
		return effective, nil
	}
	receipt := op.domainEvaluations.prepare(evaluation, uses, prepare)
	effectiveDefinitions, preparationErr := receipt.result()
	if preparationErr != nil {
		result.status, result.err = dynamicDomainOutcomeInvalid, preparationErr
		return result, nil
	}

	identities, draft, localDomainIndex, scopeOK := op.prepareDynamicDomainPublication(b, index)
	if !scopeOK {
		panic("cli: accepted dynamic value domain cannot begin publication")
	}
	entries, err := draft.stageDomainEntries(observed.entries)
	if err != nil {
		return fail(dynamicDomainOutcomeInvalid, errInvalidDynamicValueDomain)
	}
	domainRef := draft.ValueDomainByIndex(localDomainIndex)
	if index < 0 || uint64(index) >= uint64(math.MaxUint32) {
		panic("cli: accepted dynamic value-domain index is out of range")
	}
	draft.ValueDomainEntries(domainRef, entries, declarationPosition(uint32(index)+1))
	for _, use := range domain.uses {
		record, ok := model.Destination(use.destination)
		if !ok {
			panic("cli: accepted dynamic value-domain destination cannot resolve")
		}
		effective, ok := effectiveDefinitions[use.destination]
		if !ok {
			panic("cli: accepted dynamic value-domain use cannot materialize")
		}
		destination := draft.DestinationByID(record.meta.id)
		draft.DestinationDefinition(destination, effective, record.meta.position)
	}

	if err := ctx.Err(); err != nil {
		cause := context.Cause(ctx)
		return fail(dynamicDomainOutcomeCanceled, cause)
	}
	decision := acceptAcceptanceDecision(acceptanceBoundaryProviderBatch)
	accepted, err := draft.acceptPublication(decision)
	if err != nil {
		failure := dynamicDomainPublicationError{
			cause: err,
		}
		return fail(dynamicDomainOutcomeInvalid, failure)
	}
	declarations := accepted.declarations
	domainEntries := declarations.DomainEntries()
	publication := freezeDynamicDomainPublication(index, receipt, observed, effectiveDefinitions, domainEntries)
	result.status = dynamicDomainOutcomeReady
	result.entries = make([]ValueDomainEntryID, len(entries))
	for entryIndex := range entries {
		result.entries[entryIndex] = entries[entryIndex].id
	}
	outcome := result.clone()
	commit := &dynamicDomainCommit{
		analysis:    b,
		identities:  identities,
		publication: publication,
		outcome:     outcome,
	}
	return result, commit
}

func (m *model) hasDynamicDomain(destination ValueID) bool {
	if m == nil {
		panic("cli: nil effective model for dynamic-domain demand")
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	for _, indexes := range [2][]int{m.base.domainsByDestination[destination], m.domainsByDestination[destination]} {
		for _, index := range indexes {
			domain, ok := m.borrowValueDomainLocked(index)
			if !ok {
				continue
			}
			if _, dynamic := domain.DynamicDefinition(); dynamic {
				return true
			}
		}
	}
	return false
}

func (m *model) dynamicDomain(destination ValueID) (int, bool) {
	if !m.Valid() {
		return -1, false
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	found := -1
	for _, indexes := range [2][]int{m.base.domainsByDestination[destination], m.domainsByDestination[destination]} {
		for _, index := range indexes {
			domain, ok := m.borrowValueDomainLocked(index)
			if !ok {
				continue
			}
			if _, dynamic := domain.DynamicDefinition(); !dynamic {
				continue
			}
			if found >= 0 && found != index {
				return -1, false
			}
			found = index
		}
	}
	return found, found >= 0
}

// prepareValues settles supplies and the domains demanded by value analysis.
// Callers own their operation-specific stopping and publication decisions.
func (op *invocation) prepareValues(ctx context.Context, grammar grammarResult) ([]int, map[int]dynamicDomainOutcome, error) {
	err := op.finalizeSupplies(ctx, grammar.Selection)
	if err != nil {
		return nil, nil, err
	}
	defaults, err := op.analysis.selectedFlagDefaults(op, grammar)
	if err != nil {
		return nil, nil, op.supplyError(DiagnosticDefaultSupplyFailure, err)
	}
	op.analysis.batchDefaults = defaults
	destinations := op.analysis.valueDemand(op, grammar)
	demanded := op.analysis.model.dynamicDomains(destinations, grammar.Selection.Path)
	op.analysis.materializeDomains(ctx, op, grammar, demanded)
	outcomes := op.analysis.domains.outcomes()
	return demanded, outcomes, nil
}

func (b *branch) valueDemand(op *invocation, grammar grammarResult) []ValueID {
	if op == nil || b == nil {
		return nil
	}
	effectiveModel := b.model
	selected := make(map[CommandID]struct{}, len(grammar.Selection.Path))
	for _, command := range grammar.Selection.Path {
		selected[command] = struct{}{}
	}

	neededSet := make(map[ValueID]struct{})
	neededOrder := make([]ValueID, 0, len(grammar.Occurrences)+len(grammar.Arguments.Terms))
	addNeeded := func(destination ValueID) {
		if !destination.present() {
			return
		}
		if _, exists := neededSet[destination]; exists {
			return
		}
		neededSet[destination] = struct{}{}
		neededOrder = append(neededOrder, destination)
	}

	for _, occurrence := range grammar.Occurrences {
		addNeeded(occurrence.Destination)
	}
	for _, allocation := range grammar.Arguments.Terms {
		if len(allocation.Indices) == 0 {
			continue
		}
		term, ok := effectiveModel.ArgumentTerm(allocation.Term)
		if !ok {
			continue
		}
		if destination, ok := term.Destination(); ok {
			addNeeded(destination)
		}
	}
	if form, ok := effectiveModel.ArgumentForm(grammar.Arguments.Form); ok {
		for _, selection := range form.selections {
			addNeeded(selection.destination)
		}
	}
	for _, supply := range b.valueSupplySnapshot() {
		if record, ok := effectiveModel.Destination(supply.Destination); ok && grammarProfileApplies(grammar.SelectedProfiles, record.command, record.meta.profile) {
			if _, active := selected[record.command]; active {
				addNeeded(supply.Destination)
			}
		}
	}
	if b.shortcutDefaultsActive() {
		view, _ := effectiveModel.EffectiveGrammar()
		for _, contribution := range b.shortcutDefaultSnapshot() {
			var destination ValueID
			switch payload := contribution.Default.payload.(type) {
			case shortcutDestinationDefault:
				destination = payload.destination
			case shortcutFlagDefault:
				if match, ok := matchShortcutFlag(b, view, contribution.Target, payload.spelling); ok {
					destination = match.flag.destination
				}
			default:
				continue
			}
			if record, ok := effectiveModel.Destination(destination); ok && grammarProfileApplies(grammar.SelectedProfiles, record.command, record.meta.profile) {
				if _, active := selected[record.command]; active {
					addNeeded(destination)
				}
			}
		}
	}
	if matches, err := b.matchEnvironment(op); err == nil {
		for _, match := range matches {
			addNeeded(match.Destination)
		}
	}
	for _, command := range grammar.Selection.Path {
		for _, destination := range effectiveModel.DestinationsForCommand(command) {
			if len(destination.producers) != 0 {
				addNeeded(destination.meta.id)
			}
		}
	}

	return neededOrder
}

func (m *model) dynamicDomains(destinations []ValueID, path []CommandID) []int {
	selected := make(map[CommandID]struct{}, len(path))
	for _, command := range path {
		selected[command] = struct{}{}
	}

	demanded := make(map[int]struct{})
	var result []int
	for _, destination := range destinations {
		for _, index := range m.ValueDomainIndexesForDestination(destination) {
			if _, exists := demanded[index]; exists {
				continue
			}
			domain, ok := m.ValueDomain(index)
			if !ok {
				continue
			}
			definition, dynamic := domain.DynamicDefinition()
			if !dynamic {
				continue
			}
			if _, ok := selected[definition.owner]; !ok {
				continue
			}
			demanded[index] = struct{}{}
			result = append(result, index)
		}
	}

	// Preserve the previous whole-family scan's global value-domain index order
	// while making ordering work proportional only to the demanded result set.
	slices.Sort(result)
	return result
}

func domainBlockers(results map[int]dynamicDomainOutcome) []ValueID {
	indexes := make([]int, 0, len(results))
	for index := range results {
		indexes = append(indexes, index)
	}
	slices.Sort(indexes)

	var blocked []ValueID
	for _, index := range indexes {
		outcome := results[index]
		if outcome.status != dynamicDomainOutcomeBlocked {
			continue
		}
		for _, destination := range outcome.blockedBy {
			blocked = appendUniqueDestination(blocked, destination)
		}
	}
	return blocked
}

func (s dynamicDomainOutcomeStatus) diagnosticCode() (DiagnosticCode, bool) {
	switch s {
	case dynamicDomainOutcomeInvalid:
		return DiagnosticInvalidValueDomain, true
	case dynamicDomainOutcomeFailed:
		return DiagnosticValueDomainProvisionFailure, true
	case dynamicDomainOutcomeCanceled:
		return DiagnosticValueDomainProvisionCancellation, true
	default:
		return "", false
	}
}

func domainFailures(results map[int]dynamicDomainOutcome) materializationFailures {
	indexes := make([]int, 0, len(results))
	for index := range results {
		indexes = append(indexes, index)
	}
	slices.Sort(indexes)
	var failures materializationFailures
	for _, index := range indexes {
		outcome := results[index]
		failures.direct = appendError(failures.direct, outcome.err)
		failures.prerequisites = appendError(failures.prerequisites, outcome.dependencyFailure)
	}
	return failures
}

// Seal the failure at its actual owner, before a continuation can observe it.
func (op *invocation) domainFailure(model *model, index int, status dynamicDomainOutcomeStatus, cause error) error {
	code, ok := status.diagnosticCode()
	if !ok {
		panic("cli: non-failing dynamic-domain status")
	}
	item := diagnostic{
		Code: string(code),
	}
	if domain, ok := model.ValueDomain(index); ok {
		if definition, dynamic := domain.DynamicDefinition(); dynamic {
			item.Command = definition.owner
		}
	}
	return op.materializationDiagnosticFailure(model, item, cause)
}

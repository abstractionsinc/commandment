package cli

import (
	"cmp"
	"context"
	"errors"
	"slices"
)

var errUnsupportedValueProducerKind = errors.New("invocation: unsupported value producer kind")

const producerResolutionOrderBase uint64 = 1_000_000

type valueSettlementProducer struct {
	producer     valueProducerRecord
	dependencies []dependencyRequirement
	order        int
	suppressed   bool
}

type valueSettlementNode struct {
	record        destinationRecord
	producers     []valueSettlementProducer
	prerequisites []ValueID
}

func prepareValueSettlementNode(record destinationRecord, profiles map[CommandID]GrammarProfileID, suppliedFacts map[ValueID]struct{}) valueSettlementNode {
	node := valueSettlementNode{
		record: record,
	}
	var seen map[ValueID]struct{}
	_, supplied := suppliedFacts[record.meta.id]
	for order, producer := range record.producers {
		if !grammarProfileApplies(profiles, record.command, producer.profile) {
			continue
		}
		dependencies := producer.requirements()
		settlement := valueSettlementProducer{
			producer:     producer,
			dependencies: dependencies,
			order:        order,
			suppressed:   supplied && producer.kind == declaredProducerKindFact,
		}
		node.producers = append(node.producers, settlement)
		if settlement.suppressed {
			continue
		}
		for _, dependency := range dependencies {
			id := dependency.destination
			if seen == nil {
				seen = make(map[ValueID]struct{})
			}
			if _, exists := seen[id]; exists {
				continue
			}
			seen[id] = struct{}{}
			node.prerequisites = append(node.prerequisites, id)
		}
	}
	return node
}

func settleValueDestinations(ctx context.Context, operation *invocation, state *branch, model grammarView, grammar grammarResult, nodes []valueSettlementNode, plans map[ValueID][]valueCandidatePlan, analysis *valueAnalysis) {
	active := activeInputProducerDestinations(state, model, grammar)
	indexes := make(map[ValueID]int, len(nodes))
	for i, node := range nodes {
		indexes[node.record.meta.id] = i
	}
	prerequisites := make([][]int, len(nodes))
	for i, node := range nodes {
		for _, prerequisite := range node.prerequisites {
			index, local := indexes[prerequisite]
			if !local {
				index = -1
			}
			prerequisites[i] = append(prerequisites[i], index)
		}
	}
	ready, blocked := prerequisiteOrder(prerequisites)
	for _, i := range ready {
		node := nodes[i]
		id := node.record.meta.id
		isActive := destinationProducerActive(active, node.record, len(node.producers) != 0)
		population := analysis.population(state.model, node, plans[id], isActive)
		prior := analysis.Destinations[id]
		if !prior.population.sameRecipe(population) {
			analysis.remove(id)
			local := valueAnalysis{
				Destinations: analysis.Destinations,
				Candidates:   analysis.Candidates,
			}
			resolveDestination(ctx, operation, state, node, plans[id], &local)
			resolved := analysis.Destinations[id]
			if resolved.State == destinationStateAbsent && !isActive {
				resolved.State = destinationStateInactive
			}
			population.state = resolved.State
			population.sensitive = resolved.Sensitive
			population.observations = resolved.Producers
			population.retainHistory(resolved, analysis.Candidates)
			resolved.population = population
			resolved.unsupported = local.Unsupported
			analysis.Destinations[id] = resolved
			analysis.Issues = append(analysis.Issues, local.Issues...)
		}
		if analysis.Destinations[id].unsupported {
			analysis.Unsupported = true
		}
	}
	for _, i := range blocked {
		id := nodes[i].record.meta.id
		analysis.remove(id)
		analysis.Unsupported = true
		analysis.Issues = append(analysis.Issues, valueIssue{
			Kind:        valueIssueUnsupported,
			Destination: id,
		})
	}
}

func resolveDestination(ctx context.Context, operation *invocation, state *branch, node valueSettlementNode, plans []valueCandidatePlan, analysis *valueAnalysis) {
	record := node.record
	definition, ok := record.Definition()
	if !ok {
		analysis.Unsupported = true
		analysis.Destinations[record.meta.id] = destinationResolution{
			State: destinationStateInvalid,
		}
		return
	}
	if len(plans) != 0 || len(node.producers) != 0 {
		if destinationHasDeferredDomain(definition) {
			analysis.Destinations[record.meta.id] = destinationResolution{
				State: destinationStateBlocked,
			}
			return
		}
	}
	allPlans := append([]valueCandidatePlan(nil), plans...)
	producerObservations := make([]producerObservation, 0, len(plans)+len(node.producers))
	for index := range allPlans {
		allPlans[index].sensitive = allPlans[index].sensitive || state.originsSensitive(allPlans[index].origins)
		allPlans[index].producerIndex = len(producerObservations)
		observation2 := producerObservation{
			ProducerKind: allPlans[index].producerKind,
			Tier:         allPlans[index].tier,
			Outcome:      producerOutcomeSkipped,
			Sensitive:    allPlans[index].sensitive,
			Origins:      append([]InputOriginID(nil), allPlans[index].origins...),
		}
		producerObservations = append(producerObservations, observation2)
	}
	for _, pp := range node.producers {
		observation, plan, hasPlan := producerValueCandidatePlan(ctx, operation, state, record, pp, analysis)
		producerIndex := len(producerObservations)
		producerObservations = append(producerObservations, observation)
		if hasPlan {
			plan.producerIndex = producerIndex
			allPlans = append(allPlans, plan)
		}
		if observation.Err != nil {
			analysis.Destinations[record.meta.id] = destinationResolution{
				State:     destinationStateFailed,
				Producers: producerObservations,
				Err:       observation.Err,
			}
			issue := valueIssue{
				Kind:        valueIssueProducerFailure,
				Destination: record.meta.id,
				Err:         observation.Err,
				participants: []valueIssueParticipant{{
					producer: producerIndex,
				}},
			}
			analysis.Issues = append(analysis.Issues, issue)
			return
		}
		if len(observation.BlockedBy) != 0 {
			analysis.Destinations[record.meta.id] = destinationResolution{
				State:     destinationStateBlocked,
				Producers: producerObservations,
				BlockedBy: append([]ValueID(nil), observation.BlockedBy...),
			}
			analysis.Issues = append(analysis.Issues, valueIssue{
				Kind:        valueIssueProducerBlocked,
				Destination: record.meta.id,
				participants: []valueIssueParticipant{{
					producer: producerIndex,
				}},
			})
			return
		}
	}
	result := destinationResolution{
		Producers: producerObservations,
	}
	settlement := destinationSettlement{
		branch:     state,
		analysis:   analysis,
		record:     record,
		definition: definition,
		plans:      allPlans,
		result:     result,
	}
	switch definition.Kind() {
	case destinationKindScalar, destinationKindOpaque:
		settlement.scalar()
	case destinationKindSequence:
		settlement.sequence()
	case destinationKindKeyed:
		settlement.keyed()
	case destinationKindDerived, destinationKindOptionalDerived:
		settlement.derived()
	case destinationKindFactRequired, destinationKindFactResolved:
		settlement.fact()
	default:
		analysis.Unsupported = true
		settlement.result.State = destinationStateInvalid
	}
	analysis.Destinations[record.meta.id] = settlement.result
}

// evaluateDeclaredProducer resolves one callback-backed producer with the exact
// prerequisite versions it is permitted to observe.
func (b *branch) evaluateDeclaredProducer(ctx context.Context, operation *invocation, record destinationRecord, settlement valueSettlementProducer, analysis *valueAnalysis, tracker *producerTracker) (valueEvaluation, error) {
	dependencies := settlement.dependencies
	producerOrdinal := settlement.order
	callback, ok := b.callbacks.valueProducer(record.meta.id, producerOrdinal)
	if !ok {
		panic("cli: accepted value producer has no callback")
	}
	definition, valid := record.Definition()
	if !valid {
		panic("cli: accepted producer has no destination definition")
	}
	versions := make([]*settlementPopulation, len(dependencies))
	for i, dependency := range dependencies {
		versions[i] = analysis.Destinations[dependency.destination].population
		if versions[i] == nil {
			panic("cli: ready dependency has no settlement population")
		}
	}
	key, ok := settlement.producer.payload.(*executableProducerDependencies)
	if !ok || key == nil {
		panic("cli: accepted producer has no executable declaration")
	}
	invoke := func() (valueEvaluation, error) {
		authorized := dependencyRequirementIDs(dependencies)
		configuration, valid := b.configurationForDestinations(record.command, authorized, analysis.Destinations)
		if !valid {
			panic("cli: accepted producer configuration unavailable")
		}
		requireDependencyScope(operation.scope, b.model)
		view := valueAnalysis{
			Destinations: analysis.Destinations,
			Candidates:   analysis.Candidates,
		}
		if !view.requirementsReady(dependencies) {
			panic("cli: value producer dependencies are not ready")
		}
		dependencyView := view.dependencyView(operation.scope, b.model, authorized)
		return callback(ctx, configuration, dependencyView)
	}
	result, evaluation, err := b.evaluateProducer(key, versions, definition, invoke)
	tracker.evaluation = evaluation
	return result, err
}

func producerValueCandidatePlan(ctx context.Context, operation *invocation, state *branch, record destinationRecord, settlement valueSettlementProducer, analysis *valueAnalysis) (producerObservation, valueCandidatePlan, bool) {
	settled := analysis.Destinations
	producer := settlement.producer
	dependencies := settlement.dependencies
	order := producerResolutionOrderBase + checkedUint64FromInt(settlement.order)
	observation := producerObservation{
		Kind:    producer.kind,
		Outcome: producerOutcomeSkipped,
	}
	var producerKind ValueProducerKind
	var tier ResolutionTier
	switch producer.kind {
	case declaredProducerKindDefault:
		producerKind, tier = ValueProducerKindStaticDefault, ResolutionTierStaticDefault
	case declaredProducerKindComputedDefault, declaredProducerKindOptionalComputedDefault:
		producerKind, tier = ValueProducerKindComputedDefault, ResolutionTierComputedDefault
	case declaredProducerKindDerived, declaredProducerKindOptionalDerived:
		producerKind = ValueProducerKindDerived
	case declaredProducerKindFact:
		producerKind = ValueProducerKindResolvedFact
	default:
		observation.Err = errUnsupportedValueProducerKind
		return observation, valueCandidatePlan{}, false
	}
	observation.ProducerKind, observation.Tier = producerKind, tier
	sensitive := producer.source.sensitive
	if settlement.suppressed {
		observation.Sensitive = sensitive
		for _, dependency := range dependencies {
			observation.Dependencies = append(observation.Dependencies, dependency.destination)
		}
		return observation, valueCandidatePlan{}, false
	}
	var blockedBy []ValueID
	for _, dependency := range dependencies {
		observation.Dependencies = append(observation.Dependencies, dependency.destination)
		resolution, ok := settled[dependency.destination]
		if ok && resolution.State == destinationStateResolved && resolution.Sensitive {
			sensitive = true
		}
		if !dependencyRequirementReady(dependency, resolution, ok) {
			blockedBy = append(blockedBy, dependency.destination)
		}
	}
	observation.Sensitive = sensitive
	if len(blockedBy) != 0 {
		switch producer.kind {
		case declaredProducerKindDerived,
			declaredProducerKindOptionalDerived,
			declaredProducerKindFact:
			observation.Outcome = producerOutcomeBlocked
			observation.BlockedBy = append([]ValueID(nil), blockedBy...)
			return observation, valueCandidatePlan{}, false
		case declaredProducerKindUnknown,
			declaredProducerKindDefault,
			declaredProducerKindComputedDefault,
			declaredProducerKindOptionalComputedDefault:
		}
	}
	tracker := &producerTracker{}
	evaluate := func() (evaluatedWhole, error) {
		tracker.called = true
		if len(blockedBy) != 0 {
			tracker.blockedBy = append([]ValueID(nil), blockedBy...)
			failure := producerBlockedError{
				destinations: append([]ValueID(nil), blockedBy...),
			}
			return evaluatedWhole{}, failure
		}
		var result valueEvaluation
		var err error
		if producer.kind == declaredProducerKindDefault {
			value, present := producer.Static()
			if !present {
				panic("cli: static value producer has no value")
			}
			result = valuePresent(value)
		} else {
			result, err = state.evaluateDeclaredProducer(ctx, operation, record, settlement, analysis, tracker)
		}
		if err != nil {
			tracker.err = err
			failure := valueProducerError{
				err: err,
			}
			return evaluatedWhole{}, failure
		}
		value, present := result.Value()
		if !present {
			return evaluatedWhole{}, errValueCandidateOmitted
		}
		definition, ok := record.Definition()
		if !ok {
			panic("cli: accepted producer has no destination definition")
		}
		return validateProducerContribution(state.model, record.meta.id, definition, value, tracker)
	}
	if producer.kind == declaredProducerKindDefault {
		observation.Outcome = producerOutcomeContributed
	}
	plan := valueCandidatePlan{
		deferredProducer: producer.kind != declaredProducerKindDefault,
		producerKind:     producerKind,
		tier:             tier,
		order:            order,
		sensitive:        sensitive,
		producerIndex:    -1,
		tracker:          tracker,
		contribution: wholeValueContribution{
			evaluate: evaluate,
		},
	}
	return observation, plan, true
}

// A malformed typed output is a producer failure. A well-formed typed
// output outside an effective domain establishes a candidate which is
// rejected at validation, as required by the finite-domain contract.
func validateProducerContribution(model *model, destination ValueID, definition destinationDefinition, value any, tracker *producerTracker) (evaluatedWhole, error) {
	result, err := evaluateTypedContribution(model, destination, definition, value)
	if err != nil && !exactErrorIdentity(err, errDomainContributionMembership) {
		if tracker != nil {
			tracker.err = err
		}
		failure := valueProducerError{
			err: err,
		}
		return evaluatedWhole{}, failure
	}
	if tracker != nil {
		tracker.present = true
	}
	return result, err
}

// destinationSettlement owns one attempt to settle the current destination's
// candidate population and the observations produced by that attempt.
type destinationSettlement struct {
	branch     *branch
	analysis   *valueAnalysis
	record     destinationRecord
	definition destinationDefinition
	plans      []valueCandidatePlan
	result     destinationResolution
}

func (s *destinationSettlement) resolved(state analysisDestinationState, sensitive bool, err error) {
	s.result.State = state
	s.result.Sensitive = s.record.sensitive || sensitive
	s.result.Err = err
	if blocked, ok := err.(producerBlockedError); ok { //nolint:errorlint // Exact internal result, not a callback cause.
		s.result.State = destinationStateBlocked
		s.result.BlockedBy = append([]ValueID(nil), blocked.destinations...)
	}
}

func (s *destinationSettlement) observe(observation valueCandidateObservation) {
	meta := observation.Meta
	s.analysis.Candidates[meta.ID] = observation
	s.result.Candidates = append(s.result.Candidates, meta.ID)
	if meta.Disposition == ValueCandidateDispositionEffective {
		s.result.Contributors = append(s.result.Contributors, meta.ID)
	}
}

func (s *destinationSettlement) recordFailure(participants []valueIssueParticipant) {
	if s.result.Err == nil {
		return
	}
	kind := resolutionIssueKind(s.result.Err)
	if s.result.State == destinationStateBlocked {
		kind = valueIssueProducerBlocked
	}
	issue := valueIssue{
		Kind:         kind,
		Destination:  s.record.meta.id,
		Err:          s.result.Err,
		participants: participants,
	}
	s.analysis.retainRejectedDomainMatch(issue)
	s.analysis.Issues = append(s.analysis.Issues, issue)
}

func (s *destinationSettlement) finish() {
	s.result.Producers = finalizeProducerOutcomes(s.result.Producers, s.plans)
}

func (s *destinationSettlement) scalar() {
	inputs := make([]scalarValueCandidateInput[evaluatedComponent], 0, len(s.plans))
	for _, plan := range s.plans {
		whole, ok := plan.contribution.(wholeValueContribution)
		if !ok {
			s.analysis.Unsupported = true
			continue
		}
		if whole.evaluate == nil {
			s.analysis.Unsupported = true
			continue
		}
		input := plan.candidateInput()
		evaluate := func() (evaluatedComponent, error) {
			value, err := whole.evaluate()
			return value.scalar, err
		}
		composite := scalarValueCandidateInput[evaluatedComponent]{
			valueCandidateInput: input,
			Evaluate:            evaluate,
		}
		inputs = append(inputs, composite)
	}
	policy := s.definition.resolution
	resolved, candidates := resolveScalar[evaluatedComponent](s.branch, s.record.meta.id, policy.duplicate, policy.rejectMultipleTiers, inputs)
	s.resolved(resolved.State, resolved.Sensitive, resolved.Err)
	for _, candidate := range candidates {
		if candidate.evaluated {
			observeInputProducerFailure(s.result.Producers, candidate.meta.ProducerIndex, candidate.err)
		}
	}
	s.observeScalars(candidates, resolved.Candidates)
	if resolved.State == destinationStateResolved {
		s.result.Value = snapshotMutableValue(resolved.Value.value)
	}
	s.recordFailure(resolved.participants)
	s.finish()
}

func (s *destinationSettlement) sequence() {
	combination := s.definition.resolution.combination
	inputs := make([]sequenceValueCandidateInput[evaluatedComponent], 0, len(s.plans))
	keptPlans := make([]valueCandidatePlan, 0, len(s.plans))
	for _, plan := range s.plans {
		var evaluate func() ([]evaluatedComponent, error)
		var kind sequenceContributionKind
		var textual bool
		switch contribution := plan.contribution.(type) {
		case sequenceValueContribution:
			evaluate = contribution.evaluate
			kind = contribution.kind
			textual = len(contribution.inputs) != 0
		case wholeValueContribution:
			kind = sequenceContributionWhole
			whole := contribution.evaluate
			evaluate = func() ([]evaluatedComponent, error) {
				value, err := whole()
				return value.elements, err
			}
		default:
			s.analysis.Unsupported = true
			continue
		}
		candidate := plan.candidateInput()
		composite := sequenceValueCandidateInput[evaluatedComponent]{
			valueCandidateInput: candidate,
			Kind:                kind,
			Textual:             textual,
			Evaluate:            evaluate,
		}
		inputs = append(inputs, composite)
		keptPlans = append(keptPlans, plan)
	}
	resolved, candidates := resolveSequence[evaluatedComponent](s.branch, s.record.meta.id, combination, inputs)
	s.resolved(resolved.State, resolved.Sensitive, resolved.Err)
	for _, candidate := range candidates {
		if candidate.evaluated {
			observeInputProducerFailure(s.result.Producers, candidate.meta.ProducerIndex, candidate.err)
		}
	}
	s.observeSequence(keptPlans, candidates, resolved.Candidates)
	if resolved.State == destinationStateResolved {
		s.result.Elements = sequenceComponentReferences(resolved.Candidates, s.analysis.Candidates, combination)
		values := make([]any, len(resolved.Value))
		for i, component := range resolved.Value {
			values[i] = component.value
		}
		packed, ok := s.definition.PackSequence(values)
		if !ok {
			s.analysis.Unsupported = true
			s.result.State = destinationStateInvalid
		} else {
			s.result.Value = snapshotMutableValue(packed)
		}
	}
	s.recordFailure(resolved.participants)
	s.finish()
}

// A rejected lifecycle match is established even though conversion produced no
// value. Retain that fact on the exact failed component before storing history.
func (a *valueAnalysis) retainRejectedDomainMatch(issue valueIssue) {
	rejection, ok := issue.Err.(*inputRejectionError) //nolint:errorlint // Exact conversion-owned result.
	if !ok || !rejection.domain.entry.present() {
		return
	}
	for _, participant := range issue.participants {
		if !participant.candidate.valid() {
			continue
		}
		candidate, ok := a.Candidates[participant.candidate]
		if !ok {
			panic("cli: rejected domain match has no candidate")
		}
		component := participant.component
		switch component.role {
		case componentScalar, 0:
			candidate.DomainEntry = rejection.domain.entry
		case componentElement:
			if component.index < 0 || component.index >= len(candidate.Elements) {
				panic("cli: rejected domain match has no component")
			}
			candidate.Elements[component.index].DomainEntry = rejection.domain.entry
		case componentKey:
			if component.index < 0 || component.index >= len(candidate.Entries) {
				panic("cli: rejected domain match has no component")
			}
			candidate.Entries[component.index].Key.DomainEntry = rejection.domain.entry
		case componentValue:
			if component.index < 0 || component.index >= len(candidate.Entries) {
				panic("cli: rejected domain match has no component")
			}
			candidate.Entries[component.index].Value.DomainEntry = rejection.domain.entry
		}
		a.Candidates[participant.candidate] = candidate
	}
}

func keyedBatchFromContribution(contribution keyedEntryContribution) keyedEntryBatch {
	entries := make([]keyedBatchEntryInput, 0, len(contribution.entries))
	for _, entry := range contribution.entries {
		entries = append(entries, keyedBatchEntryInput{
			Key:   entry.key,
			Value: entry.value,
		})
	}
	batch := keyedEntryBatch{
		Entries:      entries,
		FailureInput: contribution.failureInput,
		Err:          contribution.err,
	}
	return batch
}

func (s *destinationSettlement) keyed() {
	duplicate := s.definition.resolution.duplicate
	inputs := make([]keyedBatchInput, 0, len(s.plans))
	keptPlans := make([]valueCandidatePlan, 0, len(s.plans))
	for _, plan := range s.plans {
		candidate := plan.candidateInput()
		input := keyedBatchInput{
			valueCandidateInput: candidate,
		}
		switch contribution := plan.contribution.(type) {
		case keyedEntryContribution:
			input.Payload = keyedBatchFromContribution(contribution)
		case keyedDecompositionContribution:
			planIndex := len(keptPlans)
			evaluate := func() keyedEntryBatch {
				entries := contribution.evaluate()
				keptPlans[planIndex].contribution = entries
				return keyedBatchFromContribution(entries)
			}
			input.Payload = keyedDeferredEntryBatch{
				evaluate: evaluate,
			}
		case keyedReplacementContribution:
			entries := append([]keyedEntryPlan(nil), contribution.entries...)
			evaluate := func() keyedReplacementEvaluation {
				if contribution.err != nil {
					evaluation := keyedReplacementEvaluation{
						err: contribution.err,
					}
					return evaluation
				}
				return evaluateKeyedEntryPlans(entries)
			}
			input.Payload = keyedReplacementBatch{
				FailureInput: contribution.failureInput,
				Whole:        evaluate,
			}
		case wholeValueContribution:
			whole := contribution.evaluate
			evaluate := func() keyedReplacementEvaluation {
				value, err := whole()
				if err != nil {
					evaluation := keyedReplacementEvaluation{
						err: err,
					}
					return evaluation
				}
				entries, err := orderEvaluatedEntries(s.definition, value.entries)
				if err != nil && plan.tracker != nil {
					if !rejectedTypedContribution(err) {
						plan.tracker.err = err
						evaluation := keyedReplacementEvaluation{
							err: valueProducerError{
								err: err,
							},
						}
						return evaluation
					}
				}
				evaluation := keyedReplacementEvaluation{
					entries: entries,
					err:     err,
				}
				return evaluation
			}
			input.Payload = keyedReplacementBatch{
				Whole: evaluate,
			}
		default:
			s.analysis.Unsupported = true
			continue
		}
		inputs = append(inputs, input)
		keptPlans = append(keptPlans, plan)
	}

	resolved := resolveKeyedBatches(s.branch, s.record.meta.id, duplicate, s.definition, inputs)
	s.resolved(resolved.State, resolved.Sensitive, resolved.Err)
	s.observeKeyed(keptPlans, resolved.Candidates)
	s.packKeyed(resolved)
	s.recordFailure(resolved.participants)
	if resolved.FailureProducer != nil {
		s.keyedProducerFailure(keptPlans, *resolved.FailureProducer, resolved.Err)
	}
	s.finish()
}

// A rejection describes conversion, not fulfillment of a producer contract.
// The prefix declaration owns one atomic contribution across matching entries.
func (s *destinationSettlement) keyedProducerFailure(plans []valueCandidatePlan, index int, err error) {
	for _, plan := range plans {
		if plan.producerIndex != index {
			continue
		}
		environment, ok := plan.declaration.(candidateEnvironmentDeclaration)
		if ok {
			record, found := s.branch.model.EnvironmentInput(environment.input)
			if found && record.prefix {
				for _, peer := range plans {
					declaration, match := peer.declaration.(candidateEnvironmentDeclaration)
					if match && declaration.input == environment.input {
						recordInputProducerFailure(s.result.Producers, peer.producerIndex, err)
					}
				}
				return
			}
		}
		if _, rejected := err.(*inputRejectionError); !rejected && !rejectedTypedContribution(err) { //nolint:errorlint // Exact settled disposition.
			recordInputProducerFailure(s.result.Producers, index, err)
		}
		return
	}
}

func (s *destinationSettlement) packKeyed(resolved keyedBatchResolution) {
	if resolved.State != destinationStateResolved {
		return
	}
	for _, ref := range resolved.EntryRefs {
		if ref.CandidateIndex < 0 || ref.CandidateIndex >= len(resolved.Candidates) {
			s.analysis.Unsupported = true
			continue
		}
		candidate := resolved.Candidates[ref.CandidateIndex]
		s.result.Entries = append(s.result.Entries, valueCandidateComponentReference{
			Candidate: candidate.Meta.ID,
			Index:     ref.EntryIndex,
		})
	}
	packed, ok := s.definition.PackKeyed(resolved.Entries)
	if !ok {
		s.analysis.Unsupported = true
		s.result.State = destinationStateInvalid
		return
	}
	s.result.Value = snapshotMutableValue(packed)
}

func orderEvaluatedEntries(definition destinationDefinition, entries []evaluatedEntry) ([]evaluatedEntry, error) {
	values := make([]keyedValueEntry, len(entries))
	for i, entry := range entries {
		values[i] = keyedValueEntry{
			Key:   entry.key.value,
			Value: entry.value.value,
		}
	}
	ordered, _, err := definition.canonicalKeyedEntriesFor(values)
	if err != nil {
		return nil, err
	}
	compare := func(left, right canonicalKeyedEntry) int {
		return cmp.Compare(left.text, right.text)
	}
	slices.SortFunc(ordered, compare)
	result := make([]evaluatedEntry, len(ordered))
	for i, item := range ordered {
		result[i] = entries[item.index]
	}
	return result, nil
}

func evaluateKeyedEntryPlans(entries []keyedEntryPlan) keyedReplacementEvaluation {
	result := make([]evaluatedEntry, 0, len(entries))
	for i, entry := range entries {
		if entry.key == nil || entry.value == nil {
			evaluation := keyedReplacementEvaluation{
				err: errValueLanguageTypeMismatch,
			}
			return evaluation
		}
		key, err := entry.key()
		if err != nil {
			evaluation := keyedReplacementEvaluation{
				entries: result,
				failure: failedValueComponent{
					role:  componentKey,
					index: i,
				},
				err: err,
			}
			return evaluation
		}
		value, err := entry.value()
		if err != nil {
			evaluation := keyedReplacementEvaluation{
				entries: result,
				failure: failedValueComponent{
					role:  componentValue,
					index: i,
				},
				key: key,
				err: err,
			}
			return evaluation
		}
		result = append(result, evaluatedEntry{
			key:   key,
			value: value,
		})
	}
	evaluation := keyedReplacementEvaluation{
		entries: result,
	}
	return evaluation
}

func (s *destinationSettlement) derived() {
	if len(s.plans) == 0 {
		state := destinationStateAbsent
		if s.definition.Kind() == destinationKindDerived {
			state = destinationStateBlocked
		}
		s.result.State = state
		s.finish()
		return
	}
	if len(s.plans) != 1 {
		s.analysis.Unsupported = true
		s.result.State = destinationStateInvalid
		return
	}
	plan := s.plans[0]
	whole, ok := plan.contribution.(wholeValueContribution)
	if !ok || whole.evaluate == nil {
		s.analysis.Unsupported = true
		s.result.State = destinationStateInvalid
		return
	}
	s.exclusive(plan, whole)
	s.finish()
}

func (s *destinationSettlement) fact() {
	var supplied, resolved []valueCandidatePlan
	for _, plan := range s.plans {
		switch plan.producerKind {
		case ValueProducerKindSuppliedFact:
			supplied = append(supplied, plan)
		case ValueProducerKindResolvedFact:
			resolved = append(resolved, plan)
		default:
			s.analysis.Unsupported = true
		}
	}
	if len(supplied) > 1 || (len(supplied) == 0 && len(resolved) > 1) {
		conflicting := supplied
		if len(conflicting) == 0 {
			conflicting = resolved
		}
		ids := make([]valueCandidateRef, len(conflicting))
		participants := make([]valueIssueParticipant, 0, len(conflicting))
		metas := make([]valueCandidateMeta, len(conflicting))
		for i, plan := range conflicting {
			metas[i] = s.exclusiveMeta(plan)
			ids[i] = metas[i].ID
		}
		for i, plan := range conflicting {
			meta := metas[i]
			meta.Disposition = ValueCandidateDispositionConflicting
			for j, id := range ids {
				if i != j {
					meta.ConflictsWith = append(meta.ConflictsWith, id)
				}
			}
			observation := valueCandidateObservation{
				Meta:          meta,
				ProducerIndex: plan.producerIndex,
				Declaration:   plan.declaration,
			}
			s.observe(observation)
			candidateParticipants := candidateFailureParticipants(meta)
			participants = append(participants, candidateParticipants...)
		}

		s.result.State, s.result.Err = destinationStateFailed, errSameTierConflict
		issue := valueIssue{
			Kind:         valueIssueResolutionConflict,
			Destination:  s.record.meta.id,
			Err:          s.result.Err,
			participants: participants,
		}
		s.analysis.Issues = append(s.analysis.Issues, issue)
		s.finish()
		return
	}

	var selected *valueCandidatePlan
	if len(supplied) == 1 {
		selected = &supplied[0]
	} else if len(resolved) == 1 {
		selected = &resolved[0]
	}
	if selected == nil {
		s.result.State = destinationStateAbsent
		if s.definition.Kind() == destinationKindFactRequired {
			s.result.State = destinationStateBlocked
		}
		s.finish()
		return
	}

	whole, ok := selected.contribution.(wholeValueContribution)
	if !ok || whole.evaluate == nil {
		s.analysis.Unsupported = true
		s.result.State = destinationStateInvalid
		return
	}
	s.exclusive(*selected, whole)
	s.finish()
}

func (s *destinationSettlement) exclusive(plan valueCandidatePlan, whole wholeValueContribution) {
	value, err := whole.evaluate()
	if exactErrorIdentity(err, errValueCandidateOmitted) {
		s.result.State = destinationStateAbsent
		if s.definition.Kind() == destinationKindDerived || s.definition.Kind() == destinationKindFactRequired {
			s.result.State = destinationStateBlocked
		}
		return
	}
	if err != nil {
		s.result.State = destinationStateFailed
		s.result.Err = err
		issue := valueIssue{
			Kind:        valueIssueProducerFailure,
			Destination: s.record.meta.id,
			Err:         err,
			participants: []valueIssueParticipant{{
				producer: plan.producerIndex,
			}},
		}
		s.analysis.Issues = append(s.analysis.Issues, issue)
		return
	}
	meta := s.exclusiveMeta(plan)
	meta.Disposition = ValueCandidateDispositionEffective
	observationValue := snapshotMutableValue(value.scalar.value)
	observation := valueCandidateObservation{
		Meta:          meta,
		ProducerIndex: plan.producerIndex,
		Declaration:   plan.declaration,
		Value:         observationValue,
		HasValue:      true,
	}
	s.observe(observation)
	s.result.State = destinationStateResolved
	s.result.Value = snapshotMutableValue(value.scalar.value)
	s.result.Sensitive = s.record.sensitive || plan.sensitive
}

func (s *destinationSettlement) exclusiveMeta(plan valueCandidatePlan) valueCandidateMeta {
	candidateRef := s.branch.allocateValueCandidateRef()
	result := valueCandidateMeta{
		committed:    true,
		ID:           candidateRef,
		Destination:  s.record.meta.id,
		ProducerKind: plan.producerKind,
		Tier:         plan.tier,
		Order:        plan.order,
		Shape:        contributionShapeWhole,
		Sensitive:    plan.sensitive,
		Origins:      append([]InputOriginID(nil), plan.origins...),
		Disposition:  ValueCandidateDispositionUnresolved,
	}

	return result
}

func (s *destinationSettlement) observeScalars(candidates []scalarValueCandidate[evaluatedComponent], metas []valueCandidateMeta) {
	evaluated := make(map[valueCandidateRef]scalarValueCandidate[evaluatedComponent], len(candidates))
	for _, candidate := range candidates {
		evaluated[candidate.meta.ID] = candidate
	}
	for _, meta := range metas {
		planIndex := findPlanIndex(s.plans, meta.ProducerKind, meta.Tier, meta.Order)
		if planIndex < 0 {
			continue
		}
		plan := s.plans[planIndex]
		observation := valueCandidateObservation{
			Meta:          meta,
			ProducerIndex: plan.producerIndex,
			Declaration:   plan.declaration,
			Input:         plan.input,
			HasInput:      plan.hasInput,
			InputSource:   plan.inputSource,
			Provider:      plan.authored.batchProvider,
			BatchSource:   plan.batchSource,
		}
		if candidate, ok := evaluated[meta.ID]; ok && candidate.evaluated {
			observation.Value, observation.HasValue = snapshotMutableValue(candidate.value.value), candidate.err == nil
			observation.DomainEntry = candidate.value.entry
			whole, ok := plan.contribution.(wholeValueContribution)
			if observation.HasValue && ok && whole.tokenRepresentation != nil {
				tokens, available, err := whole.tokenRepresentation()
				if err != nil {
					s.analysis.Unsupported = true
				} else if available {
					observation.TokenRepresentation = tokens
					observation.HasTokenRepresentation = true
				}
			}
		}
		s.observe(observation)
	}
}

func (s *destinationSettlement) observeSequence(plans []valueCandidatePlan, candidates []sequenceValueCandidate[evaluatedComponent], metas []valueCandidateMeta) {
	evaluated := make(map[valueCandidateRef]sequenceValueCandidate[evaluatedComponent], len(candidates))
	for _, candidate := range candidates {
		evaluated[candidate.meta.ID] = candidate
	}
	for _, meta := range metas {
		index := findPlanIndex(plans, meta.ProducerKind, meta.Tier, meta.Order)
		if index < 0 {
			continue
		}
		plan := plans[index]
		observation := valueCandidateObservation{
			Meta:          meta,
			ProducerIndex: plan.producerIndex,
			Declaration:   plan.declaration,
			Input:         plan.input,
			HasInput:      plan.hasInput,
			InputSource:   plan.inputSource,
			Provider:      plan.authored.batchProvider,
			BatchSource:   plan.batchSource,
		}
		var inputs []valueCandidateComponentInput
		if sequence, ok := plan.contribution.(sequenceValueContribution); ok {
			inputs = sequence.inputs
		}
		for _, input := range inputs {
			observation2 := valueCandidateComponentObservation{
				Input:     input.text,
				HasInput:  input.present,
				Origins:   append([]InputOriginID(nil), input.origins...),
				Sensitive: plan.sensitive,
			}
			observation.Elements = append(observation.Elements, observation2)
		}
		if candidate, ok := evaluated[meta.ID]; ok && candidate.evaluated && (candidate.err == nil || candidate.textual) {
			for elementIndex, value := range candidate.value {
				if elementIndex >= len(observation.Elements) {
					observation.Elements = append(observation.Elements, valueCandidateComponentObservation{
						Sensitive: plan.sensitive,
					})
				}
				observation.Elements[elementIndex].Value = snapshotMutableValue(value.value)
				observation.Elements[elementIndex].DomainEntry = value.entry
				observation.Elements[elementIndex].HasValue = true
			}
		}
		s.observe(observation)
	}
}

func (s *destinationSettlement) observeKeyed(plans []valueCandidatePlan, candidates []keyedBatchValueCandidateResult) {
	ordered := slices.Clone(candidates)
	compare := func(left, right keyedBatchValueCandidateResult) int {
		if left.Meta.Tier != right.Meta.Tier {
			return cmp.Compare(left.Meta.Tier, right.Meta.Tier)
		}
		return cmp.Compare(left.Meta.Order, right.Meta.Order)
	}
	slices.SortStableFunc(ordered, compare)
	for _, candidate := range ordered {
		if !candidate.Meta.committed {
			continue
		}
		if candidate.BatchIndex < 0 || candidate.BatchIndex >= len(plans) {
			continue
		}
		plan := plans[candidate.BatchIndex]
		input := plan.input
		hasInput := plan.hasInput
		if candidate.Input.present {
			input = candidate.Input.text
			hasInput = true
		}
		observation := valueCandidateObservation{
			Meta:          candidate.Meta,
			ProducerIndex: plan.producerIndex,
			Declaration:   plan.declaration,
			Input:         input,
			HasInput:      hasInput,
			InputSource:   plan.inputSource,
			Provider:      plan.authored.batchProvider,
			BatchSource:   plan.batchSource,
		}
		var entries []keyedEntryPlan
		switch keyed := plan.contribution.(type) {
		case keyedEntryContribution:
			entries = keyed.entries
		case keyedReplacementContribution:
			entries = keyed.entries
		}
		observation.Entries = keyedCandidateEntryObservations(plan, candidate, entries)
		s.observe(observation)
	}
}

func keyedCandidateEntryObservations(plan valueCandidatePlan, candidate keyedBatchValueCandidateResult, entries []keyedEntryPlan) []valueCandidateEntryObservation {
	if candidate.EntryIndex >= 0 {
		entry := valueCandidateEntryObservation{}
		if candidate.EntryIndex < len(entries) {
			raw := entries[candidate.EntryIndex]
			entry.Key = componentObservation(raw.keyInput, candidate.Key, candidate.HasKey, plan.sensitive)
			entry.Value = componentObservation(raw.valueInput, candidate.Value, candidate.HasValue, plan.sensitive)
		} else {
			entry.Key = componentObservation(valueCandidateComponentInput{}, candidate.Key, candidate.HasKey, plan.sensitive)
			entry.Value = componentObservation(valueCandidateComponentInput{}, candidate.Value, candidate.HasValue, plan.sensitive)
		}
		return []valueCandidateEntryObservation{entry}
	}
	count := max(len(entries), len(candidate.Entries))
	result := make([]valueCandidateEntryObservation, 0, count)
	for entryIndex := range count {
		var keyInput, valueInput valueCandidateComponentInput
		if entryIndex < len(entries) {
			keyInput = entries[entryIndex].keyInput
			valueInput = entries[entryIndex].valueInput
		}
		var typed evaluatedEntry
		complete := entryIndex < len(candidate.Entries)
		hasKey := complete
		if complete {
			typed = candidate.Entries[entryIndex]
		} else if candidate.HasKey && entryIndex == len(candidate.Entries) {
			typed.key = candidate.Key
			hasKey = true
		}
		keyObservation := componentObservation(keyInput, typed.key, hasKey, plan.sensitive)
		valueObservation := componentObservation(valueInput, typed.value, complete, plan.sensitive)
		entryObservation := valueCandidateEntryObservation{
			Key:   keyObservation,
			Value: valueObservation,
		}
		result = append(result, entryObservation)
	}
	return result
}

func componentObservation(input valueCandidateComponentInput, value evaluatedComponent, present, sensitive bool) valueCandidateComponentObservation {
	observationValue := snapshotMutableValue(value.value)
	result := valueCandidateComponentObservation{
		Input:       input.text,
		HasInput:    input.present,
		Value:       observationValue,
		DomainEntry: value.entry,
		HasValue:    present,
		Origins:     append([]InputOriginID(nil), input.origins...),
		Sensitive:   sensitive,
	}

	return result
}

func sequenceComponentReferences(metas []valueCandidateMeta, candidates map[valueCandidateRef]valueCandidateObservation, order ResolutionTierOrder) []valueCandidateComponentReference {
	var groups [][]valueCandidateMeta
	for _, meta := range metas {
		if meta.Disposition != ValueCandidateDispositionEffective {
			continue
		}
		if len(groups) == 0 || groups[len(groups)-1][0].Tier != meta.Tier {
			groups = append(groups, []valueCandidateMeta{meta})
		} else {
			groups[len(groups)-1] = append(groups[len(groups)-1], meta)
		}
	}
	if order == ResolutionTierLowerFirst {
		for i, j := 0, len(groups)-1; i < j; i, j = i+1, j-1 {
			groups[i], groups[j] = groups[j], groups[i]
		}
	}
	var result []valueCandidateComponentReference
	for _, group := range groups {
		for _, meta := range group {
			observation := candidates[meta.ID]
			for index := range observation.Elements {
				result = append(result, valueCandidateComponentReference{
					Candidate: meta.ID,
					Index:     index,
				})
			}
		}
	}
	return result
}

func observeInputProducerFailure(producers []producerObservation, index int, err error) {
	switch err.(type) { //nolint:errorlint // Exact owner of classification.
	case inputParserFailureError, valueProducerError:
		recordInputProducerFailure(producers, index, err)
	}
}

func recordInputProducerFailure(producers []producerObservation, index int, err error) {
	if index >= 0 && index < len(producers) {
		producers[index].Outcome = producerOutcomeFailed
		producers[index].Err = err
	}
}

func finalizeProducerOutcomes(producers []producerObservation, plans []valueCandidatePlan) []producerObservation {
	result := append([]producerObservation(nil), producers...)
	for _, plan := range plans {
		if plan.producerIndex < 0 || plan.producerIndex >= len(result) {
			continue
		}
		producer := &result[plan.producerIndex]
		if plan.tracker != nil {
			producer.evaluation = plan.tracker.evaluation
		}
		if producer.Outcome == producerOutcomeFailed {
			continue
		}
		if plan.tracker == nil {
			if producer.Outcome != producerOutcomeFailed {
				producer.Outcome = producerOutcomeContributed
			}
			continue
		}
		if producer.Kind == declaredProducerKindDefault {
			producer.Outcome = producerOutcomeContributed
			continue
		}
		if !plan.tracker.called {
			producer.Outcome = producerOutcomeSkipped
			continue
		}
		if len(plan.tracker.blockedBy) != 0 {
			producer.Outcome = producerOutcomeBlocked
			producer.BlockedBy = append([]ValueID(nil), plan.tracker.blockedBy...)
			continue
		}
		if plan.tracker.err != nil {
			producer.Outcome = producerOutcomeFailed
			producer.Err = plan.tracker.err
			continue
		}
		if !plan.tracker.present {
			producer.Outcome = producerOutcomeOmitted
			continue
		}
		producer.Outcome = producerOutcomeContributed
	}
	return result
}

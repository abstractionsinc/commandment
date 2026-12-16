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

// valueIssueKind identifies one operation-local failure discovered after
// structural ownership is fixed. These failures never cause grammar
// backtracking or alternate token ownership.
type valueIssueKind uint8

const (
	valueIssueNone valueIssueKind = iota
	valueIssueInvalidInput
	valueIssueResolutionConflict
	valueIssueProducerFailure
	valueIssueProducerBlocked
	valueIssueUnsupported
)

type valueIssueParticipant struct {
	candidate valueCandidateRef
	producer  int
	component failedValueComponent
}

type valueIssue struct {
	participants []valueIssueParticipant
	Kind         valueIssueKind
	Destination  ValueID
	Origins      []InputOriginID
	Err          error
}

// The private sequence identifies candidate allocations for the entire operation.
// Its ordinals are never published or reused after rejected work.
type valueCandidateSequence struct{ next int }

// valueCandidateRef identifies one allocation independently of branch revision.
type valueCandidateRef struct {
	owner *valueCandidateSequence
	index int
}

func (r valueCandidateRef) valid() bool {
	return r.owner != nil && r.index >= 0
}

func (b *branch) allocateValueCandidateRef() valueCandidateRef {
	if b == nil || b.candidateIDs == nil {
		panic("invocation: nil analysis state")
	}
	ref := valueCandidateRef{
		owner: b.candidateIDs,
		index: b.candidateIDs.next,
	}
	b.candidateIDs.next++
	if b.candidateIDs.next < 0 {
		panic("invocation: value candidate reference exhausted")
	}
	return ref
}

// Only a flag and its optional spelling can identify the same declaration.
// Other producer declaration identities are mutually exclusive.
type valueCandidateDeclaration interface{ valueCandidateDeclaration() }

type candidateFlagDeclaration struct {
	flag     FlagID
	spelling FlagSpellingID
}

type candidateArgumentDeclaration struct{ term ArgumentTermID }

type candidateEnvironmentDeclaration struct{ input EnvironmentInputID }

func (candidateFlagDeclaration) valueCandidateDeclaration()        {}
func (candidateArgumentDeclaration) valueCandidateDeclaration()    {}
func (candidateEnvironmentDeclaration) valueCandidateDeclaration() {}

type valueCandidateComponentObservation struct {
	DomainEntry ValueDomainEntryID
	Input       string
	HasInput    bool
	Value       any
	HasValue    bool
	Origins     []InputOriginID
	Sensitive   bool
}

type valueCandidateEntryObservation struct {
	Key   valueCandidateComponentObservation
	Value valueCandidateComponentObservation
}

type valueCandidateObservation struct {
	Provider      CommandProviderID
	BatchSource   semanticProducerSource
	DomainEntry   ValueDomainEntryID
	Meta          valueCandidateMeta
	ProducerIndex int
	Declaration   valueCandidateDeclaration

	Input                  string
	HasInput               bool
	Value                  any
	HasValue               bool
	Key                    any
	HasKey                 bool
	Elements               []valueCandidateComponentObservation
	Entries                []valueCandidateEntryObservation
	InputSource            InputSourceID
	TokenRepresentation    []string
	HasTokenRepresentation bool
}

type producerOutcome uint8

const (
	producerOutcomeUnknown producerOutcome = iota
	producerOutcomeInactive
	producerOutcomeSkipped
	producerOutcomeOmitted
	producerOutcomeContributed
	producerOutcomeFailed
	producerOutcomeBlocked
)

type producerTracker struct {
	evaluation *producerReceipt
	called     bool
	present    bool
	err        error
	blockedBy  []ValueID
}

// valueProducerError marks an error returned by an authored value callback.
// The underlying cause remains available through errors.Is/errors.As while
// resolution can distinguish callback failure from text conversion failure.
type valueProducerError struct{ err error }

func (e valueProducerError) Error() string { return e.err.Error() }

func (e valueProducerError) Unwrap() error { return e.err }

type producerBlockedError struct {
	destinations []ValueID
}

func (e producerBlockedError) Error() string {
	return "value producer blocked by unresolved dependency"
}

type producerObservation struct {
	evaluation   *producerReceipt
	Kind         declaredProducerKind
	ProducerKind ValueProducerKind
	Tier         ResolutionTier
	Outcome      producerOutcome
	Sensitive    bool
	Dependencies []ValueID
	BlockedBy    []ValueID
	Origins      []InputOriginID
	Err          error
}

type valueCandidateComponentReference struct {
	Candidate valueCandidateRef
	Index     int
}

type destinationResolution struct {
	population  *settlementPopulation
	unsupported bool

	State     analysisDestinationState
	Value     any
	Sensitive bool

	Candidates   []valueCandidateRef
	Contributors []valueCandidateRef
	Elements     []valueCandidateComponentReference
	Entries      []valueCandidateComponentReference
	Producers    []producerObservation
	BlockedBy    []ValueID
	Err          error
}

type valueAnalysis struct {
	Destinations map[ValueID]destinationResolution
	Candidates   map[valueCandidateRef]valueCandidateObservation
	Issues       []valueIssue
	Unsupported  bool
}

func (b *branch) resolveValues(ctx context.Context, operation *invocation, grammar grammarResult) valueAnalysis {
	if operation == nil || b == nil {
		panic("invocation: nil operation analysis")
	}
	release := b.work.enter()
	defer release()

	analysis := b.dependencySnapshot()
	analysis.Unsupported = false
	if len(grammar.Issues) != 0 {
		return analysis
	}
	view := b.model
	model, ok := view.EffectiveGrammar()
	if !ok {
		analysis.Unsupported = true
		return analysis
	}

	selected := make(map[CommandID]struct{}, len(grammar.Selection.Path))
	for _, command := range grammar.Selection.Path {
		selected[command] = struct{}{}
	}

	initialRecords := view.destinationsForCommandsOrdered(grammar.Selection.Path)
	active := make(map[ValueID]struct{})
	for _, record := range initialRecords {
		if grammarProfileApplies(grammar.SelectedProfiles, record.command, record.meta.profile) {
			active[record.meta.id] = struct{}{}
		}
	}
	analysis = cloneValueAnalysisDestinations(analysis, active)
	builder := valuePlanBuilder{
		state:    b,
		profiles: grammar.SelectedProfiles,
		selected: selected,
		plans:    make(map[ValueID][]valueCandidatePlan),
		analysis: &analysis,
	}
	builder.addGrammar(ctx, model, grammar)
	builder.addEnvironment(operation)
	builder.addSupplies(ctx)
	builder.addBatchFlagDefaults(ctx, b.batchDefaults)
	builder.addShortcutDefaults(ctx, model)

	effectiveRecords := view.destinationsForCommandsOrdered(grammar.Selection.Path)
	nodes := make([]valueSettlementNode, 0, len(effectiveRecords))
	suppliedFacts := b.suppliedFactDestinations()
	for _, record := range effectiveRecords {
		if !grammarProfileApplies(grammar.SelectedProfiles, record.command, record.meta.profile) {
			continue
		}
		node := prepareValueSettlementNode(record, grammar.SelectedProfiles, suppliedFacts)
		nodes = append(nodes, node)
	}
	settleValueDestinations(ctx, operation, b, model, grammar, nodes, builder.plans, &analysis)
	return analysis
}

func (b *branch) dependencySnapshot() valueAnalysis {
	b.dependencyMu.Lock()
	defer b.dependencyMu.Unlock()
	return cloneValueAnalysis(b.dependencyValues)
}

func (b *branch) replaceDependencyValues(analysis valueAnalysis) {
	b.dependencyMu.Lock()
	defer b.dependencyMu.Unlock()
	b.dependencyValues = cloneValueAnalysis(analysis)
}

func cloneValueAnalysis(analysis valueAnalysis) valueAnalysis {
	cloned := valueAnalysis{
		Destinations: make(map[ValueID]destinationResolution, len(analysis.Destinations)),
		Candidates:   make(map[valueCandidateRef]valueCandidateObservation, len(analysis.Candidates)),
		Issues:       append([]valueIssue(nil), analysis.Issues...),
		Unsupported:  analysis.Unsupported,
	}
	for id, resolution := range analysis.Destinations {
		cloned.Destinations[id] = cloneDestinationResolution(resolution)
	}
	for id, candidate := range analysis.Candidates {
		cloned.Candidates[id] = cloneValueCandidateObservation(candidate)
	}
	for index := range cloned.Issues {
		cloned.Issues[index].participants = slices.Clone(analysis.Issues[index].participants)
		cloned.Issues[index].Origins = append([]InputOriginID(nil), analysis.Issues[index].Origins...)
	}
	return cloned
}

func ensureValueAnalysisMaps(analysis *valueAnalysis) {
	if analysis.Destinations == nil {
		analysis.Destinations = make(map[ValueID]destinationResolution)
	}
	if analysis.Candidates == nil {
		analysis.Candidates = make(map[valueCandidateRef]valueCandidateObservation)
	}
}

func cloneValueAnalysisDestinations(analysis valueAnalysis, destinations map[ValueID]struct{}) valueAnalysis {
	cloned := valueAnalysis{
		Destinations: make(map[ValueID]destinationResolution, len(destinations)),
		Candidates:   make(map[valueCandidateRef]valueCandidateObservation),
		Unsupported:  analysis.Unsupported,
	}
	candidateIDs := make(map[valueCandidateRef]struct{})
	for id := range destinations {
		resolution, ok := analysis.Destinations[id]
		if !ok {
			continue
		}
		copyResolution := cloneDestinationResolution(resolution)
		cloned.Destinations[id] = copyResolution
		for _, candidate := range resolution.Candidates {
			candidateIDs[candidate] = struct{}{}
		}
		for _, candidate := range resolution.Contributors {
			candidateIDs[candidate] = struct{}{}
		}
		for _, element := range resolution.Elements {
			candidateIDs[element.Candidate] = struct{}{}
		}
		for _, entry := range resolution.Entries {
			candidateIDs[entry.Candidate] = struct{}{}
		}
	}
	for id := range candidateIDs {
		if candidate, ok := analysis.Candidates[id]; ok {
			cloned.Candidates[id] = cloneValueCandidateObservation(candidate)
		}
	}
	for _, issue := range analysis.Issues {
		if _, ok := destinations[issue.Destination]; !ok {
			continue
		}
		copyIssue := issue
		copyIssue.participants = slices.Clone(issue.participants)
		copyIssue.Origins = append([]InputOriginID(nil), issue.Origins...)
		cloned.Issues = append(cloned.Issues, copyIssue)
	}
	return cloned
}

func cloneDestinationResolution(resolution destinationResolution) destinationResolution {
	copyResolution := resolution
	copyResolution.Value = snapshotMutableValue(resolution.Value)
	copyResolution.Candidates = append([]valueCandidateRef(nil), resolution.Candidates...)
	copyResolution.Contributors = append([]valueCandidateRef(nil), resolution.Contributors...)
	copyResolution.Elements = append([]valueCandidateComponentReference(nil), resolution.Elements...)
	copyResolution.Entries = append([]valueCandidateComponentReference(nil), resolution.Entries...)
	copyResolution.Producers = append([]producerObservation(nil), resolution.Producers...)
	for index := range copyResolution.Producers {
		copyResolution.Producers[index].Dependencies = append([]ValueID(nil), resolution.Producers[index].Dependencies...)
		copyResolution.Producers[index].BlockedBy = append([]ValueID(nil), resolution.Producers[index].BlockedBy...)
		copyResolution.Producers[index].Origins = append([]InputOriginID(nil), resolution.Producers[index].Origins...)
	}
	copyResolution.BlockedBy = append([]ValueID(nil), resolution.BlockedBy...)
	return copyResolution
}

func cloneValueCandidateObservation(candidate valueCandidateObservation) valueCandidateObservation {
	copyCandidate := candidate
	copyCandidate.Meta = candidate.Meta.clone()
	copyCandidate.Value = snapshotMutableValue(candidate.Value)
	copyCandidate.Key = snapshotMutableValue(candidate.Key)
	copyCandidate.TokenRepresentation = append([]string(nil), candidate.TokenRepresentation...)
	copyCandidate.Elements = append([]valueCandidateComponentObservation(nil), candidate.Elements...)
	for index := range copyCandidate.Elements {
		copyCandidate.Elements[index].Value = snapshotMutableValue(candidate.Elements[index].Value)
		copyCandidate.Elements[index].Origins = append([]InputOriginID(nil), candidate.Elements[index].Origins...)
	}
	copyCandidate.Entries = append([]valueCandidateEntryObservation(nil), candidate.Entries...)
	for index := range copyCandidate.Entries {
		copyCandidate.Entries[index].Key.Value = snapshotMutableValue(candidate.Entries[index].Key.Value)
		copyCandidate.Entries[index].Key.Origins = append([]InputOriginID(nil), candidate.Entries[index].Key.Origins...)
		copyCandidate.Entries[index].Value.Value = snapshotMutableValue(candidate.Entries[index].Value.Value)
		copyCandidate.Entries[index].Value.Origins = append([]InputOriginID(nil), candidate.Entries[index].Value.Origins...)
	}
	return copyCandidate
}

func valueAnalysisIncomplete(analysis valueAnalysis) bool {
	if analysis.Unsupported {
		return true
	}
	for _, issue := range analysis.Issues {
		if issue.Kind == valueIssueUnsupported || issue.Kind == valueIssueProducerBlocked {
			return true
		}
	}
	return false
}

// A resolution can be reused only for the same ordered admitted contribution
// population, applicable producers, and settled prerequisite versions. The
// immutable population is shared across detached dependency snapshots.
type settlementPopulation struct {
	active        bool
	inputs        []settlementInputIdentity
	producers     []int
	prerequisites []*settlementPopulation
	domains       []*preparedDomain
	state         analysisDestinationState
	sensitive     bool
	observations  []producerObservation
	history       []settlementCandidateFact
	contributors  []int
}

// The recipe identifies retained typed evaluations. History records the actual
// candidate decisions without retaining branch-local candidate references or
// formatting application values again merely to compare observations.
type settlementCandidateFact struct {
	domainEntry   ValueDomainEntryID
	producer      int
	shape         contributionShape
	disposition   ValueCandidateDisposition
	suppression   ValueCandidateSuppression
	sensitive     bool
	hasValue      bool
	hasKey        bool
	hasInput      bool
	input         string
	source        InputSourceID
	origins       []InputOriginID
	suppressedBy  []int
	conflictsWith []int
	tokens        []string
	hasTokens     bool
	elements      []settlementComponentFact
	entries       []settlementEntryFact
}

type settlementComponentFact struct {
	domainEntry ValueDomainEntryID
	input       string
	hasInput    bool
	hasValue    bool
	sensitive   bool
	origins     []InputOriginID
}

type settlementEntryFact struct {
	key   settlementComponentFact
	value settlementComponentFact
}

func componentFact(component valueCandidateComponentObservation) settlementComponentFact {
	origins := slices.Clone(component.Origins)
	fact := settlementComponentFact{
		domainEntry: component.DomainEntry,
		input:       component.Input,
		hasInput:    component.HasInput,
		hasValue:    component.HasValue,
		sensitive:   component.Sensitive,
		origins:     origins,
	}
	return fact
}

func (a settlementComponentFact) equal(b settlementComponentFact) bool {
	if a.domainEntry != b.domainEntry || a.input != b.input || a.hasInput != b.hasInput || a.hasValue != b.hasValue || a.sensitive != b.sensitive {
		return false
	}
	return slices.Equal(a.origins, b.origins)
}

func (a settlementEntryFact) equal(b settlementEntryFact) bool {
	return a.key.equal(b.key) && a.value.equal(b.value)
}

func (a settlementCandidateFact) equal(b settlementCandidateFact) bool {
	if a.domainEntry != b.domainEntry || a.producer != b.producer || a.shape != b.shape || a.disposition != b.disposition || a.suppression != b.suppression {
		return false
	}
	if a.sensitive != b.sensitive || a.hasValue != b.hasValue || a.hasKey != b.hasKey || a.hasInput != b.hasInput || a.hasTokens != b.hasTokens {
		return false
	}
	if a.input != b.input || a.source != b.source {
		return false
	}
	if !slices.Equal(a.origins, b.origins) {
		return false
	}
	if !slices.Equal(a.suppressedBy, b.suppressedBy) {
		return false
	}
	if !slices.Equal(a.conflictsWith, b.conflictsWith) {
		return false
	}
	if !slices.Equal(a.tokens, b.tokens) {
		return false
	}
	if !slices.EqualFunc(a.elements, b.elements, settlementComponentFact.equal) {
		return false
	}
	return slices.EqualFunc(a.entries, b.entries, settlementEntryFact.equal)
}

func (p *settlementPopulation) retainHistory(resolved destinationResolution, candidates map[valueCandidateRef]valueCandidateObservation) {
	indices := make(map[valueCandidateRef]int, len(resolved.Candidates))
	for i, ref := range resolved.Candidates {
		indices[ref] = i
	}
	for _, ref := range resolved.Candidates {
		c := candidates[ref]
		factOrigins := slices.Clone(c.Meta.Origins)
		factSuppressedBy := snapshotIndices(c.Meta.SuppressedBy, indices)
		factConflictsWith := snapshotIndices(c.Meta.ConflictsWith, indices)
		factTokens := slices.Clone(c.TokenRepresentation)
		fact := settlementCandidateFact{
			domainEntry:   c.DomainEntry,
			producer:      c.ProducerIndex,
			shape:         c.Meta.Shape,
			disposition:   c.Meta.Disposition,
			suppression:   c.Meta.Suppression,
			sensitive:     c.Meta.Sensitive,
			hasValue:      c.HasValue,
			hasKey:        c.HasKey,
			hasInput:      c.HasInput,
			input:         c.Input,
			source:        c.InputSource,
			origins:       factOrigins,
			suppressedBy:  factSuppressedBy,
			conflictsWith: factConflictsWith,
			tokens:        factTokens,
			hasTokens:     c.HasTokenRepresentation,
		}
		for _, element := range c.Elements {
			elementFact := componentFact(element)
			fact.elements = append(fact.elements, elementFact)
		}
		for _, entry := range c.Entries {
			entryKey := componentFact(entry.Key)
			entryValue := componentFact(entry.Value)
			entryFact := settlementEntryFact{
				key:   entryKey,
				value: entryValue,
			}
			fact.entries = append(fact.entries, entryFact)
		}
		p.history = append(p.history, fact)
	}
	p.contributors = snapshotIndices(resolved.Contributors, indices)
}

type settlementInputIdentity struct {
	supply           *suppliedValue
	kind             ValueProducerKind
	tier             ResolutionTier
	order            uint64
	sensitive        bool
	origins          []InputOriginID
	declaration      valueCandidateDeclaration
	selectionForm    ArgumentFormID
	input            string
	hasInput         bool
	source           InputSourceID
	admission        []conversionRangeCoordinate
	form             flagOccurrenceForm
	selectionOrdinal int
	shortcutTexts    []string
}

func (a settlementInputIdentity) equal(b settlementInputIdentity) bool {
	if a.supply != b.supply || a.kind != b.kind || a.tier != b.tier || a.order != b.order || a.sensitive != b.sensitive {
		return false
	}
	if a.declaration != b.declaration || a.selectionForm != b.selectionForm || a.selectionOrdinal != b.selectionOrdinal || a.form != b.form {
		return false
	}
	if a.input != b.input || a.hasInput != b.hasInput || a.source != b.source {
		return false
	}
	if !slices.Equal(a.origins, b.origins) {
		return false
	}
	if !slices.Equal(a.admission, b.admission) {
		return false
	}
	return slices.Equal(a.shortcutTexts, b.shortcutTexts)
}

func (a *valueAnalysis) population(model *model, node valueSettlementNode, plans []valueCandidatePlan, active bool) *settlementPopulation {
	population := &settlementPopulation{
		active: active,
	}
	population.domains = model.settlementDomainPublications(node.record.meta.id)
	for _, plan := range plans {
		identityOrigins := slices.Clone(plan.origins)
		identityAdmission := slices.Clone(plan.admission)
		identityShortcutTexts := slices.Clone(plan.shortcutTexts)
		identity := settlementInputIdentity{
			supply:           plan.supply,
			kind:             plan.producerKind,
			tier:             plan.tier,
			order:            plan.order,
			sensitive:        plan.sensitive,
			origins:          identityOrigins,
			declaration:      plan.declaration,
			selectionForm:    plan.selectionForm,
			input:            plan.input,
			hasInput:         plan.hasInput,
			source:           plan.inputSource,
			admission:        identityAdmission,
			form:             plan.occurrenceForm,
			selectionOrdinal: plan.selectionOrdinal,
			shortcutTexts:    identityShortcutTexts,
		}
		population.inputs = append(population.inputs, identity)
	}
	for _, producer := range node.producers {
		population.producers = append(population.producers, producer.order)
	}
	for _, pre := range node.prerequisites {
		population.prerequisites = append(population.prerequisites, a.Destinations[pre].population)
	}
	return population
}

func (p *settlementPopulation) sameRecipe(next *settlementPopulation) bool {
	if p == next {
		return true
	}
	if p == nil || next == nil {
		return false
	}
	if p.active != next.active {
		return false
	}
	if !slices.Equal(p.producers, next.producers) {
		return false
	}
	if !slices.EqualFunc(p.inputs, next.inputs, settlementInputIdentity.equal) {
		return false
	}
	return slices.Equal(p.domains, next.domains) && slices.EqualFunc(p.prerequisites, next.prerequisites, (*settlementPopulation).sameObservation)
}

func (a *valueAnalysis) remove(id ValueID) {
	prior, exists := a.Destinations[id]
	if exists {
		for _, candidate := range prior.Candidates {
			delete(a.Candidates, candidate)
		}
		delete(a.Destinations, id)
	}
	discard := func(issue valueIssue) bool {
		return issue.Destination == id
	}
	a.Issues = slices.DeleteFunc(a.Issues, discard)
}

// Compare the derivation of the observable result, not the addresses of its
// settlement recipes. Skipped computations have no evaluated prerequisite
// identity. An evaluated computation retains the identity of its frozen outcome.
func (p *settlementPopulation) sameObservation(b *settlementPopulation) bool {
	if p == b {
		return true
	}
	if p == nil || b == nil {
		return false
	}
	if p.state != b.state || p.sensitive != b.sensitive || p.active != b.active {
		return false
	}
	if !slices.EqualFunc(p.domains, b.domains, (*preparedDomain).sameObservation) {
		return false
	}
	if !slices.Equal(p.producers, b.producers) {
		return false
	}
	if !slices.EqualFunc(p.inputs, b.inputs, settlementInputIdentity.equal) {
		return false
	}
	if !slices.EqualFunc(p.observations, b.observations, producerObservation.equal) {
		return false
	}
	if !slices.Equal(p.contributors, b.contributors) {
		return false
	}
	return slices.EqualFunc(p.history, b.history, settlementCandidateFact.equal)
}

// Different continuation views may admit the same frozen snapshot. Entry
// identities still participate in the observation exposed to dependents.
func (a *preparedDomain) sameObservation(b *preparedDomain) bool {
	if a == b {
		return true
	}
	if a == nil || b == nil || a.receipt == nil || a.receipt != b.receipt {
		return false
	}
	aEntries := a.value.entries()
	bEntries := b.value.entries()
	return slices.Equal(aEntries, bEntries)
}

func (a producerObservation) equal(b producerObservation) bool {
	if a.Kind != b.Kind || a.ProducerKind != b.ProducerKind || a.Tier != b.Tier || a.Outcome != b.Outcome || a.Sensitive != b.Sensitive || a.evaluation != b.evaluation {
		return false
	}
	if !slices.Equal(a.Origins, b.Origins) {
		return false
	}
	if !slices.Equal(a.Dependencies, b.Dependencies) {
		return false
	}
	return slices.Equal(a.BlockedBy, b.BlockedBy)
}

// A callback failure belongs to its exact frozen evaluation. A resolution
// failure without an evaluation belongs to its settlement observation.
// Neither identity depends on the application error's equality or type.
type settledValueFailure struct {
	population *settlementPopulation
	conversion *conversionKey
	parser     *conversionReceipt
	producer   *producerReceipt
	rejection  *settledInputRejection
	failure    *diagnosticFailureError
}

// A keyed rejection retains its local publication, not the candidate history.
// A structured leaf replaces participant input and origins. A leafless
// rejection still needs those facts. The conversion carrier owns the leaves.
type settledInputRejection struct {
	rejected    *inputRejectionError
	declaration DeclarationIdentity
	kind        ValueProducerKind
	tier        ResolutionTier
	sensitive   bool
	input       string
	source      InputSourceID
	origins     []InputOriginID
}

func (b *branch) observeInputRejection(issue valueIssue, values valueAnalysis, rejected *inputRejectionError) *settledInputRejection {
	// Keyed conversion failures arise only from a committed textual plan.
	// The resolver stops at one rejected candidate/component and projects it
	// before the issue is published. Typed producer and conflict failures
	// do not carry a raw conversion rejection key.
	if len(issue.participants) != 1 {
		panic("cli: keyed input rejection has no singular participant")
	}
	participant := issue.participants[0]
	candidate, ok := values.Candidates[participant.candidate]
	if !ok || !candidate.Meta.committed || candidate.Meta.Disposition != ValueCandidateDispositionRejected {
		panic("cli: keyed input rejection has no committed rejected candidate")
	}
	record, _ := b.model.Destination(issue.Destination)
	facts := valueIssueCandidateFacts(b, record, candidate, participant.component)
	observation := &settledInputRejection{
		rejected:    rejected,
		declaration: facts.Declaration,
		kind:        facts.ProducerKind,
		tier:        facts.Tier,
		sensitive:   facts.Sensitive,
	}
	if len(rejected.rejections) == 0 {
		observation.input = facts.Input
		observation.source = facts.InputSource
		observation.origins = slices.Clone(facts.Origins)
	}
	return observation
}

func sameNormalizedInputRejection(a, b normalizedInputRejection, aSensitive, bSensitive bool) bool {
	// These coordinates and the rejection code remain public even when text
	// and repairs are protected. Compare the protection of each actual leaf.
	aSensitive = aSensitive || a.sensitive
	bSensitive = bSensitive || b.sensitive
	if aSensitive != bSensitive {
		return false
	}
	if a.code != b.code || a.source != b.source {
		return false
	}
	if a.primarySet != b.primarySet || (a.primarySet && a.primarySpan != b.primarySpan) {
		return false
	}
	if !slices.Equal(a.origins, b.origins) {
		return false
	}
	if !slices.Equal(a.spans, b.spans) {
		return false
	}
	if aSensitive {
		return true
	}
	if a.message != b.message || a.hint != b.hint || a.input != b.input {
		return false
	}
	if !slices.Equal(a.expected, b.expected) {
		return false
	}
	if !slices.Equal(a.suggestions, b.suggestions) {
		return false
	}
	if len(a.spans) == 0 {
		return true
	}
	if a.replaceSet != b.replaceSet {
		return false
	}
	if !a.replaceSet {
		return true
	}
	return slices.Equal(a.replacement, b.replacement)
}

func (o *settledInputRejection) same(other *settledInputRejection) bool {
	if o == nil || other == nil || o.declaration != other.declaration || o.kind != other.kind || o.tier != other.tier {
		return false
	}
	a, b := o.rejected, other.rejected
	if a.domain.state != b.domain.state || a.domain.entry != b.domain.entry {
		return false
	}
	if len(a.rejections) == 0 && len(b.rejections) == 0 {
		return o.sensitive == other.sensitive && o.input == other.input && o.source == other.source && slices.Equal(o.origins, other.origins)
	}
	equal := func(a, b normalizedInputRejection) bool {
		return sameNormalizedInputRejection(a, b, o.sensitive, other.sensitive)
	}
	return slices.EqualFunc(a.rejections, b.rejections, equal)
}

func (b *branch) valueFailureObservation(issue valueIssue, values valueAnalysis) settledValueFailure {
	resolution := values.Destinations[issue.Destination]
	observation := settledValueFailure{
		population: resolution.population,
	}
	if resolution.population == nil {
		panic("cli: value issue has no settled population")
	}
	switch issue.Kind {
	case valueIssueInvalidInput:
		switch err := issue.Err.(type) { //nolint:errorlint // Exact conversion owner.
		case inputParserFailureError:
			observation.conversion = err.key
			observation.parser = err.evaluation
		case *inputRejectionError:
			observation.conversion = err.key
			if err.key != nil {
				observation.rejection = b.observeInputRejection(issue, values, err)
				observation.population = nil
			}
		}
	case valueIssueProducerFailure:
		if len(issue.participants) == 1 {
			index := issue.participants[0].producer
			if index >= 0 && index < len(resolution.Producers) {
				evaluation := resolution.Producers[index].evaluation
				if evaluation.failed() {
					observation.producer = evaluation
				}
			}
		}
	case valueIssueNone, valueIssueResolutionConflict, valueIssueProducerBlocked, valueIssueUnsupported:
		// These observations have settlement-population identity.
	}
	return observation
}

func (o settledValueFailure) same(other settledValueFailure) bool {
	if (o.conversion == nil) != (other.conversion == nil) || (o.conversion != nil && *o.conversion != *other.conversion) || o.parser != other.parser || o.producer != other.producer {
		return false
	}
	if o.rejection != nil || other.rejection != nil {
		return o.rejection.same(other.rejection)
	}
	return o.population.sameObservation(other.population)
}

// Retain failed settlement observations in first-observation order. The
// operational subset remains relevant even if a Completion cursor allocation
// is discarded. Ordinary input rejections in speculative allocations do not.
type valueFailureMemo struct {
	byDestination map[ValueID][]settledValueFailure
	operational   []error
}

func (m valueFailureMemo) fork() valueFailureMemo {
	operational := slices.Clone(m.operational)
	child := valueFailureMemo{
		operational: operational,
	}
	if len(m.byDestination) != 0 {
		child.byDestination = make(map[ValueID][]settledValueFailure, len(m.byDestination))
		for id, observations := range m.byDestination {
			child.byDestination[id] = slices.Clone(observations)
		}
	}
	return child
}

func (m valueFailureMemo) find(destination ValueID, observation settledValueFailure) *diagnosticFailureError {
	for _, observed := range m.byDestination[destination] {
		if observed.same(observation) {
			return observed.failure
		}
	}
	return nil
}

func (v valueIssue) operationalFailure() bool {
	if v.Kind == valueIssueProducerFailure {
		return true
	}
	if v.Kind != valueIssueInvalidInput {
		return false
	}
	return classifyInputFailure(v.Err) == DiagnosticInputParserFailure
}

func (b *branch) retainValueFailure(operation *invocation, model *model, values valueAnalysis, issue valueIssue, provenance *payload) *diagnosticFailureError {
	observation := b.valueFailureObservation(issue, values)
	failure := b.valueFailures.find(issue.Destination, observation)
	if failure != nil {
		return failure
	}
	one := values
	one.Issues = []valueIssue{issue}
	diagnostics, truncated := valueDiagnostics(operation, b, model, one, nil)
	// All new failures in this settlement observe the same detached
	// provenance. Each retains its own diagnostic and repair slices.
	if provenance.Sources == nil {
		*provenance = b.diagnosticPayload(operation, false)
	}
	provenance.Truncated = truncated
	failure = valueDiagnosticFailure(*provenance, model, one, diagnostics)
	if observation.producer != nil {
		failure.evaluation = observation.producer
	} else if observation.parser != nil {
		failure.evaluation = observation.parser
	}
	if b.valueFailures.byDestination == nil {
		b.valueFailures.byDestination = make(map[ValueID][]settledValueFailure)
	}
	observation.failure = failure
	b.valueFailures.byDestination[issue.Destination] = append(b.valueFailures.byDestination[issue.Destination], observation)
	if issue.operationalFailure() {
		b.valueFailures.operational = append(b.valueFailures.operational, failure)
	}
	return failure
}

func (b *branch) settledValueFailures(operation *invocation, model *model, values valueAnalysis) error {
	var failures []error
	var provenance payload
	for _, issue := range values.Issues {
		if issue.Kind == valueIssueUnsupported || issue.Kind == valueIssueProducerBlocked {
			continue
		}
		failure := b.retainValueFailure(operation, model, values, issue, &provenance)
		failures = append(failures, failure)
	}
	return joinOrdered(failures...)
}

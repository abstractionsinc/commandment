package cli

import (
	"context"
	"slices"
	"strings"
)

// dependencyAnalysis is the bounded value-resolution closure available to a
// dependency-bearing analysis callback before the full invocation value phase.
// It resolves only the requested destinations and their declared producer
// predecessors from ownership already committed in grammar.
type dependencyAnalysis struct {
	Values        valueAnalysis
	ValueFailure  error
	DomainFailure error
	Ready         bool
	BlockedBy     []ValueID
}

func (a dependencyAnalysis) failure() error {
	return joinOrdered(a.DomainFailure, a.ValueFailure)
}

// analyzeDependencies resolves one declared dependency set without evaluating
// unrelated destinations. Required dependencies must resolve. Optional
// dependencies may be absent or inactive, but failure/blocking/invalidity is
// never converted into absence.
func (b *branch) dependencies(ctx context.Context, op *invocation, grammar grammarResult, requirements []dependencyRequirement) dependencyAnalysis {
	if op == nil {
		panic("invocation: nil operation analysis")
	}
	if b == nil {
		panic("invocation: nil operation analysis")
	}
	release := b.work.enter()
	defer release()

	if len(requirements) == 0 {
		analysis := dependencyAnalysis{
			Ready: true,
		}
		return analysis
	}
	if len(grammar.Issues) != 0 {
		analysis := valueAnalysis{
			Unsupported: true,
		}
		blocked := dependencyRequirementIDs(requirements)
		result := dependencyAnalysis{
			Values:    analysis,
			BlockedBy: blocked,
		}
		return result
	}
	view := b.model
	// Materialize before locking the settlement seed: a domain callback may
	// itself require a narrower dependency settlement on this branch.
	facts := b.suppliedFactDestinations()
	_, demandedDomains := dependencyDemandClosure(view, grammar, requirements, facts)
	b.materializeDomains(ctx, op, grammar, demandedDomains)
	model, ok := view.EffectiveGrammar()
	if !ok {
		analysis := valueAnalysis{
			Unsupported: true,
		}
		blocked := dependencyRequirementIDs(requirements)
		result := dependencyAnalysis{
			Values:    analysis,
			BlockedBy: blocked,
		}
		return result
	}

	// The dependency seed is operation-private acceleration. Mutate it under one
	// operation-local critical section so each incremental dependency settlement
	// reuses already-settled destinations without cloning the whole growing seed.
	// The returned ValueAnalysis is still a detached snapshot, but it is bounded
	// to the exact transitive closure requested by this call rather than leaking
	// unrelated cached destinations from earlier dependency demands.
	b.dependencyMu.Lock()
	defer b.dependencyMu.Unlock()
	analysis := &b.dependencyValues
	analysis.Unsupported = false
	ensureValueAnalysisMaps(analysis)

	selected := make(map[CommandID]struct{}, len(grammar.Selection.Path))
	for _, command := range grammar.Selection.Path {
		selected[command] = struct{}{}
	}
	suppliedFacts := b.suppliedFactDestinations()
	needed := make(map[ValueID]struct{})
	nodes := make([]valueSettlementNode, 0, len(requirements))
	queue := make([]ValueID, 0, len(requirements))
	for _, requirement := range requirements {
		id := requirement.destination
		if !id.present() {
			analysis.Unsupported = true
			continue
		}
		queue = append(queue, id)
	}
	for len(queue) != 0 {
		id := queue[0]
		queue = queue[1:]
		if _, exists := needed[id]; exists {
			continue
		}
		record, ok := view.Destination(id)
		if !ok {
			analysis.Unsupported = true
			continue
		}
		if _, ok := selected[record.command]; !ok {
			continue
		}
		if !grammarProfileApplies(grammar.SelectedProfiles, record.command, record.meta.profile) {
			continue
		}
		needed[id] = struct{}{}
		node := prepareValueSettlementNode(record, grammar.SelectedProfiles, suppliedFacts)
		nodes = append(nodes, node)
		queue = append(queue, node.prerequisites...)
	}
	builder := valuePlanBuilder{
		state:    b,
		profiles: grammar.SelectedProfiles,
		selected: selected,
		include:  needed,
		plans:    make(map[ValueID][]valueCandidatePlan),
		analysis: analysis,
	}
	builder.addGrammar(ctx, model, grammar)
	builder.addEnvironment(op)
	builder.addSupplies(ctx)
	builder.addShortcutDefaults(ctx, model)
	settleValueDestinations(ctx, op, b, model, grammar, nodes, builder.plans, analysis)

	values := cloneValueAnalysisDestinations(*analysis, needed)
	result := dependencyAnalysis{
		Values: values,
		Ready:  !analysis.Unsupported,
	}
	// Settlement is the source of an established value failure. The seed may
	// later be restored or replaced; it is not a failure-publication history.
	outcomes := b.domains.settledOutcomes(demandedDomains)
	failures := domainFailures(outcomes)
	result.DomainFailure = failures.failure()
	result.ValueFailure = b.settledValueFailures(op, view, result.Values)
	for _, requirement := range requirements {
		id := requirement.destination
		resolution, ok := result.Values.Destinations[id]
		if !dependencyRequirementReady(requirement, resolution, ok) {
			result.Ready = false
			result.BlockedBy = appendUniqueDestination(result.BlockedBy, id)
		}
	}
	return result
}

func dependencyRequirementReady(requirement dependencyRequirement, resolution destinationResolution, present bool) bool {
	if !present {
		return false
	}
	switch resolution.State {
	case destinationStateResolved:
		return true
	case destinationStateAbsent, destinationStateInactive:
		return requirement.optional
	default:
		return false
	}
}

func (op *invocation) settleDependencies(ctx context.Context, grammar grammarResult, requirements []dependencyRequirement) (valueAnalysis, error) {
	if op == nil || op.analysis == nil {
		panic("cli: dependency settlement requires an invocation analysis")
	}
	if len(requirements) == 0 {
		return valueAnalysis{}, nil
	}

	model := op.analysis.model
	suppliedFacts := op.analysis.suppliedFactDestinations()
	destinations, domains := dependencyDemandClosure(model, grammar, requirements, suppliedFacts)
	if dependencyDestinationsNeedFacts(model, destinations) {
		if !op.analysis.supplyFacts(ctx, op, grammar.Selection.Path) {
			return valueAnalysis{}, op.supplyFailure()
		}
		suppliedFacts = op.analysis.suppliedFactDestinations()
		destinations, domains = dependencyDemandClosure(model, grammar, requirements, suppliedFacts)
	}
	if dependencyDestinationsNeedDefaults(model, destinations) && !op.analysis.supplyDefaults(ctx, op, grammar.Selection) {
		return valueAnalysis{}, op.supplyFailure()
	}

	op.analysis.materializeDomains(ctx, op, grammar, domains)
	outcomes := op.analysis.domains.outcomes()
	domainFailureSet := domainFailures(outcomes)
	if failure := domainFailureSet.failure(); failure != nil {
		return valueAnalysis{}, failure
	}
	if !dynamicDomainOutcomesComplete(outcomes, domains) {
		values := op.analysis.dependencySnapshot()
		if failure := op.analysis.settledValueFailures(op, op.analysis.model, values); failure != nil {
			return valueAnalysis{}, failure
		}
		failure := runDynamicDomainBlockedFailure(op, op.analysis.model, values, outcomes, domains)
		return valueAnalysis{}, failure
	}

	model = op.analysis.model
	dependencyAnalysis := op.analysis.dependencies(ctx, op, grammar, requirements)
	values := dependencyAnalysis.Values
	if failure := dependencyAnalysis.failure(); failure != nil {
		return valueAnalysis{}, failure
	}
	if !dependencyAnalysis.Ready || valueAnalysisIncomplete(values) {
		blocked := dependencyAnalysis.BlockedBy
		if len(blocked) == 0 {
			blocked = blockedDependencyIDs(requirements, values)
		}
		if len(blocked) == 0 {
			panic("cli: dependency settlement is incomplete without a blocking dependency")
		}
		failure := blockedDependencyFailure(op, model, values, blocked)
		return valueAnalysis{}, failure
	}
	return values, nil
}

func dependencyDemandClosure(model *model, grammar grammarResult, requirements []dependencyRequirement, suppliedFacts map[ValueID]struct{}) (map[ValueID]struct{}, []int) {
	destinations := make(map[ValueID]struct{})
	queue := make([]destinationRecord, 0, len(requirements))
	selected := make(map[CommandID]struct{}, len(grammar.Selection.Path))
	for _, command := range grammar.Selection.Path {
		selected[command] = struct{}{}
	}
	addDestination := func(id ValueID) {
		record, ok := model.Destination(id)
		if !ok {
			return
		}
		if !grammarProfileApplies(grammar.SelectedProfiles, record.command, record.meta.profile) {
			return
		}
		if _, active := selected[record.command]; !active {
			return
		}
		if _, exists := destinations[id]; exists {
			return
		}
		destinations[id] = struct{}{}
		queue = append(queue, record)
	}
	for _, requirement := range requirements {
		addDestination(requirement.destination)
	}

	demanded := make(map[int]struct{})
	for len(queue) != 0 {
		record := queue[0]
		clear(queue[:1])
		queue = queue[1:]
		node := prepareValueSettlementNode(record, grammar.SelectedProfiles, suppliedFacts)
		for _, dependency := range node.prerequisites {
			addDestination(dependency)
		}
		for _, index := range model.ValueDomainIndexesForDestination(record.meta.id) {
			domain, ok := model.ValueDomain(index)
			if !ok {
				panic("cli: accepted dependency destination references an absent value domain")
			}
			definition, dynamic := domain.DynamicDefinition()
			if !dynamic {
				continue
			}
			if _, active := selected[definition.owner]; !active {
				continue
			}
			if _, exists := demanded[index]; exists {
				continue
			}
			demanded[index] = struct{}{}
			for _, dependency := range definition.dependencies {
				addDestination(dependency.destination)
			}
		}
	}

	domains := make([]int, 0, len(demanded))
	for index := range demanded {
		domains = append(domains, index)
	}
	slices.Sort(domains)
	return destinations, domains
}

func dependencyDestinationsNeedFacts(model *model, destinations map[ValueID]struct{}) bool {
	for destination := range destinations {
		record, ok := model.Destination(destination)
		if !ok {
			continue
		}
		definition, ok := record.Definition()
		if !ok {
			continue
		}
		switch definition.Kind() {
		case destinationKindFactRequired, destinationKindFactResolved:
			return true
		case destinationKindUnknown,
			destinationKindScalar,
			destinationKindSequence,
			destinationKindKeyed,
			destinationKindOpaque,
			destinationKindDerived,
			destinationKindOptionalDerived:
		}
	}
	return false
}

func dependencyDestinationsNeedDefaults(model *model, destinations map[ValueID]struct{}) bool {
	for destination := range destinations {
		record, ok := model.Destination(destination)
		if !ok {
			continue
		}
		definition, ok := record.Definition()
		if !ok {
			continue
		}
		switch definition.Kind() {
		case destinationKindScalar,
			destinationKindSequence,
			destinationKindKeyed,
			destinationKindOpaque:
			return true
		case destinationKindUnknown,
			destinationKindDerived,
			destinationKindOptionalDerived,
			destinationKindFactRequired,
			destinationKindFactResolved:
		}
	}
	return false
}

// prerequisiteOrder returns the stable ready order and the residual nodes.
// An unavailable external prerequisite is represented by -1. Cyclic and
// unavailable nodes never prevent an independent ready component from running.
func prerequisiteOrder(prerequisites [][]int) ([]int, []int) {
	reverse := make([][]int, len(prerequisites))
	unmet := make([]int, len(prerequisites))
	var ready []int
	for i, required := range prerequisites {
		unmet[i] = len(required)
		for _, predecessor := range required {
			if predecessor >= 0 {
				reverse[predecessor] = append(reverse[predecessor], i)
			}
		}
		if unmet[i] == 0 {
			ready = append(ready, i)
		}
	}
	for at := 0; at < len(ready); at++ {
		for _, dependent := range reverse[ready[at]] {
			unmet[dependent]--
			if unmet[dependent] == 0 {
				ready = append(ready, dependent)
			}
		}
	}
	var blocked []int
	for index, count := range unmet {
		if count != 0 {
			blocked = append(blocked, index)
		}
	}
	return ready, blocked
}

// Use the same prerequisite ordering as value settlement. Domain slots own
// evaluation and publication; this traversal only establishes demand order.
func (b *branch) materializeDomains(ctx context.Context, op *invocation, grammar grammarResult, demanded []int) {
	if len(demanded) == 0 {
		return
	}
	model := b.model
	selected := make(map[CommandID]struct{}, len(grammar.Selection.Path))
	for _, command := range grammar.Selection.Path {
		selected[command] = struct{}{}
	}
	indexes := make(map[int]int)
	var domains []int
	var requirements [][]int
	add := func(index int) {
		if _, ok := indexes[index]; ok {
			return
		}
		if _, ok := b.domains.settledOutcome(index); ok {
			return
		}
		record, ok := model.ValueDomain(index)
		if !ok {
			panic("cli: demanded dependency value domain cannot resolve")
		}
		definition, dynamic := record.DynamicDefinition()
		if !dynamic {
			return
		}
		if _, active := selected[definition.owner]; !active {
			return
		}
		indexes[index] = len(domains)
		domains = append(domains, index)
	}
	for _, index := range demanded {
		add(index)
	}
	// Discovered predecessors append to domains, so the bound is re-read.
	for i := 0; ; i++ {
		if i >= len(domains) {
			break
		}
		record, _ := model.ValueDomain(domains[i])
		definition, _ := record.DynamicDefinition()
		suppliedFacts := b.suppliedFactDestinations()
		_, predecessors := dependencyDemandClosure(model, grammar, definition.dependencies, suppliedFacts)
		for _, predecessor := range predecessors {
			add(predecessor)
		}
		requirements = append(requirements, predecessors)
	}
	prerequisites := make([][]int, len(domains))
	for i, required := range requirements {
		for _, predecessor := range required {
			if local, ok := indexes[predecessor]; ok {
				prerequisites[i] = append(prerequisites[i], local)
			}
		}
	}
	ready, blocked := prerequisiteOrder(prerequisites)
	for _, local := range ready {
		b.settleDomain(ctx, op, grammar, domains[local])
	}
	// A legal declaration graph is acyclic. If a runtime demand cannot be
	// scheduled, retain blocked slot outcomes without starting cyclic work.
	residual := make([]bool, len(domains))
	for _, local := range blocked {
		residual[local] = true
	}
	for _, local := range blocked {
		index := domains[local]
		record, _ := model.ValueDomain(index)
		definition, _ := record.DynamicDefinition()
		var blockedBy []ValueID
		for _, requirement := range definition.dependencies {
			suppliedFacts := b.suppliedFactDestinations()
			_, predecessors := dependencyDemandClosure(model, grammar, []dependencyRequirement{requirement}, suppliedFacts)
			for _, predecessor := range predecessors {
				if prior, exists := indexes[predecessor]; exists && residual[prior] {
					blockedBy = appendUniqueDestination(blockedBy, requirement.destination)
					break
				}
			}
		}
		b.domains.block(index, blockedBy)
	}
}

type requirementSet struct {
	items   []dependencyRequirement
	byIndex map[ValueID]int
}

func (s *requirementSet) add(dependency dependencyRequirement) {
	if index, ok := s.byIndex[dependency.destination]; ok {
		if s.items[index].optional && !dependency.optional {
			s.items[index] = dependency
		}
		return
	}
	if s.byIndex == nil {
		s.byIndex = make(map[ValueID]int)
	}
	s.byIndex[dependency.destination] = len(s.items)
	s.items = append(s.items, dependency)
}

func blockedDependencyIDs(requirements []dependencyRequirement, values valueAnalysis) []ValueID {
	blocked := make([]ValueID, 0, len(requirements))
	for _, requirement := range requirements {
		id := requirement.destination
		resolution, ok := values.Destinations[id]
		if !dependencyRequirementReady(requirement, resolution, ok) {
			blocked = appendUniqueDestination(blocked, id)
		}
	}
	return blocked
}

func dependencyRequirementIDs(requirements []dependencyRequirement) []ValueID {
	result := make([]ValueID, 0, len(requirements))
	for _, requirement := range requirements {
		result = appendUniqueDestination(result, requirement.destination)
	}
	return result
}

// grammarProfileApplies reports whether a profile-scoped declaration is eligible
// under the grammar profile selected for its owning command. Profile-free
// declarations are always active. All pre-analysis demand walkers must use this
// same eligibility law rather than reconstructing profile checks locally.
func grammarProfileApplies(selected map[CommandID]GrammarProfileID, command CommandID, profile GrammarProfileID) bool {
	if !profile.present() {
		return true
	}
	return selected[command] == profile
}

func activeInputProducerDestinations(state *branch, model grammarView, grammar grammarResult) map[ValueID]struct{} {
	var active map[ValueID]struct{}
	for _, command := range grammar.Selection.Path {
		for _, environment := range state.model.EnvironmentInputsForCommand(command) {
			if !grammarProfileApplies(grammar.SelectedProfiles, environment.command, environment.meta.profile) {
				continue
			}
			if active == nil {
				active = make(map[ValueID]struct{})
			}
			active[environment.destination] = struct{}{}
		}
		for _, flag := range model.Flags(command) {
			if !grammarProfileApplies(grammar.SelectedProfiles, flag.command, flag.profile) {
				continue
			}
			if active == nil {
				active = make(map[ValueID]struct{})
			}
			active[flag.destination] = struct{}{}
		}
	}
	if grammar.Arguments.Form.present() {
		for _, form := range model.ArgumentForms(grammar.Selection.Selected) {
			if form.id != grammar.Arguments.Form {
				continue
			}
			for _, term := range form.terms {
				destination, ok := term.Destination()
				if !ok {
					continue
				}
				if active == nil {
					active = make(map[ValueID]struct{})
				}
				active[destination] = struct{}{}
			}
		}
	}
	return active
}

func destinationProducerActive(active map[ValueID]struct{}, record destinationRecord, hasActiveProducer bool) bool {
	if hasActiveProducer {
		return true
	}
	_, ok := active[record.meta.id]
	return ok
}

func (b *valuePlanBuilder) addSupplies(ctx context.Context) {
	for _, contribution := range b.state.valueSupplySnapshot() {
		record, ok := b.state.model.Destination(contribution.Destination)
		if !ok {
			b.analysis.Unsupported = true
			continue
		}
		if !b.includesDestination(record) {
			continue
		}
		var producerKind ValueProducerKind
		tier := ResolutionTierUnknown
		switch contribution.Kind {
		case valueSupplyDefault:
			producerKind, tier = ValueProducerKindInvocationDefault, ResolutionTierInvocationDefault
		case valueSupplyFact:
			producerKind = ValueProducerKindSuppliedFact
		default:
			b.analysis.Unsupported = true
			continue
		}
		definition, ok := record.Definition()
		if !ok {
			b.analysis.Unsupported = true
			continue
		}
		var tracker *producerTracker
		if contribution.Deferred {
			tracker = &producerTracker{}
		}
		evaluate := contribution.Evaluate
		observe := func() (evaluatedWhole, error) {
			if tracker != nil {
				tracker.called = true
			}
			value, err := evaluate(ctx)
			if err != nil {
				if tracker != nil {
					tracker.err = err
				}
				failure := valueProducerError{
					err: err,
				}
				return evaluatedWhole{}, failure
			}
			return validateProducerContribution(b.state.model, record.meta.id, definition, value, tracker)
		}
		plan := valueCandidatePlan{
			deferredProducer: contribution.Deferred,
			supply:           contribution.suppliedValue,
			producerKind:     producerKind,
			tier:             tier,
			order:            contribution.Order,
			sensitive:        contribution.Sensitive,
			producerIndex:    -1,
			tracker:          tracker,
			contribution: wholeValueContribution{
				evaluate: observe,
			},
		}
		destination := record.meta.id
		b.plans[destination] = append(b.plans[destination], plan)
	}
}

type selectedFlagDefault struct {
	provider CommandProviderID
	index    int
	rule     batchDefaultFlag
	match    flagMatch
}

// Resolve only defaults aimed at the final canonical command. An invalid
// selected spelling is a supply error, never an implicit request for fallback.
func (b *branch) selectedFlagDefaults(op *invocation, grammar grammarResult) ([]selectedFlagDefault, error) {
	outcomes := b.providers.outcomes()
	selected := grammar.Selection.Selected
	if len(outcomes) == 0 || !selected.present() {
		return nil, nil
	}
	view, ok := operationGrammarScope(op, b, grammar.SelectedProfiles)
	if !ok {
		return nil, errInvalidInvocationSupply
	}
	dialect, ok := view.Dialect(selected)
	if !ok {
		return nil, errInvalidInvocationSupply
	}
	var defaults []selectedFlagDefault
	for _, owner := range grammar.Selection.Path {
		namespace := outcomes[owner]
		for _, outcome := range namespace.results {
			if outcome.status != providerOutcomeReady || len(outcome.batch.defaultFlags) == 0 {
				continue
			}
			ownerPath := b.model.pathNames(owner)
			selectedPath := b.model.pathNames(selected)
			for index, rule := range outcome.batch.defaultFlags {
				if !slices.Equal(selectedPath, slices.Concat(ownerPath, rule.target)) {
					continue
				}
				match := matchFlag(view, grammar.Selection.Path, dialect, rule.spelling)
				if !match.found || match.ambiguous || match.match != nameMatchKindExact || !match.flag.id.present() || !match.spelling.id.present() {
					return nil, errInvalidInvocationSupply
				}
				name, valid := normalizeName(dialect.flagNormalization, match.spelling.text)
				requested, exact := normalizeName(dialect.flagNormalization, rule.spelling)
				if !valid || !exact || name != requested {
					return nil, errInvalidInvocationSupply
				}
				item := selectedFlagDefault{
					provider: outcome.provider,
					index:    index,
					rule:     rule,
					match:    match,
				}
				defaults = append(defaults, item)
			}
		}
	}
	return defaults, nil
}

func (b *valuePlanBuilder) addBatchFlagDefaults(ctx context.Context, defaults []selectedFlagDefault) {
	if len(defaults) == 0 {
		return
	}
	var maxSupplyOrder uint64
	for _, contribution := range b.state.valueSupplySnapshot() {
		maxSupplyOrder = max(maxSupplyOrder, contribution.Order)
	}
	nextOrder := maxSupplyOrder + 1
	for _, item := range defaults {
		match := item.match
		destination := match.flag.destination
		record, ok := b.state.model.Destination(destination)
		if !ok || !b.includesDestination(record) {
			continue
		}
		definition, ok := record.Definition()
		if !ok {
			b.analysis.Unsupported = true
			continue
		}
		source, validSource := producerSource(item.rule.source)
		if !validSource {
			continue
		}
		plan := valueCandidatePlan{
			batchSource:   source,
			producerIndex: -1,
			producerKind:  ValueProducerKindInvocationDefault,
			tier:          ResolutionTierInvocationDefault,
			order:         nextOrder,
			authored: shortcutDefaultOccurrence{
				batchProvider: item.provider,
				index:         item.index,
			},
			sensitive: source.sensitive || match.spelling.sensitive,
			declaration: candidateFlagDeclaration{
				flag:     match.flag.id,
				spelling: match.spelling.id,
			},
		}
		nextOrder++
		texts := item.rule.values
		plan.shortcutTexts = slices.Clone(texts)
		inputs := make([]valueCandidateComponentInput, len(texts))
		coordinates := make([]conversionRangeCoordinate, len(texts))
		for i, text := range texts {
			inputs[i] = valueCandidateComponentInput{
				text:          text,
				present:       true,
				authoredIndex: i,
			}
			coordinates[i] = conversionRangeCoordinate{
				text: text,
				end:  len(text),
			}
		}
		plan.input = strings.Join(texts, "\x00")
		plan.hasInput = true
		if language, present := match.flag.TokenLanguage(); present {
			convert := b.state.bindTokens(ctx, plan.authored, language, texts, coordinates)
			plan.contribution = b.state.tokenContribution(destination, definition, match.flag.valuesPerOccurrence, convert)
		} else if !b.planFlag(&plan, match.flag, definition, inputs) {
			b.analysis.Unsupported = true
			continue
		}
		b.plans[destination] = append(b.plans[destination], plan)
	}
}

func (b *valuePlanBuilder) addShortcutDefaults(ctx context.Context, model grammarView) {
	if !b.state.shortcutDefaultsActive() {
		return
	}
	for _, contribution := range b.state.shortcutDefaultSnapshot() {
		value := contribution.Default
		var destination ValueID
		plan := valueCandidatePlan{
			producerIndex: -1,
			producerKind:  ValueProducerKindShortcutDefault,
			tier:          ResolutionTierShortcutDefault,
			order:         contribution.Order,
			authored:      contribution.occurrence,
			sensitive:     value.sensitive,
		}
		switch payload := value.payload.(type) {
		case shortcutDestinationDefault:
			destination = payload.destination
			record, ok := b.state.model.Destination(destination)
			if !ok || !b.includesDestination(record) {
				continue
			}
			definition, ok := record.Definition()
			if !ok {
				b.analysis.Unsupported = true
				continue
			}
			fixed, valid := b.state.fixedContribution(destination, definition, payload.value)
			if !valid {
				b.analysis.Unsupported = true
				continue
			}
			plan.contribution = fixed
		case shortcutFlagDefault:
			match, ok := matchShortcutFlag(b.state, model, contribution.Target, payload.spelling)
			if !ok {
				b.analysis.Unsupported = true
				continue
			}
			destination = match.flag.destination
			record, ok := b.state.model.Destination(destination)
			if !ok || !b.includesDestination(record) {
				continue
			}
			definition, ok := record.Definition()
			if !ok {
				b.analysis.Unsupported = true
				continue
			}
			plan.sensitive = plan.sensitive || match.spelling.sensitive
			plan.declaration = candidateFlagDeclaration{
				flag:     match.flag.id,
				spelling: match.spelling.id,
			}
			texts := payload.values
			plan.shortcutTexts = slices.Clone(texts)
			inputs := make([]valueCandidateComponentInput, len(texts))
			coordinates := make([]conversionRangeCoordinate, len(texts))
			for i, text := range texts {
				inputs[i] = valueCandidateComponentInput{
					text:          text,
					present:       true,
					authoredIndex: i,
				}
				coordinates[i] = conversionRangeCoordinate{
					text: text,
					end:  len(text),
				}
			}
			plan.input = strings.Join(texts, "\x00")
			plan.hasInput = true
			if language, present := match.flag.TokenLanguage(); present {
				convert := b.state.bindTokens(ctx, plan.authored, language, texts, coordinates)
				plan.contribution = b.state.tokenContribution(destination, definition, match.flag.valuesPerOccurrence, convert)
			} else if !b.planFlag(&plan, match.flag, definition, inputs) {
				b.analysis.Unsupported = true
				continue
			}
		default:
			b.analysis.Unsupported = true
			continue
		}
		b.plans[destination] = append(b.plans[destination], plan)
	}
}

// matchShortcutFlag resolves the committed default against the same canonical
// path and dialect for domain demand and contribution planning.
func matchShortcutFlag(state *branch, model grammarView, target CommandID, spelling string) (flagMatch, bool) {
	path, ok := analysisCanonicalCommandPath(state, target)
	if !ok {
		return flagMatch{}, false
	}
	dialect, ok := model.Dialect(target)
	if !ok {
		return flagMatch{}, false
	}
	match := matchSelectedPathFlag(model, path, dialect, spelling)
	return match, match.found && !match.ambiguous && match.match == nameMatchKindExact && match.flag.id.present() && match.spelling.id.present()
}

func (b *valuePlanBuilder) includesDestination(record destinationRecord) bool {
	if _, ok := b.selected[record.command]; !ok ||
		!grammarProfileApplies(b.profiles, record.command, record.meta.profile) {
		return false
	}
	if b.include != nil {
		_, ok := b.include[record.meta.id]
		return ok
	}
	return true
}

func analysisCanonicalCommandPath(state *branch, target CommandID) ([]CommandID, bool) {
	if state == nil || !target.present() {
		return nil, false
	}
	var reversed []CommandID
	seen := make(map[CommandID]struct{})
	current := target
	for current.present() {
		if _, duplicate := seen[current]; duplicate {
			return nil, false
		}
		seen[current] = struct{}{}
		record, ok := state.model.Command(current)
		if !ok {
			return nil, false
		}
		reversed = append(reversed, current)
		parent, ok := record.Parent()
		if !ok {
			break
		}
		current = parent
	}
	path := make([]CommandID, len(reversed))
	for i := range reversed {
		path[len(reversed)-1-i] = reversed[i]
	}
	return path, true
}

// Dependency is a declared destination dependency for analysis callbacks and computations. Optional
// tolerates resolved absence; it does not hide failure or blocking.
type Dependency interface {
	dependencyTarget() (*destinationHandle, bool)
}

func (d Destination[C, T]) dependencyTarget() (*destinationHandle, bool) {
	return d.destinationHandle(), false
}

func (d FlagDeclaration[C, T]) dependencyTarget() (*destinationHandle, bool) {
	return d.destination.destinationHandle(), false
}

func (d ArgumentDeclaration[C, T]) dependencyTarget() (*destinationHandle, bool) {
	return d.destination.destinationHandle(), false
}

// OptionalDependency returns a dependency that tolerates resolved absence of this destination.
func (d Destination[C, T]) OptionalDependency() Dependency {
	handle := d.destinationHandle()
	dependency := destinationDependency{
		handle:   handle,
		optional: true,
	}
	return dependency
}

// OptionalDependency returns a dependency that tolerates resolved absence of the flag destination.
func (d FlagDeclaration[C, T]) OptionalDependency() Dependency {
	handle := d.destination.destinationHandle()
	dependency := destinationDependency{
		handle:   handle,
		optional: true,
	}
	return dependency
}

// OptionalDependency returns a dependency that tolerates resolved absence of the argument destination.
func (d ArgumentDeclaration[C, T]) OptionalDependency() Dependency {
	handle := d.destination.destinationHandle()
	dependency := destinationDependency{
		handle:   handle,
		optional: true,
	}
	return dependency
}

type destinationDependency struct {
	handle   *destinationHandle
	optional bool
}

func (d destinationDependency) dependencyTarget() (*destinationHandle, bool) {
	return d.handle, d.optional
}

// Dependencies is the immutable detached historical view authorized for one callback invocation.
type Dependencies struct {
	_      [0]func()
	values *dependencyValues
}

type dependencyValue struct {
	value    any
	snapshot func(any) (any, bool)
}

type dependencyValues struct {
	scope         identityScope
	byDestination map[destinationRef]dependencyValue // effective detached values and snapshot policies authorized for Get
	states        map[destinationRef]ValueState      // independently authorized finalized observations
}

// Get returns a detached value only when destination belongs to this dependency view's identity
// universe and was explicitly authorized for the callback.
func (d Dependencies) Get[C, T any](destination destinationLike[C, T]) (T, bool) {
	var zero T
	if d.values == nil || destination == nil {
		return zero, false
	}
	handle := destination.destinationHandle()
	if handle == nil {
		return zero, false
	}
	identity, ok := handle.currentIdentity().(acceptedDestinationIdentity)
	if !ok {
		return zero, false
	}
	if !identity.id.present() {
		return zero, false
	}
	if !identity.birth.valid() {
		return zero, false
	}
	if !d.values.scope.includes(identity.scope) {
		return zero, false
	}
	entry, ok := d.values.byDestination[identity.birth]
	if !ok {
		return zero, false
	}
	if entry.snapshot == nil {
		panic("cli: accepted destination has no effective snapshot policy")
	}
	detached, ok := entry.snapshot(entry.value)
	if !ok {
		panic("cli: accepted dependency value failed canonical snapshot")
	}
	typed, ok := detached.(T)
	if !ok {
		panic("cli: accepted dependency value has wrong Go type")
	}
	return typed, true
}

// State observes finalized history without resolving a value or scheduling a producer.
// Its authorization is independent of Get. A staged handle must be bound to a
// callback-authorized accepted destination; a shared numeric ID is never enough.
func (d Dependencies) State[C, T any](destination destinationLike[C, T]) (ValueState, bool) {
	if d.values == nil || destination == nil {
		return ValueState{}, false
	}
	handle := destination.destinationHandle()
	if handle == nil {
		return ValueState{}, false
	}
	if !d.values.scope.valid() {
		return ValueState{}, false
	}
	if d.values.scope.operation == nil {
		return ValueState{}, false
	}
	var birth destinationRef
	switch identity := handle.currentIdentity().(type) {
	case acceptedDestinationIdentity:
		if !d.values.scope.includes(identity.scope) || !identity.id.present() {
			return ValueState{}, false
		}
		birth = identity.birth
	case stagedDestinationIdentity:
		birth = identity.ref
	default:
		return ValueState{}, false
	}
	if !birth.valid() {
		return ValueState{}, false
	}
	state, ok := d.values.states[birth]
	return state, ok
}

func dependencyDescriptors(input []Dependency) ([]destinationDependency, bool) {
	result := make([]destinationDependency, len(input))
	for i, dependency := range input {
		if dependency == nil {
			return nil, false
		}
		handle, optional := dependency.dependencyTarget()
		if handle == nil {
			return nil, false
		}
		result[i] = destinationDependency{
			handle:   handle,
			optional: optional,
		}
	}
	return result, true
}

func (d *declarationDraft) freezeDependencies(pending []destinationDependency) ([]authoringDestinationDependency, bool) {
	result := make([]authoringDestinationDependency, len(pending))
	for index, dependency := range pending {
		relation, ok := d.captureDestination(dependency.handle)
		if !ok {
			return nil, false
		}
		result[index] = authoringDestinationDependency{
			destination: relation,
			optional:    dependency.optional,
		}
	}
	return result, true
}

type destinationAcceptanceResolver interface {
	ValueID(identity destinationIdentity) (ValueID, bool)
}

func resolveDestinationDependencies(dependencies []authoringDestinationDependency, resolver destinationAcceptanceResolver) ([]dependencyRequirement, bool) {
	if resolver == nil {
		return nil, len(dependencies) == 0
	}
	result := make([]dependencyRequirement, 0, len(dependencies))
	seen := make(map[ValueID]struct{}, len(dependencies))
	for _, dependency := range dependencies {
		id, ok := resolver.ValueID(dependency.destination)
		if !ok || !id.present() {
			return nil, false
		}
		if _, duplicate := seen[id]; duplicate {
			return nil, false
		}
		seen[id] = struct{}{}
		requirement := acceptDependencyRequirement(id, dependency.optional)
		result = append(result, requirement)
	}
	return result, true
}

type authoringDestinationDependency struct {
	destination destinationIdentity
	optional    bool
}

func dependencyOrdinal(index int) uint64 {
	if index < 0 {
		panic("application: negative dependency index")
	}
	return uint64(index) + 1
}

func requireDependencyScope(scope identityScope, m *model) {
	if !scope.valid() {
		panic("cli: invalid dependency view scope")
	}
	if scope.operation == nil {
		panic("cli: invalid dependency view scope")
	}
	if !m.Valid() {
		panic("cli: invalid dependency view scope")
	}
}

func (v *valueAnalysis) requirementsReady(requirements []dependencyRequirement) bool {
	for _, requirement := range requirements {
		resolution, ok := v.Destinations[requirement.destination]
		if !dependencyRequirementReady(requirement, resolution, ok) {
			return false
		}
	}
	return true
}

func (v *valueAnalysis) dependencyView(scope identityScope, m *model, authorized []ValueID) Dependencies {
	snapshot := &dependencyValues{
		scope: scope,
	}
	records := make([]destinationRecord, 0, len(authorized))
	for _, id := range authorized {
		resolution, present := v.Destinations[id]
		resolved := present && resolution.State == destinationStateResolved
		record, exists := m.Destination(id)
		if !exists {
			if resolved {
				panic("cli: resolved dependency destination is absent from effective model")
			}
			continue
		}
		records = append(records, record)
		if !resolved {
			continue
		}
		definition, exists := record.Definition()
		if !exists {
			panic("cli: resolved dependency destination has no definition")
		}
		detached, ok := definition.Snapshot(resolution.Value)
		if !ok {
			panic("cli: resolved dependency value failed canonical snapshot")
		}
		if !record.birth.valid() {
			continue
		}
		if snapshot.byDestination == nil {
			snapshot.byDestination = make(map[destinationRef]dependencyValue, len(authorized))
		}
		snapshot.byDestination[record.birth] = dependencyValue{
			value:    detached,
			snapshot: definition.Snapshot,
		}
	}
	for _, record := range records {
		snapshot.captureState(record, *v)
	}
	view := Dependencies{
		values: snapshot,
	}
	return view
}

func (v *valueAnalysis) dependencyHistories(scope identityScope, m *model, requirements []dependencyRequirement) Dependencies {
	snapshot := &dependencyValues{
		scope: scope,
	}
	for _, requirement := range requirements {
		record, exists := m.Destination(requirement.destination)
		if !exists {
			continue
		}
		snapshot.captureState(record, *v)
	}
	view := Dependencies{
		values: snapshot,
	}
	return view
}

func (d *dependencyValues) captureState(record destinationRecord, values valueAnalysis) {
	state, ok := prepareValueState(record, values)
	if !ok {
		return
	}
	if !record.birth.valid() {
		return
	}
	if d.states == nil {
		d.states = make(map[destinationRef]ValueState)
	}
	d.states[record.birth] = state
}

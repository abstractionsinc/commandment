package cli

import "slices"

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

func (v *valueAnalysis) population(model *model, node valueSettlementNode, plans []valueCandidatePlan, active bool) *settlementPopulation {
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
		population.prerequisites = append(population.prerequisites, v.Destinations[pre].population)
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

func (v *valueAnalysis) remove(id ValueID) {
	prior, exists := v.Destinations[id]
	if exists {
		for _, candidate := range prior.Candidates {
			delete(v.Candidates, candidate)
		}
		delete(v.Destinations, id)
	}
	discard := func(issue valueIssue) bool {
		return issue.Destination == id
	}
	v.Issues = slices.DeleteFunc(v.Issues, discard)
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

package cli

import (
	"cmp"
	"slices"
	"strconv"
)

type inspectionCandidateProjection struct {
	owner *valueCandidateSequence
	ids   map[valueCandidateRef]ValueCandidateID
}

func (v *valueAnalysis) candidateProjection() inspectionCandidateProjection {
	refs := make([]valueCandidateRef, 0, len(v.Candidates))
	var owner *valueCandidateSequence
	for ref, candidate := range v.Candidates {
		if !ref.valid() || candidate.Meta.ID != ref {
			panic("cli: invalid value candidate analysis reference")
		}
		if owner == nil {
			owner = ref.owner
		} else if owner != ref.owner {
			panic("cli: value candidate analysis crosses snapshots")
		}
		refs = append(refs, ref)
	}
	compareRefs := func(left, right valueCandidateRef) int { return cmp.Compare(left.index, right.index) }
	slices.SortFunc(refs, compareRefs)
	projection := inspectionCandidateProjection{
		owner: owner,
		ids:   make(map[valueCandidateRef]ValueCandidateID, len(refs)),
	}
	for index, ref := range refs {
		if index > 0 && refs[index-1].index == ref.index {
			panic("cli: duplicate value candidate analysis reference")
		}
		projection.ids[ref] = ValueCandidateID(index + 1)
	}
	return projection
}

func (p inspectionCandidateProjection) id(ref valueCandidateRef) ValueCandidateID {
	if !ref.valid() {
		panic("cli: invalid inspection value candidate reference")
	}
	if p.owner == nil {
		panic("cli: invalid inspection value candidate reference")
	}
	if ref.owner != p.owner {
		panic("cli: invalid inspection value candidate reference")
	}
	id, ok := p.ids[ref]
	if !ok {
		panic("cli: inspection value candidate reference cannot resolve")
	}
	return id
}

// projectValueAnalysis detaches the canonical operation-local resolution graph
// into the frozen public Inspection representation. It never retains typed
// application storage or executable callbacks. A false return means the
// private operation knows that some selected value fact cannot yet be
// represented exactly by this projection; callers must preserve Incomplete
// rather than manufacturing Unknown state.
func projectValueAnalysis(result *Inspection, model *model, analysis valueAnalysis) bool {
	projection := analysis.candidateProjection()
	complete := !analysis.Unsupported
	// Declaration membership and support identities were selected before
	// projection. Inactive alternatives are not runtime observations.
	included := make(map[ValueID]struct{})
	for _, command := range result.Commands {
		for _, id := range command.Values {
			included[id] = struct{}{}
		}
		for _, id := range command.Facts {
			included[id] = struct{}{}
		}
	}
	for id := range result.Values {
		included[id] = struct{}{}
	}
	for id := range result.Facts {
		included[id] = struct{}{}
	}
	for destination, resolved := range analysis.Destinations {
		if _, ok := included[destination]; !ok {
			continue
		}
		record, ok := model.Destination(destination)
		if !ok {
			complete = false
			continue
		}
		value, present, projected := projectDestinationValue(record, resolved)
		if !present {
			complete = false
			continue
		}
		if !projected {
			complete = false
		}
		projection.references(&value, resolved)
		result.Values[value.ID] = value
	}

	for _, observed := range analysis.Candidates {
		if _, ok := included[observed.Meta.Destination]; !ok {
			continue
		}
		record, ok := model.Destination(observed.Meta.Destination)
		if !ok {
			complete = false
			continue
		}
		candidate, ok := observed.project(record)
		if !ok {
			complete = false
			continue
		}
		candidate.ID = projection.id(observed.Meta.ID)
		candidate.SuppressedBy = projection.referenceIDs(observed.Meta.SuppressedBy)
		candidate.ConflictsWith = projection.referenceIDs(observed.Meta.ConflictsWith)
		result.ValueCandidates[candidate.ID] = candidate
	}
	return complete
}

// projectDestinationValue owns the detached public representation of exactly one
// resolved destination. present reports whether enough semantic declaration
// state exists to name the value; complete reports whether every observable
// value fact could be represented without approximation.
func projectDestinationValue(record destinationRecord, resolved destinationResolution) (ValueInspection, bool, bool) {
	definition, ok := record.Definition()
	if !ok {
		return ValueInspection{}, false, false
	}
	definitionKind := definition.Kind()
	kind, ok := projectValueDestinationKind(definitionKind)
	if !ok {
		return ValueInspection{}, false, false
	}
	semanticType, hasType := definition.ValueType()
	resolutionState := publicResolutionState(resolved.State)
	blockedBy := slices.Clone(resolved.BlockedBy)
	value := ValueInspection{
		ID:        record.meta.id,
		Kind:      kind,
		HasType:   hasType,
		State:     resolutionState,
		Sensitive: record.sensitive || resolved.Sensitive,
		BlockedBy: blockedBy,
	}
	if hasType {
		value.Type = semanticType
	}
	for _, producer := range resolved.Producers {
		producerInspection := projectValueProducer(producer)
		value.Producers = append(value.Producers, producerInspection)
	}
	complete := true
	if resolved.State != destinationStateResolved {
		return value, true, true
	}

	switch definition.Kind() {
	case destinationKindScalar,
		destinationKindOpaque,
		destinationKindDerived,
		destinationKindOptionalDerived,
		destinationKindFactRequired,
		destinationKindFactResolved:
		representation, ok := definition.representation(resolved.Value, value.Sensitive)
		if !ok {
			complete = false
		} else {
			value.Representation = representation
		}
	case destinationKindSequence, destinationKindKeyed:
	default:
		complete = false
	}
	return value, true, complete
}

// references adds the Inspection-only candidate graph
// to the destination value; the ValueState snapshot retains its own private
// candidate identities rather than projecting these public IDs.
func (p inspectionCandidateProjection) references(value *ValueInspection, resolved destinationResolution) {
	value.Candidates = p.referenceIDs(resolved.Candidates)
	value.Contributors = p.referenceIDs(resolved.Contributors)
	if resolved.State != destinationStateResolved {
		return
	}
	for _, ref := range resolved.Elements {
		candidate := p.id(ref.Candidate)
		value.Elements = append(value.Elements, ValueElementReference{
			Candidate: candidate,
			Index:     ref.Index,
		})
	}
	for _, ref := range resolved.Entries {
		candidate := p.id(ref.Candidate)
		value.Entries = append(value.Entries, ValueEntryReference{
			Candidate: candidate,
			Index:     ref.Index,
		})
	}
}

func (o valueCandidateObservation) representation(definition destinationDefinition, sensitive bool) (*ValueRepresentation, bool) {
	if !o.HasTokenRepresentation {
		return definition.representation(o.Value, sensitive)
	}
	if sensitive {
		representation := &ValueRepresentation{
			Kind:     ValueRepresentationTokens,
			Redacted: true,
		}
		return representation, true
	}
	representation := &ValueRepresentation{
		Kind:   ValueRepresentationTokens,
		Tokens: append([]string(nil), o.TokenRepresentation...),
	}
	return representation, true
}

func projectValueProducer(producer producerObservation) ValueProducerInspection {
	outcome := publicProducerOutcome(producer.Outcome)
	origins := slices.Clone(producer.Origins)
	dependencies := slices.Clone(producer.Dependencies)
	blockedBy := slices.Clone(producer.BlockedBy)
	inspection := ValueProducerInspection{
		Kind:         producer.ProducerKind,
		Tier:         producer.Tier,
		Outcome:      outcome,
		Sensitive:    producer.Sensitive,
		Origins:      origins,
		Dependencies: dependencies,
		BlockedBy:    blockedBy,
	}

	return inspection
}

func (o valueCandidateObservation) project(record destinationRecord) (ValueCandidateInspection, bool) {
	definition, ok := record.Definition()
	if !ok {
		return ValueCandidateInspection{}, false
	}
	meta := o.Meta
	sensitive := record.sensitive || meta.Sensitive
	contribution := publicCandidateContribution(meta.Shape)
	declaration := publicCandidateDeclaration(o.Declaration)
	origins := slices.Clone(meta.Origins)
	candidate := ValueCandidateInspection{
		Provider:      o.Provider,
		DomainEntry:   o.DomainEntry,
		Destination:   meta.Destination,
		ProducerIndex: o.ProducerIndex,
		Disposition:   meta.Disposition,
		Contribution:  contribution,
		Declaration:   declaration,
		Origins:       origins,
		Sensitive:     sensitive,
		Suppression:   meta.Suppression,
	}
	if !sensitive && o.Provider.present() {
		candidate.SourceKey = singleProviderSourceAnnotation(o.BatchSource.annotations, sourceAnnotationKindKey)
		candidate.SourceLocation = singleProviderSourceAnnotation(o.BatchSource.annotations, sourceAnnotationKindLocation)
	}

	switch definition.Kind() {
	case destinationKindScalar,
		destinationKindOpaque,
		destinationKindDerived,
		destinationKindOptionalDerived,
		destinationKindFactRequired,
		destinationKindFactResolved:
		if o.HasInput {
			candidate.Input = projectValueInput(o.Input, sensitive)
		}
		if o.HasValue {
			representation, ok := o.representation(definition, sensitive)
			if !ok {
				return ValueCandidateInspection{}, false
			}
			candidate.Representation = representation
		}
	case destinationKindSequence:
		language, ok := definition.Language()
		if !ok {
			return ValueCandidateInspection{}, false
		}
		for _, element := range o.Elements {
			component, ok := projectValueComponent(language, element, record.sensitive || element.Sensitive)
			if !ok {
				return ValueCandidateInspection{}, false
			}
			candidate.Elements = append(candidate.Elements, component)
		}
	case destinationKindKeyed:
		if o.HasInput && len(o.Entries) == 0 {
			candidate.Input = projectValueInput(o.Input, sensitive)
		}
		language, ok := definition.KeyedLanguage()
		if !ok {
			return ValueCandidateInspection{}, false
		}
		for _, observedEntry := range o.Entries {
			key, ok := projectValueComponent(language.key, observedEntry.Key, record.sensitive || observedEntry.Key.Sensitive)
			if !ok {
				return ValueCandidateInspection{}, false
			}
			value, ok := projectValueComponent(language.value, observedEntry.Value, record.sensitive || observedEntry.Value.Sensitive)
			if !ok {
				return ValueCandidateInspection{}, false
			}
			candidate.Entries = append(candidate.Entries, ValueEntryInspection{
				Key:   key,
				Value: value,
			})
		}
	default:
		return ValueCandidateInspection{}, false
	}
	return candidate, true
}

func projectValueComponent(language valueLanguage, observed valueCandidateComponentObservation, sensitive bool) (ValueComponentInspection, bool) {
	origins := slices.Clone(observed.Origins)
	component := ValueComponentInspection{
		DomainEntry: observed.DomainEntry,
		Origins:     origins,
		Sensitive:   sensitive,
	}
	if observed.HasInput {
		component.Input = projectValueInput(observed.Input, sensitive)
	}
	if observed.HasValue {
		if sensitive {
			component.Representation = &ValueRepresentation{
				Kind:     ValueRepresentationText,
				Redacted: true,
			}
			return component, true
		}
		text, err := language.Format(observed.Value)
		if err != nil {
			return ValueComponentInspection{}, false
		}
		component.Representation = &ValueRepresentation{
			Kind: ValueRepresentationText,
			Text: text,
		}
	}
	return component, true
}

func (d destinationDefinition) representation(value any, sensitive bool) (*ValueRepresentation, bool) {
	if sensitive {
		representation := &ValueRepresentation{
			Kind:     ValueRepresentationText,
			Redacted: true,
		}
		return representation, true
	}
	if language, ok := d.Language(); ok {
		text, err := language.Format(value)
		if err != nil {
			return nil, false
		}
		representation := &ValueRepresentation{
			Kind: ValueRepresentationText,
			Text: text,
		}
		return representation, true
	}
	if valueType, ok := d.ValueType(); ok && valueType.Kind == ValueKindCount {
		count, ok := value.(int)
		if !ok {
			return nil, false
		}
		countText := strconv.Itoa(count)
		representation := &ValueRepresentation{
			Kind: ValueRepresentationText,
			Text: countText,
		}
		return representation, true
	}
	// Opaque, derived, and fact destinations can carry typed runtime values while
	// deliberately owning no public CLI value language. Absence of a detached
	// representation is complete semantic truth, not a projection failure.
	switch d.Kind() {
	case destinationKindOpaque,
		destinationKindDerived,
		destinationKindOptionalDerived,
		destinationKindFactRequired,
		destinationKindFactResolved:
		return nil, true
	default:
		return nil, false
	}
}

func projectValueInput(text string, sensitive bool) *ValueInputInspection {
	if sensitive {
		inspection := &ValueInputInspection{
			Redacted: true,
		}
		return inspection
	}
	inspection := &ValueInputInspection{
		Text: text,
	}
	return inspection
}

func publicProducerOutcome(outcome producerOutcome) ValueProducerOutcome {
	switch outcome {
	case producerOutcomeInactive:
		return ValueProducerOutcomeInactive
	case producerOutcomeSkipped:
		return ValueProducerOutcomeSkipped
	case producerOutcomeOmitted:
		return ValueProducerOutcomeOmitted
	case producerOutcomeContributed:
		return ValueProducerOutcomeContributed
	case producerOutcomeFailed:
		return ValueProducerOutcomeFailed
	case producerOutcomeBlocked:
		return ValueProducerOutcomeBlocked
	default:
		return ValueProducerOutcomeUnknown
	}
}

func publicResolutionState(state analysisDestinationState) ResolutionState {
	switch state {
	case destinationStateInactive:
		return ResolutionStateInactive
	case destinationStateAbsent:
		return ResolutionStateAbsent
	case destinationStateResolved:
		return ResolutionStateResolved
	case destinationStateFailed:
		return ResolutionStateFailed
	case destinationStateBlocked:
		return ResolutionStateBlocked
	default:
		return ResolutionStateUnknown
	}
}

func publicCandidateContribution(shape contributionShape) ValueCandidateContribution {
	switch shape {
	case contributionShapeWhole:
		return ValueCandidateContributionWhole
	case contributionShapeSequenceSegment:
		return ValueCandidateContributionSequenceSegment
	case contributionShapeKeyedEntry:
		return ValueCandidateContributionKeyedEntry
	case contributionShapeKeyedReplacement:
		return ValueCandidateContributionKeyedReplacement
	default:
		return ValueCandidateContributionUnknown
	}
}

func (p inspectionCandidateProjection) referenceIDs(refs []valueCandidateRef) []ValueCandidateID {
	result := make([]ValueCandidateID, len(refs))
	for i, ref := range refs {
		result[i] = p.id(ref)
	}
	return result
}

// Attach participant relationships only after the final diagnostic order and
// retention have been selected. The exact owned failure, not the issue's
// position in a settlement snapshot, identifies its retained diagnostics.
func attachValueDiagnostics(result *Inspection, state *branch, analysis valueAnalysis, retained map[diagnosticOccurrence]diagnosticRange) {
	projection := analysis.candidateProjection()
	for _, issue := range analysis.Issues {
		if issue.Kind == valueIssueUnsupported || issue.Kind == valueIssueProducerBlocked {
			continue
		}
		valueID := issue.Destination
		observation := state.valueFailureObservation(issue, analysis)
		failure := state.valueFailures.find(valueID, observation)
		if failure == nil {
			continue
		}
		indexes, ok := retained[failure.occurrence()]
		if !ok {
			continue
		}
		attachValueIssueDiagnostics(result, projection, issue, indexes)
	}
}

// The ordinary value phase publishes a single ordered payload. Its issue
// ranges need no cross-payload rebasing.
func applyValueDiagnostics(result *Inspection, operation *invocation, model *model, analysis valueAnalysis) ([]Diagnostic, bool) {
	projection := analysis.candidateProjection()
	attach := func(issue valueIssue, span diagnosticRange) {
		attachValueIssueDiagnostics(result, projection, issue, span)
	}
	return valueDiagnostics(operation, operation.analysis, model, analysis, attach)
}

func attachValueIssueDiagnostics(result *Inspection, projection inspectionCandidateProjection, issue valueIssue, indexes diagnosticRange) {
	valueID := issue.Destination
	for index := indexes.start; index < indexes.end; index++ {
		if value, ok := result.Values[valueID]; ok {
			value.DiagnosticIndexes = attachDiagnosticIndex(value.DiagnosticIndexes, index)
			result.Values[valueID] = value
		}
		for _, participant := range issue.participants {
			attachValueIssueParticipant(result, valueID, projection, participant, index)
		}
	}
}

func attachDiagnosticIndex(indexes []int, index int) []int {
	if len(indexes) != 0 && indexes[len(indexes)-1] == index {
		return indexes
	}
	return append(indexes, index)
}

func attachValueIssueParticipant(result *Inspection, valueID ValueID, projection inspectionCandidateProjection, participant valueIssueParticipant, index int) {
	attachValueCandidateParticipant(result, projection, participant, index)
	value, ok := result.Values[valueID]
	if ok && participant.producer >= 0 && participant.producer < len(value.Producers) {
		producer := &value.Producers[participant.producer]
		producer.DiagnosticIndexes = attachDiagnosticIndex(producer.DiagnosticIndexes, index)
		result.Values[valueID] = value
	}
}

// attachValueCandidateParticipant attributes one diagnostic to the exact
// component observation named by a value issue participant.
func attachValueCandidateParticipant(result *Inspection, projection inspectionCandidateProjection, participant valueIssueParticipant, index int) {
	if !participant.candidate.valid() {
		return
	}
	id := projection.id(participant.candidate)
	candidate, ok := result.ValueCandidates[id]
	if !ok {
		return
	}
	candidate.DiagnosticIndexes = attachDiagnosticIndex(candidate.DiagnosticIndexes, index)
	site := participant.component
	switch site.role {
	case componentScalar:
		// A scalar contribution attaches directly to the candidate.
	case componentElement:
		if site.index < len(candidate.Elements) {
			item := &candidate.Elements[site.index]
			item.DiagnosticIndexes = attachDiagnosticIndex(item.DiagnosticIndexes, index)
		}
	case componentKey, componentValue:
		if site.index < len(candidate.Entries) {
			item := &candidate.Entries[site.index].Key
			if site.role == componentValue {
				item = &candidate.Entries[site.index].Value
			}
			item.DiagnosticIndexes = attachDiagnosticIndex(item.DiagnosticIndexes, index)
		}
	}
	result.ValueCandidates[id] = candidate
}

func inspectValueRecord(id ValueID, declared ValueReference, supporting bool) ValueInspection {
	state := ResolutionStateUnknown
	if supporting {
		state = ResolutionStateInactive
	}
	value := ValueInspection{
		ID:        id,
		Kind:      declared.Kind,
		HasType:   declared.HasType,
		Type:      declared.Type,
		Sensitive: declared.Sensitive,
		State:     state,
	}
	return value
}

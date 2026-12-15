package cli

import (
	"context"
	"slices"
)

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

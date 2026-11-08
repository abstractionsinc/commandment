package cli

// ValueProducerKind classifies the semantic producer that created a value candidate. A
// resolved aggregate may have several contributing producer kinds, so producer-kind truth remains on
// producer/candidate history rather than one aggregate ValueState classifier.
type ValueProducerKind uint8

func (kind ValueProducerKind) valid() bool {
	return kind >= ValueProducerKindFlag && kind <= ValueProducerKindDerived
}

const (
	// ValueProducerKindUnknown is the zero value and does not identify a producer kind.
	ValueProducerKindUnknown ValueProducerKind = iota
	// ValueProducerKindFlag identifies explicit input from a flag.
	ValueProducerKindFlag
	// ValueProducerKindArgument identifies explicit input from a positional argument.
	ValueProducerKindArgument
	// ValueProducerKindRemainder identifies input captured by an argument remainder.
	ValueProducerKindRemainder
	// ValueProducerKindPassThrough identifies input captured by a pass-through destination.
	ValueProducerKindPassThrough
	// ValueProducerKindShortcutDefault identifies a fallback default contributed by a command shortcut.
	ValueProducerKindShortcutDefault
	// ValueProducerKindEnvironment identifies a candidate produced from the invocation environment snapshot.
	ValueProducerKindEnvironment
	// ValueProducerKindInvocationDefault identifies a candidate supplied by an invocation DefaultProvider.
	ValueProducerKindInvocationDefault
	// ValueProducerKindComputedDefault identifies a candidate produced by a declared computed default.
	ValueProducerKindComputedDefault
	// ValueProducerKindStaticDefault identifies a candidate from a declared static default.
	ValueProducerKindStaticDefault
	// ValueProducerKindInitial identifies a destination initial value.
	ValueProducerKindInitial
	// ValueProducerKindSuppliedFact identifies a fact supplied through invocation fact supply.
	ValueProducerKindSuppliedFact
	// ValueProducerKindResolvedFact identifies a fact produced by declared fact resolution.
	ValueProducerKindResolvedFact
	// ValueProducerKindDerived identifies a value produced by declared derivation.
	ValueProducerKindDerived
)

// ResolutionTier classifies candidate precedence for value resolution. It is distinct
// from ValueProducerKind: kind describes the producer, while tier describes precedence.
type ResolutionTier uint8

const (
	// ResolutionTierUnknown is the zero value and does not identify precedence.
	ResolutionTierUnknown ResolutionTier = iota
	// ResolutionTierExplicit is the highest explicit invocation-input precedence tier.
	ResolutionTierExplicit
	// ResolutionTierShortcutDefault is the command-shortcut fallback-default tier.
	ResolutionTierShortcutDefault
	// ResolutionTierEnvironment is the tier populated from the invocation environment snapshot.
	ResolutionTierEnvironment
	// ResolutionTierInvocationDefault is the tier populated by invocation DefaultProviders.
	ResolutionTierInvocationDefault
	// ResolutionTierComputedDefault is the declared computed-default tier.
	ResolutionTierComputedDefault
	// ResolutionTierStaticDefault is the declared static-default tier.
	ResolutionTierStaticDefault
	// ResolutionTierInitial is the destination initial-value tier.
	ResolutionTierInitial
)

// ValueProducerOutcome records what happened when one producer participated in
// resolution, including inactivity, omission, contribution, failure, and blocking.
type ValueProducerOutcome uint8

const (
	// ValueProducerOutcomeUnknown is the zero value and records no producer outcome.
	ValueProducerOutcomeUnknown ValueProducerOutcome = iota
	// ValueProducerOutcomeInactive means the producer was not active for the resolved.
	ValueProducerOutcomeInactive
	// ValueProducerOutcomeSkipped means analysis intentionally skipped producer evaluation.
	ValueProducerOutcomeSkipped
	// ValueProducerOutcomeOmitted means the producer evaluated successfully but emitted no candidate.
	ValueProducerOutcomeOmitted
	// ValueProducerOutcomeContributed means the producer emitted one or more semantic contributions, including valid empty aggregate contribution where applicable.
	ValueProducerOutcomeContributed
	// ValueProducerOutcomeFailed means producer evaluation failed.
	ValueProducerOutcomeFailed
	// ValueProducerOutcomeBlocked means the producer could not proceed because required semantic state was blocked.
	ValueProducerOutcomeBlocked
)

// ResolutionState records the finalized state of one destination: inactive, absent,
// resolved, failed, or blocked. Unknown is reserved for insufficient/unavailable state.
type ResolutionState uint8

const (
	// ResolutionStateUnknown is the zero value and represents unavailable or insufficient state.
	ResolutionStateUnknown ResolutionState = iota
	// ResolutionStateInactive means the destination did not participate in the effective.
	ResolutionStateInactive
	// ResolutionStateAbsent means the destination was active but resolved to semantic absence.
	ResolutionStateAbsent
	// ResolutionStateResolved means resolution produced a finalized value.
	ResolutionStateResolved
	// ResolutionStateFailed means resolution failed.
	ResolutionStateFailed
	// ResolutionStateBlocked means resolution could not proceed because prerequisite semantic state was blocked.
	ResolutionStateBlocked
)

// ValueCandidateDisposition records a candidate's terminal role in canonical value
// history. It distinguishes effective, no-effect, suppressed, conflicting, rejected,
// and unresolved candidates rather than flattening them into selected/not-selected.
type ValueCandidateDisposition uint8

const (
	// ValueCandidateDispositionUnknown is the zero value and records no terminal candidate disposition.
	ValueCandidateDispositionUnknown ValueCandidateDisposition = iota
	// ValueCandidateDispositionEffective means the candidate contributes to the finalized result.
	ValueCandidateDispositionEffective
	// ValueCandidateDispositionNoEffect means a successful candidate had no semantic effect, such as an empty segment contribution.
	ValueCandidateDispositionNoEffect
	// ValueCandidateDispositionSuppressed means precedence or another semantic rule prevented the candidate from taking effect.
	ValueCandidateDispositionSuppressed
	// ValueCandidateDispositionConflicting means the candidate participates in a semantic conflict.
	ValueCandidateDispositionConflicting
	// ValueCandidateDispositionRejected means the candidate itself was invalid and rejected.
	ValueCandidateDispositionRejected
	// ValueCandidateDispositionUnresolved records terminal candidate history after resolution failed elsewhere; it is distinct from Unknown.
	ValueCandidateDispositionUnresolved
)

// ValueProducer is detached producer history for a ValueState. Origins and Sensitive
// preserve producer-level provenance/redaction, and Outcome records whether the
// producer actually contributed or failed/blocked/omitted.
type ValueProducer struct {
	Kind      ValueProducerKind
	Tier      ResolutionTier
	Outcome   ValueProducerOutcome
	Sensitive bool
	Origins   []InputOriginID
}

// ValueCandidate is a detached view of one retained candidate in canonical candidate
// order. It preserves disposition, contribution granularity, provenance, declaration
// identity, relationships, and redaction without exposing mutable configuration. Values
// referring to the same candidate in the same detached ValueState snapshot compare equal;
// comparison does not define semantic equality across distinct snapshots.
type ValueCandidate struct {
	id       valueCandidateRef
	snapshot *valueStateSnapshot
}

// ValueState is finalized detached observational state for one destination. Its zero
// value is unavailable/unknown. It never aliases execution configuration; sensitivity
// and candidate/provenance history remain valid even after application code mutates
// handed-off configuration.
type ValueState struct {
	_        [0]func()
	snapshot *valueStateSnapshot
}

// State returns the destination's finalized ResolutionState, or Unknown for a zero
// or unavailable ValueState.
func (state ValueState) State() ResolutionState {
	if state.snapshot == nil {
		return ResolutionStateUnknown
	}
	return state.snapshot.value.State
}

// Candidates returns retained candidates in canonical candidate order.
func (state ValueState) Candidates() []ValueCandidate {
	if state.snapshot == nil {
		return nil
	}
	return state.snapshot.candidatesFor(state.snapshot.candidateOrder)
}

// Contributors returns, in canonical order, the candidates that compose the resolved
// result. Aggregate values may have more than one contributor.
func (state ValueState) Contributors() []ValueCandidate {
	if state.snapshot == nil {
		return nil
	}
	return state.snapshot.candidatesFor(state.snapshot.contributors)
}

// Producers returns detached producer history in canonical producer order.
func (state ValueState) Producers() []ValueProducer {
	if state.snapshot == nil {
		return nil
	}
	result := make([]ValueProducer, len(state.snapshot.value.Producers))
	for i, producer := range state.snapshot.value.Producers {
		result[i] = ValueProducer{
			Kind:      producer.Kind,
			Tier:      producer.Tier,
			Outcome:   producer.Outcome,
			Sensitive: producer.Sensitive,
			Origins:   append([]InputOriginID(nil), producer.Origins...),
		}
	}
	return result
}

// Representation returns the destination's canonical detached value representation when
// available. The representation is semantic text/tokens, never arbitrary application memory.
func (state ValueState) Representation() (ValueRepresentation, bool) {
	if state.snapshot == nil || state.snapshot.value.Representation == nil {
		return ValueRepresentation{}, false
	}
	representation := *state.snapshot.value.Representation
	representation.Tokens = append([]string(nil), representation.Tokens...)
	return representation, true
}

// Sensitive reports whether the effective destination value is protected by the
// frontend redaction contract. It does not imply encryption or restrict application
// access to its own configuration.
func (state ValueState) Sensitive() bool {
	return state.snapshot != nil && state.snapshot.value.Sensitive
}

// ProducerKind returns the candidate producer kind, or ValueProducerKindUnknown when the
// candidate is unavailable.
func (candidate ValueCandidate) ProducerKind() ValueProducerKind {
	value, ok := candidate.inspection()
	if !ok || value.ProducerIndex < 0 || value.ProducerIndex >= len(candidate.snapshot.value.Producers) {
		return ValueProducerKindUnknown
	}
	return candidate.snapshot.value.Producers[value.ProducerIndex].Kind
}

// Tier returns the candidate producer's ResolutionTier, or ResolutionTierUnknown when
// the candidate is unavailable.
func (candidate ValueCandidate) Tier() ResolutionTier {
	value, ok := candidate.inspection()
	if !ok || value.ProducerIndex < 0 || value.ProducerIndex >= len(candidate.snapshot.value.Producers) {
		return ResolutionTierUnknown
	}
	return candidate.snapshot.value.Producers[value.ProducerIndex].Tier
}

// Disposition returns the candidate's terminal resolution disposition.
func (candidate ValueCandidate) Disposition() ValueCandidateDisposition {
	value, _ := candidate.inspection()
	return value.Disposition
}

// Contribution returns the explicit contribution granularity represented by the
// candidate; it is not inferred from the Go container shape.
func (candidate ValueCandidate) Contribution() ValueCandidateContribution {
	value, _ := candidate.inspection()
	return value.Contribution
}

// Declaration returns the producer declaration identity when one exists. It is
// distinct from domain-entry match identity and candidate-local identity.
func (candidate ValueCandidate) Declaration() DeclarationIdentity {
	value, _ := candidate.inspection()
	return value.Declaration
}

// Sensitive reports whether this candidate is protected by the frontend redaction
// contract.
func (candidate ValueCandidate) Sensitive() bool {
	value, _ := candidate.inspection()
	return value.Sensitive
}

// InputSource returns the artifact-local source that directly produced this candidate,
// when the candidate has one.
func (candidate ValueCandidate) InputSource() (InputSourceID, bool) {
	if candidate.snapshot == nil {
		return InputSourceID{}, false
	}
	value, ok := candidate.snapshot.candidateSources[candidate.id]
	return value, ok
}

// Origins returns the candidate's provenance origins in canonical order.
func (candidate ValueCandidate) Origins() []InputOriginID {
	value, _ := candidate.inspection()
	return append([]InputOriginID(nil), value.Origins...)
}

// Input returns retained source text only when it is present and not redacted. A
// protected or absent representation returns ok=false rather than a placeholder secret.
func (candidate ValueCandidate) Input() (string, bool) {
	value, ok := candidate.inspection()
	if !ok || value.Input == nil || value.Input.Redacted {
		return "", false
	}
	return value.Input.Text, true
}

// InputRedacted reports that source text exists but was intentionally withheld by the
// redaction contract.
func (candidate ValueCandidate) InputRedacted() bool {
	value, _ := candidate.inspection()
	return value.Input != nil && value.Input.Redacted
}

// Representation returns the candidate's canonical detached value representation when
// available. The representation is semantic text/tokens, not replay argv or arbitrary
// application memory.
func (candidate ValueCandidate) Representation() (ValueRepresentation, bool) {
	value, ok := candidate.inspection()
	if !ok || value.Representation == nil {
		return ValueRepresentation{}, false
	}
	representation := *value.Representation
	representation.Tokens = append([]string(nil), representation.Tokens...)
	return representation, true
}

// DomainEntry returns the finite-domain entry matched by this candidate, if any.
func (candidate ValueCandidate) DomainEntry() ValueDomainEntryID {
	value, _ := candidate.inspection()
	return value.DomainEntry
}

// Suppression returns structured information explaining why a suppressed candidate
// did not become effective.
func (candidate ValueCandidate) Suppression() ValueCandidateSuppression {
	value, _ := candidate.inspection()
	return value.Suppression
}

// SuppressedBy returns suppressing candidates in their recorded deterministic order.
func (candidate ValueCandidate) SuppressedBy() []ValueCandidate {
	if _, ok := candidate.inspection(); !ok {
		return nil
	}
	return candidate.snapshot.candidatesFor(candidate.snapshot.suppressedBy[candidate.id])
}

// ConflictsWith returns conflicting candidates in their recorded deterministic order.
func (candidate ValueCandidate) ConflictsWith() []ValueCandidate {
	if _, ok := candidate.inspection(); !ok {
		return nil
	}
	return candidate.snapshot.candidatesFor(candidate.snapshot.conflictsWith[candidate.id])
}

type valueStateSnapshot struct {
	value            ValueInspection
	candidateOrder   []valueCandidateRef
	contributors     []valueCandidateRef
	candidates       map[valueCandidateRef]ValueCandidateInspection
	candidateSources map[valueCandidateRef]InputSourceID
	suppressedBy     map[valueCandidateRef][]valueCandidateRef
	conflictsWith    map[valueCandidateRef][]valueCandidateRef
}

func prepareValueState(model *effectiveModel, analysis valueAnalysis, destination ValueID) (ValueState, bool) {
	resolved, ok := analysis.Destinations[destination]
	if !ok {
		return ValueState{}, false
	}
	value, present, complete := projectDestinationValue(model, destination, resolved)
	if !present || !complete {
		return ValueState{}, false
	}

	candidates := make(map[valueCandidateRef]ValueCandidateInspection, len(resolved.Candidates))
	candidateSources := make(map[valueCandidateRef]InputSourceID, len(resolved.Candidates))
	suppressedBy := make(map[valueCandidateRef][]valueCandidateRef, len(resolved.Candidates))
	conflictsWith := make(map[valueCandidateRef][]valueCandidateRef, len(resolved.Candidates))
	for _, ref := range resolved.Candidates {
		observed, ok := analysis.Candidates[ref]
		if !ok || observed.Meta.Destination != destination {
			return ValueState{}, false
		}
		candidate, ok := projectObservedValueCandidate(model, observed, nil)
		if !ok {
			return ValueState{}, false
		}
		candidates[ref] = candidate
		suppressedBy[ref] = append([]valueCandidateRef(nil), observed.Meta.SuppressedBy...)
		conflictsWith[ref] = append([]valueCandidateRef(nil), observed.Meta.ConflictsWith...)
		if observed.InputSource.present() {
			candidateSources[ref] = observed.InputSource
		}
	}
	snapshot := &valueStateSnapshot{
		value:            value,
		candidateOrder:   append([]valueCandidateRef(nil), resolved.Candidates...),
		contributors:     append([]valueCandidateRef(nil), resolved.Contributors...),
		candidates:       candidates,
		candidateSources: candidateSources,
		suppressedBy:     suppressedBy,
		conflictsWith:    conflictsWith,
	}
	state := ValueState{
		snapshot: snapshot,
	}
	return state, true
}

func (snapshot *valueStateSnapshot) candidatesFor(refs []valueCandidateRef) []ValueCandidate {
	result := make([]ValueCandidate, 0, len(refs))
	for _, ref := range refs {
		if _, ok := snapshot.candidates[ref]; ok {
			result = append(result, ValueCandidate{
				id:       ref,
				snapshot: snapshot,
			})
		}
	}
	return result
}

func (candidate ValueCandidate) inspection() (ValueCandidateInspection, bool) {
	if candidate.snapshot == nil {
		return ValueCandidateInspection{}, false
	}
	value, ok := candidate.snapshot.candidates[candidate.id]
	return value, ok
}

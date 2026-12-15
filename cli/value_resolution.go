package cli

import (
	"cmp"
	"errors"
	"slices"
)

type analysisDestinationState uint8

const (
	destinationStateInvalid analysisDestinationState = iota
	destinationStateInactive
	destinationStateAbsent
	destinationStateResolved
	destinationStateFailed
	destinationStateBlocked
)

type contributionShape uint8

const (
	contributionShapeWhole contributionShape = iota + 1
	contributionShapeSequenceSegment
	contributionShapeKeyedEntry
	contributionShapeKeyedReplacement
)

type failedValueComponent struct {
	role  componentRole
	index int
}

type valueCandidateMeta struct {
	failures      []failedValueComponent
	committed     bool
	ProducerIndex int
	ID            valueCandidateRef
	Destination   ValueID
	ProducerKind  ValueProducerKind
	Tier          ResolutionTier
	Order         uint64
	Shape         contributionShape
	Sensitive     bool
	Origins       []InputOriginID
	Disposition   ValueCandidateDisposition
	Suppression   ValueCandidateSuppression
	SuppressedBy  []valueCandidateRef
	ConflictsWith []valueCandidateRef
}

func (m valueCandidateMeta) clone() valueCandidateMeta {
	m.failures = slices.Clone(m.failures)
	m.Origins = append([]InputOriginID(nil), m.Origins...)
	m.SuppressedBy = append([]valueCandidateRef(nil), m.SuppressedBy...)
	m.ConflictsWith = append([]valueCandidateRef(nil), m.ConflictsWith...)
	return m
}

type valueCandidateInput struct {
	deferredProducer bool
	ProducerIndex    int
	ProducerKind     ValueProducerKind
	Tier             ResolutionTier
	Order            uint64
	Sensitive        bool
	Origins          []InputOriginID
}

// candidateMeta reserves result-local identity and detaches origins. Publication
// requires an admitted contribution or a successfully committed producer result.
// Keyed entries may use a derived order and a failing child may own narrower origins.
func (i valueCandidateInput) candidateMeta(analysis *branch, destination ValueID, shape contributionShape, order uint64, origins []InputOriginID) valueCandidateMeta {
	id := analysis.allocateValueCandidateRef()
	detachedOrigins := append([]InputOriginID(nil), origins...)
	meta := valueCandidateMeta{
		committed:     !i.deferredProducer,
		ProducerIndex: i.ProducerIndex,
		ID:            id,
		Destination:   destination,
		ProducerKind:  i.ProducerKind,
		Tier:          i.Tier,
		Order:         order,
		Shape:         shape,
		Sensitive:     i.Sensitive,
		Origins:       detachedOrigins,
		Disposition:   ValueCandidateDispositionUnresolved,
	}
	return meta
}

func validateValueCandidateInput(input valueCandidateInput) {
	if input.ProducerKind == ValueProducerKindUnknown {
		panic("invocation: invalid candidate producer kind/tier")
	}
	if input.Tier == ResolutionTierUnknown {
		panic("invocation: invalid candidate producer kind/tier")
	}
	for _, origin := range input.Origins {
		if !origin.present() {
			panic("invocation: invalid candidate origin")
		}
	}
}

type scalarValueCandidateInput[T any] struct {
	valueCandidateInput

	Evaluate func() (T, error)
}

type scalarValueCandidate[T any] struct {
	meta      valueCandidateMeta
	evaluate  func() (T, error)
	value     T
	err       error
	evaluated bool
}

func (c *scalarValueCandidate[T]) get() (T, error) {
	if !c.evaluated {
		c.evaluated = true
		c.value, c.err = c.evaluate()
		if c.err == nil || exactErrorIdentity(c.err, errDomainContributionMembership) {
			c.meta.committed = true
		}
		c.evaluate = nil
	}
	return c.value, c.err
}

// valueResolutionFailure retains the exact participants selected by one failure decision.
type valueResolutionFailure struct {
	err          error
	participants []valueIssueParticipant
}

func candidateFailureParticipants(meta valueCandidateMeta) []valueIssueParticipant {
	participant := valueIssueParticipant{
		producer: meta.ProducerIndex,
	}
	if !meta.committed {
		return []valueIssueParticipant{participant}
	}
	participant.candidate = meta.ID
	if len(meta.failures) == 0 {
		return []valueIssueParticipant{participant}
	}
	result := make([]valueIssueParticipant, 0, len(meta.failures))
	for _, component := range meta.failures {
		participant.component = component
		result = append(result, participant)
	}
	return result
}

func candidateResolutionFailure(err error, meta valueCandidateMeta) valueResolutionFailure {
	participants := candidateFailureParticipants(meta)
	failure := valueResolutionFailure{
		err:          err,
		participants: participants,
	}
	return failure
}

type scalarResolution[T any] struct {
	participants []valueIssueParticipant
	State        analysisDestinationState
	Value        T
	Sensitive    bool
	Candidates   []valueCandidateMeta
	Err          error
}

func resolveScalar[T any](analysis *branch, destination ValueID, policy duplicateResolutionPolicy, strictTiers bool, inputs []scalarValueCandidateInput[T]) (scalarResolution[T], []scalarValueCandidate[T]) {
	if analysis == nil || !destination.present() {
		panic("invocation: invalid scalar resolver")
	}
	if policy > duplicateResolutionKeepLast {
		panic("invocation: invalid duplicate policy")
	}
	prepared := append([]scalarValueCandidateInput[T](nil), inputs...)
	compare := func(left, right scalarValueCandidateInput[T]) int {
		tier := cmp.Compare(left.Tier, right.Tier)
		order := cmp.Compare(left.Order, right.Order)
		return cmp.Or(tier, order)
	}
	slices.SortStableFunc(prepared, compare)
	candidates := make([]scalarValueCandidate[T], 0, len(prepared))
	var previousTier ResolutionTier
	var previousOrder uint64
	for index, input := range prepared {
		validateValueCandidateInput(input.valueCandidateInput)
		if index > 0 && input.Tier == previousTier && input.Order == previousOrder {
			panic("invocation: duplicate candidate order")
		}
		previousTier, previousOrder = input.Tier, input.Order
		if input.Evaluate == nil {
			panic("invocation: nil candidate evaluator")
		}
		meta := input.candidateMeta(analysis, destination, contributionShapeWhole, input.Order, input.Origins)
		candidates = append(candidates, scalarValueCandidate[T]{
			meta:     meta,
			evaluate: input.Evaluate,
		})
	}
	result := settleScalar(candidates, policy, strictTiers)
	return result, candidates
}

// scalarConflictThreshold is the number of competing present contributions
// that makes same-tier scalar resolution ambiguous.
const scalarConflictThreshold = 2

func settleScalar[T any](candidates []scalarValueCandidate[T], policy duplicateResolutionPolicy, strictTiers bool) scalarResolution[T] {
	if strictTiers {
		if failure := checkScalarTiers(candidates); failure.err != nil {
			return scalarFailure(candidates, failure)
		}
	}
	for start := 0; start < len(candidates); {
		end := scalarTierEnd(candidates, start)
		selected := -1
		group := candidates[start:end]
		switch policy {
		case duplicateResolutionDefault:
			participants, failure := scalarParticipants(group, scalarConflictThreshold)
			if failure.err != nil {
				return scalarFailure(candidates, failure)
			}
			if len(participants) > 1 {
				var suppressors []valueCandidateRef
				for _, i := range participants {
					suppressors = append(suppressors, group[i].meta.ID)
				}
				markScalarConflicts(group, participants)
				for i := end; i < len(candidates); i++ {
					markScalarSuppressed(candidates, i, ValueCandidateSuppressionPrecedence, suppressors...)
				}
				conflict := scalarConflictFailure(group, participants, errSameTierConflict)
				return scalarFailure(candidates, conflict)
			}
			if len(participants) == 1 {
				selected = start + participants[0]
			}
		case duplicateResolutionKeepFirst, duplicateResolutionKeepLast:
			for i := start; i < end; i++ {
				index := i
				if policy == duplicateResolutionKeepLast {
					index = end - 1 - (i - start)
				}
				present, err := scalarContributionPresent(&candidates[index])
				if err != nil {
					failure := candidateResolutionFailure(err, candidates[index].meta)
					return scalarFailure(candidates, failure)
				}
				if present {
					selected = index
					break
				}
			}
		}
		if selected < 0 {
			start = end
			continue
		}
		candidate := &candidates[selected]
		value, err := candidate.get()
		if err != nil {
			candidate.meta.Disposition = ValueCandidateDispositionRejected
		} else {
			candidate.meta.Disposition = ValueCandidateDispositionEffective
		}
		for i := start; i < end; i++ {
			if i == selected {
				continue
			}
			reason := ValueCandidateSuppressionKeepFirst
			if policy == duplicateResolutionKeepLast {
				reason = ValueCandidateSuppressionKeepLast
			}
			markScalarSuppressed(candidates, i, reason, candidate.meta.ID)
		}
		for i := end; i < len(candidates); i++ {
			markScalarSuppressed(candidates, i, ValueCandidateSuppressionPrecedence, candidate.meta.ID)
		}
		if err != nil {
			failure := candidateResolutionFailure(err, candidate.meta)
			return scalarFailure(candidates, failure)
		}
		resultMetas := scalarMetas(candidates)
		result := scalarResolution[T]{
			State:      destinationStateResolved,
			Value:      value,
			Sensitive:  candidate.meta.Sensitive,
			Candidates: resultMetas,
		}
		return result
	}
	absentMetas := scalarMetas(candidates)
	result := scalarResolution[T]{
		State:      destinationStateAbsent,
		Candidates: absentMetas,
	}
	return result
}

// Already admitted candidates can establish a conflict without callback
// evaluation. Demand prospective producers only until participation is known.
func checkScalarTiers[T any](candidates []scalarValueCandidate[T]) valueResolutionFailure {
	known := ResolutionTierUnknown
	for _, candidate := range candidates {
		if !candidate.meta.committed {
			continue
		}
		if known != ResolutionTierUnknown && known != candidate.meta.Tier {
			return markScalarTierConflict(candidates)
		}
		known = candidate.meta.Tier
	}
	for start := 0; start < len(candidates); {
		end := scalarTierEnd(candidates, start)
		tier := candidates[start].meta.Tier
		if tier != known {
			participants, failure := scalarParticipants(candidates[start:end], 1)
			if failure.err != nil {
				return failure
			}
			if len(participants) != 0 {
				if known != ResolutionTierUnknown {
					return markScalarTierConflict(candidates)
				}
				known = tier
			}
		}
		start = end
	}
	return valueResolutionFailure{}
}

func markScalarTierConflict[T any](candidates []scalarValueCandidate[T]) valueResolutionFailure {
	var conflicts []int
	for i := range candidates {
		if candidates[i].meta.committed {
			conflicts = append(conflicts, i)
		}
	}
	markScalarConflicts(candidates, conflicts)
	return scalarConflictFailure(candidates, conflicts, errMultipleResolutionTiers)
}

func scalarTierEnd[T any](candidates []scalarValueCandidate[T], start int) int {
	end := start + 1
	for end < len(candidates) && candidates[end].meta.Tier == candidates[start].meta.Tier {
		end++
	}
	return end
}

// An admitted input establishes participation without conversion. A prospective
// producer establishes participation only after a present, valid evaluation.
func scalarContributionPresent[T any](candidate *scalarValueCandidate[T]) (bool, error) {
	if candidate.meta.committed {
		return true, nil
	}
	_, err := candidate.get()
	if exactErrorIdentity(err, errValueCandidateOmitted) {
		return false, nil
	}
	if candidate.meta.committed {
		return true, nil
	}
	return false, err
}

func scalarParticipants[T any](group []scalarValueCandidate[T], needed int) ([]int, valueResolutionFailure) {
	var participants []int
	for i := range group {
		if group[i].meta.committed {
			participants = append(participants, i)
		}
	}
	for i := range group {
		if len(participants) >= needed {
			break
		}
		if group[i].meta.committed {
			continue
		}
		present, err := scalarContributionPresent(&group[i])
		if err != nil {
			failure := candidateResolutionFailure(err, group[i].meta)
			return nil, failure
		}
		if present {
			participants = append(participants, i)
		}
	}
	slices.Sort(participants)
	return participants, valueResolutionFailure{}
}

func scalarFailure[T any](candidates []scalarValueCandidate[T], failure valueResolutionFailure) scalarResolution[T] {
	metas := scalarMetas(candidates)
	result := scalarResolution[T]{
		State:        destinationStateFailed,
		Candidates:   metas,
		Err:          failure.err,
		participants: failure.participants,
	}
	return result
}

func scalarConflictFailure[T any](candidates []scalarValueCandidate[T], indices []int, err error) valueResolutionFailure {
	failure := valueResolutionFailure{
		err: err,
	}
	for _, index := range indices {
		participants := candidateFailureParticipants(candidates[index].meta)
		failure.participants = append(failure.participants, participants...)
	}
	return failure
}

var (
	errSameTierConflict        = errors.New("same-tier candidate conflict")
	errMultipleResolutionTiers = errors.New("multiple active resolution tiers")
	errKeyedDuplicate          = errors.New("same-tier keyed duplicate")
	errValueCandidateOmitted   = errors.New("candidate omitted")
)

func markScalarSuppressed[T any](candidates []scalarValueCandidate[T], index int, reason ValueCandidateSuppression, suppressors ...valueCandidateRef) {
	if !candidates[index].meta.committed {
		return
	}
	candidates[index].meta.Disposition = ValueCandidateDispositionSuppressed
	candidates[index].meta.Suppression = reason
	candidates[index].meta.SuppressedBy = append([]valueCandidateRef(nil), suppressors...)
}

func markScalarConflicts[T any](candidates []scalarValueCandidate[T], indices []int) {
	for _, index := range indices {
		candidates[index].meta.Disposition = ValueCandidateDispositionConflicting
		for _, other := range indices {
			if other != index {
				candidates[index].meta.ConflictsWith = append(candidates[index].meta.ConflictsWith, candidates[other].meta.ID)
			}
		}
	}
}

func scalarMetas[T any](candidates []scalarValueCandidate[T]) []valueCandidateMeta {
	result := make([]valueCandidateMeta, 0, len(candidates))
	for _, candidate := range candidates {
		if candidate.meta.committed {
			meta := candidate.meta.clone()
			result = append(result, meta)
		}
	}
	return result
}

type sequenceContributionKind uint8

const (
	sequenceContributionSegment sequenceContributionKind = iota + 1
	sequenceContributionWhole
)

type sequenceValueCandidateInput[T any] struct {
	valueCandidateInput

	Kind     sequenceContributionKind
	Textual  bool
	Evaluate func() ([]T, error)
}

type sequenceValueCandidate[T any] struct {
	meta      valueCandidateMeta
	kind      sequenceContributionKind
	textual   bool
	evaluate  func() ([]T, error)
	value     []T
	err       error
	evaluated bool
}

func (c *sequenceValueCandidate[T]) get() ([]T, error) {
	if !c.evaluated {
		c.evaluated = true
		c.value, c.err = c.evaluate()
		if c.textual && c.err != nil {
			c.meta.failures = []failedValueComponent{{
				role:  componentElement,
				index: len(c.value),
			}}
		}
		if c.err == nil || exactErrorIdentity(c.err, errDomainContributionMembership) {
			c.meta.committed = true
		}
		c.evaluate = nil
	}
	return c.value, c.err
}

type sequenceResolution[T any] struct {
	participants []valueIssueParticipant
	State        analysisDestinationState
	Value        []T
	Sensitive    bool
	Candidates   []valueCandidateMeta
	Err          error
}

func resolveSequence[T any](analysis *branch, destination ValueID, combine ResolutionTierOrder, inputs []sequenceValueCandidateInput[T]) (sequenceResolution[T], []sequenceValueCandidate[T]) {
	if analysis == nil || !destination.present() {
		panic("invocation: invalid sequence resolver")
	}
	if combine != resolutionTierOrderUnknown && combine != ResolutionTierLowerFirst &&
		combine != ResolutionTierHigherFirst {
		panic("invocation: invalid resolution tier order")
	}
	prepared := append([]sequenceValueCandidateInput[T](nil), inputs...)
	compare := func(left, right sequenceValueCandidateInput[T]) int {
		tier := cmp.Compare(left.Tier, right.Tier)
		order := cmp.Compare(left.Order, right.Order)
		return cmp.Or(tier, order)
	}
	slices.SortStableFunc(prepared, compare)
	candidates := make([]sequenceValueCandidate[T], 0, len(prepared))
	for _, input := range prepared {
		validateValueCandidateInput(input.valueCandidateInput)
		if input.Kind != sequenceContributionSegment && input.Kind != sequenceContributionWhole {
			panic("invocation: invalid sequence contribution")
		}
		shape := contributionShapeSequenceSegment
		if input.Kind == sequenceContributionWhole {
			shape = contributionShapeWhole
		}
		if input.Evaluate == nil {
			panic("invocation: nil candidate evaluator")
		}
		meta := input.candidateMeta(analysis, destination, shape, input.Order, input.Origins)
		composite := sequenceValueCandidate[T]{
			meta:     meta,
			kind:     input.Kind,
			textual:  input.Textual,
			evaluate: input.Evaluate,
		}
		candidates = append(candidates, composite)
	}
	result := settleSequence(combine, candidates)
	return result, candidates
}

func settleSequence[T any](combine ResolutionTierOrder, candidates []sequenceValueCandidate[T]) sequenceResolution[T] {
	if len(candidates) == 0 {
		result := sequenceResolution[T]{
			State: destinationStateAbsent,
		}
		return result
	}
	if combine == resolutionTierOrderUnknown {
		result := settleHighestTier(candidates)
		return result
	}
	result := settleCombined(candidates, combine)
	return result
}

func settleHighestTier[T any](candidates []sequenceValueCandidate[T]) sequenceResolution[T] {
	var result sequenceResolution[T]
	for start := 0; start < len(candidates); {
		end := start + 1
		for end < len(candidates) && candidates[end].meta.Tier == candidates[start].meta.Tier {
			end++
		}
		var values []T
		var effective bool
		var sensitive bool
		for i := start; i < end; i++ {
			value, err := candidates[i].get()
			if exactErrorIdentity(err, errValueCandidateOmitted) {
				candidates[i].meta.Disposition = ValueCandidateDispositionNoEffect
				continue
			}
			if err != nil {
				if candidates[i].meta.committed {
					candidates[i].meta.Disposition = ValueCandidateDispositionRejected
					for j := end; j < len(candidates); j++ {
						markSequenceSuppressed(candidates, j, candidates[i].meta.ID)
					}
				}
				failure := candidateResolutionFailure(err, candidates[i].meta)
				return sequenceFailure(candidates, failure)
			}
			if candidates[i].kind == sequenceContributionWhole || len(value) != 0 {
				effective = true
				candidates[i].meta.Disposition = ValueCandidateDispositionEffective
				values = append(values, value...)
				if candidates[i].meta.Sensitive {
					sensitive = true
				}
			} else {
				candidates[i].meta.Disposition = ValueCandidateDispositionNoEffect
			}
		}
		if effective {
			var suppressors []valueCandidateRef
			for i := start; i < end; i++ {
				if candidates[i].meta.Disposition == ValueCandidateDispositionEffective {
					suppressors = append(suppressors, candidates[i].meta.ID)
				}
			}
			for i := end; i < len(candidates); i++ {
				markSequenceSuppressed(candidates, i, suppressors...)
			}
			resolvedMetas := sequenceMetas(candidates)
			result = sequenceResolution[T]{
				State:      destinationStateResolved,
				Value:      values,
				Sensitive:  sensitive,
				Candidates: resolvedMetas,
			}
			return result
		}
		start = end
	}
	absentMetas := sequenceMetas(candidates)
	result = sequenceResolution[T]{
		State:      destinationStateAbsent,
		Candidates: absentMetas,
	}
	return result
}

func settleCombined[T any](candidates []sequenceValueCandidate[T], combine ResolutionTierOrder) sequenceResolution[T] {
	var result sequenceResolution[T]
	type group struct{ start, end int }
	var groups []group
	for start := 0; start < len(candidates); {
		end := start + 1
		for end < len(candidates) && candidates[end].meta.Tier == candidates[start].meta.Tier {
			end++
		}
		groups = append(groups, group{
			start: start,
			end:   end,
		})
		start = end
	}
	if combine == ResolutionTierLowerFirst {
		for i, j := 0, len(groups)-1; i < j; i, j = i+1, j-1 {
			groups[i], groups[j] = groups[j], groups[i]
		}
	}
	var values []T
	var sensitive bool
	var effective bool
	for _, g := range groups {
		for i := g.start; i < g.end; i++ {
			value, err := candidates[i].get()
			if exactErrorIdentity(err, errValueCandidateOmitted) {
				candidates[i].meta.Disposition = ValueCandidateDispositionNoEffect
				continue
			}
			if err != nil {
				candidates[i].meta.Disposition = ValueCandidateDispositionRejected
				failure := candidateResolutionFailure(err, candidates[i].meta)
				return sequenceFailure(candidates, failure)
			}
			if candidates[i].kind == sequenceContributionWhole || len(value) != 0 {
				candidates[i].meta.Disposition = ValueCandidateDispositionEffective
				values = append(values, value...)
				effective = true
				if candidates[i].meta.Sensitive {
					sensitive = true
				}
			} else {
				candidates[i].meta.Disposition = ValueCandidateDispositionNoEffect
			}
		}
	}
	state := destinationStateAbsent
	if effective {
		state = destinationStateResolved
	}
	metas := sequenceMetas(candidates)
	result = sequenceResolution[T]{
		State:      state,
		Value:      values,
		Sensitive:  sensitive,
		Candidates: metas,
	}
	return result
}

func sequenceFailure[T any](candidates []sequenceValueCandidate[T], failure valueResolutionFailure) sequenceResolution[T] {
	for i := range candidates {
		if candidates[i].meta.Disposition == ValueCandidateDispositionEffective {
			candidates[i].meta.Disposition = ValueCandidateDispositionUnresolved
		}
	}
	metas := sequenceMetas(candidates)
	resolution := sequenceResolution[T]{
		State:        destinationStateFailed,
		Candidates:   metas,
		Err:          failure.err,
		participants: failure.participants,
	}
	return resolution
}

func markSequenceSuppressed[T any](candidates []sequenceValueCandidate[T], index int, suppressors ...valueCandidateRef) {
	if !candidates[index].meta.committed {
		return
	}
	candidates[index].meta.Disposition = ValueCandidateDispositionSuppressed
	candidates[index].meta.Suppression = ValueCandidateSuppressionPrecedence
	candidates[index].meta.SuppressedBy = append([]valueCandidateRef(nil), suppressors...)
}

func sequenceMetas[T any](candidates []sequenceValueCandidate[T]) []valueCandidateMeta {
	result := make([]valueCandidateMeta, 0, len(candidates))
	for _, candidate := range candidates {
		if candidate.meta.committed {
			meta := candidate.meta.clone()
			result = append(result, meta)
		}
	}
	return result
}

// A keyed contribution is either an atomic batch of entries or a whole-value
// replacement. Their conversion and failure semantics do not share nil slots.
type keyedBatchPayload interface{ keyedBatchPayload() }

type keyedBatchEntryInput struct {
	Key   func() (evaluatedComponent, error)
	Value func() (evaluatedComponent, error)
}

type keyedEntryBatch struct {
	Entries      []keyedBatchEntryInput
	FailureInput valueCandidateComponentInput
	Err          error
}

func (keyedEntryBatch) keyedBatchPayload() {}

type keyedDeferredEntryBatch struct {
	evaluate func() keyedEntryBatch
}

func (keyedDeferredEntryBatch) keyedBatchPayload() {}

type keyedReplacementEvaluation struct {
	entries []evaluatedEntry
	failure failedValueComponent
	key     evaluatedComponent
	err     error
}

type keyedReplacementBatch struct {
	FailureInput valueCandidateComponentInput
	Whole        func() keyedReplacementEvaluation
}

func (keyedReplacementBatch) keyedBatchPayload() {}

type keyedBatchInput struct {
	valueCandidateInput

	Payload keyedBatchPayload
}

type keyedBatchValueCandidateResult struct {
	Meta       valueCandidateMeta
	BatchIndex int
	EntryIndex int
	Key        evaluatedComponent
	HasKey     bool
	Value      evaluatedComponent
	HasValue   bool
	Entries    []evaluatedEntry
	Input      valueCandidateComponentInput
}

type keyedBatchEntryReference struct {
	CandidateIndex int
	EntryIndex     int
}

type keyedBatchResolution struct {
	participants []valueIssueParticipant
	// FailureProducer identifies the contribution whose input could not settle.
	// The settlement owner determines the producer outcome separately.
	FailureProducer *int
	State           analysisDestinationState
	Entries         []keyedValueEntry
	EntryRefs       []keyedBatchEntryReference
	Sensitive       bool
	Candidates      []keyedBatchValueCandidateResult
	Err             error
}

type keyedResolutionBatch struct {
	inputIndex int
	input      keyedBatchInput
	candidates []int
	whole      func() keyedReplacementEvaluation
}

func stageKeyedEntryBatch(analysis *branch, destination ValueID, batch *keyedResolutionBatch, payload keyedEntryBatch, candidates []keyedBatchValueCandidateResult) []keyedBatchValueCandidateResult {
	input := batch.input
	inputIndex := batch.inputIndex
	if payload.Err != nil {
		origins := input.Origins
		if payload.FailureInput.present {
			origins = payload.FailureInput.origins
		}
		batch.candidates = append(batch.candidates, len(candidates))
		order := keyedValueCandidateOrder(input.Order, 0)
		meta := input.candidateMeta(analysis, destination, contributionShapeKeyedEntry, order, origins)
		candidate := keyedBatchValueCandidateResult{
			Meta:       meta,
			BatchIndex: inputIndex,
			EntryIndex: -1,
			Input:      payload.FailureInput,
		}
		candidates = append(candidates, candidate)
		return candidates
	}

	for entryIndex, entry := range payload.Entries {
		if entry.Key == nil || entry.Value == nil {
			panic("invocation: invalid keyed entry batch")
		}
		candidateIndex := len(candidates)
		batch.candidates = append(batch.candidates, candidateIndex)
		order := keyedValueCandidateOrder(input.Order, entryIndex)
		meta := input.candidateMeta(analysis, destination, contributionShapeKeyedEntry, order, input.Origins)
		candidate := keyedBatchValueCandidateResult{
			Meta:       meta,
			BatchIndex: inputIndex,
			EntryIndex: entryIndex,
		}
		candidates = append(candidates, candidate)
	}
	return candidates
}

// resolveKeyedBatches is the operation-local keyed resolution kernel used by
// value analysis. It deliberately stages every selected keyed value before
// publishing any Effective disposition, preserving producer-batch atomicity.
func resolveKeyedBatches(analysis *branch, destination ValueID, policy duplicateResolutionPolicy, definition destinationDefinition, inputs []keyedBatchInput) keyedBatchResolution {
	if analysis == nil || !destination.present() {
		panic("invocation: invalid keyed batch resolver")
	}
	equalKey := definition.EqualKey
	inputsCopy := append([]keyedBatchInput(nil), inputs...)
	order := make([]int, len(inputsCopy))
	for i := range order {
		order[i] = i
	}
	compareOrder := func(leftIndex, rightIndex int) int {
		left, right := inputsCopy[leftIndex], inputsCopy[rightIndex]
		tier := cmp.Compare(left.Tier, right.Tier)
		orderCompare := cmp.Compare(left.Order, right.Order)
		return cmp.Or(tier, orderCompare)
	}
	slices.SortStableFunc(order, compareOrder)

	batches := make([]keyedResolutionBatch, 0, len(inputs))
	var candidates []keyedBatchValueCandidateResult
	var presentEntryBatch bool
	for _, inputIndex := range order {
		input := inputsCopy[inputIndex]
		validateValueCandidateInput(input.valueCandidateInput)

		batch := keyedResolutionBatch{
			inputIndex: inputIndex,
			input:      input,
		}
		switch payload := input.Payload.(type) {
		case keyedEntryBatch:
			candidates = stageKeyedEntryBatch(analysis, destination, &batch, payload, candidates)
			if payload.Err == nil {
				presentEntryBatch = true
			}
		case keyedDeferredEntryBatch:
			// The application decomposition has not been demanded.

		case keyedReplacementBatch:
			if payload.Whole == nil {
				panic("invocation: invalid keyed replacement batch")
			}
			candidateIndex := len(candidates)
			batch.candidates = []int{candidateIndex}
			batch.whole = payload.Whole
			origins := input.Origins
			if payload.FailureInput.present {
				origins = payload.FailureInput.origins
			}
			candidateOrder := keyedValueCandidateOrder(input.Order, 0)
			meta := input.candidateMeta(analysis, destination, contributionShapeKeyedReplacement, candidateOrder, origins)
			candidate := keyedBatchValueCandidateResult{
				Meta:       meta,
				BatchIndex: inputIndex,
				EntryIndex: -1,
				Input:      payload.FailureInput,
			}
			candidates = append(candidates, candidate)
		default:
			panic("invocation: invalid keyed batch kind")
		}
		batches = append(batches, batch)
	}

	// Find the highest-precedence effective whole replacement. A higher whole
	// suppresses lower keyed input without converting its keys. Omitted callback
	// candidates are no-effect and allow the next tier to participate.
	boundaryBatch := -1
	boundaryTier := ResolutionTierUnknown
	for start := 0; start < len(batches); {
		end := start + 1
		for end < len(batches) && batches[end].input.Tier == batches[start].input.Tier {
			end++
		}
		var activeWholes []int
		var entryCount int
		for i := start; i < end; i++ {
			batch := &batches[i]
			if deferred, ok := batch.input.Payload.(keyedDeferredEntryBatch); ok {
				payload := deferred.evaluate()
				batch.input.Payload = payload
				candidates = stageKeyedEntryBatch(analysis, destination, batch, payload, candidates)
				if payload.Err == nil {
					presentEntryBatch = true
				}
			}
			if payload, ok := batch.input.Payload.(keyedEntryBatch); ok {
				if payload.Err != nil {
					candidate := &candidates[batch.candidates[0]]
					candidate.Meta.Disposition = ValueCandidateDispositionRejected
					clonedCandidates := cloneKeyedBatchValueCandidates(candidates)
					participants := candidateFailureParticipants(candidate.Meta)
					resolution := keyedBatchResolution{
						State:           destinationStateFailed,
						Candidates:      clonedCandidates,
						Err:             payload.Err,
						participants:    participants,
						FailureProducer: &batch.input.ProducerIndex,
					}
					return resolution
				}
				entryCount += len(payload.Entries)
				continue
			}
			evaluation := batch.whole()
			values, err := evaluation.entries, evaluation.err
			candidate := &candidates[batch.candidates[0]]
			if exactErrorIdentity(err, errValueCandidateOmitted) {
				candidate.Meta.Disposition = ValueCandidateDispositionNoEffect
				continue
			}
			if err != nil {
				candidate.Entries = cloneEvaluatedEntries(values)
				if evaluation.failure.role != 0 {
					candidate.Meta.failures = []failedValueComponent{evaluation.failure}
					if evaluation.failure.role == componentValue {
						candidate.Key = cloneEvaluatedComponent(evaluation.key)
						candidate.HasKey = true
					}
				}
				if rejectedTypedContribution(err) {
					candidate.Meta.committed = true
				}
				candidate.Meta.Disposition = ValueCandidateDispositionRejected
				clonedCandidates := cloneKeyedBatchValueCandidates(candidates)
				participants := candidateFailureParticipants(candidate.Meta)
				result := keyedBatchResolution{
					State:        destinationStateFailed,
					Candidates:   clonedCandidates,
					Err:          err,
					participants: participants,
				}
				result.FailureProducer = &batch.input.ProducerIndex
				return result
			}
			if !validKeyedEntrySet(values, equalKey) {
				candidate.Meta.Disposition = ValueCandidateDispositionRejected
				clonedCandidates := cloneKeyedBatchValueCandidates(candidates)
				participants := candidateFailureParticipants(candidate.Meta)
				result := keyedBatchResolution{
					State:           destinationStateFailed,
					Candidates:      clonedCandidates,
					Err:             errInvalidKeyedKey,
					participants:    participants,
					FailureProducer: &batch.input.ProducerIndex,
				}

				return result
			}
			candidate.Meta.committed = true
			candidate.Entries = cloneEvaluatedEntries(values)
			activeWholes = append(activeWholes, i)
		}
		if len(activeWholes) == 0 {
			start = end
			continue
		}
		if len(activeWholes) != 1 || entryCount != 0 {
			var conflictIDs []valueCandidateRef
			var participants []valueIssueParticipant
			for i := start; i < end; i++ {
				for _, candidateIndex := range batches[i].candidates {
					if !candidates[candidateIndex].Meta.committed || candidates[candidateIndex].Meta.Disposition == ValueCandidateDispositionNoEffect {
						continue
					}
					conflictIDs = append(conflictIDs, candidates[candidateIndex].Meta.ID)
				}
			}
			for i := start; i < end; i++ {
				for _, candidateIndex := range batches[i].candidates {
					candidate := &candidates[candidateIndex]
					if !candidate.Meta.committed || candidate.Meta.Disposition == ValueCandidateDispositionNoEffect {
						continue
					}
					candidate.Meta.Disposition = ValueCandidateDispositionConflicting
					participant := candidateFailureParticipants(candidate.Meta)
					participants = append(participants, participant...)
					for _, id := range conflictIDs {
						if id != candidate.Meta.ID {
							candidate.Meta.ConflictsWith = append(candidate.Meta.ConflictsWith, id)
						}
					}
				}
			}
			clonedCandidates := cloneKeyedBatchValueCandidates(candidates)
			result := keyedBatchResolution{
				State:        destinationStateFailed,
				Candidates:   clonedCandidates,
				Err:          errSameTierConflict,
				participants: participants,
			}

			return result
		}
		boundaryBatch = activeWholes[0]
		boundaryTier = batches[boundaryBatch].input.Tier
		break
	}

	// Lower contributions are destination-level suppressed by the selected whole
	// and their keys/values remain unevaluated.
	if boundaryBatch >= 0 {
		wholeCandidate := &candidates[batches[boundaryBatch].candidates[0]]
		for i := boundaryBatch + 1; i < len(batches); i++ {
			if batches[i].input.Tier <= boundaryTier {
				continue
			}
			for _, candidateIndex := range batches[i].candidates {
				candidate := &candidates[candidateIndex]
				if !candidate.Meta.committed || candidate.Meta.Disposition != ValueCandidateDispositionUnresolved {
					continue
				}
				candidate.Meta.Disposition = ValueCandidateDispositionSuppressed
				candidate.Meta.Suppression = ValueCandidateSuppressionPrecedence
				candidate.Meta.SuppressedBy = []valueCandidateRef{wholeCandidate.Meta.ID}
			}
		}
	}

	// Resolve entry candidates above the whole replacement, or all entries when
	// there is no whole replacement. Key conversion is complete before per-key
	// suppression, and value evaluation is staged before Effective publication.
	entryLimit := len(batches)
	if boundaryBatch >= 0 {
		entryLimit = boundaryBatch
	}
	type entryRef struct {
		candidateIndex int
		key            any
		value          func() (evaluatedComponent, error)
	}
	var entries []entryRef
	for batchIndex := range entryLimit {
		batch := &batches[batchIndex]
		payload, ok := batch.input.Payload.(keyedEntryBatch)
		if !ok {
			continue
		}
		for entryIndex, entry := range payload.Entries {
			key, err := entry.Key()
			candidateIndex := batch.candidates[entryIndex]
			candidate := &candidates[candidateIndex]
			if err != nil {
				candidate.Meta.Disposition = ValueCandidateDispositionRejected
				candidate.Meta.failures = []failedValueComponent{{
					role:  componentKey,
					index: 0,
				}}
				clonedCandidates := cloneKeyedBatchValueCandidates(candidates)
				participants := candidateFailureParticipants(candidate.Meta)
				result := keyedBatchResolution{
					State:           destinationStateFailed,
					Candidates:      clonedCandidates,
					Err:             err,
					participants:    participants,
					FailureProducer: &batch.input.ProducerIndex,
				}

				return result
			}
			// User-derived keys have already been validated at conversion.
			// This guard also covers a typed contribution that violated its contract.
			if !equalKey(key.value, key.value) {
				candidate.Meta.Disposition = ValueCandidateDispositionRejected
				candidate.Meta.failures = []failedValueComponent{{
					role:  componentKey,
					index: 0,
				}}
				clonedCandidates := cloneKeyedBatchValueCandidates(candidates)
				participants := candidateFailureParticipants(candidate.Meta)
				result := keyedBatchResolution{
					State:           destinationStateFailed,
					Candidates:      clonedCandidates,
					Err:             errInvalidKeyedKey,
					participants:    participants,
					FailureProducer: &batch.input.ProducerIndex,
				}
				return result
			}
			candidate.Key, candidate.HasKey = cloneEvaluatedComponent(key), true
			entries = append(entries, entryRef{
				candidateIndex: candidateIndex,
				key:            key.value,
				value:          entry.Value,
			})
		}
	}

	var groups [][]entryRef
	for _, entry := range entries {
		found := -1
		for i := range groups {
			if equalKey(groups[i][0].key, entry.key) {
				found = i
				break
			}
		}
		if found < 0 {
			groups = append(groups, []entryRef{entry})
		} else {
			groups[found] = append(groups[found], entry)
		}
	}

	selected := make([]entryRef, 0, len(groups))
	for _, group := range groups {
		bestTier := candidates[group[0].candidateIndex].Meta.Tier
		var same, lower []entryRef
		for _, entry := range group {
			if candidates[entry.candidateIndex].Meta.Tier == bestTier {
				same = append(same, entry)
			} else {
				lower = append(lower, entry)
			}
		}
		chosenIndex := 0
		if len(same) > 1 {
			switch policy {
			case duplicateResolutionDefault:
				var ids []valueCandidateRef
				var participants []valueIssueParticipant
				for _, entry := range same {
					ids = append(ids, candidates[entry.candidateIndex].Meta.ID)
				}
				for _, entry := range same {
					candidate := &candidates[entry.candidateIndex]
					candidate.Meta.Disposition = ValueCandidateDispositionConflicting
					candidate.Meta.failures = []failedValueComponent{{
						role:  componentKey,
						index: 0,
					}}
					participant := candidateFailureParticipants(candidate.Meta)
					participants = append(participants, participant...)
					for _, id := range ids {
						if id != candidate.Meta.ID {
							candidate.Meta.ConflictsWith = append(candidate.Meta.ConflictsWith, id)
						}
					}
				}
				for _, entry := range lower {
					candidate := &candidates[entry.candidateIndex]
					candidate.Meta.Disposition = ValueCandidateDispositionSuppressed
					candidate.Meta.Suppression = ValueCandidateSuppressionPrecedence
					candidate.Meta.SuppressedBy = append([]valueCandidateRef(nil), ids...)
				}
				clonedCandidates := cloneKeyedBatchValueCandidates(candidates)
				result := keyedBatchResolution{
					State:        destinationStateFailed,
					Candidates:   clonedCandidates,
					Err:          errKeyedDuplicate,
					participants: participants,
				}

				return result
			case duplicateResolutionKeepLast:
				chosenIndex = len(same) - 1
			case duplicateResolutionKeepFirst:
			}
		}
		chosen := same[chosenIndex]
		chosenID := candidates[chosen.candidateIndex].Meta.ID
		for i, entry := range same {
			if i == chosenIndex {
				continue
			}
			candidate := &candidates[entry.candidateIndex]
			candidate.Meta.Disposition = ValueCandidateDispositionSuppressed
			candidate.Meta.Suppression = ValueCandidateSuppressionKeepFirst
			if policy == duplicateResolutionKeepLast {
				candidate.Meta.Suppression = ValueCandidateSuppressionKeepLast
			}
			candidate.Meta.SuppressedBy = []valueCandidateRef{chosenID}
		}
		for _, entry := range lower {
			candidate := &candidates[entry.candidateIndex]
			candidate.Meta.Disposition = ValueCandidateDispositionSuppressed
			candidate.Meta.Suppression = ValueCandidateSuppressionPrecedence
			candidate.Meta.SuppressedBy = []valueCandidateRef{chosenID}
		}
		selected = append(selected, chosen)
	}

	// Establish the effective key population before demanding selected values.
	// Higher entries can override keys from the whole replacement, but unequal
	// surviving keys must have distinct canonical text.
	resultEntries := make([]keyedValueEntry, 0, len(selected))
	entryRefs := make([]keyedBatchEntryReference, 0, len(selected))
	for _, entry := range selected {
		resultEntries = append(resultEntries, keyedValueEntry{
			Key: entry.key,
		})
		entryRefs = append(entryRefs, keyedBatchEntryReference{
			CandidateIndex: entry.candidateIndex,
			EntryIndex:     0,
		})
	}
	if boundaryBatch >= 0 {
		wholeCandidate := &candidates[batches[boundaryBatch].candidates[0]]
		for wholeEntryIndex, entry := range wholeCandidate.Entries {
			var overridden bool
			for _, selectedEntry := range selected {
				if equalKey(entry.key.value, selectedEntry.key) {
					overridden = true
					break
				}
			}
			if !overridden {
				resultEntries = append(resultEntries, keyedValueEntry{
					Key:   entry.key.value,
					Value: entry.value.value,
				})
				entryRefs = append(entryRefs, keyedBatchEntryReference{
					CandidateIndex: batches[boundaryBatch].candidates[0],
					EntryIndex:     wholeEntryIndex,
				})
			}
		}
	}
	language, ok := definition.KeyedLanguage()
	if !ok {
		panic("invocation: invalid keyed batch language")
	}
	if len(resultEntries) > 1 {
		if !language.key.DynamicDomain() {
			_, failed, err := definition.canonicalKeyedEntriesFor(resultEntries)
			if err != nil {
				var participants []valueIssueParticipant
				for _, index := range failed {
					ref := entryRefs[index]
					meta := &candidates[ref.CandidateIndex].Meta
					meta.Disposition = ValueCandidateDispositionRejected
					component := failedValueComponent{
						role:  componentKey,
						index: ref.EntryIndex,
					}
					meta.failures = append(meta.failures, component)
					participants = append(participants, valueIssueParticipant{
						candidate: meta.ID,
						producer:  meta.ProducerIndex,
						component: component,
					})
				}
				clonedCandidates := cloneKeyedBatchValueCandidates(candidates)
				resolution := keyedBatchResolution{
					State:        destinationStateFailed,
					Candidates:   clonedCandidates,
					Err:          err,
					participants: participants,
				}
				return resolution
			}
		}
	}
	// No effective entry is published before every selected value succeeds.
	for i, entry := range selected {
		value, err := entry.value()
		candidate := &candidates[entry.candidateIndex]
		if err != nil {
			candidate.Meta.Disposition = ValueCandidateDispositionRejected
			candidate.Meta.failures = []failedValueComponent{{
				role:  componentValue,
				index: 0,
			}}
			clonedCandidates := cloneKeyedBatchValueCandidates(candidates)
			participants := candidateFailureParticipants(candidate.Meta)
			resolution := keyedBatchResolution{
				State:           destinationStateFailed,
				Candidates:      clonedCandidates,
				Err:             err,
				participants:    participants,
				FailureProducer: &inputsCopy[candidate.BatchIndex].ProducerIndex,
			}
			return resolution
		}
		candidate.Value, candidate.HasValue = cloneEvaluatedComponent(value), true
		resultEntries[i].Value = value.value
	}
	if boundaryBatch >= 0 {
		wholeCandidate := &candidates[batches[boundaryBatch].candidates[0]]
		wholeCandidate.Meta.Disposition = ValueCandidateDispositionEffective
	}
	for _, entry := range selected {
		candidate := &candidates[entry.candidateIndex]
		candidate.Meta.Disposition = ValueCandidateDispositionEffective
	}

	state := destinationStateAbsent
	if boundaryBatch >= 0 || len(selected) != 0 || presentEntryBatch {
		state = destinationStateResolved
	}
	var sensitive bool
	for i := range candidates {
		if candidates[i].Meta.Disposition == ValueCandidateDispositionEffective && candidates[i].Meta.Sensitive {
			sensitive = true
		}
	}
	clonedEntries := cloneKeyedEntries(resultEntries)
	resultCandidates := cloneKeyedBatchValueCandidates(candidates)
	result := keyedBatchResolution{
		State:      state,
		Entries:    clonedEntries,
		EntryRefs:  append([]keyedBatchEntryReference(nil), entryRefs...),
		Sensitive:  sensitive,
		Candidates: resultCandidates,
	}

	return result
}

var errInvalidKeyedKey = errors.New("invalid keyed candidate key")

type canonicalKeyCollisionError struct {
	first, second int
}

func (canonicalKeyCollisionError) Error() string {
	return "distinct keyed candidate keys have identical canonical text"
}

func keyedValueCandidateOrder(order uint64, entryIndex int) uint64 {
	const shift = 32
	entryOrdinal := checkedUint32FromInt(entryIndex + 1)
	return order<<shift | uint64(entryOrdinal)
}

func validKeyedEntrySet(entries []evaluatedEntry, equalKey func(any, any) bool) bool {
	for _, entry := range entries {
		if !equalKey(entry.key.value, entry.key.value) {
			return false
		}
	}
	return true
}

func cloneKeyedEntries(entries []keyedValueEntry) []keyedValueEntry {
	result := make([]keyedValueEntry, len(entries))
	for i, entry := range entries {
		key := snapshotMutableValue(entry.Key)
		value := snapshotMutableValue(entry.Value)
		result[i] = keyedValueEntry{
			Key:   key,
			Value: value,
		}
	}
	return result
}

func cloneEvaluatedComponent(component evaluatedComponent) evaluatedComponent {
	component.value = snapshotMutableValue(component.value)
	return component
}

func cloneEvaluatedEntries(entries []evaluatedEntry) []evaluatedEntry {
	result := make([]evaluatedEntry, len(entries))
	for i, entry := range entries {
		entryKey := cloneEvaluatedComponent(entry.key)
		entryValue := cloneEvaluatedComponent(entry.value)
		result[i] = evaluatedEntry{
			key:   entryKey,
			value: entryValue,
		}
	}
	return result
}

func cloneKeyedBatchValueCandidates(candidates []keyedBatchValueCandidateResult) []keyedBatchValueCandidateResult {
	result := make([]keyedBatchValueCandidateResult, len(candidates))
	for i, candidate := range candidates {
		result[i] = candidate
		result[i].Meta = candidate.Meta.clone()
		result[i].Key = cloneEvaluatedComponent(candidate.Key)
		result[i].Value = cloneEvaluatedComponent(candidate.Value)
		result[i].Entries = cloneEvaluatedEntries(candidate.Entries)
	}
	return result
}

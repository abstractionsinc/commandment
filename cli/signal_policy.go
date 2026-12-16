package cli

import (
	"context"
	"errors"
	"slices"
	"time"
)

// SignalMatch is an immutable declared signal-selection expression. Its zero value is not a valid
// policy match; selection is finalized before an effective policy activates.
type SignalMatch[C any] interface {
	signalMatch(config *C)
}

type signalSelector[C any] struct {
	state *authoringSignalMatch
}

func (signalSelector[C]) signalMatch(*C) {}

type signalPolicyMatch[C any] struct {
	state *authoringSignalMatch
}

func (signalPolicyMatch[C]) signalMatch(*C) {}

type signalAggregationMatch[C any] struct {
	state *authoringSignalMatch
}

func (signalAggregationMatch[C]) signalMatch(*C) {}

type signalMatches[C any] struct {
	session *declarationSession
	profile grammarProfileCaseRef
}

// Interrupt starts a selector for the source's interrupt semantic signal class.
func (m signalMatches[C]) Interrupt() signalSelector[C] {
	return stageSignalSelector(m, signalSelectorKindInterrupt, nil)
}

// Terminate starts a selector for the source's terminate semantic signal class.
func (m signalMatches[C]) Terminate() signalSelector[C] {
	return stageSignalSelector(m, signalSelectorKindTerminate, nil)
}

// Shutdown starts a selector for the source's shutdown semantic signal class.
func (m signalMatches[C]) Shutdown() signalSelector[C] {
	return stageSignalSelector(m, signalSelectorKindShutdown, nil)
}

// On starts a selector for the exact supplied signals.
func (m signalMatches[C]) On(selected ...Signal) signalSelector[C] {
	return stageSignalSelector(m, signalSelectorKindListed, selected)
}

// Asynchronous starts a selector for the source's asynchronous semantic signal class.
func (m signalMatches[C]) Asynchronous() signalSelector[C] {
	return stageSignalSelector(m, signalSelectorKindAsynchronous, nil)
}

// When restricts this selector to events whose declared Condition is satisfied.
func (s signalSelector[C]) When(condition Condition) signalSelector[C] {
	return signalSelectorWhen(s, condition)
}

// Unless restricts this selector to events whose declared Condition is not satisfied.
func (s signalSelector[C]) Unless(condition Condition) signalSelector[C] {
	return signalSelectorUnless(s, condition)
}

// Except excludes the supplied exact signals from this selector.
func (s signalSelector[C]) Except(excluded ...Signal) signalSelector[C] {
	return signalSelectorExcept(s, excluded)
}

// Origin restricts matching to the supplied source-origin classes.
func (s signalSelector[C]) Origin(allowed ...SignalOrigin) signalSelector[C] {
	return signalSelectorOrigins(s, allowed)
}

// ExceptOrigin excludes the supplied source-origin classes.
func (s signalSelector[C]) ExceptOrigin(excluded ...SignalOrigin) signalSelector[C] {
	return signalSelectorExcludedOrigins(s, excluded)
}

// ExceptSender excludes events whose sender is target; phase legality still depends on whether
// application-owned target behavior is available.
func (s signalSelector[C]) ExceptSender(target SignalTarget[C]) signalSelector[C] {
	return signalSelectorSender(s, target)
}

// During restricts matching to the supplied semantic signal phases.
func (s signalSelector[C]) During(phases ...SignalPhase) signalSelector[C] {
	return signalSelectorPhases(s, phases)
}

// At fixes the occurrence selector to exactly count for this policy lineage.
func (s signalSelector[C]) At(count int) signalPolicyMatch[C] {
	return signalOccurrence(s, count, count)
}

// AtMost fixes the occurrence selector to occurrences up to count.
func (s signalSelector[C]) AtMost(count int) signalPolicyMatch[C] {
	return signalOccurrence(s, 1, count)
}

// AtLeast fixes the occurrence selector to occurrences from count onward.
func (s signalSelector[C]) AtLeast(count int) signalPolicyMatch[C] {
	return signalOccurrence(s, count, 0)
}

// Between fixes the occurrence selector to the inclusive occurrence range.
func (s signalSelector[C]) Between(minimum, maximum int) signalPolicyMatch[C] {
	return signalOccurrence(s, minimum, maximum)
}

// Each selects per-event aggregation for fixed signal routing windows.
func (s signalSelector[C]) Each() signalAggregationMatch[C] {
	return signalAggregation(s, SignalAggregationEach)
}

// Coalesce selects coalesced-window aggregation, preserving the full occurrence range while using
// the first notification as the representative.
func (s signalSelector[C]) Coalesce() signalAggregationMatch[C] {
	return signalAggregation(s, SignalAggregationCoalesced)
}

// Latest selects latest-window aggregation, preserving the full occurrence range while using the
// last notification as the representative.
func (s signalSelector[C]) Latest() signalAggregationMatch[C] {
	return signalAggregation(s, SignalAggregationLatest)
}

// Deferred marks this policy for dynamic action-dispatch deferral; source acceptance, counting, and
// nondeferred policies continue normally.
func (s signalSelector[C]) Deferred() signalPolicyMatch[C] {
	return signalPolicyDeferred[C](s)
}

// ContinueMatching allows later matching policies for the same event only after this policy's
// immediate action sequence succeeds.
func (s signalSelector[C]) ContinueMatching() signalPolicyMatch[C] {
	return signalPolicyContinueMatching[C](s)
}

// ContinueMatching allows later matching policies only after this policy's immediate sequence
// succeeds.
func (m signalPolicyMatch[C]) ContinueMatching() signalPolicyMatch[C] {
	return signalPolicyContinueMatching[C](m)
}

// Hint attaches ordinary localizable source text to the signal policy without changing matching or
// action semantics.
func (s signalSelector[C]) Hint(hint string) signalPolicyMatch[C] {
	return signalPolicyHint[C](s, hint)
}

// Each selects per-event aggregation for the already occurrence-qualified match.
func (m signalPolicyMatch[C]) Each() signalAggregationMatch[C] {
	return signalAggregation(m, SignalAggregationEach)
}

// Coalesce selects coalesced-window aggregation for the already occurrence-qualified match.
func (m signalPolicyMatch[C]) Coalesce() signalAggregationMatch[C] {
	return signalAggregation(m, SignalAggregationCoalesced)
}

// Latest selects latest-window aggregation for the already occurrence-qualified match.
func (m signalPolicyMatch[C]) Latest() signalAggregationMatch[C] {
	return signalAggregation(m, SignalAggregationLatest)
}

// Deferred marks the occurrence-qualified policy for dynamic action-dispatch deferral.
func (m signalPolicyMatch[C]) Deferred() signalPolicyMatch[C] {
	return signalPolicyDeferred[C](m)
}

// Hint attaches ordinary localizable source text without altering the qualified match.
func (m signalPolicyMatch[C]) Hint(hint string) signalPolicyMatch[C] {
	return signalPolicyHint[C](m, hint)
}

// Deferred marks this aggregated policy for dynamic action-dispatch deferral.
func (m signalAggregationMatch[C]) Deferred() signalAggregationMatch[C] {
	return signalAggregationDeferred[C](m)
}

// ContinueMatching allows later matching policies only after this policy's immediate sequence
// succeeds.
func (m signalAggregationMatch[C]) ContinueMatching() signalAggregationMatch[C] {
	return signalAggregationContinueMatching[C](m)
}

// Hint attaches ordinary localizable source text without changing aggregation or selection.
func (m signalAggregationMatch[C]) Hint(hint string) signalAggregationMatch[C] {
	return signalAggregationHint[C](m, hint)
}

type signalConditionClause struct {
	condition Condition
	negated   bool
}

type authoringSignalTarget struct {
	name          string
	deliver       signalTargetDeliverCallback
	matchesSender signalTargetMatchesSenderCallback
	validName     bool
}

type signalCounterLineage struct{ _ byte }

type signalMatchData struct {
	kind            signalSelectorKind
	signals         []Signal
	excludedSignals []Signal
	origins         []SignalOrigin
	excludedOrigins []SignalOrigin
	excludedSender  authoringSignalTarget
	hasSender       bool
	phases          []SignalPhase
	conditions      []signalConditionClause
	minimum         int
	maximum         int
	aggregation     SignalAggregation
	deferred        bool
	continueMatch   bool
	hint            string
}

type authoringSignalMatch struct {
	signalMatchData

	owner   *draftIdentity
	lineage *signalCounterLineage

	deferredSet bool
	continueSet bool
	hintSet     bool
	phasesSet   bool
	valid       bool
}

type authoringSignalAction struct {
	kind        signalActionKind
	name        string
	handler     signalHandlerCallback
	target      authoringSignalTarget
	signal      Signal
	signalValue *destinationHandle
	endpoint    signalEndpointDraftRef
	delayed     bool
	delay       time.Duration
	delayValue  *destinationHandle
	exitCode    int
	valid       bool
}

type signalActionPlanState struct {
	config       any
	owner        *draftIdentity
	actions      []authoringSignalAction
	pendingDelay bool
	delay        time.Duration
	delayValue   *destinationHandle
	valid        bool
}

func stageSignalSelector[C any](matches signalMatches[C], kind signalSelectorKind, selected []Signal) signalSelector[C] {
	matchData := signalMatchData{
		kind:        kind,
		minimum:     1,
		aggregation: SignalAggregationEach,
	}
	state := &authoringSignalMatch{
		signalMatchData: matchData,
		lineage:         &signalCounterLineage{},
	}
	if matches.session != nil {
		matches.session.use(func(draft *declarationDraft, _ commandRef) {
			state.owner = draft.identity
		})
	}
	state.signals = append([]Signal(nil), selected...)
	state.valid = state.owner != nil && kind.Valid() && validSignalList(state.signals)
	if kind == signalSelectorKindListed && len(state.signals) == 0 {
		state.valid = false
	}
	selector := signalSelector[C]{
		state: state,
	}
	return selector
}

func cloneSignalMatch(input *authoringSignalMatch) *authoringSignalMatch {
	if input == nil {
		return nil
	}
	cloned := *input
	cloned.signals = append([]Signal(nil), input.signals...)
	cloned.excludedSignals = append([]Signal(nil), input.excludedSignals...)
	cloned.origins = append([]SignalOrigin(nil), input.origins...)
	cloned.excludedOrigins = append([]SignalOrigin(nil), input.excludedOrigins...)
	cloned.phases = append([]SignalPhase(nil), input.phases...)
	cloned.conditions = append([]signalConditionClause(nil), input.conditions...)
	return &cloned
}

func signalMatchImpl[C any](match SignalMatch[C]) *authoringSignalMatch {
	switch match := match.(type) {
	case signalSelector[C]:
		if match.state != nil {
			return match.state
		}
	case signalPolicyMatch[C]:
		if match.state != nil {
			return match.state
		}
	case signalAggregationMatch[C]:
		if match.state != nil {
			return match.state
		}
	}
	return nil
}

func signalSelectorWhen[C any](selector signalSelector[C], condition Condition) signalSelector[C] {
	clause := signalConditionClause{
		condition: condition,
	}
	return signalSelectorWithCondition(selector, clause)
}

func signalSelectorUnless[C any](selector signalSelector[C], condition Condition) signalSelector[C] {
	clause := signalConditionClause{
		condition: condition,
		negated:   true,
	}
	return signalSelectorWithCondition(selector, clause)
}

func signalSelectorWithCondition[C any](selector signalSelector[C], clause signalConditionClause) signalSelector[C] {
	matchState := signalMatchImpl[C](selector)
	impl := cloneSignalMatch(matchState)
	if impl == nil {
		return signalSelector[C]{}
	}

	if clause.condition.state.validFor(impl.owner) {
		impl.conditions = append(impl.conditions, clause)
	} else {
		impl.valid = false
	}

	result := signalSelector[C]{
		state: impl,
	}
	return result
}

func signalSelectorExcept[C any](selector signalSelector[C], excluded []Signal) signalSelector[C] {
	matchState := signalMatchImpl[C](selector)
	impl := cloneSignalMatch(matchState)
	if impl == nil {
		return signalSelector[C]{}
	}
	if !validSignalList(excluded) {
		impl.valid = false
	} else {
		impl.excludedSignals = append(impl.excludedSignals, excluded...)
	}
	result := signalSelector[C]{
		state: impl,
	}
	return result
}

func signalSelectorOrigins[C any](selector signalSelector[C], origins []SignalOrigin) signalSelector[C] {
	matchState := signalMatchImpl[C](selector)
	impl := cloneSignalMatch(matchState)
	if impl == nil {
		return signalSelector[C]{}
	}
	if !validSignalOrigins(origins) {
		impl.valid = false
	} else {
		impl.origins = append(impl.origins, origins...)
	}
	result := signalSelector[C]{
		state: impl,
	}
	return result
}

func signalSelectorExcludedOrigins[C any](selector signalSelector[C], origins []SignalOrigin) signalSelector[C] {
	matchState := signalMatchImpl[C](selector)
	impl := cloneSignalMatch(matchState)
	if impl == nil {
		return signalSelector[C]{}
	}
	if !validSignalOrigins(origins) {
		impl.valid = false
	} else {
		impl.excludedOrigins = append(impl.excludedOrigins, origins...)
	}
	result := signalSelector[C]{
		state: impl,
	}
	return result
}

func signalSelectorSender[C any](selector signalSelector[C], target SignalTarget[C]) signalSelector[C] {
	matchState := signalMatchImpl[C](selector)
	impl := cloneSignalMatch(matchState)
	if impl == nil {
		return signalSelector[C]{}
	}
	erased := eraseSignalTarget(target)
	if !erased.validName || erased.matchesSender == nil || impl.hasSender {
		impl.valid = false
	} else {
		impl.excludedSender = erased
		impl.hasSender = true
	}
	result := signalSelector[C]{
		state: impl,
	}
	return result
}

func signalSelectorPhases[C any](selector signalSelector[C], phases []SignalPhase) signalSelector[C] {
	matchState := signalMatchImpl[C](selector)
	impl := cloneSignalMatch(matchState)
	if impl == nil {
		return signalSelector[C]{}
	}
	if impl.phasesSet || !validSignalPhases(phases) {
		impl.valid = false
	} else {
		impl.phases = normalizedSignalPhases(phases)
		impl.phasesSet = true
	}
	result := signalSelector[C]{
		state: impl,
	}
	return result
}

func signalOccurrence[C any](selector signalSelector[C], minimum, maximum int) signalPolicyMatch[C] {
	matchState := signalMatchImpl[C](selector)
	impl := cloneSignalMatch(matchState)
	if impl == nil {
		return signalPolicyMatch[C]{}
	}
	minimumInvalid := minimum < 1 || maximum < 0
	maximumInvalid := maximum != 0 && maximum < minimum
	if minimumInvalid || maximumInvalid {
		impl.valid = false
	} else {
		impl.minimum = minimum
		impl.maximum = maximum
	}
	match := signalPolicyMatch[C]{
		state: impl,
	}
	return match
}

func signalAggregation[C any](match SignalMatch[C], aggregation SignalAggregation) signalAggregationMatch[C] {
	matchState := signalMatchImpl(match)
	impl := cloneSignalMatch(matchState)
	if impl == nil {
		return signalAggregationMatch[C]{}
	}
	impl.aggregation = aggregation
	result := signalAggregationMatch[C]{
		state: impl,
	}
	return result
}

func signalDeferredMatch[C any](match SignalMatch[C]) *authoringSignalMatch {
	matchState := signalMatchImpl(match)
	impl := cloneSignalMatch(matchState)
	if impl == nil {
		return nil
	}
	if impl.deferredSet {
		impl.valid = false
	} else {
		impl.deferred = true
		impl.deferredSet = true
	}
	return impl
}

func signalContinueMatchingMatch[C any](match SignalMatch[C]) *authoringSignalMatch {
	matchState := signalMatchImpl(match)
	impl := cloneSignalMatch(matchState)
	if impl == nil {
		return nil
	}
	if impl.continueSet {
		impl.valid = false
	} else {
		impl.continueMatch = true
		impl.continueSet = true
	}
	return impl
}

func signalHintMatch[C any](match SignalMatch[C], hint string) *authoringSignalMatch {
	matchState := signalMatchImpl(match)
	impl := cloneSignalMatch(matchState)
	if impl == nil {
		return nil
	}
	if impl.hintSet || containsForbiddenDeclarationText(hint) {
		impl.valid = false
	} else {
		impl.hint = hint
		impl.hintSet = true
	}
	return impl
}

func signalPolicyDeferred[C any](match SignalMatch[C]) signalPolicyMatch[C] {
	state := signalDeferredMatch(match)
	result := signalPolicyMatch[C]{
		state: state,
	}
	return result
}

func signalPolicyContinueMatching[C any](match SignalMatch[C]) signalPolicyMatch[C] {
	state := signalContinueMatchingMatch(match)
	result := signalPolicyMatch[C]{
		state: state,
	}
	return result
}

func signalPolicyHint[C any](match SignalMatch[C], hint string) signalPolicyMatch[C] {
	state := signalHintMatch(match, hint)
	result := signalPolicyMatch[C]{
		state: state,
	}
	return result
}

func signalAggregationDeferred[C any](match SignalMatch[C]) signalAggregationMatch[C] {
	state := signalDeferredMatch(match)
	result := signalAggregationMatch[C]{
		state: state,
	}
	return result
}

func signalAggregationContinueMatching[C any](match SignalMatch[C]) signalAggregationMatch[C] {
	state := signalContinueMatchingMatch(match)
	result := signalAggregationMatch[C]{
		state: state,
	}
	return result
}

func signalAggregationHint[C any](match SignalMatch[C], hint string) signalAggregationMatch[C] {
	state := signalHintMatch(match, hint)
	result := signalAggregationMatch[C]{
		state: state,
	}
	return result
}

func stageSignalClear[C any](signals *Signals[C]) {
	if signals == nil || signals.session == nil {
		panicBuilderMisuse()
	}

	signals.session.use(func(draft *declarationDraft, command commandRef) {
		position := draft.nextPosition()
		record := signalClearDraft{
			position: position,
			command:  command,
			profile:  signals.profile,
			valid:    true,
		}
		draft.signalClears.append(draft, record)
	})
}

func stageSignalPolicy[C any](signals *Signals[C], match SignalMatch[C], plan SignalActionPlan[C]) {
	if signals == nil || signals.session == nil {
		panicBuilderMisuse()
	}

	matchState := signalMatchImpl(match)
	m := cloneSignalMatch(matchState)
	p := signalActionPlanStateOf(plan)
	signals.session.use(func(draft *declarationDraft, command commandRef) {
		valid := m != nil && p != nil && m.valid && p.valid && !p.pendingDelay &&
			m.owner == draft.identity && p.owner == draft.identity && len(p.actions) > 0
		position := draft.nextPosition()
		record := signalPolicyDraft{
			position: position,
			command:  command,
			profile:  signals.profile,
			match:    m,
			plan:     p,
			valid:    valid,
		}
		draft.signalPolicies.append(draft, record)
	})
}

func validSignalList(values []Signal) bool {
	seen := make(map[Signal]struct{})
	for _, signal := range values {
		if !signal.valid() {
			return false
		}
		if _, ok := seen[signal]; ok {
			return false
		}
		seen[signal] = struct{}{}
	}
	return true
}

func validSignalOrigins(values []SignalOrigin) bool {
	seen := make(map[SignalOrigin]struct{})
	for _, v := range values {
		if v < SignalOriginTerminal || v > SignalOriginRuntime {
			return false
		}
		if _, ok := seen[v]; ok {
			return false
		}
		seen[v] = struct{}{}
	}
	return true
}

func validSignalPhases(values []SignalPhase) bool {
	if len(values) == 0 {
		return false
	}
	seen := make(map[SignalPhase]struct{})
	for _, v := range values {
		if v < SignalPhaseResolution || v > SignalPhaseCleanup {
			return false
		}
		if _, ok := seen[v]; ok {
			return false
		}
		seen[v] = struct{}{}
	}
	return true
}

func normalizedSignalPhases(values []SignalPhase) []SignalPhase {
	result := make([]SignalPhase, 0, len(values))
	for _, phase := range []SignalPhase{SignalPhaseResolution, SignalPhaseExecution, SignalPhaseCleanup} {
		if slices.Contains(values, phase) {
			result = append(result, phase)
		}
	}
	return result
}

type signalPolicyRecord struct {
	meta       recordMeta[SignalPolicyID]
	command    CommandID
	counter    SignalCounterID
	definition signalPolicyDefinition
}

func acceptSignalPolicyRecord(id SignalPolicyID, command CommandID, position declarationPosition) signalPolicyRecord {
	mustCommand(command)
	meta := acceptRecordMeta(id, position)
	record := signalPolicyRecord{
		meta:    meta,
		command: command,
	}
	return record
}

func (r signalPolicyRecord) Definition() (signalPolicyDefinition, bool) {
	return r.definition, r.definition.Valid()
}

func (r signalPolicyRecord) Counter() (SignalCounterID, bool) {
	return r.counter, r.counter.present()
}

type signalCounterRecord struct {
	meta   recordMeta[SignalCounterID]
	policy SignalPolicyID
}

func acceptSignalCounterRecord(id SignalCounterID, policy SignalPolicyID, position declarationPosition) signalCounterRecord {
	if !policy.present() {
		panic("semantic: invalid signal-policy identity")
	}
	meta := acceptRecordMeta(id, position)
	record := signalCounterRecord{
		meta:   meta,
		policy: policy,
	}
	return record
}

type signalSelectorKind uint8

const (
	signalSelectorKindUnknown signalSelectorKind = iota
	signalSelectorKindInterrupt
	signalSelectorKindTerminate
	signalSelectorKindListed
	signalSelectorKindAsynchronous
	signalSelectorKindShutdown
)

func (k signalSelectorKind) Valid() bool {
	return k >= signalSelectorKindInterrupt && k <= signalSelectorKindShutdown
}

// Only an explicit listed selector carries included signal identities. Other
// accepted selector modes are class interpretations, not empty list carriers.
type signalSelectorPayload interface{ signalSelectorPayload() }

type (
	listedSignalSelector struct{ signals []Signal }
	classSignalSelector  struct{ kind signalSelectorKind }
)

func (listedSignalSelector) signalSelectorPayload() {}
func (classSignalSelector) signalSelectorPayload()  {}

type signalSelectorDefinition struct {
	payload              signalSelectorPayload
	excludedSignals      []Signal
	origins              []SignalOrigin
	excludedOrigins      []SignalOrigin
	excludedSender       string
	excludedSenderTarget signalTargetDefinition
	phases               []SignalPhase
}

func (m signalMatchData) selector() (signalSelectorDefinition, bool) {
	phases := slices.Clone(m.phases)
	if len(phases) == 0 {
		phases = []SignalPhase{SignalPhaseExecution}
	}
	excludedSignals := slices.Clone(m.excludedSignals)
	origins := slices.Clone(m.origins)
	excludedOrigins := slices.Clone(m.excludedOrigins)
	definition := signalSelectorDefinition{
		excludedSignals: excludedSignals,
		origins:         origins,
		excludedOrigins: excludedOrigins,
		excludedSender:  m.excludedSender.name,
		phases:          phases,
	}
	if m.kind == signalSelectorKindListed {
		signals := slices.Clone(m.signals)
		definition.payload = listedSignalSelector{
			signals: signals,
		}
	} else if len(m.signals) == 0 {
		definition.payload = classSignalSelector{
			kind: m.kind,
		}
	}
	if !definition.Valid() {
		return signalSelectorDefinition{}, false
	}
	return definition, true
}

func (s signalSelectorDefinition) Valid() bool {
	kind := s.Kind()
	if !kind.Valid() {
		return false
	}
	if len(s.phases) == 0 {
		return false
	}
	if listed, ok := s.payload.(listedSignalSelector); ok {
		if len(listed.signals) == 0 {
			return false
		}
		if !validSignalSet(listed.signals) {
			return false
		}
	}
	if !validSignalSet(s.excludedSignals) {
		return false
	}
	for _, values := range [][]SignalOrigin{s.origins, s.excludedOrigins} {
		local := make(map[SignalOrigin]struct{}, len(values))
		for _, origin := range values {
			if origin < SignalOriginTerminal || origin > SignalOriginRuntime {
				return false
			}
			if _, duplicate := local[origin]; duplicate {
				return false
			}
			local[origin] = struct{}{}
		}
	}
	seenPhases := make(map[SignalPhase]struct{}, len(s.phases))
	for _, phase := range s.phases {
		if !phase.valid() {
			return false
		}
		if _, duplicate := seenPhases[phase]; duplicate {
			return false
		}
		seenPhases[phase] = struct{}{}
	}
	return true
}

func (s signalSelectorDefinition) Kind() signalSelectorKind {
	switch payload := s.payload.(type) {
	case listedSignalSelector:
		return signalSelectorKindListed
	case classSignalSelector:
		return payload.kind
	default:
		return signalSelectorKindUnknown
	}
}

// effectiveListedSignals returns concrete listed membership after exclusions.
// Class selectors have no concrete membership before source resolution.
func (s signalSelectorDefinition) effectiveListedSignals() []Signal {
	listed, ok := s.payload.(listedSignalSelector)
	if !ok {
		return nil
	}
	return s.withoutExcludedSignals(listed.signals)
}

func (s signalSelectorDefinition) withoutExcludedSignals(candidates []Signal) []Signal {
	var excluded map[Signal]struct{}
	if len(s.excludedSignals) != 0 {
		excluded = make(map[Signal]struct{}, len(s.excludedSignals))
		for _, signal := range s.excludedSignals {
			excluded[signal] = struct{}{}
		}
	}
	result := make([]Signal, 0, len(candidates))
	for _, signal := range candidates {
		if _, skip := excluded[signal]; skip {
			continue
		}
		result = append(result, signal)
	}
	return result
}

func validSignalSet(values []Signal) bool {
	seen := make(map[Signal]struct{}, len(values))
	for _, signal := range values {
		if !signal.valid() {
			return false
		}
		if _, duplicate := seen[signal]; duplicate {
			return false
		}
		seen[signal] = struct{}{}
	}
	return true
}

type signalOccurrenceRange struct{ minimum, maximum int }

func acceptSignalOccurrenceRange(minimum, maximum int) signalOccurrenceRange {
	minimumInvalid := minimum < 1 || maximum < 0
	maximumInvalid := maximum != 0 && maximum < minimum
	if minimumInvalid || maximumInvalid {
		panic("semantic: invalid signal occurrence range")
	}
	occurrence := signalOccurrenceRange{
		minimum: minimum,
		maximum: maximum,
	}
	return occurrence
}

func (r signalOccurrenceRange) Valid() bool {
	if r.minimum < 1 || r.maximum < 0 {
		return false
	}
	return r.maximum == 0 || r.maximum >= r.minimum
}

type (
	signalHandlerCallback             func(context.Context, any, any) error
	signalTargetDeliverCallback       func(context.Context, any, any) error
	signalTargetMatchesSenderCallback func(context.Context, any, SignalSender) (bool, error)
)

type signalTargetDefinition struct {
	name          string
	deliver       signalTargetDeliverCallback
	matchesSender signalTargetMatchesSenderCallback
}

func acceptSignalTargetDefinition(name string, deliver signalTargetDeliverCallback, matches signalTargetMatchesSenderCallback) signalTargetDefinition {
	definition := signalTargetDefinition{
		name:          name,
		deliver:       deliver,
		matchesSender: matches,
	}

	return definition
}

func (t signalTargetDefinition) ValidForDelivery() bool { return t.name != "" && t.deliver != nil }

type signalActionKind uint8

const (
	signalActionKindUnknown signalActionKind = iota
	signalActionKindIgnore
	signalActionKindCancel
	signalActionKindHandle
	signalActionKindForward
	signalActionKindSend
	signalActionKindAbort
	signalActionKindReraise
	signalActionKindEmit
)

func (k signalActionKind) Valid() bool {
	return k >= signalActionKindIgnore && k <= signalActionKindEmit
}

// Accepted signal actions retain the resolved, mutually exclusive payload
// through policy publication, schema projection and execution. Scheduling is
// orthogonal to the selected action and may express an explicit delay source.
type signalActionPayload interface{ signalActionPayload() }

type (
	signalIgnoreAction  struct{}
	signalCancelAction  struct{}
	signalReraiseAction struct{}
	signalHandleAction  struct {
		name    string
		handler signalHandlerCallback
	}
)

type (
	signalForwardDefinition struct{ target signalTargetDefinition }
	signalSendDefinition    struct {
		target  signalTargetDefinition
		operand signalSendOperand
	}
)

type (
	signalAbortPayload   struct{ exitCode int }
	signalEmitDefinition struct{ endpoint SignalEndpointID }
)

// Send source is one literal signal or one resolved value destination.
type (
	signalSendOperand        interface{ signalSendOperand() }
	literalSignalOperand     struct{ signal Signal }
	destinationSignalOperand struct{ value ValueID }
)

func (literalSignalOperand) signalSendOperand()     {}
func (destinationSignalOperand) signalSendOperand() {}

func acceptSignalSendOperand(signal Signal, value ValueID) signalSendOperand {
	switch {
	case signal.valid() && !value.present():
		operand := literalSignalOperand{
			signal: signal,
		}
		return operand
	case !signal.valid() && value.present():
		operand := destinationSignalOperand{
			value: value,
		}
		return operand
	default:
		return nil
	}
}

// Scheduling is independent of action identity but only one accepted delay
// source is meaningful at a time.
type (
	signalDelayPayload     interface{ signalDelayPayload() }
	immediateSignalDelay   struct{}
	fixedSignalDelay       struct{ duration time.Duration }
	destinationSignalDelay struct{ destination ValueID }
)

func (immediateSignalDelay) signalDelayPayload()   {}
func (fixedSignalDelay) signalDelayPayload()       {}
func (destinationSignalDelay) signalDelayPayload() {}

func acceptSignalDelay(delayed bool, duration time.Duration, value ValueID) signalDelayPayload {
	switch {
	case !delayed && duration == 0 && !value.present():
		return immediateSignalDelay{}
	case delayed && duration > 0 && !value.present():
		delay := fixedSignalDelay{
			duration: duration,
		}
		return delay
	case delayed && duration == 0 && value.present():
		delay := destinationSignalDelay{
			destination: value,
		}
		return delay
	default:
		return nil
	}
}

func (signalIgnoreAction) signalActionPayload()      {}
func (signalCancelAction) signalActionPayload()      {}
func (signalReraiseAction) signalActionPayload()     {}
func (signalHandleAction) signalActionPayload()      {}
func (signalForwardDefinition) signalActionPayload() {}
func (signalSendDefinition) signalActionPayload()    {}
func (signalAbortPayload) signalActionPayload()      {}
func (signalEmitDefinition) signalActionPayload()    {}

type signalActionDefinition struct {
	payload   signalActionPayload
	delay     signalDelayPayload
	sensitive bool
}

func (a signalActionDefinition) Valid() bool {
	if a.delay == nil {
		return false
	}
	switch value := a.payload.(type) {
	case signalIgnoreAction, signalCancelAction, signalReraiseAction, signalAbortPayload:
		return true
	case signalHandleAction:
		return value.name != "" && value.handler != nil
	case signalForwardDefinition:
		return value.target.ValidForDelivery()
	case signalSendDefinition:
		return value.target.ValidForDelivery() && value.operand != nil
	case signalEmitDefinition:
		_, immediate := a.delay.(immediateSignalDelay)
		return immediate && value.endpoint.present()
	default:
		return false
	}
}

func (a signalActionDefinition) Kind() signalActionKind {
	switch a.payload.(type) {
	case signalIgnoreAction:
		return signalActionKindIgnore
	case signalCancelAction:
		return signalActionKindCancel
	case signalReraiseAction:
		return signalActionKindReraise
	case signalHandleAction:
		return signalActionKindHandle
	case signalForwardDefinition:
		return signalActionKindForward
	case signalSendDefinition:
		return signalActionKindSend
	case signalAbortPayload:
		return signalActionKindAbort
	case signalEmitDefinition:
		return signalActionKindEmit
	default:
		return signalActionKindUnknown
	}
}

func (a signalActionDefinition) Name() string {
	switch value := a.payload.(type) {
	case signalHandleAction:
		return value.name
	case signalForwardDefinition:
		return value.target.name
	case signalSendDefinition:
		return value.target.name
	default:
		return ""
	}
}

func (a signalActionDefinition) Handler() signalHandlerCallback {
	if value, ok := a.payload.(signalHandleAction); ok {
		return value.handler
	}
	return nil
}

func (a signalActionDefinition) Target() signalTargetDefinition {
	switch value := a.payload.(type) {
	case signalForwardDefinition:
		return value.target
	case signalSendDefinition:
		return value.target
	default:
		return signalTargetDefinition{}
	}
}

// Signal returns the signal used by a send action.
func (a signalActionDefinition) Signal() Signal {
	if value, ok := a.payload.(signalSendDefinition); ok {
		literal, ok := value.operand.(literalSignalOperand)
		if ok {
			return literal.signal
		}
	}
	return Signal{}
}

func (a signalActionDefinition) SignalValue() (ValueID, bool) {
	if value, ok := a.payload.(signalSendDefinition); ok {
		destination, ok := value.operand.(destinationSignalOperand)
		if ok {
			return destination.value, destination.value.present()
		}
	}
	return 0, false
}

func (a signalActionDefinition) Endpoint() (SignalEndpointID, bool) {
	if value, ok := a.payload.(signalEmitDefinition); ok {
		return value.endpoint, value.endpoint.present()
	}
	return 0, false
}

func (a signalActionDefinition) Delayed() bool {
	switch a.delay.(type) {
	case fixedSignalDelay, destinationSignalDelay:
		return true
	default:
		return false
	}
}

func (a signalActionDefinition) Delay() time.Duration {
	fixed, ok := a.delay.(fixedSignalDelay)
	if ok {
		return fixed.duration
	}
	return 0
}

func (a signalActionDefinition) DelayValue() (ValueID, bool) {
	value, ok := a.delay.(destinationSignalDelay)
	if ok {
		return value.destination, value.destination.present()
	}
	return 0, false
}

func (a signalActionDefinition) ExitCode() int {
	if value, ok := a.payload.(signalAbortPayload); ok {
		return value.exitCode
	}
	return 0
}

type signalPolicyDefinition struct {
	selector         signalSelectorDefinition
	occurrence       signalOccurrenceRange
	aggregation      SignalAggregation
	deferred         bool
	continueMatching bool
	hint             string
	actions          []signalActionDefinition
	activation       condition
	hasActivation    bool
	requiredSource   SignalSourceCapabilities
	requiredHost     SignalHostCapabilities
}

func (d signalPolicyDefinition) snapshot() signalPolicyDefinition {
	selector := d.selector
	selector.excludedSignals = append([]Signal(nil), selector.excludedSignals...)
	selector.origins = append([]SignalOrigin(nil), selector.origins...)
	selector.excludedOrigins = append([]SignalOrigin(nil), selector.excludedOrigins...)
	selector.phases = append([]SignalPhase(nil), selector.phases...)
	if listed, ok := selector.payload.(listedSignalSelector); ok {
		listed.signals = append([]Signal(nil), listed.signals...)
		selector.payload = listed
	}
	d.selector = selector
	d.actions = append([]signalActionDefinition(nil), d.actions...)
	d.activation = d.activation.snapshot()
	return d
}

func (d signalPolicyDefinition) Valid() bool {
	if !d.selector.Valid() {
		return false
	}
	if !d.occurrence.Valid() {
		return false
	}
	if !d.aggregation.valid() {
		return false
	}
	if len(d.actions) == 0 {
		return false
	}
	if d.requiredSource&^signalSourceCapabilityMask != 0 {
		return false
	}
	if d.requiredHost&^signalHostCapabilityMask != 0 {
		return false
	}
	if d.hasActivation && !d.activation.Valid() {
		return false
	}
	for _, action := range d.actions {
		if !action.Valid() {
			return false
		}
	}
	return true
}

func (d signalPolicyDefinition) Activation() (condition, bool) { return d.activation, d.hasActivation }

type signalPolicyScope struct {
	command        CommandID
	profile        GrammarProfileID
	clearInherited bool
	position       declarationPosition
}

func acceptSignalPolicyScope(command CommandID, profile GrammarProfileID, clearInherited bool, position declarationPosition) signalPolicyScope {
	mustCommand(command)
	result := signalPolicyScope{
		command:        command,
		profile:        profile,
		clearInherited: clearInherited,
		position:       position,
	}

	return result
}

// Each accepted action carries only the operands meaningful for its kind.
// Scheduling is shared by the actions permitted to execute after a delay.
type signalActionAcceptanceInput struct {
	action     signalAcceptedAction
	delayed    bool
	delay      time.Duration
	delayValue destinationIdentity
}

type signalAcceptedAction interface{ acceptedSignalAction() }

// Forward, Send, and Emit still need acceptance-stage payloads because
// their declared targets/endpoints are not resolved until publication.
type (
	signalForwardAcceptance struct{ target authoringSignalTarget }
	signalSendAcceptance    struct {
		target      authoringSignalTarget
		signal      Signal
		signalValue destinationIdentity
	}
	signalEmitAcceptance struct {
		endpoint *signalEndpointAcceptanceInput
	}
)

func (signalIgnoreAction) acceptedSignalAction()      {}
func (signalCancelAction) acceptedSignalAction()      {}
func (signalReraiseAction) acceptedSignalAction()     {}
func (signalHandleAction) acceptedSignalAction()      {}
func (signalForwardAcceptance) acceptedSignalAction() {}
func (signalSendAcceptance) acceptedSignalAction()    {}
func (signalAbortPayload) acceptedSignalAction()      {}
func (signalEmitAcceptance) acceptedSignalAction()    {}

type signalPolicyAcceptanceInput struct {
	match   signalMatchData
	lineage any
	actions []signalActionAcceptanceInput
}

func staticSignalPolicyAcceptanceInput(source *declarationDraft, value signalPolicyDraft) (signalPolicyAcceptanceInput, bool) {
	if source == nil || !validSignalPolicyDraft(source, value) {
		return signalPolicyAcceptanceInput{}, false
	}
	match := value.match
	actions := make([]signalActionAcceptanceInput, len(value.plan.actions))
	for index, action := range value.plan.actions {
		var signalValue destinationIdentity
		if action.signalValue != nil {
			signalValue = action.signalValue.currentIdentity()
		}
		var delayValue destinationIdentity
		if action.delayValue != nil {
			delayValue = action.delayValue.currentIdentity()
		}
		var endpoint *signalEndpointAcceptanceInput
		if action.endpoint.valid() {
			value, ok := source.signalEndpoints.resolve(source, action.endpoint)
			if !ok {
				panic("cli: validated signal endpoint cannot resolve")
			}
			endpoint = &signalEndpointAcceptanceInput{
				key:     action.endpoint,
				binding: value.binding,
				adapt:   value.adapt,
			}
		}
		accepted := signalActionAcceptanceInput{
			delayed:    action.delayed,
			delay:      action.delay,
			delayValue: delayValue,
		}
		switch action.kind {
		case signalActionKindIgnore:
			accepted.action = signalIgnoreAction{}
		case signalActionKindCancel:
			accepted.action = signalCancelAction{}
		case signalActionKindReraise:
			accepted.action = signalReraiseAction{}
		case signalActionKindHandle:
			accepted.action = signalHandleAction{
				name:    action.name,
				handler: action.handler,
			}
		case signalActionKindForward:
			accepted.action = signalForwardAcceptance{
				target: action.target,
			}
		case signalActionKindSend:
			accepted.action = signalSendAcceptance{
				target:      action.target,
				signal:      action.signal,
				signalValue: signalValue,
			}
		case signalActionKindAbort:
			accepted.action = signalAbortPayload{
				exitCode: action.exitCode,
			}
		case signalActionKindEmit:
			accepted.action = signalEmitAcceptance{
				endpoint: endpoint,
			}
		case signalActionKindUnknown:
			// Keep an invalid draft unrepresented for normal validation.
		}
		actions[index] = accepted
	}
	policyInput := signalPolicyAcceptanceInput{
		match:   match.signalMatchData,
		lineage: match.lineage,
		actions: actions,
	}
	return policyInput, true
}

func batchSignalPolicyAcceptanceInput(declarations *batchDeclarations, value batchSignalPolicy) signalPolicyAcceptanceInput {
	if declarations == nil {
		panic("cli: validated provider signal policy is incomplete")
	}
	if value.lineage == nil {
		panic("cli: validated provider signal policy is incomplete")
	}
	if len(value.actions) == 0 {
		panic("cli: validated provider signal policy is incomplete")
	}
	match := value.match
	actions := make([]signalActionAcceptanceInput, len(value.actions))
	for index, action := range value.actions {
		var endpoint *signalEndpointAcceptanceInput
		if action.endpoint.valid() {
			endpointIndex := action.endpoint.sliceIndex()
			if endpointIndex < 0 || endpointIndex >= len(declarations.signalEndpoints) {
				panic("cli: validated provider signal endpoint cannot resolve")
			}
			value := declarations.signalEndpoints[endpointIndex]
			endpoint = &signalEndpointAcceptanceInput{
				key:     action.endpoint,
				binding: value.binding,
				adapt:   value.adapt,
			}
		}
		accepted := signalActionAcceptanceInput{
			delayed:    action.delayed,
			delay:      action.delay,
			delayValue: action.delayValue,
		}
		switch action.kind {
		case signalActionKindIgnore:
			accepted.action = signalIgnoreAction{}
		case signalActionKindCancel:
			accepted.action = signalCancelAction{}
		case signalActionKindReraise:
			accepted.action = signalReraiseAction{}
		case signalActionKindHandle:
			accepted.action = signalHandleAction{
				name:    action.name,
				handler: action.handler,
			}
		case signalActionKindForward:
			accepted.action = signalForwardAcceptance{
				target: action.target,
			}
		case signalActionKindSend:
			accepted.action = signalSendAcceptance{
				target:      action.target,
				signal:      action.signal,
				signalValue: action.signalValue,
			}
		case signalActionKindAbort:
			accepted.action = signalAbortPayload{
				exitCode: action.exitCode,
			}
		case signalActionKindEmit:
			accepted.action = signalEmitAcceptance{
				endpoint: endpoint,
			}
		case signalActionKindUnknown:
			// Keep an invalid draft unrepresented for normal validation.
		}
		actions[index] = accepted
	}
	policyInput := signalPolicyAcceptanceInput{
		match:   match,
		lineage: value.lineage,
		actions: actions,
	}
	return policyInput
}

var errInvalidSignalPolicyDeclaration = errors.New("cli: invalid signal policy declaration")

func prepareSignalPolicyDefinition(draft *declarationCandidate, policyValue signalPolicyAcceptanceInput, command acceptanceCommandRef, resolver destinationAcceptanceResolver, endpoints map[any]signalEndpointRef, position declarationPosition) (signalPolicyDefinition, error) {
	match := policyValue.match
	selector, ok := match.selector()
	if !ok {
		return signalPolicyDefinition{}, errInvalidSignalPolicyDeclaration
	}
	if match.hasSender {
		target := acceptSignalTargetDefinition(match.excludedSender.name, nil, match.excludedSender.matchesSender)
		if selector.excludedSender == "" {
			return signalPolicyDefinition{}, errInvalidSignalPolicyDeclaration
		}
		if target.name != selector.excludedSender {
			return signalPolicyDefinition{}, errInvalidSignalPolicyDeclaration
		}
		if target.matchesSender == nil {
			return signalPolicyDefinition{}, errInvalidSignalPolicyDeclaration
		}
		selector.excludedSenderTarget = target
	}

	activation, hasActivation, ok := prepareSignalActivation(match.conditions, resolver)
	if !ok {
		return signalPolicyDefinition{}, errInvalidSignalPolicyDeclaration
	}

	var requiredSource SignalSourceCapabilities
	if len(selector.origins) != 0 || len(selector.excludedOrigins) != 0 {
		requiredSource |= SignalSourceCapabilityOrigin
	}
	if match.hasSender {
		requiredSource |= SignalSourceCapabilitySender
	}
	var requiredHost SignalHostCapabilities
	actions := make([]signalActionDefinition, 0, len(policyValue.actions))
	for _, action := range policyValue.actions {
		definition, host, err := prepareSignalAction(draft, command, action, resolver, endpoints, position)
		if err != nil {
			return signalPolicyDefinition{}, err
		}
		if definition.Kind() == signalActionKindReraise {
			requiredSource |= SignalSourceCapabilityReraise
		}
		requiredHost |= host
		actions = append(actions, definition)
	}

	occurrence := acceptSignalOccurrenceRange(match.minimum, match.maximum)
	definition := signalPolicyDefinition{
		selector:         selector,
		occurrence:       occurrence,
		aggregation:      match.aggregation,
		deferred:         match.deferred,
		continueMatching: match.continueMatch,
		hint:             match.hint,
		actions:          actions,
		activation:       activation,
		hasActivation:    hasActivation,
		requiredSource:   requiredSource,
		requiredHost:     requiredHost,
	}
	if !definition.Valid() {
		return signalPolicyDefinition{}, errInvalidSignalPolicyDeclaration
	}
	return definition, nil
}

func prepareSignalActivation(clauses []signalConditionClause, resolver destinationAcceptanceResolver) (condition, bool, bool) {
	if len(clauses) == 0 {
		return condition{}, false, true
	}
	children := make([]condition, 0, len(clauses))
	for _, clause := range clauses {
		acceptedCondition, ok := prepareCondition(clause.condition, resolver)
		if !ok {
			return condition{}, false, false
		}
		if clause.negated {
			children := []condition{acceptedCondition}
			acceptedCondition = acceptNegatedCondition(children)
		}
		children = append(children, acceptedCondition)
	}
	if len(children) == 1 {
		return children[0], true, true
	}
	accepted := acceptConditionGroup(conditionKindAll, children)
	return accepted, true, true
}

func prepareSignalAction(draft *declarationCandidate, command acceptanceCommandRef, action signalActionAcceptanceInput, resolver destinationAcceptanceResolver, endpoints map[any]signalEndpointRef, position declarationPosition) (signalActionDefinition, SignalHostCapabilities, error) {
	// Preserve the prior resolution precedence: a supplied Send signal is
	// resolved before a separately declared escalation duration.
	var signalValue ValueID
	if send, ok := action.action.(signalSendAcceptance); ok && send.signalValue != nil {
		id, found := resolver.ValueID(send.signalValue)
		if !found {
			return signalActionDefinition{}, 0, errInvalidSignalPolicyDeclaration
		}
		signalValue = id
	}
	var delayValue ValueID
	if action.delayValue != nil {
		id, ok := resolver.ValueID(action.delayValue)
		if !ok {
			return signalActionDefinition{}, 0, errInvalidSignalPolicyDeclaration
		}
		delayValue = id
	}
	delay := acceptSignalDelay(action.delayed, action.delay, delayValue)
	definition := signalActionDefinition{
		delay: delay,
	}
	var host SignalHostCapabilities
	switch accepted := action.action.(type) {
	case signalIgnoreAction:
		definition.payload = accepted
	case signalCancelAction:
		definition.payload = accepted
	case signalReraiseAction:
		definition.payload = accepted
	case signalHandleAction:
		definition.payload = accepted
	case signalForwardAcceptance:
		target := acceptSignalTargetDefinition(accepted.target.name, accepted.target.deliver, accepted.target.matchesSender)
		definition.payload = signalForwardDefinition{
			target: target,
		}
	case signalSendAcceptance:
		target := acceptSignalTargetDefinition(accepted.target.name, accepted.target.deliver, accepted.target.matchesSender)
		operand := acceptSignalSendOperand(accepted.signal, signalValue)
		definition.payload = signalSendDefinition{
			target:  target,
			operand: operand,
		}
	case signalAbortPayload:
		definition.payload = accepted
		host = SignalHostCapabilityAbort
	case signalEmitAcceptance:
		if accepted.endpoint == nil || !accepted.endpoint.binding.Valid() {
			return signalActionDefinition{}, 0, errInvalidSignalPolicyDeclaration
		}
		ref, exists := endpoints[accepted.endpoint.key]
		if !exists {
			ref = draft.SignalEndpoint(command, position)
			draft.SignalEndpointBinding(ref, accepted.endpoint.binding, accepted.endpoint.adapt, position)
			endpoints[accepted.endpoint.key] = ref
		}
		definition.payload = signalEmitDefinition{
			endpoint: ref.id,
		}
	default:
		return signalActionDefinition{}, 0, errInvalidSignalPolicyDeclaration
	}
	if !definition.Valid() {
		return signalActionDefinition{}, 0, errInvalidSignalPolicyDeclaration
	}
	return definition, host, nil
}

func (s *staticAcceptance) stageSignals() error {
	if s.candidate == nil {
		panic("cli: nil static signal acceptance candidate")
	}
	counters := make(map[any]signalCounterRef)
	endpoints := make(map[any]signalEndpointRef)

	for index := range len(s.plan.records) {
		record := s.plan.records[index]
		position := s.plan.positionFor(index)
		command := acceptanceCommandRef{}
		if record.kind == declarationRecordSignalClear || record.kind == declarationRecordSignalPolicy {
			command = s.mustCommand(record.commandIndex)
		}
		profile, hasProfile := s.signalProfile(record)
		switch record.kind {
		case declarationRecordSignalClear:
			s.candidate.SignalPolicyScope(command, profile, true, position)
		case declarationRecordSignalPolicy:
			policyValue, valid := staticSignalPolicyAcceptanceInput(s.plan.draft, s.plan.draft.signalPolicies.entries[record.familyIndex].value)
			if !valid {
				return errStaticDeclarationRejected
			}
			if policyValue.lineage == nil || len(policyValue.actions) == 0 {
				panic("cli: accepted static signal policy is incomplete")
			}
			policy := s.candidate.SignalPolicy(command, position)
			if hasProfile {
				s.candidate.SignalPolicyProfile(policy, profile, position)
			}
			counter, exists := counters[policyValue.lineage]
			if !exists {
				counter = s.candidate.SignalCounter(policy, position)
				counters[policyValue.lineage] = counter
			} else {
				s.candidate.SignalPolicyCounter(policy, counter, position)
			}

			definition, err := prepareSignalPolicyDefinition(s.candidate, policyValue, command, s, endpoints, position)
			if err != nil {
				return err
			}
			s.candidate.SignalPolicyDefinition(policy, definition, position)
		case declarationRecordInvalid,
			declarationRecordDestination,
			declarationRecordValueDirective,
			declarationRecordDialectDirective,
			declarationRecordFlag,
			declarationRecordFlagSpelling,
			declarationRecordFlagSpellingDirective,
			declarationRecordArgumentForm,
			declarationRecordArgumentTerm,
			declarationRecordArgumentFormSelection,
			declarationRecordCommand,
			declarationRecordConditionPolicy,
			declarationRecordLifecycleDirective,
			declarationRecordGrammarProfileSwitch,
			declarationRecordGrammarProfileCase,
			declarationRecordRule,
			declarationRecordRuleDirective,
			declarationRecordAdvisory,
			declarationRecordAdvisoryDirective,
			declarationRecordNoticeSuppression,
			declarationRecordShortcut,
			declarationRecordShortcutDirective,
			declarationRecordProvider,
			declarationRecordHelpGroup,
			declarationRecordReplacement,
			declarationRecordAccess:
		}
	}
	return nil
}

func (s *staticAcceptance) signalProfile(record declarationRecord) (grammarProfileRef, bool) {
	if record.profileIndex < 0 {
		return grammarProfileRef{}, false
	}
	return s.mustProfile(record.profileIndex), true
}

func (c *declarationCandidate) validateSignalReferences(index referenceValidationIndex, rejections []rejection) []rejection {
	commands := index.commands
	flags := index.flags
	commandEntries := index.commandEntries
	profiles := index.profiles
	endpoints := index.endpoints
	counters := index.counters
	for _, record := range c.input.SignalEndpoints {
		if _, ok := commands[record.command]; !ok {
			rejection := semanticRejection(record.meta.position)
			rejections = append(rejections, rejection)
		}
	}
	for _, record := range c.input.SignalPolicies {
		rejection := semanticRejection(record.meta.position)
		if _, ok := commands[record.command]; !ok {
			rejections = append(rejections, rejection)
			continue
		}
		if record.meta.profile.present() {
			profile, ok := profiles[record.meta.profile]
			if !ok {
				rejections = append(rejections, rejection)
			} else if profile.command != record.command {
				rejections = append(rejections, rejection)
			}
		}
		definition, defined := record.Definition()
		if !defined {
			continue
		}
		counter, hasCounter := record.Counter()
		if !hasCounter {
			rejections = append(rejections, rejection)
		} else if _, ok := counters[counter]; !ok {
			rejections = append(rejections, rejection)
		}
		if activation, ok := definition.Activation(); ok {
			for _, dependency := range activation.Dependencies() {
				if !index.destinationInScope(record.command, dependency) {
					rejections = append(rejections, rejection)
				}
			}
		}
		for _, action := range definition.actions {
			if valueID, ok := action.SignalValue(); ok {
				if !index.destinationInScope(record.command, valueID) {
					rejections = append(rejections, rejection)
				}
			}
			if valueID, ok := action.DelayValue(); ok {
				if !index.destinationInScope(record.command, valueID) {
					rejections = append(rejections, rejection)
				}
			}
			if endpointID, ok := action.Endpoint(); ok {
				endpoint, exists := endpoints[endpointID]
				if !exists {
					rejections = append(rejections, rejection)
					continue
				}
				if endpoint.command != record.command {
					rejections = append(rejections, rejection)
					continue
				}
				if _, bound := endpoint.Binding(); !bound {
					endpointRejection := semanticRejection(endpoint.meta.position)
					rejections = append(rejections, endpointRejection)
				}
			}
		}
	}
	for _, scope := range c.input.SignalPolicyScopes {
		rejection := semanticRejection(scope.position)
		if _, ok := commands[scope.command]; !ok {
			rejections = append(rejections, rejection)
			continue
		}
		if scope.profile.present() {
			profile, ok := profiles[scope.profile]
			if !ok {
				rejections = append(rejections, rejection)
				continue
			}
			if profile.command != scope.command {
				rejections = append(rejections, rejection)
			}
		}
	}
	for _, group := range c.input.HelpGroups {
		rejection := semanticRejection(group.position)
		if !group.Valid() {
			rejections = append(rejections, rejection)
			continue
		}
		if _, ok := commands[group.command]; !ok {
			rejections = append(rejections, rejection)
		}
		if group.profile.present() {
			profile, ok := profiles[group.profile]
			if !ok {
				rejections = append(rejections, rejection)
			} else if profile.command != group.command {
				rejections = append(rejections, rejection)
			}
		}
		switch group.Family() {
		case helpGroupFamilyCommand:
			for _, entry := range group.commandEntries() {
				switch entry.kind {
				case HelpCommandGroupEntryCommandEntry:
					id := entry.CommandEntry()
					record, ok := commandEntries[id]
					if !ok {
						rejections = append(rejections, rejection)
					} else if record.parent != group.command {
						rejections = append(rejections, rejection)
					}
				case HelpCommandGroupEntryCommandProvider:
					id := entry.Provider()
					var found bool
					for _, provider := range c.input.Providers {
						if provider.meta.id == id && provider.parent == group.command {
							found = true
							break
						}
					}
					if !found {
						rejections = append(rejections, rejection)
					}
				default:
					rejections = append(rejections, rejection)
				}
			}
		case helpGroupFamilyFlag:
			for _, flag := range group.flags() {
				record, ok := flags[flag]
				if !ok {
					rejections = append(rejections, rejection)
				} else if record.command != group.command {
					rejections = append(rejections, rejection)
				}
			}
		case helpGroupFamilyUnknown:
		}
	}
	return rejections
}

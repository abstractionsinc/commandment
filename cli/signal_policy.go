package cli

import (
	"context"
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
func (matches signalMatches[C]) Interrupt() signalSelector[C] {
	return stageSignalSelector(matches, signalSelectorKindInterrupt, nil)
}

// Terminate starts a selector for the source's terminate semantic signal class.
func (matches signalMatches[C]) Terminate() signalSelector[C] {
	return stageSignalSelector(matches, signalSelectorKindTerminate, nil)
}

// Shutdown starts a selector for the source's shutdown semantic signal class.
func (matches signalMatches[C]) Shutdown() signalSelector[C] {
	return stageSignalSelector(matches, signalSelectorKindShutdown, nil)
}

// On starts a selector for the exact supplied signals.
func (matches signalMatches[C]) On(selected ...Signal) signalSelector[C] {
	return stageSignalSelector(matches, signalSelectorKindListed, selected)
}

// Asynchronous starts a selector for the source's asynchronous semantic signal class.
func (matches signalMatches[C]) Asynchronous() signalSelector[C] {
	return stageSignalSelector(matches, signalSelectorKindAsynchronous, nil)
}

// When restricts this selector to events whose declared Condition is satisfied.
func (selector signalSelector[C]) When(condition Condition) signalSelector[C] {
	return signalSelectorWhen(selector, condition)
}

// Unless restricts this selector to events whose declared Condition is not satisfied.
func (selector signalSelector[C]) Unless(condition Condition) signalSelector[C] {
	return signalSelectorUnless(selector, condition)
}

// Except excludes the supplied exact signals from this selector.
func (selector signalSelector[C]) Except(excluded ...Signal) signalSelector[C] {
	return signalSelectorExcept(selector, excluded)
}

// Origin restricts matching to the supplied source-origin classes.
func (selector signalSelector[C]) Origin(allowed ...SignalOrigin) signalSelector[C] {
	return signalSelectorOrigins(selector, allowed)
}

// ExceptOrigin excludes the supplied source-origin classes.
func (selector signalSelector[C]) ExceptOrigin(excluded ...SignalOrigin) signalSelector[C] {
	return signalSelectorExcludedOrigins(selector, excluded)
}

// ExceptSender excludes events whose sender is target; phase legality still depends on whether
// application-owned target behavior is available.
func (selector signalSelector[C]) ExceptSender(target SignalTarget[C]) signalSelector[C] {
	return signalSelectorSender(selector, target)
}

// During restricts matching to the supplied semantic signal phases.
func (selector signalSelector[C]) During(phases ...SignalPhase) signalSelector[C] {
	return signalSelectorPhases(selector, phases)
}

// At fixes the occurrence selector to exactly count for this policy lineage.
func (selector signalSelector[C]) At(count int) signalPolicyMatch[C] {
	return signalOccurrence(selector, count, count)
}

// AtMost fixes the occurrence selector to occurrences up to count.
func (selector signalSelector[C]) AtMost(count int) signalPolicyMatch[C] {
	return signalOccurrence(selector, 1, count)
}

// AtLeast fixes the occurrence selector to occurrences from count onward.
func (selector signalSelector[C]) AtLeast(count int) signalPolicyMatch[C] {
	return signalOccurrence(selector, count, 0)
}

// Between fixes the occurrence selector to the inclusive occurrence range.
func (selector signalSelector[C]) Between(minimum, maximum int) signalPolicyMatch[C] {
	return signalOccurrence(selector, minimum, maximum)
}

// Each selects per-event aggregation for fixed signal routing windows.
func (selector signalSelector[C]) Each() signalAggregationMatch[C] {
	return signalAggregation(selector, SignalAggregationEach)
}

// Coalesce selects coalesced-window aggregation, preserving the full occurrence range while using
// the first notification as the representative.
func (selector signalSelector[C]) Coalesce() signalAggregationMatch[C] {
	return signalAggregation(selector, SignalAggregationCoalesced)
}

// Latest selects latest-window aggregation, preserving the full occurrence range while using the
// last notification as the representative.
func (selector signalSelector[C]) Latest() signalAggregationMatch[C] {
	return signalAggregation(selector, SignalAggregationLatest)
}

// Deferred marks this policy for dynamic action-dispatch deferral; source acceptance, counting, and
// nondeferred policies continue normally.
func (selector signalSelector[C]) Deferred() signalPolicyMatch[C] {
	return signalPolicyDeferred[C](selector)
}

// ContinueMatching allows later matching policies for the same event only after this policy's
// immediate action sequence succeeds.
func (selector signalSelector[C]) ContinueMatching() signalPolicyMatch[C] {
	return signalPolicyContinueMatching[C](selector)
}

// ContinueMatching allows later matching policies only after this policy's immediate sequence
// succeeds.
func (match signalPolicyMatch[C]) ContinueMatching() signalPolicyMatch[C] {
	return signalPolicyContinueMatching[C](match)
}

// Hint attaches ordinary localizable source text to the signal policy without changing matching or
// action semantics.
func (selector signalSelector[C]) Hint(hint string) signalPolicyMatch[C] {
	return signalPolicyHint[C](selector, hint)
}

// Each selects per-event aggregation for the already occurrence-qualified match.
func (match signalPolicyMatch[C]) Each() signalAggregationMatch[C] {
	return signalAggregation(match, SignalAggregationEach)
}

// Coalesce selects coalesced-window aggregation for the already occurrence-qualified match.
func (match signalPolicyMatch[C]) Coalesce() signalAggregationMatch[C] {
	return signalAggregation(match, SignalAggregationCoalesced)
}

// Latest selects latest-window aggregation for the already occurrence-qualified match.
func (match signalPolicyMatch[C]) Latest() signalAggregationMatch[C] {
	return signalAggregation(match, SignalAggregationLatest)
}

// Deferred marks the occurrence-qualified policy for dynamic action-dispatch deferral.
func (match signalPolicyMatch[C]) Deferred() signalPolicyMatch[C] {
	return signalPolicyDeferred[C](match)
}

// Hint attaches ordinary localizable source text without altering the qualified match.
func (match signalPolicyMatch[C]) Hint(hint string) signalPolicyMatch[C] {
	return signalPolicyHint[C](match, hint)
}

// Deferred marks this aggregated policy for dynamic action-dispatch deferral.
func (match signalAggregationMatch[C]) Deferred() signalAggregationMatch[C] {
	return signalAggregationDeferred[C](match)
}

// ContinueMatching allows later matching policies only after this policy's immediate sequence
// succeeds.
func (match signalAggregationMatch[C]) ContinueMatching() signalAggregationMatch[C] {
	return signalAggregationContinueMatching[C](match)
}

// Hint attaches ordinary localizable source text without changing aggregation or selection.
func (match signalAggregationMatch[C]) Hint(hint string) signalAggregationMatch[C] {
	return signalAggregationHint[C](match, hint)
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

type signalCounterLineage struct{}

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
	impl := cloneSignalMatch(signalMatchImpl[C](selector))
	if impl == nil {
		return signalSelector[C]{}
	}
	condition := clause.condition
	if condition.state == nil || !condition.state.valid || condition.state.owner != impl.owner {
		impl.valid = false
	} else {
		impl.conditions = append(impl.conditions, clause)
	}
	result := signalSelector[C]{
		state: impl,
	}
	return result
}

func signalSelectorExcept[C any](selector signalSelector[C], excluded []Signal) signalSelector[C] {
	impl := cloneSignalMatch(signalMatchImpl[C](selector))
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
	impl := cloneSignalMatch(signalMatchImpl[C](selector))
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
	impl := cloneSignalMatch(signalMatchImpl[C](selector))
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
	impl := cloneSignalMatch(signalMatchImpl[C](selector))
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
	impl := cloneSignalMatch(signalMatchImpl[C](selector))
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
	impl := cloneSignalMatch(signalMatchImpl[C](selector))
	if impl == nil {
		return signalPolicyMatch[C]{}
	}
	if minimum < 1 || maximum < 0 || maximum != 0 && maximum < minimum {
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
	impl := cloneSignalMatch(signalMatchImpl(match))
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
	impl := cloneSignalMatch(signalMatchImpl(match))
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
	impl := cloneSignalMatch(signalMatchImpl(match))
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
	impl := cloneSignalMatch(signalMatchImpl(match))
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
	result := signalPolicyMatch[C]{
		state: signalDeferredMatch(match),
	}
	return result
}

func signalPolicyContinueMatching[C any](match SignalMatch[C]) signalPolicyMatch[C] {
	result := signalPolicyMatch[C]{
		state: signalContinueMatchingMatch(match),
	}
	return result
}

func signalPolicyHint[C any](match SignalMatch[C], hint string) signalPolicyMatch[C] {
	result := signalPolicyMatch[C]{
		state: signalHintMatch(match, hint),
	}
	return result
}

func signalAggregationDeferred[C any](match SignalMatch[C]) signalAggregationMatch[C] {
	result := signalAggregationMatch[C]{
		state: signalDeferredMatch(match),
	}
	return result
}

func signalAggregationContinueMatching[C any](match SignalMatch[C]) signalAggregationMatch[C] {
	result := signalAggregationMatch[C]{
		state: signalContinueMatchingMatch(match),
	}
	return result
}

func signalAggregationHint[C any](match SignalMatch[C], hint string) signalAggregationMatch[C] {
	result := signalAggregationMatch[C]{
		state: signalHintMatch(match, hint),
	}
	return result
}

func stageSignalClear[C any](signals *Signals[C]) {
	if signals == nil || signals.session == nil {
		panicBuilderMisuse()
	}

	signals.session.use(func(draft *declarationDraft, command commandRef) {
		record := signalClearDraft{
			position: draft.nextPosition(),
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

	m := cloneSignalMatch(signalMatchImpl(match))
	p := signalActionPlanStateOf(plan)
	signals.session.use(func(draft *declarationDraft, command commandRef) {
		valid := m != nil && p != nil && m.valid && p.valid && !p.pendingDelay &&
			m.owner == draft.identity && p.owner == draft.identity && len(p.actions) > 0
		record := signalPolicyDraft{
			position: draft.nextPosition(),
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
	seen := map[Signal]struct{}{}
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
	seen := map[SignalOrigin]struct{}{}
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
	seen := map[SignalPhase]struct{}{}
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
	record := signalPolicyRecord{
		meta:    acceptRecordMeta(id, position),
		command: command,
	}
	return record
}

func (record signalPolicyRecord) Definition() (signalPolicyDefinition, bool) {
	return record.definition, record.definition.Valid()
}

func (record signalPolicyRecord) Counter() (SignalCounterID, bool) {
	return record.counter, record.counter.present()
}

type signalCounterRecord struct {
	meta   recordMeta[SignalCounterID]
	policy SignalPolicyID
}

func acceptSignalCounterRecord(id SignalCounterID, policy SignalPolicyID, position declarationPosition) signalCounterRecord {
	if !policy.present() {
		panic("semantic: invalid signal-policy identity")
	}
	record := signalCounterRecord{
		meta:   acceptRecordMeta(id, position),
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

func (kind signalSelectorKind) Valid() bool {
	return kind >= signalSelectorKindInterrupt && kind <= signalSelectorKindShutdown
}

// Only an explicit listed selector carries included signal identities. Other
// accepted selector modes are class interpretations, not empty list carriers.
type signalSelectorPayload interface{ isSignalSelectorPayload() }

type (
	listedSignalSelector struct{ signals []Signal }
	classSignalSelector  struct{ kind signalSelectorKind }
)

func (listedSignalSelector) isSignalSelectorPayload() {}
func (classSignalSelector) isSignalSelectorPayload()  {}

type signalSelectorDefinition struct {
	payload              signalSelectorPayload
	excludedSignals      []Signal
	origins              []SignalOrigin
	excludedOrigins      []SignalOrigin
	excludedSender       string
	excludedSenderTarget signalTargetDefinition
	phases               []SignalPhase
}

type signalSelectorInput struct {
	Kind            signalSelectorKind
	Signals         []Signal
	ExcludedSignals []Signal
	Origins         []SignalOrigin
	ExcludedOrigins []SignalOrigin
	ExcludedSender  string
	Phases          []SignalPhase
}

func acceptSignalSelectorDefinition(input signalSelectorInput) signalSelectorDefinition {
	definition := signalSelectorDefinition{
		excludedSignals: append([]Signal(nil), input.ExcludedSignals...),
		origins:         append([]SignalOrigin(nil), input.Origins...),
		excludedOrigins: append([]SignalOrigin(nil), input.ExcludedOrigins...),
		excludedSender:  input.ExcludedSender,
		phases:          append([]SignalPhase(nil), input.Phases...),
	}

	if input.Kind == signalSelectorKindListed {
		definition.payload = listedSignalSelector{
			signals: append([]Signal(nil), input.Signals...),
		}
	} else if len(input.Signals) == 0 {
		definition.payload = classSignalSelector{
			kind: input.Kind,
		}
	}
	return definition
}

func (selector signalSelectorDefinition) WithExcludedSenderTarget(target signalTargetDefinition) signalSelectorDefinition {
	if selector.excludedSender == "" || target.Name() != selector.excludedSender || target.MatchesSender() == nil {
		selector.payload = nil
		return selector
	}
	selector.excludedSenderTarget = target
	return selector
}

func (selector signalSelectorDefinition) Valid() bool {
	if !selector.Kind().Valid() || len(selector.phases) == 0 {
		return false
	}
	if listed, ok := selector.payload.(listedSignalSelector); ok && len(listed.signals) == 0 {
		return false
	}
	if !validSignalSet(selector.Signals()) || !validSignalSet(selector.excludedSignals) {
		return false
	}
	seenOrigins := make(map[SignalOrigin]struct{}, len(selector.origins)+len(selector.excludedOrigins))
	for _, values := range [][]SignalOrigin{selector.origins, selector.excludedOrigins} {
		local := make(map[SignalOrigin]struct{}, len(values))
		for _, origin := range values {
			if origin < SignalOriginTerminal || origin > SignalOriginRuntime {
				return false
			}
			if _, duplicate := local[origin]; duplicate {
				return false
			}
			local[origin] = struct{}{}
			seenOrigins[origin] = struct{}{}
		}
	}
	seenPhases := make(map[SignalPhase]struct{}, len(selector.phases))
	for _, phase := range selector.phases {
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

func (selector signalSelectorDefinition) Kind() signalSelectorKind {
	switch payload := selector.payload.(type) {
	case listedSignalSelector:
		return signalSelectorKindListed
	case classSignalSelector:
		return payload.kind
	default:
		return signalSelectorKindUnknown
	}
}

// Signals returns the selector's explicitly included semantic signal identities.
func (selector signalSelectorDefinition) Signals() []Signal {
	listed, ok := selector.payload.(listedSignalSelector)
	if !ok {
		return nil
	}
	return append([]Signal(nil), listed.signals...)
}

// ExcludedSignals returns the selector's explicitly excluded semantic signal identities.
func (selector signalSelectorDefinition) ExcludedSignals() []Signal {
	return append([]Signal(nil), selector.excludedSignals...)
}

func (selector signalSelectorDefinition) Origins() []SignalOrigin {
	return append([]SignalOrigin(nil), selector.origins...)
}

func (selector signalSelectorDefinition) ExcludedOrigins() []SignalOrigin {
	return append([]SignalOrigin(nil), selector.excludedOrigins...)
}

func (selector signalSelectorDefinition) ExcludedSender() string { return selector.excludedSender }

func (selector signalSelectorDefinition) ExcludedSenderTarget() (signalTargetDefinition, bool) {
	return selector.excludedSenderTarget, selector.excludedSenderTarget.MatchesSender() != nil
}

func (selector signalSelectorDefinition) Phases() []SignalPhase {
	return append([]SignalPhase(nil), selector.phases...)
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
	if minimum < 1 || maximum < 0 || maximum != 0 && maximum < minimum {
		panic("semantic: invalid signal occurrence range")
	}
	occurrence := signalOccurrenceRange{
		minimum: minimum,
		maximum: maximum,
	}
	return occurrence
}

func (r signalOccurrenceRange) Valid() bool {
	return r.minimum >= 1 && r.maximum >= 0 && (r.maximum == 0 || r.maximum >= r.minimum)
}

func (r signalOccurrenceRange) Minimum() int { return r.minimum }

func (r signalOccurrenceRange) Maximum() int { return r.maximum }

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

func (t signalTargetDefinition) Name() string { return t.name }

func (t signalTargetDefinition) Deliver() signalTargetDeliverCallback { return t.deliver }

func (t signalTargetDefinition) MatchesSender() signalTargetMatchesSenderCallback {
	return t.matchesSender
}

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

func (kind signalActionKind) Valid() bool {
	return kind >= signalActionKindIgnore && kind <= signalActionKindEmit
}

// Accepted signal actions retain the resolved, mutually exclusive payload
// through policy publication, schema projection and execution. Scheduling is
// orthogonal to the selected action and may express an explicit delay source.
type signalActionPayload interface{ isSignalActionPayload() }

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
	signalSendOperand        interface{ isSignalSendOperand() }
	literalSignalOperand     struct{ signal Signal }
	destinationSignalOperand struct{ value ValueID }
)

func (literalSignalOperand) isSignalSendOperand()     {}
func (destinationSignalOperand) isSignalSendOperand() {}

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
	signalDelayPayload     interface{ isSignalDelayPayload() }
	immediateSignalDelay   struct{}
	fixedSignalDelay       struct{ duration time.Duration }
	destinationSignalDelay struct{ destination ValueID }
)

func (immediateSignalDelay) isSignalDelayPayload()   {}
func (fixedSignalDelay) isSignalDelayPayload()       {}
func (destinationSignalDelay) isSignalDelayPayload() {}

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

func (signalIgnoreAction) isSignalActionPayload()      {}
func (signalCancelAction) isSignalActionPayload()      {}
func (signalReraiseAction) isSignalActionPayload()     {}
func (signalHandleAction) isSignalActionPayload()      {}
func (signalForwardDefinition) isSignalActionPayload() {}
func (signalSendDefinition) isSignalActionPayload()    {}
func (signalAbortPayload) isSignalActionPayload()      {}
func (signalEmitDefinition) isSignalActionPayload()    {}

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
		return value.target.Name()
	case signalSendDefinition:
		return value.target.Name()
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

func (a signalActionDefinition) Sensitive() bool { return a.sensitive }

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

type semanticSignalPolicyMatch struct {
	Selector         signalSelectorDefinition
	Occurrence       signalOccurrenceRange
	Aggregation      SignalAggregation
	Deferred         bool
	ContinueMatching bool
	Hint             string
}

type signalPolicyActivation struct {
	Condition condition
	Present   bool
}

type signalPolicyRequirements struct {
	Source SignalSourceCapabilities
	Host   SignalHostCapabilities
}

type signalPolicyCandidate struct {
	Match        semanticSignalPolicyMatch
	Actions      []signalActionDefinition
	Activation   signalPolicyActivation
	Requirements signalPolicyRequirements
}

func acceptSignalPolicyDefinition(candidate signalPolicyCandidate) signalPolicyDefinition {
	definition := signalPolicyDefinition{
		selector:         candidate.Match.Selector,
		occurrence:       candidate.Match.Occurrence,
		aggregation:      candidate.Match.Aggregation,
		deferred:         candidate.Match.Deferred,
		continueMatching: candidate.Match.ContinueMatching,
		hint:             candidate.Match.Hint,
		actions:          append([]signalActionDefinition(nil), candidate.Actions...),
		activation:       candidate.Activation.Condition,
		hasActivation:    candidate.Activation.Present,
		requiredSource:   candidate.Requirements.Source,
		requiredHost:     candidate.Requirements.Host,
	}

	return definition
}

func (d signalPolicyDefinition) Valid() bool {
	if !d.selector.Valid() || !d.occurrence.Valid() || !d.aggregation.valid() || len(d.actions) == 0 ||
		d.requiredSource&^signalSourceCapabilityMask != 0 || d.requiredHost&^signalHostCapabilityMask != 0 {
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

func (d signalPolicyDefinition) Selector() signalSelectorDefinition { return d.selector }

func (d signalPolicyDefinition) Occurrence() signalOccurrenceRange { return d.occurrence }

func (d signalPolicyDefinition) Aggregation() SignalAggregation { return d.aggregation }

func (d signalPolicyDefinition) Deferred() bool { return d.deferred }

func (d signalPolicyDefinition) ContinueMatching() bool { return d.continueMatching }

func (d signalPolicyDefinition) Hint() string { return d.hint }

func (d signalPolicyDefinition) Actions() []signalActionDefinition {
	return append([]signalActionDefinition(nil), d.actions...)
}

func (d signalPolicyDefinition) Activation() (condition, bool) { return d.activation, d.hasActivation }

func (d signalPolicyDefinition) RequiredSourceCapabilities() SignalSourceCapabilities {
	return d.requiredSource
}

func (d signalPolicyDefinition) RequiredHostCapabilities() SignalHostCapabilities {
	return d.requiredHost
}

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

func (s signalPolicyScope) Command() CommandID { return s.command }

func (s signalPolicyScope) Profile() GrammarProfileID { return s.profile }

func (s signalPolicyScope) ClearInherited() bool { return s.clearInherited }

func (s signalPolicyScope) Position() declarationPosition { return s.position }

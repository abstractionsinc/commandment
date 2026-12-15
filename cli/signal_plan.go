package cli

import (
	"context"
	"slices"
	"time"
)

// Stateless action variants are immutable by use. Plan assembly receives a copy
// before assigning delay or source-specific state to an action.
var (
	//nolint:gochecknoglobals // Immutable-by-use action value.
	cancelSignalAction = authoringSignalAction{
		kind:  signalActionKindCancel,
		valid: true,
	}
	//nolint:gochecknoglobals // Immutable-by-use action value.
	reraiseSignalAction = authoringSignalAction{
		kind:  signalActionKindReraise,
		valid: true,
	}
)

// SignalActionPlan is an immutable declared action sequence for a matching signal policy. Its zero value
// is not a valid committed plan, and immediate actions execute in deterministic declaration order.
type SignalActionPlan[C any] interface {
	signalActionPlan(config *C)
}

type signalCompletePlan[C any] struct {
	state *signalActionPlanState
}

func (signalCompletePlan[C]) signalActionPlan(*C) {}

type signalSequence[C any] struct {
	state *signalActionPlanState
}

func (signalSequence[C]) signalActionPlan(*C) {}

type signalEscalation[C any] struct {
	state *signalActionPlanState
}

type signalActions[C any] struct {
	config  *C
	session *declarationSession
	profile grammarProfileCaseRef
}

// Ignore completes a plan that consumes the match without application action.
func (a signalActions[C]) Ignore() SignalActionPlan[C] {
	action := authoringSignalAction{
		kind:  signalActionKindIgnore,
		valid: true,
	}
	return a.complete(action)
}

// Cancel appends primary-command cancellation and returns a continuation because later actions in
// the same successful sequence are still permitted.
func (a signalActions[C]) Cancel() signalSequence[C] {
	action := cancelSignalAction
	return a.sequence(action)
}

// Handle appends the application signal handler; signal callbacks are serialized per invocation but
// may overlap command execution, so application code owns synchronization of shared mutable
// configuration.
func (a signalActions[C]) Handle(handler SignalHandler[C]) signalSequence[C] {
	action := eraseSignalHandler(handler)
	return a.sequence(action)
}

// Forward appends forwarding of the matched signal event to target.
func (a signalActions[C]) Forward(target SignalTarget[C]) signalSequence[C] {
	action := signalTargetAction(signalActionKindForward, target, Signal{}, nil)
	return a.sequence(action)
}

// Send appends delivery of the specified signal to target.
func (a signalActions[C]) Send(target SignalTarget[C], signal Signal) signalSequence[C] {
	action := signalTargetAction(signalActionKindSend, target, signal, nil)
	return a.sequence(action)
}

// SendFrom appends delivery to target using the signal read from source when the action executes.
func (a signalActions[C]) SendFrom(target SignalTarget[C], source Destination[C, Signal]) signalSequence[C] {
	var owner *draftIdentity
	if a.session != nil {
		a.session.use(func(draft *declarationDraft, _ commandRef) {
			owner = draft.identity
		})
	}
	destination := signalDestination(owner, source.handle)
	action := signalTargetAction(signalActionKindSend, target, Signal{}, destination)
	return a.sequence(action)
}

// Emit appends delivery of the structured SignalEvent to endpoint.
func (a signalActions[C]) Emit(endpoint SignalEndpointDeclaration[C]) signalSequence[C] {
	var owner *draftIdentity
	if a.session != nil {
		a.session.use(func(draft *declarationDraft, _ commandRef) {
			owner = draft.identity
		})
	}
	ref := signalEndpoint(owner, endpoint.endpoint)
	valid := ref.valid()
	action := authoringSignalAction{
		kind:     signalActionKindEmit,
		endpoint: ref,
		valid:    valid,
	}
	return a.sequence(action)
}

// Abort completes the plan with the terminal abort action and exit code.
func (a signalActions[C]) Abort(code int) SignalActionPlan[C] {
	action := signalAbortAction(code)
	return a.complete(action)
}

// Reraise completes the plan with the terminal host reraise action.
func (a signalActions[C]) Reraise() SignalActionPlan[C] {
	action := reraiseSignalAction
	return a.complete(action)
}

// ThenCancel appends primary-command cancellation without ending the immediate action sequence.
func (s signalSequence[C]) ThenCancel() signalSequence[C] {
	return s.append(cancelSignalAction)
}

// ThenHandle appends an application signal handler after the preceding immediate actions.
func (s signalSequence[C]) ThenHandle(handler SignalHandler[C]) signalSequence[C] {
	action := eraseSignalHandler(handler)
	return s.append(action)
}

// ThenForward appends forwarding after the preceding immediate actions.
func (s signalSequence[C]) ThenForward(target SignalTarget[C]) signalSequence[C] {
	action := signalForwardAction(target)
	return s.append(action)
}

// ThenSend appends delivery of signal to target after the preceding immediate actions.
func (s signalSequence[C]) ThenSend(target SignalTarget[C], signal Signal) signalSequence[C] {
	action := signalSendAction(target, signal)
	return s.append(action)
}

// ThenSendFrom appends target delivery using the signal read from source after the preceding
// immediate actions.
func (s signalSequence[C]) ThenSendFrom(target SignalTarget[C], source Destination[C, Signal]) signalSequence[C] {
	action := signalSendFromAction(s.state, target, source)
	return s.append(action)
}

// ThenEmit appends structured event delivery to endpoint after the preceding immediate actions.
func (s signalSequence[C]) ThenEmit(endpoint SignalEndpointDeclaration[C]) signalSequence[C] {
	action := signalEmitAction(s.state, endpoint)
	return s.append(action)
}

// ThenAbort completes the plan with a terminal abort action after all preceding immediate actions
// succeed.
func (s signalSequence[C]) ThenAbort(code int) SignalActionPlan[C] {
	action := signalAbortAction(code)
	return s.terminal(action)
}

// ThenReraise completes the plan with terminal host reraise after all preceding immediate actions
// succeed.
func (s signalSequence[C]) ThenReraise() SignalActionPlan[C] {
	return s.terminal(reraiseSignalAction)
}

// After schedules a delayed escalation only after all preceding immediate actions succeed; the
// returned escalation must be completed with one terminal action.
func (s signalSequence[C]) After(duration time.Duration) signalEscalation[C] {
	return s.after(duration, nil)
}

// AfterFrom schedules delayed escalation using the duration stored in delay after all preceding
// immediate actions succeed.
func (s signalSequence[C]) AfterFrom(delay Destination[C, time.Duration]) signalEscalation[C] {
	destination := s.state.destination(delay.handle)
	return s.after(0, destination)
}

// Cancel completes the delayed escalation with primary-command cancellation.
func (e signalEscalation[C]) Cancel() SignalActionPlan[C] {
	return e.complete(cancelSignalAction)
}

// Handle completes the delayed escalation with an application signal handler.
func (e signalEscalation[C]) Handle(handler SignalHandler[C]) SignalActionPlan[C] {
	action := eraseSignalHandler(handler)
	return e.complete(action)
}

// Forward completes the delayed escalation by forwarding to target.
func (e signalEscalation[C]) Forward(target SignalTarget[C]) SignalActionPlan[C] {
	action := signalForwardAction(target)
	return e.complete(action)
}

// Send completes the delayed escalation by delivering signal to target.
func (e signalEscalation[C]) Send(target SignalTarget[C], signal Signal) SignalActionPlan[C] {
	action := signalSendAction(target, signal)
	return e.complete(action)
}

// SendFrom completes the delayed escalation by reading the signal from source and delivering it to
// target.
func (e signalEscalation[C]) SendFrom(target SignalTarget[C], source Destination[C, Signal]) SignalActionPlan[C] {
	action := signalSendFromAction(e.state, target, source)
	return e.complete(action)
}

// Abort completes the delayed escalation with terminal abort and exit code.
func (e signalEscalation[C]) Abort(code int) SignalActionPlan[C] {
	action := signalAbortAction(code)
	return e.complete(action)
}

// Reraise completes the delayed escalation with terminal host reraise.
func (e signalEscalation[C]) Reraise() SignalActionPlan[C] {
	return e.complete(reraiseSignalAction)
}

func (a signalActions[C]) sequence(action authoringSignalAction) signalSequence[C] {
	state := a.plan(action)
	sequence := signalSequence[C]{
		state: state,
	}
	return sequence
}

func (a signalActions[C]) complete(action authoringSignalAction) SignalActionPlan[C] {
	state := a.plan(action)
	plan := signalCompletePlan[C]{
		state: state,
	}
	return plan
}

func (a signalActions[C]) plan(action authoringSignalAction) *signalActionPlanState {
	plan := &signalActionPlanState{
		config:  a.config,
		actions: []authoringSignalAction{action},
		valid:   action.valid,
	}
	if a.session != nil {
		a.session.use(func(draft *declarationDraft, _ commandRef) {
			plan.owner = draft.identity
		})
	}
	plan.valid = plan.valid && plan.owner != nil
	return plan
}

func (s *signalActionPlanState) clone() *signalActionPlanState {
	if s == nil {
		return nil
	}
	cloned := *s
	cloned.actions = append([]authoringSignalAction(nil), s.actions...)
	return &cloned
}

func (s *signalActionPlanState) append(action authoringSignalAction) *signalActionPlanState {
	plan := s.clone()
	if plan == nil {
		return nil
	}
	if plan.pendingDelay {
		action.delayed = true
		action.delay = plan.delay
		action.delayValue = plan.delayValue
		plan.pendingDelay = false
		plan.delay = 0
		plan.delayValue = nil
	}
	plan.actions = append(plan.actions, action)
	plan.valid = plan.valid && action.valid
	return plan
}

func (s *signalActionPlanState) escalate(duration time.Duration, destination *destinationHandle) *signalActionPlanState {
	plan := s.clone()
	if plan == nil {
		return nil
	}
	if plan.pendingDelay {
		plan.valid = false
		return plan
	}
	if destination == nil && duration <= 0 {
		plan.valid = false
		return plan
	}
	if destination != nil && !stagedDestinationOwnedBy(destination, plan.owner) {
		plan.valid = false
		return plan
	}
	plan.pendingDelay = true
	plan.delay = duration
	plan.delayValue = destination
	return plan
}

func (s signalSequence[C]) append(action authoringSignalAction) signalSequence[C] {
	state := s.state.append(action)
	result := signalSequence[C]{
		state: state,
	}
	return result
}

func (s signalSequence[C]) terminal(action authoringSignalAction) SignalActionPlan[C] {
	state := s.state.append(action)
	plan := signalCompletePlan[C]{
		state: state,
	}
	return plan
}

func (s signalSequence[C]) after(duration time.Duration, destination *destinationHandle) signalEscalation[C] {
	state := s.state.escalate(duration, destination)
	escalation := signalEscalation[C]{
		state: state,
	}
	return escalation
}

func (e signalEscalation[C]) complete(action authoringSignalAction) SignalActionPlan[C] {
	state := e.state.append(action)
	plan := signalCompletePlan[C]{
		state: state,
	}
	return plan
}

func eraseSignalHandler[C any](handler SignalHandler[C]) authoringSignalAction {
	valid := handler.Name != "" && !containsForbiddenDeclarationText(handler.Name) && handler.Handle != nil
	var callback signalHandlerCallback
	if handler.Handle != nil {
		typed := handler.Handle
		callback = func(ctx context.Context, rawConfig, rawEvent any) error {
			config, ok := rawConfig.(*C)
			event, eventOK := rawEvent.(SignalEvent)
			if !ok || config == nil || !eventOK {
				panic("cli: invalid signal callback input")
			}
			return typed(ctx, config, event)
		}
	}
	action := authoringSignalAction{
		kind:    signalActionKindHandle,
		name:    handler.Name,
		handler: callback,
		valid:   valid,
	}

	return action
}

func eraseSignalTarget[C any](target SignalTarget[C]) authoringSignalTarget {
	validName := target.Name != "" && !containsForbiddenDeclarationText(target.Name)
	result := authoringSignalTarget{
		name:      target.Name,
		validName: validName,
	}
	if target.Deliver != nil {
		typed := target.Deliver
		result.deliver = func(ctx context.Context, rawConfig, rawDelivery any) error {
			config, ok := rawConfig.(*C)
			delivery, deliveryOK := rawDelivery.(SignalDelivery)
			if !ok || config == nil || !deliveryOK {
				panic("cli: invalid signal delivery callback input")
			}
			return typed(ctx, config, delivery)
		}
	}
	if target.MatchesSender != nil {
		typed := target.MatchesSender
		result.matchesSender = func(ctx context.Context, rawConfig any, sender SignalSender) (bool, error) {
			config, ok := rawConfig.(*C)
			if !ok || config == nil {
				panic("cli: invalid signal sender callback configuration")
			}
			senderCopy := SignalSender{
				ProcessID: sender.ProcessID,
				UserID:    sender.UserID,
				Code:      sender.Code,
			}
			return typed(ctx, config, senderCopy)
		}
	}
	return result
}

func signalTargetAction[C any](kind signalActionKind, target SignalTarget[C], signal Signal, destination *destinationHandle) authoringSignalAction {
	erased := eraseSignalTarget(target)
	valid := erased.validName && erased.deliver != nil
	if kind == signalActionKindSend && valid {
		signalValid := signal.valid()
		hasDestination := destination != nil
		exactlyOneSource := signalValid != hasDestination
		valid = exactlyOneSource
	}
	action := authoringSignalAction{
		kind:        kind,
		name:        erased.name,
		target:      erased,
		signal:      signal,
		signalValue: destination,
		valid:       valid,
	}

	return action
}

func signalActionPlanStateOf[C any](plan SignalActionPlan[C]) *signalActionPlanState {
	switch plan := plan.(type) {
	case signalCompletePlan[C]:
		return plan.state.clone()
	case signalSequence[C]:
		return plan.state.clone()
	default:
		return nil
	}
}

func signalDestination(owner *draftIdentity, destination *destinationHandle) *destinationHandle {
	if owner == nil || destination == nil {
		return nil
	}
	identity, ok := destination.currentIdentity().(stagedDestinationIdentity)
	if !ok || !identity.ref.ownedBy(owner) {
		return nil
	}
	return destination
}

func (s *signalActionPlanState) destination(destination *destinationHandle) *destinationHandle {
	if s == nil {
		return nil
	}
	return signalDestination(s.owner, destination)
}

func signalEndpoint(owner *draftIdentity, endpoint signalEndpointDraftRef) signalEndpointDraftRef {
	if owner == nil || !endpoint.ownedBy(owner) {
		return signalEndpointDraftRef{}
	}
	return endpoint
}

func signalEndpointOverlapsDestination(draft *declarationDraft, binding configurationBinding) bool {
	if draft == nil || !binding.Valid() {
		return false
	}
	for _, entry := range draft.destinations.entries {
		if binding.overlaps(entry.value.binding) {
			return true
		}
	}
	return false
}

func signalAbortAction(code int) authoringSignalAction {
	action := authoringSignalAction{
		kind:     signalActionKindAbort,
		exitCode: code,
		valid:    true,
	}

	return action
}

func signalForwardAction[C any](target SignalTarget[C]) authoringSignalAction {
	return signalTargetAction(signalActionKindForward, target, Signal{}, nil)
}

func signalSendAction[C any](target SignalTarget[C], signal Signal) authoringSignalAction {
	return signalTargetAction(signalActionKindSend, target, signal, nil)
}

func signalSendFromAction[C any](state *signalActionPlanState, target SignalTarget[C], source Destination[C, Signal]) authoringSignalAction {
	destination := state.destination(source.handle)
	return signalTargetAction(signalActionKindSend, target, Signal{}, destination)
}

func signalEmitAction[C any](state *signalActionPlanState, endpoint SignalEndpointDeclaration[C]) authoringSignalAction {
	var owner *draftIdentity
	if state != nil {
		owner = state.owner
	}
	endpointRef := signalEndpoint(owner, endpoint.endpoint)
	valid := endpointRef.valid()
	action := authoringSignalAction{
		kind:     signalActionKindEmit,
		endpoint: endpointRef,
		valid:    valid,
	}

	return action
}

// signalPlan is the pure operation-effective signal state shared by Inspection
// and Run. Building it evaluates only already-finalized semantic inputs and
// never acquires a SignalSource or creates live runtime resources.
type signalPlan struct {
	policies        []signalPlanPolicy
	requiredSignals []Signal
	requiredSource  SignalSourceCapabilities
	requiredHost    SignalHostCapabilities
}

type signalPlanPolicy struct {
	record     signalPolicyRecord
	definition signalPolicyDefinition
	activation conditionOutcome
	active     bool
}

// resolvedSignalPlan is the source-description-dependent frozen signal plan.
// Selector classes are interpreted exactly once here. Inspection projects this
// state and Run consumes it verbatim; live execution never reinterprets a
// selector class.
type resolvedSignalPlan struct {
	base            signalPlan
	policies        []resolvedSignalPlanPolicy
	resolvedSignals []Signal
	watchByPhase    map[SignalPhase][]Signal
	endpoints       []SignalEndpointID
	compatibility   signalPlanCompatibility
}

type resolvedSignalPlanPolicy struct {
	signalPlanPolicy

	resolvedSignals []Signal
}

type signalPlanCompatibility struct {
	missingSignals            []Signal
	missingSourceCapabilities SignalSourceCapabilities
	availableHostCapabilities SignalHostCapabilities
	missingHostCapabilities   SignalHostCapabilities
}

func (c signalPlanCompatibility) compatible() bool {
	return len(c.missingSignals) == 0 &&
		c.missingSourceCapabilities == 0 &&
		c.missingHostCapabilities == 0
}

func buildSignalPlan(model *model, selection commandSelection, selectedProfiles map[CommandID]GrammarProfileID, values valueAnalysis) (signalPlan, bool) {
	effective := effectiveSignalPolicies(model, selection, selectedProfiles)
	plan := signalPlan{
		policies: make([]signalPlanPolicy, 0, len(effective)),
	}
	seenSignals := make(map[Signal]struct{})
	for _, record := range effective {
		definition, ok := record.Definition()
		if !ok {
			return signalPlan{}, false
		}
		item := signalPlanPolicy{
			record:     record,
			definition: definition,
			activation: conditionOutcomeSatisfied,
			active:     true,
		}
		if activation, present := definition.Activation(); present {
			item.activation = evaluateCondition(activation, values)
			switch item.activation {
			case conditionOutcomeSatisfied:
				item.active = true
			case conditionOutcomeUnsatisfied:
				item.active = false
			case conditionOutcomeBlocked:
				plan.policies = append(plan.policies, item)
				return plan, false
			default:
				return signalPlan{}, false
			}
		}
		plan.policies = append(plan.policies, item)
		if !item.active {
			continue
		}

		plan.requiredSource |= definition.requiredSource
		plan.requiredHost |= definition.requiredHost
		// Listed membership is already concrete without a source description and
		// is retained for useful missing-source diagnostics. Class selectors are
		// frozen later against the source description.
		for _, signal := range definition.selector.effectiveListedSignals() {
			if _, duplicate := seenSignals[signal]; duplicate {
				continue
			}
			seenSignals[signal] = struct{}{}
			plan.requiredSignals = append(plan.requiredSignals, signal)
		}
	}
	return plan, true
}

func (d signalDescription) validateCompiledPolicies(model program) error {
	if !model.Valid() {
		return errInvalidSignalSourceDeclaration
	}
	for _, record := range model.SignalPolicies() {
		definition, ok := record.Definition()
		if !ok {
			return errInvalidSignalSourceDeclaration
		}
		if definition.requiredSource&SignalSourceCapabilityReraise == 0 {
			continue
		}
		if err := d.validateReraise(definition.selector); err != nil {
			return err
		}
	}
	return nil
}

func (d signalDescription) validateProviderPolicies(declarations batchDeclarations) (int, error) {
	for index, record := range declarations.order {
		if record.kind != declarationRecordSignalPolicy {
			continue
		}
		if record.familyIndex < 0 || record.familyIndex >= len(declarations.signalPolicies) {
			return index, errInvalidSignalSourceDeclaration
		}
		policyValue := batchSignalPolicyAcceptanceInput(&declarations, declarations.signalPolicies[record.familyIndex])
		var reraise bool
		for _, action := range policyValue.actions {
			if _, ok := action.action.(signalReraiseAction); ok {
				reraise = true
				break
			}
		}
		if !reraise {
			continue
		}
		selector, ok := policyValue.match.selector()
		if !ok {
			return index, errInvalidSignalSourceDeclaration
		}
		if err := d.validateReraise(selector); err != nil {
			return index, err
		}
	}
	return -1, nil
}

func (d signalDescription) validateReraise(selector signalSelectorDefinition) error {
	resolved := d.resolveSelector(selector)
	requirement, err := acceptSignalRequirement(resolved, SignalSourceCapabilityReraise, 0)
	if err != nil {
		return errInvalidSignalSourceDeclaration
	}
	compatibility, err := d.compatibility(requirement, 0)
	if err != nil {
		return errInvalidSignalSourceDeclaration
	}
	if len(compatibility.missingSignals) != 0 {
		return errInvalidSignalSourceDeclaration
	}
	if compatibility.missingSourceCapabilities != 0 {
		return errInvalidSignalSourceDeclaration
	}
	return nil
}

func (d signalDescription) resolvePlan(plan signalPlan, availableHost SignalHostCapabilities) (resolvedSignalPlan, error) {
	resolved := resolvedSignalPlan{
		base:         plan,
		policies:     make([]resolvedSignalPlanPolicy, 0, len(plan.policies)),
		watchByPhase: make(map[SignalPhase][]Signal),
		compatibility: signalPlanCompatibility{
			availableHostCapabilities: availableHost,
		},
	}
	seenAll := make(map[Signal]struct{})
	seenMissing := make(map[Signal]struct{})
	seenEndpoint := make(map[SignalEndpointID]struct{})
	seenByPhase := make(map[SignalPhase]map[Signal]struct{})

	for _, policy := range plan.policies {
		item := resolvedSignalPlanPolicy{
			signalPlanPolicy: policy,
		}
		if !policy.active {
			resolved.policies = append(resolved.policies, item)
			continue
		}

		selector := policy.definition.selector
		item.resolvedSignals = d.resolveSelector(selector)
		requirement, err := acceptSignalRequirement(item.resolvedSignals, policy.definition.requiredSource, policy.definition.requiredHost)
		if err != nil {
			return resolvedSignalPlan{}, err
		}
		compatibility, err := d.compatibility(requirement, availableHost)
		if err != nil {
			return resolvedSignalPlan{}, err
		}
		for _, signal := range compatibility.missingSignals {
			if _, duplicate := seenMissing[signal]; duplicate {
				continue
			}
			seenMissing[signal] = struct{}{}
			resolved.compatibility.missingSignals = append(resolved.compatibility.missingSignals, signal)
		}
		resolved.compatibility.missingSourceCapabilities |= compatibility.missingSourceCapabilities
		resolved.compatibility.missingHostCapabilities |= compatibility.missingHostCapabilities

		for _, signal := range compatibility.resolvedSignals {
			if _, duplicate := seenAll[signal]; !duplicate {
				seenAll[signal] = struct{}{}
				resolved.resolvedSignals = append(resolved.resolvedSignals, signal)
			}
			for _, phase := range selector.phases {
				if seenByPhase[phase] == nil {
					seenByPhase[phase] = make(map[Signal]struct{})
				}
				if _, duplicate := seenByPhase[phase][signal]; duplicate {
					continue
				}
				seenByPhase[phase][signal] = struct{}{}
				resolved.watchByPhase[phase] = append(resolved.watchByPhase[phase], signal)
			}
		}
		for _, action := range policy.definition.actions {
			endpoint, present := action.Endpoint()
			if !present {
				continue
			}
			if _, duplicate := seenEndpoint[endpoint]; duplicate {
				continue
			}
			seenEndpoint[endpoint] = struct{}{}
			resolved.endpoints = append(resolved.endpoints, endpoint)
		}
		resolved.policies = append(resolved.policies, item)
	}
	return resolved, nil
}

func (d signalDescription) resolveSelector(selector signalSelectorDefinition) []Signal {
	var candidates []Signal
	switch payload := selector.payload.(type) {
	case listedSignalSelector:
		candidates = payload.signals
	case classSignalSelector:
		for _, signal := range d.order {
			descriptor := d.bySignal[signal]
			var selected bool
			switch payload.kind {
			case signalSelectorKindInterrupt:
				selected = descriptor.classes&SignalClassInterrupt != 0
			case signalSelectorKindTerminate:
				selected = descriptor.classes&SignalClassTerminate != 0
			case signalSelectorKindAsynchronous:
				selected = !descriptor.reserved
			case signalSelectorKindShutdown:
				selected = descriptor.reserved
			case signalSelectorKindUnknown, signalSelectorKindListed:
			}
			if selected {
				candidates = append(candidates, signal)
			}
		}
	}

	return selector.withoutExcludedSignals(candidates)
}

func (p signalPlan) hasActivePolicy() bool {
	for _, policy := range p.policies {
		if policy.active {
			return true
		}
	}
	return false
}

func (p signalPlan) activePolicyIDs() []SignalPolicyID {
	var result []SignalPolicyID
	for _, policy := range p.policies {
		if policy.active {
			result = append(result, policy.record.meta.id)
		}
	}
	return result
}

func (p resolvedSignalPlan) activePolicyIDs(phase SignalPhase) []SignalPolicyID {
	var result []SignalPolicyID
	for _, policy := range p.policies {
		if !policy.active {
			continue
		}
		if !slices.Contains(policy.definition.selector.phases, phase) {
			continue
		}
		result = append(result, policy.record.meta.id)
	}
	return result
}

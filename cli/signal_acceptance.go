package cli

import (
	"errors"
	"slices"
	"time"
)

type signalEndpointAcceptanceInput struct {
	key     any
	binding configurationBinding
	adapt   signalEndpointAdapter
}

type signalMatchAcceptanceInput struct {
	signalMatchData

	lineage any
}

// Each accepted action carries only the operands meaningful for its kind.
// Scheduling is shared by the actions permitted to execute after a delay.
type signalActionAcceptanceInput struct {
	action     signalAcceptedAction
	delayed    bool
	delay      time.Duration
	delayValue destinationIdentity
}

type signalAcceptedAction interface{ isAcceptedSignalAction() }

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

func (signalIgnoreAction) isAcceptedSignalAction()      {}
func (signalCancelAction) isAcceptedSignalAction()      {}
func (signalReraiseAction) isAcceptedSignalAction()     {}
func (signalHandleAction) isAcceptedSignalAction()      {}
func (signalForwardAcceptance) isAcceptedSignalAction() {}
func (signalSendAcceptance) isAcceptedSignalAction()    {}
func (signalAbortPayload) isAcceptedSignalAction()      {}
func (signalEmitAcceptance) isAcceptedSignalAction()    {}

type signalPlanAcceptanceInput struct {
	actions []signalActionAcceptanceInput
}

type signalPolicyAcceptanceInput struct {
	match *signalMatchAcceptanceInput
	plan  *signalPlanAcceptanceInput
}

func staticSignalPolicyAcceptanceInput(source *declarationDraft, value signalPolicyDraft) (signalPolicyAcceptanceInput, bool) {
	if source == nil || !validSignalPolicyDraft(source, value) {
		return signalPolicyAcceptanceInput{}, false
	}
	match := value.match
	acceptedMatch := &signalMatchAcceptanceInput{
		lineage:         match.lineage,
		signalMatchData: match.signalMatchData,
	}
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
	input := &signalPlanAcceptanceInput{
		actions: actions,
	}
	policyInput := signalPolicyAcceptanceInput{
		match: acceptedMatch,
		plan:  input,
	}
	return policyInput, true
}

func batchSignalPolicyAcceptanceInput(declarations *batchDeclarations, value batchSignalPolicy) signalPolicyAcceptanceInput {
	if declarations == nil || value.match == nil || value.plan == nil {
		panic("cli: validated provider signal policy is incomplete")
	}
	match := value.match
	acceptedMatch := &signalMatchAcceptanceInput{
		lineage:         match.lineage,
		signalMatchData: match.signalMatchData,
	}
	actions := make([]signalActionAcceptanceInput, len(value.plan.actions))
	for index, action := range value.plan.actions {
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
	input := &signalPlanAcceptanceInput{
		actions: actions,
	}
	policyInput := signalPolicyAcceptanceInput{
		match: acceptedMatch,
		plan:  input,
	}
	return policyInput
}

var errInvalidSignalPolicyDeclaration = errors.New("cli: invalid signal policy declaration")

func prepareSignalPolicyDefinition(draft *declarationCandidate, policyValue signalPolicyAcceptanceInput, command acceptanceCommandRef, resolver destinationAcceptanceResolver, endpoints map[any]signalEndpointRef, position declarationPosition) (signalPolicyDefinition, error) {
	match := policyValue.match
	plan := policyValue.plan
	phases, ok := prepareSignalPhases(match.phases)
	if !ok {
		return signalPolicyDefinition{}, errInvalidSignalPolicyDeclaration
	}
	origins, ok := prepareSignalOrigins(match.origins)
	if !ok {
		return signalPolicyDefinition{}, errInvalidSignalPolicyDeclaration
	}
	excludedOrigins, ok := prepareSignalOrigins(match.excludedOrigins)
	if !ok {
		return signalPolicyDefinition{}, errInvalidSignalPolicyDeclaration
	}
	input := signalSelectorInput{
		Kind:            match.kind,
		Signals:         semanticSignalIDs(match.signals),
		ExcludedSignals: semanticSignalIDs(match.excludedSignals),
		Origins:         origins,
		ExcludedOrigins: excludedOrigins,
		ExcludedSender:  match.excludedSender.name,
		Phases:          phases,
	}
	selector := acceptSignalSelectorDefinition(input)
	if match.hasSender {
		selector = selector.WithExcludedSenderTarget(acceptSignalTargetDefinition(match.excludedSender.name, nil, match.excludedSender.matchesSender))
	}
	if !selector.Valid() {
		return signalPolicyDefinition{}, errInvalidSignalPolicyDeclaration
	}

	activation, hasActivation, ok := prepareSignalActivation(match.conditions, resolver)
	if !ok {
		return signalPolicyDefinition{}, errInvalidSignalPolicyDeclaration
	}

	requiredSource := SignalSourceCapabilities(0)
	if len(origins) != 0 || len(excludedOrigins) != 0 {
		requiredSource |= SignalSourceCapabilityOrigin
	}
	if match.hasSender {
		requiredSource |= SignalSourceCapabilitySender
	}
	requiredHost := SignalHostCapabilities(0)
	actions := make([]signalActionDefinition, 0, len(plan.actions))
	for _, action := range plan.actions {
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

	candidate := signalPolicyCandidate{
		Match: semanticSignalPolicyMatch{
			Selector:         selector,
			Occurrence:       acceptSignalOccurrenceRange(match.minimum, match.maximum),
			Aggregation:      match.aggregation,
			Deferred:         match.deferred,
			ContinueMatching: match.continueMatch,
			Hint:             match.hint,
		},
		Actions: actions,
		Activation: signalPolicyActivation{
			Condition: activation,
			Present:   hasActivation,
		},
		Requirements: signalPolicyRequirements{
			Source: requiredSource,
			Host:   requiredHost,
		},
	}
	definition := acceptSignalPolicyDefinition(candidate)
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
			acceptedCondition = acceptNegatedCondition(negatedConditionInput{
				Children: []condition{acceptedCondition},
			})
		}
		children = append(children, acceptedCondition)
	}
	if len(children) == 1 {
		return children[0], true, true
	}
	input := conditionGroupInput{
		Kind:     conditionKindAll,
		Children: children,
	}
	return acceptConditionGroup(input), true, true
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
	definition := signalActionDefinition{
		delay: acceptSignalDelay(action.delayed, action.delay, delayValue),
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
		definition.payload = signalForwardDefinition{
			target: acceptSignalTargetDefinition(accepted.target.name, accepted.target.deliver, accepted.target.matchesSender),
		}
	case signalSendAcceptance:
		definition.payload = signalSendDefinition{
			target:  acceptSignalTargetDefinition(accepted.target.name, accepted.target.deliver, accepted.target.matchesSender),
			operand: acceptSignalSendOperand(accepted.signal, signalValue),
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
			endpoint: ref.ID(),
		}
	default:
		return signalActionDefinition{}, 0, errInvalidSignalPolicyDeclaration
	}
	if !definition.Valid() {
		return signalActionDefinition{}, 0, errInvalidSignalPolicyDeclaration
	}
	return definition, host, nil
}

func prepareSignalOrigins(values []SignalOrigin) ([]SignalOrigin, bool) {
	for _, origin := range values {
		// Unknown is an admissible event origin but is not an explicit policy selector.
		if origin < SignalOriginTerminal || origin > SignalOriginRuntime {
			return nil, false
		}
	}
	return slices.Clone(values), true
}

func prepareSignalPhases(values []SignalPhase) ([]SignalPhase, bool) {
	if len(values) == 0 {
		return []SignalPhase{SignalPhaseExecution}, true
	}
	for _, phase := range values {
		if !phase.valid() {
			return nil, false
		}
	}
	return slices.Clone(values), true
}

func semanticSignalIDs(values []Signal) []Signal {
	return slices.Clone(values)
}

func stageStaticSignals(draft *declarationCandidate, input declarationPlan, source *declarationDraft, state *staticAcceptanceState) error {
	if draft == nil {
		panic("cli: nil static signal acceptance candidate")
	}
	counters := make(map[any]signalCounterRef)
	endpoints := make(map[any]signalEndpointRef)

	for index := range len(input.records) {
		record := input.records[index]
		position := input.positionFor(index)
		command := acceptanceCommandRef{}
		if record.kind == declarationRecordSignalClear || record.kind == declarationRecordSignalPolicy {
			command = state.mustCommand(record.commandIndex)
		}
		profile, hasProfile := staticSignalProfile(record, state)
		switch record.kind {
		case declarationRecordSignalClear:
			draft.SignalPolicyScope(command, profile, true, position)
		case declarationRecordSignalPolicy:
			policyValue, valid := staticSignalPolicyAcceptanceInput(source, source.signalPolicies.entries[record.familyIndex].value)
			if !valid {
				return errStaticDeclarationRejected
			}
			if policyValue.match == nil || policyValue.plan == nil || policyValue.match.lineage == nil || len(policyValue.plan.actions) == 0 {
				panic("cli: accepted static signal policy is incomplete")
			}
			policy := draft.SignalPolicy(command, position)
			if hasProfile {
				draft.SignalPolicyProfile(policy, profile, position)
			}
			counter, exists := counters[policyValue.match.lineage]
			if !exists {
				counter = draft.SignalCounter(policy, position)
				counters[policyValue.match.lineage] = counter
			} else {
				draft.SignalPolicyCounter(policy, counter, position)
			}

			definition, err := prepareSignalPolicyDefinition(draft, policyValue, command, state, endpoints, position)
			if err != nil {
				return err
			}
			draft.SignalPolicyDefinition(policy, definition, position)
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

func staticSignalProfile(record declarationPlanRecord, state *staticAcceptanceState) (grammarProfileRef, bool) {
	if record.profileIndex < 0 {
		return grammarProfileRef{}, false
	}
	return state.mustProfile(record.profileIndex), true
}

func (draft *declarationCandidate) validateSignalReferences(index referenceValidationIndex, rejections []rejection) []rejection {
	commands := index.commands
	destinations := index.destinations
	flags := index.flags
	commandEntries := index.commandEntries
	profiles := index.profiles
	endpoints := index.endpoints
	counters := index.counters
	for _, record := range draft.input.SignalEndpoints {
		if _, ok := commands[record.command]; !ok {
			rejections = append(rejections, semanticRejection(record.meta.position))
		}
	}
	for _, record := range draft.input.SignalPolicies {
		if _, ok := commands[record.command]; !ok {
			rejections = append(rejections, semanticRejection(record.meta.position))
			continue
		}
		if record.meta.profile.present() {
			profile, ok := profiles[record.meta.profile]
			if !ok || profile.command != record.command {
				rejections = append(rejections, semanticRejection(record.meta.position))
			}
		}
		definition, defined := record.Definition()
		if !defined {
			continue
		}
		counter, hasCounter := record.Counter()
		if !hasCounter {
			rejections = append(rejections, semanticRejection(record.meta.position))
		} else if _, ok := counters[counter]; !ok {
			rejections = append(rejections, semanticRejection(record.meta.position))
		}
		if activation, ok := definition.Activation(); ok {
			for _, dependency := range activation.Dependencies() {
				destination, exists := destinations[dependency]
				if !exists || !commandSameOrAncestor(commands, destination.command, record.command) {
					rejections = append(rejections, semanticRejection(record.meta.position))
				}
			}
		}
		for _, action := range definition.Actions() {
			if ValueID, ok := action.SignalValue(); ok {
				destination, exists := destinations[ValueID]
				if !exists || !commandSameOrAncestor(commands, destination.command, record.command) {
					rejections = append(rejections, semanticRejection(record.meta.position))
				}
			}
			if ValueID, ok := action.DelayValue(); ok {
				destination, exists := destinations[ValueID]
				if !exists || !commandSameOrAncestor(commands, destination.command, record.command) {
					rejections = append(rejections, semanticRejection(record.meta.position))
				}
			}
			if endpointID, ok := action.Endpoint(); ok {
				endpoint, exists := endpoints[endpointID]
				if !exists || endpoint.command != record.command {
					rejections = append(rejections, semanticRejection(record.meta.position))
				} else if _, bound := endpoint.Binding(); !bound {
					rejections = append(rejections, semanticRejection(endpoint.meta.position))
				}
			}
		}
	}
	for _, scope := range draft.input.SignalPolicyScopes {
		if _, ok := commands[scope.Command()]; !ok {
			rejections = append(rejections, semanticRejection(scope.Position()))
			continue
		}
		if scope.Profile().present() {
			profile, ok := profiles[scope.Profile()]
			if !ok || profile.command != scope.Command() {
				rejections = append(rejections, semanticRejection(scope.Position()))
			}
		}
	}
	for _, group := range draft.input.HelpGroups {
		if !group.Valid() {
			rejections = append(rejections, semanticRejection(group.position))
			continue
		}
		if _, ok := commands[group.command]; !ok {
			rejections = append(rejections, semanticRejection(group.position))
		}
		if group.profile.present() {
			profile, ok := profiles[group.profile]
			if !ok || profile.command != group.command {
				rejections = append(rejections, semanticRejection(group.position))
			}
		}
		switch group.Family() {
		case helpGroupFamilyCommand:
			for _, entry := range group.CommandEntries() {
				switch entry.Kind() {
				case HelpCommandGroupEntryCommandEntry:
					record, ok := commandEntries[entry.CommandEntry()]
					if !ok || record.parent != group.command {
						rejections = append(rejections, semanticRejection(group.position))
					}
				case HelpCommandGroupEntryCommandProvider:
					found := false
					for _, provider := range draft.input.Providers {
						if provider.meta.id == entry.Provider() && provider.parent == group.command {
							found = true
							break
						}
					}
					if !found {
						rejections = append(rejections, semanticRejection(group.position))
					}
				default:
					rejections = append(rejections, semanticRejection(group.position))
				}
			}
		case helpGroupFamilyFlag:
			for _, flag := range group.Flags() {
				record, ok := flags[flag]
				if !ok || record.command != group.command {
					rejections = append(rejections, semanticRejection(group.position))
				}
			}
		case helpGroupFamilyUnknown:
		}
	}
	return rejections
}

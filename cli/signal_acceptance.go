package cli

import (
	"errors"
	"time"
)

type signalEndpointAcceptanceInput struct {
	key     any
	binding configurationBinding
	adapt   signalEndpointAdapter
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

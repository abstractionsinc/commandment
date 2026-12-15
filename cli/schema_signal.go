package cli

func projectSignalAction(action signalActionDefinition, destinationSensitive func(ValueID) (bool, error)) (SignalAction, error) {
	actionKind := action.Kind()
	kind, ok := projectSignalActionKind(actionKind)
	if !ok {
		return SignalAction{}, errInvalidModelTopology
	}
	name := action.Name()
	signal := action.Signal()
	delayed := action.Delayed()
	delay := action.Delay()
	exitCode := action.ExitCode()
	result := SignalAction{
		Kind:      kind,
		Name:      name,
		Signal:    signal,
		Delayed:   delayed,
		Delay:     delay,
		ExitCode:  exitCode,
		Sensitive: action.sensitive,
	}
	if endpoint, present := action.Endpoint(); present {
		result.EndpointID = endpoint
	}
	if destination, present := action.SignalValue(); present {
		result.SignalValueID = destination
		sensitive, err := destinationSensitive(destination)
		if err != nil {
			return SignalAction{}, err
		}
		result.SignalRedacted = sensitive
		result.Sensitive = result.Sensitive || sensitive
	}
	if destination, present := action.DelayValue(); present {
		result.DelayValueID = destination
		sensitive, err := destinationSensitive(destination)
		if err != nil {
			return SignalAction{}, err
		}
		result.DelayRedacted = sensitive
		result.Sensitive = result.Sensitive || sensitive
	}
	return result, nil
}

func projectSignalSelector(selector signalSelectorDefinition) (SignalSelector, error) {
	selectorKind := selector.Kind()
	kind, ok := projectSignalSelectorKind(selectorKind)
	if !ok {
		return SignalSelector{}, errInvalidModelTopology
	}
	var signals []Signal
	if listed, ok := selector.payload.(listedSignalSelector); ok {
		signals = append([]Signal(nil), listed.signals...)
	}
	excludedSignals := append([]Signal(nil), selector.excludedSignals...)
	origins := append([]SignalOrigin(nil), selector.origins...)
	excludedOrigins := append([]SignalOrigin(nil), selector.excludedOrigins...)
	phases := append([]SignalPhase(nil), selector.phases...)
	result := SignalSelector{
		Kind:            kind,
		Signals:         signals,
		ExcludedSignals: excludedSignals,
		Origins:         origins,
		ExcludedOrigins: excludedOrigins,
		ExcludedSender:  selector.excludedSender,
		Phases:          phases,
	}
	return result, nil
}

func projectSignalSelectorKind(kind signalSelectorKind) (SignalSelectorKind, bool) {
	switch kind {
	case signalSelectorKindInterrupt:
		return SignalSelectorInterrupt, true
	case signalSelectorKindTerminate:
		return SignalSelectorTerminate, true
	case signalSelectorKindListed:
		return SignalSelectorListed, true
	case signalSelectorKindAsynchronous:
		return SignalSelectorAsynchronous, true
	case signalSelectorKindShutdown:
		return SignalSelectorShutdown, true
	default:
		return SignalSelectorUnknown, false
	}
}

func projectSignalActionKind(kind signalActionKind) (SignalActionKind, bool) {
	switch kind {
	case signalActionKindIgnore:
		return SignalActionIgnore, true
	case signalActionKindCancel:
		return SignalActionCancel, true
	case signalActionKindHandle:
		return SignalActionHandle, true
	case signalActionKindForward:
		return SignalActionForward, true
	case signalActionKindSend:
		return SignalActionSend, true
	case signalActionKindAbort:
		return SignalActionAbort, true
	case signalActionKindReraise:
		return SignalActionReraise, true
	case signalActionKindEmit:
		return SignalActionEmit, true
	default:
		return SignalActionUnknown, false
	}
}

func (p *projectionSource) projectSignalPolicy(record signalPolicyRecord, origin DeclarationOrigin) (SignalPolicySchema, error) {
	definition, present := record.Definition()
	if !present {
		return SignalPolicySchema{}, errInvalidModelTopology
	}
	selector, err := projectSignalSelector(definition.selector)
	if err != nil {
		return SignalPolicySchema{}, err
	}
	occurrence := SignalOccurrenceRange{
		Minimum: definition.occurrence.minimum,
		Maximum: definition.occurrence.maximum,
	}
	reachability := p.analysis.SignalPolicy(record.meta.id)
	result := SignalPolicySchema{
		ID:                         record.meta.id,
		Command:                    record.command,
		Origin:                     origin,
		Profile:                    record.meta.profile,
		Selector:                   selector,
		Occurrence:                 occurrence,
		Aggregation:                definition.aggregation,
		Deferred:                   definition.deferred,
		ContinueMatching:           definition.continueMatching,
		Hint:                       definition.hint,
		RequiredSourceCapabilities: definition.requiredSource,
		RequiredHostCapabilities:   definition.requiredHost,
		Reachability:               reachability,
	}
	if counter, present := record.Counter(); present {
		result.CounterID = counter
	}
	for _, action := range definition.actions {
		projected, err := projectSignalAction(action, p.destinationSensitive)
		if err != nil {
			return SignalPolicySchema{}, err
		}
		result.Actions = append(result.Actions, projected)
		result.Sensitive = result.Sensitive || projected.Sensitive
	}
	if activation, present := definition.Activation(); present {
		projected, err := p.projectConditionExpression(activation)
		if err != nil {
			return SignalPolicySchema{}, err
		}
		result.Activation = &projected
		result.Sensitive = result.Sensitive || projected.Sensitive
	}
	return result, nil
}

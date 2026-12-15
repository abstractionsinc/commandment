package cli

// StaticReachability is compiler-owned classification for one legal semantic
// effect. It is deliberately internal: public artifacts project the conclusion
// without exposing a proof/finding object or solver API.

type conditionReachabilityKey struct {
	target   conditionTarget
	effect   ConditionEffect
	position declarationPosition
}

type suppressionReachabilityKey struct {
	command  CommandID
	position declarationPosition
}

// staticAnalysis is a read-only compiler projection of sound reachability
// conclusions for already-accepted canonical records. Its maps are private and
// keyed by existing semantic identity/relationship coordinates; analysis never
// manufactures proof or finding identity.
type staticAnalysis struct {
	profiles     map[GrammarProfileID]Reachability
	defaults     map[CommandDefaultID]Reachability
	forms        map[ArgumentFormID]Reachability
	rules        map[RuleID]Reachability
	advisories   map[advisoryID]Reachability
	signals      map[SignalPolicyID]Reachability
	conditions   map[conditionReachabilityKey]Reachability
	suppressions map[suppressionReachabilityKey]Reachability
}

func (a staticAnalysis) GrammarProfile(id GrammarProfileID) Reachability {
	return lookupReachability(a.profiles, id)
}

func (a staticAnalysis) Default(id CommandDefaultID) Reachability {
	return lookupReachability(a.defaults, id)
}

func (a staticAnalysis) ArgumentForm(id ArgumentFormID) Reachability {
	return lookupReachability(a.forms, id)
}

func (a staticAnalysis) Rule(id RuleID) Reachability {
	return lookupReachability(a.rules, id)
}

func (a staticAnalysis) Advisory(id advisoryID) Reachability {
	return lookupReachability(a.advisories, id)
}

func (a staticAnalysis) SignalPolicy(id SignalPolicyID) Reachability {
	return lookupReachability(a.signals, id)
}

func (a staticAnalysis) Condition(target conditionTarget, effect ConditionEffect, position declarationPosition) Reachability {
	if a.conditions == nil {
		return ReachabilityUnknown
	}
	key := conditionReachabilityKey{
		target:   target,
		effect:   effect,
		position: position,
	}
	return a.conditions[key]
}

func (a staticAnalysis) NoticeSuppression(command CommandID, position declarationPosition) Reachability {
	if a.suppressions == nil {
		return ReachabilityUnknown
	}
	key := suppressionReachabilityKey{
		command:  command,
		position: position,
	}
	return a.suppressions[key]
}

func lookupReachability[I comparable](values map[I]Reachability, id I) Reachability {
	if values == nil {
		return ReachabilityUnknown
	}
	return values[id]
}

func emptyStaticAnalysis() staticAnalysis {
	result := staticAnalysis{
		profiles:     make(map[GrammarProfileID]Reachability),
		defaults:     make(map[CommandDefaultID]Reachability),
		forms:        make(map[ArgumentFormID]Reachability),
		rules:        make(map[RuleID]Reachability),
		advisories:   make(map[advisoryID]Reachability),
		signals:      make(map[SignalPolicyID]Reachability),
		conditions:   make(map[conditionReachabilityKey]Reachability),
		suppressions: make(map[suppressionReachabilityKey]Reachability),
	}
	return result
}

// analyzeRecordReachability reuses the accepted proof vocabulary over an
// immutable accepted model. It executes no application callback. The same
// function therefore applies to the static application model and to an
// operation-local model after an accepted provider batch has committed.
func analyzeRecordReachability(records staticRecords, grammar grammarView) staticAnalysis {
	universe := proofUniverseFromSlices(records.domainEntries, records.valueDomains)
	facts := phaseProofFactsFromRecords(records, grammar)
	profiles := records.grammarProfiles
	conditionPolicies := records.conditionPolicies
	forms := records.argumentForms
	defaults := records.defaults
	rules := records.rules
	advisories := records.advisories
	signals := records.signalPolicies
	suppressions := records.noticeSuppressions
	result := emptyStaticAnalysis()

	profilesByCommand := facts.profilesByCommand
	profileTheorems := make(map[GrammarProfileID]proofCondition)
	for _, profile := range profiles {
		condition, ok := grammarProfileCondition(profile, profilesByCommand[profile.command])
		result.profiles[profile.meta.id] = classifyOwnReachability(condition, ok, universe)
		if ok {
			profileTheorems[profile.meta.id] = condition
		}
	}

	// classify combines the effect's own theorem with its enclosing profile
	// theorem before deciding. A three-valued summary alone would erase the
	// correlation between an effect and its enclosing profile.
	classify := func(own proofCondition, ok bool, profile GrammarProfileID) Reachability {
		local := classifyOwnReachability(own, ok, universe)
		if local == ReachabilityUnreachable || !profile.present() {
			return local
		}
		gate, known := profileTheorems[profile]
		if !known {
			return ReachabilityUnknown
		}
		if result.GrammarProfile(profile) == ReachabilityUnreachable {
			return ReachabilityInherited
		}
		if !ok {
			return ReachabilityUnknown
		}
		combined := all(gate, own)
		return classifyOwnReachability(combined, true, universe)
	}

	availabilityByForm := make(map[ArgumentFormID]conditionPolicyRecord)
	for _, policy := range conditionPolicies {
		own, ok := semanticLowerCondition(policy.condition)
		key := conditionReachabilityKey{
			target:   policy.target,
			effect:   policy.effect,
			position: policy.position,
		}
		result.conditions[key] = classify(own, ok, policy.profile)
		if policy.effect == ConditionEffectAvailability && policy.target.Kind() == conditionTargetArgumentForm {
			availabilityByForm[policy.target.ArgumentForm()] = policy
		}
	}

	for _, form := range forms {
		if policy, ok := availabilityByForm[form.meta.id]; ok {
			condition, lowered := semanticLowerCondition(policy.condition)
			result.forms[form.meta.id] = classify(condition, lowered, form.meta.profile)
			continue
		}
		result.forms[form.meta.id] = classify(trueProofCondition, true, form.meta.profile)
	}

	for _, record := range defaults {
		condition := trueProofCondition
		ok := true
		if declared, conditional := record.Condition(); conditional {
			condition, ok = semanticLowerCondition(declared)
		}
		own := classifyOwnReachability(condition, ok, universe)
		switch own {
		case ReachabilityUnreachable:
			result.defaults[record.meta.id] = own
			continue
		case ReachabilityReachable, ReachabilityUnknown:
		default:
			result.defaults[record.meta.id] = ReachabilityUnknown
			continue
		}
		if record.meta.profile.present() && result.GrammarProfile(record.meta.profile) == ReachabilityUnreachable {
			result.defaults[record.meta.id] = ReachabilityInherited
			continue
		}
		gate := facts.defaultContext(record.parent)
		if classifyOwnReachability(gate, true, universe) == ReachabilityUnreachable {
			result.defaults[record.meta.id] = ReachabilityInherited
			continue
		}
		combined := all(gate, condition)
		if record.meta.profile.present() {
			if profileGate, present := profileTheorems[record.meta.profile]; present {
				combined = all(profileGate, combined)
			}
		}
		result.defaults[record.meta.id] = classifyOwnReachability(combined, ok, universe)
	}

	for _, record := range rules {
		condition := trueProofCondition
		ok := true
		if activation, present := record.definition.Activation(); present {
			condition, ok = proofPolicyCondition(activation)
		}
		result.rules[record.meta.id] = classify(condition, ok, record.meta.profile)
	}

	for _, record := range advisories {
		condition := trueProofCondition
		ok := true
		if activation, present := record.definition.Activation(); present {
			condition, ok = semanticLowerCondition(activation)
		}
		result.advisories[record.meta.id] = classify(condition, ok, record.meta.profile)
	}

	for _, record := range signals {
		definition, valid := record.Definition()
		if !valid {
			result.signals[record.meta.id] = ReachabilityUnknown
			continue
		}
		condition := trueProofCondition
		ok := true
		if activation, present := definition.Activation(); present {
			condition, ok = semanticLowerCondition(activation)
		}
		result.signals[record.meta.id] = classify(condition, ok, record.meta.profile)
	}

	for _, record := range suppressions {
		condition, ok := semanticLowerCondition(record.condition)
		key := suppressionReachabilityKey{
			command:  record.command,
			position: record.position,
		}
		result.suppressions[key] = classify(condition, ok, record.profile)
	}

	return result
}

func classifyOwnReachability(condition proofCondition, lowered bool, universe universe) Reachability {
	if !lowered {
		return ReachabilityUnknown
	}
	switch satisfiable(condition, universe) {
	case proved:
		return ReachabilityReachable
	case disproved:
		return ReachabilityUnreachable
	default:
		return ReachabilityUnknown
	}
}

func proofPolicyCondition(c policyCondition) (proofCondition, bool) {
	if !c.Valid() {
		return proofCondition{}, false
	}
	switch variant := c.value.(type) {
	case policyStructuralCondition:
		return semanticLowerCondition(variant.structural)
	case policySelectedCondition, policyProvenanceCondition:
		// Final command selection and source provenance are invocation state,
		// not static theorem input. They remain explicit unknown leaves.
		return unknownProofCondition, true
	case policyGroupCondition:
		var children []proofCondition
		for _, child := range variant.children {
			value, ok := proofPolicyCondition(child)
			if !ok {
				return proofCondition{}, false
			}
			children = append(children, value)
		}
		if len(children) == 0 {
			return proofCondition{}, false
		}
		if variant.kind == policyConditionAll {
			return all(children[0], children[1:]...), true
		}
		return anyCondition(children[0], children[1:]...), true
	case policyNegatedCondition:
		value, ok := proofPolicyCondition(variant.child)
		if !ok {
			return proofCondition{}, false
		}
		return not(value), true
	default:
		return proofCondition{}, false
	}
}

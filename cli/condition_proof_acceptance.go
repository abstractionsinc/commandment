package cli

// validateProofInvariants consumes the mandatory three-valued proof kernel only
// after ordinary referential/structural validation has established that every
// theorem input is a valid Draft-local semantic relationship. Consequence
// remains invariant-owned: today default overlap is the rejection-capable
// static/provider invariant that consumes proof satisfaction directly.
func (c *declarationCandidate) validateProofInvariants() []rejection {
	input := c.input
	commands := make(map[CommandID]commandRecord, len(input.Commands))
	for _, command := range input.Commands {
		commands[command.meta.id] = command
	}
	facts := phaseProofFactsFromCandidate(c, commands)
	universe := proofUniverseFromSlices(input.DomainEntries, input.ValueDomains)

	defaultsByParent := make(map[CommandID][]defaultRecord)
	for _, record := range input.Defaults {
		defaultsByParent[record.parent] = append(defaultsByParent[record.parent], record)
	}
	var rejections []rejection
	for _, defaults := range defaultsByParent {
		for index, current := range defaults {
			for _, prior := range defaults[:index] {
				if current.meta.profile.present() && prior.meta.profile.present() && current.meta.profile != prior.meta.profile {
					// Profile branches are structurally mutually exclusive.
					continue
				}
				left, leftOK := facts.defaultCondition(prior)
				right, rightOK := facts.defaultCondition(current)
				if !leftOK {
					// Unsupported theorem input is Unknown, never invalidity.
					continue
				}
				if !rightOK {
					continue
				}
				theorem := all(left, right)
				context := facts.defaultContext(current.parent)
				theorem = all(theorem, context)
				if satisfiable(theorem, universe) != proved {
					continue
				}
				rejected := rejection{
					Kind:    rejectionProvedInvariantViolation,
					Order:   uint64(current.meta.position),
					Subject: uint64(current.meta.id),
					Related: uint64(prior.meta.id),
				}
				rejections = append(rejections, rejected)
			}
		}
	}
	return rejections
}

func (f *phaseProofFacts) defaultCondition(record defaultRecord) (proofCondition, bool) {
	theorem := trueProofCondition
	var hasClause bool
	if profileID := record.meta.profile; profileID.present() {
		profile, ok := f.profiles[profileID]
		if !ok {
			return proofCondition{}, false
		}
		condition, ok := grammarProfileCondition(profile, f.profilesByCommand[profile.command])
		if !ok {
			return proofCondition{}, false
		}
		theorem = condition
		hasClause = true
	}
	if condition, conditional := record.Condition(); conditional {
		lowered, ok := semanticLowerCondition(condition)
		if !ok {
			return proofCondition{}, false
		}
		if hasClause {
			theorem = all(theorem, lowered)
		} else {
			theorem = lowered
		}
	}
	return theorem, true
}

func grammarProfileCondition(profile grammarProfileRecord, siblings []grammarProfileRecord) (proofCondition, bool) {
	selector, ok := profile.Selector()
	if !ok {
		return proofCondition{}, false
	}
	if !profile.defaultCase {
		value, ok := profile.Value()
		if !ok {
			return proofCondition{}, false
		}
		evaluate := func(observed any) (bool, bool) {
			return profile.ValuesEqual(observed, value), true
		}
		return typedPredicate(selector, atomEqual, []any{value}, evaluate, nil), true
	}
	values := make([]any, 0, len(siblings))
	for _, sibling := range siblings {
		if sibling.meta.id == profile.meta.id || sibling.defaultCase {
			continue
		}
		value, ok := sibling.Value()
		if !ok {
			return proofCondition{}, false
		}
		values = append(values, value)
	}
	evaluate := func(observed any) (bool, bool) {
		for _, value := range values {
			if profile.ValuesEqual(observed, value) {
				return false, true
			}
		}
		return true, true
	}
	ready := resolved(selector)
	predicate := typedPredicate(selector, atomNotIn, values, evaluate, nil)
	return all(ready, predicate), true
}

// semanticLowerCondition preserves the exact typed predicate operations
// captured at authoring. Opaque or unsupported leaves become explicit unknown
// nodes, so ordinary Boolean structure can still decide a proposition.
func semanticLowerCondition(c condition) (proofCondition, bool) {
	if !c.Valid() {
		return proofCondition{}, false
	}
	return lowerAdmittedCondition(c)
}

func lowerAdmittedCondition(c condition) (proofCondition, bool) {
	switch c.Kind() {
	case conditionKindResolved:
		destination := c.Destination()
		theorem := resolved(destination)
		return theorem, true
	case conditionKindAll, conditionKindAny:
		children := c.Children()
		parts := make([]proofCondition, 0, len(children))
		for _, child := range children {
			value, ok := lowerAdmittedCondition(child)
			if !ok {
				return proofCondition{}, false
			}
			parts = append(parts, value)
		}
		if c.Kind() == conditionKindAll {
			theorem := all(parts[0], parts[1:]...)
			return theorem, true
		}
		theorem := anyCondition(parts[0], parts[1:]...)
		return theorem, true
	case conditionKindNot:
		children := c.Children()
		child, ok := lowerAdmittedCondition(children[0])
		if !ok {
			return proofCondition{}, false
		}
		theorem := not(child)
		return theorem, true
	case conditionKindMatches:
		if !c.canEvaluateAdmitted() {
			return unknownProofCondition, true
		}
		// The compiled Go regexp relation is a frontend-owned string predicate.
		destination := c.Destination()
		pattern := c.Pattern()
		return matches(destination, pattern)
	case conditionKindUnknown:
		return unknownProofCondition, true
	case conditionKindEqual,
		conditionKindNotEqual,
		conditionKindIn,
		conditionKindNotIn,
		conditionKindGreaterThan,
		conditionKindAtLeast,
		conditionKindLessThan,
		conditionKindAtMost:
	}
	semanticKind := c.Kind()
	kind, ok := semanticKind.proofAtom()
	if !ok {
		return unknownProofCondition, true
	}
	if !c.canEvaluateAdmitted() {
		return unknownProofCondition, true
	}
	var authority orderedProofAuthority
	switch value := c.value.(type) {
	case comparisonConditionValue:
		authority = value.ordered
	case membershipConditionValue:
		authority = value.ordered
	}
	destination := c.Destination()
	operands := c.Operands()
	predicate := c.resolvedPredicate()
	adapted := func(observed any) (bool, bool) {
		return predicate(observed), true
	}
	theorem := typedPredicate(destination, kind, operands, adapted, authority)
	return theorem, true
}

func (k semanticConditionKind) proofAtom() (atomKind, bool) {
	switch k {
	case conditionKindEqual:
		return atomEqual, true
	case conditionKindNotEqual:
		return atomNotEqual, true
	case conditionKindIn:
		return atomIn, true
	case conditionKindNotIn:
		return atomNotIn, true
	case conditionKindGreaterThan:
		return atomGreaterThan, true
	case conditionKindAtLeast:
		return atomAtLeast, true
	case conditionKindLessThan:
		return atomLessThan, true
	case conditionKindAtMost:
		return atomAtMost, true
	default:
		return 0, false
	}
}

func proofUniverseFromSlices(domainEntries []domainEntryRecord, valueDomains []valueDomainRecord) universe {
	entries := make(map[ValueDomainEntryID]domainEntryRecord, len(domainEntries))
	for _, entry := range domainEntries {
		entries[entry.meta.id] = entry
	}
	type domainState struct {
		seen  bool
		known bool
		items []any
	}
	byDestination := make(map[ValueID]domainState)
	for _, domain := range valueDomains {
		if _, dynamic := domain.DynamicDefinition(); dynamic {
			continue
		}
		declared := domain.entries()
		values := make([]any, 0, len(declared))
		known := true
		for _, entryID := range declared {
			entry, ok := entries[entryID]
			if !ok {
				known = false
				break
			}
			if entry.Kind() == domainEntryKindAlias {
				entry, ok = entries[entry.Canonical()]
				if !ok {
					known = false
					break
				}
			}
			value, ok := entry.Value()
			if !ok {
				known = false
				break
			}
			values = append(values, value)
		}
		for _, use := range domain.uses {
			if use.kind != ValueDomainUseDestination {
				continue
			}
			state := byDestination[use.destination]
			if state.seen {
				// Multiple direct domains do not become theorem input by guessed
				// intersection semantics.
				state.known = false
				state.items = nil
				byDestination[use.destination] = state
				continue
			}
			state.seen = true
			state.known = known
			if known {
				state.items = append([]any(nil), values...)
			}
			byDestination[use.destination] = state
		}
	}
	facts := make([]destinationUniverse, 0, len(byDestination))
	for destination, state := range byDestination {
		if !state.known {
			continue
		}
		fact := destinationUniverse{
			Destination: destination,
			Resolved:    unknown,
			DomainKnown: true,
			Domain:      state.items,
		}
		facts = append(facts, fact)
	}
	return prepareProofUniverse(facts)
}

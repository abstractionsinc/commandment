package cli

// phaseProofFacts is the explicit, invariant-relative context available to a
// default-relationship theorem. It contains only established declaration facts;
// it never materializes a universal activation predicate or executes a
// producer.
type phaseProofFacts struct {
	commands          map[CommandID]commandRecord
	destinations      []destinationRecord
	providers         []providerRecord
	flags             []flagRecord
	argumentTerms     []argumentTermRecord
	conditionPolicies []conditionPolicyRecord
	profiles          map[GrammarProfileID]grammarProfileRecord
	profilesByCommand map[CommandID][]grammarProfileRecord
	activation        map[CommandID][]GrammarProfileID
}

func phaseProofFactsFromCandidate(candidate *declarationCandidate, commands map[CommandID]commandRecord) phaseProofFacts {
	input := candidate.input
	activation := candidate.commandActivationProfiles(commands)
	facts := phaseProofFacts{
		commands:          commands,
		destinations:      input.Destinations,
		providers:         input.Providers,
		flags:             input.Flags,
		argumentTerms:     input.ArgumentTerms,
		conditionPolicies: input.ConditionPolicies,
		activation:        activation,
	}
	facts.indexProfiles(input.GrammarProfiles)
	return facts
}

func phaseProofFactsFromRecords(records staticRecords, grammar grammarView) phaseProofFacts {
	commands := make(map[CommandID]commandRecord, len(records.commands))
	var entries []commandEntryGrammar
	for _, command := range records.commands {
		commands[command.meta.id] = command
		commandEntries := grammar.CommandEntries(command.meta.id)
		entries = append(entries, commandEntries...)
	}
	activation := commandActivationProfiles(commands, entries, records.commandEntries)
	facts := phaseProofFacts{
		commands:          commands,
		destinations:      records.destinations,
		providers:         records.providers,
		flags:             records.flags,
		argumentTerms:     records.argumentTerms,
		conditionPolicies: records.conditionPolicies,
		activation:        activation,
	}
	facts.indexProfiles(records.grammarProfiles)
	return facts
}

func (f *phaseProofFacts) indexProfiles(profiles []grammarProfileRecord) {
	f.profiles = make(map[GrammarProfileID]grammarProfileRecord, len(profiles))
	f.profilesByCommand = make(map[CommandID][]grammarProfileRecord)
	for _, profile := range profiles {
		f.profiles[profile.meta.id] = profile
		f.profilesByCommand[profile.command] = append(f.profilesByCommand[profile.command], profile)
	}
}

// defaultContext constructs the theorem for one default relationship at
// its parent selection point. Ancestor profile activation is a stable,
// resolution-once fact. An ordinary earlier availability gate is included only
// when every destination it observes is provably unchanged at this frontier.
func (f *phaseProofFacts) defaultContext(parent CommandID) proofCondition {
	theorem := trueProofCondition
	for _, id := range f.activation[parent] {
		profile, ok := f.profiles[id]
		if !ok {
			continue
		}
		gate, ok := grammarProfileCondition(profile, f.profilesByCommand[profile.command])
		if ok {
			theorem = all(theorem, gate)
		}
	}
	active := make(map[GrammarProfileID]struct{}, len(f.activation[parent]))
	for _, id := range f.activation[parent] {
		active[id] = struct{}{}
	}
	for _, policy := range f.conditionPolicies {
		if policy.effect != ConditionEffectAvailability {
			continue
		}
		if policy.target.Kind() != conditionTargetCommand {
			continue
		}
		target := policy.target.Command()
		if !commandSameOrAncestor(f.commands, target, parent) {
			continue
		}
		if policy.profile.present() {
			if _, ok := active[policy.profile]; !ok {
				continue
			}
		}
		if !f.stableGate(policy.condition) {
			continue
		}
		gate, ok := semanticLowerCondition(policy.condition)
		if ok {
			theorem = all(theorem, gate)
		}
	}
	return theorem
}

// stableGate proves that every observed destination is still exactly
// as it was at the earlier parent-selection frontier. The proof is conservative:
// only a scalar destination whose complete declared producer population is a
// non-profile static default, and which has no later flag, positional or
// provider route, is admitted as a timeless antecedent.
func (f *phaseProofFacts) stableGate(condition condition) bool {
	if len(f.providers) != 0 {
		return false
	}
	for _, dependency := range condition.Dependencies() {
		record, ok := phaseDestination(f.destinations, dependency)
		if !ok {
			return false
		}
		definition, ok := record.Definition()
		if !ok {
			return false
		}
		if definition.Kind() != destinationKindScalar {
			return false
		}
		if destinationHasDeferredDomain(definition) {
			return false
		}
		producers := record.producers
		if len(producers) == 0 {
			return false
		}
		for _, producer := range producers {
			if producer.kind != declaredProducerKindDefault || producer.profile.present() {
				return false
			}
		}
		for _, flag := range f.flags {
			if flag.destination == dependency {
				return false
			}
		}
		for _, term := range f.argumentTerms {
			if id, present := term.Destination(); present && id == dependency {
				return false
			}
		}
	}
	return true
}

func phaseDestination(records []destinationRecord, id ValueID) (destinationRecord, bool) {
	for _, record := range records {
		if record.meta.id == id {
			return record, true
		}
	}
	return destinationRecord{}, false
}

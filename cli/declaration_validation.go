package cli

import (
	"cmp"
	"slices"
)

// grammarProfilesOverlap reports whether two declaration profiles can be
// simultaneously active in one grammar branch. An unspecified profile is
// common to every branch.
func grammarProfilesOverlap(left, right GrammarProfileID) bool {
	return !left.present() || !right.present() || left == right
}

// conditionTargetProfile resolves the command/profile branch that owns a
// structural condition target.
func conditionTargetProfile(target conditionTarget, commands map[CommandID]commandRecord, flags map[FlagID]flagRecord, forms map[ArgumentFormID]argumentFormRecord, terms []argumentTermRecord) (CommandID, GrammarProfileID, bool) {
	switch target.Kind() {
	case conditionTargetCommand:
		_, ok := commands[target.Command()]
		return target.Command(), GrammarProfileID(0), ok
	case conditionTargetFlag:
		record, ok := flags[target.Flag()]
		return record.command, record.meta.profile, ok
	case conditionTargetArgumentForm:
		record, ok := forms[target.ArgumentForm()]
		return record.command, record.meta.profile, ok
	case conditionTargetArgumentTerm:
		for _, term := range terms {
			if term.meta.id != target.ArgumentTerm() {
				continue
			}
			form, ok := forms[term.form]
			return form.command, form.meta.profile, ok
		}
	case conditionTargetUnknown:
	}
	return CommandID(0), GrammarProfileID(0), false
}

// commandSameOrAncestor reports whether candidate is command or one of its
// ancestors in the validated command tree.
func commandSameOrAncestor(commands map[CommandID]commandRecord, candidate, command CommandID) bool {
	for current := command; current.present(); {
		if current == candidate {
			return true
		}
		record, ok := commands[current]
		if !ok {
			return false
		}
		parent, ok := record.Parent()
		if !ok {
			return false
		}
		current = parent
	}
	return false
}

func (c *declarationCandidate) validate(decision acceptanceDecision) (grammarModel, error) {
	return c.validateWithDeferredNamespace(decision, CommandID(0))
}

// The provider owner namespace is shared settlement authority. An isolated
// batch validates the declaration structure before joining that namespace.
// Provider settlement checks proof invariants separately at the isolated and
// shared batch boundaries; final publication checks all proof invariants.
func (c *declarationCandidate) validateWithDeferredNamespace(decision acceptanceDecision, deferredNamespace CommandID) (grammarModel, error) {
	boundary := decision.boundary
	if boundary != acceptanceBoundaryProviderBatch {
		return grammarModel{}, errAcceptanceBoundary
	}
	rejections := append([]rejection(nil), decision.rejections...)
	rejections = append(rejections, c.preflight...)
	referenceRejections := c.validateReferences(boundary)
	rejections = append(rejections, referenceRejections...)
	if len(rejections) == 0 && !deferredNamespace.present() {
		proofRejections := c.validateProofInvariants()
		rejections = append(rejections, proofRejections...)
	}
	if len(rejections) != 0 {
		combined := acceptAcceptanceDecision(acceptanceBoundaryProviderBatch, rejections)
		failure := rejectionError{
			rejections: combined.rejections,
		}
		return grammarModel{}, failure
	}
	grammar, hasGrammar, grammarRejections := c.buildGrammarNamespace(deferredNamespace)
	if len(grammarRejections) != 0 {
		combined := acceptAcceptanceDecision(acceptanceBoundaryProviderBatch, grammarRejections)
		failure := rejectionError{
			rejections: combined.rejections,
		}
		return grammarModel{}, failure
	}
	if !hasGrammar {
		failure := rejectionError{
			rejections: []rejection{{
				Kind: rejectionStructuralInvalidity,
			}},
		}
		return grammarModel{}, failure
	}
	return grammar, nil
}

type referenceValidationIndex struct {
	roots          int
	commands       map[CommandID]commandRecord
	destinations   map[ValueID]destinationRecord
	flags          map[FlagID]flagRecord
	forms          map[ArgumentFormID]argumentFormRecord
	entryGrammar   map[CommandEntryID]commandEntryGrammar
	commandEntries map[CommandEntryID]commandEntryRecord
	profiles       map[GrammarProfileID]grammarProfileRecord
	policies       map[SignalPolicyID]signalPolicyRecord
	endpoints      map[SignalEndpointID]signalEndpointRecord
	counters       map[SignalCounterID]signalCounterRecord
}

// destinationInScope admits an existing destination of the declaring command
// or an ancestor. Independent strict-ancestor relationships use their own proof.
func (i referenceValidationIndex) destinationInScope(owner CommandID, id ValueID) bool {
	destination, ok := i.destinations[id]
	if !ok {
		return false
	}
	return commandSameOrAncestor(i.commands, destination.command, owner)
}

func (c *declarationCandidate) validateReferences(boundary acceptanceBoundary) []rejection {
	index := referenceValidationIndex{
		commands:       make(map[CommandID]commandRecord, len(c.input.Commands)),
		destinations:   make(map[ValueID]destinationRecord, len(c.input.Destinations)),
		flags:          make(map[FlagID]flagRecord, len(c.input.Flags)),
		forms:          make(map[ArgumentFormID]argumentFormRecord, len(c.input.ArgumentForms)),
		entryGrammar:   make(map[CommandEntryID]commandEntryGrammar),
		commandEntries: make(map[CommandEntryID]commandEntryRecord, len(c.input.CommandEntries)),
		profiles:       make(map[GrammarProfileID]grammarProfileRecord, len(c.input.GrammarProfiles)),
		policies:       make(map[SignalPolicyID]signalPolicyRecord, len(c.input.SignalPolicies)),
		endpoints:      make(map[SignalEndpointID]signalEndpointRecord, len(c.input.SignalEndpoints)),
		counters:       make(map[SignalCounterID]signalCounterRecord, len(c.input.SignalCounters)),
	}
	for _, record := range c.input.Commands {
		index.commands[record.meta.id] = record
		if _, hasParent := record.Parent(); !hasParent {
			index.roots++
		}
	}
	for _, record := range c.input.Destinations {
		index.destinations[record.meta.id] = record
	}
	for _, record := range c.input.Flags {
		index.flags[record.meta.id] = record
	}
	for _, record := range c.input.ArgumentForms {
		index.forms[record.meta.id] = record
	}
	if c.grammar != nil {
		for _, entry := range c.grammar.entries {
			index.entryGrammar[entry.id] = entry
		}
	}
	for _, record := range c.input.CommandEntries {
		index.commandEntries[record.meta.id] = record
	}
	for _, record := range c.input.GrammarProfiles {
		index.profiles[record.meta.id] = record
	}
	for _, record := range c.input.SignalPolicies {
		index.policies[record.meta.id] = record
	}
	for _, record := range c.input.SignalEndpoints {
		index.endpoints[record.meta.id] = record
	}
	for _, record := range c.input.SignalCounters {
		index.counters[record.meta.id] = record
	}

	var rejections []rejection
	rejections = c.validateStructuralReferences(index, rejections)
	rejections = c.validateRelationships(index, rejections)
	rejections = c.validatePolicyReferences(index, rejections)
	rejections = c.validateSignalReferences(index, rejections)
	return c.validateValueAndProfileReferences(index, rejections, boundary)
}

func (c *declarationCandidate) validateStructuralReferences(index referenceValidationIndex, rejections []rejection) []rejection {
	commands := index.commands
	destinations := index.destinations
	flags := index.flags
	forms := index.forms
	if index.roots != 1 {
		rejections = append(rejections, rejection{
			Kind:  rejectionStructuralInvalidity,
			Order: 0,
		})
	}
	for _, record := range c.input.Commands {
		if parent, ok := record.Parent(); ok {
			if _, exists := commands[parent]; !exists {
				structuralRejection := semanticRejection(record.meta.position)
				rejections = append(rejections, structuralRejection)
			}
		}
	}

	for _, record := range c.input.Destinations {
		if _, exists := commands[record.command]; !exists {
			structuralRejection := semanticRejection(record.meta.position)
			rejections = append(rejections, structuralRejection)
		}
	}
	for _, record := range c.input.Commands {
		access := record.access
		if !access.Valid() {
			structuralRejection := semanticRejection(record.meta.position)
			rejections = append(rejections, structuralRejection)
		}
		for binding := range access.bindings() {
			for _, destination := range c.input.Destinations {
				if destination.command == record.meta.id {
					if destinationBinding, ok := destination.Binding(); ok && binding.overlaps(destinationBinding) {
						structuralRejection := semanticRejection(record.meta.position)
						rejections = append(rejections, structuralRejection)
					}
				}
			}
		}
		for _, relationships := range [][]executionAccessValue{access.values, access.optionalValues} {
			for _, relationship := range relationships {
				source, ok := destinations[relationship.source]
				if !ok || source.command == record.meta.id || !commandSameOrAncestor(commands, source.command, record.meta.id) {
					structuralRejection := semanticRejection(record.meta.position)
					rejections = append(rejections, structuralRejection)
				}
			}
		}
		for _, relationship := range access.valueStates {
			if !index.destinationInScope(record.meta.id, relationship.source) {
				structuralRejection := semanticRejection(record.meta.position)
				rejections = append(rejections, structuralRejection)
			}
		}
	}
	destinationProducerRejections := c.validateDestinationProducers(commands, destinations, c.input.Destinations)
	rejections = append(rejections, destinationProducerRejections...)
	for _, record := range c.input.Flags {
		destination, destinationOK := destinations[record.destination]
		_, commandOK := commands[record.command]
		if !destinationOK || !commandOK || destination.command != record.command {
			structuralRejection := semanticRejection(record.meta.position)
			rejections = append(rejections, structuralRejection)
		}
		if completion, present := record.Completion(); present {
			for _, dependency := range completion.dependencies {
				if !index.destinationInScope(record.command, dependency.destination) {
					structuralRejection := semanticRejection(record.meta.position)
					rejections = append(rejections, structuralRejection)
				}
			}
		}
	}
	for _, record := range c.input.FlagSpellings {
		if _, exists := flags[record.flag]; !exists {
			structuralRejection := semanticRejection(record.meta.position)
			rejections = append(rejections, structuralRejection)
		}
	}

	for _, record := range c.input.ArgumentForms {
		if _, exists := commands[record.command]; !exists {
			structuralRejection := semanticRejection(record.meta.position)
			rejections = append(rejections, structuralRejection)
		}
	}
	for _, record := range c.input.ArgumentTerms {
		form, formOK := forms[record.form]
		if !formOK {
			structuralRejection := semanticRejection(record.meta.position)
			rejections = append(rejections, structuralRejection)
			continue
		}
		if ValueID, hasDestination := record.Destination(); hasDestination {
			destination, destinationOK := destinations[ValueID]
			if !destinationOK || destination.command != form.command {
				structuralRejection := semanticRejection(record.meta.position)
				rejections = append(rejections, structuralRejection)
			}
		}
		if completion, present := record.Completion(); present {
			for _, dependency := range completion.dependencies {
				if !index.destinationInScope(form.command, dependency.destination) {
					structuralRejection := semanticRejection(record.meta.position)
					rejections = append(rejections, structuralRejection)
				}
			}
		}
	}

	return rejections
}

// validShortcutDefaultRelationships is shared by declaration acceptance and
// provider settlement after the canonical target is known. A default may
// refer only to a destination in the target's ancestor scope.
func validShortcutDefaultRelationships(definition *shortcutDefinition, target CommandID, commands map[CommandID]commandRecord, destinations map[ValueID]destinationRecord) bool {
	seenDestinations := make(map[ValueID]struct{})
	seenSpellings := make(map[string]struct{})
	for _, value := range definition.defaults {
		switch payload := value.payload.(type) {
		case shortcutDestinationDefault:
			destination, ok := destinations[payload.destination]
			if !ok {
				return false
			}
			if !commandSameOrAncestor(commands, destination.command, target) {
				return false
			}
			if _, duplicate := seenDestinations[payload.destination]; duplicate {
				return false
			}
			seenDestinations[payload.destination] = struct{}{}
		case shortcutFlagDefault:
			if payload.spelling == "" {
				return false
			}
			if len(payload.values) == 0 {
				return false
			}
			if _, duplicate := seenSpellings[payload.spelling]; duplicate {
				return false
			}
			seenSpellings[payload.spelling] = struct{}{}
		default:
			return false
		}
	}
	return true
}

func (c *declarationCandidate) validateRelationships(index referenceValidationIndex, rejections []rejection) []rejection {
	commands := index.commands
	destinations := index.destinations
	flags := index.flags
	forms := index.forms
	entryGrammar := index.entryGrammar
	commandEntries := index.commandEntries
	for _, record := range c.input.CommandEntries {
		if _, ok := commands[record.parent]; !ok {
			recordRejection := semanticRejection(record.meta.position)
			rejections = append(rejections, recordRejection)
		}
		if _, ok := commands[record.target]; !ok {
			recordRejection := semanticRejection(record.meta.position)
			rejections = append(rejections, recordRejection)
		}
		hasShortcut := record.shortcut != nil
		grammarEntry, hasGrammarEntry := entryGrammar[record.meta.id]
		switch {
		case hasShortcut:
			if !hasGrammarEntry || grammarEntry.kind != CommandEntryShortcut ||
				grammarEntry.parent != record.parent ||
				grammarEntry.target != record.target {
				recordRejection := semanticRejection(record.meta.position)
				rejections = append(rejections, recordRejection)
			}
			if !validShortcutDefaultRelationships(record.shortcut, record.target, commands, destinations) {
				recordRejection := semanticRejection(record.meta.position)
				rejections = append(rejections, recordRejection)
			}
		case hasGrammarEntry && grammarEntry.kind == CommandEntryShortcut:
			recordRejection := semanticRejection(record.meta.position)
			rejections = append(rejections, recordRejection)
		}
	}
	for _, record := range c.input.CommandEntries {
		replacement, hasReplacement := record.Replacement()
		if !hasReplacement {
			continue
		}
		target, ok := commandEntries[replacement]
		grammarEntry, grammarOK := entryGrammar[record.meta.id]
		targetGrammar, targetGrammarOK := entryGrammar[replacement]
		if !ok || replacement == record.meta.id || !grammarOK || !targetGrammarOK ||
			grammarEntry.kind != CommandEntryShortcut ||
			targetGrammar.kind != CommandEntryShortcut ||
			target.parent != record.parent {
			recordRejection := semanticRejection(record.meta.position)
			rejections = append(rejections, recordRejection)
		}
	}
	for _, start := range c.input.CommandEntries {
		seen := make(map[CommandEntryID]struct{})
		current := start
		for {
			replacement, ok := current.Replacement()
			if !ok {
				break
			}
			if _, duplicate := seen[current.meta.id]; duplicate {
				startRejection := semanticRejection(start.meta.position)
				rejections = append(rejections, startRejection)
				break
			}
			seen[current.meta.id] = struct{}{}
			next, exists := commandEntries[replacement]
			if !exists {
				break
			}
			current = next
		}
	}
	for _, record := range c.input.ActionEntries {
		if _, ok := commands[record.parent]; !ok {
			recordRejection := semanticRejection(record.meta.position)
			rejections = append(rejections, recordRejection)
		}
	}
	for _, record := range c.input.Defaults {
		parent, parentOK := commands[record.parent]
		target, targetOK := commands[record.target]
		if !parentOK || !targetOK {
			recordRejection := semanticRejection(record.meta.position)
			rejections = append(rejections, recordRejection)
			continue
		}
		targetParent, immediateChild := target.Parent()
		if !immediateChild || targetParent != parent.meta.id {
			recordRejection := semanticRejection(record.meta.position)
			rejections = append(rejections, recordRejection)
		}
		if condition, conditional := record.Condition(); conditional {
			for _, dependency := range condition.Dependencies() {
				destination, ok := destinations[dependency]
				if !ok || !commandSameOrAncestor(commands, destination.command, parent.meta.id) {
					recordRejection := semanticRejection(record.meta.position)
					rejections = append(rejections, recordRejection)
				}
			}
		}
	}

	// Generic exact-declaration replacement relationships are validated as one
	// bounded graph after every referenced declaration family exists. Domain,
	// action-entry, and shortcut replacement keep their family-specific records.
	if len(c.input.Replacements) == 0 {
		return rejections
	}
	spellingByID := make(map[FlagSpellingID]flagSpellingRecord, len(c.input.FlagSpellings))
	for _, record := range c.input.FlagSpellings {
		spellingByID[record.meta.id] = record
	}
	termByID := make(map[ArgumentTermID]argumentTermRecord, len(c.input.ArgumentTerms))
	for _, record := range c.input.ArgumentTerms {
		termByID[record.meta.id] = record
	}
	environmentByID := make(map[EnvironmentInputID]environmentInputRecord, len(c.input.EnvironmentInputs))
	for _, record := range c.input.EnvironmentInputs {
		environmentByID[record.meta.id] = record
	}

	entryKind := func(id CommandEntryID) CommandEntryKind {
		if grammar, ok := entryGrammar[id]; ok {
			return grammar.kind
		}
		return CommandEntryUnknown
	}
	termKind := func(id ArgumentTermID) ArgumentTermKind {
		record, ok := termByID[id]
		if !ok || c.grammar == nil {
			return ArgumentTermUnknown
		}
		for _, grammar := range c.grammar.terms[record.form] {
			if grammar.id == id {
				return grammar.Kind()
			}
		}
		return ArgumentTermUnknown
	}
	subject := func(id declarationReplacementIdentity) (replacementSubject, bool) {
		switch id.Kind() {
		case declarationReplacementKindCommandEntry:
			record, ok := commandEntries[id.CommandEntry()]
			if !ok || entryKind(record.meta.id) != CommandEntryCanonical {
				return replacementSubject{}, false
			}
			value := replacementSubject{
				identity:  id,
				command:   record.parent,
				profile:   record.meta.profile,
				lifecycle: record.lifecycle,
			}
			return value, true
		case declarationReplacementKindFlag:
			record, ok := flags[id.Flag()]
			if !ok {
				return replacementSubject{}, false
			}
			value := replacementSubject{
				identity:  id,
				command:   record.command,
				profile:   record.meta.profile,
				lifecycle: record.lifecycle,
			}
			return value, true
		case declarationReplacementKindFlagSpelling:
			record, ok := spellingByID[id.FlagSpelling()]
			if !ok {
				return replacementSubject{}, false
			}
			flag, ok := flags[record.flag]
			if !ok {
				return replacementSubject{}, false
			}
			result := replacementSubject{
				identity:  id,
				command:   flag.command,
				flag:      record.flag,
				profile:   flag.meta.profile,
				lifecycle: record.lifecycle,
			}
			return result, true
		case declarationReplacementKindArgumentForm:
			record, ok := forms[id.ArgumentForm()]
			if !ok {
				return replacementSubject{}, false
			}
			value := replacementSubject{
				identity:  id,
				command:   record.command,
				profile:   record.meta.profile,
				lifecycle: record.lifecycle,
			}
			return value, true
		case declarationReplacementKindArgumentTerm:
			record, ok := termByID[id.ArgumentTerm()]
			if !ok {
				return replacementSubject{}, false
			}
			form, ok := forms[record.form]
			if !ok {
				return replacementSubject{}, false
			}
			recordTermKind := termKind(record.meta.id)
			result := replacementSubject{
				identity:  id,
				command:   form.command,
				termKind:  recordTermKind,
				profile:   form.meta.profile,
				lifecycle: record.lifecycle,
			}
			return result, true
		case declarationReplacementKindEnvironmentInput:
			record, ok := environmentByID[id.EnvironmentInput()]
			if !ok {
				return replacementSubject{}, false
			}
			value := replacementSubject{
				identity:  id,
				command:   record.command,
				profile:   record.meta.profile,
				lifecycle: record.lifecycle,
			}
			return value, true
		default:
			return replacementSubject{}, false
		}
	}
	seenSource := make(map[declarationReplacementIdentity]struct{})
	edges := make(map[declarationReplacementIdentity]declarationReplacementIdentity)
	scheme := c.application.release
	for _, relation := range c.input.Replacements {
		source, sourceOK := subject(relation.source)
		target, targetOK := subject(relation.target)
		valid := sourceOK && targetOK && source.identity != target.identity &&
			validReplacementProfile(source.profile, target.profile) &&
			validReplacementLifecycle(scheme, source.lifecycle, target.lifecycle)
		if _, duplicate := seenSource[relation.source]; duplicate {
			valid = false
		}
		seenSource[relation.source] = struct{}{}
		if valid {
			switch source.identity.Kind() {
			case declarationReplacementKindCommandEntry:
				valid = target.identity.Kind() == declarationReplacementKindCommandEntry &&
					source.command == target.command
			case declarationReplacementKindFlag:
				if source.command == target.command {
					targetKind := target.identity.Kind()
					switch targetKind {
					case declarationReplacementKindFlag:
						valid = true
					case declarationReplacementKindArgumentTerm:
						targetTermID := target.identity.ArgumentTerm()
						valid = termKind(targetTermID) != ArgumentTermLiteral
					default:
						valid = false
					}
				} else {
					valid = false
				}
			case declarationReplacementKindFlagSpelling:
				valid = target.identity.Kind() == declarationReplacementKindFlagSpelling && source.flag.present() &&
					source.flag == target.flag
			case declarationReplacementKindArgumentTerm:
				if source.termKind == ArgumentTermLiteral {
					valid = target.identity.Kind() == declarationReplacementKindArgumentTerm &&
						target.termKind == ArgumentTermLiteral &&
						source.command == target.command
				} else {
					valid = source.termKind != ArgumentTermUnknown && source.command == target.command &&
						(target.identity.Kind() == declarationReplacementKindFlag || (target.identity.Kind() == declarationReplacementKindArgumentTerm && target.termKind != ArgumentTermLiteral && target.termKind != ArgumentTermUnknown))
				}
			case declarationReplacementKindArgumentForm:
				valid = target.identity.Kind() == declarationReplacementKindArgumentForm &&
					source.command == target.command
			case declarationReplacementKindEnvironmentInput:
				valid = target.identity.Kind() == declarationReplacementKindEnvironmentInput &&
					source.command == target.command
			default:
				valid = false
			}
		}
		if !valid {
			relationRejection := semanticRejection(relation.position)
			rejections = append(rejections, relationRejection)
			continue
		}
		edges[relation.source] = relation.target
	}
	for start := range edges {
		seen := make(map[declarationReplacementIdentity]struct{})
		for current := start; ; {
			if _, duplicate := seen[current]; duplicate {
				position := subjectPosition(start, c.input.Replacements)
				order := uint64(position)
				structuralRejection := rejection{
					Kind:  rejectionStructuralInvalidity,
					Order: order,
				}
				rejections = append(rejections, structuralRejection)
				break
			}
			seen[current] = struct{}{}
			next, ok := edges[current]
			if !ok {
				break
			}
			current = next
		}
	}
	return rejections
}

func (c *declarationCandidate) validateValueAndProfileReferences(index referenceValidationIndex, rejections []rejection, boundary acceptanceBoundary) []rejection {
	commands := index.commands
	destinations := index.destinations
	flags := index.flags
	forms := index.forms
	profiles := index.profiles
	policies := index.policies
	domainRejections := validateValueDomains(commands, destinations, flags, profiles, c.input.DomainEntries, c.input.ValueDomains)
	rejections = append(rejections, domainRejections...)
	localeRejections := c.validateLocaleSelector(destinations, flags, boundary)
	rejections = append(rejections, localeRejections...)
	environmentByDestination := make(map[ValueID][]environmentInputRecord)
	for _, record := range c.input.EnvironmentInputs {
		destination, destinationOK := destinations[record.destination]
		_, commandOK := commands[record.command]
		if !destinationOK || !commandOK || destination.command != record.command {
			structuralRejection := semanticRejection(record.meta.position)
			rejections = append(rejections, structuralRejection)
		}
		if !validEnvironmentInputSyntax(record) {
			structuralRejection := semanticRejection(record.meta.position)
			rejections = append(rejections, structuralRejection)
			continue
		}
		for _, prior := range environmentByDestination[record.destination] {
			if grammarProfilesOverlap(prior.meta.profile, record.meta.profile) && environmentSelectorsOverlap(prior, record) {
				structuralRejection := semanticRejection(record.meta.position)
				rejections = append(rejections, structuralRejection)
				break
			}
		}
		environmentByDestination[record.destination] = append(environmentByDestination[record.destination], record)
	}
	grammarProfileRejections := c.validateGrammarProfiles(commands, destinations, flags, forms)
	rejections = append(rejections, grammarProfileRejections...)
	for _, record := range c.input.SignalCounters {
		if _, ok := policies[record.policy]; !ok {
			structuralRejection := semanticRejection(record.meta.position)
			rejections = append(rejections, structuralRejection)
		}
	}
	return rejections
}

func semanticRejection(position declarationPosition) rejection {
	candidateRejection := rejection{
		Kind:  rejectionStructuralInvalidity,
		Order: uint64(position),
	}
	return candidateRejection
}

// rejectionKind is private implementation vocabulary for deterministic
// acceptance control. It is not a public DiagnosticCode family and does not
// create a generic compiler-finding semantic object.
type rejectionKind uint8

const (
	rejectionNone rejectionKind = iota
	rejectionForeignOrigin
	rejectionForeignScope
	rejectionIllegalScope
	rejectionUnavailablePhase
	rejectionDuplicateDependency
	rejectionDependencyCycle
	rejectionMissingDependencyTarget
	rejectionInvalidNormalization
	rejectionNormalizedCollision
	rejectionInvalidLifecycleInterval
	rejectionStructuralInvalidity
	rejectionProvedInvariantViolation
)

// rejection identifies one deterministic acceptance failure for an existing
// semantic subject/order coordinate supplied by the owning subsystem.
type rejection struct {
	Kind    rejectionKind
	Order   uint64
	Subject uint64
	Related uint64
	command CommandID // exact disposable lexical scope, when retained for provider attribution
}

// normalizeRejections consumes an owned rejection population.
func normalizeRejections(rejections []rejection) []rejection {
	if len(rejections) == 0 {
		return nil
	}
	compareResult := func(left, right rejection) int {
		order := cmp.Compare(left.Order, right.Order)
		kind := cmp.Compare(left.Kind, right.Kind)
		subject := cmp.Compare(left.Subject, right.Subject)
		related := cmp.Compare(left.Related, right.Related)
		command := cmp.Compare(left.command, right.command)
		return cmp.Or(order, kind, subject, related, command)
	}
	slices.SortStableFunc(rejections, compareResult)
	return rejections
}

package cli

import (
	"cmp"
	"context"
	"errors"
	"regexp"
	"slices"
	"strings"
)

func prepareCondition(authored Condition, resolver destinationAcceptanceResolver) (condition, bool) {
	if authored.state == nil || !authored.state.valid {
		return condition{}, false
	}
	state := authored.state
	kind, valid := prepareConditionKind(state.kind)
	if !valid {
		return condition{}, false
	}
	var destination ValueID
	if state.destination != nil {
		id, ok := resolver.ValueID(state.destination)
		if !ok {
			return condition{}, false
		}
		destination = id
	}
	children := make([]condition, len(state.children))
	for index, child := range state.children {
		draft := Condition{
			state: child,
		}
		acceptedCondition, ok := prepareCondition(draft, resolver)
		if !ok {
			return condition{}, false
		}
		children[index] = acceptedCondition
	}
	if state.kind == conditionMatches {
		if _, err := regexp.Compile(state.pattern); err != nil {
			return condition{}, false
		}
	}
	switch kind {
	case conditionKindResolved:
		if state.predicate != nil {
			return condition{}, false
		}
		accepted := acceptResolvedCondition(destination)
		return accepted, true
	case conditionKindEqual,
		conditionKindNotEqual,
		conditionKindGreaterThan,
		conditionKindAtLeast,
		conditionKindLessThan,
		conditionKindAtMost:
		accepted := acceptComparisonCondition(kind, destination, state.operands, state.predicate, state.ordered)
		return accepted, true
	case conditionKindIn, conditionKindNotIn:
		accepted := acceptMembershipCondition(kind, destination, state.operands, state.predicate, state.ordered)
		return accepted, true
	case conditionKindMatches:
		accepted := acceptPatternCondition(destination, state.pattern, state.predicate)
		return accepted, true
	case conditionKindAll, conditionKindAny:
		accepted := acceptConditionGroup(kind, children)
		return accepted, true
	case conditionKindNot:
		accepted := acceptNegatedCondition(children)
		return accepted, true
	default:
		return condition{}, false
	}
}

func prepareConditionKind(kind conditionKind) (semanticConditionKind, bool) {
	switch kind {
	case conditionResolved:
		return conditionKindResolved, true
	case conditionEqual:
		return conditionKindEqual, true
	case conditionNotEqual:
		return conditionKindNotEqual, true
	case conditionIn:
		return conditionKindIn, true
	case conditionNotIn:
		return conditionKindNotIn, true
	case conditionGreaterThan:
		return conditionKindGreaterThan, true
	case conditionAtLeast:
		return conditionKindAtLeast, true
	case conditionLessThan:
		return conditionKindLessThan, true
	case conditionAtMost:
		return conditionKindAtMost, true
	case conditionMatches:
		return conditionKindMatches, true
	case conditionAll:
		return conditionKindAll, true
	case conditionAny:
		return conditionKindAny, true
	case conditionNot:
		return conditionKindNot, true
	default:
		return conditionKindUnknown, false
	}
}

func appendUniqueDestination(values []ValueID, value ValueID) []ValueID {
	if slices.Contains(values, value) {
		return values
	}
	return append(values, value)
}

func appendUniqueDependency(values []dependencyRequirement, value dependencyRequirement) []dependencyRequirement {
	for index, existing := range values {
		if existing.destination != value.destination {
			continue
		}
		// A required contribution replaces an optional edge at its original position.
		if existing.optional && !value.optional {
			values[index] = value
		}
		return values
	}
	return append(values, value)
}

func prepareRuleCondition(condition RuleCondition, resolver destinationAcceptanceResolver) (policyCondition, bool) {
	state := ruleConditionStateOf(condition)
	if state == nil || !state.valid {
		return policyCondition{}, false
	}
	switch state.kind {
	case ruleConditionStructural:
		structuralInput := Condition{
			state: state.structural,
		}
		structural, valid := prepareCondition(structuralInput, resolver)
		if !valid {
			return policyCondition{}, false
		}
		candidate := policyCondition{
			value: policyStructuralCondition{
				structural: structural,
			},
		}
		return mustPolicyCondition(candidate), true
	case ruleConditionCommandSelected:
		prepared := policyCondition{
			value: policySelectedCondition{},
		}
		return mustPolicyCondition(prepared), true
	case ruleConditionContributedBy:
		id, ok := resolver.ValueID(state.destination)
		if !ok {
			return policyCondition{}, false
		}
		producerKinds := make([]ValueProducerKind, len(state.producerKinds))
		for i, producerKind := range state.producerKinds {
			if !producerKind.valid() {
				return policyCondition{}, false
			}
			producerKinds[i] = producerKind
		}
		candidate := policyCondition{
			value: policyProvenanceCondition{
				destination:   id,
				producerKinds: producerKinds,
			},
		}
		return mustPolicyCondition(candidate), true
	case ruleConditionAll, ruleConditionAny, ruleConditionNot:
		children := make([]policyCondition, len(state.children))
		for i, child := range state.children {
			childCondition := validationRuleCondition{
				state: child,
			}
			acceptedCondition, valid := prepareRuleCondition(childCondition, resolver)
			if !valid {
				return policyCondition{}, false
			}
			children[i] = acceptedCondition
		}
		kind := policyConditionAll
		switch state.kind {
		case ruleConditionAny:
			kind = policyConditionAny
		case ruleConditionNot:
			kind = policyConditionNot
		case ruleConditionAll:
		default:
			return policyCondition{}, false
		}
		candidate := policyConditionFromChildren(kind, children)
		return mustPolicyCondition(candidate), true
	default:
		return policyCondition{}, false
	}
}

func prepareNoticeMatch(match NoticeMatch) (noticeMatch, bool) {
	if !match.valid() {
		return noticeMatch{}, false
	}
	result := noticeMatch{
		All:          match.All,
		Severity:     uint8(match.Severity),
		Code:         string(match.Code),
		AdvisoryCode: string(match.AdvisoryCode),
	}
	return result, true
}

func (s *staticAcceptance) stagePolicies() error {
	if s == nil {
		panic("cli: invalid static policy acceptance state")
	}
	if s.candidate == nil {
		panic("cli: invalid static policy acceptance state")
	}
	ruleSubjects := make([][]ValueID, len(s.plan.records))
	ruleDependencies := make([][]dependencyRequirement, len(s.plan.records))

	advisorySubjects := make([][]ValueID, len(s.plan.records))
	advisoryMessageArguments := make([][]AdvisoryMessageArgument, len(s.plan.records))
	advisoryDependencies := make([][]dependencyRequirement, len(s.plan.records))

	for index := range len(s.plan.records) {
		record := s.plan.records[index]
		switch record.kind {
		case declarationRecordRuleDirective:
			directive := s.plan.draft.ruleDirectives.entries[record.familyIndex].value
			ruleIndex, indexed := s.plan.indexes.rules[directive.rule]
			if !indexed {
				return errStaticDeclarationRejected
			}
			if ruleIndex >= index {
				return errStaticDeclarationRejected
			}
			if s.plan.records[ruleIndex].commandIndex != record.commandIndex {
				return errStaticDeclarationRejected
			}
			if s.plan.records[ruleIndex].profileIndex != record.profileIndex {
				return errStaticDeclarationRejected
			}
			id := s.mustValueID(directive.destination)

			switch directive.kind {
			case ruleDirectiveSubject:
				ruleSubjects[ruleIndex] = appendUniqueDestination(ruleSubjects[ruleIndex], id)
			case ruleDirectiveDependency:
				requirement := acceptDependencyRequirement(id, directive.optional)
				ruleDependencies[ruleIndex] = appendUniqueDependency(ruleDependencies[ruleIndex], requirement)
			case ruleDirectiveGroupDependency:
				ruleSubjects[ruleIndex] = appendUniqueDestination(ruleSubjects[ruleIndex], id)
				requirement := acceptDependencyRequirement(id, directive.optional)
				ruleDependencies[ruleIndex] = appendUniqueDependency(ruleDependencies[ruleIndex], requirement)
			default:
				return errStaticDeclarationRejected
			}
		case declarationRecordAdvisoryDirective:
			directive := s.plan.draft.advisoryDirectives.entries[record.familyIndex].value
			advisoryIndex, indexed := s.plan.indexes.advisories[directive.advisory]
			if !indexed {
				return errStaticDeclarationRejected
			}
			if advisoryIndex >= index {
				return errStaticDeclarationRejected
			}
			if s.plan.records[advisoryIndex].commandIndex != record.commandIndex {
				return errStaticDeclarationRejected
			}
			if s.plan.records[advisoryIndex].profileIndex != record.profileIndex {
				return errStaticDeclarationRejected
			}
			id := s.mustValueID(directive.destination)

			switch directive.kind {
			case advisoryDirectiveSubject:
				advisorySubjects[advisoryIndex] = appendUniqueDestination(advisorySubjects[advisoryIndex], id)
			case advisoryDirectiveMessageArgument:
				advisoryMessageArguments[advisoryIndex] = append(advisoryMessageArguments[advisoryIndex], AdvisoryMessageArgument{Name: directive.name, Destination: id})
			case advisoryDirectiveDependency:
				requirement := acceptDependencyRequirement(id, directive.optional)
				advisoryDependencies[advisoryIndex] = appendUniqueDependency(advisoryDependencies[advisoryIndex], requirement)
			default:
				return errStaticDeclarationRejected
			}
		default:
			continue
		}
	}

	for index := range len(s.plan.records) {
		record := s.plan.records[index]
		position := s.plan.positionFor(index)
		switch record.kind {
		case declarationRecordRule:
			ref := s.slots[index].rule
			if !ref.id.present() {
				panic("cli: accepted rule identity is unavailable")
			}
			ruleValue := s.plan.draft.rules.entries[record.familyIndex].value
			if !validRuleDraft(ruleValue) {
				return errStaticDeclarationRejected
			}
			subjects := ruleSubjects[index]
			dependencies := ruleDependencies[index]

			for _, relation := range ruleValue.destinations {
				id := s.mustValueID(relation)

				subjects = appendUniqueDestination(subjects, id)
				requirement := acceptDependencyRequirement(id, false)
				dependencies = appendUniqueDependency(dependencies, requirement)
			}
			var activation *policyCondition
			if ruleValue.activation != nil {
				condition, valid := prepareRuleCondition(ruleValue.activation, s)
				if !valid {
					return errStaticDeclarationRejected
				}
				activation = new(condition)
			}
			var callback ruleCallback
			if ruleValue.callback != nil {
				switch ruleValue.callbackKind {
				case ruleCallbackCheck, ruleCallbackValidate:
				default:
					panic("cli: validated custom rule has invalid callback kind")
				}
				callback = ruleCallback(ruleValue.callback)
			}
			count := semanticCountRange{}
			if ruleValue.count.valid {
				if ruleValue.count.unbounded {
					count = unboundedCount(ruleValue.count.minimum)
				} else {
					count = boundedCount(ruleValue.count.minimum, ruleValue.count.maximum)
				}
			}
			builtinPredicate := ruleBuiltinPredicate(ruleValue.builtinPredicate)
			var payload ruleDefinitionPayload
			if ruleValue.kind == RuleCustom {
				payload = prepareCustomRulePayload(string(ruleValue.code), ruleValue.callbackKind, callback)
			} else {
				payload = prepareBuiltinRulePayload(ruleValue.kind, ruleValue.operands, count, ruleValue.pattern, builtinPredicate)
			}
			definition := ruleDefinition{
				subjects:     subjects,
				dependencies: dependencies,
				activation:   activation,
				payload:      payload,
			}
			accepted := acceptRule(definition)
			s.candidate.RuleDefinition(ref, accepted, position)
		case declarationRecordAdvisory:
			ref := s.slots[index].advisory
			if !ref.id.present() {
				panic("cli: accepted advisory identity is unavailable")
			}
			advisoryValue := s.plan.draft.advisories.entries[record.familyIndex].value
			if !validAdvisoryDraft(advisoryValue) {
				return errStaticDeclarationRejected
			}
			dependencies := advisoryDependencies[index]
			if advisoryValue.kind != AdvisoryKindDetector && len(dependencies) != 0 {
				return errStaticDeclarationRejected
			}
			var payload advisoryPayload
			switch advisoryValue.kind {
			case AdvisoryKindAlways:
				if advisoryValue.callback != nil {
					panic("semantic: invalid Advisory definition")
				}
				payload = advisoryAlways{}
			case AdvisoryKindConditional:
				activation, valid := prepareCondition(advisoryValue.condition, s)
				if !valid {
					return errStaticDeclarationRejected
				}
				if advisoryValue.callback != nil {
					panic("semantic: invalid Advisory definition")
				}
				payload = advisoryConditional{
					activation: activation,
				}
			case AdvisoryKindDetector:
				payload = advisoryDetector{
					dependencies: dependencies,
					callback:     advisoryCallback(advisoryValue.callback),
				}
			default:
				panic("semantic: invalid Advisory definition")
			}
			definition := acceptAdvisory(advisoryValue.advisory, advisorySubjects[index], advisoryMessageArguments[index], payload)
			s.candidate.AdvisoryDefinition(ref, definition, position)
		case declarationRecordNoticeSuppression:
			owner := s.mustCommand(record.commandIndex)
			condition, valid := prepareCondition(s.plan.draft.noticeSuppressions.entries[record.familyIndex].value.condition, s)
			if !valid {
				return errStaticDeclarationRejected
			}
			match, valid := prepareNoticeMatch(s.plan.draft.noticeSuppressions.entries[record.familyIndex].value.match)
			if !valid {
				return errStaticDeclarationRejected
			}
			suppressionIndex := s.candidate.NoticeSuppression(owner, match, condition, position)
			if record.profileIndex >= 0 {
				profile := s.mustProfile(record.profileIndex)
				s.candidate.NoticeSuppressionProfile(suppressionIndex, profile, position)
			}
		default:
			continue
		}
	}
	return nil
}

func (c *declarationCandidate) validatePolicyReferences(index referenceValidationIndex, rejections []rejection) []rejection {
	commands := index.commands
	destinations := index.destinations
	flags := index.flags
	forms := index.forms
	type conditionPolicyKey struct {
		target conditionTarget
		effect ConditionEffect
	}
	seenConditionPolicies := make(map[conditionPolicyKey][]GrammarProfileID)
	for _, record := range c.input.ConditionPolicies {
		target := record.target
		var validTarget bool
		switch target.Kind() {
		case conditionTargetCommand:
			_, validTarget = commands[target.Command()]
		case conditionTargetFlag:
			_, validTarget = flags[target.Flag()]
		case conditionTargetArgumentForm:
			_, validTarget = forms[target.ArgumentForm()]
		case conditionTargetArgumentTerm:
			for _, term := range c.input.ArgumentTerms {
				if term.meta.id == target.ArgumentTerm() {
					validTarget = true
					break
				}
			}
		case conditionTargetUnknown:
		}
		if !validTarget {
			rejected := semanticRejection(record.position)
			rejections = append(rejections, rejected)
			continue
		}
		key := conditionPolicyKey{
			target: target,
			effect: record.effect,
		}
		for _, priorProfile := range seenConditionPolicies[key] {
			if grammarProfilesOverlap(priorProfile, record.profile) {
				rejected := semanticRejection(record.position)
				rejections = append(rejections, rejected)
				break
			}
		}
		seenConditionPolicies[key] = append(seenConditionPolicies[key], record.profile)
		for _, dependency := range record.condition.Dependencies() {
			if _, ok := destinations[dependency]; !ok {
				rejected := semanticRejection(record.position)
				rejections = append(rejections, rejected)
			}
		}
		if !structuralAvailabilityPhaseLegal(record, commands, destinations, flags, forms, c.input.ArgumentTerms) {
			rejected := semanticRejection(record.position)
			rejections = append(rejections, rejected)
		}
	}
	for _, record := range c.input.Providers {
		if _, ok := commands[record.parent]; !ok {
			rejected := semanticRejection(record.meta.position)
			rejections = append(rejections, rejected)
		}
		definition := record.definition
		if !definition.Valid() {
			rejected := semanticRejection(record.meta.position)
			rejections = append(rejections, rejected)
			continue
		}
		seen := make(map[ValueID]struct{})
		for _, dependency := range definition.dependencies {
			if !index.destinationInScope(record.parent, dependency.destination) {
				rejected := semanticRejection(record.meta.position)
				rejections = append(rejections, rejected)
			}
			if _, duplicate := seen[dependency.destination]; duplicate {
				rejected := semanticRejection(record.meta.position)
				rejections = append(rejections, rejected)
			}
			seen[dependency.destination] = struct{}{}
		}
	}
	for _, record := range c.input.Rules {
		if _, ok := commands[record.command]; !ok {
			rejected := semanticRejection(record.meta.position)
			rejections = append(rejections, rejected)
			continue
		}
		if !record.definition.Valid() {
			rejected := semanticRejection(record.meta.position)
			rejections = append(rejections, rejected)
			continue
		}
		definition := record.definition
		if definition.Kind() == RuleCustom {
			code := definition.Code()
			if !validPolicyCode(code) {
				rejected := semanticRejection(record.meta.position)
				rejections = append(rejections, rejected)
			}
		}
		for _, subject := range definition.subjects {
			if !index.destinationInScope(record.command, subject) {
				rejected := semanticRejection(record.meta.position)
				rejections = append(rejections, rejected)
			}
		}
		for _, dependency := range definition.dependencies {
			if !index.destinationInScope(record.command, dependency.destination) {
				rejected := semanticRejection(record.meta.position)
				rejections = append(rejections, rejected)
			}
		}
		if activation, ok := definition.Activation(); ok {
			for _, dependency := range activation.Dependencies() {
				if !index.destinationInScope(record.command, dependency) {
					rejected := semanticRejection(record.meta.position)
					rejections = append(rejections, rejected)
				}
			}
		}
	}
	advisoryCodes := make(map[CommandID]map[string]struct{})
	for _, record := range c.input.Advisories {
		if _, ok := commands[record.command]; !ok {
			rejected := semanticRejection(record.meta.position)
			rejections = append(rejections, rejected)
			continue
		}
		if !record.definition.Valid() {
			rejected := semanticRejection(record.meta.position)
			rejections = append(rejections, rejected)
			continue
		}
		definition := record.definition
		severity := NoticeSeverityUnknown
		switch declaredSeverity := NoticeSeverity(definition.severity); declaredSeverity {
		case NoticeSeverityUnknown:
		case NoticeSeverityInformation, NoticeSeverityWarning:
			severity = declaredSeverity
		}
		declaredCode := definition.code
		if !validAdvisoryContent(declaredCode, severity, definition.message) {
			rejected := semanticRejection(record.meta.position)
			rejections = append(rejections, rejected)
		}
		codes := advisoryCodes[record.command]
		if codes == nil {
			codes = make(map[string]struct{})
			advisoryCodes[record.command] = codes
		}
		if _, duplicate := codes[declaredCode]; duplicate {
			rejected := semanticRejection(record.meta.position)
			rejections = append(rejections, rejected)
		} else {
			codes[declaredCode] = struct{}{}
		}
		for _, subject := range definition.subjects {
			if !index.destinationInScope(record.command, subject) {
				rejected := semanticRejection(record.meta.position)
				rejections = append(rejections, rejected)
			}
		}
		names := make(map[string]struct{}, len(definition.messageArguments))
		for _, argument := range definition.messageArguments {
			destination, found := index.destinations[argument.Destination]
			_, duplicate := names[argument.Name]
			if !validAdvisoryArgumentName(argument.Name) || duplicate ||
				!strings.Contains(definition.message, "{"+argument.Name+"}") ||
				!slices.Contains(definition.subjects, argument.Destination) ||
				!found || destination.sensitive || destination.definition.Kind() != destinationKindScalar {
				rejections = append(rejections, semanticRejection(record.meta.position))
			}
			names[argument.Name] = struct{}{}
		}
		for _, dependency := range definition.dependencies() {
			if !index.destinationInScope(record.command, dependency.destination) {
				rejected := semanticRejection(record.meta.position)
				rejections = append(rejections, rejected)
			}
		}
		if activation, ok := definition.Activation(); ok {
			for _, dependency := range activation.Dependencies() {
				if !index.destinationInScope(record.command, dependency) {
					rejected := semanticRejection(record.meta.position)
					rejections = append(rejections, rejected)
				}
			}
		}
	}
	for _, record := range c.input.NoticeSuppressions {
		if _, ok := commands[record.command]; !ok {
			rejected := semanticRejection(record.position)
			rejections = append(rejections, rejected)
			continue
		}
		if !record.match.Valid() {
			rejected := semanticRejection(record.position)
			rejections = append(rejections, rejected)
			continue
		}
		if !record.condition.Valid() {
			rejected := semanticRejection(record.position)
			rejections = append(rejections, rejected)
			continue
		}
		for _, dependency := range record.condition.Dependencies() {
			if !index.destinationInScope(record.command, dependency) {
				rejected := semanticRejection(record.position)
				rejections = append(rejections, rejected)
			}
		}
	}
	return rejections
}

// policyConditionKind extends structural Condition kinds with the policy-only
// command-selection and contribution-provenance alternatives.
type policyConditionKind uint8

const (
	policyConditionUnknown policyConditionKind = iota
	policyConditionResolved
	policyConditionEqual
	policyConditionNotEqual
	policyConditionIn
	policyConditionNotIn
	policyConditionGreaterThan
	policyConditionAtLeast
	policyConditionLessThan
	policyConditionAtMost
	policyConditionMatches
	policyConditionCommandSelected
	policyConditionContributedBy
	policyConditionAll
	policyConditionAny
	policyConditionNot
)

// Structural Conditions remain the single accepted authority for their
// predicates, metadata and child trees. Policy-only alternatives and mixed
// groups have separate semantics; authoring and public detached expressions
// likewise retain their distinct lifetimes.
type policyCondition struct {
	value policyConditionVariant
}

type policyConditionVariant interface{ policyConditionVariant() }

type policyStructuralCondition struct {
	structural condition
}

type policySelectedCondition struct{}

type policyProvenanceCondition struct {
	destination   ValueID
	producerKinds []ValueProducerKind
}

type policyGroupCondition struct {
	kind     policyConditionKind
	children []policyCondition
}

type policyNegatedCondition struct {
	child policyCondition
}

func (policyStructuralCondition) policyConditionVariant() {}
func (policySelectedCondition) policyConditionVariant()   {}
func (policyProvenanceCondition) policyConditionVariant() {}
func (policyGroupCondition) policyConditionVariant()      {}
func (policyNegatedCondition) policyConditionVariant()    {}

func policyConditionFromChildren(kind policyConditionKind, children []policyCondition) policyCondition {
	var variant policyConditionVariant
	if kind == policyConditionNot {
		if len(children) != 1 {
			panic("semantic: invalid policy negation")
		}
		variant = policyNegatedCondition{
			child: children[0],
		}
	} else {
		variant = policyGroupCondition{
			kind:     kind,
			children: append([]policyCondition(nil), children...),
		}
	}
	accepted := policyCondition{
		value: variant,
	}
	return accepted
}

func mustPolicyCondition(condition policyCondition) policyCondition {
	if variant, ok := condition.value.(policyProvenanceCondition); ok {
		variant.producerKinds = append([]ValueProducerKind(nil), variant.producerKinds...)
		condition.value = variant
	}
	if !condition.Valid() {
		panic("semantic: invalid policy condition")
	}
	return condition
}

func (c policyCondition) Valid() bool {
	switch variant := c.value.(type) {
	case policyStructuralCondition:
		return variant.structural.Valid()
	case policySelectedCondition:
		return true
	case policyProvenanceCondition:
		if !variant.destination.present() {
			return false
		}
		if len(variant.producerKinds) == 0 {
			return false
		}
		seen := make(map[ValueProducerKind]struct{}, len(variant.producerKinds))
		for _, producerKind := range variant.producerKinds {
			if !producerKind.valid() {
				return false
			}
			if _, duplicate := seen[producerKind]; duplicate {
				return false
			}
			seen[producerKind] = struct{}{}
		}
		return true
	case policyGroupCondition:
		if variant.kind != policyConditionAll && variant.kind != policyConditionAny {
			return false
		}
		if len(variant.children) == 0 {
			return false
		}
		for _, child := range variant.children {
			if !child.Valid() {
				return false
			}
		}
		return true
	case policyNegatedCondition:
		return variant.child.Valid()
	default:
		return false
	}
}

func (c policyCondition) Kind() policyConditionKind {
	switch variant := c.value.(type) {
	case policyStructuralCondition:
		switch variant.structural.Kind() {
		case conditionKindResolved:
			return policyConditionResolved
		case conditionKindEqual:
			return policyConditionEqual
		case conditionKindNotEqual:
			return policyConditionNotEqual
		case conditionKindIn:
			return policyConditionIn
		case conditionKindNotIn:
			return policyConditionNotIn
		case conditionKindGreaterThan:
			return policyConditionGreaterThan
		case conditionKindAtLeast:
			return policyConditionAtLeast
		case conditionKindLessThan:
			return policyConditionLessThan
		case conditionKindAtMost:
			return policyConditionAtMost
		case conditionKindMatches:
			return policyConditionMatches
		case conditionKindAll:
			return policyConditionAll
		case conditionKindAny:
			return policyConditionAny
		case conditionKindNot:
			return policyConditionNot
		default:
			return policyConditionUnknown
		}
	case policySelectedCondition:
		return policyConditionCommandSelected
	case policyProvenanceCondition:
		return policyConditionContributedBy
	case policyGroupCondition:
		return variant.kind
	case policyNegatedCondition:
		return policyConditionNot
	default:
		return policyConditionUnknown
	}
}

func (c policyCondition) Destination() ValueID {
	switch variant := c.value.(type) {
	case policyStructuralCondition:
		return variant.structural.Destination()
	case policyProvenanceCondition:
		return variant.destination
	default:
		return ValueID(0)
	}
}

func (c policyCondition) Operands() []any {
	if variant, ok := c.value.(policyStructuralCondition); ok {
		return variant.structural.Operands()
	}
	return nil
}

func (c policyCondition) Pattern() string {
	if variant, ok := c.value.(policyStructuralCondition); ok {
		return variant.structural.Pattern()
	}
	return ""
}

func (c policyCondition) ProducerKinds() []ValueProducerKind {
	if variant, ok := c.value.(policyProvenanceCondition); ok {
		return append([]ValueProducerKind(nil), variant.producerKinds...)
	}
	return nil
}

func (c policyCondition) Children() []policyCondition {
	switch variant := c.value.(type) {
	case policyStructuralCondition:
		children := variant.structural.Children()
		result := make([]policyCondition, len(children))
		for index, child := range children {
			result[index] = policyCondition{
				value: policyStructuralCondition{
					structural: child,
				},
			}
		}
		return result
	case policyGroupCondition:
		return append([]policyCondition(nil), variant.children...)
	case policyNegatedCondition:
		return []policyCondition{variant.child}
	default:
		return nil
	}
}

func (c policyCondition) CanEvaluate() bool {
	if !c.Valid() {
		return false
	}
	return c.canEvaluateAdmitted()
}

func (c policyCondition) canEvaluateAdmitted() bool {
	switch variant := c.value.(type) {
	case policyStructuralCondition:
		return variant.structural.canEvaluateAdmitted()
	case policySelectedCondition, policyProvenanceCondition:
		return true
	case policyGroupCondition:
		for _, child := range variant.children {
			if !child.canEvaluateAdmitted() {
				return false
			}
		}
		return true
	case policyNegatedCondition:
		return variant.child.canEvaluateAdmitted()
	default:
		return false
	}
}

func (c policyCondition) Dependencies() []ValueID {
	if variant, ok := c.value.(policyStructuralCondition); ok {
		return variant.structural.Dependencies()
	}
	if !c.Valid() {
		return nil
	}
	seen := make(map[ValueID]struct{})
	var result []ValueID
	var visit func(policyCondition)
	visit = func(current policyCondition) {
		if id := current.Destination(); id.present() {
			if _, exists := seen[id]; !exists {
				seen[id] = struct{}{}
				result = append(result, id)
			}
		}
		for _, child := range current.Children() {
			visit(child)
		}
	}
	visit(c)
	return result
}

func validPolicyCode(code string) bool {
	if len(code) == 0 || len(code) > 64 {
		return false
	}
	segmentStart := true
	for i := range len(code) {
		c := code[i]
		switch {
		case c >= 'a' && c <= 'z', c >= '0' && c <= '9':
			segmentStart = false
		case c == '-':
			if segmentStart || i == len(code)-1 {
				return false
			}
			segmentStart = true
		default:
			return false
		}
	}
	return !segmentStart
}

func validAdvisoryContent(code string, severity NoticeSeverity, message string) bool {
	if !validPolicyCode(code) {
		return false
	}
	if !severity.valid() {
		return false
	}
	return strings.TrimSpace(message) != ""
}

func (m NoticeMatch) valid() bool {
	narrow := m.Severity != NoticeSeverityUnknown || string(m.Code) != "" || string(m.AdvisoryCode) != ""
	if m.All {
		return !narrow
	}
	if !narrow {
		return false
	}
	if m.Severity != NoticeSeverityUnknown && !m.Severity.valid() {
		return false
	}
	if string(m.AdvisoryCode) != "" && !validPolicyCode(string(m.AdvisoryCode)) {
		return false
	}
	return true
}

func (c policyCondition) snapshot() policyCondition {
	switch variant := c.value.(type) {
	case policyStructuralCondition:
		variant.structural = variant.structural.snapshot()
		c.value = variant
	case policyProvenanceCondition:
		variant.producerKinds = append([]ValueProducerKind(nil), variant.producerKinds...)
		c.value = variant
	case policyGroupCondition:
		variant.children = append([]policyCondition(nil), variant.children...)
		for i := range variant.children {
			variant.children[i] = variant.children[i].snapshot()
		}
		c.value = variant
	case policyNegatedCondition:
		variant.child = variant.child.snapshot()
		c.value = variant
	}
	return c
}

var (
	errRuleEvaluation     = errors.New("rule evaluation failed")
	errInvalidRuleResult  = errors.New("invalid rule result")
	errAdvisoryEvaluation = errors.New("advisory evaluation failed")
)

type ruleOutcomeKind uint8

const (
	ruleOutcomeInvalid ruleOutcomeKind = iota
	ruleOutcomeSatisfied
	ruleOutcomeViolated
	ruleOutcomeEvaluationFailed
	ruleOutcomeInvalidResult
	ruleOutcomeUpstreamBlocked
)

type violation struct {
	Kind    ruleViolationKind
	Origins []InputOriginID
}

func (v violation) clone() violation {
	v.Origins = append([]InputOriginID(nil), v.Origins...)
	return v
}

type ruleOutcome struct {
	Kind       ruleOutcomeKind
	Violations []violation
	Err        error
}

// These terminal outcomes have no violations or causes and are immutable by use.
// Each consumer receives a value copy; violation outcomes still own fresh slices.
var (
	//nolint:gochecknoglobals // Immutable-by-use scalar outcome.
	satisfiedRuleOutcome = ruleOutcome{
		Kind: ruleOutcomeSatisfied,
	}
	//nolint:gochecknoglobals // Immutable-by-use scalar outcome.
	upstreamBlockedRuleOutcome = ruleOutcome{
		Kind: ruleOutcomeUpstreamBlocked,
	}
)

func violatedRule(violations ...violation) ruleOutcome {
	copied := make([]violation, len(violations))
	for i, violation := range violations {
		copied[i] = violation.clone()
	}
	outcome := ruleOutcome{
		Kind:       ruleOutcomeViolated,
		Violations: copied,
	}
	return outcome
}

func ruleDiagnosticCount(outcome ruleOutcome) int {
	switch outcome.Kind {
	case ruleOutcomeSatisfied, ruleOutcomeUpstreamBlocked:
		return 0
	case ruleOutcomeViolated:
		return len(outcome.Violations)
	case ruleOutcomeEvaluationFailed, ruleOutcomeInvalidResult:
		return 1
	default:
		panic("invocation: invalid Rule outcome")
	}
}

type ruleEvaluation struct {
	Activation conditionOutcome
	Outcome    ruleOutcome
	Skipped    bool
}

type analysisAdvisoryEvaluationOutcome uint8

const (
	advisoryEvaluationUnknown analysisAdvisoryEvaluationOutcome = iota
	advisoryEvaluationNotMatched
	advisoryEvaluationMatched
	advisoryEvaluationBlocked
	advisoryEvaluationFailed
	advisoryEvaluationUnsupported
)

type advisoryEvaluation struct {
	Activation conditionOutcome
	Status     analysisAdvisoryEvaluationOutcome
	Err        error
}

type noticeSuppressionKey struct {
	Command CommandID
	Index   int
}

type noticeSuppressionEvaluation struct {
	Condition conditionOutcome
	Matched   bool
}

type advisoryNotice struct {
	AdvisoryID   advisoryID
	AdvisoryCode string
	Severity     uint8
	Message      string
	Reason       string
	Hint         string
	SuppressedBy []noticeSuppressionKey
}

type policyAnalysis struct {
	Rules                map[RuleID]ruleEvaluation
	Advisories           map[advisoryID]advisoryEvaluation
	Suppressions         map[noticeSuppressionKey]noticeSuppressionEvaluation
	Notices              []advisoryNotice
	RuleOrder            []RuleID
	AdvisoryOrder        []advisoryID
	RuleDiagnosticCounts map[RuleID]int
	AdvisoryDiagnostics  map[advisoryID]struct{}
	Blocked              bool
	Truncated            bool
	Unsupported          bool
	SuppressionComplete  bool
}

// analyzePolicy evaluates the operation-effective policy
// stream after grammar-profile selection has committed. Common declarations and
// declarations in the selected branch participate; inactive branch declarations
// are not evaluated and cannot contribute diagnostics or notices.
func analyzePolicy(ctx context.Context, operation *invocation, selection commandSelection, selectedProfiles map[CommandID]GrammarProfileID, values valueAnalysis) policyAnalysis {
	if operation == nil {
		panic("invocation: nil policy operation")
	}
	result := policyAnalysis{}
	suppressions := operation.analysis.model.NoticeSuppressionsForCommandsOrdered(selection.Path)
	applies := func(record noticeSuppressionRecord) bool {
		return grammarProfileApplies(selectedProfiles, record.command, record.profile)
	}
	result.SuppressionComplete = !slices.ContainsFunc(suppressions, applies)
	blocked := valueAnalysisHasBlockingIssue(values)
	if values.Unsupported || blocked {
		result.Unsupported = values.Unsupported
		result.Blocked = blocked
		return result
	}
	// Selected-path traversal establishes the observable command order. Each
	// detached command-scoped family can be position-sorted in place, avoiding a
	// second selected-record copy while preserving declaration order.

	var diagnostics int
	limit := operation.DiagnosticLimit()
	// Primary cancellation is a semantic frontier before each dependent policy
	// evaluation. Already-recorded results remain authoritative; no later
	// application callback or suppression condition starts after cancellation.
	for _, command := range selection.Path {
		rules := operation.analysis.model.RulesForCommand(command)
		compareRules := func(left, right ruleRecord) int { return cmp.Compare(left.meta.position, right.meta.position) }
		slices.SortStableFunc(rules, compareRules)
		for _, record := range rules {
			if ctx.Err() != nil {
				return result
			}
			if !grammarProfileApplies(selectedProfiles, record.command, record.meta.profile) {
				continue
			}
			evaluation := evaluateRuleRecord(ctx, operation, record, selection.Selected, values)
			if result.Rules == nil {
				result.Rules = make(map[RuleID]ruleEvaluation)
			}
			result.Rules[record.meta.id] = evaluation
			result.RuleOrder = append(result.RuleOrder, record.meta.id)
			if evaluation.Outcome.Kind == ruleOutcomeInvalid {
				result.Unsupported = true
				continue
			}
			needed := ruleDiagnosticCount(evaluation.Outcome)
			committed := needed
			if limit >= 0 && diagnostics+needed > limit {
				committed = max(limit-diagnostics, 0)
				result.Truncated = true
			}
			diagnostics += committed
			if committed != 0 {
				if result.RuleDiagnosticCounts == nil {
					result.RuleDiagnosticCounts = make(map[RuleID]int)
				}
				result.RuleDiagnosticCounts[record.meta.id] = committed
			}
			switch evaluation.Outcome.Kind {
			case ruleOutcomeViolated, ruleOutcomeEvaluationFailed, ruleOutcomeInvalidResult:
				result.Blocked = true
			case ruleOutcomeInvalid, ruleOutcomeSatisfied, ruleOutcomeUpstreamBlocked:
			}
			if result.Truncated {
				result.Blocked = true
				break
			}
		}
		if result.Blocked {
			break
		}
	}
	if result.Blocked {
		return result
	}
	if result.Unsupported {
		return result
	}
	if ctx.Err() != nil {
		return result
	}

	for _, command := range selection.Path {
		advisories := operation.analysis.model.AdvisoriesForCommand(command)
		compareAdvisories := func(left, right advisoryRecord) int { return cmp.Compare(left.meta.position, right.meta.position) }
		slices.SortStableFunc(advisories, compareAdvisories)
		for _, record := range advisories {
			if ctx.Err() != nil {
				return result
			}
			if !grammarProfileApplies(selectedProfiles, record.command, record.meta.profile) {
				continue
			}
			evaluation, notice := evaluateAdvisoryRecord(ctx, operation, record, values)
			if result.Advisories == nil {
				result.Advisories = make(map[advisoryID]advisoryEvaluation)
			}
			result.Advisories[record.meta.id] = evaluation
			result.AdvisoryOrder = append(result.AdvisoryOrder, record.meta.id)
			if evaluation.Status == advisoryEvaluationUnsupported {
				result.Unsupported = true
				continue
			}
			if evaluation.Status == advisoryEvaluationFailed {
				if limit >= 0 && diagnostics+1 > limit {
					result.Truncated = true
					result.Blocked = true
					return result
				}
				if result.AdvisoryDiagnostics == nil {
					result.AdvisoryDiagnostics = make(map[advisoryID]struct{})
				}
				result.AdvisoryDiagnostics[record.meta.id] = struct{}{}
				result.Blocked = true
				return result
			}
			if notice != nil {
				result.Notices = append(result.Notices, *notice)
			}
		}
	}
	if result.Unsupported {
		return result
	}
	if ctx.Err() != nil {
		return result
	}

	suppressionIndexes := make(map[CommandID]int)
	for _, record := range suppressions {
		if ctx.Err() != nil {
			return result
		}
		index := suppressionIndexes[record.command]
		suppressionIndexes[record.command] = index + 1
		if !grammarProfileApplies(selectedProfiles, record.command, record.profile) {
			continue
		}
		key := noticeSuppressionKey{
			Command: record.command,
			Index:   index,
		}
		outcome := evaluateCondition(record.condition, values)
		entry := noticeSuppressionEvaluation{
			Condition: outcome,
		}
		if result.Suppressions == nil {
			result.Suppressions = make(map[noticeSuppressionKey]noticeSuppressionEvaluation)
		}
		if outcome == conditionOutcomeUnsupported {
			result.Unsupported = true
			result.Suppressions[key] = entry
			continue
		}
		if outcome == conditionOutcomeSatisfied {
			entry.Matched = true
			for index := range result.Notices {
				if advisoryNoticeMatches(result.Notices[index], record.match) {
					result.Notices[index].SuppressedBy = append(result.Notices[index].SuppressedBy, key)
				}
			}
		}
		result.Suppressions[key] = entry
	}
	result.SuppressionComplete = !result.Unsupported
	return result
}

func valueAnalysisHasBlockingIssue(values valueAnalysis) bool {
	for _, issue := range values.Issues {
		if issue.Kind != valueIssueUnsupported && issue.Kind != valueIssueProducerBlocked {
			return true
		}
	}
	return false
}

func evaluateRuleRecord(ctx context.Context, operation *invocation, record ruleRecord, selected CommandID, values valueAnalysis) ruleEvaluation {
	definition := record.definition
	evaluation := ruleEvaluation{
		Activation: conditionOutcomeSatisfied,
	}
	if activation, ok := definition.Activation(); ok {
		evaluation.Activation = evaluatePolicyCondition(activation, values, record.command == selected)
		switch evaluation.Activation {
		case conditionOutcomeUnsatisfied:
			evaluation.Skipped = true
			evaluation.Outcome = satisfiedRuleOutcome
			return evaluation
		case conditionOutcomeBlocked:
			evaluation.Skipped = true
			evaluation.Outcome = upstreamBlockedRuleOutcome
			return evaluation
		case conditionOutcomeUnsupported:
			return evaluation
		case conditionOutcomeUnknown, conditionOutcomeSatisfied:
		}
	}
	if definition.Kind() != RuleCustom {
		evaluation.Outcome = evaluateBuiltinRule(definition, values)
		return evaluation
	}
	requirements := definition.dependencies
	if !values.requirementsReady(requirements) {
		evaluation.Outcome = upstreamBlockedRuleOutcome
		return evaluation
	}
	subjects := definition.subjects
	authorized := policyAuthorizedDestinations(subjects, requirements)
	configuration, ok := operation.analysis.configurationForDestinations(record.command, authorized, values.Destinations)
	if !ok {
		return evaluation
	}
	requireDependencyScope(operation.scope, operation.analysis.model)
	dependencies := values.dependencyView(operation.scope, operation.analysis.model, authorized)
	result, err := definition.Evaluate(ctx, configuration, dependencies)
	if err != nil {
		joinedErr := errors.Join(errRuleEvaluation, err)
		evaluation.Outcome = ruleOutcome{
			Kind: ruleOutcomeEvaluationFailed,
			Err:  joinedErr,
		}
		return evaluation
	}
	switch result := result.(type) {
	case ruleCheckResult:
		if bool(result) {
			evaluation.Outcome = satisfiedRuleOutcome
		} else {
			evaluation.Outcome = violatedRule(violation{
				Kind: ruleViolationInvalid,
			})
		}
	case ruleValidateResult:
		violations, ok := projectRuleViolations(operation, subjects, values, result)
		if !ok {
			evaluation.Outcome = ruleOutcome{
				Kind: ruleOutcomeInvalidResult,
				Err:  errInvalidRuleResult,
			}
			return evaluation
		}
		if len(violations) == 0 {
			evaluation.Outcome = satisfiedRuleOutcome
		} else {
			evaluation.Outcome = violatedRule(violations...)
		}
	default:
		evaluation.Outcome = ruleOutcome{
			Kind: ruleOutcomeInvalidResult,
			Err:  errInvalidRuleResult,
		}
	}
	return evaluation
}

func evaluateBuiltinRule(definition ruleDefinition, values valueAnalysis) ruleOutcome {
	subjects := definition.subjects
	states := make([]destinationResolution, len(subjects))
	for i, destination := range subjects {
		resolution, ok := values.Destinations[destination]
		if !ok {
			return ruleOutcome{}
		}
		states[i] = resolution
	}
	kind := definition.Kind()
	if kind == RuleRequire || kind == RuleForbid {
		if len(states) != 1 {
			return ruleOutcome{}
		}
		switch states[0].State {
		case destinationStateFailed, destinationStateBlocked:
			return upstreamBlockedRuleOutcome
		case destinationStateResolved:
			if kind == RuleRequire {
				return satisfiedRuleOutcome
			}
			ruleViolation := violation{
				Kind: ruleViolationInvalid,
			}
			return violatedRule(ruleViolation)
		case destinationStateAbsent, destinationStateInactive:
			if kind == RuleForbid {
				return satisfiedRuleOutcome
			}
			ruleViolation := violation{
				Kind: ruleViolationInvalid,
			}
			return violatedRule(ruleViolation)
		default:
			return ruleOutcome{}
		}
	}
	if isPresenceGroupRule(kind) {
		var present int
		for _, state := range states {
			switch state.State {
			case destinationStateResolved:
				present++
			case destinationStateAbsent, destinationStateInactive:
			case destinationStateFailed, destinationStateBlocked:
				return upstreamBlockedRuleOutcome
			default:
				return ruleOutcome{}
			}
		}
		var matched bool
		switch kind {
		case RuleExactlyOne:
			matched = present == 1
		case RuleAllOrNone:
			matched = present == 0 || present == len(states)
		case RuleAtMostOne:
			matched = present <= 1
		case RuleAtLeastOne:
			matched = present >= 1
		case RuleUnknown,
			RuleCustom,
			RuleRequire,
			RuleForbid,
			RuleNotEmpty,
			RuleIn,
			RuleNotIn,
			RuleEqual,
			RuleNotEqual,
			RuleBetween,
			RuleAtLeast,
			RuleAtMost,
			RuleGreaterThan,
			RuleLessThan,
			RuleMatch,
			RuleItemCount,
			RuleContains,
			RuleEachIn,
			RuleUnique,
			RuleEntryCount,
			RuleHasKeys,
			RuleKeysIn,
			RuleSubsetOf,
			RuleDisjoint,
			RuleKeysSubsetOf,
			RuleKeysDisjoint:
		}
		if matched {
			return satisfiedRuleOutcome
		}
		ruleViolation := violation{
			Kind: ruleViolationConflict,
		}
		return violatedRule(ruleViolation)
	}
	for _, state := range states {
		switch state.State {
		case destinationStateFailed, destinationStateBlocked:
			return upstreamBlockedRuleOutcome
		case destinationStateAbsent, destinationStateInactive:
			return satisfiedRuleOutcome
		case destinationStateResolved:
		default:
			return ruleOutcome{}
		}
	}
	if kind == RuleItemCount || kind == RuleEntryCount {
		if len(states) != 1 {
			return ruleOutcome{}
		}
		count := len(states[0].Elements)
		if kind == RuleEntryCount {
			count = len(states[0].Entries)
		}
		rangeValue := definition.Count()
		maximum, bounded := rangeValue.Maximum()
		meetsMinimum := count >= rangeValue.minimum
		meetsMaximum := !bounded || count <= maximum
		if meetsMinimum && meetsMaximum {
			return satisfiedRuleOutcome
		}
		ruleViolation := violation{
			Kind: ruleViolationInvalid,
		}
		return violatedRule(ruleViolation)
	}
	predicate, ok := definition.BuiltinPredicate()
	if !ok {
		return ruleOutcome{}
	}
	raw := make([]any, len(states))
	for i := range states {
		raw[i] = states[i].Value
	}
	if predicate(raw) {
		return satisfiedRuleOutcome
	}
	ruleViolation := violation{
		Kind: ruleViolationInvalid,
	}
	return violatedRule(ruleViolation)
}

func isPresenceGroupRule(kind RuleKind) bool {
	switch kind {
	case RuleExactlyOne,
		RuleAllOrNone,
		RuleAtMostOne,
		RuleAtLeastOne:
		return true
	default:
		return false
	}
}

func evaluateAdvisoryRecord(ctx context.Context, operation *invocation, record advisoryRecord, values valueAnalysis) (advisoryEvaluation, *advisoryNotice) {
	definition := record.definition
	evaluation := advisoryEvaluation{
		Activation: conditionOutcomeSatisfied,
	}
	var matched bool
	switch definition.Kind() {
	case AdvisoryKindAlways:
		matched = true
	case AdvisoryKindConditional:
		condition, ok := definition.Activation()
		if !ok {
			evaluation.Status = advisoryEvaluationUnsupported
			return evaluation, nil
		}
		evaluation.Activation = evaluateCondition(condition, values)
		switch evaluation.Activation {
		case conditionOutcomeSatisfied:
			matched = true
		case conditionOutcomeUnsatisfied:
			evaluation.Status = advisoryEvaluationNotMatched
			return evaluation, nil
		case conditionOutcomeBlocked:
			evaluation.Status = advisoryEvaluationBlocked
			return evaluation, nil
		default:
			evaluation.Status = advisoryEvaluationUnsupported
			return evaluation, nil
		}
	case AdvisoryKindDetector:
		requirements := definition.dependencies()
		if !values.requirementsReady(requirements) {
			evaluation.Status = advisoryEvaluationBlocked
			return evaluation, nil
		}
		authorized := policyAuthorizedDestinations(definition.subjects, requirements)
		configuration, ok := operation.analysis.configurationForDestinations(record.command, authorized, values.Destinations)
		if !ok {
			evaluation.Status = advisoryEvaluationUnsupported
			return evaluation, nil
		}
		requireDependencyScope(operation.scope, operation.analysis.model)
		dependencies := values.dependencyView(operation.scope, operation.analysis.model, authorized)
		var err error
		matched, err = definition.Evaluate(ctx, configuration, dependencies)
		if err != nil {
			evaluation.Status = advisoryEvaluationFailed
			evaluation.Err = errors.Join(errAdvisoryEvaluation, err)
			return evaluation, nil
		}
	default:
		evaluation.Status = advisoryEvaluationUnsupported
		return evaluation, nil
	}
	if !matched {
		evaluation.Status = advisoryEvaluationNotMatched
		return evaluation, nil
	}
	evaluation.Status = advisoryEvaluationMatched
	notice := &advisoryNotice{
		AdvisoryID:   record.meta.id,
		AdvisoryCode: definition.code,
		Severity:     definition.severity,
		Message:      definition.message,
		Reason:       definition.reason,
		Hint:         definition.hint,
	}
	return evaluation, notice
}

func policyAuthorizedDestinations(subjects []ValueID, dependencies []dependencyRequirement) []ValueID {
	result := make([]ValueID, 0, len(subjects)+len(dependencies))
	seen := make(map[ValueID]struct{}, len(subjects)+len(dependencies))
	appendID := func(id ValueID) {
		if _, ok := seen[id]; ok {
			return
		}
		seen[id] = struct{}{}
		result = append(result, id)
	}
	for _, id := range subjects {
		appendID(id)
	}
	for _, dependency := range dependencies {
		appendID(dependency.destination)
	}
	return result
}

func projectRuleViolations(operation *invocation, subjects []ValueID, values valueAnalysis, source []ruleViolation) ([]violation, bool) {
	allowed := make(map[uint32]InputOriginID)
	for _, subject := range subjects {
		resolution, ok := values.Destinations[subject]
		if !ok {
			continue
		}
		for _, candidateID := range resolution.Candidates {
			candidate, ok := values.Candidates[candidateID]
			if !ok {
				continue
			}
			collectAuthorizedOrigins(allowed, candidate.Meta.Origins)
			for _, component := range candidate.Elements {
				collectAuthorizedOrigins(allowed, component.Origins)
			}
			for _, entry := range candidate.Entries {
				collectAuthorizedOrigins(allowed, entry.Key.Origins)
				collectAuthorizedOrigins(allowed, entry.Value.Origins)
			}
		}
		for _, producer := range resolution.Producers {
			collectAuthorizedOrigins(allowed, producer.Origins)
		}
	}

	result := make([]violation, len(source))
	for index, item := range source {
		var kind ruleViolationKind
		switch item.Kind {
		case ruleViolationInvalid:
			kind = ruleViolationInvalid
		case ruleViolationConflict:
			kind = ruleViolationConflict
		case ruleViolationDuplicate:
			kind = ruleViolationDuplicate
		default:
			return nil, false
		}
		if kind == ruleViolationDuplicate && len(item.Origins) != 2 {
			return nil, false
		}
		origins := make([]InputOriginID, len(item.Origins))
		seen := make(map[InputOriginID]struct{}, len(item.Origins))
		for i, raw := range item.Origins {
			origin, ok := allowed[raw]
			if !ok {
				return nil, false
			}
			if _, duplicate := seen[origin]; duplicate {
				return nil, false
			}
			if _, ok := operation.Origin(origin); !ok {
				return nil, false
			}
			seen[origin] = struct{}{}
			origins[i] = origin
		}
		result[index] = violation{
			Kind:    kind,
			Origins: origins,
		}
	}
	return result, true
}

func collectAuthorizedOrigins(target map[uint32]InputOriginID, origins []InputOriginID) {
	for _, origin := range origins {
		if origin.present() {
			target[origin.value] = origin
		}
	}
}

func advisoryNoticeMatches(notice advisoryNotice, match noticeMatch) bool {
	if match.All {
		return true
	}
	if match.Severity != 0 && notice.Severity != match.Severity {
		return false
	}
	if match.Code != "" && match.Code != "advisory" {
		return false
	}
	if match.AdvisoryCode != "" && notice.AdvisoryCode != match.AdvisoryCode {
		return false
	}
	return true
}

func policyRuleDiagnostic(model *model, id RuleID, definition ruleDefinition, violation violation) (Diagnostic, error) {
	diagnostic, err := policyRuleFailureDiagnostic(model, id, DiagnosticRuleViolation, definition)
	if err != nil {
		return Diagnostic{}, err
	}
	diagnostic.Rule.ViolationKind = policyViolationKind(violation.Kind)
	diagnostic.Origins = make([]InputOriginID, len(violation.Origins))
	copy(diagnostic.Origins, violation.Origins)
	return diagnostic, nil
}

func policyRuleFailureDiagnostic(model *model, id RuleID, code DiagnosticCode, definition ruleDefinition) (Diagnostic, error) {
	rule, err := model.projectRuleFailure(id, definition)
	if err != nil {
		return Diagnostic{}, err
	}
	record, ok := model.Rule(id)
	if !ok {
		return Diagnostic{}, errInvalidModelTopology
	}
	path := model.pathNames(record.command)
	diagnostic := Diagnostic{
		Code:        code,
		Rule:        &rule,
		Command:     record.command,
		CommandPath: path,
	}
	if len(rule.Subjects) == 1 {
		diagnostic.Subject = model.destinationSubject(rule.Subjects[0])
	}
	return diagnostic, nil
}

func policyViolationKind(kind ruleViolationKind) ViolationKind {
	switch kind {
	case ruleViolationInvalid:
		return ViolationInvalid
	case ruleViolationConflict:
		return ViolationConflict
	case ruleViolationDuplicate:
		return ViolationDuplicate
	default:
		return ViolationUnknown
	}
}

func policyDiagnosticFailure(operation *invocation, diagnostics []Diagnostic, truncated bool, cause error) error {
	payload := operation.analysis.diagnosticPayload(operation, truncated)
	payload.Diagnostics = make([]diagnostic, len(diagnostics))
	for i, item := range diagnostics {
		origins := make([]originID, len(item.Origins))
		for j, sourceOrigin := range item.Origins {
			origins[j] = originID(sourceOrigin.value)
		}
		ruleFailure := diagnosticProjectRuleFailure(item.Rule)
		commandPath := slices.Clone(item.CommandPath)
		payload.Diagnostics[i] = diagnostic{
			Code:         string(item.Code),
			Rule:         ruleFailure,
			AdvisoryCode: string(item.AdvisoryCode),
			Subject:      item.Subject,
			Command:      item.Command,
			CommandPath:  commandPath,
			Origins:      origins,
		}
	}
	return retainDiagnosticFailure(payload, cause)
}

package cli

import (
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
			definition := acceptAdvisory(advisoryValue.advisory, advisorySubjects[index], payload)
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

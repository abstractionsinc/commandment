package cli

import (
	"cmp"
	"regexp"
	"slices"
)

// conditionOutcome is operation-local evaluation state. Blocked means the
// condition's truth cannot be selected because an upstream destination failed
// or was blocked; unsupported means this candidate cannot preserve an exact
// typed leaf relationship from the compiled application view.
type conditionOutcome uint8

const (
	conditionOutcomeUnknown conditionOutcome = iota
	conditionOutcomeSatisfied
	conditionOutcomeUnsatisfied
	conditionOutcomeBlocked
	conditionOutcomeUnsupported
)

func evaluateCondition(condition condition, values valueAnalysis) conditionOutcome {
	if !condition.CanEvaluate() {
		return conditionOutcomeUnsupported
	}
	return evaluateAdmittedCondition(condition, values)
}

func evaluateAdmittedCondition(condition condition, values valueAnalysis) conditionOutcome {
	switch condition.Kind() {
	case conditionKindResolved:
		destination := condition.Destination()
		return destinationConditionState(destination, values, nil)
	case conditionKindEqual,
		conditionKindNotEqual,
		conditionKindIn,
		conditionKindNotIn,
		conditionKindGreaterThan,
		conditionKindAtLeast,
		conditionKindLessThan,
		conditionKindAtMost,
		conditionKindMatches:
		destination := condition.Destination()
		predicate := condition.resolvedPredicate()
		return destinationConditionState(destination, values, predicate)
	case conditionKindAll:
		var blocked bool
		for _, child := range condition.Children() {
			outcome := evaluateAdmittedCondition(child, values)
			switch outcome {
			case conditionOutcomeUnsatisfied:
				return conditionOutcomeUnsatisfied
			case conditionOutcomeBlocked:
				blocked = true
			case conditionOutcomeUnsupported:
				return conditionOutcomeUnsupported
			case conditionOutcomeSatisfied:
			default:
				return conditionOutcomeUnsupported
			}
		}
		if blocked {
			return conditionOutcomeBlocked
		}
		return conditionOutcomeSatisfied
	case conditionKindAny:
		var blocked bool
		for _, child := range condition.Children() {
			outcome := evaluateAdmittedCondition(child, values)
			switch outcome {
			case conditionOutcomeSatisfied:
				return conditionOutcomeSatisfied
			case conditionOutcomeBlocked:
				blocked = true
			case conditionOutcomeUnsupported:
				return conditionOutcomeUnsupported
			case conditionOutcomeUnsatisfied:
			default:
				return conditionOutcomeUnsupported
			}
		}
		if blocked {
			return conditionOutcomeBlocked
		}
		return conditionOutcomeUnsatisfied
	case conditionKindNot:
		children := condition.Children()
		switch evaluateAdmittedCondition(children[0], values) {
		case conditionOutcomeSatisfied:
			return conditionOutcomeUnsatisfied
		case conditionOutcomeUnsatisfied:
			return conditionOutcomeSatisfied
		case conditionOutcomeBlocked:
			return conditionOutcomeBlocked
		default:
			return conditionOutcomeUnsupported
		}
	default:
		return conditionOutcomeUnsupported
	}
}

func evaluatePolicyCondition(condition policyCondition, values valueAnalysis, commandSelected bool) conditionOutcome {
	if !condition.CanEvaluate() {
		return conditionOutcomeUnsupported
	}
	return evaluateAdmittedPolicyCondition(condition, values, commandSelected)
}

func evaluateAdmittedPolicyCondition(condition policyCondition, values valueAnalysis, commandSelected bool) conditionOutcome {
	switch condition.Kind() {
	case policyConditionResolved:
		destination := condition.Destination()
		return destinationConditionState(destination, values, nil)
	case policyConditionCommandSelected:
		if commandSelected {
			return conditionOutcomeSatisfied
		}
		return conditionOutcomeUnsatisfied
	case policyConditionContributedBy:
		resolution, ok := values.Destinations[condition.Destination()]
		if !ok {
			return conditionOutcomeUnsupported
		}
		switch resolution.State {
		case destinationStateResolved:
			producerKinds := condition.ProducerKinds()
			accepted := make(map[ValueProducerKind]struct{}, len(producerKinds))
			for _, producerKind := range producerKinds {
				accepted[producerKind] = struct{}{}
			}
			for _, candidateID := range resolution.Contributors {
				candidate, exists := values.Candidates[candidateID]
				if !exists {
					return conditionOutcomeUnsupported
				}
				if _, matches := accepted[candidate.Meta.ProducerKind]; matches {
					return conditionOutcomeSatisfied
				}
			}
			return conditionOutcomeUnsatisfied
		case destinationStateFailed, destinationStateBlocked:
			return conditionOutcomeBlocked
		case destinationStateAbsent, destinationStateInactive:
			return conditionOutcomeUnsatisfied
		default:
			return conditionOutcomeUnsupported
		}
	case policyConditionEqual,
		policyConditionNotEqual,
		policyConditionIn,
		policyConditionNotIn,
		policyConditionGreaterThan,
		policyConditionAtLeast,
		policyConditionLessThan,
		policyConditionAtMost,
		policyConditionMatches:
		destination := condition.Destination()
		variant, ok := condition.value.(policyStructuralCondition)
		if !ok {
			return conditionOutcomeUnsupported
		}
		predicate := variant.structural.resolvedPredicate()
		return destinationConditionState(destination, values, predicate)
	case policyConditionAll:
		var blocked bool
		for _, child := range condition.Children() {
			outcome := evaluateAdmittedPolicyCondition(child, values, commandSelected)
			switch outcome {
			case conditionOutcomeUnsatisfied:
				return conditionOutcomeUnsatisfied
			case conditionOutcomeBlocked:
				blocked = true
			case conditionOutcomeUnsupported:
				return conditionOutcomeUnsupported
			case conditionOutcomeSatisfied:
			default:
				return conditionOutcomeUnsupported
			}
		}
		if blocked {
			return conditionOutcomeBlocked
		}
		return conditionOutcomeSatisfied
	case policyConditionAny:
		var blocked bool
		for _, child := range condition.Children() {
			outcome := evaluateAdmittedPolicyCondition(child, values, commandSelected)
			switch outcome {
			case conditionOutcomeSatisfied:
				return conditionOutcomeSatisfied
			case conditionOutcomeBlocked:
				blocked = true
			case conditionOutcomeUnsupported:
				return conditionOutcomeUnsupported
			case conditionOutcomeUnsatisfied:
			default:
				return conditionOutcomeUnsupported
			}
		}
		if blocked {
			return conditionOutcomeBlocked
		}
		return conditionOutcomeUnsatisfied
	case policyConditionNot:
		children := condition.Children()
		switch evaluateAdmittedPolicyCondition(children[0], values, commandSelected) {
		case conditionOutcomeSatisfied:
			return conditionOutcomeUnsatisfied
		case conditionOutcomeUnsatisfied:
			return conditionOutcomeSatisfied
		case conditionOutcomeBlocked:
			return conditionOutcomeBlocked
		default:
			return conditionOutcomeUnsupported
		}
	default:
		return conditionOutcomeUnsupported
	}
}

func destinationConditionState(destination ValueID, values valueAnalysis, predicate func(any) bool) conditionOutcome {
	resolution, ok := values.Destinations[destination]
	if !ok {
		return conditionOutcomeUnsupported
	}
	switch resolution.State {
	case destinationStateResolved:
		if predicate == nil || predicate(resolution.Value) {
			return conditionOutcomeSatisfied
		}
		return conditionOutcomeUnsatisfied
	case destinationStateAbsent, destinationStateInactive:
		return conditionOutcomeUnsatisfied
	case destinationStateFailed, destinationStateBlocked:
		return conditionOutcomeBlocked
	default:
		return conditionOutcomeUnsupported
	}
}

// Condition is an inert immutable structural expression over declared semantic state. Constructing
// or combining it commits no policy; ownership, dependencies, and phase legality are validated when
// it is consumed.
type Condition struct {
	state *conditionState
}

type conditionKind uint8

const (
	conditionUnknown conditionKind = iota
	conditionResolved
	conditionEqual
	conditionNotEqual
	conditionIn
	conditionNotIn
	conditionGreaterThan
	conditionAtLeast
	conditionLessThan
	conditionAtMost
	conditionMatches
	conditionAll
	conditionAny
	conditionNot
)

type conditionState struct {
	kind        conditionKind
	owner       *draftIdentity
	destination destinationIdentity
	operands    []any
	pattern     string
	children    []*conditionState
	predicate   func(any) bool
	ordered     orderedProofAuthority
	valid       bool
}

// RuleCondition is an activation expression for Rule authoring.
type RuleCondition interface {
	ruleCondition()
}

func (Condition) ruleCondition() {}

type validationRuleCondition struct{ state *ruleConditionState }

func (validationRuleCondition) ruleCondition() {}

// Conditions constructs inert structural conditions for its owning declaration scope. The surface
// is callback-scoped: its zero value has no valid owner, and retained, concurrent, post-callback,
// or cross-scope use is builder lifecycle misuse.
type Conditions struct {
	session *declarationSession
	profile grammarProfileCaseRef
}

// Resolved returns a condition that is true when destination has resolved semantic state.
func (c Conditions) Resolved[C, T any](destination destinationLike[C, T]) Condition {
	return stageConditionLeaf(c.session, conditionResolved, destination)
}

// Equal returns a condition comparing destination with value for equality.
func (c Conditions) Equal[C any, T comparable](destination destinationLike[C, T], value T) Condition {
	matches := func(observed T) bool { return observed == value }
	leaf := stageConditionLeaf(c.session, conditionEqual, destination, value)
	return conditionWithPredicate(leaf, matches)
}

// NotEqual returns a condition comparing destination with value for inequality.
func (c Conditions) NotEqual[C any, T comparable](destination destinationLike[C, T], value T) Condition {
	matches := func(observed T) bool { return observed != value }
	leaf := stageConditionLeaf(c.session, conditionNotEqual, destination, value)
	return conditionWithPredicate(leaf, matches)
}

// In returns a condition that matches when destination equals one of values.
func (c Conditions) In[C any, T comparable](destination destinationLike[C, T], values ...T) Condition {
	owned := append([]T(nil), values...)
	leaf := stageConditionLeaf(c.session, conditionIn, destination, owned...)
	matches := func(observed T) bool {
		return slices.Contains(owned, observed)
	}
	return conditionWithPredicate(leaf, matches)
}

// NotIn returns a condition that matches when destination equals none of values.
func (c Conditions) NotIn[C any, T comparable](destination destinationLike[C, T], values ...T) Condition {
	owned := append([]T(nil), values...)
	leaf := stageConditionLeaf(c.session, conditionNotIn, destination, owned...)
	matches := func(observed T) bool {
		return !slices.Contains(owned, observed)
	}
	return conditionWithPredicate(leaf, matches)
}

// GreaterThan returns an ordered condition requiring destination to be greater than value.
func (c Conditions) GreaterThan[C any, T cmp.Ordered](destination destinationLike[C, T], value T) Condition {
	matches := func(observed T) bool { return observed > value }
	leaf := stageConditionLeaf(c.session, conditionGreaterThan, destination, value)
	return conditionWithOrderedPredicate(leaf, matches)
}

// AtLeast returns an ordered condition requiring destination to be greater than or equal to value.
func (c Conditions) AtLeast[C any, T cmp.Ordered](destination destinationLike[C, T], value T) Condition {
	matches := func(observed T) bool { return observed >= value }
	leaf := stageConditionLeaf(c.session, conditionAtLeast, destination, value)
	return conditionWithOrderedPredicate(leaf, matches)
}

// LessThan returns an ordered condition requiring destination to be less than value.
func (c Conditions) LessThan[C any, T cmp.Ordered](destination destinationLike[C, T], value T) Condition {
	matches := func(observed T) bool { return observed < value }
	leaf := stageConditionLeaf(c.session, conditionLessThan, destination, value)
	return conditionWithOrderedPredicate(leaf, matches)
}

// AtMost returns an ordered condition requiring destination to be less than or equal to value.
func (c Conditions) AtMost[C any, T cmp.Ordered](destination destinationLike[C, T], value T) Condition {
	matches := func(observed T) bool { return observed <= value }
	leaf := stageConditionLeaf(c.session, conditionAtMost, destination, value)
	return conditionWithOrderedPredicate(leaf, matches)
}

// Matches returns a string condition using Go regular-expression semantics; an invalid pattern
// makes the declaration invalid when consumed.
func (c Conditions) Matches[C any](destination destinationLike[C, string], pattern string) Condition {
	condition := stageConditionLeaf(c.session, conditionMatches, destination)
	if condition.state != nil {
		condition.state.pattern = pattern
		compiled, err := regexp.Compile(pattern)
		if err != nil {
			condition.state.valid = false
		} else {
			condition.state.predicate = func(value any) bool {
				observed, ok := value.(string)
				return ok && compiled.MatchString(observed)
			}
		}
	}
	return condition
}

// All returns the logical conjunction of the supplied conditions.
func (c Conditions) All(first Condition, rest ...Condition) Condition {
	return stageConditionGroup(c.session, conditionAll, first, rest...)
}

// Any returns the logical disjunction of the supplied conditions.
func (c Conditions) Any(first Condition, rest ...Condition) Condition {
	return stageConditionGroup(c.session, conditionAny, first, rest...)
}

// Not returns the logical negation of condition.
func (c Conditions) Not(condition Condition) Condition {
	return stageConditionGroup(c.session, conditionNot, condition)
}

func stageConditionLeaf[C, T any](owner *declarationSession, kind conditionKind, destination destinationLike[C, T], operands ...T) Condition {
	state := &conditionState{
		kind: kind,
	}
	if owner == nil {
		panicBuilderMisuse()
	}
	if destination == nil {
		condition := Condition{
			state: state,
		}
		return condition
	}
	rawDestination := destination.destinationHandle()
	owner.useCondition(func(draft *declarationDraft) {
		state.owner = draft.identity
		state.destination, state.valid = draft.captureDestination(rawDestination)
	})
	state.operands = make([]any, len(operands))
	for index := range operands {
		state.operands[index] = operands[index]
	}
	condition := Condition{
		state: state,
	}
	return condition
}

func conditionWithPredicate[T any](condition Condition, predicate func(T) bool) Condition {
	if condition.state != nil && predicate != nil {
		condition.state.ordered = builtinProofAuthority[T]()
		condition.state.predicate = func(value any) bool {
			typed, ok := value.(T)
			return ok && predicate(typed)
		}
	}
	return condition
}

func conditionWithOrderedPredicate[T cmp.Ordered](condition Condition, predicate func(T) bool) Condition {
	condition = conditionWithPredicate(condition, predicate)
	if condition.state != nil {
		condition.state.ordered = orderedProofWitness[T]
	}
	return condition
}

func stageConditionGroup(owner *declarationSession, kind conditionKind, first Condition, rest ...Condition) Condition {
	state := &conditionState{
		kind: kind,
	}
	if owner == nil {
		panicBuilderMisuse()
	}
	owner.useCondition(func(draft *declarationDraft) {
		state.owner = draft.identity
	})
	state.valid = state.owner != nil
	conditions := make([]Condition, 0, len(rest)+1)
	conditions = append(conditions, first)
	conditions = append(conditions, rest...)
	if kind == conditionNot && len(conditions) != 1 {
		state.valid = false
	}
	state.children = make([]*conditionState, len(conditions))
	for index, condition := range conditions {
		state.children[index] = condition.state
		if !condition.state.validFor(state.owner) {
			state.valid = false
		}
	}
	returnedCondition := Condition{
		state: state,
	}
	return returnedCondition
}

func (s *conditionState) validFor(owner *draftIdentity) bool {
	if s == nil {
		return false
	}
	if !s.valid {
		return false
	}
	if owner == nil {
		return false
	}
	return s.owner == owner
}

type authoringConditionTarget interface {
	authoringConditionTarget()
}

type authoringCommandConditionTarget struct {
	reference commandRef
}

type authoringFlagConditionTarget struct {
	reference flagRef
}

type authoringArgumentFormConditionTarget struct {
	reference argumentFormDraftRef
}

type authoringArgumentTermConditionTarget struct {
	reference argumentTermDraftRef
}

func (authoringCommandConditionTarget) authoringConditionTarget() {}

func (authoringFlagConditionTarget) authoringConditionTarget() {}

func (authoringArgumentFormConditionTarget) authoringConditionTarget() {}

func (authoringArgumentTermConditionTarget) authoringConditionTarget() {}

func stageConditionPolicy(session *declarationSession, profile grammarProfileCaseRef, target authoringConditionTarget, effect ConditionEffect, condition Condition) {
	if session == nil {
		panicBuilderMisuse()
	}

	session.use(func(draft *declarationDraft, command commandRef) {
		valid := condition.state.validFor(draft.identity)
		if valid {
			switch target := target.(type) {
			case authoringCommandConditionTarget:
				valid = target.reference.ownedBy(draft.identity)
			case authoringFlagConditionTarget:
				valid = target.reference.ownedBy(draft.identity)
			case authoringArgumentFormConditionTarget:
				valid = target.reference.ownedBy(draft.identity)
			case authoringArgumentTermConditionTarget:
				valid = target.reference.ownedBy(draft.identity)
			default:
				valid = false
			}
		}

		if !profile.valid() {
			switch target := target.(type) {
			case authoringFlagConditionTarget:
				if record, ok := draft.flags.resolve(draft, target.reference); ok {
					profile = record.profile
				}
			case authoringArgumentFormConditionTarget:
				if record, ok := draft.argumentForms.resolve(draft, target.reference); ok {
					profile = record.profile
				}
			case authoringArgumentTermConditionTarget:
				if record, ok := draft.argumentTerms.resolve(draft, target.reference); ok {
					profile = record.profile
				}
			}
		}

		position := draft.nextPosition()
		record := conditionPolicyDraft{
			position:  position,
			command:   command,
			profile:   profile,
			target:    target,
			effect:    effect,
			condition: condition,
			valid:     valid,
		}
		draft.conditionPolicies.append(draft, record)
	})
}

func stageAvailabilityCondition(session *declarationSession, profile grammarProfileCaseRef, target authoringConditionTarget, condition Condition) {
	stageConditionPolicy(session, profile, target, ConditionEffectAvailability, condition)
}

func stageVisibilityCondition(session *declarationSession, profile grammarProfileCaseRef, target authoringConditionTarget, condition Condition) {
	stageConditionPolicy(session, profile, target, ConditionEffectVisibility, condition)
}

func (s *staticAcceptance) stageConditions() error {
	for index := range len(s.plan.records) {
		record := s.plan.records[index]
		if record.kind != declarationRecordCommand {
			continue
		}
		value := s.plan.draft.commands.entries[record.familyIndex].value
		if value.defaults.state != commandDefaultConditional {
			continue
		}
		defaultRef := s.slots[index].defaultRef
		if !defaultRef.id.present() {
			panic("cli: conditional command default identity is unavailable")
		}
		condition, valid := prepareCondition(value.defaults.condition, s)
		if !valid {
			return errStaticDeclarationRejected
		}
		position := s.plan.positionFor(index)
		s.candidate.DefaultCondition(defaultRef, condition, position)
	}
	for index := range len(s.plan.records) {
		record := s.plan.records[index]
		if record.kind != declarationRecordConditionPolicy {
			continue
		}
		policy := s.plan.draft.conditionPolicies.entries[record.familyIndex].value
		condition, valid := prepareCondition(policy.condition, s)
		if !valid {
			return errStaticDeclarationRejected
		}
		position := s.plan.positionFor(index)
		conditionPolicyIndex := s.candidate.ConditionPolicyCount()
		targetIndex, indexed := s.plan.conditionTargetIndex(policy.target)
		if !indexed {
			return errStaticDeclarationRejected
		}
		switch policy.target.(type) {
		case authoringCommandConditionTarget:
			command := s.mustCommand(targetIndex)
			s.candidate.CommandCondition(command, policy.effect, condition, position)
		case authoringFlagConditionTarget:
			slot := s.mustSlot(targetIndex)
			if !slot.flag.id.present() {
				panic("cli: condition target flag identity is unavailable")
			}
			s.candidate.FlagCondition(slot.flag, policy.effect, condition, position)
		case authoringArgumentFormConditionTarget:
			slot := s.mustSlot(targetIndex)
			if !slot.argumentForm.id.present() {
				panic("cli: condition target argument-form identity is unavailable")
			}
			s.candidate.ArgumentFormCondition(slot.argumentForm, policy.effect, condition, position)
		case authoringArgumentTermConditionTarget:
			slot := s.mustSlot(targetIndex)
			if !slot.argumentTerm.id.present() {
				panic("cli: condition target argument-term identity is unavailable")
			}
			s.candidate.ArgumentTermCondition(slot.argumentTerm, policy.effect, condition, position)
		default:
			return errStaticDeclarationRejected
		}
		if profile, profiled := s.profileForIndex(record.profileIndex); profiled {
			s.candidate.ConditionPolicyProfile(conditionPolicyIndex, profile, position)
		}
	}
	return nil
}

// semanticConditionKind identifies one immutable structured condition expression kind.
// Public projection owns its own detached ConditionExpression representation.
type semanticConditionKind uint8

const (
	conditionKindUnknown semanticConditionKind = iota
	conditionKindResolved
	conditionKindEqual
	conditionKindNotEqual
	conditionKindIn
	conditionKindNotIn
	conditionKindGreaterThan
	conditionKindAtLeast
	conditionKindLessThan
	conditionKindAtMost
	conditionKindMatches
	conditionKindAll
	conditionKindAny
	conditionKindNot
)

func (k semanticConditionKind) comparison() bool {
	switch k {
	case conditionKindEqual, conditionKindNotEqual, conditionKindGreaterThan, conditionKindAtLeast, conditionKindLessThan, conditionKindAtMost:
		return true
	default:
		return false
	}
}

// condition is one accepted immutable structural expression. Each payload
// contains only the values meaningful for that expression family; the loose
// public authoring draft stays separate so malformed declarations can reject.
type condition struct {
	value conditionVariant
}

type conditionVariant interface{ conditionVariant() }

type resolvedConditionValue struct {
	destination ValueID
}

type comparisonConditionValue struct {
	kind        semanticConditionKind
	destination ValueID
	operand     any
	predicate   func(any) bool
	ordered     orderedProofAuthority
}

type membershipConditionValue struct {
	ordered     orderedProofAuthority
	kind        semanticConditionKind
	destination ValueID
	operands    []any
	predicate   func(any) bool
}

type patternConditionValue struct {
	destination ValueID
	pattern     string
	predicate   func(any) bool
}

type conditionGroupValue struct {
	kind     semanticConditionKind
	children []condition
}

type negatedConditionValue struct {
	child condition
}

func (resolvedConditionValue) conditionVariant()   {}
func (comparisonConditionValue) conditionVariant() {}
func (membershipConditionValue) conditionVariant() {}
func (patternConditionValue) conditionVariant()    {}
func (conditionGroupValue) conditionVariant()      {}
func (negatedConditionValue) conditionVariant()    {}

func acceptResolvedCondition(destination ValueID) condition {
	value := resolvedConditionValue{
		destination: destination,
	}
	accepted := condition{
		value: value,
	}
	return mustCondition(accepted)
}

func acceptComparisonCondition(kind semanticConditionKind, destination ValueID, operands []any, predicate func(any) bool, ordered orderedProofAuthority) condition {
	if len(operands) != 1 {
		panic("semantic: invalid condition")
	}
	value := comparisonConditionValue{
		kind:        kind,
		destination: destination,
		operand:     operands[0],
		predicate:   predicate,
		ordered:     ordered,
	}
	accepted := condition{
		value: value,
	}
	return mustCondition(accepted)
}

func acceptMembershipCondition(kind semanticConditionKind, destination ValueID, operands []any, predicate func(any) bool, ordered orderedProofAuthority) condition {
	value := membershipConditionValue{
		ordered:     ordered,
		kind:        kind,
		destination: destination,
		operands:    append([]any(nil), operands...),
		predicate:   predicate,
	}
	accepted := condition{
		value: value,
	}
	return mustCondition(accepted)
}

func acceptPatternCondition(destination ValueID, pattern string, predicate func(any) bool) condition {
	value := patternConditionValue{
		destination: destination,
		pattern:     pattern,
		predicate:   predicate,
	}
	accepted := condition{
		value: value,
	}
	return mustCondition(accepted)
}

func acceptConditionGroup(kind semanticConditionKind, children []condition) condition {
	value := conditionGroupValue{
		kind:     kind,
		children: append([]condition(nil), children...),
	}
	accepted := condition{
		value: value,
	}
	return mustCondition(accepted)
}

func acceptNegatedCondition(children []condition) condition {
	if len(children) != 1 {
		panic("semantic: invalid condition")
	}
	value := negatedConditionValue{
		child: children[0],
	}
	accepted := condition{
		value: value,
	}
	return mustCondition(accepted)
}

func mustCondition(value condition) condition {
	if !value.Valid() {
		panic("semantic: invalid condition")
	}
	return value
}

func (v condition) Valid() bool {
	switch variant := v.value.(type) {
	case resolvedConditionValue:
		return variant.destination.present()
	case comparisonConditionValue:
		if !variant.destination.present() {
			return false
		}
		return variant.kind.comparison()
	case membershipConditionValue:
		if !variant.destination.present() {
			return false
		}
		return variant.kind == conditionKindIn || variant.kind == conditionKindNotIn
	case patternConditionValue:
		return variant.destination.present()
	case conditionGroupValue:
		if variant.kind != conditionKindAll && variant.kind != conditionKindAny {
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
	case negatedConditionValue:
		return variant.child.Valid()
	default:
		return false
	}
}

func (v condition) Kind() semanticConditionKind {
	switch variant := v.value.(type) {
	case resolvedConditionValue:
		return conditionKindResolved
	case comparisonConditionValue:
		return variant.kind
	case membershipConditionValue:
		return variant.kind
	case patternConditionValue:
		return conditionKindMatches
	case conditionGroupValue:
		return variant.kind
	case negatedConditionValue:
		return conditionKindNot
	default:
		return conditionKindUnknown
	}
}

func (v condition) Destination() ValueID {
	switch variant := v.value.(type) {
	case resolvedConditionValue:
		return variant.destination
	case comparisonConditionValue:
		return variant.destination
	case membershipConditionValue:
		return variant.destination
	case patternConditionValue:
		return variant.destination
	default:
		return ValueID(0)
	}
}

func (v condition) Operands() []any {
	switch variant := v.value.(type) {
	case comparisonConditionValue:
		return []any{variant.operand}
	case membershipConditionValue:
		return append([]any(nil), variant.operands...)
	default:
		return nil
	}
}

func (v condition) Pattern() string {
	if variant, ok := v.value.(patternConditionValue); ok {
		return variant.pattern
	}
	return ""
}

func (v condition) Children() []condition {
	switch variant := v.value.(type) {
	case conditionGroupValue:
		return append([]condition(nil), variant.children...)
	case negatedConditionValue:
		return []condition{variant.child}
	default:
		return nil
	}
}

func (v condition) CanEvaluate() bool {
	if !v.Valid() {
		return false
	}
	return v.canEvaluateAdmitted()
}

func (v condition) canEvaluateAdmitted() bool {
	switch variant := v.value.(type) {
	case resolvedConditionValue:
		return true
	case comparisonConditionValue:
		return variant.predicate != nil
	case membershipConditionValue:
		return variant.predicate != nil
	case patternConditionValue:
		return variant.predicate != nil
	case conditionGroupValue:
		for _, child := range variant.children {
			if !child.canEvaluateAdmitted() {
				return false
			}
		}
		return true
	case negatedConditionValue:
		return variant.child.canEvaluateAdmitted()
	default:
		return false
	}
}

// resolvedPredicate returns the stored typed predicate for relational leaves.
func (v condition) resolvedPredicate() func(any) bool {
	switch variant := v.value.(type) {
	case comparisonConditionValue:
		return variant.predicate
	case membershipConditionValue:
		return variant.predicate
	case patternConditionValue:
		return variant.predicate
	default:
		return nil
	}
}

func (v condition) Dependencies() []ValueID {
	if !v.Valid() {
		return nil
	}
	seen := make(map[ValueID]struct{})
	var result []ValueID
	var visit func(condition)
	visit = func(current condition) {
		if id := current.Destination(); id.present() {
			if _, ok := seen[id]; !ok {
				seen[id] = struct{}{}
				result = append(result, id)
			}
		}
		for _, child := range current.Children() {
			visit(child)
		}
	}
	visit(v)
	return result
}

type conditionTargetKind uint8

const (
	conditionTargetUnknown conditionTargetKind = iota
	conditionTargetCommand
	conditionTargetFlag
	conditionTargetArgumentForm
	conditionTargetArgumentTerm
)

// conditionTarget owns one accepted exact-declaration identity. Each private
// alternative carries only the coordinate that exists for that declaration;
// raw authoring candidates retain their separate validation and rejection path.
// The sealed identity remains comparable so condition targets can be map keys.
type conditionTarget struct {
	identity conditionTargetIdentity
}

type conditionTargetIdentity interface{ conditionTargetIdentity() }

type (
	commandConditionIdentity      CommandID
	flagConditionIdentity         FlagID
	argumentFormConditionIdentity ArgumentFormID
	argumentTermConditionIdentity ArgumentTermID
)

func (commandConditionIdentity) conditionTargetIdentity()      {}
func (flagConditionIdentity) conditionTargetIdentity()         {}
func (argumentFormConditionIdentity) conditionTargetIdentity() {}
func (argumentTermConditionIdentity) conditionTargetIdentity() {}

func commandConditionTarget(id CommandID) conditionTarget {
	mustCommand(id)
	target := conditionTarget{
		identity: commandConditionIdentity(id),
	}
	return target
}

func flagConditionTarget(id FlagID) conditionTarget {
	if !id.present() {
		panic("semantic: invalid flag condition target")
	}
	target := conditionTarget{
		identity: flagConditionIdentity(id),
	}
	return target
}

func argumentFormConditionTarget(id ArgumentFormID) conditionTarget {
	if !id.present() {
		panic("semantic: invalid argument-form condition target")
	}
	target := conditionTarget{
		identity: argumentFormConditionIdentity(id),
	}
	return target
}

func argumentTermConditionTarget(id ArgumentTermID) conditionTarget {
	if !id.present() {
		panic("semantic: invalid argument-term condition target")
	}
	target := conditionTarget{
		identity: argumentTermConditionIdentity(id),
	}
	return target
}

func (t conditionTarget) Valid() bool {
	switch identity := t.identity.(type) {
	case commandConditionIdentity:
		return CommandID(identity).present()
	case flagConditionIdentity:
		return FlagID(identity).present()
	case argumentFormConditionIdentity:
		return ArgumentFormID(identity).present()
	case argumentTermConditionIdentity:
		return ArgumentTermID(identity).present()
	default:
		return false
	}
}

func (t conditionTarget) Kind() conditionTargetKind {
	switch t.identity.(type) {
	case commandConditionIdentity:
		return conditionTargetCommand
	case flagConditionIdentity:
		return conditionTargetFlag
	case argumentFormConditionIdentity:
		return conditionTargetArgumentForm
	case argumentTermConditionIdentity:
		return conditionTargetArgumentTerm
	default:
		return conditionTargetUnknown
	}
}

func (t conditionTarget) Command() CommandID {
	if identity, ok := t.identity.(commandConditionIdentity); ok {
		return CommandID(identity)
	}
	return 0
}

func (t conditionTarget) Flag() FlagID {
	if identity, ok := t.identity.(flagConditionIdentity); ok {
		return FlagID(identity)
	}
	return 0
}

func (t conditionTarget) ArgumentForm() ArgumentFormID {
	if identity, ok := t.identity.(argumentFormConditionIdentity); ok {
		return ArgumentFormID(identity)
	}
	return 0
}

func (t conditionTarget) ArgumentTerm() ArgumentTermID {
	if identity, ok := t.identity.(argumentTermConditionIdentity); ok {
		return ArgumentTermID(identity)
	}
	return 0
}

type conditionPolicyRecord struct {
	target    conditionTarget
	effect    ConditionEffect
	condition condition
	position  declarationPosition
	profile   GrammarProfileID
}

func acceptConditionPolicyRecord(target conditionTarget, effect ConditionEffect, condition condition, position declarationPosition) conditionPolicyRecord {
	if !target.Valid() {
		panic("semantic: invalid condition policy")
	}
	if !condition.Valid() {
		panic("semantic: invalid condition policy")
	}
	if effect != ConditionEffectAvailability && effect != ConditionEffectVisibility {
		panic("semantic: invalid condition policy")
	}
	record := conditionPolicyRecord{
		target:    target,
		effect:    effect,
		condition: condition,
		position:  position,
	}

	return record
}

// structuralAvailabilityPhaseLegal enforces the topology constraints that can
// be decided without looking at invocation token order. Runtime analysis may
// still report a blocked condition when an otherwise legal dependency has not
// resolved before the target's actual use frontier; that is distinct from a
// declaration-time dependency cycle.
func structuralAvailabilityPhaseLegal(record conditionPolicyRecord, commands map[CommandID]commandRecord, destinations map[ValueID]destinationRecord, flags map[FlagID]flagRecord, forms map[ArgumentFormID]argumentFormRecord, terms []argumentTermRecord) bool {
	if record.effect != ConditionEffectAvailability {
		return true
	}
	target := record.target
	owner, targetProfile, ok := conditionTargetProfile(target, commands, flags, forms, terms)
	if !ok {
		return false
	}

	// Positional form contributions do not exist until after form selection.
	// Any availability decision that is itself needed before that selection may
	// not depend on a destination whose value can be changed by a competing form.
	formProduces := func(destination ValueID) bool {
		for _, form := range forms {
			if form.command != owner || !grammarProfilesOverlap(targetProfile, form.meta.profile) {
				continue
			}
			for _, selection := range form.selections {
				if selection.destination == destination {
					return true
				}
			}
			for _, term := range terms {
				if term.form != form.meta.id {
					continue
				}
				if value, present := term.Destination(); present && value == destination {
					return true
				}
			}
		}
		return false
	}

	for _, dependency := range record.condition.Dependencies() {
		destination, exists := destinations[dependency]
		if !exists {
			return false
		}
		switch target.Kind() {
		case conditionTargetCommand:
			// The root is already selected when its availability is settled; a
			// child is not. Therefore a child can observe only destinations in
			// its already-selected parent/ancestor path. Root-local non-grammar
			// state (environment, Facts, static/computed producers) is legal.
			command := target.Command()
			if parent, hasParent := commands[command].Parent(); hasParent {
				if !commandSameOrAncestor(commands, destination.command, parent) {
					return false
				}
			} else if destination.command != command {
				return false
			}
			// Positional ownership is established only after command selection
			// closes, so it can never feed command availability.
			if positionalDestinationInCommand(dependency, destination.command, forms, terms) {
				return false
			}
			// Root availability also precedes flag recognition in its own scope.
			if _, hasParent := commands[command].Parent(); !hasParent &&
				flagDestinationInCommand(dependency, command, flags) {
				return false
			}
		case conditionTargetFlag:
			flag := flags[target.Flag()]
			if dependency == flag.destination || formProduces(dependency) {
				return false
			}
		case conditionTargetArgumentForm, conditionTargetArgumentTerm:
			if formProduces(dependency) {
				return false
			}
		default:
			return false
		}
	}
	return true
}

func flagDestinationInCommand(destination ValueID, command CommandID, flags map[FlagID]flagRecord) bool {
	for _, flag := range flags {
		if flag.command == command && flag.destination == destination {
			return true
		}
	}
	return false
}

func positionalDestinationInCommand(destination ValueID, command CommandID, forms map[ArgumentFormID]argumentFormRecord, terms []argumentTermRecord) bool {
	for _, form := range forms {
		if form.command != command {
			continue
		}
		for _, selection := range form.selections {
			if selection.destination == destination {
				return true
			}
		}
		for _, term := range terms {
			if term.form != form.meta.id {
				continue
			}
			if value, present := term.Destination(); present && value == destination {
				return true
			}
		}
	}
	return false
}

func (v condition) snapshot() condition {
	switch variant := v.value.(type) {
	case comparisonConditionValue:
		variant.operand = snapshotMutableValue(variant.operand)
		v.value = variant
	case membershipConditionValue:
		variant.operands = append([]any(nil), variant.operands...)
		for i := range variant.operands {
			variant.operands[i] = snapshotMutableValue(variant.operands[i])
		}
		v.value = variant
	case conditionGroupValue:
		variant.children = append([]condition(nil), variant.children...)
		for i := range variant.children {
			variant.children[i] = variant.children[i].snapshot()
		}
		v.value = variant
	case negatedConditionValue:
		variant.child = variant.child.snapshot()
		v.value = variant
	}
	return v
}

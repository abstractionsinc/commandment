package cli

import (
	"cmp"
	"context"
	"regexp"
	"slices"
)

// RuleDeclaration identifies one staged custom Rule. Subject grants structured diagnostic and
// provenance authority; DependsOn declares callback data and scheduling dependencies. The zero
// value is invalid; copies identify the same Rule and are valid only in the owning declaration
// callback.
type RuleDeclaration[C any] struct {
	state *declarationSession
	rule  ruleDraftRef
}

// Subject declares that destination is a semantic subject of this custom Rule, authorizing
// structured diagnostic, provenance, and state observation for that destination.
func (declaration RuleDeclaration[C]) Subject[D, T any](destination destinationLike[D, T]) RuleDeclaration[C] {
	stageRuleSubjectDirective(declaration.state, declaration.rule, destinationHandleOf(destination))
	return declaration
}

// DependsOn declares a data dependency required to schedule and evaluate this custom Rule.
func (declaration RuleDeclaration[C]) DependsOn(dependency Dependency) RuleDeclaration[C] {
	stageRuleDirective(declaration.state, declaration.rule, ruleDirectiveDependency, dependency)
	return declaration
}

type ruleGroup struct {
	session *declarationSession
	rule    ruleDraftRef
}

// And appends dependency to this presence group while preserving the group's original Rule
// declaration order.
func (group ruleGroup) And(dependency Dependency) ruleGroup {
	if group.session != nil {
		stageRuleDirective(group.session, group.rule, ruleDirectiveGroupDependency, dependency)
	}
	return group
}

// ruleAuthoringState is one immutable snapshot of the Rule authoring session.
// Fluent activation creates a new snapshot rather than mutating a previous scope;
// Compare uses the same snapshot and cannot retain an obsolete activation.
type ruleAuthoringState struct {
	session    *declarationSession
	profile    grammarProfileCaseRef
	activation RuleCondition
}

// ruleScope is the fluent authoring surface; its Compare member alone owns the
// current authoring snapshot, avoiding a second activation/profile authority.
type ruleScope[C any] struct {
	Compare ruleComparisons[C]
}

type ruleCapability[C any] struct {
	ruleScope[C]
}

type ruleComparisons[C any] struct {
	*ruleAuthoringState
}

// authoringSession preserves builder-misuse diagnostics for a zero Rule
// capability without manufacturing a second independent session owner.
func (compare ruleComparisons[C]) authoringSession() *declarationSession {
	if compare.ruleAuthoringState == nil {
		return nil
	}
	return compare.session
}

// CommandSelected returns a Rule activation condition that is satisfied only when the Rule's
// owning command is the selected command for the invocation.
func (rule ruleCapability[C]) CommandSelected() RuleCondition {
	return commandSelectedRuleCondition(rule.Compare.authoringSession())
}

// ContributedBy returns a Rule activation condition matching destination provenance against the
// listed producer kinds.
func (rule ruleCapability[C]) ContributedBy[D, T any](destination destinationLike[D, T], first ValueProducerKind, rest ...ValueProducerKind) RuleCondition {
	return contributedByRuleCondition(rule.Compare.authoringSession(), destination, first, rest...)
}

// All returns the conjunction of Rule activation conditions.
func (rule ruleCapability[C]) All(first RuleCondition, rest ...RuleCondition) RuleCondition {
	return combineRuleConditions(rule.Compare.authoringSession(), ruleConditionAll, first, rest...)
}

// Any returns the disjunction of Rule activation conditions.
func (rule ruleCapability[C]) Any(first RuleCondition, rest ...RuleCondition) RuleCondition {
	return combineRuleConditions(rule.Compare.authoringSession(), ruleConditionAny, first, rest...)
}

// Not returns the negation of a Rule activation condition.
func (rule ruleCapability[C]) Not(condition RuleCondition) RuleCondition {
	return combineRuleConditions(rule.Compare.authoringSession(), ruleConditionNot, condition)
}

// When returns a Rule scope activated only when condition is satisfied.
func (scope ruleScope[C]) When(condition RuleCondition) ruleScope[C] {
	return activatedRuleScope(scope, condition)
}

// Unless returns a Rule scope activated only when condition is not satisfied.
func (scope ruleScope[C]) Unless(condition RuleCondition) ruleScope[C] {
	return activatedUnlessRuleScope(scope, condition)
}

// Check declares a custom Rule whose predicate yields one generic invalid violation on false, nil;
// a non-nil error is Rule evaluation failure.
func (scope ruleScope[C]) Check(code RuleCode, check RulePredicate[C]) RuleDeclaration[C] {
	return stageCustomRule(scope, code, ruleCallbackCheck, eraseRuleCheck(check))
}

// Validate declares a custom Rule whose validator yields an ordered set of structured violations;
// any non-nil error discards returned violations.
func (scope ruleScope[C]) Validate(code RuleCode, validate RuleValidator[C]) RuleDeclaration[C] {
	return stageCustomRule(scope, code, ruleCallbackValidate, eraseRuleValidate(validate))
}

// Require declares that destination must be semantically present; Go zero values remain present
// when resolution succeeded.
func (scope ruleScope[C]) Require[D, T any](destination destinationLike[D, T]) {
	destinations := []*destinationHandle{destinationHandleOf(destination)}
	draft := ruleDraft{
		kind: RuleRequire,
	}
	stageBuiltinRule(scope.Compare.ruleAuthoringState, destinations, draft)
}

// Forbid declares that destination must be semantically absent.
func (scope ruleScope[C]) Forbid[D, T any](destination destinationLike[D, T]) {
	destinations := []*destinationHandle{destinationHandleOf(destination)}
	draft := ruleDraft{
		kind: RuleForbid,
	}
	stageBuiltinRule(scope.Compare.ruleAuthoringState, destinations, draft)
}

// NotEmpty requires a resolved string destination to be nonempty.
func (scope ruleScope[C]) NotEmpty[D any](destination destinationLike[D, string]) {
	destinations := []*destinationHandle{destinationHandleOf(destination)}
	draft := ruleDraft{
		kind:             RuleNotEmpty,
		builtinPredicate: unaryRulePredicate(func(value string) bool { return value != "" }),
	}
	stageBuiltinRule(scope.Compare.ruleAuthoringState, destinations, draft)
}

// In requires destination to equal one of the declared values.
func (scope ruleScope[C]) In[D any, T comparable](destination destinationLike[D, T], first T, rest ...T) {
	allowed := append([]T{first}, rest...)
	values := anySlice(allowed)
	destinations := []*destinationHandle{destinationHandleOf(destination)}
	draft := ruleDraft{
		kind:     RuleIn,
		operands: values,
		builtinPredicate: unaryRulePredicate(func(value T) bool {
			return slices.Contains(allowed, value)
		}),
	}
	stageBuiltinRule(scope.Compare.ruleAuthoringState, destinations, draft)
}

// NotIn requires destination to equal none of the declared values.
func (scope ruleScope[C]) NotIn[D any, T comparable](destination destinationLike[D, T], first T, rest ...T) {
	allowed := append([]T{first}, rest...)
	values := anySlice(allowed)
	destinations := []*destinationHandle{destinationHandleOf(destination)}
	draft := ruleDraft{
		kind:     RuleNotIn,
		operands: values,
		builtinPredicate: unaryRulePredicate(func(value T) bool {
			return !slices.Contains(allowed, value)
		}),
	}
	stageBuiltinRule(scope.Compare.ruleAuthoringState, destinations, draft)
}

// Equal requires destination to equal value.
func (scope ruleScope[C]) Equal[D any, T comparable](destination destinationLike[D, T], value T) {
	destinations := []*destinationHandle{destinationHandleOf(destination)}
	draft := ruleDraft{
		kind:             RuleEqual,
		operands:         []any{value},
		builtinPredicate: unaryRulePredicate(func(observed T) bool { return observed == value }),
	}
	stageBuiltinRule(scope.Compare.ruleAuthoringState, destinations, draft)
}

// NotEqual requires destination to differ from value.
func (scope ruleScope[C]) NotEqual[D any, T comparable](destination destinationLike[D, T], value T) {
	destinations := []*destinationHandle{destinationHandleOf(destination)}
	draft := ruleDraft{
		kind:             RuleNotEqual,
		operands:         []any{value},
		builtinPredicate: unaryRulePredicate(func(observed T) bool { return observed != value }),
	}
	stageBuiltinRule(scope.Compare.ruleAuthoringState, destinations, draft)
}

// Between requires destination to lie inclusively between minimum and maximum.
func (scope ruleScope[C]) Between[D any, T cmp.Ordered](destination destinationLike[D, T], minimum, maximum T) {
	if minimum > maximum {
		if scope.Compare.ruleAuthoringState == nil {
			panicBuilderMisuse()
		}
		stageInvalidRule(scope.Compare.session, scope.Compare.profile)
		return
	}
	destinations := []*destinationHandle{destinationHandleOf(destination)}
	draft := ruleDraft{
		kind:             RuleBetween,
		operands:         []any{minimum, maximum},
		builtinPredicate: unaryRulePredicate(func(value T) bool { return value >= minimum && value <= maximum }),
	}
	stageBuiltinRule(scope.Compare.ruleAuthoringState, destinations, draft)
}

// AtLeast requires destination to be greater than or equal to minimum.
func (scope ruleScope[C]) AtLeast[D any, T cmp.Ordered](destination destinationLike[D, T], minimum T) {
	destinations := []*destinationHandle{destinationHandleOf(destination)}
	draft := ruleDraft{
		kind:             RuleAtLeast,
		operands:         []any{minimum},
		builtinPredicate: unaryRulePredicate(func(value T) bool { return value >= minimum }),
	}
	stageBuiltinRule(scope.Compare.ruleAuthoringState, destinations, draft)
}

// AtMost requires destination to be less than or equal to maximum.
func (scope ruleScope[C]) AtMost[D any, T cmp.Ordered](destination destinationLike[D, T], maximum T) {
	destinations := []*destinationHandle{destinationHandleOf(destination)}
	draft := ruleDraft{
		kind:             RuleAtMost,
		operands:         []any{maximum},
		builtinPredicate: unaryRulePredicate(func(value T) bool { return value <= maximum }),
	}
	stageBuiltinRule(scope.Compare.ruleAuthoringState, destinations, draft)
}

// GreaterThan requires destination to be strictly greater than minimum.
func (scope ruleScope[C]) GreaterThan[D any, T cmp.Ordered](destination destinationLike[D, T], minimum T) {
	destinations := []*destinationHandle{destinationHandleOf(destination)}
	draft := ruleDraft{
		kind:             RuleGreaterThan,
		operands:         []any{minimum},
		builtinPredicate: unaryRulePredicate(func(value T) bool { return value > minimum }),
	}
	stageBuiltinRule(scope.Compare.ruleAuthoringState, destinations, draft)
}

// LessThan requires destination to be strictly less than maximum.
func (scope ruleScope[C]) LessThan[D any, T cmp.Ordered](destination destinationLike[D, T], maximum T) {
	destinations := []*destinationHandle{destinationHandleOf(destination)}
	draft := ruleDraft{
		kind:             RuleLessThan,
		operands:         []any{maximum},
		builtinPredicate: unaryRulePredicate(func(value T) bool { return value < maximum }),
	}
	stageBuiltinRule(scope.Compare.ruleAuthoringState, destinations, draft)
}

// Match requires a string destination to match pattern using Go regular-expression semantics.
func (scope ruleScope[C]) Match[D any](destination destinationLike[D, string], pattern string) {
	compiled, err := regexp.Compile(pattern)
	var predicate authoringBuiltinRulePredicate
	if err == nil {
		predicate = unaryRulePredicate(func(value string) bool { return compiled.MatchString(value) })
	}
	destinations := []*destinationHandle{destinationHandleOf(destination)}
	draft := ruleDraft{
		kind:             RuleMatch,
		pattern:          pattern,
		builtinPredicate: predicate,
	}
	stageBuiltinRule(scope.Compare.ruleAuthoringState, destinations, draft)
}

// ItemCount requires the sequence destination's item count to satisfy count.
func (scope ruleScope[C]) ItemCount[D, T any](destination destinationLike[D, []T], count CountRange) {
	destinations := []*destinationHandle{destinationHandleOf(destination)}
	draft := ruleDraft{
		kind:  RuleItemCount,
		count: count,
	}
	stageBuiltinRule(scope.Compare.ruleAuthoringState, destinations, draft)
}

// Contains requires the sequence destination to contain every declared value.
func (scope ruleScope[C]) Contains[D any, T comparable](destination destinationLike[D, []T], first T, rest ...T) {
	allowed := append([]T{first}, rest...)
	values := anySlice(allowed)
	destinations := []*destinationHandle{destinationHandleOf(destination)}
	draft := ruleDraft{
		kind:     RuleContains,
		operands: values,
		builtinPredicate: unaryRulePredicate(func(sequence []T) bool {
			for _, required := range allowed {
				found := slices.Contains(sequence, required)
				if !found {
					return false
				}
			}
			return true
		}),
	}
	stageBuiltinRule(scope.Compare.ruleAuthoringState, destinations, draft)
}

// EachIn requires every sequence element to belong to the declared allowed set.
func (scope ruleScope[C]) EachIn[D any, T comparable](destination destinationLike[D, []T], first T, rest ...T) {
	allowed := append([]T{first}, rest...)
	values := anySlice(allowed)
	destinations := []*destinationHandle{destinationHandleOf(destination)}
	draft := ruleDraft{
		kind:     RuleEachIn,
		operands: values,
		builtinPredicate: unaryRulePredicate(func(sequence []T) bool {
			for _, value := range sequence {
				found := slices.Contains(allowed, value)
				if !found {
					return false
				}
			}
			return true
		}),
	}
	stageBuiltinRule(scope.Compare.ruleAuthoringState, destinations, draft)
}

// Unique requires sequence elements to be pairwise unique.
func (scope ruleScope[C]) Unique[D any, T comparable](destination destinationLike[D, []T]) {
	destinations := []*destinationHandle{destinationHandleOf(destination)}
	draft := ruleDraft{
		kind: RuleUnique,
		builtinPredicate: unaryRulePredicate(func(sequence []T) bool {
			seen := make(map[T]struct{}, len(sequence))
			for _, value := range sequence {
				if _, ok := seen[value]; ok {
					return false
				}
				seen[value] = struct{}{}
			}
			return true
		}),
	}
	stageBuiltinRule(scope.Compare.ruleAuthoringState, destinations, draft)
}

// EntryCount requires the keyed destination's entry count to satisfy count.
func (scope ruleScope[C]) EntryCount[D any, K comparable, V any](destination destinationLike[D, map[K]V], count CountRange) {
	destinations := []*destinationHandle{destinationHandleOf(destination)}
	draft := ruleDraft{
		kind:  RuleEntryCount,
		count: count,
	}
	stageBuiltinRule(scope.Compare.ruleAuthoringState, destinations, draft)
}

// HasKeys requires the keyed destination to contain every declared key.
func (scope ruleScope[C]) HasKeys[D any, K comparable, V any](destination destinationLike[D, map[K]V], first K, rest ...K) {
	allowed := append([]K{first}, rest...)
	values := anySlice(allowed)
	destinations := []*destinationHandle{destinationHandleOf(destination)}
	draft := ruleDraft{
		kind:     RuleHasKeys,
		operands: values,
		builtinPredicate: unaryRulePredicate(func(keyed map[K]V) bool {
			for _, key := range allowed {
				if _, ok := keyed[key]; !ok {
					return false
				}
			}
			return true
		}),
	}
	stageBuiltinRule(scope.Compare.ruleAuthoringState, destinations, draft)
}

// KeysIn requires every key in the keyed destination to belong to the declared allowed set.
func (scope ruleScope[C]) KeysIn[D any, K comparable, V any](destination destinationLike[D, map[K]V], first K, rest ...K) {
	allowed := append([]K{first}, rest...)
	values := anySlice(allowed)
	destinations := []*destinationHandle{destinationHandleOf(destination)}
	draft := ruleDraft{
		kind:     RuleKeysIn,
		operands: values,
		builtinPredicate: unaryRulePredicate(func(keyed map[K]V) bool {
			for key := range keyed {
				found := slices.Contains(allowed, key)
				if !found {
					return false
				}
			}
			return true
		}),
	}
	stageBuiltinRule(scope.Compare.ruleAuthoringState, destinations, draft)
}

// ExactlyOne starts a heterogeneous presence group requiring exactly one dependency to be present;
// And appends more members.
func (scope ruleScope[C]) ExactlyOne(first, second Dependency) ruleGroup {
	return stageRuleGroup(scope.Compare.ruleAuthoringState, RuleExactlyOne, first, second)
}

// AllOrNone starts a heterogeneous presence group requiring either all dependencies or none to be
// present; And appends more members.
func (scope ruleScope[C]) AllOrNone(first, second Dependency) ruleGroup {
	return stageRuleGroup(scope.Compare.ruleAuthoringState, RuleAllOrNone, first, second)
}

// AtMostOne starts a heterogeneous presence group allowing at most one present dependency; And
// appends more members.
func (scope ruleScope[C]) AtMostOne(first, second Dependency) ruleGroup {
	return stageRuleGroup(scope.Compare.ruleAuthoringState, RuleAtMostOne, first, second)
}

// AtLeastOne starts a heterogeneous presence group requiring at least one present dependency; And
// appends more members.
func (scope ruleScope[C]) AtLeastOne(first, second Dependency) ruleGroup {
	return stageRuleGroup(scope.Compare.ruleAuthoringState, RuleAtLeastOne, first, second)
}

// Equal requires the two destinations to resolve to equal values.
func (compare ruleComparisons[C]) Equal[L, R any, T comparable](left destinationLike[L, T], right destinationLike[R, T]) {
	destinations := []*destinationHandle{destinationHandleOf(left), destinationHandleOf(right)}
	draft := ruleDraft{
		kind:             RuleEqual,
		builtinPredicate: binaryRulePredicate(func(left, right T) bool { return left == right }),
	}
	stageBuiltinRule(compare.ruleAuthoringState, destinations, draft)
}

// NotEqual requires the two destinations to resolve to different values.
func (compare ruleComparisons[C]) NotEqual[L, R any, T comparable](left destinationLike[L, T], right destinationLike[R, T]) {
	destinations := []*destinationHandle{destinationHandleOf(left), destinationHandleOf(right)}
	draft := ruleDraft{
		kind:             RuleNotEqual,
		builtinPredicate: binaryRulePredicate(func(left, right T) bool { return left != right }),
	}
	stageBuiltinRule(compare.ruleAuthoringState, destinations, draft)
}

// LessThan requires left to be strictly less than right.
func (compare ruleComparisons[C]) LessThan[L, R any, T cmp.Ordered](left destinationLike[L, T], right destinationLike[R, T]) {
	destinations := []*destinationHandle{destinationHandleOf(left), destinationHandleOf(right)}
	draft := ruleDraft{
		kind:             RuleLessThan,
		builtinPredicate: binaryRulePredicate(func(left, right T) bool { return left < right }),
	}
	stageBuiltinRule(compare.ruleAuthoringState, destinations, draft)
}

// AtMost requires left to be less than or equal to right.
func (compare ruleComparisons[C]) AtMost[L, R any, T cmp.Ordered](left destinationLike[L, T], right destinationLike[R, T]) {
	destinations := []*destinationHandle{destinationHandleOf(left), destinationHandleOf(right)}
	draft := ruleDraft{
		kind:             RuleAtMost,
		builtinPredicate: binaryRulePredicate(func(left, right T) bool { return left <= right }),
	}
	stageBuiltinRule(compare.ruleAuthoringState, destinations, draft)
}

// GreaterThan requires left to be strictly greater than right.
func (compare ruleComparisons[C]) GreaterThan[L, R any, T cmp.Ordered](left destinationLike[L, T], right destinationLike[R, T]) {
	destinations := []*destinationHandle{destinationHandleOf(left), destinationHandleOf(right)}
	draft := ruleDraft{
		kind:             RuleGreaterThan,
		builtinPredicate: binaryRulePredicate(func(left, right T) bool { return left > right }),
	}
	stageBuiltinRule(compare.ruleAuthoringState, destinations, draft)
}

// AtLeast requires left to be greater than or equal to right.
func (compare ruleComparisons[C]) AtLeast[L, R any, T cmp.Ordered](left destinationLike[L, T], right destinationLike[R, T]) {
	destinations := []*destinationHandle{destinationHandleOf(left), destinationHandleOf(right)}
	draft := ruleDraft{
		kind:             RuleAtLeast,
		builtinPredicate: binaryRulePredicate(func(left, right T) bool { return left >= right }),
	}
	stageBuiltinRule(compare.ruleAuthoringState, destinations, draft)
}

// In requires the scalar value destination to occur in the sequence collection destination.
func (compare ruleComparisons[C]) In[L, R any, T comparable](value destinationLike[L, T], collection destinationLike[R, []T]) {
	destinations := []*destinationHandle{destinationHandleOf(value), destinationHandleOf(collection)}
	draft := ruleDraft{
		kind: RuleIn,
		builtinPredicate: binaryRulePredicate(func(value T, collection []T) bool {
			return slices.Contains(collection, value)
		}),
	}
	stageBuiltinRule(compare.ruleAuthoringState, destinations, draft)
}

// NotIn requires the scalar value destination not to occur in the sequence collection destination.
func (compare ruleComparisons[C]) NotIn[L, R any, T comparable](value destinationLike[L, T], collection destinationLike[R, []T]) {
	destinations := []*destinationHandle{destinationHandleOf(value), destinationHandleOf(collection)}
	draft := ruleDraft{
		kind: RuleNotIn,
		builtinPredicate: binaryRulePredicate(func(value T, collection []T) bool {
			return !slices.Contains(collection, value)
		}),
	}
	stageBuiltinRule(compare.ruleAuthoringState, destinations, draft)
}

// SubsetOf requires every value in left to occur in right.
func (compare ruleComparisons[C]) SubsetOf[L, R any, T comparable](left destinationLike[L, []T], right destinationLike[R, []T]) {
	destinations := []*destinationHandle{destinationHandleOf(left), destinationHandleOf(right)}
	draft := ruleDraft{
		kind: RuleSubsetOf,
		builtinPredicate: binaryRulePredicate(func(left, right []T) bool {
			set := make(map[T]struct{}, len(right))
			for _, value := range right {
				set[value] = struct{}{}
			}
			for _, value := range left {
				if _, ok := set[value]; !ok {
					return false
				}
			}
			return true
		}),
	}
	stageBuiltinRule(compare.ruleAuthoringState, destinations, draft)
}

// Disjoint requires left and right to share no values.
func (compare ruleComparisons[C]) Disjoint[L, R any, T comparable](left destinationLike[L, []T], right destinationLike[R, []T]) {
	destinations := []*destinationHandle{destinationHandleOf(left), destinationHandleOf(right)}
	draft := ruleDraft{
		kind: RuleDisjoint,
		builtinPredicate: binaryRulePredicate(func(left, right []T) bool {
			set := make(map[T]struct{}, len(right))
			for _, value := range right {
				set[value] = struct{}{}
			}
			for _, value := range left {
				if _, ok := set[value]; ok {
					return false
				}
			}
			return true
		}),
	}
	stageBuiltinRule(compare.ruleAuthoringState, destinations, draft)
}

// KeysSubsetOf requires every key in left to occur in right.
func (compare ruleComparisons[C]) KeysSubsetOf[L, R any, K comparable, LV, RV any](left destinationLike[L, map[K]LV], right destinationLike[R, map[K]RV]) {
	destinations := []*destinationHandle{destinationHandleOf(left), destinationHandleOf(right)}
	draft := ruleDraft{
		kind: RuleKeysSubsetOf,
		builtinPredicate: binaryRulePredicate(func(left map[K]LV, right map[K]RV) bool {
			for key := range left {
				if _, ok := right[key]; !ok {
					return false
				}
			}
			return true
		}),
	}
	stageBuiltinRule(compare.ruleAuthoringState, destinations, draft)
}

// KeysDisjoint requires left and right to share no keys.
func (compare ruleComparisons[C]) KeysDisjoint[L, R any, K comparable, LV, RV any](left destinationLike[L, map[K]LV], right destinationLike[R, map[K]RV]) {
	destinations := []*destinationHandle{destinationHandleOf(left), destinationHandleOf(right)}
	draft := ruleDraft{
		kind: RuleKeysDisjoint,
		builtinPredicate: binaryRulePredicate(func(left map[K]LV, right map[K]RV) bool {
			for key := range left {
				if _, ok := right[key]; ok {
					return false
				}
			}
			return true
		}),
	}
	stageBuiltinRule(compare.ruleAuthoringState, destinations, draft)
}

type ruleConditionKind uint8

const (
	ruleConditionInvalid ruleConditionKind = iota
	ruleConditionStructural
	ruleConditionCommandSelected
	ruleConditionContributedBy
	ruleConditionAll
	ruleConditionAny
	ruleConditionNot
)

type ruleConditionState struct {
	kind          ruleConditionKind
	owner         *draftIdentity
	structural    *conditionState
	destination   destinationIdentity
	producerKinds []ValueProducerKind
	children      []*ruleConditionState
	valid         bool
}

func ruleConditionStateOf(condition RuleCondition) *ruleConditionState {
	switch condition := condition.(type) {
	case Condition:
		state := &ruleConditionState{
			kind:       ruleConditionStructural,
			structural: condition.state,
		}
		if condition.state != nil {
			state.owner = condition.state.owner
			state.valid = condition.state.valid
		}
		return state
	case validationRuleCondition:
		return condition.state
	default:
		return nil
	}
}

func commandSelectedRuleCondition(state *declarationSession) RuleCondition {
	result := &ruleConditionState{
		kind: ruleConditionCommandSelected,
	}
	if state == nil {
		panicBuilderMisuse()
	}
	state.use(func(draft *declarationDraft, _ commandRef) {
		result.owner = draft.identity
		result.valid = result.owner != nil
	})
	condition := validationRuleCondition{
		state: result,
	}
	return condition
}

func contributedByRuleCondition[D, T any](state *declarationSession, destination destinationLike[D, T], first ValueProducerKind, rest ...ValueProducerKind) RuleCondition {
	result := &ruleConditionState{
		kind: ruleConditionContributedBy,
	}
	if state == nil {
		panicBuilderMisuse()
	}
	if destination != nil {
		rawDestination := destination.destinationHandle()
		state.use(func(draft *declarationDraft, _ commandRef) {
			result.owner = draft.identity
			result.destination, result.valid = captureAuthoringDestinationIdentity(draft, rawDestination)
		})
	}
	result.producerKinds = append([]ValueProducerKind{first}, rest...)
	result.valid = result.valid && validValueProducerKinds(result.producerKinds)
	condition := validationRuleCondition{
		state: result,
	}
	return condition
}

func combineRuleConditions(state *declarationSession, kind ruleConditionKind, first RuleCondition, rest ...RuleCondition) RuleCondition {
	result := &ruleConditionState{
		kind: kind,
	}
	if state == nil {
		panicBuilderMisuse()
	}
	state.use(func(draft *declarationDraft, _ commandRef) {
		result.owner = draft.identity
	})
	conditions := append([]RuleCondition{first}, rest...)
	if kind == ruleConditionNot && len(conditions) != 1 {
		result.valid = false
		validation := validationRuleCondition{
			state: result,
		}
		return validation
	}
	result.valid = result.owner != nil && len(conditions) > 0
	result.children = make([]*ruleConditionState, len(conditions))
	for i, condition := range conditions {
		child := ruleConditionStateOf(condition)
		result.children[i] = child
		if child == nil || !child.valid || child.owner != result.owner {
			result.valid = false
		}
	}
	validation := validationRuleCondition{
		state: result,
	}
	return validation
}

func validValueProducerKinds(producerKinds []ValueProducerKind) bool {
	if len(producerKinds) == 0 {
		return false
	}
	seen := make(map[ValueProducerKind]struct{}, len(producerKinds))
	for _, producerKind := range producerKinds {
		if producerKind < ValueProducerKindFlag || producerKind > ValueProducerKindDerived {
			return false
		}
		if _, duplicate := seen[producerKind]; duplicate {
			return false
		}
		seen[producerKind] = struct{}{}
	}
	return true
}

func activatedUnlessRuleScope[C any](scope ruleScope[C], condition RuleCondition) ruleScope[C] {
	if scope.Compare.ruleAuthoringState == nil || scope.Compare.session == nil {
		panicBuilderMisuse()
	}
	condition = combineRuleConditions(scope.Compare.session, ruleConditionNot, condition)
	return activatedRuleScope(scope, condition)
}

func activatedRuleScope[C any](scope ruleScope[C], condition RuleCondition) ruleScope[C] {
	if scope.Compare.ruleAuthoringState == nil || scope.Compare.session == nil {
		panicBuilderMisuse()
	}
	conditionState := ruleConditionStateOf(condition)
	if conditionState == nil || !conditionState.valid {
		condition = validationRuleCondition{
			state: &ruleConditionState{
				owner: conditionStateOwner(scope.Compare.session),
			},
		}
	} else if scope.Compare.activation != nil {
		condition = combineRuleConditions(scope.Compare.session, ruleConditionAll, scope.Compare.activation, condition)
	}
	// A fresh immutable snapshot preserves previously returned fluent scopes and
	// makes direct Rule and Compare methods consume exactly the same activation.
	authoring := *scope.Compare.ruleAuthoringState
	authoring.activation = condition
	scope.Compare.ruleAuthoringState = &authoring
	return scope
}

func conditionStateOwner(session *declarationSession) *draftIdentity {
	if session == nil || session.draft == nil {
		return nil
	}
	return session.draft.identity
}

func stageInvalidRule(session *declarationSession, profile grammarProfileCaseRef) {
	stageRule(session, profile, ruleDraft{})
}

func stageRule(session *declarationSession, profile grammarProfileCaseRef, rule ruleDraft) ruleDraftRef {
	if session == nil {
		panicBuilderMisuse()
	}

	var ref ruleDraftRef
	session.use(func(draft *declarationDraft, command commandRef) {
		ref = stageRuleInDraft(draft, command, profile, rule)
	})
	return ref
}

func stageRuleInDraft(draft *declarationDraft, command commandRef, profile grammarProfileCaseRef, rule ruleDraft) ruleDraftRef {
	if draft == nil {
		return ruleDraftRef{}
	}

	rule.valid = rule.valid && draft.identity != nil
	record := ruleDraft{
		position:         draft.nextPosition(),
		command:          command,
		profile:          profile,
		kind:             rule.kind,
		code:             rule.code,
		activation:       rule.activation,
		destinations:     append([]destinationIdentity(nil), rule.destinations...),
		operands:         append([]any(nil), rule.operands...),
		count:            rule.count,
		pattern:          rule.pattern,
		callbackKind:     rule.callbackKind,
		callback:         rule.callback,
		builtinPredicate: rule.builtinPredicate,
		valid:            rule.valid,
	}
	return draft.rules.append(draft, record)
}

func stageBuiltinRule(authoring *ruleAuthoringState, destinations []*destinationHandle, rule ruleDraft) {
	if authoring == nil || authoring.session == nil {
		panicBuilderMisuse()
	}

	authoring.session.use(func(draft *declarationDraft, command commandRef) {
		valid := rule.kind.valid() && rule.kind != RuleCustom && len(destinations) > 0
		relations := make([]destinationIdentity, len(destinations))
		if valid {
			for index, destination := range destinations {
				if destination == nil {
					valid = false
					break
				}
				relation, ok := captureAuthoringDestinationIdentity(draft, destination)
				if !ok {
					valid = false
					break
				}
				relations[index] = relation
			}
		}
		if authoring.activation != nil {
			condition := ruleConditionStateOf(authoring.activation)
			valid = valid && condition != nil && condition.valid && condition.owner == draft.identity
		}
		if rule.kind == RuleMatch {
			_, err := regexp.Compile(rule.pattern)
			valid = valid && err == nil
		}
		if rule.kind == RuleItemCount || rule.kind == RuleEntryCount {
			valid = valid && rule.count.valid
		}
		rule.activation = authoring.activation
		rule.destinations = relations
		rule.valid = valid
		stageRuleInDraft(draft, command, authoring.profile, rule)
	})
}

func unaryRulePredicate[T any](predicate func(T) bool) authoringBuiltinRulePredicate {
	if predicate == nil {
		return nil
	}
	return func(values []any) bool {
		if len(values) != 1 {
			return false
		}
		value, ok := values[0].(T)
		return ok && predicate(value)
	}
}

const binaryRuleOperandCount = 2

func binaryRulePredicate[L, R any](predicate func(L, R) bool) authoringBuiltinRulePredicate {
	if predicate == nil {
		return nil
	}
	return func(values []any) bool {
		if len(values) != binaryRuleOperandCount {
			return false
		}
		left, leftOK := values[0].(L)
		right, rightOK := values[1].(R)
		return leftOK && rightOK && predicate(left, right)
	}
}

func stageCustomRule[C any](scope ruleScope[C], code RuleCode, callbackKind ruleCallbackKind, callback authoringRuleCallback) RuleDeclaration[C] {
	if scope.Compare.ruleAuthoringState == nil {
		panicBuilderMisuse()
	}
	valid := scope.Compare.session != nil && validPolicyCode(string(code)) && callback != nil &&
		(callbackKind == ruleCallbackCheck || callbackKind == ruleCallbackValidate)
	if scope.Compare.activation != nil && scope.Compare.session != nil {
		condition := ruleConditionStateOf(scope.Compare.activation)
		valid = valid && condition != nil && condition.valid && condition.owner == conditionStateOwner(scope.Compare.session)
	}
	rule := ruleDraft{
		kind:         RuleCustom,
		code:         code,
		activation:   scope.Compare.activation,
		callbackKind: callbackKind,
		callback:     callback,
		valid:        valid,
	}
	ref := stageRule(scope.Compare.session, scope.Compare.profile, rule)
	declaration := RuleDeclaration[C]{
		state: scope.Compare.session,
		rule:  ref,
	}
	return declaration
}

func eraseRuleCheck[C any](check RulePredicate[C]) authoringRuleCallback {
	if check == nil {
		return nil
	}
	return func(ctx context.Context, raw any, dependencies Dependencies) (ruleCallbackResult, error) {
		config, ok := raw.(*C)
		if !ok || config == nil {
			panic("cli: invalid rule callback configuration")
		}
		value, err := check(ctx, config, dependencies)
		return ruleCheckResult(value), err
	}
}

func eraseRuleValidate[C any](validate RuleValidator[C]) authoringRuleCallback {
	if validate == nil {
		return nil
	}
	return func(ctx context.Context, raw any, dependencies Dependencies) (ruleCallbackResult, error) {
		config, ok := raw.(*C)
		if !ok || config == nil {
			panic("cli: invalid rule callback configuration")
		}
		violations, err := validate(ctx, config, dependencies)
		if err != nil {
			return nil, err
		}
		result := make(ruleValidateResult, len(violations))
		for i, violation := range violations {
			kind := ruleViolationUnknown
			switch violation.Kind {
			case ViolationInvalid:
				kind = ruleViolationInvalid
			case ViolationConflict:
				kind = ruleViolationConflict
			case ViolationDuplicate:
				kind = ruleViolationDuplicate
			case ViolationUnknown:
			}
			origins := make([]uint32, len(violation.Origins))
			for j, origin := range violation.Origins {
				origins[j] = origin.value
			}
			result[i] = ruleViolation{
				Kind:    kind,
				Origins: origins,
			}
		}
		return result, nil
	}
}

func stageRuleSubjectDirective(session *declarationSession, rule ruleDraftRef, destination *destinationHandle) {
	if session == nil {
		panicBuilderMisuse()
	}

	session.use(func(draft *declarationDraft, command commandRef) {
		owner, ownerOK := draft.rules.resolve(draft, rule)
		directive := ruleDirectiveDraft{
			rule: rule,
			kind: ruleDirectiveSubject,
		}
		if ownerOK && destination != nil {
			directive.destination, directive.valid = captureAuthoringDestinationIdentity(draft, destination)
		}
		profile := grammarProfileCaseRef{}
		if ownerOK {
			profile = owner.profile
		}
		record := ruleDirectiveDraft{
			position:    draft.nextPosition(),
			command:     command,
			profile:     profile,
			rule:        rule,
			kind:        directive.kind,
			destination: directive.destination,
			optional:    directive.optional,
			valid:       directive.valid,
		}
		draft.ruleDirectives.append(draft, record)
	})
}

func stageRuleDirective(session *declarationSession, rule ruleDraftRef, kind ruleDirectiveKind, dependency Dependency) {
	if session == nil {
		panicBuilderMisuse()
	}

	session.use(func(draft *declarationDraft, command commandRef) {
		owner, ownerOK := draft.rules.resolve(draft, rule)
		directive := ruleDirectiveDraft{
			rule: rule,
			kind: kind,
		}
		if ownerOK {
			destination, optional := dependencyTarget(dependency)
			directive.optional = optional
			directive.destination, directive.valid = captureAuthoringDestinationIdentity(draft, destination)
		}
		profile := grammarProfileCaseRef{}
		if ownerOK {
			profile = owner.profile
		}
		record := ruleDirectiveDraft{
			position:    draft.nextPosition(),
			command:     command,
			profile:     profile,
			rule:        rule,
			kind:        directive.kind,
			destination: directive.destination,
			optional:    directive.optional,
			valid:       directive.valid,
		}
		draft.ruleDirectives.append(draft, record)
	})
}

func stageRuleGroup(authoring *ruleAuthoringState, kind RuleKind, first, second Dependency) ruleGroup {
	if authoring == nil || authoring.session == nil {
		panicBuilderMisuse()
	}
	rule := ruleDraft{
		kind:       kind,
		activation: authoring.activation,
		valid:      true,
	}
	ref := stageRule(authoring.session, authoring.profile, rule)
	if ref.issued() {
		stageRuleDirective(authoring.session, ref, ruleDirectiveGroupDependency, first)
		stageRuleDirective(authoring.session, ref, ruleDirectiveGroupDependency, second)
	}
	group := ruleGroup{
		session: authoring.session,
		rule:    ref,
	}
	return group
}

func dependencyTarget(dependency Dependency) (*destinationHandle, bool) {
	if dependency == nil {
		return nil, false
	}
	return dependency.dependencyTarget()
}

func validRuleDraft(value ruleDraft) bool {
	if !value.valid || !value.kind.valid() {
		return false
	}
	if value.kind == RuleCustom {
		return validPolicyCode(string(value.code)) && value.callback != nil &&
			(value.callbackKind == ruleCallbackCheck || value.callbackKind == ruleCallbackValidate)
	}
	return value.code == "" && value.callback == nil && value.callbackKind == ruleCallbackNone
}

func validAdvisoryDraft(value advisoryDraft) bool {
	if !value.valid {
		return false
	}
	if !value.advisory.Severity.valid() {
		return false
	}
	advisoryDeclarationValue := advisoryDeclaration{
		Code:     string(value.advisory.Code),
		Severity: value.advisory.Severity,
		Message:  value.advisory.Message,
	}
	if !validateAdvisoryDeclaration(advisoryDeclarationValue) {
		return false
	}
	switch value.kind {
	case AdvisoryKindAlways:
		return value.condition.state == nil && value.callback == nil
	case AdvisoryKindConditional:
		return value.condition.state != nil && value.condition.state.valid && value.callback == nil
	case AdvisoryKindDetector:
		return value.condition.state == nil && value.callback != nil
	default:
		return false
	}
}

func anySlice[T any](values []T) []any {
	result := make([]any, len(values))
	for i := range values {
		result[i] = values[i]
	}
	return result
}

type authoringRuleCallback func(context.Context, any, Dependencies) (ruleCallbackResult, error)

type authoringBuiltinRulePredicate func([]any) bool

type ruleDirectiveKind uint8

const (
	ruleDirectiveInvalid ruleDirectiveKind = iota
	ruleDirectiveSubject
	ruleDirectiveDependency
	ruleDirectiveGroupDependency
)

type ruleCallbackKind uint8

const (
	ruleCallbackNone ruleCallbackKind = iota
	ruleCallbackCheck
	ruleCallbackValidate
)

type ruleViolationKind uint8

const (
	ruleViolationUnknown ruleViolationKind = iota
	ruleViolationInvalid
	ruleViolationConflict
	ruleViolationDuplicate
)

type ruleViolation struct {
	Kind    ruleViolationKind
	Origins []uint32
}

// Callback results are disjoint accepted outcomes: a Check has only its truth
// value, while a Validate has only its ordered structured violations.
type (
	ruleCallbackResult interface{ isRuleCallbackResult() }
	ruleCheckResult    bool
	ruleValidateResult []ruleViolation
)

func (ruleCheckResult) isRuleCallbackResult()    {}
func (ruleValidateResult) isRuleCallbackResult() {}

type (
	ruleCallback         func(context.Context, any, Dependencies) (ruleCallbackResult, error)
	ruleCheckCallback    func(context.Context, any, Dependencies) (bool, error)
	ruleValidateCallback func(context.Context, any, Dependencies) ([]ruleViolation, error)
	ruleBuiltinPredicate func([]any) bool
)

// The accepted Rule carries one immutable semantic variant. Built-in operators
// and application callbacks have disjoint payloads and cannot occupy each
// other's fields.
type ruleDefinition struct {
	subjects     []ValueID
	dependencies []dependencyRequirement
	activation   *policyCondition
	payload      ruleDefinitionPayload
}

type ruleDefinitionPayload interface{ isRuleDefinitionPayload() }

// A built-in accepted Rule carries its operator in the payload family that
// consumes its data. Raw drafts keep malformed combinations rejectable.
type builtinRulePayload interface {
	ruleDefinitionPayload
	Kind() RuleKind
}

type (
	builtinRulePresence  struct{ kind RuleKind }
	builtinRulePredicate struct {
		kind      RuleKind
		predicate ruleBuiltinPredicate
	}
	builtinRuleOperands struct {
		kind      RuleKind
		operands  []any
		predicate ruleBuiltinPredicate
	}
)

type builtinRuleCount struct {
	kind  RuleKind
	count semanticCountRange
}

type builtinRulePattern struct {
	kind      RuleKind
	pattern   string
	predicate ruleBuiltinPredicate
}

func (builtinRulePresence) isRuleDefinitionPayload()  {}
func (builtinRulePredicate) isRuleDefinitionPayload() {}
func (builtinRuleOperands) isRuleDefinitionPayload()  {}
func (builtinRuleCount) isRuleDefinitionPayload()     {}
func (builtinRulePattern) isRuleDefinitionPayload()   {}

func (p builtinRulePresence) Kind() RuleKind  { return p.kind }
func (p builtinRulePredicate) Kind() RuleKind { return p.kind }
func (p builtinRuleOperands) Kind() RuleKind  { return p.kind }
func (p builtinRuleCount) Kind() RuleKind     { return p.kind }
func (p builtinRulePattern) Kind() RuleKind   { return p.kind }

// prepareBuiltinRulePayload closes the raw-draft boundary. A valid accepted
// payload owns its operator as well as the data meaningful for that operator.
func prepareBuiltinRulePayload(kind RuleKind, operands []any, count semanticCountRange, pattern string, predicate ruleBuiltinPredicate) builtinRulePayload {
	// Do not silently discard invalid draft fields: validation must still reject
	// combinations that were invalid before accepted payload construction.
	if kind != RuleMatch && pattern != "" {
		return nil
	}
	switch kind {
	case RuleRequire, RuleForbid, RuleNotEmpty, RuleUnique, RuleMatch,
		RuleItemCount, RuleEntryCount, RuleExactlyOne, RuleAllOrNone, RuleAtMostOne, RuleAtLeastOne:
		if len(operands) != 0 {
			return nil
		}
	default:
		// Other operators may carry explicit operands.
	}
	switch kind {
	case RuleRequire, RuleForbid, RuleExactlyOne, RuleAllOrNone, RuleAtMostOne, RuleAtLeastOne:
		if predicate != nil {
			return nil
		}
		payload := builtinRulePresence{
			kind: kind,
		}
		return payload
	case RuleItemCount, RuleEntryCount:
		if predicate != nil {
			return nil
		}
		payload := builtinRuleCount{
			kind:  kind,
			count: count,
		}
		return payload
	case RuleMatch:
		payload := builtinRulePattern{
			kind:      kind,
			pattern:   pattern,
			predicate: predicate,
		}
		return payload
	default:
		if len(operands) != 0 {
			payload := builtinRuleOperands{
				kind:      kind,
				operands:  operands,
				predicate: predicate,
			}
			return payload
		}
		payload := builtinRulePredicate{
			kind:      kind,
			predicate: predicate,
		}
		return payload
	}
}

// The accepted callback variant owns its typed result contract. The kind tag
// is retained only on raw authoring drafts, where invalid states are observable
// and must be rejected before acceptance.
type customRulePayload interface {
	ruleDefinitionPayload
	Code() string
}

type customCheckPayload struct {
	code     string
	callback ruleCheckCallback
}

type customValidatePayload struct {
	code     string
	callback ruleValidateCallback
}

func (customCheckPayload) isRuleDefinitionPayload()    {}
func (customValidatePayload) isRuleDefinitionPayload() {}
func (p customCheckPayload) Code() string              { return p.code }
func (p customValidatePayload) Code() string           { return p.code }

// Prepare at the last draft-to-accepted boundary so that the original invalid
// callback-kind draft combinations still reject without occupying accepted state.
func prepareCustomRulePayload(code string, kind ruleCallbackKind, callback ruleCallback) customRulePayload {
	if callback == nil {
		return nil
	}
	switch kind {
	case ruleCallbackCheck:
		accepted := customCheckPayload{
			code: code,
			callback: func(ctx context.Context, config any, deps Dependencies) (bool, error) {
				result, err := callback(ctx, config, deps)
				if err != nil {
					return false, err
				}
				check, ok := result.(ruleCheckResult)
				if !ok {
					panic("semantic: invalid Check result variant")
				}
				return bool(check), nil
			},
		}
		return accepted
	case ruleCallbackValidate:
		accepted := customValidatePayload{
			code: code,
			callback: func(ctx context.Context, config any, deps Dependencies) ([]ruleViolation, error) {
				result, err := callback(ctx, config, deps)
				if err != nil {
					return nil, err
				}
				violations, ok := result.(ruleValidateResult)
				if !ok {
					panic("semantic: invalid Validate result variant")
				}
				return append([]ruleViolation(nil), violations...), nil
			},
		}
		return accepted
	default:
		return nil
	}
}

type builtinRuleDefinitionInput struct {
	Subjects     []ValueID
	Dependencies []dependencyRequirement
	Activation   *policyCondition
	Payload      builtinRulePayload
}

type customRuleDefinitionInput struct {
	Subjects     []ValueID
	Dependencies []dependencyRequirement
	Activation   *policyCondition
	Payload      customRulePayload
}

func acceptBuiltinRuleDefinition(input builtinRuleDefinitionInput) ruleDefinition {
	definition := ruleDefinition{
		subjects:     input.Subjects,
		dependencies: input.Dependencies,
		activation:   input.Activation,
		payload:      input.Payload,
	}
	return finalizeRuleDefinition(definition)
}

func acceptCustomRuleDefinition(input customRuleDefinitionInput) ruleDefinition {
	definition := ruleDefinition{
		subjects:     input.Subjects,
		dependencies: input.Dependencies,
		activation:   input.Activation,
		payload:      input.Payload,
	}
	return finalizeRuleDefinition(definition)
}

func finalizeRuleDefinition(definition ruleDefinition) ruleDefinition {
	definition.subjects = append([]ValueID(nil), definition.subjects...)
	definition.dependencies = append([]dependencyRequirement(nil), definition.dependencies...)
	if operands, ok := definition.payload.(builtinRuleOperands); ok {
		operands.operands = append([]any(nil), operands.operands...)
		definition.payload = operands
	}
	if definition.activation != nil {
		activationCopy := *definition.activation
		definition.activation = &activationCopy
	}
	if !definition.Valid() {
		panic("semantic: invalid Rule definition")
	}
	return definition
}

const binaryRuleSubjectCount = 2

func (definition ruleDefinition) Valid() bool {
	for _, id := range definition.subjects {
		if !id.present() {
			return false
		}
	}
	for _, dependency := range definition.dependencies {
		if !dependency.Destination().present() {
			return false
		}
	}
	if definition.activation != nil && !definition.activation.Valid() {
		return false
	}
	switch payload := definition.payload.(type) {
	case customCheckPayload:
		return payload.code != "" && payload.callback != nil
	case customValidatePayload:
		return payload.code != "" && payload.callback != nil
	case builtinRulePayload:
		if !payload.Kind().valid() || payload.Kind() == RuleCustom {
			return false
		}
		oneSubject := len(definition.subjects) == 1
		twoSubjects := len(definition.subjects) == binaryRuleSubjectCount
		groupSubjects := len(definition.subjects) >= binaryRuleSubjectCount
		operands, hasOperands := payload.(builtinRuleOperands)
		predicateValue, predicateOnly := payload.(builtinRulePredicate)
		_, presence := payload.(builtinRulePresence)
		// Predicate-backed families cannot be valid executable accepted Rules
		// without their evaluator. Presence and count Rule kinds evaluate
		// directly and intentionally have no such requirement.
		if predicateOnly && predicateValue.predicate == nil || hasOperands && operands.predicate == nil {
			return false
		}

		switch payload.Kind() {
		case RuleRequire, RuleForbid:
			return oneSubject && presence
		case RuleNotEmpty, RuleUnique:
			return oneSubject && predicateOnly
		case RuleIn, RuleNotIn:
			return (oneSubject && hasOperands && len(operands.operands) > 0) || (twoSubjects && predicateOnly)
		case RuleEqual, RuleNotEqual, RuleAtLeast, RuleAtMost, RuleGreaterThan, RuleLessThan:
			return (oneSubject && hasOperands && len(operands.operands) == 1) || (twoSubjects && predicateOnly)
		case RuleBetween:
			return oneSubject && hasOperands && len(operands.operands) == 2
		case RuleMatch:
			pattern, ok := payload.(builtinRulePattern)
			return oneSubject && ok && pattern.predicate != nil
		case RuleItemCount, RuleEntryCount:
			count, ok := payload.(builtinRuleCount)
			return oneSubject && ok && count.count.valid()
		case RuleContains, RuleEachIn, RuleHasKeys, RuleKeysIn:
			return oneSubject && hasOperands && len(operands.operands) > 0
		case RuleSubsetOf, RuleDisjoint, RuleKeysSubsetOf, RuleKeysDisjoint:
			return twoSubjects && predicateOnly
		case RuleExactlyOne, RuleAllOrNone, RuleAtMostOne, RuleAtLeastOne:
			return groupSubjects && presence
		default:
			return false
		}
	default:
		return false
	}
}

func (definition ruleDefinition) Kind() RuleKind {
	switch payload := definition.payload.(type) {
	case builtinRulePayload:
		return payload.Kind()
	case customRulePayload:
		return RuleCustom
	default:
		return 0
	}
}

func (definition ruleDefinition) Code() string {
	if payload, ok := definition.payload.(customRulePayload); ok {
		return payload.Code()
	}
	return ""
}

func (definition ruleDefinition) Subjects() []ValueID {
	return append([]ValueID(nil), definition.subjects...)
}

func (definition ruleDefinition) Dependencies() []dependencyRequirement {
	return append([]dependencyRequirement(nil), definition.dependencies...)
}

func (definition ruleDefinition) Operands() []any {
	if payload, ok := definition.payload.(builtinRulePayload); ok {
		if operands, ok := payload.(builtinRuleOperands); ok {
			return append([]any(nil), operands.operands...)
		}
	}
	return nil
}

func (definition ruleDefinition) Activation() (policyCondition, bool) {
	if definition.activation == nil {
		return policyCondition{}, false
	}
	return *definition.activation, true
}

func (definition ruleDefinition) Count() semanticCountRange {
	if payload, ok := definition.payload.(builtinRulePayload); ok {
		if count, ok := payload.(builtinRuleCount); ok {
			return count.count
		}
	}
	return semanticCountRange{}
}

func (definition ruleDefinition) Pattern() string {
	if payload, ok := definition.payload.(builtinRulePayload); ok {
		if pattern, ok := payload.(builtinRulePattern); ok {
			return pattern.pattern
		}
	}
	return ""
}

func (definition ruleDefinition) BuiltinPredicate() (ruleBuiltinPredicate, bool) {
	if payload, ok := definition.payload.(builtinRulePayload); ok {
		switch data := payload.(type) {
		case builtinRulePredicate:
			return data.predicate, data.predicate != nil
		case builtinRuleOperands:
			return data.predicate, data.predicate != nil
		case builtinRulePattern:
			return data.predicate, data.predicate != nil
		}
	}
	return nil, false
}

func (definition ruleDefinition) Evaluate(ctx context.Context, config any, dependencies Dependencies) (ruleCallbackResult, error) {
	switch payload := definition.payload.(type) {
	case customCheckPayload:
		if payload.callback == nil {
			panic("semantic: Rule has no Check callback")
		}
		checked, err := payload.callback(ctx, config, dependencies)
		return ruleCheckResult(checked), err
	case customValidatePayload:
		if payload.callback == nil {
			panic("semantic: Rule has no Validate callback")
		}
		violations, err := payload.callback(ctx, config, dependencies)
		copied := make(ruleValidateResult, len(violations))
		for index, violation := range violations {
			copied[index] = ruleViolation{
				Kind:    violation.Kind,
				Origins: append([]uint32(nil), violation.Origins...),
			}
		}
		return copied, err
	default:
		panic("semantic: Rule has no callback")
	}
}

type ruleRecord struct {
	meta       recordMeta[RuleID]
	command    CommandID
	definition ruleDefinition
}

func acceptRuleRecord(id RuleID, command CommandID, position declarationPosition) ruleRecord {
	mustCommand(command)
	record := ruleRecord{
		meta:    acceptRecordMeta(id, position),
		command: command,
	}
	return record
}

// RuleID is the exact identity of an accepted Rule declaration. Zero is invalid.
// Static IDs are stable within one immutable Application; provider-produced IDs are
// operation-local. RuleID is distinct from RuleCode and declaration order.
type RuleID uint32

// RuleCode is a custom Rule classification, not Rule identity. Distinct Rules may
// legally share the same code.
type RuleCode string

// RulePredicate evaluates a custom Check rule over read-only analysis state.
// true, nil satisfies the rule; false, nil produces one generic invalid violation;
// any non-nil error is a rule-evaluation failure.
type RulePredicate[C any] func(context.Context, *C, Dependencies) (bool, error)

// RuleValidator evaluates a custom Validate rule and returns its structured
// violations. A non-nil error is evaluation failure rather than a violation.
type RuleValidator[C any] func(context.Context, *C, Dependencies) ([]Violation, error)

// ViolationKind classifies a structured custom Rule violation.
type ViolationKind uint8

const (
	// ViolationUnknown is the zero value and does not classify a violation.
	ViolationUnknown ViolationKind = iota
	// ViolationInvalid identifies generic custom semantic invalidity.
	ViolationInvalid
	// ViolationConflict identifies incompatible semantic pieces or authorized origins.
	ViolationConflict
	// ViolationDuplicate identifies duplicate origins in canonical original-then-duplicate order.
	ViolationDuplicate
)

// Violation is one custom Rule violation. Origins identify the source occurrences
// implicated by the violation in their canonical semantic order.
type Violation struct {
	Kind    ViolationKind
	Origins []InputOriginID
}

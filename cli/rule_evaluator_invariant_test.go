package cli

import "testing"

// Valid executable built-ins must not fall through the missing-predicate
// branch of evaluation. Presence and count operators are deliberately distinct.
func TestAcceptedBuiltinRuleRequiresEvaluatorWhenConsumed(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name     string
		kind     RuleKind
		operands []any
		pattern  string
		subjects []ValueID
	}{
		{name: "not-empty", kind: RuleNotEmpty, subjects: []ValueID{1}},
		{name: "equal-operand", kind: RuleEqual, operands: []any{42}, subjects: []ValueID{1}},
		{name: "between", kind: RuleBetween, operands: []any{1, 2}, subjects: []ValueID{1}},
		{name: "match", kind: RuleMatch, pattern: "a+", subjects: []ValueID{1}},
		{name: "equal-binary", kind: RuleEqual, subjects: []ValueID{1, 2}},
		{name: "membership", kind: RuleIn, operands: []any{7}, subjects: []ValueID{1}},
		{name: "binary-subset", kind: RuleSubsetOf, subjects: []ValueID{1, 2}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			payload := prepareBuiltinRulePayload(tc.kind, tc.operands, semanticCountRange{}, tc.pattern, nil)
			if payload == nil {
				t.Fatal("raw authoring still needs a shape for validation")
			}
			invalid := ruleDefinition{subjects: tc.subjects, payload: payload}
			if invalid.Valid() {
				t.Fatalf("valid %v was missing its evaluator", tc.kind)
			}
			if _, ok := invalid.BuiltinPredicate(); ok {
				t.Fatal("missing predicate reported as executable")
			}
			evaluator := func([]any) bool { return true }
			accepted := acceptBuiltinRuleDefinition(builtinRuleDefinitionInput{
				Subjects: tc.subjects,
				Payload:  prepareBuiltinRulePayload(tc.kind, tc.operands, semanticCountRange{}, tc.pattern, evaluator),
			})
			predicate, ok := accepted.BuiltinPredicate()
			if !accepted.Valid() || !ok || predicate == nil || !predicate([]any{42}) {
				t.Fatal("valid predicate-bearing accepted rule is not executable")
			}
		})
	}
	// Predicate-free operators reject an executable callback rather than
	// silently accept and then ignore it at consumption time.
	for _, kind := range []RuleKind{RuleRequire, RuleForbid, RuleItemCount, RuleEntryCount} {
		count := semanticCountRange{}
		if kind == RuleItemCount || kind == RuleEntryCount {
			count = boundedCount(0, 2)
		}
		if got := prepareBuiltinRulePayload(kind, nil, count, "", func([]any) bool { return true }); got != nil {
			t.Fatalf("%v silently ignored a nonsemantic predicate input", kind)
		}
	}
	for _, tc := range []struct {
		kind     RuleKind
		count    semanticCountRange
		subjects []ValueID
	}{
		{kind: RuleRequire, subjects: []ValueID{1}},
		{kind: RuleForbid, subjects: []ValueID{1}},
		{kind: RuleItemCount, count: boundedCount(1, 2), subjects: []ValueID{1}},
		{kind: RuleEntryCount, count: boundedCount(1, 2), subjects: []ValueID{1}},
		{kind: RuleExactlyOne, subjects: []ValueID{1, 2}},
		{kind: RuleAllOrNone, subjects: []ValueID{1, 2}},
		{kind: RuleAtMostOne, subjects: []ValueID{1, 2}},
		{kind: RuleAtLeastOne, subjects: []ValueID{1, 2}},
	} {
		payload := prepareBuiltinRulePayload(tc.kind, nil, tc.count, "", nil)
		accepted := acceptBuiltinRuleDefinition(builtinRuleDefinitionInput{Subjects: tc.subjects, Payload: payload})
		if !accepted.Valid() {
			t.Fatalf("predicate-free operator %v rejected", tc.kind)
		}
	}
}

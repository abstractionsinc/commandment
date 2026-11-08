package cli

import "testing"

// Publication retains operator-family identity without independently
// transporting an operator tag and an unrelated accepted payload.
func TestAcceptedBuiltinRulePayloadFamilyAndCopies(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name     string
		kind     RuleKind
		operands []any
		pattern  string
		count    semanticCountRange
		wantKind string
	}{
		{
			name:     "presence",
			kind:     RuleRequire,
			wantKind: "presence",
		},
		{
			name:     "predicate",
			kind:     RuleNotEmpty,
			wantKind: "predicate",
		},
		{
			name:     "operands",
			kind:     RuleIn,
			operands: []any{"candidate"},
			wantKind: "operands",
		},
		{
			name:     "range",
			kind:     RuleBetween,
			operands: []any{1, 4},
			wantKind: "operands",
		},
		{
			name:     "pattern",
			kind:     RuleMatch,
			pattern:  "[a-z]+",
			wantKind: "pattern",
		},
		{
			name:     "count",
			kind:     RuleItemCount,
			count:    boundedCount(1, 2),
			wantKind: "count",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			// Count/presence operators evaluate without a callback. Other
			// built-in operator families need an executable predicate.
			var predicate ruleBuiltinPredicate
			if tc.kind != RuleItemCount && tc.kind != RuleEntryCount && tc.kind != RuleRequire && tc.kind != RuleForbid {
				predicate = func([]any) bool { return true }
			}
			payload := prepareBuiltinRulePayload(tc.kind, tc.operands, tc.count, tc.pattern, predicate)
			if payload == nil || payload.Kind() != tc.kind {
				t.Fatalf("operator lost: got %T, kind %v", payload, tc.kind)
			}
			switch tc.wantKind {
			case "presence":
				if _, ok := payload.(builtinRulePresence); !ok {
					t.Fatalf("unexpected payload: %T", payload)
				}
			case "predicate":
				if _, ok := payload.(builtinRulePredicate); !ok {
					t.Fatalf("unexpected payload: %T", payload)
				}
			case "operands":
				if _, ok := payload.(builtinRuleOperands); !ok {
					t.Fatalf("unexpected payload: %T", payload)
				}
			case "pattern":
				if _, ok := payload.(builtinRulePattern); !ok {
					t.Fatalf("unexpected payload: %T", payload)
				}
			case "count":
				if _, ok := payload.(builtinRuleCount); !ok {
					t.Fatalf("unexpected payload: %T", payload)
				}
			}
			accepted := acceptBuiltinRuleDefinition(builtinRuleDefinitionInput{
				Subjects: []ValueID{1},
				Payload:  payload,
			})
			if !accepted.Valid() || accepted.Kind() != tc.kind {
				t.Fatalf("accepted Rule changed kind or validity: %v", tc.kind)
			}
			if tc.kind == RuleIn {
				tc.operands[0] = "changed authoring value"
				observed := accepted.Operands()
				if len(observed) != 1 || observed[0] != "candidate" {
					t.Fatalf("accepted operands share authoring memory: %v", observed)
				}
				observed[0] = "changed observation"
				if got := accepted.Operands()[0]; got != "candidate" {
					t.Fatalf("accepted operands escaped mutable storage: %v", got)
				}
			}
		})
	}
}

func TestAcceptedBuiltinRulePayloadRejectsInvalidDraftOrMismatchedFamily(t *testing.T) {
	t.Parallel()
	if payload := prepareBuiltinRulePayload(RuleRequire, []any{"unexpected operand"}, semanticCountRange{}, "", nil); payload != nil {
		t.Fatalf("malformed presence draft was normalized into an accepted payload: %T", payload)
	}
	if payload := prepareBuiltinRulePayload(RuleForbid, nil, semanticCountRange{}, "unexpected pattern", nil); payload != nil {
		t.Fatalf("malformed pattern draft was normalized into an accepted payload: %T", payload)
	}
	invalid := []builtinRulePayload{
		builtinRulePresence{
			kind: RuleBetween,
		},
		builtinRuleOperands{
			kind:     RuleRequire,
			operands: []any{1},
		},
		builtinRulePredicate{
			kind: RuleMatch,
		},
		builtinRulePattern{
			kind: RuleItemCount,
		},
	}
	for _, payload := range invalid {
		definition := ruleDefinition{
			subjects: []ValueID{1},
			payload:  payload,
		}
		if definition.Valid() {
			t.Fatalf("mismatched accepted operator and family was accepted: %T/%v", payload, payload.Kind())
		}
	}
}

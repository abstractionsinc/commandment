package cli

import (
	"errors"
	"testing"
)

// A zero Rule builder must use the ordinary builder-abort protocol rather than
// dereferencing a nil authoring snapshot; Compile translates that abort into a
// DiagnosticBuilderMisuse instead of allowing a user-visible runtime panic.
func TestZeroRuleCapabilityPreservesBuilderMisuse(t *testing.T) {
	t.Parallel()
	var zero ruleCapability[struct{}]
	var dst Destination[struct{}, int]
	cases := []struct {
		name string
		call func()
	}{
		{"All", func() { zero.All(Condition{}) }},
		{"Any", func() { zero.Any(Condition{}) }},
		{"Not", func() { zero.Not(Condition{}) }},
		{"CommandSelected", func() { zero.CommandSelected() }},
		{"ContributedBy", func() { zero.ContributedBy(dst, ValueProducerKindFlag) }},
		{"When", func() { zero.When(Condition{}) }},
		{"Unless", func() { zero.Unless(Condition{}) }},
		{"Check", func() { zero.Check("C", nil) }},
		{"Validate", func() { zero.Validate("C", nil) }},
		{"Require", func() { zero.Require(dst) }},
		{"Between invalid", func() { zero.Between(dst, 2, 1) }},
		{"Compare", func() { zero.Compare.Equal(dst, dst) }},
		{"Group", func() { zero.ExactlyOne(nil, nil) }},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			defer func() {
				recovered := recover()
				abort, ok := recovered.(builderAbort)
				if !ok || !errors.Is(abort.cause, errBuilderMisuse) {
					t.Fatalf("want builder misuse abort, got %T: %v", recovered, recovered)
				}
			}()
			tt.call()
		})
	}
}

package conformance

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
)

type ruleActivationConfig struct {
	A string
	B string
}

// The public fluent Rule and Compare paths must share one authoring snapshot.
// These cases are composed through Compile rather than inspecting private fields.
func TestRuleActivationOwnsDirectComparisonAndGroupAuthoring(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name          string
		apply         func(*cli.CommandBuilder[ruleActivationConfig], cli.Destination[ruleActivationConfig, string], cli.Destination[ruleActivationConfig, string])
		reject        bool
		activationSet bool
	}{
		{
			name: "ordinary comparison",
			apply: func(root *cli.CommandBuilder[ruleActivationConfig], a, b cli.Destination[ruleActivationConfig, string]) {
				root.Rule.Compare.Equal(a, b)
			},
		},
		{
			name: "valid activated comparison",
			apply: func(root *cli.CommandBuilder[ruleActivationConfig], a, b cli.Destination[ruleActivationConfig, string]) {
				root.Rule.When(root.Rule.CommandSelected()).Compare.Equal(a, b)
			},
			activationSet: true,
		},
		{
			name: "invalid direct",
			apply: func(root *cli.CommandBuilder[ruleActivationConfig], a, _ cli.Destination[ruleActivationConfig, string]) {
				root.Rule.When(nil).Require(a)
			},
			reject: true,
		},
		{
			name: "invalid comparison",
			apply: func(root *cli.CommandBuilder[ruleActivationConfig], a, b cli.Destination[ruleActivationConfig, string]) {
				root.Rule.When(nil).Compare.Equal(a, b)
			},
			reject: true,
		},
		{
			name: "valid then invalid direct",
			apply: func(root *cli.CommandBuilder[ruleActivationConfig], a, _ cli.Destination[ruleActivationConfig, string]) {
				root.Rule.When(root.Rule.CommandSelected()).When(nil).Require(a)
			},
			reject: true,
		},
		{
			name: "valid then invalid comparison",
			apply: func(root *cli.CommandBuilder[ruleActivationConfig], a, b cli.Destination[ruleActivationConfig, string]) {
				root.Rule.When(root.Rule.CommandSelected()).When(nil).Compare.Equal(a, b)
			},
			reject: true,
		},
		{
			name: "invalid Unless comparison",
			apply: func(root *cli.CommandBuilder[ruleActivationConfig], a, b cli.Destination[ruleActivationConfig, string]) {
				root.Rule.Unless(nil).Compare.Equal(a, b)
			},
			reject: true,
		},
		{
			name: "invalid When group",
			apply: func(root *cli.CommandBuilder[ruleActivationConfig], a, b cli.Destination[ruleActivationConfig, string]) {
				root.Rule.When(nil).ExactlyOne(a, b)
			},
			reject: true,
		},
		{
			name: "invalid When custom Check",
			apply: func(root *cli.CommandBuilder[ruleActivationConfig], _, _ cli.Destination[ruleActivationConfig, string]) {
				root.Rule.When(nil).Check("demo", func(context.Context, *ruleActivationConfig, cli.Dependencies) (bool, error) {
					return true, nil
				})
			},
			reject: true,
		},
		{
			name: "fluent copy preserves original",
			apply: func(root *cli.CommandBuilder[ruleActivationConfig], a, b cli.Destination[ruleActivationConfig, string]) {
				valid := root.Rule.When(root.Rule.CommandSelected())
				_ = valid.When(nil)
				valid.Compare.Equal(a, b)
			},
			activationSet: true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			definition := cli.Definition[ruleActivationConfig]{
				Name: "alienctl",
				Declare: func(root *cli.CommandBuilder[ruleActivationConfig]) {
					a := root.Values.String(&root.Config.A)
					b := root.Values.String(&root.Config.B)
					root.Flags.ValueFor(a).Long("a")
					root.Flags.ValueFor(b).Long("b")
					tc.apply(root, a, b)
				},
			}
			application, err := cli.Compile(definition)
			if tc.reject {
				if err == nil {
					t.Fatal("invalid Rule activation unexpectedly compiled")
				}
				return
			}
			if err != nil {
				t.Fatalf("valid Rule activation unexpectedly rejected: %v", err)
			}
			count := 0
			for _, command := range application.Schema().Commands {
				for _, rule := range command.Rules {
					count++
					if (rule.Activation != nil) != tc.activationSet {
						t.Fatalf("Rule activation not preserved: %v", rule.Activation)
					}
				}
			}
			if count != 1 {
				t.Fatalf("expected exactly one accepted Rule, got %d", count)
			}
		})
	}
}

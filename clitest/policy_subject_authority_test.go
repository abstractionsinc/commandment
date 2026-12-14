package clitest_test

import (
	"context"
	"slices"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

// A declared Rule subject grants a distinct authority from a scheduling
// dependency. Its sensitivity protects reporting, not the observed verdict.
func TestSensitiveRuleSubjectsAndConditionOutcome(t *testing.T) {
	t.Parallel()
	type config struct{ Secret, Dependency string }
	const secret = "private-condition-value"
	run := func(context.Context, *config) error { return nil }
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Run: run,
		Declare: func(root *cli.CommandBuilder[config]) {
			subject := root.Values.String(&root.Config.Secret).Sensitive()
			dependency := root.Values.String(&root.Config.Dependency)
			root.Values.Default(subject, secret)
			root.Values.Default(dependency, "ready")
			root.AvailableWhen(root.When.Equal(subject, secret))
			check := func(context.Context, *config, cli.Dependencies) (bool, error) { return true, nil }
			root.Rule.Check("check", check).Subject(subject).DependsOn(dependency)
		},
	}
	app := clitest.Compile(t, definition)
	schema := clitest.Schema(app)
	ref := clitest.Reference(app, cli.ReferenceOptions{})
	ctx := t.Context()
	proof := clitest.Inspect(ctx, app, cli.InspectionRequest{})
	s := schema.Schema()
	sc := s.Commands[s.Root]
	i, err := proof.Inspection()
	ic := i.Commands[i.Selection.Command.Root]
	if err != nil {
		t.Fatal("invalid policy premise (check 1): err is non-nil, want nil")
	}
	if i.Truncated {
		t.Fatal("invalid policy premise (check 2): i.Truncated = true, want false")
	}
	if len(sc.Values) != 2 {
		t.Fatal("invalid policy premise (check 3): len(sc.Values) != 2 = true, want false")
	}
	if len(sc.Rules) != 1 {
		t.Fatalf("invalid policy premise (check 4): len(sc.Rules) = %d, want %d", len(sc.Rules), 1)
	}
	if len(ic.Rules) != 1 {
		t.Fatalf("invalid policy premise (check 5): len(ic.Rules) = %d, want %d", len(ic.Rules), 1)
	}
	if len(ic.Conditions) != 1 {
		t.Fatalf("invalid policy premise (check 6): len(ic.Conditions) = %d, want %d", len(ic.Conditions), 1)
	}

	if !sc.Rules[0].Sensitive {
		t.Fatal("invalid rule identity or outcome premise (check 1): sc.Rules[0].Sensitive = false, want true")
	}
	if !ic.Rules[0].Sensitive {
		t.Fatal("invalid rule identity or outcome premise (check 2): ic.Rules[0].Sensitive = false, want true")
	}
	if !ic.Conditions[0].Sensitive {
		t.Fatal("invalid rule identity or outcome premise (check 3): ic.Conditions[0].Sensitive = false, want true")
	}
	if ic.Rules[0].Outcome != cli.EvaluationOutcomeSatisfied {
		t.Fatal("invalid rule identity or outcome premise (check 4): ic.Rules[0].Outcome != cli.EvaluationOutcomeSatisfied = true, want false")
	}
	if ic.Conditions[0].Outcome != cli.EvaluationOutcomeSatisfied {
		t.Fatal("invalid rule identity or outcome premise (check 5): ic.Conditions[0].Outcome != cli.EvaluationOutcomeSatisfied = true, want false")
	}
	if !slices.Equal(sc.Rules[0].Subjects, sc.Values[:1]) {
		t.Fatal("invalid rule identity or outcome premise (check 6): !slices.Equal(sc.Rules[0].Subjects, sc.Values[:1]) = true, want false")
	}
	if !slices.Equal(sc.Rules[0].Dependencies, sc.Values[1:]) {
		t.Fatal("invalid rule identity or outcome premise (check 7): !slices.Equal(sc.Rules[0].Dependencies, sc.Values[1:]) = true, want false")
	}

	root := clitest.RootCommand()
	rule := root.Rule("check")
	subject, dependency := root.ValueAt(0), root.ValueAt(1)
	expectations := []clitest.DeclarationExpectation{rule.SubjectsExactly(subject), rule.DependenciesExactly(dependency), rule.Sensitive()}
	for _, e := range expectations {
		schema.Require(t, e)
		ref.Require(t, e)
		proof.Require(t, e)
	}
	proofExpectations := []clitest.InspectionExpectation{
		clitest.InspectionReady(),
		root.ConditionAt(0).Sensitive(),
		root.ConditionAt(0).Outcome(cli.EvaluationOutcomeSatisfied),
		rule.Outcome(cli.EvaluationOutcomeSatisfied),
	}
	proof.Require(t, proofExpectations...)
}

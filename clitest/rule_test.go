package clitest_test

import (
	"context"
	"slices"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

// Built-in Require has no custom code. Its subject, dependencies, sensitivity
// and runtime verdict remain independently observable on the proper carrier.
func TestBuiltinRequireDeclarationAuthority(t *testing.T) {
	t.Parallel()
	type config struct{ Secret, Other string }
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
			secret := root.Values.String(&root.Config.Secret).Sensitive()
			other := root.Values.String(&root.Config.Other)
			root.Values.Default(secret, "private")
			root.Values.Default(other, "public")
			root.Rule.Require(secret)
			root.Rule.NotEmpty(other)
			flag := root.Flags.ValueFor(other)
			flag.Long("other")
			flag.AvailableWhen(root.When.Resolved(secret))
			root.Flags.ValueFor(secret).Long("secret")
			root.Notice.SuppressWhen(root.When.Resolved(secret), cli.NoticeMatch{
				Code:     cli.NoticeDeprecatedFlag,
				Severity: cli.NoticeSeverityWarning,
			})
			root.Notice.SuppressWhen(root.When.Equal(other, "missing"), cli.NoticeMatch{
				Code:     cli.NoticeDeprecatedFlag,
				Severity: cli.NoticeSeverityInformation,
			})
		},
	}
	app := clitest.Compile(t, definition)
	schema := clitest.Schema(app)
	reference := clitest.Reference(app, cli.ReferenceOptions{})
	ctx := t.Context()
	inspection := clitest.Inspect(ctx, app, cli.InspectionRequest{})
	s := schema.Schema()
	i, err := inspection.Inspection()
	sc, ic := s.Commands[s.Root], i.Commands[i.Selection.Command.Root]
	if err != nil {
		t.Fatal("invalid built-in Rule premise (check 1): err is non-nil, want nil")
	}
	if i.Truncated {
		t.Fatal("invalid built-in Rule premise (check 2): i.Truncated = true, want false")
	}
	if len(sc.Values) != 2 {
		t.Fatal("invalid built-in Rule premise (check 3): len(sc.Values) != 2 = true, want false")
	}
	if len(sc.Rules) != 2 {
		t.Fatalf("invalid built-in Rule premise (check 4): len(sc.Rules) = %d, want %d", len(sc.Rules), 2)
	}
	if len(ic.Rules) != 2 {
		t.Fatalf("invalid built-in Rule premise (check 5): len(ic.Rules) = %d, want %d", len(ic.Rules), 2)
	}
	if sc.Rules[0].Kind != cli.RuleRequire {
		t.Fatalf("invalid built-in Rule premise (check 6): sc.Rules[0].Kind = %v, want %v", sc.Rules[0].Kind, cli.RuleRequire)
	}
	if sc.Rules[0].Code != "" {
		t.Fatal("invalid built-in Rule premise (check 7): sc.Rules[0].Code != \"\" = true, want false")
	}
	if !sc.Rules[0].Sensitive {
		t.Fatal("invalid built-in Rule premise (check 8): sc.Rules[0].Sensitive = false, want true")
	}
	if !slices.Equal(sc.Rules[0].Subjects, sc.Values[:1]) {
		t.Fatal("invalid built-in Rule premise (check 9): !slices.Equal(sc.Rules[0].Subjects, sc.Values[:1]) = true, want false")
	}
	if !slices.Equal(sc.Rules[0].Dependencies, sc.Values[:1]) {
		t.Fatal("invalid built-in Rule premise (check 10): !slices.Equal(sc.Rules[0].Dependencies, sc.Values[:1]) = true, want false")
	}
	if ic.Rules[0].Outcome != cli.EvaluationOutcomeSatisfied {
		t.Fatal("invalid built-in Rule premise (check 11): ic.Rules[0].Outcome != cli.EvaluationOutcomeSatisfied = true, want false")
	}
	if ic.Rules[0].ActivationOutcome != cli.EvaluationOutcomeSatisfied {
		t.Fatal("invalid built-in Rule premise (check 12): ic.Rules[0].ActivationOutcome != cli.EvaluationOutcomeSatisfied = true, want false")
	}

	root := clitest.RootCommand()
	rule := root.RuleAt(0)
	if len(sc.Flags) != 2 {
		t.Fatalf("invalid condition or suppression premise (check 1): len(sc.Flags) = %d, want %d", len(sc.Flags), 2)
	}
	if len(sc.Conditions) != 1 {
		t.Fatalf("invalid condition or suppression premise (check 2): len(sc.Conditions) = %d, want %d", len(sc.Conditions), 1)
	}
	if len(sc.NoticeSuppressions) != 2 {
		t.Fatalf("invalid condition or suppression premise (check 3): len(sc.NoticeSuppressions) = %d, want %d", len(sc.NoticeSuppressions), 2)
	}
	if sc.Conditions[0].Target.Flag != sc.Flags[0] {
		t.Fatal("invalid condition or suppression premise (check 4): sc.Conditions[0].Target.Flag != sc.Flags[0] = true, want false")
	}
	if sc.Conditions[0].Effect != cli.ConditionEffectAvailability {
		t.Fatal("invalid condition or suppression premise (check 5): sc.Conditions[0].Effect != cli.ConditionEffectAvailability = true, want false")
	}
	if sc.NoticeSuppressions[0].Match != (cli.NoticeMatch{
		Code:     cli.NoticeDeprecatedFlag,
		Severity: cli.NoticeSeverityWarning,
	}) {
		t.Fatal("invalid condition or suppression premise (check 6): sc.NoticeSuppressions[0].Match != (cli.NoticeMatch{   Code:     cli.NoticeDeprecatedFlag,   Severity: cli.NoticeSeverityWarning,  }) = true, want false")
	}

	condition := root.ConditionAt(0)
	suppression := root.NoticeSuppressionAt(0)
	for _, check := range []clitest.DeclarationExpectation{condition.Exists(), condition.Target(clitest.FlagByID(sc.Flags[0])), condition.Effect(cli.ConditionEffectAvailability), condition.Reachability(cli.ReachabilityReachable), suppression.Exists(), suppression.Reachability(cli.ReachabilityReachable), suppression.Match(cli.NoticeMatch{
		Code:     cli.NoticeDeprecatedFlag,
		Severity: cli.NoticeSeverityWarning,
	})} {
		schema.Require(t, check)
		reference.Require(t, check)
		inspection.Require(t, check)
	}
	expectations := []clitest.InspectionExpectation{
		condition.Outcome(cli.EvaluationOutcomeSatisfied),
		suppression.ConditionOutcome(cli.EvaluationOutcomeSatisfied),
		root.NoticeSuppressionAt(1).ConditionOutcome(cli.EvaluationOutcomeUnsatisfied),
	}
	inspection.Require(t, expectations...)
	for _, check := range []clitest.DeclarationExpectation{rule.Exists(), rule.Kind(cli.RuleRequire), rule.Code(""), rule.Sensitive(), rule.Reachability(cli.ReachabilityReachable), rule.SubjectsExactly(clitest.ValueByID(sc.Values[0])), rule.DependenciesExactly(clitest.ValueByID(sc.Values[0]))} {
		schema.Require(t, check)
		reference.Require(t, check)
		inspection.Require(t, check)
	}
	inspection.Require(t, rule.Outcome(cli.EvaluationOutcomeSatisfied), rule.ActivationOutcome(cli.EvaluationOutcomeSatisfied))
}

// Rules can share a code; Advisories cannot share one in a command.
func TestPolicyCodeUniqueness(t *testing.T) {
	t.Parallel()
	run := func(context.Context, *struct{}) error { return nil }
	definition := cli.Definition[struct{}]{
		Name: "tool",
		Run:  run,
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			checkForFixture := func(context.Context, *struct{}, cli.Dependencies) (bool, error) { return true, nil }
			root.Rule.Check("same", checkForFixture)
			checkForCase := func(context.Context, *struct{}, cli.Dependencies) (bool, error) { return false, nil }
			root.Rule.Check("same", checkForCase)
		},
	}
	app := clitest.Compile(t, definition)
	ctx := t.Context()
	inspection := clitest.Inspect(ctx, app, cli.InspectionRequest{})
	raw, err := inspection.Inspection()
	root := clitest.RootCommand()
	rules := raw.Commands[raw.Selection.Command.Root].Rules
	if err == nil {
		t.Fatal("invalid duplicate Rule premise (check 1): err is nil, want non-nil")
	}
	if raw.Truncated {
		t.Fatal("invalid duplicate Rule premise (check 2): raw.Truncated = true, want false")
	}
	if len(rules) != 2 {
		t.Fatalf("invalid duplicate Rule premise (check 3): len(rules) = %d, want %d", len(rules), 2)
	}
	if rules[0].Code != "same" {
		t.Fatal("invalid duplicate Rule premise (check 4): rules[0].Code != \"same\" = true, want false")
	}
	if rules[1].Code != "same" {
		t.Fatal("invalid duplicate Rule premise (check 5): rules[1].Code != \"same\" = true, want false")
	}
	if rules[0].Outcome != cli.EvaluationOutcomeSatisfied {
		t.Fatal("invalid duplicate Rule premise (check 6): rules[0].Outcome != cli.EvaluationOutcomeSatisfied = true, want false")
	}
	if rules[1].Outcome != cli.EvaluationOutcomeUnsatisfied {
		t.Fatal("invalid duplicate Rule premise (check 7): rules[1].Outcome != cli.EvaluationOutcomeUnsatisfied = true, want false")
	}

	failure := clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticRuleViolation).Present())
	expectations := []clitest.InspectionExpectation{
		failure,
		root.RuleAt(0).Outcome(cli.EvaluationOutcomeSatisfied),
		root.RuleAt(1).Outcome(cli.EvaluationOutcomeUnsatisfied),
	}
	inspection.Require(t, expectations...)

	definition.Declare = func(root *cli.CommandBuilder[struct{}]) {
		for range 2 {
			root.Advisory.Always(cli.Advisory{
				Code:     "same",
				Severity: cli.NoticeSeverityWarning,
				Message:  "advice",
			})
		}
	}
	diagnostics := clitest.CompileFails(t, definition)
	diagnostics.Require(t, clitest.Diagnostic(cli.DiagnosticInvalidDeclaration).Present())
	// Dynamic declarations must enforce the same uniqueness at batch admission.
	duplicate := definition.Declare
	definition.Declare = func(root *cli.CommandBuilder[struct{}]) {
		root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[struct{}]) error {
			run := func(context.Context, *struct{}) error { return nil }
			childCommand := cli.Command[struct{}]{
				Name:    "child",
				Run:     run,
				Declare: duplicate,
			}
			batch.Command(childCommand)
			return nil
		})
	}
	fixtureApp := clitest.Compile(t, definition)
	request := cli.InspectionRequest{
		Args: []string{"child"},
	}
	rejected := clitest.Inspect(ctx, fixtureApp, request)
	observed, batchErr := rejected.Inspection()
	if batchErr == nil {
		t.Fatal("invalid duplicate Advisory batch premise (check 1): batchErr is nil, want non-nil")
	}
	if observed.Truncated {
		t.Fatal("invalid duplicate Advisory batch premise (check 2): observed.Truncated = true, want false")
	}
	if len(observed.CommandProviders) != 1 {
		t.Fatalf("invalid duplicate Advisory batch premise (check 3): len(observed.CommandProviders) = %d, want %d", len(observed.CommandProviders), 1)
	}

	for _, p := range observed.CommandProviders {
		if p.Outcome == cli.CommandProviderOutcomeAccepted {
			t.Fatal("invalid batch contribution retained (check 1): p.Outcome == cli.CommandProviderOutcomeAccepted = true, want false")
		}
		if len(p.CommandEntries) != 0 {
			t.Fatalf("invalid batch contribution retained (check 2): len(p.CommandEntries) = %d, want %d", len(p.CommandEntries), 0)
		}
	}
	for _, command := range observed.Commands {
		if command.Name == "child" {
			t.Fatal("duplicate Advisory batch published (check 1): command.Name == \"child\" = true, want false")
		}
		if len(command.Advisories) != 0 {
			t.Fatalf("duplicate Advisory batch published (check 2): len(command.Advisories) = %d, want %d", len(command.Advisories), 0)
		}
	}
	rejected.Require(t, clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticInvalidCommandBatch).Present()))
}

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

package clitest_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

type policyRootConfig struct{ Gate string }

type policyCheckConfig struct{ Value string }

func TestConditionRuleAdvisoryAndSuppressionProofs(t *testing.T) {
	t.Parallel()
	definition := cli.Definition[policyRootConfig]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[policyRootConfig]) {
			gate := root.Values.String(&root.Config.Gate)
			root.Values.Default(gate, "on")
			root.AvailableWhen(root.When.Resolved(gate))
			run := func(context.Context, *policyCheckConfig) error { return nil }
			command := cli.Command[policyCheckConfig]{
				Name: "check",
				Run:  run,
				Declare: func(check *cli.CommandBuilder[policyCheckConfig]) {
					value := check.Values.String(&check.Config.Value)
					check.Flags.ValueFor(value).Long("value")
					checkForFixture := func(context.Context, *policyCheckConfig, cli.Dependencies) (bool, error) {
						return true, nil
					}
					check.Rule.Check("checks-value", checkForFixture).DependsOn(value)
					check.Advisory.Always(cli.Advisory{
						Code:     "advice",
						Severity: cli.NoticeSeverityWarning,
						Message:  "advisory message",
					}).Subject(value)
					check.Advisory.When(check.When.Equal(value, "never"), cli.Advisory{
						Code:     "conditional",
						Severity: cli.NoticeSeverityWarning,
						Message:  "conditional message",
					}).Subject(value)
					check.Advisory.When(check.When.Equal(value, "ready"), cli.Advisory{
						Code:     "matched",
						Severity: cli.NoticeSeverityInformation,
						Message:  "matched message",
					}).Subject(value)
					detect := func(context.Context, *policyCheckConfig, cli.Dependencies) (bool, error) { return false, nil }
					check.Advisory.Detect(detect, cli.Advisory{
						Code:     "detected",
						Severity: cli.NoticeSeverityWarning,
						Message:  "detector message",
					}).Subject(value).DependsOn(value)
					check.Notice.SuppressWhen(check.When.Resolved(value), cli.NoticeMatch{
						AdvisoryCode: "advice",
					})
				},
			}
			root.Subcommands.Command(command)
		},
	}
	app := clitest.Compile(t, definition)
	root := clitest.RootCommand()
	check := clitest.Command("check")
	value := check.ValueAt(0)

	schema := clitest.Schema(app)
	checks := []clitest.DeclarationExpectation{
		root.ConditionAt(0).Exists(),
		root.ConditionAt(0).Effect(cli.ConditionEffectAvailability),
		root.ConditionsExactly(root.ConditionAt(0)),
		root.ConditionAt(0).Expression().Kind(cli.ConditionExpressionResolved),
		root.ConditionAt(0).Expression().OperandCount(0),
		check.RulesExactly(check.Rule("checks-value")),
		check.Rule("checks-value").Kind(cli.RuleCustom),
		check.Rule("checks-value").DependenciesExactly(value),
		check.Advisory("advice").Kind(cli.AdvisoryKindAlways),
		check.Advisory("advice").DependenciesExactly(),
		check.Advisory("conditional").Kind(cli.AdvisoryKindConditional),
		check.Advisory("conditional").Exists(),
		check.Advisory("conditional").Code("conditional"),
		check.Advisory("conditional").Severity(cli.NoticeSeverityWarning),
		check.Advisory("conditional").Reachability(cli.ReachabilityReachable),
		check.Advisory("conditional").SubjectsExactly(value),
		check.Advisory("conditional").DependenciesExactly(),
		check.Advisory("detected").Kind(cli.AdvisoryKindDetector),
		check.Advisory("detected").SubjectsExactly(value),
		check.Advisory("detected").DependenciesExactly(value),
		check.Advisory("advice").Code("advice"),
		check.Advisory("advice").Reachability(cli.ReachabilityReachable),
		check.Advisory("advice").Exists(),
		check.NoticeSuppressionAt(0).Exists(),
		check.NoticeSuppressionAt(0).Reachability(cli.ReachabilityReachable),
		check.Rule("checks-value").Exists(),
		check.Rule("checks-value").Code("checks-value"),
		check.Rule("checks-value").Reachability(cli.ReachabilityReachable),
		root.ConditionAt(0).Reachability(cli.ReachabilityReachable),
		check.Advisory("advice").Severity(cli.NoticeSeverityWarning),
		check.Advisory("advice").SubjectsExactly(value),
		check.NoticeSuppressionAt(0).Match(cli.NoticeMatch{
			AdvisoryCode: "advice",
		}),
		check.NoticeSuppressionsExactly(check.NoticeSuppressionAt(0)),
		clitest.CommandDefaultByID(999999).DoesNotExist(),
		clitest.CommandProviderByID(999999).DoesNotExist(),
		check.ConditionAt(99).DoesNotExist(),
		check.Rule("missing").DoesNotExist(),
		check.Advisory("missing").DoesNotExist(),
		check.NoticeSuppressionAt(99).DoesNotExist(),
	}
	ref := clitest.Reference(app, cli.ReferenceOptions{})
	for _, e := range checks {
		schema.Require(t, e)
		ref.Require(t, e)
	}

	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"check", "--value", "ready"},
	}
	inspection := clitest.Inspect(ctx, app, request)
	for _, e := range checks {
		inspection.Require(t, e)
	}
	inspectionExpectations := []clitest.InspectionExpectation{
		clitest.InspectionReady(),
		root.ConditionAt(0).Outcome(cli.EvaluationOutcomeSatisfied),
		check.Rule("checks-value").Outcome(cli.EvaluationOutcomeSatisfied),
		check.Rule("checks-value").ActivationOutcome(cli.EvaluationOutcomeSatisfied),
		check.RuleAt(0).ActivationOutcome(cli.EvaluationOutcomeSatisfied),
		check.Advisory("advice").Outcome(cli.AdvisoryOutcomeMatched),
		check.Advisory("conditional").Outcome(cli.AdvisoryOutcomeNotMatched),
		check.Advisory("matched").Outcome(cli.AdvisoryOutcomeMatched),
		check.Advisory("matched").ActivationOutcome(cli.EvaluationOutcomeSatisfied),
		check.Advisory("detected").Outcome(cli.AdvisoryOutcomeNotMatched),
		check.Advisory("advice").ActivationOutcome(cli.EvaluationOutcomeSatisfied),
		check.AdvisoryAt(0).ActivationOutcome(cli.EvaluationOutcomeSatisfied),
		check.NoticeSuppressionAt(0).ConditionOutcome(cli.EvaluationOutcomeSatisfied),
		clitest.Notice(cli.NoticeAdvisory).Advisory("advice").Present(),
		clitest.Notice(cli.NoticeAdvisory).Advisory("advice").Suppression(cli.NoticeSuppressionSuppressed),
		clitest.Notice(cli.NoticeAdvisory).Advisory("advice").SuppressedByExactly(check.NoticeSuppressionAt(0)),
	}
	inspection.Require(t, inspectionExpectations...)
}

// The same parent-scoped relation must have the same order and authority in
// every declaration artifact. A closed parent cannot authorize another
// command's policy merely because its code or position is equal.
func TestCommandPolicyCollections(t *testing.T) {
	t.Parallel()
	type config struct{ Gate string }
	failure := errors.New("provider failed")
	for _, partial := range []bool{false, true} {
		run := func(context.Context, *config) error { return nil }
		definition := cli.Definition[config]{
			Name: "policy",
			Help: cli.HelpConfig{
				Disabled: true,
			},
			ShellCompletion: cli.ShellCompletion{
				Disabled: true,
			},
			Run: run,
			Declare: func(root *cli.CommandBuilder[config]) {
				gate := root.Values.String(&root.Config.Gate)
				root.Values.Default(gate, "on")
				declare := func(b *cli.CommandBuilder[config]) {
					b.AvailableWhen(b.When.Resolved(gate))
					b.VisibleWhen(b.When.Equal(gate, "on"))
					for _, code := range []string{"first", "second"} {
						checkForFixture := func(context.Context, *config, cli.Dependencies) (bool, error) { return true, nil }
						b.Rule.Check(cli.RuleCode(code), checkForFixture).DependsOn(gate)
						b.Advisory.Always(cli.Advisory{
							Code:     cli.AdvisoryCode(code),
							Severity: cli.NoticeSeverityWarning,
							Message:  code,
						})
						b.Notice.SuppressWhen(b.When.Resolved(gate), cli.NoticeMatch{
							AdvisoryCode: cli.AdvisoryCode(code),
						})
					}
					b.Signals.Policy(b.Signals.Match.Interrupt().Each(), b.Signals.Action.Ignore())
					b.Signals.Policy(b.Signals.Match.Terminate().Each(), b.Signals.Action.Ignore())
				}
				open := func(context.Context) (cli.SignalStream[string], error) { panic("inspection opened source") }
				source := cli.SignalSource[string]{
					Signals: []cli.SignalDescriptor[string]{{
						Signal:   "interrupt",
						Classes:  cli.SignalClassInterrupt,
						Fidelity: cli.SignalSourceDeliveryFidelityExact,
					}, {
						Signal:   "terminate",
						Classes:  cli.SignalClassTerminate,
						Fidelity: cli.SignalSourceDeliveryFidelityExact,
					}},
					Open: open,
				}
				root.Signals.Source(source)
				declare(root)
				command := cli.Command[config]{
					Name:    "child",
					Declare: declare,
				}
				root.Subcommands.Command(command)
				if partial {
					provideCommands := func(context.Context, *cli.CommandBatch[config]) error { return failure }
					root.Subcommands.CommandsFrom(provideCommands)
				}
			},
		}
		app, compileErr := cli.Compile(definition)
		if compileErr != nil {
			diagnostics := cli.Diagnostics(compileErr)
			t.Fatalf("policy fixture: %v; %+v", compileErr, diagnostics)
		}
		schema := clitest.Schema(app)
		reference := clitest.Reference(app, cli.ReferenceOptions{})
		ctx := t.Context()
		inspection := clitest.Inspect(ctx, app, cli.InspectionRequest{})
		s := schema.Schema()
		sr := s.Commands[s.Root]
		r, refErr := reference.Reference()
		i, err := inspection.Inspection()
		ir := i.Commands[i.Selection.Command.Root]
		// Explicit authored codes and counts establish the order independently of clitest.
		if len(sr.Conditions) != 2 {
			t.Fatalf("invalid schema policy premise (check 1): len(sr.Conditions) = %d, want %d", len(sr.Conditions), 2)
		}
		if len(sr.Rules) != 2 {
			t.Fatalf("invalid schema policy premise (check 2): len(sr.Rules) = %d, want %d", len(sr.Rules), 2)
		}
		if sr.Rules[0].Code != "first" {
			t.Fatal("invalid schema policy premise (check 3): sr.Rules[0].Code != \"first\" = true, want false")
		}
		if sr.Rules[1].Code != "second" {
			t.Fatal("invalid schema policy premise (check 4): sr.Rules[1].Code != \"second\" = true, want false")
		}
		if len(sr.Advisories) != 2 {
			t.Fatalf("invalid schema policy premise (check 5): len(sr.Advisories) = %d, want %d", len(sr.Advisories), 2)
		}
		if sr.Advisories[0].Code != "first" {
			t.Fatal("invalid schema policy premise (check 6): sr.Advisories[0].Code != \"first\" = true, want false")
		}
		if sr.Advisories[1].Code != "second" {
			t.Fatal("invalid schema policy premise (check 7): sr.Advisories[1].Code != \"second\" = true, want false")
		}
		if len(sr.NoticeSuppressions) != 2 {
			t.Fatalf("invalid schema policy premise (check 8): len(sr.NoticeSuppressions) = %d, want %d", len(sr.NoticeSuppressions), 2)
		}
		if len(sr.SignalPolicies) != 2 {
			t.Fatalf("invalid schema policy premise (check 9): len(sr.SignalPolicies) = %d, want %d", len(sr.SignalPolicies), 2)
		}

		if partial { //nolint:nestif // Prescribed split proof guards stay adjacent to their fixture ownership.
			if !errors.Is(err, failure) {
				t.Fatal("invalid partial policy premise (check 1): !errors.Is(err, failure) = true, want false")
			}
			if i.Truncated {
				t.Fatal("invalid partial policy premise (check 2): i.Truncated = true, want false")
			}
			if ir.NamespaceCompleteness != cli.CommandNamespaceIncomplete {
				t.Fatal("invalid partial policy premise (check 3): ir.NamespaceCompleteness != cli.CommandNamespaceIncomplete = true, want false")
			}
		} else {
			if err != nil {
				t.Fatal("invalid complete policy premise (check 1): err is non-nil, want nil")
			}
			if refErr != nil {
				t.Fatal("invalid complete policy premise (check 2): refErr is non-nil, want nil")
			}
			if i.Truncated {
				t.Fatal("invalid complete policy premise (check 3): i.Truncated = true, want false")
			}
			if ir.NamespaceCompleteness != cli.CommandNamespaceComplete {
				t.Fatal("invalid complete policy premise (check 4): ir.NamespaceCompleteness != cli.CommandNamespaceComplete = true, want false")
			}
			if len(ir.Conditions) != 2 {
				t.Fatalf("invalid complete policy premise (check 5): len(ir.Conditions) = %d, want %d", len(ir.Conditions), 2)
			}
			if len(ir.Rules) != 2 {
				t.Fatalf("invalid complete policy premise (check 6): len(ir.Rules) = %d, want %d", len(ir.Rules), 2)
			}
			if len(ir.Advisories) != 2 {
				t.Fatalf("invalid complete policy premise (check 7): len(ir.Advisories) = %d, want %d", len(ir.Advisories), 2)
			}
			if len(ir.NoticeSuppressions) != 2 {
				t.Fatalf("invalid complete policy premise (check 8): len(ir.NoticeSuppressions) = %d, want %d", len(ir.NoticeSuppressions), 2)
			}
			if len(ir.SignalPolicies) != 2 {
				t.Fatalf("invalid complete policy premise (check 9): len(ir.SignalPolicies) = %d, want %d", len(ir.SignalPolicies), 2)
			}
			if !slices.Equal(ir.SignalPolicies, sr.SignalPolicies) {
				t.Fatal("invalid complete policy premise (check 10): !slices.Equal(ir.SignalPolicies, sr.SignalPolicies) = true, want false")
			}
			if len(r.Commands[r.Root].Rules) != 2 {
				t.Fatalf("invalid complete policy premise (check 11): len(r.Commands[r.Root].Rules) = %d, want %d", len(r.Commands[r.Root].Rules), 2)
			}
		}
		root := clitest.RootCommand()
		firstRule, secondRule := root.Rule("first"), root.Rule("second")
		firstAdvice, secondAdvice := root.Advisory("first"), root.Advisory("second")
		firstCondition, secondCondition := root.ConditionAt(0), root.ConditionAt(1)
		firstSuppression, secondSuppression := root.NoticeSuppressionAt(0), root.NoticeSuppressionAt(1)
		firstSignal, secondSignal := root.SignalPolicyAt(0), root.SignalPolicyAt(1)
		checks := []clitest.DeclarationExpectation{root.ConditionsExactly(firstCondition, secondCondition), root.RulesExactly(firstRule, secondRule), root.AdvisoriesExactly(firstAdvice, secondAdvice), root.NoticeSuppressionsExactly(firstSuppression, secondSuppression), root.SignalPoliciesExactly(firstSignal, secondSignal)}
		if partial {
			diagnostic := clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticCommandProviderFailure).Present())
			partialChecks := make([]clitest.InspectionExpectation, 0, 3+len(checks))
			partialChecks = append(
				partialChecks,
				diagnostic,
				root.Rule("missing").DoesNotExist(),
				root.Advisory("missing").DoesNotExist(),
			)
			for _, check := range checks {
				partialChecks = append(partialChecks, check)
			}
			inspection.Require(t, partialChecks...)
			continue
		}
		for _, check := range checks {
			schema.Require(t, check)
			reference.Require(t, check)
			inspection.Require(t, check)
		}
	}
}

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

// A retained command can be complete while the wider observation is
// truncated. Missing policy coordinates cannot establish exact absence then.
func TestPolicyLookupUnderTruncatedInspection(t *testing.T) {
	t.Parallel()
	type config struct{ Gate, Other string }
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
			gate := root.Values.String(&root.Config.Gate)
			root.Values.Default(gate, "present")
			other := root.Flags.String(&root.Config.Other)
			other.Long("other")
			other.AvailableWhen(root.When.Equal(gate, "missing"))
			root.Notice.SuppressWhen(root.When.Equal(gate, "missing"), cli.NoticeMatch{
				Code: cli.NoticeDeprecatedFlag,
			})
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
				batch.Command(cli.Command[config]{
					Name: "remote",
				})
				return nil
			})
			for _, code := range []cli.RuleCode{"first", "second"} {
				check := func(context.Context, *config, cli.Dependencies) (bool, error) { return false, nil }
				root.Rule.Check(code, check).DependsOn(gate)
			}
		},
	}
	app := clitest.Compile(t, definition)
	root := clitest.RootCommand()
	failure := clitest.FailsWith(clitest.DiagnosticAt(0).Present())
	for _, limit := range []int{0, 1} {
		ctx := t.Context()
		request := cli.InspectionRequest{
			Limits: cli.AnalysisLimits{
				Diagnostics: limit,
			},
		}
		proof := clitest.Inspect(ctx, app, request)
		i, err := proof.Inspection()
		command := i.Commands[i.Selection.Command.Root]
		if err == nil {
			t.Fatal("invalid retained policy premise (check 1): err is nil, want non-nil")
		}
		if i.Truncated != (limit == 1) {
			t.Fatal("invalid retained policy premise (check 2): i.Truncated != (limit == 1) = true, want false")
		}
		if len(command.Rules) != 2 {
			t.Fatalf("invalid retained policy premise (check 3): len(command.Rules) = %d, want %d", len(command.Rules), 2)
		}
		if len(command.Values) != 2 {
			t.Fatal("invalid retained policy premise (check 4): len(command.Values) != 2 = true, want false")
		}
		if len(command.CommandProviders) != 1 {
			t.Fatalf("invalid retained policy premise (check 5): len(command.CommandProviders) = %d, want %d", len(command.CommandProviders), 1)
		}
		if len(command.Conditions) != 1 {
			t.Fatalf("invalid retained policy premise (check 6): len(command.Conditions) = %d, want %d", len(command.Conditions), 1)
		}
		if len(command.NoticeSuppressions) != 1 {
			t.Fatalf("invalid retained policy premise (check 7): len(command.NoticeSuppressions) = %d, want %d", len(command.NoticeSuppressions), 1)
		}
		if command.NamespaceCompleteness != cli.CommandNamespaceComplete {
			t.Fatal("invalid retained policy premise (check 8): command.NamespaceCompleteness != cli.CommandNamespaceComplete = true, want false")
		}
		if i.Diagnostics[0].Code != cli.DiagnosticRuleViolation {
			t.Fatalf("invalid retained policy premise (check 9): i.Diagnostics[0].Code = %v, want %v", i.Diagnostics[0].Code, cli.DiagnosticRuleViolation)
		}

		provider := root.ProviderAt(0)
		expectations := []clitest.InspectionExpectation{
			failure,
			root.Rule("first").Exists(),
			root.Rule("first").DependenciesExactly(clitest.ValueByID(command.Values[0])),
			root.Rule("first").Outcome(cli.EvaluationOutcomeUnsatisfied),
			root.Rule("first").ActivationOutcome(cli.EvaluationOutcomeSatisfied),
			root.ConditionAt(0).Outcome(cli.EvaluationOutcomeUnsatisfied),
			root.NoticeSuppressionAt(0).ConditionOutcome(cli.EvaluationOutcomeUnknown),
			provider.Exists(),
			clitest.CommandProviderByID(command.CommandProviders[0]).Exists(),
			provider.Outcome(cli.CommandProviderOutcomeAccepted),
		}
		proof.Require(t, expectations...)
		if limit == 0 {
			missingOwner := clitest.CommandByID(999999)
			expectations := []clitest.InspectionExpectation{
				failure,
				missingOwner.ProviderAt(0).DoesNotExist(),
				missingOwner.ConditionAt(0).DoesNotExist(),
				missingOwner.RuleAt(0).DoesNotExist(),
				root.RuleAt(9).DoesNotExist(),
				root.AdvisoryAt(9).DoesNotExist(),
				root.Rule("missing").DoesNotExist(),
				root.Advisory("missing").DoesNotExist(),
				root.ConditionAt(9).DoesNotExist(),
				root.NoticeSuppressionAt(9).DoesNotExist(),
				root.ProviderAt(9).DoesNotExist(),
				clitest.CommandProviderByID(999999).DoesNotExist(),
				clitest.CommandByID(999999).DoesNotExist(),
				clitest.Command("missing").DoesNotExist(),
				provider.NoLocalization(),
				provider.EntriesExactly(clitest.Command("remote").CanonicalEntry()),
			}
			proof.Require(t, expectations...)
		}
		if limit == 1 {
			expectations := []clitest.InspectionExpectation{
				failure,
				root.Rule("missing").DoesNotExist(),
				root.Advisory("missing").DoesNotExist(),
				root.RuleAt(9).DoesNotExist(),
				root.AdvisoryAt(9).DoesNotExist(),
				root.ConditionAt(9).DoesNotExist(),
				root.NoticeSuppressionAt(9).DoesNotExist(),
				root.ProviderAt(9).DoesNotExist(),
				root.Command("missing").DoesNotExist(),
				clitest.CommandProviderByID(999999).DoesNotExist(),
				clitest.CommandByID(999999).DoesNotExist(),
				clitest.Command("missing").DoesNotExist(),
			}
			proof.Require(t, expectations...)
		}
	}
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

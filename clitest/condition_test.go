package clitest_test

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

// A compound condition preserves its ordered children and is the same
// expression that activates an advisory. The conditions are authored through
// the public builder; the test never constructs a private schema record.
func TestConditionExpressionChildrenAndAdvisoryActivation(t *testing.T) {
	t.Parallel()
	type config struct {
		First  string
		Second string
		Labels map[string]string
	}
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
			first := root.Flags.String(&root.Config.First)
			first.Long("first")
			second := root.Flags.String(&root.Config.Second)
			second.Long("second")
			root.VisibleWhen(root.When.All(root.When.Equal(first, "on"), root.When.Equal(second, "yes")))
			root.Advisory.When(root.When.Equal(first, "warn"), cli.Advisory{
				Code:     "warn",
				Severity: cli.NoticeSeverityWarning,
				Message:  "warn",
			})
			labels := root.Values.Keyed(&root.Config.Labels, cli.Value.Keyed(cli.Value.String(), cli.Value.String()))
			root.Values.EnvironmentPrefix(labels, "TOOL_LABEL_")
		},
	}
	app := clitest.Compile(t, definition)
	schema := clitest.Schema(app)
	first := clitest.RootCommand().Flag("--first").Value()
	second := clitest.RootCommand().Flag("--second").Value()
	condition := clitest.RootCommand().ConditionAt(0).Expression()
	advisory := clitest.RootCommand().AdvisoryAt(0).Activation()
	labels := clitest.RootCommand().Environment("TOOL_LABEL_")
	schemaExpectations := []clitest.SchemaExpectation{
		condition.Kind(cli.ConditionExpressionAll),
		condition.ChildCount(2),
		condition.ChildAt(0).Kind(cli.ConditionExpressionEqual),
		condition.ChildAt(0).Destination(first),
		condition.ChildAt(1).Destination(second),
		advisory.Kind(cli.ConditionExpressionEqual),
		advisory.Destination(first),
		labels.Exists(),
		labels.Prefix(),
	}
	schema.Require(t, schemaExpectations...)
}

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

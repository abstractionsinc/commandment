package conformance

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

type policySelectorConfig struct{ Selector string }

type policyValueStringConfig struct{ Value string }

func declarePolicyFixture(root *cli.CommandBuilder[policySelectorConfig]) {
	selector := root.Values.String(&root.Config.Selector)
	condition := root.When.Equal(selector, "on")
	root.Flags.ValueFor(selector).Long("selector")
	root.Subcommands.Command(cli.Command[struct{}]{
		Name: "child",
	}).DefaultWhen(condition)
}

func TestApplyPolicyAnalysisPreservesPolicySemantics(t *testing.T) {
	t.Parallel()
	type config = policySelectorConfig
	definition := cli.Definition[config]{
		Name:    "tool",
		Declare: declarePolicyFixture,
	}
	app := clitest.Compile(t, definition)
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{
		Args: []string{"--selector", "on"},
	}).Require(t,
		clitest.DiagnosticsExactly(),
	)
}

func TestPolicyAnalysisFailuresPreservePolicy(t *testing.T) {
	t.Parallel()

	t.Run("rule evaluation failure", func(t *testing.T) {
		t.Parallel()
		cause := errors.New("rule failed")
		definition := cli.Definition[struct{}]{
			Name: "tool",
			Declare: func(root *cli.CommandBuilder[struct{}]) {
				root.Rule.Check(
					"failed",
					func(context.Context, *struct{}, cli.Dependencies) (bool, error) { return false, cause },
				)
			},
			Run: func(context.Context, *struct{}) error { return nil },
		}
		app := clitest.Compile(t, definition)
		diagnostic := clitest.Diagnostic(cli.DiagnosticRuleEvaluationFailure).Rule("failed")
		proof := clitest.Inspect(t.Context(), app, cli.InspectionRequest{})
		proof.Require(t,
			clitest.FailsWith(diagnostic.Present()),
			clitest.RootCommand().RuleAt(0).Outcome(cli.EvaluationOutcomeFailed),
			diagnostic.RuleKind(cli.RuleCustom),
		)
		_, inspectErr := proof.Inspection()
		if !errors.Is(inspectErr, cause) {
			t.Fatalf("Inspect() error = %v, want cause", inspectErr)
		}
		runErr := app.Run(t.Context(), cli.RunRequest{})
		if !errors.Is(runErr, cause) {
			t.Fatalf("Run() error = %v, want cause", runErr)
		}
		clitest.Diagnostics(runErr).Require(t, diagnostic.Present(), diagnostic.RuleKind(cli.RuleCustom))
	})

	t.Run("invalid rule result", func(t *testing.T) {
		t.Parallel()
		definition := cli.Definition[struct{}]{
			Name: "tool",
			Declare: func(root *cli.CommandBuilder[struct{}]) {
				root.Rule.Validate(
					"invalid",
					func(context.Context, *struct{}, cli.Dependencies) ([]cli.Violation, error) {
						violation := cli.Violation{
							Kind: cli.ViolationUnknown,
						}
						return []cli.Violation{violation}, nil
					},
				)
			},
			Run: func(context.Context, *struct{}) error { return nil },
		}
		app := clitest.Compile(t, definition)
		diagnostic := clitest.Diagnostic(cli.DiagnosticInvalidRuleResult).Rule("invalid")
		clitest.Inspect(t.Context(), app, cli.InspectionRequest{}).Require(t,
			clitest.FailsWith(diagnostic.Present()),
			diagnostic.RuleKind(cli.RuleCustom),
		)
		runErr := app.Run(t.Context(), cli.RunRequest{})
		if runErr == nil {
			t.Fatal("Run() error = nil, want invalid rule result")
		}
		clitest.Diagnostics(runErr).Require(t, diagnostic.Present(), diagnostic.RuleKind(cli.RuleCustom))
	})

	t.Run("advisory evaluation failure", func(t *testing.T) {
		t.Parallel()
		cause := errors.New("advisory failed")
		definition := cli.Definition[struct{}]{
			Name: "tool",
			Declare: func(root *cli.CommandBuilder[struct{}]) {
				root.Advisory.Detect(
					func(context.Context, *struct{}, cli.Dependencies) (bool, error) { return false, cause },
					cli.Advisory{
						Code:     "failed",
						Severity: cli.NoticeSeverityWarning,
						Message:  "failed",
					},
				)
			},
			Run: func(context.Context, *struct{}) error { return nil },
		}
		app := clitest.Compile(t, definition)
		diagnostic := clitest.Diagnostic(cli.DiagnosticAdvisoryEvaluationFailure).Advisory("failed")
		proof := clitest.Inspect(t.Context(), app, cli.InspectionRequest{})
		proof.Require(t, clitest.FailsWith(diagnostic.Present()))
		_, inspectErr := proof.Inspection()
		if !errors.Is(inspectErr, cause) {
			t.Fatalf("Inspect() error = %v, want cause", inspectErr)
		}
		runErr := app.Run(t.Context(), cli.RunRequest{})
		if !errors.Is(runErr, cause) {
			t.Fatalf("Run() error = %v, want cause", runErr)
		}
		clitest.Diagnostics(runErr).Require(t, diagnostic.Present())
	})
}

func TestPolicyFailureDetailsTruncatesViolations(t *testing.T) {
	t.Parallel()
	definition := cli.Definition[struct{}]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			root.Rule.Validate("many", func(context.Context, *struct{}, cli.Dependencies) ([]cli.Violation, error) {
				firstViolation := cli.Violation{
					Kind: cli.ViolationInvalid,
				}
				secondViolation := cli.Violation{
					Kind: cli.ViolationInvalid,
				}
				return []cli.Violation{firstViolation, secondViolation}, nil
			})
		},
		Run: func(context.Context, *struct{}) error { return nil },
	}
	app := clitest.Compile(t, definition)
	request := cli.RunRequest{
		Limits: cli.AnalysisLimits{
			Diagnostics: 1,
		},
	}
	err := app.Run(t.Context(), request)
	if err == nil {
		t.Fatal("Run() error = nil, want rule violation")
	}
	diagnostic := clitest.DiagnosticAt(0)
	clitest.Diagnostics(err).Require(t,
		diagnostic.Code(cli.DiagnosticRuleViolation),
		diagnostic.Rule("many").RuleKind(cli.RuleCustom),
		clitest.DiagnosticsTruncated(),
	)
}

func TestPolicySkippedRuleAndUnmatchedAdvisoryPreservePublic(t *testing.T) {
	t.Parallel()
	type config = policyValueStringConfig
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			value := root.Values.String(&root.Config.Value)
			root.Values.Default(value, "default")
			root.Rule.When(root.Rule.ContributedBy(value, cli.ValueProducerKindEnvironment)).Require(value)
			root.Advisory.Detect(func(context.Context, *config, cli.Dependencies) (bool, error) {
				return false, nil
			}, cli.Advisory{
				Code:     "not-matched",
				Severity: cli.NoticeSeverityInformation,
				Message:  "not matched",
			})
		},
	}
	app := clitest.Compile(t, definition)
	root := clitest.RootCommand()
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{}).Require(t,
		root.RuleAt(0).ActivationOutcome(cli.EvaluationOutcomeUnsatisfied),
		root.RuleAt(0).Outcome(cli.EvaluationOutcomeSkipped),
		root.Advisory("not-matched").Outcome(cli.AdvisoryOutcomeNotMatched),
	)
}

func TestPolicyBlockedDependenciesPreservePublic(t *testing.T) {
	t.Parallel()
	type config = policyValueStringConfig
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			value := root.Values.String(&root.Config.Value)
			root.Rule.Check("blocked", func(context.Context, *config, cli.Dependencies) (bool, error) {
				t.Fatal("blocked rule callback executed")
				return true, nil
			}).DependsOn(value)
			root.Advisory.Detect(func(context.Context, *config, cli.Dependencies) (bool, error) {
				t.Fatal("blocked advisory callback executed")
				return true, nil
			}, cli.Advisory{
				Code:     "blocked",
				Severity: cli.NoticeSeverityInformation,
				Message:  "blocked",
			}).DependsOn(value)
		},
	}
	app := clitest.Compile(t, definition)
	root := clitest.RootCommand()
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{}).Require(t,
		root.Rule("blocked").Outcome(cli.EvaluationOutcomeSkipped),
		root.Advisory("blocked").Outcome(cli.AdvisoryOutcomeBlocked),
	)
}

type profileValuePolicyCompositionProfileActiveSeedInactiveSeedSelectedConfig struct {
	Profile      string
	ActiveSeed   string
	InactiveSeed string
	Selected     string
}

func TestSelectedProfileEvaluatesOnlyItsValueAndPolicyGraph(t *testing.T) {
	t.Parallel()
	type config = profileValuePolicyCompositionProfileActiveSeedInactiveSeedSelectedConfig

	var activeSeedCalls, activeValueCalls, inactiveSeedCalls, inactiveValueCalls int
	var activeRuleCalls, activeAdvisoryCalls, inactiveRuleCalls, inactiveAdvisoryCalls int
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			profileDomain := cli.Value.Domain(cli.Value.Assign[string](), func(domain *cli.ValueDomainBuilder[string]) {
				domain.Value("active", "active")
				domain.Value("inactive", "inactive")
			})
			profile := root.Values.Value(&root.Config.Profile, profileDomain)
			root.Values.Default(profile, "active")
			activeSeed := root.Values.String(&root.Config.ActiveSeed)
			inactiveSeed := root.Values.String(&root.Config.InactiveSeed)
			selected := root.Values.String(&root.Config.Selected)

			root.Profiles.Switch(profile, func(cases *cli.GrammarProfileCases[config, string]) {
				cases.Case("active", func(active *cli.CommandBuilder[config]) {
					active.Values.ComputedDefault(
						activeSeed,
						cli.Value.ComputedBy(func(context.Context, *config, cli.Dependencies) (string, error) {
							activeSeedCalls++
							return "active-seed", nil
						}),
					)
					active.Values.ComputedDefault(
						selected,
						cli.Value.ComputedBy(func(_ context.Context, _ *config, dependencies cli.Dependencies) (string, error) {
							activeValueCalls++
							seed, ok := dependencies.Get(activeSeed)
							if !ok || seed != "active-seed" {
								t.Fatalf("active selected-value dependency = %q, %v", seed, ok)
							}
							return seed + ":selected", nil
						}).
							From(activeSeed),
					)
					active.Rule.Check("active-selected", func(_ context.Context, _ *config, dependencies cli.Dependencies) (bool, error) {
						activeRuleCalls++
						value, ok := dependencies.Get(selected)
						return ok && value == "active-seed:selected", nil
					}).
						Subject(selected).
						DependsOn(selected)
					active.Advisory.Detect(func(_ context.Context, _ *config, dependencies cli.Dependencies) (bool, error) {
						activeAdvisoryCalls++
						value, ok := dependencies.Get(selected)
						return ok && value == "active-seed:selected", nil
					}, cli.Advisory{
						Code:     "active-selected",
						Severity: cli.NoticeSeverityInformation,
						Message:  "active selected",
					}).
						Subject(selected).
						DependsOn(selected)
				})
				cases.Default(func(inactive *cli.CommandBuilder[config]) {
					inactive.Values.ComputedDefault(
						inactiveSeed,
						cli.Value.ComputedBy(func(context.Context, *config, cli.Dependencies) (string, error) {
							inactiveSeedCalls++
							return "inactive-seed", nil
						}),
					)
					inactive.Values.ComputedDefault(
						selected,
						cli.Value.ComputedBy(func(_ context.Context, _ *config, dependencies cli.Dependencies) (string, error) {
							inactiveValueCalls++
							seed, _ := dependencies.Get(inactiveSeed)
							return seed + ":selected", nil
						}).
							From(inactiveSeed),
					)
					inactive.Rule.Check("inactive-selected", func(context.Context, *config, cli.Dependencies) (bool, error) {
						inactiveRuleCalls++
						return false, nil
					}).
						Subject(selected).
						DependsOn(selected)
					inactive.Advisory.Detect(func(context.Context, *config, cli.Dependencies) (bool, error) {
						inactiveAdvisoryCalls++
						return true, nil
					}, cli.Advisory{
						Code:     "inactive-selected",
						Severity: cli.NoticeSeverityWarning,
						Message:  "inactive selected",
					}).Subject(selected).DependsOn(selected)
				})
			})
		},
	}
	app := clitest.Compile(t, definition)

	root := clitest.RootCommand()
	profile := root.ValueAt(0)
	activeSeed := root.ValueAt(1)
	selected := root.ValueAt(3)
	producer := selected.ProducerAt(0)
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{}).Require(t,
		clitest.InspectionReady(),
		profile.Resolved(), profile.Text("active"),
		activeSeed.Resolved(), activeSeed.Text("active-seed"),
		selected.Resolved(), selected.Text("active-seed:selected"),
		selected.ProducersExactly(producer),
		producer.Kind(cli.ValueProducerKindComputedDefault),
		producer.Outcome(cli.ValueProducerOutcomeContributed), producer.DependenciesExactly(activeSeed),
		root.Rule("active-selected").Outcome(cli.EvaluationOutcomeSatisfied),
		root.Advisory("active-selected").Outcome(cli.AdvisoryOutcomeMatched),
		clitest.NoticesExactly(clitest.Notice(cli.NoticeAdvisory).Advisory("active-selected")),
	)
	if activeSeedCalls != 1 || activeValueCalls != 1 || activeRuleCalls != 1 || activeAdvisoryCalls != 1 {
		t.Fatalf(
			"active calls seed/value/rule/advisory = %d/%d/%d/%d, want 1/1/1/1",
			activeSeedCalls,
			activeValueCalls,
			activeRuleCalls,
			activeAdvisoryCalls,
		)
	}
	if inactiveSeedCalls != 0 || inactiveValueCalls != 0 || inactiveRuleCalls != 0 || inactiveAdvisoryCalls != 0 {
		t.Fatalf(
			"inactive-profile work leaked: seed/value/rule/advisory = %d/%d/%d/%d",
			inactiveSeedCalls,
			inactiveValueCalls,
			inactiveRuleCalls,
			inactiveAdvisoryCalls,
		)
	}
}

func TestPolicyEvaluationProjectsSkippedNotMatchedAndBlockedStates(t *testing.T) {
	t.Parallel()
	type config struct {
		Value   string
		Missing string
	}
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			value := root.Values.String(&root.Config.Value)
			root.Values.Default(value, "default")
			root.Rule.When(root.Rule.ContributedBy(value, cli.ValueProducerKindEnvironment)).Require(value)
			root.Advisory.Detect(func(context.Context, *config, cli.Dependencies) (bool, error) {
				return false, nil
			}, cli.Advisory{
				Code:     "not-matched",
				Severity: cli.NoticeSeverityInformation,
				Message:  "not matched",
			})

			missing := root.Values.String(&root.Config.Missing)
			root.Rule.Check("blocked", func(context.Context, *config, cli.Dependencies) (bool, error) {
				t.Fatal("blocked rule callback executed")
				return true, nil
			}).DependsOn(missing)
			root.Advisory.Detect(func(context.Context, *config, cli.Dependencies) (bool, error) {
				t.Fatal("blocked advisory callback executed")
				return true, nil
			}, cli.Advisory{
				Code:     "blocked",
				Severity: cli.NoticeSeverityInformation,
				Message:  "blocked",
			}).DependsOn(missing)
		},
	}
	app := clitest.Compile(t, definition)
	root := clitest.RootCommand()
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{}).Require(t,
		root.RuleAt(0).ActivationOutcome(cli.EvaluationOutcomeUnsatisfied),
		root.RuleAt(0).Outcome(cli.EvaluationOutcomeSkipped),
		root.Advisory("not-matched").Outcome(cli.AdvisoryOutcomeNotMatched),
		root.Rule("blocked").Outcome(cli.EvaluationOutcomeSkipped),
		root.Advisory("blocked").Outcome(cli.AdvisoryOutcomeBlocked),
	)
}

func TestBuiltinRuleEvaluatorsReportSatisfiedAndUnsatisfied(t *testing.T) {
	t.Parallel()
	type config struct{ Value string }
	definition := cli.Definition[config]{Name: "alienctl", Run: func(context.Context, *config) error { return nil }, Declare: func(root *cli.CommandBuilder[config]) {
		value := root.Values.String(&root.Config.Value)
		root.Flags.ValueFor(value).Long("value")
		root.Rule.NotEmpty(value)
		root.Rule.Equal(value, "ok")
		root.Rule.In(value, "ok", "fine")
		root.Rule.Match(value, "^ok$")
	}}
	app := clitest.Compile(t, definition)
	satisfied := clitest.RootCommand().RuleAt(0)
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{
		Args: []string{"--value", "ok"},
	}).Require(t,
		satisfied.Outcome(cli.EvaluationOutcomeSatisfied),
		clitest.RootCommand().RuleAt(1).Outcome(cli.EvaluationOutcomeSatisfied),
		clitest.RootCommand().RuleAt(2).Outcome(cli.EvaluationOutcomeSatisfied),
		clitest.RootCommand().RuleAt(3).Outcome(cli.EvaluationOutcomeSatisfied),
	)
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{
		Args: []string{"--value", "wrong"},
	}).Require(t,
		clitest.FailsWith(clitest.DiagnosticAt(0).Code(cli.DiagnosticRuleViolation)),
		clitest.RootCommand().RuleAt(1).Outcome(cli.EvaluationOutcomeUnsatisfied),
		clitest.RootCommand().RuleAt(2).Outcome(cli.EvaluationOutcomeUnsatisfied),
		clitest.RootCommand().RuleAt(3).Outcome(cli.EvaluationOutcomeUnsatisfied),
	)
}

func TestCustomRuleCallbacksPreserveViolationAndErrorIdentity(t *testing.T) {
	t.Parallel()
	type config struct{}
	failure := errors.New("validation callback error")
	definition := cli.Definition[config]{Name: "alienctl", Run: func(context.Context, *config) error { return nil }, Declare: func(root *cli.CommandBuilder[config]) {
		root.Rule.Check("check", func(context.Context, *config, cli.Dependencies) (bool, error) { return false, nil })
		root.Rule.Validate("validate", func(context.Context, *config, cli.Dependencies) ([]cli.Violation, error) {
			return []cli.Violation{{
				Kind: cli.ViolationInvalid,
			}}, failure
		})
	}}
	app := clitest.Compile(t, definition)
	root := clitest.RootCommand()
	proof := clitest.Inspect(t.Context(), app, cli.InspectionRequest{})
	proof.Require(t, clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticRuleEvaluationFailure).Rule("validate").Present()), root.Rule("check").Outcome(cli.EvaluationOutcomeUnsatisfied), root.Rule("validate").Outcome(cli.EvaluationOutcomeFailed))
	_, err := proof.Inspection()
	if !errors.Is(err, failure) {
		t.Fatalf("callback error identity lost: %v", err)
	}
}

func TestRulePresenceDoesNotTreatGoZeroAsAbsent(t *testing.T) {
	t.Parallel()
	type config struct {
		Enabled bool
		Count   int
		Label   string
	}
	definition := cli.Definition[config]{Name: "zero-presence", Declare: func(root *cli.CommandBuilder[config]) {
		enabled := root.Values.Bool(&root.Config.Enabled)
		count := root.Values.Int(&root.Config.Count)
		label := root.Values.String(&root.Config.Label)
		root.Flags.ValueFor(enabled).Long("enabled")
		root.Flags.ValueFor(count).Long("count")
		root.Flags.ValueFor(label).Long("label")
		root.Rule.Require(enabled)
		root.Rule.Require(count)
		root.Rule.Require(label)
	}, Run: func(context.Context, *config) error { return nil }}
	app := clitest.Compile(t, definition)
	root := clitest.RootCommand()
	args := []string{"--enabled=false", "--count", "0", "--label", ""}
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{Args: args}).Require(t,
		clitest.InspectionReady(),
		root.RuleAt(0).Outcome(cli.EvaluationOutcomeSatisfied),
		root.RuleAt(1).Outcome(cli.EvaluationOutcomeSatisfied),
		root.RuleAt(2).Outcome(cli.EvaluationOutcomeSatisfied),
		clitest.DiagnosticsExactly())
	if err := app.Run(t.Context(), cli.RunRequest{Args: args}); err != nil {
		t.Fatalf("resolved Go-zero values rejected: %v", err)
	}
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{}).Require(t,
		clitest.FailsWith(clitest.DiagnosticsExactly(clitest.DiagnosticAt(0), clitest.DiagnosticAt(1), clitest.DiagnosticAt(2))),
		clitest.InspectionRejected(),
		root.RuleAt(0).Outcome(cli.EvaluationOutcomeUnsatisfied),
		root.RuleAt(1).Outcome(cli.EvaluationOutcomeUnsatisfied),
		root.RuleAt(2).Outcome(cli.EvaluationOutcomeUnsatisfied))
}

func TestProviderInvalidRuleBatchDiscardsRuleIDsAndExecution(t *testing.T) {
	t.Parallel()
	type config struct{ Source string }
	var foreign cli.Destination[config, string]
	definition := cli.Definition[config]{Name: "foreign", Declare: func(root *cli.CommandBuilder[config]) {
		foreign = root.Values.String(&root.Config.Source)
	}}
	clitest.Compile(t, definition)
	var ruleCalls, handlerCalls, advisoryCalls int
	appDefinition := cli.Definition[config]{Name: "provider-policy", Declare: func(root *cli.CommandBuilder[config]) {
		root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
			batch.Command(cli.Command[config]{Name: "good", Run: func(context.Context, *config) error { handlerCalls++; return nil }})
			batch.Command(cli.Command[config]{Name: "bad", Declare: func(child *cli.CommandBuilder[config]) {
				child.Rule.Check("foreign", func(context.Context, *config, cli.Dependencies) (bool, error) { ruleCalls++; return true, nil }).DependsOn(foreign)
				child.Advisory.Detect(func(context.Context, *config, cli.Dependencies) (bool, error) { advisoryCalls++; return true, nil }, cli.Advisory{Code: "never", Severity: cli.NoticeSeverityInformation, Message: "never"})
			}, Run: func(context.Context, *config) error { handlerCalls++; return nil }})
			return nil
		})
	}}
	app := clitest.Compile(t, appDefinition)
	proof := clitest.Inspect(t.Context(), app, cli.InspectionRequest{Args: []string{"bad"}})
	proof.Require(t, clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticInvalidCommandBatch).Present()), clitest.InspectionRejected(), clitest.RootCommand().Command("bad").ObservedDoesNotExist())
	inspection, err := proof.Inspection()
	if err == nil {
		t.Fatal("invalid provider policy batch accepted")
	}
	for _, command := range inspection.Commands {
		if len(command.Rules) != 0 {
			t.Fatalf("invalid provider batch committed Rule declarations on command %#v", command)
		}
	}
	if ruleCalls != 0 || advisoryCalls != 0 || handlerCalls != 0 {
		t.Fatalf("invalid provider batch invoked callbacks=%d/%d/%d", ruleCalls, advisoryCalls, handlerCalls)
	}
}

func TestAdvisoryEvaluationCompletesBeforeDeliveryAndAfterBlockingRules(t *testing.T) {
	t.Parallel()
	type config struct{}
	blockCalls, advisoryCalls, notifyCalls := 0, 0, 0
	definition := cli.Definition[config]{
		Name: "advisory-order", Help: cli.HelpConfig{Disabled: true},
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Rule.Check("block", func(context.Context, *config, cli.Dependencies) (bool, error) {
				blockCalls++
				return false, nil
			})
			root.Advisory.Detect(func(context.Context, *config, cli.Dependencies) (bool, error) {
				advisoryCalls++
				return true, nil
			}, cli.Advisory{Code: "blocked", Severity: cli.NoticeSeverityWarning, Message: "blocked"})
		},
		Run: func(context.Context, *config) error { return nil },
	}
	app := clitest.Compile(t, definition)
	request := cli.RunRequest{Notify: func(context.Context, cli.Notice) error {
		notifyCalls++
		return nil
	}}
	if err := app.Run(t.Context(), request); err == nil {
		t.Fatal("Run() error = nil, want blocking Rule failure")
	}
	if blockCalls != 1 || advisoryCalls != 0 || notifyCalls != 0 {
		t.Fatalf("blocking Rule calls=%d Advisory calls=%d Notify calls=%d, want 1/0/0", blockCalls, advisoryCalls, notifyCalls)
	}
}

func TestAdvisoriesNormalizeBeforeAnyDeliveryBegins(t *testing.T) {
	t.Parallel()
	type config struct{}
	type order struct{ events []string }
	var sequence order
	definition := cli.Definition[config]{
		Name: "advisory-normalize", Help: cli.HelpConfig{Disabled: true},
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Advisory.Detect(func(context.Context, *config, cli.Dependencies) (bool, error) {
				sequence.events = append(sequence.events, "detect:first")
				return true, nil
			}, cli.Advisory{Code: "first", Severity: cli.NoticeSeverityInformation, Message: "first"})
			root.Advisory.Detect(func(context.Context, *config, cli.Dependencies) (bool, error) {
				if len(sequence.events) != 1 {
					t.Fatalf("second Advisory observed prior delivery events: %v", sequence.events)
				}
				sequence.events = append(sequence.events, "detect:second")
				return true, nil
			}, cli.Advisory{Code: "second", Severity: cli.NoticeSeverityInformation, Message: "second"})
		},
		Run: func(context.Context, *config) error { return nil },
	}
	app := clitest.Compile(t, definition)
	request := cli.RunRequest{Notify: func(_ context.Context, notice cli.Notice) error {
		sequence.events = append(sequence.events, "notify:"+string(notice.AdvisoryCode))
		return nil
	}}
	if err := app.Run(t.Context(), request); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	want := []string{"detect:first", "detect:second", "notify:first", "notify:second"}
	if got := fmt.Sprint(sequence.events); got != fmt.Sprint(want) {
		t.Fatalf("advisory event order = %v, want %v", got, want)
	}
}

func TestLogicalConditionChildOrderIsSemanticallyCommutative(t *testing.T) {
	t.Parallel()
	type config struct{ A, B string }
	outcomes := make([]cli.EvaluationOutcome, 0, 2)
	for _, reverse := range []bool{false, true} {
		definition := cli.Definition[config]{
			Name: "condition-order",
			Declare: func(root *cli.CommandBuilder[config]) {
				a := root.Values.String(&root.Config.A)
				b := root.Values.String(&root.Config.B)
				root.Values.Default(a, "x")
				root.Values.Default(b, "y")
				first := root.When.Equal(a, "x")
				second := root.When.Equal(b, "y")
				condition := root.When.All(first, second)
				if reverse {
					condition = root.When.All(second, first)
				}
				root.Rule.When(condition).Check("ordered", func(context.Context, *config, cli.Dependencies) (bool, error) {
					return true, nil
				})
			},
		}
		app := clitest.Compile(t, definition)
		inspection, err := app.Inspect(t.Context(), cli.InspectionRequest{})
		if err != nil || inspection.Status != cli.InspectionStatusReady {
			t.Fatalf("Inspect(reverse=%v) status=%v err=%v", reverse, inspection.Status, err)
		}
		outcomes = append(outcomes, inspection.Commands[inspection.Selection.Command.Root].Rules[0].Outcome)
	}
	if outcomes[0] != outcomes[1] {
		t.Fatalf("permuted logical condition outcomes differ: %v vs %v", outcomes[0], outcomes[1])
	}
}

func TestCustomValidateDiscardsValidatedPrefixOnError(t *testing.T) {
	t.Parallel()
	type config struct{}
	cause := errors.New("validate tail failure")
	definition := cli.Definition[config]{
		Name: "validate-atomic",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Rule.Validate("atomic", func(context.Context, *config, cli.Dependencies) ([]cli.Violation, error) {
				return []cli.Violation{{Kind: cli.ViolationInvalid}}, cause
			})
		},
		Run: func(context.Context, *config) error { return nil },
	}
	app := clitest.Compile(t, definition)
	proof := clitest.Inspect(t.Context(), app, cli.InspectionRequest{})
	proof.Require(t,
		clitest.InspectionRejected(),
		clitest.FailsWith(clitest.DiagnosticsExactly(clitest.DiagnosticAt(0))),
		clitest.Diagnostic(cli.DiagnosticRuleEvaluationFailure).Present(),
		clitest.Diagnostic(cli.DiagnosticRuleViolation).Absent(),
		clitest.RootCommand().Rule("atomic").Outcome(cli.EvaluationOutcomeFailed),
	)
	if _, err := proof.Inspection(); !errors.Is(err, cause) {
		t.Fatalf("Inspect() error = %v, want validation cause", err)
	}
}

func TestRuleDeclarationOrderAndValidatorSliceOrderAreStable(t *testing.T) {
	t.Parallel()
	type config struct{}
	definition := cli.Definition[config]{
		Name: "rule-order",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Rule.Check("first", func(context.Context, *config, cli.Dependencies) (bool, error) { return false, nil })
			root.Rule.Validate("second", func(context.Context, *config, cli.Dependencies) ([]cli.Violation, error) {
				return []cli.Violation{
					{Kind: cli.ViolationInvalid},
					{Kind: cli.ViolationInvalid},
				}, nil
			})
		},
		Run: func(context.Context, *config) error { return nil },
	}
	app := clitest.Compile(t, definition)
	proof := clitest.Inspect(t.Context(), app, cli.InspectionRequest{})
	proof.Require(t,
		clitest.InspectionRejected(),
		clitest.FailsWith(clitest.DiagnosticsExactly(
			clitest.DiagnosticAt(0).Rule("first"),
			clitest.DiagnosticAt(1).Rule("second"),
			clitest.DiagnosticAt(2).Rule("second"),
		)),
	)
}

func TestCustomValidateSatisfiedAndOrderedViolationCases(t *testing.T) {
	t.Parallel()
	type config struct{}
	definition := cli.Definition[config]{
		Name: "validate-cases",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Rule.Validate("empty", func(context.Context, *config, cli.Dependencies) ([]cli.Violation, error) {
				return nil, nil
			})
			root.Rule.Validate("ordered", func(context.Context, *config, cli.Dependencies) ([]cli.Violation, error) {
				return []cli.Violation{
					{Kind: cli.ViolationInvalid},
					{Kind: cli.ViolationInvalid},
				}, nil
			})
		},
		Run: func(context.Context, *config) error { return nil },
	}
	app := clitest.Compile(t, definition)
	root := clitest.RootCommand()
	proof := clitest.Inspect(t.Context(), app, cli.InspectionRequest{})
	proof.Require(t,
		clitest.InspectionRejected(),
		root.Rule("empty").Outcome(cli.EvaluationOutcomeSatisfied),
		root.Rule("ordered").Outcome(cli.EvaluationOutcomeUnsatisfied),
		clitest.FailsWith(clitest.DiagnosticsExactly(clitest.DiagnosticAt(0), clitest.DiagnosticAt(1))),
	)
}

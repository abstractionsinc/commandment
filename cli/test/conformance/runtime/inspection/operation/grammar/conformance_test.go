package conformance

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func assertRejectedInspection[T any](t *testing.T, definition cli.Definition[T], args []string, code cli.DiagnosticCode) {
	t.Helper()
	app := clitest.Compile(t, definition)
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{
		Args: args,
	}).Require(t,
		clitest.InspectionRejected(), clitest.FailsWith(clitest.Diagnostic(code).Present()))
}

type inspectionRestConfig struct{ Rest []string }

type inspectionPassConfig struct{ Pass []string }

type inspectionPassVerboseConfig struct {
	Verbose, Other bool
	Pass           []string
}

type inspectionValueConfig2 struct{ Value int }

type inspectionRootOnlyConfig struct{ RootOnly bool }

type inspectionVerboseConfig2 struct{ Verbose bool }

type inspectionVerboseVersionConfig struct {
	Verbose bool
	Version bool
}

type inspectionGateConfig struct{ Gate string }

type inspectionGateModeConfig struct {
	Gate string
	Mode string
}

type inspectionGateValueConfig struct {
	Gate  string
	Value string
}

type inspectionCountConfig struct{ Count int }

type inspectionValueConfig struct{ Value string }

func TestInspectApplicationRejectsInvalidLocale(t *testing.T) {
	t.Parallel()
	definition := cli.Definition[struct{}]{
		Name: "tool",
		Localization: cli.Localization{
			DefaultLocale: "en",
		},
	}
	app := clitest.Compile(t, definition)
	request := cli.InspectionRequest{
		Locale: "not_a_locale",
	}
	proof := clitest.Inspect(t.Context(), app, request)
	proof.Require(
		t,
		clitest.InspectionRejected(),
		clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticInvalidValue).Present()),
	)
}

func TestCloneRuleOperandsPreservesInspectionSemantics(t *testing.T) {
	t.Parallel()
	type config = inspectionCountConfig
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			count := root.Values.Int(&root.Config.Count).Sensitive()
			root.Values.Default(count, 2)
			root.Rule.Between(count, 1, 3)
		},
	}
	app := clitest.Compile(t, definition)
	rule := clitest.RootCommand().RuleAt(0)
	o0, o1 := rule.OperandAt(0), rule.OperandAt(1)
	proof := clitest.Inspect(t.Context(), app, cli.InspectionRequest{})
	proof.Require(
		t,
		clitest.InspectionReady(),
		rule.OperandCount(2),
		o0.Sensitive(),
		o0.Literal().Sensitive(),
		o0.Literal().Redacted(),
		o1.Sensitive(),
		o1.Literal().Sensitive(),
		o1.Literal().Redacted(),
	)
	inspection, _ := proof.Inspection()
	root := inspection.Commands[inspection.Selection.Command.Root]
	root.Rules[0].Operands[0].Sensitive = false
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{}).
		Require(t, rule.OperandCount(2), o0.Sensitive(), o0.Literal().Sensitive(), o0.Literal().Redacted(), o1.Sensitive(), o1.Literal().Sensitive(), o1.Literal().Redacted())
}

func TestInspectionProjectsRemainderAndPassThroughTokenRoles(t *testing.T) {
	t.Parallel()
	t.Run("remainder", func(t *testing.T) {
		t.Parallel()
		type config = inspectionRestConfig
		definition := cli.Definition[config]{
			Name: "tool",
			Declare: func(root *cli.CommandBuilder[config]) {
				rest := root.Values.Sequence(&root.Config.Rest, cli.Value.String())
				root.Arguments.Remainder(rest, "rest", cli.Count.ZeroOrMore())
			},
		}
		app := clitest.Compile(t, definition)
		clitest.Inspect(t.Context(), app, cli.InspectionRequest{
			Args: []string{"one", "two"},
		}).Require(t,
			clitest.InspectionReady(),
			clitest.TokenAt(0).Role(cli.TokenRoleRemainder),
			clitest.TokenAt(1).Role(cli.TokenRoleRemainder),
		)
	})
	t.Run("pass through", func(t *testing.T) {
		t.Parallel()
		type config = inspectionPassConfig
		definition := cli.Definition[config]{
			Name: "tool",
			Declare: func(root *cli.CommandBuilder[config]) {
				pass := root.Values.Sequence(&root.Config.Pass, cli.Value.String())
				root.Arguments.PassThrough(pass, "pass", cli.Count.ZeroOrMore())
			},
		}
		app := clitest.Compile(t, definition)
		clitest.Inspect(t.Context(), app, cli.InspectionRequest{
			Args: []string{"one", "two"},
		}).Require(t,
			clitest.InspectionReady(),
			clitest.TokenAt(0).Role(cli.TokenRolePassThrough),
			clitest.TokenAt(1).Role(cli.TokenRolePassThrough),
		)
	})

	t.Run("pass through irreversible boundary", func(t *testing.T) {
		t.Parallel()
		type config = inspectionPassVerboseConfig
		definition := cli.Definition[config]{
			Name: "tool", Help: cli.HelpConfig{Disabled: true},
			Declare: func(root *cli.CommandBuilder[config]) {
				root.Flags.Bool(&root.Config.Verbose).Long("verbose")
				root.Flags.Bool(&root.Config.Other).Long("other")
				pass := root.Values.Sequence(&root.Config.Pass, cli.Value.String())
				root.Arguments.PassThrough(pass, "pass", cli.Count.ZeroOrMore())
			},
		}
		app := clitest.Compile(t, definition)
		clitest.Inspect(t.Context(), app, cli.InspectionRequest{
			Args: []string{"--verbose", "serve", "--verbose", "--other", "--"},
		}).Require(t,
			clitest.InspectionReady(),
			clitest.TokenAt(0).Role(cli.TokenRoleFlag),
			clitest.TokenAt(1).Role(cli.TokenRolePassThrough),
			clitest.TokenAt(2).Role(cli.TokenRolePassThrough),
			clitest.TokenAt(3).Role(cli.TokenRolePassThrough),
			clitest.TokenAt(4).Role(cli.TokenRolePassThrough),
			clitest.RootCommand().Flag("--verbose").Present(),
			clitest.RootCommand().Flag("--other").Absent(),
		)
	})

	t.Run("remainder irreversible boundary", func(t *testing.T) {
		t.Parallel()
		type config = inspectionPassVerboseConfig
		definition := cli.Definition[config]{
			Name: "tool", Help: cli.HelpConfig{Disabled: true},
			Declare: func(root *cli.CommandBuilder[config]) {
				root.Flags.Bool(&root.Config.Verbose).Long("verbose")
				root.Flags.Bool(&root.Config.Other).Long("other")
				rest := root.Values.Sequence(&root.Config.Pass, cli.Value.String())
				root.Arguments.Remainder(rest, "rest", cli.Count.ZeroOrMore())
			},
		}
		app := clitest.Compile(t, definition)
		clitest.Inspect(t.Context(), app, cli.InspectionRequest{
			Args: []string{"--verbose", "serve", "--verbose", "--other"},
		}).Require(t,
			clitest.InspectionReady(),
			clitest.TokenAt(0).Role(cli.TokenRoleFlag),
			clitest.TokenAt(1).Role(cli.TokenRoleRemainder),
			clitest.TokenAt(2).Role(cli.TokenRoleRemainder),
			clitest.TokenAt(3).Role(cli.TokenRoleRemainder),
			clitest.RootCommand().Flag("--verbose").Present(),
			clitest.RootCommand().Flag("--other").Absent(),
		)
	})
}

func TestInspectionProjectsUniquePrefixNameMatch(t *testing.T) {
	t.Parallel()
	definition := cli.Definition[struct{}]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			root.Dialect.CommandMatching(cli.NameMatchingUniquePrefix)
			root.Subcommands.Command(cli.Command[struct{}]{
				Name: "serve",
			})
		},
	}
	app := clitest.Compile(t, definition)
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{
		Args: []string{"ser"},
	}).Require(t,
		clitest.InspectionReady(),
		clitest.TokenAt(0).Role(cli.TokenRoleCommand),
		clitest.TokenAt(0).Match(cli.NameMatchKindUniquePrefix),
	)
}

func TestInspectionClonesNestedConditionExpressions(t *testing.T) {
	t.Parallel()
	type config = inspectionValueConfig2
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			value := root.Values.Int(&root.Config.Value)
			root.Values.Default(value, 1)
			root.VisibleWhen(root.When.All(root.When.Equal(value, 1), root.When.Not(root.When.Equal(value, 2))))
		},
	}
	app := clitest.Compile(t, definition)
	expr := clitest.RootCommand().ConditionAt(0).Expression()
	proof := clitest.Inspect(t.Context(), app, cli.InspectionRequest{})
	proof.Require(
		t,
		clitest.InspectionReady(),
		expr.ChildCount(2),
		expr.ChildAt(0).OperandCount(1),
		expr.ChildAt(1).ChildCount(1),
	)
	inspection, _ := proof.Inspection()
	root := inspection.Commands[inspection.Selection.Command.Root]
	root.Conditions[0].Expression.Children[0].Operands = nil
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{}).
		Require(t, expr.ChildCount(2), expr.ChildAt(0).OperandCount(1), expr.ChildAt(1).ChildCount(1))
}

func TestGrammarDiagnosticCode(t *testing.T) {
	t.Parallel()

	t.Run("not introduced command", func(t *testing.T) {
		t.Parallel()
		definition := cli.Definition[struct{}]{
			Name:    "tool",
			Release: cli.Release.SemVer("2.0.0"),
			Declare: func(root *cli.CommandBuilder[struct{}]) {
				root.Subcommands.Command(cli.Command[struct{}]{
					Name: "future",
					Release: cli.ReleaseLifecycle{
						IntroducedIn: "3.0.0",
					},
				})
			},
		}
		app := clitest.Compile(t, definition)
		clitest.Inspect(t.Context(), app, cli.InspectionRequest{
			Args: []string{"future"},
		}).Require(t,
			clitest.InspectionRejected(),
			clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticNotIntroducedCommand).Present()),
		)
	})

	t.Run("removed command", func(t *testing.T) {
		t.Parallel()
		definition := cli.Definition[struct{}]{
			Name:    "tool",
			Release: cli.Release.SemVer("2.0.0"),
			Declare: func(root *cli.CommandBuilder[struct{}]) {
				root.Subcommands.Command(cli.Command[struct{}]{
					Name: "old",
					Release: cli.ReleaseLifecycle{
						RemovedIn: "2.0.0",
					},
				})
			},
		}
		app := clitest.Compile(t, definition)
		clitest.Inspect(t.Context(), app, cli.InspectionRequest{
			Args: []string{"old"},
		}).Require(t,
			clitest.InspectionRejected(),
			clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticRemovedCommand).Present()),
		)
	})

	t.Run("not introduced argument", func(t *testing.T) {
		t.Parallel()
		type config = inspectionValueConfig
		definition := cli.Definition[config]{
			Name:    "tool",
			Release: cli.Release.SemVer("2.0.0"),
			Declare: func(root *cli.CommandBuilder[config]) {
				root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
					form.String(&form.Config.Value, "value").Release(cli.ReleaseLifecycle{
						IntroducedIn: "3.0.0",
					})
				})
			},
		}
		app := clitest.Compile(t, definition)
		clitest.Inspect(t.Context(), app, cli.InspectionRequest{
			Args: []string{"value"},
		}).Require(t,
			clitest.InspectionRejected(),
			clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticNotIntroducedArgument).Present()),
		)
	})

	t.Run("removed argument", func(t *testing.T) {
		t.Parallel()
		type config = inspectionValueConfig
		definition := cli.Definition[config]{
			Name:    "tool",
			Release: cli.Release.SemVer("2.0.0"),
			Declare: func(root *cli.CommandBuilder[config]) {
				root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
					form.String(&form.Config.Value, "value").Release(cli.ReleaseLifecycle{
						RemovedIn: "2.0.0",
					})
				})
			},
		}
		assertRejectedInspection(t, definition, []string{"value"}, cli.DiagnosticRemovedArgument)
	})

	t.Run("misplaced flag", func(t *testing.T) {
		t.Parallel()
		type config = inspectionRootOnlyConfig
		definition := cli.Definition[config]{
			Name: "tool",
			Declare: func(root *cli.CommandBuilder[config]) {
				root.Flags.Bool(&root.Config.RootOnly).Long("root-only")
				root.Subcommands.Command(cli.Command[config]{
					Name: "child",
				})
			},
		}
		assertRejectedInspection(t, definition, []string{"child", "--root-only"}, cli.DiagnosticMisplacedFlag)
	})

	t.Run("missing flag value", func(t *testing.T) {
		t.Parallel()
		type config = inspectionValueConfig
		definition := cli.Definition[config]{
			Name: "tool",
			Declare: func(root *cli.CommandBuilder[config]) {
				root.Flags.String(&root.Config.Value).Long("value")
			},
		}
		app := clitest.Compile(t, definition)
		clitest.Inspect(t.Context(), app, cli.InspectionRequest{
			Args: []string{"--value"},
		}).Require(t,
			clitest.InspectionRejected(),
			clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticMissingValue).Present()),
		)
	})

	t.Run("repeated flag", func(t *testing.T) {
		t.Parallel()
		type config = inspectionVerboseConfig2
		definition := cli.Definition[config]{
			Name: "tool",
			Declare: func(root *cli.CommandBuilder[config]) {
				root.Flags.Bool(&root.Config.Verbose).Occurrences(cli.Count.Optional()).Long("verbose")
			},
		}
		app := clitest.Compile(t, definition)
		clitest.Inspect(t.Context(), app, cli.InspectionRequest{
			Args: []string{"--verbose", "--verbose"},
		}).Require(t,
			clitest.InspectionRejected(),
			clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticRepeatedFlag).Present()),
		)
	})

	t.Run("ambiguous command", func(t *testing.T) {
		t.Parallel()
		definition := cli.Definition[struct{}]{
			Name: "tool",
			Declare: func(root *cli.CommandBuilder[struct{}]) {
				root.Dialect.CommandMatching(cli.NameMatchingUniquePrefix)
				root.Subcommands.Command(cli.Command[struct{}]{
					Name: "serve",
				})
				root.Subcommands.Command(cli.Command[struct{}]{
					Name: "service",
				})
			},
		}
		app := clitest.Compile(t, definition)
		clitest.Inspect(t.Context(), app, cli.InspectionRequest{
			Args: []string{"ser"},
		}).Require(t,
			clitest.InspectionRejected(),
			clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticAmbiguousCommand).Present()),
		)
	})

	t.Run("ambiguous flag", func(t *testing.T) {
		t.Parallel()
		type config = inspectionVerboseVersionConfig
		definition := cli.Definition[config]{
			Name: "tool",
			Declare: func(root *cli.CommandBuilder[config]) {
				root.Dialect.FlagMatching(cli.NameMatchingUniquePrefix)
				root.Flags.Bool(&root.Config.Verbose).Long("verbose")
				root.Flags.Bool(&root.Config.Version).Long("version")
			},
		}
		app := clitest.Compile(t, definition)
		clitest.Inspect(t.Context(), app, cli.InspectionRequest{
			Args: []string{"--ver"},
		}).Require(t,
			clitest.InspectionRejected(),
			clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticAmbiguousFlag).Present()),
		)
	})

	t.Run("unavailable command", func(t *testing.T) {
		t.Parallel()
		type config = inspectionGateConfig
		definition := cli.Definition[config]{
			Name: "tool",
			Declare: func(root *cli.CommandBuilder[config]) {
				gate := root.Values.String(&root.Config.Gate)
				root.Values.Default(gate, "off")
				root.Subcommands.Command(cli.Command[config]{
					Name: "child",
					Declare: func(child *cli.CommandBuilder[config]) {
						child.AvailableWhen(child.When.Equal(gate, "on"))
					},
				})
			},
		}
		app := clitest.Compile(t, definition)
		clitest.Inspect(t.Context(), app, cli.InspectionRequest{
			Args: []string{"child"},
		}).Require(t,
			clitest.InspectionRejected(),
			clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticUnavailableCommand).Present()),
			clitest.Command("child").ConditionAt(0).Outcome(cli.EvaluationOutcomeUnsatisfied),
		)
	})

	t.Run("unavailable flag", func(t *testing.T) {
		t.Parallel()
		type config = inspectionGateModeConfig
		definition := cli.Definition[config]{
			Name: "tool",
			Declare: func(root *cli.CommandBuilder[config]) {
				gate := root.Values.String(&root.Config.Gate)
				root.Values.Default(gate, "off")
				flag := root.Flags.String(&root.Config.Mode)
				flag.Long("mode")
				flag.AvailableWhen(root.When.Equal(gate, "on"))
			},
		}
		app := clitest.Compile(t, definition)
		clitest.Inspect(t.Context(), app, cli.InspectionRequest{
			Args: []string{"--mode", "value"},
		}).Require(t,
			clitest.InspectionRejected(),
			clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticUnavailableFlag).Present()),
			clitest.RootCommand().ConditionAt(0).Outcome(cli.EvaluationOutcomeUnsatisfied),
		)
	})

	t.Run("unavailable argument", func(t *testing.T) {
		t.Parallel()
		type config = inspectionGateValueConfig
		definition := cli.Definition[config]{
			Name: "tool",
			Declare: func(root *cli.CommandBuilder[config]) {
				gate := root.Values.String(&root.Config.Gate)
				root.Values.Default(gate, "off")
				root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
					argument := form.String(&form.Config.Value, "value")
					argument.AvailableWhen(root.When.Equal(gate, "on"))
				})
			},
		}
		app := clitest.Compile(t, definition)
		clitest.Inspect(t.Context(), app, cli.InspectionRequest{
			Args: []string{"value"},
		}).Require(t,
			clitest.InspectionRejected(),
			clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticUnavailableArgument).Present()),
			clitest.RootCommand().ConditionAt(0).Outcome(cli.EvaluationOutcomeUnsatisfied),
		)
	})
}

func TestProjectGrammarActionSelection(t *testing.T) {
	t.Parallel()
	definition := cli.Definition[struct{}]{
		Name: "tool",
	}
	app := clitest.Compile(t, definition)
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{
		Args: []string{"help"},
	}).Require(t,
		clitest.InvocationAction(cli.InvocationActionHelp).Selected(),
		clitest.InvocationAction(cli.InvocationActionHelp).Trigger(cli.InvocationActionTriggerCommand),
		clitest.ExecutionAdmission().Status(cli.ExecutionAdmissionNotApplicable),
	)
}

func TestInspectionPreservesOpaqueConditionOperandWithoutLiteral(t *testing.T) {
	t.Parallel()
	type config struct {
		Fact string
	}
	var fact cli.Destination[config, string]
	ran := false
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			fact = root.Facts.Require(&root.Config.Fact)
			child := cli.Command[struct{}]{
				Name: "child",
				Declare: func(child *cli.CommandBuilder[struct{}]) {
					child.AvailableWhen(root.When.Equal(fact, "on"))
				},
				Run: func(context.Context, *struct{}) error {
					ran = true
					return nil
				},
			}
			root.Subcommands.Command(child)
		},
	}
	app := clitest.Compile(t, definition)
	facts := []cli.FactProvider{
		cli.FactsFor[config](func(_ context.Context, supply *cli.FactSupply[config]) error {
			supply.Set(fact, "on")
			return nil
		}),
	}
	operand := clitest.Command("child").ConditionAt(0).Expression().OperandAt(0)
	request := cli.InspectionRequest{
		Args:  []string{"child"},
		Facts: facts,
	}
	clitest.Inspect(t.Context(), app, request).Require(t,
		clitest.InspectionReady(),
		operand.NoLiteral(),
	)
	runRequest := cli.RunRequest{
		Args:  request.Args,
		Facts: facts,
	}
	if err := app.Run(t.Context(), runRequest); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if !ran {
		t.Fatal("Run() did not execute child with satisfied unrepresentable condition operand")
	}
}

func TestInspectionPreservesTypedShortcutDefaultRepresentation(t *testing.T) {
	t.Parallel()
	type opaque struct {
		N int
	}
	type childConfig struct {
		Items  []string
		Labels map[string]int
		Opaque opaque
	}
	definition := cli.Definition[struct{}]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			command := cli.Command[childConfig]{
				Name: "child",
				Declare: func(child *cli.CommandBuilder[childConfig]) {
					items := child.Values.Sequence(&child.Config.Items, cli.Value.String())
					labels := child.Values.Keyed(
						&child.Config.Labels,
						cli.Value.Keyed(cli.Value.String(), cli.Value.Int()),
					)
					opaqueValue := child.Values.Destination(&child.Config.Opaque, cli.Value.Assign[opaque]())
					shortcut := child.Shortcut(cli.CommandShortcut{
						Name: "quick",
					})
					shortcut.Default(items, []string{"two", "one"})
					shortcut.Default(labels, map[string]int{"z": 2, "a": 1})
					shortcut.Default(opaqueValue, opaque{
						N: 1,
					}, cli.Source.Sensitive())
				},
			}
			root.Subcommands.Command(command)
		},
	}
	app := clitest.Compile(t, definition)
	root := clitest.RootCommand()
	child := clitest.Command("child")
	quick := root.Shortcut("quick")
	sequence := quick.ShortcutDefaultAt(0).Value().Sequence()
	keyed := quick.ShortcutDefaultAt(1).Value().Keyed()
	opaqueValue := quick.ShortcutDefaultAt(2).Value()
	request := cli.InspectionRequest{
		Args: []string{"quick"},
	}
	clitest.Inspect(t.Context(), app, request).Require(t,
		clitest.InspectionReady(),
		quick.ShortcutDefaultCount(3),
		quick.ShortcutDefaultAt(0).Destination(child.ValueAt(0)),
		sequence.ElementCount(2),
		sequence.ElementAt(0).Text("two"),
		sequence.ElementAt(1).Text("one"),
		quick.ShortcutDefaultAt(1).Destination(child.ValueAt(1)),
		keyed.EntryCount(2),
		keyed.EntryAt(0).Key().Text("a"),
		keyed.EntryAt(0).Value().Text("1"),
		keyed.EntryAt(1).Key().Text("z"),
		keyed.EntryAt(1).Value().Text("2"),
		quick.ShortcutDefaultAt(2).Destination(child.ValueAt(2)),
		opaqueValue.Sensitive(),
		opaqueValue.NoRepresentation(),
	)
}

// Completion's speculative grammar analysis must not change a subsequent
// independent inspection of the same immutable compiled application.
func TestCompletionDoesNotChangeIndependentGrammarInspection(t *testing.T) {
	t.Parallel()
	type config struct{ Verbose bool }
	definition := cli.Definition[config]{Name: "alienctl", Declare: func(root *cli.CommandBuilder[config]) {
		root.Flags.Bool(&root.Config.Verbose).Long("verbose")
		root.Subcommands.Command(cli.Command[struct{}]{
			Name: "inspect",
		})
	}, Run: func(context.Context, *config) error { return nil }}
	app := clitest.Compile(t, definition)
	request := cli.InspectionRequest{
		Args: []string{"--verbose"},
	}
	first, err := app.Inspect(t.Context(), request)
	if err != nil || first.Status != cli.InspectionStatusReady {
		t.Fatalf("initial inspection=%v, error=%v", first.Status, err)
	}
	original := first.Selection
	for _, fragment := range []string{"--ver", "ins", "--not-a-flag", "--verbose"} {
		request := cli.CompletionRequest{
			Args: []string{fragment},
			Cursor: cli.CompletionCursor{
				Argument: 0,
				Byte:     len(fragment),
			},
		}
		_, _ = app.Complete(t.Context(), request)
		clitest.Inspect(t.Context(), app, cli.InspectionRequest{
			Args: []string{"--verbose"},
		}).Require(t,
			clitest.InspectionReady(), clitest.RootCommand().Flag("--verbose").Value().Resolved(),
		)
	}
	inspectionRequest := cli.InspectionRequest{
		Args: []string{"--verbose"},
	}
	again, err := app.Inspect(t.Context(), inspectionRequest)
	if err != nil || again.Selection.Command.Root != original.Command.Root || again.Selection.Command.Selected != original.Command.Selected {
		t.Fatalf("completion leaked grammar selection into later inspection: before=%+v after=%+v, error=%v", original, again.Selection, err)
	}
}

func TestStaticProofLeavesOpaqueComputedConditionUnevaluated(t *testing.T) {
	t.Parallel()
	type config struct{ Mode string }
	calls := 0
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			mode := root.Values.String(&root.Config.Mode)
			root.Values.ComputedDefault(mode, cli.Value.ComputedBy(
				func(context.Context, *config, cli.Dependencies) (string, error) {
					calls++
					return "on", nil
				},
			))
			root.Subcommands.Command(cli.Command[struct{}]{
				Name: "child",
				Declare: func(child *cli.CommandBuilder[struct{}]) {
					child.AvailableWhen(root.When.Equal(mode, "on"))
				},
				Run: func(context.Context, *struct{}) error { return nil },
			})
		},
	}
	app := clitest.Compile(t, definition)
	if calls != 0 {
		t.Fatalf("Compile executed opaque condition callback %d times", calls)
	}
	clitest.Schema(app)
	if calls != 0 {
		t.Fatalf("Schema executed opaque condition callback %d times", calls)
	}
	request := cli.InspectionRequest{
		Args: []string{"child"},
	}
	proof := clitest.Inspect(t.Context(), app, request)
	proof.Require(t,
		clitest.InspectionReady(),
		clitest.Command("child").Selected(),
	)
	inspection, err := proof.Inspection()
	if err != nil || len(inspection.Notices) != 0 || len(inspection.Diagnostics) != 0 {
		t.Fatalf("opaque proof produced public warning: error=%v notices=%#v diagnostics=%#v", err, inspection.Notices, inspection.Diagnostics)
	}
	if calls != 1 {
		t.Fatalf("operation callback calls = %d, want one", calls)
	}
}

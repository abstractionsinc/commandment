package conformance

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func requireProviderIntersection(t *testing.T, app cli.Application, args []string, wantReject bool) {
	t.Helper()
	proof := clitest.Inspect(t.Context(), app, cli.InspectionRequest{Args: args})
	root := clitest.RootCommand()
	if wantReject {
		proof.Require(t,
			clitest.InspectionRejected(),
			clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticInvalidCommandBatch).Present()),
			root.ProviderAt(0).Outcome(cli.CommandProviderOutcomeRejected),
			root.ProviderAt(0).EntriesExactly(),
		)
		return
	}
	proof.Require(t, clitest.InspectionReady(), root.ProviderAt(0).Outcome(cli.CommandProviderOutcomeAccepted))
}

// Provider command entries participate in the same normalized complete-token
// ownership as intrinsic action literals.
func TestProviderActionLiteralNormalizationIntersection(t *testing.T) {
	t.Parallel()
	type config struct{}
	for _, test := range []struct {
		name     string
		normal   cli.NameNormalization
		provider string
		reject   bool
	}{
		{name: "exact normalized conflict", normal: cli.NameNormalizationASCIICaseFold, provider: "HELP", reject: true},
		{name: "exact distinct witness", normal: cli.NameNormalizationExact, provider: "HELP"},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			definition := cli.Definition[config]{
				Name: "tool",
				Help: cli.HelpConfig{ReplaceEntries: func(entries *cli.HelpActionEntries) {
					entries.Literal("help")
				}},
				Declare: func(root *cli.CommandBuilder[config]) {
					root.Dialect.CommandNormalization(test.normal)
					root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
						batch.Command(cli.Command[config]{Name: test.provider})
						return nil
					})
				},
			}
			app := clitest.Compile(t, definition)
			requireProviderIntersection(t, app, []string{"HELP"}, test.reject)
		})
	}
}

// An inherited subtree literal remains coactive in every descendant namespace,
// including a provider-declared child.
func TestProviderInheritedSubtreeLiteralIntersection(t *testing.T) {
	t.Parallel()
	type config struct{ Take bool }
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Dialect.CommandNormalization(cli.NameNormalizationASCIICaseFold)
			root.Flags.Bool(&root.Config.Take).Placement(cli.FlagPlacementSubtree).Literal("take").FixedValue(true)
			root.Subcommands.Command(cli.Command[config]{Name: "child", Declare: func(child *cli.CommandBuilder[config]) {
				child.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
					batch.Command(cli.Command[config]{Name: "TAKE"})
					return nil
				})
			}})
		},
	}
	app := clitest.Compile(t, definition)
	proof := clitest.Inspect(t.Context(), app, cli.InspectionRequest{Args: []string{"child", "TAKE"}})
	child := clitest.Command("child")
	proof.Require(t,
		clitest.InspectionRejected(),
		clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticInvalidCommandBatch).Present()),
		child.ProviderAt(0).Outcome(cli.CommandProviderOutcomeRejected),
		child.ProviderAt(0).EntriesExactly(),
	)
}

// A provider batch competing with only one effective profile branch is invalid;
// a disjoint branch-local literal leaves the provider batch legal.
func TestProviderProfileLocalLiteralIntersection(t *testing.T) {
	t.Parallel()
	type config struct {
		Profile string
		Take    bool
	}
	definition := func(literal string) cli.Definition[config] {
		return cli.Definition[config]{
			Name: "tool",
			Declare: func(root *cli.CommandBuilder[config]) {
				root.Dialect.CommandNormalization(cli.NameNormalizationASCIICaseFold)
				domain := cli.Value.Domain(cli.Value.Assign[string](), func(values *cli.ValueDomainBuilder[string]) {
					values.Value("on", "on")
					values.Value("off", "off")
				})
				profile := root.Values.Value(&root.Config.Profile, domain)
				root.Values.Default(profile, "on")
				root.Flags.ValueFor(profile).Occurrences(cli.Count.Optional()).Long("profile")
				root.Profiles.Switch(profile, func(cases *cli.GrammarProfileCases[config, string]) {
					cases.Case("on", func(active *cli.CommandBuilder[config]) {
						active.Flags.Bool(&active.Config.Take).Placement(cli.FlagPlacementSubtree).Literal(literal).FixedValue(true)
					})
					cases.Case("off", func(*cli.CommandBuilder[config]) {})
				})
				root.Subcommands.Command(cli.Command[config]{Name: "child", Declare: func(child *cli.CommandBuilder[config]) {
					child.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
						batch.Command(cli.Command[config]{Name: "take"})
						return nil
					})
				}})
			},
		}
	}
	conflict := clitest.Compile(t, definition("take"))
	proof := clitest.Inspect(t.Context(), conflict, cli.InspectionRequest{Args: []string{"child", "take"}})
	proof.Require(t,
		clitest.InspectionRejected(),
		clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticInvalidCommandBatch).Present()),
		clitest.Command("child").ProviderAt(0).Outcome(cli.CommandProviderOutcomeRejected),
	)
	disjoint := clitest.Compile(t, definition("other"))
	clitest.Inspect(t.Context(), disjoint, cli.InspectionRequest{Args: []string{"child", "take"}}).Require(t,
		clitest.InspectionReady(),
		clitest.Command("child").ProviderAt(0).Outcome(cli.CommandProviderOutcomeAccepted),
	)
}

// Lifecycle-disjoint static and provider owners retain distinct identity; an
// overlapping recognition interval rejects only the provider batch.
func TestProviderLifecycleDisjointLiteralIntersection(t *testing.T) {
	t.Parallel()
	type config struct{ Take bool }
	definition := func(release, removed, introduced string) cli.Definition[config] {
		return cli.Definition[config]{
			Name:    "tool",
			Release: cli.Release.SemVer(release),
			Declare: func(root *cli.CommandBuilder[config]) {
				root.Flags.Bool(&root.Config.Take).Literal("take").FixedValue(true).Release(cli.ReleaseLifecycle{RemovedIn: removed})
				root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
					batch.Command(cli.Command[config]{Name: "take", Release: cli.ReleaseLifecycle{IntroducedIn: introduced}, Run: func(context.Context, *config) error { return nil }})
					return nil
				})
			},
			Run: func(context.Context, *config) error { return nil },
		}
	}
	overlap := clitest.Compile(t, definition("2.0.0", "3.0.0", "2.0.0"))
	proof := clitest.Inspect(t.Context(), overlap, cli.InspectionRequest{Args: []string{"take"}})
	proof.Require(t,
		clitest.InspectionRejected(),
		clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticInvalidCommandBatch).Present()),
		clitest.RootCommand().ProviderAt(0).Outcome(cli.CommandProviderOutcomeRejected),
	)
	disjoint := clitest.Compile(t, definition("1.5.0", "2.0.0", "2.0.0"))
	disjointProof := clitest.Inspect(t.Context(), disjoint, cli.InspectionRequest{Args: []string{"take"}})
	if inspection, inspectErr := disjointProof.Inspection(); inspectErr != nil {
		t.Logf("lifecycle-disjoint inspection diagnostics=%v error=%v", inspection.Diagnostics, inspectErr)
	}
	disjointProof.Require(t,
		clitest.InspectionReady(),
		clitest.RootCommand().ProviderAt(0).Outcome(cli.CommandProviderOutcomeAccepted),
	)
	if err := disjoint.Run(t.Context(), cli.RunRequest{Args: []string{"take"}}); err != nil {
		t.Fatalf("lifecycle-disjoint Run: %v", err)
	}
}

// Attached suffix language is part of the lexical intersection: a provider
// child literal cannot reuse a static prefix whose joined language subsumes it.
func TestProviderAttachedSuffixLiteralIntersection(t *testing.T) {
	t.Parallel()
	type config struct{ Value, Other string }
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Flags.String(&root.Config.Value).Placement(cli.FlagPlacementSubtree).Literal("a").ValueForms(cli.FlagValueFormJoined)
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
				batch.Command(cli.Command[config]{
					Name: "container",
					Declare: func(child *cli.CommandBuilder[config]) {
						child.Flags.String(&child.Config.Other).Literal("ab").ValueForms(cli.FlagValueFormJoined)
					},
				})
				return nil
			})
		},
	}
	app := clitest.Compile(t, definition)
	proof := clitest.Inspect(t.Context(), app, cli.InspectionRequest{Args: []string{"aX"}})
	proof.Require(t,
		clitest.InspectionRejected(),
		clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticInvalidCommandBatch).Present()),
		clitest.RootCommand().ProviderAt(0).Outcome(cli.CommandProviderOutcomeInvalid),
		clitest.RootCommand().ProviderAt(0).EntriesExactly(),
	)
}

// A form-local end-of-options literal remains a complete-token owner at its
// frontier, while later transferred provider-looking text is ordinary data.
func TestProviderTransferBoundaryIntersection(t *testing.T) {
	t.Parallel()
	type config struct {
		Rest  []string
		Value string
	}
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
				batch.Command(cli.Command[config]{Name: "start"})
				return nil
			})
		},
	}
	app := clitest.Compile(t, definition)
	proof := clitest.Inspect(t.Context(), app, cli.InspectionRequest{Args: []string{"start"}})
	proof.Require(t, clitest.InspectionReady(), clitest.RootCommand().ProviderAt(0).Outcome(cli.CommandProviderOutcomeAccepted))

	appDefinition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			rest := root.Values.Sequence(&root.Config.Rest, cli.Value.String())
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
				form.Literal("start").EndOfOptions()
				form.PassThrough(rest, "rest", cli.Count.ZeroOrMore())
			})
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
				batch.Command(cli.Command[config]{Name: "later"})
				return nil
			})
		},
		Run: func(_ context.Context, c *config) error {
			if len(c.Rest) != 1 || c.Rest[0] != "later" {
				t.Fatalf("transferred input=%v, want later as data", c.Rest)
			}
			return nil
		},
	}
	transfer := clitest.Compile(t, appDefinition)
	if err := transfer.Run(t.Context(), cli.RunRequest{Args: []string{"start", "later"}}); err != nil {
		t.Fatal(err)
	}
}

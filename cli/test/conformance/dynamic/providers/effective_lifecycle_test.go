package conformance

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestDynamicAliasLifecycle(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name    string
		kind    string
		current string
		overlap bool
	}{
		{name: "local alias before boundary", kind: "alias", current: "1"},
		{name: "local alias after boundary", kind: "alias", current: "2"},
		{name: "inline alias after boundary", kind: "inline", current: "2"},
		{name: "local shortcut after boundary", kind: "shortcut", current: "2"},
		{name: "path alias after boundary", kind: "path", current: "2"},
		{name: "overlapping alias", kind: "alias", current: "2", overlap: true},
		{name: "overlapping shortcut", kind: "shortcut", current: "2", overlap: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			testDefinition := cli.Definition[struct{}]{
				Name:    "tool",
				Release: cli.Release.Ordered(test.current, "1", "2"),
				Declare: func(root *cli.CommandBuilder[struct{}]) {
					root.Subcommands.Command(cli.Command[struct{}]{
						Name:    "shared",
						Release: cli.ReleaseLifecycle{IntroducedIn: "2"},
					})
					root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[struct{}]) error {
						command := cli.Command[struct{}]{
							Name:    "old",
							Release: cli.ReleaseLifecycle{IntroducedIn: "1", RemovedIn: "2"},
						}
						if test.overlap {
							command.Release.RemovedIn = ""
						}
						if test.kind == "inline" {
							command.Aliases = cli.Aliases("shared")
						}
						old := batch.Command(command)
						switch test.kind {
						case "alias":
							batch.Alias(old, cli.CommandAlias{Name: "shared"})
						case "shortcut":
							batch.Shortcut(old, cli.CommandShortcut{Name: "shared", Args: []string{"--help"}})
						case "path":
							batch.Alias(cli.CommandPath{"old"}, cli.CommandAlias{Name: "shared"})
						}
						return nil
					})
				},
			}
			app := clitest.Compile(t, testDefinition)
			proof := clitest.Inspect(t.Context(), app, cli.InspectionRequest{Args: []string{"shared"}})
			provider := clitest.RootCommand().ProviderAt(0)
			if test.overlap {
				proof.Require(t,
					clitest.InspectionRejected(),
					clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticInvalidCommandBatch).Present()),
					provider.Outcome(cli.CommandProviderOutcomeRejected),
				)
				return
			}
			proof.Require(t, clitest.InspectionReady(), provider.Outcome(cli.CommandProviderOutcomeAccepted))
			in, err := proof.Inspection()
			if err != nil {
				t.Fatal(err)
			}
			want := "shared"
			if test.current == "1" {
				want = "old"
			}
			if got := in.Commands[in.Selection.Command.Selected].Name; got != want {
				t.Fatalf("selection=%q, want %q", got, want)
			}
		})
	}
}

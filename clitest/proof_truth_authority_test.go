package clitest_test

import (
	"context"
	"errors"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

// A failed provider can leave the command namespace incomplete without
// truncating the artifact. Do not treat either condition as the other.
func TestIncompleteNamespacePreservesNestedProofStatus(t *testing.T) {
	t.Parallel()
	app := func(failing bool) cli.Application {
		definition := cli.Definition[struct{}]{
			Name: "tool",
			Help: cli.HelpConfig{
				Disabled: true,
			},
			Declare: func(root *cli.CommandBuilder[struct{}]) {
				if failing {
					provideCommands := func(context.Context, *cli.CommandBatch[struct{}]) error {
						return errors.New("namespace provider failure")
					}
					root.Subcommands.CommandsFrom(provideCommands)
				}
			},
		}
		return clitest.Compile(t, definition)
	}
	partialApp := app(true)
	ctx := t.Context()
	partial := clitest.Inspect(ctx, partialApp, cli.InspectionRequest{})
	observation, err := partial.Inspection()
	rootID := partialApp.Schema().Root
	if err == nil {
		t.Fatal("invalid incomplete namespace premise (check 1): err is nil, want non-nil")
	}
	if observation.Truncated {
		t.Fatal("invalid incomplete namespace premise (check 2): observation.Truncated = true, want false")
	}
	if observation.Commands[rootID].NamespaceCompleteness == cli.CommandNamespaceComplete {
		t.Fatal("invalid incomplete namespace premise (check 3): observation.Commands[rootID].NamespaceCompleteness == cli.CommandNamespaceComplete = true, want false")
	}

	completeApp := app(false)
	complete := clitest.Inspect(ctx, completeApp, cli.InspectionRequest{})
	observedComplete, err := complete.Inspection()
	if err != nil {
		t.Fatal("invalid complete namespace premise (check 1): err is non-nil, want nil")
	}
	if observedComplete.Commands[completeApp.Schema().Root].NamespaceCompleteness != cli.CommandNamespaceComplete {
		t.Fatal("invalid complete namespace premise (check 2): observedComplete.Commands[completeApp.Schema().Root].NamespaceCompleteness != cli.CommandNamespaceComplete = true, want false")
	}

	root := clitest.RootCommand()
	condition := root.ConditionAt(0).Expression()
	shortcut := root.Shortcut("alias")
	complete.Require(t, condition.DoesNotExist(), shortcut.DoesNotExist())
	failure := clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticCommandProviderFailure).Present())
	partial.Require(t, failure)
}

func TestHelpGroupExistenceRetainsParentAuthority(t *testing.T) {
	t.Parallel()
	type configuration struct{ Verbose bool }
	definition := cli.Definition[configuration]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[configuration]) {
			root.Flags.HelpGroup("Flags", func(flags *cli.Flags[configuration]) { flags.Bool(&root.Config.Verbose).Long("verbose") })
			root.Subcommands.HelpGroup("Commands", func(commands *cli.Subcommands[configuration]) {
				commands.Command(cli.Command[struct{}]{
					Name: "child",
				})
			})
		},
	}
	app := clitest.Compile(t, definition)
	root := clitest.RootCommand()
	absent := clitest.Command("missing")
	schema := clitest.Schema(app)
	reference := clitest.Reference(app, cli.ReferenceOptions{})
	group := root.HelpFlagGroup("Flags")
	if len(app.Schema().Commands[app.Schema().Root].Help.FlagGroups) == 0 {
		t.Fatal("fixture has no Help flag group")
	}
	for _, e := range []clitest.StaticDeclarationExpectation{root.HelpCommandGroup("Commands").Exists(), group.Exists(), root.HelpCommandGroup("Missing").DoesNotExist(), root.HelpFlagGroup("Missing").DoesNotExist(), absent.HelpCommandGroup("Missing").DoesNotExist(), absent.HelpFlagGroup("Missing").DoesNotExist()} {
		schema.Require(t, e)
		reference.Require(t, e)
	}
}

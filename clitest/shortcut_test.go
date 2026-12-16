package clitest_test

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

// A provider-contributed shortcut preserves the lexical value count of its
// flag default, so the public count expectation is not a synthetic record.
func TestShortcutDefaultValueCount(t *testing.T) {
	t.Parallel()
	type rootConfig struct{}
	type childConfig struct{ Tags []string }
	definition := cli.Definition[rootConfig]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[rootConfig]) {
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[rootConfig]) error {
				command := cli.Command[childConfig]{
					Name: "child",
					Declare: func(b *cli.CommandBuilder[childConfig]) {
						tags := b.Values.Sequence(&b.Config.Tags, cli.Value.String())
						b.Flags.ValueFor(tags).Long("tag")
					},
				}
				child := batch.Command(command)
				batch.Shortcut(child, cli.CommandShortcut{
					Name: "quick",
				}).DefaultFlag("--tag", []string{"a", "b"})
				return nil
			})
		},
	}
	app := clitest.Compile(t, definition)
	def := clitest.RootCommand().Shortcut("quick").ShortcutDefaultAt(0)
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"child"},
	}
	proof := clitest.Inspect(ctx, app, request)
	expectations := []clitest.InspectionExpectation{
		def.ValueCount(2),
		def.Spelling("--tag"),
		def.ValueAt(0).Text("a"),
		def.ValueAt(1).Text("b"),
	}
	proof.Require(t, expectations...)
}

func shortcutApplication(t *testing.T) cli.Application {
	t.Helper()
	type rootConfig struct{}
	type childConfig struct{ Mode, Name string }
	definition := cli.Definition[rootConfig]{
		Name: "extshortcut",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[rootConfig]) {
			command := cli.Command[childConfig]{
				Name: "serve",
				Declare: func(serve *cli.CommandBuilder[childConfig]) {
					mode := serve.Values.String(&serve.Config.Mode)
					name := serve.Values.String(&serve.Config.Name)
					serve.Flags.ValueFor(mode).Long("mode")
					shortcut := serve.Shortcut(cli.CommandShortcut{
						Name: "quick",
						Args: []string{"--mode", "fast"},
					})
					shortcut.Default(name, "safe")
				},
			}
			root.Subcommands.Command(command)
		},
	}
	return clitest.Compile(t, definition)
}

func TestSelectionCommandShortcutLocatorsAndValues(t *testing.T) {
	t.Parallel()

	app := shortcutApplication(t)
	root := clitest.RootCommand()
	serve := clitest.Command("serve")
	quick := root.Shortcut("quick")
	schema2 := clitest.Schema(app)
	schemaExpectations := []clitest.SchemaExpectation{
		quick.ShortcutDefaultCount(1),
		quick.ShortcutDefaultAt(0).Destination(serve.ValueAt(1)),
		quick.ShortcutDefaultAt(0).Value().Scalar().Text("safe"),
	}
	schema2.Require(t, schemaExpectations...)
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"quick"},
	}
	proof := clitest.Inspect(ctx, app, request)
	inspectionExpectations := []clitest.InspectionExpectation{
		clitest.InspectionReady(),
		clitest.SelectionPathExactly(root, serve),
		clitest.SelectionStepsExactly(quick.SelectionStep().Selects(root, serve)),
		quick.Selected(),
	}
	proof.Require(t, inspectionExpectations...)
	inspection, err := proof.Inspection()
	if err != nil {
		t.Fatalf("Inspection() error = %v", err)
	}
	{
		steps := inspection.Selection.Command.Steps
		if len(steps) != 1 {
			t.Fatalf("shortcut selection step (check 1): len(steps) = %d, want %d", len(steps), 1)
		}
		if steps[0].Entry == 0 {
			t.Fatal("shortcut selection step (check 2): steps[0].Entry == 0 = true, want false")
		}
		if steps[0].Kind != cli.CommandSelectionStepEntry {
			t.Fatalf("shortcut selection step (check 3): steps[0].Kind = %v, want %v", steps[0].Kind, cli.CommandSelectionStepEntry)
		}
	}
}

package conformance

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestProviderShortcutSelectsTheCanonicalPathWithoutAddingInput(t *testing.T) {
	t.Parallel()
	type config struct{ Name string }
	var names []string
	role := cli.Command[config]{
		Name: "role",
		Declare: func(cb *cli.CommandBuilder[config]) {
			cb.Arguments.String(&cb.Config.Name, "NAME")
		},
		Run: func(_ context.Context, cfg *config) error {
			names = append(names, cfg.Name)
			return nil
		},
	}
	create := cli.Command[struct{}]{
		Name: "create",
		Declare: func(cb *cli.CommandBuilder[struct{}]) {
			cb.Subcommands.Command(role)
		},
	}
	provide := func(_ context.Context, batch *cli.CommandBatch[struct{}]) error {
		target := cli.CommandPath{"create", "role"}
		shortcut := cli.CommandShortcut{
			Name: "mkrole",
		}
		batch.Shortcut(target, shortcut, cli.Source.Key("kuberc:mkrole"))
		return nil
	}
	definition := cli.Definition[struct{}]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			root.Subcommands.Command(create)
			root.Subcommands.CommandsFrom(provide)
		},
	}
	app := clitest.Compile(t, definition)
	inspection := cli.InspectionRequest{
		Args: []string{"mkrole", "reader"},
	}
	path := clitest.SelectionPathExactly(clitest.RootCommand(), clitest.Command("create"), clitest.Command("create", "role"))
	proof := clitest.Inspect(t.Context(), app, inspection)
	proof.Require(t, clitest.InspectionReady(), path, clitest.TokenAt(1).Text("reader"))
	request := cli.RunRequest{
		Args: []string{"mkrole", "reader"},
	}
	if err := app.Run(t.Context(), request); err != nil {
		t.Fatal(err)
	}
	if len(names) != 1 || names[0] != "reader" {
		t.Fatalf("role calls=%q, want exactly [reader]", names)
	}
}

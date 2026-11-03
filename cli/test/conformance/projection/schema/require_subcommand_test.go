package conformance

import (
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestRequireSubcommandProjectsToSchema(t *testing.T) {
	t.Parallel()

	definition := cli.Definition[struct{}]{
		Name:              "tool",
		RequireSubcommand: true,
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			cmd := cli.Command[struct{}]{
				Name:              "config",
				RequireSubcommand: true,
				Declare: func(cb *cli.CommandBuilder[struct{}]) {
					get := cli.Command[struct{}]{
						Name: "get",
					}
					cb.Subcommands.Command(get)
				},
			}
			root.Subcommands.Command(cmd)
		},
	}
	app := clitest.Compile(t, definition)
	schema := app.Schema()
	if !schema.Commands[schema.Root].RequiresSubcommand {
		t.Fatal("Schema root RequiresSubcommand = false")
	}
	for _, command := range schema.Commands {
		if command.Name == "config" {
			if !command.RequiresSubcommand {
				t.Fatal("Schema config RequiresSubcommand = false")
			}
			return
		}
	}
	t.Fatal("Schema config command not found")
}

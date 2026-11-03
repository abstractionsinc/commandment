package conformance

import (
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestRequireSubcommandProjectsToReference(t *testing.T) {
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
	reference, err := app.Reference(cli.ReferenceOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if !reference.Commands[reference.Root].RequiresSubcommand {
		t.Fatal("Reference root RequiresSubcommand = false")
	}
	for _, command := range reference.Commands {
		if command.Name == "config" {
			if !command.RequiresSubcommand {
				t.Fatal("Reference config RequiresSubcommand = false")
			}
			return
		}
	}
	t.Fatal("Reference config command not found")
}

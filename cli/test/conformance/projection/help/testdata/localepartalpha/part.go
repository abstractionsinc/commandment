// Package localepartalpha provides a statically authored command in an imported Go package.
package localepartalpha

import "github.com/abstractionsinc/commandment/cli"

func Declare(root *cli.CommandBuilder[struct{}]) {
	root.Subcommands.Command(cli.Command[struct{}]{Name: "alpha", Description: cli.Description{Short: "shared source"}})
}

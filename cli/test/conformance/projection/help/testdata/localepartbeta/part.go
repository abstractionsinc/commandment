// Package localepartbeta provides a statically authored command in a different imported Go package.
package localepartbeta

import "github.com/abstractionsinc/commandment/cli"

func Declare(root *cli.CommandBuilder[struct{}]) {
	root.Subcommands.Command(cli.Command[struct{}]{Name: "beta", Description: cli.Description{Short: "shared source"}})
}

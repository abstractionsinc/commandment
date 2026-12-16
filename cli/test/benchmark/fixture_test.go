package benchmark

import (
	"fmt"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
)

// These few config shapes intentionally bound generic instantiation cost in this large external
// benchmark package. Reuse a shape only when its storage is truthful for the workload; do not
// add unrelated state merely to avoid another config type.

type emptyConfig struct{}

type stringConfig struct {
	Value  string
	Values [256]string
}

type flagConfig struct {
	Flags  [256]bool
	Value  string
	Locale cli.Locale
}

type helpConfig struct {
	Flags   [64]bool
	Values  [257]string
	Visible string
}

type inputConfig struct {
	Value   string
	Target  bool
	Strings []string
	Locale  cli.Locale
}

type declarationPlacement string

const (
	placementUnrelated declarationPlacement = "Unrelated"
	placementSelected  declarationPlacement = "Selected"
)

func projectionBreadthFixture(tb testing.TB, commands int) cli.Application {
	tb.Helper()
	definition := cli.Definition[stringConfig]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[stringConfig]) {
			for index := range commands {
				root.Subcommands.Command(cli.Command[stringConfig]{
					Name: fmt.Sprintf("command-%04d", index),
					Declare: func(child *cli.CommandBuilder[stringConfig]) {
						child.Flags.String(&child.Config.Values[index]).Long(fmt.Sprintf("flag-%04d", index))
					},
				})
			}
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		tb.Fatalf("projection breadth compile: %v", err)
	}
	return app
}

func projectionDepthFixture(tb testing.TB, depth int) cli.Application {
	tb.Helper()
	var declare func(*cli.CommandBuilder[stringConfig], int)
	declare = func(parent *cli.CommandBuilder[stringConfig], level int) {
		if level == depth {
			return
		}
		parent.Subcommands.Command(cli.Command[stringConfig]{
			Name: fmt.Sprintf("level-%03d", level),
			Declare: func(child *cli.CommandBuilder[stringConfig]) {
				declare(child, level+1)
			},
		})
	}
	definition := cli.Definition[stringConfig]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[stringConfig]) {
			declare(root, 0)
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		tb.Fatalf("projection depth compile: %v", err)
	}
	return app
}

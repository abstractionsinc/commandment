package clitest_test

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

type grammarProfileFixtureConfig struct {
	Profile string
	Verbose bool
}

func grammarProfileApplication(t *testing.T, name string) cli.Application {
	t.Helper()
	run := func(context.Context, *grammarProfileFixtureConfig) error { return nil }
	definition := cli.Definition[grammarProfileFixtureConfig]{
		Name: name,
		Help: cli.HelpConfig{
			Disabled: true,
		},
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Run: run,
		Declare: func(root *cli.CommandBuilder[grammarProfileFixtureConfig]) {
			domain := cli.Value.Domain(cli.Value.Assign[string](), func(values *cli.ValueDomainBuilder[string]) {
				values.Value("one", "one")
				values.Value("two", "two")
			})
			profile := root.Values.Value(&root.Config.Profile, domain)
			root.Values.Default(profile, "one")
			root.Flags.ValueFor(profile).Occurrences(cli.Count.Optional()).Long("profile")
			root.Profiles.Switch(profile, func(cases *cli.GrammarProfileCases[grammarProfileFixtureConfig, string]) {
				cases.Case("one", func(active *cli.CommandBuilder[grammarProfileFixtureConfig]) {
					active.Subcommands.Command(cli.Command[grammarProfileFixtureConfig]{
						Name: "alpha",
					})
				})
				cases.Case("two", func(active *cli.CommandBuilder[grammarProfileFixtureConfig]) {
					active.Subcommands.Command(cli.Command[grammarProfileFixtureConfig]{
						Name: "beta",
					})
				})
				cases.Default(func(active *cli.CommandBuilder[grammarProfileFixtureConfig]) {
					active.Flags.Bool(&active.Config.Verbose).Long("verbose")
				})
			})
		},
	}
	return clitest.Compile(t, definition)
}

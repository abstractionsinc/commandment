package conformance

import (
	"context"
	"slices"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestDelegationPreservesTheTailAndRecognizesOnlyInitialWrapperHelp(t *testing.T) {
	t.Parallel()
	type rootConfig struct{ Connection string }
	type composeConfig struct {
		Args []string
		Help bool
	}
	tests := []struct {
		name string
		tail []string
		help bool
	}{
		{
			name: "empty",
		},
		{
			name: "long help",
			tail: []string{"--help"},
			help: true,
		},
		{
			name: "short help",
			tail: []string{"-h"},
			help: true,
		},
		{
			name: "ancestor short",
			tail: []string{"-c", "file", "up"},
		},
		{
			name: "parent long",
			tail: []string{"--connection", "dev"},
		},
		{
			name: "late help",
			tail: []string{"--profile", "x", "up", "--help"},
		},
		{
			name: "literal input",
			tail: []string{"--", "--help", "", "@x", "a b", "--"},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			var got composeConfig
			calls := 0
			compose := cli.Command[composeConfig]{
				Name: "compose",
				Declare: func(cb *cli.CommandBuilder[composeConfig]) {
					args := cb.Values.Sequence(&cb.Config.Args, cli.Value.String())
					tail := cb.Arguments.Delegate(args, "ARG")
					tail.WrapperHelp(&cb.Config.Help, "--help", "-h")
				},
				Run: func(_ context.Context, cfg *composeConfig) error {
					calls++
					got = composeConfig{
						Args: slices.Clone(cfg.Args),
						Help: cfg.Help,
					}
					return nil
				},
			}
			definition := cli.Definition[rootConfig]{
				Name: "tool",
				Help: cli.HelpConfig{
					ReplaceEntries: func(entries *cli.HelpActionEntries) {
						entries.Long("help").Placement(cli.FlagPlacementSubtree)
						entries.Short('h').Placement(cli.FlagPlacementCommand)
					},
				},
				Declare: func(root *cli.CommandBuilder[rootConfig]) {
					flag := root.Flags.String(&root.Config.Connection).Placement(cli.FlagPlacementCommand)
					flag.Long("connection")
					flag.Short('c')
					root.Subcommands.Command(compose)
				},
			}
			app := clitest.Compile(t, definition)
			args := slices.Concat([]string{"-c", "remote", "compose"}, test.tail)
			inspection := cli.InspectionRequest{
				Args: args,
			}
			proof := clitest.Inspect(t.Context(), app, inspection)
			proof.Require(t, clitest.InspectionReady())
			for index, token := range test.tail {
				item := clitest.TokenAt(index + 3)
				proof.Require(t, item.Role(cli.TokenRolePassThrough), item.Text(token))
			}
			if calls != 0 {
				t.Fatalf("Inspect called the handler %d times", calls)
			}
			request := cli.RunRequest{
				Args: args,
			}
			if err := app.Run(t.Context(), request); err != nil {
				t.Fatal(err)
			}
			if calls != 1 || got.Help != test.help || !slices.Equal(got.Args, test.tail) {
				t.Fatalf("calls=%d help=%t args=%q, want one call help=%t args=%q", calls, got.Help, got.Args, test.help, test.tail)
			}
		})
	}
}

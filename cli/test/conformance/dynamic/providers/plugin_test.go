package conformance

import (
	"context"
	"slices"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestDynamicPluginOwnsInheritedFlagsHelpAndTerminator(t *testing.T) {
	t.Parallel()
	type config struct{ Namespace string }
	type pluginConfig struct{ Args []string }
	var calls [][]string
	plugin := cli.Command[pluginConfig]{
		Name: "foo",
		Declare: func(cb *cli.CommandBuilder[pluginConfig]) {
			args := cb.Values.Sequence(&cb.Config.Args, cli.Value.String())
			cb.Arguments.Delegate(args, "ARG")
		},
		Run: func(_ context.Context, cfg *pluginConfig) error {
			calls = append(calls, slices.Clone(cfg.Args))
			return nil
		},
	}
	provide := func(_ context.Context, batch *cli.CommandBatch[config]) error {
		batch.Command(plugin)
		return nil
	}
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			ReplaceEntries: func(entries *cli.HelpActionEntries) {
				entries.Long("help").Placement(cli.FlagPlacementSubtree)
			},
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			flag := root.Flags.String(&root.Config.Namespace)
			flag.Placement(cli.FlagPlacementSubtree).Long("namespace")
			root.Subcommands.CommandsFrom(provide)
		},
	}
	app := clitest.Compile(t, definition)
	request := cli.RunRequest{
		Args: []string{"foo", "--namespace", "prod", "--help", "--", ""},
	}
	if err := app.Run(t.Context(), request); err != nil {
		t.Fatal(err)
	}
	want := []string{"--namespace", "prod", "--help", "--", ""}
	if len(calls) != 1 || !slices.Equal(calls[0], want) {
		t.Fatalf("plugin calls=%q, want one call with %q", calls, want)
	}
}

func TestPreferSubcommandsSelectsDeepestExecutableAndPreservesTentativeTokens(t *testing.T) {
	t.Parallel()
	type pluginConfig struct{ Args []string }
	var selected string
	var gotArgs []string
	baz := cli.Command[pluginConfig]{
		Name: "baz",
		Declare: func(cb *cli.CommandBuilder[pluginConfig]) {
			args := cb.Values.Sequence(&cb.Config.Args, cli.Value.String())
			cb.Arguments.Delegate(args, "ARG")
		},
		Run: func(_ context.Context, cfg *pluginConfig) error {
			selected = "foo-bar-baz"
			gotArgs = slices.Clone(cfg.Args)
			return nil
		},
	}
	bar := cli.Command[struct{}]{
		Name:              "bar",
		RequireSubcommand: true,
		Declare: func(cb *cli.CommandBuilder[struct{}]) {
			cb.Subcommands.Command(baz)
		},
	}
	foo := cli.Command[pluginConfig]{
		Name: "foo",
		Declare: func(cb *cli.CommandBuilder[pluginConfig]) {
			args := cb.Values.Sequence(&cb.Config.Args, cli.Value.String())
			tail := cb.Arguments.Delegate(args, "ARG")
			tail.PreferSubcommands()
			cb.Subcommands.Command(bar)
		},
		Run: func(_ context.Context, cfg *pluginConfig) error {
			selected = "foo"
			gotArgs = slices.Clone(cfg.Args)
			return nil
		},
	}
	definition := cli.Definition[struct{}]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			root.Subcommands.Command(foo)
		},
	}
	app := clitest.Compile(t, definition)

	deep := cli.RunRequest{
		Args: []string{"foo", "bar", "baz", "-n", "x"},
	}
	if err := app.Run(t.Context(), deep); err != nil {
		t.Fatal(err)
	}
	if selected != "foo-bar-baz" || !slices.Equal(gotArgs, []string{"-n", "x"}) {
		t.Fatalf("deep: selected=%q args=%q, want foo-bar-baz [-n x]", selected, gotArgs)
	}

	fallback := cli.RunRequest{
		Args: []string{"foo", "bar", "quux"},
	}
	if err := app.Run(t.Context(), fallback); err != nil {
		t.Fatal(err)
	}
	if selected != "foo" || !slices.Equal(gotArgs, []string{"bar", "quux"}) {
		t.Fatalf("fallback: selected=%q args=%q, want foo [bar quux]", selected, gotArgs)
	}
}

func TestCompletionTransfersAnOperandThatCannotNameAChild(t *testing.T) {
	t.Parallel()
	type config struct{ Args []string }
	delegate := func(_ context.Context, _ *config, request cli.CompletionDelegationRequest) (cli.CompletionDelegation, error) {
		return cli.CompletionDelegation{Args: request.Args, Cursor: request.Cursor}, nil
	}
	child := cli.Command[config]{
		Name: "bar",
		Declare: func(cb *cli.CommandBuilder[config]) {
			args := cb.Values.Sequence(&cb.Config.Args, cli.Value.String())
			cb.Arguments.Delegate(args, "ARG")
		},
		Run: func(context.Context, *config) error { return nil },
	}
	parent := cli.Command[config]{
		Name: "foo",
		Declare: func(cb *cli.CommandBuilder[config]) {
			cb.Subcommands.Command(child)
			args := cb.Values.Sequence(&cb.Config.Args, cli.Value.String())
			tail := cb.Arguments.Delegate(args, "ARG")
			tail.PreferSubcommands()
			tail.DelegateCompletionBy(delegate)
		},
		Run: func(context.Context, *config) error { return nil },
	}
	definition := cli.Definition[struct{}]{
		Name:    "tool",
		Declare: func(root *cli.CommandBuilder[struct{}]) { root.Subcommands.Command(parent) },
	}
	app := clitest.Compile(t, definition)
	request := cli.CompletionRequest{
		Args:   []string{"foo", "operand"},
		Cursor: cli.CompletionCursor{Argument: 1, Byte: 7},
		Client: cli.CompletionClient{Capabilities: cli.CompletionClientCapabilities{Delegation: true}},
	}
	delegation := clitest.CompletionDelegation()
	proof := clitest.Complete(t.Context(), app, request)
	proof.Require(t, delegation.ArgsExactly("operand"), delegation.Cursor(cli.CompletionCursor{Byte: 7}))
	request.Args = []string{"foo", "ba"}
	request.Cursor.Byte = 2
	clitest.Complete(t.Context(), app, request).Require(t, delegation.Absent())
}

func TestProviderEntryPlacementLeavesSiblingCommandsUnchanged(t *testing.T) {
	t.Parallel()
	type config struct{ Namespace string }
	run := func(context.Context, *struct{}) error { return nil }
	provide := func(_ context.Context, batch *cli.CommandBatch[config]) error {
		batch.EntriesBeforeFlags()
		batch.Command(cli.Command[struct{}]{Name: "external", Run: run})
		return nil
	}
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			flag := root.Flags.String(&root.Config.Namespace)
			flag.Placement(cli.FlagPlacementSubtree).Long("namespace")
			root.Subcommands.Command(cli.Command[struct{}]{Name: "local", Run: run})
			root.Subcommands.CommandsFrom(provide)
		},
	}
	app := clitest.Compile(t, definition)
	for _, args := range [][]string{{"--namespace", "prod", "local"}, {"external", "--namespace", "prod"}} {
		if err := app.Run(t.Context(), cli.RunRequest{Args: args}); err != nil {
			t.Fatalf("Run(%q) failed: %v", args, err)
		}
	}
	request := cli.RunRequest{Args: []string{"--namespace", "prod", "external"}}
	err := app.Run(t.Context(), request)
	clitest.Diagnostics(err).Require(t, clitest.DiagnosticAt(0).Code(cli.DiagnosticMisplacedFlag))
}

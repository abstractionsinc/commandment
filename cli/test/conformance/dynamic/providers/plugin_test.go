package conformance

import (
	"context"
	"errors"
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

func TestProvidedCommandShadowsInheritedShortSpelling(t *testing.T) {
	t.Parallel()

	type rootConfig struct{ Verbosity int }
	type pluginConfig struct{ Verbose bool }
	var root rootConfig
	var plugin pluginConfig
	rootCalls, pluginCalls, providerCalls := 0, 0, 0
	capture := func(ctx context.Context, cfg *rootConfig, next cli.MiddlewareNext) error {
		root = *cfg
		rootCalls++
		return next(ctx)
	}
	provided := cli.Command[pluginConfig]{
		Name: "external",
		Declare: func(cb *cli.CommandBuilder[pluginConfig]) {
			cb.Flags.Bool(&cb.Config.Verbose).Placement(cli.FlagPlacementCommand).Short('v').FixedValue(true).ShadowInherited()
		},
		Run: func(_ context.Context, cfg *pluginConfig) error {
			plugin = *cfg
			pluginCalls++
			return nil
		},
	}
	provide := func(_ context.Context, batch *cli.CommandBatch[rootConfig]) error {
		providerCalls++
		batch.Command(provided)
		return nil
	}
	definition := cli.Definition[rootConfig]{
		Name:       "tool",
		Middleware: []cli.Middleware[rootConfig]{capture},
		Declare: func(cb *cli.CommandBuilder[rootConfig]) {
			cb.Flags.Int(&cb.Config.Verbosity).Placement(cli.FlagPlacementSubtree).Short('v')
			cb.Subcommands.CommandsFrom(provide)
		},
	}
	app := clitest.Compile(t, definition)
	request := cli.RunRequest{Args: []string{"-v", "3", "external", "-v"}}
	if err := app.Run(t.Context(), request); err != nil {
		t.Fatalf("provided command Run: %v", err)
	}
	if root.Verbosity != 3 || !plugin.Verbose || rootCalls != 1 || pluginCalls != 1 || providerCalls != 1 {
		t.Fatalf("root=%+v plugin=%+v calls=%d/%d/%d, want root 3, plugin true and one call each", root, plugin, rootCalls, pluginCalls, providerCalls)
	}
}

func TestAuthoritativeDelegatedCompletionProducesResults(t *testing.T) {
	t.Parallel()
	type config struct{ Args []string }
	failure := errors.New("external completion failed")
	var requests []cli.CompletionDelegationRequest
	complete := func(_ context.Context, _ *config, request cli.CompletionDelegationRequest) (cli.CompletionContribution, error) {
		requests = append(requests, request)
		contribution := cli.CompletionContribution{
			Candidates: []cli.CompletionCandidate{
				{Value: "project", Description: "Project environment"},
				{Value: "production", Description: "Production environment"},
			},
			Spacing:       cli.CompletionSpacingNoSpace,
			PreserveOrder: true,
		}
		switch request.Args[0] {
		case "--fail":
			return contribution, failure
		case "--files":
			return cli.CompletionContribution{Native: &cli.CompletionNativeIntent{Kind: cli.CompletionNativeFiles, Mode: cli.CompletionNativeAlways, Extensions: []string{".yaml", ".yml"}}}, nil
		case "--directories":
			return cli.CompletionContribution{Native: &cli.CompletionNativeIntent{Kind: cli.CompletionNativeDirectories, Mode: cli.CompletionNativeAlways, Directory: "configs"}}, nil
		case "--invalid":
			return cli.CompletionContribution{Native: &cli.CompletionNativeIntent{Kind: cli.CompletionNativeDirectories, Mode: cli.CompletionNativeAlways, Extensions: []string{".yaml"}}}, nil
		}
		return contribution, nil
	}
	external := cli.Command[config]{
		Name: "external",
		Declare: func(cb *cli.CommandBuilder[config]) {
			args := cb.Values.Sequence(&cb.Config.Args, cli.Value.String())
			tail := cb.Arguments.Delegate(args, "ARG")
			tail.PreferSubcommands()
			tail.CompleteBy(complete)
			cb.Subcommands.Command(cli.Command[struct{}]{Name: "builtin", Run: func(context.Context, *struct{}) error { return nil }})
		},
		Run: func(context.Context, *config) error { return nil },
	}
	definition := cli.Definition[struct{}]{Name: "tool", Declare: func(cb *cli.CommandBuilder[struct{}]) {
		cb.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[struct{}]) error {
			batch.Command(external)
			return nil
		})
	}}
	app := clitest.Compile(t, definition)
	request := cli.CompletionRequest{
		Args: []string{"external", "--target", "pro"}, Cursor: cli.CompletionCursor{Argument: 2, Byte: 3},
		WorkingDirectory: "/work",
		Client:           cli.CompletionClient{Ranking: cli.CompletionRankingModeLexical, Capabilities: cli.CompletionClientCapabilities{Descriptions: true}},
	}
	project, production := clitest.CompletionItem("project"), clitest.CompletionItem("production")
	proof := clitest.Complete(t.Context(), app, request)
	proof.Require(t, clitest.DiagnosticsExactly(), clitest.CompletionItemsExactly(project, production), project.Description("Project environment"), production.Description("Production environment"), clitest.CompletionSpacing(cli.CompletionSpacingNoSpace), clitest.CompletionDelegation().Absent())
	ordered, err := proof.Completion()
	if err != nil || len(ordered.Items) != 2 || ordered.Items[0].Value != "project" || ordered.Items[1].Value != "production" || !ordered.PreserveOrder {
		t.Fatalf("external order = %+v, err=%v", ordered.Items, err)
	}
	if len(requests) != 1 || !slices.Equal(requests[0].Args, []string{"--target", "pro"}) || requests[0].Cursor != (cli.CompletionCursor{Argument: 1, Byte: 3}) || requests[0].WorkingDirectory != "/work" {
		t.Fatalf("unexpected delegated requests: %+v", requests)
	}
	known := cli.CompletionRequest{Args: []string{"external", "bu"}, Cursor: cli.CompletionCursor{Argument: 1, Byte: 2}}
	clitest.Complete(t.Context(), app, known).Require(t, clitest.DiagnosticsExactly(), clitest.CompletionItemsExactly(clitest.CompletionItem("builtin")))
	if len(requests) != 1 {
		t.Fatalf("known child invoked external producer: %d requests", len(requests))
	}
	request.Args = []string{"external", "--fail", "pro"}
	result, err := app.Complete(t.Context(), request)
	if !errors.Is(err, failure) || len(result.Items) != 0 || len(requests) != 2 {
		t.Fatalf("failed external result admitted: err=%v items=%v calls=%d", err, result.Items, len(requests))
	}
	for _, tc := range []struct {
		arg        string
		kind       cli.CompletionNativeKind
		extensions []string
		directory  string
	}{
		{arg: "--files", kind: cli.CompletionNativeFiles, extensions: []string{".yaml", ".yml"}},
		{arg: "--directories", kind: cli.CompletionNativeDirectories, directory: "configs"},
	} {
		request.Args = []string{"external", tc.arg, "pro"}
		request.Client.Capabilities.Native = cli.CompletionNativeCapabilities{Files: true, Directories: true, FileExtensions: true, DirectoryRoot: true}
		result, err = app.Complete(t.Context(), request)
		if err != nil || len(result.NativeRequests) != 1 {
			t.Fatalf("%s: native requests=%+v, err=%v", tc.arg, result.NativeRequests, err)
		}
		native := result.NativeRequests[0]
		if native.Kind != tc.kind || !slices.Equal(native.Extensions, tc.extensions) || native.Directory != tc.directory {
			t.Fatalf("%s: native=%+v", tc.arg, native)
		}
		request.Client.Capabilities.Native = cli.CompletionNativeCapabilities{Files: true, Directories: true}
		result, err = app.Complete(t.Context(), request)
		if err != nil || len(result.NativeRequests) != 0 {
			t.Fatalf("unsupported filter %s became unrestricted: %+v, err=%v", tc.arg, result.NativeRequests, err)
		}
	}
	request.Args = []string{"external", "--invalid", "pro"}
	result, err = app.Complete(t.Context(), request)
	if err == nil || len(result.NativeRequests) != 0 {
		t.Fatalf("invalid filter admitted: %+v, err=%v", result.NativeRequests, err)
	}
}

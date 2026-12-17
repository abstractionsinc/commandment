package conformance

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestLocalSpellingPreservesTheEarlierRootValue(t *testing.T) {
	t.Parallel()
	type rootConfig struct{ Namespace string }
	type psConfig struct{ Namespace bool }
	var namespace string
	var displayed []bool
	capture := func(ctx context.Context, cfg *rootConfig, next cli.MiddlewareNext) error {
		namespace = cfg.Namespace
		return next(ctx)
	}
	ps := cli.Command[psConfig]{
		Name: "ps",
		Declare: func(cb *cli.CommandBuilder[psConfig]) {
			flag := cb.Flags.ValueFor(cb.Values.Bool(&cb.Config.Namespace)).Placement(cli.FlagPlacementCommand)
			flag.Long("ns").ImplicitValue(true)
			flag.Long("namespace").ImplicitValue(true).Hidden().ShadowInherited()
		},
		Run: func(_ context.Context, cfg *psConfig) error {
			displayed = append(displayed, cfg.Namespace)
			return nil
		},
	}
	definition := cli.Definition[rootConfig]{
		Name:       "tool",
		Middleware: []cli.Middleware[rootConfig]{capture},
		Declare: func(root *cli.CommandBuilder[rootConfig]) {
			flag := root.Flags.String(&root.Config.Namespace)
			flag.Placement(cli.FlagPlacementSubtree).Long("namespace")
			root.Subcommands.Command(ps)
		},
	}
	app := clitest.Compile(t, definition)
	request := cli.RunRequest{
		Args: []string{"--namespace=production", "ps", "--namespace"},
	}
	if err := app.Run(t.Context(), request); err != nil {
		t.Fatal(err)
	}
	if namespace != "production" || len(displayed) != 1 || !displayed[0] {
		t.Fatalf("root=%q ps=%v, want production and [true]", namespace, displayed)
	}
	request.Args = []string{"ps", "--namespace=false"}
	if err := app.Run(t.Context(), request); err != nil {
		t.Fatal(err)
	}
	if namespace != "" || len(displayed) != 2 || displayed[1] {
		t.Fatalf("root=%q ps=%v, want empty root and [true false]", namespace, displayed)
	}
}

func TestShadowInheritedRejectsUnmarkedCollisionAndSubtree(t *testing.T) {
	t.Parallel()
	type rootConfig struct{ Namespace string }
	type childConfig struct{ Namespace bool }

	t.Run("unmarked collision rejected", func(t *testing.T) {
		t.Parallel()
		child := cli.Command[childConfig]{
			Name: "ps",
			Declare: func(cb *cli.CommandBuilder[childConfig]) {
				cb.Flags.Bool(&cb.Config.Namespace).Placement(cli.FlagPlacementCommand).Long("namespace")
			},
		}
		definition := cli.Definition[rootConfig]{
			Name: "tool",
			Declare: func(root *cli.CommandBuilder[rootConfig]) {
				root.Flags.String(&root.Config.Namespace).Placement(cli.FlagPlacementSubtree).Long("namespace")
				root.Subcommands.Command(child)
			},
		}
		if _, err := cli.Compile(definition); err == nil {
			t.Fatal("expected unmarked inherited flag collision to be rejected")
		}
	})

	t.Run("subtree spelling mark rejected", func(t *testing.T) {
		t.Parallel()
		child := cli.Command[childConfig]{
			Name: "ps",
			Declare: func(cb *cli.CommandBuilder[childConfig]) {
				cb.Flags.Bool(&cb.Config.Namespace).Placement(cli.FlagPlacementSubtree).Long("namespace").ShadowInherited()
			},
		}
		definition := cli.Definition[rootConfig]{
			Name: "tool",
			Declare: func(root *cli.CommandBuilder[rootConfig]) {
				root.Subcommands.Command(child)
			},
		}
		if _, err := cli.Compile(definition); err == nil {
			t.Fatal("expected ShadowInherited on subtree flag to be rejected")
		}
	})
}

func TestShadowInheritedExpiresOnGrandchildAndDoesNotRetryRootString(t *testing.T) {
	t.Parallel()
	type rootConfig struct{ Namespace string }
	type psConfig struct{ Namespace bool }
	var rootNS string
	capture := func(ctx context.Context, cfg *rootConfig, next cli.MiddlewareNext) error {
		rootNS = cfg.Namespace
		return next(ctx)
	}
	sub := cli.Command[struct{}]{
		Name: "sub",
		Run:  func(context.Context, *struct{}) error { return nil },
	}
	ps := cli.Command[psConfig]{
		Name: "ps",
		Declare: func(cb *cli.CommandBuilder[psConfig]) {
			namespace := cb.Values.Bool(&cb.Config.Namespace)
			cb.Values.ResolveWith(namespace, cli.Value.KeepLast())
			flag := cb.Flags.ValueFor(namespace).Placement(cli.FlagPlacementCommand)
			flag.Long("ns").ImplicitValue(true)
			flag.Long("namespace").ImplicitValue(true).Hidden().ShadowInherited()
			cb.Subcommands.Command(sub)
		},
		Run: func(context.Context, *psConfig) error { return nil },
	}
	definition := cli.Definition[rootConfig]{
		Name:       "tool",
		Middleware: []cli.Middleware[rootConfig]{capture},
		Declare: func(root *cli.CommandBuilder[rootConfig]) {
			root.Flags.String(&root.Config.Namespace).Placement(cli.FlagPlacementSubtree).Long("namespace")
			root.Subcommands.Command(ps)
		},
	}
	app := clitest.Compile(t, definition)

	// Invalid boolean value must fail on local ps --namespace, never retry root string.
	bad := cli.RunRequest{
		Args: []string{"ps", "--namespace=production"},
	}
	if err := app.Run(t.Context(), bad); err == nil {
		t.Fatal("expected invalid boolean value for shadowed --namespace=production to fail")
	}

	// Grandchild restores root subtree --namespace string flag.
	grandchild := cli.RunRequest{
		Args: []string{"ps", "sub", "--namespace=production"},
	}
	if err := app.Run(t.Context(), grandchild); err != nil {
		t.Fatalf("grandchild failed: %v", err)
	}
	if rootNS != "production" {
		t.Fatalf("grandchild root namespace=%q, want production", rootNS)
	}
}

func TestShortShadowPreservesValueOwnership(t *testing.T) {
	t.Parallel()

	type rootConfig struct{ Verbosity int }
	type childConfig struct{ Verbose, Quiet bool }
	type observation struct {
		Root                          rootConfig
		Child                         childConfig
		MiddlewareCalls, HandlerCalls int
	}
	cases := []struct {
		name string
		args []string
		want observation
	}{
		{
			name: "separate root and implicit local",
			args: []string{"-v", "3", "status", "-v"},
			want: observation{Root: rootConfig{Verbosity: 3}, Child: childConfig{Verbose: true}, MiddlewareCalls: 1, HandlerCalls: 1},
		},
		{
			name: "joined root and explicit false local",
			args: []string{"-v4", "status", "-v=false"},
			want: observation{Root: rootConfig{Verbosity: 4}, MiddlewareCalls: 1, HandlerCalls: 1},
		},
		{
			name: "assigned root and local cluster",
			args: []string{"-v=5", "status", "-qv"},
			want: observation{Root: rootConfig{Verbosity: 5}, Child: childConfig{Verbose: true, Quiet: true}, MiddlewareCalls: 1, HandlerCalls: 1},
		},
		{
			name: "unshadowed sibling spelling",
			args: []string{"status", "--verbosity=6", "-v"},
			want: observation{Root: rootConfig{Verbosity: 6}, Child: childConfig{Verbose: true}, MiddlewareCalls: 1, HandlerCalls: 1},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			var got observation
			capture := func(ctx context.Context, cfg *rootConfig, next cli.MiddlewareNext) error {
				got.Root = *cfg
				got.MiddlewareCalls++
				return next(ctx)
			}
			status := cli.Command[childConfig]{
				Name: "status",
				Declare: func(cb *cli.CommandBuilder[childConfig]) {
					verbose := cb.Flags.ValueFor(cb.Values.Bool(&cb.Config.Verbose)).Placement(cli.FlagPlacementCommand)
					verbose.Short('v').ImplicitValue(true).ValueForms(cli.FlagValueFormAssigned).ShadowInherited()
					cb.Flags.Bool(&cb.Config.Quiet).Short('q').FixedValue(true)
				},
				Run: func(_ context.Context, cfg *childConfig) error {
					got.Child = *cfg
					got.HandlerCalls++
					return nil
				},
			}
			definition := cli.Definition[rootConfig]{
				Name:       "tool",
				Middleware: []cli.Middleware[rootConfig]{capture},
				Declare: func(cb *cli.CommandBuilder[rootConfig]) {
					cb.Dialect.ShortFlagClustering(cli.ShortFlagClusteringEnabled)
					verbosity := cb.Flags.Int(&cb.Config.Verbosity).Placement(cli.FlagPlacementSubtree)
					verbosity.Long("verbosity")
					verbosity.Short('v').ValueForms(cli.FlagValueFormSeparate, cli.FlagValueFormJoined, cli.FlagValueFormAssigned)
					cb.Subcommands.Command(status)
				},
			}
			app := clitest.Compile(t, definition)
			request := cli.RunRequest{Args: tc.args}
			if err := app.Run(t.Context(), request); err != nil {
				t.Fatalf("Run(%q): %v", tc.args, err)
			}
			if got != tc.want {
				t.Fatalf("Run(%q) = %+v, want %+v", tc.args, got, tc.want)
			}
		})
	}
}

func TestShortShadowPreservesStringDestinations(t *testing.T) {
	t.Parallel()

	type config struct{ Namespace string }
	cases := []struct {
		name string
		args []string
	}{
		{name: "separate", args: []string{"-n", "production", "configure", "-n", "development"}},
		{name: "joined", args: []string{"-nproduction", "configure", "-ndevelopment"}},
		{name: "assigned", args: []string{"-n=production", "configure", "-n=development"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			var root, local config
			rootCalls, localCalls := 0, 0
			capture := func(ctx context.Context, cfg *config, next cli.MiddlewareNext) error {
				root = *cfg
				rootCalls++
				return next(ctx)
			}
			configure := cli.Command[config]{
				Name: "configure",
				Declare: func(cb *cli.CommandBuilder[config]) {
					flag := cb.Flags.String(&cb.Config.Namespace).Placement(cli.FlagPlacementCommand)
					flag.Short('n').ValueForms(cli.FlagValueFormSeparate, cli.FlagValueFormJoined, cli.FlagValueFormAssigned).ShadowInherited()
				},
				Run: func(_ context.Context, cfg *config) error {
					local = *cfg
					localCalls++
					return nil
				},
			}
			definition := cli.Definition[config]{
				Name:       "tool",
				Middleware: []cli.Middleware[config]{capture},
				Declare: func(cb *cli.CommandBuilder[config]) {
					flag := cb.Flags.String(&cb.Config.Namespace).Placement(cli.FlagPlacementSubtree)
					flag.Short('n').ValueForms(cli.FlagValueFormSeparate, cli.FlagValueFormJoined, cli.FlagValueFormAssigned)
					cb.Subcommands.Command(configure)
				},
			}
			app := clitest.Compile(t, definition)
			request := cli.RunRequest{Args: tc.args}
			if err := app.Run(t.Context(), request); err != nil {
				t.Fatalf("Run(%q): %v", tc.args, err)
			}
			if root.Namespace != "production" || local.Namespace != "development" || rootCalls != 1 || localCalls != 1 {
				t.Fatalf("root namespace = %q (%d calls), local namespace = %q (%d calls), want production and development with one call each", root.Namespace, rootCalls, local.Namespace, localCalls)
			}

			// Inspect must retain both independently authored values, not just the final spelling owner.
			inspection := cli.InspectionRequest{Args: tc.args}
			clitest.Inspect(t.Context(), app, inspection).Require(t,
				clitest.InspectionReady(),
				clitest.Command("configure").Selected(),
				clitest.RootCommand().Flag("-n").Value().Text("production"),
				clitest.Command("configure").Flag("-n").Value().Text("development"),
			)
		})
	}
}

func TestShortShadowScopeAndRejectedValue(t *testing.T) {
	t.Parallel()

	type rootConfig struct{ Verbosity int }
	type childConfig struct{ Verbose bool }
	var root rootConfig
	var child childConfig
	rootCalls, childCalls, detailCalls := 0, 0, 0
	capture := func(ctx context.Context, cfg *rootConfig, next cli.MiddlewareNext) error {
		root = *cfg
		rootCalls++
		return next(ctx)
	}
	detail := cli.Command[struct{}]{
		Name: "detail",
		Run: func(context.Context, *struct{}) error {
			detailCalls++
			return nil
		},
	}
	status := cli.Command[childConfig]{
		Name: "status",
		Declare: func(cb *cli.CommandBuilder[childConfig]) {
			verbose := cb.Flags.ValueFor(cb.Values.Bool(&cb.Config.Verbose)).Placement(cli.FlagPlacementCommand)
			verbose.Short('v').ImplicitValue(true).ValueForms(cli.FlagValueFormAssigned).ShadowInherited()
			cb.Subcommands.Command(detail)
		},
		Run: func(_ context.Context, cfg *childConfig) error {
			child = *cfg
			childCalls++
			return nil
		},
	}
	definition := cli.Definition[rootConfig]{
		Name:       "tool",
		Middleware: []cli.Middleware[rootConfig]{capture},
		Declare: func(cb *cli.CommandBuilder[rootConfig]) {
			cb.Flags.Int(&cb.Config.Verbosity).Placement(cli.FlagPlacementSubtree).Short('v').ValueForms(cli.FlagValueFormSeparate, cli.FlagValueFormAssigned)
			cb.Subcommands.Command(status)
		},
	}
	app := clitest.Compile(t, definition)
	local := cli.RunRequest{Args: []string{"status", "-v"}}
	if err := app.Run(t.Context(), local); err != nil {
		t.Fatalf("local positive control: %v", err)
	}
	if root.Verbosity != 0 || !child.Verbose || rootCalls != 1 || childCalls != 1 || detailCalls != 0 {
		t.Fatalf("local control root=%+v child=%+v calls=%d/%d/%d, want local true only", root, child, rootCalls, childCalls, detailCalls)
	}

	// 3 is valid for the ancestor integer but not for the selected local Boolean.
	invalid := cli.RunRequest{Args: []string{"status", "-v=3"}}
	err := app.Run(t.Context(), invalid)
	clitest.Diagnostics(err).Require(t, clitest.DiagnosticsExactly(clitest.Diagnostic(cli.DiagnosticInvalidValue)))
	if rootCalls != 1 || childCalls != 1 || detailCalls != 0 {
		t.Fatalf("invalid local input executed callbacks: calls=%d/%d/%d, want unchanged 1/1/0", rootCalls, childCalls, detailCalls)
	}

	grandchild := cli.RunRequest{Args: []string{"status", "detail", "-v", "4"}}
	if err := app.Run(t.Context(), grandchild); err != nil {
		t.Fatalf("grandchild Run: %v", err)
	}
	if root.Verbosity != 4 || rootCalls != 2 || childCalls != 1 || detailCalls != 1 {
		t.Fatalf("grandchild root=%+v calls=%d/%d/%d, want verbosity 4 and calls 2/1/1", root, rootCalls, childCalls, detailCalls)
	}
}

func TestShortShadowConditionalClusterOwnership(t *testing.T) {
	t.Parallel()

	type rootConfig struct{ Verbose bool }
	type childConfig struct {
		Profile        string
		Verbose, Quiet bool
	}
	var root rootConfig
	var child childConfig
	rootCalls, childCalls := 0, 0
	capture := func(ctx context.Context, cfg *rootConfig, next cli.MiddlewareNext) error {
		root = *cfg
		rootCalls++
		return next(ctx)
	}
	status := cli.Command[childConfig]{
		Name: "status",
		Declare: func(cb *cli.CommandBuilder[childConfig]) {
			cb.Dialect.DashlessFlags(cli.DashlessFlagModeInitialCluster)
			cb.Flags.Bool(&cb.Config.Quiet).Short('q').FixedValue(true)
			domain := cli.Value.Domain(cli.Value.Assign[string](), func(values *cli.ValueDomainBuilder[string]) {
				values.Value("local", "local")
				values.Value("inherited", "inherited")
			})
			profile := cb.Values.Value(&cb.Config.Profile, domain)
			cb.Values.Default(profile, "local")
			cb.Values.Environment(profile, "TOOL_PROFILE")
			cb.Profiles.Switch(profile, func(cases *cli.GrammarProfileCases[childConfig, string]) {
				cases.Case("local", func(active *cli.CommandBuilder[childConfig]) {
					active.Flags.Bool(&active.Config.Verbose).Placement(cli.FlagPlacementCommand).Short('v').FixedValue(true).ShadowInherited()
				})
				cases.Case("inherited", func(*cli.CommandBuilder[childConfig]) {})
			})
		},
		Run: func(_ context.Context, cfg *childConfig) error {
			child = *cfg
			childCalls++
			return nil
		},
	}
	definition := cli.Definition[rootConfig]{
		Name:       "tool",
		Middleware: []cli.Middleware[rootConfig]{capture},
		Declare: func(cb *cli.CommandBuilder[rootConfig]) {
			cb.Flags.Bool(&cb.Config.Verbose).Placement(cli.FlagPlacementSubtree).Short('v').FixedValue(true)
			cb.Subcommands.Command(status)
		},
	}
	app := clitest.Compile(t, definition)

	local := cli.RunRequest{Args: []string{"status", "qv"}}
	if err := app.Run(t.Context(), local); err != nil {
		t.Fatalf("local profile Run: %v", err)
	}
	wantLocal := childConfig{Profile: "local", Verbose: true, Quiet: true}
	if root.Verbose || child != wantLocal || rootCalls != 1 || childCalls != 1 {
		t.Fatalf("local profile root=%+v child=%+v calls=%d/%d, want root false child=%+v and one call each", root, child, rootCalls, childCalls, wantLocal)
	}
	inherited := cli.RunRequest{
		Args: []string{"status", "qv"},
		Env:  cli.Env{{Name: "TOOL_PROFILE", Value: "inherited"}},
	}
	if err := app.Run(t.Context(), inherited); err != nil {
		t.Fatalf("inherited profile Run: %v", err)
	}
	wantInherited := childConfig{Profile: "inherited", Quiet: true}
	if !root.Verbose || child != wantInherited || rootCalls != 2 || childCalls != 2 {
		t.Fatalf("inherited profile root=%+v child=%+v calls=%d/%d, want root true child=%+v and two calls each", root, child, rootCalls, childCalls, wantInherited)
	}
}

func TestShortShadowRejectsCompetingLocalOwnersAndSubtreeMarks(t *testing.T) {
	t.Parallel()

	type rootConfig struct{ Verbose bool }
	type childConfig struct{ First, Second bool }
	cases := []struct {
		name      string
		placement cli.FlagPlacement
		duplicate bool
	}{
		{name: "competing local owner", placement: cli.FlagPlacementCommand, duplicate: true},
		{name: "subtree mark", placement: cli.FlagPlacementSubtree},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			status := cli.Command[childConfig]{
				Name: "status",
				Declare: func(cb *cli.CommandBuilder[childConfig]) {
					cb.Flags.Bool(&cb.Config.First).Placement(tc.placement).Short('v').FixedValue(true).ShadowInherited()
					if tc.duplicate {
						cb.Flags.Bool(&cb.Config.Second).Short('v').FixedValue(true)
					}
				},
			}
			definition := cli.Definition[rootConfig]{
				Name: "tool",
				Declare: func(cb *cli.CommandBuilder[rootConfig]) {
					cb.Flags.Bool(&cb.Config.Verbose).Placement(cli.FlagPlacementSubtree).Short('v').FixedValue(true)
					cb.Subcommands.Command(status)
				},
			}
			clitest.CompileFails(t, definition).Require(t,
				clitest.Diagnostic(cli.DiagnosticInvalidDeclaration).Present(),
			)
		})
	}
}

func TestShortShadowPreservesDashlessCollisionProof(t *testing.T) {
	t.Parallel()
	type rootConfig struct{ Verbose bool }
	type childConfig struct{ Verbose, Quiet bool }
	for _, conflict := range []bool{false, true} {
		name := "distinct command"
		if conflict {
			name = "competing command"
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			status := cli.Command[childConfig]{
				Name: "status",
				Declare: func(cb *cli.CommandBuilder[childConfig]) {
					cb.Dialect.DashlessFlags(cli.DashlessFlagModeInitialCluster)
					cb.Flags.Bool(&cb.Config.Quiet).Short('q').FixedValue(true)
					cb.Flags.Bool(&cb.Config.Verbose).Placement(cli.FlagPlacementCommand).Short('v').FixedValue(true).ShadowInherited()
					childName := "detail"
					if conflict {
						childName = "qv"
					}
					cb.Subcommands.Command(cli.Command[struct{}]{Name: childName, Run: func(context.Context, *struct{}) error { return nil }})
				},
				Run: func(context.Context, *childConfig) error { return nil },
			}
			definition := cli.Definition[rootConfig]{
				Name: "tool",
				Declare: func(cb *cli.CommandBuilder[rootConfig]) {
					cb.Flags.Bool(&cb.Config.Verbose).Placement(cli.FlagPlacementSubtree).Short('v').FixedValue(true)
					cb.Subcommands.Command(status)
				},
			}
			if conflict {
				clitest.CompileFails(t, definition).Require(t, clitest.Diagnostic(cli.DiagnosticInvalidDeclaration).Present())
				return
			}
			app := clitest.Compile(t, definition)
			if err := app.Run(t.Context(), cli.RunRequest{Args: []string{"status", "qv"}}); err != nil {
				t.Fatal(err)
			}
		})
	}
}

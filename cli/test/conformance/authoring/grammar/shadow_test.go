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

func TestShadowInheritedRejectsUnmarkedCollisionAndSubtreeAndShort(t *testing.T) {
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

	t.Run("short spelling mark rejected", func(t *testing.T) {
		t.Parallel()
		child := cli.Command[childConfig]{
			Name: "ps",
			Declare: func(cb *cli.CommandBuilder[childConfig]) {
				cb.Flags.Bool(&cb.Config.Namespace).Placement(cli.FlagPlacementCommand).Short('n').ShadowInherited()
			},
		}
		definition := cli.Definition[rootConfig]{
			Name: "tool",
			Declare: func(root *cli.CommandBuilder[rootConfig]) {
				root.Subcommands.Command(child)
			},
		}
		if _, err := cli.Compile(definition); err == nil {
			t.Fatal("expected ShadowInherited on short flag to be rejected")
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

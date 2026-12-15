package conformance

import (
	"context"
	"fmt"
	"slices"
	"sync/atomic"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
)

// Disjoint peer subtrees have independent short-member declarations. A later
// nested provider round sees earlier accepted ancestors as fixed authority.
func TestProviderClusterTopology(t *testing.T) {
	t.Parallel()
	type config struct{ A, B, C bool }
	for _, invalid := range []bool{false, true} {
		for _, reverse := range []bool{false, true} {
			for _, nested := range []bool{false, true} {
				t.Run(fmt.Sprintf("invalid=%t/reverse=%t/nested=%t", invalid, reverse, nested), func(t *testing.T) {
					t.Parallel()
					var callsA, callsB, callsC, handlers atomic.Int32
					var rootFlag, childFlag, leafFlag bool
					badName := "xyz"
					if invalid {
						if nested {
							badName = "abc"
						} else {
							badName = "ab"
						}
					}
					makeChild := func(name, competitor string) cli.Command[config] {
						return cli.Command[config]{Name: name, Declare: func(b *cli.CommandBuilder[config]) {
							b.Flags.Bool(&b.Config.B).Placement(cli.FlagPlacementSubtree).Short('b').FixedValue(true)
							if name == "alpha" && nested {
								b.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
									callsC.Add(1)
									batch.Command(cli.Command[config]{Name: "leaf", Declare: func(c *cli.CommandBuilder[config]) {
										c.Flags.Bool(&c.Config.C).Short('c').FixedValue(true)
										c.Subcommands.Command(cli.Command[config]{Name: competitor})
									}, Run: func(_ context.Context, c *config) error { handlers.Add(1); leafFlag = c.C; return nil }})
									return nil
								})
							} else {
								b.Subcommands.Command(cli.Command[config]{Name: competitor})
							}
						}, Middleware: []cli.Middleware[config]{func(ctx context.Context, c *config, next cli.MiddlewareNext) error { childFlag = c.B; return next(ctx) }}, Run: func(_ context.Context, c *config) error { handlers.Add(1); childFlag = c.B; return nil }}
					}
					a := func(_ context.Context, batch *cli.CommandBatch[config]) error { //nolint:unparam // CommandsFrom requires an error result; this provider intentionally succeeds.
						callsA.Add(1)
						batch.Command(makeChild("alpha", badName))
						return nil
					}
					b := func(_ context.Context, batch *cli.CommandBatch[config]) error { //nolint:unparam // CommandsFrom requires an error result; this provider intentionally succeeds.
						callsB.Add(1)
						batch.Command(makeChild("beta", "xyz"))
						return nil
					}
					definition := cli.Definition[config]{Name: "topology", Help: cli.HelpConfig{Disabled: true}, Declare: func(root *cli.CommandBuilder[config]) {
						root.Dialect.DashlessFlags(cli.DashlessFlagModeInitialCluster)
						root.Flags.Bool(&root.Config.A).Placement(cli.FlagPlacementSubtree).Short('a').FixedValue(true)
						if reverse {
							root.Subcommands.CommandsFrom(b)
							root.Subcommands.CommandsFrom(a)
						} else {
							root.Subcommands.CommandsFrom(a)
							root.Subcommands.CommandsFrom(b)
						}
					}, Middleware: []cli.Middleware[config]{func(ctx context.Context, c *config, next cli.MiddlewareNext) error { rootFlag = c.A; return next(ctx) }}}
					app, err := cli.Compile(definition)
					if err != nil {
						t.Fatalf("compile: %v", err)
					}
					args := []string{"alpha", "ab"}
					if nested {
						args = []string{"alpha", "leaf", "abc"}
					}
					if invalid && !nested {
						args = []string{"beta", "ab"}
					}
					if !invalid {
						err = app.Run(t.Context(), cli.RunRequest{Args: args})
						if err != nil || handlers.Load() != 1 || !rootFlag || !childFlag || (nested && !leafFlag) {
							t.Fatalf("valid ownership flags=%t,%t,%t handlers=%d err=%v diag=%+v", rootFlag, childFlag, leafFlag, handlers.Load(), err, cli.Diagnostics(err).Diagnostics)
						}
					} else {
						requireInvalidProviderTopology(t, app, args, nested, reverse)
						if handlers.Load() != 0 {
							t.Error("Inspect ran handler")
						}
					}
					if callsA.Load() != 1 || callsB.Load() != 1 || callsC.Load() != map[bool]int32{true: 1, false: 0}[nested] {
						t.Errorf("callback counts A=%d B=%d C=%d", callsA.Load(), callsB.Load(), callsC.Load())
					}
				})
			}
		}
	}
}

func requireInvalidProviderTopology(t *testing.T, app cli.Application, args []string, nested, reverse bool) {
	t.Helper()
	in, e := app.Inspect(t.Context(), cli.InspectionRequest{Args: args})
	if e == nil {
		t.Error("invalid subtree was accepted")
	}
	var providers, descendants []cli.CommandProviderInspection
	for _, p := range in.CommandProviders {
		cmd, ok := in.Commands[p.Parent]
		if !ok {
			t.Fatalf("missing provider parent: %+v", p)
		}
		if cmd.Parent != 0 {
			if cmd.Name != "alpha" {
				t.Fatalf("unexpected nested owner %s", cmd.Name)
			}
			descendants = append(descendants, p)
			continue
		}
		providers = append(providers, p)
	}
	slices.SortFunc(providers, func(x, y cli.CommandProviderInspection) int { return x.DeclarationIndex - y.DeclarationIndex })
	if len(providers) != 2 {
		t.Fatalf("root provider count=%d", len(providers))
	}
	providers = append(providers, descendants...)
	want := 2
	if nested {
		want = 3
	}
	if len(providers) != want {
		t.Fatalf("provider count=%d want=%d entries=%+v", len(providers), want, providers)
	}
	bad := 0
	if reverse {
		bad = 1
	}
	if nested {
		bad = 2
	}
	for i, p := range providers {
		switch {
		case i == bad:
			if p.Outcome != cli.CommandProviderOutcomeInvalid || len(p.CommandEntries) != 0 {
				t.Errorf("bad provider=%+v", p)
			}
		case p.Outcome != cli.CommandProviderOutcomeAccepted || len(p.CommandEntries) == 0:
			t.Errorf("survivor=%+v", p)
		}
	}
}

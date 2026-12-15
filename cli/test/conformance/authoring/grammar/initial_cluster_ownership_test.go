package conformance

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

// The initial dashless window competes with every complete-token owner at
// runtime. Authoring must reject the same overlap statically.
func TestInitialClusterRejectsIntrinsicActionLiteralOwnership(t *testing.T) {
	t.Parallel()
	type config struct{ A, B bool }

	definition := func(dashless bool, literal string) cli.Definition[config] {
		return cli.Definition[config]{
			Name: "tool",
			Help: cli.HelpConfig{ReplaceEntries: func(entries *cli.HelpActionEntries) {
				entries.Literal(literal)
			}},
			Declare: func(b *cli.CommandBuilder[config]) {
				if dashless {
					b.Dialect.DashlessFlags(cli.DashlessFlagModeInitialCluster)
				}
				b.Dialect.FlagNormalization(cli.NameNormalizationASCIICaseFold)
				b.Flags.Bool(&b.Config.A).Short('a').FixedValue(true)
				b.Flags.Bool(&b.Config.B).Short('b').FixedValue(true)
			},
			Run: func(context.Context, *config) error { return nil },
		}
	}

	if _, err := cli.Compile(definition(true, "ab")); err == nil {
		t.Fatal("dashless cluster and intrinsic action literal share the token ab")
	}
	if _, err := cli.Compile(cli.Definition[config]{
		Name:    "tool",
		Release: cli.Release.SemVer("1.2.3"),
		Version: cli.VersionConfig{ReplaceEntries: func(entries *cli.VersionActionEntries) {
			entries.Literal("ab")
		}},
		Declare: func(b *cli.CommandBuilder[config]) {
			b.Dialect.DashlessFlags(cli.DashlessFlagModeInitialCluster)
			b.Flags.Bool(&b.Config.A).Short('a').FixedValue(true)
			b.Flags.Bool(&b.Config.B).Short('b').FixedValue(true)
		},
		Run: func(context.Context, *config) error { return nil },
	}); err == nil {
		t.Fatal("dashless cluster and intrinsic Version literal share the token ab")
	}
	if _, err := cli.Compile(definition(true, "AB")); err == nil {
		t.Fatal("case-folded intrinsic action literal shares the dashless cluster language")
	}
	if _, err := cli.Compile(definition(false, "ab")); err != nil {
		t.Fatalf("dashless-disabled action literal rejected: %v", err)
	}

	var got config
	appDefinition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{ReplaceEntries: func(entries *cli.HelpActionEntries) {
			entries.Literal("xy")
		}},
		Declare: func(b *cli.CommandBuilder[config]) {
			b.Dialect.DashlessFlags(cli.DashlessFlagModeInitialCluster)
			b.Flags.Bool(&b.Config.A).Short('a').FixedValue(true)
			b.Flags.Bool(&b.Config.B).Short('b').FixedValue(true)
		},
		Run: func(_ context.Context, c *config) error { got = *c; return nil },
	}
	app := clitest.Compile(t, appDefinition)
	if err := app.Run(t.Context(), cli.RunRequest{Args: []string{"ab"}}); err != nil {
		t.Fatalf("disjoint action literal rejected at run: %v", err)
	}
	if !got.A || !got.B {
		t.Fatalf("disjoint control did not settle cluster values: %+v", got)
	}
}

// A profile can change the resolved placement of a defaulted intrinsic action
// literal. That profile participates in the child cluster's ownership proof.
func TestInitialClusterRejectsProfileLocalActionPlacementOwnership(t *testing.T) {
	t.Parallel()
	type config struct {
		Profile string
		A, B    bool
	}

	definition := func(literal string) cli.Definition[config] {
		return cli.Definition[config]{
			Name: "tool",
			Help: cli.HelpConfig{ReplaceEntries: func(entries *cli.HelpActionEntries) {
				entries.Literal(literal)
			}},
			Declare: func(root *cli.CommandBuilder[config]) {
				domain := cli.Value.Domain(cli.Value.Assign[string](), func(values *cli.ValueDomainBuilder[string]) {
					values.Value("on", "on")
					values.Value("off", "off")
				})
				profile := root.Values.Value(&root.Config.Profile, domain)
				root.Values.Default(profile, "on")
				root.Flags.ValueFor(profile).Occurrences(cli.Count.Optional()).Long("profile")
				root.Profiles.Switch(profile, func(cases *cli.GrammarProfileCases[config, string]) {
					cases.Case("on", func(active *cli.CommandBuilder[config]) {
						active.Dialect.DefaultFlagPlacement(cli.FlagPlacementSubtree)
					})
					cases.Case("off", func(*cli.CommandBuilder[config]) {})
				})
				root.Subcommands.Command(cli.Command[config]{
					Name: "child",
					Declare: func(child *cli.CommandBuilder[config]) {
						child.Dialect.DashlessFlags(cli.DashlessFlagModeInitialCluster)
						child.Flags.Bool(&child.Config.A).Short('a').FixedValue(true)
						child.Flags.Bool(&child.Config.B).Short('b').FixedValue(true)
					},
					Run: func(context.Context, *config) error { return nil },
				})
			},
		}
	}

	if _, err := cli.Compile(definition("ab")); err == nil {
		t.Fatal("profile-local action placement and child dashless cluster share the token ab")
	}

	var got config
	appDefinition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{ReplaceEntries: func(entries *cli.HelpActionEntries) {
			entries.Literal("other")
		}},
		Declare: func(root *cli.CommandBuilder[config]) {
			domain := cli.Value.Domain(cli.Value.Assign[string](), func(values *cli.ValueDomainBuilder[string]) {
				values.Value("on", "on")
				values.Value("off", "off")
			})
			profile := root.Values.Value(&root.Config.Profile, domain)
			root.Values.Default(profile, "on")
			root.Flags.ValueFor(profile).Occurrences(cli.Count.Optional()).Long("profile")
			root.Profiles.Switch(profile, func(cases *cli.GrammarProfileCases[config, string]) {
				cases.Case("on", func(active *cli.CommandBuilder[config]) {
					active.Dialect.DefaultFlagPlacement(cli.FlagPlacementSubtree)
				})
				cases.Case("off", func(*cli.CommandBuilder[config]) {})
			})
			root.Subcommands.Command(cli.Command[config]{
				Name: "child",
				Declare: func(child *cli.CommandBuilder[config]) {
					child.Dialect.DashlessFlags(cli.DashlessFlagModeInitialCluster)
					child.Flags.Bool(&child.Config.A).Short('a').FixedValue(true)
					child.Flags.Bool(&child.Config.B).Short('b').FixedValue(true)
				},
				Run: func(_ context.Context, c *config) error { got = *c; return nil },
			})
		},
	}
	app := clitest.Compile(t, appDefinition)
	if err := app.Run(t.Context(), cli.RunRequest{Args: []string{"--profile", "on", "child", "ab"}}); err != nil {
		t.Fatalf("disjoint profile-local action placement rejected at run: %v", err)
	}
	if !got.A || !got.B {
		t.Fatalf("disjoint profile-local action placement did not settle child cluster: %+v", got)
	}
}

// A profile-local ancestor literal competitor is coactive with a common child
// cluster and belongs to the same static ownership proof.
func TestInitialClusterRejectsAncestorProfileLiteralOwnership(t *testing.T) {
	t.Parallel()
	type config struct {
		Profile string
		A, B    bool
		On      bool
	}

	definition := func(literal string) cli.Definition[config] {
		return cli.Definition[config]{
			Name: "tool",
			Declare: func(root *cli.CommandBuilder[config]) {
				domain := cli.Value.Domain(cli.Value.Assign[string](), func(values *cli.ValueDomainBuilder[string]) {
					values.Value("on", "on")
					values.Value("off", "off")
				})
				profile := root.Values.Value(&root.Config.Profile, domain)
				root.Values.Default(profile, "on")
				root.Flags.ValueFor(profile).Occurrences(cli.Count.Optional()).Long("profile")
				root.Profiles.Switch(profile, func(cases *cli.GrammarProfileCases[config, string]) {
					cases.Case("on", func(active *cli.CommandBuilder[config]) {
						active.Flags.Bool(&active.Config.On).Placement(cli.FlagPlacementSubtree).Literal(literal).FixedValue(true)
					})
					cases.Case("off", func(*cli.CommandBuilder[config]) {})
				})
				root.Subcommands.Command(cli.Command[config]{
					Name: "child",
					Declare: func(child *cli.CommandBuilder[config]) {
						child.Dialect.DashlessFlags(cli.DashlessFlagModeInitialCluster)
						child.Flags.Bool(&child.Config.A).Short('a').FixedValue(true)
						child.Flags.Bool(&child.Config.B).Short('b').FixedValue(true)
					},
					Run: func(context.Context, *config) error { return nil },
				})
			},
		}
	}

	if _, err := cli.Compile(definition("ab")); err == nil {
		t.Fatal("profile-local ancestor literal and child dashless cluster share the token ab")
	}

	var got config
	appDefinition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			domain := cli.Value.Domain(cli.Value.Assign[string](), func(values *cli.ValueDomainBuilder[string]) {
				values.Value("on", "on")
				values.Value("off", "off")
			})
			profile := root.Values.Value(&root.Config.Profile, domain)
			root.Values.Default(profile, "on")
			root.Flags.ValueFor(profile).Occurrences(cli.Count.Optional()).Long("profile")
			root.Profiles.Switch(profile, func(cases *cli.GrammarProfileCases[config, string]) {
				cases.Case("on", func(active *cli.CommandBuilder[config]) {
					active.Flags.Bool(&active.Config.On).Placement(cli.FlagPlacementSubtree).Literal("other").FixedValue(true)
				})
				cases.Case("off", func(*cli.CommandBuilder[config]) {})
			})
			root.Subcommands.Command(cli.Command[config]{
				Name: "child",
				Declare: func(child *cli.CommandBuilder[config]) {
					child.Dialect.DashlessFlags(cli.DashlessFlagModeInitialCluster)
					child.Flags.Bool(&child.Config.A).Short('a').FixedValue(true)
					child.Flags.Bool(&child.Config.B).Short('b').FixedValue(true)
				},
				Run: func(_ context.Context, c *config) error { got = *c; return nil },
			})
		},
	}
	app := clitest.Compile(t, appDefinition)
	if err := app.Run(t.Context(), cli.RunRequest{Args: []string{"--profile", "on", "child", "ab"}}); err != nil {
		t.Fatalf("disjoint ancestor literal rejected at run: %v", err)
	}
	if !got.A || !got.B {
		t.Fatalf("disjoint ancestor control did not settle child cluster: %+v", got)
	}
}

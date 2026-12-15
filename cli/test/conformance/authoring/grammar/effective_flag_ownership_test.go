package conformance

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
)

func TestEffectiveInheritedFlagOwnership(t *testing.T) {
	t.Parallel()
	type config struct{ Root, Local bool }
	definition := func(rootShort, localShort rune, fold, disjoint bool) cli.Definition[config] {
		return cli.Definition[config]{
			Name:    "tool",
			Release: cli.Release.SemVer("2.0.0"),
			Declare: func(root *cli.CommandBuilder[config]) {
				if fold {
					root.Dialect.FlagNormalization(cli.NameNormalizationASCIICaseFold)
				} else {
					root.Dialect.FlagNormalization(cli.NameNormalizationExact)
				}
				flag := root.Flags.Bool(&root.Config.Root).Placement(cli.FlagPlacementSubtree)
				if disjoint {
					flag = flag.Release(cli.ReleaseLifecycle{RemovedIn: "2.0.0"})
				}
				flag.Short(rootShort).FixedValue(true)
				root.Subcommands.Command(cli.Command[config]{
					Name: "child",
					Declare: func(child *cli.CommandBuilder[config]) {
						if fold {
							child.Dialect.FlagNormalization(cli.NameNormalizationASCIICaseFold)
						} else {
							child.Dialect.FlagNormalization(cli.NameNormalizationExact)
						}
						local := child.Flags.Bool(&child.Config.Local)
						if disjoint {
							local = local.Release(cli.ReleaseLifecycle{IntroducedIn: "2.0.0"})
						}
						local.Short(localShort).FixedValue(true)
					},
					Run: func(context.Context, *config) error { return nil },
				})
			},
			Run: func(context.Context, *config) error { return nil },
		}
	}
	if _, err := cli.Compile(definition('a', 'a', false, false)); err == nil {
		t.Fatal("coactive inherited/local short ownership accepted")
	}
	if _, err := cli.Compile(definition('A', 'a', true, false)); err == nil {
		t.Fatal("folded inherited/local short ownership accepted")
	}
	if _, err := cli.Compile(definition('a', 'a', false, true)); err != nil {
		t.Fatalf("lifecycle-disjoint inherited/local ownership rejected: %v", err)
	}
}

func TestInheritedSubtreeFlagWithChildProfilesDoesNotDuplicate(t *testing.T) {
	t.Parallel()
	type config struct {
		Profile string
		Root    bool
		On      bool
		Off     bool
	}
	definition := cli.Definition[config]{
		Name:    "tool",
		Release: cli.Release.SemVer("2.0.0"),
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Flags.Bool(&root.Config.Root).Placement(cli.FlagPlacementSubtree).Short('r').FixedValue(true)
			root.Subcommands.Command(cli.Command[config]{
				Name: "child",
				Declare: func(child *cli.CommandBuilder[config]) {
					domain := cli.Value.Domain(cli.Value.Assign[string](), func(values *cli.ValueDomainBuilder[string]) {
						values.Value("on", "on")
						values.Value("off", "off")
					})
					profile := child.Values.Value(&child.Config.Profile, domain)
					child.Values.Default(profile, "on")
					child.Flags.ValueFor(profile).Occurrences(cli.Count.Optional()).Long("profile")
					child.Profiles.Switch(profile, func(cases *cli.GrammarProfileCases[config, string]) {
						cases.Case("on", func(active *cli.CommandBuilder[config]) {
							active.Flags.Bool(&active.Config.On).Long("on-flag")
						})
						cases.Case("off", func(active *cli.CommandBuilder[config]) {
							active.Flags.Bool(&active.Config.Off).Long("off-flag")
						})
					})
				},
				Run: func(context.Context, *config) error { return nil },
			})
		},
		Run: func(context.Context, *config) error { return nil },
	}
	_, err := cli.Compile(definition)
	if err != nil {
		t.Fatalf("inherited subtree flag with child profiles rejected: %v", err)
	}
}

func TestProfileLocalInheritedSubtreeFlagIsCheckedInChild(t *testing.T) {
	t.Parallel()
	type config struct {
		Profile string
		Root    bool
		Local   bool
	}
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) { //nolint:dupl // Independent fixture shares profile declaration shape; assertions are distinct.
			domain := cli.Value.Domain(cli.Value.Assign[string](), func(values *cli.ValueDomainBuilder[string]) {
				values.Value("on", "on")
				values.Value("off", "off")
			})
			profile := root.Values.Value(&root.Config.Profile, domain)
			root.Values.Default(profile, "on")
			root.Flags.ValueFor(profile).Occurrences(cli.Count.Optional()).Long("profile")
			root.Profiles.Switch(profile, func(cases *cli.GrammarProfileCases[config, string]) {
				cases.Case("on", func(active *cli.CommandBuilder[config]) {
					active.Flags.Bool(&active.Config.Root).Placement(cli.FlagPlacementSubtree).Short('a').FixedValue(true)
				})
				cases.Case("off", func(*cli.CommandBuilder[config]) {})
			})
			root.Subcommands.Command(cli.Command[config]{
				Name: "child",
				Declare: func(child *cli.CommandBuilder[config]) {
					child.Flags.Bool(&child.Config.Local).Short('a').FixedValue(true)
				},
				Run: func(context.Context, *config) error { return nil },
			})
		},
		Run: func(context.Context, *config) error { return nil },
	}
	_, err := cli.Compile(definition)
	if err == nil {
		t.Fatal("profile-local inherited subtree flag conflict accepted")
	}
}

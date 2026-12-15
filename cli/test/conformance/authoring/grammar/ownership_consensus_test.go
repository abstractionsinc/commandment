package conformance

import (
	"context"
	"slices"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestInheritedSubtreeFlagsHonorExclusiveAncestorProfiles(t *testing.T) { //nolint:tparallel // Subtests share mutable capture/counter state; parallel execution would race.
	t.Parallel()
	type config struct {
		Profile string
		On      bool
		Off     bool
	}
	definition := func(declare func(*cli.CommandBuilder[config], cli.Destination[config, string]), run func(*config)) cli.Definition[config] {
		return cli.Definition[config]{
			Name:    "tool",
			Release: cli.Release.SemVer("2.0.0"),
			Declare: func(root *cli.CommandBuilder[config]) {
				domain := cli.Value.Domain(cli.Value.Assign[string](), func(values *cli.ValueDomainBuilder[string]) {
					values.Value("on", "on")
					values.Value("off", "off")
				})
				profile := root.Values.Value(&root.Config.Profile, domain)
				root.Values.Default(profile, "on")
				root.Flags.ValueFor(profile).Occurrences(cli.Count.Optional()).Long("profile")
				declare(root, profile)
				root.Subcommands.Command(cli.Command[config]{
					Name: "child",
					Run: func(_ context.Context, value *config) error {
						if run != nil {
							run(value)
						}
						return nil
					},
				})
			},
		}
	}
	declareExclusive := func(root *cli.CommandBuilder[config], profile cli.Destination[config, string]) {
		root.Profiles.Switch(profile, func(cases *cli.GrammarProfileCases[config, string]) {
			cases.Case("on", func(active *cli.CommandBuilder[config]) {
				active.Flags.Bool(&active.Config.On).Placement(cli.FlagPlacementSubtree).Short('a').FixedValue(true)
			})
			cases.Case("off", func(active *cli.CommandBuilder[config]) {
				active.Flags.Bool(&active.Config.Off).Placement(cli.FlagPlacementSubtree).Short('a').FixedValue(true)
			})
		})
	}
	valueSets := make([][]cli.ValueID, 0, 2)
	for _, test := range []struct { //nolint:paralleltest // Subtests share mutable capture/counter state; parallel execution would race.
		name string
		args []string
	}{
		{name: "default on branch", args: []string{"child", "-a"}},
		{name: "explicit off branch", args: []string{"--profile", "off", "-a", "child"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			calls := 0
			app := clitest.Compile(t, definition(declareExclusive, func(*config) { calls++ }))
			if err := app.Run(t.Context(), cli.RunRequest{Args: test.args}); err != nil {
				t.Fatalf("Run(%v) error = %v", test.args, err)
			}
			if calls != 1 {
				t.Fatalf("Run(%v) calls=%d", test.args, calls)
			}
			inspection, err := app.Inspect(t.Context(), cli.InspectionRequest{Args: test.args})
			if err != nil {
				t.Fatalf("Inspect(%v) error = %v", test.args, err)
			}
			booleans := 0
			var trueValues []cli.ValueID
			for id, value := range inspection.Values {
				if value.Representation != nil && value.Representation.Text == "true" {
					booleans++
					trueValues = append(trueValues, id)
				}
			}
			if booleans != 1 {
				t.Fatalf("Inspect(%v) true destination count=%d, want one", test.args, booleans)
			}
			slices.Sort(trueValues)
			valueSets = append(valueSets, trueValues)
		})
	}
	if len(valueSets) != 2 || slices.Equal(valueSets[0], valueSets[1]) {
		t.Fatalf("exclusive branches selected the same destination: %v", valueSets)
	}

	// A common child declaration is coactive with either ancestor branch and
	// must still reject when it shares the spelling.
	commonChild := definition(func(root *cli.CommandBuilder[config], profile cli.Destination[config, string]) {
		root.Profiles.Switch(profile, func(cases *cli.GrammarProfileCases[config, string]) {
			cases.Case("on", func(active *cli.CommandBuilder[config]) {
				active.Flags.Bool(&active.Config.On).Placement(cli.FlagPlacementSubtree).Short('a').FixedValue(true)
			})
			cases.Case("off", func(*cli.CommandBuilder[config]) {})
		})
	}, nil)
	commonChild.Declare = func(root *cli.CommandBuilder[config]) { //nolint:dupl // Independent fixture shares profile declaration shape; assertions are distinct.
		domain := cli.Value.Domain(cli.Value.Assign[string](), func(values *cli.ValueDomainBuilder[string]) {
			values.Value("on", "on")
			values.Value("off", "off")
		})
		profile := root.Values.Value(&root.Config.Profile, domain)
		root.Values.Default(profile, "on")
		root.Flags.ValueFor(profile).Occurrences(cli.Count.Optional()).Long("profile")
		root.Profiles.Switch(profile, func(cases *cli.GrammarProfileCases[config, string]) {
			cases.Case("on", func(active *cli.CommandBuilder[config]) {
				active.Flags.Bool(&active.Config.On).Placement(cli.FlagPlacementSubtree).Short('a').FixedValue(true)
			})
			cases.Case("off", func(*cli.CommandBuilder[config]) {})
		})
		root.Subcommands.Command(cli.Command[config]{
			Name: "child",
			Declare: func(child *cli.CommandBuilder[config]) {
				child.Flags.Bool(&child.Config.Off).Short('a').FixedValue(true)
			},
			Run: func(context.Context, *config) error { return nil },
		})
	}
	if _, err := cli.Compile(commonChild); err == nil {
		t.Fatal("coactive inherited and local subtree ownership accepted")
	}
}

func TestIndependentlySelectedAncestorDescendantProfilesAreJointlyReachable(t *testing.T) {
	t.Parallel()
	type config struct {
		ParentProfile string
		ChildProfile  string
		Parent        bool
		Child         bool
	}
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			parentDomain := cli.Value.Domain(cli.Value.Assign[string](), func(values *cli.ValueDomainBuilder[string]) {
				values.Value("on", "on")
			})
			parentSelector := root.Values.Value(&root.Config.ParentProfile, parentDomain)
			root.Values.Default(parentSelector, "on")
			root.Flags.ValueFor(parentSelector).Occurrences(cli.Count.Optional()).Long("parent-profile")
			root.Profiles.Switch(parentSelector, func(cases *cli.GrammarProfileCases[config, string]) {
				cases.Case("on", func(active *cli.CommandBuilder[config]) {
					active.Flags.Bool(&active.Config.Parent).Placement(cli.FlagPlacementSubtree).Short('a').FixedValue(true)
				})
			})
			root.Subcommands.Command(cli.Command[config]{
				Name: "child",
				Declare: func(child *cli.CommandBuilder[config]) {
					childDomain := cli.Value.Domain(cli.Value.Assign[string](), func(values *cli.ValueDomainBuilder[string]) {
						values.Value("x", "x")
					})
					childSelector := child.Values.Value(&child.Config.ChildProfile, childDomain)
					child.Values.Default(childSelector, "x")
					child.Flags.ValueFor(childSelector).Occurrences(cli.Count.Optional()).Long("child-profile")
					child.Profiles.Switch(childSelector, func(cases *cli.GrammarProfileCases[config, string]) {
						cases.Case("x", func(active *cli.CommandBuilder[config]) {
							active.Flags.Bool(&active.Config.Child).Short('a').FixedValue(true)
						})
					})
				},
				Run: func(context.Context, *config) error { return nil },
			})
		},
		Run: func(context.Context, *config) error { return nil },
	}
	_, err := cli.Compile(definition)
	if err == nil {
		t.Fatal("jointly reachable independent ancestor/descendant profiles accepted")
	}
}

func TestMixedNormalizationOrdinaryTokenIntersection(t *testing.T) {
	t.Parallel()
	type config struct{ Flag bool }
	for _, test := range []struct {
		name        string
		commandMode cli.NameNormalization
		flagMode    cli.NameNormalization
		command     string
		literal     string
		reject      bool
	}{
		{name: "both exact disjoint case", commandMode: cli.NameNormalizationExact, flagMode: cli.NameNormalizationExact, command: "deploy", literal: "DEPLOY", reject: false},
		{name: "folded command exact literal", commandMode: cli.NameNormalizationASCIICaseFold, flagMode: cli.NameNormalizationExact, command: "deploy", literal: "DEPLOY", reject: true},
		{name: "exact command folded literal", commandMode: cli.NameNormalizationExact, flagMode: cli.NameNormalizationASCIICaseFold, command: "deploy", literal: "DEPLOY", reject: true},
		{name: "both folded", commandMode: cli.NameNormalizationASCIICaseFold, flagMode: cli.NameNormalizationASCIICaseFold, command: "deploy", literal: "DEPLOY", reject: true},
		{name: "exact disjoint names", commandMode: cli.NameNormalizationExact, flagMode: cli.NameNormalizationExact, command: "serve", literal: "status", reject: false},
		{name: "ascii fold preserves non-ascii", commandMode: cli.NameNormalizationASCIICaseFold, flagMode: cli.NameNormalizationASCIICaseFold, command: "i", literal: "İ", reject: false},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			definition := cli.Definition[config]{
				Name: "tool",
				Declare: func(b *cli.CommandBuilder[config]) {
					b.Dialect.CommandNormalization(test.commandMode)
					b.Dialect.FlagNormalization(test.flagMode)
					b.Flags.Bool(&b.Config.Flag).Literal(test.literal).FixedValue(true)
					b.Subcommands.Command(cli.Command[config]{Name: test.command, Run: func(context.Context, *config) error { return nil }})
				},
				Run: func(context.Context, *config) error { return nil },
			}
			_, err := cli.Compile(definition)
			if test.reject && err == nil {
				t.Fatal("mixed normalization token intersection accepted")
			}
			if !test.reject && err != nil {
				t.Fatalf("disjoint mixed normalization grammar rejected: %v", err)
			}
		})
	}
}

func TestUniquePrefixExactPrecedenceKeepsLongerCommandLegal(t *testing.T) {
	t.Parallel()
	definition := cli.Definition[struct{}]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			root.Dialect.CommandMatching(cli.NameMatchingUniquePrefix)
			root.Dialect.CommandNormalization(cli.NameNormalizationASCIICaseFold)
			root.Subcommands.Command(cli.Command[struct{}]{Name: "serve"})
			root.Subcommands.Command(cli.Command[struct{}]{Name: "server"})
		},
	}
	app := clitest.Compile(t, definition)
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{Args: []string{"SERVE"}}).Require(t,
		clitest.Command("serve").Selected(),
	)
}

func TestInitialClusterJointLifecycleConstraint(t *testing.T) {
	t.Parallel()
	type config struct{ A, B, C bool }
	for _, test := range []struct {
		name       string
		a, b, c    cli.ReleaseLifecycle
		command    string
		wantReject bool
	}{
		{
			name:       "joint interval empty",
			a:          cli.ReleaseLifecycle{IntroducedIn: "1.0.0", RemovedIn: "3.0.0"},
			b:          cli.ReleaseLifecycle{IntroducedIn: "3.0.0", RemovedIn: "5.0.0"},
			c:          cli.ReleaseLifecycle{IntroducedIn: "1.0.0", RemovedIn: "5.0.0"},
			command:    "abc",
			wantReject: false,
		},
		{
			name:       "joint interval nonempty",
			a:          cli.ReleaseLifecycle{IntroducedIn: "1.0.0", RemovedIn: "3.0.0"},
			b:          cli.ReleaseLifecycle{IntroducedIn: "2.0.0", RemovedIn: "5.0.0"},
			c:          cli.ReleaseLifecycle{IntroducedIn: "1.0.0", RemovedIn: "5.0.0"},
			command:    "abc",
			wantReject: true,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			definition := cli.Definition[config]{
				Name:    "tool",
				Release: cli.Release.SemVer("4.0.0"),
				Declare: func(b *cli.CommandBuilder[config]) {
					b.Dialect.DashlessFlags(cli.DashlessFlagModeInitialCluster)
					b.Flags.Bool(&b.Config.A).Short('a').FixedValue(true).Release(test.a)
					b.Flags.Bool(&b.Config.B).Short('b').FixedValue(true).Release(test.b)
					b.Flags.Bool(&b.Config.C).Short('c').FixedValue(true).Release(test.c)
					b.Subcommands.Command(cli.Command[config]{Name: test.command, Run: func(context.Context, *config) error { return nil }})
				},
				Run: func(context.Context, *config) error { return nil },
			}
			_, err := cli.Compile(definition)
			if (err != nil) != test.wantReject {
				t.Fatalf("Compile() err=%v wantReject=%t", err, test.wantReject)
			}
		})
	}
}

func TestInitialClusterAmbiguousCommandPrefixHasNoConflict(t *testing.T) {
	t.Parallel()
	type config struct{ D, E, P bool }
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(b *cli.CommandBuilder[config]) {
			b.Dialect.DashlessFlags(cli.DashlessFlagModeInitialCluster)
			b.Dialect.CommandMatching(cli.NameMatchingUniquePrefix)
			b.Flags.Bool(&b.Config.D).Short('d').FixedValue(true)
			b.Flags.Bool(&b.Config.E).Short('e').FixedValue(true)
			b.Flags.Bool(&b.Config.P).Short('p').FixedValue(true)
			b.Subcommands.Command(cli.Command[config]{Name: "deploy"})
			b.Subcommands.Command(cli.Command[config]{Name: "deplete"})
		},
	}
	_, err := cli.Compile(definition)
	if err != nil {
		t.Fatalf("ambiguous command prefix was treated as one owner: %v", err)
	}
}

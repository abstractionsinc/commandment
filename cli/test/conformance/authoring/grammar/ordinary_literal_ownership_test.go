package conformance

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
)

func TestOrdinaryLiteralCompleteTokenOwnership(t *testing.T) {
	t.Parallel()
	type config struct {
		Flag  bool
		Value string
	}
	fixed := func(b *cli.CommandBuilder[config]) {
		b.Flags.Bool(&b.Config.Flag).Literal("deploy").FixedValue(true)
	}
	for _, test := range []struct {
		name       string
		wantReject bool
		declare    func(*cli.CommandBuilder[config])
	}{
		{
			name:       "fixed literal versus child",
			wantReject: true,
			declare: func(b *cli.CommandBuilder[config]) {
				fixed(b)
				b.Subcommands.Command(cli.Command[config]{Name: "deploy", Run: func(context.Context, *config) error { return nil }})
			},
		},
		{
			name:       "joined literal versus child prefix",
			wantReject: true,
			declare: func(b *cli.CommandBuilder[config]) {
				b.Flags.String(&b.Config.Value).Literal("deploy").ValueForms(cli.FlagValueFormJoined)
				b.Subcommands.Command(cli.Command[config]{Name: "deployX", Run: func(context.Context, *config) error { return nil }})
			},
		},
		{
			name:       "assigned-only literal versus exact child",
			wantReject: false,
			declare: func(b *cli.CommandBuilder[config]) {
				b.Flags.String(&b.Config.Value).Literal("deploy").ValueForms(cli.FlagValueFormAssigned)
				b.Subcommands.Command(cli.Command[config]{Name: "deploy", Run: func(context.Context, *config) error { return nil }})
			},
		},
		{
			name:       "fixed literal versus first positional literal",
			wantReject: true,
			declare: func(b *cli.CommandBuilder[config]) {
				fixed(b)
				b.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) { form.Literal("deploy") })
			},
		},
		{
			name:       "fixed literal versus later interspersed positional literal",
			wantReject: true,
			declare: func(b *cli.CommandBuilder[config]) {
				b.Dialect.FlagOrder(cli.FlagOrderInterspersed)
				fixed(b)
				b.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
					form.String(&form.Config.Value, "value")
					form.Literal("deploy")
				})
			},
		},
		{
			name:       "literal after form-local transfer is disjoint",
			wantReject: false,
			declare: func(b *cli.CommandBuilder[config]) {
				fixed(b)
				b.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
					form.Literal("stop").EndOfOptions()
					form.Literal("deploy")
				})
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			definition := cli.Definition[config]{Name: "tool", Declare: test.declare, Run: func(context.Context, *config) error { return nil }}
			_, err := cli.Compile(definition)
			if test.wantReject && err == nil {
				t.Fatal("Compile accepted a complete-token ownership overlap")
			}
			if !test.wantReject && err != nil {
				t.Fatalf("Compile rejected a disjoint grammar: %v", err)
			}
		})
	}
}

func TestOrdinaryLiteralTemporalDisjointness(t *testing.T) {
	t.Parallel()
	type config struct{ A, B bool }
	base := func(declare func(*cli.CommandBuilder[config])) cli.Definition[config] {
		return cli.Definition[config]{Name: "tool", Release: cli.Release.SemVer("2.0.0"), Declare: declare, Run: func(context.Context, *config) error { return nil }}
	}
	if _, err := cli.Compile(base(func(b *cli.CommandBuilder[config]) {
		b.Flags.Bool(&b.Config.A).Literal("deploy").Release(cli.ReleaseLifecycle{RemovedIn: "2.0.0"}).FixedValue(true)
		b.Subcommands.Command(cli.Command[config]{Name: "deploy", Release: cli.ReleaseLifecycle{IntroducedIn: "2.0.0"}, Run: func(context.Context, *config) error { return nil }})
	})); err != nil {
		t.Fatalf("temporally disjoint literal/child rejected: %v", err)
	}
	if _, err := cli.Compile(base(func(b *cli.CommandBuilder[config]) {
		b.Flags.Bool(&b.Config.A).Literal("deploy").Release(cli.ReleaseLifecycle{RemovedIn: "2.0.0"}).FixedValue(true)
		b.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
			form.Literal("deploy").Release(cli.ReleaseLifecycle{IntroducedIn: "2.0.0"})
		})
	})); err != nil {
		t.Fatalf("temporally disjoint literal/positional rejected: %v", err)
	}
	if _, err := cli.Compile(base(func(b *cli.CommandBuilder[config]) {
		b.Flags.Bool(&b.Config.A).Literal("deploy").Release(cli.ReleaseLifecycle{RemovedIn: "2.0.0"}).FixedValue(true)
		b.Flags.Bool(&b.Config.B).Literal("deploy").Release(cli.ReleaseLifecycle{IntroducedIn: "2.0.0"}).FixedValue(true)
	})); err != nil {
		t.Fatalf("temporally disjoint literal/literal rejected: %v", err)
	}
}

func TestOrdinaryLiteralIgnoresInactiveDescendantScope(t *testing.T) {
	t.Parallel()
	type config struct{ Flag bool }
	definition := cli.Definition[config]{
		Name:    "tool",
		Release: cli.Release.SemVer("2.0.0"),
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Flags.Bool(&root.Config.Flag).Placement(cli.FlagPlacementSubtree).Literal("deploy").FixedValue(true)
			root.Subcommands.Command(cli.Command[config]{
				Name:    "child",
				Release: cli.ReleaseLifecycle{RemovedIn: "2.0.0"},
				Declare: func(child *cli.CommandBuilder[config]) {
					child.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
						form.Literal("deploy").Release(cli.ReleaseLifecycle{IntroducedIn: "2.0.0"})
					})
				},
				Run: func(context.Context, *config) error { return nil },
			})
		},
		Run: func(context.Context, *config) error { return nil },
	}
	_, err := cli.Compile(definition)
	if err != nil {
		t.Fatalf("inactive descendant literal rejected: %v", err)
	}
}

func TestProfileLocalLiteralVersusChildIsRejected(t *testing.T) {
	t.Parallel()
	type config struct {
		Profile string
		Flag    bool
	}
	definition := cli.Definition[config]{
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
					active.Flags.Bool(&active.Config.Flag).Placement(cli.FlagPlacementSubtree).Literal("deploy").FixedValue(true)
				})
				cases.Case("off", func(*cli.CommandBuilder[config]) {})
			})
			root.Subcommands.Command(cli.Command[config]{Name: "deploy", Run: func(context.Context, *config) error { return nil }})
		},
		Run: func(context.Context, *config) error { return nil },
	}
	_, err := cli.Compile(definition)
	if err == nil {
		t.Fatal("profile-local literal versus child overlap accepted")
	}
}

func TestProfileLocalSubtreeLiteralReuseAcrossProfiles(t *testing.T) {
	t.Parallel()
	type config struct {
		Profile string
		On      bool
		Off     bool
	}
	definition := cli.Definition[config]{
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
					active.Flags.Bool(&active.Config.On).Placement(cli.FlagPlacementSubtree).Literal("deploy").FixedValue(true)
				})
				cases.Case("off", func(active *cli.CommandBuilder[config]) {
					active.Flags.Bool(&active.Config.Off).Placement(cli.FlagPlacementSubtree).Literal("deploy").FixedValue(true)
				})
			})
		},
		Run: func(context.Context, *config) error { return nil },
	}
	_, err := cli.Compile(definition)
	if err != nil {
		t.Fatalf("disjoint profile-local subtree literal reuse rejected: %v", err)
	}
}

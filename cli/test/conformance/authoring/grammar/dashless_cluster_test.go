package conformance

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestDashlessInitialClusterWindow(t *testing.T) {
	t.Parallel()
	type config struct {
		A, B, V bool
		Output  string
	}
	for _, tc := range []struct {
		name     string
		mode     cli.DashlessFlagMode
		args     []string
		want     config
		rejected bool
	}{
		{"enabled independently", cli.DashlessFlagModeInitialCluster, []string{"ab"}, config{A: true, B: true}, false},
		{"assigned", cli.DashlessFlagModeInitialCluster, []string{"ab=false"}, config{A: true}, false},
		{"joined", cli.DashlessFlagModeInitialCluster, []string{"aoJSON"}, config{A: true, Output: "JSON"}, false},
		{"assignment wins", cli.DashlessFlagModeInitialCluster, []string{"ao=JSON"}, config{A: true, Output: "JSON"}, false},
		{"bad explicit value", cli.DashlessFlagModeInitialCluster, []string{"ab=no"}, config{}, true},
		{"ordinary flag closes", cli.DashlessFlagModeInitialCluster, []string{"--verbose", "ab"}, config{}, true},
		{"end of options closes", cli.DashlessFlagModeInitialCluster, []string{"--", "ab"}, config{}, true},
		{"only one cluster", cli.DashlessFlagModeInitialCluster, []string{"a", "b"}, config{}, true},
		{"disabled", cli.DashlessFlagModeDisabled, []string{"ab"}, config{}, true},
		{"response transparent", cli.DashlessFlagModeInitialCluster, []string{"@file"}, config{A: true, B: true}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			calls, loads := 0, 0
			var got config
			definition := cli.Definition[config]{Name: "tool", Declare: func(b *cli.CommandBuilder[config]) {
				b.Dialect.ShortFlagClustering(cli.ShortFlagClusteringDisabled)
				b.Dialect.DashlessFlags(tc.mode)
				b.Dialect.ResponseFiles(true)
				b.Flags.ValueFor(b.Values.Bool(&b.Config.A)).Short('a').ValueForms(cli.FlagValueFormAssigned).ImplicitValue(true)
				b.Flags.ValueFor(b.Values.Bool(&b.Config.B)).Short('b').ValueForms(cli.FlagValueFormAssigned).ImplicitValue(true)
				b.Flags.Bool(&b.Config.V).Long("verbose").FixedValue(true)
				b.Flags.String(&b.Config.Output).Short('o').ValueForms(cli.FlagValueFormAssigned, cli.FlagValueFormJoined)
			}, Run: func(_ context.Context, c *config) error { calls++; got = *c; return nil }}
			app := clitest.Compile(t, definition)
			request := cli.RunRequest{Args: tc.args, ResponseFiles: cli.ResponseFileAccess{Load: func(_ context.Context, r cli.ResponseFileRequest) (cli.ResponseFile, error) {
				loads++
				return cli.ResponseFile{Key: r.Path, Content: []byte("ab")}, nil
			}}}
			err := app.Run(t.Context(), request)
			if tc.rejected {
				if err == nil || calls != 0 {
					t.Fatalf("err=%v calls=%d", err, calls)
				}
				return
			}
			if err != nil || calls != 1 || got != tc.want {
				t.Fatalf("got=%+v want=%+v calls=%d err=%v", got, tc.want, calls, err)
			}
			if tc.name == "response transparent" && loads != 1 {
				t.Fatalf("loads=%d", loads)
			}
		})
	}
}

func TestDashlessChildScopeAndTransfer(t *testing.T) {
	t.Parallel()
	type config struct{ A, B bool }
	for _, tc := range []struct {
		name   string
		parent bool
		args   []string
		want   bool
	}{
		{"child enables", false, []string{"child", "ab"}, true},
		{"new scope", true, []string{"ab", "child", "ab"}, true},
		{"parent transfer", true, []string{"--", "child", "ab"}, false},
		{"ordinary child token closes", true, []string{"child", "--", "ab"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			calls := 0
			flags := func(b *cli.CommandBuilder[config]) {
				b.Flags.Bool(&b.Config.A).Short('a').FixedValue(true)
				b.Flags.Bool(&b.Config.B).Short('b').FixedValue(true)
			}
			definition := cli.Definition[config]{Name: "tool", Declare: func(b *cli.CommandBuilder[config]) {
				if tc.parent {
					b.Dialect.DashlessFlags(cli.DashlessFlagModeInitialCluster)
					flags(b)
				}
				b.Subcommands.Command(cli.Command[config]{Name: "child", Declare: func(c *cli.CommandBuilder[config]) {
					c.Dialect.DashlessFlags(cli.DashlessFlagModeInitialCluster)
					flags(c)
				}, Run: func(_ context.Context, c *config) error {
					calls++
					if !c.A || !c.B {
						t.Errorf("child values=%+v", c)
					}
					return nil
				}})
			}}
			app := clitest.Compile(t, definition)
			err := app.Run(t.Context(), cli.RunRequest{Args: tc.args})
			if tc.want {
				if err != nil || calls != 1 {
					t.Fatalf("err=%v calls=%d", err, calls)
				}
			} else if err == nil || calls != 0 {
				t.Fatalf("err=%v calls=%d", err, calls)
			}
		})
	}
}

func TestDashlessProfileSelectorAndResponse(t *testing.T) {
	t.Parallel()
	type config struct {
		Profile string
		A, B    bool
	}
	for _, tc := range []struct {
		args []string
		want bool
	}{
		{[]string{"ab"}, true}, {[]string{"--profile=enabled", "ab"}, true}, {[]string{"--profile", "enabled", "@file"}, true}, {[]string{"--profile=disabled", "ab"}, false},
	} {
		t.Run(tc.args[0]+tc.args[len(tc.args)-1], func(t *testing.T) {
			t.Parallel()
			calls, loads := 0, 0
			definition := cli.Definition[config]{Name: "tool", Declare: func(b *cli.CommandBuilder[config]) {
				b.Dialect.ResponseFiles(true)
				domain := cli.Value.Domain(cli.Value.Assign[string](), func(v *cli.ValueDomainBuilder[string]) {
					v.Value("enabled", "enabled")
					v.Value("disabled", "disabled")
				})
				profile := b.Values.Value(&b.Config.Profile, domain)
				b.Values.Default(profile, "enabled")
				b.Flags.ValueFor(profile).Occurrences(cli.Count.Optional()).Long("profile")
				b.Flags.Bool(&b.Config.A).Short('a').FixedValue(true)
				b.Flags.Bool(&b.Config.B).Short('b').FixedValue(true)
				b.Profiles.Switch(profile, func(c *cli.GrammarProfileCases[config, string]) {
					c.Case("enabled", func(active *cli.CommandBuilder[config]) {
						active.Dialect.DashlessFlags(cli.DashlessFlagModeInitialCluster)
					})
					c.Case("disabled", func(active *cli.CommandBuilder[config]) { active.Dialect.DashlessFlags(cli.DashlessFlagModeDisabled) })
				})
			}, Run: func(_ context.Context, c *config) error {
				calls++
				if !c.A || !c.B || c.Profile != "enabled" {
					t.Errorf("config=%+v", c)
				}
				return nil
			}}
			app := clitest.Compile(t, definition)
			request := cli.RunRequest{Args: tc.args, ResponseFiles: cli.ResponseFileAccess{Load: func(_ context.Context, r cli.ResponseFileRequest) (cli.ResponseFile, error) {
				loads++
				return cli.ResponseFile{Key: r.Path, Content: []byte("ab")}, nil
			}}}
			err := app.Run(t.Context(), request)
			if tc.want {
				if err != nil || calls != 1 {
					t.Fatalf("err=%v calls=%d", err, calls)
				}
			} else if err == nil || calls != 0 {
				t.Fatalf("err=%v calls=%d", err, calls)
			}
			if tc.args[len(tc.args)-1] == "@file" && loads != 1 {
				t.Fatalf("loads=%d", loads)
			}
		})
	}
}

func TestDashlessUnknownMemberLeavesOrdinaryOwner(t *testing.T) {
	t.Parallel()
	type config struct{ A bool }
	calls := 0
	definition := cli.Definition[config]{Name: "tool", Declare: func(b *cli.CommandBuilder[config]) {
		b.Dialect.DashlessFlags(cli.DashlessFlagModeInitialCluster)
		b.Flags.Bool(&b.Config.A).Short('a').FixedValue(true)
		b.Arguments.Form(func(f *cli.ArgumentFormBuilder[config]) { f.Literal("alpha") })
	}, Run: func(_ context.Context, c *config) error {
		calls++
		if c.A {
			t.Errorf("unexpected cluster: %+v", c)
		}
		return nil
	}}
	app := clitest.Compile(t, definition)
	if err := app.Run(t.Context(), cli.RunRequest{Args: []string{"alpha"}}); err != nil || calls != 1 {
		t.Fatalf("err=%v calls=%d", err, calls)
	}
}

func TestDashlessAcceptanceOwnership(t *testing.T) {
	t.Parallel()
	type config struct {
		A, B, Other bool
		Word        string
	}
	for _, tc := range []struct {
		name       string
		mode       cli.DashlessFlagMode
		owner      string
		disjoint   bool
		wantReject bool
	}{
		{"command", cli.DashlessFlagModeInitialCluster, "command", false, true},
		{"literal", cli.DashlessFlagModeInitialCluster, "literal", false, true},
		{"literal flag", cli.DashlessFlagModeInitialCluster, "flag", false, true},
		{"disabled", cli.DashlessFlagModeDisabled, "command", false, false},
		{"lifecycle-disjoint", cli.DashlessFlagModeInitialCluster, "command", true, false},
		{"ordinary argument", cli.DashlessFlagModeInitialCluster, "value", false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			definition := cli.Definition[config]{Name: "tool", Release: cli.Release.Ordered("2", "1", "2"), Declare: func(b *cli.CommandBuilder[config]) {
				b.Dialect.DashlessFlags(tc.mode)
				a := b.Flags.Bool(&b.Config.A)
				a.Short('a').FixedValue(true)
				b.Flags.Bool(&b.Config.B).Short('b').FixedValue(true)
				life := cli.ReleaseLifecycle{}
				if tc.disjoint {
					a.Release(cli.ReleaseLifecycle{RemovedIn: "2"})
					life.IntroducedIn = "2"
				}
				switch tc.owner {
				case "command":
					b.Subcommands.Command(cli.Command[config]{Name: "ab", Release: life, Run: func(_ context.Context, c *config) error {
						if c.A || c.B {
							t.Errorf("inactive cluster applied: %+v", c)
						}
						return nil
					}})
				case "literal":
					b.Arguments.Form(func(f *cli.ArgumentFormBuilder[config]) { f.Literal("ab") })
				case "flag":
					b.Flags.Bool(&b.Config.Other).Literal("ab").FixedValue(true)
				case "value":
					b.Arguments.String(&b.Config.Word, "word")
				}
			}, Run: func(_ context.Context, c *config) error {
				if tc.owner == "value" && (!c.A || !c.B || c.Word != "ordinary") {
					t.Errorf("config=%+v", c)
				}
				return nil
			}}
			app, err := cli.Compile(definition)
			if (err != nil) != tc.wantReject {
				t.Fatalf("compile rejection=%t want=%t err=%v", err != nil, tc.wantReject, err)
			}
			if tc.disjoint && err == nil {
				if err := app.Run(t.Context(), cli.RunRequest{Args: []string{"ab"}}); err != nil {
					t.Fatal(err)
				}
			}
			if tc.owner == "value" && err == nil {
				if err := app.Run(t.Context(), cli.RunRequest{Args: []string{"ab", "ordinary"}}); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}

func TestDashlessCompletionUsesCompletedPrefix(t *testing.T) {
	t.Parallel()
	type config struct {
		A      bool
		Output string
	}
	definition := cli.Definition[config]{Name: "tool", Declare: func(b *cli.CommandBuilder[config]) {
		b.Dialect.DashlessFlags(cli.DashlessFlagModeInitialCluster)
		b.Flags.Bool(&b.Config.A).Short('a').FixedValue(true)
		output := b.Flags.String(&b.Config.Output)
		output.Short('o').ValueForms(cli.FlagValueFormSeparate)
	}}
	app := clitest.Compile(t, definition)
	request := cli.CompletionRequest{Args: []string{"ao", ""}, Cursor: cli.CompletionCursor{Argument: 1}}
	got, err := app.Complete(t.Context(), request)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, target := range got.Targets {
		if target.Kind == cli.CompletionTargetFlagValue && target.Spelling == "-o" {
			found = true
		}
	}
	if !found {
		t.Fatalf("targets=%+v", got.Targets)
	}
}

func TestDashlessLifecycleBoundariesUsePrecedenceEquivalence(t *testing.T) {
	t.Parallel()
	type config struct{ A bool }
	definition := func(removed, introduced string) cli.Definition[config] {
		return cli.Definition[config]{
			Name:    "tool",
			Release: cli.Release.SemVer("2.0.0"),
			Declare: func(b *cli.CommandBuilder[config]) {
				b.Dialect.DashlessFlags(cli.DashlessFlagModeInitialCluster)
				b.Flags.Bool(&b.Config.A).Short('a').FixedValue(true).Release(cli.ReleaseLifecycle{RemovedIn: removed})
				b.Subcommands.Command(cli.Command[config]{
					Name: "a",
					Release: cli.ReleaseLifecycle{
						IntroducedIn: introduced,
					},
					Run: func(context.Context, *config) error { return nil },
				})
			},
			Run: func(context.Context, *config) error { return nil },
		}
	}
	for repeat := range 128 {
		if _, err := cli.Compile(definition("2.0.0+old", "2.0.0+new")); err != nil {
			t.Fatalf("equal-precedence disjoint boundaries rejected on repeat %d: %v", repeat, err)
		}
	}
	if _, err := cli.Compile(definition("3.0.0", "2.0.0")); err == nil {
		t.Fatal("genuine lifecycle overlap was accepted")
	}
}

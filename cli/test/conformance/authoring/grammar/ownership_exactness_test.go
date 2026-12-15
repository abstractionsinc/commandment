package conformance

import (
	"context"
	"strings"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
)

func TestInheritedProfileMembersAndCommandConflict(t *testing.T) {
	t.Parallel()
	type config struct {
		Profile string
		On, Off bool
		B       bool
	}
	definition := func(both, reverse bool, command string) cli.Definition[config] {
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
					on := func(active *cli.CommandBuilder[config]) {
						active.Flags.Bool(&active.Config.On).Placement(cli.FlagPlacementSubtree).Short('a').FixedValue(true)
					}
					off := func(active *cli.CommandBuilder[config]) {
						if both {
							active.Flags.Bool(&active.Config.Off).Placement(cli.FlagPlacementSubtree).Short('a').FixedValue(true)
						}
					}
					if reverse {
						cases.Case("off", off)
						cases.Case("on", on)
					} else {
						cases.Case("on", on)
						cases.Case("off", off)
					}
				})
				root.Subcommands.Command(cli.Command[config]{
					Name: "child",
					Declare: func(child *cli.CommandBuilder[config]) {
						child.Dialect.DashlessFlags(cli.DashlessFlagModeInitialCluster)
						child.Flags.Bool(&child.Config.B).Short('b').FixedValue(true)
						child.Subcommands.Command(cli.Command[config]{Name: command})
					},
				})
			},
		}
	}
	for _, test := range []struct {
		name    string
		both    bool
		reverse bool
		command string
		reject  bool
	}{
		{name: "one profile member conflicts", both: false, command: "ab", reject: true},
		{name: "both profile members conflict", both: true, command: "ab", reject: true},
		{name: "both profile members reverse order", both: true, reverse: true, command: "ab", reject: true},
		{name: "disjoint command accepts", both: true, command: "xy", reject: false},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			_, err := cli.Compile(definition(test.both, test.reverse, test.command))
			if (err != nil) != test.reject {
				t.Fatalf("Compile() err=%v wantReject=%t", err, test.reject)
			}
		})
	}
}

func TestTerminalSuffixExactExclusionClass(t *testing.T) {
	t.Parallel()
	type config struct{ Value string }
	for _, test := range []struct {
		name     string
		excluded []string
		command  string
		reject   bool
	}{
		{name: "no exclusion", command: "abc", reject: true},
		{name: "one exact exclusion", excluded: []string{"Abc"}, command: "abc", reject: true},
		{name: "all case exclusions", excluded: []string{"Abc", "AbC", "ABc", "ABC"}, command: "abc", reject: false},
		{name: "unrelated exclusion", excluded: []string{"Abc"}, command: "xyz", reject: false},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			definition := cli.Definition[config]{
				Name: "tool",
				Declare: func(b *cli.CommandBuilder[config]) {
					b.Dialect.DashlessFlags(cli.DashlessFlagModeInitialCluster)
					b.Dialect.CommandNormalization(cli.NameNormalizationASCIICaseFold)
					b.Dialect.FlagNormalization(cli.NameNormalizationExact)
					if len(test.excluded) != 0 {
						b.Dialect.EndOfOptions(test.excluded...)
					}
					b.Flags.String(&b.Config.Value).Short('A').ValueForms(cli.FlagValueFormJoined)
					b.Subcommands.Command(cli.Command[config]{Name: test.command})
				},
			}
			_, err := cli.Compile(definition)
			if (err != nil) != test.reject {
				t.Fatalf("Compile() err=%v wantReject=%t", err, test.reject)
			}
		})
	}
}

// Exact transfer exclusions cannot remove an open attached-value language.
func TestClusterAttachedLanguageSurvivesTransferExclusion(t *testing.T) {
	t.Parallel()
	type config struct {
		A               bool
		Member, Literal string
	}
	const witness = "ab=payload"
	for _, test := range []struct {
		name            string
		member, literal bool
		form            cli.FlagValueForm
		want            config
		reject          bool
	}{
		{name: "cluster alone", member: true, form: cli.FlagValueFormJoined, want: config{A: true, Member: "=payload"}},
		{name: "literal alone", literal: true, want: config{Literal: "payload"}},
		{name: "overlap beyond excluded minimal suffix", member: true, literal: true, form: cli.FlagValueFormJoined, reject: true},
		{name: "separate member has no attached overlap", member: true, literal: true, form: cli.FlagValueFormSeparate, want: config{Literal: "payload"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			var got config
			calls := 0
			definition := cli.Definition[config]{
				Name: "tool",
				Declare: func(b *cli.CommandBuilder[config]) {
					b.Dialect.DashlessFlags(cli.DashlessFlagModeInitialCluster)
					b.Dialect.EndOfOptions("ab=")
					if test.member {
						b.Flags.Bool(&b.Config.A).Short('a').FixedValue(true)
						b.Flags.String(&b.Config.Member).Short('b').ValueForms(test.form)
					}
					if test.literal {
						b.Flags.String(&b.Config.Literal).Literal("ab").ValueForms(cli.FlagValueFormAssigned)
					}
				},
				Run: func(_ context.Context, value *config) error {
					calls++
					got = *value
					return nil
				},
			}
			app, err := cli.Compile(definition)
			if test.reject {
				if err == nil {
					t.Fatal("overlapping attached languages accepted after excluding ab=")
				}
				for _, diagnostic := range cli.Diagnostics(err).Diagnostics {
					if diagnostic.Code == cli.DiagnosticInvalidDeclaration {
						return
					}
				}
				t.Fatalf("unexpected rejection: %v", err)
			}
			if err != nil {
				t.Fatalf("legal declaration rejected: %v", err)
			}
			if err := app.Run(t.Context(), cli.RunRequest{Args: []string{"ab="}}); err != nil || calls != 1 || got != (config{}) {
				t.Fatalf("exact transfer: config=%+v calls=%d err=%v", got, calls, err)
			}
			if err := app.Run(t.Context(), cli.RunRequest{Args: []string{witness}}); err != nil || calls != 2 || got != test.want {
				t.Fatalf("nonexcluded witness: config=%+v want=%+v calls=%d err=%v", got, test.want, calls, err)
			}
		})
	}
}

func TestLifecycleDisjointMembersAndCommandConflict(t *testing.T) {
	t.Parallel()
	type config struct{ A, B bool }
	for _, test := range []struct {
		name    string
		command string
		reject  bool
	}{
		{name: "overlapping command language", command: "aa", reject: true},
		{name: "disjoint command language", command: "zz", reject: false},
		{name: "no competing command", reject: false},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			definition := cli.Definition[config]{
				Name:    "tool",
				Release: cli.Release.SemVer("1.0.0"),
				Declare: func(b *cli.CommandBuilder[config]) {
					b.Dialect.DashlessFlags(cli.DashlessFlagModeInitialCluster)
					b.Flags.Bool(&b.Config.A).Short('a').FixedValue(true).Release(cli.ReleaseLifecycle{RemovedIn: "2.0.0"})
					b.Flags.Bool(&b.Config.B).Short('a').FixedValue(true).Release(cli.ReleaseLifecycle{IntroducedIn: "2.0.0"})
					if test.command != "" {
						b.Subcommands.Command(cli.Command[config]{Name: test.command, Run: func(context.Context, *config) error { return nil }})
					}
				},
			}
			_, err := cli.Compile(definition)
			if (err != nil) != test.reject {
				t.Fatalf("Compile() err=%v wantReject=%t", err, test.reject)
			}
		})
	}
}

func TestCaseClassRecognitionStatesStayLinear(t *testing.T) {
	t.Parallel()
	type config struct{ A, B bool }
	for _, length := range []int{8, 16, 24, 64, 256} {
		name := strings.Repeat("a", length)
		definition := cli.Definition[config]{
			Name: "tool",
			Declare: func(b *cli.CommandBuilder[config]) {
				b.Dialect.DashlessFlags(cli.DashlessFlagModeInitialCluster)
				b.Dialect.CommandNormalization(cli.NameNormalizationASCIICaseFold)
				b.Dialect.FlagNormalization(cli.NameNormalizationExact)
				b.Flags.Bool(&b.Config.A).Short('a').FixedValue(true)
				b.Flags.Bool(&b.Config.B).Short('A').FixedValue(true)
				b.Subcommands.Command(cli.Command[config]{Name: name})
			},
		}
		_, err := cli.Compile(definition)
		if err == nil {
			t.Fatalf("length %d case-class conflict accepted", length)
		}
	}
	appDefinition := cli.Definition[config]{
		Name: "tool",
		Declare: func(b *cli.CommandBuilder[config]) {
			b.Dialect.DashlessFlags(cli.DashlessFlagModeInitialCluster)
			b.Dialect.CommandNormalization(cli.NameNormalizationASCIICaseFold)
			b.Flags.Bool(&b.Config.A).Short('a').FixedValue(true)
			b.Flags.Bool(&b.Config.B).Short('A').FixedValue(true)
			b.Subcommands.Command(cli.Command[config]{Name: strings.Repeat("z", 256)})
		},
	}
	if _, err := cli.Compile(appDefinition); err != nil {
		t.Fatalf("disjoint long name rejected: %v", err)
	}
}

func TestTerminalSuffixExactCaseExclusions(t *testing.T) {
	t.Parallel()
	type config struct{ Value string }
	for _, test := range []struct {
		name     string
		excluded []string
		command  string
		reject   bool
	}{
		{name: "one exclusion leaves case witness", excluded: []string{"ab"}, command: "ab", reject: true},
		{name: "both case witnesses excluded", excluded: []string{"ab", "aB"}, command: "ab", reject: false},
		{name: "unrelated exclusion", excluded: []string{"other"}, command: "ab", reject: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			definition := cli.Definition[config]{
				Name: "tool",
				Declare: func(b *cli.CommandBuilder[config]) {
					b.Dialect.DashlessFlags(cli.DashlessFlagModeInitialCluster)
					b.Dialect.CommandNormalization(cli.NameNormalizationASCIICaseFold)
					b.Dialect.FlagNormalization(cli.NameNormalizationExact)
					b.Dialect.EndOfOptions(test.excluded...)
					b.Flags.String(&b.Config.Value).Short('a').ValueForms(cli.FlagValueFormJoined)
					b.Subcommands.Command(cli.Command[config]{Name: test.command})
				},
			}
			_, err := cli.Compile(definition)
			if (err != nil) != test.reject {
				t.Fatalf("Compile() err=%v wantReject=%t", err, test.reject)
			}
		})
	}
}

func TestAttachedLiteralAndClusterConflict(t *testing.T) {
	t.Parallel()
	type config struct {
		A, B  bool
		Value string
	}
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(b *cli.CommandBuilder[config]) {
			b.Dialect.DashlessFlags(cli.DashlessFlagModeInitialCluster)
			b.Flags.Bool(&b.Config.A).Short('a').FixedValue(true)
			b.Flags.Bool(&b.Config.B).Short('b').FixedValue(true)
			b.Flags.String(&b.Config.Value).Literal("a").ValueForms(cli.FlagValueFormJoined)
		},
	}
	_, err := cli.Compile(definition)
	if err == nil {
		t.Fatal("joined literal base a and cluster ab conflict accepted")
	}
}

func TestAssignedLiteralAndClusterConflict(t *testing.T) {
	t.Parallel()
	type config struct{ Member, Literal string }
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(b *cli.CommandBuilder[config]) {
			b.Dialect.DashlessFlags(cli.DashlessFlagModeInitialCluster)
			b.Flags.String(&b.Config.Member).Short('a').ValueForms(cli.FlagValueFormAssigned)
			b.Flags.String(&b.Config.Literal).Literal("a").ValueForms(cli.FlagValueFormAssigned)
		},
	}
	_, err := cli.Compile(definition)
	if err == nil {
		t.Fatal("assigned literal a and assigned cluster member a=b conflict accepted")
	}
}

func TestClusterUsesInitialArgumentFrontierOnly(t *testing.T) {
	t.Parallel()
	type config struct {
		A, B  bool
		Value string
	}
	definition := func(required bool) cli.Definition[config] {
		return cli.Definition[config]{
			Name: "tool",
			Declare: func(b *cli.CommandBuilder[config]) {
				b.Dialect.DashlessFlags(cli.DashlessFlagModeInitialCluster)
				b.Flags.Bool(&b.Config.A).Short('a').FixedValue(true)
				b.Flags.Bool(&b.Config.B).Short('b').FixedValue(true)
				b.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
					if required {
						form.String(&form.Config.Value, "value")
					}
					form.Literal("ab")
				})
			},
		}
	}
	if _, err := cli.Compile(definition(false)); err == nil {
		t.Fatal("initial positional literal and cluster conflict accepted")
	}
	if _, err := cli.Compile(definition(true)); err != nil {
		t.Fatalf("later positional literal was treated as initial: %v", err)
	}
}

func TestFixedClusterMemberDoesNotAbsorbAssignedSuffix(t *testing.T) {
	t.Parallel()
	type config struct {
		A, B  bool
		Text  string
		Other string
	}
	for _, test := range []struct {
		name    string
		member  func(*cli.CommandBuilder[config])
		reject  bool
		runArgs []string
	}{
		{
			name: "fixed members do not own assigned literal",
			member: func(b *cli.CommandBuilder[config]) {
				b.Flags.Bool(&b.Config.A).Short('a').FixedValue(true)
				b.Flags.Bool(&b.Config.B).Short('b').FixedValue(true)
				b.Flags.String(&b.Config.Text).Literal("a").ValueForms(cli.FlagValueFormAssigned)
			},
			reject:  false,
			runArgs: []string{"a=value"},
		},
		{
			name: "assigned short member genuinely overlaps literal",
			member: func(b *cli.CommandBuilder[config]) {
				b.Flags.Bool(&b.Config.A).Short('a').FixedValue(true)
				b.Flags.Bool(&b.Config.B).Short('b').FixedValue(true)
				b.Flags.String(&b.Config.Text).Literal("a").ValueForms(cli.FlagValueFormAssigned)
				b.Flags.String(&b.Config.Other).Short('a').ValueForms(cli.FlagValueFormAssigned)
			},
			reject: true,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			var got config
			definition := cli.Definition[config]{
				Name: "tool",
				Declare: func(b *cli.CommandBuilder[config]) {
					b.Dialect.DashlessFlags(cli.DashlessFlagModeInitialCluster)
					test.member(b)
				},
				Run: func(_ context.Context, value *config) error {
					got = *value
					return nil
				},
			}
			app, err := cli.Compile(definition)
			if test.reject {
				if err == nil {
					t.Fatal("genuine assigned overlap accepted")
				}
				return
			}
			if err != nil {
				t.Fatalf("disjoint fixed cluster and assigned literal rejected: %v", err)
			}
			if test.runArgs != nil {
				if err := app.Run(t.Context(), cli.RunRequest{Args: test.runArgs}); err != nil {
					t.Fatalf("Run(%v): %v", test.runArgs, err)
				}
				if got.Text != "value" || got.A || got.B {
					t.Fatalf("Run(%v) config=%+v", test.runArgs, got)
				}
			}
		})
	}
}

func TestAttachedLiteralLanguageIntersection(t *testing.T) {
	t.Parallel()
	type config struct{ A, B string }
	for _, test := range []struct {
		name   string
		aForms []cli.FlagValueForm
		bForms []cli.FlagValueForm
		aText  string
		bText  string
		reject bool
	}{
		{name: "joined a versus joined ab", aForms: []cli.FlagValueForm{cli.FlagValueFormJoined}, bForms: []cli.FlagValueForm{cli.FlagValueFormJoined}, aText: "a", bText: "ab", reject: true},
		{name: "joined a versus assigned ab", aForms: []cli.FlagValueForm{cli.FlagValueFormJoined}, bForms: []cli.FlagValueForm{cli.FlagValueFormAssigned}, aText: "a", bText: "ab", reject: true},
		{name: "assigned a versus assigned a=b", aForms: []cli.FlagValueForm{cli.FlagValueFormAssigned}, bForms: []cli.FlagValueForm{cli.FlagValueFormAssigned}, aText: "a", bText: "a=b", reject: true},
		{name: "assigned a versus joined ab", aForms: []cli.FlagValueForm{cli.FlagValueFormAssigned}, bForms: []cli.FlagValueForm{cli.FlagValueFormJoined}, aText: "a", bText: "ab", reject: false},
		{name: "joined a versus joined b", aForms: []cli.FlagValueForm{cli.FlagValueFormJoined}, bForms: []cli.FlagValueForm{cli.FlagValueFormJoined}, aText: "a", bText: "b", reject: false},
		{name: "same base remains namespace identity", aForms: []cli.FlagValueForm{cli.FlagValueFormAssigned}, aText: "a", bText: "a", reject: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			definition := cli.Definition[config]{
				Name: "tool",
				Declare: func(b *cli.CommandBuilder[config]) {
					b.Flags.String(&b.Config.A).Literal(test.aText).ValueForms(test.aForms...)
					b.Flags.String(&b.Config.B).Literal(test.bText).ValueForms(test.bForms...)
				},
			}
			_, err := cli.Compile(definition)
			if (err != nil) != test.reject {
				t.Fatalf("Compile() err=%v wantReject=%t", err, test.reject)
			}
		})
	}
}

func TestMixedNormalizationJoinedLiteralVersusFoldedCommand(t *testing.T) {
	t.Parallel()
	type config struct{ Value string }
	for _, test := range []struct {
		name     string
		literal  string
		command  string
		flagNorm cli.NameNormalization
		cmdNorm  cli.NameNormalization
		reject   bool
	}{
		{name: "exact A joined folded abc", literal: "A", command: "abc", flagNorm: cli.NameNormalizationExact, cmdNorm: cli.NameNormalizationASCIICaseFold, reject: true},
		{name: "folded a joined exact Abc", literal: "a", command: "Abc", flagNorm: cli.NameNormalizationASCIICaseFold, cmdNorm: cli.NameNormalizationExact, reject: true},
		{name: "exact A joined exact abc", literal: "A", command: "abc", flagNorm: cli.NameNormalizationExact, cmdNorm: cli.NameNormalizationExact, reject: false},
		{name: "exact Z joined folded abc", literal: "Z", command: "abc", flagNorm: cli.NameNormalizationExact, cmdNorm: cli.NameNormalizationASCIICaseFold, reject: false},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			definition := cli.Definition[config]{
				Name: "tool",
				Declare: func(b *cli.CommandBuilder[config]) {
					b.Dialect.FlagNormalization(test.flagNorm)
					b.Dialect.CommandNormalization(test.cmdNorm)
					b.Flags.String(&b.Config.Value).Literal(test.literal).ValueForms(cli.FlagValueFormJoined)
					b.Subcommands.Command(cli.Command[config]{Name: test.command})
				},
			}
			_, err := cli.Compile(definition)
			if (err != nil) != test.reject {
				t.Fatalf("Compile() err=%v wantReject=%t", err, test.reject)
			}
		})
	}
}

package conformance

import (
	"context"
	"fmt"
	"reflect"
	"slices"
	"sync/atomic"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

type authoringLanguageModeItemsLabelsUnsignedPairConfig struct {
	Mode     string
	Items    []string
	Labels   map[string]string
	Unsigned uint
	Pair     string
}

type authoringLanguageModeItemsLabelsUnsignedPairCustomConfig struct {
	Mode     string
	Items    []string
	Labels   map[string]string
	Unsigned uint
	Pair     string
	Custom   string
}

type authoringLanguageLabelsConfig struct{ Labels map[string]string }

func TestLanguageAuthoringProjectsDeclaredSemantics(t *testing.T) {
	t.Parallel()
	type config = authoringLanguageModeItemsLabelsUnsignedPairConfig
	domain := cli.Value.Domain(cli.Value.Assign[string](), func(values *cli.ValueDomainBuilder[string]) {
		old := values.Value("old", "old").Description("old").Hidden()
		current := values.Value("new", "new")
		old.ReplacedBy(current)
		values.Alias("alias", current).Hidden()
	})
	keyed := cli.Value.Keyed(cli.Value.String(), cli.Value.String()).SeparatedBy("=").KeyOnly("true")
	language := cli.TokenLanguage[string]{
		Name:   "pair",
		Count:  cli.Count.Exactly(2),
		Parse:  func(context.Context, []string) (string, error) { return "pair", nil },
		Format: func(string) []string { return []string{"a", "b"} },
	}
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			mode := root.Values.Value(&root.Config.Mode, domain)
			root.Values.Sequence(&root.Config.Items, domain)
			root.Values.Keyed(&root.Config.Labels, keyed)
			root.Values.Value(&root.Config.Unsigned, cli.Value.Uint())
			root.Values.ResolveWith(mode, cli.Value.RejectMultipleTiers())
			pair := root.Values.String(&root.Config.Pair)
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) { form.Tokens(pair, "pair", language) })
		},
	}
	app := clitest.Compile(t, definition)
	root := clitest.RootCommand()
	modeDomain := root.ValueAt(0).Domain(cli.ValueDomainUseDestination)
	form := root.ArgumentFormAt(0)
	clitest.Schema(app).Require(t,
		modeDomain.EntriesExactly(modeDomain.Entry("old"), modeDomain.Entry("new"), modeDomain.Entry("alias")),
		modeDomain.Entry("old").Hidden(),
		modeDomain.Entry("old").ReplacedBy(modeDomain.Entry("new")),
		modeDomain.Entry("alias").Hidden(),
		modeDomain.Entry("alias").Canonical(modeDomain.Entry("new")),
		root.ArgumentFormsExactly(form),
		form.TermsExactly(form.Term("pair")),
		form.Term("pair").HasTokenLanguage(),
	)
	for _, count := range []cli.CountRange{cli.Count.Exactly(1), cli.Count.Between(1, 2), cli.Count.AtLeast(1), cli.Count.AtMost(2), cli.Count.Optional(), cli.Count.OneOrMore(), cli.Count.ZeroOrMore()} {
		_, _ = count.Maximum()
		_ = count.Minimum()
		_ = count.Unbounded()
	}
}

func TestLanguageAuthoringProjectsExactLanguageSemantics(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name    string
		count   cli.CountRange
		min     int
		max     int
		bounded bool
	}{
		{
			name:    "exact",
			count:   cli.Count.Exactly(2),
			min:     2,
			max:     2,
			bounded: true,
		}, {
			name:    "between",
			count:   cli.Count.Between(1, 3),
			min:     1,
			max:     3,
			bounded: true,
		}, {
			name:    "at-least",
			count:   cli.Count.AtLeast(2),
			min:     2,
			max:     0,
			bounded: false,
		}, {
			name:    "at-most",
			count:   cli.Count.AtMost(3),
			min:     0,
			max:     3,
			bounded: true,
		}, {
			name:    "optional",
			count:   cli.Count.Optional(),
			min:     0,
			max:     1,
			bounded: true,
		}, {
			name:    "one-or-more",
			count:   cli.Count.OneOrMore(),
			min:     1,
			max:     0,
			bounded: false,
		}, {
			name:    "zero-or-more",
			count:   cli.Count.ZeroOrMore(),
			min:     0,
			max:     0,
			bounded: false,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if tc.count.Minimum() != tc.min {
				t.Fatalf("minimum=%d want %d", tc.count.Minimum(), tc.min)
			}
			maximum, ok := tc.count.Maximum()
			if ok != tc.bounded || (ok && maximum != tc.max) {
				t.Fatalf("maximum=(%d,%v) want (%d,%v)", maximum, ok, tc.max, tc.bounded)
			}
			if tc.count.Unbounded() == tc.bounded {
				t.Fatalf("unbounded=%v want %v", tc.count.Unbounded(), !tc.bounded)
			}
		})
	}
	type config = authoringLanguageModeItemsLabelsUnsignedPairCustomConfig
	domain := cli.Value.Domain(cli.Value.Assign[string](), func(values *cli.ValueDomainBuilder[string]) {
		current := values.Value("new", "new")
		values.Value("old", "old").ReplacedBy(current)
		values.Alias("alias", current)
	})
	keyed := cli.Value.Keyed(cli.Value.String(), cli.Value.String()).SeparatedBy(":").KeyOnly("true")
	codec := cli.ValueCodec[string]{
		Name:     "prefixed",
		Parse:    func(text string) (string, error) { return "codec:" + text, nil },
		Format:   func(value string) string { return value },
		Snapshot: cli.Value.Assign[string](),
	}
	tokens := cli.TokenLanguage[string]{
		Name:   "pair",
		Count:  cli.Count.Exactly(2),
		Syntax: []string{"LEFT", "RIGHT"},
		Parse:  func(context.Context, []string) (string, error) { return "pair", nil },
		Format: func(string) []string { return []string{"a", "b"} },
	}
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			mode := root.Values.Value(&root.Config.Mode, domain)
			root.Values.Sequence(&root.Config.Items, domain)
			labels := root.Values.Keyed(&root.Config.Labels, keyed)
			root.Values.Value(&root.Config.Unsigned, cli.Value.Uint())
			custom := root.Values.Value(&root.Config.Custom, codec)
			root.Values.ResolveWith(mode, cli.Value.RejectMultipleTiers())
			root.Values.Environment(mode, "MODE")
			root.Flags.ValueFor(mode).Long("mode")
			root.Flags.Keyed(labels).Long("label")
			root.Flags.ValueFor(custom).Long("custom")
			pair := root.Values.String(&root.Config.Pair)
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) { form.Tokens(pair, "pair", tokens) })
		},
	}
	app := clitest.Compile(t, definition)
	root := clitest.RootCommand()
	mode := root.Flag("--mode").Value()
	items := root.ValueAt(1)
	labels := root.Flag("--label").Value()
	custom := root.Flag("--custom").Value()
	pair := root.ArgumentFormAt(0).Term("pair")
	modeDomain := mode.Domain(cli.ValueDomainUseDestination)
	clitest.Schema(app).Require(t,
		root.ValueAt(3).Type(cli.ValueType{
			Kind: cli.ValueKindUint,
		}),
		custom.Type(cli.ValueType{
			Kind: cli.ValueKindCustom,
			Name: "prefixed",
		}),
		pair.TokenLanguageFragmentsExactly("LEFT", "RIGHT"),
		modeDomain.Entry("alias").Kind(cli.ValueDomainEntryAlias),
		modeDomain.Entry("alias").Canonical(modeDomain.Entry("new")),
		modeDomain.UsesExactly(modeDomain, items.Domain(cli.ValueDomainUseSequenceElement)),
	)
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{
		Args: []string{"--label", "enabled", "left", "right"},
	}).Require(t,
		labels.Resolved(),
		labels.EntriesExactly(labels.CandidateAt(0).EntryAt(0)),
		labels.CandidateAt(0).EntryAt(0).Key().Text("enabled"),
		labels.CandidateAt(0).EntryAt(0).Value().Text("true"),
	)
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{
		Args: []string{"--label", "name:value", "left", "right"},
	}).Require(t,
		labels.CandidateAt(0).EntryAt(0).Key().Text("name"),
		labels.CandidateAt(0).EntryAt(0).Value().Text("value"),
	)
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{
		Args: []string{"--custom", "input", "left", "right"},
	}).Require(t,
		custom.Resolved(),
		custom.Text("codec:input"),
	)
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{
		Args: []string{"--mode", "flag", "left", "right"},
		Env: cli.Env{{
			Name:  "MODE",
			Value: "environment",
		}},
	}).Require(t,
		clitest.InspectionRejected(),
		clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticInvalidValue).Present()),
		mode.Failed(),
	)
}

func TestKeyOnlyPreservesZeroValueAndRejectsDuplicateImplicitKeys(t *testing.T) {
	t.Parallel()
	type config = authoringLanguageLabelsConfig
	var zero cli.KeyValueLanguage[string, string]
	clitest.CompileFails(t, cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Values.Keyed(&root.Config.Labels, zero.KeyOnly("implicit"))
		},
	})

	clitest.CompileFails(t, cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			language := cli.Value.Keyed(cli.Value.String(), cli.Value.String()).KeyOnly("first").KeyOnly("second")
			root.Values.Keyed(&root.Config.Labels, language)
		},
	})
}

type authoringProfileProfileVerboseConfig struct {
	Profile string
	Verbose bool
}

type authoringProfileProfileOneTwoOtherConfig struct {
	Profile         string
	One, Two, Other bool
}

type authoringProfileConfig struct{ Profile string }

func TestStageGrammarProfileSwitchPreservesAuthoringSemantics(t *testing.T) {
	t.Parallel()
	type config = authoringProfileProfileVerboseConfig
	profileDomain := cli.Value.Domain(cli.Value.Assign[string](), func(values *cli.ValueDomainBuilder[string]) { values.Value("verbose", "verbose") })
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			profile := root.Values.Value(&root.Config.Profile, profileDomain)
			root.Values.Default(profile, "verbose")
			root.Profiles.Switch(profile, func(cases *cli.GrammarProfileCases[config, string]) {
				cases.Case("verbose", func(active *cli.CommandBuilder[config]) {
					active.Flags.Bool(&active.Config.Verbose).Occurrences(cli.Count.Optional()).
						Long("verbose-profile")
				})
			})
		},
	}
	app := clitest.Compile(t, definition)
	root := clitest.RootCommand()
	verbose := root.GrammarProfile("verbose")
	clitest.Schema(app).Require(t,
		verbose.Exists(),
		root.GrammarProfilesExactly(verbose),
		root.Flag("--verbose-profile").Exists(),
	)
}

func TestStageGrammarProfileCasePreservesAuthoringSemantics(t *testing.T) {
	t.Parallel()
	type config = authoringProfileProfileOneTwoOtherConfig
	profileDomain := cli.Value.Domain(cli.Value.Assign[string](), func(values *cli.ValueDomainBuilder[string]) {
		values.Value("one", "one")
		values.Value("two", "two")
		values.Value("other", "other")
	})
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			profile := root.Values.Value(&root.Config.Profile, profileDomain)
			root.Values.Default(profile, "one")
			root.Profiles.Switch(profile, func(cases *cli.GrammarProfileCases[config, string]) {
				cases.Case("one", func(active *cli.CommandBuilder[config]) {
					active.Flags.Bool(&active.Config.One).Occurrences(cli.Count.Optional()).Long("one")
				})
				cases.Case("two", func(active *cli.CommandBuilder[config]) {
					active.Flags.Bool(&active.Config.Two).Occurrences(cli.Count.Optional()).Long("two")
				})
				cases.Default(func(active *cli.CommandBuilder[config]) {
					active.Flags.Bool(&active.Config.Other).Occurrences(cli.Count.Optional()).Long("default")
				})
			})
		},
	}
	app := clitest.Compile(t, definition)
	root := clitest.RootCommand()
	one := root.GrammarProfile("one")
	two := root.GrammarProfile("two")
	fallback := root.GrammarProfile("")
	clitest.Schema(app).Require(t,
		root.GrammarProfilesExactly(one, two),
		root.DefaultGrammarProfile(fallback),
		one.Exists(), two.Exists(), fallback.Exists(),
		root.Flag("--one").Exists(), root.Flag("--two").Exists(), root.Flag("--default").Exists(),
	)
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{Args: []string{"--one"}}).Require(t,
		clitest.InspectionReady(), clitest.TokenAt(0).Role(cli.TokenRoleFlag),
	)
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{Args: []string{"--two"}}).Require(t,
		clitest.InspectionRejected(),
		clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticUnknownFlag).Present()),
	)
	clitest.CompileFails(t, cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			profile := root.Values.Value(&root.Config.Profile, profileDomain)
			root.Values.Default(profile, "one")
			root.Profiles.Switch(profile, func(cases *cli.GrammarProfileCases[config, string]) {
				cases.Case("one", func(*cli.CommandBuilder[config]) {})
				cases.Case("one", func(*cli.CommandBuilder[config]) {})
			})
		},
	}).Require(t, clitest.Diagnostic(cli.DiagnosticInvalidDeclaration).Present())
}

func TestStageProfileSwitchPreservesAuthoringSemantics(t *testing.T) {
	t.Parallel()
	type config = authoringProfileConfig
	clitest.CompileFails(t, cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			profile := root.Values.String(&root.Config.Profile)
			root.Profiles.Switch(profile, nil)
		},
	})
}

func TestStageProfileCasePreservesAuthoringSemantics(t *testing.T) {
	t.Parallel()
	type config = authoringProfileConfig
	clitest.CompileFails(t, cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			profile := root.Values.String(&root.Config.Profile)
			root.Profiles.Switch(profile, func(cases *cli.GrammarProfileCases[config, string]) {
				cases.Case("broken", nil)
			})
		},
	})
}

type authoringProfileCollisionConfig struct {
	Profile      string
	Common, A, B bool
}

func authoringProfileTwoCaseDomain() cli.ValueDomain[string] {
	return cli.Value.Domain(cli.Value.Assign[string](), func(values *cli.ValueDomainBuilder[string]) {
		values.Value("a", "a")
		values.Value("b", "b")
	})
}

func TestGrammarProfileLexicalCollisionRejectsCommonCaseAndAllowsCaseLocalReuse(t *testing.T) { //nolint:tparallel // Subtests share mutable capture/counter state; parallel execution would race.
	t.Parallel()
	type config = authoringProfileCollisionConfig
	domain := authoringProfileTwoCaseDomain()

	t.Run("common_and_selected_case", func(t *testing.T) { //nolint:paralleltest // Shares mutable fixture state; parallel execution would race.
		clitest.CompileFails(t, cli.Definition[config]{
			Name: "collision-common-case",
			Declare: func(root *cli.CommandBuilder[config]) {
				profile := root.Values.Value(&root.Config.Profile, domain)
				root.Values.Default(profile, "a")
				root.Flags.ValueFor(profile).Occurrences(cli.Count.Optional()).Long("profile")
				root.Flags.Bool(&root.Config.Common).Long("shared")
				root.Profiles.Switch(profile, func(cases *cli.GrammarProfileCases[config, string]) {
					cases.Case("a", func(active *cli.CommandBuilder[config]) {
						active.Flags.Bool(&active.Config.A).Long("shared")
					})
					cases.Case("b", func(active *cli.CommandBuilder[config]) {
						active.Flags.Bool(&active.Config.B).Long("second")
					})
				})
			},
		}).Require(t, clitest.Diagnostic(cli.DiagnosticInvalidDeclaration).Present())
	})

	t.Run("common_and_default_case", func(t *testing.T) { //nolint:paralleltest // Shares mutable fixture state; parallel execution would race.
		clitest.CompileFails(t, cli.Definition[config]{
			Name: "collision-common-default",
			Declare: func(root *cli.CommandBuilder[config]) {
				profile := root.Values.Value(&root.Config.Profile, domain)
				root.Values.Default(profile, "a")
				root.Flags.ValueFor(profile).Occurrences(cli.Count.Optional()).Long("profile")
				root.Flags.Bool(&root.Config.Common).Long("shared")
				root.Profiles.Switch(profile, func(cases *cli.GrammarProfileCases[config, string]) {
					cases.Case("a", func(*cli.CommandBuilder[config]) {})
					cases.Default(func(active *cli.CommandBuilder[config]) {
						active.Flags.Bool(&active.Config.B).Long("shared")
					})
				})
			},
		}).Require(t, clitest.Diagnostic(cli.DiagnosticInvalidDeclaration).Present())
	})

	t.Run("mutually_exclusive_cases_may_reuse", func(t *testing.T) { //nolint:paralleltest // Shares mutable fixture state; parallel execution would race.
		var observed config
		definition := cli.Definition[config]{
			Name: "collision-case-reuse", Help: cli.HelpConfig{Disabled: true},
			Declare: func(root *cli.CommandBuilder[config]) {
				profile := root.Values.Value(&root.Config.Profile, domain)
				root.Values.Default(profile, "a")
				root.Flags.ValueFor(profile).Occurrences(cli.Count.Optional()).Long("profile")
				root.Profiles.Switch(profile, func(cases *cli.GrammarProfileCases[config, string]) {
					cases.Case("a", func(active *cli.CommandBuilder[config]) {
						active.Flags.Bool(&active.Config.A).Long("shared")
					})
					cases.Case("b", func(active *cli.CommandBuilder[config]) {
						active.Flags.Bool(&active.Config.B).Long("shared")
					})
				})
			},
			Run: func(_ context.Context, config *config) error { observed = *config; return nil },
		}
		app := clitest.Compile(t, definition)
		clitest.Inspect(t.Context(), app, cli.InspectionRequest{Args: []string{"--profile", "a", "--shared"}}).Require(t,
			clitest.InspectionReady(),
			clitest.TokenAt(2).Role(cli.TokenRoleFlag),
		)
		for _, test := range []struct {
			name  string
			args  []string
			wantA bool
			wantB bool
		}{
			{name: "case a owns shared", args: []string{"--profile", "a", "--shared"}, wantA: true},
			{name: "case b owns shared", args: []string{"--profile", "b", "--shared"}, wantB: true},
		} {
			t.Run(test.name, func(t *testing.T) { //nolint:paralleltest // Shares mutable fixture state; parallel execution would race.
				observed = config{}
				if err := app.Run(t.Context(), cli.RunRequest{Args: test.args}); err != nil {
					t.Fatalf("Run(%q) error = %v", test.args, err)
				}
				if observed.A != test.wantA || observed.B != test.wantB {
					t.Fatalf("Run(%q) A/B = %v/%v, want %v/%v", test.args, observed.A, observed.B, test.wantA, test.wantB)
				}
			})
		}
	})
}

func TestProfileSelectorCoverageRequiresCasesOrDefaultAndReportsRedundantDefault(t *testing.T) {
	t.Parallel()
	type config struct {
		Profile         string
		One, Two, Three bool
	}
	singleDomain := func(values ...string) cli.ValueDomain[string] {
		return cli.Value.Domain(cli.Value.Assign[string](), func(builder *cli.ValueDomainBuilder[string]) {
			for _, value := range values {
				builder.Value(value, value)
			}
		})
	}
	profiles := func(app cli.Application) *cli.GrammarProfileSet {
		schema := app.Schema()
		return schema.Commands[schema.Root].Profiles
	}

	t.Run("uncovered_canonical_value_without_default_rejects", func(t *testing.T) {
		t.Parallel()
		clitest.CompileFails(t, cli.Definition[config]{
			Name: "coverage-uncovered",
			Declare: func(root *cli.CommandBuilder[config]) {
				profile := root.Values.Value(&root.Config.Profile, singleDomain("one", "two", "three"))
				root.Values.Default(profile, "one")
				root.Flags.ValueFor(profile).Occurrences(cli.Count.Optional()).Long("profile")
				root.Profiles.Switch(profile, func(cases *cli.GrammarProfileCases[config, string]) {
					cases.Case("one", func(*cli.CommandBuilder[config]) {})
					cases.Case("two", func(*cli.CommandBuilder[config]) {})
				})
			},
		}).Require(t, clitest.Diagnostic(cli.DiagnosticInvalidDeclaration).Present())
	})

	t.Run("default_covers_uncovered_value_without_choosing_arbitrary_case", func(t *testing.T) {
		t.Parallel()
		definition := cli.Definition[config]{
			Name: "coverage-default", Help: cli.HelpConfig{Disabled: true},
			Declare: func(root *cli.CommandBuilder[config]) {
				profile := root.Values.Value(&root.Config.Profile, singleDomain("one", "two", "three"))
				root.Values.Default(profile, "one")
				root.Flags.ValueFor(profile).Occurrences(cli.Count.Optional()).Long("profile")
				root.Profiles.Switch(profile, func(cases *cli.GrammarProfileCases[config, string]) {
					cases.Case("one", func(active *cli.CommandBuilder[config]) {
						active.Flags.Bool(&active.Config.One).Long("one")
					})
					cases.Default(func(active *cli.CommandBuilder[config]) {
						active.Flags.Bool(&active.Config.Three).Long("fallback")
					})
				})
			},
		}
		app := clitest.Compile(t, definition)
		if profiles(app).DefaultRedundant {
			t.Fatal("default covering the uncovered selector value is reported redundant")
		}
		clitest.Inspect(t.Context(), app, cli.InspectionRequest{Args: []string{"--profile", "three", "--fallback"}}).Require(t,
			clitest.InspectionReady(),
			clitest.RootCommand().Flag("--fallback").Present(),
		)
		for _, args := range [][]string{
			{"--profile", "three", "--one"},
			{"--profile", "two", "--one"},
		} {
			clitest.Inspect(t.Context(), app, cli.InspectionRequest{Args: args}).Require(t,
				clitest.InspectionRejected(),
				clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticUnknownFlag).Present()),
			)
		}
	})

	t.Run("fully_covered_domain_makes_default_statically_redundant", func(t *testing.T) {
		t.Parallel()
		definition := cli.Definition[config]{
			Name: "coverage-redundant", Help: cli.HelpConfig{Disabled: true},
			Declare: func(root *cli.CommandBuilder[config]) {
				profile := root.Values.Value(&root.Config.Profile, singleDomain("one", "two"))
				root.Values.Default(profile, "one")
				root.Flags.ValueFor(profile).Occurrences(cli.Count.Optional()).Long("profile")
				root.Profiles.Switch(profile, func(cases *cli.GrammarProfileCases[config, string]) {
					cases.Case("one", func(active *cli.CommandBuilder[config]) {
						active.Flags.Bool(&active.Config.One).Long("one")
					})
					cases.Case("two", func(active *cli.CommandBuilder[config]) {
						active.Flags.Bool(&active.Config.Two).Long("two")
					})
					cases.Default(func(active *cli.CommandBuilder[config]) {
						active.Flags.Bool(&active.Config.Three).Long("fallback")
					})
				})
			},
		}
		app := clitest.Compile(t, definition)
		set := profiles(app)
		if !set.DefaultRedundant {
			t.Fatal("fully covered selector domain did not report the default redundant")
		}
		if len(set.Cases) != 2 || set.Default == 0 {
			t.Fatalf("profile cases/default = %v/%v, want two cases and one default", set.Cases, set.Default)
		}
		clitest.Inspect(t.Context(), app, cli.InspectionRequest{Args: []string{"--profile", "one", "--one"}}).Require(t,
			clitest.InspectionReady(),
			clitest.RootCommand().Flag("--one").Present(),
		)
		clitest.Inspect(t.Context(), app, cli.InspectionRequest{Args: []string{"--profile", "two", "--two"}}).Require(t,
			clitest.InspectionReady(),
			clitest.RootCommand().Flag("--two").Present(),
		)
		clitest.Inspect(t.Context(), app, cli.InspectionRequest{Args: []string{"--profile", "two", "--fallback"}}).Require(t,
			clitest.InspectionRejected(),
			clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticUnknownFlag).Present()),
		)
	})
}

func TestProfileSelectorResolvesBeforeProfileDependentGrammar(t *testing.T) {
	t.Parallel()
	type config struct {
		Profile string
		TwoOnly bool
	}
	domain := authoringProfileTwoCaseDomain()
	definition := cli.Definition[config]{
		Name: "early-selector", Help: cli.HelpConfig{Disabled: true},
		Declare: func(root *cli.CommandBuilder[config]) {
			profile := root.Values.Value(&root.Config.Profile, domain)
			root.Values.Default(profile, "a")
			root.Flags.ValueFor(profile).Occurrences(cli.Count.Optional()).Long("profile")
			root.Profiles.Switch(profile, func(cases *cli.GrammarProfileCases[config, string]) {
				cases.Case("a", func(*cli.CommandBuilder[config]) {})
				cases.Case("b", func(active *cli.CommandBuilder[config]) {
					active.Flags.Bool(&active.Config.TwoOnly).Long("two-only")
				})
			})
		},
	}
	app := clitest.Compile(t, definition)

	clitest.Inspect(t.Context(), app, cli.InspectionRequest{Args: []string{"--profile", "b", "--two-only"}}).Require(t,
		clitest.InspectionReady(),
		clitest.TokenAt(0).Role(cli.TokenRoleFlag),
		clitest.TokenAt(2).Role(cli.TokenRoleFlag),
		clitest.RootCommand().Flag("--two-only").Present(),
	)

	// A profile-dependent token before the selector cannot be reinterpreted or
	// cause a backward scan: the selector prefix closed before it. Inspection
	// excludes the inactive declaration, rather than exposing it as not present.
	rejected := clitest.Inspect(t.Context(), app, cli.InspectionRequest{Args: []string{"--two-only", "--profile", "b"}})
	rejected.Require(t,
		clitest.InspectionRejected(),
		clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticUnknownFlag).Present()),
	)
	partial, _ := rejected.Inspection()
	for _, flag := range partial.Flags {
		for _, spellingID := range flag.Spellings {
			if partial.FlagSpellings[spellingID].Spelling.Text == "--two-only" {
				t.Fatal("inactive profile flag leaked into rejected Inspection")
			}
		}
	}

	// The selector resolves exactly once; a later occurrence does not replace
	// the first resolved value.
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{Args: []string{"--profile", "a", "--profile", "b"}}).Require(t,
		clitest.InspectionRejected(),
		clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticRepeatedFlag).Present()),
	)

	// A selector spelling that exists only inside the selected case is
	// profile-local syntax and cannot bootstrap its own profile.
	clitest.CompileFails(t, cli.Definition[config]{
		Name: "early-selector-profile-local",
		Declare: func(root *cli.CommandBuilder[config]) {
			profile := root.Values.Value(&root.Config.Profile, cli.Value.Domain(cli.Value.Assign[string](), func(values *cli.ValueDomainBuilder[string]) {
				values.Value("b", "b")
			}))
			root.Profiles.Switch(profile, func(cases *cli.GrammarProfileCases[config, string]) {
				cases.Case("b", func(active *cli.CommandBuilder[config]) {
					active.Flags.ValueFor(profile).Occurrences(cli.Count.Optional()).Long("profile")
				})
			})
		},
	}).Require(t, clitest.Diagnostic(cli.DiagnosticInvalidDeclaration).Present())
}

func TestOptionalSeparateFlagValueRejectsAmbiguousDeclarationAndLeavesNextTokenOwned(t *testing.T) {
	t.Parallel()
	type config struct {
		Items []string
		Mode  string
		Value string
	}
	clitest.CompileFails(t, cli.Definition[config]{
		Name: "optional-separate-sequence",
		Declare: func(root *cli.CommandBuilder[config]) {
			items := root.Flags.Strings(&root.Config.Items).ValuesPerOccurrence(cli.Count.Optional())
			items.Long("items")
		},
	}).Require(t, clitest.Diagnostic(cli.DiagnosticInvalidDeclaration).Present())

	clitest.CompileFails(t, cli.Definition[config]{
		Name: "optional-separate-implicit",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Flags.String(&root.Config.Mode).Long("mode").ImplicitValue("auto").ValueForms(cli.FlagValueFormSeparate)
		},
	}).Require(t, clitest.Diagnostic(cli.DiagnosticInvalidDeclaration).Present())

	t.Run("implicit_assigned_form_leaves_child_token_owned", func(t *testing.T) {
		t.Parallel()
		definition := cli.Definition[config]{
			Name: "implicit-child", Help: cli.HelpConfig{Disabled: true},
			Declare: func(root *cli.CommandBuilder[config]) {
				root.Flags.String(&root.Config.Mode).Long("mode").ImplicitValue("auto").ValueForms(cli.FlagValueFormAssigned)
				root.Subcommands.Command(cli.Command[struct{}]{Name: "serve"})
			},
		}
		app := clitest.Compile(t, definition)
		clitest.Inspect(t.Context(), app, cli.InspectionRequest{Args: []string{"--mode", "serve"}}).Require(t,
			clitest.InspectionReady(),
			clitest.Command("serve").Selected(),
			clitest.TokenAt(1).Role(cli.TokenRoleCommand),
			clitest.RootCommand().Flag("--mode").Present(),
		)
	})

	t.Run("implicit_assigned_form_leaves_positional_token_owned", func(t *testing.T) {
		t.Parallel()
		definition := cli.Definition[config]{
			Name: "implicit-positional", Help: cli.HelpConfig{Disabled: true},
			Declare: func(root *cli.CommandBuilder[config]) {
				root.Flags.String(&root.Config.Mode).Long("mode").ImplicitValue("auto").ValueForms(cli.FlagValueFormAssigned)
				root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
					form.String(&form.Config.Value, "value")
				})
			},
		}
		app := clitest.Compile(t, definition)
		clitest.Inspect(t.Context(), app, cli.InspectionRequest{Args: []string{"--mode", "payload"}}).Require(t,
			clitest.InspectionReady(),
			clitest.TokenAt(1).Role(cli.TokenRolePositional),
			clitest.RootCommand().Flag("--mode").Present(),
		)
	})
}

func TestGrammarDiagnosticRetainsAmbiguityContext(t *testing.T) {
	t.Parallel()
	declareParent := func(parent *cli.CommandBuilder[struct{}]) {
		parent.Dialect.CommandMatching(cli.NameMatchingUniquePrefix)
		parent.Subcommands.Command(cli.Command[struct{}]{
			Name: "serve",
		})
		parent.Subcommands.Command(cli.Command[struct{}]{
			Name: "service",
		})
	}
	parent := cli.Command[struct{}]{
		Name:    "parent",
		Declare: declareParent,
	}
	declareRoot := func(root *cli.CommandBuilder[struct{}]) {
		root.Subcommands.Command(parent)
	}
	definition := cli.Definition[struct{}]{
		Name:    "alienctl",
		Declare: declareRoot,
	}
	app := clitest.Compile(t, definition)
	request := cli.InspectionRequest{
		Args: []string{"parent", "ser"},
	}
	diagnosticLocator := clitest.Diagnostic(cli.DiagnosticAmbiguousCommand)

	proof := clitest.Inspect(t.Context(), app, request)
	proof.Require(t,
		clitest.InspectionRejected(),
		clitest.FailsWith(diagnosticLocator.Present()),
	)
	_, err := proof.Inspection()
	report := cli.Diagnostics(err)
	var diagnostic *cli.Diagnostic
	for index := range report.Diagnostics {
		if report.Diagnostics[index].Code == cli.DiagnosticAmbiguousCommand {
			diagnostic = &report.Diagnostics[index]
			break
		}
	}
	if diagnostic == nil {
		t.Fatalf("diagnostics = %#v", report.Diagnostics)
	}
	if len(diagnostic.CommandPath) == 0 {
		t.Fatal("ambiguous command Diagnostic omitted CommandPath")
	}
	if diagnostic.Span == nil {
		t.Fatal("ambiguous command Diagnostic omitted Span")
	}
	if len(diagnostic.Suggestions) != 2 || !slices.Contains(diagnostic.Suggestions, "serve") || !slices.Contains(diagnostic.Suggestions, "service") {
		t.Fatalf("ambiguous command suggestions = %v, want exactly serve/service", diagnostic.Suggestions)
	}
	if diagnostic.CommandPath[len(diagnostic.CommandPath)-1] != "parent" || diagnostic.Span.Entry != 1 ||
		diagnostic.Span.Start.Offset != 0 || diagnostic.Span.End.Offset != len("ser") {
		t.Fatalf("ambiguity origin = path %v span %#v; want parent token 1 bytes [0,3)", diagnostic.CommandPath, diagnostic.Span)
	}
}

func TestActionCommandSettlesPotentialProviderCollision(t *testing.T) {
	t.Parallel()

	var calls atomic.Int32
	provide := func(_ context.Context, batch *cli.CommandBatch[struct{}]) error { //nolint:unparam // Required callback signature; this test intentionally exercises successful callbacks.
		calls.Add(1)
		batch.Command(cli.Command[struct{}]{
			Name: "help",
		})
		return nil
	}
	declare := func(root *cli.CommandBuilder[struct{}]) {
		root.Subcommands.CommandsFrom(provide)
	}
	definition := cli.Definition[struct{}]{
		Name:    "alienctl",
		Declare: declare,
	}
	app := clitest.Compile(t, definition)
	request := cli.InspectionRequest{
		Args: []string{"help"},
	}
	diagnostic := clitest.Diagnostic(cli.DiagnosticInvalidCommandBatch)

	clitest.Inspect(t.Context(), app, request).Require(t,
		clitest.InspectionRejected(),
		clitest.FailsWith(diagnostic.Present()),
	)
	if got := calls.Load(); got != 1 {
		t.Fatalf("help action provider calls = %d, want exactly 1", got)
	}
}

func TestArgumentHyphenOwnershipUsesCurrentPositionalPrefix(t *testing.T) {
	t.Parallel()
	type config struct{ Number int }
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Dialect.FlagOrder(cli.FlagOrderInterspersed)
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
				form.Literal("mode")
				form.Int(&form.Config.Number, "number").HyphenValues(cli.HyphenValueNegativeNumbers)
			})
		},
	}
	app := clitest.Compile(t, definition)
	request := cli.InspectionRequest{
		Args: []string{"mode", "-1"},
	}
	clitest.Inspect(t.Context(), app, request).Require(t,
		clitest.TokenAt(0).Role(cli.TokenRoleLiteral),
		clitest.TokenAt(1).Role(cli.TokenRolePositional),
	)
}

func TestFormLocalEndOfOptionsPreservesPerFormFlagWindow(t *testing.T) {
	t.Parallel()
	type config struct {
		Verbose bool
		Value   string
		Rest    []string
	}
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Dialect.FlagOrder(cli.FlagOrderInterspersed)
			root.Flags.Bool(&root.Config.Verbose).Long("verbose")
			rest := root.Values.Sequence(&root.Config.Rest, cli.Value.String())
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
				form.Literal("mode").EndOfOptions()
				form.Remainder(rest, "rest", cli.Count.ZeroOrMore())
			})
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
				form.Literal("mode")
				form.String(&form.Config.Value, "value")
			})
		},
	}
	app := clitest.Compile(t, definition)
	request := cli.InspectionRequest{
		Args: []string{"mode", "--verbose", "payload"},
	}
	clitest.Inspect(t.Context(), app, request).Require(t,
		clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticAmbiguousArgumentForm).Present()),
	)
}

func TestFormLocalEndOfOptionsPrunesStructurallyImpossibleOpenHistory(t *testing.T) {
	t.Parallel()
	type config struct {
		Prefix  []string
		Tail    string
		Verbose bool
	}
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Dialect.FlagOrder(cli.FlagOrderInterspersed)
			root.Flags.Bool(&root.Config.Verbose).Long("verbose")
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
				form.Strings(&form.Config.Prefix, "prefix", cli.Count.ZeroOrMore()).Greedy()
				form.Literal("stop").EndOfOptions()
				form.String(&form.Config.Tail, "tail")
			})
		},
	}
	app := clitest.Compile(t, definition)
	request := cli.InspectionRequest{
		Args: []string{"stop", "--verbose"},
	}
	clitest.Inspect(t.Context(), app, request).Require(t,
		clitest.TokenAt(0).Role(cli.TokenRoleEndOfOptions),
		clitest.TokenAt(1).Role(cli.TokenRolePositional),
	)
}

func TestFormLocalEndOfOptionsAppliesFormLocalPreferenceBeforeLexicalAction(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name       string
		greedy     bool
		flagRole   cli.TokenRole
		secondRole cli.TokenRole
	}{
		{
			name:       "greedy",
			greedy:     true,
			flagRole:   cli.TokenRoleFlag,
			secondRole: cli.TokenRoleEndOfOptions,
		},
		{
			name:       "minimal",
			flagRole:   cli.TokenRoleRemainder,
			secondRole: cli.TokenRoleRemainder,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			type config struct {
				Prefix  []string
				Rest    []string
				Verbose bool
			}
			definition := cli.Definition[config]{
				Name: "tool",
				Help: cli.HelpConfig{
					Disabled: true,
				},
				ShellCompletion: cli.ShellCompletion{
					Disabled: true,
				},
				Declare: func(root *cli.CommandBuilder[config]) {
					root.Dialect.FlagOrder(cli.FlagOrderInterspersed)
					root.Flags.Bool(&root.Config.Verbose).Long("verbose")
					rest := root.Values.Sequence(&root.Config.Rest, cli.Value.String())
					root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
						prefix := form.Strings(&form.Config.Prefix, "prefix", cli.Count.ZeroOrMore())
						if tc.greedy {
							prefix.Greedy()
						} else {
							prefix.Minimal()
						}
						form.Literal("stop").EndOfOptions()
						form.Remainder(rest, "rest", cli.Count.ZeroOrMore())
					})
				},
			}
			app := clitest.Compile(t, definition)
			request := cli.InspectionRequest{
				Args: []string{"stop", "--verbose", "stop"},
			}
			clitest.Inspect(t.Context(), app, request).Require(t,
				clitest.TokenAt(1).Role(tc.flagRole),
				clitest.TokenAt(2).Role(tc.secondRole),
			)
		})
	}
}

func TestBareImplicitFlagOccurrenceDoesNotConsumeFollowingPositional(t *testing.T) {
	t.Parallel()
	type config struct {
		Mode  string
		Value string
	}
	var observed config
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Flags.String(&root.Config.Mode).
				Long("mode").
				ImplicitValue("auto").
				ValueForms(cli.FlagValueFormAssigned)
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
				form.String(&form.Config.Value, "value")
			})
		},
		Run: func(_ context.Context, value *config) error {
			observed = *value
			return nil
		},
	}
	app := clitest.Compile(t, definition)
	runRequest := cli.RunRequest{
		Args: []string{"--mode", "payload"},
	}
	if err := app.Run(t.Context(), runRequest); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if observed.Mode != "auto" || observed.Value != "payload" {
		t.Fatalf("config = %#v, want mode auto and positional payload", observed)
	}
	inspectionRequest := cli.InspectionRequest{
		Args: []string{"--mode", "payload"},
	}
	clitest.Inspect(t.Context(), app, inspectionRequest).Require(t,
		clitest.TokenAt(0).Role(cli.TokenRoleFlag),
		clitest.TokenAt(1).Role(cli.TokenRolePositional),
	)

	// A separate explicit operand is ambiguous for a spelling with an
	// implicit value: the next token still belongs to positional grammar.
	clitest.CompileFails(t, cli.Definition[config]{
		Name: "invalid-implicit-form",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Flags.String(&root.Config.Mode).
				Long("mode").
				ImplicitValue("auto").
				ValueForms(cli.FlagValueFormSeparate)
		},
	}).Require(t, clitest.Diagnostic(cli.DiagnosticInvalidDeclaration).Present())
}

func TestFlagPlacementClosedAndTransferredRemainDistinct(t *testing.T) {
	t.Parallel()
	type config struct {
		Verbose bool
		First   string
		Second  string
	}
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Dialect.FlagOrder(cli.FlagOrderBeforeArguments)
			root.Flags.Bool(&root.Config.Verbose).Long("verbose")
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
				form.String(&form.Config.First, "first")
				form.String(&form.Config.Second, "second")
			})
		},
	}
	app := clitest.Compile(t, definition)
	misplacedRequest := cli.InspectionRequest{
		Args: []string{"first", "--verbose"},
	}
	clitest.Inspect(t.Context(), app, misplacedRequest).Require(t,
		clitest.InspectionRejected(),
		clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticMisplacedFlag).Present()),
	)
	transferredRequest := cli.InspectionRequest{
		Args: []string{"first", "--", "--verbose"},
	}
	clitest.Inspect(t.Context(), app, transferredRequest).Require(t,
		clitest.InspectionReady(),
		clitest.TokenAt(0).Role(cli.TokenRolePositional),
		clitest.TokenAt(1).Role(cli.TokenRoleEndOfOptions),
		clitest.TokenAt(2).Role(cli.TokenRolePositional),
	)
}

func TestGenericEndOfOptionsPersistsAcrossLaterChildSelection(t *testing.T) {
	t.Parallel()
	type childConfig struct{ Rest []string }
	definition := cli.Definition[struct{}]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			child := cli.Command[childConfig]{
				Name: "child",
				Declare: func(child *cli.CommandBuilder[childConfig]) {
					rest := child.Values.Sequence(&child.Config.Rest, cli.Value.String())
					child.Arguments.Form(func(form *cli.ArgumentFormBuilder[childConfig]) {
						form.PassThrough(rest, "rest", cli.Count.ZeroOrMore())
					})
				},
			}
			root.Subcommands.Command(child)
		},
	}
	app := clitest.Compile(t, definition)
	request := cli.InspectionRequest{
		Args: []string{"--", "child", "payload", "--verbose"},
	}
	clitest.Inspect(t.Context(), app, request).Require(t,
		clitest.InspectionReady(),
		clitest.SelectionPathExactly(clitest.RootCommand(), clitest.Command("child")),
		clitest.TokenAt(0).Role(cli.TokenRoleEndOfOptions),
		clitest.TokenAt(1).Role(cli.TokenRoleCommand),
		clitest.TokenAt(2).Role(cli.TokenRolePassThrough),
		clitest.TokenAt(3).Role(cli.TokenRolePassThrough),
	)
}

func TestCurrentPositionalHyphenPolicyControlsUnknownHyphenOwnership(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		policy cli.HyphenValueMode
		ready  bool
	}{
		{
			name:   "disallow",
			policy: cli.HyphenValueDisallow,
		},
		{
			name:   "allow",
			policy: cli.HyphenValueAllow,
			ready:  true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			type config struct{ Value string }
			definition := cli.Definition[config]{
				Name: "tool",
				Help: cli.HelpConfig{
					Disabled: true,
				},
				ShellCompletion: cli.ShellCompletion{
					Disabled: true,
				},
				Declare: func(root *cli.CommandBuilder[config]) {
					root.Dialect.FlagOrder(cli.FlagOrderInterspersed)
					root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
						form.Literal("mode")
						form.String(&form.Config.Value, "value").HyphenValues(tc.policy)
					})
				},
			}
			app := clitest.Compile(t, definition)
			request := cli.InspectionRequest{
				Args: []string{"mode", "-x"},
			}
			proof := clitest.Inspect(t.Context(), app, request)
			if tc.ready {
				proof.Require(t, clitest.InspectionReady(), clitest.TokenAt(1).Role(cli.TokenRolePositional))
				return
			}
			proof.Require(t,
				clitest.InspectionRejected(),
				clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticUnknownFlag).Present()),
			)
		})
	}
}

func TestRequiredFlagContributesStructuralOccurrenceMinimum(t *testing.T) {
	t.Parallel()
	t.Run("default-range", func(t *testing.T) {
		t.Parallel()
		type config = struct{ Required bool }
		definition := cli.Definition[config]{
			Name: "tool",
			Help: cli.HelpConfig{
				Disabled: true,
			},
			ShellCompletion: cli.ShellCompletion{
				Disabled: true,
			},
			Declare: func(root *cli.CommandBuilder[config]) {
				root.Flags.Bool(&root.Config.Required).Required().Long("required")
			},
		}
		app := clitest.Compile(t, definition)
		request := cli.InspectionRequest{}
		clitest.Inspect(t.Context(), app, request).Require(t,
			clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticRepeatedFlag).Present()),
		)
	})
	t.Run("explicit-zero-minimum-range", func(t *testing.T) {
		t.Parallel()
		type config = struct{ Required bool }
		definition := cli.Definition[config]{
			Name: "tool",
			Help: cli.HelpConfig{
				Disabled: true,
			},
			ShellCompletion: cli.ShellCompletion{
				Disabled: true,
			},
			Declare: func(root *cli.CommandBuilder[config]) {
				root.Flags.Bool(&root.Config.Required).
					Occurrences(cli.Count.AtMost(1)).
					Required().
					Long("required")
			},
		}
		app := clitest.Compile(t, definition)
		missingRequest := cli.InspectionRequest{}
		clitest.Inspect(t.Context(), app, missingRequest).Require(t,
			clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticRepeatedFlag).Present()),
		)
		presentRequest := cli.InspectionRequest{
			Args: []string{"--required"},
		}
		clitest.Inspect(t.Context(), app, presentRequest).Require(t,
			clitest.DiagnosticsExactly(),
		)
	})
	t.Run("zero-only-range-conflicts", func(t *testing.T) {
		t.Parallel()
		type config = struct{ Required bool }
		definition := cli.Definition[config]{
			Name: "tool",
			Declare: func(root *cli.CommandBuilder[config]) {
				root.Flags.Bool(&root.Config.Required).
					Occurrences(cli.Count.Exactly(0)).
					Required().
					Long("required")
			},
		}
		clitest.CompileFails(t, definition).Require(t, clitest.Diagnostic(cli.DiagnosticInvalidDeclaration).Present())
	})
}

func TestArgumentFormSelectionPrefersStructuralOwnerOverLexicalFailure(t *testing.T) {
	t.Parallel()
	t.Run("form-local-transfer", func(t *testing.T) {
		t.Parallel()
		type config = struct {
			Name string
			Rest []string
		}
		definition := cli.Definition[config]{
			Name: "tool",
			Help: cli.HelpConfig{
				Disabled: true,
			},
			ShellCompletion: cli.ShellCompletion{
				Disabled: true,
			},
			Declare: func(root *cli.CommandBuilder[config]) {
				root.Dialect.FlagOrder(cli.FlagOrderInterspersed)
				root.Dialect.EndOfOptions()
				name := root.Values.String(&root.Config.Name)
				rest := root.Values.Sequence(&root.Config.Rest, cli.Value.String())
				root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
					form.ValueFor(name, "name")
				})
				root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
					form.ValueFor(name, "name")
					form.Literal("--").EndOfOptions()
					form.PassThrough(rest, "rest", cli.Count.ZeroOrMore())
				})
			},
		}
		app := clitest.Compile(t, definition)
		longForm := clitest.RootCommand().ArgumentFormAt(1)
		clitest.Inspect(t.Context(), app, cli.InspectionRequest{
			Args: []string{"name", "--"},
		}).Require(t,
			clitest.InspectionReady(),
			longForm.Selected(),
			clitest.TokenAt(0).Role(cli.TokenRolePositional),
			clitest.TokenAt(1).Role(cli.TokenRoleEndOfOptions),
		)
		clitest.Inspect(t.Context(), app, cli.InspectionRequest{
			Args: []string{"name", "--", "--tail"},
		}).Require(t,
			clitest.InspectionReady(),
			longForm.Selected(),
			clitest.TokenAt(2).Role(cli.TokenRolePassThrough),
		)
	})
	for _, variant := range []struct {
		name      string
		remainder bool
		role      cli.TokenRole
	}{
		{
			name: "pass-through",
			role: cli.TokenRolePassThrough,
		},
		{
			name:      "remainder",
			remainder: true,
			role:      cli.TokenRoleRemainder,
		},
	} {
		t.Run(variant.name, func(t *testing.T) {
			t.Parallel()
			type config = struct {
				Name string
				Rest []string
			}
			definition := cli.Definition[config]{
				Name: "tool",
				Help: cli.HelpConfig{
					Disabled: true,
				},
				ShellCompletion: cli.ShellCompletion{
					Disabled: true,
				},
				Declare: func(root *cli.CommandBuilder[config]) {
					root.Dialect.FlagOrder(cli.FlagOrderInterspersed)
					name := root.Values.String(&root.Config.Name)
					rest := root.Values.Sequence(&root.Config.Rest, cli.Value.String())
					root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) { form.ValueFor(name, "name") })
					root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
						form.ValueFor(name, "name")
						if variant.remainder {
							form.Remainder(rest, "rest", cli.Count.OneOrMore())
						} else {
							form.PassThrough(rest, "rest", cli.Count.OneOrMore())
						}
					})
				},
			}
			app := clitest.Compile(t, definition)
			clitest.Inspect(t.Context(), app, cli.InspectionRequest{
				Args: []string{"name", "--tail"},
			}).Require(t,
				clitest.InspectionReady(),
				clitest.RootCommand().ArgumentFormAt(1).Selected(),
				clitest.TokenAt(1).Role(variant.role),
			)
		})
	}
	t.Run("hyphen-value", func(t *testing.T) {
		t.Parallel()
		type config = struct {
			Name string
			Tail string
		}
		definition := cli.Definition[config]{
			Name: "tool",
			Help: cli.HelpConfig{
				Disabled: true,
			},
			ShellCompletion: cli.ShellCompletion{
				Disabled: true,
			},
			Declare: func(root *cli.CommandBuilder[config]) {
				root.Dialect.FlagOrder(cli.FlagOrderInterspersed)
				name := root.Values.String(&root.Config.Name)
				tail := root.Values.String(&root.Config.Tail)
				root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
					form.ValueFor(name, "name")
				})
				root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
					form.ValueFor(name, "name")
					form.ValueFor(tail, "tail").HyphenValues(cli.HyphenValueAllow)
				})
			},
		}
		app := clitest.Compile(t, definition)
		clitest.Inspect(t.Context(), app, cli.InspectionRequest{
			Args: []string{"name", "--tail"},
		}).Require(t,
			clitest.InspectionReady(),
			clitest.RootCommand().ArgumentFormAt(1).Selected(),
			clitest.TokenAt(1).Role(cli.TokenRolePositional),
		)
	})
	t.Run("incomplete-structural-owner-keeps-unknown-flag", func(t *testing.T) {
		t.Parallel()
		type config = struct {
			Name   string
			First  string
			Second string
		}
		definition := cli.Definition[config]{
			Name: "tool",
			Declare: func(root *cli.CommandBuilder[config]) {
				root.Dialect.FlagOrder(cli.FlagOrderInterspersed)
				name := root.Values.String(&root.Config.Name)
				first := root.Values.String(&root.Config.First)
				second := root.Values.String(&root.Config.Second)
				root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
					form.ValueFor(name, "name")
				})
				root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
					form.ValueFor(name, "name")
					form.ValueFor(first, "first").HyphenValues(cli.HyphenValueAllow)
					form.ValueFor(second, "second")
				})
			},
		}
		app := clitest.Compile(t, definition)
		clitest.Inspect(t.Context(), app, cli.InspectionRequest{
			Args: []string{"name", "--tail"},
		}).Require(t,
			clitest.InspectionRejected(),
			clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticUnknownFlag).Present()),
		)
	})
	t.Run("known-flag-remains-genuine-ambiguity", func(t *testing.T) {
		t.Parallel()
		type config = struct {
			Verbose bool
			Value   string
			Rest    []string
		}
		definition := cli.Definition[config]{
			Name: "tool",
			Declare: func(root *cli.CommandBuilder[config]) {
				root.Dialect.FlagOrder(cli.FlagOrderInterspersed)
				root.Flags.Bool(&root.Config.Verbose).Long("verbose")
				rest := root.Values.Sequence(&root.Config.Rest, cli.Value.String())
				root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
					form.Literal("mode").EndOfOptions()
					form.Remainder(rest, "rest", cli.Count.ZeroOrMore())
				})
				root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
					form.Literal("mode")
					form.String(&form.Config.Value, "value")
				})
			},
		}
		app := clitest.Compile(t, definition)
		clitest.Inspect(t.Context(), app, cli.InspectionRequest{
			Args: []string{"mode", "--verbose", "payload"},
		}).Require(t,
			clitest.InspectionRejected(),
			clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticAmbiguousArgumentForm).Present()),
		)
	})
	t.Run("transferred-owner-over-misplaced-flag", func(t *testing.T) {
		t.Parallel()
		type config = struct {
			Name    string
			Rest    []string
			Verbose bool
		}
		definition := cli.Definition[config]{
			Name: "tool",
			Help: cli.HelpConfig{
				Disabled: true,
			},
			ShellCompletion: cli.ShellCompletion{
				Disabled: true,
			},
			Declare: func(root *cli.CommandBuilder[config]) {
				root.Dialect.FlagOrder(cli.FlagOrderBeforeArguments)
				root.Flags.Bool(&root.Config.Verbose).Long("verbose")
				name := root.Values.String(&root.Config.Name)
				rest := root.Values.Sequence(&root.Config.Rest, cli.Value.String())
				root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
					form.ValueFor(name, "name")
					form.Literal("stop")
				})
				root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
					form.ValueFor(name, "name")
					form.Literal("stop").EndOfOptions()
					form.Remainder(rest, "rest", cli.Count.OneOrMore())
				})
			},
		}
		app := clitest.Compile(t, definition)
		clitest.Inspect(t.Context(), app, cli.InspectionRequest{
			Args: []string{"name", "stop", "--verbose"},
		}).Require(t,
			clitest.InspectionReady(),
			clitest.RootCommand().ArgumentFormAt(1).Selected(),
			clitest.TokenAt(1).Role(cli.TokenRoleEndOfOptions),
			clitest.TokenAt(2).Role(cli.TokenRoleRemainder),
		)
	})
}

func TestGrammarProfileAuthoringRejectsNilCallbacks(t *testing.T) {
	t.Parallel()
	type config = authoringProfileConfig

	tests := []struct {
		name    string
		declare func(*cli.CommandBuilder[config])
	}{
		{
			name: "switch cases callback",
			declare: func(root *cli.CommandBuilder[config]) {
				profile := root.Values.String(&root.Config.Profile)
				root.Profiles.Switch(profile, nil)
			},
		},
		{
			name: "case declaration callback",
			declare: func(root *cli.CommandBuilder[config]) {
				profile := root.Values.String(&root.Config.Profile)
				root.Profiles.Switch(profile, func(cases *cli.GrammarProfileCases[config, string]) {
					cases.Case("broken", nil)
				})
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			clitest.CompileFails(t, cli.Definition[config]{
				Name:    "tool",
				Declare: test.declare,
			})
		})
	}
}

func TestIntrinsicHelpActionRespectsEndOfOptions(t *testing.T) {
	t.Parallel()

	type config struct{ Arg string }
	definition := cli.Definition[config]{
		Name: "tool",
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Dialect.FlagOrder(cli.FlagOrderBeforeArguments)
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
				form.String(&form.Config.Arg, "arg")
			})
		},
	}
	app := clitest.Compile(t, definition)
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{
		Args: []string{"--help"},
	}).Require(t,
		clitest.InvocationAction(cli.InvocationActionHelp).Selected(),
		clitest.TokenAt(0).Role(cli.TokenRoleAction),
	)
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{
		Args: []string{"--", "--help"},
	}).Require(t, clitest.TokenAt(1).Role(cli.TokenRolePositional))
}

func TestFlagTypedValueAndCompletionAcceptanceRemainAtomic(t *testing.T) {
	t.Parallel()
	type config struct{ Level int }
	domain := cli.Value.Domain(cli.Value.Assign[int](), func(values *cli.ValueDomainBuilder[int]) {
		values.Value("one", 7)
		values.Value("two", 42)
	})
	calls, observed := 0, 0
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Flags.Value(&root.Config.Level, domain).Long("level")
		},
		Run: func(_ context.Context, value *config) error {
			calls++
			observed = value.Level
			return nil
		},
	}
	app := clitest.Compile(t, definition)
	if err := app.Run(t.Context(), cli.RunRequest{Args: []string{"--level", "two"}}); err != nil {
		t.Fatalf("Run(--level two) error = %v", err)
	}
	if calls != 1 || observed != 42 {
		t.Fatalf("Run typed binding: calls=%d level=%d, want 1 and 42", calls, observed)
	}
	request := cli.CompletionRequest{
		Args:   []string{"--level", "t"},
		Cursor: cli.CompletionCursor{Argument: 1, Byte: 1},
	}
	completed, err := app.Complete(t.Context(), request)
	if err != nil {
		t.Fatalf("Complete(--level t) error = %v", err)
	}
	if len(completed.Items) != 1 || completed.Items[0].Value != "two" {
		t.Fatalf("domain completion items = %#v, want exact two candidate", completed.Items)
	}
	if calls != 1 {
		t.Fatalf("Complete invoked Run handler: calls=%d", calls)
	}
	clitest.CompileFails(t, cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			flag := root.Flags.Value(&root.Config.Level, domain)
			flag.Long("level")
			flag.CompleteBy(nil)
		},
	}).Require(t, clitest.Diagnostic(cli.DiagnosticInvalidDeclaration).Present())
}

func TestFoldNormalizationCollisionRejectsRegardlessOfOrder(t *testing.T) {
	t.Parallel()
	for _, names := range [][]string{{"Foo", "foo"}, {"foo", "Foo"}} {
		clitest.CompileFails(t, cli.Definition[struct{}]{
			Name: "tool",
			Declare: func(root *cli.CommandBuilder[struct{}]) {
				root.Dialect.CommandNormalization(cli.NameNormalizationASCIICaseFold)
				for _, name := range names {
					root.Subcommands.Command(cli.Command[struct{}]{Name: name})
				}
			},
		}).Require(t, clitest.DiagnosticsExactly(clitest.Diagnostic(cli.DiagnosticInvalidDeclaration)))
	}
	for _, names := range [][]string{{"Mode", "mode"}, {"mode", "Mode"}} {
		clitest.CompileFails(t, cli.Definition[struct{}]{
			Name: "tool",
			Declare: func(root *cli.CommandBuilder[struct{}]) {
				root.Dialect.FlagNormalization(cli.NameNormalizationASCIICaseFold)
				var values [2]string
				for index, name := range names {
					root.Flags.String(&values[index]).Long(name)
				}
			},
		}).Require(t, clitest.DiagnosticsExactly(clitest.Diagnostic(cli.DiagnosticInvalidDeclaration)))
	}
}

func TestDialectPropertiesInheritIndependently(t *testing.T) {
	t.Parallel()
	type config struct {
		A bool
		B bool
	}
	definition := cli.Definition[config]{
		Name: "dialect-inherit",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Dialect.FlagOrder(cli.FlagOrderInterspersed)
			root.Dialect.ShortFlagClustering(cli.ShortFlagClusteringEnabled)
			root.Subcommands.Command(cli.Command[config]{
				Name: "child",
				Declare: func(child *cli.CommandBuilder[config]) {
					child.Dialect.FlagOrder(cli.FlagOrderBeforeArguments)
				},
			})
		},
	}
	app := clitest.Compile(t, definition)
	schema := clitest.Schema(app).Schema()
	rootDialect := schema.Commands[schema.Root].Dialect
	if rootDialect == nil || rootDialect.FlagOrder != cli.FlagOrderInterspersed || rootDialect.ShortFlagClustering != cli.ShortFlagClusteringEnabled {
		t.Fatalf("root dialect = %#v", rootDialect)
	}
	var childID cli.CommandID
	for _, id := range schema.Commands[schema.Root].Children {
		if schema.Commands[id].Name == "child" {
			childID = id
		}
	}
	childDialect := schema.Commands[childID].Dialect
	if childDialect == nil || childDialect.FlagOrder != cli.FlagOrderBeforeArguments || childDialect.ShortFlagClustering != cli.ShortFlagClusteringEnabled {
		t.Fatalf("child dialect = %#v, want overridden FlagOrder with inherited clustering", childDialect)
	}
}

func TestSemanticallyEqualDialectsSharePublicBehavior(t *testing.T) {
	t.Parallel()
	type config struct{ Value string }
	definition := cli.Definition[config]{
		Name: "dialect-equality",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Dialect.FlagOrder(cli.FlagOrderInterspersed)
			root.Dialect.ShortFlagClustering(cli.ShortFlagClusteringEnabled)
			root.Subcommands.Command(cli.Command[config]{Name: "inherited"})
			root.Subcommands.Command(cli.Command[config]{
				Name: "explicit",
				Declare: func(child *cli.CommandBuilder[config]) {
					child.Dialect.FlagOrder(cli.FlagOrderInterspersed)
					child.Dialect.ShortFlagClustering(cli.ShortFlagClusteringEnabled)
				},
			})
		},
	}
	app := clitest.Compile(t, definition)
	schema := clitest.Schema(app).Schema()
	var inherited, explicit cli.CommandID
	for _, id := range schema.Commands[schema.Root].Children {
		switch schema.Commands[id].Name {
		case "inherited":
			inherited = id
		case "explicit":
			explicit = id
		}
	}
	if !reflect.DeepEqual(schema.Commands[inherited].Dialect, schema.Commands[explicit].Dialect) {
		t.Fatalf("equal dialects differ: inherited=%#v explicit=%#v", schema.Commands[inherited].Dialect, schema.Commands[explicit].Dialect)
	}
}

func TestProfileCaseMatchesCanonicalAliasSelector(t *testing.T) {
	t.Parallel()
	type config struct {
		Profile string
		Alpha   string
		Beta    string
	}
	aCalls, bCalls := 0, 0
	definition := cli.Definition[config]{
		Name: "profile-alias",
		Help: cli.HelpConfig{Disabled: true},
		Declare: func(root *cli.CommandBuilder[config]) {
			var canonical cli.DomainValueDeclaration[string]
			domain := cli.Value.Domain(cli.Value.Assign[string](), func(builder *cli.ValueDomainBuilder[string]) {
				canonical = builder.Value("a", "a")
				builder.Alias("A", canonical)
				builder.Value("b", "b")
			})
			profile := root.Values.Value(&root.Config.Profile, domain)
			root.Values.Default(profile, "a")
			root.Flags.ValueFor(profile).Occurrences(cli.Count.Optional()).Long("profile")
			root.Profiles.Switch(profile, func(cases *cli.GrammarProfileCases[config, string]) {
				cases.Case("a", func(active *cli.CommandBuilder[config]) {
					active.Values.ComputedDefault(active.Values.String(&active.Config.Alpha),
						cli.Value.ComputedBy(func(context.Context, *config, cli.Dependencies) (string, error) {
							aCalls++
							return "alpha", nil
						}))
				})
				cases.Case("b", func(active *cli.CommandBuilder[config]) {
					active.Values.ComputedDefault(active.Values.String(&active.Config.Beta),
						cli.Value.ComputedBy(func(context.Context, *config, cli.Dependencies) (string, error) {
							bCalls++
							return "beta", nil
						}))
				})
			})
		},
	}
	app := clitest.Compile(t, definition)
	inspection, err := app.Inspect(t.Context(), cli.InspectionRequest{Args: []string{"--profile", "A"}})
	if err != nil || inspection.Status != cli.InspectionStatusReady {
		t.Fatalf("Inspect() status=%v err=%v", inspection.Status, err)
	}
	if aCalls != 1 || bCalls != 0 {
		t.Fatalf("alias selector profile callbacks a=%d b=%d, want 1/0", aCalls, bCalls)
	}
}

func TestBoundedStructuralViolationRejectsWithoutProofBudget(t *testing.T) {
	t.Parallel()
	declare := func(root *cli.CommandBuilder[struct{}]) {
		for i := range 128 {
			root.Subcommands.Command(cli.Command[struct{}]{Name: fmt.Sprintf("command-%03d", i)})
		}
		root.Subcommands.Command(cli.Command[struct{}]{Name: "command-064"})
	}
	clitest.CompileFails(t, cli.Definition[struct{}]{
		Name:    "bounded-structural-collision",
		Declare: declare,
	}).Require(t, clitest.Diagnostic(cli.DiagnosticInvalidDeclaration).Present())
}

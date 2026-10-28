package conformance

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

var _ = errors.Is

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
	app := clitest.Compile(t, cli.Definition[config]{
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
	})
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
	app := clitest.Compile(t, cli.Definition[config]{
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
	})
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
	if len(diagnostic.Suggestions) < 2 {
		t.Fatalf("ambiguous command suggestions = %v, want candidates/source spellings", diagnostic.Suggestions)
	}
}

func TestActionCommandSettlesPotentialProviderCollision(t *testing.T) {
	t.Parallel()

	var calls atomic.Int32
	provide := func(_ context.Context, batch *cli.CommandBatch[struct{}]) error {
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
	if calls.Load() == 0 {
		t.Fatal("help action command was recognized without settling potentially colliding command provider")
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
	t.Run("pass-through", func(t *testing.T) {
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
				root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
					form.ValueFor(name, "name")
				})
				root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
					form.ValueFor(name, "name")
					form.PassThrough(rest, "rest", cli.Count.OneOrMore())
				})
			},
		}
		app := clitest.Compile(t, definition)
		clitest.Inspect(t.Context(), app, cli.InspectionRequest{
			Args: []string{"name", "--tail"},
		}).Require(t,
			clitest.InspectionReady(),
			clitest.RootCommand().ArgumentFormAt(1).Selected(),
			clitest.TokenAt(1).Role(cli.TokenRolePassThrough),
		)
	})
	t.Run("remainder", func(t *testing.T) {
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
				root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
					form.ValueFor(name, "name")
				})
				root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
					form.ValueFor(name, "name")
					form.Remainder(rest, "rest", cli.Count.OneOrMore())
				})
			},
		}
		app := clitest.Compile(t, definition)
		clitest.Inspect(t.Context(), app, cli.InspectionRequest{
			Args: []string{"name", "--tail"},
		}).Require(t,
			clitest.InspectionReady(),
			clitest.RootCommand().ArgumentFormAt(1).Selected(),
			clitest.TokenAt(1).Role(cli.TokenRoleRemainder),
		)
	})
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

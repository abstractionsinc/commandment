package conformance

import (
	"context"
	"errors"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func valueMustCompilePublic[C any](t testing.TB, definition cli.Definition[C]) cli.Application {
	t.Helper()
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatalf("Compile() error = %v", err)
	}
	return app
}

type valueBaseDerivedDomainConfig struct{ Base, Derived, Domain string }

type valueElementsWholeEntriesWholeMapConfig struct {
	Elements, Whole   []string
	Entries, WholeMap map[string]string
}

type valueBuiltinCustomConfig struct {
	Builtin string
	Custom  string
}

type valueABCConfig struct {
	A string
	B int
	C bool
}

type valueGoodConfig struct{ Good string }

type valueValuesArgConfig struct {
	Values []string
	Arg    int
}

type valueValueConfig struct{ Value int }

type valueRequiredResolvedConfig struct {
	Required string
	Resolved int
}

type valueModeConfig struct{ Mode string }

type valueStringConfig struct{ Value string }

func TestDirectFlagAndArgumentValueAuthoringCreatesCanonicalDestinations(t *testing.T) {
	t.Parallel()
	type config struct {
		Environment string
		Port        int
		Mode        string
	}
	environment := cli.Value.Domain(cli.Value.Assign[string](), func(values *cli.ValueDomainBuilder[string]) {
		values.Value("prod", "production")
	})
	mode := cli.Value.Domain(cli.Value.Assign[string](), func(values *cli.ValueDomainBuilder[string]) {
		values.Value("safe", "safe")
		values.Value("fast", "fast")
	})
	definition := cli.Definition[config]{
		Name: "direct-values",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Flags.Value(&root.Config.Mode, mode).Long("mode")
			root.Arguments.Value(&root.Config.Environment, "environment", environment)
			root.Arguments.Int(&root.Config.Port, "port")
		},
	}
	app := clitest.Compile(t, definition)
	root := clitest.RootCommand()
	flag := root.Flag("--mode")
	form := root.ArgumentFormAt(0)
	clitest.Schema(app).Require(t,
		root.FlagsExactly(flag),
		root.ValuesExactly(flag.Value(), root.Argument("environment").Value(), root.Argument("port").Value()),
		root.ArgumentFormsExactly(form),
		form.TermsExactly(root.Argument("environment"), root.Argument("port")),
	)
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{
		Args: []string{"--mode", "fast", "prod", "8080"},
	}).Require(t,
		flag.Value().Resolved(),
		flag.Value().Text("fast"),
		root.Argument("environment").Value().Resolved(),
		root.Argument("environment").Value().Text("prod"),
		root.Argument("port").Value().Resolved(),
		root.Argument("port").Value().Text("8080"),
	)
}

func TestArgumentScalarValueSplitSupportsExplicitFormAndExistingDestination(t *testing.T) {
	t.Parallel()
	type config = valueModeConfig
	modeLanguage := cli.Value.Domain(cli.Value.Assign[string](), func(values *cli.ValueDomainBuilder[string]) {
		values.Value("safe", "safe")
		values.Value("fast", "fast")
	})

	t.Run("explicit form direct value", func(t *testing.T) {
		t.Parallel()
		definition := cli.Definition[config]{
			Name: "explicit-value",
			Help: cli.HelpConfig{
				Disabled: true,
			},
			Declare: func(root *cli.CommandBuilder[config]) {
				root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
					form.Value(&form.Config.Mode, "mode", modeLanguage)
				})
			},
		}
		app := clitest.Compile(t, definition)
		clitest.Inspect(t.Context(), app, cli.InspectionRequest{
			Args: []string{"fast"},
		}).Require(t,
			clitest.RootCommand().Argument("mode").Value().Resolved(),
			clitest.RootCommand().Argument("mode").Value().Text("fast"),
		)
	})

	t.Run("implicit form existing destination", func(t *testing.T) {
		t.Parallel()
		definition := cli.Definition[config]{
			Name: "implicit-value-for",
			Help: cli.HelpConfig{
				Disabled: true,
			},
			Declare: func(root *cli.CommandBuilder[config]) {
				mode := root.Values.Value(&root.Config.Mode, modeLanguage)
				root.Arguments.ValueFor(mode, "mode")
			},
		}
		app := clitest.Compile(t, definition)
		clitest.Inspect(t.Context(), app, cli.InspectionRequest{
			Args: []string{"safe"},
		}).Require(t,
			clitest.RootCommand().Argument("mode").Value().Resolved(),
			clitest.RootCommand().Argument("mode").Value().Text("safe"),
		)
	})
}

func TestRootCommandDialectInitialUsesAuthoritativeBaseValues(t *testing.T) {
	t.Parallel()
	definition := cli.Definition[struct{}]{
		Name: "dialect-defaults",
	}
	app := clitest.Compile(t, definition)
	expected := cli.CommandDialect{
		FlagOrder:            cli.FlagOrderBeforeArguments,
		ShortFlagClustering:  cli.ShortFlagClusteringDisabled,
		FlagMatching:         cli.NameMatchingExact,
		CommandMatching:      cli.NameMatchingExact,
		FlagNormalization:    cli.NameNormalizationExact,
		CommandNormalization: cli.NameNormalizationExact,
		DashlessFlags:        cli.DashlessFlagModeDisabled,
		EndOfOptions:         []string{"--"},
		ResponseFiles:        false,
	}
	proof := clitest.Schema(app)
	proof.Require(t, clitest.RootCommand().EffectiveDialect(expected))
	schema := proof.Schema()
	dialect := schema.Commands[schema.Root].Dialect
	if dialect == nil {
		t.Fatal("root dialect = nil")
	}
	dialect.EndOfOptions[0] = "mutated"
	clitest.Schema(app).Require(t, clitest.RootCommand().EffectiveDialect(expected))
}

func TestAuthoringAcceptanceRetainsExecutableAndFiniteDomainValue(t *testing.T) {
	t.Parallel()
	type config = valueBaseDerivedDomainConfig
	definition := cli.Definition[config]{
		Name: "domain",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			base := root.Values.String(&root.Config.Base)
			root.Values.Default(base, "base")
			root.Values.Derive(
				&root.Config.Derived,
				cli.Value.ComputedBy(func(_ context.Context, _ *config, deps cli.Dependencies) (string, error) {
					v, _ := deps.Get(base)
					return v + "-derived", nil
				}).From(base),
			)
			domain := cli.Value.Domain(cli.Value.Assign[string](), func(builder *cli.ValueDomainBuilder[string]) {
				canonical := builder.Value("canonical", "typed")
				builder.Alias("alias", canonical)
			})
			d := root.Values.Value(&root.Config.Domain, domain)
			root.Flags.ValueFor(d).Long("domain")
		},
	}
	app := clitest.Compile(t, definition)
	domain := clitest.RootCommand().Flag("--domain").Value().Domain(cli.ValueDomainUseDestination)
	clitest.Schema(app).Require(t,
		domain.EntriesExactly(domain.Entry("canonical"), domain.Entry("alias")),
		domain.Entry("alias").Canonical(domain.Entry("canonical")),
	)
	baseValue := clitest.RootCommand().ValueAt(0)
	derivedValue := clitest.RootCommand().ValueAt(1)
	domainValue := clitest.RootCommand().Flag("--domain").Value()
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{
		Args: []string{"--domain", "alias"},
	}).Require(t,
		baseValue.Resolved(), baseValue.Text("base"),
		derivedValue.Resolved(), derivedValue.NoRepresentation(),
		domainValue.Resolved(), domainValue.Text("canonical"),
	)
}

func TestCountRangeConstructionPreservesNormalizedBounds(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		count    cli.CountRange
		min, max int
		bounded  bool
	}{
		{
			name:    "exact",
			count:   cli.Count.Exactly(2),
			min:     2,
			max:     2,
			bounded: true,
		},
		{
			name:    "between",
			count:   cli.Count.Between(1, 3),
			min:     1,
			max:     3,
			bounded: true,
		},
		{
			name:    "at least",
			count:   cli.Count.AtLeast(2),
			min:     2,
			max:     0,
			bounded: false,
		},
		{
			name:    "at most",
			count:   cli.Count.AtMost(4),
			min:     0,
			max:     4,
			bounded: true,
		},
		{
			name:    "optional",
			count:   cli.Count.Optional(),
			min:     0,
			max:     1,
			bounded: true,
		},
		{
			name:    "one or more",
			count:   cli.Count.OneOrMore(),
			min:     1,
			max:     0,
			bounded: false,
		},
		{
			name:    "zero or more",
			count:   cli.Count.ZeroOrMore(),
			min:     0,
			max:     0,
			bounded: false,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if tc.count.Minimum() != tc.min {
				t.Fatalf("minimum=%d want %d", tc.count.Minimum(), tc.min)
			}
			maximum, ok := tc.count.Maximum()
			if ok != tc.bounded || (ok && maximum != tc.max) {
				t.Fatalf("maximum=%d,%v want %d,%v", maximum, ok, tc.max, tc.bounded)
			}
		})
	}
	invalid := []cli.CountRange{
		cli.Count.Exactly(-1),
		cli.Count.Between(-1, 1),
		cli.Count.AtMost(-1),
		cli.Count.Between(3, 2),
	}
	for i, count := range invalid {
		definition := cli.Definition[struct{ Values []string }]{
			Name: "bad-count",
			Declare: func(root *cli.CommandBuilder[struct{ Values []string }]) {
				root.Arguments.Form(func(form *cli.ArgumentFormBuilder[struct{ Values []string }]) {
					form.Strings(&form.Config.Values, "value", count)
				})
			},
		}
		_, err := cli.Compile(definition)
		if err == nil {
			t.Fatalf("invalid count[%d] compiled", i)
		}
	}
}

func TestEnvironmentDelimiterOptionsRetainContributionGranularity(t *testing.T) {
	t.Parallel()
	type config = valueElementsWholeEntriesWholeMapConfig
	definition := cli.Definition[config]{
		Name: "env-granularity",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			e := root.Values.Sequence(&root.Config.Elements, cli.Value.String())
			w := root.Values.Sequence(&root.Config.Whole, cli.Value.String())
			ke := root.Values.Keyed(&root.Config.Entries, cli.Value.Keyed(cli.Value.String(), cli.Value.String()))
			kw := root.Values.Keyed(&root.Config.WholeMap, cli.Value.Keyed(cli.Value.String(), cli.Value.String()))
			root.Values.Environment(e, "ELEMENTS").Elements(",")
			root.Values.Environment(w, "WHOLE").WholeSequence(",")
			root.Values.Environment(ke, "ENTRIES").KeyedEntries(";")
			root.Values.Environment(kw, "WHOLE_MAP").WholeKeyed(";")
		},
	}
	app := clitest.Compile(t, definition)
	request := cli.InspectionRequest{
		Env: cli.Env{
			{
				Name:  "ELEMENTS",
				Value: "a,b",
			},
			{
				Name:  "WHOLE",
				Value: "c,d",
			},
			{
				Name:  "ENTRIES",
				Value: "x=1;y=2",
			},
			{
				Name:  "WHOLE_MAP",
				Value: "m=3;n=4",
			},
		},
	}
	clitest.Inspect(t.Context(), app, request).Require(t,
		clitest.RootCommand().Environment("ELEMENTS").Value().CandidateAt(0).ElementCount(2),
		clitest.RootCommand().Environment("WHOLE").Value().CandidateAt(0).ElementCount(2),
		clitest.RootCommand().Environment("ENTRIES").Value().CandidatesExactly(
			clitest.RootCommand().Environment("ENTRIES").Value().CandidateAt(0),
			clitest.RootCommand().Environment("ENTRIES").Value().CandidateAt(1),
		),
		clitest.RootCommand().Environment("ENTRIES").Value().CandidateAt(0).EntryCount(1),
		clitest.RootCommand().Environment("ENTRIES").Value().CandidateAt(1).EntryCount(1),
		clitest.RootCommand().Environment("WHOLE_MAP").Value().CandidateAt(0).EntryCount(2),
	)
	definitionUnderTest := cli.Definition[struct{ V []string }]{
		Name: "bad-delimiter",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[struct{ V []string }]) {
			d := root.Values.Sequence(&root.Config.V, cli.Value.String())
			root.Values.Environment(d, "V").Elements("")
		},
	}
	clitest.CompileFails(t, definitionUnderTest).Require(t, clitest.Diagnostic(cli.DiagnosticInvalidDeclaration).Present())
}

func TestSourceOptionsRetainExactDeclaredMetadata(t *testing.T) {
	t.Parallel()
	type config = valueModeConfig
	sources := []cli.SourceOption{
		cli.Source.Key("logical-key"),
		cli.Source.Location("config/tool.args"),
		cli.Source.Text("--mode=fast"),
		cli.Source.Sensitive(),
	}
	definition := cli.Definition[config]{
		Name: "sources",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Flags.String(&root.Config.Mode).Long("mode").FixedValue("fast", sources...).Sensitive()
			sources[0] = cli.Source.Key("mutated")
			sources[1] = cli.Source.Location("mutated")
			sources[2] = cli.Source.Text("mutated")
		},
	}
	app := clitest.Compile(t, definition)
	fixed := clitest.RootCommand().Flag("--mode").Spelling("--mode").FixedValue()
	clitest.Schema(app).Require(t,
		fixed.Sensitive(),
		fixed.Redacted(),
	)
	mode := clitest.RootCommand().Flag("--mode").Value()
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{
		Args: []string{"--mode"},
	}).Require(t,
		mode.Resolved(),
		mode.Redacted(),
	)
}

func TestValueLanguageNormalizationAcceptsOnlyExactCommittedForms(t *testing.T) {
	t.Parallel()
	type config = valueBuiltinCustomConfig
	valid := cli.ValueCodec[string]{
		Name:     "custom",
		Parse:    func(s string) (string, error) { return s, nil },
		Format:   func(s string) string { return s },
		Snapshot: cli.Value.Assign[string](),
	}
	definition := cli.Definition[config]{
		Name: "languages",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Values.String(&root.Config.Builtin)
			root.Values.Value(&root.Config.Custom, valid)
		},
	}
	_ = clitest.Compile(t, definition)
	invalid := []cli.ValueCodec[string]{
		{
			Name:   "",
			Parse:  valid.Parse,
			Format: valid.Format,
		},
		{
			Name:   "x",
			Format: valid.Format,
		},
		{
			Name:  "x",
			Parse: valid.Parse,
		},
	}
	for _, codec := range invalid {
		clitest.CompileFails(t, cli.Definition[config]{
			Name: "invalid-language",
			Declare: func(root *cli.CommandBuilder[config]) {
				root.Values.Value(&root.Config.Custom, codec)
			},
		}).Require(t, clitest.Diagnostic(cli.DiagnosticInvalidDeclaration).Present())
	}
}

func TestValueDomainBuildsOneImmutableStateWithExactAliasTargets(t *testing.T) {
	t.Parallel()
	type config = valueStringConfig
	definition := cli.Definition[config]{
		Name: "domain",
		Declare: func(root *cli.CommandBuilder[config]) {
			domain := cli.Value.Domain(cli.Value.Assign[string](), func(builder *cli.ValueDomainBuilder[string]) {
				canonical := builder.Value("canonical", "typed")
				builder.Alias("alias", canonical)
			})
			root.Values.Value(&root.Config.Value, domain)
		},
	}
	app := clitest.Compile(t, definition)
	domain := clitest.RootCommand().ValueAt(0).Domain(cli.ValueDomainUseDestination)
	clitest.Schema(app).Require(t,
		domain.EntriesExactly(domain.Entry("canonical"), domain.Entry("alias")),
		domain.Entry("alias").Canonical(domain.Entry("canonical")),
	)
}

func TestValueDomainRetainsInvalidStateIssuesForCommitValidation(t *testing.T) {
	t.Parallel()
	type config = valueStringConfig
	cases := []func(*cli.ValueDomainBuilder[string]){
		func(b *cli.ValueDomainBuilder[string]) { b.Value("", "x") },
		func(b *cli.ValueDomainBuilder[string]) { b.Value("same", "a"); b.Value("same", "b") },
		func(b *cli.ValueDomainBuilder[string]) { b.Alias("alias", cli.DomainValueDeclaration[string]{}) },
	}
	for _, declare := range cases {
		clitest.CompileFails(t, cli.Definition[config]{
			Name: "bad-domain",
			Declare: func(root *cli.CommandBuilder[config]) {
				domain := cli.Value.Domain(cli.Value.Assign[string](), declare)
				root.Values.Value(&root.Config.Value, domain)
			},
		}).Require(t, clitest.Diagnostic(cli.DiagnosticInvalidDeclaration).Present())
	}
}

func TestValueDomainPropagatesCallbackPanicAndStillExpiresRetainedBuilder(t *testing.T) {
	t.Parallel()
	panicValue := errors.New("domain panic")
	func() {
		defer func() {
			recovered, ok := recover().(error)
			if !ok || !errors.Is(recovered, panicValue) {
				t.Fatalf("panic not preserved: %v", recovered)
			}
		}()
		definition := cli.Definition[struct{ V string }]{
			Name: "panic-domain",
			Declare: func(_ *cli.CommandBuilder[struct{ V string }]) {
				_ = cli.Value.Domain(cli.Value.Assign[string](), func(*cli.ValueDomainBuilder[string]) { panic(panicValue) })
			},
		}
		_, _ = cli.Compile(definition)
	}()
	var retained *cli.ValueDomainBuilder[string]
	definition := cli.Definition[struct{ V string }]{
		Name: "domain-expiry",
		Declare: func(root *cli.CommandBuilder[struct{ V string }]) {
			domain := cli.Value.Domain(cli.Value.Assign[string](), func(b *cli.ValueDomainBuilder[string]) { retained = b; b.Value("x", "x") })
			root.Values.Value(&root.Config.V, domain)
		},
	}
	_, err := cli.Compile(definition)
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	panicked := false
	func() { defer func() { panicked = recover() != nil }(); retained.Value("late", "late") }()
	if !panicked {
		t.Fatal("retained domain builder remained usable")
	}
}

func TestAuthoringTransactionStagesDestinationsInCallOrder(t *testing.T) {
	t.Parallel()
	type config = valueABCConfig
	definition := cli.Definition[config]{
		Name: "value-order",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			a := root.Values.String(&root.Config.A)
			root.Values.Default(a, "first")
			root.Flags.ValueFor(a).Long("a")
			b := root.Values.Int(&root.Config.B)
			root.Values.Default(b, 2)
			root.Flags.ValueFor(b).Long("b")
			c := root.Values.Bool(&root.Config.C)
			root.Values.Default(c, true)
			root.Flags.ValueFor(c).Long("c")
		},
	}
	app := clitest.Compile(t, definition)
	root := clitest.RootCommand()
	text := root.Flag("--a").Value()
	integer := root.Flag("--b").Value()
	boolean := root.Flag("--c").Value()
	clitest.Schema(app).Require(t,
		root.ValuesExactly(root.ValueAt(0), root.ValueAt(1), root.ValueAt(2)),
		text.Kind(cli.ValueDestinationScalar),
		text.Type(cli.ValueType{
			Kind: cli.ValueKindString,
		}),
		text.StaticDefault().Scalar().Text("first"),
		integer.Kind(cli.ValueDestinationScalar),
		integer.Type(cli.ValueType{
			Kind: cli.ValueKindInt,
		}),
		integer.StaticDefault().Scalar().Text("2"),
		boolean.Kind(cli.ValueDestinationScalar),
		boolean.Type(cli.ValueType{
			Kind: cli.ValueKindBool,
		}),
		boolean.StaticDefault().Scalar().Text("true"),
	)
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{}).Require(t,
		text.Text("first"),
		integer.Text("2"),
		boolean.Text("true"),
	)
}

func TestAuthoringTransactionRetainedBuilderExpiresWithOwningCallback(t *testing.T) {
	t.Parallel()
	type config = valueStringConfig
	var retained *cli.Values[config]
	definition := cli.Definition[config]{
		Name: "builder-expiry",
		Declare: func(root *cli.CommandBuilder[config]) {
			retained = &root.Values
			root.Values.String(&root.Config.Value)
		},
	}
	_, err := cli.Compile(definition)
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	panicked := false
	func() { defer func() { panicked = recover() != nil }(); retained.String(&retained.Config.Value) }()
	if !panicked {
		t.Fatal("retained values builder remained usable")
	}
}

func TestDestinationOptionalRetainsExactDestinationRelationship(t *testing.T) {
	t.Parallel()
	type config = valueStringConfig
	definition := cli.Definition[config]{
		Name: "optional-dependency",
		Declare: func(root *cli.CommandBuilder[config]) {
			d := root.Values.String(&root.Config.Value)
			root.Subcommands.CommandsFrom(
				func(context.Context, *cli.CommandBatch[config]) error { return nil },
				d.OptionalDependency(),
			)
		},
	}
	app := clitest.Compile(t, definition)
	clitest.Schema(app).Require(t,
		clitest.RootCommand().ProviderAt(0).DependenciesExactly(clitest.RootCommand().ValueAt(0)),
	)
}

func TestAuthoringTransactionRejectsInvalidDestinationAtomically(t *testing.T) {
	t.Parallel()
	type config = valueGoodConfig
	clitest.CompileFails(t, cli.Definition[config]{
		Name: "bad-destination",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Values.String(&root.Config.Good)
			root.Values.String(nil)
		},
	}).Require(t, clitest.Diagnostic(cli.DiagnosticInvalidDeclaration).Present())
}

func TestAuthoringValueAndGrammarOptionsRetainExactArguments(t *testing.T) {
	t.Parallel()
	type config = valueValuesArgConfig
	definition := cli.Definition[config]{
		Name: "options",
		Declare: func(root *cli.CommandBuilder[config]) {
			d := root.Values.Sequence(&root.Config.Values, cli.Value.String())
			root.Flags.Sequence(d).Occurrences(cli.Count.Between(1, 3)).ValuesPerOccurrence(cli.Count.Exactly(2)).DelimitedBy(",").TerminatedBy(";").HyphenValues(cli.HyphenValueAllow).Placement(cli.FlagPlacementSubtree).ValueName("PATH").Description("desc").
				Long("path")
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
				form.Int(
					&form.Config.Arg,
					"arg",
				).HyphenValues(cli.HyphenValueNegativeNumbers).Description("argument")
			})
		},
	}
	app := clitest.Compile(t, definition)
	flag := clitest.RootCommand().Flag("--path")
	arg := clitest.RootCommand().Argument("arg")
	clitest.Schema(app).Require(t,
		flag.Occurrences(cli.Count.Between(1, 3)),
		flag.ValuesPerOccurrence(cli.Count.Exactly(2)),
		flag.Placement(cli.FlagPlacementSubtree),
		flag.ValueName("PATH"),
		flag.Description("desc"),
		arg.HyphenValues(cli.HyphenValueNegativeNumbers),
		arg.Description("argument"),
	)
}

func TestContributionPreservesValueOmissionAndMalformedZeroAsDistinctStates(t *testing.T) {
	t.Parallel()
	type config = valueValueConfig

	definition := cli.Definition[config]{
		Name: "contributed",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Values.OptionalDerive(
				&root.Config.Value,
				cli.Value.OptionallyComputedBy(
					func(context.Context, *config, cli.Dependencies) (cli.ValueContribution[int], error) {
						return cli.ContributeValue(0), nil
					},
				),
			)
		},
	}
	contributed := clitest.Compile(t, definition)
	clitest.Inspect(t.Context(), contributed, cli.InspectionRequest{}).Require(t,
		clitest.RootCommand().ValueAt(0).State(cli.ResolutionStateResolved),
	)

	definitionUnderTest := cli.Definition[config]{
		Name: "omitted",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Values.OptionalDerive(
				&root.Config.Value,
				cli.Value.OptionallyComputedBy(
					func(context.Context, *config, cli.Dependencies) (cli.ValueContribution[int], error) {
						return cli.OmitValue[int](), nil
					},
				),
			)
		},
	}
	omitted := clitest.Compile(t, definitionUnderTest)
	clitest.Inspect(t.Context(), omitted, cli.InspectionRequest{}).Require(t,
		clitest.RootCommand().ValueAt(0).State(cli.ResolutionStateAbsent),
	)

	definitionUnderTest2 := cli.Definition[config]{
		Name: "malformed",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Values.OptionalDerive(
				&root.Config.Value,
				cli.Value.OptionallyComputedBy(
					func(context.Context, *config, cli.Dependencies) (cli.ValueContribution[int], error) {
						return cli.ValueContribution[int]{}, nil
					},
				),
			)
		},
	}
	malformed := clitest.Compile(t, definitionUnderTest2)
	clitest.Inspect(t.Context(), malformed, cli.InspectionRequest{}).Require(t,
		clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticValueComputationFailure).Present()),
	)
}

func TestValueDirectiveRejectsForeignDestinationAtomically(t *testing.T) {
	t.Parallel()
	type config = valueStringConfig
	var foreign cli.Destination[config, string]
	definition := cli.Definition[config]{
		Name: "owner",
		Declare: func(root *cli.CommandBuilder[config]) {
			foreign = root.Values.String(&root.Config.Value)
		},
	}
	_ = clitest.Compile(t, definition)
	clitest.CompileFails(t, cli.Definition[config]{
		Name: "foreign",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Values.Default(foreign, "x")
		},
	}).Require(t, clitest.Diagnostic(cli.DiagnosticInvalidDeclaration).Present())
}

func TestResolvedFactDeclarationUsesDestinationContractDirectly(t *testing.T) {
	t.Parallel()
	type config = valueRequiredResolvedConfig
	definition := cli.Definition[config]{
		Name: "facts",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Facts.Require(&root.Config.Required)
			resolved := root.Facts.Resolve(
				&root.Config.Resolved,
				func(context.Context, *config, cli.Dependencies) (int, error) { return 1, nil },
			)
			root.VisibleWhen(root.When.Resolved(resolved))
			root.Rule.Equal(resolved, 1)
			_ = resolved.Destination()
		},
	}
	app := clitest.Compile(t, definition)
	root := clitest.RootCommand()
	resolved := root.FactAt(1).Value()
	condition := root.ConditionAt(0)
	rule := root.RuleAt(0)
	clitest.Schema(app).Require(t,
		root.FactsExactly(root.FactAt(0), root.FactAt(1)),
		root.ConditionsExactly(condition),
		condition.Effect(cli.ConditionEffectVisibility),
		condition.Expression().Destination(resolved),
		root.RulesExactly(rule),
		rule.Kind(cli.RuleEqual),
		rule.SubjectsExactly(resolved),
	)
}

func TestDialectDirectivesStageExplicitResolvedInputsWithoutChoosingRootDefaults(t *testing.T) {
	t.Parallel()
	tokens := []string{"--", "---"}
	app := valueMustCompilePublic(t, cli.Definition[struct{}]{
		Name: "dialect",
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			root.Dialect.FlagOrder(cli.FlagOrderInterspersed)
			root.Dialect.ShortFlagClustering(cli.ShortFlagClusteringEnabled)
			root.Dialect.FlagMatching(cli.NameMatchingUniquePrefix)
			root.Dialect.CommandMatching(cli.NameMatchingExact)
			root.Dialect.FlagNormalization(cli.NameNormalizationASCIICaseFold)
			root.Dialect.CommandNormalization(cli.NameNormalizationExact)
			root.Dialect.DashlessFlags(cli.DashlessFlagModeInitialCluster)
			root.Dialect.EndOfOptions(tokens...)
			root.Dialect.ResponseFiles(true)
			root.Dialect.DefaultFlagPlacement(cli.FlagPlacementSubtree)
			tokens[0] = "mutated"
		},
	})
	clitest.Schema(app).Require(t, clitest.RootCommand().EffectiveDialect(cli.CommandDialect{
		FlagOrder:            cli.FlagOrderInterspersed,
		ShortFlagClustering:  cli.ShortFlagClusteringEnabled,
		FlagMatching:         cli.NameMatchingUniquePrefix,
		CommandMatching:      cli.NameMatchingExact,
		FlagNormalization:    cli.NameNormalizationASCIICaseFold,
		CommandNormalization: cli.NameNormalizationExact,
		DashlessFlags:        cli.DashlessFlagModeInitialCluster,
		EndOfOptions:         []string{"--", "---"},
		ResponseFiles:        true,
	}))
}

func TestDialectDirectiveRejectsUnknownEnumeratedValue(t *testing.T) {
	t.Parallel()
	clitest.CompileFails(t, cli.Definition[struct{}]{
		Name: "bad-dialect",
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			root.Dialect.FlagOrder(cli.FlagOrderUnknown)
		},
	}).Require(t, clitest.Diagnostic(cli.DiagnosticInvalidDeclaration).Present())
}

// Two fields of the same Go type and flag spelling in disjoint command
// declaration scopes are distinct destinations. Neither reflection type nor
// spelling text may substitute for public destination identity.
func TestSameTypedCommandLocalDestinationsKeepIndependentIDs(t *testing.T) {
	t.Parallel()
	type rootConfig struct{ Mode string }
	type childConfig struct{ Mode string }
	definition := cli.Definition[rootConfig]{
		Name:            "tool",
		Help:            cli.HelpConfig{Disabled: true},
		ShellCompletion: cli.ShellCompletion{Disabled: true},
		Declare: func(root *cli.CommandBuilder[rootConfig]) {
			root.Flags.String(&root.Config.Mode).Long("mode")
			root.Subcommands.Command(cli.Command[childConfig]{
				Name: "child",
				Declare: func(child *cli.CommandBuilder[childConfig]) {
					child.Flags.String(&child.Config.Mode).Long("mode")
				},
			})
		},
	}
	app := clitest.Compile(t, definition)
	schema := app.Schema()
	root := schema.Commands[schema.Root]
	if len(root.Values) != 1 || len(root.Children) != 1 {
		t.Fatalf("root value/children = %v/%v, want one each", root.Values, root.Children)
	}
	child := schema.Commands[root.Children[0]]
	if child.Name != "child" || len(child.Values) != 1 {
		t.Fatalf("child = %#v, want one local destination", child)
	}
	rootID, childID := root.Values[0], child.Values[0]
	if rootID == 0 || childID == 0 || rootID == childID || len(schema.Values) != 2 {
		t.Fatalf("public destination identities root=%v child=%v values=%#v, want distinct nonzero pair", rootID, childID, schema.Values)
	}
	clitest.Schema(app).Require(t,
		clitest.RootCommand().ValuesExactly(clitest.RootCommand().Flag("--mode").Value()),
		clitest.Command("child").ValuesExactly(clitest.Command("child").Flag("--mode").Value()),
	)
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{
		Args: []string{"--mode", "parent", "child", "--mode", "descendant"},
	}).Require(t,
		clitest.InspectionReady(),
		clitest.SelectionPathExactly(clitest.RootCommand(), clitest.Command("child")),
		clitest.RootCommand().Flag("--mode").Value().Text("parent"),
		clitest.Command("child").Flag("--mode").Value().Text("descendant"),
	)
}

func TestEnvironmentReplacementPreservesTypedSameConfigRelationship(t *testing.T) {
	t.Parallel()
	type config struct{ Legacy, Current string }
	definition := cli.Definition[config]{
		Name:    "environment-replacement",
		Release: cli.Release.Ordered("2", "1", "2"),
		Declare: func(root *cli.CommandBuilder[config]) {
			old := root.Values.Environment(root.Values.String(&root.Config.Legacy), "OLD_VALUE").
				Release(cli.ReleaseLifecycle{DeprecatedIn: "2"})
			newer := root.Values.Environment(root.Values.String(&root.Config.Current), "NEW_VALUE").
				Release(cli.ReleaseLifecycle{IntroducedIn: "1"})
			old.ReplacedBy(newer)
		},
	}
	app := clitest.Compile(t, definition)
	clitest.Schema(app).Require(t,
		clitest.RootCommand().Environment("OLD_VALUE").ReplacedBy(clitest.RootCommand().Environment("NEW_VALUE")),
	)
}

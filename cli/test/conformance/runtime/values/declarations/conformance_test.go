package conformance

import (
	"context"
	"errors"
	"math"
	"strconv"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

type authoringSourceNameArgumentFactItemsLabelsWholeConfig struct {
	Name     string
	Argument string
	Fact     string
	Items    []string
	Labels   map[string]string
	Whole    map[string]string
}

func declareAuthoringSourceFixture(root *cli.CommandBuilder[authoringSourceNameArgumentFactItemsLabelsWholeConfig]) {
	name := root.Values.String(&root.Config.Name).Sensitive()
	root.Values.Default(name, "guest").Sensitive()
	root.Flags.ValueFor(name).
		Long("name").
		FixedValue("fixed", cli.Source.Key("default"), cli.Source.Location("built-in"), cli.Source.Text("default source"), cli.Source.Sensitive()).
		Sensitive()
	root.Values.Environment(name, "TOOL_NAME").Sensitive()
	items := root.Values.Sequence(&root.Config.Items, cli.Value.String())
	root.Values.Environment(items, "TOOL_ITEMS").WholeSequence(",")
	labels := root.Values.Keyed(&root.Config.Labels, cli.Value.Keyed(cli.Value.String(), cli.Value.String()))
	root.Values.EnvironmentPrefix(labels, "TOOL_")
	whole := root.Values.Keyed(&root.Config.Whole, cli.Value.Keyed(cli.Value.String(), cli.Value.String()))
	root.Values.Environment(whole, "TOOL_WHOLE").WholeKeyed(";")
	root.Arguments.String(&root.Config.Argument, "argument").Sensitive()
	root.Facts.Require(&root.Config.Fact).Sensitive()
}

func TestAuthoringSourceOwnerMethodsPreserveAuthoringSemantics(t *testing.T) {
	t.Parallel()
	type config = authoringSourceNameArgumentFactItemsLabelsWholeConfig
	definition := cli.Definition[config]{
		Name:    "tool",
		Declare: declareAuthoringSourceFixture,
	}
	app := clitest.Compile(t, definition)
	clitest.Schema(app).Require(t, clitest.RootCommand().Exists())
}

func TestSourceOptionPreservesProducerMetadataValidation(t *testing.T) {
	t.Parallel()
	type config = authoringSourceNameArgumentFactItemsLabelsWholeConfig
	clitest.CompileFails(t, cli.Definition[config]{
		Name: "bad",
		Declare: func(root *cli.CommandBuilder[config]) {
			value := root.Values.String(&root.Config.Name)
			var invalid cli.SourceOption
			root.Flags.ValueFor(value).Long("value").FixedValue("x", invalid)
		},
	})
}

func valueMustCompilePublic[C any](t testing.TB, definition cli.Definition[C]) cli.Application {
	t.Helper()
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatalf("Compile() error = %v", err)
	}
	return app
}

type valueEnvironmentPortConfig struct {
	Environment string
	Port        int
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

func TestArgumentsDirectImplicitFormAndCustomValue(t *testing.T) {
	t.Parallel()
	type config = valueEnvironmentPortConfig
	environment := cli.Value.Domain(cli.Value.Assign[string](), func(values *cli.ValueDomainBuilder[string]) {
		values.Value("prod", "production")
	})
	definition := cli.Definition[config]{
		Name: "direct-arguments",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Arguments.Value(&root.Config.Environment, "environment", environment)
			root.Arguments.Int(&root.Config.Port, "port")
		},
	}
	app := clitest.Compile(t, definition)
	form := clitest.RootCommand().ArgumentFormAt(0)
	clitest.Schema(app).Require(t,
		clitest.RootCommand().ArgumentFormsExactly(form),
		form.TermsExactly(clitest.RootCommand().Argument("environment"), clitest.RootCommand().Argument("port")),
	)
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{
		Args: []string{"prod", "8080"},
	}).Require(t,
		clitest.RootCommand().Argument("environment").Value().Resolved(),
		clitest.RootCommand().Argument("environment").Value().Text("prod"),
		clitest.RootCommand().Argument("port").Value().Resolved(),
		clitest.RootCommand().Argument("port").Value().Text("8080"),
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
	proof := clitest.Schema(app)
	proof.Require(t, fixed.Sensitive(), fixed.Redacted())
	for id, spelling := range proof.Schema().FlagSpellings {
		if literal := spelling.Spelling.FixedValue; literal != nil && literal.Scalar != nil && literal.Redacted && literal.Scalar.Text != "" {
			t.Errorf("spelling %v published redacted fixed text", id)
		}
	}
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

func TestFlagsDirectCustomValueCreatesCanonicalDestination(t *testing.T) {
	t.Parallel()
	type config = valueModeConfig
	mode := cli.Value.Domain(cli.Value.Assign[string](), func(values *cli.ValueDomainBuilder[string]) {
		values.Value("safe", "safe")
		values.Value("fast", "fast")
	})
	definition := cli.Definition[config]{
		Name: "direct-flag",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Flags.Value(&root.Config.Mode, mode).Long("mode")
		},
	}
	app := clitest.Compile(t, definition)
	flag := clitest.RootCommand().Flag("--mode")
	clitest.Schema(app).Require(t,
		clitest.RootCommand().FlagsExactly(flag),
		clitest.RootCommand().ValuesExactly(flag.Value()),
	)
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{
		Args: []string{"--mode", "fast"},
	}).Require(t,
		flag.Value().Resolved(),
		flag.Value().Text("fast"),
	)
}

func TestKeyedBatchRejectsNonReflexiveComparableKey(t *testing.T) {
	t.Parallel()
	type config struct{ Labels map[float64]string }
	nanCodec := cli.ValueCodec[float64]{
		Name:     "nan-key",
		Parse:    func(string) (float64, error) { return math.NaN(), nil },
		Format:   func(value float64) string { return strconv.FormatFloat(value, 'g', -1, 64) },
		Snapshot: cli.Value.Assign[float64](),
	}
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			labels := root.Values.Keyed(&root.Config.Labels, cli.Value.Keyed(nanCodec, cli.Value.String()))
			root.Flags.Keyed(labels).Long("label")
		},
	}
	app := clitest.Compile(t, definition)
	value := clitest.RootCommand().Flag("--label").Value()
	candidate := value.CandidateAt(0)
	diagnostic := clitest.Diagnostic(cli.DiagnosticInvalidValue)
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{
		Args: []string{"--label", "nan=x"},
	}).Require(t,
		clitest.InspectionRejected(),
		clitest.FailsWith(diagnostic.Present()),
		value.Failed(),
		value.CandidatesExactly(candidate),
		candidate.Disposition(cli.ValueCandidateDispositionRejected),
	)
}

func TestSourceOptionRejectsInvalidProducerMetadata(t *testing.T) {
	t.Parallel()
	type config struct{ Name string }
	clitest.CompileFails(t, cli.Definition[config]{
		Name: "bad",
		Declare: func(root *cli.CommandBuilder[config]) {
			value := root.Values.String(&root.Config.Name)
			var invalid cli.SourceOption
			root.Flags.ValueFor(value).Long("value").FixedValue("x", invalid)
		},
	}).Require(t, clitest.Diagnostic(cli.DiagnosticInvalidDeclaration).Present())
}

func TestDerivedDependencyValidationRejectsInvalidGraph(t *testing.T) {
	t.Parallel()
	type config struct{ A, B string }
	derive := func(_ context.Context, _ *config, deps cli.Dependencies, source cli.Destination[config, string]) (string, error) {
		value, ok := deps.Get(source)
		if !ok {
			return "", errors.New("missing declared source")
		}
		return value + ":derived", nil
	}
	// The same two destinations form an admitted acyclic graph when only B
	// depends on A. A second reverse edge must not be silently ignored.
	definition := cli.Definition[config]{Name: "acyclic", Declare: func(root *cli.CommandBuilder[config]) {
		a := root.Values.String(&root.Config.A)
		b := root.Values.String(&root.Config.B)
		root.Values.Default(a, "base")
		root.Values.ComputedDefault(b, cli.Value.ComputedBy(func(ctx context.Context, c *config, d cli.Dependencies) (string, error) { return derive(ctx, c, d, a) }).From(a))
	}, Run: func(context.Context, *config) error { return nil }}
	valid := clitest.Compile(t, definition)
	clitest.Inspect(t.Context(), valid, cli.InspectionRequest{}).Require(t,
		clitest.InspectionReady(), clitest.RootCommand().ValueAt(1).Text("base:derived"),
	)
	clitest.CompileFails(t, cli.Definition[config]{Name: "cyclic", Declare: func(root *cli.CommandBuilder[config]) {
		a := root.Values.String(&root.Config.A)
		b := root.Values.String(&root.Config.B)
		root.Values.ComputedDefault(a, cli.Value.ComputedBy(func(ctx context.Context, c *config, d cli.Dependencies) (string, error) { return derive(ctx, c, d, b) }).From(b))
		root.Values.ComputedDefault(b, cli.Value.ComputedBy(func(ctx context.Context, c *config, d cli.Dependencies) (string, error) { return derive(ctx, c, d, a) }).From(a))
	}}).Require(t, clitest.Diagnostic(cli.DiagnosticInvalidDeclaration).Present())
}

func TestDefaultSupplyLoadAndResolvedFactFluentFormsForward(t *testing.T) {
	t.Parallel()
	type config struct{ Value, Source, Fact, Derived string }
	var value cli.Destination[config, string]
	var handlerValue string
	definition := cli.Definition[config]{
		Name: "supply-fluent-forwarding",
		Declare: func(root *cli.CommandBuilder[config]) {
			value = root.Values.String(&root.Config.Value)
			root.Flags.ValueFor(value).Long("value")
			source := root.Values.String(&root.Config.Source)
			root.Flags.ValueFor(source).Long("source")
			resolved := root.Facts.Resolve(&root.Config.Fact, func(context.Context, *config, cli.Dependencies) (string, error) {
				return "fact", nil
			}).Sensitive().From(source.OptionalDependency())
			derived := root.Values.String(&root.Config.Derived)
			root.Flags.ValueFor(derived).Long("derived")
			root.Values.ComputedDefault(derived, cli.Value.ComputedBy(
				func(_ context.Context, _ *config, dependencies cli.Dependencies) (string, error) {
					fact, ok := dependencies.Get(resolved.Destination())
					if !ok {
						return "missing", nil
					}
					return fact, nil
				},
			).From(resolved.OptionalDependency()))
		},
		Run: func(_ context.Context, value *config) error {
			handlerValue = value.Value
			return nil
		},
	}
	app := clitest.Compile(t, definition)
	defaults := []cli.DefaultProvider{cli.DefaultsFor[config](func(_ context.Context, supply *cli.DefaultSupply[config]) error {
		supply.Load(value, func(context.Context) (string, error) { return "loaded", nil })
		return nil
	})}
	if err := app.Run(t.Context(), cli.RunRequest{Defaults: defaults}); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if handlerValue != "loaded" {
		t.Fatalf("DefaultSupply.Load value = %q, want loaded", handlerValue)
	}
}

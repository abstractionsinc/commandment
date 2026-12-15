package conformance

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

type inspectionVerboseConfig struct{ Verbose int }

type inspectionSecretConfig struct{ Secret string }

type inspectionTenantConfig struct{ Tenant string }

type inspectionLabelsConfig2 struct{ Labels map[string]string }

type inspectionNameConfig struct{ Name string }

type inspectionConfig struct{}

type inspectionCountConfig struct{ Count int }

type inspectionTagsConfig struct{ Tags []string }

type inspectionLabelsConfig struct{ Labels map[string]int }

func TestInspectionProjectsSuccessfulResponseIncludeWithoutFlatteningItsLexicalFact(t *testing.T) {
	t.Parallel()
	type config = inspectionConfig
	loads := 0
	definition := cli.Definition[config]{
		Name:    "commandment",
		Declare: func(root *cli.CommandBuilder[config]) { root.Dialect.ResponseFiles(true) },
		Run:     func(context.Context, *config) error { return nil },
	}
	app := clitest.Compile(t, definition)
	token := clitest.TokenAt(0)
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{
		Args: []string{"@empty"},
		ResponseFiles: cli.ResponseFileAccess{
			Load: func(_ context.Context, request cli.ResponseFileRequest) (cli.ResponseFile, error) {
				loads++
				file := cli.ResponseFile{
					Key:      request.Path,
					Revision: cli.Revision("r1"),
					Location: "virtual:" + request.Path,
					Content:  nil,
				}
				return file, nil
			},
		},
	}).Require(t, clitest.InspectionReady(), token.Role(cli.TokenRoleResponseFile), token.Text("@empty"), token.Origin().Present(), token.Origin().Source().Present())
	if loads != 1 {
		t.Fatalf("response loads = %d, want 1", loads)
	}
}

func TestInspectionProjectsResolvedExplicitScalarCandidate(t *testing.T) {
	t.Parallel()
	type config = inspectionNameConfig
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) { root.Flags.String(&root.Config.Name).Long("name") },
	}
	app := clitest.Compile(t, definition)
	root := clitest.RootCommand()
	flag := root.Flag("--name")
	value := flag.Value()
	candidate := value.CandidateAt(0)
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{
		Args: []string{"--name", "alice"},
	}).Require(t,
		clitest.InspectionReady(),
		value.Resolved(), value.Text("alice"), value.CandidatesExactly(candidate), value.ContributorsExactly(candidate),
		candidate.Disposition(cli.ValueCandidateDispositionEffective),
		candidate.Contribution(cli.ValueCandidateContributionWhole),
		candidate.Declaration(flag.Spelling("--name")), candidate.InputText("alice"), candidate.Text("alice"),
	)
}

func TestInspectionResolvesEnvironmentCandidate(t *testing.T) {
	t.Parallel()
	type config = inspectionNameConfig
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			name := root.Values.String(&root.Config.Name)
			root.Values.Environment(name, "TOOL_NAME")
		},
	}
	app := clitest.Compile(t, definition)
	root := clitest.RootCommand()
	env := root.Environment("TOOL_NAME")
	value := env.Value()
	candidate := value.CandidateAt(0)
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{
		Env: cli.Env{{
			Name:  "TOOL_NAME",
			Value: "from-env",
		}},
	}).Require(t,
		clitest.InspectionReady(),
		value.Resolved(),
		value.Text("from-env"), value.CandidatesExactly(candidate), value.ContributorsExactly(candidate),
		candidate.Disposition(cli.ValueCandidateDispositionEffective), candidate.Declaration(env),
	)
}

func TestInspectionSkipsSuppressedComputedDefaultWithoutCallingIt(t *testing.T) {
	t.Parallel()
	type config = inspectionNameConfig
	calls := 0
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			name := root.Values.String(&root.Config.Name)
			root.Flags.ValueFor(name).Long("name")
			root.Values.ComputedDefault(
				name,
				cli.Value.ComputedBy(
					func(context.Context, *config, cli.Dependencies) (string, error) { calls++; return "computed", nil },
				),
			)
		},
	}
	app := clitest.Compile(t, definition)
	value := clitest.RootCommand().Flag("--name").Value()
	explicit, computed := value.ProducerAt(0), value.ProducerAt(1)
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{
		Args: []string{"--name", "explicit"},
	}).Require(t,
		clitest.InspectionReady(), value.Resolved(), value.Text("explicit"), value.ProducersExactly(explicit, computed),
		explicit.Kind(cli.ValueProducerKindFlag), explicit.Outcome(cli.ValueProducerOutcomeContributed),
		computed.Kind(cli.ValueProducerKindComputedDefault), computed.Outcome(cli.ValueProducerOutcomeSkipped),
	)
	if calls != 0 {
		t.Fatalf("computed default calls = %d, want 0", calls)
	}
}

func TestInspectionOptionalComputedDefaultOmissionFallsThroughStaticDefault(t *testing.T) {
	t.Parallel()
	type config = inspectionNameConfig
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			name := root.Values.String(&root.Config.Name)
			root.Values.OptionalComputedDefault(
				name,
				cli.Value.OptionallyComputedBy(
					func(context.Context, *config, cli.Dependencies) (cli.ValueContribution[string], error) {
						return cli.OmitValue[string](), nil
					},
				),
			)
			root.Values.Default(name, "static")
		},
	}
	app := clitest.Compile(t, definition)
	value := clitest.RootCommand().ValueAt(0)
	p0, p1 := value.ProducerAt(0), value.ProducerAt(1)
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{}).Require(t,
		clitest.InspectionReady(), value.Resolved(), value.Text("static"), value.ProducersExactly(p0, p1),
		p0.Kind(cli.ValueProducerKindComputedDefault),
		p0.Outcome(cli.ValueProducerOutcomeOmitted),
		p1.Kind(cli.ValueProducerKindStaticDefault), p1.Outcome(cli.ValueProducerOutcomeContributed),
	)

	// A resolved optional input can contribute a computed value; the authored
	// static fallback must not replace it. This remains a separate fixture
	// from the original unconditional-omission witness above.
	t.Run("computed contribution suppresses static fallback", func(t *testing.T) {
		t.Parallel()
		type computedConfig struct {
			Source string
			Name   string
		}
		calls := 0
		definition := cli.Definition[computedConfig]{
			Name: "tool",
			Help: cli.HelpConfig{Disabled: true},
			Declare: func(root *cli.CommandBuilder[computedConfig]) {
				source := root.Values.String(&root.Config.Source)
				root.Flags.ValueFor(source).Long("source")
				name := root.Values.String(&root.Config.Name)
				root.Values.OptionalComputedDefault(name,
					cli.Value.OptionallyComputedBy(func(_ context.Context, _ *computedConfig, deps cli.Dependencies) (cli.ValueContribution[string], error) {
						calls++
						v, ok := deps.Get(source)
						if !ok {
							return cli.OmitValue[string](), nil
						}
						return cli.ContributeValue("computed:" + v), nil
					}).From(source.OptionalDependency()),
				)
				root.Values.Default(name, "static")
			},
		}
		app := clitest.Compile(t, definition)
		name := clitest.RootCommand().ValueAt(1)
		computed, static := name.ProducerAt(0), name.ProducerAt(1)
		clitest.Inspect(t.Context(), app, cli.InspectionRequest{}).Require(t,
			clitest.InspectionReady(), name.Resolved(), name.Text("static"),
			name.ProducersExactly(computed, static),
			computed.Kind(cli.ValueProducerKindComputedDefault), computed.Outcome(cli.ValueProducerOutcomeOmitted),
			static.Kind(cli.ValueProducerKindStaticDefault), static.Outcome(cli.ValueProducerOutcomeContributed),
		)
		clitest.Inspect(t.Context(), app, cli.InspectionRequest{Args: []string{"--source", "present"}}).Require(t,
			clitest.InspectionReady(), name.Resolved(), name.Text("computed:present"),
			name.ProducersExactly(computed, static),
			computed.Kind(cli.ValueProducerKindComputedDefault), computed.Outcome(cli.ValueProducerOutcomeContributed),
			// The authored static-default candidate is contributed, but it must
			// remain suppressed while the computed value is effective.
			static.Kind(cli.ValueProducerKindStaticDefault), static.Outcome(cli.ValueProducerOutcomeContributed),
		)
		if calls != 2 {
			t.Fatalf("optional computed default calls = %d, want 2", calls)
		}
	})
}

func TestInspectionComputedDefaultFailureBlocksStaticFallback(t *testing.T) {
	t.Parallel()

	type failedConfig struct{ Name string }
	cause := errors.New("computed default failure")
	definition := cli.Definition[failedConfig]{
		Name: "tool",
		Help: cli.HelpConfig{Disabled: true},
		Declare: func(root *cli.CommandBuilder[failedConfig]) {
			name := root.Values.String(&root.Config.Name)
			root.Values.OptionalComputedDefault(name,
				cli.Value.OptionallyComputedBy(func(context.Context, *failedConfig, cli.Dependencies) (cli.ValueContribution[string], error) {
					return cli.OmitValue[string](), cause
				}),
			)
			root.Values.Default(name, "static")
		},
	}
	app := clitest.Compile(t, definition)
	name := clitest.RootCommand().ValueAt(0)
	computed, static := name.ProducerAt(0), name.ProducerAt(1)
	proof := clitest.Inspect(t.Context(), app, cli.InspectionRequest{})
	_, err := proof.Inspection()
	if !errors.Is(err, cause) {
		t.Fatalf("Inspect() error = %v, want original computed-default cause", err)
	}
	proof.Require(t,
		clitest.InspectionRejected(),
		clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticValueComputationFailure).Present()),
		name.Failed(),
		computed.Outcome(cli.ValueProducerOutcomeFailed),
		// A preauthored static candidate may exist even though failure
		// prevents it from becoming the effective fallback.
		static.Outcome(cli.ValueProducerOutcomeContributed),
	)
}

func TestInspectionShortCountClusterUsesIndependentTokensAndOneCandidate(t *testing.T) {
	t.Parallel()
	type config = inspectionVerboseConfig
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Dialect.ShortFlagClustering(cli.ShortFlagClusteringEnabled)
			root.Flags.Count(&root.Config.Verbose).Occurrences(cli.Count.ZeroOrMore()).Short('v')
		},
	}
	app := clitest.Compile(t, definition)
	root := clitest.RootCommand()
	flag := root.Flag("-v")
	value := flag.Value()
	candidate := value.CandidateAt(0)
	expectations := make([]clitest.InspectionExpectation, 0, 17)
	expectations = append(expectations,
		clitest.InspectionReady(),
		value.Resolved(),
		value.Text("3"),
		value.CandidatesExactly(candidate),
		value.ContributorsExactly(candidate),
		candidate.Disposition(cli.ValueCandidateDispositionEffective),
		candidate.Text("3"),
		candidate.Declaration(flag),
	)
	for i := range 3 {
		token := clitest.TokenAt(i)
		expectations = append(expectations, token.Role(cli.TokenRoleFlag), token.OccurrenceIndex(i), token.Text("-v"))
	}
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{
		Args: []string{"-vvv"},
	}).Require(t, expectations...)
}

func TestInspectionRedactsSensitiveValueAndCandidateInput(t *testing.T) {
	t.Parallel()
	type config = inspectionSecretConfig
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			secret := root.Values.String(&root.Config.Secret).Sensitive()
			root.Flags.ValueFor(secret).Long("secret").Sensitive()
		},
	}
	app := clitest.Compile(t, definition)
	value := clitest.RootCommand().Flag("--secret").Value()
	candidate := value.CandidateAt(0)
	request := cli.InspectionRequest{
		Args: []string{"--secret", "classified"},
	}
	proof := clitest.Inspect(t.Context(), app, request)
	proof.Require(t,
		clitest.InspectionReady(), value.Sensitive(), value.Redacted(), value.CandidatesExactly(candidate),
		candidate.Sensitive(), candidate.InputRedacted(), candidate.Redacted(),
	)
	inspection, err := proof.Inspection()
	if err != nil {
		t.Fatal(err)
	}
	for _, observed := range inspection.ValueCandidates {
		if observed.Sensitive && observed.Input != nil && observed.Input.Redacted && observed.Input.Text != "" {
			t.Fatal("sensitive candidate input was published")
		}
	}
}

func TestInspectionReturnsPartialValueGraphWithInvalidInputDiagnostic(t *testing.T) {
	t.Parallel()
	type config = inspectionCountConfig
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) { root.Flags.Int(&root.Config.Count).Long("count") },
	}
	app := clitest.Compile(t, definition)
	value := clitest.RootCommand().Flag("--count").Value()
	candidate := value.CandidateAt(0)
	diagnostic := clitest.Diagnostic(cli.DiagnosticInvalidValue)
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{
		Args: []string{"--count", "not-an-int"},
	}).Require(t,
		clitest.InspectionRejected(), clitest.FailsWith(diagnostic.Present()), clitest.DiagnosticsExactly(diagnostic),
		value.Failed(),
		value.CandidatesExactly(candidate), candidate.Disposition(cli.ValueCandidateDispositionRejected),
		value.DiagnosticsExactly(diagnostic), candidate.DiagnosticsExactly(diagnostic),
	)
}

func TestInspectionResolvesInvocationDefaultThroughOrdinaryCandidateModel(t *testing.T) {
	t.Parallel()
	type config = inspectionNameConfig
	var name cli.Destination[config, string]
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) { name = root.Values.String(&root.Config.Name) },
	}
	app := clitest.Compile(t, definition)
	value := clitest.RootCommand().ValueAt(0)
	candidate := value.CandidateAt(0)
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{
		Defaults: []cli.DefaultProvider{
			cli.DefaultsFor[config](func(_ context.Context, supply *cli.DefaultSupply[config]) error {
				supply.Set(name, "from-invocation")
				return nil
			}),
		},
	}).Require(t,
		clitest.InspectionReady(),
		value.Resolved(),
		value.Text("from-invocation"), value.CandidatesExactly(candidate), value.ContributorsExactly(candidate),
		candidate.Disposition(cli.ValueCandidateDispositionEffective), candidate.Text("from-invocation"),
	)
}

func TestInspectionSuppliedFactSuppressesResolvedFact(t *testing.T) {
	t.Parallel()
	type config = inspectionTenantConfig
	var tenant cli.Destination[config, string]
	resolverCalls := 0
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			tenant = root.Facts.Resolve(
				&root.Config.Tenant,
				func(context.Context, *config, cli.Dependencies) (string, error) {
					resolverCalls++
					return "resolved", nil
				},
			).Destination()
		},
	}
	app := clitest.Compile(t, definition)
	value := clitest.RootCommand().FactAt(0).Value()
	effective := value.ContributorAt(0)
	supplied, resolved := value.ProducerAt(0), value.ProducerAt(1)
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{
		Facts: []cli.FactProvider{
			cli.FactsFor[config](func(_ context.Context, supply *cli.FactSupply[config]) error {
				supply.Set(tenant, "supplied")
				return nil
			}),
		},
	}).Require(t,
		clitest.InspectionReady(),
		value.Resolved(),
		value.NoRepresentation(),
		value.ProducersExactly(supplied, resolved),
		value.CandidatesExactly(effective), value.ContributorsExactly(effective),
		effective.Disposition(cli.ValueCandidateDispositionEffective),
		effective.ProducedBy(supplied), supplied.Kind(cli.ValueProducerKindSuppliedFact),
		supplied.Outcome(cli.ValueProducerOutcomeContributed),
		resolved.Kind(cli.ValueProducerKindResolvedFact),
		resolved.Outcome(cli.ValueProducerOutcomeSkipped),
	)
	if resolverCalls != 0 {
		t.Fatalf("resolved fact called despite supplied fact: %d", resolverCalls)
	}
}

func TestInspectionEnvironmentEmptySequenceAdaptersPreserveWholeVersusSegment(t *testing.T) {
	t.Parallel()
	t.Run("elements empty is no effect", func(t *testing.T) {
		t.Parallel()
		type config = inspectionTagsConfig
		definition := cli.Definition[config]{
			Name: "tool",
			Help: cli.HelpConfig{
				Disabled: true,
			},
			Declare: func(root *cli.CommandBuilder[config]) {
				tags := root.Values.Sequence(&root.Config.Tags, cli.Value.String())
				root.Values.Environment(tags, "TOOL_TAGS").Elements(",")
				root.Values.Default(tags, []string{"fallback"})
			},
		}
		app := clitest.Compile(t, definition)
		envDecl := clitest.RootCommand().Environment("TOOL_TAGS")
		value := envDecl.Value()
		env, fallback := value.CandidateAt(0), value.CandidateAt(1)
		clitest.Inspect(t.Context(), app, cli.InspectionRequest{
			Env: cli.Env{{
				Name:  "TOOL_TAGS",
				Value: "",
			}},
		}).Require(t,
			clitest.InspectionReady(),
			value.Resolved(),
			value.CandidatesExactly(env, fallback),
			value.ContributorsExactly(fallback), value.ElementsExactly(fallback.ElementAt(0)),
			env.Declaration(envDecl),
			env.Contribution(cli.ValueCandidateContributionSequenceSegment),
			env.Disposition(cli.ValueCandidateDispositionNoEffect), env.ElementCount(0),
			fallback.Disposition(cli.ValueCandidateDispositionEffective),
			fallback.ElementCount(1), fallback.ElementAt(0).Text("fallback"),
		)
	})

	t.Run("whole sequence empty is effective", func(t *testing.T) {
		t.Parallel()
		type config = inspectionTagsConfig
		definition := cli.Definition[config]{
			Name: "tool",
			Help: cli.HelpConfig{
				Disabled: true,
			},
			Declare: func(root *cli.CommandBuilder[config]) {
				tags := root.Values.Sequence(&root.Config.Tags, cli.Value.String())
				root.Values.Environment(tags, "TOOL_TAGS").WholeSequence(",")
				root.Values.Default(tags, []string{"fallback"})
			},
		}
		app := clitest.Compile(t, definition)
		envDecl := clitest.RootCommand().Environment("TOOL_TAGS")
		value := envDecl.Value()
		env, fallback := value.CandidateAt(0), value.CandidateAt(1)
		clitest.Inspect(t.Context(), app, cli.InspectionRequest{
			Env: cli.Env{{
				Name:  "TOOL_TAGS",
				Value: "",
			}},
		}).Require(t,
			clitest.InspectionReady(),
			value.Resolved(),
			value.CandidatesExactly(env, fallback), value.ContributorsExactly(env), value.ElementsExactly(),
			env.Declaration(envDecl),
			env.Contribution(cli.ValueCandidateContributionWhole),
			env.Disposition(cli.ValueCandidateDispositionEffective), env.ElementCount(0),
			fallback.Disposition(cli.ValueCandidateDispositionSuppressed),
		)
	})
}

func TestInspectionEnvironmentKeyedEntriesPreserveAtomicEntryGranularity(t *testing.T) {
	t.Parallel()
	type config = inspectionLabelsConfig
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			labels := root.Values.Keyed(&root.Config.Labels, cli.Value.Keyed(cli.Value.String(), cli.Value.Int()))
			root.Values.Environment(labels, "TOOL_LABELS").KeyedEntries(",")
		},
	}
	app := clitest.Compile(t, definition)
	env := clitest.RootCommand().Environment("TOOL_LABELS")
	value := env.Value()
	c0, c1 := value.CandidateAt(0), value.CandidateAt(1)
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{
		Env: cli.Env{{
			Name:  "TOOL_LABELS",
			Value: "a=1,b=2",
		}},
	}).Require(t,
		clitest.InspectionReady(),
		value.Resolved(),
		value.CandidatesExactly(c0, c1),
		value.ContributorsExactly(c0, c1), value.EntriesExactly(c0.EntryAt(0), c1.EntryAt(0)),
		c0.Declaration(env),
		c0.Contribution(cli.ValueCandidateContributionKeyedEntry),
		c0.Disposition(cli.ValueCandidateDispositionEffective),
		c0.EntryCount(1), c0.EntryAt(0).Key().Text("a"), c0.EntryAt(0).Value().Text("1"),
		c1.Declaration(env),
		c1.Contribution(cli.ValueCandidateContributionKeyedEntry),
		c1.Disposition(cli.ValueCandidateDispositionEffective),
		c1.EntryCount(1), c1.EntryAt(0).Key().Text("b"), c1.EntryAt(0).Value().Text("2"),
	)
}

func TestInspectionEnvironmentPrefixUsesSuffixAsKeyAndRawValue(t *testing.T) {
	t.Parallel()
	type config = inspectionLabelsConfig2
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			labels := root.Values.Keyed(&root.Config.Labels, cli.Value.Keyed(cli.Value.String(), cli.Value.String()))
			root.Values.EnvironmentPrefix(labels, "APP_LABEL_")
		},
	}
	app := clitest.Compile(t, definition)
	env := clitest.RootCommand().Environment("APP_LABEL_")
	value := env.Value()
	c0, c1 := value.CandidateAt(0), value.CandidateAt(1)
	e0, e1 := c0.EntryAt(0), c1.EntryAt(0)
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{
		Env: cli.Env{{
			Name:  "APP_LABEL_name",
			Value: "alice",
		}, {
			Name:  "APP_LABEL_",
			Value: "",
		}},
	}).Require(t,
		clitest.InspectionReady(),
		value.Resolved(),
		value.CandidatesExactly(c0, c1), value.ContributorsExactly(c0, c1), value.EntriesExactly(e0, e1),
		c0.Declaration(env),
		c0.Contribution(cli.ValueCandidateContributionKeyedEntry),
		c0.Disposition(cli.ValueCandidateDispositionEffective), c0.EntryCount(1),
		e0.Key().InputText("name"), e0.Key().Text("name"), e0.Value().InputText("alice"), e0.Value().Text("alice"),
		c1.Declaration(env),
		c1.Contribution(cli.ValueCandidateContributionKeyedEntry),
		c1.Disposition(cli.ValueCandidateDispositionEffective), c1.EntryCount(1),
		e1.Key().InputText(""), e1.Key().Text(""), e1.Value().InputText(""), e1.Value().Text(""),
	)
}

func TestInspectionEnvironmentWholeKeyedEmptySuppressesLowerEntries(t *testing.T) {
	t.Parallel()
	type config = inspectionLabelsConfig
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			labels := root.Values.Keyed(&root.Config.Labels, cli.Value.Keyed(cli.Value.String(), cli.Value.Int()))
			root.Values.Environment(labels, "TOOL_LABELS").WholeKeyed(",")
			root.Values.Default(labels, map[string]int{"fallback": 1})
		},
	}
	app := clitest.Compile(t, definition)
	envDecl := clitest.RootCommand().Environment("TOOL_LABELS")
	value := envDecl.Value()
	env, fallback := value.CandidateAt(0), value.CandidateAt(1)
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{
		Env: cli.Env{{
			Name:  "TOOL_LABELS",
			Value: "",
		}},
	}).Require(t,
		clitest.InspectionReady(),
		value.Resolved(),
		value.CandidatesExactly(env, fallback), value.ContributorsExactly(env), value.EntriesExactly(),
		env.Declaration(envDecl),
		env.Contribution(cli.ValueCandidateContributionKeyedReplacement),
		env.Disposition(cli.ValueCandidateDispositionEffective), env.EntryCount(0),
		fallback.Disposition(cli.ValueCandidateDispositionSuppressed),
	)
}

func TestFailedResponseExpansionDoesNotMutateInspectedCandidates(t *testing.T) {
	t.Parallel()
	type config struct{ Name string }
	definition := cli.Definition[config]{Name: "alienctl", Declare: func(root *cli.CommandBuilder[config]) {
		root.Dialect.ResponseFiles(true)
		root.Flags.String(&root.Config.Name).Long("name")
	}, Run: func(context.Context, *config) error { return nil }}
	app := clitest.Compile(t, definition)
	request := cli.InspectionRequest{
		Args: []string{"--name", "original"},
	}
	first, err := app.Inspect(t.Context(), request)
	if err != nil || first.Status != cli.InspectionStatusReady {
		t.Fatalf("initial inspection=%v, error=%v", first.Status, err)
	}
	root := first.Commands[first.Selection.Command.Root]
	if len(root.Values) != 1 {
		t.Fatalf("root values=%+v", root.Values)
	}
	initial := first.Values[root.Values[0]]
	if len(initial.Candidates) != 1 {
		t.Fatalf("initial value candidates=%+v", initial.Candidates)
	}
	initialID := initial.Candidates[0]
	candidate := first.ValueCandidates[initialID]
	before := candidate
	inspectionRequest := cli.InspectionRequest{Args: []string{"--name", "changed", "@bad"}, ResponseFiles: cli.ResponseFileAccess{Load: func(context.Context, cli.ResponseFileRequest) (cli.ResponseFile, error) {
		return cli.ResponseFile{
			Key:     "bad",
			Content: []byte("--unknown"),
		}, nil
	}}}
	_, err = app.Inspect(t.Context(), inspectionRequest)
	if err == nil {
		t.Fatal("invalid speculative response expansion unexpectedly succeeded")
	}
	if first.ValueCandidates[initialID].ID != before.ID || !reflect.DeepEqual(first.ValueCandidates[initialID].SuppressedBy, before.SuppressedBy) || !reflect.DeepEqual(first.ValueCandidates[initialID].ConflictsWith, before.ConflictsWith) {
		t.Fatal("failed response expansion mutated an independently detached earlier inspection")
	}
	laterInspectionRequest := cli.InspectionRequest{
		Args: []string{"--name", "original"},
	}
	later, err := app.Inspect(t.Context(), laterInspectionRequest)
	if err != nil || later.Status != cli.InspectionStatusReady {
		t.Fatalf("later inspection=%v, error=%v", later.Status, err)
	}
	after := later.ValueCandidates[later.Values[later.Commands[later.Selection.Command.Root].Values[0]].Candidates[0]]
	if before.ID != after.ID || !reflect.DeepEqual(before.SuppressedBy, after.SuppressedBy) || !reflect.DeepEqual(before.ConflictsWith, after.ConflictsWith) {
		t.Fatalf("failed response changed subsequent candidate metadata: before=%+v after=%+v", before, after)
	}
}

func TestOptionalComputedErrorDiscardsReturnedContribution(t *testing.T) {
	t.Parallel()
	type config struct{ Name string }
	cause := errors.New("computed contribution failure")
	definition := cli.Definition[config]{
		Name: "computed-error-output",
		Help: cli.HelpConfig{Disabled: true},
		Declare: func(root *cli.CommandBuilder[config]) {
			name := root.Values.String(&root.Config.Name)
			root.Values.OptionalComputedDefault(name,
				cli.Value.OptionallyComputedBy(func(context.Context, *config, cli.Dependencies) (cli.ValueContribution[string], error) {
					return cli.ContributeValue("leaked"), cause
				}),
			)
		},
	}
	app := clitest.Compile(t, definition)
	inspection, err := app.Inspect(t.Context(), cli.InspectionRequest{})
	if !errors.Is(err, cause) {
		t.Fatalf("Inspect() error = %v, want computed contribution cause", err)
	}
	if inspection.Status != cli.InspectionStatusRejected {
		t.Fatalf("Inspect() status = %v, want rejected", inspection.Status)
	}
	for _, candidate := range inspection.ValueCandidates {
		if candidate.Representation != nil && candidate.Representation.Text == "leaked" {
			t.Fatalf("failed computed contribution published returned output: %#v", candidate)
		}
	}
}

// The callback error is application-owned even when its concrete Go value is
// not comparable. Its original cause and producer-failure classification must
// survive resolution without relying on errors.Is value equality.
type noncomparableComputedError struct{ details []string }

func (err noncomparableComputedError) Error() string { return err.details[0] }

func TestComputedDefaultFailureRetainsNoncomparableApplicationCause(t *testing.T) {
	t.Parallel()
	type config struct{ Name string }
	cause := noncomparableComputedError{details: []string{"computed callback failed"}}
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{Disabled: true},
		Declare: func(root *cli.CommandBuilder[config]) {
			name := root.Values.String(&root.Config.Name)
			root.Values.OptionalComputedDefault(name,
				cli.Value.OptionallyComputedBy(func(context.Context, *config, cli.Dependencies) (cli.ValueContribution[string], error) {
					return cli.OmitValue[string](), cause
				}),
			)
			root.Values.Default(name, "fallback")
		},
	}
	app := clitest.Compile(t, definition)
	value := clitest.RootCommand().ValueAt(0)
	computed := value.ProducerAt(0)
	proof := clitest.Inspect(t.Context(), app, cli.InspectionRequest{})
	_, err := proof.Inspection()
	var original noncomparableComputedError
	if !errors.As(err, &original) || len(original.details) != 1 || original.details[0] != "computed callback failed" {
		t.Fatalf("Inspect() error = %v, want original noncomparable callback cause", err)
	}
	proof.Require(t,
		clitest.InspectionRejected(),
		clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticValueComputationFailure).Present()),
		value.Failed(),
		computed.Outcome(cli.ValueProducerOutcomeFailed),
	)
}

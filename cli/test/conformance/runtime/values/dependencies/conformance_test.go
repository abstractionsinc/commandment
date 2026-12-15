package conformance

import (
	"context"
	"errors"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

type authoringComputationBaseCountFlagInputArgumentInputDerivedOptionalFactSelectedConfig struct {
	Base                                                                        string
	Count                                                                       uint
	FlagInput, ArgumentInput, Derived, Optional, Fact, Selected, SelectedFormat string
}

type authoringComputationSourceFromDestinationFromFlagFromArgumentArgumentConfig struct {
	Source          string
	FromDestination string
	FromFlag        string
	FromArgument    string
	Argument        string
}

func TestComputationAuthoringBindsExactDependencyIdentities(t *testing.T) {
	t.Parallel()
	type config = authoringComputationBaseCountFlagInputArgumentInputDerivedOptionalFactSelectedConfig
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			base := root.Values.String(&root.Config.Base)
			count := root.Values.Uint(&root.Config.Count)
			root.Values.Default(count, uint(1))
			flagInput := root.Values.String(&root.Config.FlagInput)
			flag := root.Flags.ValueFor(flagInput)
			flag.Long("base")
			argumentInput := root.Values.String(&root.Config.ArgumentInput)
			var arg cli.ArgumentDeclaration[config, string]
			form := root.Arguments.Form(
				func(b *cli.ArgumentFormBuilder[config]) { arg = b.ValueFor(argumentInput, "base") },
			)
			form.AvailableWhen(root.When.Resolved(count))
			form.VisibleWhen(root.When.Equal(count, uint(1)))
			root.Values.Derive(
				&root.Config.Derived,
				cli.Value.ComputedBy(func(_ context.Context, _ *config, deps cli.Dependencies) (string, error) {
					v, _ := deps.Get(base)
					return v, nil
				}).From(base, flag.OptionalDependency(), arg.OptionalDependency(), count.OptionalDependency()),
			)
			root.Values.OptionalDerive(
				&root.Config.Optional,
				cli.Value.OptionallyComputedBy(func(_ context.Context, _ *config, deps cli.Dependencies) (cli.ValueContribution[string], error) {
					v, ok := deps.Get(base)
					if !ok {
						return cli.OmitValue[string](), nil
					}
					return cli.ContributeValue(v), nil
				}).
					From(base.OptionalDependency()),
			)
			root.Facts.Resolve(
				&root.Config.Fact,
				func(_ context.Context, _ *config, deps cli.Dependencies) (string, error) {
					v, _ := deps.Get(base)
					return v, nil
				},
			).From(base)
			selected := root.Values.String(&root.Config.Selected)
			selectedFormat := root.Values.String(&root.Config.SelectedFormat)
			selectionForm := root.Arguments.Form(func(b *cli.ArgumentFormBuilder[config]) { b.Literal("choose") })
			selectionForm.
				Selects(selected, "selected").
				Selects(selectedFormat, "json")
		},
	}
	app := clitest.Compile(t, definition)
	root := clitest.RootCommand()
	base := root.ValueAt(0)
	count := root.ValueAt(1)
	flagInput := root.Flag("--base").Value()
	argumentInput := root.ArgumentFormAt(0).Term("base").Value()
	derived := root.ValueAt(4)
	optional := root.ValueAt(5)
	available := root.ConditionAt(0)
	visible := root.ConditionAt(1)
	clitest.Schema(app).Require(t,
		derived.Kind(cli.ValueDestinationDerived),
		derived.DependenciesExactly(base, flagInput, argumentInput, count),
		optional.Kind(cli.ValueDestinationOptionalDerived),
		optional.DependenciesExactly(base),
		root.FactAt(0).DependenciesExactly(base),
		available.Expression().Destination(count),
		visible.Expression().Destination(count),
	)
}

func TestComputationOptionalDependenciesAndGetAffectObservedValues(t *testing.T) { //nolint:tparallel // Subtests share the executed-run history and assert the total run count afterwards.
	t.Parallel()
	type config = authoringComputationSourceFromDestinationFromFlagFromArgumentArgumentConfig
	var executed []config
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			source := root.Values.String(&root.Config.Source)
			flag := root.Flags.ValueFor(source)
			flag.Long("source")
			argumentValue := root.Values.String(&root.Config.Argument)
			var argument cli.ArgumentDeclaration[config, string]
			root.Arguments.Form(func(b *cli.ArgumentFormBuilder[config]) {
				argument = b.ValueFor(argumentValue, "argument").Optional()
			})
			root.Values.Derive(
				&root.Config.FromDestination,
				cli.Value.ComputedBy(func(_ context.Context, _ *config, deps cli.Dependencies) (string, error) {
					if v, ok := deps.Get(source); ok {
						return v, nil
					}
					return "destination-missing", nil
				}).From(source.OptionalDependency()),
			)
			root.Values.Derive(
				&root.Config.FromFlag,
				cli.Value.ComputedBy(func(_ context.Context, _ *config, deps cli.Dependencies) (string, error) {
					if v, ok := deps.Get(source); ok {
						return v, nil
					}
					return "flag-missing", nil
				}).From(flag.OptionalDependency()),
			)
			root.Values.Derive(
				&root.Config.FromArgument,
				cli.Value.ComputedBy(func(_ context.Context, _ *config, deps cli.Dependencies) (string, error) {
					if v, ok := deps.Get(argumentValue); ok {
						return v, nil
					}
					return "argument-missing", nil
				}).From(argument.OptionalDependency()),
			)
		},
		Run: func(_ context.Context, current *config) error {
			executed = append(executed, *current)
			return nil
		},
	}
	app := clitest.Compile(t, definition)
	root := clitest.RootCommand()
	source := root.Flag("--source").Value()
	argument := root.Argument("argument").Value()
	fromDestination := root.ValueAt(2)
	fromFlag := root.ValueAt(3)
	fromArgument := root.ValueAt(4)
	clitest.Schema(app).Require(t,
		fromDestination.DependenciesExactly(source),
		fromFlag.DependenciesExactly(source),
		fromArgument.DependenciesExactly(argument),
	)
	// Derive owns typed runtime state but has no public CLI codec. Its
	// Inspection therefore has a resolved state and no canonical text;
	// exact computed values are independently checked through Run below.
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{}).Require(t,
		fromDestination.Resolved(), fromDestination.NoRepresentation(),
		fromFlag.Resolved(), fromFlag.NoRepresentation(),
		fromArgument.Resolved(), fromArgument.NoRepresentation(),
	)
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{
		Args: []string{"--source", "present", "argument"},
	}).Require(t,
		fromDestination.Resolved(), fromDestination.NoRepresentation(),
		fromFlag.Resolved(), fromFlag.NoRepresentation(),
		fromArgument.Resolved(), fromArgument.NoRepresentation(),
	)
	for _, test := range []struct { //nolint:paralleltest // Shares the executed-run history; parallel execution would race.
		name string
		args []string
		want config
	}{
		{
			name: "absent optional inputs",
			want: config{
				FromDestination: "destination-missing",
				FromFlag:        "flag-missing",
				FromArgument:    "argument-missing",
			},
		},
		{
			name: "present optional inputs",
			args: []string{"--source", "present", "argument"},
			want: config{
				Source: "present", Argument: "argument",
				FromDestination: "present", FromFlag: "present", FromArgument: "argument",
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			if err := app.Run(t.Context(), cli.RunRequest{Args: test.args}); err != nil {
				t.Fatalf("Run() error = %v, want nil", err)
			}
			if len(executed) == 0 || executed[len(executed)-1] != test.want {
				t.Fatalf("Run() last config = %#v, want %#v", executed, test.want)
			}
		})
	}
	if len(executed) != 2 {
		t.Fatalf("Run() handler calls = %d, want 2", len(executed))
	}
}

func valueRejectingString() cli.ValueCodec[string] {
	codec := cli.ValueCodec[string]{
		Name: "source",
		Parse: func(text string) (string, error) {
			if text == "bad" {
				return "", cli.Rejection.Message(
					"source",
					"bad source",
					cli.Rejection.At(0, 0, len(text)),
				)
			}
			return text, nil
		},
		Format:   func(value string) string { return value },
		Snapshot: cli.Value.Assign[string](),
	}
	return codec
}

func TestOptionalDependencyDoesNotTreatFailedValueAsAbsent(t *testing.T) {
	t.Parallel()

	t.Run("derived", func(t *testing.T) {
		t.Parallel()
		type config struct {
			Source  string
			Derived string
		}
		calls := 0
		definition := cli.Definition[config]{
			Name: "tool",
			Help: cli.HelpConfig{
				Disabled: true,
			},
			Declare: func(root *cli.CommandBuilder[config]) {
				source := root.Values.Value(&root.Config.Source, valueRejectingString())
				root.Flags.ValueFor(source).Long("source")
				producer := cli.Value.ComputedBy(func(_ context.Context, _ *config, dependencies cli.Dependencies) (string, error) {
					calls++
					value, _ := dependencies.Get(source)
					return value, nil
				}).From(source.OptionalDependency())
				root.Values.Derive(&root.Config.Derived, producer)
			},
			Run: func(context.Context, *config) error { return nil },
		}
		app := clitest.Compile(t, definition)
		request := cli.RunRequest{
			Args: []string{"--source", "bad"},
		}
		err := app.Run(t.Context(), request)
		if err == nil {
			t.Fatal("Run() error = nil, want source rejection")
		}
		clitest.Diagnostics(err).Require(t, clitest.Diagnostic(cli.DiagnosticInvalidValue).Present())
		if calls != 0 {
			t.Fatalf("derived callback calls = %d, want 0", calls)
		}
	})

	t.Run("computed default", func(t *testing.T) {
		t.Parallel()
		type config struct {
			Source string
			Target string
		}
		calls := 0
		definition := cli.Definition[config]{
			Name: "tool",
			Help: cli.HelpConfig{
				Disabled: true,
			},
			Declare: func(root *cli.CommandBuilder[config]) {
				source := root.Values.Value(&root.Config.Source, valueRejectingString())
				root.Flags.ValueFor(source).Long("source")
				target := root.Values.String(&root.Config.Target)
				producer := cli.Value.ComputedBy(func(_ context.Context, _ *config, dependencies cli.Dependencies) (string, error) {
					calls++
					value, _ := dependencies.Get(source)
					return value, nil
				}).From(source.OptionalDependency())
				root.Values.ComputedDefault(target, producer)
			},
			Run: func(context.Context, *config) error { return nil },
		}
		app := clitest.Compile(t, definition)
		request := cli.RunRequest{
			Args: []string{"--source", "bad"},
		}
		err := app.Run(t.Context(), request)
		if err == nil {
			t.Fatal("Run() error = nil, want source rejection")
		}
		clitest.Diagnostics(err).Require(t, clitest.Diagnostic(cli.DiagnosticInvalidValue).Present())
		if calls != 0 {
			t.Fatalf("computed-default callback calls = %d, want 0", calls)
		}
	})

	t.Run("resolved fact", func(t *testing.T) {
		t.Parallel()
		type config struct {
			Source string
			Fact   string
		}
		calls := 0
		definition := cli.Definition[config]{
			Name: "tool",
			Help: cli.HelpConfig{
				Disabled: true,
			},
			Declare: func(root *cli.CommandBuilder[config]) {
				source := root.Values.Value(&root.Config.Source, valueRejectingString())
				root.Flags.ValueFor(source).Long("source")
				root.Facts.Resolve(
					&root.Config.Fact,
					func(_ context.Context, _ *config, dependencies cli.Dependencies) (string, error) {
						calls++
						value, _ := dependencies.Get(source)
						return value, nil
					},
				).From(source.OptionalDependency())
			},
		}
		app := clitest.Compile(t, definition)
		request := cli.InspectionRequest{
			Args: []string{"--source", "bad"},
		}
		clitest.Inspect(t.Context(), app, request).Require(t,
			clitest.InspectionRejected(),
			clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticInvalidValue).Present()),
		)
		if calls != 0 {
			t.Fatalf("fact resolver calls = %d, want 0", calls)
		}
	})
}

func TestValueAnalysisPreservesIndependentParserCauses(t *testing.T) {
	t.Parallel()

	type config struct {
		First  string
		Second string
	}
	firstCause := errors.New("first parser failure")
	secondCause := errors.New("second parser failure")
	firstLanguage := cli.ValueCodec[string]{
		Name: "first",
		Parse: func(string) (string, error) {
			return "", firstCause
		},
		Format:   func(value string) string { return value },
		Snapshot: cli.Value.Assign[string](),
	}
	secondLanguage := cli.ValueCodec[string]{
		Name: "second",
		Parse: func(string) (string, error) {
			return "", secondCause
		},
		Format:   func(value string) string { return value },
		Snapshot: cli.Value.Assign[string](),
	}
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			first := root.Values.Value(&root.Config.First, firstLanguage)
			second := root.Values.Value(&root.Config.Second, secondLanguage)
			root.Flags.ValueFor(first).Long("first")
			root.Flags.ValueFor(second).Long("second")
		},
		Run: func(context.Context, *config) error { return nil },
	}
	app := clitest.Compile(t, definition)
	request := cli.RunRequest{
		Args: []string{"--first", "x", "--second", "y"},
	}

	err := app.Run(t.Context(), request)
	if err == nil || !errors.Is(err, firstCause) || !errors.Is(err, secondCause) {
		t.Fatalf("Run() error = %v, want both parser causes", err)
	}
	clitest.Diagnostics(err).Require(t,
		clitest.DiagnosticsExactly(clitest.DiagnosticAt(0), clitest.DiagnosticAt(1)),
		clitest.DiagnosticAt(0).Code(cli.DiagnosticInputParserFailure),
		clitest.DiagnosticAt(1).Code(cli.DiagnosticInputParserFailure),
	)
}

func TestArgumentFormSelectsRejectsDuplicateDestination(t *testing.T) {
	t.Parallel()
	type config struct{ Value string }
	clitest.CompileFails(t, cli.Definition[config]{
		Name: "duplicate-form-selection",
		Declare: func(root *cli.CommandBuilder[config]) {
			destination := root.Values.String(&root.Config.Value)
			form := root.Arguments.Form(func(builder *cli.ArgumentFormBuilder[config]) {
				builder.Literal("choose")
			})
			form.
				Selects(destination, "first").
				Selects(destination, "second")
		},
	}).Require(t, clitest.Diagnostic(cli.DiagnosticInvalidDeclaration).Present())
}

func TestDependenciesGetReturnsAbsentForZeroValue(t *testing.T) {
	t.Parallel()

	var dependencies cli.Dependencies
	var destination cli.Destination[int, string]
	if value, ok := dependencies.Get(destination); ok || value != "" {
		t.Fatalf("zero dependencies Get = (%q, %v)", value, ok)
	}
}

func TestDependenciesStateRejectsForeignAndUnboundDestinations(t *testing.T) {
	t.Parallel()
	type config struct{ Value string }
	var foreign cli.Destination[config, string]
	definition := cli.Definition[config]{Name: "foreign", Declare: func(root *cli.CommandBuilder[config]) {
		foreign = root.Values.String(&root.Config.Value)
	}}
	clitest.Compile(t, definition)
	var zero cli.Destination[config, string]
	observed := 0
	appDefinition := cli.Definition[config]{Name: "alienctl", Run: func(context.Context, *config) error { return nil }, Declare: func(root *cli.CommandBuilder[config]) {
		own := root.Values.String(&root.Config.Value)
		root.Rule.Check("identity", func(_ context.Context, _ *config, dependencies cli.Dependencies) (bool, error) {
			observed++
			state, ok := dependencies.State(own)
			if !ok || state.State() == cli.ResolutionStateUnknown || state.State() == cli.ResolutionStateResolved {
				t.Errorf("optional own State=%#v, ok=%v", state, ok)
			}
			if _, ok := dependencies.Get(own); ok {
				t.Error("unresolved optional own State granted resolved Get")
			}
			if state, ok := dependencies.State(foreign); ok || state.State() != cli.ResolutionStateUnknown {
				t.Errorf("foreign destination with colliding ID authorized: %v, %v", state, ok)
			}
			if _, ok := dependencies.Get(foreign); ok {
				t.Error("foreign Get was authorized")
			}
			if state, ok := dependencies.State(zero); ok || state.State() != cli.ResolutionStateUnknown {
				t.Errorf("zero unbound destination authorized: %v, %v", state, ok)
			}
			return true, nil
		}).DependsOn(own.OptionalDependency())
	}}
	app := clitest.Compile(t, appDefinition)
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{}).Require(t, clitest.RootCommand().Rule("identity").Outcome(cli.EvaluationOutcomeSatisfied))
	if observed != 1 {
		t.Fatalf("optional dependency callback calls=%d, want 1", observed)
	}
}

func TestDependencyAnalysisBlocksCallbacksAfterGrammarFailure(t *testing.T) {
	t.Parallel()
	type config struct{ Source, Derived string }
	calls := 0
	var got config
	definition := cli.Definition[config]{
		Name: "grammar-before-dependencies", Help: cli.HelpConfig{Disabled: true},
		Declare: func(root *cli.CommandBuilder[config]) {
			source := root.Values.String(&root.Config.Source)
			root.Flags.ValueFor(source).Long("source")
			root.Values.Derive(&root.Config.Derived,
				cli.Value.ComputedBy(func(_ context.Context, _ *config, deps cli.Dependencies) (string, error) {
					calls++
					value, ok := deps.Get(source)
					if !ok {
						return "not-supplied", nil
					}
					return "supplied:" + value, nil
				}).From(source.OptionalDependency()))
		},
		Run: func(_ context.Context, c *config) error { got = *c; return nil },
	}
	app := clitest.Compile(t, definition)
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{Args: []string{"--missing"}}).Require(t,
		clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticUnknownFlag).Present()))
	if calls != 0 {
		t.Fatalf("invalid grammar executed derived callback %d times", calls)
	}
	schema := clitest.Schema(app).Schema()
	var derived cli.ValueID
	for _, id := range schema.Commands[schema.Root].Values {
		if schema.Values[id].Derived {
			derived = id
			break
		}
	}
	if derived == 0 {
		t.Fatal("derived value declaration is absent from Schema")
	}
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{}).Require(t,
		clitest.InspectionReady(),
		clitest.ValueByID(derived).Resolved(),
		clitest.ValueByID(derived).NoRepresentation())
	if calls != 1 {
		t.Fatalf("valid omitted optional dependency callback calls=%d want 1", calls)
	}
	if err := app.Run(t.Context(), cli.RunRequest{}); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if calls != 2 {
		t.Fatalf("Run() callback calls=%d, want one fresh per-operation demand", calls)
	}
	if got.Derived != "not-supplied" {
		t.Fatalf("Run() derived value = %q, want not-supplied", got.Derived)
	}
}

func TestDependencyDemandClosureSkipsUnselectedProviderDomains(t *testing.T) {
	t.Parallel()
	type config struct{ Mode, Spare, Derived string }
	modeCalls, spareCalls := 0, 0
	var executed []config
	definition := cli.Definition[config]{
		Name: "demanded-domain-closure", Help: cli.HelpConfig{Disabled: true},
		Declare: func(root *cli.CommandBuilder[config]) {
			modeDomain := root.Values.Domain(func(_ context.Context, _ *config, _ cli.Dependencies, b *cli.ValueDomainBuilder[string]) error {
				modeCalls++
				b.Value("prod", "production")
				return nil
			})
			mode := root.Values.Value(&root.Config.Mode, modeDomain)
			root.Flags.ValueFor(mode).Long("mode")
			spareDomain := root.Values.Domain(func(_ context.Context, _ *config, _ cli.Dependencies, b *cli.ValueDomainBuilder[string]) error {
				spareCalls++
				b.Value("backup", "backup")
				return nil
			})
			spare := root.Values.Value(&root.Config.Spare, spareDomain)
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) { form.ValueFor(spare, "spare").Optional() })
			root.Values.Derive(&root.Config.Derived, cli.Value.ComputedBy(func(_ context.Context, _ *config, deps cli.Dependencies) (string, error) {
				value, ok := deps.Get(mode)
				if !ok {
					return "", errors.New("mode dependency unavailable")
				}
				return "using:" + value, nil
			}).From(mode))
		},
		Run: func(_ context.Context, c *config) error { executed = append(executed, *c); return nil },
	}
	app := clitest.Compile(t, definition)
	args := []string{"--mode", "prod"}
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{Args: args}).Require(t,
		clitest.InspectionReady(), clitest.DiagnosticsExactly(),
		clitest.RootCommand().Flag("--mode").Value().Text("prod"),
		clitest.RootCommand().ValueAt(2).Resolved(),
		clitest.RootCommand().ValueAt(2).NoRepresentation())
	if modeCalls != 1 || spareCalls != 0 {
		t.Fatalf("domain calls=(%d,%d), want (1,0)", modeCalls, spareCalls)
	}
	if err := app.Run(t.Context(), cli.RunRequest{Args: args}); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if modeCalls != 2 || spareCalls != 0 || len(executed) != 1 || executed[0] != (config{Mode: "production", Derived: "using:production"}) {
		t.Fatalf("domain calls=(%d,%d), Run config=%#v", modeCalls, spareCalls, executed)
	}
}

// Mutually exclusive grammar profiles may contain reverse dependencies on
// different active paths; only a realizable dependency cycle is invalid.
func TestDependencyProfileConstraintsAcceptDisjointButRejectActiveCycle(t *testing.T) {
	t.Parallel()
	type config struct{ Profile, A, B string }
	profileDomain := cli.Value.Domain(cli.Value.Assign[string](), func(values *cli.ValueDomainBuilder[string]) {
		values.Value("left", "left")
		values.Value("right", "right")
	})
	derive := func(source cli.Destination[config, string], suffix string) cli.ValueComputation[config, string] {
		return func(_ context.Context, _ *config, dependencies cli.Dependencies) (string, error) {
			value, ok := dependencies.Get(source)
			if !ok {
				return "", errors.New("profile dependency unavailable")
			}
			return value + suffix, nil
		}
	}

	t.Run("disjoint_reverse_edges", func(t *testing.T) {
		t.Parallel()
		definition := cli.Definition[config]{
			Name: "profiles-disjoint", Help: cli.HelpConfig{Disabled: true},
			Declare: func(root *cli.CommandBuilder[config]) {
				profile := root.Values.Value(&root.Config.Profile, profileDomain)
				root.Values.Default(profile, "left")
				root.Flags.ValueFor(profile).Occurrences(cli.Count.Optional()).Long("profile")
				a := root.Values.String(&root.Config.A)
				b := root.Values.String(&root.Config.B)
				root.Profiles.Switch(profile, func(cases *cli.GrammarProfileCases[config, string]) {
					cases.Case("left", func(active *cli.CommandBuilder[config]) {
						active.Values.Default(b, "left-seed")
						active.Values.ComputedDefault(a, cli.Value.ComputedBy(derive(b, ":left")).From(b))
					})
					cases.Case("right", func(active *cli.CommandBuilder[config]) {
						active.Values.Default(a, "right-seed")
						active.Values.ComputedDefault(b, cli.Value.ComputedBy(derive(a, ":right")).From(a))
					})
				})
			},
		}
		app := clitest.Compile(t, definition)
		root := clitest.RootCommand()
		clitest.Inspect(t.Context(), app, cli.InspectionRequest{}).Require(t,
			clitest.InspectionReady(), root.ValueAt(1).Text("left-seed:left"), root.ValueAt(2).Text("left-seed"))
		clitest.Inspect(t.Context(), app, cli.InspectionRequest{Args: []string{"--profile", "right"}}).Require(t,
			clitest.InspectionReady(), root.ValueAt(1).Text("right-seed"), root.ValueAt(2).Text("right-seed:right"))
	})

	t.Run("active_profile_cycle", func(t *testing.T) {
		t.Parallel()
		clitest.CompileFails(t, cli.Definition[config]{Name: "profiles-cycle", Declare: func(root *cli.CommandBuilder[config]) {
			profile := root.Values.Value(&root.Config.Profile, profileDomain)
			root.Values.Default(profile, "left")
			a := root.Values.String(&root.Config.A)
			b := root.Values.String(&root.Config.B)
			root.Profiles.Switch(profile, func(cases *cli.GrammarProfileCases[config, string]) {
				cases.Case("left", func(active *cli.CommandBuilder[config]) {
					active.Values.ComputedDefault(a, cli.Value.ComputedBy(derive(b, ":left")).From(b))
					active.Values.ComputedDefault(b, cli.Value.ComputedBy(derive(a, ":left")).From(a))
				})
			})
		}}).Require(t, clitest.Diagnostic(cli.DiagnosticInvalidDeclaration).Present())
	})

	// The selector is early and profile-independent. A selector whose only
	// accepted syntax or producer exists inside the very case it selects is
	// self-bootstrapping: the case cannot be selected until its own grammar is
	// active. This is not a destination-to-destination value cycle.
	t.Run("selector_flag_only_in_selected_case_is_self_bootstrap", func(t *testing.T) {
		t.Parallel()
		domain := cli.Value.Domain(cli.Value.Assign[string](), func(values *cli.ValueDomainBuilder[string]) {
			values.Value("only", "only")
		})
		clitest.CompileFails(t, cli.Definition[config]{
			Name: "profiles-self-bootstrap-flag",
			Declare: func(root *cli.CommandBuilder[config]) {
				profile := root.Values.Value(&root.Config.Profile, domain)
				root.Profiles.Switch(profile, func(cases *cli.GrammarProfileCases[config, string]) {
					cases.Case("only", func(active *cli.CommandBuilder[config]) {
						active.Flags.ValueFor(profile).Occurrences(cli.Count.Optional()).Long("profile")
					})
				})
			},
		}).Require(t, clitest.Diagnostic(cli.DiagnosticInvalidDeclaration).Present())
	})

	t.Run("selector_computed_producer_only_in_selected_case_is_self_bootstrap", func(t *testing.T) {
		t.Parallel()
		domain := cli.Value.Domain(cli.Value.Assign[string](), func(values *cli.ValueDomainBuilder[string]) {
			values.Value("only", "only")
		})
		clitest.CompileFails(t, cli.Definition[config]{
			Name: "profiles-self-bootstrap-computed",
			Declare: func(root *cli.CommandBuilder[config]) {
				profile := root.Values.Value(&root.Config.Profile, domain)
				root.Profiles.Switch(profile, func(cases *cli.GrammarProfileCases[config, string]) {
					cases.Case("only", func(active *cli.CommandBuilder[config]) {
						active.Values.ComputedDefault(profile, cli.Value.ComputedBy(func(context.Context, *config, cli.Dependencies) (string, error) {
							return "only", nil
						}))
					})
				})
			},
		}).Require(t, clitest.Diagnostic(cli.DiagnosticInvalidDeclaration).Present())
	})

	t.Run("parent_cannot_depend_on_descendant", func(t *testing.T) {
		t.Parallel()
		clitest.CompileFails(t, cli.Definition[config]{Name: "descendant-dependency", Declare: func(root *cli.CommandBuilder[config]) {
			parent := root.Values.String(&root.Config.A)
			var descendant cli.Destination[config, string]
			root.Subcommands.Command(cli.Command[config]{
				Name: "child",
				Declare: func(child *cli.CommandBuilder[config]) {
					descendant = child.Values.String(&child.Config.B)
				},
			})
			root.Values.ComputedDefault(parent, cli.Value.ComputedBy(derive(descendant, ":invalid")).From(descendant))
		}}).Require(t, clitest.Diagnostic(cli.DiagnosticInvalidDeclaration).Present())
	})
}

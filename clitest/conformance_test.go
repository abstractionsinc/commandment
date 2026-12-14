package clitest_test

import (
	"context"
	"slices"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestConformanceRunsMixedCases(t *testing.T) {
	t.Parallel()
	app := localizationApplication(t)
	conformance := clitest.Conformance{
		clitest.SchemaCase{
			Name:         "named",
			Expectations: []clitest.SchemaExpectation{clitest.RootCommand().Exists()},
		},
		clitest.InspectionCase{
			Expectations: []clitest.InspectionExpectation{clitest.InspectionReady()},
		},
		clitest.ReferenceCase{
			Expectations: []clitest.ReferenceExpectation{clitest.RootCommand().Exists()},
		},
		clitest.SchemaCase{
			Name:         "last",
			Expectations: []clitest.SchemaExpectation{clitest.RootCommand().Exists()},
		},
		clitest.LocalizationCase{
			Name: "localization",
			Policy: clitest.LocalizationPolicy{
				RequireExactLocales: []cli.Locale{"fr"},
			},
		},
	}
	ctx := t.Context()
	conformance.Require(t, ctx, app)
}

func TestConformanceSnapshotAtRequire(t *testing.T) {
	t.Parallel()
	type config struct{}
	definition := cli.Definition[config]{
		Name: "extconformance",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Subcommands.Command(cli.Command[config]{
				Name: "serve",
			})
			root.Subcommands.Command(cli.Command[config]{
				Name: "status",
			})
		},
	}
	app := clitest.Compile(t, definition)
	root := clitest.RootCommand()
	serve := clitest.Command("serve")
	args := []string{"status"}
	expectations := []clitest.InspectionExpectation{clitest.SelectionPathExactly(root)}
	conformance := clitest.Conformance{clitest.InspectionCase{
		Name: "caller declaration",
		Request: cli.InspectionRequest{
			Args: args,
		},
		Expectations: expectations,
	}}
	// The declaration is caller-owned until Require: mutating both its request
	// and its expectation slice after construction must be what Require
	// snapshots and executes.
	args[0] = "serve"
	expectations[0] = clitest.SelectionPathExactly(root, serve)
	ctx := t.Context()
	conformance.Require(t, ctx, app)

	// Require retains its own detached copy while it runs. Mutating the
	// caller-owned expectation slice from inside a real operation must not
	// change the proof already admitted by Require.
	mutable := []clitest.InspectionExpectation{clitest.InspectionReady()}
	mutatingDefinition := cli.Definition[config]{
		Name: "extconformance-mutation",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Subcommands.Command(cli.Command[config]{
				Name: "serve",
			})
			provideCommands := func(context.Context, *cli.CommandBatch[config]) error {
				mutable[0] = nil
				return nil
			}
			root.Subcommands.CommandsFrom(provideCommands)
		},
	}
	mutatingApp := clitest.Compile(t, mutatingDefinition)
	testCtx := t.Context()
	clitest.Conformance{clitest.InspectionCase{
		Name:         "retained expectation",
		Expectations: mutable,
	}}.Require(t, testCtx, mutatingApp)
	if mutable[0] != nil {
		t.Fatal("fixture did not mutate the caller-owned expectation slice")
	}
}

func TestConformanceEmptyAndInvalidCases(t *testing.T) {
	t.Parallel()
	type config struct{}
	definition := cli.Definition[config]{
		Name: "extconformance-empty",
	}
	app := clitest.Compile(t, definition)
	var empty clitest.Conformance
	ctx := t.Context()
	empty.Require(t, ctx, app)
	testCtx := t.Context()
	clitest.Conformance{clitest.SchemaCase{}}.Require(t, testCtx, app)

	for _, test := range []struct {
		name      string
		caseValue clitest.ConformanceCase
		want      string
	}{
		{
			name:      "nil case",
			caseValue: nil,
			want:      "clitest: nil conformance case",
		},
		{
			name:      "typed-nil inspection case",
			caseValue: (*clitest.InspectionCase)(nil),
			want:      "clitest: nil conformance case",
		},
		{
			name:      "typed-nil completion case",
			caseValue: (*clitest.CompletionCase)(nil),
			want:      "clitest: nil conformance case",
		},
		{
			name:      "typed-nil schema case",
			caseValue: (*clitest.SchemaCase)(nil),
			want:      "clitest: nil conformance case",
		},
		{
			name:      "typed-nil reference case",
			caseValue: (*clitest.ReferenceCase)(nil),
			want:      "clitest: nil conformance case",
		},
		{
			name:      "typed-nil localization case",
			caseValue: (*clitest.LocalizationCase)(nil),
			want:      "clitest: nil conformance case",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			defer func() {
				if recovered := recover(); recovered != test.want {
					t.Fatalf("panic = %#v, want %q", recovered, test.want)
				}
			}()
			testCtx := t.Context()
			clitest.Conformance{test.caseValue}.Require(t, testCtx, app)
		})
	}

	t.Run("nil context", func(t *testing.T) {
		t.Parallel()
		defer func() {
			if recovered := recover(); recovered != "clitest: nil conformance context" {
				t.Fatalf("panic = %#v", recovered)
			}
		}()
		empty.Require(t, nil, app)
	})
}

// A nonnil empty Args slice is an explicitly observed empty argument lane, not
// the observed-input lane. Conformance must not normalize it to nil and turn the
// direct structured rejection into a successful observed-input completion.
func TestConformancePreservesNonNilEmptyCompletionRequestArgs(t *testing.T) {
	t.Parallel()

	type config struct{}
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Subcommands.Command(cli.Command[config]{
				Name: "alpha",
			})
		},
	}
	app := clitest.Compile(t, definition)
	observed := &cli.CompletionInputObservation{
		Words: []cli.CompletionObservedWord{{
			Value:    "",
			Fidelity: cli.CompletionInputFidelityExact,
		}},
		Topology: cli.CompletionArgvTopologyExact,
		Cursor: cli.CompletionObservedCursor{
			Word:  0,
			Byte:  0,
			Space: cli.CompletionCursorSpaceArgumentBytes,
		},
	}
	rejected := cli.CompletionRequest{
		Args:          []string{},
		ObservedInput: observed,
	}
	diagnostics := []clitest.DiagnosticReportExpectation{
		clitest.Diagnostic(cli.DiagnosticInvalidCompletionRequest).Present(),
	}
	rejection := clitest.FailsWith(diagnostics...)

	ctx := t.Context()
	completion := clitest.Complete(ctx, app, rejected)
	completion.Require(t, rejection)
	observedCtx := t.Context()
	clitest.Conformance{clitest.CompletionCase{
		Name:         "observed input with explicit empty argument lane",
		Request:      rejected,
		Expectations: []clitest.CompletionExpectation{rejection},
	}}.Require(t, observedCtx, app)

	request := cli.CompletionRequest{
		ObservedInput: observed,
	}
	control := clitest.Complete(ctx, app, request)
	control.Require(t, clitest.CompletionItem("alpha").Present())
	if _, err := control.Completion(); err != nil {
		t.Fatalf("observed-input control error = %v", err)
	}
}

// The first real operation mutates each later declaration after Require admits
// the entire suite. Both value and pointer cases must retain the admitted input.
func TestConformanceSnapshotsLaterCasesBeforeFirstOperation(t *testing.T) {
	t.Parallel()
	for _, mode := range []string{"values", "pointers"} {
		t.Run(mode, func(t *testing.T) {
			t.Parallel()
			conformanceMutatingCases(t, mode == "pointers")
		})
	}
}

func conformanceMutatingCases(t *testing.T, pointers bool) {
	t.Helper()
	type config struct{ Mode, Environment, Path string }
	const (
		shared  = "shared description"
		runtime = "runtime source"
	)
	var mutations, defaultCalls, factCalls int
	var mutate func()
	run := func(context.Context, *config) error { return nil }
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Description: cli.Description{
			Short: shared,
			Long:  shared,
		},
		Localization: cli.Localization{
			DefaultLocale: "en",
			Bundles: []cli.TranslationBundle{{
				Locale:       "fr",
				Translations: cli.Translations{shared: "partage", runtime: "execution"},
			}},
		},
		Run: run,
		Declare: func(root *cli.CommandBuilder[config]) {
			mode := root.Values.String(&root.Config.Mode)
			root.Flags.ValueFor(mode).Long("mode")
			env := root.Values.String(&root.Config.Environment)
			root.Values.Environment(env, "MODE")
			complete := func(_ context.Context, cfg *config, _ cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
				contribution := cli.CompletionContribution{
					Candidates: []cli.CompletionCandidate{{
						Value:  cfg.Environment,
						Detail: "unrelated",
					}},
				}
				return contribution, nil
			}
			root.Flags.String(&root.Config.Path).CompleteBy(complete).From(env).Long("path")
			provideCommands := func(context.Context, *cli.CommandBatch[config]) error {
				if mutations == 0 {
					mutations++
					mutate()
				}
				return nil
			}
			root.Subcommands.CommandsFrom(provideCommands)
		},
	}
	app := clitest.Compile(t, definition)
	provideDefaults := func(context.Context, *cli.DefaultSupply[config]) error { defaultCalls++; return nil }
	defaultProvider := cli.DefaultsFor[config](provideDefaults)
	provideFacts := func(context.Context, *cli.FactSupply[config]) error { factCalls++; return nil }
	factProvider := cli.FactsFor[config](provideFacts)
	inspection := clitest.InspectionCase{
		Name: "inspection",
		Request: cli.InspectionRequest{
			Args: []string{"--mode", "original"},
			Env: cli.Env{{
				Name:  "MODE",
				Value: "alpha",
			}},
			Defaults: []cli.DefaultProvider{defaultProvider},
			Facts:    []cli.FactProvider{factProvider},
		},
		Expectations: []clitest.InspectionExpectation{
			clitest.InspectionReady(),
			clitest.RootCommand().Flag("--mode").Value().Text("original"),
			clitest.RootCommand().ValueAt(1).Text("alpha"),
		},
	}
	completion := clitest.CompletionCase{
		Name: "completion",
		Request: cli.CompletionRequest{
			Args: []string{"--path", "alp"},
			Cursor: cli.CompletionCursor{
				Argument: 1,
				Byte:     3,
			},
			Env: cli.Env{{
				Name:  "MODE",
				Value: "alpha",
			}},
			Defaults: []cli.DefaultProvider{defaultProvider},
			Facts:    []cli.FactProvider{factProvider},
			Client: cli.CompletionClient{
				Match: cli.CompletionMatchOptions{
					Mode:   cli.CompletionMatchModePrefix,
					Fields: []cli.CompletionMatchField{cli.CompletionMatchFieldValue},
				},
			},
		},
		Expectations: []clitest.CompletionExpectation{clitest.CompletionItem("alpha").Present()},
	}
	observed := clitest.CompletionCase{
		Name: "observed-input",
		Request: cli.CompletionRequest{
			ObservedInput: &cli.CompletionInputObservation{
				Words: []cli.CompletionObservedWord{{
					Value:    "--path",
					Fidelity: cli.CompletionInputFidelityExact,
				}, {
					Value:    "alp",
					Fidelity: cli.CompletionInputFidelityExact,
				}},
				Topology: cli.CompletionArgvTopologyExact,
				Cursor: cli.CompletionObservedCursor{
					Word:  1,
					Byte:  3,
					Space: cli.CompletionCursorSpaceArgumentBytes,
				},
			},
			Env: cli.Env{{
				Name:  "MODE",
				Value: "alpha",
			}},
		},
		Expectations: []clitest.CompletionExpectation{clitest.CompletionItem("alpha").Present()},
	}
	schema := clitest.SchemaCase{
		Name:         "schema",
		Expectations: []clitest.SchemaExpectation{clitest.RootCommand().Exists()},
	}
	reference := clitest.ReferenceCase{
		Name: "reference",
		Options: cli.ReferenceOptions{
			Locale: "fr",
		},
		Expectations: []clitest.ReferenceExpectation{clitest.EffectiveLocale("fr")},
	}
	localization := clitest.LocalizationCase{
		Name: "localization",
		Policy: clitest.LocalizationPolicy{
			RequireCompleteLocales:         []cli.Locale{"fr-CA"},
			RequireExactLocales:            []cli.Locale{"fr"},
			RuntimeSources:                 []string{runtime},
			AllowedSharedSources:           []string{shared},
			RejectSharedSources:            true,
			RejectUnreferencedTranslations: true,
		},
	}
	cases := clitest.Conformance{clitest.InspectionCase{
		Name: "mutator",
	}}
	if pointers {
		cases = append(cases, &inspection, &completion, &observed, &schema, &reference, &localization)
	} else {
		cases = append(cases, inspection, completion, observed, schema, reference, localization)
	}
	mutate = func() {
		inspection.Request.Args[1] = "changed"
		inspection.Request.Env[0].Value = "changed"
		inspection.Request.Defaults[0] = nil
		inspection.Request.Facts[0] = nil
		inspection.Expectations[0] = clitest.InspectionRejected()
		completion.Request.Args[1] = "zzz"
		completion.Request.Env[0].Value = "changed"
		completion.Request.Defaults[0] = nil
		completion.Request.Facts[0] = nil
		completion.Request.Client.Match.Fields[0] = cli.CompletionMatchFieldDetail
		completion.Expectations[0] = clitest.CompletionItem("missing").Present()
		observed.Request.ObservedInput.Words[1].Value = "zzz"
		observed.Request.ObservedInput.Cursor.Byte = 99
		schema.Expectations[0] = clitest.Command("missing").Exists()
		reference.Expectations[0] = clitest.EffectiveLocale("de")
		localization.Policy.RequireCompleteLocales[0] = "de"
		localization.Policy.RequireExactLocales[0] = "de"
		localization.Policy.RuntimeSources[0] = "changed"
		localization.Policy.AllowedSharedSources[0] = "changed"
		inspection.Name, completion.Name, observed.Name = "changed", "changed", "changed"
		schema.Name, reference.Name, localization.Name = "changed", "changed", "changed"
		reference.Options.Locale = "de"
		cases[1] = nil
	}
	ctx := t.Context()
	cases.Require(t, ctx, app)
	if mutations != 1 {
		t.Fatal("fixture did not exercise mutation and provider inputs: mutations (check 1): mutations != 1 = true, want false")
	}
	if defaultCalls == 0 {
		t.Fatal("fixture did not exercise mutation and provider inputs: mutations (check 2): defaultCalls == 0 = true, want false")
	}
	if factCalls == 0 {
		t.Fatal("fixture did not exercise mutation and provider inputs: mutations (check 3): factCalls == 0 = true, want false")
	}
}

func TestConformanceDeclarationComposition(t *testing.T) {
	t.Parallel()
	var empty clitest.Conformance
	ctx := t.Context()
	empty.Require(t, ctx, cli.Application{})
	base := clitest.Conformance{clitest.SchemaCase{
		Name: "schema",
	}}
	clonedPrefix := slices.Clone(base)
	composed := append(clonedPrefix, clitest.InspectionCase{ //nolint:gocritic // The staged clone preserves the base fixture while composing the conformance case.
		Name: "inspection",
	})
	if len(base) != 1 {
		t.Fatalf("composition membership: base (check 1): len(base) = %d, want %d", len(base), 1)
	}
	if len(composed) != 2 {
		t.Fatalf("composition membership: base (check 2): len(composed) = %d, want %d", len(composed), 2)
	}

	first, firstOK := composed[0].(clitest.SchemaCase)
	second, secondOK := composed[1].(clitest.InspectionCase)
	if !firstOK || !secondOK || first.Name != "schema" || second.Name != "inspection" {
		t.Fatalf("composition order: %v", composed)
	}
}

type consumerConformanceCase struct{}

//nolint:unused // This external spelling cannot satisfy clitest's closed marker.
func (consumerConformanceCase) conformanceCase() {}

func TestConsumerCannotDefineConformanceMarker(t *testing.T) {
	t.Parallel()
	var candidate any = consumerConformanceCase{}
	if _, ok := candidate.(clitest.ConformanceCase); ok {
		t.Fatal("consumer-defined case implements closed ConformanceCase")
	}
}

// An embedding can promote the package-private marker without becoming one
// of the supported concrete case forms. Admission must reject that value.
type embeddedConformanceCase struct{ clitest.SchemaCase }

func TestConformanceRejectsUnsupportedEmbeddedCaseBeforeExecution(t *testing.T) {
	t.Parallel()
	type config struct{}
	var calls int
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			provideCommands := func(context.Context, *cli.CommandBatch[config]) error { calls++; return nil }
			root.Subcommands.CommandsFrom(provideCommands)
		},
	}
	app := clitest.Compile(t, definition)
	cases := clitest.Conformance{clitest.InspectionCase{}, embeddedConformanceCase{}}
	defer func() {
		got := recover()
		if got != "clitest: unsupported conformance case clitest_test.embeddedConformanceCase" {
			t.Fatalf("panic = %#v", got)
		}
		if calls != 0 {
			t.Fatalf("provider called %d times before admission completed", calls)
		}
	}()
	ctx := t.Context()
	cases.Require(t, ctx, app)
}

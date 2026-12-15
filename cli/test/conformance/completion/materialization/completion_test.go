package conformance

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestCompleteStaticFiniteDomainDoesNotDemandInvocationDefaults(t *testing.T) {
	t.Parallel()
	type config struct{ Mode string }

	compile := func(t *testing.T, positional bool) cli.Application {
		t.Helper()
		definition := cli.Definition[config]{
			Name: "tool",
			Declare: func(root *cli.CommandBuilder[config]) {
				domain := cli.Value.Domain(cli.Value.Assign[string](), func(builder *cli.ValueDomainBuilder[string]) {
					builder.Value("prod", "production")
				})
				mode := root.Values.Value(&root.Config.Mode, domain)
				if positional {
					root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
						form.ValueFor(mode, "mode")
					})
					return
				}
				root.Flags.ValueFor(mode).Long("mode")
			},
		}
		app, err := cli.Compile(definition)
		if err != nil {
			t.Fatalf("Compile() error = %v", err)
		}
		return app
	}

	for _, test := range []struct {
		name       string
		positional bool
		args       []string
		cursor     int
	}{
		{
			name:       "positional",
			positional: true,
			args:       []string{""},
			cursor:     0,
		},
		{
			name:   "flag",
			args:   []string{"--mode", ""},
			cursor: 1,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			calls := 0
			cause := errors.New("unrelated default failure")
			completionRequest := cli.CompletionRequest{
				Args: test.args,
				Cursor: cli.CompletionCursor{
					Argument: test.cursor,
				},
				Defaults: []cli.DefaultProvider{
					cli.DefaultsFor[config](func(context.Context, *cli.DefaultSupply[config]) error {
						calls++
						return cause
					}),
				},
			}
			result, err := compile(t, test.positional).Complete(t.Context(), completionRequest)
			if err != nil {
				t.Fatalf("Complete() error = %v", err)
			}
			if calls != 0 {
				t.Fatalf("DefaultProvider calls = %d, want 0", calls)
			}
			if result.Partial {
				t.Fatal("Completion.Partial = true, want false")
			}
			valueItems := 0
			for _, item := range result.Items {
				if item.Declaration.Kind != cli.DeclarationKindValueDomainEntry {
					continue // intrinsic and command candidates may also be present
				}
				valueItems++
				if item.Value != "prod" || item.Declaration.ValueDomainEntry == 0 {
					t.Fatalf("static finite domain candidate = %#v, want prod value", item)
				}
			}
			if valueItems != 1 {
				t.Fatalf("static finite value-domain items = %d, want one prod entry; all items = %#v", valueItems, result.Items)
			}
		})
	}
}

func TestCompletePositionalDynamicDomainStillDemandsRequiredInvocationDefault(t *testing.T) {
	t.Parallel()
	type config struct {
		Seed string
		Mode string
	}

	var seed cli.Destination[config, string]
	calls := 0
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			seed = root.Values.String(&root.Config.Seed)
			domain := root.Values.Domain(
				func(_ context.Context, _ *config, dependencies cli.Dependencies, builder *cli.ValueDomainBuilder[string]) error {
					value, ok := dependencies.Get(seed)
					if !ok {
						return errors.New("required seed unavailable")
					}
					builder.Value(value, value)
					return nil
				},
				seed,
			)
			mode := root.Values.Value(&root.Config.Mode, domain)
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
				form.ValueFor(mode, "mode")
			})
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatalf("Compile() error = %v", err)
	}

	completionRequest := cli.CompletionRequest{
		Args: []string{""},
		Cursor: cli.CompletionCursor{
			Argument: 0,
		},
		Defaults: []cli.DefaultProvider{
			cli.DefaultsFor[config](func(_ context.Context, supply *cli.DefaultSupply[config]) error {
				calls++
				supply.Set(seed, "prod")
				return nil
			}),
		},
	}
	result, err := app.Complete(t.Context(), completionRequest)
	if err != nil {
		t.Fatalf("Complete() error = %v", err)
	}
	if calls != 1 {
		t.Fatalf("DefaultProvider calls = %d, want 1", calls)
	}
	if !completionDemandContainsValue(result, "prod") {
		t.Fatalf("Completion.Items = %#v, want prod", result.Items)
	}
}

func TestCompletePositionalCallbackStillDemandsRequiredInvocationDefault(t *testing.T) {
	t.Parallel()
	type config struct {
		Seed  string
		Query string
	}

	var seed cli.Destination[config, string]
	calls := 0
	observed := ""
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			seed = root.Values.String(&root.Config.Seed)
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
				form.String(
					&form.Config.Query,
					"query",
				).CompleteBy(
					func(_ context.Context, cfg *config, _ cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
						observed = cfg.Seed
						contribution := cli.CompletionContribution{
							Candidates: []cli.CompletionCandidate{{
								Value: cfg.Seed,
							}},
						}
						return contribution, nil
					},
				).From(seed)
			})
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatalf("Compile() error = %v", err)
	}

	completionRequest := cli.CompletionRequest{
		Args: []string{""},
		Cursor: cli.CompletionCursor{
			Argument: 0,
		},
		Defaults: []cli.DefaultProvider{
			cli.DefaultsFor[config](func(_ context.Context, supply *cli.DefaultSupply[config]) error {
				calls++
				supply.Set(seed, "provided")
				return nil
			}),
		},
	}
	result, err := app.Complete(t.Context(), completionRequest)
	if err != nil {
		t.Fatalf("Complete() error = %v", err)
	}
	if calls != 1 {
		t.Fatalf("DefaultProvider calls = %d, want 1", calls)
	}
	if observed != "provided" {
		t.Fatalf("callback observed seed = %q, want provided", observed)
	}
	if !completionDemandContainsValue(result, "provided") {
		t.Fatalf("Completion.Items = %#v, want provided", result.Items)
	}
}

func TestCompletePositionalStaticDomainStillDemandsStructuralVisibilityInputs(t *testing.T) {
	t.Parallel()
	type config struct {
		Gate  string
		Mode  string
		Extra bool
	}

	var gate cli.Destination[config, string]
	calls := 0
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			gate = root.Values.String(&root.Config.Gate)
			extra := root.Flags.Bool(&root.Config.Extra)
			extra.Long("extra")
			extra.VisibleWhen(root.When.Equal(gate, "yes"))

			domain := cli.Value.Domain(cli.Value.Assign[string](), func(builder *cli.ValueDomainBuilder[string]) {
				builder.Value("prod", "production")
			})
			mode := root.Values.Value(&root.Config.Mode, domain)
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
				form.ValueFor(mode, "mode")
			})
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatalf("Compile() error = %v", err)
	}

	completionRequest := cli.CompletionRequest{
		Args: []string{""},
		Cursor: cli.CompletionCursor{
			Argument: 0,
		},
		Defaults: []cli.DefaultProvider{
			cli.DefaultsFor[config](func(_ context.Context, supply *cli.DefaultSupply[config]) error {
				calls++
				supply.Set(gate, "yes")
				return nil
			}),
		},
	}
	result, err := app.Complete(t.Context(), completionRequest)
	if err != nil {
		t.Fatalf("Complete() error = %v", err)
	}
	if calls != 1 {
		t.Fatalf("DefaultProvider calls = %d, want 1", calls)
	}
	if !completionDemandContainsValue(result, "prod") {
		t.Fatalf("Completion.Items = %#v, want prod", result.Items)
	}
}

func completionDemandContainsValue(result cli.Completion, value string) bool {
	for _, item := range result.Items {
		if item.Value == value {
			return true
		}
	}
	return false
}

type completionDomainModeConfig struct{ Mode string }

type completionDomainModeOtherConfig struct {
	Mode  string
	Other string
}

func TestCompletionSettlesTargetDynamicDomain(t *testing.T) {
	t.Parallel()
	type config = completionDomainModeConfig
	definition := cli.Definition[config]{
		Name: "tool",
		Localization: cli.Localization{
			DefaultLocale: "en",
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			domain := root.Values.Domain(
				func(_ context.Context, _ *config, _ cli.Dependencies, builder *cli.ValueDomainBuilder[string]) error {
					builder.Value("prod", "production")
					return nil
				},
			)
			mode := root.Values.Value(&root.Config.Mode, domain)
			root.Flags.ValueFor(mode).Long("mode")
		},
	}
	app := clitest.Compile(t, definition)

	t.Run("target domain with all invocable visibility", func(t *testing.T) {
		t.Parallel()
		completionRequest := cli.CompletionRequest{
			Args: []string{"--mode", ""},
			Cursor: cli.CompletionCursor{
				Argument: 1,
			},
			Visibility: cli.CompletionVisibilityAllInvocable,
		}
		proof := clitest.Complete(t.Context(), app, completionRequest)
		proof.Require(t, clitest.CompletionItemAt(0).Value("prod"))
	})

	t.Run("reference projection failure", func(t *testing.T) {
		t.Parallel()
		completionRequest := cli.CompletionRequest{
			Args: []string{"--mode", ""},
			Cursor: cli.CompletionCursor{
				Argument: 1,
			},
			Locale: "not_a_locale",
		}
		if _, err := app.Complete(t.Context(), completionRequest); err == nil {
			t.Fatal("Complete() accepted invalid locale after domain materialization")
		}
	})
}

func TestCompletionDynamicDomainPreservesSettledLocaleSelector(t *testing.T) {
	t.Parallel()
	type config struct {
		Locale string
		Mode   string
	}
	definition := cli.Definition[config]{
		Name: "tool",
		Localization: cli.Localization{
			DefaultLocale: "en",
			Bundles: []cli.TranslationBundle{
				{
					Locale: "fr",
				},
			},
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			locale := root.Values.String(&root.Config.Locale)
			root.Flags.ValueFor(locale).LocaleSelector().Occurrences(cli.Count.Optional()).Long("locale")
			domain := root.Values.Domain(
				func(_ context.Context, _ *config, _ cli.Dependencies, builder *cli.ValueDomainBuilder[string]) error {
					builder.Value("prod", "production")
					return nil
				},
			)
			mode := root.Values.Value(&root.Config.Mode, domain)
			root.Flags.ValueFor(mode).Long("mode")
		},
	}
	app := clitest.Compile(t, definition)
	request := cli.CompletionRequest{
		Args: []string{"--locale", "fr", "--mode", ""},
		Cursor: cli.CompletionCursor{
			Argument: 3,
		},
	}

	result, err := app.Complete(t.Context(), request)
	if err != nil {
		t.Fatalf("Complete() error = %v", err)
	}
	if result.Locale != "fr" {
		t.Fatalf("Completion.Locale = %q, want fr", result.Locale)
	}
	if len(result.Items) != 1 || result.Items[0].Value != "prod" {
		t.Fatalf("Completion.Items = %#v, want one prod candidate", result.Items)
	}
}

func TestCompletionProjectsOnlyTargetDomainCandidates(t *testing.T) {
	t.Parallel()
	type config = completionDomainModeOtherConfig
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			modeDomain := cli.Value.Domain(cli.Value.Assign[string](), func(builder *cli.ValueDomainBuilder[string]) {
				builder.Value("prod", "production")
			})
			otherDomain := cli.Value.Domain(cli.Value.Assign[string](), func(builder *cli.ValueDomainBuilder[string]) {
				builder.Value("other", "other")
			})
			mode := root.Values.Value(&root.Config.Mode, modeDomain)
			root.Values.Value(&root.Config.Other, otherDomain)
			root.Flags.ValueFor(mode).Long("mode")
		},
	}
	app := clitest.Compile(t, definition)
	request := cli.CompletionRequest{
		Args: []string{"--mode", ""},
		Cursor: cli.CompletionCursor{
			Argument: 1,
		},
	}
	proof := clitest.Complete(t.Context(), app, request)
	proof.Require(t,
		clitest.CompletionItemAt(0).Value("prod"),
		clitest.CompletionItemAt(1).Absent(),
	)
}

type completionDynamicDynamicPeerConfig struct {
	Dynamic string
	Peer    string
}

type completionDynamicModeConfig struct{ Mode string }

type completionDynamicConfig struct{}

func TestCompleteFiniteDomainsUseOperationLocalAuthoritativeSnapshot(t *testing.T) {
	t.Parallel()
	t.Run("static", func(t *testing.T) {
		t.Parallel()
		type config = completionDynamicModeConfig
		definition := cli.Definition[config]{
			Name: "tool",
			Declare: func(root *cli.CommandBuilder[config]) {
				domain := cli.Value.Domain(cli.Value.Assign[string](), func(builder *cli.ValueDomainBuilder[string]) {
					canonical := builder.Value("prod", "production")
					builder.Alias("p", canonical)
				})
				mode := root.Values.Value(&root.Config.Mode, domain)
				root.Flags.ValueFor(mode).Long("mode")
			},
		}
		app, err := cli.Compile(definition)
		if err != nil {
			t.Fatalf("Compile() error = %v", err)
		}
		result, err := func() (cli.Completion, error) {
			completionRequest := cli.CompletionRequest{
				Args: []string{"--mode", ""},
				Cursor: cli.CompletionCursor{
					Argument: 1,
				},
				Client: cli.CompletionClient{
					Capabilities: cli.CompletionClientCapabilities{
						CandidateKinds: true,
					},
				},
			}
			proof := clitest.Complete(t.Context(), app, completionRequest)
			proof.Require(t, clitest.CompletionItemAt(0).Present())
			return proof.Completion()
		}()
		if err != nil {
			t.Fatalf("Complete() error = %v", err)
		}
		completionAssertCompletionValues(t, result.Items, "prod", "p")
	})

	t.Run("dynamic once per operation", func(t *testing.T) {
		t.Parallel()
		type config = completionDynamicModeConfig
		calls := 0
		definition := cli.Definition[config]{
			Name: "tool",
			Declare: func(root *cli.CommandBuilder[config]) {
				domain := root.Values.Domain(
					func(_ context.Context, _ *config, _ cli.Dependencies, builder *cli.ValueDomainBuilder[string]) error {
						calls++
						canonical := builder.Value("prod", "production")
						builder.Alias("p", canonical)
						return nil
					},
				)
				mode := root.Values.Value(&root.Config.Mode, domain)
				root.Flags.ValueFor(mode).Long("mode")
			},
		}
		app, err := cli.Compile(definition)
		if err != nil {
			t.Fatalf("Compile() error = %v", err)
		}
		completionRequest := cli.CompletionRequest{
			Args: []string{"--mode", ""},
			Cursor: cli.CompletionCursor{
				Argument: 1,
			},
			Client: cli.CompletionClient{
				Capabilities: cli.CompletionClientCapabilities{
					CandidateKinds: true,
				},
			},
		}
		result, err := app.Complete(t.Context(), completionRequest)
		if err != nil {
			t.Fatalf("Complete() error = %v", err)
		}
		if calls != 1 {
			t.Fatalf("dynamic domain calls = %d, want 1", calls)
		}
		completionAssertCompletionValues(t, result.Items, "prod", "p")

		// The same request in a fresh operation must materialize the domain again.
		second, err := app.Complete(t.Context(), completionRequest)
		if err != nil {
			t.Fatalf("second Complete() error = %v", err)
		}
		if calls != 2 {
			t.Fatalf("dynamic domain calls across two operations = %d, want 2", calls)
		}
		completionAssertCompletionValues(t, second.Items, "prod", "p")
	})
}

func TestCompleteBlockedDynamicDomainPreservesDependencyFailure(t *testing.T) {
	t.Parallel()
	type config struct {
		Source string
		Mode   string
	}
	cause := errors.New("dynamic domain dependency failure")
	language := cli.ValueCodec[string]{
		Name: "source",
		Parse: func(text string) (string, error) {
			if text == "bad" {
				return "", cause
			}
			return text, nil
		},
		Format:   func(value string) string { return value },
		Snapshot: cli.Value.Assign[string](),
	}

	tests := []struct {
		name     string
		optional bool
	}{
		{
			name: "required",
		},
		{
			name:     "optional",
			optional: true,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			calls := 0
			definition := cli.Definition[config]{
				Name: "tool",
				Help: cli.HelpConfig{
					Disabled: true,
				},
				Declare: func(root *cli.CommandBuilder[config]) {
					source := root.Values.Value(&root.Config.Source, language)
					root.Flags.ValueFor(source).Long("source")
					provide := func(context.Context, *config, cli.Dependencies, *cli.ValueDomainBuilder[string]) error {
						calls++
						return nil
					}
					var dependency cli.Dependency = source
					if test.optional {
						dependency = source.OptionalDependency()
					}
					domain := root.Values.Domain(provide, dependency)
					mode := root.Values.Value(&root.Config.Mode, domain)
					root.Flags.ValueFor(mode).Long("mode")
				},
			}
			app := clitest.Compile(t, definition)
			request := cli.CompletionRequest{
				Args: []string{"--source", "bad", "--mode", ""},
				Cursor: cli.CompletionCursor{
					Argument: 3,
				},
			}
			result, err := app.Complete(t.Context(), request)
			if calls != 0 {
				t.Fatalf("dynamic domain calls = %d, want 0", calls)
			}
			if err == nil || !errors.Is(err, cause) {
				t.Fatalf("Complete() error = %v, want dependency cause", err)
			}
			if !result.Partial {
				t.Fatal("Completion.Partial = false, want true")
			}
		})
	}
}

func TestCompleteDynamicDomainFailurePreservesValidPeerAsPartial(t *testing.T) {
	t.Parallel()
	type config = completionDynamicDynamicPeerConfig
	cause := errors.New("dynamic domain failed")
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			domain := root.Values.Domain(
				func(_ context.Context, _ *config, _ cli.Dependencies, builder *cli.ValueDomainBuilder[string]) error {
					builder.Value("uncommitted", "uncommitted")
					return cause
				},
			)
			dynamic := root.Values.Value(&root.Config.Dynamic, domain)
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
				form.ValueFor(dynamic, "dynamic")
			})
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
				form.String(
					&form.Config.Peer,
					"peer",
				).CompleteBy(
					func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
						contribution := cli.CompletionContribution{
							Candidates: []cli.CompletionCandidate{{
								Value: "retained",
							}},
						}
						return contribution, nil
					},
				)
			})
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatal(err)
	}
	request := cli.CompletionRequest{
		Args: []string{""},
		Cursor: cli.CompletionCursor{
			Argument: 0,
		},
	}
	proof := clitest.Complete(t.Context(), app, request)
	proof.Require(t,
		clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticValueDomainProvisionFailure).Present()),
		clitest.CompletionPartial(),
	)
	completion, err := proof.Completion()
	if err == nil || !errors.Is(err, cause) {
		t.Fatalf("Complete() error = %v, want dynamic-domain cause", err)
	}
	if !slices.ContainsFunc(completion.Items, func(item cli.CompletionItem) bool {
		return item.Value == "retained"
	}) {
		t.Fatalf("Completion.Items = %#v, want retained peer", completion.Items)
	}
	if slices.ContainsFunc(completion.Items, func(item cli.CompletionItem) bool {
		return item.Value == "uncommitted"
	}) {
		t.Fatalf("failed domain staged value leaked into partial Completion: %#v", completion.Items)
	}
}

func TestCompleteDynamicDomainFailuresPreserveIndependentCauses(t *testing.T) {
	t.Parallel()

	type config struct {
		First  string
		Second string
	}
	firstCause := errors.New("first dynamic domain failure")
	secondCause := errors.New("second dynamic domain failure")
	firstCalls := 0
	secondCalls := 0
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			firstDomain := root.Values.Domain(
				func(context.Context, *config, cli.Dependencies, *cli.ValueDomainBuilder[string]) error {
					firstCalls++
					return firstCause
				},
			)
			first := root.Values.Value(&root.Config.First, firstDomain)
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
				form.ValueFor(first, "first")
			})

			secondDomain := root.Values.Domain(
				func(context.Context, *config, cli.Dependencies, *cli.ValueDomainBuilder[string]) error {
					secondCalls++
					return secondCause
				},
			)
			second := root.Values.Value(&root.Config.Second, secondDomain)
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
				form.ValueFor(second, "second")
			})
		},
	}
	app := clitest.Compile(t, definition)
	request := cli.CompletionRequest{
		Args: []string{""},
		Cursor: cli.CompletionCursor{
			Argument: 0,
		},
	}

	proof := clitest.Complete(t.Context(), app, request)
	_, err := proof.Completion()
	if err == nil || !errors.Is(err, firstCause) || !errors.Is(err, secondCause) {
		t.Fatalf("Complete() error = %v, want both dynamic-domain causes", err)
	}
	if firstCalls != 1 || secondCalls != 1 {
		t.Fatalf("dynamic domain calls = first %d second %d, want 1/1", firstCalls, secondCalls)
	}
	proof.Require(t,
		clitest.FailsWith(
			clitest.DiagnosticsExactly(clitest.DiagnosticAt(0), clitest.DiagnosticAt(1)),
			clitest.DiagnosticAt(0).Code(cli.DiagnosticValueDomainProvisionFailure),
			clitest.DiagnosticAt(1).Code(cli.DiagnosticValueDomainProvisionFailure),
		),
		clitest.CompletionPartial(),
	)
}

func TestCompletePreservesDynamicDomainFailureAndIndependentCallerCancellation(t *testing.T) {
	t.Parallel()
	type config = completionDynamicModeConfig
	domainFailure := errors.New("dynamic domain failure")
	callerCancellation := errors.New("caller cancellation")
	started := make(chan struct{})
	release := make(chan struct{})
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			domain := root.Values.Domain(
				func(context.Context, *config, cli.Dependencies, *cli.ValueDomainBuilder[string]) error {
					close(started)
					<-release
					return domainFailure
				},
			)
			mode := root.Values.Value(&root.Config.Mode, domain)
			root.Flags.ValueFor(mode).Long("mode")
		},
	}
	app := clitest.Compile(t, definition)
	ctx, cancel := context.WithCancelCause(t.Context())
	type outcome struct {
		completion cli.Completion
		err        error
	}
	result := make(chan outcome, 1)
	go func() {
		completionRequest := cli.CompletionRequest{
			Args: []string{"--mode", ""},
			Cursor: cli.CompletionCursor{
				Argument: 1,
			},
			Client: cli.CompletionClient{
				Capabilities: cli.CompletionClientCapabilities{
					CandidateKinds: true,
				},
			},
		}
		completion, err := app.Complete(ctx, completionRequest)
		result <- outcome{completion: completion, err: err}
	}()
	<-started
	cancel(callerCancellation)
	<-ctx.Done()
	close(release)
	got := <-result
	err := got.err
	if !errors.Is(err, domainFailure) {
		t.Fatalf("Complete() error = %v, want dynamic-domain failure", err)
	}
	if !errors.Is(err, callerCancellation) {
		t.Fatalf("Complete() error = %v, want independent caller cancellation", err)
	}
	if !got.completion.Partial {
		t.Fatalf("Complete() Partial = false with independent caller cancellation and domain failure")
	}
	clitest.Diagnostics(err).Require(t,
		clitest.DiagnosticsExactly(clitest.Diagnostic(cli.DiagnosticValueDomainProvisionFailure)),
	)
}

func TestCompleteEarlierResponseSelectsProviderChildPositionalDynamicDomainOnce(t *testing.T) {
	t.Parallel()
	type config = completionDynamicModeConfig
	providerCalls := 0
	domainCalls := 0
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Dialect.ResponseFiles(true)
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
				providerCalls++
				batch.Command(cli.Command[config]{
					Name: "remote",
					Declare: func(child *cli.CommandBuilder[config]) {
						domain := child.Values.Domain(
							func(_ context.Context, _ *config, _ cli.Dependencies, builder *cli.ValueDomainBuilder[string]) error {
								domainCalls++
								builder.Value("prod", "production")
								return nil
							},
						)
						mode := child.Values.Value(&child.Config.Mode, domain)
						child.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
							form.ValueFor(mode, "mode")
						})
					},
				})
				return nil
			})
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatal(err)
	}
	completionRequest := cli.CompletionRequest{
		Args: []string{"@select", "pr"},
		Cursor: cli.CompletionCursor{
			Argument: 1,
			Byte:     2,
		},
		ResponseFiles: cli.ResponseFileAccess{
			Load: func(_ context.Context, request cli.ResponseFileRequest) (cli.ResponseFile, error) {
				if request.Path != "select" {
					return cli.ResponseFile{}, errors.New("unexpected response path")
				}
				file := cli.ResponseFile{
					Key:      "select",
					Revision: cli.Revision("r1"),
					Content:  []byte("remote"),
				}
				return file, nil
			},
		},
		Client: cli.CompletionClient{
			Match: cli.CompletionMatchOptions{
				Mode: cli.CompletionMatchModePrefix,
				Case: cli.CompletionCaseSensitive,
			},
			Capabilities: cli.CompletionClientCapabilities{
				CandidateKinds: true,
			},
		},
	}
	proof := clitest.Complete(t.Context(), app, completionRequest)
	proof.Require(t,
		clitest.CompletionTargetsExactly(clitest.CompletionTargetAt(0)),
		clitest.CompletionTargetAt(0).Kind(cli.CompletionTargetArgument),
		clitest.CompletionTarget(cli.CompletionTargetArgument).OnSelectedCommand(),
		clitest.CompletionTargetAt(0).On(clitest.Command("remote")).Present(),
		clitest.CompletionTargetAt(0).CommandPathExactly("remote"),
		clitest.CompletionTargetAt(0).Name("mode"),
		clitest.CompletionItemsExactly(clitest.CompletionItem("prod")),
		clitest.CompletionItem("prod").Kind(cli.CompletionCandidateValue),
		clitest.CompletionItem("prod").TargetsExactly(clitest.CompletionTargetAt(0)),
	)
	if providerCalls != 1 || domainCalls != 1 {
		t.Fatalf("provider/domain calls = %d/%d, want 1/1", providerCalls, domainCalls)
	}
}

func TestCompletionDemandsCurrentProviderNamespaceAndReturnsDynamicCommandCandidates(t *testing.T) {
	t.Parallel()
	type config = completionDynamicConfig
	calls := 0
	descendantCalls := 0
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
				calls++
				batch.Command(cli.Command[config]{
					Name: "remote",
					Description: cli.Description{
						Short: "remote command",
					},
					Declare: func(child *cli.CommandBuilder[config]) {
						child.Subcommands.CommandsFrom(func(_ context.Context, descendants *cli.CommandBatch[config]) error {
							descendantCalls++
							descendants.Command(cli.Command[config]{Name: "unrelated-descendant"})
							return nil
						})
					},
				})
				return nil
			})
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatalf("Compile() error = %v", err)
	}
	completionRequest := cli.CompletionRequest{
		Args: []string{""},
		Cursor: cli.CompletionCursor{
			Argument: 0,
		},
		Client: cli.CompletionClient{
			Capabilities: cli.CompletionClientCapabilities{
				Descriptions:   true,
				CandidateKinds: true,
			},
		},
	}
	clitest.Complete(t.Context(), app, completionRequest).Require(t,
		clitest.CompletionItem("remote").Present(),
		clitest.CompletionItem("remote").Kind(cli.CompletionCandidateCommand),
		clitest.CompletionItem("remote").DisplayText("remote"),
		clitest.CompletionItem("remote").Description("remote command"),
		clitest.CompletionItem("remote").DeclarationKind(cli.DeclarationKindCommandEntry),
	)
	if calls != 1 || descendantCalls != 0 {
		t.Fatalf("provider calls = immediate %d descendant %d, want 1/0", calls, descendantCalls)
	}
}

func TestCompletionProviderFailurePreservesAcceptedPeerAsDetachedPartialOperation(t *testing.T) {
	t.Parallel()
	type config = completionDynamicConfig
	cause := errors.New("provider unavailable")
	acceptedCalls := 0
	failedCalls := 0
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
				acceptedCalls++
				batch.Command(cli.Command[config]{
					Name: "remote",
					Description: cli.Description{
						Short: "remote command",
					},
				})
				return nil
			})
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
				failedCalls++
				batch.Command(cli.Command[config]{
					Name: "discarded",
				})
				return cause
			})
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatalf("Compile() error = %v", err)
	}
	invoke := func() (cli.Completion, error) {
		return func() (cli.Completion, error) {
			completionRequest := cli.CompletionRequest{
				Args: []string{""},
				Cursor: cli.CompletionCursor{
					Argument: 0,
				},
				Client: cli.CompletionClient{
					Capabilities: cli.CompletionClientCapabilities{
						Descriptions:   true,
						CandidateKinds: true,
					},
				},
			}
			proof := clitest.Complete(t.Context(), app, completionRequest)
			proof.Require(
				t,
				clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticCommandProviderFailure).Present()),
				clitest.CompletionPartial(),
			)
			return proof.Completion()
		}()
	}
	check := func(label string, result cli.Completion, err error, wantCalls int) {
		t.Helper()
		if err == nil || !errors.Is(err, cause) {
			t.Fatalf("%s Complete() error = %v, want provider cause", label, err)
		}
		if acceptedCalls != wantCalls || failedCalls != wantCalls {
			t.Fatalf(
				"%s provider calls = accepted %d failed %d, want %d each",
				label,
				acceptedCalls,
				failedCalls,
				wantCalls,
			)
		}
		if !result.Partial {
			t.Fatalf("%s completion must be partial: %#v", label, result)
		}
		remote := false
		discarded := false
		for _, item := range result.Items {
			switch item.Value {
			case "remote":
				remote = true
				if item.Kind != cli.CompletionCandidateCommand ||
					item.Declaration.Kind != cli.DeclarationKindCommandEntry ||
					item.Declaration.CommandEntry == 0 {
					t.Fatalf("%s accepted provider completion = %#v", label, item)
				}
			case "discarded":
				discarded = true
			}
		}
		if !remote || discarded {
			t.Fatalf(
				"%s provider completion containment: remote=%v discarded=%v items=%#v",
				label,
				remote,
				discarded,
				result.Items,
			)
		}
		if len(result.Diagnostics) != 1 || result.Diagnostics[0].Code != cli.DiagnosticCommandProviderFailure {
			t.Fatalf("%s provider diagnostics = %#v", label, result.Diagnostics)
		}
	}

	first, firstErr := invoke()
	check("first", first, firstErr, 1)
	first.Items[0].Value = "mutated"
	first.Diagnostics[0].Code = cli.DiagnosticCode("mutated")

	second, secondErr := invoke()
	check("second", second, secondErr, 2)
}

type completionResponseFileConfig struct{}

type completionResponseFileValueConfig struct{ Value string }

func TestCompleteEarlierResponseLoadFailurePreservesUnaffectedPartialObservation(t *testing.T) {
	t.Parallel()
	type config = completionResponseFileConfig
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Dialect.ResponseFiles(true)
			root.Subcommands.Command(cli.Command[config]{
				Name: "child",
			})
		},
	}
	app := clitest.Compile(t, definition)
	cause := errors.New("response load failed")
	completions := 0
	completionRequest := cli.CompletionRequest{
		Args: []string{"@broken", ""},
		Cursor: cli.CompletionCursor{
			Argument: 1,
		},
		ResponseFiles: cli.ResponseFileAccess{
			Load: func(context.Context, cli.ResponseFileRequest) (cli.ResponseFile, error) {
				return cli.ResponseFile{}, cause
			},
			Complete: func(context.Context, cli.ResponseFileCompletionRequest) (cli.CompletionContribution, error) {
				completions++
				return cli.CompletionContribution{}, nil
			},
		},
	}
	proof := clitest.Complete(t.Context(), app, completionRequest)
	proof.Require(t,
		clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticResponseFileLoadFailure).Present()),
		clitest.CompletionPartial(),
		clitest.CompletionReplace(cli.CompletionSpan{
			Argument: 1,
		}),
	)
	_, err := proof.Completion()
	if err == nil || !errors.Is(err, cause) {
		t.Fatalf("Complete() error = %v, want response load cause", err)
	}
	if completions != 0 {
		t.Fatalf("current response completer calls = %d, want 0 after earlier load failure", completions)
	}
}

func TestCompleteEarlierResponseReferencesShareOperationCumulativeBudget(t *testing.T) {
	t.Parallel()
	type config = completionResponseFileValueConfig
	producerCalls := 0
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Dialect.ResponseFiles(true)
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
				form.String(
					&form.Config.Value,
					"value",
				).CompleteBy(
					func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
						producerCalls++
						contribution := cli.CompletionContribution{
							Candidates: []cli.CompletionCandidate{{
								Value: "must-not-run",
							}},
						}
						return contribution, nil
					},
				)
			})
		},
	}
	app := clitest.Compile(t, definition)
	completionRequest := cli.CompletionRequest{
		Args: []string{"@first", "@second", ""},
		Cursor: cli.CompletionCursor{
			Argument: 2,
		},
		Limits: cli.AnalysisLimits{
			ResponseFiles: cli.ResponseFileLimits{
				TotalSourceBytes: 1,
			},
		},
		ResponseFiles: cli.ResponseFileAccess{
			Load: func(_ context.Context, request cli.ResponseFileRequest) (cli.ResponseFile, error) {
				switch request.Path {
				case "first":
					file := cli.ResponseFile{
						Key:      "first",
						Revision: cli.Revision("r1"),
						Content:  []byte(" "),
					}
					return file, nil
				case "second":
					file := cli.ResponseFile{
						Key:      "second",
						Revision: cli.Revision("r1"),
						Content:  []byte(" "),
					}
					return file, nil
				default:
					return cli.ResponseFile{}, errors.New("unexpected response path")
				}
			},
		},
	}
	proof := clitest.Complete(t.Context(), app, completionRequest)
	firstSource := clitest.InputSourceByKey(cli.InputKindResponseFile, "first")
	proof.Require(t,
		clitest.FailsWith(
			clitest.Diagnostic(cli.DiagnosticResponseFileLimitExceeded).Present(),
			clitest.Diagnostic(cli.DiagnosticResponseFileLimitExceeded).Reason("total-source-bytes"),
		),
		clitest.CompletionPartial(),
		clitest.CompletionObservedItemsExactly(),
		clitest.CompletionObservedInputSourcesExactly(cli.InputKindResponseFile, firstSource),
	)
	_, err := proof.Completion()
	if err == nil {
		t.Fatal("Complete() accepted cumulative response-file budget breach")
	}
	if producerCalls != 0 {
		t.Fatalf("cursor producer calls = %d, want 0", producerCalls)
	}
}

func TestStaticCompletionGroupClassificationIsStableAcrossLocalizedHelpTitles(t *testing.T) {
	t.Parallel()

	type config struct{ Verbose, Advanced bool }

	var helpPage cli.HelpPage
	definition := cli.Definition[config]{
		Name: "tool",
		Localization: cli.Localization{
			DefaultLocale: "en",
			Bundles: []cli.TranslationBundle{
				{
					Locale: "fr",
					Translations: cli.Translations{
						"Options":  "Options FR",
						"Advanced": "Options FR",
					},
				},
			},
		},
		Help: cli.HelpConfig{
			Renderer: func(_ context.Context, page cli.HelpPage, _ cli.TextFormat) (string, error) {
				helpPage = page
				return "help", nil
			},
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Flags.HelpGroup("Options", func(flags *cli.Flags[config]) {
				flags.Bool(&root.Config.Verbose).Long("verbose")
			})
			root.Flags.HelpGroup("Advanced", func(flags *cli.Flags[config]) {
				flags.Bool(&root.Config.Advanced).Long("advanced")
			})
		},
	}
	app := clitest.Compile(t, definition)

	var output strings.Builder
	runRequest := cli.RunRequest{
		Args:   []string{"--help"},
		Locale: "fr",
		Stdout: &output,
	}
	err := app.Run(t.Context(), runRequest)
	if err != nil {
		t.Fatalf("Run(--help) error = %v", err)
	}
	if len(helpPage.FlagGroups) == 0 {
		t.Fatal("localized HelpPage has no flag groups")
	}

	var declared cli.HelpFlagGroup
	foundDeclared := false
	for _, group := range helpPage.FlagGroups {
		if group.Kind == cli.HelpGroupDeclared {
			declared = group
			foundDeclared = true
			break
		}
	}
	if !foundDeclared {
		t.Fatalf("HelpPage flag groups = %#v, want declared group", helpPage.FlagGroups)
	}
	// Two distinct source classifications deliberately share one French title.
	// Grouping by translated text would collapse the two identities.
	localizationCollision := map[string]bool{}
	for _, group := range helpPage.FlagGroups {
		if group.Kind != cli.HelpGroupDeclared {
			continue
		}
		localizationCollision[group.Classification.SourceTitle] = group.Title == "Options FR"
	}
	if len(localizationCollision) != 2 || !localizationCollision["Options"] || !localizationCollision["Advanced"] {
		t.Fatalf("independent localized groups lost: %#v", helpPage.FlagGroups)
	}
	if declared.Title != "Options FR" || declared.Classification.SourceTitle != "Options" {
		t.Fatalf(
			"declared Help group = title %q classification %#v",
			declared.Title,
			declared.Classification,
		)
	}

	complete := func(locale cli.Locale) cli.Completion {
		completionRequest := cli.CompletionRequest{
			Args: []string{""},
			Cursor: cli.CompletionCursor{
				Argument: 0,
			},
			Locale: locale,
			Client: cli.CompletionClient{
				Capabilities: cli.CompletionClientCapabilities{
					Groups: true,
				},
			},
		}
		result, err := app.Complete(t.Context(), completionRequest)
		if err != nil {
			t.Fatalf("Complete(%q) error = %v", locale, err)
		}
		return result
	}

	groupID := func(result cli.Completion, spelling string) string {
		for _, item := range result.Items {
			if item.Value != spelling {
				continue
			}
			if item.GroupID == "" {
				t.Fatalf("%s group ID empty in %#v", spelling, result)
			}
			return item.GroupID
		}
		t.Fatalf("%s absent from %#v", spelling, result.Items)
		return ""
	}

	en := complete("en")
	fr := complete("fr")
	enID := groupID(en, "--verbose")
	frID := groupID(fr, "--verbose")
	enAdvancedID := groupID(en, "--advanced")
	frAdvancedID := groupID(fr, "--advanced")
	if enID == enAdvancedID || frID == frAdvancedID || enAdvancedID != frAdvancedID {
		t.Fatalf("distinct groups collapsed or changed with locale: en=%q/%q fr=%q/%q", enID, enAdvancedID, frID, frAdvancedID)
	}
	if enID != frID {
		t.Fatalf(
			"static Completion group ID changed with locale: en %q, fr %q",
			enID,
			frID,
		)
	}
	if frID == declared.Title || frID == declared.Classification.SourceTitle {
		t.Fatalf("Completion group ID %q reused Help display/source title directly", frID)
	}
	seen := map[string]bool{}
	for _, group := range fr.Groups {
		if group.ID == frID || group.ID == frAdvancedID {
			if group.Label != "" {
				t.Fatalf("static Completion group label = %q, want non-display classification", group.Label)
			}
			seen[group.ID] = true
		}
	}
	if len(seen) != 2 {
		t.Fatalf("Completion groups = %#v, want both distinct source classifications", fr.Groups)
	}
}

func completionAssertCompletionValues(t *testing.T, items []cli.CompletionItem, values ...string) {
	t.Helper()
	got := make(map[string]cli.CompletionCandidateKind, len(items))
	for _, item := range items {
		got[item.Value] = item.Kind
	}
	for _, value := range values {
		if got[value] != cli.CompletionCandidateValue {
			t.Fatalf("completion items = %#v; missing value %q", items, value)
		}
	}
}

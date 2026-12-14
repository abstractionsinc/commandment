package clitest_test

import (
	"context"
	"errors"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestProviderLocalizationMaterialization(t *testing.T) {
	t.Parallel()

	accepted, expected := providerLocalizationInspection(t, true, false)
	provider := clitest.RootCommand().ProviderAt(0)
	payload := provider.LocalizationExactly(expected)
	expected.Bundles[0].Translations["remote"] = "mutated after construction"
	inspectionExpectations := []clitest.InspectionExpectation{
		clitest.InspectionReady(),
		clitest.RootCommand().NamespaceCompleteness(cli.CommandNamespaceComplete),
		provider.Outcome(cli.CommandProviderOutcomeAccepted),
		provider.HasLocalization(),
		payload,
		payload,
	}
	accepted.Require(t, inspectionExpectations...)

	absent := providerLocalizationInspectionWithoutPayload(t)
	inspectionExpectations2 := []clitest.InspectionExpectation{
		clitest.InspectionReady(),
		provider.NoLocalization(),
	}
	absent.Require(t, inspectionExpectations2...)
}

func providerLocalizationInspection(t *testing.T, withPayload, truncate bool) (clitest.InspectionResult, cli.Localization) {
	t.Helper()
	type config struct{}
	localization := cli.Localization{
		DefaultLocale: "en",
		Bundles: []cli.TranslationBundle{{
			Locale:       "fr",
			Translations: cli.Translations{"remote": "distant"},
		}},
	}
	run := func(context.Context, *config) error { return nil }
	definition := cli.Definition[config]{
		Name: "tool",
		Run:  run,
		Declare: func(root *cli.CommandBuilder[config]) {
			if truncate {
				for _, code := range []cli.RuleCode{"first", "second"} {
					check := func(context.Context, *config, cli.Dependencies) (bool, error) { return false, nil }
					root.Rule.Check(code, check)
				}
			}
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
				batch.Command(cli.Command[config]{
					Name: "remote",
				})
				if withPayload {
					batch.Localization(localization)
				}
				return nil
			})
		},
	}
	request := cli.InspectionRequest{}
	wantStatus := cli.InspectionStatusReady
	if truncate {
		request.Limits.Diagnostics = 1
		wantStatus = cli.InspectionStatusRejected
	}
	ctx := t.Context()
	app := clitest.Compile(t, definition)
	proof := clitest.Inspect(ctx, app, request)
	raw, err := proof.Inspection()
	if (err != nil) != truncate {
		t.Fatal("invalid provider premise (check 1): (err != nil) != truncate = true, want false")
	}
	if raw.Truncated != truncate {
		t.Fatal("invalid provider premise (check 2): raw.Truncated != truncate = true, want false")
	}
	if raw.Status != wantStatus {
		t.Fatal("invalid provider premise (check 3): raw.Status != wantStatus = true, want false")
	}
	if len(raw.CommandProviders) != 1 {
		t.Fatalf("invalid provider premise (check 4): len(raw.CommandProviders) = %d, want %d", len(raw.CommandProviders), 1)
	}

	for _, provider := range raw.CommandProviders {
		if provider.Outcome != cli.CommandProviderOutcomeAccepted {
			t.Fatal("invalid provider outcome or entries (check 1): provider.Outcome != cli.CommandProviderOutcomeAccepted = true, want false")
		}
		if len(provider.CommandEntries) != 1 {
			t.Fatalf("invalid provider outcome or entries (check 2): len(provider.CommandEntries) = %d, want %d", len(provider.CommandEntries), 1)
		}

		if withPayload && provider.Localization == nil {
			t.Fatalf("provider did not publish localization: %+v", provider)
		}
		if !withPayload && provider.Localization != nil {
			t.Fatalf("provider unexpectedly published localization: %+v", provider)
		}
	}
	return proof, localization
}

func providerLocalizationInspectionWithoutPayload(t *testing.T) clitest.InspectionResult {
	t.Helper()
	proof, _ := providerLocalizationInspection(t, false, false)
	return proof
}

// Diagnostic truncation does not erase retained provider-local authority.
func TestProviderLocalizationUnderTruncation(t *testing.T) {
	t.Parallel()
	accepted, expected := providerLocalizationInspection(t, true, true)
	absent, _ := providerLocalizationInspection(t, false, true)
	provider := clitest.RootCommand().ProviderAt(0)
	failure := clitest.FailsWith(clitest.DiagnosticAt(0).Present())
	inspectionExpectations := []clitest.InspectionExpectation{
		failure,
		provider.HasLocalization(),
		provider.LocalizationExactly(expected),
		provider.EntriesExactly(clitest.Command("remote").CanonicalEntry()),
	}
	accepted.Require(t, inspectionExpectations...)
	inspectionExpectations2 := []clitest.InspectionExpectation{
		failure,
		provider.NoLocalization(),
		provider.EntriesExactly(clitest.Command("remote").CanonicalEntry()),
	}
	absent.Require(t, inspectionExpectations2...)
	if t.Failed() {
		t.Fatal("retained provider-local authority was not proved under unrelated diagnostic truncation")
	}
}

// Empty localization cannot become a present provider snapshot.
func TestProviderRejectsEmptyLocalization(t *testing.T) {
	t.Parallel()
	run := func(context.Context, *struct{}) error { return nil }
	definition := cli.Definition[struct{}]{
		Name: "tool",
		Run:  run,
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[struct{}]) error {
				batch.Command(cli.Command[struct{}]{
					Name: "remote",
				})
				batch.Localization(cli.Localization{})
				return nil
			})
		},
	}
	app := clitest.Compile(t, definition)
	ctx := t.Context()
	proof := clitest.Inspect(ctx, app, cli.InspectionRequest{})
	raw, err := proof.Inspection()
	if err == nil {
		t.Fatal("invalid rejected provider premise (check 1): err is nil, want non-nil")
	}
	if raw.Truncated {
		t.Fatal("invalid rejected provider premise (check 2): raw.Truncated = true, want false")
	}
	if len(raw.CommandProviders) != 1 {
		t.Fatalf("invalid rejected provider premise (check 3): len(raw.CommandProviders) = %d, want %d", len(raw.CommandProviders), 1)
	}

	for _, p := range raw.CommandProviders {
		if p.Outcome == cli.CommandProviderOutcomeAccepted {
			t.Fatal("empty localization was published (check 1): p.Outcome == cli.CommandProviderOutcomeAccepted = true, want false")
		}
		if p.Localization != nil {
			t.Fatal("empty localization was published (check 2): p.Localization is non-nil, want nil")
		}
		if len(p.CommandEntries) != 0 {
			t.Fatalf("empty localization was published (check 3): len(p.CommandEntries) = %d, want %d", len(p.CommandEntries), 0)
		}
	}
	expectations := []clitest.InspectionExpectation{
		clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticInvalidCommandBatch).Present()),
		clitest.RootCommand().ProviderAt(0).NoLocalization(),
		clitest.RootCommand().ProviderAt(0).EntriesExactly(),
	}
	proof.Require(t, expectations...)
}

// An incomplete namespace cannot establish the absence or payload of an
// unpublished provider. Compare the same coordinate in a closed namespace.
func TestMissingProviderLocalizationAuthority(t *testing.T) {
	t.Parallel()
	closed, _ := providerLocalizationInspection(t, true, false)
	ctx := t.Context()
	app := proofBoundaryProviderApplication(t)
	incomplete := clitest.Inspect(ctx, app, cli.InspectionRequest{})
	raw, err := incomplete.Inspection()
	command := raw.Commands[raw.Selection.Command.Root]
	if err == nil {
		t.Fatal("invalid incomplete namespace (check 1): err is nil, want non-nil")
	}
	if raw.Truncated {
		t.Fatal("invalid incomplete namespace (check 2): raw.Truncated = true, want false")
	}
	if command.NamespaceCompleteness != cli.CommandNamespaceIncomplete {
		t.Fatal("invalid incomplete namespace (check 3): command.NamespaceCompleteness != cli.CommandNamespaceIncomplete = true, want false")
	}
	if len(command.CommandProviders) != 1 {
		t.Fatalf("invalid incomplete namespace (check 4): len(command.CommandProviders) = %d, want %d", len(command.CommandProviders), 1)
	}

	missing := clitest.RootCommand().ProviderAt(1)
	retained := clitest.RootCommand().ProviderAt(0)
	failure := clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticCommandProviderFailure).Present())
	incomplete.Require(t, failure, retained.Outcome(cli.CommandProviderOutcomeFailed))
	closed.Require(t, missing.DoesNotExist())
}

// A real command provider publishes its dependency, outcome and committed
// entry identity. A failed provider retains no accepted entries and leaves the
// parent namespace incomplete, so exact entry absence is not provable there.
func TestValueCommandProviderOutcomesAndEntries(t *testing.T) {
	t.Parallel()
	app := valueProviderAcceptedApplication(t)
	ctx := t.Context()
	accepted := clitest.Inspect(ctx, app, cli.InspectionRequest{})
	provider := clitest.RootCommand().ProviderAt(0)
	child := clitest.RootCommand().Command("dynamic")
	second := clitest.RootCommand().Command("second")
	i, err := accepted.Inspection()
	if err != nil {
		t.Fatal("invalid provider premise (check 1): err is non-nil, want nil")
	}
	if i.Truncated {
		t.Fatal("invalid provider premise (check 2): i.Truncated = true, want false")
	}
	if len(i.CommandProviders) != 1 {
		t.Fatalf("invalid provider premise (check 3): len(i.CommandProviders) = %d, want %d", len(i.CommandProviders), 1)
	}

	for id, p := range i.CommandProviders {
		if len(p.CommandEntries) != 2 {
			t.Fatalf("unexpected provider order (check 1): len(p.CommandEntries) = %d, want %d", len(p.CommandEntries), 2)
		}
		if i.CommandEntries[p.CommandEntries[0]].Name != "dynamic" {
			t.Fatal("unexpected provider order (check 2): i.CommandEntries[p.CommandEntries[0]].Name != \"dynamic\" = true, want false")
		}
		if i.CommandEntries[p.CommandEntries[1]].Name != "second" {
			t.Fatal("unexpected provider order (check 3): i.CommandEntries[p.CommandEntries[1]].Name != \"second\" = true, want false")
		}

		accepted.Require(t, clitest.CommandProviderByID(id).EntriesExactly(clitest.CommandEntryByID(p.CommandEntries[0]), clitest.CommandEntryByID(p.CommandEntries[1])))
	}
	schema := clitest.Schema(app)
	reference := clitest.Reference(app, cli.ReferenceOptions{})
	for _, expectation := range []clitest.DeclarationExpectation{provider.Exists(), provider.DependenciesExactly(clitest.RootCommand().ValueAt(0))} {
		schema.Require(t, expectation)
		reference.Require(t, expectation)
		accepted.Require(t, expectation)
	}
	inspectionExpectations := []clitest.InspectionExpectation{
		clitest.InspectionReady(),
		clitest.RootCommand().NamespaceCompleteness(cli.CommandNamespaceComplete),
		provider.Outcome(cli.CommandProviderOutcomeAccepted),
		provider.DependenciesExactly(clitest.RootCommand().ValueAt(0)),
		provider.EntriesExactly(child.CanonicalEntry(), second.CanonicalEntry()),
		child.Exists(),
		child.Origin(cli.DeclarationOriginProvider),
		child.CanonicalEntry().Exists(),
	}
	accepted.Require(t, inspectionExpectations...)

	failed := valueProviderFailedInspection(t)
	inspectionExpectations2 := []clitest.InspectionExpectation{
		clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticCommandProviderFailure).Present()),
		clitest.RootCommand().NamespaceCompleteness(cli.CommandNamespaceIncomplete),
		provider.Outcome(cli.CommandProviderOutcomeFailed),
	}
	failed.Require(t, inspectionExpectations2...)
}

func valueProviderAcceptedApplication(t *testing.T) cli.Application {
	t.Helper()
	type configuration struct{ Registry string }
	run := func(context.Context, *configuration) error { return nil }
	definition := cli.Definition[configuration]{
		Name: "alienctl",
		Run:  run,
		Declare: func(root *cli.CommandBuilder[configuration]) {
			registry := root.Values.String(&root.Config.Registry)
			root.Values.Default(registry, "ready")
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[configuration]) error {
				batch.Command(cli.Command[configuration]{
					Name: "dynamic",
				})
				batch.Command(cli.Command[configuration]{
					Name: "second",
				})
				return nil
			}, registry.OptionalDependency())
		},
	}
	return clitest.Compile(t, definition)
}

func valueProviderFailedInspection(t *testing.T) clitest.InspectionResult {
	t.Helper()
	type configuration struct{ Registry string }
	run := func(context.Context, *configuration) error { return nil }
	definition := cli.Definition[configuration]{
		Name: "alienctl",
		Run:  run,
		Declare: func(root *cli.CommandBuilder[configuration]) {
			registry := root.Values.String(&root.Config.Registry)
			root.Values.Default(registry, "ready")
			provideCommands := func(context.Context, *cli.CommandBatch[configuration]) error {
				return errors.New("provider failed")
			}
			root.Subcommands.CommandsFrom(provideCommands, registry.OptionalDependency())
		},
	}
	app := clitest.Compile(t, definition)
	ctx := t.Context()
	return clitest.Inspect(ctx, app, cli.InspectionRequest{})
}

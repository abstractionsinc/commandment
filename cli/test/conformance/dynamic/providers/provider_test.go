package conformance

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestProviderAuthoringProjectsDeclaredSemantics(t *testing.T) {
	t.Parallel()
	definition := cli.Definition[struct{}]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			root.Subcommands.CommandsFrom(func(context.Context, *cli.CommandBatch[struct{}]) error { return nil })
		},
	}
	app := clitest.Compile(t, definition)
	root := clitest.RootCommand()
	provider := root.ProviderAt(0)
	clitest.Schema(app).Require(t,
		root.ProvidersExactly(provider),
		provider.Exists(),
		provider.DependenciesExactly(),
	)
}

func TestProviderCommandDeclarationUsesParentScopeForHeterogeneousReplacement(t *testing.T) {
	t.Parallel()
	type rootConfig struct{}
	type legacyConfig struct{ Name string }
	type currentConfig struct{ Name string }

	definition := cli.Definition[rootConfig]{
		Name:    "tool",
		Release: cli.Release.Ordered("2", "1", "2"),
		Declare: func(root *cli.CommandBuilder[rootConfig]) {
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[rootConfig]) error {
				legacy := batch.Command(cli.Command[legacyConfig]{
					Name: "legacy",
					Release: cli.ReleaseLifecycle{
						DeprecatedIn: "2",
					},
				})
				current := batch.Command(cli.Command[currentConfig]{
					Name: "current",
					Release: cli.ReleaseLifecycle{
						IntroducedIn: "1",
					},
					Declare: func(child *cli.CommandBuilder[currentConfig]) {
						child.Flags.String(&child.Config.Name).Long("name")
					},
				})
				legacy.ReplacedBy(current)
				oldShortcut := batch.Shortcut(current, cli.CommandShortcut{
					Name:       "old-quick",
					AppendArgs: []string{"--name", "old"},
				})
				newShortcut := batch.Shortcut(current, cli.CommandShortcut{
					Name:       "new-quick",
					AppendArgs: []string{"--name", "new"},
				})
				oldShortcut.ReplacedBy(newShortcut).DefaultFlag("--name", []string{"legacy"})
				return nil
			})
		},
	}
	app := clitest.Compile(t, definition)

	root := clitest.RootCommand()
	legacy := root.Command("legacy").CanonicalEntry()
	current := root.Command("current").CanonicalEntry()
	oldShortcut := root.Shortcut("old-quick")
	newShortcut := root.Shortcut("new-quick")
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{}).Require(t,
		clitest.InspectionReady(),
		root.ProviderAt(0).Outcome(cli.CommandProviderOutcomeAccepted),
		legacy.ReplacedBy(current),
		oldShortcut.ReplacedBy(newShortcut),
		oldShortcut.ShortcutDefaultCount(1),
		oldShortcut.ShortcutDefaultAt(0).Spelling("--name"),
		oldShortcut.ShortcutDefaultAt(0).ValueCount(1),
		oldShortcut.ShortcutDefaultAt(0).ValueAt(0).Text("legacy"),
	)
}

type providerBuilderMisuseConfig struct {
	Value string
}
type concurrencyLocaleRootConfig struct{ Locale string }

type concurrencyLocaleChildConfig struct{ Locale string }

type concurrencyProfileRootConfig struct{ Profile string }

type concurrencyProfileChildConfig struct{ Profile string }

type providerConcurrencyConfig struct{}

func TestProviderFailurePartialInspectionIsDetachedAndOperationLocal(t *testing.T) {
	t.Parallel()
	type config = providerConcurrencyConfig
	acceptedCalls := 0
	failedCalls := 0
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
				acceptedCalls++
				batch.Command(cli.Command[config]{
					Name: "survivor",
				})
				return nil
			})
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
				failedCalls++
				batch.Command(cli.Command[config]{
					Name: "discarded",
				})
				return errors.New("provider failure")
			})
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatal(err)
	}

	check := func(label string, inspection cli.Inspection, err error, wantCalls int) cli.CommandEntryID {
		t.Helper()
		if err == nil || inspection.Status != cli.InspectionStatusRejected || acceptedCalls != wantCalls ||
			failedCalls != wantCalls {
			t.Fatalf(
				"%s partial Inspection = status %v calls %d/%d err %v",
				label,
				inspection.Status,
				acceptedCalls,
				failedCalls,
				err,
			)
		}
		var root cli.CommandInspection
		var survivor, discarded bool
		for _, command := range inspection.Commands {
			switch command.Name {
			case "tool":
				root = command
			case "survivor":
				survivor = true
			case "discarded":
				discarded = true
			}
		}
		if !survivor || discarded || root.NamespaceCompleteness != cli.CommandNamespaceIncomplete {
			t.Fatalf("%s provider containment = survivor %v discarded %v root %#v", label, survivor, discarded, root)
		}
		var acceptedEntry cli.CommandEntryID
		var failedProvider cli.CommandProviderID
		accepted, failed := 0, 0
		for providerID, provider := range inspection.CommandProviders {
			switch provider.Outcome {
			case cli.CommandProviderOutcomeAccepted:
				accepted++
				if len(provider.CommandEntries) != 1 {
					t.Fatalf("%s accepted entries = %#v", label, provider.CommandEntries)
				}
				acceptedEntry = provider.CommandEntries[0]
				entry, ok := inspection.CommandEntries[acceptedEntry]
				if !ok || entry.Provider != providerID || entry.Origin != cli.DeclarationOriginProvider {
					t.Fatalf("%s accepted entry closure = %#v", label, entry)
				}
			case cli.CommandProviderOutcomeFailed:
				failed++
				failedProvider = providerID
				if len(provider.CommandEntries) != 0 {
					t.Fatalf("%s failed provider leaked committed entries: %#v", label, provider.CommandEntries)
				}
			case cli.CommandProviderOutcomeUnknown,
				cli.CommandProviderOutcomeNotNeeded,
				cli.CommandProviderOutcomeRejected,
				cli.CommandProviderOutcomeInvalid,
				cli.CommandProviderOutcomeBlocked,
				cli.CommandProviderOutcomeCanceled:
			}
		}
		if accepted != 1 || failed != 1 || acceptedEntry == 0 || failedProvider == 0 {
			t.Fatalf("%s provider states = %#v", label, inspection.CommandProviders)
		}
		if len(inspection.Diagnostics) != 1 || inspection.Diagnostics[0].Code != cli.DiagnosticCommandProviderFailure ||
			inspection.Diagnostics[0].Provider != failedProvider {
			t.Fatalf(
				"%s provider diagnostic closure = %#v, failed provider %v",
				label,
				inspection.Diagnostics,
				failedProvider,
			)
		}
		return acceptedEntry
	}

	first, firstErr := func() (cli.Inspection, error) {
		request := cli.InspectionRequest{
			Args: []string{"survivor"},
		}
		proof := clitest.Inspect(t.Context(), app, request)
		proof.Require(
			t,
			clitest.InspectionRejected(),
			clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticCommandProviderFailure).Present()),
		)
		return proof.Inspection()
	}()
	entry := check("first", first, firstErr, 1)
	delete(first.CommandEntries, entry)
	for id, provider := range first.CommandProviders {
		provider.CommandEntries = nil
		first.CommandProviders[id] = provider
	}
	for id, command := range first.Commands {
		if command.Name == "tool" {
			command.NamespaceCompleteness = cli.CommandNamespaceComplete
			first.Commands[id] = command
		}
	}
	first.Diagnostics = nil

	request := cli.InspectionRequest{
		Args: []string{"survivor"},
	}
	second, secondErr := app.Inspect(t.Context(), request)
	check("second", second, secondErr, 2)
}

func TestCompletionProviderFailuresPreserveIndependentCauses(t *testing.T) {
	t.Parallel()

	firstCause := errors.New("first provider failure")
	secondCause := errors.New("second provider failure")
	definition := cli.Definition[struct{}]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			root.Subcommands.CommandsFrom(func(context.Context, *cli.CommandBatch[struct{}]) error {
				return firstCause
			})
			root.Subcommands.CommandsFrom(func(context.Context, *cli.CommandBatch[struct{}]) error {
				return secondCause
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
		t.Fatalf("Complete() error = %v, want both provider causes", err)
	}
	proof.Require(t,
		clitest.FailsWith(
			clitest.DiagnosticsExactly(clitest.DiagnosticAt(0), clitest.DiagnosticAt(1)),
			clitest.DiagnosticAt(0).Code(cli.DiagnosticCommandProviderFailure),
			clitest.DiagnosticAt(1).Code(cli.DiagnosticCommandProviderFailure),
		),
		clitest.CompletionPartial(),
	)
}

func TestCompletionPreservesProviderCauseWithIndependentGrammarFailure(t *testing.T) {
	t.Parallel()

	providerCause := errors.New("provider failure")
	providerCalls := 0
	definition := cli.Definition[struct{}]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			child := cli.Command[struct{}]{
				Name: "child",
			}
			root.Subcommands.Command(child)
			root.Subcommands.CommandsFrom(func(context.Context, *cli.CommandBatch[struct{}]) error {
				providerCalls++
				return providerCause
			})
		},
	}
	app := clitest.Compile(t, definition)
	request := cli.CompletionRequest{
		Args: []string{"child", "--unknown", ""},
		Cursor: cli.CompletionCursor{
			Argument: 2,
		},
	}

	proof := clitest.Complete(t.Context(), app, request)
	_, err := proof.Completion()
	if err == nil || !errors.Is(err, providerCause) {
		t.Fatalf("Complete() error = %v, want provider cause", err)
	}
	if providerCalls != 1 {
		t.Fatalf("provider calls = %d, want 1", providerCalls)
	}
	proof.Require(t,
		clitest.FailsWith(
			clitest.DiagnosticsExactly(clitest.DiagnosticAt(0), clitest.DiagnosticAt(1)),
			clitest.Diagnostic(cli.DiagnosticCommandProviderFailure).Present(),
			clitest.Diagnostic(cli.DiagnosticUnknownFlag).Present(),
		),
		clitest.CompletionPartial(),
	)
}

func TestInvalidProviderDeclarationValidationIsOperationLocal(t *testing.T) {
	t.Parallel()
	type rootConfig = concurrencyLocaleRootConfig
	type childConfig = concurrencyLocaleChildConfig
	calls := 0
	definition := cli.Definition[rootConfig]{
		Name: "tool",
		Localization: cli.Localization{
			DefaultLocale: "en",
		},
		Declare: func(root *cli.CommandBuilder[rootConfig]) {
			root.Flags.String(&root.Config.Locale).LocaleSelector().Occurrences(cli.Count.Optional()).
				Long("locale")
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[rootConfig]) error {
				calls++
				batch.Command(cli.Command[childConfig]{
					Name: "remote",
					Declare: func(child *cli.CommandBuilder[childConfig]) {
						child.Flags.String(&child.Config.Locale).LocaleSelector().Occurrences(cli.Count.Optional()).
							Long("locale")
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
	for run := 1; run <= 2; run++ {
		inspection, err := func() (cli.Inspection, error) {
			request := cli.InspectionRequest{
				Args: []string{"--locale", "fr", "remote"},
			}
			proof := clitest.Inspect(t.Context(), app, request)
			proof.Require(
				t,
				clitest.InspectionRejected(),
				clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticInvalidCommandBatch).Present()),
			)
			return proof.Inspection()
		}()
		if err == nil || calls != run || len(inspection.Diagnostics) != 1 ||
			inspection.Diagnostics[0].Code != cli.DiagnosticInvalidCommandBatch {
			t.Fatalf(
				"run %d invalid provider declaration = calls %d diagnostics %#v err=%v",
				run,
				calls,
				inspection.Diagnostics,
				err,
			)
		}
	}
}

func TestInspectionDemandMaterializesCanonicalProviderProgramWithAccessAndOperationIsolation(t *testing.T) {
	t.Parallel()
	type rootConfig = concurrencyProfileRootConfig
	type childConfig = concurrencyProfileChildConfig

	calls := 0
	definition := cli.Definition[rootConfig]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[rootConfig]) {
			profile := root.Values.String(&root.Config.Profile)
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[rootConfig]) error {
				calls++
				child := batch.Command(cli.Command[childConfig]{
					Name: "remote",
					Declare: func(child *cli.CommandBuilder[childConfig]) {
						child.Access.Value(profile, &child.Config.Profile)
					},
				})
				batch.Alias(child, cli.CommandAlias{
					Name: "r",
				})
				batch.Shortcut(child, cli.CommandShortcut{
					Name: "old",
					Args: []string{"--reference"},
				})
				batch.Shortcut(cli.CommandPath{"remote"}, cli.CommandShortcut{
					Name: "quick",
					Args: []string{"--fast"},
				})
				return nil
			})
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatalf("Compile() error = %v", err)
	}
	if calls != 0 {
		t.Fatalf("Compile() executed provider %d times", calls)
	}

	inspection, err := func() (cli.Inspection, error) {
		request := cli.InspectionRequest{
			Args: []string{"remote"},
		}
		proof := clitest.Inspect(t.Context(), app, request)
		proof.Require(t, clitest.InspectionReady())
		return proof.Inspection()
	}()
	if err != nil {
		t.Fatalf("Inspect() error = %v", err)
	}
	if calls != 1 {
		t.Fatalf("provider calls after first Inspect = %d, want 1", calls)
	}
	if inspection.Status != cli.InspectionStatusReady || inspection.Selection.Command.Selected == 0 {
		t.Fatalf("inspection status/selection = %#v", inspection)
	}

	var root cli.CommandInspection
	var remote cli.CommandInspection
	for _, command := range inspection.Commands {
		switch command.Name {
		case "tool":
			root = command
		case "remote":
			remote = command
		}
	}
	if root.ID == 0 || remote.ID == 0 {
		t.Fatalf("materialized commands missing: root=%#v remote=%#v", root, remote)
	}
	if root.NamespaceCompleteness != cli.CommandNamespaceComplete {
		t.Fatalf("root namespace state = %v", root.NamespaceCompleteness)
	}
	if len(root.Values) != 1 || len(remote.Access.Values) != 1 || remote.Access.Values[0] != root.Values[0] {
		t.Fatalf("provider-produced Access = %#v; root values = %#v", remote.Access, root.Values)
	}
	if len(inspection.CommandProviders) != 1 {
		t.Fatalf("providers = %#v", inspection.CommandProviders)
	}
	for _, provider := range inspection.CommandProviders {
		if provider.Outcome != cli.CommandProviderOutcomeAccepted || len(provider.CommandEntries) != 4 {
			t.Fatalf("provider inspection = %#v", provider)
		}
		for _, entryID := range provider.CommandEntries {
			entry := inspection.CommandEntries[entryID]
			if entry.Provider != provider.ID {
				t.Fatalf("entry %v provider = %v, want %v", entryID, entry.Provider, provider.ID)
			}
		}
	}

	// A later public operation owns a fresh provider execution and fresh
	// operation-local declaration identities; the compiled Application is not a
	// provider-output cache.
	request := cli.InspectionRequest{
		Args: []string{"remote"},
	}
	second, err := app.Inspect(t.Context(), request)
	if err != nil {
		t.Fatalf("second Inspect() error = %v", err)
	}
	if calls != 2 {
		t.Fatalf("provider calls after second Inspect = %d, want 2", calls)
	}
	if second.Selection.Command.Selected == 0 {
		t.Fatalf("second selection = %#v", second.Selection)
	}
}

func errorsNew(text string) error {
	failure := &externalGuardrailError{
		text: text,
	}
	return failure
}

type externalGuardrailError struct{ text string }

func (e *externalGuardrailError) Error() string { return e.text }
func providerHasDiagnosticCode(err error, code cli.DiagnosticCode) bool {
	for _, diagnostic := range cli.Diagnostics(err).Diagnostics {
		if diagnostic.Code == code {
			return true
		}
	}
	return false
}

func providerRequireDiagnosticCode(t testing.TB, err error, code cli.DiagnosticCode) {
	t.Helper()
	if err == nil {
		t.Fatalf("error = nil, want diagnostic %q", code)
	}
	if !providerHasDiagnosticCode(err, code) {
		t.Fatalf("diagnostics = %#v, want code %q", cli.Diagnostics(err).Diagnostics, code)
	}
}

func providerMustCompilePublic[C any](t testing.TB, definition cli.Definition[C]) cli.Application {
	t.Helper()
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatalf("Compile() error = %v", err)
	}
	return app
}

type operationPreparationFactConfig struct{ Fact string }

func TestRunAndInspectionProviderIncompleteRemainIncomplete(t *testing.T) {
	t.Parallel()
	type config = operationPreparationFactConfig
	handlerCalled := false
	definition := cli.Definition[config]{
		Name: "provider-incomplete",
		Declare: func(root *cli.CommandBuilder[config]) {
			fact := root.Facts.Require(&root.Config.Fact)
			root.Subcommands.CommandsFrom(func(context.Context, *cli.CommandBatch[config]) error { return nil }, fact)
		},
		Run: func(context.Context, *config) error {
			handlerCalled = true
			return nil
		},
	}
	app := clitest.Compile(t, definition)

	runErr := app.Run(t.Context(), cli.RunRequest{})
	if runErr == nil {
		t.Fatal("Run() error = nil, want incomplete invocation to fail closed")
	}
	if handlerCalled {
		t.Fatal("Run() executed handler for incomplete invocation")
	}
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{}).Require(t, clitest.InspectionIncomplete())
}

func TestRunAndInspectionProviderFailureRemainRejected(t *testing.T) {
	t.Parallel()
	cause := errors.New("provider failure")
	definition := cli.Definition[struct{}]{
		Name: "provider-failure",
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			root.Subcommands.CommandsFrom(func(context.Context, *cli.CommandBatch[struct{}]) error { return cause })
		},
		Run: func(context.Context, *struct{}) error { return nil },
	}
	app := clitest.Compile(t, definition)
	args := []string{"remote"}

	runRequest := cli.RunRequest{
		Args: args,
	}
	if err := app.Run(t.Context(), runRequest); !errors.Is(err, cause) {
		t.Fatalf("Run() error = %v, want %v", err, cause)
	}
	request := cli.InspectionRequest{
		Args: args,
	}
	proof := clitest.Inspect(t.Context(), app, request)
	proof.Require(t,
		clitest.InspectionRejected(),
		clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticCommandProviderFailure).Present()),
	)
	_, inspectErr := proof.Inspection()
	if !errors.Is(inspectErr, cause) {
		t.Fatalf("Inspect() error = %v, want %v", inspectErr, cause)
	}
}

func TestRunAndInspectionFactSupplyFailureRemainRejected(t *testing.T) {
	t.Parallel()
	type config = operationPreparationFactConfig
	cause := errors.New("fact supply failure")
	definition := cli.Definition[config]{
		Name: "supply-failure",
		Declare: func(root *cli.CommandBuilder[config]) {
			fact := root.Facts.Require(&root.Config.Fact)
			root.Subcommands.CommandsFrom(func(context.Context, *cli.CommandBatch[config]) error { return nil }, fact)
		},
		Run: func(context.Context, *config) error { return nil },
	}
	app := clitest.Compile(t, definition)
	facts := []cli.FactProvider{
		cli.FactsFor[config](func(context.Context, *cli.FactSupply[config]) error { return cause }),
	}

	runRequest := cli.RunRequest{
		Facts: facts,
	}
	if err := app.Run(t.Context(), runRequest); !errors.Is(err, cause) {
		t.Fatalf("Run() error = %v, want %v", err, cause)
	}
	request := cli.InspectionRequest{
		Facts: facts,
	}
	proof := clitest.Inspect(t.Context(), app, request)
	proof.Require(t,
		clitest.InspectionRejected(),
		clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticFactSupplyFailure).Present()),
	)
	_, inspectErr := proof.Inspection()
	if !errors.Is(inspectErr, cause) {
		t.Fatalf("Inspect() error = %v, want %v", inspectErr, cause)
	}
}

func TestRunPreservesFactSupplyFailureDuringResponseGrammar(t *testing.T) {
	t.Parallel()
	type config = operationPreparationFactConfig
	cause := errors.New("fact supply")
	definition := cli.Definition[config]{
		Name: "response-fact",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Dialect.ResponseFiles(true)
			fact := root.Facts.Require(&root.Config.Fact)
			root.Subcommands.CommandsFrom(func(context.Context, *cli.CommandBatch[config]) error { return nil }, fact)
		},
		Run: func(context.Context, *config) error { return nil },
	}
	app := clitest.Compile(t, definition)
	request := cli.RunRequest{
		Args:  []string{"@source"},
		Facts: []cli.FactProvider{cli.FactsFor[config](func(context.Context, *cli.FactSupply[config]) error { return cause })},
		ResponseFiles: cli.ResponseFileAccess{
			Load: func(context.Context, cli.ResponseFileRequest) (cli.ResponseFile, error) {
				file := cli.ResponseFile{
					Key:      "source",
					Revision: cli.Revision("r1"),
				}
				return file, nil
			},
		},
	}

	if err := app.Run(t.Context(), request); !errors.Is(err, cause) {
		t.Fatalf("Run() error = %v, want %v", err, cause)
	}
}

func TestRunPreservesFactSupplyFailureDuringGrammarAnalysis(t *testing.T) {
	t.Parallel()
	type config = operationPreparationFactConfig
	cause := errors.New("fact supply")
	definition := cli.Definition[config]{
		Name: "grammar-fact",
		Declare: func(root *cli.CommandBuilder[config]) {
			fact := root.Facts.Require(&root.Config.Fact)
			root.Subcommands.CommandsFrom(func(context.Context, *cli.CommandBatch[config]) error { return nil }, fact)
		},
		Run: func(context.Context, *config) error { return nil },
	}
	app := clitest.Compile(t, definition)
	request := cli.RunRequest{
		Facts: []cli.FactProvider{cli.FactsFor[config](func(context.Context, *cli.FactSupply[config]) error { return cause })},
	}

	if err := app.Run(t.Context(), request); !errors.Is(err, cause) {
		t.Fatalf("Run() error = %v, want %v", err, cause)
	}
}

const providerAuthoringCommandmentName = "commandment"

type providerAuthoringRegistryConfig struct{ Registry string }

type providerAuthoringValueConfig struct{ Value string }

func TestCompletionPreservesLateFactSupplyFailureDuringProviderDemand(t *testing.T) {
	t.Parallel()
	type config struct {
		Fact string
	}
	cause := errors.New("late fact supply failure")
	providerCalls := 0
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			fact := root.Facts.Require(&root.Config.Fact)
			provideCommands := func(context.Context, *cli.CommandBatch[config]) error {
				providerCalls++
				return nil
			}
			root.Subcommands.CommandsFrom(provideCommands, fact)
		},
	}
	app := clitest.Compile(t, definition)
	facts := []cli.FactProvider{
		cli.FactsFor[config](func(context.Context, *cli.FactSupply[config]) error {
			return cause
		}),
	}
	request := cli.CompletionRequest{
		Args: []string{""},
		Cursor: cli.CompletionCursor{
			Argument: 0,
		},
		Facts: facts,
	}

	result, err := app.Complete(t.Context(), request)
	if err == nil || !errors.Is(err, cause) {
		t.Fatalf("Complete() error = %v, want fact supply cause", err)
	}
	if !result.Partial {
		t.Fatal("Completion.Partial = false, want true")
	}
	if providerCalls != 0 {
		t.Fatalf("provider calls = %d, want 0", providerCalls)
	}
}

func TestCompletionPreservesLateProviderCauseOnPendingFlagValue(t *testing.T) {
	t.Parallel()
	type config struct {
		Mode string
	}
	cause := errors.New("late provider failure")
	providerCalls := 0
	completionCalls := 0
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			completeMode := func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
				completionCalls++
				contribution := cli.CompletionContribution{
					Candidates: []cli.CompletionCandidate{
						{
							Value: "fast",
						},
					},
				}
				return contribution, nil
			}
			root.Flags.String(&root.Config.Mode).
				CompleteBy(completeMode).
				Long("mode")
			provideCommands := func(context.Context, *cli.CommandBatch[config]) error {
				providerCalls++
				return cause
			}
			root.Subcommands.CommandsFrom(provideCommands)
		},
	}
	app := clitest.Compile(t, definition)
	request := cli.CompletionRequest{
		Args: []string{"--mode", ""},
		Cursor: cli.CompletionCursor{
			Argument: 1,
		},
	}

	result, err := app.Complete(t.Context(), request)
	if err == nil || !errors.Is(err, cause) {
		t.Fatalf("Complete() error = %v, want provider cause", err)
	}
	if !result.Partial {
		t.Fatal("Completion.Partial = false, want true")
	}
	if providerCalls != 1 || completionCalls != 1 {
		t.Fatalf("calls = provider %d completion %d, want 1/1", providerCalls, completionCalls)
	}
	seen := false
	for _, item := range result.Items {
		if item.Value == "fast" {
			seen = true
			break
		}
	}
	if !seen {
		t.Fatalf("Completion.Items = %#v, want fast", result.Items)
	}
}

func TestDynamicProviderClassifiesActiveBuilderLifecycleMisuse(t *testing.T) {
	t.Parallel()
	definition := cli.Definition[struct{}]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[struct{}]) error {
				batch.Command(cli.Command[providerBuilderMisuseConfig]{
					Name: "child",
					Declare: func(child *cli.CommandBuilder[providerBuilderMisuseConfig]) {
						child.Arguments.Form(func(_ *cli.ArgumentFormBuilder[providerBuilderMisuseConfig]) {
							child.Values.String(&child.Config.Value)
						})
					},
				})
				return nil
			})
		},
	}
	app := clitest.Compile(t, definition)
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{}).Require(t,
		clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticBuilderMisuse).Present()),
		clitest.RootCommand().ProviderAt(0).Outcome(cli.CommandProviderOutcomeRejected),
		clitest.RootCommand().ProviderAt(0).EntriesExactly(),
	)
}

func TestDefinitionAuthoringLowersCommandProviderPlanWithoutExecutingIt(t *testing.T) {
	t.Parallel()
	type config = providerAuthoringRegistryConfig
	called := false
	definition := cli.Definition[config]{
		Name: providerAuthoringCommandmentName,
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			registry := root.Values.String(&root.Config.Registry)
			root.Values.Default(registry, "ready")
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
				called = true
				if batch.Config.Registry != "ready" {
					return errorsNew("bad registry")
				}
				batch.Command(cli.Command[struct{}]{
					Name: "dynamic",
				})
				return nil
			}, registry.OptionalDependency())
		},
	}
	app := clitest.Compile(t, definition)
	if called {
		t.Fatal("Compile executed provider callback")
	}
	provider := clitest.RootCommand().ProviderAt(0)
	clitest.Schema(app).Require(t,
		clitest.RootCommand().ProvidersExactly(provider),
		provider.DependenciesExactly(clitest.RootCommand().ValueAt(0)),
		clitest.CommandsExactly(clitest.RootCommand()),
	)
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{}).Require(t,
		clitest.InspectionReady(),
		provider.Outcome(cli.CommandProviderOutcomeAccepted),
	)
	if !called {
		t.Fatal("provider callback did not execute at operation time")
	}
}

func TestDefinitionAuthoringRejectsInvalidCommandProviderDeclarations(t *testing.T) {
	t.Parallel()
	t.Run("nil provider", func(t *testing.T) {
		t.Parallel()
		var provider cli.CommandProvider[struct{}]
		definition := cli.Definition[struct{}]{
			Name:    providerAuthoringCommandmentName,
			Declare: func(root *cli.CommandBuilder[struct{}]) { root.Subcommands.CommandsFrom(provider) },
		}
		_, err := cli.Compile(definition)
		clitest.Diagnostics(err).Require(t, clitest.Diagnostic(cli.DiagnosticInvalidDeclaration).Present())
		providerRequireDiagnosticCode(t, err, cli.DiagnosticInvalidDeclaration)
	})
	t.Run("duplicate dependency", func(t *testing.T) {
		t.Parallel()
		type config = providerAuthoringValueConfig
		definition := cli.Definition[config]{
			Name: providerAuthoringCommandmentName,
			Declare: func(root *cli.CommandBuilder[config]) {
				value := root.Values.String(&root.Config.Value)
				root.Subcommands.CommandsFrom(
					func(context.Context, *cli.CommandBatch[config]) error { return nil },
					value,
					value,
				)
			},
		}
		_, err := cli.Compile(definition)
		clitest.Diagnostics(err).Require(t, clitest.Diagnostic(cli.DiagnosticInvalidDeclaration).Present())
		providerRequireDiagnosticCode(t, err, cli.DiagnosticInvalidDeclaration)
	})
}

type providerBatchConfig struct{}

func TestProviderBatchCaptureRejectsInvalidAtomicContentAndCallbackFailure(t *testing.T) {
	t.Parallel()
	type config = providerBatchConfig
	providers := []struct {
		name     string
		provider cli.CommandProvider[config]
	}{
		{
			name: "alias path is not immediate",
			provider: func(_ context.Context, batch *cli.CommandBatch[config]) error {
				batch.Alias(cli.CommandPath{"parent", "child"}, cli.CommandAlias{
					Name: "alias",
				})
				return nil
			},
		},
		{
			name: "duplicate localization",
			provider: func(_ context.Context, batch *cli.CommandBatch[config]) error {
				batch.Localization(cli.Localization{
					DefaultLocale: "en",
				})
				batch.Localization(cli.Localization{
					DefaultLocale: "en",
				})
				return nil
			},
		},
		{
			name: "empty localization when explicitly declared",
			provider: func(_ context.Context, batch *cli.CommandBatch[config]) error {
				batch.Localization(cli.Localization{})
				return nil
			},
		},
		{
			name: "textual shortcut default requires values",
			provider: func(_ context.Context, batch *cli.CommandBatch[config]) error {
				batch.Shortcut(cli.CommandPath{"child"}, cli.CommandShortcut{
					Name: "quick",
				}).DefaultFlag("--mode", nil)
				return nil
			},
		},
	}
	for _, tc := range providers {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			app := providerMustCompilePublic(t, cli.Definition[config]{
				Name:    "tool",
				Declare: func(root *cli.CommandBuilder[config]) { root.Subcommands.CommandsFrom(tc.provider) },
			})
			provider := clitest.RootCommand().ProviderAt(0)
			clitest.Inspect(t.Context(), app, cli.InspectionRequest{
				Args: []string{"missing"},
			}).Require(
				t,
				clitest.InspectionRejected(),
				clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticInvalidCommandBatch).Present()),
				// A successfully returned but intrinsically malformed batch is Invalid.
				// Rejected is reserved for an otherwise valid batch lost in settlement.
				provider.Outcome(cli.CommandProviderOutcomeInvalid), provider.EntriesExactly(),
			)
		})
	}

	callbackErr := errors.New("provider failed")
	app := providerMustCompilePublic(t, cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
				batch.Command(cli.Command[struct{}]{
					Name: "discarded",
				})
				return callbackErr
			})
		},
	})
	request := cli.InspectionRequest{
		Args: []string{"discarded"},
	}
	proof := clitest.Inspect(t.Context(), app, request)
	proof.Require(
		t,
		clitest.InspectionRejected(),
		clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticCommandProviderFailure).Present()),
	)
	_, err := proof.Inspection()
	if !errors.Is(err, callbackErr) {
		t.Fatalf("callback failure = %v, want %v", err, callbackErr)
	}
}

func TestProviderBatchCapabilityExpiresAfterCallback(t *testing.T) {
	t.Parallel()
	type config = providerBatchConfig
	var retained *cli.CommandBatch[config]
	app := providerMustCompilePublic(t, cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
				retained = batch
				batch.Command(cli.Command[config]{
					Name: "accepted",
				})
				return nil
			})
		},
	})
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{
		Args: []string{"accepted"},
	}).Require(
		t,
		clitest.InspectionReady(),
		clitest.RootCommand().Command("accepted").Exists(),
	)

	panicked := false
	func() {
		defer func() { panicked = recover() != nil }()
		retained.Command(cli.Command[config]{
			Name: "late",
		})
	}()
	if !panicked {
		t.Fatal("provider batch remained usable after callback")
	}
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{
		Args: []string{"late"},
	}).Require(
		t,
		clitest.InspectionRejected(),
		clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticUnknownCommand).Present()),
		clitest.RootCommand().Command("late").ObservedDoesNotExist(),
	)
}

func TestErasedProviderEvaluationCapturesCanonicalBatchProgram(t *testing.T) {
	t.Parallel()
	type config = providerBatchConfig
	app := providerMustCompilePublic(t, cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
				child := batch.Command(cli.Command[struct{}]{
					Name: "child",
				})
				batch.Alias(child, cli.CommandAlias{
					Name: "c",
				})
				return nil
			})
		},
	})
	root := clitest.RootCommand()
	child := root.Command("child")
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{
		Args: []string{"c"},
	}).Require(
		t,
		clitest.InspectionReady(),
		child.Selected(),
		root.Alias("c").Selected(),
	)
}

type providerDemandValueConfig struct{ Value string }

func TestDynamicDomainDemandLeavesFailureAndCancellationClassificationIntact(t *testing.T) {
	t.Parallel()
	sentinel := errors.New("domain failure")
	type config = providerDemandValueConfig
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			domain := root.Values.Domain(
				func(context.Context, *config, cli.Dependencies, *cli.ValueDomainBuilder[string]) error {
					return sentinel
				},
			)
			value := root.Values.Value(&root.Config.Value, domain)
			root.Flags.ValueFor(value).Long("value")
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatalf("Compile() error = %v", err)
	}
	request := cli.InspectionRequest{
		Args: []string{"--value=x"},
	}
	result := clitest.Inspect(t.Context(), app, request)
	_, gotErr := result.Inspection()
	if !errors.Is(gotErr, sentinel) {
		t.Fatalf("Inspect() error = %v, want dynamic-domain failure", gotErr)
	}

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	inspectionRequest := cli.InspectionRequest{
		Args: []string{"--value=x"},
	}
	_, gotErr = app.Inspect(ctx, inspectionRequest)
	if !errors.Is(gotErr, context.Canceled) {
		t.Fatalf("canceled Inspect() error = %v, want context.Canceled", gotErr)
	}
}

type providerLocalizationConfig struct{}

func TestProviderIndependentLocalizationOwnsMaterializedPresentation(t *testing.T) {
	t.Parallel()
	type config = providerLocalizationConfig
	definition := cli.Definition[config]{
		Name: "tool",
		Localization: cli.Localization{
			DefaultLocale: "en",
			Bundles: []cli.TranslationBundle{{
				Locale: "fr",
				Translations: cli.Translations{
					"remote command": "application translation must not win",
				},
			}},
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
				batch.Localization(cli.Localization{
					DefaultLocale: "en",
					Bundles: []cli.TranslationBundle{{
						Locale: "fr",
						Translations: cli.Translations{
							"remote command": "commande distante",
						},
					}},
				})
				batch.Command(cli.Command[config]{
					Name: "remote",
					Description: cli.Description{
						Short: "remote command",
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
		Locale: "fr",
		Client: cli.CompletionClient{
			Capabilities: cli.CompletionClientCapabilities{
				Descriptions: true,
			},
		},
	}
	clitest.Complete(t.Context(), app, completionRequest).Require(t, clitest.CompletionItem("remote").Presentation("remote", "commande distante"))

	clitest.Inspect(t.Context(), app, cli.InspectionRequest{
		Args:   []string{"remote"},
		Locale: "fr",
	}).Require(t,
		clitest.InspectionReady(),
		clitest.Command("remote").PresentedDescription(cli.Description{
			Short: "commande distante",
		}),
		clitest.RootCommand().ProviderAt(0).LocalizationExactly(cli.Localization{
			DefaultLocale: "en",
			Bundles: []cli.TranslationBundle{{
				Locale: "fr",
				Translations: cli.Translations{
					"remote command": "commande distante",
				},
			}},
		}),
	)
}

func TestProviderIndependentLocalizationOwnsContributedAliasPresentation(t *testing.T) {
	t.Parallel()
	type config = providerLocalizationConfig
	definition := cli.Definition[config]{
		Name: "tool",
		Localization: cli.Localization{
			DefaultLocale: "en",
			Bundles: []cli.TranslationBundle{{
				Locale: "fr",
				Translations: cli.Translations{
					"remote alias": "application alias translation must not win",
				},
			}},
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Subcommands.Command(cli.Command[config]{
				Name: "serve",
			})
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
				batch.Localization(cli.Localization{
					DefaultLocale: "en",
					Bundles: []cli.TranslationBundle{{
						Locale: "fr",
						Translations: cli.Translations{
							"remote alias": "alias distant",
						},
					}},
				})
				batch.Alias(cli.CommandPath{"serve"}, cli.CommandAlias{
					Name: "remote",
					Description: cli.Description{
						Short: "remote alias",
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
		Locale: "fr",
		Client: cli.CompletionClient{
			Capabilities: cli.CompletionClientCapabilities{
				Descriptions: true,
			},
		},
	}
	clitest.Complete(t.Context(), app, completionRequest).Require(t, clitest.CompletionItem("remote").Presentation("remote", "alias distant"))
}

func TestProviderAliasWithoutLocalDescriptionInheritsTargetDescriptionOwner(t *testing.T) {
	t.Parallel()
	type config = providerLocalizationConfig
	definition := cli.Definition[config]{
		Name: "tool",
		Localization: cli.Localization{
			DefaultLocale: "en",
			Bundles: []cli.TranslationBundle{{
				Locale: "fr",
				Translations: cli.Translations{
					"serve command": "commande servir",
				},
			}},
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Subcommands.Command(cli.Command[config]{
				Name: "serve",
				Description: cli.Description{
					Short: "serve command",
				},
			})
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
				batch.Localization(cli.Localization{
					DefaultLocale: "en",
					Bundles: []cli.TranslationBundle{{
						Locale: "fr",
						Translations: cli.Translations{
							"serve command": "provider translation must not win",
						},
					}},
				})
				batch.Alias(cli.CommandPath{"serve"}, cli.CommandAlias{
					Name: "remote",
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
		Locale: "fr",
		Client: cli.CompletionClient{
			Capabilities: cli.CompletionClientCapabilities{
				Descriptions: true,
			},
		},
	}
	clitest.Complete(t.Context(), app, completionRequest).Require(t, clitest.CompletionItem("remote").Presentation("remote", "commande servir"))
}

func TestProviderPublicationMetadataRejectsInvalidLocalizationWithoutOutcomeIdentity(t *testing.T) {
	t.Parallel()
	type config = providerLocalizationConfig
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
				batch.Localization(cli.Localization{
					Bundles: []cli.TranslationBundle{{
						Locale: "fr",
						Translations: cli.Translations{
							"candidate": "candidat",
						},
					}},
				})
				batch.Command(cli.Command[config]{
					Name: "candidate",
				})
				return nil
			})
		},
	}
	app := clitest.Compile(t, definition)
	root := clitest.RootCommand()
	provider := root.ProviderAt(0)
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{}).Require(t,
		clitest.InspectionRejected(),
		clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticInvalidCommandBatch).Present()),
		provider.EntriesExactly(),
		provider.NoLocalization(),
		clitest.Command("candidate").ObservedDoesNotExist(),
		clitest.InspectionObservedCommandProvidersExactly(provider),
	)
}

const providerMaterializationToolName = "tool"

type (
	providerMaterializationAccessKind     int
	providerMaterializationRelation       int
	providerMaterializationRelationFamily int
)

type providerMaterializationRootConfig struct{}

type providerMaterializationTargetConfig struct{}

type providerMaterializationProviderConfig struct{}

type providerMaterializationBulkConfig struct{}

type providerMaterializationValueDecoyConfig struct{ Value string }

type providerMaterializationValueCopyConfig struct {
	Value string
	Copy  string
}

type providerMaterializationProfileRootConfig struct{ Profile string }

type providerMaterializationProfilePairModeChildConfig struct {
	Profile string
	Pair    providerTokenPairValue
	Mode    string
}

type providerMaterializationLocaleRootConfig struct{ Locale string }

type providerMaterializationLocaleChildConfig struct{ Locale string }

type providerMaterializationSourceValueOptionalStateConfig struct {
	Source   string
	Value    string
	Optional cli.OptionalValue[string]
	State    cli.OptionalValue[cli.ValueState]
}

type providerMaterializationSourceConfig struct{ Source string }

type providerMaterializationSeedLocalConfig struct {
	Seed  string
	Local string
}

type providerMaterializationSeedPathConfig struct {
	Seed string
	Path string
}

type providerMaterializationConfig struct{}

type providerMaterializationSourceValueConfig struct {
	Source string
	Value  string
}

func TestProviderSettlementConvergesConcurrentDemandWithoutOrderWinner(t *testing.T) {
	t.Parallel()
	type config = providerMaterializationConfig
	var calls [3]atomic.Int32
	definition := cli.Definition[config]{
		Name: providerMaterializationToolName,
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
				calls[0].Add(1)
				batch.Command(cli.Command[config]{Name: "first"})
				return nil
			})
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
				calls[1].Add(1)
				batch.Command(cli.Command[config]{Name: "second"})
				batch.Alias(cli.CommandPath{"first"}, cli.CommandAlias{Name: "first-alias"})
				return nil
			})
			root.Subcommands.CommandsFrom(func(context.Context, *cli.CommandBatch[config]) error {
				calls[2].Add(1)
				return nil
			})
		},
	}
	app := providerMustCompilePublic(t, definition)
	inspection, err := app.Inspect(t.Context(), cli.InspectionRequest{})
	if err != nil {
		t.Fatalf("Inspect() error = %v", err)
	}
	inspectedRoot := inspection.Commands[inspection.Selection.Command.Root]
	for _, id := range inspectedRoot.CommandProviders {
		if outcome := inspection.CommandProviders[id].Outcome; outcome != cli.CommandProviderOutcomeAccepted {
			t.Fatalf("provider %d outcome = %v, want accepted", id, outcome)
		}
	}
	if calls[0].Load() != 1 || calls[1].Load() != 1 || calls[2].Load() != 1 {
		t.Fatalf("provider calls = (%d,%d,%d), want (1,1,1)", calls[0].Load(), calls[1].Load(), calls[2].Load())
	}

	// Settlement is once per operation, not once per Application. A fresh
	// operation must execute each provider exactly once again.
	second, err := app.Inspect(t.Context(), cli.InspectionRequest{})
	if err != nil {
		t.Fatalf("second Inspect() error = %v", err)
	}
	secondRoot := second.Commands[second.Selection.Command.Root]
	for _, id := range secondRoot.CommandProviders {
		if outcome := second.CommandProviders[id].Outcome; outcome != cli.CommandProviderOutcomeAccepted {
			t.Fatalf("second-operation provider %d outcome = %v, want accepted", id, outcome)
		}
	}
	if calls[0].Load() != 2 || calls[1].Load() != 2 || calls[2].Load() != 2 {
		t.Fatalf("second-operation provider calls = (%d,%d,%d), want (2,2,2)", calls[0].Load(), calls[1].Load(), calls[2].Load())
	}
}

func TestProviderConcurrentSettlementPreservesCanonicalEntryOrder(t *testing.T) {
	t.Parallel()
	type config = providerMaterializationConfig
	definition := cli.Definition[config]{
		Name: providerMaterializationToolName,
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
				batch.Command(cli.Command[config]{Name: "first"})
				return nil
			})
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
				batch.Command(cli.Command[config]{Name: "second"})
				batch.Alias(cli.CommandPath{"first"}, cli.CommandAlias{Name: "first-alias"})
				return nil
			})
			root.Subcommands.CommandsFrom(func(context.Context, *cli.CommandBatch[config]) error { return nil })
		},
	}
	bad := 0
	for range 256 {
		app := providerMustCompilePublic(t, definition)
		inspection, err := app.Inspect(t.Context(), cli.InspectionRequest{})
		if err != nil {
			t.Fatalf("Inspect() error = %v", err)
		}
		inspectedRoot := inspection.Commands[inspection.Selection.Command.Root]
		var entries []string
		for _, id := range inspectedRoot.CommandEntries {
			entry := inspection.CommandEntries[id]
			if len(entry.TargetPath) == 0 {
				t.Fatalf("entry %d has no canonical target path", id)
			}
			target := inspection.Commands[entry.TargetPath[len(entry.TargetPath)-1]].Name
			if entry.Kind == cli.CommandEntryAlias {
				entries = append(entries, "alias:"+target)
				continue
			}
			entries = append(entries, target)
		}
		if got, want := fmt.Sprint(entries), fmt.Sprint([]string{"first", "second", "alias:first"}); got != want {
			bad++
			t.Logf("operation %d canonical entry order = %v, want %v", inspection.Selection.Command.Root, got, want)
		}
	}
	if bad != 0 {
		t.Fatalf("%d/256 concurrent settlements published completion order instead of declaration order", bad)
	}
}

func TestProviderPublicationScopeClosesSiblingTargetsWithoutOwningSiblingSubtree(t *testing.T) {
	t.Parallel()
	type rootConfig = providerMaterializationRootConfig
	type targetConfig = providerMaterializationTargetConfig
	type providerConfig = providerMaterializationProviderConfig
	type bulkConfig = providerMaterializationBulkConfig
	type decoyConfig = providerMaterializationValueDecoyConfig
	providerCalls := 0
	app := providerMustCompilePublic(t, cli.Definition[rootConfig]{
		Name: providerMaterializationToolName,
		Declare: func(root *cli.CommandBuilder[rootConfig]) {
			root.Subcommands.Command(cli.Command[targetConfig]{
				Name: "target",
				Declare: func(target *cli.CommandBuilder[targetConfig]) {
					target.Subcommands.CommandsFrom(
						func(_ context.Context, batch *cli.CommandBatch[targetConfig]) error {
							providerCalls++
							batch.Command(cli.Command[providerConfig]{
								Name: "provider-delta",
							})
							return nil
						},
					)
				},
			})
			root.Subcommands.Command(cli.Command[bulkConfig]{
				Name: "bulk",
				Declare: func(bulk *cli.CommandBuilder[bulkConfig]) {
					bulk.Subcommands.Command(cli.Command[decoyConfig]{
						Name: "decoy",
						Declare: func(decoy *cli.CommandBuilder[decoyConfig]) {
							value := decoy.Values.String(&decoy.Config.Value)
							decoy.Flags.ValueFor(value).Long("value")
						},
					})
				},
			})
		},
	})

	root := clitest.RootCommand()
	target := root.Command("target")
	provider := target.ProviderAt(0)
	providerDelta := target.Command("provider-delta")
	decoy := root.Command("bulk").Command("decoy")
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{
		Args: []string{"target"},
	}).Require(t,
		clitest.InspectionReady(),
		provider.Outcome(cli.CommandProviderOutcomeAccepted),
		provider.EntriesExactly(providerDelta.CanonicalEntry()),
		decoy.Flag("--value").Exists(),
	)
	if providerCalls != 1 {
		t.Fatalf("target provider calls = %d, want 1", providerCalls)
	}
}

func TestProviderTargetsSettleAgainstCompleteCanonicalProviderNamespace(t *testing.T) {
	t.Parallel()
	type config = providerMaterializationConfig
	definition := cli.Definition[config]{
		Name: providerMaterializationToolName,
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
				batch.Command(cli.Command[config]{
					Name: "canonical",
				})
				return nil
			})
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
				batch.Alias(cli.CommandPath{"canonical"}, cli.CommandAlias{
					Name: "alias",
				})
				return nil
			})
		},
	}
	app := clitest.Compile(t, definition)
	root := clitest.RootCommand()
	canonical := root.Command("canonical")
	alias := root.Alias("alias")
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{
		Args: []string{"alias"},
	}).Require(t,
		clitest.InspectionReady(),
		alias.Targets(canonical),
		canonical.Selected(),
	)
}

func TestProviderSettlementRejectsSymmetricCollisionAndUnresolvedTargetWithoutOrderWinner(t *testing.T) {
	t.Parallel()
	type config = providerMaterializationConfig
	definition := cli.Definition[config]{
		Name: providerMaterializationToolName,
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Dialect.CommandNormalization(cli.NameNormalizationASCIICaseFold)
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
				batch.Command(cli.Command[config]{
					Name: "same",
				})
				return nil
			})
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
				batch.Command(cli.Command[config]{
					Name: "SAME",
				})
				return nil
			})
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
				batch.Alias(cli.CommandPath{"missing"}, cli.CommandAlias{
					Name: "alias",
				})
				return nil
			})
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
				batch.Command(cli.Command[config]{
					Name: "survivor",
				})
				return nil
			})
		},
	}
	app := clitest.Compile(t, definition)
	root := clitest.RootCommand()
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{
		Args: []string{"survivor"},
	}).Require(t,
		clitest.InspectionRejected(),
		clitest.FailsWith(clitest.DiagnosticAt(0).Code(cli.DiagnosticInvalidCommandBatch)),
		root.Command("same").ObservedDoesNotExist(),
		root.Command("SAME").ObservedDoesNotExist(),
		root.Command("survivor").Exists(),
		root.NamespaceCompleteness(cli.CommandNamespaceIncomplete),
	)
}

func TestProviderCanceledOrFailedDemandSettlesOnceWithoutHiddenRetry(t *testing.T) {
	t.Parallel()
	type config = providerMaterializationConfig
	var calls atomic.Int32
	failure := errors.New("provider failed")
	app := providerMustCompilePublic(t, cli.Definition[config]{
		Name: providerMaterializationToolName,
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
				calls.Add(1)
				batch.Command(cli.Command[config]{
					Name: "discarded",
				})
				return failure
			})
		},
	})
	root := clitest.RootCommand()
	provider := root.ProviderAt(0)
	request := cli.InspectionRequest{
		Args: []string{"discarded"},
	}
	proof := clitest.Inspect(t.Context(), app, request)
	proof.Require(t,
		clitest.InspectionRejected(),
		clitest.FailsWith(clitest.DiagnosticsExactly(clitest.Diagnostic(cli.DiagnosticCommandProviderFailure))),
		provider.Outcome(cli.CommandProviderOutcomeFailed),
		provider.EntriesExactly(),
		root.Command("discarded").ObservedDoesNotExist(),
	)
	_, err := proof.Inspection()
	if !errors.Is(err, failure) {
		t.Fatalf("Inspect() error = %v, want provider failure", err)
	}
	if calls.Load() != 1 {
		t.Fatalf("failed demand provider calls = %d, want 1", calls.Load())
	}

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	before := calls.Load()
	inspectionRequest := cli.InspectionRequest{
		Args: []string{"discarded"},
	}
	canceled := clitest.Inspect(ctx, app, inspectionRequest)
	canceled.Require(t,
		clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticCommandProviderCancellation).Present()),
		root.Command("discarded").ObservedDoesNotExist(),
	)
	_, cancelErr := canceled.Inspection()
	if !errors.Is(cancelErr, context.Canceled) {
		t.Fatalf("pre-canceled Inspect() error = %v", cancelErr)
	}
	if calls.Load() != before {
		t.Fatalf("pre-canceled demand executed provider: before=%d after=%d", before, calls.Load())
	}
}

func TestProviderIndependentFailureRacingWithCancellationRemainsProviderFailure(t *testing.T) {
	t.Parallel()
	type config = providerMaterializationConfig
	failure := errors.New("independent provider failure")
	callerCancellation := errors.New("caller cancellation")
	started := make(chan struct{})
	release := make(chan struct{})
	app := providerMustCompilePublic(t, cli.Definition[config]{
		Name: providerMaterializationToolName,
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Subcommands.CommandsFrom(func(context.Context, *cli.CommandBatch[config]) error {
				close(started)
				<-release
				return failure
			})
		},
	})
	provider := clitest.RootCommand().ProviderAt(0)
	ctx, cancel := context.WithCancelCause(t.Context())
	result := make(chan clitest.InspectionResult, 1)
	go func() { result <- clitest.Inspect(ctx, app, cli.InspectionRequest{}) }()
	<-started
	cancel(callerCancellation)
	<-ctx.Done()
	close(release)
	proof := <-result
	proof.Require(t,
		clitest.InspectionRejected(),
		clitest.FailsWith(clitest.DiagnosticsExactly(clitest.Diagnostic(cli.DiagnosticCommandProviderFailure))),
		provider.Outcome(cli.CommandProviderOutcomeFailed),
		provider.EntriesExactly(),
	)
	_, err := proof.Inspection()
	if !errors.Is(err, failure) {
		t.Fatalf("Inspect() error = %v, want independent provider failure", err)
	}
	if !errors.Is(err, callerCancellation) {
		t.Fatalf("Inspect() error = %v, want independent caller cancellation", err)
	}
}

func TestProviderCallbackPanicPropagatesBeforeAnyConcurrentPeerPublication(t *testing.T) {
	t.Parallel()
	type config = providerMaterializationConfig
	panicValue := errors.New("provider panic")
	definition := cli.Definition[config]{
		Name: providerMaterializationToolName,
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Subcommands.CommandsFrom(func(context.Context, *cli.CommandBatch[config]) error { panic(panicValue) })
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
				batch.Command(cli.Command[config]{
					Name: "peer",
				})
				return nil
			})
		},
	}
	app := providerMustCompilePublic(t, definition)
	var recovered any
	func() {
		defer func() { recovered = recover() }()
		_, _ = clitest.Inspect(t.Context(), app, cli.InspectionRequest{}).Inspection()
	}()
	//nolint:err113,errorlint // Compare exact recovered panic payload; errors.Is would weaken the observed identity contract.
	if recovered != panicValue {
		t.Fatalf("recovered panic = %#v, want exact %#v", recovered, panicValue)
	}
	clitest.Schema(app).Require(t, clitest.CommandsExactly(clitest.RootCommand()))
}

func TestDemandedProviderFailurePreservesIndependentAcceptedPeerAndNoFailedOutput(t *testing.T) {
	t.Parallel()
	type config = providerMaterializationConfig
	providerFailure := errors.New("provider failure")
	failedCalls := 0
	acceptedCalls := 0
	definition := cli.Definition[config]{
		Name: providerMaterializationToolName,
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
				acceptedCalls++
				batch.Command(cli.Command[config]{
					Name: "survivor",
				})
				return nil
			})
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
				failedCalls++
				batch.Command(cli.Command[config]{
					Name: "discarded",
				})
				return providerFailure
			})
		},
	}
	app := clitest.Compile(t, definition)
	root := clitest.RootCommand()
	acceptedProvider := root.ProviderAt(0)
	failedProvider := root.ProviderAt(1)
	request := cli.InspectionRequest{
		Args: []string{"survivor"},
	}
	proof := clitest.Inspect(t.Context(), app, request)
	proof.Require(t,
		clitest.InspectionRejected(),
		clitest.FailsWith(clitest.DiagnosticsExactly(clitest.Diagnostic(cli.DiagnosticCommandProviderFailure))),
		root.NamespaceCompleteness(cli.CommandNamespaceIncomplete),
		root.Command("survivor").Exists(),
		root.Command("discarded").ObservedDoesNotExist(),
		clitest.InspectionObservedCommandProvidersExactly(acceptedProvider, failedProvider),
		acceptedProvider.Outcome(cli.CommandProviderOutcomeAccepted),
		failedProvider.Outcome(cli.CommandProviderOutcomeFailed),
		failedProvider.EntriesExactly(),
	)
	_, err := proof.Inspection()
	if !errors.Is(err, providerFailure) {
		t.Fatalf("Inspect() error = %v, want provider failure", err)
	}
	if acceptedCalls != 1 || failedCalls != 1 {
		t.Fatalf("provider calls = accepted %d failed %d", acceptedCalls, failedCalls)
	}
}

func TestInvalidProviderPolicyAndAccessRemainInvalidAcrossOperations(t *testing.T) {
	t.Parallel()
	type config = providerMaterializationValueCopyConfig
	tests := []struct {
		name    string
		declare func(*cli.CommandBuilder[config])
	}{
		{
			name: "malformed policy",
			declare: func(child *cli.CommandBuilder[config]) {
				value := child.Values.String(&child.Config.Value)
				child.Rule.Between(value, "z", "a")
			},
		},
		{
			name: "local required Access",
			declare: func(child *cli.CommandBuilder[config]) {
				value := child.Values.String(&child.Config.Value)
				child.Access.Value(value, &child.Config.Copy)
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			providerCalls := 0
			definition := cli.Definition[config]{
				Name: providerMaterializationToolName,
				Declare: func(root *cli.CommandBuilder[config]) {
					root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
						providerCalls++
						batch.Command(cli.Command[config]{
							Name:    "remote",
							Declare: test.declare,
						})
						return nil
					})
				},
			}
			app := clitest.Compile(t, definition)
			root := clitest.RootCommand()
			provider := root.ProviderAt(0)
			for run := 1; run <= 2; run++ {
				clitest.Inspect(t.Context(), app, cli.InspectionRequest{
					Args: []string{"remote"},
				}).Require(t,
					clitest.InspectionRejected(),
					clitest.FailsWith(clitest.DiagnosticsExactly(clitest.Diagnostic(cli.DiagnosticInvalidCommandBatch))),
					root.Command("remote").ObservedDoesNotExist(),
					provider.Outcome(cli.CommandProviderOutcomeInvalid),
					provider.EntriesExactly(),
				)
				if providerCalls != run {
					t.Fatalf("provider calls after run %d = %d, want %d", run, providerCalls, run)
				}
			}
		})
	}
}

func TestProviderCancellationAtPublicationBoundariesHasDeterministicVisibility(t *testing.T) {
	t.Parallel()
	type config = providerMaterializationConfig

	t.Run("during callback", func(t *testing.T) {
		t.Parallel()
		started := make(chan struct{})
		app := providerMustCompilePublic(t, cli.Definition[config]{
			Name: providerMaterializationToolName,
			Declare: func(root *cli.CommandBuilder[config]) {
				root.Subcommands.CommandsFrom(func(ctx context.Context, batch *cli.CommandBatch[config]) error {
					close(started)
					<-ctx.Done()
					batch.Command(cli.Command[config]{
						Name: "late",
					})
					return ctx.Err()
				})
			},
		})
		root := clitest.RootCommand()
		provider := root.ProviderAt(0)
		ctx, cancel := context.WithCancel(t.Context())
		result := make(chan clitest.InspectionResult, 1)
		go func() { result <- clitest.Inspect(ctx, app, cli.InspectionRequest{}) }()
		<-started
		cancel()
		proof := <-result
		proof.Require(t,
			clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticCommandProviderCancellation).Present()),
			root.Command("late").ObservedDoesNotExist(),
			provider.Outcome(cli.CommandProviderOutcomeCanceled),
			provider.EntriesExactly(),
		)
		_, err := proof.Inspection()
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("callback cancellation error = %v", err)
		}
	})

	t.Run("contribution complete before cancellation", func(t *testing.T) {
		t.Parallel()
		contributionReady := make(chan struct{})
		app := providerMustCompilePublic(t, cli.Definition[config]{
			Name: providerMaterializationToolName,
			Declare: func(root *cli.CommandBuilder[config]) {
				root.Subcommands.CommandsFrom(func(ctx context.Context, batch *cli.CommandBatch[config]) error {
					batch.Command(cli.Command[config]{
						Name: "candidate",
					})
					close(contributionReady)
					<-ctx.Done()
					return ctx.Err()
				})
			},
		})
		root := clitest.RootCommand()
		provider := root.ProviderAt(0)
		ctx, cancel := context.WithCancel(t.Context())
		result := make(chan clitest.InspectionResult, 1)
		go func() { result <- clitest.Inspect(ctx, app, cli.InspectionRequest{}) }()
		<-contributionReady
		cancel()
		proof := <-result
		proof.Require(t,
			clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticCommandProviderCancellation).Present()),
			root.Command("candidate").ObservedDoesNotExist(),
			provider.Outcome(cli.CommandProviderOutcomeCanceled),
			provider.EntriesExactly(),
		)
		_, err := proof.Inspection()
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("prepublication cancellation error = %v", err)
		}
	})

	t.Run("after successful publication", func(t *testing.T) {
		t.Parallel()
		app := providerMustCompilePublic(t, cli.Definition[config]{
			Name: providerMaterializationToolName,
			Declare: func(root *cli.CommandBuilder[config]) {
				root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
					batch.Command(cli.Command[config]{
						Name: "accepted",
					})
					return nil
				})
			},
		})
		root := clitest.RootCommand()
		accepted := root.Command("accepted")
		provider := root.ProviderAt(0)
		ctx, cancel := context.WithCancel(t.Context())
		proof := clitest.Inspect(ctx, app, cli.InspectionRequest{})
		cancel()
		proof.Require(t,
			clitest.InspectionReady(),
			clitest.InspectionObservedCommandProvidersExactly(provider),
			provider.Outcome(cli.CommandProviderOutcomeAccepted),
			provider.EntriesExactly(accepted.CanonicalEntry()),
			accepted.Exists(),
		)
	})
	t.Run("canceled operation cannot poison two later operations", func(t *testing.T) {
		t.Parallel()
		started := make(chan struct{})
		var calls atomic.Int32
		app := providerMustCompilePublic(t, cli.Definition[config]{
			Name: providerMaterializationToolName,
			Declare: func(root *cli.CommandBuilder[config]) {
				root.Subcommands.CommandsFrom(func(ctx context.Context, batch *cli.CommandBatch[config]) error {
					if calls.Add(1) == 1 {
						close(started)
						<-ctx.Done()
						return ctx.Err()
					}
					batch.Command(cli.Command[config]{Name: "survivor"})
					return nil
				})
			},
		})
		root := clitest.RootCommand()
		provider := root.ProviderAt(0)
		ctx, cancel := context.WithCancel(t.Context())
		first := make(chan clitest.InspectionResult, 1)
		go func() { first <- clitest.Inspect(ctx, app, cli.InspectionRequest{}) }()
		<-started
		cancel()
		proof := <-first
		proof.Require(t,
			clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticCommandProviderCancellation).Present()),
			provider.Outcome(cli.CommandProviderOutcomeCanceled),
			provider.EntriesExactly(),
			root.Command("survivor").ObservedDoesNotExist(),
		)
		for attempt := 2; attempt <= 3; attempt++ {
			clitest.Inspect(t.Context(), app, cli.InspectionRequest{}).Require(t,
				clitest.InspectionReady(),
				provider.Outcome(cli.CommandProviderOutcomeAccepted),
				root.Command("survivor").Exists(),
			)
			if got := calls.Load(); got != int32(attempt) {
				t.Fatalf("operation %d provider calls = %d, want %d independent callbacks", attempt, got, attempt)
			}
		}
	})
}

func TestProviderPublicationChangedUsesCurrentAcceptedEntryOwnership(t *testing.T) {
	t.Parallel()
	type config = providerMaterializationConfig
	for _, tc := range []struct {
		name       string
		contribute bool
	}{
		{
			name:       "accepted empty provider",
			contribute: false,
		},
		{
			name:       "accepted provider entry",
			contribute: true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			app := providerMustCompilePublic(t, cli.Definition[config]{
				Name: providerMaterializationToolName,
				Declare: func(root *cli.CommandBuilder[config]) {
					root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
						if tc.contribute {
							batch.Command(cli.Command[config]{
								Name: "dynamic",
							})
						}
						return nil
					})
				},
			})
			root := clitest.RootCommand()
			provider := root.ProviderAt(0)
			expectations := []clitest.InspectionExpectation{
				clitest.InspectionReady(),
				clitest.InspectionObservedCommandProvidersExactly(provider),
				provider.Outcome(cli.CommandProviderOutcomeAccepted),
			}
			if tc.contribute {
				expectations = append(expectations, provider.EntriesExactly(root.Command("dynamic").CanonicalEntry()))
			} else {
				expectations = append(expectations, provider.EntriesExactly())
			}
			clitest.Inspect(t.Context(), app, cli.InspectionRequest{}).Require(t, expectations...)
		})
	}
}

func TestOneOperationModelViewKeepsProviderGrammarDomainPolicyLocalizationAndAccessConsistent(t *testing.T) {
	t.Parallel()
	type rootConfig = providerMaterializationProfileRootConfig
	type childConfig = providerMaterializationProfilePairModeChildConfig

	var providerCalls atomic.Int32
	var parserCalls atomic.Int32
	var domainCalls atomic.Int32
	var runConfig childConfig
	definition := cli.Definition[rootConfig]{
		Name: providerMaterializationToolName,
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[rootConfig]) {
			profile := root.Values.String(&root.Config.Profile)
			root.Values.Default(profile, "profiled")
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[rootConfig]) error {
				providerCalls.Add(1)
				batch.Command(cli.Command[childConfig]{
					Name: "remote",
					Description: cli.Description{
						Short: "remote short",
					},
					Declare: func(child *cli.CommandBuilder[childConfig]) {
						child.Access.Value(profile, &child.Config.Profile)

						pair := child.Values.Value(&child.Config.Pair, providerTokenPairCodec())
						child.Arguments.Form(func(form *cli.ArgumentFormBuilder[childConfig]) {
							form.Tokens(pair, "pair", cli.TokenLanguage[providerTokenPairValue]{
								Name:  "provider-pair",
								Count: cli.Count.Exactly(2),
								Parse: func(_ context.Context, tokens []string) (providerTokenPairValue, error) {
									parserCalls.Add(1)
									value := providerTokenPairValue{
										Left:  tokens[0],
										Right: tokens[1],
									}
									return value, nil
								},
								Format: func(value providerTokenPairValue) []string {
									return []string{"provider-" + value.Left, "provider-" + value.Right}
								},
							})
						})

						domain := child.Values.Domain(
							func(_ context.Context, _ *childConfig, _ cli.Dependencies, builder *cli.ValueDomainBuilder[string]) error {
								domainCalls.Add(1)
								canonical := builder.Value("prod", "production")
								builder.Alias("p", canonical)
								return nil
							},
						)
						mode := child.Values.Value(&child.Config.Mode, domain)
						child.Flags.ValueFor(mode).Long("mode")
						child.Rule.Require(mode)
						child.Advisory.Always(cli.Advisory{
							Code:     "mode-ready",
							Severity: cli.NoticeSeverityWarning,
							Message:  "mode ready",
						}).Subject(mode)
					},
					Run: func(_ context.Context, config *childConfig) error {
						runConfig = *config
						return nil
					},
				})
				batch.Localization(cli.Localization{
					DefaultLocale: "en",
					Bundles: []cli.TranslationBundle{{
						Locale: "fr",
						Translations: cli.Translations{
							"remote short": "distant court",
							"mode ready":   "mode pret",
						},
					}},
				})
				return nil
			})
		},
	}
	app := clitest.Compile(t, definition)

	root := clitest.RootCommand()
	remote := root.Command("remote")
	provider := root.ProviderAt(0)
	profile := root.ValueAt(0)
	pair := remote.Argument("pair").Value()
	mode := remote.Flag("--mode").Value()
	domain := mode.Domain(cli.ValueDomainUseDestination)
	canonical := domain.Entry("prod")
	alias := domain.Entry("p")
	notice := clitest.Notice(cli.NoticeAdvisory).Advisory("mode-ready")
	expectedAccess := clitest.ExecutionAccess{
		Values: []clitest.ValueLocator{profile},
	}

	clitest.Inspect(t.Context(), app, cli.InspectionRequest{
		Args:   []string{"remote", "--mode", "p", "left", "right"},
		Locale: "fr",
	}).Require(t,
		clitest.InspectionReady(),
		clitest.DiagnosticsExactly(),
		clitest.EffectiveLocale("fr"),
		remote.Selected(),
		remote.PresentedDescription(cli.Description{
			Short: "distant court",
		}),
		remote.ExecutionAccessExactly(expectedAccess),
		profile.Resolved(),
		profile.Text("profiled"),
		pair.Resolved(),
		pair.CandidateAt(0).Tokens("provider-left", "provider-right"),
		mode.Resolved(),
		mode.Text("prod"),
		clitest.InspectionObservedCommandProvidersExactly(provider),
		provider.Outcome(cli.CommandProviderOutcomeAccepted),
		provider.EntriesExactly(remote.CanonicalEntry()),
		clitest.InspectionObservedValueDomainsExactly(domain),
		domain.Outcome(cli.ValueDomainOutcomeReady),
		domain.EntriesExactly(canonical, alias),
		alias.Canonical(canonical),
		remote.RuleAt(0).Outcome(cli.EvaluationOutcomeSatisfied),
		remote.Advisory("mode-ready").Outcome(cli.AdvisoryOutcomeMatched),
		clitest.NoticesExactly(notice),
		notice.Suppression(cli.NoticeSuppressionNotSuppressed),
	)

	if providerCalls.Load() != 1 || parserCalls.Load() != 1 || domainCalls.Load() != 1 {
		t.Fatalf(
			"one-operation callbacks = provider %d parser %d domain %d, want 1/1/1",
			providerCalls.Load(),
			parserCalls.Load(),
			domainCalls.Load(),
		)
	}

	runRequest := cli.RunRequest{
		Args: []string{"remote", "--mode", "p", "left", "right"},
	}
	if err := app.Run(t.Context(), runRequest); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if runConfig.Profile != "profiled" || runConfig.Mode != "production" || runConfig.Pair.Left != "left" || runConfig.Pair.Right != "right" {
		t.Fatalf("Run() config = %#v, want refined provider destination values", runConfig)
	}
}

func TestRejectedStagedProviderCandidatesLeaveNoPublicationLocalizationOrIdentityResidue(t *testing.T) {
	t.Parallel()
	type config struct{ Name string }
	for _, test := range []struct {
		name        string
		declare     func(*cli.CommandBuilder[config])
		staged      []string
		wantOutcome cli.CommandProviderOutcome
	}{
		{
			name:        "mixed valid command and unresolved relationship",
			wantOutcome: cli.CommandProviderOutcomeRejected,
			staged:      []string{"candidate", "broken"},
			declare: func(root *cli.CommandBuilder[config]) {
				root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
					batch.Localization(cli.Localization{
						DefaultLocale: "en",
					})
					batch.Command(cli.Command[config]{
						Name: "candidate",
					})
					batch.Alias(cli.CommandPath{"missing"}, cli.CommandAlias{
						Name: "broken",
					})
					return nil
				})
			},
		},
		{
			name:        "canonical namespace collision",
			wantOutcome: cli.CommandProviderOutcomeInvalid,
			staged:      []string{"same", "SAME"},
			declare: func(root *cli.CommandBuilder[config]) {
				root.Dialect.CommandNormalization(cli.NameNormalizationASCIICaseFold)
				root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
					batch.Localization(cli.Localization{
						DefaultLocale: "en",
					})
					batch.Command(cli.Command[config]{
						Name: "same",
					})
					batch.Command(cli.Command[config]{
						Name: "SAME",
					})
					return nil
				})
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			app := providerMustCompilePublic(t, cli.Definition[config]{
				Name:    providerMaterializationToolName,
				Declare: test.declare,
			})
			root := clitest.RootCommand()
			provider := root.ProviderAt(0)
			expectations := make([]clitest.InspectionExpectation, 0, 5+len(test.staged))
			expectations = append(expectations,
				clitest.InspectionRejected(),
				clitest.FailsWith(clitest.DiagnosticsExactly(clitest.Diagnostic(cli.DiagnosticInvalidCommandBatch))),
				clitest.InspectionObservedCommandProvidersExactly(provider),
				provider.Outcome(test.wantOutcome),
				provider.EntriesExactly(),
			)
			for _, name := range test.staged {
				expectations = append(expectations, root.Command(name).ObservedDoesNotExist())
			}
			for run := 1; run <= 2; run++ {
				proof := clitest.Inspect(t.Context(), app, cli.InspectionRequest{})
				proof.Require(t, expectations...)
				if _, err := proof.Inspection(); err == nil {
					t.Fatalf("Inspect() run %d accepted rejected staged provider candidate", run)
				}
			}
		})
	}
}

func TestProviderPanicRemainsOrdinaryPanic(t *testing.T) {
	t.Parallel()
	panicValue := &struct{ marker string }{
		marker: "provider panic",
	}
	definition := cli.Definition[struct{}]{
		Name: providerMaterializationToolName,
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			root.Subcommands.CommandsFrom(func(context.Context, *cli.CommandBatch[struct{}]) error {
				panic(panicValue)
			})
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatalf("Compile() error = %v", err)
	}
	defer func() {
		if got := recover(); got != panicValue {
			t.Fatalf("panic = %#v, want original %#v", got, panicValue)
		}
	}()
	_, _ = app.Inspect(t.Context(), cli.InspectionRequest{})
}

func TestProviderProducedLocaleSelectorIsRejectedDuringInvocationAnalysis(t *testing.T) {
	t.Parallel()
	type rootConfig = providerMaterializationLocaleRootConfig
	type childConfig = providerMaterializationLocaleChildConfig
	providerCalls := 0
	definition := cli.Definition[rootConfig]{
		Name: providerMaterializationToolName,
		Localization: cli.Localization{
			DefaultLocale: "en",
		},
		Declare: func(root *cli.CommandBuilder[rootConfig]) {
			root.Flags.String(&root.Config.Locale).LocaleSelector().Occurrences(cli.Count.Optional()).
				Long("locale")
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[rootConfig]) error {
				providerCalls++
				batch.Command(cli.Command[childConfig]{
					Name: "remote",
					Declare: func(child *cli.CommandBuilder[childConfig]) {
						child.Flags.String(&child.Config.Locale).LocaleSelector().Occurrences(cli.Count.Optional()).
							Long("locale")
					},
				})
				return nil
			})
		},
	}
	app := clitest.Compile(t, definition)
	if providerCalls != 0 {
		t.Fatalf("Compile() executed provider %d times", providerCalls)
	}

	root := clitest.RootCommand()
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{
		Args: []string{"--locale", "fr", "remote"},
	}).Require(t,
		clitest.InspectionRejected(),
		clitest.FailsWith(clitest.DiagnosticsExactly(clitest.Diagnostic(cli.DiagnosticInvalidCommandBatch))),
		root.Flag("--locale").LocaleSelector(),
	)
	if providerCalls != 1 {
		t.Fatalf("provider calls = %d, want 1", providerCalls)
	}
}

func TestProviderAccessSelectedAncestorPolarity(t *testing.T) {
	t.Parallel()

	type config = providerMaterializationSourceValueOptionalStateConfig
	type accessKind = providerMaterializationAccessKind
	const (
		accessValue accessKind = iota
		accessOptionalValue
		accessValueState
	)
	type relation = providerMaterializationRelation
	const (
		relationSame relation = iota
		relationAncestor
		relationSibling
		relationDescendant
		relationAcceptedExternal
	)

	apply := func(command *cli.CommandBuilder[config], source cli.Destination[config, string], kind accessKind) {
		switch kind {
		case accessValue:
			command.Access.Value(source, &command.Config.Value)
		case accessOptionalValue:
			command.Access.OptionalValue(source, &command.Config.Optional)
		case accessValueState:
			command.Access.ValueState(source, &command.Config.State)
		}
	}
	definition := func(kind accessKind, relationship relation) cli.Definition[config] {
		definition := cli.Definition[config]{
			Name: providerMaterializationToolName,
			Declare: func(root *cli.CommandBuilder[config]) {
				var accepted cli.Destination[config, string]
				if relationship == relationAcceptedExternal {
					accepted = root.Values.String(&root.Config.Source)
				}
				root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
					switch relationship {
					case relationSame:
						batch.Command(cli.Command[config]{
							Name: "same",
							Declare: func(command *cli.CommandBuilder[config]) {
								source := command.Values.String(&command.Config.Source)
								apply(command, source, kind)
							},
						})
					case relationAncestor:
						batch.Command(cli.Command[config]{
							Name: "parent",
							Declare: func(parent *cli.CommandBuilder[config]) {
								source := parent.Values.String(&parent.Config.Source)
								parent.Subcommands.Command(cli.Command[config]{
									Name: "child",
									Declare: func(child *cli.CommandBuilder[config]) {
										apply(child, source, kind)
									},
								})
							},
						})
					case relationSibling:
						var source cli.Destination[config, string]
						batch.Command(cli.Command[config]{
							Name: "source",
							Declare: func(command *cli.CommandBuilder[config]) {
								source = command.Values.String(&command.Config.Source)
							},
						})
						batch.Command(cli.Command[config]{
							Name: "target",
							Declare: func(command *cli.CommandBuilder[config]) {
								apply(command, source, kind)
							},
						})
					case relationDescendant:
						batch.Command(cli.Command[config]{
							Name: "parent",
							Declare: func(parent *cli.CommandBuilder[config]) {
								var source cli.Destination[config, string]
								parent.Subcommands.Command(cli.Command[config]{
									Name: "source",
									Declare: func(command *cli.CommandBuilder[config]) {
										source = command.Values.String(&command.Config.Source)
									},
								})
								apply(parent, source, kind)
							},
						})
					case relationAcceptedExternal:
						batch.Command(cli.Command[config]{
							Name: "target",
							Declare: func(command *cli.CommandBuilder[config]) {
								apply(command, accepted, kind)
							},
						})
					}
					return nil
				})
			},
		}
		return definition
	}

	tests := []struct {
		name         string
		kind         accessKind
		relationship relation
		valid        bool
	}{
		{
			name:         "value same command",
			kind:         accessValue,
			relationship: relationSame,
			valid:        false,
		},
		{
			name:         "value ancestor",
			kind:         accessValue,
			relationship: relationAncestor,
			valid:        true,
		},
		{
			name:         "value sibling",
			kind:         accessValue,
			relationship: relationSibling,
			valid:        false,
		},
		{
			name:         "value descendant",
			kind:         accessValue,
			relationship: relationDescendant,
			valid:        false,
		},
		{
			name:         "value accepted external ancestor",
			kind:         accessValue,
			relationship: relationAcceptedExternal,
			valid:        true,
		},
		{
			name:         "optional value same command",
			kind:         accessOptionalValue,
			relationship: relationSame,
			valid:        false,
		},
		{
			name:         "optional value ancestor",
			kind:         accessOptionalValue,
			relationship: relationAncestor,
			valid:        true,
		},
		{
			name:         "optional value sibling",
			kind:         accessOptionalValue,
			relationship: relationSibling,
			valid:        false,
		},
		{
			name:         "optional value descendant",
			kind:         accessOptionalValue,
			relationship: relationDescendant,
			valid:        false,
		},
		{
			name:         "optional value accepted external ancestor",
			kind:         accessOptionalValue,
			relationship: relationAcceptedExternal,
			valid:        true,
		},
		{
			name:         "value state same command",
			kind:         accessValueState,
			relationship: relationSame,
			valid:        true,
		},
		{
			name:         "value state ancestor",
			kind:         accessValueState,
			relationship: relationAncestor,
			valid:        true,
		},
		{
			name:         "value state sibling",
			kind:         accessValueState,
			relationship: relationSibling,
			valid:        false,
		},
		{
			name:         "value state descendant",
			kind:         accessValueState,
			relationship: relationDescendant,
			valid:        false,
		},
		{
			name:         "value state accepted external ancestor",
			kind:         accessValueState,
			relationship: relationAcceptedExternal,
			valid:        true,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			app := clitest.Compile(t, definition(test.kind, test.relationship))
			proof := clitest.Inspect(t.Context(), app, cli.InspectionRequest{})
			if test.valid {
				proof.Require(t,
					clitest.InspectionReady(),
					clitest.RootCommand().ProviderAt(0).Outcome(cli.CommandProviderOutcomeAccepted),
				)
				return
			}
			proof.Require(t,
				clitest.InspectionRejected(),
				clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticInvalidCommandBatch).Present()),
				clitest.RootCommand().ProviderAt(0).Outcome(cli.CommandProviderOutcomeInvalid),
			)
		})
	}
}

func TestProviderAccessRejectsForeignAcceptedDestination(t *testing.T) {
	t.Parallel()

	type config = providerMaterializationSourceValueConfig
	var foreign cli.Destination[config, string]
	definition := cli.Definition[config]{
		Name: "foreign",
		Declare: func(root *cli.CommandBuilder[config]) {
			foreign = root.Values.String(&root.Config.Source)
		},
	}
	clitest.Compile(t, definition)

	appDefinition := cli.Definition[config]{
		Name: providerMaterializationToolName,
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
				batch.Command(cli.Command[config]{
					Name: "target",
					Declare: func(command *cli.CommandBuilder[config]) {
						command.Access.Value(foreign, &command.Config.Value)
					},
				})
				return nil
			})
		},
	}
	app := clitest.Compile(t, appDefinition)
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{}).Require(t,
		clitest.InspectionRejected(),
		clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticInvalidCommandBatch).Present()),
		clitest.RootCommand().ProviderAt(0).Outcome(cli.CommandProviderOutcomeInvalid),
	)
}

func TestProviderAccessRejectsStaleLocalDestinationFromPriorOperation(t *testing.T) {
	t.Parallel()

	type config = providerMaterializationSourceValueConfig
	var stale cli.Destination[config, string]
	providerCalls := 0
	definition := cli.Definition[config]{
		Name: providerMaterializationToolName,
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
				providerCalls++
				if providerCalls == 1 {
					batch.Command(cli.Command[config]{
						Name: "source",
						Declare: func(command *cli.CommandBuilder[config]) {
							stale = command.Values.String(&command.Config.Source)
						},
					})
					return nil
				}
				batch.Command(cli.Command[config]{
					Name: "target",
					Declare: func(command *cli.CommandBuilder[config]) {
						command.Access.Value(stale, &command.Config.Value)
					},
				})
				return nil
			})
		},
	}
	app := clitest.Compile(t, definition)

	root := clitest.RootCommand()
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{
		Args: []string{"source"},
	}).Require(t,
		clitest.InspectionReady(),
		root.ProviderAt(0).Outcome(cli.CommandProviderOutcomeAccepted),
		root.Command("source").Exists(),
	)
	if providerCalls != 1 {
		t.Fatalf("provider calls after accepted operation = %d, want 1", providerCalls)
	}

	clitest.Inspect(t.Context(), app, cli.InspectionRequest{
		Args: []string{"target"},
	}).Require(t,
		clitest.InspectionRejected(),
		clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticInvalidCommandBatch).Present()),
		root.ProviderAt(0).Outcome(cli.CommandProviderOutcomeInvalid),
		root.Command("target").ObservedDoesNotExist(),
	)
	if providerCalls != 2 {
		t.Fatalf("provider calls after stale-carrier operation = %d, want 2", providerCalls)
	}
}

func TestProviderRuleAndAdvisoryDestinationPolarityReachesDraft(t *testing.T) {
	t.Parallel()

	type config = providerMaterializationSourceConfig
	type relationFamily = providerMaterializationRelationFamily
	const (
		ruleSubject relationFamily = iota
		ruleDependency
		advisorySubject
		advisoryDependency
	)
	type relation = providerMaterializationRelation
	const (
		relationAcceptedExternal relation = iota
		relationAncestor
		relationSibling
		relationDescendant
	)

	apply := func(command *cli.CommandBuilder[config], source cli.Destination[config, string], family relationFamily) {
		switch family {
		case ruleSubject:
			command.Rule.Check("relation", func(context.Context, *config, cli.Dependencies) (bool, error) { return true, nil }).
				Subject(source)
		case ruleDependency:
			command.Rule.Check("relation", func(context.Context, *config, cli.Dependencies) (bool, error) { return true, nil }).
				DependsOn(source)
		case advisorySubject:
			command.Advisory.Always(cli.Advisory{
				Code:     "relation",
				Severity: cli.NoticeSeverityInformation,
				Message:  "relation",
			}).Subject(source)
		case advisoryDependency:
			command.Advisory.Detect(func(context.Context, *config, cli.Dependencies) (bool, error) { return true, nil }, cli.Advisory{
				Code:     "relation",
				Severity: cli.NoticeSeverityInformation,
				Message:  "relation",
			}).
				DependsOn(source)
		}
	}
	definition := func(family relationFamily, relationship relation) cli.Definition[config] {
		definition := cli.Definition[config]{
			Name: providerMaterializationToolName,
			Declare: func(root *cli.CommandBuilder[config]) {
				var accepted cli.Destination[config, string]
				if relationship == relationAcceptedExternal {
					accepted = root.Values.String(&root.Config.Source)
				}
				root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
					switch relationship {
					case relationAcceptedExternal:
						batch.Command(cli.Command[config]{
							Name: "target",
							Declare: func(command *cli.CommandBuilder[config]) {
								apply(command, accepted, family)
							},
						})
					case relationAncestor:
						batch.Command(cli.Command[config]{
							Name: "parent",
							Declare: func(parent *cli.CommandBuilder[config]) {
								source := parent.Values.String(&parent.Config.Source)
								parent.Subcommands.Command(cli.Command[config]{
									Name: "child",
									Declare: func(child *cli.CommandBuilder[config]) {
										apply(child, source, family)
									},
								})
							},
						})
					case relationSibling:
						var source cli.Destination[config, string]
						batch.Command(cli.Command[config]{
							Name: "source",
							Declare: func(command *cli.CommandBuilder[config]) {
								source = command.Values.String(&command.Config.Source)
							},
						})
						batch.Command(cli.Command[config]{
							Name: "target",
							Declare: func(command *cli.CommandBuilder[config]) {
								apply(command, source, family)
							},
						})
					case relationDescendant:
						batch.Command(cli.Command[config]{
							Name: "parent",
							Declare: func(parent *cli.CommandBuilder[config]) {
								var source cli.Destination[config, string]
								parent.Subcommands.Command(cli.Command[config]{
									Name: "source",
									Declare: func(command *cli.CommandBuilder[config]) {
										source = command.Values.String(&command.Config.Source)
									},
								})
								apply(parent, source, family)
							},
						})
					}
					return nil
				})
			},
		}
		return definition
	}

	families := []struct {
		name   string
		family relationFamily
	}{
		{
			name:   "rule subject",
			family: ruleSubject,
		},
		{
			name:   "rule dependency",
			family: ruleDependency,
		},
		{
			name:   "advisory subject",
			family: advisorySubject,
		},
		{
			name:   "advisory dependency",
			family: advisoryDependency,
		},
	}
	relations := []struct {
		name         string
		relationship relation
		valid        bool
	}{
		{
			name:         "accepted static ancestor",
			relationship: relationAcceptedExternal,
			valid:        true,
		},
		{
			name:         "provider-local ancestor",
			relationship: relationAncestor,
			valid:        true,
		},
		{
			name:         "provider-local sibling",
			relationship: relationSibling,
			valid:        false,
		},
		{
			name:         "provider-local descendant",
			relationship: relationDescendant,
			valid:        false,
		},
	}
	for _, family := range families {
		t.Run(family.name, func(t *testing.T) {
			t.Parallel()
			for _, relationship := range relations {
				t.Run(relationship.name, func(t *testing.T) {
					t.Parallel()
					app := clitest.Compile(t, definition(family.family, relationship.relationship))
					proof := clitest.Inspect(t.Context(), app, cli.InspectionRequest{})
					if !relationship.valid {
						proof.Require(t,
							clitest.InspectionRejected(),
							clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticInvalidCommandBatch).Present()),
							clitest.RootCommand().ProviderAt(0).Outcome(cli.CommandProviderOutcomeInvalid),
						)
						return
					}

					root := clitest.RootCommand()
					var target clitest.CommandLocator
					var source clitest.ValueLocator
					switch relationship.relationship {
					case relationAcceptedExternal:
						target = root.Command("target")
						source = root.ValueAt(0)
					case relationAncestor:
						parent := root.Command("parent")
						target = parent.Command("child")
						source = parent.ValueAt(0)
					default:
						t.Fatalf(
							"valid relationship reached unsupported locator relation %d",
							relationship.relationship,
						)
						return
					}
					expectations := []clitest.InspectionExpectation{
						clitest.InspectionReady(),
						root.ProviderAt(0).Outcome(cli.CommandProviderOutcomeAccepted),
					}
					switch family.family {
					case ruleSubject:
						expectations = append(expectations, target.Rule("relation").SubjectsExactly(source))
					case ruleDependency:
						expectations = append(expectations, target.Rule("relation").DependenciesExactly(source))
					case advisorySubject:
						expectations = append(expectations, target.Advisory("relation").SubjectsExactly(source))
					case advisoryDependency:
						expectations = append(expectations, target.Advisory("relation").DependenciesExactly(source))
					}
					proof.Require(t, expectations...)
				})
			}
		})
	}
}

func TestProviderRuleGroupAcceptedExternalDestinationReachesDraft(t *testing.T) {
	t.Parallel()

	type config = providerMaterializationSeedLocalConfig
	definition := cli.Definition[config]{
		Name: providerMaterializationToolName,
		Declare: func(root *cli.CommandBuilder[config]) {
			seed := root.Values.String(&root.Config.Seed)
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
				batch.Command(cli.Command[config]{
					Name: "target",
					Declare: func(command *cli.CommandBuilder[config]) {
						local := command.Values.String(&command.Config.Local)
						command.Rule.ExactlyOne(seed, local)
					},
				})
				return nil
			})
		},
	}
	app := clitest.Compile(t, definition)

	root := clitest.RootCommand()
	target := root.Command("target")
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{}).Require(t,
		clitest.InspectionReady(),
		root.ProviderAt(0).Outcome(cli.CommandProviderOutcomeAccepted),
		target.RuleAt(0).Kind(cli.RuleExactlyOne),
		target.RuleAt(0).DependenciesExactly(root.ValueAt(0), target.ValueAt(0)),
	)
}

func TestProviderAcceptedExternalDestinationCarrierPaths(t *testing.T) {
	t.Parallel()

	type config = providerMaterializationSeedPathConfig

	t.Run("completion dependency", func(t *testing.T) {
		t.Parallel()
		definition := cli.Definition[config]{
			Name: providerMaterializationToolName,
			Declare: func(root *cli.CommandBuilder[config]) {
				seed := root.Values.String(&root.Config.Seed)
				root.Values.Default(seed, "seed")
				root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
					batch.Command(cli.Command[config]{
						Name: "target",
						Declare: func(child *cli.CommandBuilder[config]) {
							child.Flags.String(&child.Config.Path).CompleteBy(func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
								return cli.CompletionContribution{}, nil
							}).From(seed).
								Long("path")
						},
					})
					return nil
				})
			},
		}
		app := clitest.Compile(t, definition)
		root := clitest.RootCommand()
		clitest.Inspect(t.Context(), app, cli.InspectionRequest{}).Require(t,
			clitest.InspectionReady(),
			root.ProviderAt(0).Outcome(cli.CommandProviderOutcomeAccepted),
			root.Command("target").Flag("--path").Completion().DependenciesExactly(root.ValueAt(0)),
		)
	})

	t.Run("nested provider dependency", func(t *testing.T) {
		t.Parallel()
		definition := cli.Definition[config]{
			Name: providerMaterializationToolName,
			Declare: func(root *cli.CommandBuilder[config]) {
				seed := root.Values.String(&root.Config.Seed)
				root.Values.Default(seed, "seed")
				root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
					batch.Command(cli.Command[config]{
						Name: "target",
						Declare: func(child *cli.CommandBuilder[config]) {
							child.Subcommands.CommandsFrom(
								func(_ context.Context, nested *cli.CommandBatch[config]) error {
									nested.Command(cli.Command[config]{
										Name: "nested",
									})
									return nil
								},
								seed,
							)
						},
					})
					return nil
				})
			},
		}
		app := clitest.Compile(t, definition)
		root := clitest.RootCommand()
		target := root.Command("target")
		clitest.Inspect(t.Context(), app, cli.InspectionRequest{
			Args: []string{"target"},
		}).Require(t,
			clitest.InspectionReady(),
			root.ProviderAt(0).Outcome(cli.CommandProviderOutcomeAccepted),
			target.ProviderAt(0).Outcome(cli.CommandProviderOutcomeAccepted),
			target.ProviderAt(0).DependenciesExactly(root.ValueAt(0)),
			target.Command("nested").Exists(),
		)
	})

	t.Run("shortcut default", func(t *testing.T) {
		t.Parallel()
		definition := cli.Definition[config]{
			Name: providerMaterializationToolName,
			Declare: func(root *cli.CommandBuilder[config]) {
				seed := root.Values.String(&root.Config.Seed)
				root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
					batch.Command(cli.Command[config]{
						Name: "target",
					})
					batch.Shortcut(cli.CommandPath{"target"}, cli.CommandShortcut{
						Name: "shortcut",
					}).Default(seed, "shortcut-seed")
					return nil
				})
			},
		}
		app := clitest.Compile(t, definition)
		root := clitest.RootCommand()
		shortcut := root.Shortcut("shortcut")
		clitest.Inspect(t.Context(), app, cli.InspectionRequest{}).Require(t,
			clitest.InspectionReady(),
			root.ProviderAt(0).Outcome(cli.CommandProviderOutcomeAccepted),
			shortcut.ShortcutDefaultCount(1),
			shortcut.ShortcutDefaultAt(0).Destination(root.ValueAt(0)),
			shortcut.ShortcutDefaultAt(0).Value().Scalar().Text("shortcut-seed"),
		)
	})
}

func TestProviderConditionPreservesOpaqueOperandWithoutLiteral(t *testing.T) {
	t.Parallel()
	type opaque struct {
		N int
	}
	type childConfig struct {
		Opaque opaque
		Mode   string
	}
	definition := cli.Definition[struct{}]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[struct{}]) error {
				command := cli.Command[childConfig]{
					Name: "remote",
					Declare: func(child *cli.CommandBuilder[childConfig]) {
						opaqueValue := child.Values.Destination(&child.Config.Opaque, cli.Value.Assign[opaque]()).Sensitive()
						mode := child.Flags.String(&child.Config.Mode)
						mode.Long("mode")
						mode.AvailableWhen(child.When.Equal(opaqueValue, opaque{
							N: 1,
						}))
					},
				}
				batch.Command(command)
				return nil
			})
		},
	}
	app := clitest.Compile(t, definition)
	root := clitest.RootCommand()
	remote := clitest.Command("remote")
	request := cli.InspectionRequest{
		Args: []string{"remote"},
	}
	clitest.Inspect(t.Context(), app, request).Require(t,
		clitest.InspectionReady(),
		root.ProviderAt(0).Outcome(cli.CommandProviderOutcomeAccepted),
		remote.ConditionAt(0).Expression().OperandAt(0).Sensitive(),
		remote.ConditionAt(0).Expression().OperandAt(0).NoLiteral(),
	)
}

func TestProviderShortcutPreservesTypedDefaultRepresentation(t *testing.T) {
	t.Parallel()
	type opaque struct {
		N int
	}
	type childConfig struct {
		Items  []string
		Labels map[string]int
		Opaque opaque
	}
	definition := cli.Definition[struct{}]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[struct{}]) error {
				command := cli.Command[childConfig]{
					Name: "remote",
					Declare: func(child *cli.CommandBuilder[childConfig]) {
						items := child.Values.Sequence(&child.Config.Items, cli.Value.String())
						labels := child.Values.Keyed(
							&child.Config.Labels,
							cli.Value.Keyed(cli.Value.String(), cli.Value.Int()),
						)
						opaqueValue := child.Values.Destination(&child.Config.Opaque, cli.Value.Assign[opaque]())
						shortcut := child.Shortcut(cli.CommandShortcut{
							Name: "quick",
						})
						shortcut.Default(items, []string{"two", "one"})
						shortcut.Default(labels, map[string]int{"z": 2, "a": 1})
						shortcut.Default(opaqueValue, opaque{
							N: 1,
						}, cli.Source.Sensitive())
					},
				}
				batch.Command(command)
				return nil
			})
		},
	}
	app := clitest.Compile(t, definition)
	root := clitest.RootCommand()
	remote := clitest.Command("remote")
	quick := root.Shortcut("quick")
	sequence := quick.ShortcutDefaultAt(0).Value().Sequence()
	keyed := quick.ShortcutDefaultAt(1).Value().Keyed()
	opaqueValue := quick.ShortcutDefaultAt(2).Value()
	request := cli.InspectionRequest{
		Args: []string{"quick"},
	}
	clitest.Inspect(t.Context(), app, request).Require(t,
		clitest.InspectionReady(),
		root.ProviderAt(0).Outcome(cli.CommandProviderOutcomeAccepted),
		quick.ShortcutDefaultCount(3),
		quick.ShortcutDefaultAt(0).Destination(remote.ValueAt(0)),
		sequence.ElementCount(2),
		sequence.ElementAt(0).Text("two"),
		sequence.ElementAt(1).Text("one"),
		quick.ShortcutDefaultAt(1).Destination(remote.ValueAt(1)),
		keyed.EntryCount(2),
		keyed.EntryAt(0).Key().Text("a"),
		keyed.EntryAt(0).Value().Text("1"),
		keyed.EntryAt(1).Key().Text("z"),
		keyed.EntryAt(1).Value().Text("2"),
		quick.ShortcutDefaultAt(2).Destination(remote.ValueAt(2)),
		opaqueValue.Sensitive(),
		opaqueValue.NoRepresentation(),
	)
}

type providerTokenPairValue struct {
	Left  string
	Right string
}

func providerTokenPairCodec() cli.ValueCodec[providerTokenPairValue] {
	codec := cli.ValueCodec[providerTokenPairValue]{
		Name: "pair-value",
		Parse: func(text string) (providerTokenPairValue, error) {
			return providerTokenPairValue{}, fmt.Errorf("destination codec must not parse token-language input %q", text)
		},
		Format:   func(value providerTokenPairValue) string { return value.Left + ":" + value.Right },
		Snapshot: cli.Value.Assign[providerTokenPairValue](),
	}
	return codec
}

func TestProviderProducedCompletionBlocksFailedOptionalDependency(t *testing.T) {
	t.Parallel()
	type rootConfig struct{}
	type childConfig struct {
		Source string
		Target string
	}
	calls := 0
	sourceLanguage := cli.ValueCodec[string]{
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
	definition := cli.Definition[rootConfig]{
		Name: providerMaterializationToolName,
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[rootConfig]) {
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[rootConfig]) error {
				childCommand := cli.Command[childConfig]{
					Name: "child",
					Declare: func(child *cli.CommandBuilder[childConfig]) {
						source := child.Values.Value(&child.Config.Source, sourceLanguage)
						child.Flags.ValueFor(source).Long("source")
						child.Flags.String(&child.Config.Target).CompleteBy(func(context.Context, *childConfig, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
							calls++
							return cli.CompletionContribution{}, nil
						}).From(source.OptionalDependency()).
							Long("target")
					},
				}
				batch.Command(childCommand)
				return nil
			})
		},
	}
	app := clitest.Compile(t, definition)
	request := cli.CompletionRequest{
		Args: []string{"child", "--source", "bad", "--target", ""},
		Cursor: cli.CompletionCursor{
			Argument: 4,
		},
	}
	_, err := clitest.Complete(t.Context(), app, request).Completion()
	if err == nil {
		t.Fatal("Complete() unexpectedly succeeded with a provider-produced failed optional dependency")
	}
	if calls != 0 {
		t.Fatalf("provider-produced completion callback calls = %d, want 0", calls)
	}
}

func TestCompletionPreservesBlockedProviderDependencyFailure(t *testing.T) {
	t.Parallel()
	type config struct{ Source string }
	cause := errors.New("provider dependency failure")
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
					provide := func(_ context.Context, batch *cli.CommandBatch[config]) error {
						calls++
						command := cli.Command[struct{}]{
							Name: "dynamic",
						}
						batch.Command(command)
						return nil
					}
					if test.optional {
						root.Subcommands.CommandsFrom(provide, source.OptionalDependency())
					} else {
						root.Subcommands.CommandsFrom(provide, source)
					}
				},
			}
			app := clitest.Compile(t, definition)
			request := cli.CompletionRequest{
				Args: []string{"--source", "bad", "dy"},
				Cursor: cli.CompletionCursor{
					Argument: 2,
					Byte:     2,
				},
			}
			result, err := app.Complete(t.Context(), request)
			if calls != 0 {
				t.Fatalf("provider calls = %d, want 0", calls)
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

func TestProviderProducedCompletionConservesAvailabilityConditionState(t *testing.T) {
	t.Parallel()

	type config struct{ Gate string }
	cause := errors.New("provider availability dependency failure")
	gateLanguage := cli.ValueCodec[string]{
		Name: "gate",
		Parse: func(text string) (string, error) {
			if text == "boom" {
				return "", cause
			}
			return text, nil
		},
		Format:   func(value string) string { return value },
		Snapshot: cli.Value.Assign[string](),
	}

	t.Run("failed", func(t *testing.T) {
		t.Parallel()
		providerCalls := 0
		definition := cli.Definition[config]{
			Name: "tool",
			Help: cli.HelpConfig{
				Disabled: true,
			},
			Declare: func(root *cli.CommandBuilder[config]) {
				gate := root.Values.Value(&root.Config.Gate, gateLanguage)
				root.Flags.ValueFor(gate).Long("gate")
				root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
					providerCalls++
					command := cli.Command[config]{
						Name: "dynamic",
						Declare: func(child *cli.CommandBuilder[config]) {
							child.AvailableWhen(child.When.Equal(gate, "on"))
						},
					}
					batch.Command(command)
					return nil
				})
			},
		}
		app := clitest.Compile(t, definition)
		request := cli.CompletionRequest{
			Args: []string{"--gate", "boom", "dy"},
			Cursor: cli.CompletionCursor{
				Argument: 2,
				Byte:     2,
			},
		}
		result, err := app.Complete(t.Context(), request)
		if providerCalls != 1 {
			t.Fatalf("provider calls = %d, want 1", providerCalls)
		}
		if !errors.Is(err, cause) {
			t.Fatalf("Complete() error = %v diagnostics=%#v, want availability dependency cause", err, cli.Diagnostics(err))
		}
		for _, item := range result.Items {
			if item.Value == "dynamic" {
				t.Fatalf("Completion exposed unavailable provider-produced command: %#v", result)
			}
		}
	})

	t.Run("unsatisfied", func(t *testing.T) {
		t.Parallel()
		providerCalls := 0
		definition := cli.Definition[config]{
			Name: "tool",
			Help: cli.HelpConfig{
				Disabled: true,
			},
			Declare: func(root *cli.CommandBuilder[config]) {
				gate := root.Values.String(&root.Config.Gate)
				root.Values.Default(gate, "off")
				root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
					providerCalls++
					command := cli.Command[config]{
						Name: "dynamic",
						Declare: func(child *cli.CommandBuilder[config]) {
							child.AvailableWhen(child.When.Equal(gate, "on"))
						},
					}
					batch.Command(command)
					return nil
				})
			},
		}
		app := clitest.Compile(t, definition)
		request := cli.CompletionRequest{
			Args: []string{"dy"},
			Cursor: cli.CompletionCursor{
				Argument: 0,
				Byte:     2,
			},
		}
		result, err := app.Complete(t.Context(), request)
		if providerCalls != 1 {
			t.Fatalf("provider calls = %d, want 1", providerCalls)
		}
		if err != nil {
			t.Fatalf("Complete() error = %v diagnostics=%#v", err, cli.Diagnostics(err))
		}
		for _, item := range result.Items {
			if item.Value == "dynamic" {
				t.Fatalf("Completion exposed unavailable provider-produced command: %#v", result)
			}
		}
	})
}

func TestProviderAliasPresentationUsesItsSemanticLocalizationOwner(t *testing.T) {
	t.Parallel()
	type config = providerLocalizationConfig

	tests := []struct {
		name              string
		applicationSource string
		applicationTarget string
		providerSource    string
		aliasDescription  string
		wantDescription   string
	}{
		{
			name:              "provider-owned alias description",
			applicationSource: "remote alias",
			applicationTarget: "application alias translation must not win",
			providerSource:    "alias distant",
			aliasDescription:  "remote alias",
			wantDescription:   "alias distant",
		},
		{
			name:              "target-owned inherited description",
			applicationSource: "serve command",
			applicationTarget: "commande servir",
			providerSource:    "provider translation must not win",
			wantDescription:   "commande servir",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			definition := cli.Definition[config]{
				Name: "tool",
				Localization: cli.Localization{
					DefaultLocale: "en",
					Bundles: []cli.TranslationBundle{{
						Locale: "fr",
						Translations: cli.Translations{
							test.applicationSource: test.applicationTarget,
						},
					}},
				},
				Declare: func(root *cli.CommandBuilder[config]) {
					root.Subcommands.Command(cli.Command[config]{
						Name: "serve",
						Description: cli.Description{
							Short: "serve command",
						},
					})
					root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
						batch.Localization(cli.Localization{
							DefaultLocale: "en",
							Bundles: []cli.TranslationBundle{{
								Locale: "fr",
								Translations: cli.Translations{
									test.applicationSource: test.providerSource,
								},
							}},
						})
						batch.Alias(cli.CommandPath{"serve"}, cli.CommandAlias{
							Name: "remote",
							Description: cli.Description{
								Short: test.aliasDescription,
							},
						})
						return nil
					})
				},
			}
			app := clitest.Compile(t, definition)

			completionRequest := cli.CompletionRequest{
				Args: []string{""},
				Cursor: cli.CompletionCursor{
					Argument: 0,
				},
				Locale: "fr",
				Client: cli.CompletionClient{
					Capabilities: cli.CompletionClientCapabilities{
						Descriptions: true,
					},
				},
			}
			clitest.Complete(t.Context(), app, completionRequest).Require(t,
				clitest.CompletionItem("remote").Presentation("remote", test.wantDescription),
			)
		})
	}
}

func TestDemandedEmptyProviderIsAcceptedNotNotNeededOrFailed(t *testing.T) {
	t.Parallel()
	type config = providerMaterializationConfig
	calls := 0
	definition := cli.Definition[config]{
		Name: providerMaterializationToolName,
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Subcommands.CommandsFrom(func(_ context.Context, _ *cli.CommandBatch[config]) error { calls++; return nil })
		},
	}
	app := clitest.Compile(t, definition)
	provider := clitest.RootCommand().ProviderAt(0)
	for i := 1; i <= 2; i++ {
		clitest.Inspect(t.Context(), app, cli.InspectionRequest{}).Require(t,
			clitest.InspectionReady(), clitest.DiagnosticsExactly(),
			provider.Outcome(cli.CommandProviderOutcomeAccepted), provider.EntriesExactly(),
			clitest.RootCommand().NamespaceCompleteness(cli.CommandNamespaceComplete),
			clitest.InspectionObservedCommandProvidersExactly(provider),
		)
		if calls != i {
			t.Fatalf("operation %d provider calls=%d, want one per operation", i, calls)
		}
	}
}

func TestProviderGrammarProfilePublicationKeepsSelectionScoped(t *testing.T) {
	t.Parallel()
	type config struct{ Name, Input string }
	providerCalls, loadCalls := 0, 0
	var executed []string
	definition := cli.Definition[config]{
		Name: "tool", Help: cli.HelpConfig{Disabled: true},
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Dialect.ResponseFiles(false)
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
				providerCalls++
				enabled := batch.Command(cli.Command[config]{
					Name: "enabled",
					Declare: func(child *cli.CommandBuilder[config]) {
						child.Dialect.ResponseFiles(true)
						child.Flags.String(&child.Config.Name).Long("name")
					},
					Run: func(_ context.Context, c *config) error {
						executed = append(executed, c.Name)
						return nil
					},
				})
				batch.Alias(enabled, cli.CommandAlias{Name: "alias"})
				batch.Shortcut(enabled, cli.CommandShortcut{Name: "quick", Args: []string{"--name", "shortcut"}})
				batch.Command(cli.Command[config]{
					Name: "disabled",
					Declare: func(child *cli.CommandBuilder[config]) {
						child.Dialect.ResponseFiles(false)
						child.Arguments.String(&child.Config.Input, "input")
					},
				})
				return nil
			})
		},
	}
	app := clitest.Compile(t, definition)
	access := cli.ResponseFileAccess{Load: func(_ context.Context, r cli.ResponseFileRequest) (cli.ResponseFile, error) {
		loadCalls++
		if r.Path != "cfg" {
			t.Fatalf("wrong selected loader path %q", r.Path)
		}
		return cli.ResponseFile{Key: r.Path, Content: []byte("--name loaded")}, nil
	}}
	for _, tc := range []struct {
		args            []string
		selected        string
		loads           int
		responseEnabled bool
		wantValue       string
	}{
		{args: []string{"enabled", "@cfg"}, selected: "enabled", loads: 1, responseEnabled: true, wantValue: "loaded"},
		{args: []string{"alias", "@cfg"}, selected: "enabled", loads: 1, responseEnabled: true, wantValue: "loaded"},
		{args: []string{"disabled", "@cfg"}, selected: "disabled", loads: 0, responseEnabled: false, wantValue: "@cfg"},
		{args: []string{"quick"}, selected: "enabled", loads: 0, responseEnabled: true, wantValue: "shortcut"},
	} {
		before := loadCalls
		request := cli.InspectionRequest{Args: tc.args, ResponseFiles: access}
		inspection, err := app.Inspect(t.Context(), request)
		if err != nil || inspection.Status != cli.InspectionStatusReady {
			t.Fatalf("Inspect(%q) status=%v err=%v", tc.args, inspection.Status, err)
		}
		if loadCalls-before != tc.loads {
			t.Fatalf("Inspect(%q) loader calls=%d want=%d", tc.args, loadCalls-before, tc.loads)
		}
		selected := inspection.Commands[inspection.Selection.Command.Selected]
		root := inspection.Commands[inspection.Selection.Command.Root]
		if selected.Name != tc.selected || selected.Dialect == nil || selected.Dialect.ResponseFiles != tc.responseEnabled ||
			root.Dialect == nil || root.Dialect.ResponseFiles {
			t.Fatalf("selected=%#v root=%#v want selected %s response=%v", selected, root, tc.selected, tc.responseEnabled)
		}
		if len(selected.Values) != 1 || inspection.Values[selected.Values[0]].Representation == nil ||
			inspection.Values[selected.Values[0]].Representation.Text != tc.wantValue {
			t.Fatalf("selected %s value=%#v, want %q", tc.selected, selected.Values, tc.wantValue)
		}
	}
	if err := app.Run(t.Context(), cli.RunRequest{Args: []string{"quick"}}); err != nil {
		t.Fatalf("Run provider shortcut: %v", err)
	}
	if len(executed) != 1 || executed[0] != "shortcut" || providerCalls != 5 {
		t.Fatalf("provider calls=%d typed Run=%#v want five accepted program instances, shortcut", providerCalls, executed)
	}
}

// A static lexical owner removed at the current release must not reject an
// independently contributed provider owner of that spelling. Overlapping
// recognition lifetimes must still reject the provider batch.
func TestProviderLexicalCollisionRespectsDisjointStaticLifecycle(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name         string
		withStatic   bool
		static       cli.ReleaseLifecycle
		wantAccepted bool
	}{
		{name: "disjoint lifetimes", withStatic: true, static: cli.ReleaseLifecycle{IntroducedIn: "1", RemovedIn: "2"}, wantAccepted: true},
		{name: "overlapping lifetimes", withStatic: true, static: cli.ReleaseLifecycle{IntroducedIn: "1"}, wantAccepted: false},
		{name: "provider without static peer", wantAccepted: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			definition := cli.Definition[struct{}]{
				Name:    "tool",
				Release: cli.Release.Ordered("2", "1", "2"),
				Declare: func(root *cli.CommandBuilder[struct{}]) {
					if tc.withStatic {
						root.Subcommands.Command(cli.Command[struct{}]{
							Name: "reused", Release: tc.static,
							Run: func(context.Context, *struct{}) error { return nil },
						})
					}
					root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[struct{}]) error {
						batch.Command(cli.Command[struct{}]{
							Name: "reused", Release: cli.ReleaseLifecycle{IntroducedIn: "2"},
							Run: func(context.Context, *struct{}) error { return nil },
						})
						return nil
					})
				},
			}
			app := clitest.Compile(t, definition)
			provider := clitest.RootCommand().ProviderAt(0)
			proof := clitest.Inspect(t.Context(), app, cli.InspectionRequest{Args: []string{"reused"}})
			if tc.wantAccepted {
				inspection, err := proof.Inspection()
				if err != nil {
					t.Fatalf("disjoint reuse was rejected: status %v, error %v, providers %#v, diagnostics %#v", inspection.Status, err, inspection.CommandProviders, inspection.Diagnostics)
				}
				proof.Require(t,
					clitest.InspectionReady(),
					provider.Outcome(cli.CommandProviderOutcomeAccepted),
					clitest.RootCommand().NamespaceCompleteness(cli.CommandNamespaceComplete),
				)
			} else {
				proof.Require(t,
					clitest.InspectionRejected(),
					clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticInvalidCommandBatch).Present()),
					provider.Outcome(cli.CommandProviderOutcomeRejected),
					clitest.RootCommand().NamespaceCompleteness(cli.CommandNamespaceIncomplete),
				)
			}
		})
	}
}

func TestProviderStreamOrderFollowsDeclarationPositionNotCallbackCompletion(t *testing.T) {
	t.Parallel()
	entered := make(chan string, 2)
	finished := make(chan string, 2)
	release := map[string]chan struct{}{"first": make(chan struct{}), "second": make(chan struct{})}
	var firstOnce, secondOnce sync.Once
	releaseFirst := func() { firstOnce.Do(func() { close(release["first"]) }) }
	releaseSecond := func() { secondOnce.Do(func() { close(release["second"]) }) }
	t.Cleanup(func() { releaseFirst(); releaseSecond() })
	provide := func(label, command string) cli.CommandProvider[struct{}] {
		return func(_ context.Context, batch *cli.CommandBatch[struct{}]) error {
			entered <- label
			<-release[label]
			batch.Command(cli.Command[struct{}]{Name: command})
			finished <- label
			return nil
		}
	}
	definition := cli.Definition[struct{}]{
		Name:            "tool",
		Help:            cli.HelpConfig{Disabled: true},
		ShellCompletion: cli.ShellCompletion{Disabled: true},
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			root.Subcommands.Command(cli.Command[struct{}]{Name: "before"})
			root.Subcommands.CommandsFrom(provide("first", "dynamic-first"))
			root.Subcommands.Command(cli.Command[struct{}]{Name: "middle"})
			root.Subcommands.CommandsFrom(provide("second", "dynamic-second"))
			root.Subcommands.Command(cli.Command[struct{}]{Name: "after"})
		},
	}
	app := clitest.Compile(t, definition)
	type result struct {
		inspection cli.Inspection
		err        error
	}
	done := make(chan result, 1)
	go func() {
		inspection, err := app.Inspect(t.Context(), cli.InspectionRequest{})
		done <- result{inspection: inspection, err: err}
	}()
	seen := map[string]bool{}
	deadline := time.After(5 * time.Second)
	for len(seen) < 2 {
		select {
		case label := <-entered:
			seen[label] = true
		case <-deadline:
			t.Fatalf("provider callbacks did not both enter; seen=%v", seen)
		}
	}
	// The later provider must finish before the earlier one is released, so the
	// canonical declaration order cannot be explained by callback completion order.
	releaseSecond()
	select {
	case label := <-finished:
		if label != "second" {
			t.Fatalf("provider %q finished before the deliberately released later provider", label)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("later provider did not finish after its release")
	}
	releaseFirst()
	var got result
	select {
	case got = <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Inspection did not complete after provider release")
	}
	if got.err != nil {
		t.Fatalf("Inspect() error = %v", got.err)
	}
	root := got.inspection.Commands[got.inspection.Selection.Command.Root]
	names := make([]string, 0, len(root.Children))
	for _, id := range root.Children {
		names = append(names, got.inspection.Commands[id].Name)
	}
	want := []string{"before", "dynamic-first", "middle", "dynamic-second", "after"}
	if fmt.Sprint(names) != fmt.Sprint(want) {
		t.Fatalf("canonical child stream = %v, want %v", names, want)
	}
}

func TestProviderTargetsRejectNonCanonicalTargetLanguage(t *testing.T) {
	t.Parallel()
	type config = providerMaterializationConfig
	declareChain := func(first, second func(*cli.CommandBatch[config])) func(*cli.CommandBuilder[config]) {
		return func(root *cli.CommandBuilder[config]) {
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
				batch.Command(cli.Command[config]{Name: "canonical", Run: func(context.Context, *config) error { return nil }})
				return nil
			})
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
				first(batch)
				return nil
			})
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
				second(batch)
				return nil
			})
		}
	}
	for _, test := range []struct {
		name    string
		declare func(*cli.CommandBuilder[config])
	}{
		{
			name: "alias of alias",
			declare: declareChain(
				func(batch *cli.CommandBatch[config]) {
					batch.Alias(cli.CommandPath{"canonical"}, cli.CommandAlias{Name: "first-alias"})
				},
				func(batch *cli.CommandBatch[config]) {
					batch.Alias(cli.CommandPath{"first-alias"}, cli.CommandAlias{Name: "second-alias"})
				},
			),
		},
		{
			name: "shortcut of shortcut",
			declare: declareChain(
				func(batch *cli.CommandBatch[config]) {
					batch.Shortcut(cli.CommandPath{"canonical"}, cli.CommandShortcut{Name: "first-quick"})
				},
				func(batch *cli.CommandBatch[config]) {
					batch.Shortcut(cli.CommandPath{"first-quick"}, cli.CommandShortcut{Name: "second-quick"})
				},
			),
		},
		{
			name: "prefix target spelling",
			declare: func(root *cli.CommandBuilder[config]) {
				root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
					batch.Command(cli.Command[config]{Name: "canonical", Run: func(context.Context, *config) error { return nil }})
					return nil
				})
				root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
					batch.Alias(cli.CommandPath{"canon"}, cli.CommandAlias{Name: "prefix-alias"})
					return nil
				})
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			app := providerMustCompilePublic(t, cli.Definition[config]{
				Name:    providerMaterializationToolName,
				Declare: test.declare,
			})
			clitest.Inspect(t.Context(), app, cli.InspectionRequest{}).Require(t,
				clitest.InspectionRejected(),
				clitest.FailsWith(clitest.DiagnosticAt(0).Code(cli.DiagnosticInvalidCommandBatch)),
			)
		})
	}
}

func TestProviderAliasHandleSurvivesSameNameDecoy(t *testing.T) {
	t.Parallel()
	type config = providerMaterializationConfig
	definition := cli.Definition[config]{
		Name: providerMaterializationToolName,
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
				target := batch.Command(cli.Command[config]{Name: "target"})
				batch.Command(cli.Command[config]{Name: "outer", Declare: func(parent *cli.CommandBuilder[config]) {
					parent.Subcommands.Command(cli.Command[config]{Name: "target"})
				}})
				batch.Alias(target, cli.CommandAlias{Name: "chosen"})
				return nil
			})
		},
	}
	app := clitest.Compile(t, definition)
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{Args: []string{"chosen"}}).Require(t,
		clitest.InspectionReady(),
		clitest.Command("target").Selected(),
		clitest.RootCommand().Alias("chosen").Selected(),
	)
}

func TestActionNamespaceDoesNotDemandUnrelatedChildProvider(t *testing.T) {
	t.Parallel()
	type config = providerMaterializationConfig
	childCalls := 0
	definition := cli.Definition[config]{
		Name: "actions",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Subcommands.Command(cli.Command[config]{Name: "unrelated", Declare: func(child *cli.CommandBuilder[config]) {
				child.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
					childCalls++
					batch.Command(cli.Command[config]{Name: "nested"})
					return nil
				})
			}})
		},
	}
	app := clitest.Compile(t, definition)
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{Args: []string{"--help"}}).Require(t,
		clitest.InspectionReady(),
	)
	if childCalls != 0 {
		t.Fatalf("help action materialized unrelated child provider %d times", childCalls)
	}
}

func TestProviderTargetsAcceptImmediateCanonicalAliasAndShortcutTargets(t *testing.T) {
	t.Parallel()
	type config struct{ Name string }
	for _, test := range []struct {
		name  string
		entry string
		add   func(*cli.CommandBatch[config])
	}{
		{
			name:  "alias targets canonical command",
			entry: "canonical-alias",
			add: func(batch *cli.CommandBatch[config]) {
				batch.Alias(cli.CommandPath{"canonical"}, cli.CommandAlias{Name: "canonical-alias"})
			},
		},
		{
			name:  "shortcut targets canonical command",
			entry: "canonical-quick",
			add: func(batch *cli.CommandBatch[config]) {
				batch.Shortcut(cli.CommandPath{"canonical"}, cli.CommandShortcut{Name: "canonical-quick", Args: []string{"--name", "shortcut"}})
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			definition := cli.Definition[config]{
				Name: providerMaterializationToolName,
				Declare: func(root *cli.CommandBuilder[config]) {
					root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
						batch.Command(cli.Command[config]{Name: "canonical", Declare: func(target *cli.CommandBuilder[config]) {
							target.Flags.String(&target.Config.Name).Long("name")
						}})
						return nil
					})
					root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
						test.add(batch)
						return nil
					})
				},
			}
			app := clitest.Compile(t, definition)
			inspection, err := app.Inspect(t.Context(), cli.InspectionRequest{Args: []string{test.entry}})
			if err != nil {
				for _, diagnostic := range cli.Diagnostics(err).Diagnostics {
					t.Logf("observed diagnostic code=%v message=%q", diagnostic.Code, diagnostic.Message)
				}
				t.Fatalf("Inspect(%s) status=%v error=%v; want ready selection of the immediate canonical command", test.entry, inspection.Status, err)
			}
			clitest.Inspect(t.Context(), app, cli.InspectionRequest{Args: []string{test.entry}}).Require(t,
				clitest.InspectionReady(),
				clitest.Command("canonical").Exists(),
				clitest.Command("canonical").Selected(),
			)
		})
	}
}

func TestProviderInvertedCompletionPreservesCrossFamilyDeclarationOrder(t *testing.T) {
	t.Parallel()
	type config struct{ First, Second string }
	entered := make(chan string, 2)
	finished := make(chan string, 2)
	release := map[string]chan struct{}{"first": make(chan struct{}), "second": make(chan struct{})}
	var firstOnce, secondOnce sync.Once
	releaseFirst := func() { firstOnce.Do(func() { close(release["first"]) }) }
	releaseSecond := func() { secondOnce.Do(func() { close(release["second"]) }) }
	t.Cleanup(func() { releaseFirst(); releaseSecond() })
	provide := func(label, command string) cli.CommandProvider[config] {
		return func(_ context.Context, batch *cli.CommandBatch[config]) error {
			entered <- label
			<-release[label]
			batch.Command(cli.Command[config]{Name: command})
			finished <- label
			return nil
		}
	}
	definition := cli.Definition[config]{
		Name:            "tool",
		Help:            cli.HelpConfig{Disabled: true},
		ShellCompletion: cli.ShellCompletion{Disabled: true},
		Declare: func(root *cli.CommandBuilder[config]) {
			first := root.Values.String(&root.Config.First)
			root.Flags.ValueFor(first).Long("first")
			second := root.Values.String(&root.Config.Second)
			root.Flags.ValueFor(second).Long("second")
			root.Advisory.Always(cli.Advisory{Code: "notice-a", Severity: cli.NoticeSeverityInformation, Message: "a"})
			root.Advisory.Always(cli.Advisory{Code: "notice-b", Severity: cli.NoticeSeverityInformation, Message: "b"})
			source := root.Signals.Source(cli.SignalSource[string]{
				Signals: []cli.SignalDescriptor[string]{{Signal: "reload", Fidelity: cli.SignalSourceDeliveryFidelityExact}},
				Open: func(context.Context) (cli.SignalStream[string], error) {
					return cli.SignalStream[string]{Receive: func(ctx context.Context) (cli.SignalNotification[string], error) {
						<-ctx.Done()
						return cli.SignalNotification[string]{}, ctx.Err()
					}}, nil
				},
			})
			signal := source.Signal("reload")
			root.Signals.Policy(root.Signals.Match.On(signal).Hint("signal-a").Each(), root.Signals.Action.Ignore())
			root.Signals.Policy(root.Signals.Match.On(signal).Hint("signal-b").Each(), root.Signals.Action.Ignore())
			root.Subcommands.Command(cli.Command[struct{}]{Name: "before"})
			root.Subcommands.CommandsFrom(provide("first", "dynamic-first"))
			root.Subcommands.Command(cli.Command[struct{}]{Name: "middle"})
			root.Subcommands.CommandsFrom(provide("second", "dynamic-second"))
			root.Subcommands.Command(cli.Command[struct{}]{Name: "after"})
		},
	}
	app := clitest.Compile(t, definition)
	type result struct {
		inspection cli.Inspection
		err        error
	}
	done := make(chan result, 1)
	go func() {
		inspection, err := app.Inspect(t.Context(), cli.InspectionRequest{Args: []string{"--first", "one", "--second", "two"}})
		done <- result{inspection: inspection, err: err}
	}()
	seen := map[string]bool{}
	deadline := time.After(5 * time.Second)
	for len(seen) < 2 {
		select {
		case label := <-entered:
			seen[label] = true
		case <-deadline:
			t.Fatalf("provider callbacks did not both enter; seen=%v", seen)
		}
	}
	releaseSecond()
	select {
	case label := <-finished:
		if label != "second" {
			t.Fatalf("provider %q finished before the deliberately released later provider", label)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("later provider did not finish after its release")
	}
	releaseFirst()
	var got result
	select {
	case got = <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Inspection did not complete after provider release")
	}
	if got.err != nil {
		t.Fatalf("Inspect() error = %v", got.err)
	}
	root := got.inspection.Commands[got.inspection.Selection.Command.Root]
	commandNames := make([]string, 0, len(root.Children))
	for _, id := range root.Children {
		commandNames = append(commandNames, got.inspection.Commands[id].Name)
	}
	wantCommands := []string{"before", "dynamic-first", "middle", "dynamic-second", "after"}
	if fmt.Sprint(commandNames) != fmt.Sprint(wantCommands) {
		t.Fatalf("cross-family command order = %v, want %v", commandNames, wantCommands)
	}
	if len(root.Values) != 2 {
		t.Fatalf("root value relationships = %v", root.Values)
	}
	valueTexts := make([]string, 0, len(root.Values))
	for _, id := range root.Values {
		value := got.inspection.Values[id]
		if value.Representation == nil {
			t.Fatalf("value %d has no representation: %#v", id, value)
		}
		valueTexts = append(valueTexts, value.Representation.Text)
	}
	if fmt.Sprint(valueTexts) != fmt.Sprint([]string{"one", "two"}) {
		t.Fatalf("cross-family value order = %v, want [one two]", valueTexts)
	}
	if len(root.SignalPolicies) != 2 {
		t.Fatalf("signal policy relationships = %v", root.SignalPolicies)
	}
	hints := make([]string, 0, len(root.SignalPolicies))
	for _, id := range root.SignalPolicies {
		hints = append(hints, got.inspection.SignalPolicies[id].Hint)
	}
	if fmt.Sprint(hints) != fmt.Sprint([]string{"signal-a", "signal-b"}) {
		t.Fatalf("cross-family signal order = %v, want [signal-a signal-b]", hints)
	}
	if len(root.Advisories) != 2 {
		t.Fatalf("advisory relationships = %#v", root.Advisories)
	}
	advisoryCodes := make([]string, 0, len(root.Advisories))
	for _, advisory := range root.Advisories {
		advisoryCodes = append(advisoryCodes, string(advisory.Code))
	}
	if fmt.Sprint(advisoryCodes) != fmt.Sprint([]string{"notice-a", "notice-b"}) {
		t.Fatalf("cross-family advisory order = %v, want [notice-a notice-b]", advisoryCodes)
	}
	noticeCodes := make([]string, 0, len(got.inspection.Notices))
	for _, notice := range got.inspection.Notices {
		noticeCodes = append(noticeCodes, string(notice.AdvisoryCode))
	}
	if fmt.Sprint(noticeCodes) != fmt.Sprint([]string{"notice-a", "notice-b"}) {
		t.Fatalf("cross-family notice order = %v, want [notice-a notice-b]", noticeCodes)
	}
}

func TestProviderAndDynamicDomainSettleOncePerOperationAndAgainOnFreshOperation(t *testing.T) {
	t.Parallel()
	type config struct{ A, B string }
	var providerCalls, domainCalls atomic.Int32
	definition := cli.Definition[config]{
		Name:            "tool",
		Help:            cli.HelpConfig{Disabled: true},
		ShellCompletion: cli.ShellCompletion{Disabled: true},
		Declare: func(root *cli.CommandBuilder[config]) {
			domain := root.Values.Domain(func(_ context.Context, _ *config, _ cli.Dependencies, builder *cli.ValueDomainBuilder[string]) error {
				domainCalls.Add(1)
				builder.Value("one", "one")
				return nil
			})
			a := root.Values.Value(&root.Config.A, domain)
			root.Flags.ValueFor(a).Long("a")
			b := root.Values.Value(&root.Config.B, domain)
			root.Flags.ValueFor(b).Long("b")
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
				providerCalls.Add(1)
				batch.Command(cli.Command[struct{}]{Name: "remote"})
				return nil
			})
		},
	}
	app := clitest.Compile(t, definition)
	request := cli.InspectionRequest{Args: []string{"--a", "one", "--b", "one"}}
	var group sync.WaitGroup
	inspections := make([]cli.Inspection, 2)
	for index := range inspections {
		group.Go(func() {
			inspection, err := app.Inspect(t.Context(), request)
			if err != nil {
				t.Errorf("concurrent Inspect %d error = %v", index, err)
				return
			}
			inspections[index] = inspection
		})
	}
	group.Wait()
	if t.Failed() {
		return
	}
	if providerCalls.Load() != 2 || domainCalls.Load() != 2 {
		t.Fatalf("two concurrent operations calls provider/domain = %d/%d, want 2/2 (once per operation)", providerCalls.Load(), domainCalls.Load())
	}
	for index, inspection := range inspections {
		root := inspection.Commands[inspection.Selection.Command.Root]
		if len(root.Values) != 2 {
			t.Fatalf("operation %d root values = %v", index, root.Values)
		}
		if len(inspection.ValueDomains) == 0 {
			t.Fatalf("operation %d has no materialized value domain", index)
		}
		matched := 0
		for _, domain := range inspection.ValueDomains {
			if len(domain.Uses) != 2 {
				continue
			}
			matched++
			if len(domain.Entries) != 1 {
				t.Fatalf("operation %d domain entries = %#v", index, domain.Entries)
			}
		}
		if matched != 1 {
			t.Fatalf("operation %d authored domain projections = %d, want 1 shared domain with two uses", index, matched)
		}
	}
	fresh, err := app.Inspect(t.Context(), request)
	if err != nil {
		t.Fatalf("fresh Inspect() error = %v", err)
	}
	if providerCalls.Load() != 3 || domainCalls.Load() != 3 {
		t.Fatalf("fresh-operation calls provider/domain = %d/%d, want 3/3 (once more per operation)", providerCalls.Load(), domainCalls.Load())
	}
	if fresh.Status != cli.InspectionStatusReady {
		t.Fatalf("fresh inspection status = %v", fresh.Status)
	}
}

type providerParityConfig struct {
	Name   string
	Events <-chan cli.SignalEvent
}

func declareProviderParityCommand(command *cli.CommandBuilder[providerParityConfig]) {
	name := command.Values.String(&command.Config.Name)
	command.Flags.ValueFor(name).Long("name")
	command.Rule.Require(name)
	command.Advisory.Always(cli.Advisory{
		Code:     "parity-notice",
		Severity: cli.NoticeSeverityInformation,
		Message:  "parity",
	})
	command.Signals.Policy(command.Signals.Match.Interrupt().Each(), command.Signals.Action.Ignore())
	command.Subcommands.Command(cli.Command[struct{}]{
		Name:        "leaf",
		Description: cli.Description{Short: "leaf"},
	})
}

func TestStaticAndProviderDeclarationsPreserveCrossFamilyParity(t *testing.T) {
	t.Parallel()
	definition := cli.Definition[struct{}]{
		Name:            "tool",
		Release:         cli.Release.Ordered("1", "1"),
		Help:            cli.HelpConfig{Disabled: false},
		ShellCompletion: cli.ShellCompletion{Disabled: true},
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			root.Subcommands.Command(cli.Command[providerParityConfig]{
				Name:    "static",
				Release: cli.ReleaseLifecycle{IntroducedIn: "1"},
				Declare: declareProviderParityCommand,
			})
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[struct{}]) error {
				batch.Command(cli.Command[providerParityConfig]{
					Name:    "dynamic",
					Release: cli.ReleaseLifecycle{IntroducedIn: "1"},
					Declare: declareProviderParityCommand,
				})
				return nil
			})
		},
	}
	app, compileErr := cli.Compile(definition)
	if compileErr != nil {
		t.Fatalf("Compile() error = %v", compileErr)
	}
	schema := app.Schema()

	// Identity and ordering parity: the static Schema command and the accepted
	// provider command carry the same cross-family declaration shape and order.
	var staticID cli.CommandID
	for id, command := range schema.Commands {
		if command.Name == "static" {
			staticID = id
		}
	}
	if staticID == 0 {
		t.Fatal("static parity command missing")
	}
	inspection, err := app.Inspect(t.Context(), cli.InspectionRequest{Args: []string{"dynamic"}})
	if err != nil || inspection.Status != cli.InspectionStatusReady {
		t.Fatalf("dynamic Inspect() status=%v error=%v", inspection.Status, err)
	}
	var dynamicID cli.CommandID
	for id, command := range inspection.Commands {
		if command.Name == "dynamic" {
			dynamicID = id
		}
	}
	if dynamicID == 0 {
		t.Fatal("dynamic parity command missing")
	}
	static := schema.Commands[staticID]
	dynamic := inspection.Commands[dynamicID]
	if static.Origin != cli.DeclarationOriginApplication || dynamic.Origin != cli.DeclarationOriginProvider {
		t.Fatalf("parity command origins static=%v dynamic=%v", static.Origin, dynamic.Origin)
	}
	if len(static.Values) != 1 || len(dynamic.Values) != 1 ||
		static.Values[0] == 0 || dynamic.Values[0] == 0 {
		t.Fatalf("parity values static=%v dynamic=%v", static.Values, dynamic.Values)
	}
	if len(static.Flags) != 1 || len(dynamic.Flags) != 1 ||
		static.Flags[0] == 0 || dynamic.Flags[0] == 0 {
		t.Fatalf("parity flags static=%v dynamic=%v", static.Flags, dynamic.Flags)
	}
	if len(static.Rules) != 1 || len(dynamic.Rules) != 1 ||
		static.Rules[0].Kind != cli.RuleRequire || dynamic.Rules[0].Kind != cli.RuleRequire {
		t.Fatalf("parity rules static=%#v dynamic=%#v", static.Rules, dynamic.Rules)
	}
	if len(static.Advisories) != 1 || len(dynamic.Advisories) != 1 ||
		static.Advisories[0].Code != dynamic.Advisories[0].Code ||
		static.Advisories[0].Severity != dynamic.Advisories[0].Severity {
		t.Fatalf("parity advisories static=%#v dynamic=%#v", static.Advisories, dynamic.Advisories)
	}
	if len(static.SignalPolicies) != 1 || len(dynamic.SignalPolicies) != 1 {
		t.Fatalf("parity signal policies static=%v dynamic=%v", static.SignalPolicies, dynamic.SignalPolicies)
	}
	staticPolicy := schema.SignalPolicies[static.SignalPolicies[0]]
	dynamicPolicy := inspection.SignalPolicies[dynamic.SignalPolicies[0]]
	if staticPolicy.Selector.Kind != dynamicPolicy.Selector.Kind ||
		staticPolicy.Aggregation != dynamicPolicy.Aggregation ||
		len(staticPolicy.Actions) != len(dynamicPolicy.Actions) ||
		staticPolicy.Actions[0].Kind != dynamicPolicy.Actions[0].Kind {
		t.Fatalf("parity signal policy static=%#v dynamic=%#v", staticPolicy, dynamicPolicy)
	}
	if static.LifecycleState != dynamic.LifecycleState {
		t.Fatalf("parity lifecycle static=%v dynamic=%v", static.LifecycleState, dynamic.LifecycleState)
	}
	if len(static.Children) != 1 || len(dynamic.Children) != 1 ||
		schema.Commands[static.Children[0]].Name != inspection.Commands[dynamic.Children[0]].Name {
		t.Fatalf("parity children static=%v dynamic=%v", static.Children, dynamic.Children)
	}

	// Help parity: the same semantic command shape renders the same presentation
	// apart from the selected command spelling.
	var staticHelp, dynamicHelp strings.Builder
	request := cli.RunRequest{Args: []string{"static", "--help"}, Stdout: &staticHelp}
	if err := app.Run(t.Context(), request); err != nil {
		t.Fatalf("static Help error = %v", err)
	}
	runRequest := cli.RunRequest{Args: []string{"dynamic", "--help"}, Stdout: &dynamicHelp}
	if err := app.Run(t.Context(), runRequest); err != nil {
		t.Fatalf("dynamic Help error = %v", err)
	}
	staticText := strings.ReplaceAll(staticHelp.String(), "static", "parity")
	dynamicText := strings.ReplaceAll(dynamicHelp.String(), "dynamic", "parity")
	if staticText == "" || staticText != dynamicText {
		t.Fatalf("Help parity mismatch:\nstatic:\n%s\ndynamic:\n%s", staticHelp.String(), dynamicHelp.String())
	}

	// Validation parity: the same invalid policy is rejected for both static
	// authoring and provider publication.
	invalid := func(command *cli.CommandBuilder[providerParityConfig]) {
		name := command.Values.String(&command.Config.Name)
		command.Rule.Match(name, "[")
	}
	if _, err := cli.Compile(cli.Definition[struct{}]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			root.Subcommands.Command(cli.Command[providerParityConfig]{Name: "static", Declare: invalid})
		},
	}); err == nil {
		t.Fatal("static invalid provider-parity declaration was accepted")
	}
	appDefinition := cli.Definition[struct{}]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[struct{}]) error {
				batch.Command(cli.Command[providerParityConfig]{Name: "dynamic", Declare: invalid})
				return nil
			})
		},
	}
	invalidApp := clitest.Compile(t, appDefinition)
	clitest.Inspect(t.Context(), invalidApp, cli.InspectionRequest{Args: []string{"dynamic"}}).Require(t,
		clitest.InspectionRejected(),
		clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticInvalidCommandBatch).Present()),
	)
}

// Provider-produced declarations retain their own canonical child-local
// ordering across values, flags, advisories and Notices.
// Reversed provider *batch* completion is covered separately by the ART-ORDER
// regression; this test does not pretend one callback can reorder two batches.
func TestProviderChildCrossFamilyRecordsPreserveAuthoredOrder(t *testing.T) {
	t.Parallel()
	type childConfig struct{ First, Second string }
	definition := cli.Definition[struct{}]{
		Name:            "tool",
		Help:            cli.HelpConfig{Disabled: true},
		ShellCompletion: cli.ShellCompletion{Disabled: true},
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[struct{}]) error {
				batch.Command(cli.Command[childConfig]{
					Name: "dynamic",
					Declare: func(child *cli.CommandBuilder[childConfig]) {
						first := child.Values.String(&child.Config.First)
						child.Flags.ValueFor(first).Long("first")
						second := child.Values.String(&child.Config.Second)
						child.Flags.ValueFor(second).Long("second")
						child.Advisory.Always(cli.Advisory{Code: "child-first", Severity: cli.NoticeSeverityInformation, Message: "first"})
						child.Advisory.Always(cli.Advisory{Code: "child-second", Severity: cli.NoticeSeverityInformation, Message: "second"})
					},
				})
				return nil
			})
		},
	}
	app := clitest.Compile(t, definition)
	inspection, err := app.Inspect(t.Context(), cli.InspectionRequest{Args: []string{"dynamic", "--first", "one", "--second", "two"}})
	if err != nil || inspection.Status != cli.InspectionStatusReady {
		t.Fatalf("Inspect(dynamic) status=%v error=%v", inspection.Status, err)
	}
	cmd := inspection.Commands[inspection.Selection.Command.Selected]
	if cmd.Name != "dynamic" || cmd.Origin != cli.DeclarationOriginProvider || len(cmd.Values) != 2 || len(cmd.Flags) != 2 ||
		len(cmd.Advisories) != 2 {
		t.Fatalf("provider child cross-family shape = %#v", cmd)
	}
	for i, want := range []string{"one", "two"} {
		value := inspection.Values[cmd.Values[i]]
		if value.Representation == nil || value.Representation.Text != want {
			t.Fatalf("provider value at position %d = %#v, want %q", i, value, want)
		}
		if inspection.Flags[cmd.Flags[i]].Destination != cmd.Values[i] {
			t.Fatalf("provider flag at position %d does not preserve matching value identity", i)
		}
	}
	for i, want := range []cli.AdvisoryCode{"child-first", "child-second"} {
		if cmd.Advisories[i].Code != want {
			t.Fatalf("provider advisory at position %d = %#v, want %q", i, cmd.Advisories[i], want)
		}
	}
	noticeCodes := make([]cli.AdvisoryCode, 0, len(inspection.Notices))
	for _, notice := range inspection.Notices {
		noticeCodes = append(noticeCodes, notice.AdvisoryCode)
	}
	if !slices.Equal(noticeCodes, []cli.AdvisoryCode{"child-first", "child-second"}) {
		t.Fatalf("provider Notice order = %v, want child-first then child-second", noticeCodes)
	}
}

// A provider's own canonical names may be reused when their release lifetimes
// cannot coexist. An overlapping pair is intrinsically invalid, not a
// settlement rejection against a separate provider or static declaration.
func TestProviderBatchCanonicalNameReuseFollowsReleaseLifetimes(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name         string
		first        cli.ReleaseLifecycle
		wantAccepted bool
	}{
		{
			name:         "disjoint provider contributions",
			first:        cli.ReleaseLifecycle{IntroducedIn: "1", RemovedIn: "2"},
			wantAccepted: true,
		},
		{
			name:  "overlapping provider contributions",
			first: cli.ReleaseLifecycle{IntroducedIn: "1"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			definition := cli.Definition[struct{}]{
				Name:    "tool",
				Release: cli.Release.Ordered("2", "1", "2"),
				Declare: func(root *cli.CommandBuilder[struct{}]) {
					root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[struct{}]) error {
						batch.Command(cli.Command[struct{}]{
							Name:    "reused",
							Release: tc.first,
						})
						batch.Command(cli.Command[struct{}]{
							Name:    "reused",
							Release: cli.ReleaseLifecycle{IntroducedIn: "2"},
						})
						return nil
					})
				},
			}
			app := clitest.Compile(t, definition)
			root := clitest.RootCommand()
			provider := root.ProviderAt(0)
			proof := clitest.Inspect(t.Context(), app, cli.InspectionRequest{Args: []string{"reused"}})
			if tc.wantAccepted {
				proof.Require(t,
					clitest.InspectionReady(),
					provider.Outcome(cli.CommandProviderOutcomeAccepted),
					root.Command("reused").Exists(),
				)
				return
			}
			proof.Require(t,
				clitest.InspectionRejected(),
				clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticInvalidCommandBatch).Present()),
				provider.Outcome(cli.CommandProviderOutcomeInvalid),
				provider.EntriesExactly(),
				root.Command("reused").ObservedDoesNotExist(),
			)
		})
	}
}

// One intrinsically invalid batch must not convert a separately valid peer
// into a collision or publish any entry from the invalid batch.
func TestProviderInvalidBatchDoesNotPoisonIndependentPeer(t *testing.T) {
	t.Parallel()
	definition := cli.Definition[struct{}]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[struct{}]) error {
				batch.Command(cli.Command[struct{}]{Name: "serve"})
				batch.Command(cli.Command[struct{}]{Name: "serve"})
				return nil
			})
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[struct{}]) error {
				batch.Command(cli.Command[struct{}]{Name: "serve"})
				return nil
			})
		},
	}
	app := clitest.Compile(t, definition)
	root := clitest.RootCommand()
	invalid := root.ProviderAt(0)
	peer := root.ProviderAt(1)
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{Args: []string{"serve"}}).Require(t,
		clitest.InspectionRejected(),
		clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticInvalidCommandBatch).Present()),
		invalid.Outcome(cli.CommandProviderOutcomeInvalid),
		invalid.EntriesExactly(),
		peer.Outcome(cli.CommandProviderOutcomeAccepted),
	)
}

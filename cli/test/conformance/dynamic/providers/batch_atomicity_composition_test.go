package conformance

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

// A textual shortcut default outside its target's recognized flag scope is
// intrinsically invalid. It cannot publish a staged prefix, suppress an
// independent peer, or survive as an unsupported later value analysis.
func TestProviderShortcutDefaultScopeIsIntrinsicAcrossTargetForms(t *testing.T) {
	t.Parallel()
	type child struct{ Value string }
	for _, form := range []string{"staged handle", "owner path"} {
		for _, reverse := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/reverse=%t", form, reverse), func(t *testing.T) {
				t.Parallel()
				var invalidCalls, peerCalls atomic.Int32
				invalid := func(_ context.Context, batch *cli.CommandBatch[struct{}]) error { //nolint:unparam // CommandsFrom requires an error result; this provider intentionally succeeds.
					invalidCalls.Add(1)
					command := batch.Command(cli.Command[child]{
						Name: "serve",
						Declare: func(child *cli.CommandBuilder[child]) {
							child.Flags.String(&child.Config.Value).Long("value")
						},
						Run: func(context.Context, *child) error { return nil },
					})
					var target cli.CommandTarget = command
					if form == "owner path" {
						target = cli.CommandPath{"serve"}
					}
					batch.Shortcut(target, cli.CommandShortcut{Name: "short"}).
						DefaultFlag("--outside-scope", []string{"value"})
					return nil
				}
				peer := func(_ context.Context, batch *cli.CommandBatch[struct{}]) error { //nolint:unparam // CommandsFrom requires an error result; this provider intentionally succeeds.
					peerCalls.Add(1)
					batch.Command(cli.Command[struct{}]{Name: "peer"})
					return nil
				}
				definition := cli.Definition[struct{}]{
					Name: "tool",
					Declare: func(root *cli.CommandBuilder[struct{}]) {
						if reverse {
							root.Subcommands.CommandsFrom(peer)
							root.Subcommands.CommandsFrom(invalid)
						} else {
							root.Subcommands.CommandsFrom(invalid)
							root.Subcommands.CommandsFrom(peer)
						}
					},
				}
				app := clitest.Compile(t, definition)
				root := clitest.RootCommand()
				invalidProvider := root.ProviderAt(0)
				peerProvider := root.ProviderAt(1)
				if reverse {
					invalidProvider, peerProvider = peerProvider, invalidProvider
				}
				for run := 1; run <= 2; run++ {
					clitest.Inspect(t.Context(), app, cli.InspectionRequest{Args: []string{"peer"}}).Require(t,
						clitest.InspectionRejected(),
						clitest.FailsWith(clitest.DiagnosticsExactly(clitest.Diagnostic(cli.DiagnosticInvalidCommandBatch))),
						root.NamespaceCompleteness(cli.CommandNamespaceIncomplete),
						invalidProvider.Outcome(cli.CommandProviderOutcomeInvalid),
						invalidProvider.EntriesExactly(),
						peerProvider.Outcome(cli.CommandProviderOutcomeAccepted),
						peerProvider.EntriesExactly(root.Command("peer").CanonicalEntry()),
						root.Command("serve").ObservedDoesNotExist(),
					)
					if invalidCalls.Load() != int32(run) || peerCalls.Load() != int32(run) {
						t.Fatalf("run %d callbacks = invalid %d peer %d", run, invalidCalls.Load(), peerCalls.Load())
					}
				}
				// The same defect previously escaped publication as an
				// unsupported Run value analysis. Admission must fail cleanly.
				err := app.Run(t.Context(), cli.RunRequest{Args: []string{"short"}})
				if err == nil {
					t.Fatal("Run() admitted an invalid shortcut default scope")
				}
				clitest.Diagnostics(err).Require(t, clitest.Diagnostic(cli.DiagnosticInvalidCommandBatch).Present())
			})
		}
	}
}

// An empty effective alias or shortcut recognition interval is intrinsic
// invalidity for the declaring batch only.
func TestProviderEmptyRelationshipIntervalsPreservePeer(t *testing.T) {
	t.Parallel()
	for _, kind := range []string{"alias", "shortcut"} {
		for _, form := range []string{"staged handle", "owner path"} {
			t.Run(kind+"/"+form, func(t *testing.T) {
				t.Parallel()
				var invalidCalls, peerCalls atomic.Int32
				life := cli.ReleaseLifecycle{IntroducedIn: "1.0.0", RemovedIn: "1.0.0"}
				definition := cli.Definition[struct{}]{
					Name:    "tool",
					Release: cli.Release.SemVer("1.0.0"),
					Declare: func(root *cli.CommandBuilder[struct{}]) {
						root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[struct{}]) error {
							invalidCalls.Add(1)
							command := batch.Command(cli.Command[struct{}]{Name: "target"})
							target := cli.CommandTarget(command)
							if form == "owner path" {
								target = cli.CommandPath{"target"}
							}
							switch kind {
							case "alias":
								batch.Alias(target, cli.CommandAlias{Name: "empty", Release: life})
							default:
								batch.Shortcut(target, cli.CommandShortcut{Name: "empty", Args: []string{"--help"}, Release: life})
							}
							return nil
						})
						root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[struct{}]) error {
							peerCalls.Add(1)
							batch.Command(cli.Command[struct{}]{Name: "peer"})
							return nil
						})
					},
				}
				app := clitest.Compile(t, definition)
				root := clitest.RootCommand()
				clitest.Inspect(t.Context(), app, cli.InspectionRequest{Args: []string{"peer"}}).Require(t,
					clitest.InspectionRejected(),
					clitest.FailsWith(clitest.DiagnosticsExactly(clitest.Diagnostic(cli.DiagnosticInvalidCommandBatch))),
					root.NamespaceCompleteness(cli.CommandNamespaceIncomplete),
					root.ProviderAt(0).Outcome(cli.CommandProviderOutcomeInvalid),
					root.ProviderAt(0).EntriesExactly(),
					root.ProviderAt(1).Outcome(cli.CommandProviderOutcomeAccepted),
					root.ProviderAt(1).EntriesExactly(root.Command("peer").CanonicalEntry()),
					root.Command("target").ObservedDoesNotExist(),
				)
				if invalidCalls.Load() != 1 || peerCalls.Load() != 1 {
					t.Fatalf("callbacks = invalid %d peer %d, want one each", invalidCalls.Load(), peerCalls.Load())
				}
			})
		}
	}
}

// Intrinsic default overlap is invalid authoring, a default overlap with
// accepted static authority rejects only the provider batch, and a peer
// default overlap rejects the whole connected set symmetrically.
func TestProviderDefaultOverlapClassification(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name            string
		staticDefault   bool
		peerDefault     bool
		intrinsic       bool
		wantFirst       cli.CommandProviderOutcome
		wantSecond      cli.CommandProviderOutcome
		wantPeer        cli.CommandProviderOutcome
		wantDiagnostics int
	}{
		{
			name:            "intrinsic same batch",
			intrinsic:       true,
			wantFirst:       cli.CommandProviderOutcomeInvalid,
			wantSecond:      cli.CommandProviderOutcomeAccepted,
			wantPeer:        cli.CommandProviderOutcomeAccepted,
			wantDiagnostics: 1,
		},
		{
			name:            "static proved conflict",
			staticDefault:   true,
			wantFirst:       cli.CommandProviderOutcomeRejected,
			wantSecond:      cli.CommandProviderOutcomeAccepted,
			wantPeer:        cli.CommandProviderOutcomeAccepted,
			wantDiagnostics: 1,
		},
		{
			name:            "peer proved conflict",
			peerDefault:     true,
			wantFirst:       cli.CommandProviderOutcomeRejected,
			wantSecond:      cli.CommandProviderOutcomeRejected,
			wantPeer:        cli.CommandProviderOutcomeAccepted,
			wantDiagnostics: 2,
		},
	} {
		for _, reverse := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/reverse=%t", test.name, reverse), func(t *testing.T) {
				t.Parallel()
				var calls [3]atomic.Int32
				first := func(_ context.Context, batch *cli.CommandBatch[struct{}]) error {
					calls[0].Add(1)
					batch.Command(cli.Command[struct{}]{Name: "first"}).Default()
					if test.intrinsic {
						batch.Command(cli.Command[struct{}]{Name: "second-in-batch"}).Default()
					}
					return nil
				}
				second := func(_ context.Context, batch *cli.CommandBatch[struct{}]) error {
					calls[1].Add(1)
					if test.peerDefault {
						batch.Command(cli.Command[struct{}]{Name: "second"}).Default()
					} else {
						batch.Command(cli.Command[struct{}]{Name: "second"})
					}
					return nil
				}
				peer := func(_ context.Context, batch *cli.CommandBatch[struct{}]) error {
					calls[2].Add(1)
					batch.Command(cli.Command[struct{}]{Name: "peer"})
					return nil
				}
				order := []cli.CommandProvider[struct{}]{first, second, peer}
				if reverse {
					order = []cli.CommandProvider[struct{}]{peer, second, first}
				}
				definition := cli.Definition[struct{}]{
					Name: "tool",
					Declare: func(root *cli.CommandBuilder[struct{}]) {
						if test.staticDefault {
							root.Subcommands.Command(cli.Command[struct{}]{Name: "static"}).Default()
						}
						for _, provider := range order {
							root.Subcommands.CommandsFrom(provider)
						}
					},
				}
				app := clitest.Compile(t, definition)
				root := clitest.RootCommand()
				firstProvider, secondProvider, peerProvider := root.ProviderAt(0), root.ProviderAt(1), root.ProviderAt(2)
				if reverse {
					firstProvider, peerProvider = peerProvider, firstProvider
				}
				failure := clitest.FailsWith(
					clitest.DiagnosticsExactly(providerDefaultDiagnosticLocators(test.wantDiagnostics)...),
				)
				proof := clitest.Inspect(t.Context(), app, cli.InspectionRequest{Args: []string{"peer"}})
				expectations := []clitest.InspectionExpectation{
					clitest.InspectionRejected(),
					failure,
					firstProvider.Outcome(test.wantFirst),
					firstProvider.EntriesExactly(),
					secondProvider.Outcome(test.wantSecond),
					peerProvider.Outcome(test.wantPeer),
					peerProvider.EntriesExactly(root.Command("peer").CanonicalEntry()),
					root.Command("peer").Exists(),
				}
				if test.wantSecond == cli.CommandProviderOutcomeAccepted {
					expectations = append(expectations, secondProvider.EntriesExactly(root.Command("second").CanonicalEntry()))
				}
				if test.intrinsic {
					expectations = append(expectations, root.Command("second-in-batch").ObservedDoesNotExist())
				}
				if test.staticDefault {
					expectations = append(expectations, root.Command("static").Exists())
				}
				proof.Require(t, expectations...)
				for index := range calls {
					if calls[index].Load() != 1 {
						t.Fatalf("provider callback %d = %d, want one", index, calls[index].Load())
					}
				}
			})
		}
	}
}

func providerDefaultDiagnosticLocators(count int) []clitest.DiagnosticLocator {
	locators := make([]clitest.DiagnosticLocator, count)
	for index := range locators {
		locators[index] = clitest.DiagnosticAt(index)
	}
	return locators
}

// Concurrent operations must each evaluate every provider exactly once and
// preserve the same intrinsic-invalid versus valid-peer classification.
func TestProviderBatchAtomicityConcurrentOperations(t *testing.T) {
	t.Parallel()
	type child struct{ Value string }
	var invalidCalls, peerCalls atomic.Int32
	definition := cli.Definition[struct{}]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[struct{}]) error {
				invalidCalls.Add(1)
				batch.Command(cli.Command[child]{
					Name: "broken",
					Declare: func(child *cli.CommandBuilder[child]) {
						child.Flags.String(&child.Config.Value).Long("value")
					},
				})
				batch.Alias(cli.CommandPath{"broken"}, cli.CommandAlias{Name: ""})
				return nil
			})
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[struct{}]) error {
				peerCalls.Add(1)
				batch.Command(cli.Command[struct{}]{Name: "peer"})
				return nil
			})
		},
	}
	app := clitest.Compile(t, definition)
	const operations = 12
	var wait sync.WaitGroup
	errors := make(chan string, operations)
	for range operations {
		wait.Go(func() {
			proof := clitest.Inspect(t.Context(), app, cli.InspectionRequest{Args: []string{"peer"}})
			result, _ := proof.Inspection()
			outcomes := make(map[cli.CommandProviderOutcome]int)
			for _, provider := range result.CommandProviders {
				outcomes[provider.Outcome]++
			}
			if outcomes[cli.CommandProviderOutcomeInvalid] != 1 || outcomes[cli.CommandProviderOutcomeAccepted] != 1 {
				errors <- fmt.Sprintf("outcomes = %v", outcomes)
				return
			}
			found := false
			for _, command := range result.Commands {
				found = found || command.Name == "peer"
			}
			if !found {
				errors <- "accepted peer is missing"
			}
		})
	}
	wait.Wait()
	close(errors)
	for message := range errors {
		t.Fatal(message)
	}
	if invalidCalls.Load() != operations || peerCalls.Load() != operations {
		t.Fatalf("callbacks = invalid %d peer %d, want %d each", invalidCalls.Load(), peerCalls.Load(), operations)
	}
}

// A textual shortcut default may name a flag declared on an ancestor of the
// canonical target; recognition authority follows the complete selected path.
func TestProviderShortcutTextualDefaultAncestorScope(t *testing.T) {
	t.Parallel()
	type config struct{ Global string }
	definition := cli.Definition[config]{
		Name: "tool", Help: cli.HelpConfig{Disabled: true},
		Declare: func(root *cli.CommandBuilder[config]) {
			global := root.Values.String(&root.Config.Global)
			root.Flags.ValueFor(global).Long("global")
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
				batch.Command(cli.Command[struct{}]{Name: "serve"})
				batch.Shortcut(cli.CommandPath{"serve"}, cli.CommandShortcut{Name: "short"}).
					DefaultFlag("--global", []string{"ancestor-default"})
				return nil
			})
		},
	}
	app := clitest.Compile(t, definition)
	root := clitest.RootCommand()
	in := clitest.Inspect(t.Context(), app, cli.InspectionRequest{Args: []string{"short"}})
	in.Require(t,
		clitest.InspectionReady(),
		root.ProviderAt(0).Outcome(cli.CommandProviderOutcomeAccepted),
		root.ProviderAt(0).EntriesExactly(root.Command("serve").CanonicalEntry(), root.Shortcut("short")),
		root.ValueAt(0).Resolved(),
		root.ValueAt(0).Text("ancestor-default"),
	)
}

// A provider nested below root may still name a root ancestor flag in a
// textual shortcut default. Validation must inspect the complete canonical
// root-to-target path, exactly as resolution does.
func TestProviderShortcutTextualDefaultNestedOwnerAncestorScope(t *testing.T) {
	t.Parallel()
	type config struct{ Global string }
	definition := cli.Definition[config]{
		Name: "tool", Help: cli.HelpConfig{Disabled: true},
		Declare: func(root *cli.CommandBuilder[config]) {
			global := root.Values.String(&root.Config.Global)
			root.Flags.ValueFor(global).Long("global")
			root.Subcommands.Command(cli.Command[config]{
				Name: "group",
				Declare: func(group *cli.CommandBuilder[config]) {
					group.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
						batch.Command(cli.Command[struct{}]{Name: "serve"})
						batch.Shortcut(cli.CommandPath{"serve"}, cli.CommandShortcut{Name: "fast"}).
							DefaultFlag("--global", []string{"ancestor-default"})
						return nil
					})
				},
			})
		},
	}
	app := clitest.Compile(t, definition)
	root := clitest.RootCommand()
	in := clitest.Inspect(t.Context(), app, cli.InspectionRequest{Args: []string{"group", "fast"}})
	group := root.Command("group")
	in.Require(t,
		clitest.InspectionReady(),
		group.ProviderAt(0).Outcome(cli.CommandProviderOutcomeAccepted),
		group.ProviderAt(0).EntriesExactly(group.Command("serve").CanonicalEntry(), group.Shortcut("fast")),
		root.ValueAt(0).Resolved(),
		root.ValueAt(0).Text("ancestor-default"),
	)
}

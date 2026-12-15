package conformance

import (
	"context"
	"fmt"
	"slices"
	"sync/atomic"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

// A static ordinary literal and a provider command can share a complete input
// token even when their effective normalization policies differ. Settlement
// rejects only the contributing batch; the independent peer survives.
func TestProviderOrdinaryLiteralConflictAttribution(t *testing.T) {
	t.Parallel()
	for _, fold := range []bool{false, true} {
		for _, reverse := range []bool{false, true} {
			t.Run(foldSuffix(fold, reverse), func(t *testing.T) {
				t.Parallel()
				type config struct{ Flag bool }
				var conflictCalls, peerCalls atomic.Int32
				definition := cli.Definition[config]{
					Name: "tool",
					Declare: func(root *cli.CommandBuilder[config]) {
						if fold {
							root.Dialect.CommandNormalization(cli.NameNormalizationASCIICaseFold)
						}
						root.Flags.Bool(&root.Config.Flag).Literal("TAKE").FixedValue(true)
						conflict := func(_ context.Context, batch *cli.CommandBatch[config]) error {
							conflictCalls.Add(1)
							name := "TAKE"
							if fold {
								name = "take"
							}
							batch.Command(cli.Command[config]{Name: name})
							return nil
						}
						peer := func(_ context.Context, batch *cli.CommandBatch[config]) error {
							peerCalls.Add(1)
							batch.Command(cli.Command[config]{Name: "safe"})
							return nil
						}
						if reverse {
							root.Subcommands.CommandsFrom(peer)
							root.Subcommands.CommandsFrom(conflict)
						} else {
							root.Subcommands.CommandsFrom(conflict)
							root.Subcommands.CommandsFrom(peer)
						}
					},
				}
				app := clitest.Compile(t, definition)
				root := clitest.RootCommand()
				proof := clitest.Inspect(t.Context(), app, cli.InspectionRequest{Args: []string{"safe"}})
				proof.Require(t,
					clitest.InspectionRejected(),
					clitest.FailsWith(clitest.DiagnosticsExactly(clitest.Diagnostic(cli.DiagnosticInvalidCommandBatch))),
					root.NamespaceCompleteness(cli.CommandNamespaceIncomplete),
				)
				inspection, _ := proof.Inspection()
				accepted, rejected := 0, 0
				for _, provider := range inspection.CommandProviders {
					switch provider.Outcome {
					case cli.CommandProviderOutcomeAccepted:
						accepted++
						if len(provider.CommandEntries) != 1 || inspection.CommandEntries[provider.CommandEntries[0]].Name != "safe" {
							t.Fatalf("accepted provider published %v", provider.CommandEntries)
						}
					case cli.CommandProviderOutcomeRejected:
						rejected++
						if len(provider.CommandEntries) != 0 {
							t.Fatalf("rejected provider published %v", provider.CommandEntries)
						}
					default:
						t.Fatalf("unexpected provider outcome %v", provider.Outcome)
					}
				}
				if accepted != 1 || rejected != 1 || conflictCalls.Load() != 1 || peerCalls.Load() != 1 {
					t.Fatalf("accepted=%d rejected=%d calls=(%d,%d)", accepted, rejected, conflictCalls.Load(), peerCalls.Load())
				}
			})
		}
	}
}

func foldSuffix(fold, reverse bool) string {
	name := "exact"
	if fold {
		name = "folded"
	}
	if reverse {
		return name + "-peer-first"
	}
	return name + "-conflict-first"
}

func TestProviderMultipleClusterCompetitorsRejectOnlyConflictingBatches(t *testing.T) {
	t.Parallel()
	type config struct{ A, B bool }
	var calls [3]atomic.Int32
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Dialect.DashlessFlags(cli.DashlessFlagModeInitialCluster)
			root.Flags.Bool(&root.Config.A).Short('a').FixedValue(true)
			root.Flags.Bool(&root.Config.B).Short('b').FixedValue(true)
			names := []string{"ab", "ba", "safe"}
			for index, name := range names {
				root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
					calls[index].Add(1)
					batch.Command(cli.Command[config]{Name: name})
					return nil
				})
			}
		},
	}
	app := clitest.Compile(t, definition)
	proof := clitest.Inspect(t.Context(), app, cli.InspectionRequest{Args: []string{"safe"}})
	proof.Require(t,
		clitest.InspectionRejected(),
		clitest.FailsWith(
			clitest.DiagnosticsExactly(clitest.DiagnosticAt(0), clitest.DiagnosticAt(1)),
			clitest.DiagnosticAt(0).Code(cli.DiagnosticInvalidCommandBatch),
			clitest.DiagnosticAt(1).Code(cli.DiagnosticInvalidCommandBatch),
		),
	)
	inspection, _ := proof.Inspection()
	accepted, rejected := 0, 0
	for _, provider := range inspection.CommandProviders {
		switch provider.Outcome {
		case cli.CommandProviderOutcomeAccepted:
			accepted++
			if len(provider.CommandEntries) != 1 || inspection.CommandEntries[provider.CommandEntries[0]].Name != "safe" {
				t.Fatalf("accepted provider published %v", provider.CommandEntries)
			}
		case cli.CommandProviderOutcomeRejected:
			rejected++
			if len(provider.CommandEntries) != 0 {
				t.Fatalf("rejected provider published %v", provider.CommandEntries)
			}
		default:
			t.Fatalf("unexpected provider outcome %v", provider.Outcome)
		}
	}
	if accepted != 1 || rejected != 2 {
		t.Fatalf("accepted=%d rejected=%d", accepted, rejected)
	}
	for index := range calls {
		if calls[index].Load() != 1 {
			t.Fatalf("provider %d calls=%d", index, calls[index].Load())
		}
	}
}

func TestProviderAttachedLiteralConflictInvalidatesOnlyBatch(t *testing.T) {
	t.Parallel()
	type config struct{ A, B string }
	var conflictCalls, peerCalls atomic.Int32
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
				conflictCalls.Add(1)
				batch.Command(cli.Command[config]{
					Name: "container",
					Declare: func(child *cli.CommandBuilder[config]) {
						child.Flags.String(&child.Config.A).Literal("a").ValueForms(cli.FlagValueFormJoined)
						child.Flags.String(&child.Config.B).Literal("ab").ValueForms(cli.FlagValueFormJoined)
					},
				})
				return nil
			})
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
				peerCalls.Add(1)
				batch.Command(cli.Command[config]{Name: "safe"})
				return nil
			})
		},
	}
	app := clitest.Compile(t, definition)
	proof := clitest.Inspect(t.Context(), app, cli.InspectionRequest{Args: []string{"safe"}})
	proof.Require(t,
		clitest.InspectionRejected(),
		clitest.FailsWith(clitest.DiagnosticsExactly(clitest.Diagnostic(cli.DiagnosticInvalidCommandBatch))),
	)
	inspection, _ := proof.Inspection()
	for _, provider := range inspection.CommandProviders {
		switch provider.Outcome {
		case cli.CommandProviderOutcomeInvalid:
			if len(provider.CommandEntries) != 0 {
				t.Fatalf("invalid provider published %v", provider.CommandEntries)
			}
		case cli.CommandProviderOutcomeAccepted:
			if len(provider.CommandEntries) != 1 || inspection.CommandEntries[provider.CommandEntries[0]].Name != "safe" {
				t.Fatalf("accepted provider published %v", provider.CommandEntries)
			}
		default:
			t.Fatalf("unexpected provider outcome %v", provider.Outcome)
		}
	}
	if conflictCalls.Load() != 1 || peerCalls.Load() != 1 {
		t.Fatalf("calls=(%d,%d)", conflictCalls.Load(), peerCalls.Load())
	}
}

func TestProviderDisjointClusterAndAssignedLiteralIsAccepted(t *testing.T) {
	t.Parallel()
	type config struct {
		A, B bool
		Text string
	}
	var got config
	calls := 0
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
				calls++
				batch.Command(cli.Command[config]{
					Name: "container",
					Declare: func(child *cli.CommandBuilder[config]) {
						child.Dialect.DashlessFlags(cli.DashlessFlagModeInitialCluster)
						child.Flags.Bool(&child.Config.A).Short('a').FixedValue(true)
						child.Flags.Bool(&child.Config.B).Short('b').FixedValue(true)
						child.Flags.String(&child.Config.Text).Literal("a").ValueForms(cli.FlagValueFormAssigned)
					},
					Run: func(_ context.Context, value *config) error {
						got = *value
						return nil
					},
				})
				return nil
			})
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
				batch.Command(cli.Command[config]{Name: "safe"})
				return nil
			})
		},
	}
	app := clitest.Compile(t, definition)
	proof := clitest.Inspect(t.Context(), app, cli.InspectionRequest{Args: []string{"safe"}})
	proof.Require(t, clitest.InspectionReady())
	inspection, _ := proof.Inspection()
	for _, provider := range inspection.CommandProviders {
		if provider.Outcome != cli.CommandProviderOutcomeAccepted {
			t.Fatalf("provider outcome=%v", provider.Outcome)
		}
	}
	afterInspect := calls
	if err := app.Run(t.Context(), cli.RunRequest{Args: []string{"container", "a=canary"}}); err != nil {
		t.Fatalf("Run(container a=canary): %v", err)
	}
	if got.Text != "canary" || got.A || got.B || calls != afterInspect+1 {
		t.Fatalf("config=%+v calls=%d afterInspect=%d", got, calls, afterInspect)
	}
}

func TestProviderMixedNormalizationLiteralCommandConflict(t *testing.T) {
	t.Parallel()
	type config struct{ Value string }
	var conflictCalls, peerCalls atomic.Int32
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Dialect.FlagNormalization(cli.NameNormalizationExact)
			root.Dialect.CommandNormalization(cli.NameNormalizationASCIICaseFold)
			root.Flags.String(&root.Config.Value).Literal("A").ValueForms(cli.FlagValueFormJoined)
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
				conflictCalls.Add(1)
				batch.Command(cli.Command[config]{Name: "abc"})
				return nil
			})
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
				peerCalls.Add(1)
				batch.Command(cli.Command[config]{Name: "other"})
				return nil
			})
		},
	}
	app := clitest.Compile(t, definition)
	proof := clitest.Inspect(t.Context(), app, cli.InspectionRequest{Args: []string{"other"}})
	proof.Require(t,
		clitest.InspectionRejected(),
		clitest.FailsWith(clitest.DiagnosticsExactly(clitest.Diagnostic(cli.DiagnosticInvalidCommandBatch))),
	)
	inspection, _ := proof.Inspection()
	accepted, rejected := 0, 0
	for _, provider := range inspection.CommandProviders {
		switch provider.Outcome {
		case cli.CommandProviderOutcomeAccepted:
			accepted++
			if len(provider.CommandEntries) != 1 || inspection.CommandEntries[provider.CommandEntries[0]].Name != "other" {
				t.Fatalf("accepted provider published %v", provider.CommandEntries)
			}
		case cli.CommandProviderOutcomeRejected:
			rejected++
			if len(provider.CommandEntries) != 0 {
				t.Fatalf("rejected provider published %v", provider.CommandEntries)
			}
		default:
			t.Fatalf("unexpected provider outcome %v", provider.Outcome)
		}
	}
	if accepted != 1 || rejected != 1 || conflictCalls.Load() != 1 || peerCalls.Load() != 1 {
		t.Fatalf("accepted=%d rejected=%d calls=(%d,%d)", accepted, rejected, conflictCalls.Load(), peerCalls.Load())
	}
}

func TestProviderMultipleRelationshipAmbiguitiesPreserveFacts(t *testing.T) {
	t.Parallel()
	type config struct{}
	for _, reverseAliases := range []bool{false, true} {
		for _, reverseProviders := range []bool{false, true} {
			t.Run(fmt.Sprintf("aliases=%t/providers=%t", reverseAliases, reverseProviders), func(t *testing.T) {
				t.Parallel()
				var aCalls, bCalls, bRuns atomic.Int32
				providerA := func(_ context.Context, batch *cli.CommandBatch[config]) error { //nolint:unparam // CommandsFrom requires an error result; this provider intentionally succeeds.
					aCalls.Add(1)
					batch.Command(cli.Command[config]{Name: "x"})
					aliases := []struct {
						path  cli.CommandPath
						alias cli.CommandAlias
					}{
						{path: cli.CommandPath{"x"}, alias: cli.CommandAlias{Name: "link-x"}},
						{path: cli.CommandPath{"y"}, alias: cli.CommandAlias{Name: "link-y"}},
					}
					if reverseAliases {
						aliases[0], aliases[1] = aliases[1], aliases[0]
					}
					for _, alias := range aliases {
						batch.Alias(alias.path, alias.alias)
					}
					return nil
				}
				providerB := func(_ context.Context, batch *cli.CommandBatch[config]) error { //nolint:unparam // CommandsFrom requires an error result; this provider intentionally succeeds.
					bCalls.Add(1)
					batch.Command(cli.Command[config]{Name: "x", Run: func(context.Context, *config) error {
						bRuns.Add(1)
						return nil
					}})
					return nil
				}
				definition := cli.Definition[config]{
					Name:    "audit",
					Release: cli.Release.Ordered("2", "1", "2"),
					Help:    cli.HelpConfig{Disabled: true},
					Declare: func(root *cli.CommandBuilder[config]) {
						root.Subcommands.Command(cli.Command[config]{Name: "y", Release: cli.ReleaseLifecycle{RemovedIn: "2"}})
						root.Subcommands.Command(cli.Command[config]{Name: "y", Release: cli.ReleaseLifecycle{IntroducedIn: "2"}})
						if reverseProviders {
							root.Subcommands.CommandsFrom(providerB)
							root.Subcommands.CommandsFrom(providerA)
						} else {
							root.Subcommands.CommandsFrom(providerA)
							root.Subcommands.CommandsFrom(providerB)
						}
					},
				}
				app := clitest.Compile(t, definition)
				inspection, err := app.Inspect(t.Context(), cli.InspectionRequest{Args: []string{"x"}})
				if err == nil {
					t.Fatal("incomplete demanded namespace was reported ready")
				}
				accepted, rejected := 0, 0
				for _, provider := range inspection.CommandProviders {
					switch provider.Outcome {
					case cli.CommandProviderOutcomeAccepted:
						accepted++
						if len(provider.CommandEntries) != 1 || inspection.CommandEntries[provider.CommandEntries[0]].Name != "x" {
							t.Fatalf("accepted provider entries=%v", provider.CommandEntries)
						}
					case cli.CommandProviderOutcomeRejected:
						rejected++
						if len(provider.CommandEntries) != 0 {
							t.Fatalf("rejected provider entries=%v", provider.CommandEntries)
						}
					default:
						t.Fatalf("unexpected provider outcome %v", provider.Outcome)
					}
				}
				if accepted != 1 || rejected != 1 {
					t.Fatalf("accepted=%d rejected=%d providers=%+v", accepted, rejected, inspection.CommandProviders)
				}
				if aCalls.Load() != 1 || bCalls.Load() != 1 {
					t.Fatalf("calls=(%d,%d)", aCalls.Load(), bCalls.Load())
				}
				if err := app.Run(t.Context(), cli.RunRequest{Args: []string{"x"}}); err == nil {
					t.Fatal("Run accepted an incomplete demanded namespace")
				}
				if bRuns.Load() != 0 {
					t.Fatalf("incomplete namespace executed B handler %d times", bRuns.Load())
				}
			})
		}
	}
}

func TestProviderIrreducibleStaticAmbiguityWithRemovableAlternative(t *testing.T) {
	t.Parallel()
	type config struct{}
	for _, test := range []struct {
		name            string
		extra, includeA bool
	}{
		{name: "static-only", includeA: true},
		{name: "static-plus-provider", extra: true, includeA: true},
		{name: "B-isolated", extra: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			var bRuns atomic.Int32
			definition := cli.Definition[config]{
				Name:    "audit",
				Release: cli.Release.Ordered("2", "1", "2", "3"),
				Help:    cli.HelpConfig{Disabled: true},
				Declare: func(b *cli.CommandBuilder[config]) {
					b.Subcommands.Command(cli.Command[config]{Name: "y", Release: cli.ReleaseLifecycle{RemovedIn: "2"}})
					b.Subcommands.Command(cli.Command[config]{Name: "y", Release: cli.ReleaseLifecycle{IntroducedIn: "3"}})
					if test.includeA {
						b.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
							batch.Command(cli.Command[config]{Name: "x"})
							batch.Alias(cli.CommandPath{"y"}, cli.CommandAlias{Name: "link-y"})
							return nil
						})
					}
					b.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
						batch.Command(cli.Command[config]{Name: "x", Run: func(context.Context, *config) error {
							bRuns.Add(1)
							return nil
						}})
						if test.extra {
							batch.Command(cli.Command[config]{Name: "y", Release: cli.ReleaseLifecycle{IntroducedIn: "2", RemovedIn: "3"}})
						}
						return nil
					})
				},
			}
			app := clitest.Compile(t, definition)
			proof := clitest.Inspect(t.Context(), app, cli.InspectionRequest{Args: []string{"x"}})
			inspection, err := proof.Inspection()
			if test.includeA {
				if err == nil {
					t.Fatal("want incomplete")
				}
			} else if err != nil {
				t.Fatalf("isolated B rejected: %v", err)
			}
			providers := make([]cli.CommandProviderInspection, 0, len(inspection.CommandProviders))
			for _, provider := range inspection.CommandProviders {
				providers = append(providers, provider)
			}
			slices.SortFunc(providers, func(left, right cli.CommandProviderInspection) int {
				return left.DeclarationIndex - right.DeclarationIndex
			})
			if !test.includeA {
				if len(providers) != 1 || providers[0].Outcome != cli.CommandProviderOutcomeAccepted || len(providers[0].CommandEntries) != 2 {
					t.Fatalf("isolated B invalid: %+v", providers)
				}
				return
			}
			if len(providers) != 2 {
				t.Fatalf("providers=%+v", providers)
			}
			if providers[0].Outcome != cli.CommandProviderOutcomeRejected || len(providers[0].CommandEntries) != 0 {
				t.Fatalf("A must reject: %+v", providers[0])
			}
			if providers[1].Outcome != cli.CommandProviderOutcomeAccepted {
				t.Fatalf("B must survive: %+v", providers[1])
			}
			want := 1
			if test.extra {
				want = 2
			}
			if len(providers[1].CommandEntries) != want {
				t.Fatalf("B entries=%v want=%d", providers[1].CommandEntries, want)
			}
			if err := app.Run(t.Context(), cli.RunRequest{Args: []string{"x"}}); err == nil || bRuns.Load() != 0 {
				t.Fatalf("incomplete namespace admitted Run: err=%v runs=%d", err, bRuns.Load())
			}
		})
	}
}

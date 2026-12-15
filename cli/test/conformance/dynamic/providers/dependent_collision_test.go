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

func TestProviderCanonicalTargetConflictSettlesBeforeDependentCollision(t *testing.T) {
	t.Parallel()
	type config = struct{}
	for _, tc := range []struct {
		name                                                 string
		duplicate, uniqueTarget, canonicalDependent, reverse bool
	}{
		{name: "genuine relationship conflict"},
		{name: "ambiguous target", duplicate: true},
		{name: "ambiguous target and canonical peer", duplicate: true, canonicalDependent: true},
		{name: "unique lost target", duplicate: true, uniqueTarget: true},
		{name: "unique lost target and canonical peer", duplicate: true, uniqueTarget: true, canonicalDependent: true},
		{name: "reverse declaration order", duplicate: true, reverse: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var calls atomic.Int32
			var handled atomic.Bool
			declareTarget := func(_ context.Context, batch *cli.CommandBatch[config]) error {
				batch.Command(cli.Command[config]{Name: "target"})
				if tc.uniqueTarget {
					batch.Command(cli.Command[config]{Name: "anchor"})
				}
				return nil
			}
			declareDuplicate := func(_ context.Context, batch *cli.CommandBatch[config]) error {
				batch.Command(cli.Command[config]{Name: "target"})
				return nil
			}
			declareDependent := func(_ context.Context, batch *cli.CommandBatch[config]) error {
				target := "target"
				if tc.uniqueTarget {
					target = "anchor"
				}
				batch.Alias(cli.CommandPath{target}, cli.CommandAlias{Name: "link"})
				if tc.canonicalDependent {
					batch.Command(cli.Command[config]{Name: "serve"})
				} else {
					batch.Alias(cli.CommandPath{"other"}, cli.CommandAlias{Name: "serve"})
				}
				return nil
			}
			declarePeer := func(_ context.Context, batch *cli.CommandBatch[config]) error {
				command := cli.Command[config]{Name: "serve", Run: func(context.Context, *config) error {
					handled.Store(true)
					return nil
				}}
				batch.Command(command)
				return nil
			}
			providers := []cli.CommandProvider[config]{declareTarget}
			if tc.duplicate {
				providers = append(providers, declareDuplicate)
			}
			providers = append(providers, declareDependent, declarePeer)
			if tc.reverse {
				slices.Reverse(providers)
			}
			definition := cli.Definition[config]{Name: "tool", Declare: func(root *cli.CommandBuilder[config]) {
				root.Subcommands.Command(cli.Command[config]{Name: "other"})
				for _, provider := range providers {
					provide := func(ctx context.Context, batch *cli.CommandBatch[config]) error {
						calls.Add(1)
						return provider(ctx, batch)
					}
					root.Subcommands.CommandsFrom(provide)
				}
			}}
			app := clitest.Compile(t, definition)
			root := clitest.RootCommand()
			failure := clitest.FailsWith(clitest.DiagnosticAt(0).Code(cli.DiagnosticInvalidCommandBatch))
			request := cli.InspectionRequest{Args: []string{"serve"}}
			proof := clitest.Inspect(t.Context(), app, request)
			_, inspectErr := proof.Inspection()
			report := cli.Diagnostics(inspectErr)
			if len(report.Diagnostics) != len(providers)-1 {
				t.Fatalf("diagnostics=%d, want %d rejected batches", len(report.Diagnostics), len(providers)-1)
			}
			for _, diagnostic := range report.Diagnostics {
				if diagnostic.Code != cli.DiagnosticInvalidCommandBatch {
					t.Fatalf("unexpected diagnostic code %v", diagnostic.Code)
				}
			}
			proof.Require(t, failure, clitest.InspectionRejected(), root.NamespaceCompleteness(cli.CommandNamespaceIncomplete))
			acceptedIndex, acceptedName := 0, "target"
			if tc.duplicate {
				acceptedIndex, acceptedName = len(providers)-1, "serve"
				if tc.reverse {
					acceptedIndex = 0
				}
			}
			for index := range providers {
				provider := root.ProviderAt(index)
				if index == acceptedIndex {
					proof.Require(t, failure, provider.Outcome(cli.CommandProviderOutcomeAccepted), provider.EntriesExactly(root.Command(acceptedName).CanonicalEntry()))
				} else {
					proof.Require(t, failure, provider.Outcome(cli.CommandProviderOutcomeRejected), provider.EntriesExactly())
				}
			}
			if tc.duplicate {
				completion := cli.CompletionRequest{Args: []string{"se"}, Cursor: cli.CompletionCursor{Argument: 0, Byte: 2}}
				clitest.Complete(t.Context(), app, completion).Require(t, failure, clitest.CompletionPartial(), clitest.CompletionObservedItemsExactly(clitest.CompletionItem("serve")))
				run := cli.RunRequest{Args: []string{"serve"}}
				if err := app.Run(t.Context(), run); err == nil || handled.Load() {
					t.Fatalf("incomplete namespace admitted Run: %v, handler=%t", err, handled.Load())
				}
			}
			wantCalls := len(providers)
			if tc.duplicate {
				wantCalls *= 3
			}
			if int(calls.Load()) != wantCalls {
				t.Fatalf("provider callbacks=%d, want %d", calls.Load(), wantCalls)
			}
		})
	}
}

func TestProviderAmbiguousSupplierRejectionCanSettleAnotherExactPath(t *testing.T) {
	t.Parallel()
	// The other path cannot become unique. Its owner must disappear before
	// the dependent path is classified; neither canonical pair overlaps.
	definition := cli.Definition[struct{}]{Name: "tool", Release: cli.Release.Ordered("2", "1", "2"), Declare: func(root *cli.CommandBuilder[struct{}]) {
		old := cli.ReleaseLifecycle{RemovedIn: "2"}
		current := cli.ReleaseLifecycle{IntroducedIn: "2"}
		root.Subcommands.Command(cli.Command[struct{}]{Name: "other", Release: old})
		root.Subcommands.Command(cli.Command[struct{}]{Name: "other", Release: current})
		root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[struct{}]) error {
			batch.Command(cli.Command[struct{}]{Name: "target", Release: old})
			batch.Alias(cli.CommandPath{"other"}, cli.CommandAlias{Name: "unsettled"})
			return nil
		})
		root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[struct{}]) error {
			batch.Command(cli.Command[struct{}]{Name: "target", Release: current})
			return nil
		})
		root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[struct{}]) error {
			batch.Alias(cli.CommandPath{"target"}, cli.CommandAlias{Name: "linked"})
			return nil
		})
	}}
	app := clitest.Compile(t, definition)
	root := clitest.RootCommand()
	failure := clitest.FailsWith(clitest.DiagnosticAt(0).Code(cli.DiagnosticInvalidCommandBatch))
	request := cli.InspectionRequest{Args: []string{"linked"}}
	proof := clitest.Inspect(t.Context(), app, request)
	proof.Require(t, failure, clitest.InspectionRejected(),
		root.ProviderAt(0).Outcome(cli.CommandProviderOutcomeRejected),
		root.ProviderAt(0).EntriesExactly(),
		root.ProviderAt(1).Outcome(cli.CommandProviderOutcomeAccepted),
		root.ProviderAt(1).EntriesExactly(root.Command("target").CanonicalEntry()),
		root.ProviderAt(2).Outcome(cli.CommandProviderOutcomeAccepted),
		root.ProviderAt(2).EntriesExactly(root.Alias("linked")),
		root.Alias("linked").Targets(root.Command("target")),
	)
}

func TestProviderConnectedCanonicalAndRelationshipConflictsRejectAllPeers(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name                       string
		shortcut, reverse, missing bool
	}{
		{name: "alias"},
		{name: "shortcut", shortcut: true},
		{name: "reversed alias", reverse: true},
		{name: "reversed shortcut", shortcut: true, reverse: true},
		{name: "missing target", shortcut: true, missing: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			type config = struct{}
			var calls atomic.Int32
			connected := func(_ context.Context, batch *cli.CommandBatch[config]) error {
				batch.Command(cli.Command[config]{Name: "target"})
				anchor := "other"
				if tc.missing {
					anchor = "missing"
				}
				if tc.shortcut {
					batch.Shortcut(cli.CommandPath{anchor}, cli.CommandShortcut{Name: "serve", Args: []string{"--help"}})
				} else {
					batch.Alias(cli.CommandPath{anchor}, cli.CommandAlias{Name: "serve"})
				}
				return nil
			}
			canonical := func(_ context.Context, batch *cli.CommandBatch[config]) error {
				batch.Command(cli.Command[config]{Name: "target"})
				return nil
			}
			peer := func(_ context.Context, batch *cli.CommandBatch[config]) error {
				batch.Command(cli.Command[config]{Name: "serve"})
				return nil
			}
			independent := func(_ context.Context, batch *cli.CommandBatch[config]) error {
				batch.Command(cli.Command[config]{Name: "unrelated"})
				return nil
			}
			providers := []cli.CommandProvider[config]{connected, canonical, peer, independent}
			names := []string{"", "target", "serve", "unrelated"}
			if tc.reverse {
				slices.Reverse(providers)
				slices.Reverse(names)
			}
			definition := cli.Definition[config]{Name: "tool", Declare: func(root *cli.CommandBuilder[config]) {
				root.Subcommands.Command(cli.Command[config]{Name: "other"})
				for _, provider := range providers {
					provide := func(ctx context.Context, batch *cli.CommandBatch[config]) error {
						calls.Add(1)
						return provider(ctx, batch)
					}
					root.Subcommands.CommandsFrom(provide)
				}
			}}
			app := clitest.Compile(t, definition)
			root := clitest.RootCommand()
			failure := clitest.FailsWith(clitest.DiagnosticAt(0).Code(cli.DiagnosticInvalidCommandBatch))
			request := cli.InspectionRequest{Args: []string{"serve"}}
			proof := clitest.Inspect(t.Context(), app, request)
			proof.Require(t, failure, clitest.InspectionRejected(), root.NamespaceCompleteness(cli.CommandNamespaceIncomplete))
			for index, name := range names {
				provider := root.ProviderAt(index)
				if name == "unrelated" || (tc.missing && name != "") {
					proof.Require(t, failure, provider.Outcome(cli.CommandProviderOutcomeAccepted), provider.EntriesExactly(root.Command(name).CanonicalEntry()))
				} else {
					proof.Require(t, failure, provider.Outcome(cli.CommandProviderOutcomeRejected), provider.EntriesExactly())
				}
			}
			if calls.Load() != 4 {
				t.Fatalf("provider calls=%d, want 4", calls.Load())
			}
		})
	}
}

func TestProviderMutualTargetConflictSetDoesNotPoisonDependentPeer(t *testing.T) {
	t.Parallel()
	definition := cli.Definition[struct{}]{Name: "tool", Declare: func(root *cli.CommandBuilder[struct{}]) {
		root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[struct{}]) error {
			batch.Command(cli.Command[struct{}]{Name: "left"})
			batch.Command(cli.Command[struct{}]{Name: "x"})
			batch.Alias(cli.CommandPath{"right"}, cli.CommandAlias{Name: "linked-right"})
			return nil
		})
		root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[struct{}]) error {
			batch.Command(cli.Command[struct{}]{Name: "x"})
			return nil
		})
		root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[struct{}]) error {
			batch.Command(cli.Command[struct{}]{Name: "right"})
			batch.Command(cli.Command[struct{}]{Name: "y"})
			batch.Alias(cli.CommandPath{"left"}, cli.CommandAlias{Name: "linked-left"})
			return nil
		})
		root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[struct{}]) error {
			batch.Command(cli.Command[struct{}]{Name: "y"})
			return nil
		})
		root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[struct{}]) error {
			batch.Command(cli.Command[struct{}]{Name: "serve"})
			batch.Alias(cli.CommandPath{"left"}, cli.CommandAlias{Name: "lost"})
			return nil
		})
		root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[struct{}]) error {
			batch.Command(cli.Command[struct{}]{Name: "serve"})
			return nil
		})
	}}
	app := clitest.Compile(t, definition)
	root := clitest.RootCommand()
	failure := clitest.FailsWith(clitest.DiagnosticAt(0).Code(cli.DiagnosticInvalidCommandBatch))
	request := cli.InspectionRequest{Args: []string{"serve"}}
	proof := clitest.Inspect(t.Context(), app, request)
	proof.Require(t, failure, clitest.InspectionRejected(), root.NamespaceCompleteness(cli.CommandNamespaceIncomplete))
	for index := range 5 {
		proof.Require(t, failure, root.ProviderAt(index).Outcome(cli.CommandProviderOutcomeRejected), root.ProviderAt(index).EntriesExactly())
	}
	proof.Require(t, failure, root.ProviderAt(5).Outcome(cli.CommandProviderOutcomeAccepted), root.ProviderAt(5).EntriesExactly(root.Command("serve").CanonicalEntry()))
}

func TestProviderAuthoredPathIgnoresInvocationNormalization(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		path  cli.CommandPath
		valid bool
	}{
		{path: cli.CommandPath{"target"}, valid: true},
		{path: cli.CommandPath{"TARGET"}},
		{path: cli.CommandPath{"alias"}},
		{path: cli.CommandPath{"tar"}},
		{path: cli.CommandPath{"target", "inner"}, valid: true},
		{path: cli.CommandPath{"target", "INNER"}},
		{path: cli.CommandPath{"TARGET", "inner"}},
	} {
		t.Run(fmt.Sprint(tc.path), func(t *testing.T) {
			t.Parallel()
			definition := cli.Definition[struct{}]{Name: "tool", Declare: func(root *cli.CommandBuilder[struct{}]) {
				root.Dialect.CommandNormalization(cli.NameNormalizationASCIICaseFold)
				command := cli.Command[struct{}]{Name: "target", Aliases: cli.Aliases("alias"), Declare: func(child *cli.CommandBuilder[struct{}]) {
					child.Subcommands.Command(cli.Command[struct{}]{Name: "inner"})
				}}
				root.Subcommands.Command(command)
				root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[struct{}]) error {
					if len(tc.path) == 1 {
						batch.Alias(tc.path, cli.CommandAlias{Name: "linked"})
					} else {
						batch.Shortcut(tc.path, cli.CommandShortcut{Name: "linked", Args: []string{"--help"}})
					}
					return nil
				})
			}}
			app := clitest.Compile(t, definition)
			request := cli.InspectionRequest{Args: []string{"LINKED"}}
			proof := clitest.Inspect(t.Context(), app, request)
			provider := clitest.RootCommand().ProviderAt(0)
			failure := clitest.FailsWith(clitest.DiagnosticAt(0).Code(cli.DiagnosticInvalidCommandBatch))
			if tc.valid {
				_, err := proof.Inspection()
				if err != nil {
					t.Fatalf("legal authored path rejected: %v, report=%+v", err, cli.Diagnostics(err))
				}
				proof.Require(t, clitest.InspectionReady(), provider.Outcome(cli.CommandProviderOutcomeAccepted))
			} else {
				proof.Require(t, failure, clitest.InspectionRejected(), provider.Outcome(cli.CommandProviderOutcomeRejected), provider.EntriesExactly())
			}
		})
	}
}

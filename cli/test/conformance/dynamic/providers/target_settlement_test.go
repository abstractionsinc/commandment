package conformance

import (
	"context"
	"sync/atomic"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestProviderImpossibleTargetDoesNotPoisonIndependentPeer(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name    string
		add     func(*cli.CommandBatch[struct{}])
		outcome cli.CommandProviderOutcome
	}{
		{
			name: "missing alias target",
			add: func(batch *cli.CommandBatch[struct{}]) {
				batch.Alias(cli.CommandPath{"absent"}, cli.CommandAlias{Name: "broken"})
			},
			outcome: cli.CommandProviderOutcomeRejected,
		},
		{
			name: "missing descendant shortcut target",
			add: func(batch *cli.CommandBatch[struct{}]) {
				batch.Command(cli.Command[struct{}]{Name: "outer"})
				batch.Shortcut(cli.CommandPath{"outer", "absent"}, cli.CommandShortcut{Name: "broken", Args: []string{"--help"}})
			},
			outcome: cli.CommandProviderOutcomeRejected,
		},
		{
			name: "intrinsic collision precedes missing target",
			add: func(batch *cli.CommandBatch[struct{}]) {
				batch.Command(cli.Command[struct{}]{Name: "DISCARDED"})
				batch.Alias(cli.CommandPath{"absent"}, cli.CommandAlias{Name: "broken"})
			},
			outcome: cli.CommandProviderOutcomeInvalid,
		},
	} {
		for _, order := range []struct {
			name    string
			invalid int
		}{
			{name: "invalid first", invalid: 0},
			{name: "invalid last", invalid: 1},
		} {
			t.Run(test.name+"/"+order.name, func(t *testing.T) {
				t.Parallel()
				var calls [2]atomic.Int32
				testDefinition := cli.Definition[struct{}]{
					Name: "tool",
					Declare: func(root *cli.CommandBuilder[struct{}]) {
						root.Dialect.CommandNormalization(cli.NameNormalizationASCIICaseFold)
						for index := range 2 {
							root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[struct{}]) error {
								calls[index].Add(1)
								batch.Command(cli.Command[struct{}]{Name: "serve"})
								if index == order.invalid {
									batch.Command(cli.Command[struct{}]{Name: "discarded"})
									test.add(batch)
								}
								return nil
							})
						}
					},
				}
				app := clitest.Compile(t, testDefinition)
				root := clitest.RootCommand()
				invalid := root.ProviderAt(order.invalid)
				peer := root.ProviderAt(1 - order.invalid)
				serve := root.Command("serve")
				for run := 1; run <= 2; run++ {
					proof := clitest.Inspect(t.Context(), app, cli.InspectionRequest{Args: []string{"serve"}})
					proof.Require(t,
						clitest.InspectionRejected(),
						clitest.FailsWith(clitest.DiagnosticsExactly(clitest.Diagnostic(cli.DiagnosticInvalidCommandBatch))),
						root.NamespaceCompleteness(cli.CommandNamespaceIncomplete),
						invalid.Outcome(test.outcome),
						invalid.EntriesExactly(),
						peer.Outcome(cli.CommandProviderOutcomeAccepted),
						peer.EntriesExactly(serve.CanonicalEntry()),
						root.Command("discarded").ObservedDoesNotExist(),
						root.Command("outer").ObservedDoesNotExist(),
					)
					for index := range calls {
						if got := calls[index].Load(); got != int32(run) {
							t.Fatalf("provider %d calls = %d, want %d", index, got, run)
						}
					}
				}
			})
		}
	}
}

func TestProviderTargetLossSettlesBeforeIndependentCollision(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name    string
		add     func(*cli.CommandBatch[struct{}])
		outcome cli.CommandProviderOutcome
	}{
		{
			name: "missing target",
			add: func(batch *cli.CommandBatch[struct{}]) {
				batch.Alias(cli.CommandPath{"absent"}, cli.CommandAlias{Name: "broken"})
			},
			outcome: cli.CommandProviderOutcomeRejected,
		},
		{
			name: "intrinsic collision",
			add: func(batch *cli.CommandBatch[struct{}]) {
				batch.Command(cli.Command[struct{}]{Name: "dup"})
				batch.Command(cli.Command[struct{}]{Name: "DUP"})
			},
			outcome: cli.CommandProviderOutcomeInvalid,
		},
		{
			name: "static collision",
			add: func(batch *cli.CommandBatch[struct{}]) {
				batch.Command(cli.Command[struct{}]{Name: "static"})
			},
			outcome: cli.CommandProviderOutcomeRejected,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			testDefinition := cli.Definition[struct{}]{
				Name: "tool",
				Declare: func(root *cli.CommandBuilder[struct{}]) {
					root.Dialect.CommandNormalization(cli.NameNormalizationASCIICaseFold)
					root.Subcommands.Command(cli.Command[struct{}]{Name: "static"})
					root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[struct{}]) error {
						batch.Command(cli.Command[struct{}]{Name: "lost"})
						test.add(batch)
						return nil
					})
					root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[struct{}]) error {
						batch.Command(cli.Command[struct{}]{Name: "serve"})
						batch.Alias(cli.CommandPath{"lost"}, cli.CommandAlias{Name: "linked"})
						return nil
					})
					root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[struct{}]) error {
						batch.Command(cli.Command[struct{}]{Name: "serve"})
						return nil
					})
				},
			}
			app := clitest.Compile(t, testDefinition)
			root := clitest.RootCommand()
			first := root.ProviderAt(0)
			dependent := root.ProviderAt(1)
			peer := root.ProviderAt(2)
			serve := root.Command("serve")
			proof := clitest.Inspect(t.Context(), app, cli.InspectionRequest{Args: []string{"serve"}})
			proof.Require(t,
				clitest.InspectionRejected(),
				clitest.FailsWith(
					clitest.DiagnosticsExactly(clitest.DiagnosticAt(0), clitest.DiagnosticAt(1)),
					clitest.DiagnosticAt(0).Code(cli.DiagnosticInvalidCommandBatch),
					clitest.DiagnosticAt(1).Code(cli.DiagnosticInvalidCommandBatch),
				),
				root.NamespaceCompleteness(cli.CommandNamespaceIncomplete),
				first.Outcome(test.outcome),
				first.EntriesExactly(),
				dependent.Outcome(cli.CommandProviderOutcomeRejected),
				dependent.EntriesExactly(),
				peer.Outcome(cli.CommandProviderOutcomeAccepted),
				peer.EntriesExactly(serve.CanonicalEntry()),
				root.Command("lost").ObservedDoesNotExist(),
			)
		})
	}
}

func TestProviderAmbiguousTargetSettlesAgainstSurvivingCanonicalAuthority(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name       string
		static     bool
		wantSecond cli.CommandProviderOutcome
	}{
		{
			name:       "static authority survives decoy",
			static:     true,
			wantSecond: cli.CommandProviderOutcomeAccepted,
		},
		{
			name:       "genuine peer conflict rejects both",
			wantSecond: cli.CommandProviderOutcomeRejected,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			testDefinition := cli.Definition[struct{}]{
				Name: "tool",
				Declare: func(root *cli.CommandBuilder[struct{}]) {
					if test.static {
						root.Subcommands.Command(cli.Command[struct{}]{Name: "target"})
					}
					root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[struct{}]) error {
						batch.Command(cli.Command[struct{}]{Name: "target"})
						return nil
					})
					root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[struct{}]) error {
						if !test.static {
							batch.Command(cli.Command[struct{}]{Name: "target"})
						}
						batch.Alias(cli.CommandPath{"target"}, cli.CommandAlias{Name: "linked"})
						return nil
					})
					root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[struct{}]) error {
						batch.Command(cli.Command[struct{}]{Name: "survivor"})
						return nil
					})
				},
			}
			app := clitest.Compile(t, testDefinition)
			root := clitest.RootCommand()
			first := root.ProviderAt(0)
			second := root.ProviderAt(1)
			peer := root.ProviderAt(2)
			failure := clitest.FailsWith(clitest.DiagnosticsExactly(clitest.Diagnostic(cli.DiagnosticInvalidCommandBatch)))
			if !test.static {
				failure = clitest.FailsWith(
					clitest.DiagnosticsExactly(clitest.DiagnosticAt(0), clitest.DiagnosticAt(1)),
					clitest.DiagnosticAt(0).Code(cli.DiagnosticInvalidCommandBatch),
					clitest.DiagnosticAt(1).Code(cli.DiagnosticInvalidCommandBatch),
				)
			}
			proof := clitest.Inspect(t.Context(), app, cli.InspectionRequest{Args: []string{"survivor"}})
			proof.Require(t,
				clitest.InspectionRejected(),
				failure,
				root.NamespaceCompleteness(cli.CommandNamespaceIncomplete),
				first.Outcome(cli.CommandProviderOutcomeRejected),
				first.EntriesExactly(),
				second.Outcome(test.wantSecond),
				peer.Outcome(cli.CommandProviderOutcomeAccepted),
				peer.EntriesExactly(root.Command("survivor").CanonicalEntry()),
			)
			if test.static {
				linked := root.Alias("linked")
				proof.Require(t, failure, second.EntriesExactly(linked), linked.Targets(root.Command("target")))
			} else {
				proof.Require(t, failure, second.EntriesExactly(), root.Command("target").ObservedDoesNotExist())
			}
		})
	}
}

// An ambiguous prefix cannot rescue a path whose final component is absent
// from every matching canonical subtree.
func TestProviderImpossibleDescendantBehindAmbiguousPrefix(t *testing.T) {
	t.Parallel()
	testDefinition := cli.Definition[struct{}]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			for range 2 {
				root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[struct{}]) error {
					batch.Command(cli.Command[struct{}]{Name: "outer"})
					return nil
				})
			}
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[struct{}]) error {
				batch.Command(cli.Command[struct{}]{Name: "serve"})
				batch.Shortcut(cli.CommandPath{"outer", "absent"}, cli.CommandShortcut{Name: "broken", Args: []string{"--help"}})
				return nil
			})
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[struct{}]) error {
				batch.Command(cli.Command[struct{}]{Name: "serve"})
				return nil
			})
		},
	}
	app := clitest.Compile(t, testDefinition)
	root := clitest.RootCommand()
	first := root.ProviderAt(0)
	second := root.ProviderAt(1)
	invalid := root.ProviderAt(2)
	peer := root.ProviderAt(3)
	serve := root.Command("serve")
	proof := clitest.Inspect(t.Context(), app, cli.InspectionRequest{Args: []string{"serve"}})
	proof.Require(t,
		clitest.InspectionRejected(),
		clitest.FailsWith(
			clitest.DiagnosticsExactly(clitest.DiagnosticAt(0), clitest.DiagnosticAt(1), clitest.DiagnosticAt(2)),
			clitest.DiagnosticAt(0).Code(cli.DiagnosticInvalidCommandBatch),
			clitest.DiagnosticAt(1).Code(cli.DiagnosticInvalidCommandBatch),
			clitest.DiagnosticAt(2).Code(cli.DiagnosticInvalidCommandBatch),
		),
		root.NamespaceCompleteness(cli.CommandNamespaceIncomplete),
		first.Outcome(cli.CommandProviderOutcomeRejected),
		first.EntriesExactly(),
		second.Outcome(cli.CommandProviderOutcomeRejected),
		second.EntriesExactly(),
		invalid.Outcome(cli.CommandProviderOutcomeRejected),
		invalid.EntriesExactly(),
		peer.Outcome(cli.CommandProviderOutcomeAccepted),
		peer.EntriesExactly(serve.CanonicalEntry()),
		root.Command("outer").ObservedDoesNotExist(),
	)
}

func TestProviderTargetRejectionPreservesPartialCompletionAndBlocksRun(t *testing.T) {
	t.Parallel()
	var calls [2]atomic.Int32
	var handled atomic.Bool
	testDefinition := cli.Definition[struct{}]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[struct{}]) error {
				calls[0].Add(1)
				batch.Command(cli.Command[struct{}]{Name: "serve"})
				batch.Command(cli.Command[struct{}]{Name: "secret"})
				batch.Alias(cli.CommandPath{"absent"}, cli.CommandAlias{Name: "broken"})
				return nil
			})
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[struct{}]) error {
				calls[1].Add(1)
				batch.Command(cli.Command[struct{}]{
					Name: "serve",
					Run: func(context.Context, *struct{}) error {
						handled.Store(true)
						return nil
					},
				})
				return nil
			})
		},
	}
	app := clitest.Compile(t, testDefinition)
	request := cli.CompletionRequest{
		Args: []string{"se"},
		Cursor: cli.CompletionCursor{
			Argument: 0,
			Byte:     2,
		},
		Client: cli.CompletionClient{
			Capabilities: cli.CompletionClientCapabilities{CandidateKinds: true},
		},
	}
	item := clitest.CompletionItem("serve")
	proof := clitest.Complete(t.Context(), app, request)
	proof.Require(t,
		clitest.FailsWith(clitest.DiagnosticsExactly(clitest.Diagnostic(cli.DiagnosticInvalidCommandBatch))),
		clitest.CompletionPartial(),
		clitest.CompletionObservedItemsExactly(item),
	)
	result, _ := proof.Completion()
	if len(result.Items) != 1 {
		t.Fatalf("partial completion items = %#v, want one accepted peer", result.Items)
	}
	accepted := result.Items[0]
	if accepted.Kind != cli.CompletionCandidateCommand || accepted.Declaration.Kind != cli.DeclarationKindCommandEntry || accepted.Declaration.CommandEntry == 0 {
		t.Fatalf("accepted peer completion item = %#v", accepted)
	}
	if calls[0].Load() != 1 || calls[1].Load() != 1 || handled.Load() {
		t.Fatal("completion must evaluate each provider once without executing the handler")
	}
	err := app.Run(t.Context(), cli.RunRequest{Args: []string{"serve"}})
	report := cli.Diagnostics(err)
	if err == nil || len(report.Diagnostics) != 1 || report.Diagnostics[0].Code != cli.DiagnosticInvalidCommandBatch {
		t.Fatalf("Run() error = %v, diagnostics = %#v, want one invalid command batch", err, report.Diagnostics)
	}
	if calls[0].Load() != 2 || calls[1].Load() != 2 || handled.Load() {
		t.Fatal("Run must evaluate fresh providers once and reject admission before executing the handler")
	}
}

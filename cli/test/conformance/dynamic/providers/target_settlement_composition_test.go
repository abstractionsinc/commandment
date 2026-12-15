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

// One composed settlement must remove missing-target and static-decoy batches
// before peer collision analysis, preserve both target forms and both authored
// orders, and settle a valid peer alias against the surviving canonical
// command. Symmetric collisions still reject both participants.
func TestProviderComposedTargetSettlement(t *testing.T) {
	t.Parallel()
	type providerCase struct {
		name    string
		build   func(*cli.CommandBatch[struct{}])
		want    cli.CommandProviderOutcome
		entries func(root clitest.CommandLocator) []clitest.CommandEntryLocator
	}
	cases := []providerCase{
		{
			name: "same batch canonical handle relationships",
			build: func(batch *cli.CommandBatch[struct{}]) {
				local := batch.Command(cli.Command[struct{}]{Name: "local"})
				batch.Alias(local, cli.CommandAlias{Name: "local-alias"})
				batch.Shortcut(local, cli.CommandShortcut{Name: "local-shortcut", Args: []string{"--help"}})
			},
			want: cli.CommandProviderOutcomeAccepted,
			entries: func(root clitest.CommandLocator) []clitest.CommandEntryLocator {
				return []clitest.CommandEntryLocator{
					root.Command("local").CanonicalEntry(),
					root.Alias("local-alias"),
					root.Shortcut("local-shortcut"),
				}
			},
		},
		{
			name: "static target survives dynamic decoy",
			build: func(batch *cli.CommandBatch[struct{}]) {
				batch.Command(cli.Command[struct{}]{Name: "serve"})
				batch.Alias(cli.CommandPath{"target"}, cli.CommandAlias{Name: "static-alias"})
			},
			want: cli.CommandProviderOutcomeAccepted,
			entries: func(root clitest.CommandLocator) []clitest.CommandEntryLocator {
				return []clitest.CommandEntryLocator{
					root.Command("serve").CanonicalEntry(),
					root.Alias("static-alias"),
				}
			},
		},
		{
			name: "missing target removes same-name peer before collision",
			build: func(batch *cli.CommandBatch[struct{}]) {
				batch.Command(cli.Command[struct{}]{Name: "serve"})
				batch.Command(cli.Command[struct{}]{Name: "lost"})
				batch.Alias(cli.CommandPath{"absent"}, cli.CommandAlias{Name: "missing-alias"})
			},
			want: cli.CommandProviderOutcomeRejected,
			entries: func(clitest.CommandLocator) []clitest.CommandEntryLocator {
				return nil
			},
		},
		{
			name: "dynamic decoy loses to static canonical",
			build: func(batch *cli.CommandBatch[struct{}]) {
				batch.Command(cli.Command[struct{}]{Name: "TARGET"})
			},
			want: cli.CommandProviderOutcomeRejected,
			entries: func(clitest.CommandLocator) []clitest.CommandEntryLocator {
				return nil
			},
		},
		{
			name: "symmetric collision first",
			build: func(batch *cli.CommandBatch[struct{}]) {
				batch.Command(cli.Command[struct{}]{Name: "collide"})
			},
			want: cli.CommandProviderOutcomeRejected,
			entries: func(clitest.CommandLocator) []clitest.CommandEntryLocator {
				return nil
			},
		},
		{
			name: "symmetric collision second",
			build: func(batch *cli.CommandBatch[struct{}]) {
				batch.Command(cli.Command[struct{}]{Name: "COLLIDE"})
			},
			want: cli.CommandProviderOutcomeRejected,
			entries: func(clitest.CommandLocator) []clitest.CommandEntryLocator {
				return nil
			},
		},
		{
			name: "independent peer",
			build: func(batch *cli.CommandBatch[struct{}]) {
				batch.Command(cli.Command[struct{}]{Name: "peer"})
			},
			want: cli.CommandProviderOutcomeAccepted,
			entries: func(root clitest.CommandLocator) []clitest.CommandEntryLocator {
				return []clitest.CommandEntryLocator{root.Command("peer").CanonicalEntry()}
			},
		},
		{
			name: "missing target chain",
			build: func(batch *cli.CommandBatch[struct{}]) {
				batch.Alias(cli.CommandPath{"lost"}, cli.CommandAlias{Name: "chained-alias"})
			},
			want: cli.CommandProviderOutcomeRejected,
			entries: func(clitest.CommandLocator) []clitest.CommandEntryLocator {
				return nil
			},
		},
		{
			name: "owner path relationship before declaration",
			build: func(batch *cli.CommandBatch[struct{}]) {
				batch.Alias(cli.CommandPath{"late"}, cli.CommandAlias{Name: "late-alias"})
				batch.Command(cli.Command[struct{}]{Name: "late"})
			},
			want: cli.CommandProviderOutcomeAccepted,
			entries: func(root clitest.CommandLocator) []clitest.CommandEntryLocator {
				return []clitest.CommandEntryLocator{
					root.Command("late").CanonicalEntry(),
					root.Alias("late-alias"),
				}
			},
		},
	}
	for _, reverse := range []bool{false, true} {
		t.Run(fmt.Sprintf("reverse=%t", reverse), func(t *testing.T) {
			t.Parallel()
			var calls [9]atomic.Int32
			definition := cli.Definition[struct{}]{
				Name: "tool",
				Declare: func(root *cli.CommandBuilder[struct{}]) {
					root.Dialect.CommandNormalization(cli.NameNormalizationASCIICaseFold)
					root.Subcommands.Command(cli.Command[struct{}]{Name: "target"})
					indexes := make([]int, len(cases))
					for index := range indexes {
						indexes[index] = index
					}
					if reverse {
						for left, right := 0, len(indexes)-1; left < right; left, right = left+1, right-1 {
							indexes[left], indexes[right] = indexes[right], indexes[left]
						}
					}
					for _, index := range indexes {
						providerIndex := index
						root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[struct{}]) error {
							calls[providerIndex].Add(1)
							cases[providerIndex].build(batch)
							return nil
						})
					}
				},
			}
			app := clitest.Compile(t, definition)
			root := clitest.RootCommand()
			locatorFor := func(name string) clitest.CommandProviderLocator {
				for index := range cases {
					if cases[index].name != name {
						continue
					}
					position := index
					if reverse {
						position = len(cases) - 1 - index
					}
					return root.ProviderAt(position)
				}
				panic("unknown provider case " + name)
			}
			expect := func(proof clitest.InspectionResult, run int) {
				t.Helper()
				expectations := make([]clitest.InspectionExpectation, 0, 10+2*len(cases))
				expectations = append(expectations,
					clitest.InspectionRejected(),
					clitest.FailsWith(
						clitest.DiagnosticsExactly(
							clitest.DiagnosticAt(0),
							clitest.DiagnosticAt(1),
							clitest.DiagnosticAt(2),
							clitest.DiagnosticAt(3),
							clitest.DiagnosticAt(4),
						),
					),
					root.NamespaceCompleteness(cli.CommandNamespaceIncomplete),
					root.Command("peer").Exists(),
					root.Command("local").Exists(),
					root.Alias("local-alias").Targets(root.Command("local")),
					root.Alias("static-alias").Targets(root.Command("target")),
					root.Alias("late-alias").Targets(root.Command("late")),
					root.Command("lost").ObservedDoesNotExist(),
					root.Command("collide").ObservedDoesNotExist(),
				)
				for _, test := range cases {
					provider := locatorFor(test.name)
					expectations = append(expectations,
						provider.Outcome(test.want),
						provider.EntriesExactly(test.entries(root)...),
					)
				}
				proof.Require(t, expectations...)
				for index := range calls {
					if got := calls[index].Load(); int(got) != run {
						t.Fatalf("provider %s calls = %d, want %d", cases[index].name, got, run)
					}
				}
			}
			for run := 1; run <= 3; run++ {
				expect(clitest.Inspect(t.Context(), app, cli.InspectionRequest{Args: []string{"peer"}}), run)
			}
			const concurrent = 6
			var wait sync.WaitGroup
			failures := make(chan string, concurrent)
			for range concurrent {
				wait.Go(func() {
					result, _ := clitest.Inspect(t.Context(), app, cli.InspectionRequest{Args: []string{"peer"}}).Inspection()
					outcomes := make(map[cli.CommandProviderOutcome]int)
					for _, provider := range result.CommandProviders {
						outcomes[provider.Outcome]++
					}
					if outcomes[cli.CommandProviderOutcomeAccepted] != 4 || outcomes[cli.CommandProviderOutcomeRejected] != 5 {
						failures <- fmt.Sprintf("outcomes = %v", outcomes)
					}
				})
			}
			wait.Wait()
			close(failures)
			for failure := range failures {
				t.Fatal(failure)
			}
			for index := range calls {
				if got := calls[index].Load(); got != int32(3+concurrent) {
					t.Fatalf("provider %s total calls = %d, want %d", cases[index].name, got, 3+concurrent)
				}
			}
		})
	}
}

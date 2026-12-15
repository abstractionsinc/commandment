package conformance

import (
	"context"
	"fmt"
	"slices"
	"sync/atomic"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
)

func TestProviderRelationshipOrder(t *testing.T) {
	t.Parallel()
	for _, reverseAlias := range []bool{false, true} {
		for _, reverseProvider := range []bool{false, true} {
			for _, firstA := range []bool{false, true} {
				t.Run(fmt.Sprintf("alias=%t/provider=%t/stageA=%t", reverseAlias, reverseProvider, firstA), func(t *testing.T) {
					t.Parallel()
					var aCalls, bCalls, handlers atomic.Int32
					// Establish contribution staging order; no claim about evaluator receive order.
					gate := make(chan struct{})
					stage := func(a bool, fn func()) {
						if a != firstA {
							<-gate
						}
						fn()
						if a == firstA {
							close(gate)
						}
					}
					a := func(_ context.Context, batch *cli.CommandBatch[struct{}]) error { //nolint:unparam // CommandsFrom requires an error result; this provider intentionally succeeds.
						aCalls.Add(1)
						stage(true, func() {
							batch.Command(cli.Command[struct{}]{Name: "x"})
							for _, target := range []string{"x", "y"} {
								if reverseAlias {
									if target == "x" {
										target = "y"
									} else {
										target = "x"
									}
								}
								batch.Alias(cli.CommandPath{target}, cli.CommandAlias{Name: "link-" + target})
							}
						})
						return nil
					}
					b := func(_ context.Context, batch *cli.CommandBatch[struct{}]) error { //nolint:unparam // CommandsFrom requires an error result; this provider intentionally succeeds.
						bCalls.Add(1)
						stage(false, func() {
							batch.Command(cli.Command[struct{}]{Name: "x", Run: func(context.Context, *struct{}) error { handlers.Add(1); return nil }})
						})
						return nil
					}
					definition := cli.Definition[struct{}]{Name: "tool", Help: cli.HelpConfig{Disabled: true}, Release: cli.Release.Ordered("2", "1", "2", "3"), Declare: func(root *cli.CommandBuilder[struct{}]) {
						root.Subcommands.Command(cli.Command[struct{}]{Name: "y", Release: cli.ReleaseLifecycle{RemovedIn: "2"}})
						root.Subcommands.Command(cli.Command[struct{}]{Name: "y", Release: cli.ReleaseLifecycle{IntroducedIn: "2"}})
						if reverseProvider {
							root.Subcommands.CommandsFrom(b)
							root.Subcommands.CommandsFrom(a)
						} else {
							root.Subcommands.CommandsFrom(a)
							root.Subcommands.CommandsFrom(b)
						}
					}}
					app, err := cli.Compile(definition)
					if err != nil {
						t.Fatal(err)
					}
					in, err := app.Inspect(t.Context(), cli.InspectionRequest{Args: []string{"x"}})
					if err == nil {
						t.Error("incomplete namespace was reported complete")
					}
					providers := make([]cli.CommandProviderInspection, 0, len(in.CommandProviders))
					for _, p := range in.CommandProviders {
						providers = append(providers, p)
					}
					slices.SortFunc(providers, func(a, b cli.CommandProviderInspection) int { return a.DeclarationIndex - b.DeclarationIndex })
					if len(providers) != 2 {
						t.Fatalf("providers=%v", providers)
					}
					pa, pb := providers[0], providers[1]
					if reverseProvider {
						pa, pb = pb, pa
					}
					if pa.Outcome != cli.CommandProviderOutcomeRejected || len(pa.CommandEntries) != 0 || pb.Outcome != cli.CommandProviderOutcomeAccepted || len(pb.CommandEntries) != 1 {
						t.Fatalf("wrong outcomes A=%+v B=%+v", pa, pb)
					}
					id := pb.CommandEntries[0]
					e, ok := in.CommandEntries[id]
					if !ok || e.ID != id || e.Provider != pb.ID || e.Kind != cli.CommandEntryCanonical || e.Name != "x" || len(e.TargetPath) != 2 {
						t.Fatalf("wrong survivor entry %v", e)
					}
					if _, ok := in.Commands[e.TargetPath[len(e.TargetPath)-1]]; !ok {
						t.Fatalf("missing canonical target %v", e.TargetPath)
					}
					for _, entry := range in.CommandEntries {
						if entry.Provider == pa.ID {
							t.Fatalf("rejected A published %v", entry)
						}
					}
					if aCalls.Load() != 1 || bCalls.Load() != 1 || handlers.Load() != 0 {
						t.Fatalf("calls A=%d B=%d handler=%d", aCalls.Load(), bCalls.Load(), handlers.Load())
					}
					gate = make(chan struct{})
					err = app.Run(t.Context(), cli.RunRequest{Args: []string{"x"}})
					if err == nil || handlers.Load() != 0 || aCalls.Load() != 2 || bCalls.Load() != 2 {
						t.Fatalf("Run incomplete err=%v handler=%d calls=%d,%d", err, handlers.Load(), aCalls.Load(), bCalls.Load())
					}
				})
			}
		}
	}
}

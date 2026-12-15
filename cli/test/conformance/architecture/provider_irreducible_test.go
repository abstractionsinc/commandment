package conformance

import (
	"context"
	"slices"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
)

func TestIrreducibleStaticAmbiguityWithRemovableAlternative(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name            string
		extra, includeA bool
	}{{"static-only", false, true}, {"static-plus-provider", true, true}, {"B-isolated", true, false}} {
		name, extra := tc.name, tc.extra
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			definition := cli.Definition[struct{}]{Name: "audit", Release: cli.Release.Ordered("2", "1", "2", "3"), Help: cli.HelpConfig{Disabled: true}, Declare: func(b *cli.CommandBuilder[struct{}]) {
				b.Subcommands.Command(cli.Command[struct{}]{Name: "y", Release: cli.ReleaseLifecycle{RemovedIn: "2"}})
				b.Subcommands.Command(cli.Command[struct{}]{Name: "y", Release: cli.ReleaseLifecycle{IntroducedIn: "3"}})
				if tc.includeA {
					b.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[struct{}]) error {
						batch.Command(cli.Command[struct{}]{Name: "x"})
						batch.Alias(cli.CommandPath{"y"}, cli.CommandAlias{Name: "link-y"})
						return nil
					})
				}
				b.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[struct{}]) error {
					batch.Command(cli.Command[struct{}]{Name: "x", Run: func(context.Context, *struct{}) error { return nil }})
					if extra {
						batch.Command(cli.Command[struct{}]{Name: "y", Release: cli.ReleaseLifecycle{IntroducedIn: "2", RemovedIn: "3"}})
					}
					return nil
				})
			}}
			app, err := cli.Compile(definition)
			if err != nil {
				t.Fatal("invalid fixture:", err)
			}
			in, err := app.Inspect(t.Context(), cli.InspectionRequest{Args: []string{"x"}})
			if tc.includeA && err == nil {
				t.Error("want incomplete")
			}
			if !tc.includeA && err != nil {
				t.Fatal(err)
			}
			ps := make([]cli.CommandProviderInspection, 0, len(in.CommandProviders))
			for _, p := range in.CommandProviders {
				ps = append(ps, p)
			}
			slices.SortFunc(ps, func(a, b cli.CommandProviderInspection) int { return a.DeclarationIndex - b.DeclarationIndex })
			if !tc.includeA {
				if len(ps) != 1 || ps[0].Outcome != cli.CommandProviderOutcomeAccepted || len(ps[0].CommandEntries) != 2 {
					t.Fatalf("isolated B invalid: %+v", ps)
				}
				t.Logf("isolated B accepted entries=%v", ps[0].CommandEntries)
				return
			}
			if len(ps) != 2 {
				t.Fatalf("providers: %v", ps)
			}
			for _, p := range ps {
				t.Logf("provider %v outcome=%v entries=%v", p.ID, p.Outcome, p.CommandEntries)
			}
			if ps[0].Outcome != cli.CommandProviderOutcomeRejected || len(ps[0].CommandEntries) != 0 {
				t.Errorf("A must reject: %+v", ps[0])
			}
			if ps[1].Outcome != cli.CommandProviderOutcomeAccepted {
				t.Errorf("B must survive: %+v", ps[1])
			} else {
				want := 1
				if extra {
					want = 2
				}
				if len(ps[1].CommandEntries) != want {
					t.Errorf("B entries=%v want %d", ps[1].CommandEntries, want)
				}
			}
		})
	}
}

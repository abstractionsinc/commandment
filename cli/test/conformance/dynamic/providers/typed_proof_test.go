package conformance

import (
	"context"
	"sync/atomic"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
)

// Provider batches consume the same typed proof invariant as static
// declarations. An invalid overlapping batch is rejected atomically while an
// independent provider batch still commits.
func TestProviderTypedProofParity(t *testing.T) {
	t.Parallel()

	for _, mode := range []string{"named-overlap", "named-disjoint", "absence-overlap", "absence-disjoint"} {
		t.Run(mode, func(t *testing.T) {
			t.Parallel()
			type number int8
			type child struct {
				Number number
				Text   string
			}
			bad := mode == "named-overlap" || mode == "absence-overlap"
			var calls atomic.Int32
			definition := cli.Definition[struct{}]{Name: "tool", Declare: func(root *cli.CommandBuilder[struct{}]) {
				root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[struct{}]) error {
					calls.Add(1)
					batch.Command(cli.Command[child]{Name: "provided", Declare: func(r *cli.CommandBuilder[child]) {
						if mode == "named-overlap" || mode == "named-disjoint" {
							domain := cli.Value.Domain(cli.Value.Assign[number](), func(b *cli.ValueDomainBuilder[number]) {
								b.Value("one", 1)
								b.Value("two", 2)
							})
							value := r.Values.Value(&r.Config.Number, domain)
							r.Subcommands.Command(cli.Command[struct{}]{Name: "one"}).DefaultWhen(r.When.Equal(value, number(1)))
							second := number(1)
							if !bad {
								second = 2
							}
							r.Subcommands.Command(cli.Command[struct{}]{Name: "two"}).DefaultWhen(r.When.Equal(value, second))
							return
						}
						domain := cli.Value.Domain(cli.Value.Assign[string](), func(b *cli.ValueDomainBuilder[string]) {
							b.Value("one", "one")
						})
						value := r.Values.Value(&r.Config.Text, domain)
						r.Subcommands.Command(cli.Command[struct{}]{Name: "one"}).DefaultWhen(r.When.Not(r.When.Resolved(value)))
						condition := r.When.Not(r.When.Equal(value, "one"))
						if !bad {
							condition = r.When.Equal(value, "one")
						}
						r.Subcommands.Command(cli.Command[struct{}]{Name: "two"}).DefaultWhen(condition)
					}})
					return nil
				})
				root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[struct{}]) error {
					calls.Add(1)
					batch.Command(cli.Command[struct{}]{Name: "independent"})
					return nil
				})
			}}
			app, err := cli.Compile(definition)
			if err != nil {
				t.Fatal(err)
			}
			result, err := app.Inspect(t.Context(), cli.InspectionRequest{Args: []string{"independent"}})
			if calls.Load() != 2 {
				t.Errorf("provider calls=%d want 2", calls.Load())
			}
			if (err != nil) != bad {
				t.Errorf("Inspect err=%v want failure=%v", err, bad)
			}
			accepted, invalid := 0, 0
			for _, provider := range result.CommandProviders {
				switch provider.Outcome {
				case cli.CommandProviderOutcomeAccepted:
					accepted++
				case cli.CommandProviderOutcomeInvalid:
					invalid++
					if len(provider.CommandEntries) != 0 {
						t.Error("invalid batch exposes committed entries")
					}
				}
			}
			wantAccepted, wantInvalid := 2, 0
			if bad {
				wantAccepted, wantInvalid = 1, 1
			}
			if accepted != wantAccepted || invalid != wantInvalid {
				t.Errorf("accepted=%d invalid=%d want %d/%d", accepted, invalid, wantAccepted, wantInvalid)
			}
		})
	}
}

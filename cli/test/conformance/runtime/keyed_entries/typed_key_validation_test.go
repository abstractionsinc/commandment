package conformance

import (
	"context"
	"math"
	"strconv"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestTypedKeyedCanonicalCollisionCommitment(t *testing.T) {
	t.Parallel()
	type config struct{ M map[float64]int }
	for _, source := range []string{"computed", "load", "set"} {
		for _, scenario := range []string{"valid", "collision", "malformed", "malformed-and-collision"} {
			t.Run(source+"/"+scenario, func(t *testing.T) {
				t.Parallel()
				calls := 0
				var m cli.Destination[config, map[float64]int]
				value := func() map[float64]int {
					calls++
					switch scenario {
					case "collision":
						return map[float64]int{1: 1, 2: 2}
					case "malformed":
						return map[float64]int{math.NaN(): 1}
					case "malformed-and-collision":
						return map[float64]int{1: 1, 2: 2, math.NaN(): 3}
					default:
						return map[float64]int{1: 1, 3: 3}
					}
				}
				codec := cli.ValueCodec[float64]{
					Name:  "number",
					Parse: func(s string) (float64, error) { return strconv.ParseFloat(s, 64) },
					Format: func(v float64) string {
						if v == 1 || v == 2 {
							return "same"
						}
						return strconv.FormatFloat(v, 'g', -1, 64)
					},
					Snapshot: cli.Value.Assign[float64](),
				}
				definition := cli.Definition[config]{
					Name: "tool", Help: cli.HelpConfig{Disabled: true},
					Declare: func(b *cli.CommandBuilder[config]) {
						m = b.Values.Keyed(&b.Config.M, cli.Value.Keyed(codec, cli.Value.Int()))
						b.Flags.Keyed(m).Long("map")
						if source == "computed" {
							b.Values.ComputedDefault(m, cli.Value.ComputedBy(func(context.Context, *config, cli.Dependencies) (map[float64]int, error) { return value(), nil }))
						}
					},
				}
				app := clitest.Compile(t, definition)
				req := cli.InspectionRequest{}
				if source != "computed" {
					req.Defaults = []cli.DefaultProvider{cli.DefaultsFor[config](func(_ context.Context, s *cli.DefaultSupply[config]) error {
						if source == "set" {
							s.Set(m, value())
						} else {
							s.Load(m, func(context.Context) (map[float64]int, error) { return value(), nil })
						}
						return nil
					})}
				}
				result, err := app.Inspect(t.Context(), req)
				if calls != 1 {
					t.Fatalf("calls=%d", calls)
				}
				if source == "set" && scenario != "valid" {
					if err == nil {
						t.Fatal("invalid immediate supply accepted")
					}
					clitest.Diagnostics(err).Require(t, clitest.Diagnostic(cli.DiagnosticDefaultSupplyFailure).Present())
					return
				}
				schema := app.Schema()
				v := result.Values[schema.Commands[schema.Root].Values[0]]
				if len(v.Producers) != 1 {
					t.Fatalf("producer history: %+v", v)
				}
				if scenario == "valid" {
					if err != nil || len(v.Entries) != 2 || len(v.Contributors) != 1 {
						t.Fatalf("valid map: err=%v value=%+v", err, v)
					}
					return
				}
				if err == nil || len(v.Contributors) != 0 || len(v.Entries) != 0 {
					t.Fatalf("invalid map published: err=%v value=%+v", err, v)
				}
				if scenario == "collision" {
					if len(v.Candidates) != 1 || v.Producers[0].Outcome != cli.ValueProducerOutcomeContributed {
						t.Fatalf("collision did not retain committed candidate: %+v", v)
					}
					candidate := result.ValueCandidates[v.Candidates[0]]
					if candidate.Disposition != cli.ValueCandidateDispositionRejected {
						t.Fatalf("collision disposition=%v", candidate.Disposition)
					}
					clitest.Diagnostics(err).Require(t, clitest.Diagnostic(cli.DiagnosticInvalidValue).Present())
				} else if len(v.Candidates) != 0 || v.Producers[0].Outcome != cli.ValueProducerOutcomeFailed {
					t.Fatalf("malformed output committed: %+v", v)
				}
			})
		}
	}
}

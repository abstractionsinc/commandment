package conformance

import (
	"context"
	"errors"
	"math"
	"strconv"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestProducerCommitmentFamilies(t *testing.T) {
	t.Parallel()
	type cfg struct {
		S string
		Q []string
		M map[string]int
		D string
		F string
	}
	cause := errors.New("producer stopped")
	for _, name := range []string{"scalar", "sequence", "keyed", "derived", "fact", "lazy-supply", "optional-omission", "skipped", "raw-rejection"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			calls := 0
			var defaults []cli.DefaultProvider
			definition := cli.Definition[cfg]{Name: "tool", Help: cli.HelpConfig{Disabled: true}, Declare: func(b *cli.CommandBuilder[cfg]) {
				switch name {
				case "scalar", "skipped":
					v := b.Values.String(&b.Config.S)
					b.Values.Default(v, "static")
					b.Flags.ValueFor(v).Long("value")
					b.Values.ComputedDefault(v, cli.Value.ComputedBy(func(context.Context, *cfg, cli.Dependencies) (string, error) { calls++; return "uncommitted", cause }))
				case "sequence":
					v := b.Values.Sequence(&b.Config.Q, cli.Value.String())
					b.Values.Default(v, []string{"static"})
					b.Values.ComputedDefault(v, cli.Value.ComputedBy(func(context.Context, *cfg, cli.Dependencies) ([]string, error) {
						calls++
						return []string{"uncommitted"}, cause
					}))
				case "keyed":
					v := b.Values.Keyed(&b.Config.M, cli.Value.Keyed(cli.Value.String(), cli.Value.Int()))
					b.Values.Default(v, map[string]int{"static": 1})
					b.Values.ComputedDefault(v, cli.Value.ComputedBy(func(context.Context, *cfg, cli.Dependencies) (map[string]int, error) {
						calls++
						return map[string]int{"uncommitted": 1}, cause
					}))
				case "derived":
					b.Values.Derive(&b.Config.D, cli.Value.ComputedBy(func(context.Context, *cfg, cli.Dependencies) (string, error) { calls++; return "uncommitted", cause }))
				case "fact":
					b.Facts.Resolve(&b.Config.F, func(context.Context, *cfg, cli.Dependencies) (string, error) { calls++; return "uncommitted", cause })
				case "lazy-supply":
					v := b.Values.String(&b.Config.S)
					b.Values.Default(v, "static")
					defaults = []cli.DefaultProvider{cli.DefaultsFor[cfg](func(_ context.Context, s *cli.DefaultSupply[cfg]) error {
						s.Load(v, func(context.Context) (string, error) { calls++; return "uncommitted", cause })
						return nil
					})}
				case "optional-omission":
					v := b.Values.String(&b.Config.S)
					b.Values.Default(v, "static")
					b.Values.OptionalComputedDefault(v, cli.Value.OptionallyComputedBy(func(context.Context, *cfg, cli.Dependencies) (cli.ValueContribution[string], error) {
						calls++
						return cli.OmitValue[string](), nil
					}))
				case "raw-rejection":
					v := b.Values.Keyed(&b.Config.M, cli.Value.Keyed(cli.Value.String(), cli.Value.Int()))
					b.Flags.Keyed(v).Long("value")
				}
			}}
			app := clitest.Compile(t, definition)
			req := cli.InspectionRequest{Defaults: defaults}
			if name == "skipped" {
				req.Args = []string{"--value", "explicit"}
			}
			if name == "raw-rejection" {
				req.Args = []string{"--value", "a=bad"}
			}
			in, err := app.Inspect(t.Context(), req)
			wantCalls := 1
			if name == "skipped" || name == "raw-rejection" {
				wantCalls = 0
			}
			if calls != wantCalls {
				t.Fatalf("calls=%d want %d", calls, wantCalls)
			}
			switch name {
			case "optional-omission", "skipped":
				if err != nil {
					t.Fatal(err)
				}
			case "raw-rejection":
				if err == nil {
					t.Fatal("missing rejection")
				}
			default:
				if !errors.Is(err, cause) {
					t.Fatalf("cause lost: %v", err)
				}
			}
			schema := app.Schema()
			command := schema.Commands[schema.Root]
			ids := command.Values
			if name == "fact" {
				ids = command.Facts
			}
			if len(ids) != 1 {
				t.Fatalf("unexpected destinations: %v", ids)
			}
			v := in.Values[ids[0]]
			failed, omitted, skipped := 0, 0, 0
			for i, p := range v.Producers {
				switch p.Outcome {
				case cli.ValueProducerOutcomeFailed:
					failed++
				case cli.ValueProducerOutcomeOmitted:
					omitted++
				case cli.ValueProducerOutcomeSkipped:
					skipped++
				default:
					continue
				}
				for _, candidateID := range v.Candidates {
					c := in.ValueCandidates[candidateID]
					if c.ProducerIndex == i {
						t.Errorf("producer %d outcome=%v published candidate disposition=%v", i, p.Outcome, c.Disposition)
					}
				}
			}
			for _, candidateID := range v.Candidates {
				c := in.ValueCandidates[candidateID]
				for _, ref := range append(append([]cli.ValueCandidateID(nil), c.SuppressedBy...), c.ConflictsWith...) {
					if _, ok := in.ValueCandidates[ref]; !ok {
						t.Errorf("dangling candidate reference %v", ref)
					}
				}
			}
			switch name {
			case "optional-omission":
				if omitted != 1 || len(v.Contributors) != 1 {
					t.Errorf("omission=%d contributors=%v", omitted, v.Contributors)
				}
			case "skipped":
				if skipped != 1 || len(v.Contributors) != 1 {
					t.Errorf("skipped=%d contributors=%v", skipped, v.Contributors)
				}
			case "raw-rejection":
				if len(v.Candidates) != 1 || in.ValueCandidates[v.Candidates[0]].Disposition != cli.ValueCandidateDispositionRejected {
					t.Errorf("lost raw rejection: %+v", v)
				}
			default:
				if failed != 1 || len(v.Contributors) != 0 {
					t.Errorf("failed=%d contributors=%v", failed, v.Contributors)
				}
			}
		})
	}
}

func TestMalformedTypedKeyCannotCommit(t *testing.T) {
	t.Parallel()
	type cfg struct{ M map[float64]int }
	for _, source := range []string{"computed", "load"} {
		t.Run(source, func(t *testing.T) {
			t.Parallel()
			var defaults []cli.DefaultProvider
			calls := 0
			definition := cli.Definition[cfg]{Name: "tool", Help: cli.HelpConfig{Disabled: true}, Declare: func(b *cli.CommandBuilder[cfg]) {
				codec := cli.ValueCodec[float64]{Name: "number", Parse: func(s string) (float64, error) { return strconv.ParseFloat(s, 64) }, Format: func(v float64) string { return strconv.FormatFloat(v, 'g', -1, 64) }, Snapshot: cli.Value.Assign[float64]()}
				m := b.Values.Keyed(&b.Config.M, cli.Value.Keyed(codec, cli.Value.Int()))
				value := func() map[float64]int { calls++; return map[float64]int{math.NaN(): 1} }
				if source == "computed" {
					b.Values.ComputedDefault(m, cli.Value.ComputedBy(func(context.Context, *cfg, cli.Dependencies) (map[float64]int, error) { return value(), nil }))
				} else {
					defaults = []cli.DefaultProvider{cli.DefaultsFor[cfg](func(_ context.Context, s *cli.DefaultSupply[cfg]) error {
						s.Load(m, func(context.Context) (map[float64]int, error) { return value(), nil })
						return nil
					})}
				}
			}}
			app := clitest.Compile(t, definition)
			in, err := app.Inspect(t.Context(), cli.InspectionRequest{Defaults: defaults})
			if err == nil || calls != 1 {
				t.Fatalf("err=%v calls=%d", err, calls)
			}
			schema := app.Schema()
			v := in.Values[schema.Commands[schema.Root].Values[0]]
			if len(v.Candidates) != 0 || len(v.Contributors) != 0 || len(v.Producers) != 1 || v.Producers[0].Outcome != cli.ValueProducerOutcomeFailed {
				t.Fatalf("invalid typed output committed: %+v", v)
			}
		})
	}
}

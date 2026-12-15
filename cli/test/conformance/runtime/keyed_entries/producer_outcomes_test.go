package conformance

import (
	"context"
	"math"
	"strconv"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestProducerDisposition(t *testing.T) {
	t.Parallel()
	type config struct {
		M map[float64]int
		N map[string]int
	}
	definition := cli.Definition[config]{Name: "proof", Help: cli.HelpConfig{Disabled: true}, Run: func(context.Context, *config) error { return nil }, Declare: func(b *cli.CommandBuilder[config]) {
		codec := cli.ValueCodec[float64]{Name: "key", Parse: func(string) (float64, error) { return math.NaN(), nil }, Format: func(v float64) string { return strconv.FormatFloat(v, 'g', -1, 64) }, Snapshot: cli.Value.Assign[float64]()}
		m := b.Values.Keyed(&b.Config.M, cli.Value.Keyed(codec, cli.Value.Int()))
		b.Flags.Keyed(m).Long("map")
		n := b.Values.Keyed(&b.Config.N, cli.Value.Keyed(cli.Value.String(), cli.Value.Int()))
		b.Values.EnvironmentPrefix(n, "TEST_")
		b.Flags.Keyed(n).Long("num")
	}}
	app := clitest.Compile(t, definition)
	for _, tc := range []struct {
		name  string
		req   cli.InspectionRequest
		want  cli.ValueProducerOutcome
		count int
		valid bool
	}{
		{"nonreflexive", cli.InspectionRequest{Args: []string{"--map", "nan=1"}}, cli.ValueProducerOutcomeContributed, 1, false},
		{"prefix invalid", cli.InspectionRequest{Env: cli.Env{{Name: "TEST_a", Value: "bad"}}}, cli.ValueProducerOutcomeFailed, 1, false},
		{"flag invalid", cli.InspectionRequest{Args: []string{"--num", "a=bad"}}, cli.ValueProducerOutcomeContributed, 1, false},
		{"prefix valid", cli.InspectionRequest{Env: cli.Env{{Name: "TEST_a", Value: "7"}}}, cli.ValueProducerOutcomeContributed, 1, true},
		{"prefix atomic", cli.InspectionRequest{Env: cli.Env{{Name: "TEST_a", Value: "7"}, {Name: "TEST_b", Value: "bad"}}}, cli.ValueProducerOutcomeFailed, 2, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			in, err := app.Inspect(t.Context(), tc.req)
			count := 0
			for _, v := range in.Values {
				for _, p := range v.Producers {
					count++
					if p.Outcome != tc.want {
						t.Error("wrong producer outcome")
					}
				}
			}
			if count != tc.count {
				t.Errorf("producer count=%d", count)
			}
			if tc.valid {
				if err != nil {
					t.Error(err)
				}
				return
			}
			rejected := 0
			for _, candidate := range in.ValueCandidates {
				if candidate.Disposition == cli.ValueCandidateDispositionRejected {
					rejected++
				}
				if candidate.Disposition == cli.ValueCandidateDispositionEffective {
					t.Errorf("effective candidate in failed batch: %+v", candidate)
				}
			}
			if rejected == 0 {
				t.Error("missing rejected candidate")
			}
			for _, v := range in.Values {
				if len(v.Entries) != 0 || len(v.Contributors) != 0 {
					t.Errorf("partial publication: %+v", v)
				}
			}
			if err == nil || len(in.Diagnostics) != 1 || in.Diagnostics[0].Code != cli.DiagnosticInvalidValue {
				t.Errorf("diagnostics=%+v", in.Diagnostics)
			}
		})
	}
}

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

func TestWholeKeyReview(t *testing.T) {
	t.Parallel()
	type config struct{ M map[float64]int }
	cause := errors.New("component unavailable")
	definition := cli.Definition[config]{Name: "proof", Help: cli.HelpConfig{Disabled: true}, Run: func(context.Context, *config) error { return nil }, Declare: func(b *cli.CommandBuilder[config]) {
		codec := cli.ValueCodec[float64]{Name: "key", Parse: func(s string) (float64, error) {
			if s == "nan" {
				return math.NaN(), nil
			}
			if s == "error" {
				return 0, cause
			}
			return strconv.ParseFloat(s, 64)
		}, Format: func(v float64) string { return strconv.FormatFloat(v, 'g', -1, 64) }, Snapshot: cli.Value.Assign[float64]()}
		m := b.Values.Keyed(&b.Config.M, cli.Value.Keyed(codec, cli.Value.Int()))
		b.Values.Environment(m, "MAP").WholeKeyed(",")
	}}
	app := clitest.Compile(t, definition)
	for _, tc := range []struct {
		name, text  string
		code        cli.DiagnosticCode
		wantError   bool
		operational bool
	}{
		{"valid", "1=2", "", false, false},
		{"nonreflexive", "nan=1", cli.DiagnosticInvalidValue, true, false},
		{"operational", "error=1", cli.DiagnosticInputParserFailure, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			in, err := app.Inspect(t.Context(), cli.InspectionRequest{Env: cli.Env{{Name: "MAP", Value: tc.text}}})
			t.Logf("err=%v diagnostics=%+v", err, in.Diagnostics)
			if (err != nil) != tc.wantError {
				t.Error("incorrect error presence")
			}
			if tc.wantError && (len(in.Diagnostics) != 1 || in.Diagnostics[0].Code != tc.code) {
				t.Errorf("wanted diagnostic %v", tc.code)
			}
			for _, v := range in.Values {
				for _, p := range v.Producers {
					t.Logf("producer outcome=%v", p.Outcome)
					if tc.operational && p.Outcome != cli.ValueProducerOutcomeFailed {
						t.Error("operational failure not retained")
					}
				}
			}
		})
	}
}

package conformance

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
)

type rejectionProofWrapperError struct {
	child error
	calls *int
}

func (*rejectionProofWrapperError) Error() string { return "parser wrapper" }
func (w *rejectionProofWrapperError) Unwrap() error {
	(*w.calls)++
	return w.child
}

type rejectionProofAggregateError []error

func (rejectionProofAggregateError) Error() string     { return "parser aggregate" }
func (a rejectionProofAggregateError) Unwrap() []error { return a }

type rejectionProofConfig struct {
	Scalar   string
	Sequence []string
	Keyed    map[string]string
}

func rejectionProofApplication(t *testing.T, route string, parse func() error) cli.Application {
	t.Helper()
	codec := cli.ValueCodec[string]{
		Name: "rejection-proof", Parse: func(string) (string, error) { return "", parse() },
		Format: func(value string) string { return value }, Snapshot: cli.Value.Assign[string](),
	}
	definition := cli.Definition[rejectionProofConfig]{Name: "proof", Run: func(context.Context, *rejectionProofConfig) error { return nil }, Declare: func(b *cli.CommandBuilder[rejectionProofConfig]) {
		switch route {
		case "tokens":
			value := b.Values.String(&b.Config.Scalar)
			b.Arguments.Form(func(f *cli.ArgumentFormBuilder[rejectionProofConfig]) {
				f.Tokens(value, "value", cli.TokenLanguage[string]{Name: "proof", Count: cli.Count.Exactly(1), Parse: func(context.Context, []string) (string, error) { return "", parse() }, Format: func(value string) []string { return []string{value} }})
			})
		case "scalar":
			value := b.Values.Value(&b.Config.Scalar, codec)
			b.Flags.ValueFor(value).Long("value")
		case "sequence":
			value := b.Values.Sequence(&b.Config.Sequence, codec)
			b.Flags.Sequence(value).Long("value")
		case "environment":
			value := b.Values.Value(&b.Config.Scalar, codec)
			b.Values.Environment(value, "VALUE")
		case "keyed parser":
			value := b.Values.Keyed(&b.Config.Keyed, cli.Value.Keyed(cli.Value.String(), cli.Value.String()))
			b.Flags.KeyedEntries(value, func(string) ([]cli.KeyedEntryText, error) { return nil, parse() }).Long("value")
		case "keyed component":
			value := b.Values.Keyed(&b.Config.Keyed, cli.Value.Keyed(cli.Value.String(), codec))
			b.Flags.Keyed(value).Long("value")
		}
	}}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatal(err)
	}
	return app
}

func rejectionProofRequest(route string) cli.InspectionRequest {
	switch route {
	case "tokens":
		return cli.InspectionRequest{Args: []string{"x"}}
	case "environment":
		return cli.InspectionRequest{Env: cli.Env{{Name: "VALUE", Value: "x"}}}
	case "keyed component":
		return cli.InspectionRequest{Args: []string{"--value", "key=x"}}
	default:
		return cli.InspectionRequest{Args: []string{"--value=x"}}
	}
}

func TestParserRejectionProofRetainsEvidenceAtBoundary(t *testing.T) {
	t.Parallel()
	for _, route := range []string{"tokens", "scalar", "sequence", "environment", "keyed parser", "keyed component"} {
		t.Run(route, func(t *testing.T) {
			t.Parallel()
			for _, depth := range []int{1, 4095, 4096} {
				leaf := cli.Rejection.Message("invalid", "invalid input", cli.Rejection.At(0, 0, 1))
				var cause error = &leaf
				calls, parses := 0, 0
				for range depth {
					cause = &rejectionProofWrapperError{child: cause, calls: &calls}
				}
				app := rejectionProofApplication(t, route, func() error { parses++; return cause })
				inspection, err := app.Inspect(t.Context(), rejectionProofRequest(route))
				if err == nil || parses != 1 || len(inspection.Diagnostics) != 1 || inspection.Truncated {
					t.Fatalf("depth %d: err=%v parses=%d diagnostics=%+v truncated=%t", depth, err, parses, inspection.Diagnostics, inspection.Truncated)
				}
				want := cli.DiagnosticInvalidValue
				if depth == 4096 {
					want = cli.DiagnosticInputParserFailure
				}
				got := inspection.Diagnostics[0]
				if got.Code != want || (got.Rejection != nil) != (want == cli.DiagnosticInvalidValue) {
					t.Fatalf("depth %d: diagnostic=%+v want=%v", depth, got, want)
				}
				if calls != min(depth, 4095) {
					t.Fatalf("depth %d: proof unwraps=%d", depth, calls)
				}
				if !errors.Is(err, &leaf) {
					t.Fatal("lost original leaf")
				}
				if got.Rejection != nil && (got.Rejection.Code != "invalid" || len(got.Rejection.Spans) != 1 || got.Input != "x") {
					t.Fatalf("lost rejection coordinates: %+v", got)
				}
			}
		})
	}
}

func TestParserRejectionProofRequiresEveryLeaf(t *testing.T) { //nolint:tparallel // Subtests share mutable capture/counter state; parallel execution would race.
	t.Parallel()
	first := cli.Rejection.Message("first", "first", cli.Rejection.At(0, 0, 1))
	second := cli.Rejection.Message("second", "second")
	ordinary := errors.New("independent parser failure")
	var nilLeaf *cli.InputRejection
	wide := make(rejectionProofAggregateError, 4096)
	for i := range wide {
		wide[i] = first
	}
	cycle := &rejectionProofWrapperError{calls: new(int)}
	cycle.child = cycle
	for _, tc := range []struct { //nolint:paralleltest // Subtests share mutable capture/counter state; parallel execution would race.
		name      string
		cause     error
		codes     []cli.InputRejectionCode
		limit     int
		truncated bool
	}{
		{"canonical repeated leaves", rejectionProofAggregateError{first, rejectionProofAggregateError{second, first}}, []cli.InputRejectionCode{"first", "second", "first"}, 0, false},
		{"emission limit is independent", rejectionProofAggregateError{first, second}, []cli.InputRejectionCode{"first"}, 1, true},
		{"wide exact proof", wide[:4095], []cli.InputRejectionCode{"first"}, 1, true},
		{"wide beyond proof", wide, nil, 1, false},
		{"productive cycle", rejectionProofAggregateError{first, cycle}, nil, 0, false},
		{"ordinary sibling", rejectionProofAggregateError{first, ordinary}, nil, 0, false},
		{"nil sibling", rejectionProofAggregateError{first, nil}, nil, 0, false},
		{"empty aggregate", rejectionProofAggregateError{first, rejectionProofAggregateError{}}, nil, 0, false},
		{"typed nil rejection", rejectionProofAggregateError{first, nilLeaf}, nil, 0, false},
		{"out of range", rejectionProofAggregateError{first, cli.Rejection.Message("range", "bad range", cli.Rejection.At(0, 0, 2))}, nil, 0, false},
	} {
		for _, route := range []string{"tokens", "scalar", "sequence", "environment", "keyed parser", "keyed component"} {
			t.Run(tc.name+"/"+route, func(t *testing.T) {
				parses := 0
				app := rejectionProofApplication(t, route, func() error { parses++; return tc.cause })
				request := rejectionProofRequest(route)
				request.Limits.Diagnostics = tc.limit
				got, err := app.Inspect(t.Context(), request)
				if err == nil || parses != 1 || got.Truncated != tc.truncated {
					t.Fatalf("err=%v parses=%d truncated=%t", err, parses, got.Truncated)
				}
				var codes []cli.InputRejectionCode
				for _, diagnostic := range got.Diagnostics {
					if diagnostic.Rejection != nil {
						codes = append(codes, diagnostic.Rejection.Code)
					}
				}
				if !slices.Equal(codes, tc.codes) {
					t.Fatalf("codes=%v want=%v", codes, tc.codes)
				}
				if tc.codes == nil && (len(got.Diagnostics) != 1 || got.Diagnostics[0].Code != cli.DiagnosticInputParserFailure) {
					t.Fatalf("diagnostics=%+v", got.Diagnostics)
				}
			})
		}
	}
}

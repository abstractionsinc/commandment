package conformance

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

// Bounded parser evaluation follows the exact declaration and lexical
// occurrence, not the number of candidate-conditioned grammar views.
func TestContinuationParserObservation(t *testing.T) {
	t.Parallel()
	cause := errors.New("parser failed")
	for _, tc := range []struct {
		name                                                   string
		response, distinct, repeated, failed, scalar, rejected bool
		calls, loads                                           int
	}{
		{name: "literal aliases", calls: 1},
		{name: "response aliases", response: true, calls: 1, loads: 1},
		{name: "independent declarations", distinct: true, response: true, calls: 2, loads: 1},
		{name: "distinct literal occurrences", repeated: true, calls: 2},
		{name: "distinct acquired occurrences", response: true, repeated: true, calls: 2, loads: 2},
		{name: "failed literal aliases", failed: true, calls: 1},
		{name: "failed response aliases", response: true, failed: true, calls: 1, loads: 1},
		{name: "independent failures", distinct: true, response: true, failed: true, calls: 2, loads: 1},
		{name: "scalar literal aliases", scalar: true, calls: 1},
		{name: "scalar response aliases", scalar: true, response: true, calls: 1, loads: 1},
		{name: "scalar failure", scalar: true, response: true, failed: true, calls: 1, loads: 1},
		{name: "scalar independent failure", scalar: true, distinct: true, response: true, failed: true, calls: 2, loads: 1},
		{name: "scalar rejection", scalar: true, response: true, rejected: true, calls: 1, loads: 1},
		{name: "bounded rejection", response: true, rejected: true, calls: 1, loads: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			type config struct{}
			type child struct{ Value, Other string }
			calls, loads := 0, 0
			tail := []string{"tail"}
			if tc.response {
				tail = []string{"@cfg"}
			}
			if tc.repeated {
				tail = append(tail, tail[0])
			}
			definition := cli.Definition[config]{Name: "tool", Help: cli.HelpConfig{Disabled: true}, Declare: func(root *cli.CommandBuilder[config]) {
				root.Subcommands.Command(cli.Command[config]{Name: "serve", Declare: func(parent *cli.CommandBuilder[config]) {
					parent.Dialect.ResponseFiles(false)
					declare := func(c *cli.CommandBuilder[child]) {
						c.Dialect.ResponseFiles(true)
						var other cli.Destination[child, string]
						if tc.repeated {
							other = c.Values.String(&c.Config.Other)
						}
						parse := func(text string) (string, error) {
							calls++
							if tc.failed {
								return "", cause
							}
							if tc.rejected {
								return "", cli.Rejection.Message("bad-value", "invalid value")
							}
							return text, nil
						}
						var v cli.Destination[child, string]
						if tc.scalar {
							v = c.Values.Value(&c.Config.Value, cli.ValueCodec[string]{Name: "codec", Parse: parse, Format: func(v string) string { return v }, Snapshot: cli.Value.Assign[string]()})
						} else {
							v = c.Values.String(&c.Config.Value)
						}
						language := cli.TokenLanguage[string]{Name: "one", Count: cli.Count.Exactly(1), Parse: func(_ context.Context, tokens []string) (string, error) { return parse(tokens[0]) }, Format: func(v string) []string { return []string{v} }}
						c.Arguments.Form(func(f *cli.ArgumentFormBuilder[child]) {
							if tc.scalar {
								f.ValueFor(v, "value")
							} else {
								f.Tokens(v, "value", language)
							}
							if tc.repeated {
								f.Tokens(other, "other", language)
							}
						})
					}
					if tc.distinct {
						parent.Subcommands.Command(cli.Command[child]{Name: "alpha", Declare: declare})
						parent.Subcommands.Command(cli.Command[child]{Name: "alpine", Declare: declare})
					} else {
						parent.Subcommands.Command(cli.Command[child]{Name: "alpha", Aliases: cli.Aliases("alpine"), Declare: declare})
					}
					parent.Shortcut(cli.CommandShortcut{Name: "quick", AppendArgs: tail})
				}})
			}}
			app := clitest.Compile(t, definition)
			request := cli.CompletionRequest{Args: []string{"quick", "al"}, Cursor: cli.CompletionCursor{Argument: 1, Byte: 2}, ResponseFiles: cli.ResponseFileAccess{Load: func(context.Context, cli.ResponseFileRequest) (cli.ResponseFile, error) {
				loads++
				return cli.ResponseFile{Key: "cfg", Content: []byte("tail")}, nil
			}}}
			got, err := app.Complete(t.Context(), request)
			var values []string
			for _, item := range got.Items {
				values = append(values, item.Value)
			}
			t.Logf("calls=%d loads=%d values=%v partial=%t error=%v diagnostics=%d", calls, loads, values, got.Partial, err, len(got.Diagnostics))
			if calls != tc.calls || loads != tc.loads {
				t.Fatalf("parser evaluations=%d loads=%d, want %d and %d", calls, loads, tc.calls, tc.loads)
			}
			if tc.failed {
				if !got.Partial || !errors.Is(err, cause) || len(got.Diagnostics) != tc.calls || slices.Contains(values, "alpha") || slices.Contains(values, "alpine") {
					t.Fatal("operational parser failure must survive candidate rejection")
				}
				for _, diagnostic := range got.Diagnostics {
					if diagnostic.Code != cli.DiagnosticInputParserFailure {
						t.Fatalf("diagnostic code=%v, want input parser failure", diagnostic.Code)
					}
				}
				if count := len(cli.Diagnostics(err).Diagnostics); count != len(got.Diagnostics) {
					t.Fatalf("returned error diagnostics=%d, artifact diagnostics=%d", count, len(got.Diagnostics))
				}
			} else if tc.rejected {
				if got.Partial || err != nil || len(got.Diagnostics) != 0 || slices.Contains(values, "alpha") || slices.Contains(values, "alpine") {
					t.Fatal("speculative structured rejection must not publish failure")
				}
			} else if got.Partial || err != nil || !slices.Contains(values, "alpha") || !slices.Contains(values, "alpine") {
				t.Fatal("both aliases must remain viable")
			}
		})
	}
}

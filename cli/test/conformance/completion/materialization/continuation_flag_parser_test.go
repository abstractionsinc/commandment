package conformance

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestContinuationFlagParserObservation(t *testing.T) {
	t.Parallel()
	cause := errors.New("parser failure")
	for _, kind := range []string{"bounded", "scalar", "keyed-decomposition", "keyed-component"} {
		for _, outcome := range []string{"success", "failure", "hypothetical rejection", "accepted rejection"} {
			name := kind + " " + outcome
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				type rootConfig struct{}
				type child struct {
					Seed, Mode string
					Labels     map[string]string
				}
				calls, loads := 0, 0
				parse := func(s string) (string, error) {
					calls++
					switch outcome {
					case "failure":
						return "", cause
					case "hypothetical rejection", "accepted rejection":
						return "", cli.Rejection.Message("bad-value", "invalid value")
					}
					return s, nil
				}
				codec := cli.ValueCodec[string]{Name: "codec", Parse: parse, Format: func(v string) string { return v }, Snapshot: cli.Value.Assign[string]()}
				definition := cli.Definition[rootConfig]{Name: "tool", Help: cli.HelpConfig{Disabled: true}, Declare: func(root *cli.CommandBuilder[rootConfig]) {
					root.Subcommands.Command(cli.Command[rootConfig]{Name: "serve", Declare: func(parent *cli.CommandBuilder[rootConfig]) {
						parent.Dialect.ResponseFiles(false)
						parent.Subcommands.Command(cli.Command[child]{Name: "alpha", Aliases: cli.Aliases("alpine"), Declare: func(c *cli.CommandBuilder[child]) {
							c.Dialect.ResponseFiles(true)
							var condition cli.Condition
							switch kind {
							case "bounded":
								seed := c.Values.String(&c.Config.Seed)
								c.Flags.Tokens(seed, cli.TokenLanguage[string]{Name: "tokens", Count: cli.Count.Exactly(1), Parse: func(_ context.Context, ts []string) (string, error) { return parse(ts[0]) }, Format: func(v string) []string { return []string{v} }}).Long("seed")
								condition = c.When.Resolved(seed)
							case "scalar":
								seed := c.Values.Value(&c.Config.Seed, codec)
								c.Flags.ValueFor(seed).Long("seed")
								condition = c.When.Resolved(seed)
							case "keyed-decomposition":
								seed := c.Values.Keyed(&c.Config.Labels, cli.Value.Keyed(cli.Value.String(), cli.Value.String()))
								c.Flags.KeyedEntries(seed, func(text string) ([]cli.KeyedEntryText, error) {
									_, err := parse(text)
									if err != nil {
										return nil, err
									}
									return []cli.KeyedEntryText{{Key: "a", Value: "b", HasValue: true}}, nil
								}).Long("seed")
								condition = c.When.Resolved(seed)
							case "keyed-component":
								seed := c.Values.Keyed(&c.Config.Labels, cli.Value.Keyed(cli.Value.String(), codec))
								c.Flags.Keyed(seed).Long("seed")
								condition = c.When.Resolved(seed)
							}
							mode := c.Flags.String(&c.Config.Mode)
							mode.Long("mode")
							mode.AvailableWhen(condition)
						}})
						parent.Shortcut(cli.CommandShortcut{Name: "quick", AppendArgs: []string{"@cfg"}})
					}})
				}}
				app := clitest.Compile(t, definition)
				args := []string{"quick", "al"}
				cursor := cli.CompletionCursor{Argument: 1, Byte: 2}
				if outcome == "accepted rejection" {
					args = []string{"serve", "alpha", "@cfg", ""}
					cursor = cli.CompletionCursor{Argument: 3}
				}
				request := cli.CompletionRequest{Args: args, Cursor: cursor, ResponseFiles: cli.ResponseFileAccess{Load: func(context.Context, cli.ResponseFileRequest) (cli.ResponseFile, error) {
					loads++
					return cli.ResponseFile{Key: "cfg", Content: []byte("--seed=a=b --mode tail")}, nil
				}}}
				got, err := app.Complete(t.Context(), request)
				var values []string
				for _, item := range got.Items {
					values = append(values, item.Value)
				}
				t.Logf("calls=%d loads=%d values=%v partial=%t error=%v diagnostics=%d", calls, loads, values, got.Partial, err, len(got.Diagnostics))
				if calls != 1 || loads != 1 {
					t.Fatalf("parser evaluations=%d loads=%d, want 1 and 1", calls, loads)
				}
				switch outcome {
				case "failure":
					if !got.Partial || !errors.Is(err, cause) || len(got.Diagnostics) != 1 || slices.Contains(values, "alpha") || slices.Contains(values, "alpine") {
						t.Fatal("one operational failure must survive both rejected alias views")
					}
					for _, diagnostic := range got.Diagnostics {
						if diagnostic.Code != cli.DiagnosticInputParserFailure {
							t.Fatalf("diagnostic code=%v, want input parser failure", diagnostic.Code)
						}
					}
					if count := len(cli.Diagnostics(err).Diagnostics); count != len(got.Diagnostics) {
						t.Fatalf("returned error diagnostics=%d, artifact diagnostics=%d", count, len(got.Diagnostics))
					}
				case "hypothetical rejection":
					if got.Partial || err != nil || len(got.Diagnostics) != 0 || slices.Contains(values, "alpha") || slices.Contains(values, "alpine") {
						t.Fatal("hypothetical rejection must disprove candidates without publishing an input defect")
					}
				case "accepted rejection":
					if !got.Partial || err == nil || !slices.ContainsFunc(got.Diagnostics, func(d cli.Diagnostic) bool { return d.Code == cli.DiagnosticInvalidValue }) {
						t.Fatal("accepted input rejection must retain its diagnostic")
					}
				case "success":
					if got.Partial || err != nil || !slices.Contains(values, "alpha") || !slices.Contains(values, "alpine") {
						t.Fatal("both aliases must remain viable")
					}
				}
			})
		}
	}
}

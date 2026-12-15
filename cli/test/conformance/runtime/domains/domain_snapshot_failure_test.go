package conformance

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

// A frozen domain evaluation has one outcome even if several syntax candidates
// require it. Invalid successful output is not an independent publication
// failure for each candidate view.
func TestPreparedDomainFailureIdentityAcrossContinuations(t *testing.T) {
	t.Parallel()
	cause := errors.New("domain provider failed")
	for _, tc := range []struct {
		name             string
		distinct         bool
		invalidBuilder   bool
		invalidLifecycle bool
		callbackFailure  bool
		wantCalls        int
		wantCode         cli.DiagnosticCode
	}{
		{name: "valid", wantCalls: 1},
		{name: "callback failure", callbackFailure: true, wantCalls: 1, wantCode: cli.DiagnosticValueDomainProvisionFailure},
		{name: "invalid name", invalidBuilder: true, wantCalls: 1, wantCode: cli.DiagnosticInvalidValueDomain},
		{name: "invalid lifecycle", invalidLifecycle: true, wantCalls: 1, wantCode: cli.DiagnosticInvalidValueDomain},
		{name: "distinct callback failures", distinct: true, callbackFailure: true, wantCalls: 2, wantCode: cli.DiagnosticValueDomainProvisionFailure},
		{name: "distinct invalid lifecycles", distinct: true, invalidLifecycle: true, wantCalls: 2, wantCode: cli.DiagnosticInvalidValueDomain},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			type rootConfig struct{}
			type child struct{ Seed, Mode string }
			calls, loads := 0, 0
			definition := cli.Definition[rootConfig]{Name: "tool", Help: cli.HelpConfig{Disabled: true}, Declare: func(root *cli.CommandBuilder[rootConfig]) {
				root.Subcommands.Command(cli.Command[rootConfig]{Name: "serve", Declare: func(parent *cli.CommandBuilder[rootConfig]) {
					parent.Dialect.ResponseFiles(false)
					declare := func(command *cli.CommandBuilder[child]) {
						command.Dialect.ResponseFiles(true)
						seed := command.Values.Value(&command.Config.Seed, command.Values.Domain(func(_ context.Context, _ *child, _ cli.Dependencies, b *cli.ValueDomainBuilder[string]) error {
							calls++
							entry := b.Value("allowed", "allowed")
							if tc.invalidLifecycle {
								entry.Release(cli.ReleaseLifecycle{IntroducedIn: "1"})
							}
							if tc.invalidBuilder {
								b.Value("", "invalid")
							}
							if tc.callbackFailure {
								return cause
							}
							return nil
						}))
						command.Flags.ValueFor(seed).Long("seed")
						flag := command.Flags.String(&command.Config.Mode)
						flag.Long("mode")
						flag.AvailableWhen(command.When.Equal(seed, "allowed"))
					}
					if tc.distinct {
						parent.Subcommands.Command(cli.Command[child]{Name: "alpha", Declare: declare})
						parent.Subcommands.Command(cli.Command[child]{Name: "alpine", Declare: declare})
					} else {
						parent.Subcommands.Command(cli.Command[child]{Name: "alpha", Aliases: cli.Aliases("alpine"), Declare: declare})
					}
					parent.Shortcut(cli.CommandShortcut{Name: "quick", AppendArgs: []string{"@cfg"}})
				}})
			}}
			app := clitest.Compile(t, definition)
			request := cli.CompletionRequest{Args: []string{"quick", "al"}, Cursor: cli.CompletionCursor{Argument: 1, Byte: 2}, ResponseFiles: cli.ResponseFileAccess{Load: func(context.Context, cli.ResponseFileRequest) (cli.ResponseFile, error) {
				loads++
				return cli.ResponseFile{Key: "cfg", Revision: cli.Revision("r1"), Content: []byte("--seed=allowed --mode tail")}, nil
			}}}
			got, err := app.Complete(t.Context(), request)
			var values []string
			for _, item := range got.Items {
				values = append(values, item.Value)
			}
			if calls != tc.wantCalls || loads != 1 {
				t.Fatalf("domain evaluations=%d, loads=%d, want %d and 1", calls, loads, tc.wantCalls)
			}
			if tc.wantCode == "" {
				if got.Partial || err != nil || !slices.Contains(values, "alpha") || !slices.Contains(values, "alpine") {
					t.Fatalf("valid candidates=%v, partial=%t err=%v", values, got.Partial, err)
				}
				return
			}
			if !got.Partial || err == nil || slices.Contains(values, "alpha") || slices.Contains(values, "alpine") {
				t.Fatalf("failed candidates=%v, partial=%t error=%v", values, got.Partial, err)
			}
			if tc.callbackFailure && !errors.Is(err, cause) {
				t.Fatal("lost exact callback cause")
			}
			if len(got.Diagnostics) != tc.wantCalls {
				t.Fatalf("diagnostics=%+v, want %d distinct evaluation failures", got.Diagnostics, tc.wantCalls)
			}
			for _, d := range got.Diagnostics {
				if d.Code != tc.wantCode {
					t.Fatalf("diagnostic code=%v want %v", d.Code, tc.wantCode)
				}
			}
		})
	}
}

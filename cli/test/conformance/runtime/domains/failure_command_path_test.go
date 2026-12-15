package conformance

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestMaterializationFailureCommandPath(t *testing.T) {
	t.Parallel()
	type config struct{ Mode string }
	for _, kind := range []string{"provider", "domain"} {
		for _, topology := range []string{"root", "static", "dynamic"} {
			for _, operation := range []string{"Run", "Inspect", "Complete"} {
				t.Run(kind+"/"+topology+"/"+operation, func(t *testing.T) {
					t.Parallel()
					cause := errors.New("materialization cause")
					calls, parents, runs := 0, 0, 0
					declare := func(b *cli.CommandBuilder[config]) {
						if kind == "provider" {
							b.Subcommands.CommandsFrom(func(context.Context, *cli.CommandBatch[config]) error { calls++; return cause })
						} else {
							domain := b.Values.Domain(func(context.Context, *config, cli.Dependencies, *cli.ValueDomainBuilder[string]) error {
								calls++
								return cause
							})
							b.Flags.Value(&b.Config.Mode, domain).Long("mode")
						}
					}
					run := func(context.Context, *config) error { runs++; return nil }
					definition := cli.Definition[config]{Name: "proof", Help: cli.HelpConfig{Disabled: true}, ShellCompletion: cli.ShellCompletion{Disabled: true}, Run: run, Declare: func(b *cli.CommandBuilder[config]) {
						child := cli.Command[config]{Name: "leaf", Declare: declare, Run: run}
						switch topology {
						case "root":
							declare(b)
						case "static":
							b.Subcommands.Command(child)
						case "dynamic":
							b.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
								parents++
								batch.Command(child)
								return nil
							})
						}
					}}
					app, err := cli.Compile(definition)
					if err != nil {
						t.Fatal(err)
					}
					var args, wantPath []string
					if topology != "root" {
						args = append(args, "leaf")
						wantPath = []string{"leaf"}
					}
					code := cli.DiagnosticCommandProviderFailure
					if kind == "provider" {
						args = append(args, "missing")
					} else {
						args = append(args, "--mode", "one")
						code = cli.DiagnosticValueDomainProvisionFailure
					}
					var embedded []cli.Diagnostic
					switch operation {
					case "Run":
						err = app.Run(t.Context(), cli.RunRequest{Args: args})
					case "Inspect":
						var result cli.Inspection
						result, err = app.Inspect(t.Context(), cli.InspectionRequest{Args: args})
						embedded = result.Diagnostics
					case "Complete":
						var result cli.Completion
						request := cli.CompletionRequest{Args: args, Cursor: cli.CompletionCursor{Argument: len(args) - 1, Byte: len(args[len(args)-1])}}
						result, err = app.Complete(t.Context(), request)
						embedded = result.Diagnostics
					}
					if !errors.Is(err, cause) || calls != 1 || runs != 0 {
						t.Fatalf("err=%v calls=%d runs=%d", err, calls, runs)
					}
					if topology == "dynamic" && parents != 1 {
						t.Fatalf("parent calls=%d", parents)
					}
					clitest.Diagnostics(err).Require(t, clitest.Diagnostic(code).On(clitest.Command(wantPath...)).Present())
					check := func(diagnostics []cli.Diagnostic) {
						t.Helper()
						found := 0
						for _, d := range diagnostics {
							if d.Code != code {
								continue
							}
							found++
							if d.Command == 0 || !slices.Equal(d.CommandPath, wantPath) {
								t.Errorf("command=%v path=%q want=%q", d.Command, d.CommandPath, wantPath)
							}
							if kind == "provider" && d.Provider == 0 {
								t.Error("provider identity lost")
							}
						}
						if found != 1 {
							t.Errorf("matching diagnostic count=%d, diagnostics=%+v", found, diagnostics)
						}
					}
					check(cli.Diagnostics(err).Diagnostics)
					if operation != "Run" {
						check(embedded)
					}
				})
			}
		}
	}
}

func TestCommandOwnedFailurePath(t *testing.T) {
	t.Parallel()
	type config struct{ Value string }
	for _, kind := range []string{"value", "rule", "advisory", "not-runnable", "required-child"} {
		for _, op := range []string{"Run", "Inspect"} {
			if op == "Inspect" && (kind == "not-runnable" || kind == "required-child") {
				continue
			}
			t.Run(kind+"/"+op, func(t *testing.T) {
				t.Parallel()
				cause := errors.New("owner failure")
				code := cli.DiagnosticInvalidValue
				calls := 0
				run := func(context.Context, *config) error { t.Error("unexpected execution"); return nil }
				child := cli.Command[config]{Name: "leaf", Run: run}
				args := []string{"leaf"}
				switch kind {
				case "value":
					args = append(args, "--value=bad")
					child.Declare = func(b *cli.CommandBuilder[config]) {
						codec := cli.ValueCodec[string]{Name: "failure", Parse: func(string) (string, error) { calls++; return "", cause }, Format: func(v string) string { return v }, Snapshot: cli.Value.Assign[string]()}
						b.Flags.Value(&b.Config.Value, codec).Long("value")
					}
					code = cli.DiagnosticInputParserFailure
				case "rule":
					child.Declare = func(b *cli.CommandBuilder[config]) {
						b.Rule.Check("rule", func(context.Context, *config, cli.Dependencies) (bool, error) { calls++; return false, cause })
					}
					code = cli.DiagnosticRuleEvaluationFailure
				case "advisory":
					child.Declare = func(b *cli.CommandBuilder[config]) {
						advisory := cli.Advisory{Code: "advisory", Severity: cli.NoticeSeverityWarning, Message: "advisory"}
						b.Advisory.Detect(func(context.Context, *config, cli.Dependencies) (bool, error) { calls++; return false, cause }, advisory)
					}
					code = cli.DiagnosticAdvisoryEvaluationFailure
				case "not-runnable":
					child.Run = nil
					code = cli.DiagnosticNotRunnableCommand
				case "required-child":
					child.Run = nil
					child.RequireSubcommand = true
					child.Declare = func(b *cli.CommandBuilder[config]) {
						b.Subcommands.Command(cli.Command[config]{Name: "next", Run: run})
					}
					code = cli.DiagnosticSubcommandRequired
				}
				definition := cli.Definition[config]{Name: "proof", Help: cli.HelpConfig{Disabled: true}, Declare: func(b *cli.CommandBuilder[config]) { b.Subcommands.Command(child) }}
				app, err := cli.Compile(definition)
				if err != nil {
					t.Fatal(err)
				}
				var embedded []cli.Diagnostic
				if op == "Run" {
					err = app.Run(t.Context(), cli.RunRequest{Args: args})
				} else {
					var result cli.Inspection
					result, err = app.Inspect(t.Context(), cli.InspectionRequest{Args: args})
					embedded = result.Diagnostics
				}
				if err == nil {
					t.Fatal("expected failure")
				}
				if kind == "value" || kind == "rule" || kind == "advisory" {
					if !errors.Is(err, cause) || calls != 1 {
						t.Fatalf("err=%v calls=%d", err, calls)
					}
				}
				check := func(ds []cli.Diagnostic) {
					t.Helper()
					n := 0
					for _, d := range ds {
						if d.Code == code {
							n++
							if d.Command == 0 || !slices.Equal(d.CommandPath, []string{"leaf"}) {
								t.Errorf("diagnostic=%+v", d)
							}
						}
					}
					if n != 1 {
						t.Errorf("wanted %v, got %+v", code, ds)
					}
				}
				check(cli.Diagnostics(err).Diagnostics)
				if op == "Inspect" {
					check(embedded)
				}
			})
		}
	}
}

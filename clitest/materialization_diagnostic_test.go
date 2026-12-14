package clitest_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

// A detached report has no command catalog; its path must be published by CLI.
func TestMaterializationDiagnosticCommandIdentity(t *testing.T) {
	t.Parallel()
	cause := errors.New("child provider failed")
	definition := cli.Definition[struct{}]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			command := cli.Command[struct{}]{
				Name: "leaf",
				Declare: func(child *cli.CommandBuilder[struct{}]) {
					provideCommands := func(context.Context, *cli.CommandBatch[struct{}]) error { return cause }
					child.Subcommands.CommandsFrom(provideCommands)
				},
			}
			root.Subcommands.Command(command)
		},
	}
	app := clitest.Compile(t, definition)
	schema := app.Schema()
	if len(schema.Commands[schema.Root].Children) != 1 {
		t.Fatal("invalid child premise")
	}
	child := schema.Commands[schema.Root].Children[0]
	if child == 0 || child == schema.Root || !slices.Equal(schema.Commands[child].Path, []string{"leaf"}) || len(schema.Commands[child].CommandProviders) != 1 {
		t.Fatal("invalid command/provider premise")
	}
	provider := schema.Commands[child].CommandProviders[0]
	byPath := clitest.Diagnostic(cli.DiagnosticCommandProviderFailure).On(clitest.Command("leaf"))
	byID := clitest.Diagnostic(cli.DiagnosticCommandProviderFailure).On(clitest.CommandByID(child))
	check := func(t *testing.T, owner string, diagnostics []cli.Diagnostic) {
		t.Helper()
		var count int
		for _, d := range diagnostics {
			if d.Code == cli.DiagnosticCommandProviderFailure && d.Command == child {
				count++
				if d.Provider != provider || !slices.Equal(d.CommandPath, []string{"leaf"}) {
					t.Errorf("%s: command provider %d path=%q, want %d/leaf", owner, d.Provider, d.CommandPath, provider)
				}
			}
		}
		if count != 1 {
			t.Fatalf("%s: invalid diagnostic premise count=%d", owner, count)
		}
	}
	for _, mode := range []string{"run", "inspect", "complete"} {
		t.Run(mode, func(t *testing.T) {
			t.Parallel()
			var failure error
			switch mode {
			case "run":
				testCtx := t.Context()
				failureRequest := cli.RunRequest{
					Args: []string{"leaf", "missing"},
				}
				failure = app.Run(testCtx, failureRequest)
			case "inspect":
				request := cli.InspectionRequest{
					Args: []string{"leaf", "missing"},
				}
				ctx := t.Context()
				proof := clitest.Inspect(ctx, app, request)
				i, err := proof.Inspection()
				failure = err
				check(t, mode, i.Diagnostics)
				expectations := []clitest.InspectionExpectation{
					clitest.FailsWith(byPath.Present(), byID.Present()),
					byPath.Present(),
					byID.Present(),
				}
				proof.Require(t, expectations...)
			case "complete":
				request := cli.CompletionRequest{
					Args: []string{"leaf", ""},
					Cursor: cli.CompletionCursor{
						Argument: 1,
					},
				}
				ctx := t.Context()
				proof := clitest.Complete(ctx, app, request)
				c, err := proof.Completion()
				failure = err
				check(t, mode, c.Diagnostics)
				proofExpectations := []clitest.CompletionExpectation{
					clitest.FailsWith(byPath.Present(), byID.Present()),
					byPath.Present(),
					byID.Present(),
				}
				proof.Require(t, proofExpectations...)
			}
			if !errors.Is(failure, cause) {
				t.Fatalf("%s: invalid original cause premise: %v", mode, failure)
			}
			check(t, mode+" detached", cli.Diagnostics(failure).Diagnostics)
			detached := clitest.Diagnostics(failure)
			detached.Require(t, byPath.Present(), byID.Present())
		})
	}
}

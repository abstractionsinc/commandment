package conformance

import (
	"context"
	"slices"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

// An intrinsically invalid callback contribution is rejected as one producer
// transaction. Its independently valid peer target still publishes.
func TestCompletionInvalidProducerDoesNotSuppressPeerTarget(t *testing.T) {
	t.Parallel()
	type config struct{ First, Second string }
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{Disabled: true},
		Declare: func(root *cli.CommandBuilder[config]) {
			first := root.Values.String(&root.Config.First)
			second := root.Values.String(&root.Config.Second)
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
				form.ValueFor(first, "first").CompleteBy(func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
					return cli.CompletionContribution{Candidates: []cli.CompletionCandidate{
						{Value: "first-good"},
						{Value: "first-invalid", Kind: cli.CompletionCandidateKind("invalid-kind")},
					}}, nil
				})
			})
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
				form.ValueFor(second, "second").CompleteBy(func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
					return cli.CompletionContribution{Candidates: []cli.CompletionCandidate{{Value: "second-good"}}}, nil
				})
			})
		},
	}
	app := clitest.Compile(t, definition)
	request := cli.CompletionRequest{
		Args:   []string{""},
		Cursor: cli.CompletionCursor{Argument: 0},
	}
	result, err := app.Complete(t.Context(), request)
	if !result.Partial || err == nil {
		t.Fatalf("partial=%t error=%v, want retained producer failure", result.Partial, err)
	}
	var values []string
	for _, item := range result.Items {
		values = append(values, item.Value)
	}
	if !slices.Contains(values, "second-good") {
		t.Fatalf("items = %+v, want independent second target candidate", result.Items)
	}
	if slices.Contains(values, "first-good") || slices.Contains(values, "first-invalid") {
		t.Fatalf("invalid producer draft leaked into %v", values)
	}
	if len(result.Diagnostics) != 1 || result.Diagnostics[0].Code != cli.DiagnosticInvalidCompletionContribution {
		t.Fatalf("diagnostics = %+v, want one invalid-contribution failure", result.Diagnostics)
	}
}

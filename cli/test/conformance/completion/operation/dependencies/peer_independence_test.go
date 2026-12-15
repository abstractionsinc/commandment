package conformance

import (
	"context"
	"errors"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

// A dependency-free callback is not vetoed by an unrelated computed-default
// failure in the broad prefix population. The unrelated failure remains
// published for the operation.
func TestCompletionDependencyFreeCallbackSurvivesUnrelatedPrefixFailure(t *testing.T) {
	t.Parallel()
	type config struct {
		Broken string
		Target string
	}
	cause := errors.New("unrelated computed default failed")
	calls := 0
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{Disabled: true},
		Declare: func(root *cli.CommandBuilder[config]) {
			broken := root.Values.String(&root.Config.Broken)
			root.Values.ComputedDefault(broken, cli.Value.ComputedBy(
				func(context.Context, *config, cli.Dependencies) (string, error) {
					return "", cause
				},
			))
			target := root.Flags.String(&root.Config.Target).CompleteBy(
				func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
					calls++
					return cli.CompletionContribution{
						Candidates: []cli.CompletionCandidate{{Value: "survived"}},
					}, nil
				},
			)
			target.Long("target")
		},
	}
	app := clitest.Compile(t, definition)
	request := cli.CompletionRequest{
		Args:   []string{"--target", ""},
		Cursor: cli.CompletionCursor{Argument: 1},
	}
	result, err := app.Complete(t.Context(), request)
	if calls != 1 {
		t.Fatalf("dependency-free callback calls = %d, want 1", calls)
	}
	found := false
	for _, item := range result.Items {
		if item.Value == "survived" {
			found = true
		}
	}
	if !found {
		t.Fatalf("items = %+v, want independent survivor", result.Items)
	}
	if err != nil && !errors.Is(err, cause) {
		t.Fatalf("Complete() error = %v, want either nil or unrelated cause", err)
	}
}

// A failed target-owned domain remains its own failure. It does not suppress a
// callback whose declared prerequisite closure is empty.
func TestCompletionDependencyFreeCallbackSurvivesTargetDomainFailure(t *testing.T) {
	t.Parallel()
	type config struct{ Target string }
	cause := errors.New("target domain failed")
	calls, domainCalls := 0, 0
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{Disabled: true},
		Declare: func(root *cli.CommandBuilder[config]) {
			domain := root.Values.Domain(
				func(context.Context, *config, cli.Dependencies, *cli.ValueDomainBuilder[string]) error {
					domainCalls++
					return cause
				},
			)
			target := root.Values.Value(&root.Config.Target, domain)
			root.Flags.ValueFor(target).CompleteBy(
				func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
					calls++
					return cli.CompletionContribution{
						Candidates: []cli.CompletionCandidate{{Value: "independent"}},
					}, nil
				},
			).Long("target")
		},
	}
	app := clitest.Compile(t, definition)
	request := cli.CompletionRequest{
		Args:   []string{"--target", ""},
		Cursor: cli.CompletionCursor{Argument: 1},
	}
	result, err := app.Complete(t.Context(), request)
	if calls != 1 || domainCalls != 1 {
		t.Fatalf("callback/domain calls = %d/%d, want 1/1", calls, domainCalls)
	}
	found := false
	for _, item := range result.Items {
		if item.Value == "independent" {
			found = true
		}
	}
	if !found {
		t.Fatalf("items = %+v, want independent survivor", result.Items)
	}
	if !result.Partial || !errors.Is(err, cause) {
		t.Fatalf("partial=%t error=%v, want retained target-domain failure", result.Partial, err)
	}
}

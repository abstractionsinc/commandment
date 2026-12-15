package conformance

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

// Independent positional producers retain their admitted candidates when one
// target proposes an incompatible aggregate spacing. The conflict rejects only
// the incompatible aggregate proposal, not a later viable target.
func TestCompletionCrossTargetSpacingSurvival(t *testing.T) {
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
					return cli.CompletionContribution{
						Candidates: []cli.CompletionCandidate{{Value: "first"}},
						Spacing:    cli.CompletionSpacingAppendSpace,
					}, nil
				})
			})
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
				form.ValueFor(second, "second").CompleteBy(func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
					return cli.CompletionContribution{
						Candidates: []cli.CompletionCandidate{{Value: "second"}},
						Spacing:    cli.CompletionSpacingNoSpace,
					}, nil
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
	if err != nil {
		t.Fatalf("Complete() error = %v", err)
	}
	seen := map[string]bool{}
	for _, item := range result.Items {
		seen[item.Value] = true
	}
	if !seen["first"] || !seen["second"] {
		t.Fatalf("items = %+v, want both independent target candidates", result.Items)
	}
}

// Conflicting group metadata from one target does not erase another target's
// admitted candidates; the first established group identity remains the
// aggregate presentation.
func TestCompletionCrossTargetGroupSurvival(t *testing.T) {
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
					return cli.CompletionContribution{
						Candidates: []cli.CompletionCandidate{{Value: "first", GroupID: "shared"}},
						Groups:     []cli.CompletionGroup{{ID: "shared", Label: "first label"}},
					}, nil
				})
			})
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
				form.ValueFor(second, "second").CompleteBy(func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
					return cli.CompletionContribution{
						Candidates: []cli.CompletionCandidate{{Value: "second", GroupID: "shared"}},
						Groups:     []cli.CompletionGroup{{ID: "shared", Label: "second label"}},
					}, nil
				})
			})
		},
	}
	app := clitest.Compile(t, definition)
	request := cli.CompletionRequest{
		Args:   []string{""},
		Cursor: cli.CompletionCursor{Argument: 0},
		Client: cli.CompletionClient{
			Capabilities: cli.CompletionClientCapabilities{Groups: true, CandidateKinds: true},
		},
	}
	result, err := app.Complete(t.Context(), request)
	if err != nil {
		t.Fatalf("Complete() error = %v", err)
	}
	seen := map[string]bool{}
	for _, item := range result.Items {
		seen[item.Value] = true
	}
	if !seen["first"] || !seen["second"] {
		t.Fatalf("items = %+v, want both independent target candidates", result.Items)
	}
	var shared []cli.CompletionGroup
	for _, group := range result.Groups {
		if group.ID == "shared" {
			shared = append(shared, group)
		}
	}
	if len(shared) != 1 || shared[0].Label != "first label" {
		t.Fatalf("groups = %+v, want one first-established shared group", result.Groups)
	}
}

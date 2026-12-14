package clitest_test

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestCompletionDependenciesUseDeclarationIdentity(t *testing.T) {
	t.Parallel()
	type config struct{ Profile, Item, Path string }
	run := func(context.Context, *config) error { return nil }
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Run: run,
		Declare: func(root *cli.CommandBuilder[config]) {
			profile := root.Values.String(&root.Config.Profile)
			complete := func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
				return cli.CompletionContribution{}, nil
			}
			root.Flags.String(&root.Config.Item).CompleteBy(complete).From(profile.OptionalDependency()).Long("item")
			root.Arguments.String(&root.Config.Path, "path").CompleteBy(complete).From(profile.OptionalDependency())
		},
	}
	app := clitest.Compile(t, definition)
	schema := clitest.Schema(app)
	reference := clitest.Reference(app, cli.ReferenceOptions{})
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"path"},
	}
	inspection := clitest.Inspect(ctx, app, request)
	root := clitest.RootCommand()
	profile := root.ValueAt(0)
	flag := root.Flag("--item").Completion()
	term := root.Argument("path").Completion()
	observation, err := inspection.Inspection()
	if err != nil {
		t.Fatalf("invalid dependency fixture: %v", err)
	}
	rootRecord := observation.Commands[observation.CommandOrder[0]]
	if len(rootRecord.Values) == 0 {
		t.Fatal("missing declared completion dependency")
	}
	dependency, ok := observation.Values[rootRecord.Values[0]]
	if !ok || dependency.State != cli.ResolutionStateInactive {
		t.Fatalf("completion dependency did not retain inactive declaration identity: %+v", dependency)
	}
	correct := []clitest.DeclarationExpectation{flag.DependenciesExactly(profile), term.DependenciesExactly(profile)}
	for _, e := range correct {
		schema.Require(t, e)
		reference.Require(t, e)
		inspection.Require(t, e)
	}
}

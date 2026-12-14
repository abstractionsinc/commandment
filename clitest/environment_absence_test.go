package clitest_test

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestEnvironmentInputAbsenceAuthority(t *testing.T) {
	t.Parallel()
	type config struct{ Mode string }
	run := func(context.Context, *config) error { return nil }
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Run: run,
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Values.Environment(root.Values.String(&root.Config.Mode), "MODE")
		},
	}
	app := clitest.Compile(t, definition)
	root := clitest.RootCommand()
	present := root.Environment("MODE")
	absent := root.Environment("OTHER")
	schema := clitest.Schema(app)
	reference := clitest.Reference(app, cli.ReferenceOptions{})
	ctx := t.Context()
	inspection := clitest.Inspect(ctx, app, cli.InspectionRequest{})
	raw := schema.Schema()
	if len(raw.EnvironmentInputs) != 1 {
		t.Fatal("fixture must declare one environment input")
	}
	{
		i, err := inspection.Inspection()
		if err != nil {
			t.Fatal("complete inspection required (check 1): err is non-nil, want nil")
		}
		if i.Truncated {
			t.Fatal("complete inspection required (check 2): i.Truncated = true, want false")
		}
	}

	schema.Require(t, present.Exists(), absent.DoesNotExist())
	reference.Require(t, present.Exists(), absent.DoesNotExist())
	inspection.Require(t, present.Exists(), absent.DoesNotExist())
}

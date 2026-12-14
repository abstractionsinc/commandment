package clitest_test

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestCompletionTargetOwnershipAcrossDefaultScope(t *testing.T) {
	t.Parallel()

	type config struct{ A, B string }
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
			root.Flags.String(&root.Config.A).Long("parent")
			command := cli.Command[config]{
				Name: "leaf",
				Declare: func(b *cli.CommandBuilder[config]) {
					b.Flags.String(&b.Config.B).Long("child")
					b.Subcommands.Command(cli.Command[config]{
						Name: "nested",
					})
				},
			}
			root.Subcommands.Command(command).Default()
		},
	}
	app := clitest.Compile(t, definition)
	ctx := t.Context()
	request := cli.CompletionRequest{
		Args: []string{""},
		Cursor: cli.CompletionCursor{
			Argument: 0,
		},
	}
	completion := clitest.Complete(ctx, app, request)
	raw, err := completion.Completion()
	if err != nil {
		t.Fatal("complete scope (check 1): err is non-nil, want nil")
	}
	if raw.Truncated {
		t.Fatal("complete scope (check 2): raw.Truncated = true, want false")
	}
	if raw.Partial {
		t.Fatal("complete scope (check 3): raw.Partial = true, want false")
	}
	if raw.Selection.Selected == 0 {
		t.Fatal("complete scope (check 4): raw.Selection.Selected == 0 = true, want false")
	}

	otherIndex, selectedIndex := -1, -1
	for index, target := range raw.Targets {
		if target.Command != 0 && target.Command != raw.Selection.Selected {
			otherIndex = index
		}
		if target.Command == raw.Selection.Selected {
			selectedIndex = index
		}
	}
	if otherIndex < 0 {
		t.Fatal("multiple target scopes: selected (check 1): otherIndex < 0 = true, want false")
	}
	if selectedIndex < 0 {
		t.Fatal("multiple target scopes: selected (check 2): selectedIndex < 0 = true, want false")
	}

	t.Run("selected-scope-target", func(t *testing.T) {
		t.Parallel()
		completion.Require(t, clitest.CompletionTargetAt(selectedIndex).OnSelectedCommand())
	})
}

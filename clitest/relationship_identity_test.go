package clitest_test

import (
	"context"
	"io"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestOptionalRelationshipIdentityAuthority(t *testing.T) {
	t.Parallel()
	type C struct{ V string }
	type Child struct{ V string }
	var page cli.HelpPage
	render := func(_ context.Context, p cli.HelpPage, _ cli.TextFormat) (string, error) { page = p; return "", nil }
	run := func(context.Context, *C) error { return nil }
	definition := cli.Definition[C]{
		Name: "tool",
		Help: cli.HelpConfig{
			Renderer: render,
		},
		Declare: func(b *cli.CommandBuilder[C]) {
			b.Flags.HelpGroup("Options", func(f *cli.Flags[C]) { f.String(&b.Config.V).Long("value") })
			b.Subcommands.HelpGroup("Commands", func(s *cli.Subcommands[C]) {
				run := func(context.Context, *Child) error { return nil }
				command := cli.Command[Child]{
					Name: "child",
					Declare: func(c *cli.CommandBuilder[Child]) {
						c.Flags.String(&c.Config.V).Long("child-value")
						c.Shortcut(cli.CommandShortcut{
							Name: "quick",
							Args: []string{"--child-value", "fast"},
						})
					},
					Run: run,
				}
				s.Command(command)
			})
		},
		Run: run,
	}
	app := clitest.Compile(t, definition)
	ctx := t.Context()
	request := cli.RunRequest{
		Args:   []string{"--help"},
		Stdout: io.Discard,
	}
	if err := app.Run(ctx, request); err != nil {
		t.Fatal(err)
	}
	var ordinaryFlag, ordinaryCommand bool
	var commandGroupIndex int
	var actionGroup string
	var actionID cli.ActionEntryID
	for _, g := range page.FlagGroups {
		for _, f := range g.Flags {
			if g.Title == "Options" && f.ActionEntry == 0 && len(f.FlagSpellings) == 1 && page.FlagSpellings[f.FlagSpellings[0]].Spelling.Text == "--value" {
				ordinaryFlag = true
			}
			if f.ActionEntry != 0 && f.ActionSpelling.Text == "--help" {
				actionGroup = g.Title
				actionID = f.ActionEntry
			}
		}
	}
	for groupIndex, g := range page.CommandGroups {
		for _, c := range g.Commands {
			if g.Title == "Commands" && c.Name == "child" && c.CommandEntry != 0 && c.ActionEntry == 0 {
				ordinaryCommand = true
				commandGroupIndex = groupIndex
			}
		}
	}
	if !ordinaryFlag || !ordinaryCommand || actionID == 0 {
		t.Fatalf("invalid Help fixture: flag=%v command=%v action=%d", ordinaryFlag, ordinaryCommand, actionID)
	}
	expectations := []clitest.HelpPresentationExpectation{
		clitest.HelpFlagGroup(actionGroup).ActionFlag("--help").ActionEntry(clitest.ActionEntryByID(actionID)),
		clitest.HelpFlagGroup("Options").Flag("--value").Ordinary(),
		clitest.HelpCommandGroupAt(commandGroupIndex).Command("child").CommandEntryIdentityPresent(),
	}
	clitest.RequireHelpPresentation(t, page, expectations...)
	plainRequest := cli.InspectionRequest{
		Args: []string{"--value", "plain"},
	}
	plain := clitest.Inspect(ctx, app, plainRequest)
	p, err := plain.Inspection()
	if err != nil {
		t.Fatal("invalid ordinary inspection (check 1): err is non-nil, want nil")
	}
	if p.Truncated {
		t.Fatal("invalid ordinary inspection (check 2): p.Truncated = true, want false")
	}

	var count int
	for _, s := range p.Sources {
		if s.Kind == cli.InputKindArguments {
			count++
			if s.CommandShortcut != 0 {
				t.Fatal("ordinary source has shortcut")
			}
		}
	}
	if count != 1 {
		t.Fatalf("ordinary sources=%d", count)
	}
	quickRequest := cli.InspectionRequest{
		Args: []string{"quick"},
	}
	quick := clitest.Inspect(ctx, app, quickRequest)
	q, err := quick.Inspection()
	if err != nil {
		t.Fatal("invalid shortcut inspection (check 1): err is non-nil, want nil")
	}
	if q.Truncated {
		t.Fatal("invalid shortcut inspection (check 2): q.Truncated = true, want false")
	}

	count = 0
	for id, s := range q.Sources {
		if s.CommandShortcut != 0 {
			count++
			quick.Require(t, clitest.InputSourceByID(id).CommandShortcut(clitest.CommandEntryByID(s.CommandShortcut)))
		}
	}
	if count == 0 {
		t.Fatal("no shortcut source")
	}
}

package clitest_test

import (
	"context"
	"io"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestHelpOrdinarySpellingAuthority(t *testing.T) {
	t.Parallel()
	type Config struct{ Mode string }
	var page cli.HelpPage
	render := func(_ context.Context, p cli.HelpPage, _ cli.TextFormat) (string, error) { page = p; return "", nil }
	run := func(context.Context, *Config) error { return nil }
	definition := cli.Definition[Config]{
		Name: "probe",
		Help: cli.HelpConfig{
			Renderer: render,
		},
		Declare: func(b *cli.CommandBuilder[Config]) {
			b.Flags.HelpGroup("Options", func(flags *cli.Flags[Config]) { flags.String(&b.Config.Mode).Long("mode") })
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
	var n int
	for _, g := range page.FlagGroups {
		if g.Title != "Options" {
			continue
		}
		for _, f := range g.Flags {
			n++
			if f.ActionEntry != 0 {
				t.Fatal("unexpected row (check 1): f.ActionEntry != 0 = true, want false")
			}
			if f.ActionSpelling.Text != "" {
				t.Fatal("unexpected row (check 2): f.ActionSpelling.Text != \"\" = true, want false")
			}
			if len(f.FlagSpellings) != 1 {
				t.Fatalf("unexpected row (check 3): len(f.FlagSpellings) = %d, want %d", len(f.FlagSpellings), 1)
			}
			if page.FlagSpellings[f.FlagSpellings[0]].Spelling.Text != "--mode" {
				t.Fatal("unexpected row (check 4): page.FlagSpellings[f.FlagSpellings[0]].Spelling.Text != \"--mode\" = true, want false")
			}
		}
	}
	if n != 1 {
		t.Fatalf("fixture: ordinary rows=%d", n)
	}
	g := clitest.HelpFlagGroup("Options")
	expectations := []clitest.HelpPresentationExpectation{
		g.Flag("--mode").Exists(),
		g.Flag("--other").DoesNotExist(),
		g.ActionFlag("").DoesNotExist(),
		g.Flag("").DoesNotExist(),
	}
	clitest.RequireHelpPresentation(t, page, expectations...)
}

func TestHelpInlineSpellingAuthority(t *testing.T) {
	t.Parallel()
	type config struct{ Mode string }
	var page cli.HelpPage
	render := func(_ context.Context, p cli.HelpPage, _ cli.TextFormat) (string, error) { page = p; return "", nil }
	run := func(context.Context, *config) error { return nil }
	definition := cli.Definition[config]{
		Name: "probe",
		Help: cli.HelpConfig{
			Renderer: render,
		},
		Declare: func(b *cli.CommandBuilder[config]) {
			b.Flags.HelpGroup("Options", func(f *cli.Flags[config]) { f.String(&b.Config.Mode).Long("mode") })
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
	var actionGroup string
	var action cli.FlagSpelling
	for _, g := range page.FlagGroups {
		for _, f := range g.Flags {
			if f.ActionEntry != 0 && f.ActionSpelling.Text == "--help" {
				actionGroup = g.Title
				action = f.ActionSpelling
			}
		}
	}
	if action.Text != "--help" {
		t.Fatal("missing genuine action row (check 1): action.Text != \"--help\" = true, want false")
	}
	if action.FixedValue != nil {
		t.Fatal("missing genuine action row (check 2): action.FixedValue is non-nil, want nil")
	}
	if action.ImplicitValue != nil {
		t.Fatal("missing genuine action row (check 3): action.ImplicitValue is non-nil, want nil")
	}

	clitest.RequireHelpPresentation(t, page, clitest.HelpFlagGroup(actionGroup).ActionFlag("--help").ActionSpelling(action), clitest.HelpFlagGroup("Options").Flag("--mode").Ordinary())
}

func TestHelpPresentEmptySpellingAuthority(t *testing.T) {
	t.Parallel()
	page := cli.HelpPage{
		FlagGroups: []cli.HelpFlagGroup{{
			Title: "Options",
			Flags: []cli.HelpFlag{{
				FlagSpellings: []cli.FlagSpellingID{1},
			}, {
				FlagSpellings: []cli.FlagSpellingID{2},
			}},
		}},
		FlagSpellings: map[cli.FlagSpellingID]cli.HelpFlagSpelling{1: {
			ID: 1,
			Spelling: cli.FlagSpelling{
				Text: "",
			},
		}, 2: {
			ID: 2,
			Spelling: cli.FlagSpelling{
				Text: "--other",
			},
		}},
	}
	clitest.RequireHelpPresentation(t, page, clitest.HelpFlagGroup("Options").Flag("").Exists(), clitest.HelpFlagGroup("Options").Flag("--other").Exists())
}

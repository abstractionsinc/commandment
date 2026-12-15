package conformance

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestInspectionVisibilityIndependentOfCatalogMembership(t *testing.T) {
	t.Parallel()
	type config struct{ Hidden, Public bool }
	definition := cli.Definition[config]{Name: "tool", Help: cli.HelpConfig{ReplaceEntries: func(entries *cli.HelpActionEntries) {
		entries.Long("private-help").Hidden()
		entries.Long("public-help")
	}}, Declare: func(b *cli.CommandBuilder[config]) {
		b.Flags.Bool(&b.Config.Hidden).Hidden().Long("hidden")
		public := b.Flags.Bool(&b.Config.Public)
		public.Long("public")
		public.Long("private-spelling").Hidden()
	}, Run: func(context.Context, *config) error { return nil }}
	app := clitest.Compile(t, definition)
	got, err := app.Inspect(t.Context(), cli.InspectionRequest{Args: []string{"--hidden", "--public"}})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{"--hidden": false, "--public": true, "--private-spelling": false}
	for _, spelling := range got.FlagSpellings {
		expected, ok := want[spelling.Spelling.Text]
		if !ok {
			continue
		}
		if spelling.Visible != expected || !spelling.Available {
			t.Errorf("spelling=%+v", spelling)
		}
		flag := got.Flags[spelling.Flag]
		if flag.Visible != (spelling.Spelling.Text != "--hidden") || !flag.Available {
			t.Errorf("flag=%+v", flag)
		}
		delete(want, spelling.Spelling.Text)
	}
	if len(want) != 0 {
		t.Fatalf("missing spellings: %v", want)
	}
	actions := map[string]bool{"--private-help": false, "--public-help": true}
	for _, action := range got.ActionEntries {
		if expected, ok := actions[action.Long]; ok {
			if action.Visible != expected || !action.Available {
				t.Errorf("action=%+v", action)
			}
			delete(actions, action.Long)
		}
	}
	if len(actions) != 0 {
		t.Fatalf("missing action entries: %v", actions)
	}
}

func TestInspectionConditionalFormOwnsTermEligibility(t *testing.T) {
	t.Parallel()
	for _, show := range []bool{false, true} {
		type config struct{ Show bool }
		calls := 0
		definition := cli.Definition[config]{Name: "tool", Declare: func(b *cli.CommandBuilder[config]) {
			v := b.Values.Bool(&b.Config.Show)
			b.Values.Default(v, show)
			b.Arguments.Form(func(f *cli.ArgumentFormBuilder[config]) { f.Literal("alpha") }).VisibleWhen(b.When.Equal(v, true))
		}, Run: func(context.Context, *config) error { calls++; return nil }}
		app := clitest.Compile(t, definition)
		got, err := app.Inspect(t.Context(), cli.InspectionRequest{Args: []string{"alpha"}})
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, term := range got.ArgumentTerms {
			if term.Literal != "alpha" {
				continue
			}
			found = true
			form, ok := got.ArgumentForms[term.Form]
			if !ok || !form.Available || !term.Available || form.Visible != show || term.Visible != show {
				t.Fatalf("show=%t form=%+v term=%+v", show, form, term)
			}
		}
		if !found || calls != 0 {
			t.Fatalf("found=%t calls=%d", found, calls)
		}
		if err := app.Run(t.Context(), cli.RunRequest{Args: []string{"alpha"}}); err != nil || calls != 1 {
			t.Fatalf("run err=%v calls=%d", err, calls)
		}
	}
}

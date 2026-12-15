package conformance

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
)

func TestLifecycleOperationalConsumers(t *testing.T) {
	t.Parallel()
	type config struct{ Leaf bool }
	for _, dynamic := range []bool{false, true} {
		name := "static"
		if dynamic {
			name = "provider"
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			called, handlers := 0, 0
			apple := cli.Command[config]{Name: "apple", Declare: func(b *cli.CommandBuilder[config]) { b.Flags.Bool(&b.Config.Leaf).Long("leaf").FixedValue(true) }, Run: func(_ context.Context, _ *config) error { handlers++; return nil }}
			apricot := cli.Command[config]{Name: "apricot", Release: cli.ReleaseLifecycle{IntroducedIn: "2"}}
			definition := cli.Definition[config]{Name: "consumers", Help: cli.HelpConfig{ReplaceEntries: func(h *cli.HelpActionEntries) { h.Command("help") }}, Release: cli.Release.Ordered("1", "1", "2"), Declare: func(b *cli.CommandBuilder[config]) {
				b.Dialect.CommandMatching(cli.NameMatchingUniquePrefix)
				if dynamic {
					b.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
						called++
						batch.Command(apple)
						batch.Command(apricot)
						return nil
					})
				} else {
					b.Subcommands.Command(apple)
					b.Subcommands.Command(apricot)
				}
			}}
			app, err := cli.Compile(definition)
			if err != nil {
				t.Fatal(err)
			}
			in, err := app.Inspect(t.Context(), cli.InspectionRequest{Args: []string{"a"}})
			if err != nil || in.Commands[in.Selection.Command.Selected].Name != "apple" {
				t.Fatalf("Inspect selection=%+v err=%v", in.Selection, err)
			}
			in, err = app.Inspect(t.Context(), cli.InspectionRequest{Args: []string{"help", "a"}})
			if err != nil || in.Commands[in.Selection.Command.Selected].Name != "apple" {
				t.Fatalf("Help selection=%+v err=%v", in.Selection, err)
			}
			request := cli.CompletionRequest{Args: []string{"a", "--le"}, Cursor: cli.CompletionCursor{Argument: 1, Byte: 4}}
			out, err := app.Complete(t.Context(), request)
			found := false
			for _, i := range out.Items {
				if i.Value == "--leaf" {
					found = true
				}
			}
			if err != nil || !found || len(out.Selection.Path) != 2 {
				t.Fatalf("Complete selection=%+v items=%+v err=%v", out.Selection, out.Items, err)
			}
			if err = app.Run(t.Context(), cli.RunRequest{Args: []string{"a"}}); err != nil || handlers != 1 {
				t.Fatalf("Run handlers=%d err=%v", handlers, err)
			}
			if dynamic && called != 4 || !dynamic && called != 0 {
				t.Fatalf("provider calls=%d", called)
			}
		})
	}
}

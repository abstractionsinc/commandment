package conformance

import (
	"bytes"
	"context"
	"errors"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestExportDoesNotExemptOtherOperationRoutes(t *testing.T) {
	t.Parallel()
	cause := errors.New("provider failure")
	var calls int
	definition := cli.Definition[struct{}]{
		Name:            "tool",
		ShellCompletion: cli.ShellCompletion{Shells: []cli.ShellCompletionProvider{cli.Shell.Fish}},
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			root.Dialect.CommandMatching(cli.NameMatchingUniquePrefix)
			root.Dialect.ResponseFiles(true)
			root.Subcommands.Command(cli.Command[struct{}]{Name: "ordinary"})
			root.Subcommands.CommandsFrom(func(context.Context, *cli.CommandBatch[struct{}]) error { calls++; return cause })
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[struct{}]) error {
				batch.Alias(cli.CommandPath{"completion"}, cli.CommandAlias{Name: "export"})
				return nil
			})
		},
	}
	app := clitest.Compile(t, definition)
	for _, args := range [][]string{{"ordinary"}, {"completion", "fish"}} {
		calls = 0
		request := cli.InspectionRequest{Args: args}
		inspection, err := app.Inspect(t.Context(), request)
		root := inspection.Commands[inspection.Selection.Command.Root]
		if calls != 1 || !errors.Is(err, cause) || inspection.Status != cli.InspectionStatusRejected || root.NamespaceCompleteness != cli.CommandNamespaceIncomplete {
			t.Fatalf("Inspect(%v) calls=%d status=%v namespace=%v error=%v", args, calls, inspection.Status, root.NamespaceCompleteness, err)
		}
	}
	calls = 0
	completionRequest := cli.CompletionRequest{Args: []string{"completion", ""}, Cursor: cli.CompletionCursor{Argument: 1}}
	completion, err := app.Complete(t.Context(), completionRequest)
	if calls != 1 || !errors.Is(err, cause) || !completion.Partial {
		t.Fatalf("Complete calls=%d partial=%t error=%v", calls, completion.Partial, err)
	}
	want, err := app.ShellCompletionScript(cli.Shell.Fish)
	if err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"completion", "fish"}, {"completio", "fish"}, {"export", "fish"}, {"completion", "--help"}, {"help", "completion"}, {"@help"}} {
		calls = 0
		loads := 0
		var out bytes.Buffer
		request := cli.RunRequest{Args: args, Stdout: &out, ResponseFiles: cli.ResponseFileAccess{Load: func(context.Context, cli.ResponseFileRequest) (cli.ResponseFile, error) {
			loads++
			return cli.ResponseFile{Key: "help", Content: []byte("completion --help")}, nil
		}}}
		err := app.Run(t.Context(), request)
		if args[0] == "completion" && args[1] == "fish" {
			if calls != 0 || err != nil || out.String() != want {
				t.Fatalf("exact export calls=%d error=%v output matches=%t", calls, err, out.String() == want)
			}
		} else if calls != 1 || !errors.Is(err, cause) || out.Len() != 0 {
			t.Fatalf("Run(%v) calls=%d error=%v output=%d", args, calls, err, out.Len())
		}
		if args[0] == "@help" && loads != 1 {
			t.Fatalf("response loaded %d times", loads)
		}
	}
}

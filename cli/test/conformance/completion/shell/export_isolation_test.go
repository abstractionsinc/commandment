package conformance

import (
	"bytes"
	"context"
	"fmt"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestShellExportGrammarFailureDoesNotDemandApplicationProvider(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{{"completion", "not-a-shell"}, {"completion", "not-a-shell", "--bad"}, {"completion", "not-a-shell", "extra"}} {
		t.Run(fmt.Sprint(args), func(t *testing.T) {
			t.Parallel()
			calls := 0
			testDefinition := cli.Definition[struct{}]{
				Name:            "tool",
				ShellCompletion: cli.ShellCompletion{Shells: []cli.ShellCompletionProvider{cli.Shell.Fish}},
				Declare: func(root *cli.CommandBuilder[struct{}]) {
					root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[struct{}]) error {
						calls++
						batch.Command(cli.Command[struct{}]{Name: "serve"})
						return nil
					})
				},
			}
			app := clitest.Compile(t, testDefinition)
			err := app.Run(t.Context(), cli.RunRequest{Args: args})
			if calls != 0 || err == nil {
				t.Fatalf("Run(%v) error=%v, provider calls=%d; want failure without provider demand", args, err, calls)
			}
		})
	}
}

func TestShellExportBypassesOrdinaryRootRequirements(t *testing.T) {
	t.Parallel()
	type config struct{ Gate, Required string }
	var calls, loads int
	testDefinition := cli.Definition[config]{
		Name:            "tool",
		ShellCompletion: cli.ShellCompletion{Shells: []cli.ShellCompletionProvider{cli.Shell.Fish}},
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Dialect.ResponseFiles(true)
			gate := root.Values.String(&root.Config.Gate)
			root.Values.ComputedDefault(gate, cli.Value.ComputedBy(func(context.Context, *config, cli.Dependencies) (string, error) {
				calls++
				return "closed", nil
			}))
			root.AvailableWhen(root.When.Equal(gate, "open"))
			required := root.Values.String(&root.Config.Required)
			root.Flags.ValueFor(required).Required().Long("required")
		},
		Run: func(context.Context, *config) error { return nil },
	}
	app := clitest.Compile(t, testDefinition)
	want, err := app.ShellCompletionScript(cli.Shell.Fish)
	if err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"completion", "fish"}, {"@export"}} {
		var output bytes.Buffer
		request := cli.RunRequest{
			Args: args, Stdout: &output,
			ResponseFiles: cli.ResponseFileAccess{Load: func(context.Context, cli.ResponseFileRequest) (cli.ResponseFile, error) {
				loads++
				return cli.ResponseFile{Key: "export", Content: []byte("completion fish")}, nil
			}},
		}
		err := app.Run(t.Context(), request)
		if err != nil || calls != 0 || output.String() != want {
			t.Fatalf("Run(%v) error=%v, ordinary computation calls=%d, output matches=%v", args, err, calls, output.String() == want)
		}
	}
	if loads != 1 {
		t.Fatalf("response loads=%d, want 1", loads)
	}
	if err := app.Run(t.Context(), cli.RunRequest{}); err == nil || calls != 1 {
		t.Fatalf("ordinary Run error=%v, computation calls=%d; want root unavailable after one computation", err, calls)
	}
}

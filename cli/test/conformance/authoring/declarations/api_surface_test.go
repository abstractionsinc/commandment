package conformance

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestExternalConsumerCompilesAcceptedCallbackAndGenericSurface(t *testing.T) {
	t.Parallel()
	type config struct{ Value string }
	var handler cli.Handler[config] = func(context.Context, *config) error { return nil }
	var middleware cli.Middleware[config] = func(ctx context.Context, _ *config, next cli.MiddlewareNext) error {
		return next(ctx)
	}
	var provider cli.CommandProvider[config] = func(_ context.Context, batch *cli.CommandBatch[config]) error {
		batch.Command(cli.Command[struct{}]{Name: "dynamic"})
		return nil
	}
	var completer cli.ValueCompleter[config] = func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
		return cli.CompletionContribution{Candidates: []cli.CompletionCandidate{{Value: "candidate"}}}, nil
	}
	definition := cli.Definition[config]{
		Name:       "external-consumer",
		Middleware: []cli.Middleware[config]{middleware},
		Run:        handler,
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Flags.String(&root.Config.Value).CompleteBy(completer).Long("value")
			root.Subcommands.CommandsFrom(provider)
		},
	}
	app := clitest.Compile(t, definition)
	if err := app.Run(t.Context(), cli.RunRequest{Args: []string{"--value", "accepted"}}); err != nil {
		t.Fatalf("Run() with public callback types error = %v", err)
	}
	request := cli.CompletionRequest{
		Args:   []string{"--value", ""},
		Cursor: cli.CompletionCursor{Argument: 1},
	}
	completion, err := app.Complete(t.Context(), request)
	if err != nil {
		t.Fatalf("Complete() with public completer error = %v", err)
	}
	if len(completion.Items) != 1 || completion.Items[0].Value != "candidate" {
		t.Fatalf("completion items = %#v", completion.Items)
	}
}

package conformance

import (
	"context"
	"strings"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

// Changing a caller-owned catalog slice after Compile must not replace or
// reorder the compiled exporter. Generation is not an ordinary application
// operation and does not admit middleware/handlers.
func TestShellCompletionCatalogSnapshotDetachedFromCallerAndDirectGenerationDoesNotRun(t *testing.T) {
	t.Parallel()
	generatorCalls, handlerCalls, middlewareCalls, providerCalls := 0, 0, 0, 0
	custom := cli.Shell.Custom("detached", func(g cli.ShellCompletionGeneration) (string, error) {
		generatorCalls++
		return "generated:" + g.TargetVersion, nil
	})
	providers := make([]cli.ShellCompletionProvider, 2, 4)
	providers[0], providers[1] = custom, cli.Shell.Fish
	definition := cli.Definition[struct{}]{
		Name:            "tool",
		ShellCompletion: cli.ShellCompletion{Shells: providers},
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			root.Subcommands.CommandsFrom(func(_ context.Context, _ *cli.CommandBatch[struct{}]) error {
				providerCalls++
				return nil
			})
		},
		Middleware: []cli.Middleware[struct{}]{func(ctx context.Context, _ *struct{}, next cli.MiddlewareNext) error {
			middlewareCalls++
			return next(ctx)
		}},
		Run: func(context.Context, *struct{}) error { handlerCalls++; return nil },
	}
	app := clitest.Compile(t, definition)
	if got := strings.Join(shellCompletionCatalogNames(t, app), ","); got != "detached,fish" {
		t.Fatalf("compiled catalog = %q, want detached,fish", got)
	}
	if generatorCalls != 0 || handlerCalls != 0 || middlewareCalls != 0 || providerCalls != 0 {
		t.Fatalf("Compile/Schema executed generator or application: generator=%d handler=%d middleware=%d provider=%d", generatorCalls, handlerCalls, middlewareCalls, providerCalls)
	}

	providers[0], providers[1] = cli.Shell.Zsh, cli.Shell.Bash
	// Growing the caller-owned slice is intentionally discarded; only the
	// compiled snapshot may determine the catalog.
	_ = append(providers, cli.Shell.Nushell)
	if got := strings.Join(shellCompletionCatalogNames(t, app), ","); got != "detached,fish" {
		t.Fatalf("catalog mutated through caller slice: %q", got)
	}
	result, err := app.ShellCompletionScript(custom)
	if err != nil || result != "generated:" {
		t.Fatalf("direct generation = (%q,%v), want retained custom generator", result, err)
	}
	if generatorCalls != 1 || handlerCalls != 0 || middlewareCalls != 0 || providerCalls != 0 {
		t.Fatalf("direct generation invoked Run pipeline or unexpected generator count: g=%d h=%d m=%d p=%d", generatorCalls, handlerCalls, middlewareCalls, providerCalls)
	}
	var output strings.Builder
	request := cli.RunRequest{Args: []string{"completion", "detached"}, Stdout: &output}
	if err := app.Run(t.Context(), request); err != nil {
		t.Fatalf("compiled exporter after caller mutation: %v", err)
	}
	if output.String() != "generated:" || generatorCalls != 2 || handlerCalls != 0 || middlewareCalls != 0 || providerCalls != 0 {
		t.Fatalf("exporter detached result=%q, callbacks g=%d h=%d m=%d", output.String(), generatorCalls, handlerCalls, middlewareCalls)
	}
	var unused strings.Builder
	runRequest := cli.RunRequest{Args: []string{"completion", "bash"}, Stdout: &unused}
	if err := app.Run(t.Context(), runRequest); err == nil {
		t.Fatal("compiled catalog acquired caller's replacement bash entry")
	}
	if generatorCalls != 2 || handlerCalls != 0 || middlewareCalls != 0 {
		t.Fatalf("rejected shell executed generator or business handler: g=%d h=%d m=%d", generatorCalls, handlerCalls, middlewareCalls)
	}
	// Invalid-shell provider demand is isolated in the independent failing
	// oracle below, so the valid-generation detachment witness remains usable.
}

// An unknown catalog shell is an input rejection, not an invitation to
// materialize application command providers before the frontend intrinsic
// decides whether to reject the provided shell token.
func TestShellCompletionInvalidCatalogShellDoesNotDemandCommandProvider(t *testing.T) {
	t.Parallel()
	providerCalls, handlerCalls, middlewareCalls := 0, 0, 0
	definition := cli.Definition[struct{}]{
		Name: "tool",
		ShellCompletion: cli.ShellCompletion{Shells: []cli.ShellCompletionProvider{
			cli.Shell.Fish,
		}},
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			root.Subcommands.CommandsFrom(func(_ context.Context, _ *cli.CommandBatch[struct{}]) error {
				providerCalls++
				return nil
			})
		},
		Middleware: []cli.Middleware[struct{}]{func(ctx context.Context, _ *struct{}, next cli.MiddlewareNext) error {
			middlewareCalls++
			return next(ctx)
		}},
		Run: func(context.Context, *struct{}) error { handlerCalls++; return nil },
	}
	app := clitest.Compile(t, definition)
	var output strings.Builder
	request := cli.RunRequest{Args: []string{"completion", "bash"}, Stdout: &output}
	err := app.Run(t.Context(), request)
	if err == nil {
		t.Fatal("unknown catalog shell was accepted")
	}
	clitest.Diagnostics(err).Require(t,
		clitest.DiagnosticsExactly(clitest.Diagnostic(cli.DiagnosticInvalidValue)),
	)
	if output.Len() != 0 || handlerCalls != 0 || middlewareCalls != 0 || providerCalls != 0 {
		t.Fatalf("rejected shell entered application business/provider demand: output=%q handler=%d middleware=%d provider=%d",
			output.String(), handlerCalls, middlewareCalls, providerCalls)
	}
}

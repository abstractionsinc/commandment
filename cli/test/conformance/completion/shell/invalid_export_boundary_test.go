package conformance

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

// Selected Run export is isolated from application namespace and provider
// demand. Inspection, Completion and the generated shell adapter remain
// ordinary consumers without that Run-only exemption, so the same failing
// provider is still visible to them exactly once.
func TestShellExportInvalidAndNoExemptionAcrossOperations(t *testing.T) { //nolint:tparallel // Subtests share mutable capture/counter state; parallel execution would race.
	t.Parallel()
	cause := errors.New("provider failed")
	providerCalls, handlerCalls, middlewareCalls := 0, 0, 0
	definition := cli.Definition[struct{}]{
		Name:            "tool",
		ShellCompletion: cli.ShellCompletion{Shells: []cli.ShellCompletionProvider{cli.Shell.Fish}},
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			root.Subcommands.Command(cli.Command[struct{}]{Name: "serve"})
			root.Subcommands.CommandsFrom(func(context.Context, *cli.CommandBatch[struct{}]) error {
				providerCalls++
				return cause
			})
		},
		Middleware: []cli.Middleware[struct{}]{func(ctx context.Context, _ *struct{}, next cli.MiddlewareNext) error {
			middlewareCalls++
			return next(ctx)
		}},
		Run: func(context.Context, *struct{}) error { handlerCalls++; return nil },
	}
	app := clitest.Compile(t, definition)
	want, err := app.ShellCompletionScript(cli.Shell.Fish)
	if err != nil {
		t.Fatal(err)
	}

	t.Run("selected export", func(t *testing.T) { //nolint:paralleltest // Shares mutable fixture state; parallel execution would race.
		providerCalls, handlerCalls, middlewareCalls = 0, 0, 0
		var output bytes.Buffer
		request := cli.RunRequest{Args: []string{"completion", "fish"}, Stdout: &output}
		err := app.Run(t.Context(), request)
		if err != nil || output.String() != want || providerCalls != 0 || handlerCalls != 0 || middlewareCalls != 0 {
			t.Fatalf("selected export: err=%v exact=%t provider=%d handler=%d middleware=%d", err, output.String() == want, providerCalls, handlerCalls, middlewareCalls)
		}
	})

	t.Run("invalid selected export", func(t *testing.T) { //nolint:paralleltest // Shares mutable fixture state; parallel execution would race.
		providerCalls, handlerCalls, middlewareCalls = 0, 0, 0
		var output bytes.Buffer
		request := cli.RunRequest{Args: []string{"completion", "not-a-shell"}, Stdout: &output}
		err := app.Run(t.Context(), request)
		diagnostics := cli.Diagnostics(err).Diagnostics
		if err == nil || output.Len() != 0 || providerCalls != 0 || handlerCalls != 0 || middlewareCalls != 0 ||
			len(diagnostics) != 1 || diagnostics[0].Code != cli.DiagnosticInvalidValue ||
			diagnostics[0].Subject != "<shell>" || len(diagnostics[0].CommandPath) != 1 ||
			diagnostics[0].CommandPath[0] != "completion" || diagnostics[0].Span == nil || len(diagnostics[0].Origins) == 0 {
			t.Fatalf("invalid selected export: err=%v output=%d provider=%d handler=%d middleware=%d diagnostics=%v", err, output.Len(), providerCalls, handlerCalls, middlewareCalls, diagnostics)
		}
	})

	t.Run("inspection is an ordinary consumer", func(t *testing.T) { //nolint:paralleltest // Shares mutable fixture state; parallel execution would race.
		providerCalls, handlerCalls, middlewareCalls = 0, 0, 0
		inspection, err := app.Inspect(t.Context(), cli.InspectionRequest{Args: []string{"completion", "not-a-shell"}})
		if !errors.Is(err, cause) || providerCalls != 1 || handlerCalls != 0 || middlewareCalls != 0 ||
			inspection.Status != cli.InspectionStatusRejected {
			t.Fatalf("Inspect: err=%v provider=%d handler=%d middleware=%d status=%v", err, providerCalls, handlerCalls, middlewareCalls, inspection.Status)
		}
	})

	t.Run("completion is an ordinary consumer", func(t *testing.T) { //nolint:paralleltest // Shares mutable fixture state; parallel execution would race.
		providerCalls, handlerCalls, middlewareCalls = 0, 0, 0
		request := cli.CompletionRequest{
			Args:   []string{"completion", ""},
			Cursor: cli.CompletionCursor{Argument: 1},
		}
		result, err := app.Complete(t.Context(), request)
		if !errors.Is(err, cause) || providerCalls != 1 || handlerCalls != 0 || middlewareCalls != 0 ||
			!result.Partial || result.Truncated || result.DiagnosticsTruncated {
			t.Fatalf("Complete shell: err=%v provider=%d handler=%d middleware=%d partial=%t", err, providerCalls, handlerCalls, middlewareCalls, result.Partial)
		}
		found := false
		for _, item := range result.Items {
			if item.Value == "fish" {
				found = true
			}
		}
		if !found {
			t.Fatalf("ordinary completion lost the finite exporter catalog: %+v", result.Items)
		}
	})

	t.Run("invalid completion token remains ordinary analysis", func(t *testing.T) { //nolint:paralleltest // Shares mutable fixture state; parallel execution would race.
		providerCalls, handlerCalls, middlewareCalls = 0, 0, 0
		request := cli.CompletionRequest{
			Args:   []string{"completion", "not-a-shell"},
			Cursor: cli.CompletionCursor{Argument: 1, Byte: len("not-a-shell")},
		}
		result, err := app.Complete(t.Context(), request)
		if !errors.Is(err, cause) || providerCalls != 1 || handlerCalls != 0 || middlewareCalls != 0 ||
			!result.Partial || len(result.Items) != 0 {
			t.Fatalf("Complete invalid shell: err=%v provider=%d handler=%d middleware=%d partial=%t items=%+v", err, providerCalls, handlerCalls, middlewareCalls, result.Partial, result.Items)
		}
	})
}

func TestShellCompletionAdapterInvalidExportUsesOrdinaryCompletion(t *testing.T) {
	t.Parallel()
	executable := buildAdapter(t)
	dir := t.TempDir()
	responsePath := filepath.Join(dir, "response")
	resultPath := filepath.Join(dir, "result.json")
	runAdapterCommand(t, executable, "export", responsePath, resultPath)
	// #nosec G304 -- Private temp path owned by this test.
	resultBytes, err := os.ReadFile(resultPath)
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		HasError        bool   `json:"has_error"`
		ErrorText       string `json:"error_text"`
		ProviderCalls   int    `json:"provider_calls"`
		HandlerCalls    int    `json:"handler_calls"`
		MiddlewareCalls int    `json:"middleware_calls"`
	}
	if err := json.Unmarshal(resultBytes, &got); err != nil {
		t.Fatalf("decode export facts: %v", err)
	}
	if got.HasError {
		t.Fatalf("RunFromProcess: %s", got.ErrorText)
	}
	if got.ProviderCalls != 1 || got.HandlerCalls != 0 || got.MiddlewareCalls != 0 {
		t.Fatalf("adapter calls = provider %d handler %d middleware %d, want one ordinary provider failure", got.ProviderCalls, got.HandlerCalls, got.MiddlewareCalls)
	}
	// #nosec G304 -- Private temp path owned by this test.
	wire, err := os.ReadFile(responsePath)
	if err != nil {
		t.Fatal(err)
	}
	var response struct {
		Failed bool `json:"failed"`
	}
	if err := json.Unmarshal(wire, &response); err != nil || !response.Failed {
		t.Fatalf("adapter response = %q err=%v, want semantic failure", wire, err)
	}
}

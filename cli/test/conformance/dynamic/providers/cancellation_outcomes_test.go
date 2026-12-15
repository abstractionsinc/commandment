package conformance

import (
	"context"
	"errors"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

// Cancellation before start, during the callback, and at publication remains
// distinct from an ordinary callback error, invalid successful output, and a
// panic. Each path retains its exact cause and publishes no staged prefix.
func TestProviderCancellationPhasesAndFailureKindsStayDistinct(t *testing.T) {
	t.Parallel()
	cause := errors.New("caller canceled the materialization")

	t.Run("before callback start", func(t *testing.T) {
		t.Parallel()
		ctx, cancel := context.WithCancelCause(t.Context())
		cancel(cause)
		calls := 0
		definition := cli.Definition[struct{}]{Name: "tool", Declare: func(root *cli.CommandBuilder[struct{}]) {
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[struct{}]) error {
				calls++
				batch.Command(cli.Command[struct{}]{Name: "staged"})
				return nil
			})
		}}
		app := clitest.Compile(t, definition)
		root := clitest.RootCommand()
		proof := clitest.Inspect(ctx, app, cli.InspectionRequest{})
		proof.Require(t,
			clitest.InspectionRejected(),
			clitest.FailsWith(clitest.DiagnosticsExactly(clitest.Diagnostic(cli.DiagnosticCommandProviderCancellation))),
			root.ProviderAt(0).Outcome(cli.CommandProviderOutcomeCanceled),
			root.ProviderAt(0).EntriesExactly(),
			root.Command("staged").ObservedDoesNotExist(),
		)
		_, err := proof.Inspection()
		if !errors.Is(err, cause) || errors.Is(err, context.Canceled) {
			t.Fatalf("Inspect() error = %v, want the exact custom cancellation cause", err)
		}
		if calls != 0 {
			t.Fatalf("callback calls = %d, want 0 before start", calls)
		}
	})

	t.Run("during callback", func(t *testing.T) {
		t.Parallel()
		ctx, cancel := context.WithCancelCause(t.Context())
		started := make(chan struct{})
		calls := 0
		definition := cli.Definition[struct{}]{Name: "tool", Declare: func(root *cli.CommandBuilder[struct{}]) {
			root.Subcommands.CommandsFrom(func(callbackCtx context.Context, batch *cli.CommandBatch[struct{}]) error {
				calls++
				batch.Command(cli.Command[struct{}]{Name: "staged"})
				close(started)
				<-callbackCtx.Done()
				return context.Cause(callbackCtx)
			})
		}}
		app := clitest.Compile(t, definition)
		root := clitest.RootCommand()
		result := make(chan clitest.InspectionResult, 1)
		go func() { result <- clitest.Inspect(ctx, app, cli.InspectionRequest{}) }()
		<-started
		cancel(cause)
		proof := <-result
		proof.Require(t,
			clitest.FailsWith(clitest.DiagnosticsExactly(clitest.Diagnostic(cli.DiagnosticCommandProviderCancellation))),
			root.ProviderAt(0).Outcome(cli.CommandProviderOutcomeCanceled),
			root.ProviderAt(0).EntriesExactly(),
			root.Command("staged").ObservedDoesNotExist(),
		)
		_, err := proof.Inspection()
		if !errors.Is(err, cause) || errors.Is(err, context.Canceled) {
			t.Fatalf("Inspect() error = %v, want the exact custom cancellation cause", err)
		}
		if calls != 1 {
			t.Fatalf("callback calls = %d, want 1", calls)
		}
	})

	t.Run("at publication", func(t *testing.T) {
		t.Parallel()
		ctx, cancel := context.WithCancelCause(t.Context())
		defer cancel(nil)
		calls := 0
		definition := cli.Definition[struct{}]{Name: "tool", Declare: func(root *cli.CommandBuilder[struct{}]) {
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[struct{}]) error {
				calls++
				batch.Command(cli.Command[struct{}]{Name: "candidate"})
				cancel(cause)
				return nil
			})
		}}
		app := clitest.Compile(t, definition)
		root := clitest.RootCommand()
		proof := clitest.Inspect(ctx, app, cli.InspectionRequest{})
		proof.Require(t,
			clitest.FailsWith(clitest.DiagnosticsExactly(clitest.Diagnostic(cli.DiagnosticCommandProviderCancellation))),
			root.ProviderAt(0).Outcome(cli.CommandProviderOutcomeCanceled),
			root.ProviderAt(0).EntriesExactly(),
			root.Command("candidate").ObservedDoesNotExist(),
		)
		_, err := proof.Inspection()
		if !errors.Is(err, cause) {
			t.Fatalf("Inspect() error = %v, want the publication cancellation cause", err)
		}
		if calls != 1 {
			t.Fatalf("callback calls = %d, want 1", calls)
		}
	})

	t.Run("ordinary callback error while canceled", func(t *testing.T) {
		t.Parallel()
		ctx, cancel := context.WithCancelCause(t.Context())
		defer cancel(nil)
		failure := errors.New("ordinary provider failure")
		calls := 0
		definition := cli.Definition[struct{}]{Name: "tool", Declare: func(root *cli.CommandBuilder[struct{}]) {
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[struct{}]) error {
				calls++
				batch.Command(cli.Command[struct{}]{Name: "discarded"})
				cancel(cause)
				return failure
			})
		}}
		app := clitest.Compile(t, definition)
		root := clitest.RootCommand()
		proof := clitest.Inspect(ctx, app, cli.InspectionRequest{})
		proof.Require(t,
			clitest.FailsWith(clitest.DiagnosticsExactly(clitest.Diagnostic(cli.DiagnosticCommandProviderFailure))),
			root.ProviderAt(0).Outcome(cli.CommandProviderOutcomeFailed),
			root.ProviderAt(0).EntriesExactly(),
			root.Command("discarded").ObservedDoesNotExist(),
		)
		_, err := proof.Inspection()
		if !errors.Is(err, failure) || !errors.Is(err, cause) {
			t.Fatalf("Inspect() error = %v, want callback failure and cancellation provenance", err)
		}
		if calls != 1 {
			t.Fatalf("callback calls = %d, want 1", calls)
		}
	})

	t.Run("invalid successful output", func(t *testing.T) {
		t.Parallel()
		calls := 0
		definition := cli.Definition[struct{}]{Name: "tool", Declare: func(root *cli.CommandBuilder[struct{}]) {
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[struct{}]) error {
				calls++
				batch.Command(cli.Command[struct{}]{Name: "served"})
				batch.Alias(cli.CommandPath{"served"}, cli.CommandAlias{Name: ""})
				return nil
			})
		}}
		app := clitest.Compile(t, definition)
		root := clitest.RootCommand()
		proof := clitest.Inspect(t.Context(), app, cli.InspectionRequest{})
		proof.Require(t,
			clitest.FailsWith(clitest.DiagnosticsExactly(clitest.Diagnostic(cli.DiagnosticInvalidCommandBatch))),
			root.ProviderAt(0).Outcome(cli.CommandProviderOutcomeInvalid),
			root.ProviderAt(0).EntriesExactly(),
			root.Command("served").ObservedDoesNotExist(),
		)
		_, err := proof.Inspection()
		if err == nil || errors.Is(err, context.Canceled) || errors.Is(err, cause) {
			t.Fatalf("Inspect() error = %v, want invalid batch without cancellation", err)
		}
		if calls != 1 {
			t.Fatalf("callback calls = %d, want 1", calls)
		}
	})
}

// A provider panic propagates unchanged and cannot publish a staged prefix.
func TestProviderPanicIsNotNormalized(t *testing.T) {
	t.Parallel()
	panicValue := errors.New("provider panic")
	var recovered any
	definition := cli.Definition[struct{}]{Name: "tool", ShellCompletion: cli.ShellCompletion{Disabled: true}, Declare: func(root *cli.CommandBuilder[struct{}]) {
		root.Subcommands.CommandsFrom(func(context.Context, *cli.CommandBatch[struct{}]) error {
			panic(panicValue)
		})
		root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[struct{}]) error {
			batch.Command(cli.Command[struct{}]{Name: "peer"})
			return nil
		})
	}}
	app := clitest.Compile(t, definition)
	func() {
		defer func() { recovered = recover() }()
		_, _ = app.Inspect(t.Context(), cli.InspectionRequest{})
	}()
	if recovered != panicValue { //nolint:err113,errorlint // Exact recovered panic payload identity is the proposition.
		t.Fatalf("recovered = %#v, want exact %#v", recovered, panicValue)
	}
	root := clitest.RootCommand()
	clitest.Schema(app).Require(t, clitest.CommandsExactly(root))
}

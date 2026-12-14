package clitest_test

import (
	"context"
	"errors"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

// A failing dynamic provider retains observed sibling facts but cannot close
// the unobserved command namespace. Both artifacts are genuinely CLI-produced.
func TestCommandCollectionClosureFromProviderObservation(t *testing.T) {
	t.Parallel()
	type config struct{}
	failure := errors.New("provider failed to complete command namespace")
	survivorCommand := cli.Command[config]{
		Name: "survivor",
	}
	provide := func(ctx context.Context, batch *cli.CommandBatch[config]) error {
		batch.Command(survivorCommand)
		return context.Cause(ctx)
	}
	fail := func(_ context.Context, batch *cli.CommandBatch[config]) error {
		discarded := cli.Command[config]{
			Name: "discarded",
		}
		batch.Command(discarded)
		return failure
	}
	definition := cli.Definition[config]{
		Name: "alienctl",
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Subcommands.CommandsFrom(provide)
			root.Subcommands.CommandsFrom(fail)
		},
	}
	app := clitest.Compile(t, definition)
	request := cli.InspectionRequest{
		Args: []string{"survivor"},
	}
	testCtx := t.Context()
	proof := clitest.Inspect(testCtx, app, request)
	inspection, err := proof.Inspection()
	if !errors.Is(err, failure) {
		t.Fatal("produced provider failure (check 1): !errors.Is(err, failure) = true, want false")
	}
	if len(inspection.CommandOrder) == 0 {
		t.Fatal("produced provider failure (check 2): len(inspection.CommandOrder) == 0 = true, want false")
	}

	rootID := inspection.CommandOrder[0]
	rootNode := inspection.Commands[rootID]
	if rootNode.NamespaceCompleteness != cli.CommandNamespaceIncomplete {
		t.Fatalf("produced root completeness = %v, want incomplete", rootNode.NamespaceCompleteness)
	}
	root := clitest.RootCommand()
	survivor := root.Command("survivor")
	expectations := []clitest.InspectionExpectation{
		clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticCommandProviderFailure).Present()),
		root.NamespaceCompleteness(cli.CommandNamespaceIncomplete),
		survivor.Exists(),
	}
	proof.Require(t, expectations...)
	// Command entries are owner-local retained facts; the failed child provider
	// does not clear the root's effective entry collection.
	proof.Require(t, clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticCommandProviderFailure).Present()), root.EntriesExactly(root.EntryAt(0)))
}

func TestCommandCollectionCompleteNamespace(t *testing.T) {
	t.Parallel()
	type config struct{}
	definition := cli.Definition[config]{
		Name: "alienctl",
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			survivor := cli.Command[config]{
				Name: "survivor",
			}
			root.Subcommands.Command(survivor)
		},
	}
	app := clitest.Compile(t, definition)
	ctx := t.Context()
	proof := clitest.Inspect(ctx, app, cli.InspectionRequest{})
	inspection, err := proof.Inspection()
	if err != nil {
		t.Fatal("produced closed namespace (check 1): err is non-nil, want nil")
	}
	if len(inspection.CommandOrder) == 0 {
		t.Fatal("produced closed namespace (check 2): len(inspection.CommandOrder) == 0 = true, want false")
	}

	root := clitest.RootCommand()
	survivor := root.Command("survivor")
	expectations := []clitest.InspectionExpectation{
		clitest.DiagnosticsExactly(),
		root.NamespaceCompleteness(cli.CommandNamespaceComplete),
		survivor.Exists(),
		root.Command("missing").DoesNotExist(),
		root.ChildrenExactly(survivor),
		clitest.CommandsExactly(root, survivor),
	}
	proof.Require(t, expectations...)
}

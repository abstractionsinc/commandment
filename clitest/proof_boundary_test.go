package clitest_test

import (
	"context"
	"errors"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestFailedProviderLeavesDefaultSelectionUnknown(t *testing.T) {
	t.Parallel()
	app := proofBoundaryProviderApplication(t)
	request := cli.InspectionRequest{}
	result := clitest.Inspect(t.Context(), app, request)
	inspection, err := result.Inspection()
	if err == nil || inspection.Truncated || len(inspection.CommandOrder) == 0 {
		t.Fatalf("want failed untruncated inspection with a root, got error %v, truncated %t, commands %d",
			err, inspection.Truncated, len(inspection.CommandOrder))
	}
	root := inspection.Commands[inspection.CommandOrder[0]]
	if root.NamespaceCompleteness != cli.CommandNamespaceIncomplete ||
		len(root.CommandDefaults) != 1 ||
		root.DefaultSelection.Outcome != cli.DefaultCommandSelectionUnknown {
		t.Fatalf("namespace %v, defaults %d, selection %v, want incomplete, one, unknown",
			root.NamespaceCompleteness, len(root.CommandDefaults), root.DefaultSelection.Outcome)
	}
	if _, exists := inspection.Values[cli.ValueID(77)]; exists {
		t.Fatal("unexpected observed value 77")
	}
	diagnostic := clitest.Diagnostic(cli.DiagnosticCommandProviderFailure).Present()
	result.Require(t, clitest.FailsWith(diagnostic))
}

func proofBoundaryProviderApplication(t *testing.T) cli.Application {
	t.Helper()
	type configuration struct{}
	definition := cli.Definition[configuration]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[configuration]) {
			leaf := cli.Command[configuration]{
				Name: "leaf",
			}
			root.Subcommands.Command(leaf).Default()
			provideCommands := func(context.Context, *cli.CommandBatch[configuration]) error {
				return errors.New("provider failed to resolve command namespace")
			}
			root.Subcommands.CommandsFrom(provideCommands)
		},
	}
	return clitest.Compile(t, definition)
}

func TestDefaultSelectionLocatorParity(t *testing.T) {
	t.Parallel()
	type configuration struct{}
	definition := cli.Definition[configuration]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[configuration]) {
			leaf := cli.Command[configuration]{
				Name: "leaf",
			}
			root.Subcommands.Command(leaf).Default()
		},
	}
	app := clitest.Compile(t, definition)
	ctx := t.Context()
	proof := clitest.Inspect(ctx, app, cli.InspectionRequest{})
	inspection, err := proof.Inspection()
	if err != nil {
		t.Fatal("expected completed default-command selection (check 1): err is non-nil, want nil")
	}
	if inspection.Status != cli.InspectionStatusReady {
		t.Fatalf("expected completed default-command selection (check 2): inspection.Status = %v, want %v", inspection.Status, cli.InspectionStatusReady)
	}

	root := inspection.Commands[inspection.Selection.Command.Root]
	if len(root.CommandDefaults) != 1 {
		t.Fatalf("expected one default: %+v", root)
	}
	byID := clitest.CommandDefaultByID(root.CommandDefaults[0]).Selected()
	byIndex := clitest.RootCommand().DefaultAt(0).Selected()
	proof.Require(t, byID, byIndex)
}

func TestProtectedCompletionIdentityIsNotLexicalEvidence(t *testing.T) {
	t.Parallel()
	proof := proofBoundarySensitiveCompletion(t)
	item := clitest.CompletionItemAt(0)
	exact := clitest.CompletionItemsExactly(item)
	sensitive := item.Sensitive()
	proof.Require(t, exact, sensitive)
	completion, err := proof.Completion()
	if err != nil {
		t.Fatal("sensitive completion request failed")
	}
	if len(completion.Items) != 1 {
		t.Fatalf("got %d completion items, want one redacted candidate", len(completion.Items))
	}
	if completion.Items[0].Value != "" {
		t.Fatal("sensitive candidate retained its spelling")
	}
}

func proofBoundarySensitiveCompletion(t *testing.T) clitest.CompletionResult {
	t.Helper()
	type configuration struct{ Path string }
	definition := cli.Definition[configuration]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[configuration]) {
			complete := func(context.Context, *configuration, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
				contribution := cli.CompletionContribution{
					Candidates: []cli.CompletionCandidate{
						{
							Value:     "prefix-secret",
							Sensitive: true,
						},
					},
				}
				return contribution, nil
			}
			root.Flags.String(&root.Config.Path).CompleteBy(complete).Long("path")
		},
	}
	app := clitest.Compile(t, definition)
	request := cli.CompletionRequest{
		Args: []string{"--path", "pre"},
		Cursor: cli.CompletionCursor{
			Argument: 1,
			Byte:     3,
		},
		Client: cli.CompletionClient{
			Match: cli.CompletionMatchOptions{
				Mode: cli.CompletionMatchModePrefix,
				Case: cli.CompletionCaseSensitive,
			},
		},
	}
	ctx := t.Context()
	return clitest.Complete(ctx, app, request)
}

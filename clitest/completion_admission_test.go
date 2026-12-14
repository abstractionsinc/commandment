package clitest_test

import (
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

// A rejected native Completion request establishes no admitted result product.
// Exact content collections and partiality markers cannot be proved from its
// zero artifact; only the retained failure report remains authoritative.
func TestRejectedCompletionRequestIsNotAnAdmittedProduct(t *testing.T) {
	t.Parallel()
	definition := cli.Definition[struct{}]{
		Name: "tool",
	}
	app := clitest.Compile(t, definition)
	ctx := t.Context()
	request := cli.CompletionRequest{
		Args: []string{"gr"},
		Cursor: cli.CompletionCursor{
			Argument: -1,
			Byte:     -1,
		},
	}
	proof := clitest.Complete(ctx, app, request)
	proof.Require(t, clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticInvalidCompletionRequest).Present()))

	// A genuine admitted empty result remains provable.
	emptyDefinition := cli.Definition[struct{}]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(builder *cli.CommandBuilder[struct{}]) {
			builder.Subcommands.Command(cli.Command[struct{}]{
				Name: "only",
			})
		},
	}
	emptyApp := clitest.Compile(t, emptyDefinition)
	admittedRequest := cli.CompletionRequest{
		Args: []string{"only", ""},
		Cursor: cli.CompletionCursor{
			Argument: 1,
		},
	}
	admitted := clitest.Complete(ctx, emptyApp, admittedRequest)
	completionExpectations := []clitest.CompletionExpectation{
		clitest.CompletionNotPartial(),
		clitest.CompletionNotTruncated(),
		clitest.CompletionItemsExactly(),
	}
	admitted.Require(t, completionExpectations...)
}

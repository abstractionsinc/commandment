package clitest_test

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

// A successful by-value Completion item resolution names the observed public
// item and keeps the caller's expected property.
func TestCompletionItemByValueUsesResolvedPublicIdentity(t *testing.T) {
	t.Parallel()

	single := completionByValueSingle(t)
	completionExpectations2 := []clitest.CompletionExpectation{
		clitest.CompletionItem("resolved-value-canary").Present(),
		clitest.CompletionItem("resolved-value-canary").DisplayText("Observed Display Canary"),
		clitest.CompletionItem("resolved-value-canary").Presentation("Observed Display Canary", "Observed Description Canary"),
	}
	single.Require(t, completionExpectations2...)
}

func completionByValueSingle(t *testing.T) clitest.CompletionResult {
	t.Helper()
	return completionByValueResult(t, []cli.CompletionCandidate{{
		Value:       "resolved-value-canary",
		DisplayText: "Observed Display Canary",
		Description: "Observed Description Canary",
	}}, nil, 0)
}

func completionByValueDuplicate(t *testing.T) clitest.CompletionResult {
	t.Helper()
	return completionByValueResult(t, []cli.CompletionCandidate{{
		Value:       "duplicate-value-canary",
		DisplayText: "First Display",
		GroupID:     "group",
	}, {
		Value:       "duplicate-value-canary",
		DisplayText: "Second Display",
		GroupID:     "group",
	}}, []cli.CompletionGroup{{
		ID:    "group",
		Label: "Group",
	}}, 0)
}

func completionByValueResult(t *testing.T, candidates []cli.CompletionCandidate, groups []cli.CompletionGroup, limit int) clitest.CompletionResult {
	t.Helper()
	type configuration struct{ Target string }
	definition := cli.Definition[configuration]{
		Name: "alienctl",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[configuration]) {
			complete := func(context.Context, *configuration, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
				contribution := cli.CompletionContribution{
					Candidates: candidates,
					Groups:     groups,
				}
				return contribution, nil
			}
			root.Flags.String(&root.Config.Target).CompleteBy(complete).Long("target")
		},
	}
	app := clitest.Compile(t, definition)
	request := cli.CompletionRequest{
		Args: []string{"--target", ""},
		Cursor: cli.CompletionCursor{
			Argument: 1,
		},
		Client: cli.CompletionClient{
			Capabilities: cli.CompletionClientCapabilities{
				Descriptions: true,
				Groups:       true,
			},
		},
		Limit: limit,
	}
	ctx := t.Context()
	return clitest.Complete(ctx, app, request)
}

package conformance

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

type approximateWindowConfig struct{ Value string }

func approximateWindowApp(t *testing.T, candidates ...cli.CompletionCandidate) cli.Application {
	t.Helper()
	type config = approximateWindowConfig
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Flags.String(&root.Config.Value).
				CompleteBy(func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
					return cli.CompletionContribution{Candidates: candidates}, nil
				}).
				Long("value")
		},
	}
	return clitest.Compile(t, definition)
}

func approximateWindowRequest(query string, options cli.CompletionMatchOptions) cli.CompletionRequest {
	return cli.CompletionRequest{
		Args:   []string{"--value", query},
		Cursor: cli.CompletionCursor{Argument: 1, Byte: len(query)},
		Client: cli.CompletionClient{
			Match:        options,
			Capabilities: cli.CompletionClientCapabilities{MatchRanges: true},
		},
	}
}

// Approximate completion admits exactly one insertion or deletion relative to
// the matched window. The observable window and edit count distinguish those
// branches from the equal-length transposition case.
func TestApproximateCompletionInsertionAndDeletionWindows(t *testing.T) {
	t.Parallel()

	candidate := cli.CompletionCandidate{Value: "alpha"}
	app := approximateWindowApp(t, candidate)
	options := cli.CompletionMatchOptions{
		Mode: cli.CompletionMatchModeApproximate,
		Case: cli.CompletionCaseSensitive,
	}
	tests := []struct {
		name         string
		query        string
		kind         cli.CompletionMatchKind
		edits        int
		ranges       []cli.CompletionRange
		noCandidates bool
	}{
		{
			name:   "single query deletion",
			query:  "alphax",
			kind:   cli.CompletionMatchKindApproximate,
			edits:  1,
			ranges: []cli.CompletionRange{{Start: 0, End: 5}},
		},
		{
			name:   "single substitution",
			query:  "alpHa",
			kind:   cli.CompletionMatchKindApproximate,
			edits:  1,
			ranges: []cli.CompletionRange{{Start: 0, End: 5}},
		},
		{
			name:         "two extra units exceed the window",
			query:        "alphaaa",
			noCandidates: true,
		},
		{
			name:         "case-sensitive control",
			query:        "ALPHA",
			noCandidates: true,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			item := clitest.CompletionItem("alpha")
			proof := clitest.Complete(t.Context(), app, approximateWindowRequest(test.query, options))
			if test.noCandidates {
				proof.Require(t, clitest.CompletionItemsExactly())
				return
			}
			proof.Require(t,
				clitest.CompletionItemsExactly(item),
				item.Match(test.kind),
				item.MatchField(cli.CompletionMatchFieldValue),
				item.MatchEdits(test.edits),
				item.MatchRangesExactly(test.ranges...),
			)
		})
	}
}

// A query with one omitted candidate unit is already an ordered subsequence,
// so fuzzy matching necessarily classifies it before the approximate window
// search can consider an insertion. This records that public precedence.
func TestApproximateInsertionShapedQueryIsFuzzy(t *testing.T) {
	t.Parallel()

	app := approximateWindowApp(t, cli.CompletionCandidate{Value: "axbc"})
	item := clitest.CompletionItem("axbc")
	options := cli.CompletionMatchOptions{
		Mode: cli.CompletionMatchModeApproximate,
		Case: cli.CompletionCaseSensitive,
	}
	clitest.Complete(t.Context(), app, approximateWindowRequest("abc", options)).
		Require(t,
			clitest.CompletionItemsExactly(item),
			item.Match(cli.CompletionMatchKindFuzzy),
			item.MatchEdits(0),
			item.MatchRangesExactly(
				cli.CompletionRange{Start: 0, End: 1},
				cli.CompletionRange{Start: 2, End: 4},
			),
		)
}

// Diacritic folding is a deliberate part of the comparison units, so a query
// with two unfolded differences only matches when the client requests folding.
func TestApproximateCompletionDiacriticControl(t *testing.T) {
	t.Parallel()

	candidate := "CrèmeBrûlée"
	query := "CremeBrulee"
	app := approximateWindowApp(t, cli.CompletionCandidate{Value: candidate})
	item := clitest.CompletionItem(candidate)
	exactDiacritics := cli.CompletionMatchOptions{
		Mode: cli.CompletionMatchModeApproximate,
		Case: cli.CompletionCaseSensitive,
	}
	clitest.Complete(t.Context(), app, approximateWindowRequest(query, exactDiacritics)).
		Require(t, clitest.CompletionItemsExactly())

	ignoreDiacritics := exactDiacritics
	ignoreDiacritics.IgnoreDiacritics = true
	clitest.Complete(t.Context(), app, approximateWindowRequest(query, ignoreDiacritics)).
		Require(t,
			clitest.CompletionItemsExactly(item),
			item.Match(cli.CompletionMatchKindExact),
			item.MatchField(cli.CompletionMatchFieldValue),
			item.MatchEdits(0),
			item.MatchRangesExactly(cli.CompletionRange{Start: 0, End: len(candidate)}),
		)
}

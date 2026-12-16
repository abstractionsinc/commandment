package benchmark

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clibench"
	"github.com/abstractionsinc/commandment/clitest"
)

func BenchmarkComplete(b *testing.B) {
	definition := cli.Definition[inputConfig]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[inputConfig]) {
			root.Subcommands.Command(cli.Command[inputConfig]{
				Name: "deploy",
			})
			root.Subcommands.Command(cli.Command[inputConfig]{
				Name: "status",
			})
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		b.Fatalf("Complete compile preflight: %v", err)
	}
	request := cli.CompletionRequest{
		Args: []string{""},
		Cursor: cli.CompletionCursor{
			Argument: 0,
		},
	}
	clitest.Complete(b.Context(), app, request).Require(b,
		clitest.CompletionItem("deploy").Present(),
		clitest.CompletionItem("status").Present(),
	)
	if b.Failed() {
		return
	}
	b.ReportAllocs()
	clibench.Complete(b, app, request)
}

func BenchmarkCompleteSelectedPath(b *testing.B) {
	for _, depth := range [...]int{1, 4, 16, 64} {
		definition := cli.Definition[inputConfig]{
			Name: "tool",
			Help: cli.HelpConfig{
				Disabled: true,
			},
			ShellCompletion: cli.ShellCompletion{
				Disabled: true,
			},
			Declare: func(root *cli.CommandBuilder[inputConfig]) {
				declareCompletionDepth(root, depth, 0)
			},
		}
		app, err := cli.Compile(definition)
		if err != nil {
			b.Fatalf("Complete selected-path compile: %v", err)
		}
		args := make([]string, 0, depth+1)
		for level := range depth {
			args = append(args, fmt.Sprintf("selected-%03d", level))
		}
		args = append(args, "")
		request := cli.CompletionRequest{
			Args: args,
			Cursor: cli.CompletionCursor{
				Argument: depth,
			},
		}
		proof := clitest.Complete(b.Context(), app, request)
		proof.Require(b, clitest.CompletionItemsExactly(clitest.CompletionItem("--target")))
		if b.Failed() {
			return
		}
		result, err := proof.Completion()
		if err != nil {
			b.Fatalf("Complete selected-path preflight: %v", err)
		}
		if len(result.Selection.Path) != depth+1 {
			b.Fatalf("Complete selected-path preflight: path=%d want=%d", len(result.Selection.Path), depth+1)
		}
		b.Run(fmt.Sprintf("Depth/N=%d", depth), func(b *testing.B) {
			b.ReportAllocs()
			clibench.Complete(b, app, request)
		})
	}
}

// BenchmarkCompleteUnrelatedSubtree holds the selected completion path fixed while unrelated command structure grows.
func BenchmarkCompleteUnrelatedSubtree(b *testing.B) {
	for _, unrelated := range [...]int{16, 64, 256, 1024} {
		definition := cli.Definition[inputConfig]{
			Name: "tool",
			Help: cli.HelpConfig{
				Disabled: true,
			},
			ShellCompletion: cli.ShellCompletion{
				Disabled: true,
			},
			Declare: func(root *cli.CommandBuilder[inputConfig]) {
				root.Subcommands.Command(cli.Command[inputConfig]{
					Name: "target",
				})
				root.Subcommands.Command(cli.Command[inputConfig]{
					Name: "bulk",
					Declare: func(bulk *cli.CommandBuilder[inputConfig]) {
						for index := range unrelated {
							bulk.Subcommands.Command(cli.Command[inputConfig]{
								Name: fmt.Sprintf("n%04d", index),
							})
						}
					},
				})
			},
		}
		app, err := cli.Compile(definition)
		if err != nil {
			b.Fatalf("Complete projection compile: %v", err)
		}
		request := cli.CompletionRequest{
			Args: []string{""},
			Cursor: cli.CompletionCursor{
				Argument: 0,
			},
			Client: cli.CompletionClient{
				Capabilities: cli.CompletionClientCapabilities{
					CandidateKinds: true,
				},
			},
		}
		clitest.Complete(b.Context(), app, request).Require(b,
			clitest.CompletionItemsExactly(
				clitest.CompletionItem("bulk"),
				clitest.CompletionItem("target"),
			),
		)
		if b.Failed() {
			return
		}
		b.Run(fmt.Sprintf("UnrelatedSubtree/N=%d", unrelated), func(b *testing.B) {
			b.ReportAllocs()
			clibench.Complete(b, app, request)
		})
	}
}

func declareCompletionDepth(parent *cli.CommandBuilder[inputConfig], depth, level int) {
	if level == depth {
		parent.Flags.Bool(&parent.Config.Target).Long("target")
		return
	}
	parent.Subcommands.Command(cli.Command[inputConfig]{
		Name: fmt.Sprintf("selected-%03d", level),
		Declare: func(child *cli.CommandBuilder[inputConfig]) {
			declareCompletionDepth(child, depth, level+1)
		},
	})
	parent.Subcommands.Command(cli.Command[inputConfig]{
		Name: fmt.Sprintf("sibling-%03d", level),
	})
}

// BenchmarkCompleteMatchingCandidates varies candidate cardinality independently for each public match mode.
func BenchmarkCompleteMatchingCandidates(b *testing.B) {
	const query = "aaaaaabc"
	for _, mode := range []cli.CompletionMatchMode{
		cli.CompletionMatchModePrefix,
		cli.CompletionMatchModeFuzzy,
		cli.CompletionMatchModeApproximate,
	} {
		for _, count := range [...]int{16, 64, 256, 1024, 4096} {
			candidates := completionCandidateCorpus(count, query, 32)
			app := completionCandidateApplication(b, candidates)
			request := completionCandidateRequest(query, mode, []cli.CompletionMatchField{cli.CompletionMatchFieldValue})
			preflightCompletionCandidateMatch(b, app, request, candidates[len(candidates)-1].Value)

			b.Run(fmt.Sprintf("%s/Candidates/N=%d", completionMatchModeName(mode), count), func(b *testing.B) {
				b.ReportAllocs()
				clibench.Complete(b, app, request)
			})
		}
	}
}

// BenchmarkCompleteMatchingTextLength holds candidate count fixed while query and candidate text lengths grow.
func BenchmarkCompleteMatchingTextLength(b *testing.B) {
	const candidates = 64
	for _, mode := range []cli.CompletionMatchMode{
		cli.CompletionMatchModeSubstring,
		cli.CompletionMatchModeFuzzy,
		cli.CompletionMatchModeApproximate,
	} {
		for _, queryBytes := range [...]int{4, 8, 16, 32, 64} {
			fieldBytes := 4 * queryBytes
			query, text := completionTextAdversary(mode, queryBytes, fieldBytes)
			corpus := make([]cli.CompletionCandidate, candidates)
			for index := range corpus {
				corpus[index] = cli.CompletionCandidate{
					Value: text,
				}
			}
			app := completionCandidateApplication(b, corpus)
			request := completionCandidateRequest(query, mode, []cli.CompletionMatchField{cli.CompletionMatchFieldValue})
			preflightCompletionItems(b, app, request, 0)

			b.Run(fmt.Sprintf("%s/QueryBytes=%d/FieldBytes=%d/Candidates=%d", completionMatchModeName(mode), queryBytes, fieldBytes, candidates), func(b *testing.B) {
				b.ReportAllocs()
				clibench.Complete(b, app, request)
			})
		}
	}
}

// BenchmarkCompleteMatchingFields isolates field-selection and search-term breadth at fixed candidate cardinality.
func BenchmarkCompleteMatchingFields(b *testing.B) {
	const (
		query      = "aaaaaabc"
		fieldBytes = 32
		candidates = 256
	)
	for _, layout := range completionFieldLayouts(query, fieldBytes) {
		corpus := make([]cli.CompletionCandidate, candidates)
		for index := range corpus {
			corpus[index] = cloneCompletionCandidate(layout.candidate)
		}
		app := completionCandidateApplication(b, corpus)
		request := completionCandidateRequest(query, cli.CompletionMatchModePrefix, layout.fields)
		preflightCompletionFieldLayout(b, app, request, layout)

		b.Run(layout.name, func(b *testing.B) {
			b.ReportAllocs()
			clibench.Complete(b, app, request)
		})
	}
}

// BenchmarkCompleteRanking varies candidate count, ranking mode, and result limit without timing fixture construction.
func BenchmarkCompleteRanking(b *testing.B) {
	for _, ranking := range []cli.CompletionRankingMode{
		cli.CompletionRankingModeSource,
		cli.CompletionRankingModeLexical,
		cli.CompletionRankingModeRelevance,
	} {
		for _, count := range [...]int{16, 64, 256, 1024, 4096} {
			candidates := completionRankingCandidates(count)
			app := completionCandidateApplication(b, candidates)
			for _, limit := range [...]int{0, 16} {
				request := completionCandidateRequest("", cli.CompletionMatchModeUnfiltered, nil)
				request.Client.Ranking = ranking
				request.Limit = limit
				want := count
				if limit != 0 && limit < want {
					want = limit
				}
				preflightCompletionRanking(b, app, request, candidates, ranking, want)

				b.Run(fmt.Sprintf("%s/Candidates/N=%d/Limit=%d", completionRankingModeName(ranking), count, limit), func(b *testing.B) {
					b.ReportAllocs()
					clibench.Complete(b, app, request)
				})
			}
		}
	}
}

func completionCandidateApplication(tb testing.TB, candidates []cli.CompletionCandidate) cli.Application {
	tb.Helper()
	definition := cli.Definition[inputConfig]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[inputConfig]) {
			root.Flags.String(&root.Config.Value).
				CompleteBy(func(context.Context, *inputConfig, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
					contribution := cli.CompletionContribution{
						Candidates: candidates,
					}
					return contribution, nil
				}).
				Long("value")
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		tb.Fatalf("completion matching compile: %v", err)
	}
	return app
}

func completionCandidateRequest(query string, mode cli.CompletionMatchMode, fields []cli.CompletionMatchField) cli.CompletionRequest {
	cursor := cli.CompletionCursor{
		Argument: 1,
		Byte:     len(query),
	}
	options := cli.CompletionMatchOptions{
		Mode:   mode,
		Case:   cli.CompletionCaseSensitive,
		Fields: append([]cli.CompletionMatchField(nil), fields...),
	}
	capabilities := cli.CompletionClientCapabilities{
		MatchRanges: true,
	}
	client := cli.CompletionClient{
		Match:        options,
		Capabilities: capabilities,
	}
	request := cli.CompletionRequest{
		Args:   []string{"--value", query},
		Cursor: cursor,
		Client: client,
	}
	return request
}

func preflightCompletionCandidateMatch(tb testing.TB, app cli.Application, request cli.CompletionRequest, expected string) {
	tb.Helper()
	proof := clitest.Complete(tb.Context(), app, request)
	proof.Require(tb,
		clitest.CompletionItemsExactly(clitest.CompletionItem(expected)),
		clitest.CompletionItemAt(0).Value(expected),
		clitest.CompletionItemAt(0).MatchField(cli.CompletionMatchFieldValue),
	)
}

func preflightCompletionRanking(tb testing.TB, app cli.Application, request cli.CompletionRequest, candidates []cli.CompletionCandidate, ranking cli.CompletionRankingMode, want int) {
	tb.Helper()
	proof := clitest.Complete(tb.Context(), app, request)
	proof.Require(tb)
	if tb.Failed() {
		return
	}
	completion, _ := proof.Completion()
	if len(completion.Items) != want {
		tb.Fatalf("Complete ranking preflight items=%d want=%d", len(completion.Items), want)
	}
	if want == 0 {
		return
	}
	expected := completionRankingFirstCandidate(candidates, ranking)
	proof.Require(tb,
		clitest.CompletionItemAt(0).Value(expected.Value),
		clitest.CompletionItemAt(0).Priority(expected.Priority),
		clitest.CompletionItemAt(0).SortText(expected.SortText),
	)
	if request.Limit != 0 && request.Limit < len(candidates) {
		proof.Require(tb, clitest.CompletionTruncated())
	}
}

func completionRankingFirstCandidate(candidates []cli.CompletionCandidate, ranking cli.CompletionRankingMode) cli.CompletionCandidate {
	best := candidates[0]
	for _, candidate := range candidates[1:] {
		if completionCandidatePrecedes(candidate, best, ranking) {
			best = candidate
		}
	}
	return best
}

func completionCandidatePrecedes(left, right cli.CompletionCandidate, ranking cli.CompletionRankingMode) bool {
	if ranking == cli.CompletionRankingModeSource {
		return false
	}
	if ranking == cli.CompletionRankingModeRelevance && left.Priority != right.Priority {
		return left.Priority > right.Priority
	}
	leftText := left.SortText
	if leftText == "" {
		leftText = left.Value
	}
	rightText := right.SortText
	if rightText == "" {
		rightText = right.Value
	}
	if leftText != rightText {
		return leftText < rightText
	}
	return left.Value < right.Value
}

func preflightCompletionItems(tb testing.TB, app cli.Application, request cli.CompletionRequest, want int) {
	tb.Helper()
	proof := clitest.Complete(tb.Context(), app, request)
	proof.Require(tb)
	if tb.Failed() {
		return
	}
	completion, _ := proof.Completion()
	if len(completion.Items) != want {
		tb.Fatalf("Complete preflight items=%d want=%d", len(completion.Items), want)
	}
}

func completionCandidateCorpus(count int, query string, fieldBytes int) []cli.CompletionCandidate {
	noMatch := strings.Repeat("a", fieldBytes)
	match := query + strings.Repeat("a", fieldBytes-len(query))
	candidates := make([]cli.CompletionCandidate, count)
	for index := range candidates {
		candidates[index] = cli.CompletionCandidate{
			Value: noMatch,
		}
	}
	candidates[len(candidates)-1] = cli.CompletionCandidate{
		Value: match,
	}
	return candidates
}

func completionTextAdversary(mode cli.CompletionMatchMode, queryBytes, fieldBytes int) (string, string) {
	text := strings.Repeat("a", fieldBytes)
	switch mode {
	case cli.CompletionMatchModeSubstring, cli.CompletionMatchModeApproximate:
		return strings.Repeat("a", queryBytes-2) + "bc", text
	case cli.CompletionMatchModeFuzzy:
		prefix := 4
		if prefix >= queryBytes {
			prefix = queryBytes - 1
		}
		return strings.Repeat("a", prefix) + "b" + strings.Repeat("a", queryBytes-prefix-1), text
	default:
		panic("unsupported completion match mode")
	}
}

type completionFieldLayout struct {
	name       string
	fields     []cli.CompletionMatchField
	candidate  cli.CompletionCandidate
	wantItems  int
	matchField cli.CompletionMatchField
}

func completionFieldLayouts(query string, fieldBytes int) []completionFieldLayout {
	noMatch := strings.Repeat("a", fieldBytes)
	match := query + strings.Repeat("a", fieldBytes-len(query))
	searchTerms := func(count int) []string {
		terms := make([]string, count)
		for index := range terms {
			digits := fieldBytes - len("miss-")
			terms[index] = fmt.Sprintf("miss-%0*d", digits, index)
		}
		if count != 0 {
			terms[count-1] = match
		}
		return terms
	}
	candidate := cli.CompletionCandidate{
		Value: match,
	}
	completionCandidate := cli.CompletionCandidate{
		Value:       noMatch,
		DisplayText: noMatch,
		SearchTerms: searchTerms(2),
	}
	returnedCandidate := cli.CompletionCandidate{
		Value:       noMatch,
		DisplayText: noMatch,
		Description: noMatch,
		Detail:      noMatch,
		SearchTerms: searchTerms(1),
	}
	completionCandidate2 := cli.CompletionCandidate{
		Value:       noMatch,
		SearchTerms: searchTerms(4),
	}
	completionCandidate3 := cli.CompletionCandidate{
		Value:       noMatch,
		SearchTerms: searchTerms(16),
	}
	completionCandidate4 := cli.CompletionCandidate{
		Value:       noMatch,
		SearchTerms: searchTerms(64),
	}
	completionCandidate5 := cli.CompletionCandidate{
		Value:       noMatch,
		DisplayText: noMatch,
	}
	return []completionFieldLayout{
		{
			name:       "ValueOnly",
			fields:     []cli.CompletionMatchField{cli.CompletionMatchFieldValue},
			candidate:  candidate,
			wantItems:  256,
			matchField: cli.CompletionMatchFieldValue,
		},
		{
			name:       "DefaultFields",
			candidate:  completionCandidate,
			wantItems:  256,
			matchField: cli.CompletionMatchFieldSearchTerm,
		},
		{
			name:       "ExplicitFields/Count=5",
			fields:     []cli.CompletionMatchField{cli.CompletionMatchFieldValue, cli.CompletionMatchFieldDisplayText, cli.CompletionMatchFieldDescription, cli.CompletionMatchFieldDetail, cli.CompletionMatchFieldSearchTerm},
			candidate:  returnedCandidate,
			wantItems:  256,
			matchField: cli.CompletionMatchFieldSearchTerm,
		},
		{
			name:      "SearchTerms/N=0",
			fields:    []cli.CompletionMatchField{cli.CompletionMatchFieldSearchTerm},
			candidate: cli.CompletionCandidate{},
		},
		{
			name:       "SearchTerms/N=4",
			fields:     []cli.CompletionMatchField{cli.CompletionMatchFieldSearchTerm},
			candidate:  completionCandidate2,
			wantItems:  256,
			matchField: cli.CompletionMatchFieldSearchTerm,
		},
		{
			name:       "SearchTerms/N=16",
			fields:     []cli.CompletionMatchField{cli.CompletionMatchFieldSearchTerm},
			candidate:  completionCandidate3,
			wantItems:  256,
			matchField: cli.CompletionMatchFieldSearchTerm,
		},
		{
			name:       "SearchTerms/N=64",
			fields:     []cli.CompletionMatchField{cli.CompletionMatchFieldSearchTerm},
			candidate:  completionCandidate4,
			wantItems:  256,
			matchField: cli.CompletionMatchFieldSearchTerm,
		},
		{
			name:      "DuplicateValueDisplay",
			fields:    []cli.CompletionMatchField{cli.CompletionMatchFieldValue, cli.CompletionMatchFieldDisplayText},
			candidate: completionCandidate5,
		},
	}
}

func preflightCompletionFieldLayout(tb testing.TB, app cli.Application, request cli.CompletionRequest, layout completionFieldLayout) {
	tb.Helper()
	proof := clitest.Complete(tb.Context(), app, request)
	proof.Require(tb)
	if tb.Failed() {
		return
	}
	completion, _ := proof.Completion()
	if len(completion.Items) != layout.wantItems {
		tb.Fatalf("Complete field-layout preflight items=%d want=%d", len(completion.Items), layout.wantItems)
	}
	if layout.wantItems == 0 {
		return
	}
	proof.Require(tb,
		clitest.CompletionItemAt(0).Value(layout.candidate.Value),
		clitest.CompletionItemAt(0).MatchField(layout.matchField),
	)
}

func cloneCompletionCandidate(candidate cli.CompletionCandidate) cli.CompletionCandidate {
	candidate.SearchTerms = append([]string(nil), candidate.SearchTerms...)
	return candidate
}

func completionRankingCandidates(count int) []cli.CompletionCandidate {
	candidates := make([]cli.CompletionCandidate, count)
	half := count / 2
	for index := range candidates {
		base := index % half
		sortIndex := (base * 37) % half
		valueIndex := (base * 53) % half
		sortText := fmt.Sprintf("sort-%05d", sortIndex)
		if base%4 == 0 {
			sortText = ""
		}
		candidates[index] = cli.CompletionCandidate{
			Value:    fmt.Sprintf("value-%05d-%05d", valueIndex, index),
			SortText: sortText,
			Priority: base % 7,
			Kind:     cli.CompletionCandidateValue,
		}
	}
	return candidates
}

func completionMatchModeName(mode cli.CompletionMatchMode) string {
	switch mode {
	case cli.CompletionMatchModePrefix:
		return "Prefix"
	case cli.CompletionMatchModeSubstring:
		return "Substring"
	case cli.CompletionMatchModeFuzzy:
		return "Fuzzy"
	case cli.CompletionMatchModeApproximate:
		return "Approximate"
	default:
		return fmt.Sprintf("Mode-%d", mode)
	}
}

func completionRankingModeName(mode cli.CompletionRankingMode) string {
	switch mode {
	case cli.CompletionRankingModeSource:
		return "Source"
	case cli.CompletionRankingModeLexical:
		return "Lexical"
	case cli.CompletionRankingModeRelevance:
		return "Relevance"
	default:
		return fmt.Sprintf("Ranking-%d", mode)
	}
}

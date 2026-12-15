package conformance

import (
	"context"
	"fmt"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
)

type rankingExpectation struct {
	Value  string
	Target int
}

func completionRankingShape(result cli.Completion) string {
	var shape strings.Builder
	fmt.Fprintf(&shape, "locale=%q partial=%t truncated=%t diagnosticsTruncated=%t algorithm=%q targets=%d items=%d native=%d diagnostics=%d delegation=%t replace=%+v\n",
		result.Locale, result.Partial, result.Truncated, result.DiagnosticsTruncated, result.RankingAlgorithm,
		len(result.Targets), len(result.Items), len(result.NativeRequests), len(result.Diagnostics), result.Delegation != nil, result.Replace)
	for _, target := range result.Targets {
		fmt.Fprintf(&shape, "target=%+v\n", target)
	}
	for _, item := range result.Items {
		fmt.Fprintf(&shape, "item=%+v\n", item)
	}
	for _, request := range result.NativeRequests {
		fmt.Fprintf(&shape, "native=%+v\n", request)
	}
	for _, diagnostic := range result.Diagnostics {
		fmt.Fprintf(&shape, "diagnostic=%s\n", diagnostic.Code)
	}
	return shape.String()
}

// Equivalent requests produce one deterministic target-qualified shape across
// every declared ranking mode, with ties, identical candidate text, a native
// fallback target and limited or unlimited output.
func TestCompletionCrossTargetRankingDeterminism(t *testing.T) {
	t.Parallel()
	type config struct{ First, Second, Native, Domain string }
	var callbackOrder atomic.Int32
	callback := func(candidates []cli.CompletionCandidate) cli.ValueCompleter[config] {
		return func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
			// Vary scheduling without changing declared inputs. Ranking must
			// not depend on the order in which goroutines regain control.
			order := callbackOrder.Add(1)
			for range order % 5 {
				runtime.Gosched()
			}
			return cli.CompletionContribution{Candidates: candidates}, nil
		}
	}
	definition := cli.Definition[config]{
		Name:            "tool",
		Help:            cli.HelpConfig{Disabled: true},
		ShellCompletion: cli.ShellCompletion{Disabled: true},
		Declare: func(root *cli.CommandBuilder[config]) {
			first := root.Values.String(&root.Config.First)
			second := root.Values.String(&root.Config.Second)
			native := root.Values.String(&root.Config.Native)
			language := cli.Value.Domain(cli.Value.Assign[string](), func(domain *cli.ValueDomainBuilder[string]) {
				domain.Value("same", "same")
				domain.Value("alpha", "alpha")
			})
			domain := root.Values.Value(&root.Config.Domain, language)

			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
				form.ValueFor(first, "first").CompleteBy(callback([]cli.CompletionCandidate{
					{Value: "same", Priority: 1},
					{Value: "zulu", Priority: 5},
				}))
			})
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
				form.ValueFor(second, "second").CompleteBy(callback([]cli.CompletionCandidate{
					{Value: "same", Priority: 9},
					{Value: "abbravo", Priority: 3},
				}))
			})
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
				form.ValueFor(native, "native").
					CompleteBy(func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
						return cli.CompletionContribution{}, nil
					}).
					FallbackTo(cli.CompletionNativeFiles)
			})
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
				form.ValueFor(domain, "domain")
			})
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatal(err)
	}

	expected := map[cli.CompletionRankingMode][]rankingExpectation{
		cli.CompletionRankingModeRelevance: {
			{Value: "same", Target: 1},
			{Value: "zulu", Target: 0},
			{Value: "abbravo", Target: 1},
			{Value: "same", Target: 0},
			{Value: "alpha", Target: 3},
			{Value: "same", Target: 3},
		},
		cli.CompletionRankingModeSource: {
			{Value: "same", Target: 0},
			{Value: "zulu", Target: 0},
			{Value: "same", Target: 1},
			{Value: "abbravo", Target: 1},
			{Value: "same", Target: 3},
			{Value: "alpha", Target: 3},
		},
		cli.CompletionRankingModeLexical: {
			{Value: "abbravo", Target: 1},
			{Value: "alpha", Target: 3},
			{Value: "same", Target: 0},
			{Value: "same", Target: 1},
			{Value: "same", Target: 3},
			{Value: "zulu", Target: 0},
		},
		cli.CompletionRankingModeUnranked: {
			{Value: "same", Target: 0},
			{Value: "zulu", Target: 0},
			{Value: "same", Target: 1},
			{Value: "abbravo", Target: 1},
			{Value: "same", Target: 3},
			{Value: "alpha", Target: 3},
		},
	}

	modeNames := map[cli.CompletionRankingMode]string{
		cli.CompletionRankingModeRelevance: "relevance",
		cli.CompletionRankingModeSource:    "source",
		cli.CompletionRankingModeLexical:   "lexical",
		cli.CompletionRankingModeUnranked:  "unranked",
	}
	for _, mode := range []cli.CompletionRankingMode{
		cli.CompletionRankingModeRelevance,
		cli.CompletionRankingModeSource,
		cli.CompletionRankingModeLexical,
		cli.CompletionRankingModeUnranked,
	} {
		for _, limit := range []int{0, 1, 2} {
			name := fmt.Sprintf("%s/limit-%d", modeNames[mode], limit)
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				want := expected[mode]
				if limit > 0 {
					want = want[:min(limit, len(want))]
				}
				request := cli.CompletionRequest{
					Args:   []string{""},
					Cursor: cli.CompletionCursor{Argument: 0},
					Limit:  limit,
					Client: cli.CompletionClient{
						Ranking: mode,
						Capabilities: cli.CompletionClientCapabilities{
							Native: cli.CompletionNativeCapabilities{Files: true},
						},
					},
				}
				var baseline string
				for iteration := range 16 {
					result, err := app.Complete(t.Context(), request)
					if err != nil {
						t.Fatalf("Complete() iteration %d: %v", iteration, err)
					}
					shape := completionRankingShape(result)
					if iteration == 0 {
						baseline = shape
					} else if shape != baseline {
						t.Fatalf("iteration %d shape differs from baseline:\n%s\nwant:\n%s", iteration, shape, baseline)
					}
					if result.Partial || len(result.Diagnostics) != 0 || result.DiagnosticsTruncated || result.Delegation != nil ||
						result.Replace != (cli.CompletionSpan{Argument: 0, Start: 0, End: 0}) {
						t.Fatalf("result composition = partial %t diagnostics %v/%t delegation %v replace %+v",
							result.Partial, result.Diagnostics, result.DiagnosticsTruncated, result.Delegation, result.Replace)
					}
					if mode == cli.CompletionRankingModeRelevance {
						if result.RankingAlgorithm != cli.CompletionRankingAlgorithmRelevance {
							t.Fatalf("ranking algorithm = %q", result.RankingAlgorithm)
						}
					} else if result.RankingAlgorithm != cli.CompletionRankingAlgorithmUnknown {
						t.Fatalf("mode %d named algorithm %q", mode, result.RankingAlgorithm)
					}
					if len(result.Targets) != 4 {
						t.Fatalf("targets = %+v", result.Targets)
					}
					for index, targetName := range []string{"first", "second", "native", "domain"} {
						if result.Targets[index].Name != targetName {
							t.Fatalf("target %d name = %q, want %q", index, result.Targets[index].Name, targetName)
						}
					}
					if len(result.NativeRequests) != 1 {
						t.Fatalf("native requests = %+v", result.NativeRequests)
					}
					nativeRequest := result.NativeRequests[0]
					if nativeRequest.Kind != cli.CompletionNativeFiles || nativeRequest.Mode != cli.CompletionNativeOnNoMatch || nativeRequest.TargetIndex != 2 {
						t.Fatalf("native request = %+v", nativeRequest)
					}
					got := make([]rankingExpectation, len(result.Items))
					for index, item := range result.Items {
						if len(item.TargetIndexes) != 1 {
							t.Fatalf("item %q target indexes = %v", item.Value, item.TargetIndexes)
						}
						got[index] = rankingExpectation{Value: item.Value, Target: item.TargetIndexes[0]}
					}
					if !slices.Equal(got, want) {
						t.Fatalf("items = %v, want %v", got, want)
					}
					if result.Truncated != (limit > 0 && limit < len(expected[mode])) {
						t.Fatalf("truncated = %t for limit %d", result.Truncated, limit)
					}
					same := 0
					for _, item := range result.Items {
						if item.Value == "same" {
							same++
						}
					}
					if limit == 0 && same != 3 {
						t.Fatalf("identical candidate text was deduplicated: %+v", result.Items)
					}
				}
			})
		}
	}
}

package conformance

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
)

// Domain candidates are committed before callback admission and evaluation.
// A rejected callback draft cannot erase them or bypass result finalization.
func TestCompletionCommittedCandidatesOnFailure(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name    string
		phase   string
		dynamic bool
		ranking cli.CompletionRankingMode
		limit   int
		want    []string
	}{
		{name: "success lexical", ranking: cli.CompletionRankingModeLexical, limit: 1, want: []string{"abravo"}},
		{name: "callback failure lexical", phase: "error", ranking: cli.CompletionRankingModeLexical, limit: 1, want: []string{"abravo"}},
		{
			name:    "filtered invalid draft lexical",
			phase:   "filtered-invalid",
			ranking: cli.CompletionRankingModeLexical,
			limit:   1,
			want:    []string{"abravo"},
		},
		{name: "invalid draft lexical", phase: "invalid", ranking: cli.CompletionRankingModeLexical, limit: 1, want: []string{"abravo"}},
		{name: "blocked dependency lexical", phase: "blocked", ranking: cli.CompletionRankingModeLexical, limit: 1, want: []string{"abravo"}},
		{name: "dynamic failure source", phase: "error", dynamic: true, ranking: cli.CompletionRankingModeSource, limit: 2, want: []string{"azulu", "alpha"}},
		{name: "dynamic invalid unranked", phase: "invalid", dynamic: true, ranking: cli.CompletionRankingModeUnranked, limit: 3, want: []string{"azulu", "alpha", "abravo"}},
		{name: "failure unlimited relevance", phase: "error", ranking: cli.CompletionRankingModeRelevance, want: []string{"abravo", "alpha", "azulu"}},
		{name: "failed supply static domain", phase: "supply", ranking: cli.CompletionRankingModeLexical, limit: 1, want: []string{"abravo"}},
		{name: "blocked spare capacity", phase: "blocked", dynamic: true, ranking: cli.CompletionRankingModeLexical, limit: 4, want: []string{"abravo", "alpha", "azulu"}},
	}
	for _, flag := range []bool{false, true} {
		route := "argument"
		if flag {
			route = "flag"
		}
		for _, test := range cases {
			t.Run(route+"/"+test.name, func(t *testing.T) {
				t.Parallel()
				type config struct{ Prior, Target string }
				cause := errors.New("callback failed")
				calls, demands := 0, 0
				entries := func(domain *cli.ValueDomainBuilder[string]) {
					domain.Value("azulu", "azulu")
					domain.Value("alpha", "alpha")
					domain.Value("abravo", "abravo")
				}
				callback := func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
					calls++
					contribution := cli.CompletionContribution{}
					if test.phase == "error" || test.phase == "invalid" {
						contribution.Candidates = []cli.CompletionCandidate{{Value: "abort-draft"}}
					}
					if test.phase == "filtered-invalid" {
						contribution.Candidates = []cli.CompletionCandidate{{
							Value: "other",
							Kind:  "invalid-kind",
						}}
					}
					if test.phase == "invalid" {
						contribution.Spacing = cli.CompletionSpacing(255)
					}
					if test.phase == "error" {
						return contribution, cause
					}
					return contribution, nil
				}
				definition := cli.Definition[config]{Name: "tool", Help: cli.HelpConfig{Disabled: true}, Declare: func(root *cli.CommandBuilder[config]) {
					prior := root.Values.String(&root.Config.Prior)
					root.Flags.ValueFor(prior).Long("prior")
					language := cli.Value.Domain(cli.Value.Assign[string](), entries)
					if test.dynamic {
						provider := func(_ context.Context, _ *config, _ cli.Dependencies, domain *cli.ValueDomainBuilder[string]) error {
							demands++
							entries(domain)
							return nil
						}
						language = root.Values.Domain(provider)
					}
					target := root.Values.Value(&root.Config.Target, language)
					if flag {
						builder := root.Flags.ValueFor(target).CompleteBy(callback)
						if test.phase == "blocked" {
							builder.From(prior)
						}
						builder.Long("target")
					} else {
						root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
							builder := form.ValueFor(target, "target").CompleteBy(callback)
							if test.phase == "blocked" {
								builder.From(prior)
							}
						})
					}
				}}
				app, err := cli.Compile(definition)
				if err != nil {
					t.Fatal(err)
				}
				args := []string{"a"}
				if flag {
					args = []string{"--target", "a"}
				}
				request := cli.CompletionRequest{Args: args, Cursor: cli.CompletionCursor{Argument: len(args) - 1, Byte: 1}, Limit: test.limit, Client: cli.CompletionClient{Ranking: test.ranking, Match: cli.CompletionMatchOptions{Mode: cli.CompletionMatchModePrefix}}}
				if test.phase == "supply" {
					supply := func(context.Context, *cli.DefaultSupply[config]) error { return cause }
					request.Defaults = []cli.DefaultProvider{cli.DefaultsFor(supply)}
				}
				result, err := app.Complete(t.Context(), request)
				wantKind := cli.CompletionTargetArgument
				if flag {
					wantKind = cli.CompletionTargetFlagValue
				}
				wantIndex := -1
				for index, target := range result.Targets {
					if target.Kind == wantKind && target.ValueID != 0 {
						if wantIndex != -1 {
							t.Fatal("multiple semantic targets")
						}
						wantIndex = index
					}
				}
				if wantIndex == -1 {
					t.Fatal("missing semantic target")
				}
				var got []string
				for _, item := range result.Items {
					got = append(got, item.Value)
					if item.Declaration.Kind != cli.DeclarationKindValueDomainEntry || item.Declaration.ValueDomainEntry == 0 || !slices.Equal(item.TargetIndexes, []int{wantIndex}) {
						t.Errorf("item lost domain or target identity: %+v", item)
					}
				}
				// All three entries match; lexical order is abravo, alpha, azulu.
				want := test.want
				if !slices.Equal(got, want) || result.Truncated != (test.limit > 0 && test.limit < 3) {
					t.Errorf("items=%v truncated=%t, want %v", got, result.Truncated, want)
				}
				if result.Replace != (cli.CompletionSpan{Argument: len(args) - 1, Start: 0, End: 1}) || len(result.NativeRequests) != 0 || result.Delegation != nil {
					t.Errorf("result custody: %+v", result)
				}
				failed := test.phase != ""
				wantCalls := 1
				if test.phase == "blocked" || test.phase == "supply" {
					wantCalls = 0
				}
				wantDemands := 0
				if test.dynamic {
					wantDemands = 1
				}
				if calls != wantCalls || demands != wantDemands || result.Partial != failed || (err != nil) != failed || errors.Is(err, cause) != (test.phase == "error" || test.phase == "supply") {
					t.Errorf("calls=%d demands=%d partial=%t error=%v", calls, demands, result.Partial, err)
				}
				if result.DiagnosticsTruncated {
					t.Error("unexpected diagnostic omission")
				}
				if failed {
					report := cli.Diagnostics(err)
					if len(report.Diagnostics) != 1 || len(result.Diagnostics) != 1 || report.Truncated {
						t.Errorf("failure report=%+v result diagnostics=%v", report, result.Diagnostics)
					}
				}
			})
		}
	}
}

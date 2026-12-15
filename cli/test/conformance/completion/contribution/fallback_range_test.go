package conformance

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
)

// A first producer owns the original byte range even if a later high-priority
// incompatible producer would win ranking. Domain fallback depends on admission
// before result limiting. Actual operational failures survive that fold.
func TestRangeRankingFallback(t *testing.T) {
	t.Parallel()
	type config struct{ A, B, C, D string }
	for _, limit := range []int{0, 1, 2} {
		for _, ranking := range []cli.CompletionRankingMode{cli.CompletionRankingModeSource, cli.CompletionRankingModeRelevance} {
			t.Run(fmt.Sprintf("limit=%d/rank=%d", limit, ranking), func(t *testing.T) {
				t.Parallel()
				var calls []string
				cause := errors.New("independent completion callback failure")
				definition := cli.Definition[config]{Name: "tool", Help: cli.HelpConfig{Disabled: true}, ShellCompletion: cli.ShellCompletion{Disabled: true}, Declare: func(r *cli.CommandBuilder[config]) {
					a := r.Values.String(&r.Config.A)
					b := r.Values.Value(&r.Config.B, cli.Value.Domain(cli.Value.Assign[string](), func(d *cli.ValueDomainBuilder[string]) { d.Value("pre-domain", "pre-domain") }))
					c := r.Values.String(&r.Config.C)
					d := r.Values.String(&r.Config.D)
					r.Arguments.Form(func(f *cli.ArgumentFormBuilder[config]) {
						f.ValueFor(a, "first").CompleteBy(func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
							calls = append(calls, "first")
							return cli.CompletionContribution{Replace: &cli.CompletionRange{Start: 1, End: 3}, Candidates: []cli.CompletionCandidate{{Value: "pre-first", Priority: 1}}}, nil
						})
					})
					r.Arguments.Form(func(f *cli.ArgumentFormBuilder[config]) {
						f.ValueFor(b, "domain").CompleteBy(func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
							calls = append(calls, "fallback")
							return cli.CompletionContribution{Replace: &cli.CompletionRange{Start: 1, End: 3}, Candidates: []cli.CompletionCandidate{{Value: "pre-fallback", Priority: 2, FallbackOnly: true}}}, nil
						})
					})
					r.Arguments.Form(func(f *cli.ArgumentFormBuilder[config]) {
						f.ValueFor(c, "conflict").CompleteBy(func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
							calls = append(calls, "conflict")
							return cli.CompletionContribution{Candidates: []cli.CompletionCandidate{{Value: "pre-conflict", Priority: 100}}, Truncated: true, RefreshOnInput: true}, nil
						})
					})
					r.Arguments.Form(func(f *cli.ArgumentFormBuilder[config]) {
						f.ValueFor(d, "failure").CompleteBy(func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
							calls = append(calls, "failure")
							return cli.CompletionContribution{Candidates: []cli.CompletionCandidate{{Value: "pre-uncommitted", Priority: 200}}}, cause
						})
					})
				}}
				app, err := cli.Compile(definition)
				if err != nil {
					t.Fatalf("fixture: %v %+v", err, cli.Diagnostics(err))
				}
				request := cli.CompletionRequest{Args: []string{"pre"}, Cursor: cli.CompletionCursor{Argument: 0, Byte: 3}, Limit: limit, Client: cli.CompletionClient{Ranking: ranking, Match: cli.CompletionMatchOptions{Mode: cli.CompletionMatchModePrefix}, Capabilities: cli.CompletionClientCapabilities{RefreshOnInput: true}}}
				got, err := app.Complete(t.Context(), request)
				if !slices.Equal(calls, []string{"first", "fallback", "conflict", "failure"}) {
					t.Errorf("calls=%v", calls)
				}
				want := []string{"pre-first", "pre-fallback"}
				if ranking == cli.CompletionRankingModeRelevance {
					want = []string{"pre-fallback", "pre-first"}
				}
				if limit == 1 {
					want = want[:1]
				}
				var values []string
				for _, item := range got.Items {
					values = append(values, item.Value)
					wantTarget := 0
					if item.Value == "pre-fallback" {
						wantTarget = 1
					}
					if !slices.Equal(item.TargetIndexes, []int{wantTarget}) {
						t.Errorf("target=%v item=%s", item.TargetIndexes, item.Value)
					}
				}
				if !slices.Equal(values, want) {
					t.Errorf("values=%v want=%v", values, want)
				}
				var codes []cli.DiagnosticCode
				for _, d := range got.Diagnostics {
					codes = append(codes, d.Code)
				}
				if !errors.Is(err, cause) || !got.Partial || got.Truncated != (limit == 1) || got.RefreshOnInput || got.DiagnosticsTruncated || got.Replace != (cli.CompletionSpan{Argument: 0, Start: 1, End: 3}) || !slices.Equal(codes, []cli.DiagnosticCode{cli.DiagnosticInvalidCompletionContribution, cli.DiagnosticInvalidCompletionContribution, cli.DiagnosticCompletionFailure}) {
					t.Errorf("result=%+v err=%v", got, err)
				}
				// Apply the shared span rather than treating a candidate string
				// alone as a complete edit. Prefix p must survive each edit.
				for _, item := range got.Items {
					if edit := "pre"[:got.Replace.Start] + item.Value + "pre"[got.Replace.End:]; edit != "p"+item.Value {
						t.Errorf("edit=%q", edit)
					}
				}
			})
		}
	}
}

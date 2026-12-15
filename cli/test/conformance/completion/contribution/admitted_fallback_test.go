package conformance

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
)

// The domain is matched but its default spacing is incompatible with an
// already admitted explicit native policy. A rejected producer cannot exercise
// ordinary-match authority over the independent callback of that same target.
func TestAdmittedFallback(t *testing.T) {
	t.Parallel()
	for _, native := range []bool{false, true} {
		for _, dynamic := range []bool{false, true} {
			for _, fallback := range []string{"semantic", "native"} {
				t.Run(fmt.Sprintf("native=%t/dynamic=%t/%s", native, dynamic, fallback), func(t *testing.T) {
					t.Parallel()
					type config struct{ A, B, C, D string }
					var calls []string
					definition := cli.Definition[config]{Name: "tool", Help: cli.HelpConfig{Disabled: true}, ShellCompletion: cli.ShellCompletion{Disabled: true}, Declare: func(r *cli.CommandBuilder[config]) {
						a := r.Values.String(&r.Config.A)
						entries := func(b *cli.ValueDomainBuilder[string]) { b.Value("pre-domain", "pre-domain") }
						language := cli.Value.Domain(cli.Value.Assign[string](), entries)
						if dynamic {
							language = r.Values.Domain(func(_ context.Context, _ *config, _ cli.Dependencies, b *cli.ValueDomainBuilder[string]) error {
								calls = append(calls, "domain")
								entries(b)
								return nil
							})
						}
						b := r.Values.Value(&r.Config.B, language)
						c := r.Values.String(&r.Config.C)
						d := r.Values.String(&r.Config.D)
						r.Arguments.Form(func(f *cli.ArgumentFormBuilder[config]) {
							f.ValueFor(a, "a").CompleteBy(func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
								calls = append(calls, "a")
								out := cli.CompletionContribution{Spacing: cli.CompletionSpacingNoSpace, Candidates: []cli.CompletionCandidate{{Value: "pre-first"}}}
								if native {
									out.Native = &cli.CompletionNativeIntent{Kind: cli.CompletionNativeFiles, Mode: cli.CompletionNativeAlways}
								}
								return out, nil
							})
						})
						r.Arguments.Form(func(f *cli.ArgumentFormBuilder[config]) {
							f.ValueFor(b, "b").CompleteBy(func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
								calls = append(calls, "b")
								out := cli.CompletionContribution{Spacing: cli.CompletionSpacingNoSpace}
								if fallback == "semantic" {
									out.Candidates = []cli.CompletionCandidate{{Value: "pre-fallback", FallbackOnly: true}}
								} else {
									out.Native = &cli.CompletionNativeIntent{Kind: cli.CompletionNativeDirectories, Mode: cli.CompletionNativeOnNoMatch}
								}
								return out, nil
							})
						})
						r.Arguments.Form(func(f *cli.ArgumentFormBuilder[config]) {
							f.ValueFor(c, "c").CompleteBy(func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
								calls = append(calls, "c")
								return cli.CompletionContribution{Replace: &cli.CompletionRange{Start: 1, End: 3}, Candidates: []cli.CompletionCandidate{{Value: "pre-rejected", GroupID: "reject"}}, Groups: []cli.CompletionGroup{{ID: "reject", Label: "rejected"}}, Messages: []cli.CompletionMessage{{Kind: cli.CompletionMessageInformation, Text: "rejected"}}, Spacing: cli.CompletionSpacingNoSpace, Truncated: true, RefreshOnInput: true}, nil
							})
						})
						r.Arguments.Form(func(f *cli.ArgumentFormBuilder[config]) {
							f.ValueFor(d, "d").CompleteBy(func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
								calls = append(calls, "d")
								return cli.CompletionContribution{Candidates: []cli.CompletionCandidate{{Value: "pre-last"}}, Spacing: cli.CompletionSpacingNoSpace}, nil
							})
						})
					}}
					app, err := cli.Compile(definition)
					if err != nil {
						t.Fatalf("fixture: %v %+v", err, cli.Diagnostics(err))
					}
					request := cli.CompletionRequest{Args: []string{"pre"}, Cursor: cli.CompletionCursor{Argument: 0, Byte: 3}, Client: cli.CompletionClient{Ranking: cli.CompletionRankingModeSource, Match: cli.CompletionMatchOptions{Mode: cli.CompletionMatchModePrefix}, Capabilities: cli.CompletionClientCapabilities{Groups: true, Messages: true, RefreshOnInput: true, Native: cli.CompletionNativeCapabilities{Files: true, Directories: true}}}}
					result, err := app.Complete(t.Context(), request)
					wantCalls := []string{"a", "b", "c", "d"}
					if dynamic {
						wantCalls = []string{"a", "domain", "b", "c", "d"}
					}
					if !slices.Equal(calls, wantCalls) {
						t.Errorf("calls=%v want %v", calls, wantCalls)
					}
					want := []string{"pre-first"}
					if !native {
						want = append(want, "pre-domain")
					} else if fallback == "semantic" {
						want = append(want, "pre-fallback")
					}
					want = append(want, "pre-last")
					var got []string
					for _, i := range result.Items {
						got = append(got, i.Value)
					}
					if !slices.Equal(got, want) {
						t.Errorf("items=%v want %v", got, want)
					}
					wantNative := 0
					if native {
						wantNative = 1
						if fallback == "native" {
							wantNative = 2
						}
					}
					if len(result.NativeRequests) != wantNative {
						t.Errorf("native=%+v want count %d", result.NativeRequests, wantNative)
					}
					wantDiags := 1
					if native {
						wantDiags = 2
					}
					if err == nil || !result.Partial || result.Truncated || result.RefreshOnInput || len(result.Messages) != 0 || len(result.Groups) != 0 || len(result.Diagnostics) != wantDiags || result.Replace != (cli.CompletionSpan{Argument: 0, Start: 0, End: 3}) {
						t.Errorf("result=%+v err=%v", result, err)
					}
					for _, d := range result.Diagnostics {
						if d.Code != cli.DiagnosticInvalidCompletionContribution {
							t.Errorf("diagnostic=%+v", d)
						}
					}
				})
			}
		}
	}
}

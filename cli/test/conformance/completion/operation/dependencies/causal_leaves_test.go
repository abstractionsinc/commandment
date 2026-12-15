package conformance

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
)

// A real keyed flag's two domains are independent. A failed domain cannot
// suppress a different domain's missing dependency, including a computed
// dependency whose predecessors include an independently failed conversion.
func TestCausalKeyedLeaves(t *testing.T) {
	t.Parallel()
	for _, reverse := range []bool{false, true} {
		for _, mode := range []string{"direct", "transitive", "failed-upstream", "invalid-upstream", "invalid-domain"} {
			for _, supply := range []bool{false, true} {
				for _, budget := range []int{0, 1} {
					t.Run(fmt.Sprintf("reverse=%t/%s/supply=%t/budget=%d", reverse, mode, supply, budget), func(t *testing.T) {
						t.Parallel()
						type config struct {
							Seed, Leaf, Intermediate, Unrelated string
							Target                              map[string]string
						}
						keyCause := errors.New("key failure")
						seedCause := errors.New("seed failure")
						var keys, vals, seeds, computes, unrelated int
						definition := cli.Definition[config]{Name: "tool", Help: cli.HelpConfig{Disabled: true}, Declare: func(r *cli.CommandBuilder[config]) {
							leaf := r.Values.String(&r.Config.Leaf)
							r.Flags.ValueFor(leaf).Long("leaf")
							var seed cli.Destination[config, string]
							if mode == "failed-upstream" || mode == "invalid-upstream" || mode == "invalid-domain" {
								sd := r.Values.Domain(func(_ context.Context, _ *config, _ cli.Dependencies, b *cli.ValueDomainBuilder[string]) error {
									seeds++
									if mode == "failed-upstream" {
										return seedCause
									}
									b.Value("good", "good")
									if mode == "invalid-domain" {
										b.Value("", "invalid")
									}
									return nil
								})
								seed = r.Values.Value(&r.Config.Seed, sd)
								r.Flags.ValueFor(seed).Long("seed")
							}
							var prerequisite cli.Dependency = leaf
							if mode != "direct" {
								intermediate := r.Values.String(&r.Config.Intermediate)
								requirements := []cli.Dependency{leaf}
								if mode == "failed-upstream" || mode == "invalid-upstream" || mode == "invalid-domain" {
									requirements = append(requirements, seed)
								}
								if reverse {
									slices.Reverse(requirements)
								}
								r.Values.ComputedDefault(intermediate, cli.Value.ComputedBy(func(context.Context, *config, cli.Dependencies) (string, error) { computes++; return "ready", nil }).From(requirements...))
								prerequisite = intermediate
							}
							u := r.Values.String(&r.Config.Unrelated)
							r.Values.ComputedDefault(u, cli.Value.ComputedBy(func(context.Context, *config, cli.Dependencies) (string, error) { unrelated++; return "unrelated", nil }))
							key := func() cli.ValueDomain[string] {
								return r.Values.Domain(func(context.Context, *config, cli.Dependencies, *cli.ValueDomainBuilder[string]) error {
									keys++
									return keyCause
								})
							}
							val := func() cli.ValueDomain[string] {
								return r.Values.Domain(func(_ context.Context, _ *config, _ cli.Dependencies, b *cli.ValueDomainBuilder[string]) error {
									vals++
									b.Value("peer", "peer")
									return nil
								}, prerequisite)
							}
							var k, v cli.ValueDomain[string]
							if reverse {
								v = val()
								k = key()
							} else {
								k = key()
								v = val()
							}
							target := r.Values.Keyed(&r.Config.Target, cli.Value.Keyed(k, v))
							r.Flags.Keyed(target).Long("target")
						}}
						app, err := cli.Compile(definition)
						if err != nil {
							t.Fatalf("compile: %v %+v", err, cli.Diagnostics(err))
						}
						var args []string
						if mode == "failed-upstream" || mode == "invalid-upstream" || mode == "invalid-domain" {
							args = append(args, "--seed=bad")
						}
						if supply {
							args = append(args, "--leaf=present")
						}
						args = append(args, "--target", "")
						request := cli.CompletionRequest{Args: args, Cursor: cli.CompletionCursor{Argument: len(args) - 1}, Limits: cli.AnalysisLimits{Diagnostics: budget}}
						result, err := app.Complete(t.Context(), request)
						report := cli.Diagnostics(err)
						wantMissing, wantSeed, wantValue, wantCompute := 1, 0, 0, 0
						if supply {
							wantMissing = 0
							if mode == "direct" || mode == "transitive" {
								wantValue = 1
								if mode == "transitive" {
									wantCompute = 1
								}
							}
						}
						if mode == "failed-upstream" || mode == "invalid-upstream" || mode == "invalid-domain" {
							wantSeed = 1
						}
						if keys != 1 || vals != wantValue || seeds != wantSeed || computes != wantCompute || unrelated != 0 {
							t.Errorf("calls key=%d val=%d seed=%d compute=%d unrelated=%d; want 1/%d/%d/%d/0", keys, vals, seeds, computes, unrelated, wantValue, wantSeed, wantCompute)
						}
						wantCodes := map[cli.DiagnosticCode]int{cli.DiagnosticValueDomainProvisionFailure: 1}
						if mode == "failed-upstream" {
							wantCodes[cli.DiagnosticValueDomainProvisionFailure]++
						}
						if mode == "invalid-upstream" {
							wantCodes[cli.DiagnosticInvalidValue]++
						}
						if mode == "invalid-domain" {
							wantCodes[cli.DiagnosticInvalidValueDomain]++
						}
						if wantMissing != 0 {
							wantCodes[cli.DiagnosticMissingValue] = wantMissing
						}
						total := 0
						for _, n := range wantCodes {
							total += n
						}
						wantTruncated := budget > 0 && total > budget
						if !result.Partial || result.DiagnosticsTruncated != wantTruncated || report.Truncated != wantTruncated || causeOccurrences(err, keyCause) != 1 || causeOccurrences(err, seedCause) != boolCount(mode == "failed-upstream") {
							t.Errorf("custody: result=%+v report=%+v err=%v cause counts=%d/%d", result, report, err, causeOccurrences(err, keyCause), causeOccurrences(err, seedCause))
						}
						if len(result.Items) != wantValue || wantValue == 1 && result.Items[0].Value != "peer" {
							t.Errorf("items=%+v", result.Items)
						}
						for _, diags := range [][]cli.Diagnostic{result.Diagnostics, report.Diagnostics} {
							got := map[cli.DiagnosticCode]int{}
							for _, d := range diags {
								got[d.Code]++
							}
							if !wantTruncated {
								if len(got) != len(wantCodes) {
									t.Errorf("diagnostic codes=%v want %v", got, wantCodes)
								}
								for k, v := range wantCodes {
									if got[k] != v {
										t.Errorf("diagnostic %s=%d want %d (all=%v)", k, got[k], v, got)
									}
								}
							} else if len(diags) != budget {
								t.Errorf("budget diagnostics=%v want %d", got, budget)
							}
						}
					})
				}
			}
		}
	}
}

func boolCount(b bool) int {
	if b {
		return 1
	}
	return 0
}

// Actual argument and pending-flag callbacks share one readiness mechanism.
// The failed domain and missing transitive leaf are separate requirements.
func TestCallbackCausalLeaves(t *testing.T) {
	t.Parallel()
	for _, kind := range []string{"flag", "argument", "domain-flag", "domain-argument"} {
		for _, mode := range []string{"failed", "invalid", "invalid-domain", "blocked-domain", "ready"} {
			for _, reverse := range []bool{false, true} {
				for _, supply := range []bool{false, true} {
					t.Run(fmt.Sprintf("%s/%s/reverse=%t/supply=%t", kind, mode, reverse, supply), func(t *testing.T) {
						t.Parallel()
						type config struct{ Seed, SeedPrerequisite, Leaf, Intermediate, Target, Unrelated string }
						cause := errors.New("seed failed")
						var seedCalls, computedCalls, callbackCalls, unrelatedCalls int
						definition := cli.Definition[config]{Name: "tool", Help: cli.HelpConfig{Disabled: true}, Declare: func(r *cli.CommandBuilder[config]) {
							leaf := r.Values.String(&r.Config.Leaf)
							r.Flags.ValueFor(leaf).Long("leaf")
							sp := r.Values.String(&r.Config.SeedPrerequisite)
							r.Flags.ValueFor(sp).Long("seed-prereq")
							var sdDeps []cli.Dependency
							if mode == "blocked-domain" {
								sdDeps = append(sdDeps, sp)
							}
							sd := r.Values.Domain(func(_ context.Context, _ *config, _ cli.Dependencies, b *cli.ValueDomainBuilder[string]) error {
								seedCalls++
								if mode == "failed" {
									return cause
								}
								b.Value("good", "good")
								if mode == "invalid-domain" {
									b.Value("", "invalid")
								}
								return nil
							}, sdDeps...)
							seed := r.Values.Value(&r.Config.Seed, sd)
							r.Flags.ValueFor(seed).Long("seed")
							intermediate := r.Values.String(&r.Config.Intermediate)
							r.Values.ComputedDefault(intermediate, cli.Value.ComputedBy(func(context.Context, *config, cli.Dependencies) (string, error) {
								computedCalls++
								return "computed", nil
							}).From(leaf))
							u := r.Values.String(&r.Config.Unrelated)
							r.Values.ComputedDefault(u, cli.Value.ComputedBy(func(context.Context, *config, cli.Dependencies) (string, error) {
								unrelatedCalls++
								return "unrelated", nil
							}))
							req := []cli.Dependency{seed, intermediate}
							if reverse {
								slices.Reverse(req)
							}
							callback := func(_ context.Context, c *config, request cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
								callbackCalls++
								if c.Seed != "good" || c.Intermediate != "computed" || c.Leaf != "" || c.Target != "" || c.Unrelated != "" {
									t.Errorf("unexpected configuration=%+v", *c)
								}
								if _, ok := request.Dependencies.Get(seed); ok {
									t.Error("callback Get leak")
								}
								return cli.CompletionContribution{Candidates: []cli.CompletionCandidate{{Value: "choice"}}}, nil
							}
							if kind == "domain-flag" || kind == "domain-argument" {
								td := r.Values.Domain(func(_ context.Context, c *config, _ cli.Dependencies, b *cli.ValueDomainBuilder[string]) error {
									callbackCalls++
									if c.Seed != "good" || c.Intermediate != "computed" || c.Leaf != "" || c.Target != "" || c.Unrelated != "" {
										t.Errorf("unexpected domain configuration=%+v", *c)
									}
									b.Value("choice", "choice")
									return nil
								}, req...)
								target := r.Values.Value(&r.Config.Target, td)
								if kind == "domain-flag" {
									r.Flags.ValueFor(target).Long("target")
								} else {
									r.Arguments.Form(func(f *cli.ArgumentFormBuilder[config]) { f.ValueFor(target, "target") })
								}
							} else if kind == "flag" {
								r.Flags.String(&r.Config.Target).CompleteBy(callback).From(req...).Long("target")
							} else {
								target := r.Values.String(&r.Config.Target)
								r.Arguments.Form(func(f *cli.ArgumentFormBuilder[config]) {
									f.ValueFor(target, "target").CompleteBy(callback).From(req...)
								})
							}
						}}
						app, err := cli.Compile(definition)
						if err != nil {
							t.Fatalf("compile: %v %+v", err, cli.Diagnostics(err))
						}
						raw := "good"
						if mode == "invalid" {
							raw = "bad"
						}
						args := []string{"--seed=" + raw}
						if supply {
							args = append(args, "--leaf=present", "--seed-prereq=present")
						}
						if kind == "flag" || kind == "domain-flag" {
							args = append(args, "--target")
						}
						args = append(args, "cho")
						completionRequest := cli.CompletionRequest{Args: args, Cursor: cli.CompletionCursor{Argument: len(args) - 1, Byte: 3}, Client: cli.CompletionClient{Match: cli.CompletionMatchOptions{Mode: cli.CompletionMatchModePrefix}}}
						result, err := app.Complete(t.Context(), completionRequest)
						wantSeed, wantComputed, wantCallback, wantMissing := 1, 0, 0, 1
						if mode == "blocked-domain" && !supply {
							wantSeed = 0
							wantMissing++
						}
						if supply {
							wantComputed = 1
							wantMissing = 0
							if mode == "ready" || mode == "blocked-domain" {
								wantCallback = 1
							}
						}
						if seedCalls != wantSeed || computedCalls != wantComputed || callbackCalls != wantCallback || unrelatedCalls != 0 {
							t.Errorf("calls seed=%d computed=%d callback=%d unrelated=%d want %d/%d/%d/0", seedCalls, computedCalls, callbackCalls, unrelatedCalls, wantSeed, wantComputed, wantCallback)
						}
						want := map[cli.DiagnosticCode]int{}
						if wantMissing != 0 {
							want[cli.DiagnosticMissingValue] = wantMissing
						}
						if mode == "failed" {
							want[cli.DiagnosticValueDomainProvisionFailure] = 1
						}
						if mode == "invalid" {
							want[cli.DiagnosticInvalidValue] = 1
						}
						if mode == "invalid-domain" {
							want[cli.DiagnosticInvalidValueDomain] = 1
						}
						for _, diags := range [][]cli.Diagnostic{result.Diagnostics, cli.Diagnostics(err).Diagnostics} {
							got := map[cli.DiagnosticCode]int{}
							for _, d := range diags {
								got[d.Code]++
							}
							if len(got) != len(want) {
								t.Errorf("diagnostics=%v want %v", got, want)
							}
							for k, v := range want {
								if got[k] != v {
									t.Errorf("diagnostics=%v want %v", got, want)
								}
							}
						}
						if result.Partial != (len(want) > 0) || (err != nil) != (len(want) > 0) || causeOccurrences(err, cause) != boolCount(mode == "failed") || result.DiagnosticsTruncated || len(result.Items) != wantCallback || wantCallback == 1 && result.Items[0].Value != "choice" {
							t.Errorf("result=%+v err=%v cause count=%d", result, err, causeOccurrences(err, cause))
						}
					})
				}
			}
		}
	}
}

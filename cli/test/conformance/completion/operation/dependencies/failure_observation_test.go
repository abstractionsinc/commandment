package conformance

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
)

// A direct target and a typed callback can both observe the same failed
// predecessor. A distinct declaration returning the same cause is independent.
func TestCompletionSharedDomainFailurePublication(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name        string
		fail        bool
		independent bool
		limit       int
	}{
		{name: "shared success", limit: 1},
		{name: "shared failure exact budget", fail: true, limit: 1},
		{name: "shared failure spare budget", fail: true, limit: 4},
		{name: "distinct same cause exact budget", fail: true, independent: true, limit: 2},
		{name: "distinct same cause actual omission", fail: true, independent: true, limit: 1},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			type config struct{ Seed, Other, Direct, Typed, Peer, Independent string }
			cause := errors.New("domain failure")
			var events []string
			definition := cli.Definition[config]{
				Name: "tool",
				Help: cli.HelpConfig{Disabled: true},
				Declare: func(root *cli.CommandBuilder[config]) {
					seedLanguage := root.Values.Domain(func(_ context.Context, _ *config, _ cli.Dependencies, domain *cli.ValueDomainBuilder[string]) error {
						events = append(events, "seed")
						if test.fail {
							return cause
						}
						domain.Value("base", "base")
						return nil
					})
					seed := root.Values.Value(&root.Config.Seed, seedLanguage)
					root.Flags.ValueFor(seed).Long("seed")
					otherLanguage := root.Values.Domain(func(context.Context, *config, cli.Dependencies, *cli.ValueDomainBuilder[string]) error {
						events = append(events, "other")
						return cause
					})
					other := root.Values.Value(&root.Config.Other, otherLanguage)
					root.Flags.ValueFor(other).Long("other")
					directLanguage := root.Values.Domain(func(_ context.Context, c *config, _ cli.Dependencies, domain *cli.ValueDomainBuilder[string]) error {
						events = append(events, "direct")
						if c.Seed != "base" {
							t.Errorf("direct seed = %q, want base", c.Seed)
						}
						domain.Value("direct", "direct")
						return nil
					}, seed)
					direct := root.Values.Value(&root.Config.Direct, directLanguage)
					root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) { form.ValueFor(direct, "direct") })
					typed := root.Values.String(&root.Config.Typed)
					typedCallback := func(ctx context.Context, c *config, request cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
						events = append(events, "typed")
						if c.Seed != "base" || c.Other != "" {
							t.Errorf("typed configuration = %+v", *c)
						}
						if state, ok := request.Dependencies.State(seed); !ok || state.State() != cli.ResolutionStateResolved {
							t.Errorf("seed State = %v, present=%t", state, ok)
						}
						if _, ok := request.Dependencies.Get(seed); ok {
							t.Error("Completion Get exposed seed")
						}
						contribution := cli.CompletionContribution{Candidates: []cli.CompletionCandidate{{Value: "typed"}}}
						return contribution, ctx.Err()
					}
					root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
						form.ValueFor(typed, "typed").CompleteBy(typedCallback).From(seed)
					})
					if test.independent {
						independent := root.Values.String(&root.Config.Independent)
						blocked := func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
							panic("independent failed domain admitted a callback")
						}
						root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
							form.ValueFor(independent, "independent").CompleteBy(blocked).From(other)
						})
					}
					peer := root.Values.String(&root.Config.Peer)
					peerCallback := func(ctx context.Context, c *config, _ cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
						events = append(events, "peer")
						if c.Seed != "" || c.Other != "" {
							t.Errorf("unauthorized peer configuration = %+v", *c)
						}
						contribution := cli.CompletionContribution{Candidates: []cli.CompletionCandidate{{Value: "peer"}}}
						return contribution, ctx.Err()
					}
					root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) { form.ValueFor(peer, "peer").CompleteBy(peerCallback) })
				},
			}
			app, err := cli.Compile(definition)
			if err != nil {
				t.Fatal(err)
			}
			args := []string{"--seed=base"}
			if test.independent {
				args = append(args, "--other=base")
			}
			args = append(args, "")
			request := cli.CompletionRequest{Args: args, Cursor: cli.CompletionCursor{Argument: len(args) - 1}, Limits: cli.AnalysisLimits{Diagnostics: test.limit}}
			for range 2 {
				events = nil
				result, err := app.Complete(t.Context(), request)
				report := cli.Diagnostics(err)
				wantEvents := []string{"seed", "direct", "typed", "peer"}
				wantItems := []string{"direct", "typed", "peer"}
				wantCount := 0
				if test.fail {
					wantEvents = []string{"seed"}
					wantCount = 1
					if test.independent {
						wantEvents = append(wantEvents, "other")
						wantCount++
					}
					wantEvents = append(wantEvents, "peer")
					wantItems = []string{"peer"}
				}
				if !slices.Equal(events, wantEvents) {
					t.Errorf("events = %v, want %v", events, wantEvents)
				}
				if result.Partial != test.fail || (err != nil) != test.fail || errors.Is(err, cause) != test.fail {
					t.Errorf("partial=%t error=%v", result.Partial, err)
				}
				for _, value := range []string{"direct", "typed", "peer"} {
					present := slices.ContainsFunc(result.Items, func(item cli.CompletionItem) bool { return item.Value == value })
					if present != slices.Contains(wantItems, value) {
						t.Errorf("item %q present=%t, items=%+v", value, present, result.Items)
					}
				}
				wantRetained := min(test.limit, wantCount)
				wantTruncated := wantCount > test.limit
				if len(result.Diagnostics) != wantRetained || len(report.Diagnostics) != wantRetained || result.DiagnosticsTruncated != wantTruncated || report.Truncated != wantTruncated || result.Truncated {
					t.Errorf("diagnostics=%v report=%v truncation=%t/%t, want %d diagnostics and truncation=%t", result.Diagnostics, report.Diagnostics, result.DiagnosticsTruncated, report.Truncated, wantRetained, wantTruncated)
				}
				for _, diagnostic := range report.Diagnostics {
					if diagnostic.Code != cli.DiagnosticValueDomainProvisionFailure {
						t.Errorf("diagnostic = %s, want domain failure", diagnostic.Code)
					}
				}
			}
		})
	}
}

// Missing prerequisite identity and invalid-input settlement identity must be
// preserved even when their public diagnostic text is identical.
func TestCompletionSharedValueFailurePublication(t *testing.T) {
	t.Parallel()
	for _, invalid := range []bool{false, true} {
		for _, independent := range []bool{false, true} {
			name := "absent"
			if invalid {
				name = "invalid"
			}
			if independent {
				name += "/distinct"
			} else {
				name += "/shared"
			}
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				type config struct {
					Prior, Other  int
					First, Second string
				}
				calls := 0
				definition := cli.Definition[config]{
					Name: "tool", Help: cli.HelpConfig{Disabled: true},
					Declare: func(root *cli.CommandBuilder[config]) {
						prior := root.Values.Int(&root.Config.Prior)
						root.Flags.ValueFor(prior).Long("prior")
						other := prior
						if independent {
							other = root.Values.Int(&root.Config.Other)
							root.Flags.ValueFor(other).Long("other")
						}
						first := root.Values.String(&root.Config.First)
						second := root.Values.String(&root.Config.Second)
						callback := func(ctx context.Context, c *config, _ cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
							calls++
							return cli.CompletionContribution{Candidates: []cli.CompletionCandidate{{Value: c.First}}}, ctx.Err()
						}
						root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
							form.ValueFor(first, "first").CompleteBy(callback).From(prior)
						})
						root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
							form.ValueFor(second, "second").CompleteBy(callback).From(other)
						})
					},
				}
				app, err := cli.Compile(definition)
				if err != nil {
					t.Fatal(err)
				}
				var args []string
				if invalid {
					args = append(args, "--prior=bad")
					if independent {
						args = append(args, "--other=bad")
					}
				}
				args = append(args, "")
				wantCount := 1
				if independent {
					wantCount = 2
				}
				request := cli.CompletionRequest{Args: args, Cursor: cli.CompletionCursor{Argument: len(args) - 1}, Limits: cli.AnalysisLimits{Diagnostics: wantCount}}
				result, err := app.Complete(t.Context(), request)
				report := cli.Diagnostics(err)
				if err == nil || !result.Partial || calls != 0 || len(result.Diagnostics) != wantCount || len(report.Diagnostics) != wantCount || result.DiagnosticsTruncated || report.Truncated {
					t.Fatalf("calls=%d partial=%t diagnostics=%v report=%v truncation=%t/%t, want %d complete diagnostics", calls, result.Partial, result.Diagnostics, report.Diagnostics, result.DiagnosticsTruncated, report.Truncated, wantCount)
				}
				wantCode := cli.DiagnosticMissingValue
				if invalid {
					wantCode = cli.DiagnosticInvalidValue
				}
				for _, diagnostic := range report.Diagnostics {
					if diagnostic.Code != wantCode {
						t.Errorf("code=%s, want %s", diagnostic.Code, wantCode)
					}
					if invalid && (diagnostic.Input != "bad" || diagnostic.Declaration.FlagSpelling == 0 || len(diagnostic.Origins) == 0) {
						t.Errorf("invalid input provenance=%+v", diagnostic)
					}
				}
				if invalid && independent && report.Diagnostics[0].Declaration.FlagSpelling == report.Diagnostics[1].Declaration.FlagSpelling {
					t.Error("distinct input declarations collapsed")
				}
			})
		}
	}
}

func TestCompletionFinalSupplyFailureIsNotRetried(t *testing.T) {
	t.Parallel()
	for _, fail := range []bool{false, true} {
		name := "success"
		if fail {
			name = "failed second supplier"
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			type config struct{ First, Second string }
			cause := errors.New("final supply failure")
			var events []string
			var first cli.Destination[config, string]
			definition := cli.Definition[config]{
				Name: "tool", Help: cli.HelpConfig{Disabled: true},
				Declare: func(root *cli.CommandBuilder[config]) {
					first = root.Values.String(&root.Config.First)
					second := root.Values.String(&root.Config.Second)
					callback := func(ctx context.Context, _ *config, _ cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
						events = append(events, "callback")
						contribution := cli.CompletionContribution{Candidates: []cli.CompletionCandidate{{Value: "choice"}}}
						return contribution, ctx.Err()
					}
					root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) { form.ValueFor(first, "first").CompleteBy(callback) })
					root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) { form.ValueFor(second, "second").CompleteBy(callback) })
				},
			}
			app, err := cli.Compile(definition)
			if err != nil {
				t.Fatal(err)
			}
			defaults := []cli.DefaultProvider{
				cli.DefaultsFor[config](func(_ context.Context, supply *cli.DefaultSupply[config]) error {
					events = append(events, "first")
					supply.Set(first, "base")
					return nil
				}),
				cli.DefaultsFor[config](func(context.Context, *cli.DefaultSupply[config]) error {
					events = append(events, "second")
					if fail {
						return cause
					}
					return nil
				}),
			}
			request := cli.CompletionRequest{Args: []string{""}, Cursor: cli.CompletionCursor{Argument: 0}, Defaults: defaults, Limits: cli.AnalysisLimits{Diagnostics: 1}}
			for range 2 {
				events = nil
				result, err := app.Complete(t.Context(), request)
				report := cli.Diagnostics(err)
				wantEvents := []string{"first", "second", "callback", "callback"}
				wantCount := 0
				if fail {
					wantEvents = wantEvents[:2]
					wantCount = 1
				}
				if !slices.Equal(events, wantEvents) || (err != nil) != fail || errors.Is(err, cause) != fail || result.Partial != fail || len(result.Diagnostics) != wantCount || len(report.Diagnostics) != wantCount || result.DiagnosticsTruncated || report.Truncated {
					t.Errorf("events=%v, want %v; partial=%t err=%v diagnostics=%v report=%v", events, wantEvents, result.Partial, err, result.Diagnostics, report)
				}
			}
		})
	}
}

// Failure before cursor target discovery is still an incomplete operation.
func TestCompletionEarlySupplyFailureIsPartial(t *testing.T) {
	t.Parallel()
	type config struct{ Fact string }
	cause := errors.New("prefix fact supply failed")
	supplies, providers := 0, 0
	definition := cli.Definition[config]{Name: "tool", Help: cli.HelpConfig{Disabled: true}, Declare: func(root *cli.CommandBuilder[config]) {
		fact := root.Facts.Require(&root.Config.Fact)
		provider := func(context.Context, *cli.CommandBatch[config]) error { providers++; return nil }
		root.Subcommands.CommandsFrom(provider, fact)
	}}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatal(err)
	}
	supply := func(context.Context, *cli.FactSupply[config]) error { supplies++; return cause }
	request := cli.CompletionRequest{Args: []string{"remote", ""}, Cursor: cli.CompletionCursor{Argument: 1}, Facts: []cli.FactProvider{cli.FactsFor(supply)}, Limits: cli.AnalysisLimits{Diagnostics: 1}}
	result, err := app.Complete(t.Context(), request)
	report := cli.Diagnostics(err)
	if supplies != 1 || providers != 0 || !errors.Is(err, cause) || !result.Partial || len(result.Diagnostics) != 1 || len(report.Diagnostics) != 1 || result.DiagnosticsTruncated || report.Truncated {
		t.Errorf("supplies=%d providers=%d partial=%t err=%v diagnostics=%v report=%v", supplies, providers, result.Partial, err, result.Diagnostics, report)
	}
}

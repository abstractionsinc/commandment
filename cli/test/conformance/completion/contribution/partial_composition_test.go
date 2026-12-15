package conformance

import (
	"context"
	"errors"
	"slices"
	"sync/atomic"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
)

// Independent target composition keeps committed domain candidates, an
// unaffected callback target and a target-local native fallback while three
// distinct failures are budgeted exactly.
func TestCompletionMixedTargetNativeAndCommittedContribution(t *testing.T) { //nolint:tparallel // Subtests share mutable capture/counter state; parallel execution would race.
	t.Parallel()
	type config struct {
		Dynamic, Malformed, Failed, Kept, Native string
	}
	domainCause := errors.New("domain failed")
	callbackCause := errors.New("callback failed")
	var domainCalls atomic.Int32
	definition := cli.Definition[config]{
		Name:            "tool",
		Help:            cli.HelpConfig{Disabled: true},
		ShellCompletion: cli.ShellCompletion{Disabled: true},
		Declare: func(root *cli.CommandBuilder[config]) {
			dynamic := root.Values.Domain(func(_ context.Context, _ *config, _ cli.Dependencies, _ *cli.ValueDomainBuilder[string]) error {
				domainCalls.Add(1)
				return domainCause
			})
			dynamicValue := root.Values.Value(&root.Config.Dynamic, dynamic)
			committed := cli.Value.Domain(cli.Value.Assign[string](), func(domain *cli.ValueDomainBuilder[string]) {
				domain.Value("bravo", "bravo")
				domain.Value("brovo", "brovo")
			})
			malformedValue := root.Values.Value(&root.Config.Malformed, committed)
			failedValue := root.Values.String(&root.Config.Failed)
			keptValue := root.Values.String(&root.Config.Kept)
			nativeValue := root.Values.String(&root.Config.Native)

			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
				form.ValueFor(dynamicValue, "dynamic")
			})
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
				form.ValueFor(malformedValue, "malformed").CompleteBy(func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
					return cli.CompletionContribution{
						Candidates: []cli.CompletionCandidate{{Value: "malformed-draft"}},
						Spacing:    cli.CompletionSpacing(255),
					}, nil
				})
			})
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
				form.ValueFor(failedValue, "failed").CompleteBy(func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
					return cli.CompletionContribution{Candidates: []cli.CompletionCandidate{{Value: "failed-draft"}}}, callbackCause
				})
			})
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
				form.ValueFor(keptValue, "kept").CompleteBy(func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
					return cli.CompletionContribution{Candidates: []cli.CompletionCandidate{{Value: "kept"}}}, nil
				})
			})
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
				form.ValueFor(nativeValue, "native").
					CompleteBy(func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
						return cli.CompletionContribution{}, nil
					}).
					FallbackTo(cli.CompletionNativeFiles)
			})
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name        string
		limit       int
		diagnostics []cli.DiagnosticCode
		truncated   bool
	}{
		{name: "exact one of three", limit: 1, diagnostics: []cli.DiagnosticCode{cli.DiagnosticValueDomainProvisionFailure}, truncated: true},
		{name: "exact two of three", limit: 2, diagnostics: []cli.DiagnosticCode{cli.DiagnosticValueDomainProvisionFailure, cli.DiagnosticInvalidCompletionContribution}, truncated: true},
		{name: "exact capacity", limit: 3, diagnostics: []cli.DiagnosticCode{cli.DiagnosticValueDomainProvisionFailure, cli.DiagnosticInvalidCompletionContribution, cli.DiagnosticCompletionFailure}},
		{name: "capacity beyond", limit: 4, diagnostics: []cli.DiagnosticCode{cli.DiagnosticValueDomainProvisionFailure, cli.DiagnosticInvalidCompletionContribution, cli.DiagnosticCompletionFailure}},
	}
	for _, test := range cases { //nolint:paralleltest // Subtests share mutable capture/counter state; parallel execution would race.
		t.Run(test.name, func(t *testing.T) {
			domainCalls.Store(0)
			request := cli.CompletionRequest{
				Args:   []string{""},
				Cursor: cli.CompletionCursor{Argument: 0},
				Limits: cli.AnalysisLimits{Diagnostics: test.limit},
				Client: cli.CompletionClient{
					Capabilities: cli.CompletionClientCapabilities{
						Native: cli.CompletionNativeCapabilities{Files: true},
					},
				},
			}
			result, err := app.Complete(t.Context(), request)
			report := cli.Diagnostics(err)
			if domainCalls.Load() != 1 || !result.Partial || err == nil ||
				!errors.Is(err, domainCause) || !errors.Is(err, callbackCause) {
				t.Fatalf("domain=%d partial=%t error=%v", domainCalls.Load(), result.Partial, err)
			}
			gotCodes := make([]cli.DiagnosticCode, len(result.Diagnostics))
			for index, diagnostic := range result.Diagnostics {
				gotCodes[index] = diagnostic.Code
			}
			reportCodes := make([]cli.DiagnosticCode, len(report.Diagnostics))
			for index, diagnostic := range report.Diagnostics {
				reportCodes[index] = diagnostic.Code
			}
			if !slices.Equal(gotCodes, test.diagnostics) || !slices.Equal(reportCodes, test.diagnostics) {
				t.Fatalf("diagnostics = %v report = %v, want %v", gotCodes, reportCodes, test.diagnostics)
			}
			if result.DiagnosticsTruncated != test.truncated || report.Truncated != test.truncated {
				t.Fatalf("diagnostic truncation = %t/%t, want %t", result.DiagnosticsTruncated, report.Truncated, test.truncated)
			}
			if result.Truncated {
				t.Fatal("diagnostic budgeting truncated completion candidates")
			}

			values := make([]string, len(result.Items))
			for index, item := range result.Items {
				values[index] = item.Value
			}
			if !slices.Equal(values, []string{"bravo", "brovo", "kept"}) {
				t.Fatalf("items = %v, want committed malformed-target candidates and the independent kept target", values)
			}
			for _, forbidden := range []string{"malformed-draft", "failed-draft"} {
				if slices.Contains(values, forbidden) {
					t.Fatalf("rejected draft %q leaked into %v", forbidden, values)
				}
			}
			wantTargets := map[string]int{"bravo": 1, "brovo": 1, "kept": 3}
			for _, item := range result.Items {
				if !slices.Equal(item.TargetIndexes, []int{wantTargets[item.Value]}) {
					t.Fatalf("item %q target indexes = %v", item.Value, item.TargetIndexes)
				}
			}
			if len(result.NativeRequests) != 1 {
				t.Fatalf("native requests = %+v, want one fallback target", result.NativeRequests)
			}
			native := result.NativeRequests[0]
			if native.Kind != cli.CompletionNativeFiles || native.Mode != cli.CompletionNativeOnNoMatch || native.TargetIndex != 4 {
				t.Fatalf("native request = %+v", native)
			}
		})
	}
}

// A grammar/parser failure and a materialization failure remain independently
// budgeted while an unaffected target recovers. Candidate truncation and
// diagnostic truncation are controlled by separate limits.
func TestCompletionCrossPhaseRecoveryAndIndependentTruncation(t *testing.T) {
	t.Parallel()
	type config struct{ Kind, Failed, Viable, Dynamic string }
	parserCause := errors.New("parser failed")
	domainCause := errors.New("domain failed")
	kindLanguage := cli.ValueCodec[string]{
		Name: "kind",
		Parse: func(text string) (string, error) {
			if text == "boom" {
				return "", parserCause
			}
			return text, nil
		},
		Format:   func(value string) string { return value },
		Snapshot: cli.Value.Assign[string](),
	}
	definition := cli.Definition[config]{
		Name:            "tool",
		Help:            cli.HelpConfig{Disabled: true},
		ShellCompletion: cli.ShellCompletion{Disabled: true},
		Declare: func(root *cli.CommandBuilder[config]) {
			kind := root.Values.Value(&root.Config.Kind, kindLanguage)
			dynamic := root.Values.Domain(func(context.Context, *config, cli.Dependencies, *cli.ValueDomainBuilder[string]) error {
				return domainCause
			})
			dynamicValue := root.Values.Value(&root.Config.Dynamic, dynamic)
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
				form.ValueFor(kind, "KIND")
				form.String(&form.Config.Failed, "FAILED").CompleteBy(func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
					return cli.CompletionContribution{Candidates: []cli.CompletionCandidate{{Value: "ca-failed"}}}, nil
				})
			})
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
				form.Literal("boom")
				form.String(&form.Config.Viable, "VIABLE").CompleteBy(func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
					return cli.CompletionContribution{Candidates: []cli.CompletionCandidate{{Value: "camp"}, {Value: "candidate"}}}, nil
				})
			})
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
				form.Literal("boom")
				form.ValueFor(dynamicValue, "DYNAMIC")
			})
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name               string
		diagnostics        int
		results            int
		diagnosticCodes    []cli.DiagnosticCode
		items              []string
		diagnosticsDropped bool
		resultsDropped     bool
	}{
		{
			name:            "unlimited",
			diagnosticCodes: []cli.DiagnosticCode{cli.DiagnosticInputParserFailure, cli.DiagnosticValueDomainProvisionFailure},
			items:           []string{"camp", "candidate"},
		},
		{
			name:               "grammar capacity only",
			diagnostics:        1,
			diagnosticCodes:    []cli.DiagnosticCode{cli.DiagnosticInputParserFailure},
			items:              []string{"camp", "candidate"},
			diagnosticsDropped: true,
		},
		{
			name:            "exact diagnostic capacity",
			diagnostics:     2,
			diagnosticCodes: []cli.DiagnosticCode{cli.DiagnosticInputParserFailure, cli.DiagnosticValueDomainProvisionFailure},
			items:           []string{"camp", "candidate"},
		},
		{
			name:            "diagnostic capacity beyond",
			diagnostics:     3,
			diagnosticCodes: []cli.DiagnosticCode{cli.DiagnosticInputParserFailure, cli.DiagnosticValueDomainProvisionFailure},
			items:           []string{"camp", "candidate"},
		},
		{
			name:            "result capacity only",
			results:         1,
			diagnosticCodes: []cli.DiagnosticCode{cli.DiagnosticInputParserFailure, cli.DiagnosticValueDomainProvisionFailure},
			items:           []string{"camp"},
			resultsDropped:  true,
		},
		{
			name:               "both capacities",
			diagnostics:        1,
			results:            1,
			diagnosticCodes:    []cli.DiagnosticCode{cli.DiagnosticInputParserFailure},
			items:              []string{"camp"},
			diagnosticsDropped: true,
			resultsDropped:     true,
		},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			request := cli.CompletionRequest{
				Args:   []string{"boom", "ca"},
				Cursor: cli.CompletionCursor{Argument: 1, Byte: 2},
				Limits: cli.AnalysisLimits{Diagnostics: test.diagnostics},
				Limit:  test.results,
			}
			result, err := app.Complete(t.Context(), request)
			if err == nil || !errors.Is(err, parserCause) || !errors.Is(err, domainCause) || !result.Partial {
				t.Fatalf("error=%v partial=%t, want both independent causes preserved", err, result.Partial)
			}
			report := cli.Diagnostics(err)
			gotCodes := make([]cli.DiagnosticCode, len(result.Diagnostics))
			for index, diagnostic := range result.Diagnostics {
				gotCodes[index] = diagnostic.Code
			}
			if !slices.Equal(gotCodes, test.diagnosticCodes) || len(report.Diagnostics) != len(test.diagnosticCodes) {
				t.Fatalf("diagnostics = %v report = %v, want %v", gotCodes, report.Diagnostics, test.diagnosticCodes)
			}
			if result.DiagnosticsTruncated != test.diagnosticsDropped || report.Truncated != test.diagnosticsDropped {
				t.Fatalf("diagnostic truncation = %t/%t", result.DiagnosticsTruncated, report.Truncated)
			}
			values := make([]string, len(result.Items))
			for index, item := range result.Items {
				values[index] = item.Value
			}
			if !slices.Equal(values, test.items) {
				t.Fatalf("items = %v, want %v", values, test.items)
			}
			if result.Truncated != test.resultsDropped {
				t.Fatalf("result truncation = %t, want %t", result.Truncated, test.resultsDropped)
			}
			for _, item := range result.Items {
				if !slices.Equal(item.TargetIndexes, []int{0}) {
					t.Fatalf("recovered item %q target indexes = %v", item.Value, item.TargetIndexes)
				}
			}
		})
	}
}

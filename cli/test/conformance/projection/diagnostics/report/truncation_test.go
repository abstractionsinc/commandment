package conformance

import (
	"context"
	"errors"
	"strconv"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
)

// The invocation diagnostic limit is a committed-prefix budget. Producing
// exactly the eligible count does not prove truncation; exceeding the limit
// stops recovery without inventing diagnostics.
func TestInvocationGrammarDiagnosticLimitUsesCommittedPrefix(t *testing.T) {
	t.Parallel()
	type config struct{ A, B, C bool }
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{Disabled: true},
		Declare: func(root *cli.CommandBuilder[config]) {
			for _, flag := range []struct {
				storage *bool
				name    string
			}{
				{storage: &root.Config.A, name: "a"},
				{storage: &root.Config.B, name: "b"},
				{storage: &root.Config.C, name: "c"},
			} {
				declaration := root.Flags.Bool(flag.storage)
				declaration.Occurrences(cli.Count.OneOrMore())
				declaration.Long(flag.name)
			}
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatal(err)
	}
	unbounded, inspectErr := app.Inspect(t.Context(), cli.InspectionRequest{})
	if inspectErr == nil || len(unbounded.Diagnostics) != 3 || unbounded.Truncated {
		t.Fatalf("unbounded inspection diagnostics=%v truncated=%t err=%v", unbounded.Diagnostics, unbounded.Truncated, inspectErr)
	}
	for _, test := range []struct {
		limit     int
		retained  int
		truncated bool
	}{
		{limit: 1, retained: 1, truncated: true},
		{limit: 2, retained: 2, truncated: true},
		{limit: 3, retained: 3},
		{limit: 4, retained: 3},
	} {
		t.Run(strconv.Itoa(test.limit), func(t *testing.T) {
			t.Parallel()
			request := cli.InspectionRequest{Limits: cli.AnalysisLimits{Diagnostics: test.limit}}
			inspection, err := app.Inspect(t.Context(), request)
			if err == nil || len(inspection.Diagnostics) != test.retained || inspection.Truncated != test.truncated {
				t.Fatalf("Inspect limit=%d diagnostics=%v truncated=%t err=%v, want %d/%t", test.limit, inspection.Diagnostics, inspection.Truncated, err, test.retained, test.truncated)
			}
			report := cli.Diagnostics(err)
			if len(report.Diagnostics) != test.retained || report.Truncated != test.truncated {
				t.Fatalf("Report limit=%d diagnostics=%v truncated=%t, want %d/%t", test.limit, report.Diagnostics, report.Truncated, test.retained, test.truncated)
			}
			for index, diagnostic := range report.Diagnostics {
				if diagnostic.Code != cli.DiagnosticRepeatedFlag {
					t.Fatalf("limit=%d diagnostic %d code=%s, want repeated-flag", test.limit, index, diagnostic.Code)
				}
				if diagnostic.Subject != unbounded.Diagnostics[index].Subject {
					t.Fatalf("limit=%d diagnostic %d subject=%q, want committed prefix %q", test.limit, index, diagnostic.Subject, unbounded.Diagnostics[index].Subject)
				}
			}

			runRequest := cli.RunRequest{Limits: cli.AnalysisLimits{Diagnostics: test.limit}}
			runErr := app.Run(t.Context(), runRequest)
			if runErr == nil {
				t.Fatalf("Run limit=%d error = nil", test.limit)
			}
			runReport := cli.Diagnostics(runErr)
			if len(runReport.Diagnostics) != test.retained || runReport.Truncated != test.truncated {
				t.Fatalf("Run limit=%d diagnostics=%v truncated=%t, want %d/%t", test.limit, runReport.Diagnostics, runReport.Truncated, test.retained, test.truncated)
			}
			for index, diagnostic := range runReport.Diagnostics {
				if diagnostic.Code != cli.DiagnosticRepeatedFlag || diagnostic.Subject != unbounded.Diagnostics[index].Subject {
					t.Fatalf("Run limit=%d diagnostic %d=%+v, want committed prefix", test.limit, index, diagnostic)
				}
			}
		})
	}
}

// Provider materialization failures share one invocation budget and retain
// every independent cause even when the published diagnostic prefix is cut.
func TestInspectionMaterializationDiagnosticsShareLimit(t *testing.T) {
	t.Parallel()
	type config struct{}
	firstCause := errors.New("first provider failure")
	secondCause := errors.New("second provider failure")
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{Disabled: true},
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Subcommands.CommandsFrom(func(context.Context, *cli.CommandBatch[config]) error {
				return firstCause
			})
			root.Subcommands.CommandsFrom(func(context.Context, *cli.CommandBatch[config]) error {
				return secondCause
			})
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatal(err)
	}
	unbounded, inspectErr := app.Inspect(t.Context(), cli.InspectionRequest{})
	if inspectErr == nil || len(unbounded.Diagnostics) != 2 || unbounded.Truncated {
		t.Fatalf("unbounded diagnostics=%v truncated=%t err=%v", unbounded.Diagnostics, unbounded.Truncated, inspectErr)
	}
	for _, test := range []struct {
		limit     int
		retained  int
		truncated bool
	}{
		{limit: 1, retained: 1, truncated: true},
		{limit: 2, retained: 2},
		{limit: 3, retained: 2},
	} {
		t.Run(strconv.Itoa(test.limit), func(t *testing.T) {
			t.Parallel()
			inspection, err := app.Inspect(t.Context(), cli.InspectionRequest{Limits: cli.AnalysisLimits{Diagnostics: test.limit}})
			if err == nil {
				t.Fatalf("Inspect limit=%d error = nil", test.limit)
			}
			if len(inspection.Diagnostics) != test.retained || inspection.Truncated != test.truncated {
				t.Fatalf("Inspect limit=%d diagnostics=%v truncated=%t, want %d/%t", test.limit, inspection.Diagnostics, inspection.Truncated, test.retained, test.truncated)
			}
			for index, diagnostic := range inspection.Diagnostics {
				if diagnostic.Code != cli.DiagnosticCommandProviderFailure {
					t.Fatalf("limit=%d diagnostic %d=%+v, want provider failure", test.limit, index, diagnostic)
				}
			}
			if !errors.Is(err, firstCause) || !errors.Is(err, secondCause) {
				t.Fatalf("limit=%d error=%v, want both independent provider causes", test.limit, err)
			}
			providers := 0
			for _, provider := range inspection.CommandProviders {
				if provider.Outcome == cli.CommandProviderOutcomeFailed {
					providers++
				}
			}
			if providers != 2 {
				t.Fatalf("limit=%d failed providers=%d, want independent failure evidence for both", test.limit, providers)
			}
		})
	}
}

// A committed materialization failure stops later grammar recovery as a phase
// boundary, not as limit truncation. The artifact must not publish grammar
// diagnostics or claim truncation merely because that recovery did not run.
func TestMaterializationPhaseStopDoesNotInventTruncation(t *testing.T) {
	t.Parallel()
	type config struct{ A, B bool }
	firstCause := errors.New("first provider failure")
	secondCause := errors.New("second provider failure")
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{Disabled: true},
		Declare: func(root *cli.CommandBuilder[config]) {
			required := []struct {
				storage *bool
				name    string
			}{
				{storage: &root.Config.A, name: "a"},
				{storage: &root.Config.B, name: "b"},
			}
			for _, field := range required {
				declaration := root.Flags.Bool(field.storage)
				declaration.Occurrences(cli.Count.OneOrMore())
				declaration.Long(field.name)
			}
			root.Subcommands.CommandsFrom(func(context.Context, *cli.CommandBatch[config]) error {
				return firstCause
			})
			root.Subcommands.CommandsFrom(func(context.Context, *cli.CommandBatch[config]) error {
				return secondCause
			})
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatal(err)
	}
	inspection, inspectErr := app.Inspect(t.Context(), cli.InspectionRequest{})
	if inspectErr == nil || len(inspection.Diagnostics) != 2 || inspection.Truncated {
		t.Fatalf("phase stop diagnostics=%v truncated=%t err=%v", inspection.Diagnostics, inspection.Truncated, inspectErr)
	}
	for _, diagnostic := range inspection.Diagnostics {
		if diagnostic.Code == cli.DiagnosticRepeatedFlag {
			t.Fatalf("phase stop published omitted grammar diagnostic: %+v", diagnostic)
		}
		if diagnostic.Code != cli.DiagnosticCommandProviderFailure {
			t.Fatalf("phase stop diagnostic=%+v", diagnostic)
		}
	}
	limited, limitedErr := app.Inspect(t.Context(), cli.InspectionRequest{Limits: cli.AnalysisLimits{Diagnostics: 1}})
	if limitedErr == nil || len(limited.Diagnostics) != 1 || !limited.Truncated {
		t.Fatalf("limited phase stop diagnostics=%v truncated=%t err=%v", limited.Diagnostics, limited.Truncated, limitedErr)
	}
	if !errors.Is(limitedErr, firstCause) || !errors.Is(limitedErr, secondCause) {
		t.Fatalf("limited phase stop error=%v, want both independent causes", limitedErr)
	}
}

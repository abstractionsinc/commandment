package conformance

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestInspectionLocaleFailureIsPublishedOnce(t *testing.T) {
	t.Parallel()
	type config struct{ Locale string }
	cause := errors.New("locale parser failure")
	calls := 0
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			language := cli.ValueCodec[string]{
				Name:     "locale",
				Parse:    func(string) (string, error) { calls++; return "", cause },
				Format:   func(value string) string { return value },
				Snapshot: cli.Value.Assign[string](),
			}
			locale := root.Values.Value(&root.Config.Locale, language)
			root.Flags.ValueFor(locale).LocaleSelector().Occurrences(cli.Count.Optional()).Long("locale")
		},
	}
	app := clitest.Compile(t, definition)
	for _, limit := range []int{1, 2, 8} {
		calls = 0
		request := cli.InspectionRequest{
			Args:   []string{"--locale", "bad"},
			Limits: cli.AnalysisLimits{Diagnostics: limit},
		}
		inspection, err := app.Inspect(t.Context(), request)
		if calls != 1 || !errors.Is(err, cause) {
			t.Fatalf("limit=%d calls=%d cause=%v", limit, calls, err)
		}
		report := cli.Diagnostics(err)
		if len(report.Diagnostics) != 1 || report.Truncated || len(inspection.Diagnostics) != 1 || inspection.Truncated || inspection.Status != cli.InspectionStatusRejected {
			t.Fatalf("limit=%d report=%d/%t inspection=%d/%t status=%v", limit, len(report.Diagnostics), report.Truncated, len(inspection.Diagnostics), inspection.Truncated, inspection.Status)
		}
		if report.Diagnostics[0].Code != cli.DiagnosticInputParserFailure || inspection.Diagnostics[0].Code != cli.DiagnosticInputParserFailure {
			t.Fatalf("limit=%d report code=%v inspection code=%v", limit, report.Diagnostics[0].Code, inspection.Diagnostics[0].Code)
		}
	}
}

// Locale validation and cancellation cannot erase established grammar failures.
func TestEstablishedConditionFailureSurvivesTerminalRequestFailure(t *testing.T) {
	t.Parallel()
	type config struct {
		Seed  string
		Guard bool
	}
	for _, mode := range []string{"ordinary", "invalid locale", "cancellation"} {
		for _, protocol := range []string{"Inspect", "Complete"} {
			t.Run(mode+"/"+protocol, func(t *testing.T) {
				for _, limit := range []int{1, 2, 8} {
					cause := errors.New("condition parser failure")
					canceled := errors.New("independent caller cancellation")
					ctx, cancel := context.WithCancelCause(t.Context())
					calls := 0
					definition := cli.Definition[config]{Name: "tool", Declare: func(root *cli.CommandBuilder[config]) {
						seed := root.Values.Value(&root.Config.Seed, cli.ValueCodec[string]{Name: "seed", Parse: func(string) (string, error) {
							calls++
							if mode == "cancellation" {
								cancel(canceled)
							}
							return "", cause
						}, Format: func(value string) string { return value }, Snapshot: cli.Value.Assign[string]()})
						root.Flags.ValueFor(seed).Long("seed")
						guard := root.Flags.Bool(&root.Config.Guard)
						guard.Long("guard")
						guard.AvailableWhen(root.When.Resolved(seed))
					}}
					app := clitest.Compile(t, definition)
					var locale cli.Locale
					if mode == "invalid locale" {
						locale = "not_a_locale"
					}
					args := []string{"--seed=bad", "--guard"}
					var diagnostics []cli.Diagnostic
					var truncated bool
					var err error
					if protocol == "Inspect" {
						var result cli.Inspection
						request := cli.InspectionRequest{Args: args, Locale: locale, Limits: cli.AnalysisLimits{Diagnostics: limit}}
						result, err = app.Inspect(ctx, request)
						diagnostics, truncated = result.Diagnostics, result.Truncated
					} else {
						var result cli.Completion
						request := cli.CompletionRequest{Args: append(args, ""), Cursor: cli.CompletionCursor{Argument: 2}, Locale: locale, Limits: cli.AnalysisLimits{Diagnostics: limit}}
						result, err = app.Complete(ctx, request)
						diagnostics, truncated = result.Diagnostics, result.DiagnosticsTruncated
						if !result.Partial {
							t.Fatal("failed completion must be partial")
						}
					}
					cancel(nil)
					if calls != 1 || !errors.Is(err, cause) || errors.Is(err, canceled) != (mode == "cancellation") {
						t.Fatalf("limit=%d calls=%d parser cause=%t caller cause=%t", limit, calls, errors.Is(err, cause), errors.Is(err, canceled))
					}
					report := cli.Diagnostics(err)
					want := []cli.DiagnosticCode{cli.DiagnosticInvalidValue, cli.DiagnosticInputParserFailure}
					if mode == "invalid locale" {
						if protocol == "Inspect" {
							want = []cli.DiagnosticCode{cli.DiagnosticInvalidValue, cli.DiagnosticInputParserFailure, cli.DiagnosticInvalidValue}
						} else {
							want = append([]cli.DiagnosticCode{cli.DiagnosticInvalidCompletionRequest}, want...)
						}
					}
					wantTruncated := len(want) > limit
					want = want[:min(limit, len(want))]
					codes := func(items []cli.Diagnostic) []cli.DiagnosticCode {
						result := make([]cli.DiagnosticCode, len(items))
						for index, item := range items {
							result[index] = item.Code
						}
						return result
					}
					if !slices.Equal(codes(report.Diagnostics), want) || !slices.Equal(codes(diagnostics), want) || report.Truncated != wantTruncated || truncated != wantTruncated {
						t.Fatalf("limit=%d report=%v/%t artifact=%v/%t want=%v/%t", limit, codes(report.Diagnostics), report.Truncated, codes(diagnostics), truncated, want, wantTruncated)
					}
				}
			})
		}
	}
}

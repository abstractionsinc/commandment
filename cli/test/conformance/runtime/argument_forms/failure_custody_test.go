package conformance

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strconv"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
)

// The error object is not the identity of the parser invocation. Each exact
// allocated range is independent, including when a callback reuses an error.
func TestArgumentTokenRangeFailureCustody(t *testing.T) {
	t.Parallel()
	for _, shared := range []bool{false, true} {
		name := "distinct causes"
		if shared {
			name = "shared cause"
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			type config struct{ Language, Optional, Target string }
			one, two := errors.New("one-token failure"), errors.New("two-token failure")
			if shared {
				one = two
			}
			var calls [][]string
			definition := cli.Definition[config]{
				Name: "tool",
				Declare: func(root *cli.CommandBuilder[config]) {
					language := root.Values.String(&root.Config.Language)
					root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
						form.Tokens(language, "language", cli.TokenLanguage[string]{
							Name: "language", Count: cli.Count.Between(1, 2),
							Parse: func(_ context.Context, tokens []string) (string, error) {
								calls = append(calls, slices.Clone(tokens))
								if len(tokens) == 1 {
									return "", one
								}
								return "", two
							},
							Format: func(value string) []string { return []string{value} },
						})
						form.String(&form.Config.Optional, "optional").Optional()
						form.String(&form.Config.Target, "target")
					})
				},
			}
			app, err := cli.Compile(definition)
			if err != nil {
				t.Fatal(err)
			}
			request := cli.CompletionRequest{
				Args: []string{"a", "b", ""}, Cursor: cli.CompletionCursor{Argument: 2},
				Limits: cli.AnalysisLimits{Diagnostics: 1},
			}
			result, err := app.Complete(t.Context(), request)
			if !reflect.DeepEqual(calls, [][]string{{"a", "b"}, {"a"}}) {
				t.Fatalf("evaluated ranges = %q", calls)
			}
			if got := argumentFailureLeaves(err); !slices.Equal(got, []error{two, one}) {
				t.Errorf("exact ordered causes = %v, want %v", got, []error{two, one})
			}
			report := cli.Diagnostics(err)
			if !result.Partial || result.DiagnosticsTruncated || report.Truncated || len(report.Diagnostics) != 1 || report.Diagnostics[0].Code != cli.DiagnosticInputParserFailure {
				t.Fatalf("partial=%t diagnostic truncation=%t report=%+v", result.Partial, result.DiagnosticsTruncated, report)
			}
		})
	}
}

// A settled domain is one declaration-owned outcome, even when two terms
// demand it. The independent parser belongs to the grammar conversion owner.
func TestArgumentDomainAndParserFailureCustody(t *testing.T) {
	t.Parallel()
	for _, limit := range []int{1, 2, 3} {
		t.Run(strconv.Itoa(limit), func(t *testing.T) {
			t.Parallel()
			type config struct{ First, Second, Parser, Target string }
			domainCause, parserCause := errors.New("domain failure"), errors.New("parser failure")
			var domainCalls, parserCalls, runCalls int
			definition := cli.Definition[config]{
				Name: "tool", Help: cli.HelpConfig{Disabled: true},
				Declare: func(root *cli.CommandBuilder[config]) {
					language := root.Values.Domain(func(context.Context, *config, cli.Dependencies, *cli.ValueDomainBuilder[string]) error {
						domainCalls++
						return domainCause
					})
					first := root.Values.Value(&root.Config.First, language)
					second := root.Values.Value(&root.Config.Second, language)
					parser := root.Values.Value(&root.Config.Parser, cli.ValueCodec[string]{
						Name: "parser", Parse: func(string) (string, error) { parserCalls++; return "", parserCause },
						Format: func(value string) string { return value }, Snapshot: cli.Value.Assign[string](),
					})
					root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
						form.ValueFor(first, "first")
						form.ValueFor(second, "second")
						form.ValueFor(parser, "parser")
						form.String(&form.Config.Target, "target")
					})
				},
				Run: func(context.Context, *config) error { runCalls++; return nil },
			}
			app, err := cli.Compile(definition)
			if err != nil {
				t.Fatal(err)
			}
			limits := cli.AnalysisLimits{Diagnostics: limit}
			args := []string{"a", "b", "c", "d"}
			wantCodes := []cli.DiagnosticCode{cli.DiagnosticValueDomainProvisionFailure, cli.DiagnosticInputParserFailure}[:min(limit, 2)]
			wantTruncated := limit < 2
			for _, operation := range []string{"Run", "Inspect", "Complete"} {
				domainCalls, parserCalls = 0, 0
				var diagnostics []cli.Diagnostic
				var truncated bool
				switch operation {
				case "Run":
					request := cli.RunRequest{Args: args, Limits: limits}
					err = app.Run(t.Context(), request)
				case "Inspect":
					var result cli.Inspection
					request := cli.InspectionRequest{Args: args, Limits: limits}
					result, err = app.Inspect(t.Context(), request)
					diagnostics, truncated = result.Diagnostics, result.Truncated
					if result.Status != cli.InspectionStatusRejected {
						t.Errorf("Inspect status = %v", result.Status)
					}
				case "Complete":
					var result cli.Completion
					request := cli.CompletionRequest{Args: []string{"a", "b", "c", ""}, Cursor: cli.CompletionCursor{Argument: 3}, Limits: limits}
					result, err = app.Complete(t.Context(), request)
					diagnostics, truncated = result.Diagnostics, result.DiagnosticsTruncated
					if !result.Partial {
						t.Error("Complete returned a complete result")
					}
				}
				if got := argumentFailureLeaves(err); !slices.Equal(got, []error{domainCause, parserCause}) {
					t.Errorf("%s causes = %v, want domain then parser", operation, got)
				}
				if domainCalls != 1 || parserCalls != 1 || runCalls != 0 {
					t.Errorf("%s calls = %d/%d/%d, want 1/1/0", operation, domainCalls, parserCalls, runCalls)
				}
				report := cli.Diagnostics(err)
				if !slices.Equal(argumentFailureCodes(report.Diagnostics), wantCodes) || report.Truncated != wantTruncated {
					t.Errorf("%s report = %+v, want %v truncated=%t", operation, report, wantCodes, wantTruncated)
				}
				if operation != "Run" && (!slices.Equal(argumentFailureCodes(diagnostics), wantCodes) || truncated != wantTruncated) {
					t.Errorf("%s artifact diagnostics=%v truncated=%t, want %v/%t", operation, diagnostics, truncated, wantCodes, wantTruncated)
				}
			}
		})
	}
}

func argumentFailureCodes(diagnostics []cli.Diagnostic) []cli.DiagnosticCode {
	codes := make([]cli.DiagnosticCode, len(diagnostics))
	for i, diagnostic := range diagnostics {
		codes[i] = diagnostic.Code
	}
	return codes
}

func argumentFailureLeaves(err error) []error {
	if err == nil {
		return nil
	}
	if joined, ok := err.(interface{ Unwrap() []error }); ok {
		var leaves []error
		for _, child := range joined.Unwrap() {
			leaves = append(leaves, argumentFailureLeaves(child)...)
		}
		return leaves
	}
	if child := errors.Unwrap(err); child != nil {
		return argumentFailureLeaves(child)
	}
	return []error{err}
}

// A blocked domain owns no parser error. Its prerequisite retains its actual
// failure, and the independent form parser still executes. Diagnostic omission
// must not omit either cause.
func TestArgumentDomainBlockedPrerequisiteCustody(t *testing.T) {
	t.Parallel()
	for _, invalid := range []bool{false, true} {
		name := "missing prerequisite"
		if invalid {
			name = "failed prerequisite"
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			type config struct{ Seed, Domain, Parser, Target string }
			seedCause, parserCause := errors.New("seed failure"), errors.New("parser failure")
			var domainCalls, seedCalls, parserCalls, runCalls int
			definition := cli.Definition[config]{
				Name: "tool", Help: cli.HelpConfig{Disabled: true},
				Declare: func(root *cli.CommandBuilder[config]) {
					seed := root.Values.Value(&root.Config.Seed, cli.ValueCodec[string]{
						Name: "seed", Parse: func(string) (string, error) { seedCalls++; return "", seedCause },
						Format: func(value string) string { return value }, Snapshot: cli.Value.Assign[string](),
					})
					root.Flags.ValueFor(seed).Long("seed")
					language := root.Values.Domain(func(context.Context, *config, cli.Dependencies, *cli.ValueDomainBuilder[string]) error {
						domainCalls++
						return nil
					}, seed)
					domain := root.Values.Value(&root.Config.Domain, language)
					parser := root.Values.Value(&root.Config.Parser, cli.ValueCodec[string]{
						Name: "parser", Parse: func(string) (string, error) { parserCalls++; return "", parserCause },
						Format: func(value string) string { return value }, Snapshot: cli.Value.Assign[string](),
					})
					root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
						form.ValueFor(domain, "domain")
						form.ValueFor(parser, "parser")
						form.String(&form.Config.Target, "target")
					})
				},
				Run: func(context.Context, *config) error { runCalls++; return nil },
			}
			app, err := cli.Compile(definition)
			if err != nil {
				t.Fatal(err)
			}
			for _, limit := range []int{1, 2} {
				for _, operation := range []string{"Run", "Inspect", "Complete"} {
					domainCalls, seedCalls, parserCalls = 0, 0, 0
					var args []string
					if invalid {
						args = append(args, "--seed=bad")
					}
					args = append(args, "a", "b", "c")
					limits := cli.AnalysisLimits{Diagnostics: limit}
					var diagnostics []cli.Diagnostic
					var truncated bool
					switch operation {
					case "Run":
						request := cli.RunRequest{Args: args, Limits: limits}
						err = app.Run(t.Context(), request)
					case "Inspect":
						var result cli.Inspection
						request := cli.InspectionRequest{Args: args, Limits: limits}
						result, err = app.Inspect(t.Context(), request)
						diagnostics, truncated = result.Diagnostics, result.Truncated
						if result.Status != cli.InspectionStatusRejected {
							t.Errorf("Inspect status = %v", result.Status)
						}
					case "Complete":
						args[len(args)-1] = ""
						var result cli.Completion
						request := cli.CompletionRequest{Args: args, Cursor: cli.CompletionCursor{Argument: len(args) - 1}, Limits: limits}
						result, err = app.Complete(t.Context(), request)
						diagnostics, truncated = result.Diagnostics, result.DiagnosticsTruncated
						if !result.Partial {
							t.Error("Complete returned a complete result")
						}
					}
					wantSeedCalls := 0
					wantCodes := []cli.DiagnosticCode{cli.DiagnosticInputParserFailure}
					if invalid {
						wantSeedCalls = 1
						wantCodes = append(wantCodes, cli.DiagnosticInputParserFailure)
					} else if operation != "Inspect" {
						wantCodes = []cli.DiagnosticCode{cli.DiagnosticMissingValue, cli.DiagnosticInputParserFailure}
					}
					wantTruncated := len(wantCodes) > limit
					wantCodes = wantCodes[:min(len(wantCodes), limit)]
					if domainCalls != 0 || seedCalls != wantSeedCalls || parserCalls != 1 || runCalls != 0 || !errors.Is(err, parserCause) || errors.Is(err, seedCause) != invalid {
						t.Errorf("%s limit %d calls domain/seed/parser/run=%d/%d/%d/%d cause seed=%t parser=%t", operation, limit, domainCalls, seedCalls, parserCalls, runCalls, errors.Is(err, seedCause), errors.Is(err, parserCause))
					}
					if invalid && !slices.Equal(argumentFailureLeaves(err), []error{seedCause, parserCause}) {
						t.Errorf("%s limit %d causes = %v", operation, limit, argumentFailureLeaves(err))
					}
					report := cli.Diagnostics(err)
					if !slices.Equal(argumentFailureCodes(report.Diagnostics), wantCodes) || report.Truncated != wantTruncated {
						t.Errorf("%s limit %d report codes=%v truncated=%t, want %v/%t", operation, limit, argumentFailureCodes(report.Diagnostics), report.Truncated, wantCodes, wantTruncated)
					}
					if operation != "Run" && (!slices.Equal(argumentFailureCodes(diagnostics), wantCodes) || truncated != wantTruncated) {
						t.Errorf("%s limit %d artifact codes=%v truncated=%t, want %v/%t", operation, limit, argumentFailureCodes(diagnostics), truncated, wantCodes, wantTruncated)
					}
				}
			}
		})
	}
}

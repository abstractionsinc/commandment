package conformance

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
)

func TestArgumentTokenRangeFailureCustodyAcrossInputFrontiers(t *testing.T) {
	t.Parallel()
	for _, frontier := range []string{"response", "trailing", "fixed"} {
		t.Run(frontier, func(t *testing.T) {
			t.Parallel()
			type config struct{ Language, Optional, Target, Tail string }
			one, two := errors.New("one-token failure"), errors.New("two-token failure")
			var calls [][]string
			definition := cli.Definition[struct{}]{
				Name: "tool",
				Declare: func(root *cli.CommandBuilder[struct{}]) {
					root.Dialect.ResponseFiles(true)
					root.Subcommands.Command(cli.Command[config]{
						Name: "child",
						Declare: func(child *cli.CommandBuilder[config]) {
							child.Dialect.ResponseFiles(true)
							language := child.Values.String(&child.Config.Language)
							child.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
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
								if frontier != "response" {
									form.String(&form.Config.Tail, "tail").Optional()
								}
							})
							if frontier == "fixed" {
								child.Shortcut(cli.CommandShortcut{Name: "quick", AppendArgs: []string{"c"}})
							}
						},
					})
				},
			}
			app, err := cli.Compile(definition)
			if err != nil {
				t.Fatal(err)
			}
			var loads int
			request := cli.CompletionRequest{
				Args: []string{"child", "a", "b", "", "c"}, Cursor: cli.CompletionCursor{Argument: 3},
				Limits: cli.AnalysisLimits{Diagnostics: 1},
			}
			var wantLoads int
			switch frontier {
			case "response":
				request.Args = []string{"child", "@prior", ""}
				request.Cursor.Argument = 2
				wantLoads = 1
				request.ResponseFiles.Load = func(_ context.Context, request cli.ResponseFileRequest) (cli.ResponseFile, error) {
					loads++
					if request.Path != "prior" {
						t.Errorf("load path = %q", request.Path)
					}
					return cli.ResponseFile{Key: "prior", Revision: cli.Revision("r1"), Content: []byte("a b")}, nil
				}
			case "fixed":
				request.Args = []string{"quick", "a", "b", ""}
			}
			result, err := app.Complete(t.Context(), request)
			if loads != wantLoads || !reflect.DeepEqual(calls, [][]string{{"a", "b"}, {"a"}}) {
				t.Fatalf("loads=%d want=%d, evaluated ranges=%q", loads, wantLoads, calls)
			}
			if got := argumentFailureLeaves(err); !slices.Equal(got, []error{two, one}) {
				t.Errorf("exact ordered causes = %v, want two then one", got)
			}
			report := cli.Diagnostics(err)
			wantCodes := []cli.DiagnosticCode{cli.DiagnosticInputParserFailure}
			if !result.Partial || result.DiagnosticsTruncated || report.Truncated || !slices.Equal(argumentFailureCodes(result.Diagnostics), wantCodes) || !slices.Equal(argumentFailureCodes(report.Diagnostics), wantCodes) {
				t.Errorf("partial=%t truncated=%t codes=%v, report=%+v", result.Partial, result.DiagnosticsTruncated, argumentFailureCodes(result.Diagnostics), report)
			}
		})
	}
}

func TestArgumentFailureAtDiagnosticLimit(t *testing.T) {
	t.Parallel()
	for _, unknownFirst := range []bool{false, true} {
		for _, parserFails := range []bool{false, true} {
			for _, limit := range []int{1, 2} {
				name := fmt.Sprintf("unknown-first=%t/failure=%t/limit=%d", unknownFirst, parserFails, limit)
				t.Run(name, func(t *testing.T) {
					t.Parallel()
					type config struct{ Argument string }
					cause := errors.New("argument parser failure")
					var calls, runs int
					definition := cli.Definition[config]{
						Name: "tool", Help: cli.HelpConfig{Disabled: true},
						Declare: func(root *cli.CommandBuilder[config]) {
							root.Dialect.FlagOrder(cli.FlagOrderInterspersed)
							value := root.Values.String(&root.Config.Argument)
							root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
								form.Tokens(value, "argument", cli.TokenLanguage[string]{
									Name: "argument", Count: cli.Count.Exactly(1),
									Parse: func(_ context.Context, tokens []string) (string, error) {
										calls++
										if parserFails {
											return "", cause
										}
										return tokens[0], nil
									},
									Format: func(value string) []string { return []string{value} },
								})
							})
						},
						Run: func(context.Context, *config) error { runs++; return nil },
					}
					app, err := cli.Compile(definition)
					if err != nil {
						t.Fatal(err)
					}
					args := []string{"arg", "--unknown=value"}
					if unknownFirst {
						slices.Reverse(args)
					}
					omittedRecovery := unknownFirst && limit == 1
					wantCalls := 1
					if omittedRecovery {
						wantCalls = 0
					}
					wantFailure := parserFails && !omittedRecovery
					limits := cli.AnalysisLimits{Diagnostics: limit}
					wantCodes := []cli.DiagnosticCode{cli.DiagnosticUnknownFlag}
					var wantCauses []error
					if wantFailure {
						wantCauses = []error{cause}
						if unknownFirst {
							wantCodes = append(wantCodes, cli.DiagnosticInputParserFailure)
						} else {
							wantCodes = []cli.DiagnosticCode{cli.DiagnosticInputParserFailure, cli.DiagnosticUnknownFlag}
						}
						wantCodes = wantCodes[:min(limit, len(wantCodes))]
					}
					wantForm := cli.ArgumentFormSelectionSelected
					if omittedRecovery {
						wantForm = cli.ArgumentFormSelectionNotEvaluated
					} else if wantFailure {
						wantForm = cli.ArgumentFormSelectionFailed
					}
					wantTruncated := omittedRecovery || (wantFailure && limit == 1)
					for _, inspect := range []bool{false, true} {
						calls = 0
						if inspect {
							var result cli.Inspection
							request := cli.InspectionRequest{Args: args, Limits: limits}
							result, err = app.Inspect(t.Context(), request)
							form := result.Commands[result.Selection.Command.Selected].ArgumentFormSelection.Outcome
							if result.Status != cli.InspectionStatusRejected || form != wantForm || result.Truncated != wantTruncated || !slices.Equal(argumentFailureCodes(result.Diagnostics), wantCodes) {
								t.Errorf("inspection status=%v form=%v truncated=%t codes=%v", result.Status, form, result.Truncated, argumentFailureCodes(result.Diagnostics))
							}
						} else {
							request := cli.RunRequest{Args: args, Limits: limits}
							err = app.Run(t.Context(), request)
						}
						if err == nil || calls != wantCalls || runs != 0 || errors.Is(err, cause) != wantFailure || (wantFailure && !slices.Equal(argumentFailureLeaves(err), wantCauses)) {
							t.Errorf("inspect=%t: err=%v calls=%d runs=%d causes=%v, want %v", inspect, err, calls, runs, argumentFailureLeaves(err), wantCauses)
						}
						report := cli.Diagnostics(err)
						if report.Truncated != wantTruncated || !slices.Equal(argumentFailureCodes(report.Diagnostics), wantCodes) {
							t.Errorf("inspect=%t: report=%+v", inspect, report)
						}
					}
				})
			}
		}
	}
}

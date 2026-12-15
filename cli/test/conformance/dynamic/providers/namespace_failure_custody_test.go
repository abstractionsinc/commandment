package conformance

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestProviderNamespaceRetainsSharedPrerequisiteFailure(t *testing.T) {
	t.Parallel()
	type config struct{ Seed string }
	seedCause := errors.New("shared prerequisite failure")
	providerCause := errors.New("independent provider failure")
	var seedCalls, peerCalls, runs int
	var blockedCalls [2]int
	var failing bool
	definition := cli.Definition[config]{
		Name: "tool", Help: cli.HelpConfig{Disabled: true},
		Declare: func(root *cli.CommandBuilder[config]) {
			seed := root.Values.Value(&root.Config.Seed, cli.ValueCodec[string]{Name: "seed", Parse: func(text string) (string, error) {
				seedCalls++
				if failing {
					return "", seedCause
				}
				return text, nil
			}, Format: func(text string) string { return text }, Snapshot: cli.Value.Assign[string]()})
			root.Flags.ValueFor(seed).Long("seed")
			for index, name := range []string{"first", "second"} {
				root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
					blockedCalls[index]++
					batch.Command(cli.Command[struct{}]{Name: name})
					return nil
				}, seed)
			}
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
				peerCalls++
				if failing {
					return providerCause
				}
				batch.Command(cli.Command[struct{}]{Name: "child", Run: func(context.Context, *struct{}) error { runs++; return nil }})
				return nil
			})
		},
	}
	app := clitest.Compile(t, definition)
	for _, fail := range []bool{false, true} {
		failing = fail
		for _, limit := range []int{1, 2, 8} {
			for _, operation := range []string{"Run", "Inspect", "Complete"} {
				seedCalls, peerCalls, runs = 0, 0, 0
				blockedCalls = [2]int{}
				limits := cli.AnalysisLimits{Diagnostics: limit}
				args := []string{"--seed=seed", "child"}
				var err error
				var artifact []cli.Diagnostic
				var truncated bool
				switch operation {
				case "Run":
					request := cli.RunRequest{Args: args, Limits: limits}
					err = app.Run(t.Context(), request)
				case "Inspect":
					var result cli.Inspection
					request := cli.InspectionRequest{Args: args, Limits: limits}
					result, err = app.Inspect(t.Context(), request)
					artifact, truncated = result.Diagnostics, result.Truncated
					if (result.Status == cli.InspectionStatusRejected) != fail {
						t.Errorf("Inspect: fail=%t status=%v", fail, result.Status)
					}
				case "Complete":
					var result cli.Completion
					request := cli.CompletionRequest{Args: args, Cursor: cli.CompletionCursor{Argument: 1, Byte: 5}, Limits: limits}
					result, err = app.Complete(t.Context(), request)
					artifact, truncated = result.Diagnostics, result.DiagnosticsTruncated
					if result.Partial != fail {
						t.Errorf("Complete: fail=%t partial=%t", fail, result.Partial)
					}
				}
				wantBlocked := [2]int{1, 1}
				if fail {
					wantBlocked = [2]int{}
				}
				wantRuns := 0
				if !fail && operation == "Run" {
					wantRuns = 1
				}
				if seedCalls != 1 || peerCalls != 1 || blockedCalls != wantBlocked || runs != wantRuns {
					t.Errorf("%s fail=%t limit=%d calls=%d/%d/%v/%d", operation, fail, limit, seedCalls, peerCalls, blockedCalls, runs)
				}
				if errors.Is(err, seedCause) != fail || errors.Is(err, providerCause) != fail || (err != nil) != fail {
					t.Errorf("%s fail=%t limit=%d err=%v", operation, fail, limit, err)
				}
				var want []cli.DiagnosticCode
				if fail {
					want = append(want, cli.DiagnosticCommandProviderFailure)
					if limit > 1 {
						want = append(want, cli.DiagnosticInputParserFailure)
					}
				}
				report := cli.Diagnostics(err)
				check := func(diagnostics []cli.Diagnostic, truncated bool) {
					t.Helper()
					var got []cli.DiagnosticCode
					for _, diagnostic := range diagnostics {
						got = append(got, diagnostic.Code)
					}
					if !slices.Equal(got, want) || truncated != (fail && limit == 1) {
						t.Errorf("%s fail=%t limit=%d diagnostics=%v want=%v truncated=%t", operation, fail, limit, got, want, truncated)
					}
				}
				check(report.Diagnostics, report.Truncated)
				if operation != "Run" {
					check(artifact, truncated)
				}
			}
		}
	}
}

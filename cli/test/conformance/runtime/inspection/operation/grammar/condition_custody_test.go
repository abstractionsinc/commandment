package conformance

import (
	"context"
	"errors"
	"io"
	"slices"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestDecisiveConditionRetainsDemandedFailure(t *testing.T) {
	t.Parallel()
	type config struct {
		Seed, Other   string
		Guard, Second bool
	}
	for _, kind := range []string{"availability", "default"} {
		for _, fail := range []bool{false, true} {
			cause := errors.New("condition prerequisite parser failure")
			calls, runs := 0, 0
			run := func(context.Context, *config) error { runs++; return nil }
			definition := cli.Definition[config]{Name: "tool", Run: run, Declare: func(root *cli.CommandBuilder[config]) {
				seed := root.Values.Value(&root.Config.Seed, cli.ValueCodec[string]{Name: "seed", Parse: func(value string) (string, error) {
					calls++
					if fail {
						return "", cause
					}
					return value, nil
				}, Format: func(value string) string { return value }, Snapshot: cli.Value.Assign[string]()})
				root.Flags.ValueFor(seed).Long("seed")
				other := root.Values.String(&root.Config.Other)
				root.Flags.ValueFor(other).Long("other")
				condition := root.When.Any(root.When.Resolved(seed), root.When.Resolved(other))
				if kind == "availability" {
					guard := root.Flags.Bool(&root.Config.Guard)
					guard.Long("guard")
					guard.AvailableWhen(condition)
					second := root.Flags.Bool(&root.Config.Second)
					second.Long("second")
					second.AvailableWhen(condition)
				} else {
					root.Subcommands.Command(cli.Command[config]{Name: "child", Run: run}).DefaultWhen(condition)
				}
			}}
			app := clitest.Compile(t, definition)
			args := []string{"--seed=bad", "--other=ok"}
			if kind == "availability" {
				args = append(args, "--guard", "--second")
			}
			for _, protocol := range []string{"Run", "Inspect", "Complete"} {
				for _, tail := range []string{"", "--help", "--unknown"} {
					if kind == "default" && tail != "" {
						continue
					}
					calls, runs = 0, 0
					input := slices.Clone(args)
					if tail != "" {
						input = append(input, tail)
					}
					var err error
					switch protocol {
					case "Run":
						request := cli.RunRequest{Args: input, Stdout: io.Discard, Limits: cli.AnalysisLimits{Diagnostics: 2}}
						err = app.Run(t.Context(), request)
					case "Inspect":
						request := cli.InspectionRequest{Args: input, Limits: cli.AnalysisLimits{Diagnostics: 2}}
						_, err = app.Inspect(t.Context(), request)
					case "Complete":
						request := cli.CompletionRequest{Args: append(input, ""), Cursor: cli.CompletionCursor{Argument: len(input)}, Limits: cli.AnalysisLimits{Diagnostics: 2}}
						_, err = app.Complete(t.Context(), request)
					}
					// The default selection need not participate at a completion cursor.
					// Check the cause whenever the operation actually demands the parser.
					if calls == 0 && kind == "default" && protocol == "Complete" {
						continue
					}
					if calls != 1 || errors.Is(err, cause) != fail || (fail && runs != 0) {
						t.Errorf("kind=%s fail=%t protocol=%s tail=%q calls=%d runs=%d cause=%t err=%v", kind, fail, protocol, tail, calls, runs, errors.Is(err, cause), err)
					}
					var codes []cli.DiagnosticCode
					for _, item := range cli.Diagnostics(err).Diagnostics {
						codes = append(codes, item.Code)
					}
					want := []cli.DiagnosticCode(nil)
					if tail == "--unknown" {
						want = append(want, cli.DiagnosticUnknownFlag)
					}
					if fail {
						want = append(want, cli.DiagnosticInputParserFailure)
					}
					if !slices.Equal(codes, want) || cli.Diagnostics(err).Truncated {
						t.Errorf("kind=%s fail=%t protocol=%s tail=%q codes=%v want=%v", kind, fail, protocol, tail, codes, want)
					}
				}
			}
		}
	}
}

func TestCompletionPresentationRetainsDecisiveConditionFailure(t *testing.T) {
	t.Parallel()
	type config struct {
		Seed, Other, Target, Positional string
		Guard                           bool
	}
	for _, fail := range []bool{false, true} {
		cause := errors.New("presentation prerequisite parser failure")
		calls := 0
		definition := cli.Definition[config]{Name: "tool", Declare: func(root *cli.CommandBuilder[config]) {
			seed := root.Values.Value(&root.Config.Seed, cli.ValueCodec[string]{Name: "seed", Parse: func(value string) (string, error) {
				calls++
				if fail {
					return "", cause
				}
				return value, nil
			}, Format: func(value string) string { return value }, Snapshot: cli.Value.Assign[string]()})
			root.Flags.ValueFor(seed).Long("seed")
			other := root.Values.String(&root.Config.Other)
			root.Flags.ValueFor(other).Long("other")
			guard := root.Flags.Bool(&root.Config.Guard)
			guard.Long("guard")
			guard.AvailableWhen(root.When.Any(root.When.Resolved(seed), root.When.Resolved(other)))
			root.Flags.String(&root.Config.Target).Long("target")
			positional := root.Values.String(&root.Config.Positional)
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
				form.ValueFor(positional, "TARGET")
			})
		}, Run: func(context.Context, *config) error { return nil }}
		app := clitest.Compile(t, definition)
		for _, tail := range [][]string{{""}, {"", "--guard"}, {"--target", ""}} {
			calls = 0
			args := append([]string{"--seed=bad", "--other=ok"}, tail...)
			cursor := slices.Index(args, "")
			request := cli.CompletionRequest{Args: args, Cursor: cli.CompletionCursor{Argument: cursor}}
			result, err := app.Complete(t.Context(), request)
			var codes []cli.DiagnosticCode
			for _, diagnostic := range result.Diagnostics {
				codes = append(codes, diagnostic.Code)
			}
			var want []cli.DiagnosticCode
			if fail {
				want = append(want, cli.DiagnosticInputParserFailure)
			}
			if calls != 1 || errors.Is(err, cause) != fail || result.Partial != fail || !slices.Equal(codes, want) {
				t.Errorf("fail=%t tail=%q calls=%d partial=%t codes=%v cause=%t err=%v", fail, tail, calls, result.Partial, codes, errors.Is(err, cause), err)
			}
		}
	}
}

// A later incomplete provider namespace cannot replace a failure already
// established by grammar, even when a new settlement population succeeds.
func TestBlockedProviderRetainsEarlierConditionFailure(t *testing.T) {
	t.Parallel()
	type config struct {
		Seed, Other, Source string
		Guard, Second       bool
	}
	cause := errors.New("earlier condition parser failure")
	sourceCause := errors.New("independent provider prerequisite failure")
	var calls, sourceCalls, providers, runs int
	definition := cli.Definition[config]{
		Name: "tool", Help: cli.HelpConfig{Disabled: true},
		Declare: func(root *cli.CommandBuilder[config]) {
			seed := root.Values.Value(&root.Config.Seed, cli.ValueCodec[string]{Name: "seed", Parse: func(text string) (string, error) {
				calls++
				if text == "bad" {
					return "", cause
				}
				return text, nil
			}, Format: func(text string) string { return text }, Snapshot: cli.Value.Assign[string]()})
			root.Values.ResolveWith(seed, cli.Value.KeepLast())
			root.Flags.ValueFor(seed).Occurrences(cli.Count.Between(1, 2)).Long("seed")
			other := root.Values.String(&root.Config.Other)
			root.Flags.ValueFor(other).Long("other")
			condition := root.When.Any(root.When.Resolved(seed), root.When.Resolved(other))
			guard := root.Flags.Bool(&root.Config.Guard)
			guard.Long("guard")
			guard.AvailableWhen(condition)
			second := root.Flags.Bool(&root.Config.Second)
			second.Long("second")
			second.AvailableWhen(condition)
			source := root.Values.Value(&root.Config.Source, cli.ValueCodec[string]{Name: "source", Parse: func(text string) (string, error) {
				sourceCalls++
				if text == "bad" {
					return "", sourceCause
				}
				return text, nil
			}, Format: func(text string) string { return text }, Snapshot: cli.Value.Assign[string]()})
			root.Flags.ValueFor(source).Long("source")
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
				providers++
				batch.Command(cli.Command[struct{}]{Name: "child", Run: func(context.Context, *struct{}) error { runs++; return nil }})
				return nil
			}, source)
		},
	}
	app := clitest.Compile(t, definition)
	for _, first := range []string{"bad", "good"} {
		for _, source := range []string{"", "ready", "bad"} {
			args := []string{"--seed=" + first, "--other=ok", "--guard", "--seed=good", "--second"}
			if source != "" {
				args = append(args, "--source="+source)
			}
			args = append(args, "child")
			for _, limit := range []int{1, 2, 8} {
				calls, sourceCalls, providers, runs = 0, 0, 0, 0
				request := cli.RunRequest{Args: args, Limits: cli.AnalysisLimits{Diagnostics: limit}}
				err := app.Run(t.Context(), request)
				wantProviders, wantRuns := 0, 0
				if source == "ready" && (first == "good" || limit > 1) {
					wantProviders = 1
				}
				if source == "ready" && first == "good" {
					wantRuns = 1
				}
				wantCalls := 2
				if first == "bad" && limit == 1 {
					wantCalls = 1
				}
				wantSourceCalls := 0
				if source != "" && (first == "good" || limit > 1) {
					wantSourceCalls = 1
				}
				sourceFailed := source == "bad" && wantSourceCalls != 0
				if sourceCalls != wantSourceCalls || errors.Is(err, sourceCause) != sourceFailed {
					t.Errorf("first=%s source=%s limit=%d source calls=%d/%d cause=%t err=%v", first, source, limit, sourceCalls, wantSourceCalls, errors.Is(err, sourceCause), err)
				}
				if calls != wantCalls || providers != wantProviders || runs != wantRuns || errors.Is(err, cause) != (first == "bad") {
					t.Errorf("first=%s source=%s limit=%d calls=%d/%d providers=%d/%d runs=%d/%d cause=%t err=%v", first, source, limit, calls, wantCalls, providers, wantProviders, runs, wantRuns, errors.Is(err, cause), err)
				}
				report := cli.Diagnostics(err)
				var codes []cli.DiagnosticCode
				for _, diagnostic := range report.Diagnostics {
					codes = append(codes, diagnostic.Code)
				}
				var want []cli.DiagnosticCode
				if first == "bad" {
					want = []cli.DiagnosticCode{cli.DiagnosticInputParserFailure}
				} else if source == "" {
					want = []cli.DiagnosticCode{cli.DiagnosticMissingValue}
				}
				if sourceFailed {
					want = append(want, cli.DiagnosticInputParserFailure)
				}
				if !slices.Equal(codes, want) || report.Truncated != (first == "bad" && limit == 1) || (err != nil) != (len(want) != 0) {
					t.Errorf("first=%s source=%s limit=%d diagnostics=%v want=%v truncated=%t err=%v", first, source, limit, codes, want, report.Truncated, err)
				}
			}
		}
	}
}

package conformance

import (
	"context"
	"errors"
	"io"
	"slices"
	"strconv"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
)

func TestIndependentDomainPrerequisiteFailureCustody(t *testing.T) {
	t.Parallel()
	for _, positional := range []bool{false, true} {
		name := "flags"
		if positional {
			name = "arguments"
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			type config struct{ Seed, First, Second string }
			domainCause, seedCause := errors.New("domain failure"), errors.New("seed failure")
			var domainCalls, seedCalls, blockedCalls, runCalls int
			var fail bool
			definition := cli.Definition[config]{
				Name: "tool", Help: cli.HelpConfig{Disabled: true},
				Declare: func(root *cli.CommandBuilder[config]) {
					seed := root.Values.Value(&root.Config.Seed, cli.ValueCodec[string]{
						Name: "seed", Parse: func(text string) (string, error) {
							seedCalls++
							if fail {
								return "", seedCause
							}
							return text, nil
						},
						Format: func(value string) string { return value }, Snapshot: cli.Value.Assign[string](),
					})
					root.Flags.ValueFor(seed).Long("seed")
					first := root.Values.Value(&root.Config.First, root.Values.Domain(func(_ context.Context, _ *config, _ cli.Dependencies, builder *cli.ValueDomainBuilder[string]) error {
						domainCalls++
						if fail {
							return domainCause
						}
						builder.Value("a", "a")
						return nil
					}))
					second := root.Values.Value(&root.Config.Second, root.Values.Domain(func(_ context.Context, _ *config, _ cli.Dependencies, builder *cli.ValueDomainBuilder[string]) error {
						blockedCalls++
						builder.Value("b", "b")
						return nil
					}, seed))
					if positional {
						root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
							form.ValueFor(first, "first")
							form.ValueFor(second, "second")
						})
					} else {
						root.Flags.ValueFor(first).Long("first")
						root.Flags.ValueFor(second).Long("second")
					}
				},
				Run: func(_ context.Context, cfg *config) error {
					runCalls++
					if cfg.Seed != "seed" || cfg.First != "a" || cfg.Second != "b" {
						t.Errorf("handler configuration = %+v", cfg)
					}
					return nil
				},
			}
			app, err := cli.Compile(definition)
			if err != nil {
				t.Fatal(err)
			}
			args := []string{"--seed=seed", "--first=a", "--second=b"}
			if positional {
				args = []string{"--seed=seed", "a", "b"}
			}
			for _, failing := range []bool{false, true} {
				fail = failing
				for _, limit := range []int{1, 2, 3} {
					limits := cli.AnalysisLimits{Diagnostics: limit}
					for _, operation := range []string{"Run", "Inspect"} {
						domainCalls, seedCalls, blockedCalls, runCalls = 0, 0, 0, 0
						var result cli.Inspection
						if operation == "Run" {
							request := cli.RunRequest{Args: args, Limits: limits}
							err = app.Run(t.Context(), request)
						} else {
							request := cli.InspectionRequest{Args: args, Limits: limits}
							result, err = app.Inspect(t.Context(), request)
						}
						if !fail {
							if err != nil || domainCalls != 1 || seedCalls != 1 || blockedCalls != 1 {
								t.Fatalf("%s success: err=%v calls=%d/%d/%d", operation, err, domainCalls, seedCalls, blockedCalls)
							}
							if operation == "Run" && runCalls != 1 || operation == "Inspect" && result.Status != cli.InspectionStatusReady {
								t.Fatalf("%s success: run calls=%d status=%v", operation, runCalls, result.Status)
							}
							continue
						}
						if domainCalls != 1 || seedCalls != 1 || blockedCalls != 0 || runCalls != 0 {
							t.Errorf("%s failure calls = %d/%d/%d/%d", operation, domainCalls, seedCalls, blockedCalls, runCalls)
						}
						assertDomainPeerFailures(t, operation, limit, err, domainCause, seedCause)
						if operation == "Inspect" && (result.Status != cli.InspectionStatusRejected || result.Truncated != (limit < 2) || !slices.Equal(domainPeerCodes(result.Diagnostics), domainPeerExpectedCodes(limit))) {
							t.Errorf("Inspect failure: status=%v truncated=%t codes=%v", result.Status, result.Truncated, domainPeerCodes(result.Diagnostics))
						}
					}
				}
			}
		})
	}
}

func TestCompletionDomainPeerFailureCustody(t *testing.T) {
	t.Parallel()
	for _, kind := range []string{"direct", "typed", "both"} {
		t.Run(kind, func(t *testing.T) {
			t.Parallel()
			type config struct{ Seed, First, Second, Target, Other string }
			domainCause, seedCause := errors.New("domain failure"), errors.New("seed failure")
			var domainCalls, seedCalls, blockedCalls, targetCalls int
			definition := cli.Definition[config]{
				Name: "tool", Help: cli.HelpConfig{Disabled: true},
				Declare: func(root *cli.CommandBuilder[config]) {
					seed := root.Values.Value(&root.Config.Seed, cli.ValueCodec[string]{
						Name: "seed", Parse: func(string) (string, error) { seedCalls++; return "", seedCause },
						Format: func(value string) string { return value }, Snapshot: cli.Value.Assign[string](),
					})
					root.Flags.ValueFor(seed).Long("seed")
					first := root.Values.Value(&root.Config.First, root.Values.Domain(func(context.Context, *config, cli.Dependencies, *cli.ValueDomainBuilder[string]) error {
						domainCalls++
						return domainCause
					}))
					root.Flags.ValueFor(first).Long("first")
					second := root.Values.Value(&root.Config.Second, root.Values.Domain(func(context.Context, *config, cli.Dependencies, *cli.ValueDomainBuilder[string]) error {
						blockedCalls++
						return nil
					}, seed))
					root.Flags.ValueFor(second).Long("second")
					if kind != "typed" {
						target := root.Values.Value(&root.Config.Target, root.Values.Domain(func(context.Context, *config, cli.Dependencies, *cli.ValueDomainBuilder[string]) error {
							targetCalls++
							return nil
						}, first, second))
						root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) { form.ValueFor(target, "target") })
					}
					if kind != "direct" {
						other := root.Values.String(&root.Config.Other)
						root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
							form.ValueFor(other, "other").CompleteBy(func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
								targetCalls++
								return cli.CompletionContribution{}, nil
							}).From(first, second)
						})
					}
				},
			}
			app, err := cli.Compile(definition)
			if err != nil {
				t.Fatal(err)
			}
			for _, limit := range []int{1, 2, 3} {
				t.Run(strconv.Itoa(limit), func(t *testing.T) {
					domainCalls, seedCalls, blockedCalls, targetCalls = 0, 0, 0, 0
					request := cli.CompletionRequest{
						Args: []string{"--seed=bad", "--first=a", "--second=b", ""}, Cursor: cli.CompletionCursor{Argument: 3},
						Limits: cli.AnalysisLimits{Diagnostics: limit},
					}
					result, err := app.Complete(t.Context(), request)
					if domainCalls != 1 || seedCalls != 1 || blockedCalls != 0 || targetCalls != 0 {
						t.Errorf("calls = %d/%d/%d/%d", domainCalls, seedCalls, blockedCalls, targetCalls)
					}
					assertDomainPeerFailures(t, "Complete", limit, err, domainCause, seedCause)
					if !result.Partial || result.DiagnosticsTruncated != (limit < 2) || !slices.Equal(domainPeerCodes(result.Diagnostics), domainPeerExpectedCodes(limit)) {
						t.Errorf("partial=%t truncated=%t codes=%v", result.Partial, result.DiagnosticsTruncated, domainPeerCodes(result.Diagnostics))
					}
				})
			}
		})
	}
}

// Help settles the demanded namespace prerequisites before rendering. The
// failed prerequisite and the independent failed domain both preclude Help.
func TestHelpDomainPeerFailureCustody(t *testing.T) {
	t.Parallel()
	type config struct{ Seed, First, Second string }
	domainCause, seedCause := errors.New("domain failure"), errors.New("seed failure")
	var domainCalls, seedCalls, blockedCalls, providerCalls, renderCalls int
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{Renderer: func(context.Context, cli.HelpPage, cli.TextFormat) (string, error) {
			renderCalls++
			return "help", nil
		}},
		Declare: func(root *cli.CommandBuilder[config]) {
			seed := root.Values.Value(&root.Config.Seed, cli.ValueCodec[string]{
				Name: "seed", Parse: func(string) (string, error) { seedCalls++; return "", seedCause },
				Format: func(value string) string { return value }, Snapshot: cli.Value.Assign[string](),
			})
			root.Flags.ValueFor(seed).Long("seed")
			first := root.Values.Value(&root.Config.First, root.Values.Domain(func(context.Context, *config, cli.Dependencies, *cli.ValueDomainBuilder[string]) error {
				domainCalls++
				return domainCause
			}))
			root.Flags.ValueFor(first).Long("first")
			second := root.Values.Value(&root.Config.Second, root.Values.Domain(func(context.Context, *config, cli.Dependencies, *cli.ValueDomainBuilder[string]) error {
				blockedCalls++
				return nil
			}, seed))
			root.Flags.ValueFor(second).Long("second")
			root.Subcommands.CommandsFrom(func(context.Context, *cli.CommandBatch[config]) error {
				providerCalls++
				return nil
			}, first, second)
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatal(err)
	}
	for _, limit := range []int{1, 2, 3} {
		domainCalls, seedCalls, blockedCalls, providerCalls, renderCalls = 0, 0, 0, 0, 0
		request := cli.RunRequest{
			Args: []string{"--seed=bad", "--first=a", "--second=b", "--help"}, Stdout: io.Discard,
			Limits: cli.AnalysisLimits{Diagnostics: limit},
		}
		err := app.Run(t.Context(), request)
		if domainCalls != 1 || seedCalls != 1 || blockedCalls != 0 || providerCalls != 0 || renderCalls != 0 {
			t.Errorf("calls = %d/%d/%d/%d/%d", domainCalls, seedCalls, blockedCalls, providerCalls, renderCalls)
		}
		assertDomainPeerFailures(t, "Help", limit, err, domainCause, seedCause)
	}
}

func domainPeerExpectedCodes(limit int) []cli.DiagnosticCode {
	return []cli.DiagnosticCode{cli.DiagnosticValueDomainProvisionFailure, cli.DiagnosticInputParserFailure}[:min(limit, 2)]
}

func domainPeerCodes(diagnostics []cli.Diagnostic) []cli.DiagnosticCode {
	codes := make([]cli.DiagnosticCode, len(diagnostics))
	for i, diagnostic := range diagnostics {
		codes[i] = diagnostic.Code
	}
	return codes
}

func assertDomainPeerFailures(t *testing.T, operation string, limit int, err, domainCause, seedCause error) {
	t.Helper()
	if got := domainPeerLeaves(err); !slices.Equal(got, []error{domainCause, seedCause}) {
		t.Errorf("%s exact ordered causes = %v, want domain then seed", operation, got)
	}
	report := cli.Diagnostics(err)
	if report.Truncated != (limit < 2) || !slices.Equal(domainPeerCodes(report.Diagnostics), domainPeerExpectedCodes(limit)) {
		t.Errorf("%s report truncated=%t codes=%v", operation, report.Truncated, domainPeerCodes(report.Diagnostics))
	}
}

func domainPeerLeaves(err error) []error {
	if err == nil {
		return nil
	}
	if joined, ok := err.(interface{ Unwrap() []error }); ok {
		var leaves []error
		for _, child := range joined.Unwrap() {
			leaves = append(leaves, domainPeerLeaves(child)...)
		}
		return leaves
	}
	if wrapper, ok := err.(interface{ Unwrap() error }); ok {
		return domainPeerLeaves(wrapper.Unwrap())
	}
	return []error{err}
}

// A grammar condition and the materialization frontier can observe the same
// failed prerequisite. Neither observation constitutes a second evaluation.
func TestConditionDomainPeerFailureCustody(t *testing.T) {
	t.Parallel()
	for _, response := range []bool{false, true} {
		name := "arguments"
		if response {
			name = "response"
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			type config struct{ Seed, First, Second, Target string }
			domainCause, seedCause := errors.New("domain failure"), errors.New("seed failure")
			var domainCalls, seedCalls, blockedCalls, runCalls, loads int
			var fail bool
			definition := cli.Definition[config]{
				Name: "tool", Help: cli.HelpConfig{Disabled: true},
				Declare: func(root *cli.CommandBuilder[config]) {
					root.Dialect.ResponseFiles(true)
					seed := root.Values.Value(&root.Config.Seed, cli.ValueCodec[string]{
						Name: "seed", Parse: func(text string) (string, error) {
							seedCalls++
							if fail {
								return "", seedCause
							}
							return text, nil
						}, Format: func(value string) string { return value }, Snapshot: cli.Value.Assign[string](),
					})
					root.Flags.ValueFor(seed).Long("seed")
					first := root.Values.Value(&root.Config.First, root.Values.Domain(func(_ context.Context, _ *config, _ cli.Dependencies, builder *cli.ValueDomainBuilder[string]) error {
						domainCalls++
						if fail {
							return domainCause
						}
						builder.Value("a", "a")
						return nil
					}))
					root.Flags.ValueFor(first).Long("first")
					second := root.Values.Value(&root.Config.Second, root.Values.Domain(func(_ context.Context, _ *config, _ cli.Dependencies, builder *cli.ValueDomainBuilder[string]) error {
						blockedCalls++
						builder.Value("b", "b")
						return nil
					}, seed))
					root.Flags.ValueFor(second).Long("second")
					flag := root.Flags.String(&root.Config.Target)
					flag.Long("target")
					flag.AvailableWhen(root.When.All(root.When.Resolved(first), root.When.Resolved(second), root.When.Resolved(seed)))
				}, Run: func(_ context.Context, cfg *config) error {
					runCalls++
					if cfg.Target != "x" {
						t.Errorf("target = %q", cfg.Target)
					}
					return nil
				},
			}
			app, err := cli.Compile(definition)
			if err != nil {
				t.Fatal(err)
			}
			args := []string{"--seed=seed", "--first=a", "--second=b", "--target=x"}
			var access cli.ResponseFileAccess
			wantLoads := 0
			if response {
				args = []string{"@prior"}
				wantLoads = 1
				access.Load = func(_ context.Context, request cli.ResponseFileRequest) (cli.ResponseFile, error) {
					loads++
					if request.Path != "prior" {
						t.Errorf("load path = %q", request.Path)
					}
					return cli.ResponseFile{Key: "prior", Revision: cli.Revision("r1"), Content: []byte("--seed=seed --first=a --second=b --target=x")}, nil
				}
			}
			for _, failing := range []bool{false, true} {
				fail = failing
				for _, limit := range []int{1, 2, 3, 4} {
					for _, operation := range []string{"Run", "Inspect", "Complete"} {
						loads, domainCalls, seedCalls, blockedCalls, runCalls = 0, 0, 0, 0, 0
						limits := cli.AnalysisLimits{Diagnostics: limit}
						var inspection cli.Inspection
						var completion cli.Completion
						switch operation {
						case "Run":
							request := cli.RunRequest{Args: args, ResponseFiles: access, Limits: limits}
							err = app.Run(t.Context(), request)
						case "Inspect":
							request := cli.InspectionRequest{Args: args, ResponseFiles: access, Limits: limits}
							inspection, err = app.Inspect(t.Context(), request)
						case "Complete":
							request := cli.CompletionRequest{Args: append(slices.Clone(args), ""), Cursor: cli.CompletionCursor{Argument: len(args)}, ResponseFiles: access, Limits: limits}
							completion, err = app.Complete(t.Context(), request)
						}
						if loads != wantLoads || domainCalls != 1 || seedCalls != 1 {
							t.Fatalf("%s loads=%d domain=%d seed=%d", operation, loads, domainCalls, seedCalls)
						}
						if !fail {
							if err != nil || blockedCalls != 1 || (operation == "Run" && runCalls != 1) || (operation == "Inspect" && inspection.Status != cli.InspectionStatusReady) || (operation == "Complete" && completion.Partial) {
								t.Fatalf("%s successful control: err=%v blocked=%d run=%d status=%v partial=%t", operation, err, blockedCalls, runCalls, inspection.Status, completion.Partial)
							}
							continue
						}
						if blockedCalls != 0 || runCalls != 0 {
							t.Errorf("%s blocked=%d run=%d", operation, blockedCalls, runCalls)
						}
						wantCauses := []error{domainCause, seedCause}
						wantCodes := []cli.DiagnosticCode{cli.DiagnosticValueDomainProvisionFailure, cli.DiagnosticInputParserFailure, cli.DiagnosticInvalidValue}
						if operation == "Complete" {
							wantCauses = []error{seedCause, domainCause}
							wantCodes = []cli.DiagnosticCode{cli.DiagnosticInvalidValue, cli.DiagnosticInputParserFailure, cli.DiagnosticValueDomainProvisionFailure}
						}
						if got := domainPeerLeaves(err); !slices.Equal(got, wantCauses) {
							t.Errorf("%s exact causes=%v want=%v", operation, got, wantCauses)
						}
						report := cli.Diagnostics(err)
						wantCodes = wantCodes[:min(limit, len(wantCodes))]
						if !slices.Equal(domainPeerCodes(report.Diagnostics), wantCodes) || report.Truncated != (limit < 3) {
							t.Errorf("%s limit=%d report codes=%v truncated=%t", operation, limit, domainPeerCodes(report.Diagnostics), report.Truncated)
						}
						if operation == "Inspect" && (inspection.Status != cli.InspectionStatusRejected || inspection.Truncated != (limit < 3) || !slices.Equal(domainPeerCodes(inspection.Diagnostics), wantCodes)) {
							t.Errorf("Inspect limit=%d status=%v codes=%v truncated=%t", limit, inspection.Status, domainPeerCodes(inspection.Diagnostics), inspection.Truncated)
						}
						if operation == "Complete" && (!completion.Partial || completion.DiagnosticsTruncated != (limit < 3) || !slices.Equal(domainPeerCodes(completion.Diagnostics), wantCodes)) {
							t.Errorf("Complete limit=%d partial=%t codes=%v truncated=%t", limit, completion.Partial, domainPeerCodes(completion.Diagnostics), completion.DiagnosticsTruncated)
						}
						for _, diagnostic := range report.Diagnostics {
							if diagnostic.Code != cli.DiagnosticInputParserFailure {
								continue
							}
							if len(diagnostic.Origins) != 1 {
								t.Fatalf("%s parser origins=%v", operation, diagnostic.Origins)
							}
							origin, ok := report.Origins[diagnostic.Origins[0]]
							source, sourceOK := report.Sources[origin.Span.Source]
							if !ok || !sourceOK || diagnostic.InputSource != origin.Span.Source || (response && source.Kind != cli.InputKindResponseFile) {
								t.Errorf("%s parser provenance origin=%+v source=%+v", operation, origin, source)
							}
						}
					}
				}
			}
		})
	}
}

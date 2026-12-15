package conformance

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
)

// The suffix recognizer's tentative allocation is not a second invocation.
// A rejected input can prune that allocation; an operational callback failure
// must remain observable without discarding an independent completion item.
func TestCompletionSuffixFailureCustody(t *testing.T) {
	t.Parallel()
	type config struct {
		Seed, Other, First, Target string
		Guard                      bool
	}
	for _, kind := range []string{"parser", "domain"} {
		for _, mode := range []string{"success", "failure", "rejection"} {
			if kind == "domain" && mode == "rejection" {
				continue
			}
			t.Run(kind+"/"+mode, func(t *testing.T) {
				t.Parallel()
				cause := errors.New("suffix callback failed")
				calls, completes := 0, 0
				definition := cli.Definition[config]{Name: "tool", Declare: func(root *cli.CommandBuilder[config]) {
					root.Dialect.FlagOrder(cli.FlagOrderInterspersed)
					var language cli.ValueLanguage[string] = cli.ValueCodec[string]{Name: "seed", Parse: func(text string) (string, error) {
						calls++
						switch mode {
						case "failure":
							return "", cause
						case "rejection":
							return "", cli.Rejection.Message("rejected", "invalid seed", cli.Rejection.At(0, 0, len(text)))
						default:
							return text, nil
						}
					}, Format: func(text string) string { return text }, Snapshot: cli.Value.Assign[string]()}
					if kind == "domain" {
						language = root.Values.Domain(func(_ context.Context, _ *config, _ cli.Dependencies, builder *cli.ValueDomainBuilder[string]) error {
							calls++
							if mode == "failure" {
								return cause
							}
							builder.Value("bad", "bad")
							return nil
						})
					}
					seed := root.Values.Value(&root.Config.Seed, language)
					root.Flags.ValueFor(seed).Long("seed")
					guard := root.Flags.Bool(&root.Config.Guard)
					guard.Long("guard")
					other := root.Values.String(&root.Config.Other)
					root.Flags.ValueFor(other).Long("other")
					guard.AvailableWhen(root.When.Any(root.When.Resolved(seed), root.When.Resolved(other)))
					first := root.Values.String(&root.Config.First)
					target := root.Values.String(&root.Config.Target)
					root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
						form.ValueFor(first, "FIRST")
						form.ValueFor(target, "TARGET").CompleteBy(func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
							completes++
							return cli.CompletionContribution{Candidates: []cli.CompletionCandidate{{Value: "candidate"}}}, nil
						})
					})
				}}
				app, err := cli.Compile(definition)
				if err != nil {
					t.Fatal(err)
				}
				for _, limit := range []int{1, 2, 8} {
					calls, completes = 0, 0
					request := cli.CompletionRequest{Args: []string{"first", "", "--seed=bad", "--other=ok", "--guard"}, Cursor: cli.CompletionCursor{Argument: 1}, Limits: cli.AnalysisLimits{Diagnostics: limit}}
					result, err := app.Complete(t.Context(), request)
					failed := mode == "failure"
					if calls != 1 || completes != 1 || (err != nil) != failed || errors.Is(err, cause) != failed || result.Partial != failed || !slices.ContainsFunc(result.Items, func(item cli.CompletionItem) bool { return item.Value == "candidate" }) {
						t.Errorf("limit=%d calls=%d completions=%d cause=%t partial=%t items=%v err=%v", limit, calls, completes, errors.Is(err, cause), result.Partial, result.Items, err)
					}
					count := 0
					if failed {
						count = 1
					}
					report := cli.Diagnostics(err)
					if len(report.Diagnostics) != count || len(result.Diagnostics) != count || report.Truncated || result.DiagnosticsTruncated {
						t.Errorf("limit=%d report=%v artifact=%v truncated=%t/%t", limit, report.Diagnostics, result.Diagnostics, report.Truncated, result.DiagnosticsTruncated)
					}
					if failed && len(report.Diagnostics) == 1 && len(result.Diagnostics) == 1 {
						code := cli.DiagnosticInputParserFailure
						if kind == "domain" {
							code = cli.DiagnosticValueDomainProvisionFailure
						}
						if report.Diagnostics[0].Code != code || result.Diagnostics[0].Code != code {
							t.Errorf("diagnostic class: %v/%v, want %v", report.Diagnostics[0].Code, result.Diagnostics[0].Code, code)
						}
					}
				}
			})
		}
	}
}

// Distinct settlement populations are not necessarily distinct callback
// evaluations. Conversely, a shared application error is not shared custody.
func TestSettlementFailureUsesEvaluationIdentity(t *testing.T) {
	t.Parallel()
	type config struct {
		Seed, Other   string
		Guard, Second bool
	}
	for _, policy := range []struct {
		name   string
		policy cli.ResolutionPolicy
		calls  int
	}{{"first", cli.Value.KeepFirst(), 1}, {"last", cli.Value.KeepLast(), 2}} {
		for _, mode := range []string{"success", "failure", "recovery"} {
			t.Run(policy.name+"/"+mode, func(t *testing.T) {
				t.Parallel()
				cause := errors.New("shared application error")
				calls, runs := 0, 0
				definition := cli.Definition[config]{Name: "tool", Declare: func(root *cli.CommandBuilder[config]) {
					seed := root.Values.Value(&root.Config.Seed, cli.ValueCodec[string]{Name: "seed", Parse: func(text string) (string, error) {
						calls++
						if mode == "failure" || mode == "recovery" && text == "bad" {
							return "", cause
						}
						return text, nil
					}, Format: func(text string) string { return text }, Snapshot: cli.Value.Assign[string]()})
					root.Values.ResolveWith(seed, policy.policy)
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
				}, Run: func(context.Context, *config) error { runs++; return nil }}
				app, err := cli.Compile(definition)
				if err != nil {
					t.Fatal(err)
				}
				want := 0
				if mode == "failure" {
					want = policy.calls
				} else if mode == "recovery" {
					want = 1
				}
				args := []string{"--seed=bad", "--other=ok", "--guard", "--seed=ignored", "--second"}
				for _, protocol := range []string{"Run", "Inspect", "Complete"} {
					for _, limit := range []int{2, 8} {
						calls, runs = 0, 0
						var diagnostics []cli.Diagnostic
						var truncated bool
						switch protocol {
						case "Run":
							request := cli.RunRequest{Args: args, Limits: cli.AnalysisLimits{Diagnostics: limit}}
							err = app.Run(t.Context(), request)
						case "Inspect":
							var result cli.Inspection
							request := cli.InspectionRequest{Args: args, Limits: cli.AnalysisLimits{Diagnostics: limit}}
							result, err = app.Inspect(t.Context(), request)
							diagnostics, truncated = result.Diagnostics, result.Truncated
						case "Complete":
							var result cli.Completion
							request := cli.CompletionRequest{Args: append(args, ""), Cursor: cli.CompletionCursor{Argument: len(args)}, Limits: cli.AnalysisLimits{Diagnostics: limit}}
							result, err = app.Complete(t.Context(), request)
							diagnostics, truncated = result.Diagnostics, result.DiagnosticsTruncated
							if result.Partial != (want != 0) {
								t.Errorf("partial=%t want %t", result.Partial, want != 0)
							}
						}
						report := cli.Diagnostics(err)
						if calls != policy.calls || causeOccurrences(err, cause) != want || (err != nil) != (want != 0) || len(report.Diagnostics) != want || report.Truncated || (want != 0 && runs != 0) {
							t.Errorf("%s limit=%d calls=%d want %d cause count=%d want %d runs=%d report=%v error=%v", protocol, limit, calls, policy.calls, causeOccurrences(err, cause), want, runs, report.Diagnostics, err)
						}
						if protocol != "Run" && (len(diagnostics) != want || truncated) {
							t.Errorf("%s limit=%d artifact diagnostics=%v truncated=%t", protocol, limit, diagnostics, truncated)
						}
						for _, d := range report.Diagnostics {
							if d.Code != cli.DiagnosticInputParserFailure {
								t.Errorf("%s diagnostic code=%v", protocol, d.Code)
							}
						}
					}
				}
			})
		}
	}
}

// A computed sequence can participate in different target populations without
// executing again. A change to its authorized prerequisite can require a new
// evaluation even when both evaluations return the same cause.
func TestProducerFailureUsesEvaluationIdentity(t *testing.T) {
	t.Parallel()
	type config struct {
		Seed          []string
		Source, Other string
		Guard, Second bool
	}
	for _, independent := range []bool{false, true} {
		name, want := "shared", 1
		if independent {
			name, want = "independent", 2
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			cause := errors.New("computed sequence failed")
			calls := 0
			definition := cli.Definition[config]{Name: "tool", Declare: func(root *cli.CommandBuilder[config]) {
				source := root.Values.String(&root.Config.Source)
				root.Values.ResolveWith(source, cli.Value.KeepLast())
				root.Flags.ValueFor(source).Occurrences(cli.Count.Between(1, 2)).Long("source")
				seed := root.Values.Sequence(&root.Config.Seed, cli.Value.String())
				root.Values.ResolveWith(seed, cli.Value.CombineTiers(cli.ResolutionTierLowerFirst))
				computation := cli.Value.ComputedBy(func(context.Context, *config, cli.Dependencies) ([]string, error) {
					calls++
					return nil, cause
				})
				if independent {
					computation = computation.From(source)
				}
				root.Values.ComputedDefault(seed, computation)
				root.Flags.Sequence(seed).Long("seed")
				other := root.Values.String(&root.Config.Other)
				root.Flags.ValueFor(other).Long("other")
				condition := root.When.Any(root.When.Resolved(seed), root.When.Resolved(other))
				guard := root.Flags.Bool(&root.Config.Guard)
				guard.Long("guard")
				guard.AvailableWhen(condition)
				second := root.Flags.Bool(&root.Config.Second)
				second.Long("second")
				second.AvailableWhen(condition)
			}}
			app, err := cli.Compile(definition)
			if err != nil {
				t.Fatal(err)
			}
			args := []string{"--source=one", "--seed=one", "--other=ok", "--guard", "--source=two", "--seed=two", "--second"}
			for _, protocol := range []string{"Run", "Inspect", "Complete"} {
				calls = 0
				var diagnostics []cli.Diagnostic
				switch protocol {
				case "Run":
					err = app.Run(t.Context(), cli.RunRequest{Args: args})
				case "Inspect":
					var result cli.Inspection
					result, err = app.Inspect(t.Context(), cli.InspectionRequest{Args: args})
					diagnostics = result.Diagnostics
				case "Complete":
					var result cli.Completion
					request := cli.CompletionRequest{Args: append(args, ""), Cursor: cli.CompletionCursor{Argument: len(args)}}
					result, err = app.Complete(t.Context(), request)
					diagnostics = result.Diagnostics
					if !result.Partial {
						t.Error("Complete reports full success after computation failure")
					}
				}
				report := cli.Diagnostics(err)
				if calls != want || causeOccurrences(err, cause) != want || len(report.Diagnostics) != want || report.Truncated {
					t.Errorf("%s calls=%d cause count=%d report=%v want %d each, err=%v", protocol, calls, causeOccurrences(err, cause), report, want, err)
				}
				if protocol != "Run" && len(diagnostics) != want {
					t.Errorf("%s artifact diagnostics=%v want %d", protocol, diagnostics, want)
				}
				for _, d := range report.Diagnostics {
					if d.Code != cli.DiagnosticValueComputationFailure {
						t.Errorf("%s diagnostic code=%v", protocol, d.Code)
					}
				}
			}
		})
	}
}

// The exact owned input, not the entire target population, identifies a
// rejected conversion. This also covers pure built-in and finite-domain
// validation, which do not need a callback memo.
func TestRejectedConversionUsesInputIdentity(t *testing.T) {
	t.Parallel()
	type config struct {
		Number        int
		Seed, Other   string
		Guard, Second bool
	}
	for _, kind := range []string{"builtin", "codec", "multi-codec", "domain"} {
		for _, keepLast := range []bool{false, true} {
			name, policy, evaluations := "first", cli.Value.KeepFirst(), 1
			if keepLast {
				name, policy, evaluations = "last", cli.Value.KeepLast(), 2
			}
			t.Run(kind+"/"+name, func(t *testing.T) {
				t.Parallel()
				calls := 0
				definition := cli.Definition[config]{Name: "tool", Declare: func(root *cli.CommandBuilder[config]) {
					var rejected cli.Condition
					if kind == "builtin" {
						seed := root.Values.Int(&root.Config.Number)
						root.Values.ResolveWith(seed, policy)
						root.Flags.ValueFor(seed).Occurrences(cli.Count.Between(1, 2)).Long("seed")
						rejected = root.When.Resolved(seed)
					} else {
						var language cli.ValueLanguage[string] = cli.ValueCodec[string]{Name: "rejecting", Parse: func(text string) (string, error) {
							calls++
							first := cli.Rejection.Message("first", "first rejection", cli.Rejection.At(0, 0, 1))
							if kind == "multi-codec" {
								return "", errors.Join(first, cli.Rejection.Message("second", "second rejection", cli.Rejection.At(0, 1, len(text))))
							}
							return "", first
						}, Format: func(text string) string { return text }, Snapshot: cli.Value.Assign[string]()}
						if kind == "domain" {
							language = cli.Value.Domain(cli.Value.Assign[string](), func(domain *cli.ValueDomainBuilder[string]) { domain.Value("ok", "ok") })
						}
						seed := root.Values.Value(&root.Config.Seed, language)
						root.Values.ResolveWith(seed, policy)
						root.Flags.ValueFor(seed).Occurrences(cli.Count.Between(1, 2)).Long("seed")
						rejected = root.When.Resolved(seed)
					}
					other := root.Values.String(&root.Config.Other)
					root.Flags.ValueFor(other).Long("other")
					condition := root.When.Any(rejected, root.When.Resolved(other))
					guard := root.Flags.Bool(&root.Config.Guard)
					guard.Long("guard")
					guard.AvailableWhen(condition)
					second := root.Flags.Bool(&root.Config.Second)
					second.Long("second")
					second.AvailableWhen(condition)
				}}
				app, err := cli.Compile(definition)
				if err != nil {
					t.Fatal(err)
				}
				wantCalls, wantDiagnostics := evaluations, evaluations
				if kind == "builtin" || kind == "domain" {
					wantCalls = 0
				} else if kind == "multi-codec" {
					wantDiagnostics *= 2
				}
				args := []string{"--seed=bad", "--other=ok", "--guard", "--seed=bad", "--second"}
				for _, protocol := range []string{"Run", "Inspect", "Complete"} {
					calls = 0
					var diagnostics []cli.Diagnostic
					switch protocol {
					case "Run":
						err = app.Run(t.Context(), cli.RunRequest{Args: args})
					case "Inspect":
						var result cli.Inspection
						result, err = app.Inspect(t.Context(), cli.InspectionRequest{Args: args})
						diagnostics = result.Diagnostics
					case "Complete":
						var result cli.Completion
						request := cli.CompletionRequest{Args: append(args, ""), Cursor: cli.CompletionCursor{Argument: len(args)}}
						result, err = app.Complete(t.Context(), request)
						diagnostics = result.Diagnostics
						if !result.Partial {
							t.Error("Complete reports full success after rejected prerequisite")
						}
					}
					report := cli.Diagnostics(err)
					if err == nil || calls != wantCalls || len(report.Diagnostics) != wantDiagnostics || report.Truncated {
						t.Errorf("%s calls=%d want %d diagnostics=%v want %d err=%v", protocol, calls, wantCalls, report, wantDiagnostics, err)
					}
					if protocol != "Run" && len(diagnostics) != wantDiagnostics {
						t.Errorf("%s artifact diagnostics=%v want %d", protocol, diagnostics, wantDiagnostics)
					}
					for index, d := range report.Diagnostics {
						if d.Code != cli.DiagnosticInvalidValue {
							t.Errorf("%s diagnostic code=%v", protocol, d.Code)
						}
						if kind == "codec" || kind == "multi-codec" {
							want := cli.InputRejectionCode("first")
							if kind == "multi-codec" && index%2 == 1 {
								want = "second"
							}
							if d.Rejection == nil || d.Rejection.Code != want {
								t.Errorf("%s rejection=%v want %s", protocol, d.Rejection, want)
							}
						}
					}
				}
			})
		}
	}
}

func causeOccurrences(err, cause error) int {
	if err == nil {
		return 0
	}
	if err == cause {
		return 1
	}
	switch e := err.(type) {
	case interface{ Unwrap() []error }:
		n := 0
		for _, child := range e.Unwrap() {
			n += causeOccurrences(child, cause)
		}
		return n
	case interface{ Unwrap() error }:
		return causeOccurrences(e.Unwrap(), cause)
	default:
		return 0
	}
}

// A settled dependency batch can share private provenance without sharing any
// mutable public report state. Each failure still owns its own diagnostic and
// repair, including when the invocation budget admits only the first one.
func TestSettledFailureReportsDetachSharedProvenance(t *testing.T) {
	t.Parallel()
	type config struct {
		First, Second, Other string
		Guard                bool
	}
	definition := cli.Definition[config]{Name: "tool", Declare: func(root *cli.CommandBuilder[config]) {
		codec := cli.ValueCodec[string]{Name: "reject", Parse: func(value string) (string, error) {
			return "", cli.Rejection.Message("invalid", "invalid input", cli.Rejection.At(0, 0, len(value)), cli.Rejection.ReplaceWith("fixed-"+value))
		}, Format: func(value string) string { return value }, Snapshot: cli.Value.Assign[string]()}
		first := root.Values.Value(&root.Config.First, codec)
		root.Flags.ValueFor(first).Long("first")
		second := root.Values.Value(&root.Config.Second, codec)
		root.Flags.ValueFor(second).Long("second")
		other := root.Values.String(&root.Config.Other)
		root.Flags.ValueFor(other).Long("other")
		guard := root.Flags.Bool(&root.Config.Guard)
		guard.Long("guard")
		guard.AvailableWhen(root.When.Any(root.When.Resolved(first), root.When.Resolved(second), root.When.Resolved(other)))
	}}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatal(err)
	}
	for _, limit := range []int{1, 2} {
		args := []string{"--first=one", "--second=two", "--other=ok", "--guard"}
		request := cli.InspectionRequest{Args: args, Limits: cli.AnalysisLimits{Diagnostics: limit}}
		_, failure := app.Inspect(t.Context(), request)
		report := cli.Diagnostics(failure)
		if failure == nil || len(report.Diagnostics) != limit || len(report.Repairs) != limit || len(report.Sources) != 1 || len(report.Origins) != limit || report.Truncated != (limit == 1) {
			t.Fatalf("limit=%d failure=%v diagnostics=%d repairs=%d truncated=%t", limit, failure, len(report.Diagnostics), len(report.Repairs), report.Truncated)
		}
		for index, item := range report.Diagnostics {
			if item.Rejection == nil || len(item.Rejection.Spans) != 1 || len(item.RepairIndexes) != 1 || item.RepairIndexes[0] != index {
				t.Fatalf("diagnostic %d: %+v", index, item)
			}
			edit := report.Repairs[index].Sources[0].TextEdits[0]
			if edit.Span.Entry != index || edit.Replacement[0].Literal != []string{"fixed-one", "fixed-two"}[index] || edit.Span != item.Rejection.Spans[0] {
				t.Fatalf("diagnostic %d repair = %+v", index, edit)
			}
		}
		// Each extraction is an independent publication, including concurrent
		// readers of one retained failure. Mutate both source closure and repairs.
		for range 4 {
			t.Run("detached", func(t *testing.T) {
				t.Parallel()
				mutated := cli.Diagnostics(failure)
				mutated.Diagnostics[0].Rejection.Spans[0].Entry = -1
				mutated.Diagnostics[0].RepairIndexes[0] = -1
				mutated.Repairs[0].Sources[0].TextEdits[0].Replacement[0].Literal = "mutated"
				clear(mutated.Sources)
				clear(mutated.Origins)
				if fresh := cli.Diagnostics(failure); !reflect.DeepEqual(fresh, report) {
					t.Errorf("subsequent diagnostic extraction changed: %+v", fresh)
				}
			})
		}
	}
}

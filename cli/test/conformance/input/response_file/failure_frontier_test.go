package conformance

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestSupplyFailurePreservesAcceptedGrammarAcrossInputFrontiers(t *testing.T) {
	t.Parallel()
	for _, frontier := range []string{"direct", "response", "nested"} {
		for _, limit := range []int{1, 2} {
			t.Run(fmt.Sprintf("%s/limit=%d", frontier, limit), func(t *testing.T) {
				t.Parallel()
				type rootConfig struct {
					Seed  string
					Guard bool
				}
				type childConfig struct {
					Seed  string
					Guard bool
				}
				var rootSeed cli.Destination[rootConfig, string]
				var roots, children, runs int
				cause := errors.New("child fact supply failure")
				definition := cli.Definition[rootConfig]{
					Name: "tool",
					Help: cli.HelpConfig{Disabled: true},
					Declare: func(root *cli.CommandBuilder[rootConfig]) {
						root.Dialect.ResponseFiles(true)
						rootSeed = root.Facts.Require(&root.Config.Seed)
						rootGuard := root.Flags.Bool(&root.Config.Guard)
						rootGuard.Long("root-guard")
						rootGuard.AvailableWhen(root.When.Resolved(rootSeed))
						child := cli.Command[childConfig]{
							Name: "child",
							Declare: func(child *cli.CommandBuilder[childConfig]) {
								seed := child.Facts.Require(&child.Config.Seed)
								guard := child.Flags.Bool(&child.Config.Guard)
								guard.Long("child-guard")
								guard.AvailableWhen(child.When.Resolved(seed))
							},
							Run: func(context.Context, *childConfig) error { runs++; return nil },
						}
						root.Subcommands.Command(child)
					},
				}
				app := clitest.Compile(t, definition)
				supplyRoot := func(_ context.Context, supply *cli.FactSupply[rootConfig]) error {
					roots++
					supply.Set(rootSeed, "ready")
					return nil
				}
				supplyChild := func(context.Context, *cli.FactSupply[childConfig]) error {
					children++
					return cause
				}
				facts := []cli.FactProvider{cli.FactsFor(supplyRoot), cli.FactsFor(supplyChild)}
				args := []string{"--root-guard", "child", "--unknown=x", "--child-guard"}
				var loads []string
				load := func(_ context.Context, request cli.ResponseFileRequest) (cli.ResponseFile, error) {
					loads = append(loads, request.Path)
					content := "--root-guard child --unknown=x --child-guard"
					if frontier == "nested" && request.Path == "outer" {
						content = "@inner"
					}
					return cli.ResponseFile{Key: request.Path, Content: []byte(content)}, nil
				}
				var wantLoads []string
				if frontier != "direct" {
					args = []string{"@outer"}
					wantLoads = []string{"outer"}
					if frontier == "nested" {
						wantLoads = append(wantLoads, "inner")
					}
				}
				access := cli.ResponseFileAccess{Load: load}
				limits := cli.AnalysisLimits{Diagnostics: limit}
				wantCodes := []cli.DiagnosticCode{cli.DiagnosticUnknownFlag}
				wantChildCalls := 0
				wantTruncated := true
				if limit == 2 {
					wantCodes = []cli.DiagnosticCode{cli.DiagnosticFactSupplyFailure, cli.DiagnosticUnknownFlag}
					wantChildCalls = 1
					wantTruncated = false
				}
				check := func(err error) {
					t.Helper()
					if roots != 1 || children != wantChildCalls || runs != 0 || !slices.Equal(loads, wantLoads) {
						t.Fatalf("roots=%d children=%d runs=%d loads=%v, want 1/%d/0/%v", roots, children, runs, loads, wantChildCalls, wantLoads)
					}
					if errors.Is(err, cause) != (limit == 2) {
						t.Fatalf("supply cause = %v, want present=%t", err, limit == 2)
					}
					report := cli.Diagnostics(err)
					if report.Truncated != wantTruncated || !slices.Equal(frontierDiagnosticCodes(report.Diagnostics), wantCodes) {
						t.Fatalf("diagnostics=%v truncated=%t, want %v/%t", frontierDiagnosticCodes(report.Diagnostics), report.Truncated, wantCodes, wantTruncated)
					}
					roots, children, runs, loads = 0, 0, 0, nil
				}
				run := cli.RunRequest{Args: args, Facts: facts, ResponseFiles: access, Limits: limits}
				check(app.Run(t.Context(), run))
				inspect := cli.InspectionRequest{Args: args, Facts: facts, ResponseFiles: access, Limits: limits}
				inspection, err := app.Inspect(t.Context(), inspect)
				check(err)
				if inspection.Status != cli.InspectionStatusRejected || len(inspection.Selection.Command.Path) != 2 || inspection.Truncated != wantTruncated || !slices.Equal(frontierDiagnosticCodes(inspection.Diagnostics), wantCodes) {
					t.Fatalf("inspection status=%v selection=%v diagnostics=%v truncated=%t", inspection.Status, inspection.Selection.Command, frontierDiagnosticCodes(inspection.Diagnostics), inspection.Truncated)
				}
				var roles []cli.TokenRole
				for _, token := range inspection.Tokens {
					if token.Role != cli.TokenRoleResponseFile {
						if len(roles) == 2 && token.RejectionCode != cli.DiagnosticUnknownFlag {
							t.Fatalf("established rejection = %v, want unknown flag", token.RejectionCode)
						}
						if len(roles) == 3 && token.RejectionCode != "" {
							t.Fatalf("unadmitted token has rejection = %v", token.RejectionCode)
						}
						roles = append(roles, token.Role)
					}
				}
				wantRoles := []cli.TokenRole{cli.TokenRoleFlag, cli.TokenRoleCommand, cli.TokenRoleUnknown, cli.TokenRoleUnknown}
				if !slices.Equal(roles, wantRoles) {
					t.Fatalf("roles = %v, want %v", roles, wantRoles)
				}
				completeArgs := append(slices.Clone(args), "")
				complete := cli.CompletionRequest{Args: completeArgs, Cursor: cli.CompletionCursor{Argument: len(completeArgs) - 1}, Facts: facts, ResponseFiles: access, Limits: limits}
				completion, err := app.Complete(t.Context(), complete)
				check(err)
				if !completion.Partial || len(completion.Selection.Path) != 2 || completion.DiagnosticsTruncated != wantTruncated || !slices.Equal(frontierDiagnosticCodes(completion.Diagnostics), wantCodes) {
					t.Fatalf("completion partial=%t selection=%v diagnostics=%v truncated=%t", completion.Partial, completion.Selection, frontierDiagnosticCodes(completion.Diagnostics), completion.DiagnosticsTruncated)
				}
			})
		}
	}
}

func frontierDiagnosticCodes(diagnostics []cli.Diagnostic) []cli.DiagnosticCode {
	codes := make([]cli.DiagnosticCode, len(diagnostics))
	for i, diagnostic := range diagnostics {
		codes[i] = diagnostic.Code
	}
	return codes
}

// A rejected response transaction cannot erase a failure already established
// on the accepted prefix. A loader failure does not require new parser demand.
func TestResponseFailureRetainsAcceptedConditionFailure(t *testing.T) {
	t.Parallel()
	type config struct {
		Prior, Seed, Other string
		Guard              bool
	}
	for _, kind := range []string{"parser", "domain", "blocked-parser", "blocked-domain", "success"} {
		t.Run(kind, func(t *testing.T) {
			t.Parallel()
			cause := errors.New("accepted prerequisite failure")
			loaderCause := errors.New("response acquisition failure")
			calls, loads, blockedCalls := 0, 0, 0
			parser := cli.ValueCodec[string]{Name: "seed", Parse: func(text string) (string, error) {
				calls++
				if kind == "success" {
					return text, nil
				}
				return "", cause
			}, Format: func(value string) string { return value }, Snapshot: cli.Value.Assign[string]()}
			provide := func(context.Context, *config, cli.Dependencies, *cli.ValueDomainBuilder[string]) error {
				calls++
				return cause
			}
			definition := cli.Definition[config]{Name: "tool", Declare: func(root *cli.CommandBuilder[config]) {
				root.Dialect.ResponseFiles(true)
				var language cli.ValueLanguage[string] = parser
				switch kind {
				case "domain":
					language = root.Values.Domain(provide)
				case "blocked-parser", "blocked-domain":
					var priorLanguage cli.ValueLanguage[string] = parser
					if kind == "blocked-domain" {
						priorLanguage = root.Values.Domain(provide)
					}
					prior := root.Values.Value(&root.Config.Prior, priorLanguage)
					root.Flags.ValueFor(prior).Long("prior")
					language = root.Values.Domain(func(context.Context, *config, cli.Dependencies, *cli.ValueDomainBuilder[string]) error {
						blockedCalls++
						return errors.New("blocked provider invoked")
					}, prior)
				}
				seed := root.Values.Value(&root.Config.Seed, language)
				root.Flags.ValueFor(seed).Long("seed")
				other := root.Values.String(&root.Config.Other)
				root.Flags.ValueFor(other).Long("other")
				guard := root.Flags.Bool(&root.Config.Guard)
				guard.Long("guard")
				guard.AvailableWhen(root.When.Any(root.When.Resolved(seed), root.When.Resolved(other)))
			}}
			app := clitest.Compile(t, definition)
			access := cli.ResponseFileAccess{Load: func(context.Context, cli.ResponseFileRequest) (cli.ResponseFile, error) {
				loads++
				return cli.ResponseFile{}, loaderCause
			}}
			args := []string{"--seed=bad", "--other=ok", "--guard", "@missing"}
			if kind == "blocked-parser" || kind == "blocked-domain" {
				args = append([]string{"--prior=bad"}, args...)
			}
			for _, protocol := range []string{"Run", "Inspect", "Complete"} {
				for _, limit := range []int{1, 2, 8} {
					calls, loads, blockedCalls = 0, 0, 0
					var err error
					var codes []cli.DiagnosticCode
					var truncated bool
					limits := cli.AnalysisLimits{Diagnostics: limit}
					switch protocol {
					case "Run":
						request := cli.RunRequest{Args: args, ResponseFiles: access, Limits: limits}
						err = app.Run(t.Context(), request)
					case "Inspect":
						request := cli.InspectionRequest{Args: args, ResponseFiles: access, Limits: limits}
						result, e := app.Inspect(t.Context(), request)
						err = e
						codes = frontierDiagnosticCodes(result.Diagnostics)
						truncated = result.Truncated
					case "Complete":
						request := cli.CompletionRequest{Args: append(slices.Clone(args), ""), Cursor: cli.CompletionCursor{Argument: len(args)}, ResponseFiles: access, Limits: limits}
						result, e := app.Complete(t.Context(), request)
						err = e
						codes = frontierDiagnosticCodes(result.Diagnostics)
						truncated = result.DiagnosticsTruncated
					}
					wantCalls, wantLoads := 1, 1
					code := cli.DiagnosticInputParserFailure
					if kind == "domain" || kind == "blocked-domain" {
						code = cli.DiagnosticValueDomainProvisionFailure
					}
					want := []cli.DiagnosticCode{code, cli.DiagnosticResponseFileLoadFailure}
					wantTruncated := false
					if protocol == "Run" {
						// Run acquires this response before it demands the prerequisite.
						wantCalls = 0
						want = want[1:]
					} else if kind == "success" {
						want = want[1:]
					} else if limit == 1 {
						wantLoads = 0
						wantTruncated = true
						want = want[:1]
					}
					wantCause := wantCalls == 1 && kind != "success"
					if calls != wantCalls || loads != wantLoads || blockedCalls != 0 || errors.Is(err, loaderCause) != (wantLoads == 1) || errors.Is(err, cause) != wantCause {
						t.Errorf("%s limit=%d calls=%d loads=%d blocked=%d cause=%t loader=%t, want calls=%d loads=%d blocked=0 cause=%t", protocol, limit, calls, loads, blockedCalls, errors.Is(err, cause), errors.Is(err, loaderCause), wantCalls, wantLoads, wantCause)
					}
					report := cli.Diagnostics(err)
					if !slices.Equal(frontierDiagnosticCodes(report.Diagnostics), want) || report.Truncated != wantTruncated {
						t.Errorf("%s limit=%d report=%v/%t want=%v/%t", protocol, limit, frontierDiagnosticCodes(report.Diagnostics), report.Truncated, want, wantTruncated)
					}
					if protocol != "Run" && (!slices.Equal(codes, want) || truncated != wantTruncated) {
						t.Errorf("%s limit=%d artifact=%v/%t want=%v/%t", protocol, limit, codes, truncated, want, wantTruncated)
					}
				}
			}
		})
	}
}

package conformance

import (
	"context"
	"errors"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

// Token-language and delegation callback failures are distinct public
// Completion outcomes. They retain the exact cause, partial status, one
// completion-failure diagnostic, target identity and no committed output.
func TestCompletionCallbackFailureKindsRetainCustody(t *testing.T) {
	t.Parallel()
	type config struct {
		Pair string
		Rest []string
	}
	pair := cli.TokenLanguage[string]{
		Name:   "pair",
		Count:  cli.Count.Exactly(2),
		Parse:  func(context.Context, []string) (string, error) { return "pair", nil },
		Format: func(string) []string { return []string{"left", "right"} },
	}
	for _, kind := range []string{"tokens", "delegation"} {
		t.Run(kind, func(t *testing.T) {
			t.Parallel()
			cause := errors.New(kind + " completion callback failure")
			calls := 0
			definition := cli.Definition[config]{
				Name: "tool",
				Help: cli.HelpConfig{Disabled: true},
				Declare: func(root *cli.CommandBuilder[config]) {
					switch kind {
					case "tokens":
						target := root.Values.String(&root.Config.Pair)
						root.Flags.Tokens(target, pair).CompleteTokensBy(func(context.Context, *config, cli.TokenLanguageCompletionRequest) (cli.CompletionContribution, error) {
							calls++
							return cli.CompletionContribution{Candidates: []cli.CompletionCandidate{{Value: "must-not-commit"}}}, cause
						}).Long("pair")
					case "delegation":
						rest := root.Values.Sequence(&root.Config.Rest, cli.Value.String())
						root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
							form.Remainder(rest, "rest", cli.Count.ZeroOrMore()).DelegateCompletionBy(func(context.Context, *config, cli.CompletionDelegationRequest) (cli.CompletionDelegation, error) {
								calls++
								return cli.CompletionDelegation{Args: []string{"must-not-delegate"}}, cause
							})
						})
					}
				},
				Run: func(context.Context, *config) error { return nil },
			}
			app := clitest.Compile(t, definition)
			request := cli.CompletionRequest{Args: []string{"--pair", ""}, Cursor: cli.CompletionCursor{Argument: 1}}
			if kind == "delegation" {
				request = cli.CompletionRequest{Args: []string{"tail"}, Cursor: cli.CompletionCursor{Argument: 0, Byte: len("tail")}}
			}
			result, err := app.Complete(t.Context(), request)
			if !errors.Is(err, cause) {
				t.Fatalf("%s Complete() error = %v, want exact callback cause", kind, err)
			}
			if !result.Partial {
				t.Fatalf("%s Complete() Partial = false, want true", kind)
			}
			if len(result.Items) != 0 {
				t.Fatalf("%s Complete() items = %#v, want no committed candidate", kind, result.Items)
			}
			if len(result.Targets) == 0 {
				t.Fatalf("%s Complete() lost the target identity", kind)
			}
			if result.Delegation != nil {
				t.Fatalf("%s Complete() delegation = %#v, want none", kind, result.Delegation)
			}
			if calls != 1 {
				t.Fatalf("%s callback calls = %d, want 1", kind, calls)
			}
			clitest.Diagnostics(err).Require(t,
				clitest.DiagnosticsExactly(clitest.Diagnostic(cli.DiagnosticCompletionFailure)),
			)
		})
	}
}

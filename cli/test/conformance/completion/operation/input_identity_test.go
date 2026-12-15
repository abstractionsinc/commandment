package conformance

import (
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

// Partial Completion reports the original argv once, including when the
// complete prefix is rejected and the unrelated cursor still has candidates.
func TestCompletionRejectedPrefixPreservesInputIdentity(t *testing.T) {
	t.Parallel()
	type config struct {
		Known string
		Next  bool
	}
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Flags.String(&root.Config.Known).Long("known")
			root.Flags.Bool(&root.Config.Next).Long("next")
		},
	}
	app := clitest.Compile(t, definition)
	for _, arg := range []string{"--known=one", "--unowned=one"} {
		t.Run(arg, func(t *testing.T) {
			t.Parallel()
			request := cli.CompletionRequest{
				Args: []string{arg, "--n"},
				Cursor: cli.CompletionCursor{
					Argument: 1,
					Byte:     3,
				},
			}
			proof := clitest.Complete(t.Context(), app, request)
			source := clitest.InputSource(cli.InputKindArguments)
			if arg == "--known=one" {
				proof.Require(t, clitest.CompletionObservedInputSourcesExactly(cli.InputKindArguments, source), clitest.CompletionItem("--next").Present())
				return
			}
			proof.Require(t, clitest.FailsWith(clitest.DiagnosticsExactly(clitest.Diagnostic(cli.DiagnosticUnknownFlag))), clitest.CompletionPartial(), clitest.CompletionObservedInputSourcesExactly(cli.InputKindArguments, source))
			got, _ := proof.Completion()
			d := got.Diagnostics[0]
			if d.Span == nil || len(d.Origins) != 1 || got.Sources[d.Span.Source].Kind != cli.InputKindArguments {
				t.Fatalf("unknown flag lost input identity: %+v sources=%+v", d, got.Sources)
			}
			o, ok := got.Origins[d.Origins[0]]
			if !ok || o.Span.Source != d.Span.Source || o.Span.Entry != 0 {
				t.Fatalf("unknown flag lost origin: %+v / %+v", d, o)
			}
		})
	}
}

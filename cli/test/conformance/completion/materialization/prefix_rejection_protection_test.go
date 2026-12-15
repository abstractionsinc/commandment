package conformance

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
)

// The public cursor prefix owns a complete bounded sequence occurrence. The
// shortcut's fixed response suffix can extend that same occurrence. Its
// protection applies to the whole candidate, not just the rejected element.
func TestPrefixExtensionProtection(t *testing.T) {
	t.Parallel()
	type cfg struct {
		Seed  []string
		Gate  string
		Guard bool
		Name  string
	}
	for _, tc := range []struct {
		name, cursor                 string
		protectedTail, protectedLeaf bool
		want                         int
	}{
		{"definitive-sensitive-tail", "-1", true, false, 2},
		{"equivalent-public-tail", "-1", false, false, 1},
		{"speculative-sensitive-tail", "x", true, false, 1},
		{"already-protected-leaf", "-1", true, true, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			calls, loads := 0, 0
			definition := cli.Definition[struct{}]{Name: "tool", Help: cli.HelpConfig{Disabled: true}, Declare: func(root *cli.CommandBuilder[struct{}]) {
				root.Subcommands.Command(cli.Command[cfg]{Name: "serve", Declare: func(c *cli.CommandBuilder[cfg]) {
					c.Dialect.ResponseFiles(true)
					c.Dialect.FlagOrder(cli.FlagOrderInterspersed)
					seed := c.Values.Sequence(&c.Config.Seed, cli.ValueCodec[string]{Name: "reject", Parse: func(s string) (string, error) {
						calls++
						if s == "bad" {
							if tc.protectedLeaf {
								return "", cli.Rejection.Message("bad-seed", "bad seed", cli.Rejection.At(0, 0, len(s)), cli.Rejection.ReplaceWith("fixed"), cli.Rejection.Sensitive())
							}
							return "", cli.Rejection.Message("bad-seed", "bad seed", cli.Rejection.At(0, 0, len(s)), cli.Rejection.ReplaceWith("fixed"))
						}
						return s, nil
					}, Format: func(s string) string { return s }, Snapshot: cli.Value.Assign[string]()})
					c.Flags.Sequence(seed).ValuesPerOccurrence(cli.Count.Between(1, 3)).HyphenValues(cli.HyphenValueAllow).Long("seed")
					gate := c.Values.String(&c.Config.Gate)
					c.Flags.ValueFor(gate).Long("gate")
					c.Subcommands.Command(cli.Command[struct{}]{Name: "child"}).DefaultWhen(c.When.All(c.When.Resolved(seed), c.When.Equal(gate, "yes")))
					guard := c.Flags.Bool(&c.Config.Guard)
					guard.Long("guard")
					guard.AvailableWhen(c.When.Any(c.When.Resolved(seed), c.When.Resolved(gate)))
					c.Arguments.String(&c.Config.Name, "name").HyphenValues(cli.HyphenValueAllow)
					c.Shortcut(cli.CommandShortcut{Name: "quick", AppendArgs: []string{"@cfg"}})
				}})
			}}
			app, err := cli.Compile(definition)
			if err != nil {
				t.Fatalf("compile: %v", err)
			}
			request := cli.CompletionRequest{Args: []string{"quick", "--gate=off", "--seed", "bad", tc.cursor}, Cursor: cli.CompletionCursor{Argument: 4, Byte: len(tc.cursor)}, ResponseFiles: cli.ResponseFileAccess{Load: func(_ context.Context, req cli.ResponseFileRequest) (cli.ResponseFile, error) {
				loads++
				return cli.ResponseFile{Key: "cfg", Revision: cli.Revision("r1"), Content: []byte("secret --guard"), Sensitive: tc.protectedTail}, nil
			}}}
			result, err := app.Complete(t.Context(), request)
			if calls != 1 || loads != 1 || err == nil || !result.Partial || result.DiagnosticsTruncated || len(result.Diagnostics) != tc.want {
				t.Fatalf("calls=%d loads=%d partial=%t truncated=%t err=%v diagnostics=%+v repairs=%+v", calls, loads, result.Partial, result.DiagnosticsTruncated, err, result.Diagnostics, result.Repairs)
			}
			report := cli.Diagnostics(err)
			if len(report.Diagnostics) != tc.want || len(report.Repairs) != len(result.Repairs) || report.Truncated {
				t.Fatalf("error report differs: %+v", report)
			}
			for i, d := range result.Diagnostics {
				protected := tc.protectedLeaf || i == 1
				if d.Code != cli.DiagnosticInvalidValue || d.Subject != "--seed" || d.Rejection == nil || d.Rejection.Code != "bad-seed" || len(d.Rejection.Spans) != 1 || d.Span == nil || d.Span.Entry != 3 || d.Span.Start.Offset != 0 || d.Span.End.Offset != 3 || len(d.Origins) != 1 || d.Sensitive != protected || d.InputRedacted != protected {
					t.Fatalf("diagnostic %d = %+v", i, d)
				}
				if protected {
					if d.Input != "" || d.Message != "" || len(d.RepairIndexes) != 0 {
						t.Fatalf("protected publication = %+v", d)
					}
				} else {
					if d.Input != "bad" || d.Message != "bad seed" || len(d.RepairIndexes) != 1 || len(result.Repairs) != 1 {
						t.Fatalf("public publication = %+v", d)
					}
					edit := result.Repairs[d.RepairIndexes[0]].Sources[0].TextEdits[0]
					if edit.Span != d.Rejection.Spans[0] || edit.Replacement[0].Literal != "fixed" {
						t.Fatalf("repair = %+v", edit)
					}
				}
			}
			if tc.protectedLeaf && len(result.Repairs) != 0 {
				t.Fatalf("protected repairs = %+v", result.Repairs)
			}
			if tc.want == 2 && (result.Diagnostics[0].Origins[0] != result.Diagnostics[1].Origins[0] || *result.Diagnostics[0].Span != *result.Diagnostics[1].Span) {
				t.Fatal("expected one physical input")
			}
		})
	}
}

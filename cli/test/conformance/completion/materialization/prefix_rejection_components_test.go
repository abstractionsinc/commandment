package conformance

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
)

// The same physical rejected component can have no normalized rejection
// leaves. A settled dynamic domain must preserve its lifecycle binding and
// base input provenance as the enclosing candidate becomes protected.
func TestPrefixLeaflessDomainProtection(t *testing.T) {
	t.Parallel()
	type cfg struct {
		Seed  []string
		Gate  string
		Guard bool
		Name  string
	}
	for _, tc := range []struct {
		input string
		code  cli.DiagnosticCode
	}{
		{"bad", cli.DiagnosticInvalidValue}, {"retired", cli.DiagnosticRemovedValue},
	} {
		t.Run(tc.input, func(t *testing.T) {
			t.Parallel()
			domains, loads := 0, 0
			definition := cli.Definition[struct{}]{Name: "tool", Release: cli.Release.SemVer("2.0.0"), Help: cli.HelpConfig{Disabled: true}, Declare: func(root *cli.CommandBuilder[struct{}]) {
				root.Subcommands.Command(cli.Command[cfg]{Name: "serve", Declare: func(c *cli.CommandBuilder[cfg]) {
					c.Dialect.ResponseFiles(true)
					c.Dialect.FlagOrder(cli.FlagOrderInterspersed)
					domain := c.Values.Domain(func(_ context.Context, _ *cfg, _ cli.Dependencies, d *cli.ValueDomainBuilder[string]) error {
						domains++
						d.Value("active", "active")
						d.Value("retired", "retired").Release(cli.ReleaseLifecycle{RemovedIn: "2.0.0"})
						return nil
					})
					seed := c.Values.Sequence(&c.Config.Seed, domain)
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
				t.Fatal(err)
			}
			request := cli.CompletionRequest{Args: []string{"quick", "--gate=off", "--seed", tc.input, "-1"}, Cursor: cli.CompletionCursor{Argument: 4, Byte: 2}, ResponseFiles: cli.ResponseFileAccess{Load: func(context.Context, cli.ResponseFileRequest) (cli.ResponseFile, error) {
				loads++
				return cli.ResponseFile{Key: "cfg", Revision: cli.Revision("r1"), Content: []byte("secret --guard"), Sensitive: true}, nil
			}}}
			result, err := app.Complete(t.Context(), request)
			if domains != 1 || loads != 1 || err == nil || !result.Partial || result.DiagnosticsTruncated || len(result.Diagnostics) != 2 || len(result.Repairs) != 0 {
				t.Fatalf("domains=%d loads=%d partial=%t err=%v diagnostics=%+v repairs=%+v", domains, loads, result.Partial, err, result.Diagnostics, result.Repairs)
			}
			first, last := result.Diagnostics[0], result.Diagnostics[1]
			for i, d := range result.Diagnostics {
				if d.Code != tc.code || d.Subject != "--seed" || d.Rejection != nil || d.Sensitive != (i == 1) || d.InputRedacted != (i == 1) || len(d.Origins) != 1 {
					t.Fatalf("diagnostic %d = %+v", i, d)
				}
			}
			if first.Input != tc.input || last.Input != "" || first.Origins[0] != last.Origins[0] || first.InputSource != last.InputSource || first.Declaration != last.Declaration {
				t.Fatalf("local contexts = %+v / %+v", first, last)
			}
			if tc.code == cli.DiagnosticRemovedValue && (first.Declaration.Kind != cli.DeclarationKindValueDomainEntry || first.Declaration.ValueDomainEntry == 0) {
				t.Fatalf("lifecycle binding = %+v", first.Declaration)
			}
		})
	}
}

// A derived custom component has no physical substring repair authority.
// Its exact raw occurrence and derived entry identity remain stable as the
// enclosing keyed candidate gains a sensitive fixed suffix.
func TestPrefixCustomKeyedProtection(t *testing.T) {
	t.Parallel()
	type cfg struct {
		Seed  map[string]string
		Gate  string
		Guard bool
		Name  string
	}
	parses, loads := 0, 0
	decomposed := map[string]int{}
	definition := cli.Definition[struct{}]{Name: "tool", Help: cli.HelpConfig{Disabled: true}, Declare: func(root *cli.CommandBuilder[struct{}]) {
		root.Subcommands.Command(cli.Command[cfg]{Name: "serve", Declare: func(c *cli.CommandBuilder[cfg]) {
			c.Dialect.ResponseFiles(true)
			c.Dialect.FlagOrder(cli.FlagOrderInterspersed)
			codec := cli.ValueCodec[string]{Name: "reject", Parse: func(s string) (string, error) {
				parses++
				return "", cli.Rejection.Message("derived-reject", "bad derived value", cli.Rejection.At(0, 0, len(s)), cli.Rejection.ReplaceWith("fixed"))
			}, Format: func(s string) string { return s }, Snapshot: cli.Value.Assign[string]()}
			seed := c.Values.Keyed(&c.Config.Seed, cli.Value.Keyed(cli.Value.String(), codec))
			c.Flags.KeyedEntries(seed, func(s string) ([]cli.KeyedEntryText, error) {
				decomposed[s]++
				return []cli.KeyedEntryText{{Key: s, Value: "derived-" + s, HasValue: true}}, nil
			}).ValuesPerOccurrence(cli.Count.Between(1, 3)).HyphenValues(cli.HyphenValueAllow).Long("seed")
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
		t.Fatal(err)
	}
	request := cli.CompletionRequest{Args: []string{"quick", "--gate=off", "--seed", "raw", "-1"}, Cursor: cli.CompletionCursor{Argument: 4, Byte: 2}, ResponseFiles: cli.ResponseFileAccess{Load: func(context.Context, cli.ResponseFileRequest) (cli.ResponseFile, error) {
		loads++
		return cli.ResponseFile{Key: "cfg", Content: []byte("secret --guard"), Sensitive: true}, nil
	}}}
	result, err := app.Complete(t.Context(), request)
	if parses != 1 || loads != 1 || decomposed["raw"] != 1 || err == nil || !result.Partial || result.DiagnosticsTruncated || len(result.Diagnostics) != 2 || len(result.Repairs) != 0 {
		t.Fatalf("parses=%d decomposed=%v loads=%d partial=%t err=%v diagnostics=%+v repairs=%+v", parses, decomposed, loads, result.Partial, err, result.Diagnostics, result.Repairs)
	}
	first, last := result.Diagnostics[0], result.Diagnostics[1]
	for i, d := range result.Diagnostics {
		if d.Code != cli.DiagnosticInvalidValue || d.Subject != "--seed" || d.Rejection == nil || d.Rejection.Code != "derived-reject" || d.Span != nil || len(d.Rejection.Spans) != 0 || len(d.Origins) != 1 || d.Sensitive != (i == 1) || d.InputRedacted != (i == 1) || len(d.RepairIndexes) != 0 {
			t.Fatalf("diagnostic %d = %+v", i, d)
		}
	}
	if first.Input != "derived-raw" || last.Input != "" || first.Origins[0] != last.Origins[0] {
		t.Fatalf("local contexts = %+v / %+v", first, last)
	}
}

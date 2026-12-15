package conformance

import (
	"context"
	"testing"
	"unicode/utf8"

	"github.com/abstractionsinc/commandment/cli"
)

// This oracle describes the independent complete-token contract for a fixed
// authored short-member set. It neither builds nor inspects symbolic states.
func TestConcreteClusterOwnership(t *testing.T) {
	t.Parallel()
	type config struct {
		A, B, Replacement  bool
		C, D, E, F, Accent string
	}
	owns := func(token string) bool {
		for len(token) != 0 {
			r, n := utf8.DecodeRuneInString(token)
			token = token[n:]
			switch r {
			case 'a', 'b', utf8.RuneError:
			case 'c':
				return token == "" || token[0] == '='
			case 'd', 'é':
				return true
			case 'e':
				if len(token) > 0 && token[0] == '=' {
					return true
				}
			case 'f':
				return token == ""
			default:
				return false
			}
		}
		return true
	}
	build := func(cluster bool, command, exclude string) (cli.Application, error) {
		definition := cli.Definition[config]{Name: "tool", Help: cli.HelpConfig{Disabled: true}, Declare: func(b *cli.CommandBuilder[config]) {
			b.Dialect.DashlessFlags(cli.DashlessFlagModeInitialCluster)
			if exclude != "" {
				b.Dialect.EndOfOptions(exclude)
			}
			if cluster {
				b.Flags.Bool(&b.Config.A).Short('a').FixedValue(true)
				b.Flags.Bool(&b.Config.B).Short('b').FixedValue(true)
				b.Flags.Bool(&b.Config.Replacement).Short(utf8.RuneError).FixedValue(true)
				b.Flags.String(&b.Config.C).Short('c').ValueForms(cli.FlagValueFormAssigned)
				b.Flags.String(&b.Config.D).Short('d').ValueForms(cli.FlagValueFormJoined)
				b.Flags.String(&b.Config.E).Short('e').ValueForms(cli.FlagValueFormAssigned).ImplicitValue("implicit")
				b.Flags.String(&b.Config.F).Short('f').ValueForms(cli.FlagValueFormSeparate)
				b.Flags.String(&b.Config.Accent).Short('é').ValueForms(cli.FlagValueFormJoined)
			}
			if command != "" {
				b.Subcommands.Command(cli.Command[config]{Name: command, Run: func(context.Context, *config) error { return nil }})
			}
		}, Run: func(context.Context, *config) error { return nil }}
		return cli.Compile(definition)
	}
	symbols := []string{"a", "b", "c", "d", "e", "f", "=", "x", "\xc3", "\xa9", "\uFFFD", "é"}
	words := map[string]bool{}
	for _, a := range symbols {
		words[a] = true
		for _, b := range symbols {
			words[a+b] = true
			for _, c := range []string{"a", "=", "x", "\xa9"} {
				words[a+b+c] = true
			}
		}
	}
	for _, s := range []string{"\xe0\xa0\x80", "\xe0\x80\x80", "\xed\xa0\x80", "\xed\x9f\xbf", "\xf0\x90\x80\x80", "\xf0\x8f\x80\x80", "\xf4\x8f\xbf\xbf", "\xf4\x90\x80\x80", "\xe2\x82", "\xe2\x82a", "\xc3\x80", "\xc3a"} {
		words[s] = true
	}
	clusterOnly, err := build(true, "", "")
	if err != nil {
		t.Fatal(err)
	}
	n, positive := 0, 0
	for word := range words {
		// Leading '=' is a legal command name, but special lexical validation
		// may reject independently; require each competitor to compile alone.
		_, err := build(false, word, "")
		if err != nil {
			t.Fatalf("invalid competitor %q: %v", word, err)
		}
		expected := owns(word)
		if expected {
			positive++
		}
		result, _ := clusterOnly.Inspect(t.Context(), cli.InspectionRequest{Args: []string{word}})
		recognized := false
		for _, token := range result.Tokens {
			if token.Role == cli.TokenRoleFlag {
				recognized = true
			}
		}
		// Missing-value custody may not produce a published occurrence; Compile's
		// ownership expectation is independent of later argument allocation.
		if recognized && !expected {
			t.Errorf("runtime owns unexpected token %q", word)
		}
		_, err = build(true, word, "")
		if (err != nil) != expected {
			t.Errorf("word=%q reject=%t want=%t err=%v", word, err != nil, expected, err)
		}
		if err != nil {
			found := false
			for _, d := range cli.Diagnostics(err).Diagnostics {
				if d.Code == cli.DiagnosticInvalidDeclaration {
					found = true
				}
			}
			if !found {
				t.Errorf("word=%q wrong diagnostic %v", word, err)
			}
		}
		n++
	}
	t.Logf("concrete tokens=%d, owned=%d", n, positive)
}

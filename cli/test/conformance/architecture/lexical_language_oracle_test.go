package conformance

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
)

// Independent concrete byte-language oracle. Each case enumerates every
// concrete command word (all ASCII case variants and every proper byte
// prefix), so the finite test is complete for the authored command names.
// It does not use the product's language intersection or region routines.
func TestCompleteTokenOwnershipOracle(t *testing.T) {
	t.Parallel()
	type cfg struct {
		Text  string
		Fixed bool
	}
	names := []string{"a", "A", "ab", "aB", "a=b", "A=b", "\xc3", "\xc3\xa9", "a\xc3\xa9"}
	fold := func(s string, enabled bool) string {
		if !enabled {
			return s
		}
		b := []byte(s)
		for i, v := range b {
			if 'A' <= v && v <= 'Z' {
				b[i] = v + 32
			}
		}
		return string(b)
	}
	words := func(name string, folded, prefix bool) []string {
		var out []string
		var expand func([]byte, int)
		expand = func(b []byte, i int) {
			if i == len(b) {
				out = append(out, string(b))
				if prefix {
					for n := 1; n < len(b); n++ {
						out = append(out, string(b[:n]))
					}
				}
				return
			}
			expand(b, i+1)
			if folded && (('a' <= b[i] && b[i] <= 'z') || ('A' <= b[i] && b[i] <= 'Z')) {
				c := append([]byte(nil), b...)
				c[i] ^= 32
				expand(c, i+1)
			}
		}
		expand([]byte(name), 0)
		return out
	}
	mode := func(folded bool) cli.NameNormalization {
		if folded {
			return cli.NameNormalizationASCIICaseFold
		}
		return cli.NameNormalizationExact
	}
	cases, overlaps := 0, 0
	for _, flag := range names {
		for _, cmd := range names {
			for _, ff := range []bool{false, true} {
				for _, cf := range []bool{false, true} {
					for _, prefix := range []bool{false, true} {
						for form := range 4 {
							var witness string
							for _, word := range words(cmd, cf, prefix) {
								base := fold(flag, ff)
								token := fold(word, ff)
								accepts := form == 0 && token == base
								if len(token) > len(base) && strings.HasPrefix(token, base) {
									rest := token[len(base):]
									accepts = accepts || form == 1 || form == 3 || (form == 2 && strings.HasPrefix(rest, "="))
								}
								if accepts {
									witness = word
									break
								}
							}
							want := witness != ""
							cases++
							if want {
								overlaps++
							}
							name := fmt.Sprintf("flag=%q cmd=%q ff=%t cf=%t prefix=%t form=%d", flag, cmd, ff, cf, prefix, form)
							selected := ""
							build := func(includeFlag, includeCommand bool) (cli.Application, error) {
								definition := cli.Definition[cfg]{Name: "tool", Help: cli.HelpConfig{Disabled: true}, Declare: func(b *cli.CommandBuilder[cfg]) {
									b.Dialect.FlagNormalization(mode(ff))
									b.Dialect.CommandNormalization(mode(cf))
									if prefix {
										b.Dialect.CommandMatching(cli.NameMatchingUniquePrefix)
									}
									if includeFlag {
										switch form {
										case 0:
											b.Flags.Bool(&b.Config.Fixed).Literal(flag).FixedValue(true)
										case 1:
											b.Flags.String(&b.Config.Text).Literal(flag).ValueForms(cli.FlagValueFormJoined)
										case 2:
											b.Flags.String(&b.Config.Text).Literal(flag).ValueForms(cli.FlagValueFormAssigned)
										case 3:
											b.Flags.String(&b.Config.Text).Literal(flag).ValueForms(cli.FlagValueFormJoined, cli.FlagValueFormAssigned)
										}
									}
									if includeCommand {
										b.Subcommands.Command(cli.Command[cfg]{Name: cmd, Run: func(context.Context, *cfg) error { selected = "child"; return nil }})
									}
								}, Run: func(_ context.Context, c *cfg) error {
									selected = "root"
									if c.Fixed {
										selected = "fixed"
									}
									if form != 0 {
										selected = "value=" + c.Text
									}
									return nil
								}}
								return cli.Compile(definition)
							}
							_, err := build(true, true)
							if (err != nil) != want {
								t.Errorf("%s witness=%q Compile err=%v wantReject=%t", name, witness, err, want)
								continue
							}
							if !want {
								continue
							}
							if !invalidDeclarationDiagnostic(err) {
								t.Errorf("%s nonownership rejection: %v", name, err)
							}
							// Both independently legal owners must actually recognize the witness.
							for _, includeFlag := range []bool{false, true} {
								app, e := build(includeFlag, !includeFlag)
								if e != nil {
									t.Fatalf("%s invalid isolated control: %v", name, e)
								}
								selected = ""
								e = app.Run(t.Context(), cli.RunRequest{Args: []string{witness}})
								expected := lexicalLanguageExpected(includeFlag, form, witness, flag)
								if e != nil || selected != expected {
									t.Errorf("%s witness=%q isolated flag=%t got=%q err=%v expected=%q", name, witness, includeFlag, selected, e, expected)
								}
							}
						}
					}
				}
			}
		}
	}
	t.Logf("compared %d declarations, %d independently overlapping languages", cases, overlaps)
}

func invalidDeclarationDiagnostic(err error) bool {
	for _, d := range cli.Diagnostics(err).Diagnostics {
		if d.Code == cli.DiagnosticInvalidDeclaration {
			return true
		}
	}
	return false
}

func lexicalLanguageExpected(includeFlag bool, form int, witness, flag string) string {
	if !includeFlag {
		return "child"
	}
	if form == 0 {
		return "fixed"
	}
	value := witness[len(flag):]
	if (form == 2 || form == 3) && strings.HasPrefix(value, "=") {
		value = value[1:]
	}
	return "value=" + value
}

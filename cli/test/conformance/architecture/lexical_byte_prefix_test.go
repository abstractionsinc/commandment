package conformance

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
)

func TestBytePrefixCommandOwnership(t *testing.T) {
	t.Parallel()
	type config struct {
		Value string
		Fixed bool
	}
	for _, tc := range []struct {
		name, literal, child, token string
		joined, prefix, overlap     bool
	}{
		{"partial-utf8-command-prefix", "\xc3", "\xc3\xa9clair", "\xc3", false, true, true},
		{"complete-utf8-command-prefix", "\xc3\xa9", "\xc3\xa9clair", "\xc3\xa9", false, true, true},
		{"exact-name-not-prefix", "\xc3", "\xc3\xa9clair", "\xc3", false, false, false},
		{"mixed-normalization-joined", "A", "abc", "Abc", true, false, true},
		{"different-base", "Z", "abc", "abc", true, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			for _, both := range []bool{false, true} {
				for _, flag := range []bool{false, true} {
					if both && !flag {
						continue
					}
					selected := ""
					definition := cli.Definition[config]{Name: "tool", Help: cli.HelpConfig{Disabled: true}, Declare: func(b *cli.CommandBuilder[config]) {
						b.Dialect.FlagNormalization(cli.NameNormalizationExact)
						b.Dialect.CommandNormalization(cli.NameNormalizationASCIICaseFold)
						if tc.prefix {
							b.Dialect.CommandMatching(cli.NameMatchingUniquePrefix)
						}
						if flag {
							if tc.joined {
								b.Flags.String(&b.Config.Value).Literal(tc.literal).ValueForms(cli.FlagValueFormJoined)
							} else {
								b.Flags.Bool(&b.Config.Fixed).Literal(tc.literal).FixedValue(true)
							}
						}
						if both || !flag {
							b.Subcommands.Command(cli.Command[config]{Name: tc.child, Run: func(context.Context, *config) error { selected = "child"; return nil }})
						}
					}, Run: func(_ context.Context, c *config) error {
						selected = "root"
						if tc.joined && c.Value != "" {
							selected += "=" + c.Value
						}
						if c.Fixed {
							selected += "=true"
						}
						return nil
					}}
					app, err := cli.Compile(definition)
					if both && tc.overlap {
						requireOverlapRejected(t, app, selected, tc.token, err)
						continue
					}
					if err != nil {
						t.Fatalf("legal control Compile rejected: %v", err)
					}
					// The exact child is not expected to claim its prefix. Z's flag is not
					// expected to claim abc. All overlapping isolated controls must own token.
					if !tc.overlap {
						continue
					}
					err = app.Run(t.Context(), cli.RunRequest{Args: []string{tc.token}})
					if err != nil {
						t.Fatalf("isolated control Run: %v", err)
					}
					want := "child"
					switch {
					case !flag:
					case tc.joined:
						want = "root=" + tc.token[len(tc.literal):]
					default:
						want = "root=true"
					}
					if selected != want {
						t.Errorf("selected=%q want=%q", selected, want)
					}
				}
			}
		})
	}
}

func requireOverlapRejected(t *testing.T, app cli.Application, selected, token string, err error) {
	t.Helper()
	if err == nil {
		t.Errorf("overlapping Compile accepted")
		t.Logf("combined Run: %q err=%v", selected, app.Run(t.Context(), cli.RunRequest{Args: []string{token}}))
		return
	}
	for _, d := range cli.Diagnostics(err).Diagnostics {
		if d.Code == cli.DiagnosticInvalidDeclaration {
			return
		}
	}
	t.Errorf("unexpected rejection: %+v", cli.Diagnostics(err))
}

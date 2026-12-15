package conformance

import (
	"context"
	"testing"
	"unicode/utf8"

	"github.com/abstractionsinc/commandment/cli"
)

func TestDashlessByteBoundaries(t *testing.T) {
	t.Parallel()
	type cfg struct {
		Text    string
		Flag    bool
		Literal string
	}
	for _, tc := range []struct {
		name, literal, child, token, exclude string
		member                               rune
		attached, overlap                    bool
	}{
		{name: "joined-base-crosses-utf8-member", literal: "\xc3", token: "\xc3\xa9x", member: 'é', attached: true, overlap: true},
		{name: "raw-exclusion-not-replacement", child: "\uFFFD", token: "\uFFFD", exclude: "\xc3", member: utf8.RuneError, overlap: true},
		{name: "replacement-exclusion-not-raw", child: "\xc3", token: "\xc3", exclude: "\uFFFD", member: utf8.RuneError, overlap: true},
		{name: "exact-replacement-excluded", child: "\uFFFD", token: "\uFFFD", exclude: "\uFFFD", member: utf8.RuneError, overlap: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			selected := ""
			build := func(member, other bool) (cli.Application, error) {
				definition := cli.Definition[cfg]{Name: "tool", Help: cli.HelpConfig{Disabled: true}, Declare: func(b *cli.CommandBuilder[cfg]) {
					b.Dialect.DashlessFlags(cli.DashlessFlagModeInitialCluster)
					if tc.exclude != "" {
						b.Dialect.EndOfOptions(tc.exclude)
					}
					if member {
						if tc.attached {
							b.Flags.String(&b.Config.Text).Short(tc.member).ValueForms(cli.FlagValueFormJoined)
						} else {
							b.Flags.Bool(&b.Config.Flag).Short(tc.member).FixedValue(true)
						}
					}
					if other {
						if tc.literal != "" {
							b.Flags.String(&b.Config.Literal).Literal(tc.literal).ValueForms(cli.FlagValueFormJoined)
						} else {
							b.Subcommands.Command(cli.Command[cfg]{Name: tc.child, Run: func(context.Context, *cfg) error { selected = "child"; return nil }})
						}
					}
				}, Run: func(_ context.Context, c *cfg) error {
					switch {
					case c.Flag:
						selected = "member"
					case c.Text != "":
						selected = "member=" + c.Text
					case c.Literal != "":
						selected = "literal=" + c.Literal
					default:
						selected = "root"
					}
					return nil
				}}
				return cli.Compile(definition)
			}
			for _, mode := range [][2]bool{{true, false}, {false, true}, {true, true}} {
				member, other := mode[0], mode[1]
				app, err := build(member, other)
				if member && other && tc.overlap {
					if err == nil {
						t.Errorf("combined Compile admitted overlap")
						selected = ""
						err = app.Run(t.Context(), cli.RunRequest{Args: []string{tc.token}})
						t.Logf("combined selects=%q err=%v", selected, err)
					}
					continue
				}
				if err != nil {
					t.Fatalf("legal control rejected: %v", err)
				}
				if !tc.overlap {
					continue
				}
				selected = ""
				err = app.Run(t.Context(), cli.RunRequest{Args: []string{tc.token}})
				want := "child"
				if member {
					want = "member"
					if tc.attached {
						want += "=x"
					}
				} else if tc.literal != "" {
					want = "literal=" + tc.token[len(tc.literal):]
				}
				if err != nil || selected != want {
					t.Errorf("isolated member=%t selected=%q want=%q err=%v", member, selected, want, err)
				}
			}
		})
	}
}

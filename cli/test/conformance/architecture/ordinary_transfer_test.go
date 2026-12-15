package conformance

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
)

func TestOrdinaryTransferSeparatesCompleteWord(t *testing.T) {
	t.Parallel()
	type cfg struct{ Text string }
	for _, excluded := range []bool{false, true} {
		for _, both := range []bool{false, true} {
			for _, flag := range []bool{false, true} {
				if both && !flag {
					continue
				}
				definition := cli.Definition[cfg]{Name: "tool", Help: cli.HelpConfig{Disabled: true}, Declare: func(b *cli.CommandBuilder[cfg]) {
					if excluded {
						b.Dialect.EndOfOptions("ab")
					}
					if flag {
						b.Flags.String(&b.Config.Text).Literal("a").ValueForms(cli.FlagValueFormJoined)
					}
					if both || !flag {
						b.Subcommands.Command(cli.Command[cfg]{Name: "ab", Run: func(context.Context, *cfg) error { return nil }})
					}
				}, Run: func(context.Context, *cfg) error { return nil }}
				app, err := cli.Compile(definition)
				t.Logf("excluded=%t both=%t flag=%t err=%v", excluded, both, flag, err)
				if excluded && both && err != nil {
					t.Errorf("explicit transfer separates the single overlap: %v", err)
				}
				if !excluded && both && err == nil {
					t.Error("real overlap accepted")
				}
				if !both && err != nil {
					t.Errorf("isolated owner illegal: %v", err)
				}
				if excluded && err == nil {
					in, _ := app.Inspect(t.Context(), cli.InspectionRequest{Args: []string{"ab"}})
					if len(in.Tokens) == 0 || in.Tokens[0].Role != cli.TokenRoleEndOfOptions {
						t.Errorf("transfer token custody: %+v", in.Tokens)
					}
				}
			}
		}
	}
}

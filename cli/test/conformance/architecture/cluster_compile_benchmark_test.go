package conformance

import (
	"fmt"
	"strings"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
)

func BenchmarkPublicCaseClassCompile(b *testing.B) {
	type config struct{ Lower, Upper bool }
	for _, n := range []int{8, 16, 32, 64, 128, 256} {
		for _, overlap := range []bool{false, true} {
			b.Run(fmt.Sprintf("length=%d/overlap=%t", n, overlap), func(b *testing.B) {
				name := strings.Repeat("a", n)
				if !overlap {
					name += "z"
				}
				definition := cli.Definition[config]{Name: "scale", Help: cli.HelpConfig{Disabled: true}, Declare: func(root *cli.CommandBuilder[config]) {
					root.Dialect.DashlessFlags(cli.DashlessFlagModeInitialCluster)
					root.Dialect.FlagNormalization(cli.NameNormalizationExact)
					root.Dialect.CommandNormalization(cli.NameNormalizationASCIICaseFold)
					root.Flags.Bool(&root.Config.Lower).Short('a').FixedValue(true)
					root.Flags.Bool(&root.Config.Upper).Short('A').FixedValue(true)
					root.Subcommands.Command(cli.Command[config]{Name: name})
				}}
				b.ReportAllocs()
				for range b.N {
					_, err := cli.Compile(definition)
					if (err != nil) != overlap {
						b.Fatalf("wrong acceptance: %v", err)
					}
				}
			})
		}
	}
}

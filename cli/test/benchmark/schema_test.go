package benchmark

import (
	"fmt"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clibench"
)

func BenchmarkSchema(b *testing.B) {
	for _, declarations := range [...]int{1, 16, 64, 256} {
		definition := cli.Definition[stringConfig]{
			Name: "tool",
			Help: cli.HelpConfig{
				Disabled: true,
			},
			ShellCompletion: cli.ShellCompletion{
				Disabled: true,
			},
			Declare: func(root *cli.CommandBuilder[stringConfig]) {
				for index := range declarations {
					root.Flags.String(&root.Config.Values[index]).Long(fmt.Sprintf("flag-%03d", index))
				}
			},
		}
		app, err := cli.Compile(definition)
		if err != nil {
			b.Fatalf("Schema compile preflight: %v", err)
		}
		schema := app.Schema()
		if len(schema.Commands) != 1 || len(schema.Flags) != declarations {
			b.Fatalf("Schema preflight: commands=%d flags=%d", len(schema.Commands), len(schema.Flags))
		}
		b.Run(fmt.Sprintf("Flags/N=%d", declarations), func(b *testing.B) {
			b.ReportAllocs()
			clibench.Schema(b, app)
		})
	}
	for _, commands := range [...]int{1, 16, 64, 256} {
		app := projectionBreadthFixture(b, commands)
		schema := app.Schema()
		if len(schema.Commands) != commands+1 || len(schema.Flags) != commands {
			b.Fatalf("Schema breadth preflight: commands=%d flags=%d", len(schema.Commands), len(schema.Flags))
		}
		b.Run(fmt.Sprintf("Breadth/Children/N=%d/FlagsPerCommand=1", commands), func(b *testing.B) {
			b.ReportAllocs()
			clibench.Schema(b, app)
		})
	}
	for _, depth := range [...]int{1, 4, 16, 64} {
		app := projectionDepthFixture(b, depth)
		schema := app.Schema()
		if len(schema.Commands) != depth+1 {
			b.Fatalf("Schema depth preflight: commands=%d want=%d", len(schema.Commands), depth+1)
		}
		b.Run(fmt.Sprintf("Depth/N=%d", depth), func(b *testing.B) {
			b.ReportAllocs()
			clibench.Schema(b, app)
		})
	}
}

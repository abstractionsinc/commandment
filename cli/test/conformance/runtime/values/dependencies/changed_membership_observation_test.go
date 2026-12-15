package conformance

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
)

func TestChangedAfterPromotion(t *testing.T) {
	t.Parallel()
	type root struct{}
	type cfg struct {
		M                         map[string]int
		First, Early, Again, Late string
	}
	var seed cli.Destination[cfg, map[string]int]
	var retained []cli.Dependencies
	var counts []int
	var get []bool
	runs := 0
	definition := cli.Definition[root]{Name: "tool", Help: cli.HelpConfig{Disabled: true}, Declare: func(r *cli.CommandBuilder[root]) {
		r.Dialect.ResponseFiles(true)
		r.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[root]) error {
			batch.Command(cli.Command[cfg]{Name: "parent", Declare: func(b *cli.CommandBuilder[cfg]) {
				seed = b.Values.Keyed(&b.Config.M, cli.Value.Keyed(cli.Value.String(), cli.Value.Int()))
				b.Flags.Keyed(seed).Long("map")
				first := b.Values.String(&b.Config.First)
				b.Values.ComputedDefault(first, cli.Value.ComputedBy(func(_ context.Context, c *cfg, d cli.Dependencies) (string, error) {
					retained = append(retained, d)
					counts = append(counts, len(c.M))
					_, ok := d.Get(seed)
					get = append(get, ok)

					if len(c.M) == 1 {
						return "staged", nil
					}
					return "changed", nil
				}).From(seed))
				early := b.Flags.String(&b.Config.Early)
				early.Long("early")
				early.AvailableWhen(b.When.Equal(first, "staged"))
				again := b.Flags.String(&b.Config.Again)
				again.Long("again")
				again.AvailableWhen(b.When.Equal(first, "staged"))
				late := b.Flags.String(&b.Config.Late)
				late.Long("late")
				late.AvailableWhen(b.When.Equal(first, "changed"))
			}, Run: func(_ context.Context, c *cfg) error {
				runs++

				if len(c.M) != 2 || c.First != "changed" || c.Early != "yes" || c.Again != "yes" || c.Late != "yes" {
					t.Errorf("bad handler %+v", c)
				}
				return nil
			}})
			return nil
		})
	}}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatalf("compile %v %+v", err, cli.Diagnostics(err))
	}
	request := cli.RunRequest{Args: []string{"@cfg", "--again", "yes", "--map", "b=2", "--late", "yes"}, ResponseFiles: cli.ResponseFileAccess{Load: func(_ context.Context, _ cli.ResponseFileRequest) (cli.ResponseFile, error) {
		return cli.ResponseFile{Key: "cfg", Content: []byte("parent --map a=1 --early yes")}, nil
	}}}
	err = app.Run(t.Context(), request)

	if err != nil || len(counts) != 2 || counts[0] != 1 || counts[1] != 2 || get[0] || !get[1] || runs != 1 {
		t.Fatal("changed input not correctly reevaluated")
	}
	old, ok := retained[0].Get(seed)
	latest, ok2 := retained[1].Get(seed)

	if !ok || !ok2 || len(old) != 1 || old["a"] != 1 || len(latest) != 2 || latest["b"] != 2 {
		t.Fatal("retained snapshot changed")
	}
	old["b"] = 99
	oldAgain, _ := retained[0].Get(seed)
	if len(oldAgain) != 1 {
		t.Fatal("retained typed value leaked mutation")
	}
}

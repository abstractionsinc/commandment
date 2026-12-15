package conformance

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
)

// A single static command/domain blueprint is selected by two aliases and a
// shortcut. The shortcut contributes a distinct seed before the fixed suffix.
func TestDomainChangedFailure(t *testing.T) {
	t.Parallel()
	type root struct{}
	type child struct{ Mode, Seed, Done string }
	var seen []string
	cause := errors.New("domain b rejected")
	var declarations int
	definition := cli.Definition[root]{Name: "tool", Help: cli.HelpConfig{Disabled: true}, Declare: func(r *cli.CommandBuilder[root]) {
		r.Subcommands.Command(cli.Command[root]{Name: "serve", Declare: func(p *cli.CommandBuilder[root]) {
			p.Shortcut(cli.CommandShortcut{Name: "quick", AppendArgs: []string{"--seed=allowed", "--done=yes"}})
			p.Subcommands.Command(cli.Command[child]{Name: "alpha", Aliases: cli.Aliases("alpine"), Declare: func(c *cli.CommandBuilder[child]) {
				declarations++
				mode := c.Values.String(&c.Config.Mode)
				c.Values.Default(mode, "a")
				c.Flags.ValueFor(mode).Long("mode")
				domain := c.Values.Domain(func(_ context.Context, cfg *child, d cli.Dependencies, b *cli.ValueDomainBuilder[string]) error {
					got, ok := d.Get(mode)
					state, present := d.State(mode)
					if !ok || got != cfg.Mode || !present || state.State() != cli.ResolutionStateResolved {
						t.Errorf("dependency config=%q get=%q/%t state=%v/%t", cfg.Mode, got, ok, state.State(), present)
					}
					seen = append(seen, cfg.Mode)
					if cfg.Mode == "a" {
						b.Value("allowed", "a")
					} else {
						b.Value("denied", "b")
						return cause
					}
					return nil
				}, mode)
				seed := c.Values.Value(&c.Config.Seed, domain)
				c.Flags.ValueFor(seed).Long("seed")
				done := c.Flags.String(&c.Config.Done)
				done.Long("done")
				done.AvailableWhen(c.When.Resolved(seed))
				c.Shortcut(cli.CommandShortcut{Name: "al-other", Args: []string{"--mode=b"}})
			}})
		}})
	}}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatalf("compile %v %+v", err, cli.Diagnostics(err))
	}
	for _, name := range []string{"alpha", "alpine", "al-other"} {
		seen = nil
		_, e := app.Inspect(t.Context(), cli.InspectionRequest{Args: []string{"quick", name}})

		want := "a"
		if name == "al-other" {
			want = "b"
		}
		if !slices.Equal(seen, []string{want}) || (e != nil) != (want == "b") || (want == "b" && !errors.Is(e, cause)) {
			t.Fatalf("independent oracle mismatch %s", name)
		}
	}
	seen = nil
	request := cli.CompletionRequest{Args: []string{"quick", "al"}, Cursor: cli.CompletionCursor{Argument: 1, Byte: 2}}
	result, err := app.Complete(t.Context(), request)
	var items []string
	for _, i := range result.Items {
		items = append(items, i.Value)
	}

	if len(result.Diagnostics) != 1 || result.Diagnostics[0].Code != cli.DiagnosticValueDomainProvisionFailure {
		t.Fatalf("wrong failure custody %+v", result.Diagnostics)
	}
	if declarations != 1 || !errors.Is(err, cause) || !result.Partial || !slices.Contains(items, "alpha") || !slices.Contains(items, "alpine") || slices.Contains(items, "al-other") || len(seen) != 2 || !slices.Contains(seen, "a") || !slices.Contains(seen, "b") {
		t.Fatal("different-observation failure did not preserve independent truth")
	}
}

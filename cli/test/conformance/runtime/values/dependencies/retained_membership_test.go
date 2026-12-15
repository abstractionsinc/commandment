package conformance

import (
	"context"
	"errors"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
)

func TestRetainedViewPublication(t *testing.T) {
	t.Parallel()
	for _, reject := range []bool{false, true} {
		name := "commit"
		if reject {
			name = "reject"
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			type root struct{}
			type cfg struct{ Seed, Peer, First, Second, Early, Again, Late string }
			var seed, peer cli.Destination[cfg, string]
			var retained cli.Dependencies
			firstCalls, secondCalls, runs := 0, 0, 0
			cause := errors.New("nested response failure")
			assertState := func(d cli.Dependencies) {
				t.Helper()
				s, ok := d.State(seed)
				if !ok || s.State() != cli.ResolutionStateResolved {
					t.Errorf("state=%v/%t", s.State(), ok)
				}
				r, ok := s.Representation()
				if !ok || r.Text != "ready" {
					t.Errorf("representation=%+v/%t", r, ok)
				}
				if _, ok := d.State(peer); ok {
					t.Error("peer State authorized")
				}
				if _, ok := d.Get(peer); ok {
					t.Error("peer Get authorized")
				}
			}
			definition := cli.Definition[root]{Name: "tool", Help: cli.HelpConfig{Disabled: true}, Declare: func(r *cli.CommandBuilder[root]) {
				r.Dialect.ResponseFiles(true)
				r.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[root]) error {
					batch.Command(cli.Command[cfg]{Name: "parent", Declare: func(b *cli.CommandBuilder[cfg]) {
						b.Dialect.ResponseFiles(true)
						seed = b.Values.String(&b.Config.Seed)
						peer = b.Values.String(&b.Config.Peer)
						b.Flags.ValueFor(seed).Long("seed")
						b.Flags.ValueFor(peer).Long("peer")
						first := b.Values.String(&b.Config.First)
						b.Values.ComputedDefault(first, cli.Value.ComputedBy(func(_ context.Context, c *cfg, d cli.Dependencies) (string, error) {
							firstCalls++
							retained = d
							assertState(d)
							_, ok := d.Get(seed)

							if c.Seed != "ready" || c.Peer != "" {
								t.Errorf("bad config %+v", c)
							}
							if ok {
								return "published", nil
							}
							return "staged", nil
						}).From(seed))
						second := b.Values.String(&b.Config.Second)
						b.Values.ComputedDefault(second, cli.Value.ComputedBy(func(_ context.Context, c *cfg, d cli.Dependencies) (string, error) {
							secondCalls++
							assertState(d)
							assertState(retained)
							v, ok := d.Get(seed)
							old, oldOK := retained.Get(seed)

							if !ok || v != "ready" || c.Seed != "ready" {
								t.Error("published callback cannot observe seed")
							}
							if oldOK && old != "ready" {
								t.Error("retained value corrupted")
							}
							return "published", nil
						}).From(seed))
						early := b.Flags.String(&b.Config.Early)
						early.Long("early")
						early.AvailableWhen(b.When.Equal(first, "staged"))
						again := b.Flags.String(&b.Config.Again)
						again.Long("again")
						again.AvailableWhen(b.When.Equal(first, "staged"))
						late := b.Flags.String(&b.Config.Late)
						late.Long("late")
						late.AvailableWhen(b.When.Equal(second, "published"))
					}, Run: func(_ context.Context, c *cfg) error {
						runs++

						if c.First != "staged" || c.Second != "published" || c.Early != "yes" || c.Again != "yes" || c.Late != "yes" {
							t.Errorf("unexpected result %+v", c)
						}
						return nil
					}})
					return nil
				})
			}}
			app, err := cli.Compile(definition)
			if err != nil {
				t.Fatalf("compile: %v %+v", err, cli.Diagnostics(err))
			}
			content := "parent --seed ready --peer unrelated --early yes"
			if reject {
				content += " @missing"
			}
			request := cli.RunRequest{Args: []string{"@cfg", "--again", "yes", "--late", "yes"}, ResponseFiles: cli.ResponseFileAccess{Load: func(_ context.Context, r cli.ResponseFileRequest) (cli.ResponseFile, error) {
				if r.Path == "missing" {
					return cli.ResponseFile{}, cause
				}
				return cli.ResponseFile{Key: "cfg", Content: []byte(content)}, nil
			}}}
			err = app.Run(t.Context(), request)
			assertState(retained)
			v, ok := retained.Get(seed)

			if reject {
				if !errors.Is(err, cause) || firstCalls != 1 || secondCalls != 0 || runs != 0 || ok {
					t.Fatal("rejected branch escaped")
				}
			} else {
				if err != nil || firstCalls != 1 || secondCalls != 1 || runs != 1 || !ok || v != "ready" {
					t.Fatal("published observation/re-demand mismatch")
				}
			}
		})
	}
}

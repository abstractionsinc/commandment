package conformance

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestInspectionProfileDomainClosure(t *testing.T) {
	t.Parallel()
	type cfg struct{ Profile, Choice string }
	testDefinition := cli.Definition[cfg]{Name: "tool", Help: cli.HelpConfig{Disabled: true}, Run: func(context.Context, *cfg) error { return nil }, Declare: func(r *cli.CommandBuilder[cfg]) {
		d := cli.Value.Domain(cli.Value.Assign[string](), func(b *cli.ValueDomainBuilder[string]) { b.Value("a", "a"); b.Value("b", "b") })
		p := r.Values.Value(&r.Config.Profile, d)
		r.Values.Default(p, "a")
		r.Flags.ValueFor(p).Occurrences(cli.Count.Optional()).Long("profile")
		r.Profiles.Switch(p, func(c *cli.GrammarProfileCases[cfg, string]) {
			c.Case("a", func(*cli.CommandBuilder[cfg]) {})
			c.Case("b", func(s *cli.CommandBuilder[cfg]) {
				d2 := cli.Value.Domain(cli.Value.Assign[string](), func(b *cli.ValueDomainBuilder[string]) { b.Value("x", "x"); b.Value("y", "y") })
				v := s.Values.Value(&s.Config.Choice, d2)
				s.Flags.ValueFor(v).Long("choice")
			})
		})
	}}
	a := clitest.Compile(t, testDefinition)
	staticEntries := 0
	for _, entry := range a.Schema().ValueDomainEntries {
		if entry.Name == "x" || entry.Name == "y" {
			staticEntries++
		}
	}
	if staticEntries != 2 {
		t.Fatalf("static Schema has %d child-domain entries, want 2", staticEntries)
	}
	for _, p := range []string{"a", "b"} {
		t.Run(p, func(t *testing.T) {
			t.Parallel()
			args := []string{"--profile", p}
			if p == "b" {
				args = append(args, "--choice", "x")
			}
			in, e := a.Inspect(t.Context(), cli.InspectionRequest{Args: args})
			if e != nil {
				t.Fatal(e)
			}
			ids := map[cli.ValueID]bool{}
			for _, c := range in.Commands {
				for _, id := range c.Values {
					ids[id] = true
				}
			}
			for id := range in.Values {
				ids[id] = true
			}
			for id := range in.Facts {
				ids[id] = true
			}
			profileEntries := 0
			for _, entry := range in.ValueDomainEntries {
				if entry.Name == "x" || entry.Name == "y" {
					profileEntries++
				}
			}
			want := 0
			if p == "b" {
				want = 2
			}
			if profileEntries != want {
				t.Fatalf("profile %s retains %d child-domain entries, want %d", p, profileEntries, want)
			}
			for i, d := range in.ValueDomains {
				for _, entry := range d.Entries {
					if _, present := in.ValueDomainEntries[entry]; !present {
						t.Errorf("domain %d has dangling entry %v", i, entry)
					}
				}
				for _, u := range d.Uses {
					if !ids[u.Destination] {
						t.Errorf("domain %d dangling use %v; retained ids=%v", i, u.Destination, ids)
					}
				}
			}
		})
	}
}

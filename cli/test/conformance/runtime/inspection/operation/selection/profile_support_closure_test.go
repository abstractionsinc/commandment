package conformance

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestInspectionRetainedSuppressionConditionClosure(t *testing.T) {
	t.Parallel()
	type cfg struct {
		Profile string
		Quiet   bool
		Unused  string
	}
	testDefinition := cli.Definition[cfg]{Name: "tool", Help: cli.HelpConfig{Disabled: true}, Run: func(context.Context, *cfg) error { return nil }, Declare: func(r *cli.CommandBuilder[cfg]) {
		d := cli.Value.Domain(cli.Value.Assign[string](), func(b *cli.ValueDomainBuilder[string]) { b.Value("a", "a"); b.Value("b", "b") })
		p := r.Values.Value(&r.Config.Profile, d)
		r.Values.Default(p, "b")
		r.Flags.ValueFor(p).Occurrences(cli.Count.Optional()).Long("profile")
		r.Advisory.Always(cli.Advisory{Code: "ready", Severity: cli.NoticeSeverityWarning, Message: "ready"})
		r.Profiles.Switch(p, func(c *cli.GrammarProfileCases[cfg, string]) {
			c.Case("a", func(s *cli.CommandBuilder[cfg]) {
				q := s.Values.Bool(&s.Config.Quiet)
				s.Flags.ValueFor(q).Long("quiet")
				s.Flags.String(&s.Config.Unused).Long("unused")
				s.Notice.SuppressWhen(s.When.Equal(q, true), cli.NoticeMatch{AdvisoryCode: "ready"})
			})
			c.Case("b", func(s *cli.CommandBuilder[cfg]) {
				s.Notice.SuppressWhen(s.When.Resolved(p), cli.NoticeMatch{AdvisoryCode: "ready"})
			})
		})
	}}
	a := clitest.Compile(t, testDefinition)
	for index, p := range []string{"a", "b"} {
		t.Run(p, func(t *testing.T) {
			t.Parallel()
			args := []string{"--profile", p}
			if p == "a" {
				args = append(args, "--quiet", "true")
			}
			in, e := a.Inspect(t.Context(), cli.InspectionRequest{Args: args})
			if e != nil {
				t.Fatal(e)
			}
			requireInspectionDeclarationClosure(t, in)
			c := in.Commands[in.Selection.Command.Root]
			ids := map[cli.ValueID]bool{}
			for id := range in.Values {
				ids[id] = true
			}
			for id := range in.Facts {
				ids[id] = true
			}
			for _, id := range c.Values {
				ids[id] = true
			}
			for i, s := range c.NoticeSuppressions {
				if !ids[s.Condition.Destination] {
					t.Errorf("slot %d dangling condition destination %v", i, s.Condition.Destination)
				}
			}
			if len(c.NoticeSuppressions) != 2 || len(in.Notices) != 1 || len(in.Notices[0].SuppressedBy) != 1 || in.Notices[0].SuppressedBy[0].Index != index {
				t.Fatalf("suppression slots/locators changed: %+v %+v", c.NoticeSuppressions, in.Notices)
			}
			if p == "b" {
				for _, id := range c.Values {
					if id == c.NoticeSuppressions[0].Condition.Destination {
						t.Fatal("support-only condition destination is an effective member")
					}
				}
				for _, spelling := range in.FlagSpellings {
					if spelling.Spelling.Text == "--unused" || spelling.Spelling.Text == "--quiet" {
						t.Fatalf("inactive spelling retained: %+v", spelling)
					}
				}
			}
		})
	}
}

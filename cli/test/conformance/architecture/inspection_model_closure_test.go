package conformance

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"reflect"
	"strconv"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
)

func compileInspectionFixture[C any](t testing.TB, def cli.Definition[C]) cli.Application {
	t.Helper()
	app, err := cli.Compile(def)
	if err != nil {
		t.Fatal(err)
	}
	return app
}

func inspectionDigest(t testing.TB, in cli.Inspection) {
	t.Helper()
	raw, err := json.Marshal(publicSnapshot(reflect.ValueOf(in)))
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("artifact %x size=%d", sha256.Sum256(raw), len(raw))
}

func requireInspectionIDs[K comparable, V any](t *testing.T, owner string, ids []K, records map[K]V) {
	t.Helper()
	var zero K
	for _, id := range ids {
		if id == zero {
			continue
		}
		if _, ok := records[id]; !ok {
			t.Errorf("%s: missing identity %v", owner, id)
		}
	}
}

func requireInspectionDeclarationClosure(t *testing.T, in cli.Inspection) {
	t.Helper()
	requireInspectionIDs(t, "command order", in.CommandOrder, in.Commands)
	requireInspectionIDs(t, "selection", in.Selection.Command.Path, in.Commands)
	for _, c := range in.Commands {
		requireInspectionIDs(t, "command parent", []cli.CommandID{c.Parent}, in.Commands)
		requireInspectionIDs(t, "children", c.Children, in.Commands)
		requireInspectionIDs(t, "canonical entry", []cli.CommandEntryID{c.CanonicalEntry}, in.CommandEntries)
		requireInspectionIDs(t, "command entries", c.CommandEntries, in.CommandEntries)
		requireInspectionIDs(t, "actions", c.ActionEntries, in.ActionEntries)
		requireInspectionIDs(t, "defaults", c.CommandDefaults, in.CommandDefaults)
		requireInspectionIDs(t, "providers", c.CommandProviders, in.CommandProviders)
		requireInspectionIDs(t, "flags", c.Flags, in.Flags)
		requireInspectionIDs(t, "argument forms", c.ArgumentForms, in.ArgumentForms)
		requireInspectionIDs(t, "values", c.Values, in.Values)
		requireInspectionIDs(t, "facts", c.Facts, in.Facts)
		requireInspectionIDs(t, "fact values", c.Facts, in.Values)
		requireInspectionIDs(t, "profile selector", []cli.ValueID{c.ProfileSelector}, in.Values)
		requireInspectionIDs(t, "required access", c.Access.Values, in.Values)
		requireInspectionIDs(t, "optional access", c.Access.OptionalValues, in.Values)
		requireInspectionIDs(t, "state access", c.Access.ValueStates, in.Values)
		requireInspectionIDs(t, "signal policies", c.SignalPolicies, in.SignalPolicies)
		for _, rule := range c.Rules {
			requireInspectionIDs(t, "rule subjects", rule.Subjects, in.Values)
			requireInspectionIDs(t, "rule dependencies", rule.Dependencies, in.Values)
		}
	}
	for _, entry := range in.CommandEntries {
		requireInspectionIDs(t, "entry owner", []cli.CommandID{entry.Parent}, in.Commands)
		requireInspectionIDs(t, "target path", entry.TargetPath, in.Commands)
		requireInspectionIDs(t, "entry provider", []cli.CommandProviderID{entry.Provider}, in.CommandProviders)
		for _, d := range entry.Defaults {
			requireInspectionIDs(t, "shortcut default", []cli.ValueID{d.Destination}, in.Values)
		}
	}
	for _, entry := range in.ActionEntries {
		requireInspectionIDs(t, "action owner", []cli.CommandID{entry.Parent}, in.Commands)
	}
	for _, entry := range in.CommandDefaults {
		requireInspectionIDs(t, "default owner and target", []cli.CommandID{entry.Parent, entry.Target}, in.Commands)
	}
	for _, p := range in.CommandProviders {
		requireInspectionIDs(t, "provider owner", []cli.CommandID{p.Parent}, in.Commands)
		requireInspectionIDs(t, "provider entries", p.CommandEntries, in.CommandEntries)
		requireInspectionIDs(t, "provider dependencies", p.Dependencies, in.Values)
	}
	for _, f := range in.Flags {
		requireInspectionIDs(t, "flag owner", []cli.CommandID{f.Command}, in.Commands)
		requireInspectionIDs(t, "flag destination", []cli.ValueID{f.Destination}, in.Values)
		requireInspectionIDs(t, "flag spellings", f.Spellings, in.FlagSpellings)
	}
	for _, f := range in.FlagSpellings {
		requireInspectionIDs(t, "spelling owner", []cli.FlagID{f.Flag}, in.Flags)
	}
	for _, f := range in.ArgumentForms {
		requireInspectionIDs(t, "form owner", []cli.CommandID{f.Command}, in.Commands)
		requireInspectionIDs(t, "terms", f.Terms, in.ArgumentTerms)
	}
	for _, term := range in.ArgumentTerms {
		requireInspectionIDs(t, "term owner", []cli.ArgumentFormID{term.Form}, in.ArgumentForms)
		requireInspectionIDs(t, "term destination", []cli.ValueID{term.Destination}, in.Values)
		requireInspectionIDs(t, "term origins", term.InputOrigins, in.Origins)
	}
	for _, e := range in.EnvironmentInputs {
		requireInspectionIDs(t, "environment owner", []cli.CommandID{e.Command}, in.Commands)
		requireInspectionIDs(t, "environment value", []cli.ValueID{e.Destination}, in.Values)
	}
	for _, d := range in.ValueDomains {
		requireInspectionIDs(t, "domain owner", []cli.CommandID{d.Command}, in.Commands)
		requireInspectionIDs(t, "domain dependencies", d.Dependencies, in.Values)
		requireInspectionIDs(t, "domain entries", d.Entries, in.ValueDomainEntries)
		for _, u := range d.Uses {
			requireInspectionIDs(t, "domain use", []cli.ValueID{u.Destination}, in.Values)
		}
	}
	for _, d := range in.ValueDomainEntries {
		requireInspectionIDs(t, "canonical domain entry", []cli.ValueDomainEntryID{d.Canonical}, in.ValueDomainEntries)
	}
	for _, v := range in.Values {
		requireInspectionIDs(t, "value candidates", v.Candidates, in.ValueCandidates)
		requireInspectionIDs(t, "value contributors", v.Contributors, in.ValueCandidates)
		requireInspectionIDs(t, "value blockers", v.BlockedBy, in.Values)
		for _, p := range v.Producers {
			requireInspectionIDs(t, "producer dependencies", p.Dependencies, in.Values)
			requireInspectionIDs(t, "producer blockers", p.BlockedBy, in.Values)
			requireInspectionIDs(t, "producer origins", p.Origins, in.Origins)
		}
		for _, r := range v.Entries {
			requireInspectionIDs(t, "entry candidate", []cli.ValueCandidateID{r.Candidate}, in.ValueCandidates)
		}
		for _, r := range v.Elements {
			requireInspectionIDs(t, "element candidate", []cli.ValueCandidateID{r.Candidate}, in.ValueCandidates)
		}
	}
	for _, c := range in.ValueCandidates {
		requireInspectionIDs(t, "candidate destination", []cli.ValueID{c.Destination}, in.Values)
		requireInspectionIDs(t, "candidate origins", c.Origins, in.Origins)
		requireInspectionIDs(t, "candidate suppressors", c.SuppressedBy, in.ValueCandidates)
		requireInspectionIDs(t, "candidate conflicts", c.ConflictsWith, in.ValueCandidates)
	}
}

func TestInspectionRetainsUnevaluatedDeclarationIdentities(t *testing.T) {
	t.Parallel()
	type config struct{ Label string }
	definition := cli.Definition[config]{Name: "tool", Declare: func(root *cli.CommandBuilder[config]) {
		root.Flags.String(&root.Config.Label).Long("label")
		root.Subcommands.Command(cli.Command[config]{Name: "child", Declare: func(child *cli.CommandBuilder[config]) { child.Flags.String(&child.Config.Label).Long("child-label") }})
	}, Run: func(context.Context, *config) error { return nil }}
	app := compileInspectionFixture(t, definition)
	for _, args := range [][]string{nil, {"--help"}, {"--unknown"}, {"--label", "x"}, {"child", "--help"}} {
		t.Run(fmt.Sprint(args), func(t *testing.T) {
			t.Parallel()
			request := cli.InspectionRequest{Args: args}
			in, err := app.Inspect(t.Context(), request)
			if len(in.Commands) == 0 {
				t.Fatalf("missing catalog: %v", err)
			}
			requireInspectionDeclarationClosure(t, in)
			inspectionDigest(t, in)
		})
	}
}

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
	a := compileInspectionFixture(t, testDefinition)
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
			inspectionDigest(t, in)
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
	a := compileInspectionFixture(t, testDefinition)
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

func TestInspectionVisibilityIndependentOfCatalogMembership(t *testing.T) {
	t.Parallel()
	type config struct{ Hidden, Public bool }
	app := compileInspectionFixture(t, cli.Definition[config]{Name: "tool", Help: cli.HelpConfig{ReplaceEntries: func(entries *cli.HelpActionEntries) {
		entries.Long("private-help").Hidden()
		entries.Long("public-help")
	}}, Declare: func(b *cli.CommandBuilder[config]) {
		b.Flags.Bool(&b.Config.Hidden).Hidden().Long("hidden")
		public := b.Flags.Bool(&b.Config.Public)
		public.Long("public")
		public.Long("private-spelling").Hidden()
	}, Run: func(context.Context, *config) error { return nil }})
	got, err := app.Inspect(t.Context(), cli.InspectionRequest{Args: []string{"--hidden", "--public"}})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{"--hidden": false, "--public": true, "--private-spelling": false}
	for _, spelling := range got.FlagSpellings {
		expected, ok := want[spelling.Spelling.Text]
		if !ok {
			continue
		}
		if spelling.Visible != expected || !spelling.Available {
			t.Errorf("spelling=%+v", spelling)
		}
		flag := got.Flags[spelling.Flag]
		if flag.Visible != (spelling.Spelling.Text != "--hidden") || !flag.Available {
			t.Errorf("flag=%+v", flag)
		}
		delete(want, spelling.Spelling.Text)
	}
	if len(want) != 0 {
		t.Fatalf("missing spellings: %v", want)
	}
	actions := map[string]bool{"--private-help": false, "--public-help": true}
	for _, action := range got.ActionEntries {
		if expected, ok := actions[action.Long]; ok {
			if action.Visible != expected || !action.Available {
				t.Errorf("action=%+v", action)
			}
			delete(actions, action.Long)
		}
	}
	if len(actions) != 0 {
		t.Fatalf("missing action entries: %v", actions)
	}
}

func TestInspectionConditionalFormOwnsTermEligibility(t *testing.T) {
	t.Parallel()
	for _, show := range []bool{false, true} {
		type config struct{ Show bool }
		calls := 0
		app := compileInspectionFixture(t, cli.Definition[config]{Name: "tool", Declare: func(b *cli.CommandBuilder[config]) {
			v := b.Values.Bool(&b.Config.Show)
			b.Values.Default(v, show)
			b.Arguments.Form(func(f *cli.ArgumentFormBuilder[config]) { f.Literal("alpha") }).VisibleWhen(b.When.Equal(v, true))
		}, Run: func(context.Context, *config) error { calls++; return nil }})
		got, err := app.Inspect(t.Context(), cli.InspectionRequest{Args: []string{"alpha"}})
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, term := range got.ArgumentTerms {
			if term.Literal != "alpha" {
				continue
			}
			found = true
			form, ok := got.ArgumentForms[term.Form]
			if !ok || !form.Available || !term.Available || form.Visible != show || term.Visible != show {
				t.Fatalf("show=%t form=%+v term=%+v", show, form, term)
			}
		}
		if !found || calls != 0 {
			t.Fatalf("found=%t calls=%d", found, calls)
		}
		if err := app.Run(t.Context(), cli.RunRequest{Args: []string{"alpha"}}); err != nil || calls != 1 {
			t.Fatalf("run err=%v calls=%d", err, calls)
		}
	}
}

func TestInspectionEightVisibilityFamilies(t *testing.T) { //nolint:tparallel // Subtests share mutable provider, domain, handler, and renderer counters.
	t.Parallel()
	type C struct {
		Hidden, Public       bool
		Profile, Choice, Arg string
	}
	var handlers, renderers, providers, domains int
	app := compileInspectionFixture(t, cli.Definition[C]{Name: "eight", Description: cli.Description{Short: "app source"}, Localization: cli.Localization{DefaultLocale: "de", Bundles: []cli.TranslationBundle{{Locale: "fr", Translations: cli.Translations{"app source": "app cible"}}}}, Help: cli.HelpConfig{ReplaceEntries: func(e *cli.HelpActionEntries) { e.Long("public-help"); e.Long("private-help").Hidden() }, Renderer: func(context.Context, cli.HelpPage, cli.TextFormat) (string, error) { renderers++; return "help", nil }}, Run: func(context.Context, *C) error { handlers++; return nil }, Declare: func(b *cli.CommandBuilder[C]) {
		b.Subcommands.Command(cli.Command[struct{}]{Name: "private-child", Hidden: true})
		b.Subcommands.CommandsFrom(func(_ context.Context, p *cli.CommandBatch[C]) error {
			providers++
			p.Localization(cli.Localization{DefaultLocale: "de", Bundles: []cli.TranslationBundle{{Locale: "fr", Translations: cli.Translations{"remote source": "remote cible"}}}})
			p.Command(cli.Command[struct{}]{Name: "remote", Description: cli.Description{Short: "remote source"}})
			return nil
		})
		b.Flags.Bool(&b.Config.Hidden).Hidden().Long("hidden")
		pub := b.Flags.Bool(&b.Config.Public)
		pub.Long("public")
		pub.Long("private-spelling").Hidden()
		p := b.Values.Value(&b.Config.Profile, cli.Value.Domain(cli.Value.Assign[string](), func(d *cli.ValueDomainBuilder[string]) { d.Value("on", "on"); d.Value("off", "off") }))
		b.Values.Default(p, "on")
		b.Flags.ValueFor(p).Occurrences(cli.Count.Optional()).Long("profile")
		b.Profiles.Switch(p, func(c *cli.GrammarProfileCases[C, string]) {
			c.Case("on", func(s *cli.CommandBuilder[C]) {
				d := s.Values.Domain(func(_ context.Context, _ *C, _ cli.Dependencies, d *cli.ValueDomainBuilder[string]) error {
					domains++
					d.Value("visible-domain", "visible-domain")
					d.Value("hidden-domain", "hidden-domain").Hidden()
					return nil
				})
				v := s.Values.Value(&s.Config.Choice, d)
				s.Flags.ValueFor(v).Long("choice")
			})
			c.Case("off", func(s *cli.CommandBuilder[C]) { s.Flags.String(&s.Config.Choice).Long("other") })
		})
		b.Arguments.Form(func(f *cli.ArgumentFormBuilder[C]) { f.String(&f.Config.Arg, "private-arg").Optional().Hidden() })
	}})
	for _, locale := range []cli.Locale{"fr", "C", "POSIX"} { //nolint:paralleltest // Serial subtests share mutable demand counters with the sequential tail.
		t.Run(string(locale), func(t *testing.T) {
			beforeP, beforeD := providers, domains
			request := cli.InspectionRequest{Args: []string{"--profile", "on", "--choice", "hidden-domain", "--hidden", "--public", "value"}, Locale: locale}
			in, err := app.Inspect(t.Context(), request)
			if err != nil {
				t.Fatal(err)
			}
			requireInspectionDeclarationClosure(t, in)
			inspectionDigest(t, in)
			// Explicit assertions for every Visible-bearing family, not only equality of snapshots.
			checks := map[string]bool{}
			for _, c := range in.Commands {
				if c.Name == "private-child" {
					checks["command"] = c.Available && !c.Visible
				}
				if c.Name == "remote" {
					if locale == "fr" && c.Description.Short != "remote cible" || locale != "fr" && c.Description.Short != "remote source" {
						t.Fatal(c)
					}
				}
			}
			for _, e := range in.CommandEntries {
				if e.Name == "private-child" {
					checks["entry"] = e.Available && !e.Visible
				}
			}
			for _, e := range in.ActionEntries {
				if e.Long == "--private-help" {
					checks["action"] = e.Available && !e.Visible
				}
			}
			for _, e := range in.FlagSpellings {
				if e.Spelling.Text == "--hidden" {
					checks["spelling"] = e.Available && !e.Visible
					f := in.Flags[e.Flag]
					checks["flag"] = f.Available && !f.Visible
				}
			}
			for _, e := range in.ArgumentTerms {
				if e.Name == "private-arg" {
					checks["term"] = e.Available && !e.Visible
					f := in.ArgumentForms[e.Form]
					checks["form"] = f.Available && f.Visible
				}
			}
			for _, e := range in.ValueDomainEntries {
				if e.Name == "hidden-domain" {
					checks["domain"] = e.Available && !e.Visible
				}
			}
			for _, name := range []string{"command", "entry", "action", "spelling", "flag", "term", "form", "domain"} {
				if !checks[name] {
					t.Errorf("missing or wrong %s: %+v", name, checks)
				}
			}
			if providers != beforeP+1 || domains != beforeD+1 || handlers != 0 || renderers != 0 {
				t.Fatalf("demand p=%d d=%d run=%d render=%d", providers-beforeP, domains-beforeD, handlers, renderers)
			}
		})
	}
	beforeP, beforeD := providers, domains
	in, err := app.Inspect(t.Context(), cli.InspectionRequest{Args: []string{"--profile", "off", "--other", "ok"}})
	if err != nil {
		t.Fatal(err)
	}
	requireInspectionDeclarationClosure(t, in)
	inspectionDigest(t, in)
	if providers != beforeP+1 || domains != beforeD || handlers != 0 || renderers != 0 {
		t.Fatalf("inactive demand p=%d d=%d run=%d render=%d", providers-beforeP, domains-beforeD, handlers, renderers)
	}
	requireNoInactiveDomainEntries(t, in)
}

func requireNoInactiveDomainEntries(t *testing.T, in cli.Inspection) {
	t.Helper()
	for _, e := range in.ValueDomainEntries {
		if e.Name == "hidden-domain" || e.Name == "visible-domain" {
			t.Fatal("inactive dynamic domain published")
		}
	}
}

func BenchmarkInspectionInactiveModel(b *testing.B) {
	for _, n := range []int{4, 32, 128} {
		b.Run(strconv.Itoa(n), func(b *testing.B) {
			type C struct{ Mode string }
			app := compileInspectionFixture(b, cli.Definition[C]{Name: "inactive", Help: cli.HelpConfig{Disabled: true}, Run: func(context.Context, *C) error { return nil }, Declare: func(r *cli.CommandBuilder[C]) {
				p := r.Values.Value(&r.Config.Mode, cli.Value.Domain(cli.Value.Assign[string](), func(d *cli.ValueDomainBuilder[string]) { d.Value("on", "on"); d.Value("off", "off") }))
				r.Values.Default(p, "on")
				r.Profiles.Switch(p, func(c *cli.GrammarProfileCases[C, string]) {
					c.Case("on", func(*cli.CommandBuilder[C]) {})
					c.Case("off", func(s *cli.CommandBuilder[C]) {
						for i := range n {
							s.Subcommands.Command(cli.Command[struct{ X string }]{Name: fmt.Sprintf("off%d", i), Declare: func(ch *cli.CommandBuilder[struct{ X string }]) { ch.Flags.String(&ch.Config.X).Long("x") }})
						}
					})
				})
			}})
			b.ReportAllocs()
			b.ResetTimer()
			for range b.N {
				in, err := app.Inspect(b.Context(), cli.InspectionRequest{})
				if err != nil {
					b.Fatal(err)
				}
				for _, c := range in.Commands {
					if len(c.Name) >= 3 && c.Name[:3] == "off" {
						b.Fatalf("inactive command %s", c.Name)
					}
				}
			}
		})
	}
}

func TestProfiledDomainPublicationSelectorContext(t *testing.T) {
	t.Parallel()
	for _, nested := range []bool{false, true} {
		for _, defaultCase := range []bool{false, true} {
			t.Run(fmt.Sprintf("nested=%t/default=%t", nested, defaultCase), func(t *testing.T) {
				t.Parallel()
				type C struct{ Mode, Other, A, B string }
				calls := [2]int{}
				runs := 0
				declareDomains := func(b *cli.CommandBuilder[C]) {
					for i := range 2 {
						domain := b.Values.Domain(func(_ context.Context, _ *C, _ cli.Dependencies, d *cli.ValueDomainBuilder[string]) error {
							calls[i]++
							canonical := d.Value("canonical", fmt.Sprintf("value%d", i)).Hidden()
							d.Alias("alias", canonical)
							return nil
						})
						target := &b.Config.A
						if i == 1 {
							target = &b.Config.B
						}
						v := b.Values.Value(target, domain)
						b.Flags.ValueFor(v).Long(fmt.Sprintf("d%d", i))
					}
				}
				handler := func(_ context.Context, c *C) error { //nolint:unparam // Required Run callback signature; this fixture intentionally succeeds.
					runs++
					if c.A != "value0" || c.B != "value1" {
						t.Fatalf("values %+v", c)
					}
					return nil
				}
				app := compileInspectionFixture(t, cli.Definition[C]{Name: "profiles", Help: cli.HelpConfig{Disabled: true}, Run: handler, Declare: func(b *cli.CommandBuilder[C]) {
					d := cli.Value.Domain(cli.Value.Assign[string](), func(d *cli.ValueDomainBuilder[string]) { d.Value("on", "on"); d.Value("off", "off") })
					p := b.Values.Value(&b.Config.Mode, d)
					b.Values.Default(p, "on")
					b.Flags.ValueFor(p).Occurrences(cli.Count.Optional()).Long("mode")
					// Same immutable selector domain also has an ordinary use.
					v := b.Values.Value(&b.Config.Other, d)
					b.Flags.ValueFor(v).Long("other")
					b.Profiles.Switch(p, func(c *cli.GrammarProfileCases[C, string]) {
						c.Case("on", func(s *cli.CommandBuilder[C]) {
							if nested {
								s.Subcommands.Command(cli.Command[C]{Name: "child", Declare: declareDomains, Run: handler})
							} else {
								declareDomains(s)
							}
						})
						off := func(*cli.CommandBuilder[C]) {}
						if defaultCase {
							c.Default(off)
						} else {
							c.Case("off", off)
						}
					})
				}})
				args := []string{"--mode", "on"}
				if nested {
					args = append(args, "child")
				}
				args = append(args, "--d0", "alias", "--d1", "alias")
				in, err := app.Inspect(t.Context(), cli.InspectionRequest{Args: args})
				if err != nil {
					t.Fatal(err)
				}
				requireInspectionDeclarationClosure(t, in)
				inspectionDigest(t, in)
				if calls != [2]int{1, 1} || runs != 0 {
					t.Fatalf("calls=%v runs=%d", calls, runs)
				}
				ready := 0
				for _, d := range in.ValueDomains {
					if d.InvocationScoped {
						if d.Outcome != cli.ValueDomainOutcomeReady || len(d.Entries) != 2 {
							t.Fatal(d)
						}
						ready++
					}
				}
				if ready != 2 {
					t.Fatal("ready", ready)
				}
				if err := app.Run(t.Context(), cli.RunRequest{Args: args}); err != nil {
					t.Fatal(err)
				}
				if calls != [2]int{2, 2} || runs != 1 {
					t.Fatalf("calls=%v runs=%d", calls, runs)
				}
			})
		}
	}
}

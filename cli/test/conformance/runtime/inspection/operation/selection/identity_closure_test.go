package conformance

import (
	"context"
	"fmt"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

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
	app := clitest.Compile(t, definition)
	for _, args := range [][]string{nil, {"--help"}, {"--unknown"}, {"--label", "x"}, {"child", "--help"}} {
		t.Run(fmt.Sprint(args), func(t *testing.T) {
			t.Parallel()
			request := cli.InspectionRequest{Args: args}
			in, err := app.Inspect(t.Context(), request)
			if len(in.Commands) == 0 {
				t.Fatalf("missing catalog: %v", err)
			}
			requireInspectionDeclarationClosure(t, in)
		})
	}
}

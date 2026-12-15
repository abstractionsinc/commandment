package conformance

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestFixedShortcutProviderDemand(t *testing.T) {
	t.Parallel()
	calls := 0
	testDefinition := cli.Definition[struct{}]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			root.Subcommands.Command(cli.Command[struct{}]{
				Name: "serve",
				Declare: func(child *cli.CommandBuilder[struct{}]) {
					child.Shortcut(cli.CommandShortcut{Name: "quick", Args: []string{"dyn"}})
					child.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[struct{}]) error {
						calls++
						batch.Command(cli.Command[struct{}]{Name: "dyn"})
						return nil
					})
				},
			})
		},
	}
	app := clitest.Compile(t, testDefinition)
	_, err := app.Inspect(t.Context(), cli.InspectionRequest{Args: []string{"quick"}})
	if err == nil || calls != 0 {
		t.Fatalf("fixed shortcut demanded or selected unsettled provider output: calls=%d err=%v", calls, err)
	}
	in, err := app.Inspect(t.Context(), cli.InspectionRequest{Args: []string{"serve", "dyn"}})
	if err != nil || calls != 1 || in.Commands[in.Selection.Command.Selected].Name != "dyn" {
		t.Fatalf("residual user selection: calls=%d err=%v selection=%+v", calls, err, in.Selection.Command)
	}
}

func TestFixedShortcutAvailability(t *testing.T) {
	t.Parallel()
	type config struct{ Gate string }
	ran := false
	testDefinition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{Disabled: true},
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Subcommands.Command(cli.Command[config]{
				Name: "serve",
				Declare: func(child *cli.CommandBuilder[config]) {
					gate := child.Values.String(&child.Config.Gate)
					child.Flags.ValueFor(gate).Long("gate")
					child.Shortcut(cli.CommandShortcut{Name: "quick-off", Args: []string{"--gate", "off", "fast"}})
					child.Shortcut(cli.CommandShortcut{Name: "quick-on", Args: []string{"--gate", "on", "fast"}})
					child.Subcommands.Command(cli.Command[config]{
						Name: "fast",
						Declare: func(leaf *cli.CommandBuilder[config]) {
							leaf.AvailableWhen(leaf.When.Equal(gate, "on"))
						},
						Run: func(context.Context, *config) error {
							ran = true
							return nil
						},
					})
				},
			})
		},
	}
	app := clitest.Compile(t, testDefinition)
	proof := clitest.Inspect(t.Context(), app, cli.InspectionRequest{Args: []string{"quick-off"}})
	proof.Require(t, clitest.InspectionRejected(), clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticUnavailableCommand).Present()))
	err := app.Run(t.Context(), cli.RunRequest{Args: []string{"quick-off"}})
	if err == nil || ran {
		t.Fatal("unavailable fixed descendant admitted")
	}
	err = app.Run(t.Context(), cli.RunRequest{Args: []string{"quick-on"}})
	if err != nil || !ran {
		t.Fatalf("available fixed descendant: ran=%v err=%v", ran, err)
	}
}

func TestDynamicKeyDefaultAcceptance(t *testing.T) {
	t.Parallel()
	type config struct{ Labels map[string]string }
	for _, test := range []struct {
		name  string
		key   string
		valid bool
	}{
		{name: "accepted member", key: "1", valid: true},
		{name: "outside domain", key: "2"},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			calls := 0
			ran := false
			testDefinition := cli.Definition[config]{
				Name: "tool",
				Declare: func(root *cli.CommandBuilder[config]) {
					domain := root.Values.Domain(func(_ context.Context, _ *config, _ cli.Dependencies, b *cli.ValueDomainBuilder[string]) error {
						calls++
						b.Value("one", "1")
						return nil
					})
					labels := root.Values.Keyed(&root.Config.Labels, cli.Value.Keyed(domain, cli.Value.String()))
					root.Values.Default(labels, map[string]string{test.key: "value"})
					root.Flags.ValueFor(labels).Long("labels")
				},
				Run: func(_ context.Context, c *config) error {
					ran = len(c.Labels) == 1 && c.Labels["1"] == "value"
					return nil
				},
			}
			app := clitest.Compile(t, testDefinition)
			schema := app.Schema()
			id := schema.Commands[schema.Root].Values[0]
			value := schema.Values[id]
			if !value.HasStaticDefault || value.StaticDefault.HasRepresentation {
				t.Fatalf("static default presence/representation=%+v", value)
			}
			reference, err := app.Reference(cli.ReferenceOptions{})
			if err != nil || !reference.Values[id].HasStaticDefault || reference.Values[id].StaticDefault.HasRepresentation || calls != 0 {
				t.Fatalf("static Reference demanded or rendered unavailable domain: calls=%d err=%v", calls, err)
			}
			proof := clitest.Inspect(t.Context(), app, cli.InspectionRequest{})
			if !test.valid {
				proof.Require(t, clitest.InspectionRejected(), clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticInvalidValue).Present()))
				err := app.Run(t.Context(), cli.RunRequest{})
				if err == nil || ran || calls != 2 {
					t.Fatalf("outside domain: calls=%d ran=%v err=%v", calls, ran, err)
				}
				return
			}
			proof.Require(t, clitest.InspectionReady())
			in, err := proof.Inspection()
			if err != nil || calls != 1 || in.Values[id].State != cli.ResolutionStateResolved || len(in.Values[id].Entries) != 1 {
				t.Fatalf("Inspect: calls=%d value=%+v err=%v", calls, in.Values[id], err)
			}
			entry := in.Values[id].Entries[0]
			component := in.ValueCandidates[entry.Candidate].Entries[entry.Index]
			if component.Key.Representation == nil || component.Key.Representation.Text != "one" || component.Value.Representation == nil || component.Value.Representation.Text != "value" {
				t.Fatalf("effective keyed representation=%+v", component)
			}
			err = app.Run(t.Context(), cli.RunRequest{})
			if err != nil || !ran || calls != 2 {
				t.Fatalf("Run failed: %v, ran=%v, calls=%d", err, ran, calls)
			}
		})
	}
}

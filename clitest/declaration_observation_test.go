package clitest_test

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestDeclarationMetadataAndAuthority(t *testing.T) {
	t.Parallel()

	type config struct{ Secret, Public, Arg, Mode string }
	domain := cli.Value.Domain(cli.Value.Assign[string](), func(b *cli.ValueDomainBuilder[string]) {
		b.Value("one", "one")
		b.Value("two", "two")
	})
	run := func(context.Context, *config) error { return nil }
	definition := cli.Definition[config]{
		Name:    "tool",
		Release: cli.Release.Ordered("2", "1", "2", "3"),
		Help: cli.HelpConfig{
			Disabled: true,
		},
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Run: run,
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Flags.ValueFor(root.Values.String(&root.Config.Secret).Sensitive()).Long("secret")
			root.Flags.String(&root.Config.Public).Long("public")
			mode := root.Values.Value(&root.Config.Mode, domain)
			root.Flags.ValueFor(mode).Long("mode")
			root.Values.Default(mode, "one")
			root.Advisory.Always(cli.Advisory{
				Code:     "advice",
				Severity: cli.NoticeSeverityWarning,
				Message:  "advice",
			})
			root.Notice.SuppressWhen(root.When.Resolved(mode), cli.NoticeMatch{
				AdvisoryCode: "advice",
			})
			run := func(context.Context, *config) error { return nil }
			command := cli.Command[config]{
				Name:   "hidden",
				Hidden: true,
				Run:    run,
			}
			root.Subcommands.Command(command)
			oldRun := func(context.Context, *config) error { return nil }
			oldCommand := cli.Command[config]{
				Name: "old",
				Release: cli.ReleaseLifecycle{
					DeprecatedIn: "2",
				},
				Run: oldRun,
			}
			root.Subcommands.Command(oldCommand)
			serveRun := func(context.Context, *config) error { return nil }
			serveCommand := cli.Command[config]{
				Name: "serve",
				Run:  serveRun,
				Declare: func(child *cli.CommandBuilder[config]) {
					arg := child.Values.String(&child.Config.Arg).Sensitive()
					child.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) { form.ValueFor(arg, "arg") })
				},
			}
			root.Subcommands.Command(serveCommand)
		},
	}
	app := clitest.Compile(t, definition)
	schema := clitest.Schema(app)
	options := cli.ReferenceOptions{
		Visibility: cli.ReferenceVisibilityAll,
	}
	reference := clitest.Reference(app, options)
	ctx := t.Context()
	inspection := clitest.Inspect(ctx, app, cli.InspectionRequest{})
	rawSchema := schema.Schema()
	rawReference, referenceErr := reference.Reference()
	rawInspection, inspectionErr := inspection.Inspection()
	root := clitest.RootCommand()
	hidden, old, serve := root.Command("hidden"), root.Command("old"), root.Command("serve")
	rootSchema := rawSchema.Commands[rawSchema.Root]
	if referenceErr != nil {
		t.Fatal("artifact premise (check 1): referenceErr is non-nil, want nil")
	}
	if inspectionErr != nil {
		t.Fatal("artifact premise (check 2): inspectionErr is non-nil, want nil")
	}
	if rawInspection.Truncated {
		t.Fatal("artifact premise (check 3): rawInspection.Truncated = true, want false")
	}
	if len(rootSchema.Children) != 3 {
		t.Fatalf("artifact premise (check 4): len(rootSchema.Children) = %d, want %d", len(rootSchema.Children), 3)
	}

	hiddenID, oldID, serveID := rootSchema.Children[0], rootSchema.Children[1], rootSchema.Children[2]
	if rawSchema.Commands[hiddenID].Name != "hidden" {
		t.Fatal("command projection (check 1): rawSchema.Commands[hiddenID].Name != \"hidden\" = true, want false")
	}
	if rawSchema.Commands[oldID].Name != "old" {
		t.Fatal("command projection (check 2): rawSchema.Commands[oldID].Name != \"old\" = true, want false")
	}
	if rawSchema.Commands[serveID].Name != "serve" {
		t.Fatal("command projection (check 3): rawSchema.Commands[serveID].Name != \"serve\" = true, want false")
	}
	if !rawReference.Commands[hiddenID].Hidden {
		t.Fatal("command projection (check 4): rawReference.Commands[hiddenID].Hidden = false, want true")
	}
	if !rawInspection.Commands[hiddenID].Hidden {
		t.Fatal("command projection (check 5): rawInspection.Commands[hiddenID].Hidden = false, want true")
	}
	if !rawReference.Commands[oldID].Runnable {
		t.Fatal("command projection (check 6): rawReference.Commands[oldID].Runnable = false, want true")
	}
	if !rawInspection.Commands[oldID].Runnable {
		t.Fatal("command projection (check 7): rawInspection.Commands[oldID].Runnable = false, want true")
	}
	if rawReference.Commands[oldID].LifecycleState != cli.LifecycleStateDeprecated {
		t.Fatal("command projection (check 8): rawReference.Commands[oldID].LifecycleState != cli.LifecycleStateDeprecated = true, want false")
	}
	if rawInspection.Commands[oldID].LifecycleState != cli.LifecycleStateDeprecated {
		t.Fatal("command projection (check 9): rawInspection.Commands[oldID].LifecycleState != cli.LifecycleStateDeprecated = true, want false")
	}

	secret := root.Flag("--secret")
	term := serve.ArgumentFormAt(0).TermAt(0)
	// Direct raw data establishes the expected semantic fact; a second clitest
	// invocation is not used as an oracle.
	if len(rootSchema.Flags) < 3 {
		t.Fatal("sensitive flag projection (check 1): len(rootSchema.Flags) < 3 = true, want false")
	}
	if !rawSchema.Flags[rootSchema.Flags[0]].Sensitive {
		t.Fatal("sensitive flag projection (check 2): rawSchema.Flags[rootSchema.Flags[0]].Sensitive = false, want true")
	}
	if !rawReference.Flags[rootSchema.Flags[0]].Sensitive {
		t.Fatal("sensitive flag projection (check 3): rawReference.Flags[rootSchema.Flags[0]].Sensitive = false, want true")
	}
	if !rawInspection.Flags[rootSchema.Flags[0]].Sensitive {
		t.Fatal("sensitive flag projection (check 4): rawInspection.Flags[rootSchema.Flags[0]].Sensitive = false, want true")
	}
	if rawSchema.Flags[rootSchema.Flags[1]].Sensitive {
		t.Fatal("sensitive flag projection (check 5): rawSchema.Flags[rootSchema.Flags[1]].Sensitive = true, want false")
	}

	t.Run("reference-order", func(t *testing.T) {
		t.Parallel()
		reference.Require(t, clitest.CommandsExactly(root, hidden, old, serve))
	})
	t.Run("reference-hidden", func(t *testing.T) {
		t.Parallel()
		reference.Require(t, hidden.Hidden())
	})
	t.Run("inspection-hidden", func(t *testing.T) {
		t.Parallel()
		inspection.Require(t, hidden.Hidden())
	})
	t.Run("reference-runnable", func(t *testing.T) {
		t.Parallel()
		reference.Require(t, old.Runnable())
	})
	t.Run("inspection-runnable", func(t *testing.T) {
		t.Parallel()
		inspection.Require(t, old.Runnable())
	})
	t.Run("reference-lifecycle", func(t *testing.T) {
		t.Parallel()
		reference.Require(t, old.Lifecycle(cli.LifecycleStateDeprecated))
	})
	t.Run("inspection-lifecycle", func(t *testing.T) {
		t.Parallel()
		inspection.Require(t, old.Lifecycle(cli.LifecycleStateDeprecated))
	})
	t.Run("reference-sensitive-flag", func(t *testing.T) {
		t.Parallel()
		reference.Require(t, secret.Sensitive())
	})
	t.Run("inspection-sensitive-flag", func(t *testing.T) {
		t.Parallel()
		inspection.Require(t, secret.Sensitive())
	})
	t.Run("schema-sensitive-term", func(t *testing.T) {
		t.Parallel()
		schema.Require(t, term.Sensitive())
	})
}

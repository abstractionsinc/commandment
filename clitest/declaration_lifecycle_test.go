package clitest_test

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestDeclarationLifecycleAcrossOperations(t *testing.T) {
	t.Parallel()
	old := cli.ReleaseLifecycle{
		DeprecatedIn: "2",
	}
	replacement := cli.ReleaseLifecycle{
		IntroducedIn: "1",
		DeprecatedIn: "2",
	}
	type config struct{ OldFlag, NewFlag, OldEnv, NewEnv, Mode string }
	domain := cli.Value.Domain(cli.Value.Assign[string](), func(b *cli.ValueDomainBuilder[string]) {
		next := b.Value("new-mode", "new-mode").Release(replacement)
		b.Value("old-mode", "old-mode").Release(old).ReplacedBy(next)
	})
	definition := cli.Definition[config]{
		Name:    "tool",
		Release: cli.Release.Ordered("2", "1", "2", "3"),
		Help: cli.HelpConfig{
			ReplaceEntries: func(entries *cli.HelpActionEntries) {
				next := entries.Long("new-help").Release(replacement)
				entries.Long("old-help").Release(old).ReplacedBy(next)
			},
		},
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			oldFlag := root.Flags.String(&root.Config.OldFlag).Release(old)
			oldSpelling := oldFlag.Long("old-flag").Release(old)
			newSpelling := oldFlag.Long("old-alias").Release(replacement)
			oldSpelling.ReplacedBy(newSpelling)
			newFlag := root.Flags.String(&root.Config.NewFlag).Release(replacement)
			newFlag.Long("new-flag")
			oldFlag.ReplacedBy(newFlag)
			oldEnv := root.Values.Environment(root.Values.String(&root.Config.OldEnv), "OLD_ENV").Release(old)
			newEnv := root.Values.Environment(root.Values.String(&root.Config.NewEnv), "NEW_ENV").Release(replacement)
			oldEnv.ReplacedBy(newEnv)
			root.Flags.Value(&root.Config.Mode, domain).Long("mode")
			command := cli.Command[struct{}]{
				Name:    "old-command",
				Release: old,
			}
			oldCommand := root.Subcommands.Command(command)
			run := func(context.Context, *struct{}) error { return nil }
			newCommandCommand := cli.Command[struct{}]{
				Name:    "new-command",
				Release: replacement,
				Run:     run,
			}
			newCommand := root.Subcommands.Command(newCommandCommand)
			oldCommand.ReplacedBy(newCommand)
			oldForm := root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
				a := form.Literal("old-term").Release(old)
				b := form.Literal("new-term").Release(replacement)
				a.ReplacedBy(b)
			}).Release(old)
			newForm := root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) { form.Literal("new-form") }).Release(replacement)
			oldForm.ReplacedBy(newForm)
		},
	}
	app := clitest.Compile(t, definition)
	root := clitest.RootCommand()
	oldCommand := root.Command("old-command").CanonicalEntry()
	newCommand := root.Command("new-command").CanonicalEntry()
	oldAction := root.ActionEntries(cli.InvocationActionHelp).Long("--old-help")
	newAction := root.ActionEntries(cli.InvocationActionHelp).Long("--new-help")
	oldFlag := root.Flag("--old-flag")
	newFlag := root.Flag("--new-flag")
	oldSpelling := oldFlag.Spelling("--old-flag")
	newSpelling := oldFlag.Spelling("--old-alias")
	oldForm, newForm := root.ArgumentFormAt(0), root.ArgumentFormAt(1)
	oldTerm, newTerm := oldForm.Literal("old-term"), oldForm.Literal("new-term")
	oldEnv, newEnv := root.Environment("OLD_ENV"), root.Environment("NEW_ENV")
	mode := root.Flag("--mode").Value().Domain(cli.ValueDomainUseDestination)
	oldMode, newMode := mode.Entry("old-mode"), mode.Entry("new-mode")
	// These expectations are independently derived from the authored declarations,
	// not from the observed replacement records or their locator IDs.
	subjects := []struct {
		name    string
		correct []clitest.DeclarationExpectation
	}{
		{
			name: "command",
			correct: []clitest.DeclarationExpectation{
				oldCommand.ReplacedBy(newCommand),
				oldCommand.Origin(cli.DeclarationOriginApplication),
				oldCommand.ReleaseLifecycle(old),
				oldCommand.Lifecycle(cli.LifecycleStateDeprecated),
				oldCommand.ReplacementPresentation("new-command"),
				oldCommand.ReplacementTargetDeprecatedDuringMigration(true),
				newCommand.NotReplaced(),
			},
		},
		{
			name: "action",
			correct: []clitest.DeclarationExpectation{
				oldAction.ReplacedBy(newAction),
				oldAction.Origin(cli.DeclarationOriginApplication),
				oldAction.ReleaseLifecycle(old),
				oldAction.Lifecycle(cli.LifecycleStateDeprecated),
				oldAction.ReplacementPresentation("--new-help"),
				oldAction.ReplacementTargetDeprecatedDuringMigration(true),
				newAction.NotReplaced(),
			},
		},
		{
			name: "flag",
			correct: []clitest.DeclarationExpectation{
				oldFlag.ReplacedBy(newFlag),
				oldFlag.Origin(cli.DeclarationOriginApplication),
				oldFlag.ReleaseLifecycle(old),
				oldFlag.Lifecycle(cli.LifecycleStateDeprecated),
				oldFlag.ReplacementPresentation("--new-flag"),
				oldFlag.ReplacementTargetDeprecatedDuringMigration(true),
				newFlag.NotReplaced(),
			},
		},
		{
			name: "spelling",
			correct: []clitest.DeclarationExpectation{
				oldSpelling.ReplacedBy(newSpelling),
				oldSpelling.Origin(cli.DeclarationOriginApplication),
				oldSpelling.ReleaseLifecycle(old),
				oldSpelling.Lifecycle(cli.LifecycleStateDeprecated),
				oldSpelling.ReplacementPresentation("--old-alias"),
				oldSpelling.ReplacementTargetDeprecatedDuringMigration(true),
				newSpelling.NotReplaced(),
			},
		},
		{
			name: "form",
			correct: []clitest.DeclarationExpectation{
				oldForm.ReplacedBy(newForm),
				oldForm.Origin(cli.DeclarationOriginApplication),
				oldForm.ReleaseLifecycle(old),
				oldForm.Lifecycle(cli.LifecycleStateDeprecated),
				oldForm.ReplacementPresentation("(new-form)"),
				oldForm.ReplacementTargetDeprecatedDuringMigration(true),
				newForm.NotReplaced(),
			},
		},
		{
			name: "term",
			correct: []clitest.DeclarationExpectation{
				oldTerm.ReplacedBy(newTerm),
				oldTerm.Origin(cli.DeclarationOriginApplication),
				oldTerm.ReleaseLifecycle(old),
				oldTerm.Lifecycle(cli.LifecycleStateDeprecated),
				oldTerm.ReplacementPresentation("new-term"),
				oldTerm.ReplacementTargetDeprecatedDuringMigration(true),
				newTerm.NotReplaced(),
			},
		},
		{
			name: "environment",
			correct: []clitest.DeclarationExpectation{
				oldEnv.ReplacedBy(newEnv),
				oldEnv.Origin(cli.DeclarationOriginApplication),
				oldEnv.ReleaseLifecycle(old),
				oldEnv.Lifecycle(cli.LifecycleStateDeprecated),
				oldEnv.ReplacementPresentation("NEW_ENV"),
				oldEnv.ReplacementTargetDeprecatedDuringMigration(true),
				newEnv.NotReplaced(),
			},
		},
		{
			name: "domain",
			correct: []clitest.DeclarationExpectation{
				oldMode.ReplacedBy(newMode),
				oldMode.Origin(cli.DeclarationOriginApplication),
				oldMode.ReleaseLifecycle(old),
				oldMode.Lifecycle(cli.LifecycleStateDeprecated),
				oldMode.ReplacementPresentation("new-mode"),
				oldMode.ReplacementTargetDeprecatedDuringMigration(true),
				newMode.NotReplaced(),
			},
		},
	}
	schema := clitest.Schema(app)
	options := cli.ReferenceOptions{
		Visibility: cli.ReferenceVisibilityAll,
	}
	reference := clitest.Reference(app, options)
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"new-command"},
	}
	inspection := clitest.Inspect(ctx, app, request)
	for _, s := range subjects {
		t.Run(s.name, func(t *testing.T) {
			t.Parallel()
			for _, e := range s.correct {
				schema.Require(t, e)
				reference.Require(t, e)
				inspection.Require(t, e)
			}
		})
	}
}

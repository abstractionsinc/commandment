package clitest_test

import (
	"context"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

// A Diagnostic limit does not open a closed declaration catalog. Failed
// materialization does, independently of the retained Diagnostic count.
func TestCatalogAbsenceAuthority(t *testing.T) {
	t.Parallel()
	const missing = 987654321
	cases := []struct {
		name   string
		absent clitest.InspectionExpectation
	}{
		{
			name:   "action entry",
			absent: clitest.ActionEntryByID(missing).DoesNotExist(),
		},
		{
			name:   "flag",
			absent: clitest.FlagByID(missing).DoesNotExist(),
		},
		{
			name:   "command entry",
			absent: clitest.CommandEntryByID(missing).DoesNotExist(),
		},
		{
			name:   "argument form",
			absent: clitest.ArgumentFormByID(missing).DoesNotExist(),
		},
		{
			name:   "environment input",
			absent: clitest.EnvironmentInputByID(missing).DoesNotExist(),
		},
	}
	for _, mode := range []string{"closed", "limited"} {
		t.Run(mode, func(t *testing.T) {
			t.Parallel()
			result := catalogInspection(t, mode)
			var checks []clitest.InspectionExpectation
			if mode == "limited" {
				checks = append(checks, clitest.FailsWith(clitest.DiagnosticAt(0).Present()))
			}
			for _, c := range cases {
				checks = append(checks, c.absent)
			}
			result.Require(t, checks...)
		})
	}
	t.Run("open", func(t *testing.T) {
		t.Parallel()
		result := catalogInspection(t, "open")
		result.Require(t, clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticCommandProviderFailure).Present()))
	})
}

func catalogInspection(t *testing.T, mode string) clitest.InspectionResult {
	t.Helper()
	type config struct{ A, B bool }
	cause := errors.New("command provider failed")
	var calls int
	run := func(context.Context, *config) error { return nil }
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Run: run,
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Flags.Bool(&root.Config.A).Occurrences(cli.Count.OneOrMore()).Long("a")
			root.Flags.Bool(&root.Config.B).Occurrences(cli.Count.OneOrMore()).Long("b")
			if mode == "open" {
				provideCommands := func(context.Context, *cli.CommandBatch[config]) error { calls++; return cause }
				root.Subcommands.CommandsFrom(provideCommands)
			}
		},
	}
	app := clitest.Compile(t, definition)
	request := cli.InspectionRequest{
		Args: []string{"--a", "--b"},
	}
	if mode == "limited" {
		request = cli.InspectionRequest{
			Limits: cli.AnalysisLimits{
				Diagnostics: 1,
			},
		}
	}
	if mode == "open" {
		request.Args = append(request.Args, "child")
	}
	ctx := t.Context()
	result := clitest.Inspect(ctx, app, request)
	i, err := result.Inspection()
	root, ok := i.Commands[i.Selection.Command.Root]
	if !ok {
		t.Fatal("missing root premise")
	}
	switch mode {
	case "closed":
		if err != nil {
			t.Fatal("invalid closed catalog (check 1): err is non-nil, want nil")
		}
		if i.Truncated {
			t.Fatal("invalid closed catalog (check 2): i.Truncated = true, want false")
		}
		if root.NamespaceCompleteness != cli.CommandNamespaceComplete {
			t.Fatal("invalid closed catalog (check 3): root.NamespaceCompleteness != cli.CommandNamespaceComplete = true, want false")
		}
		if calls != 0 {
			t.Fatalf("invalid closed catalog (check 4): calls = %v, want %v", calls, 0)
		}

	case "limited":
		if err == nil {
			t.Fatal("invalid limited catalog (check 1): err is nil, want non-nil")
		}
		if !i.Truncated {
			t.Fatal("invalid limited catalog (check 2): i.Truncated = false, want true")
		}
		if len(i.Diagnostics) != 1 {
			t.Fatalf("invalid limited catalog (check 3): len(i.Diagnostics) = %d, want %d", len(i.Diagnostics), 1)
		}
		if root.NamespaceCompleteness != cli.CommandNamespaceComplete {
			t.Fatal("invalid limited catalog (check 4): root.NamespaceCompleteness != cli.CommandNamespaceComplete = true, want false")
		}
		if calls != 0 {
			t.Fatalf("invalid limited catalog (check 5): calls = %v, want %v", calls, 0)
		}

	case "open":
		if !errors.Is(err, cause) {
			t.Fatal("invalid open catalog (check 1): !errors.Is(err, cause) = true, want false")
		}
		if i.Truncated {
			t.Fatal("invalid open catalog (check 2): i.Truncated = true, want false")
		}
		if root.NamespaceCompleteness == cli.CommandNamespaceComplete {
			t.Fatal("invalid open catalog (check 3): root.NamespaceCompleteness == cli.CommandNamespaceComplete = true, want false")
		}
		if calls != 1 {
			t.Fatalf("invalid open catalog (check 4): calls = %v, want %v", calls, 1)
		}

	default:
		t.Fatal("unknown catalog state")
	}
	const missing = 987654321
	if _, ok := i.ActionEntries[missing]; ok {
		t.Fatal("unexpected action entry")
	}
	if _, ok := i.Flags[missing]; ok {
		t.Fatal("unexpected flag")
	}
	if _, ok := i.CommandEntries[missing]; ok {
		t.Fatal("unexpected command entry")
	}
	if _, ok := i.ArgumentForms[missing]; ok {
		t.Fatal("unexpected argument form")
	}
	if _, ok := i.EnvironmentInputs[missing]; ok {
		t.Fatal("unexpected environment input")
	}
	return result
}

type declarationConfig struct {
	Profile string
	Mode    string
	Token   string
	Old     string
	New     string
	Target  string
	Secret  string
	Code    string
	Tags    []string
}

// declarationApplication compiles one application whose static
// declarations exercise command, entry, flag, action-entry, argument and
// domain locators against real Schema, Reference and Inspection artifacts.
func declarationApplication(t *testing.T) cli.Application {
	t.Helper()
	parse := func(_ context.Context, tokens []string) (string, error) {
		text := strings.Join(tokens, "/")
		return text, nil
	}
	format := func(value string) []string {
		return strings.Split(value, "/")
	}
	tokenLanguage := cli.TokenLanguage[string]{
		Name:   "repository",
		Count:  cli.Count.Exactly(2),
		Syntax: []string{"<owner>", "<repo>"},
		Parse:  parse,
		Format: format,
	}
	targetDomain := cli.Value.Domain(cli.Value.Assign[string](), func(builder *cli.ValueDomainBuilder[string]) {
		builder.Value("api", "api")
		builder.Value("web", "web")
	})
	modeDomain := cli.Value.Domain(cli.Value.Assign[string](), func(builder *cli.ValueDomainBuilder[string]) {
		builder.Value("safe", "safe")
		builder.Value("fast", "fast")
	})
	definition := cli.Definition[declarationConfig]{
		Name: "fleetctl",
		Description: cli.Description{
			Short: "fleet root",
			Long:  "fleet root long",
		},
		Examples: []cli.Example{{
			Description: "root example",
			CommandLine: "fleetctl deploy",
		}},
		Release: cli.Release.SemVer("2.0.0"),
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Help: cli.HelpConfig{
			ReplaceEntries: func(entries *cli.HelpActionEntries) {
				entries.Command("help").Description(cli.Description{
					Short: "show help",
				})
				helpFlag := entries.Long("help").Description(cli.Description{
					Short: "show help",
				}).Placement(cli.FlagPlacementSubtree)
				legacyHelp := entries.Long("legacy-help").Hidden().Description(cli.Description{
					Short: "legacy help",
				}).Placement(cli.FlagPlacementCommand)
				legacyHelp.ReplacedBy(helpFlag)
			},
		},
		Version: cli.VersionConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[declarationConfig]) {
			profile := root.Values.String(&root.Config.Profile)
			profileFlag := root.Flags.ValueFor(profile)
			profileFlag.Long("profile")
			profileFlag.Short('p')
			profileFlag.Description("profile selector")
			profileFlag.ValueName("profile")
			profileFlag.Placement(cli.FlagPlacementSubtree)
			profileFlag.Required()
			profileFlag.Occurrences(cli.Count.Exactly(1))

			mode := root.Values.Value(&root.Config.Mode, modeDomain)
			modeFlag := root.Flags.ValueFor(mode)
			modeFlag.Long("mode")
			modeFlag.Description("mode selector")

			tokenFlag := root.Flags.String(&root.Config.Token)
			tokenFlag.Hidden()
			tokenFlag.Long("token").Sensitive()

			oldFlag := root.Flags.String(&root.Config.Old)
			oldFlag.Long("old").Release(cli.ReleaseLifecycle{
				DeprecatedIn: "1.5.0",
			})
			oldFlag.Description("old selector")
			oldFlag.Release(cli.ReleaseLifecycle{
				DeprecatedIn: "1.5.0",
			})
			newFlag := root.Flags.String(&root.Config.New)
			newFlag.Long("new").Release(cli.ReleaseLifecycle{
				IntroducedIn: "1.5.0",
			})
			newFlag.Description("new selector")
			newFlag.Release(cli.ReleaseLifecycle{
				IntroducedIn: "1.5.0",
			})
			oldFlag.ReplacedBy(newFlag)

			run := func(context.Context, *declarationConfig) error { return nil }
			svc := cli.Command[declarationConfig]{
				Name: "svc",
				Aliases: cli.CommandAliases{{
					Name: "service",
					Description: cli.Description{
						Short: "service alias",
					},
				}, {
					Name:   "legacy-svc",
					Hidden: true,
				}},
				Description: cli.Description{
					Short: "service command",
				},
				Examples: []cli.Example{{
					Description: "service example",
					CommandLine: "fleetctl svc status",
				}},
				Declare: func(child *cli.CommandBuilder[declarationConfig]) {
					run := func(context.Context, *declarationConfig) error { return nil }
					statusCommand := cli.Command[declarationConfig]{
						Name: "status",
						Run:  run,
					}
					child.Subcommands.Command(statusCommand)
				},
				Run: run,
			}
			root.Subcommands.Command(svc)

			internalCommand := cli.Command[declarationConfig]{
				Name:   "internal",
				Hidden: true,
			}
			root.Subcommands.Command(internalCommand)
			legacyCommand := cli.Command[declarationConfig]{
				Name: "legacy",
				Release: cli.ReleaseLifecycle{
					DeprecatedIn: "1.5.0",
				},
			}
			root.Subcommands.Command(legacyCommand)
			retiredCommand := cli.Command[declarationConfig]{
				Name: "retired",
				Release: cli.ReleaseLifecycle{
					RemovedIn: "1.5.0",
				},
			}
			root.Subcommands.Command(retiredCommand)
			deployRun := func(context.Context, *declarationConfig) error { return nil }
			deployCommand := cli.Command[declarationConfig]{
				Name: "deploy",
				Declare: func(command *cli.CommandBuilder[declarationConfig]) {
					code := command.Values.String(&command.Config.Code)
					form := command.Arguments.Form(func(form *cli.ArgumentFormBuilder[declarationConfig]) {
						form.Literal("to")
						form.Value(&form.Config.Target, "target", targetDomain).Description("target service")
						form.String(&form.Config.Secret, "secret").Sensitive()
						form.Tokens(code, "code", tokenLanguage).Description("release code")
						form.Strings(&form.Config.Tags, "tags", cli.Count.OneOrMore()).Minimal()
					})
					form.Release(cli.ReleaseLifecycle{
						DeprecatedIn: "1.5.0",
					})
					quick := command.Shortcut(cli.CommandShortcut{
						Name: "quick",
						Args: []string{"--profile", "prod"},
						Release: cli.ReleaseLifecycle{
							DeprecatedIn: "1.5.0",
						},
					})
					faster := command.Shortcut(cli.CommandShortcut{
						Name: "faster",
						Args: []string{"--profile", "prod"},
						Release: cli.ReleaseLifecycle{
							IntroducedIn: "1.5.0",
						},
					})
					quick.ReplacedBy(faster)
				},
				Run: deployRun,
			}
			root.Subcommands.Command(deployCommand)
		},
	}
	return clitest.Compile(t, definition)
}

func TestDeclarationIdentityResolution(t *testing.T) {
	t.Parallel()
	app := declarationApplication(t)
	schemaResult := clitest.Schema(app)
	schema := schemaResult.Schema()
	rootID := schema.Root
	serviceID := declarationCommandEntryID(t, schema, rootID, "service")
	formID := schema.Commands[declarationCommandID(t, schema, "deploy")].ArgumentForms[0]
	targetID := declarationArgumentTermID(t, schema, formID, "target")
	if schema.CommandEntries[serviceID].Kind != cli.CommandEntryAlias {
		t.Fatalf("compiled declaration identity oracle (check 1): schema.CommandEntries[serviceID].Kind = %v, want %v", schema.CommandEntries[serviceID].Kind, cli.CommandEntryAlias)
	}
	if schema.ArgumentTerms[targetID].Name != "target" {
		t.Fatal("compiled declaration identity oracle (check 2): schema.ArgumentTerms[targetID].Name != \"target\" = true, want false")
	}

	service := clitest.ResolveDeclaration(t, schemaResult, clitest.RootCommand().Alias("service"))
	target := clitest.ResolveDeclaration(t, schemaResult, clitest.Command("deploy").Argument("target"))
	domainEntry := clitest.ResolveDeclaration(t, schemaResult, clitest.Command("deploy").Argument("target").Value().Domain(cli.ValueDomainUseDestination).Entry("api"))
	schemaExpectations := []clitest.SchemaExpectation{
		service.Kind(cli.CommandEntryAlias),
		service.Targets(clitest.Command("svc")),
		clitest.CommandEntryByID(serviceID).Kind(cli.CommandEntryAlias),
		target.Kind(cli.ArgumentTermValue),
		target.Description("target service"),
		clitest.ArgumentTermByID(targetID).Kind(cli.ArgumentTermValue),
		domainEntry.Exists(),
		domainEntry.Origin(cli.DeclarationOriginApplication),
	}
	schemaResult.Require(t, schemaExpectations...)
}

func declarationCommandID(t *testing.T, schema cli.Schema, path ...string) cli.CommandID {
	t.Helper()
	for id, command := range schema.Commands {
		if slices.Equal(command.Path, path) {
			return id
		}
	}
	t.Fatalf("compiled schema has no command %q", path)
	return 0
}

func declarationFlagID(t *testing.T, schema cli.Schema, command cli.CommandID, spelling string) cli.FlagID {
	t.Helper()
	for _, id := range schema.Commands[command].Flags {
		flag := schema.Flags[id]
		for _, spellingID := range flag.Spellings {
			if schema.FlagSpellings[spellingID].Spelling.Text == spelling {
				return id
			}
		}
	}
	t.Fatalf("compiled schema has no flag %q", spelling)
	return 0
}

func declarationSpellingID(t *testing.T, schema cli.Schema, flag cli.FlagID, spelling string) cli.FlagSpellingID {
	t.Helper()
	for _, id := range schema.Flags[flag].Spellings {
		if schema.FlagSpellings[id].Spelling.Text == spelling {
			return id
		}
	}
	t.Fatalf("compiled schema has no spelling %q", spelling)
	return 0
}

func declarationCommandEntryID(t *testing.T, schema cli.Schema, parent cli.CommandID, name string) cli.CommandEntryID {
	t.Helper()
	for _, id := range schema.Commands[parent].CommandEntries {
		if entry := schema.CommandEntries[id]; entry.Name == name {
			return id
		}
	}
	t.Fatalf("compiled schema has no command entry %q", name)
	return 0
}

func declarationActionEntryID(t *testing.T, schema cli.Schema, action cli.InvocationAction, text string, command bool) cli.ActionEntryID {
	t.Helper()
	for id, entry := range schema.ActionEntries {
		if entry.Action != action {
			continue
		}
		if command && entry.Name == text {
			return id
		}
		if !command && entry.Long == text {
			return id
		}
	}
	t.Fatalf("compiled schema has no action entry %q", text)
	return 0
}

func declarationArgumentTermID(t *testing.T, schema cli.Schema, form cli.ArgumentFormID, name string) cli.ArgumentTermID {
	t.Helper()
	for _, id := range schema.ArgumentForms[form].Terms {
		if schema.ArgumentTerms[id].Name == name {
			return id
		}
	}
	t.Fatalf("compiled schema has no argument term %q", name)
	return 0
}

// Static declaration lexical coordinates are proved from a real compiled
// declaration and observed by Schema, Reference and Inspection. The donor
// synthetic literals exercised the same public locators without a producer.
func TestDeclarationLexicalFormsFromRealCompilation(t *testing.T) {
	t.Parallel()

	type configuration struct {
		Locale string
		Value  string
	}
	run := func(context.Context, *configuration) error { return nil }
	definition := cli.Definition[configuration]{
		Name: "lexical",
		Help: cli.HelpConfig{
			ReplaceEntries: func(entries *cli.HelpActionEntries) {
				entries.Long("help").Description(cli.Description{
					Short: "show help",
				})
				entries.Short('h').Description(cli.Description{
					Short: "show help",
				})
				entries.Literal("?").Description(cli.Description{
					Short: "show help",
				})
				entries.Command("help").Description(cli.Description{
					Short: "show help",
				})
			},
		},
		Run: run,
		Declare: func(root *cli.CommandBuilder[configuration]) {
			root.Flags.String(&root.Config.Locale).LocaleSelector().Occurrences(cli.Count.Optional()).Long("locale")
			root.Flags.String(&root.Config.Value).Long("value").
				ValueForms(cli.FlagValueFormSeparate, cli.FlagValueFormAssigned)
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[configuration]) {
				form.Literal("stop").EndOfOptions()
			})
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[configuration]) {
				form.Literal("plain")
			})
		},
	}
	app := clitest.Compile(t, definition)

	schema := clitest.Schema(app)
	reference := clitest.Reference(app, cli.ReferenceOptions{})
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"stop"},
	}
	inspection := clitest.Inspect(ctx, app, request)

	locale := clitest.RootCommand().Flag("--locale")
	valueSpelling := clitest.RootCommand().Flag("--value").SpellingAt(0)
	endOfOptions := clitest.RootCommand().ArgumentFormAt(0).Literal("stop")
	declarations := []clitest.DeclarationExpectation{
		locale.LocaleSelector(),
		valueSpelling.ValueFormsExactly(cli.FlagValueFormSeparate, cli.FlagValueFormAssigned),
		endOfOptions.Exists(),
		endOfOptions.EndOfOptions(),
	}
	for _, expectation := range declarations {
		schema.Require(t, expectation)
		reference.Require(t, expectation)
		inspection.Require(t, expectation)
	}

	help := clitest.RootCommand().ActionEntries(cli.InvocationActionHelp)
	long, short, literal, command := help.Long("--help"), help.Short('h'), help.Literal("?"), help.Command("help")
	entries := help.Exactly(long, short, literal, command)
	expectations := []clitest.SchemaExpectation{
		entries,
		long.Kind(cli.ActionEntryFlag),
		short.Kind(cli.ActionEntryFlag),
		literal.Kind(cli.ActionEntryFlag),
		command.Kind(cli.ActionEntryCommand),
	}
	schema.Require(t, expectations...)
	reference.Require(t, entries)
	inspection.Require(t, entries)
}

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

func TestOriginOnValueAdvisoryAndNoticeSuppression(t *testing.T) {
	t.Parallel()
	type config struct{ Mode string }
	run := func(context.Context, *config) error { return nil }
	definition := cli.Definition[config]{
		Name: "origin-coverage",
		Run:  run,
		Declare: func(root *cli.CommandBuilder[config]) {
			mode := root.Values.String(&root.Config.Mode)
			root.Flags.ValueFor(mode).Long("mode")
			root.Advisory.Always(cli.Advisory{
				Code:     "advice",
				Severity: cli.NoticeSeverityWarning,
				Message:  "advice",
			}).Subject(mode)
			root.Notice.SuppressWhen(root.When.Resolved(mode), cli.NoticeMatch{
				AdvisoryCode: "advice",
			})
		},
	}
	app := clitest.Compile(t, definition)
	value := clitest.RootCommand().Flag("--mode").Value()
	advisory := clitest.RootCommand().Advisory("advice")
	suppression := clitest.RootCommand().NoticeSuppressionAt(0)
	origin := cli.DeclarationOriginApplication

	schema := clitest.Schema(app)
	schemaExpectations := []clitest.SchemaExpectation{
		value.Origin(origin),
		advisory.Origin(origin),
		suppression.Origin(origin),
	}
	schema.Require(t, schemaExpectations...)
	reference := clitest.Reference(app, cli.ReferenceOptions{})
	referenceExpectations := []clitest.ReferenceExpectation{
		value.Origin(origin),
		advisory.Origin(origin),
		suppression.Origin(origin),
	}
	reference.Require(t, referenceExpectations...)
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"--mode", "fast"},
	}
	inspection := clitest.Inspect(ctx, app, request)
	inspectionExpectations := []clitest.InspectionExpectation{
		advisory.Origin(origin),
		suppression.Origin(origin),
	}
	inspection.Require(t, inspectionExpectations...)
}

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

func TestDeclarationPropertiesAcrossOperations(t *testing.T) {
	t.Parallel()
	type config struct {
		Profile string
		Tags    []string
		Target  string
		Opaque  struct{ N int }
	}
	run := func(context.Context, *config) error { return nil }
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			opaque := root.Values.Destination(&root.Config.Opaque, cli.Value.Assign[struct{ N int }]())
			root.Values.Default(opaque, struct{ N int }{
				N: 1,
			})
			profile := root.Values.String(&root.Config.Profile)
			flag := root.Flags.ValueFor(profile)
			flag.Long("profile")
			flag.Description("profile selector")
			flag.ValueName("profile")
			flag.Occurrences(cli.Count.Exactly(1)).Placement(cli.FlagPlacementSubtree)
			tags := root.Values.Sequence(&root.Config.Tags, cli.Value.String())
			root.Values.Environment(tags, "TOOL_TAGS").Elements(",")
			root.Arguments.String(&root.Config.Target, "target").Description("target service")
		},
		Run: run,
	}
	app := clitest.Compile(t, definition)
	root := clitest.RootCommand()
	flag := root.Flag("--profile")
	target := root.Argument("target")
	env := root.Environment("TOOL_TAGS")
	value := flag.Value()
	opaque := root.ValueAt(0)
	cases := []struct {
		name    string
		correct clitest.DeclarationExpectation
	}{
		{
			name:    "occurrences",
			correct: flag.Occurrences(cli.Count.Exactly(1)),
		},
		{
			name:    "values-per-occurrence",
			correct: flag.ValuesPerOccurrence(cli.Count.Exactly(1)),
		},
		{
			name:    "placement",
			correct: flag.Placement(cli.FlagPlacementSubtree),
		},
		{
			name:    "value-name",
			correct: flag.ValueName("profile"),
		},
		{
			name:    "flag-description",
			correct: flag.Description("profile selector"),
		},
		{
			name:    "hyphen-values",
			correct: target.HyphenValues(cli.HyphenValueDisallow),
		},
		{
			name:    "term-description",
			correct: target.Description("target service"),
		},
		{
			name:    "delimiter",
			correct: env.Delimiter(","),
		},
		{
			name:    "no-type",
			correct: opaque.NoType(),
		},
		{
			name:    "kind",
			correct: value.Kind(cli.ValueDestinationScalar),
		},
	}
	schema := clitest.Schema(app)
	reference := clitest.Reference(app, cli.ReferenceOptions{})
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"--profile", "prod", "api"},
	}
	inspection := clitest.Inspect(ctx, app, request)
	for _, c := range cases {
		schema.Require(t, c.correct)
		reference.Require(t, c.correct)
		inspection.Require(t, c.correct)
	}
}

func TestDeclarationEffectiveStateAcrossArtifacts(t *testing.T) {
	t.Parallel()
	type config struct{ Flag, Term, Env string }
	declare := func(root *cli.CommandBuilder[config]) {
		v := root.Values.String(&root.Config.Flag).Sensitive()
		root.Flags.ValueFor(v).Long("flag")
		root.Values.Environment(root.Values.String(&root.Config.Env), "TOOL_ENV").Sensitive()
		root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
			form.Literal("use")
			form.String(&form.Config.Term, "term").Hidden()
		})
		root.Signals.Policy(root.Signals.Match.Interrupt().Each(), root.Signals.Action.Ignore())
	}
	run := func(context.Context, *config) error { return nil }
	definition := cli.Definition[config]{
		Name:    "tool",
		Release: cli.Release.SemVer("2.0.0"),
		Help: cli.HelpConfig{
			Disabled: true,
		},
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Run: run,
		Declare: func(root *cli.CommandBuilder[config]) {
			declare(root)
			open := func(context.Context) (cli.SignalStream[string], error) { panic("inspection opened source") }
			source := cli.SignalSource[string]{
				Signals: []cli.SignalDescriptor[string]{{
					Signal:   "interrupt",
					Classes:  cli.SignalClassInterrupt,
					Fidelity: cli.SignalSourceDeliveryFidelityExact,
				}},
				Open: open,
			}
			root.Signals.Source(source)
			command := cli.Command[config]{
				Name: "retired",
				Release: cli.ReleaseLifecycle{
					RemovedIn: "1.0.0",
				},
				Declare: declare,
			}
			root.Subcommands.Command(command)
		},
	}
	app := clitest.Compile(t, definition)
	schema := clitest.Schema(app)
	s := schema.Schema()
	active := s.Commands[s.Root]
	if len(active.Children) != 1 {
		t.Fatalf("invalid active declaration inventory (check 1): len(active.Children) = %d, want %d", len(active.Children), 1)
	}
	if len(active.Flags) != 1 {
		t.Fatalf("invalid active declaration inventory (check 2): len(active.Flags) = %d, want %d", len(active.Flags), 1)
	}
	if len(active.ArgumentForms) != 1 {
		t.Fatalf("invalid active declaration inventory (check 3): len(active.ArgumentForms) = %d, want %d", len(active.ArgumentForms), 1)
	}
	if len(active.SignalPolicies) != 1 {
		t.Fatalf("invalid active declaration inventory (check 4): len(active.SignalPolicies) = %d, want %d", len(active.SignalPolicies), 1)
	}

	retired := s.Commands[active.Children[0]]
	if len(retired.Flags) != 1 {
		t.Fatalf("invalid retired declaration inventory (check 1): len(retired.Flags) = %d, want %d", len(retired.Flags), 1)
	}
	if len(retired.ArgumentForms) != 1 {
		t.Fatalf("invalid retired declaration inventory (check 2): len(retired.ArgumentForms) = %d, want %d", len(retired.ArgumentForms), 1)
	}
	if len(retired.SignalPolicies) != 1 {
		t.Fatalf("invalid retired declaration inventory (check 3): len(retired.SignalPolicies) = %d, want %d", len(retired.SignalPolicies), 1)
	}
	if len(retired.CommandEntries) != 0 {
		t.Fatalf("invalid retired declaration inventory (check 4): len(retired.CommandEntries) = %d, want %d", len(retired.CommandEntries), 0)
	}

	flag, oldFlag := clitest.FlagByID(active.Flags[0]), clitest.FlagByID(retired.Flags[0])
	spelling, oldSpelling := clitest.FlagSpellingByID(s.Flags[active.Flags[0]].Spellings[0]), clitest.FlagSpellingByID(s.Flags[retired.Flags[0]].Spellings[0])
	form, oldForm := clitest.ArgumentFormByID(active.ArgumentForms[0]), clitest.ArgumentFormByID(retired.ArgumentForms[0])
	literal, oldLiteral := clitest.ArgumentTermByID(s.ArgumentForms[active.ArgumentForms[0]].Terms[0]), clitest.ArgumentTermByID(s.ArgumentForms[retired.ArgumentForms[0]].Terms[0])
	term, oldTerm := clitest.ArgumentTermByID(s.ArgumentForms[active.ArgumentForms[0]].Terms[1]), clitest.ArgumentTermByID(s.ArgumentForms[retired.ArgumentForms[0]].Terms[1])
	var activeEnv, retiredEnv cli.EnvironmentInputID
	for id, record := range s.EnvironmentInputs {
		switch record.Command {
		case active.ID:
			activeEnv = id
		case retired.ID:
			retiredEnv = id
		}
	}
	if activeEnv == 0 {
		t.Fatal("invalid environment inventory (check 1): activeEnv == 0 = true, want false")
	}
	if retiredEnv == 0 {
		t.Fatal("invalid environment inventory (check 2): retiredEnv == 0 = true, want false")
	}
	if len(s.EnvironmentInputs) != 2 {
		t.Fatalf("invalid environment inventory (check 3): len(s.EnvironmentInputs) = %d, want %d", len(s.EnvironmentInputs), 2)
	}

	env, oldEnv := clitest.EnvironmentInputByID(activeEnv), clitest.EnvironmentInputByID(retiredEnv)
	oldEntry := clitest.CommandEntryByID(active.CommandEntries[0])
	policy, oldPolicy := clitest.SignalPolicyByID(active.SignalPolicies[0]), clitest.SignalPolicyByID(retired.SignalPolicies[0])
	reference := clitest.Reference(app, cli.ReferenceOptions{})
	r, err := reference.Reference()
	if err != nil {
		t.Fatal("invalid reference polarity premise (check 1): err is non-nil, want nil")
	}
	if !r.Flags[active.Flags[0]].Available {
		t.Fatal("invalid reference polarity premise (check 2): r.Flags[active.Flags[0]].Available = false, want true")
	}
	if r.Flags[retired.Flags[0]].Available {
		t.Fatal("invalid reference polarity premise (check 3): r.Flags[retired.Flags[0]].Available = true, want false")
	}
	if !r.ArgumentForms[active.ArgumentForms[0]].Visible {
		t.Fatal("invalid reference polarity premise (check 4): r.ArgumentForms[active.ArgumentForms[0]].Visible = false, want true")
	}
	if r.ArgumentForms[retired.ArgumentForms[0]].Visible {
		t.Fatal("invalid reference polarity premise (check 5): r.ArgumentForms[retired.ArgumentForms[0]].Visible = true, want false")
	}
	if r.ArgumentTerms[s.ArgumentForms[active.ArgumentForms[0]].Terms[1]].Visible {
		t.Fatal("invalid reference polarity premise (check 6): r.ArgumentTerms[s.ArgumentForms[active.ArgumentForms[0]].Terms[1]].Visible = true, want false")
	}

	expectations := []clitest.SchemaExpectation{
		flag.Sensitive(),
		oldFlag.Sensitive(),
		env.Sensitive(),
		oldEnv.Sensitive(),
		term.Hidden(),
		oldTerm.Hidden(),
	}
	schema.Require(t, expectations...)
	good := []clitest.EffectiveDeclarationExpectation{flag.Available(), flag.Visible(), oldFlag.Unavailable(), oldFlag.NotVisible(), spelling.Available(), spelling.Visible(), oldSpelling.Unavailable(), oldSpelling.NotVisible(), form.Available(), form.Visible(), oldForm.Unavailable(), oldForm.NotVisible(), literal.Available(), literal.Visible(), oldLiteral.Unavailable(), oldLiteral.NotVisible(), term.Available(), term.NotVisible(), oldTerm.Unavailable(), oldTerm.NotVisible(), env.Available(), oldEnv.Unavailable(), oldEntry.Unavailable(), oldEntry.NotVisible()}
	for _, expectation := range good {
		reference.Require(t, expectation)
	}
	reference.Require(t, policy.Available(), policy.Visible(), oldPolicy.Unavailable(), oldPolicy.NotVisible())
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"--flag", "held", "use", "word"},
	}
	inspection := clitest.Inspect(ctx, app, request)
	i, inspectErr := inspection.Inspection()
	if inspectErr != nil {
		t.Fatal("invalid inspection premise (check 1): inspectErr is non-nil, want nil")
	}
	if i.Truncated {
		t.Fatal("invalid inspection premise (check 2): i.Truncated = true, want false")
	}
	if i.Status != cli.InspectionStatusReady {
		t.Fatalf("invalid inspection premise (check 3): i.Status = %v, want %v", i.Status, cli.InspectionStatusReady)
	}

	// Inspection must retain concrete declaration records before effective
	// absence is asserted. The removed child might not belong to this graph.
	inspectionExpectations := []clitest.InspectionExpectation{
		flag.Available(),
		flag.Visible(),
		spelling.Available(),
		spelling.Visible(),
		form.Available(),
		form.Visible(),
		literal.Available(),
		literal.Visible(),
		term.Available(),
		term.NotVisible(),
		env.Available(),
		form.Selected(),
		term.Present(),
		literal.Present(),
	}
	inspection.Require(t, inspectionExpectations...)
}

func TestUnknownDeclarationIDDoesNotExistAcrossOperations(t *testing.T) {
	t.Parallel()
	run := func(context.Context, *struct{}) error { return nil }
	definition := cli.Definition[struct{}]{
		Name: "tool",
		Run:  run,
	}
	app := clitest.Compile(t, definition)
	schema := clitest.Schema(app)
	reference := clitest.Reference(app, cli.ReferenceOptions{})
	ctx := t.Context()
	inspection := clitest.Inspect(ctx, app, cli.InspectionRequest{})
	absent := clitest.CommandByID(999999).DoesNotExist()
	schema.Require(t, absent)
	reference.Require(t, absent)
	inspection.Require(t, absent)
}

func TestValidNestedCoordinateOnMissingCommandDoesNotExist(t *testing.T) {
	t.Parallel()
	type config struct{ A bool }
	appRun := func(context.Context, *config) error { return nil }
	definition := cli.Definition[config]{
		Name:    "review",
		Run:     appRun,
		Declare: func(root *cli.CommandBuilder[config]) { root.Flags.Bool(&root.Config.A).Long("alpha") },
	}
	app := clitest.Compile(t, definition)
	schema := clitest.Schema(app)
	reference := clitest.Reference(app, cli.ReferenceOptions{})
	ctx := t.Context()
	inspect := clitest.Inspect(ctx, app, cli.InspectionRequest{})
	{
		i, err := inspect.Inspection()
		if err != nil {
			t.Fatal("bad fixture (check 1): err is non-nil, want nil")
		}
		if i.Truncated {
			t.Fatal("bad fixture (check 2): i.Truncated = true, want false")
		}
	}

	missing := clitest.Command("missing")
	missingForm := missing.ArgumentFormAt(0)
	schema.Require(t, missingForm.DoesNotExist())
	reference.Require(t, missingForm.DoesNotExist())
	inspect.Require(t, missingForm.DoesNotExist())
}

func TestOptionalRelationshipIdentityAuthority(t *testing.T) {
	t.Parallel()
	type C struct{ V string }
	type Child struct{ V string }
	var page cli.HelpPage
	render := func(_ context.Context, p cli.HelpPage, _ cli.TextFormat) (string, error) { page = p; return "", nil }
	run := func(context.Context, *C) error { return nil }
	definition := cli.Definition[C]{
		Name: "tool",
		Help: cli.HelpConfig{
			Renderer: render,
		},
		Declare: func(b *cli.CommandBuilder[C]) {
			b.Flags.HelpGroup("Options", func(f *cli.Flags[C]) { f.String(&b.Config.V).Long("value") })
			b.Subcommands.HelpGroup("Commands", func(s *cli.Subcommands[C]) {
				run := func(context.Context, *Child) error { return nil }
				command := cli.Command[Child]{
					Name: "child",
					Declare: func(c *cli.CommandBuilder[Child]) {
						c.Flags.String(&c.Config.V).Long("child-value")
						c.Shortcut(cli.CommandShortcut{
							Name: "quick",
							Args: []string{"--child-value", "fast"},
						})
					},
					Run: run,
				}
				s.Command(command)
			})
		},
		Run: run,
	}
	app := clitest.Compile(t, definition)
	ctx := t.Context()
	request := cli.RunRequest{
		Args:   []string{"--help"},
		Stdout: io.Discard,
	}
	if err := app.Run(ctx, request); err != nil {
		t.Fatal(err)
	}
	var ordinaryFlag, ordinaryCommand bool
	var commandGroupIndex int
	var actionGroup string
	var actionID cli.ActionEntryID
	for _, g := range page.FlagGroups {
		for _, f := range g.Flags {
			if g.Title == "Options" && f.ActionEntry == 0 && len(f.FlagSpellings) == 1 && page.FlagSpellings[f.FlagSpellings[0]].Spelling.Text == "--value" {
				ordinaryFlag = true
			}
			if f.ActionEntry != 0 && f.ActionSpelling.Text == "--help" {
				actionGroup = g.Title
				actionID = f.ActionEntry
			}
		}
	}
	for groupIndex, g := range page.CommandGroups {
		for _, c := range g.Commands {
			if g.Title == "Commands" && c.Name == "child" && c.CommandEntry != 0 && c.ActionEntry == 0 {
				ordinaryCommand = true
				commandGroupIndex = groupIndex
			}
		}
	}
	if !ordinaryFlag || !ordinaryCommand || actionID == 0 {
		t.Fatalf("invalid Help fixture: flag=%v command=%v action=%d", ordinaryFlag, ordinaryCommand, actionID)
	}
	expectations := []clitest.HelpPresentationExpectation{
		clitest.HelpFlagGroup(actionGroup).ActionFlag("--help").ActionEntry(clitest.ActionEntryByID(actionID)),
		clitest.HelpFlagGroup("Options").Flag("--value").Ordinary(),
		clitest.HelpCommandGroupAt(commandGroupIndex).Command("child").CommandEntryIdentityPresent(),
	}
	clitest.RequireHelpPresentation(t, page, expectations...)
	plainRequest := cli.InspectionRequest{
		Args: []string{"--value", "plain"},
	}
	plain := clitest.Inspect(ctx, app, plainRequest)
	p, err := plain.Inspection()
	if err != nil {
		t.Fatal("invalid ordinary inspection (check 1): err is non-nil, want nil")
	}
	if p.Truncated {
		t.Fatal("invalid ordinary inspection (check 2): p.Truncated = true, want false")
	}

	var count int
	for _, s := range p.Sources {
		if s.Kind == cli.InputKindArguments {
			count++
			if s.CommandShortcut != 0 {
				t.Fatal("ordinary source has shortcut")
			}
		}
	}
	if count != 1 {
		t.Fatalf("ordinary sources=%d", count)
	}
	quickRequest := cli.InspectionRequest{
		Args: []string{"quick"},
	}
	quick := clitest.Inspect(ctx, app, quickRequest)
	q, err := quick.Inspection()
	if err != nil {
		t.Fatal("invalid shortcut inspection (check 1): err is non-nil, want nil")
	}
	if q.Truncated {
		t.Fatal("invalid shortcut inspection (check 2): q.Truncated = true, want false")
	}

	count = 0
	for id, s := range q.Sources {
		if s.CommandShortcut != 0 {
			count++
			quick.Require(t, clitest.InputSourceByID(id).CommandShortcut(clitest.CommandEntryByID(s.CommandShortcut)))
		}
	}
	if count == 0 {
		t.Fatal("no shortcut source")
	}
}

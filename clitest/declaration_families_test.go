package clitest_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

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

func TestDeclarationCommandLocatorsAndState(t *testing.T) {
	t.Parallel()
	app := declarationApplication(t)
	schemaResult := clitest.Schema(app)
	schema := schemaResult.Schema()
	rootID := schema.Root
	svcID := declarationCommandID(t, schema, "svc")
	statusID := declarationCommandID(t, schema, "svc", "status")
	if schema.Commands[rootID].Name != "fleetctl" {
		t.Fatal("compiled command oracle (check 1): schema.Commands[rootID].Name != \"fleetctl\" = true, want false")
	}
	if schema.Commands[svcID].Name != "svc" {
		t.Fatal("compiled command oracle (check 2): schema.Commands[svcID].Name != \"svc\" = true, want false")
	}
	if schema.Commands[statusID].Name != "status" {
		t.Fatal("compiled command oracle (check 3): schema.Commands[statusID].Name != \"status\" = true, want false")
	}

	reference := clitest.Reference(app, cli.ReferenceOptions{})
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"--profile", "prod", "svc"},
	}
	prod := clitest.Inspect(ctx, app, request)
	devRequest := cli.InspectionRequest{
		Args: []string{"--profile", "dev"},
	}
	dev := clitest.Inspect(ctx, app, devRequest)
	root := clitest.RootCommand()
	svc := clitest.Command("svc")
	status := svc.Command("status")
	internal := clitest.Command("internal")
	legacy := clitest.Command("legacy")
	retired := clitest.Command("retired")
	deploy := clitest.Command("deploy")
	svcDescription := cli.Description{
		Short: "service command",
	}
	svcExample := cli.Example{
		Description: "service example",
		CommandLine: "fleetctl svc status",
	}
	schemaExpectations := []clitest.SchemaExpectation{
		root.Exists(),
		root.Name("fleetctl"),
		root.NotRunnable(),
		root.ChildrenExactly(svc, internal, legacy, retired, deploy),
		clitest.CommandsExactly(root, svc, status, internal, legacy, retired, deploy),
		clitest.CommandByID(rootID).Name("fleetctl"),
		clitest.CommandByID(svcID).Name("svc"),
		clitest.CommandByID(statusID).Name("status"),
		clitest.Command("svc", "status").Exists(),
		clitest.Command("missing").DoesNotExist(),
		svc.Runnable(),
		svc.Origin(cli.DeclarationOriginApplication),
		svc.SourceDescription(svcDescription),
		svc.SourceExamplesExactly(svcExample),
		internal.Hidden(),
		internal.NotRunnable(),
		legacy.Lifecycle(cli.LifecycleStateDeprecated),
		retired.Lifecycle(cli.LifecycleStateRemoved),
		deploy.Runnable(),
	}
	schemaResult.Require(t, schemaExpectations...)
	referenceExpectations := []clitest.ReferenceExpectation{
		clitest.CommandByID(svcID).PresentedDescription(svcDescription),
		clitest.CommandByID(svcID).PresentedExamplesExactly(svcExample),
		internal.Hidden(),
	}
	reference.Require(t, referenceExpectations...)
	inspectionExpectations := []clitest.InspectionExpectation{
		clitest.SelectionPathExactly(root, svc),
		svc.Selected(),
		svc.Available(),
		svc.Visible(),
		svc.CanonicalEntry().Selected(),
		internal.NotSelected(),
		root.NamespaceCompleteness(cli.CommandNamespaceComplete),
		clitest.Command("missing").ObservedDoesNotExist(),
	}
	prod.Require(t, inspectionExpectations...)
	inspectionExpectations2 := []clitest.InspectionExpectation{
		root.Available(),
		root.Visible(),
		svc.Available(),
		svc.Visible(),
		internal.Available(),
		internal.NotVisible(),
		retired.Unavailable(),
		retired.NotVisible(),
	}
	dev.Require(t, inspectionExpectations2...)
}

func TestDeclarationCommandAndActionEntries(t *testing.T) {
	t.Parallel()
	app := declarationApplication(t)
	schemaResult := clitest.Schema(app)
	schema := schemaResult.Schema()
	rootID := schema.Root
	rootEntries := schema.Commands[rootID].CommandEntries
	if len(rootEntries) != 9 {
		t.Fatalf("compiled root entry oracle = %d entries, want 9", len(rootEntries))
	}
	root := clitest.RootCommand()
	svc := clitest.Command("svc")
	service := root.Alias("service")
	legacyAlias := root.Alias("legacy-svc")
	quick := root.Shortcut("quick")
	faster := root.Shortcut("faster")
	if len(schema.Commands[declarationCommandID(t, schema, "deploy")].CommandEntries) != 0 {
		t.Fatalf("compiled deploy entry oracle is not empty")
	}
	entries2 := []clitest.CommandEntryLocator{
		svc.CanonicalEntry(),
		service,
		legacyAlias,
		clitest.Command("internal").CanonicalEntry(),
		clitest.Command("legacy").CanonicalEntry(),
		clitest.Command("retired").CanonicalEntry(),
		clitest.Command("deploy").CanonicalEntry(),
		quick,
		faster,
	}
	schemaExpectations2 := []clitest.SchemaExpectation{
		root.EntriesExactly(entries2...),
		root.EntryAt(0).Kind(cli.CommandEntryCanonical),
		root.EntryAt(1).Kind(cli.CommandEntryAlias),
		root.EntryAt(2).Kind(cli.CommandEntryAlias),
		root.EntryAt(7).Kind(cli.CommandEntryShortcut),
		root.EntryAt(8).Kind(cli.CommandEntryShortcut),
		root.EntryAt(99).DoesNotExist(),
		svc.CanonicalEntry().Kind(cli.CommandEntryCanonical),
		svc.CanonicalEntry().Targets(svc),
		svc.CanonicalEntry().Origin(cli.DeclarationOriginApplication),
		svc.CanonicalEntry().NotReplaced(),
		service.Kind(cli.CommandEntryAlias),
		service.Targets(svc),
		service.SourceDescription(cli.Description{
			Short: "service alias",
		}),
		service.NotReplaced(),
		legacyAlias.Hidden(),
		quick.Kind(cli.CommandEntryShortcut),
		quick.Targets(clitest.Command("deploy")),
		quick.ReplacedBy(faster),
		quick.Lifecycle(cli.LifecycleStateDeprecated),
		faster.Kind(cli.CommandEntryShortcut),
		faster.Targets(clitest.Command("deploy")),
		faster.NotReplaced(),
		faster.Lifecycle(cli.LifecycleStateCurrent),
	}
	schemaResult.Require(t, schemaExpectations2...)

	helpEntries := root.ActionEntries(cli.InvocationActionHelp)
	helpFlag := helpEntries.Long("--help")
	helpCommand := helpEntries.Command("help")
	legacyHelp := helpEntries.Long("--legacy-help")
	helpFlagID := declarationActionEntryID(t, schema, cli.InvocationActionHelp, "--help", false)
	helpCommandID := declarationActionEntryID(t, schema, cli.InvocationActionHelp, "help", true)
	schemaExpectations := []clitest.SchemaExpectation{
		helpFlag.Exists(),
		helpFlag.Kind(cli.ActionEntryFlag),
		helpFlag.Placement(cli.FlagPlacementSubtree),
		helpFlag.Origin(cli.DeclarationOriginApplication),
		helpFlag.HasSourceShortDescription(),
		helpFlag.SourceDescription(cli.Description{
			Short: "show help",
		}),
		helpFlag.NotReplaced(),
		helpCommand.Exists(),
		helpCommand.Kind(cli.ActionEntryCommand),
		helpCommand.Origin(cli.DeclarationOriginApplication),
		helpCommand.NotReplaced(),
		legacyHelp.Exists(),
		legacyHelp.Kind(cli.ActionEntryFlag),
		legacyHelp.Hidden(),
		legacyHelp.Placement(cli.FlagPlacementCommand),
		legacyHelp.ReplacedBy(helpFlag),
		clitest.ActionEntryByID(helpFlagID).Kind(cli.ActionEntryFlag),
		clitest.ActionEntryByID(helpCommandID).Kind(cli.ActionEntryCommand),
		helpEntries.Literal("--help").DoesNotExist(),
	}
	schemaResult.Require(t, schemaExpectations...)
	options := cli.ReferenceOptions{
		Visibility: cli.ReferenceVisibilityAll,
	}
	reference2 := clitest.Reference(app, options)
	referenceExpectations := []clitest.ReferenceExpectation{
		helpFlag.Exists(),
		helpFlag.Kind(cli.ActionEntryFlag),
		legacyHelp.Hidden(),
		legacyHelp.ReplacedBy(helpFlag),
	}
	reference2.Require(t, referenceExpectations...)
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"--profile", "prod"},
	}
	inspection := clitest.Inspect(ctx, app, request)
	inspectionExpectations := []clitest.InspectionExpectation{
		helpFlag.Exists(),
		helpFlag.Available(),
		helpFlag.Visible(),
		legacyHelp.Hidden(),
		legacyHelp.ReplacedBy(helpFlag),
	}
	inspection.Require(t, inspectionExpectations...)
}

func TestDeclarationFlagsSpellingsAndDomains(t *testing.T) {
	t.Parallel()
	app := declarationApplication(t)
	schemaResult := clitest.Schema(app)
	schema := schemaResult.Schema()
	rootID := schema.Root
	profileID := declarationFlagID(t, schema, rootID, "--profile")
	profileSpellingID := declarationSpellingID(t, schema, profileID, "--profile")
	if schema.Commands[rootID].Flags[0] != profileID || len(schema.Commands[rootID].Flags) != 5 {
		t.Fatalf("compiled flag oracle = %v, want profile first among five flags", schema.Commands[rootID].Flags)
	}
	root := clitest.RootCommand()
	profile := root.Flag("--profile")
	profileLong := profile.Spelling("--profile")
	profileShort := profile.Spelling("-p")
	mode := root.Flag("--mode")
	modeDomain := mode.Value().Domain(cli.ValueDomainUseDestination)
	token := root.Flag("--token")
	oldFlag := root.Flag("--old")
	newFlag := root.Flag("--new")
	schemaExpectations := []clitest.SchemaExpectation{
		root.FlagsExactly(profile, mode, token, oldFlag, newFlag),
		root.FlagAt(0).Description("profile selector"),
		root.FlagAt(99).DoesNotExist(),
		clitest.FlagByID(profileID).Exists(),
		clitest.FlagByID(profileID).Required(),
		profile.Required(),
		profile.Placement(cli.FlagPlacementSubtree),
		profile.Description("profile selector"),
		profile.ValueName("profile"),
		profile.Occurrences(cli.Count.Exactly(1)),
		profile.SpellingsExactly(profileLong, profileShort),
		clitest.FlagSpellingByID(profileSpellingID).Kind(cli.FlagSpellingLong),
		profileLong.Kind(cli.FlagSpellingLong),
		profileLong.Origin(cli.DeclarationOriginApplication),
		profileLong.Lifecycle(cli.LifecycleStateCurrent),
		profileLong.NotReplaced(),
		profileShort.Kind(cli.FlagSpellingShort),
		profileShort.Lifecycle(cli.LifecycleStateCurrent),
		profileShort.NotReplaced(),
		token.Hidden(),
		token.Spelling("--token").Sensitive(),
		token.Spelling("--token").NotReplaced(),
		oldFlag.Lifecycle(cli.LifecycleStateDeprecated),
		oldFlag.ReleaseLifecycle(cli.ReleaseLifecycle{
			DeprecatedIn: "1.5.0",
		}),
		oldFlag.ReplacedBy(newFlag),
		oldFlag.ReplacementPresentation("--new"),
		newFlag.Lifecycle(cli.LifecycleStateCurrent),
		newFlag.ReleaseLifecycle(cli.ReleaseLifecycle{
			IntroducedIn: "1.5.0",
		}),
		newFlag.NotReplaced(),
		mode.Value().Type(cli.ValueType{
			Kind: cli.ValueKindCustom,
		}),
		modeDomain.EntriesExactly(modeDomain.Entry("safe"), modeDomain.Entry("fast")),
		modeDomain.Entry("safe").Origin(cli.DeclarationOriginApplication),
	}
	schemaResult.Require(t, schemaExpectations...)
	options := cli.ReferenceOptions{
		Visibility: cli.ReferenceVisibilityAll,
	}
	reference := clitest.Reference(app, options)
	referenceExpectations := []clitest.ReferenceExpectation{
		profile.Required(),
		profile.Placement(cli.FlagPlacementSubtree),
		oldFlag.Lifecycle(cli.LifecycleStateDeprecated),
		oldFlag.ReplacedBy(newFlag),
		token.Hidden(),
	}
	reference.Require(t, referenceExpectations...)
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"--profile", "prod"},
	}
	inspection := clitest.Inspect(ctx, app, request)
	inspectionExpectations := []clitest.InspectionExpectation{
		profile.Present(),
		profile.Visible(),
		profileLong.Present(),
		profileLong.Visible(),
		profileShort.Absent(),
		token.Absent(),
		token.Hidden(),
		mode.Absent(),
		oldFlag.Absent(),
		newFlag.Absent(),
	}
	inspection.Require(t, inspectionExpectations...)
}

func TestDeclarationArgumentFormsTermsAndDomains(t *testing.T) {
	t.Parallel()
	app := declarationApplication(t)
	schemaResult := clitest.Schema(app)
	schema := schemaResult.Schema()
	deployID := declarationCommandID(t, schema, "deploy")
	formID := schema.Commands[deployID].ArgumentForms[0]
	formSchema := schema.ArgumentForms[formID]
	if len(formSchema.Terms) != 5 {
		t.Fatalf("compiled argument-form oracle (check 1): len(formSchema.Terms) = %d, want %d", len(formSchema.Terms), 5)
	}
	if formSchema.LifecycleState != cli.LifecycleStateDeprecated {
		t.Fatal("compiled argument-form oracle (check 2): formSchema.LifecycleState != cli.LifecycleStateDeprecated = true, want false")
	}

	deploy := clitest.Command("deploy")
	form := deploy.ArgumentFormAt(0)
	literal := deploy.ArgumentLiteral("to")
	target := deploy.Argument("target")
	secret := deploy.Argument("secret")
	code := deploy.Argument("code")
	tags := deploy.Argument("tags")
	targetDomain := target.Value().Domain(cli.ValueDomainUseDestination)
	schemaExpectations := []clitest.SchemaExpectation{
		deploy.ArgumentFormsExactly(form),
		form.Exists(),
		form.Origin(cli.DeclarationOriginApplication),
		form.Lifecycle(cli.LifecycleStateDeprecated),
		form.Reachability(cli.ReachabilityReachable),
		form.TermsExactly(literal, target, secret, code, tags),
		form.TermAt(0).Kind(cli.ArgumentTermLiteral),
		literal.Kind(cli.ArgumentTermLiteral),
		literal.Lifecycle(cli.LifecycleStateCurrent),
		literal.NotReplaced(),
		target.Kind(cli.ArgumentTermValue),
		target.Description("target service"),
		target.Lifecycle(cli.LifecycleStateCurrent),
		target.NotReplaced(),
		target.Value().Type(cli.ValueType{
			Kind: cli.ValueKindCustom,
		}),
		targetDomain.EntriesExactly(targetDomain.Entry("api"), targetDomain.Entry("web")),
		targetDomain.Entry("api").Origin(cli.DeclarationOriginApplication),
		secret.Kind(cli.ArgumentTermValue),
		secret.SourceSensitive(),
		code.Kind(cli.ArgumentTermTokens),
		code.HasTokenLanguage(),
		code.TokenLanguageFragmentsExactly("<owner>", "<repo>"),
		tags.Kind(cli.ArgumentTermSequence),
		tags.Minimal(),
	}
	schemaResult.Require(t, schemaExpectations...)
	reference2 := clitest.Reference(app, cli.ReferenceOptions{})
	referenceExpectations := []clitest.ReferenceExpectation{
		target.Kind(cli.ArgumentTermValue),
		code.HasTokenLanguage(),
		code.TokenLanguageFragmentsExactly("<owner>", "<repo>"),
		secret.SourceSensitive(),
	}
	reference2.Require(t, referenceExpectations...)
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

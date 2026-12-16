package clitest_test

import (
	"context"
	"strings"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func localizationApplication(t *testing.T) cli.Application {
	t.Helper()
	type config struct{}
	definition := cli.Definition[config]{
		Name: "extloc",
		Description: cli.Description{
			Short: "root short",
			Long:  "shared",
		},
		Examples: []cli.Example{{
			Description: "root example",
			CommandLine: "extloc",
		}},
		Declare: func(root *cli.CommandBuilder[config]) {
			command := cli.Command[config]{
				Name: "serve",
				Description: cli.Description{
					Short: "serve short",
					Long:  "shared",
				},
			}
			root.Subcommands.Command(command)
		},
		Localization: cli.Localization{
			DefaultLocale: "en",
			Bundles: []cli.TranslationBundle{
				{
					Locale: "fr",
					Translations: cli.Translations{
						"root short":   "racine courte",
						"root example": "exemple racine", //nolint:misspell // Intentional French localization fixture.
						"shared":       "partagé",
						"serve short":  "servir court",
						"runtime":      "exécution",
					},
				},
				{
					Locale: "fr-CA",
					Translations: cli.Translations{
						"root short": "racine courte CA",
					},
				},
			},
		},
	}
	return clitest.Compile(t, definition)
}

func TestLocalizationPassingPolicy(t *testing.T) {
	t.Parallel()

	app := localizationApplication(t)
	policy := clitest.LocalizationPolicy{
		RequireCompleteLocales:         []cli.Locale{"fr-CA"},
		RequireExactLocales:            []cli.Locale{"fr"},
		RuntimeSources:                 []string{"runtime"},
		RejectUnreferencedTranslations: true,
		RejectSharedSources:            true,
		AllowedSharedSources:           []string{"shared"},
	}
	clitest.RequireLocalization(t, app, policy)
}

// A localization audit is a public testing operation over an actually compiled
// application; the private audit issue list is not the durable observation.
func TestLocalizationAuditFallbackExactnessAndSourceDiscipline(t *testing.T) {
	t.Parallel()
	definition := cli.Definition[struct{}]{
		Name: "alienctl",
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Description: cli.Description{
			Short: "shared",
			Long:  "root long",
		},
		Examples: []cli.Example{
			{
				Description: "shared",
				CommandLine: "alienctl",
			},
		},
		Localization: cli.Localization{
			DefaultLocale: "en",
			Bundles: []cli.TranslationBundle{
				{
					Locale: "fr",
					Translations: cli.Translations{
						"shared":    "",
						"root long": "racine longue",
						"runtime":   "exécution",
					},
				},
			},
		},
	}
	app := clitest.Compile(t, definition)
	policy := clitest.LocalizationPolicy{
		RequireCompleteLocales:         []cli.Locale{"fr-CA"},
		RequireExactLocales:            []cli.Locale{"fr"},
		RuntimeSources:                 []string{"runtime"},
		RejectUnreferencedTranslations: true,
		RejectSharedSources:            true,
		AllowedSharedSources:           []string{"shared"},
	}
	clitest.RequireLocalization(t, app, policy)
}

// The root command's canonical schema and public command-entry projection
// refer to one source of text; the public audit must not count it twice.
func TestLocalizationSourceInventoryUsesCanonicalCommandOnce(t *testing.T) {
	t.Parallel()
	definition := cli.Definition[struct{}]{
		Name: "alienctl",
		Description: cli.Description{
			Short: "canonical description",
		},
	}
	app := clitest.Compile(t, definition)
	policy := clitest.LocalizationPolicy{
		RejectSharedSources: true,
	}
	clitest.RequireLocalization(t, app, policy)
}

func TestLocalizationAuditDoesNotExecuteCompletionProviders(t *testing.T) {
	t.Parallel()

	const source = "known source"
	type config struct{ Item string }
	definition := cli.Definition[config]{
		Name: "alienctl",
		Description: cli.Description{
			Short: source,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			item := root.Values.String(&root.Config.Item)
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
				complete := func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
					panic("localization audit executed a completion provider")
				}
				form.ValueFor(item, "item").CompleteBy(complete)
			})
		},
		Localization: cli.Localization{
			DefaultLocale: "en",
			Bundles: []cli.TranslationBundle{
				{
					Locale: "fr",
					Translations: cli.Translations{
						source: "source connue",
					},
				},
			},
		},
	}
	app := clitest.Compile(t, definition)
	policy := clitest.LocalizationPolicy{
		RequireCompleteLocales: []cli.Locale{"fr"},
	}

	// The audit consumes Schema-owned authored sources; it must not execute a
	// completion provider that would synthesize presentation text.
	clitest.RequireLocalization(t, app, policy)
}

func TestLocalizationAuditAcceptsValidRuntimeSource(t *testing.T) {
	t.Parallel()
	definition := cli.Definition[struct{}]{
		Name: "tool",
	}
	app := clitest.Compile(t, definition)
	policy := clitest.LocalizationPolicy{
		RuntimeSources: []string{"valid runtime source"},
	}
	clitest.RequireLocalization(t, app, policy)
}

func TestLocalizationRuntimeSourcesDoNotBecomeStaticOccurrences(t *testing.T) {
	t.Parallel()
	definition := cli.Definition[struct{}]{
		Name: "tool",
		Description: cli.Description{
			Short: "static",
		},
		Localization: cli.Localization{
			DefaultLocale: "en",
			Bundles: []cli.TranslationBundle{{
				Locale:       "fr",
				Translations: cli.Translations{"static": "translated static", "runtime": "translated runtime"},
			}},
		},
	}
	app := clitest.Compile(t, definition)
	policy := clitest.LocalizationPolicy{
		RequireCompleteLocales:         []cli.Locale{"fr"},
		RequireExactLocales:            []cli.Locale{"fr"},
		RuntimeSources:                 []string{"runtime"},
		RejectSharedSources:            true,
		RejectUnreferencedTranslations: true,
	}
	clitest.RequireLocalization(t, app, policy)
}

func TestLocalizationSnapshotUsesCanonicalBundleOrder(t *testing.T) {
	t.Parallel()
	localization := cli.Localization{
		DefaultLocale: "en",
		Bundles: []cli.TranslationBundle{
			{
				Locale:       "fr",
				Translations: cli.Translations{"a": "first"},
			},
			{
				Locale:       "de",
				Translations: cli.Translations{"a": "", "b": "second", "z": "last"},
			},
		},
	}
	definition := cli.Definition[struct{}]{
		Name:         "tool",
		Localization: localization,
	}
	app := clitest.Compile(t, definition)
	schema := clitest.Schema(app)
	// The public snapshot sorts canonical bundle locales, independently of
	// authoring order. Expect that order without reading it from the subject.
	{
		observed := schema.Schema().Localization
		if len(observed.Bundles) != 2 {
			t.Fatalf("expected canonical locale order (check 1): len(observed.Bundles) = %d, want %d", len(observed.Bundles), 2)
		}
		if observed.Bundles[0].Locale != "de" {
			t.Fatal("expected canonical locale order (check 2): observed.Bundles[0].Locale != \"de\" = true, want false")
		}
		if observed.Bundles[1].Locale != "fr" {
			t.Fatal("expected canonical locale order (check 3): observed.Bundles[1].Locale != \"fr\" = true, want false")
		}
	}

	localization.Bundles[0], localization.Bundles[1] = localization.Bundles[1], localization.Bundles[0]
	schema.Require(t, clitest.LocalizationExactly(localization))
}

// Author the source inventory independently of Schema projection and the audit.
func TestLocalizationInventoryOwnsApplicationPresentation(t *testing.T) {
	t.Parallel()
	type configuration struct{ Flag, Term, Domain string }
	sources := []string{
		"command short", "command long", "command example", "command group", "flag group",
		"advisory message", "advisory reason", "advisory hint", "canonical release",
		"alias short", "alias long", "alias release", "shortcut short", "shortcut long", "shortcut example", "shortcut release", "action short", "action long", "action release",
		"flag description", "flag release", "spelling release", "form release", "term description", "term release",
		"environment release", "domain short", "domain release", "signal hint",
	}
	translations := make(cli.Translations, len(sources))
	for _, source := range sources {
		translations[source] = "translated " + source
	}
	release := func(reason string) cli.ReleaseLifecycle {
		lifecycle := cli.ReleaseLifecycle{
			DeprecatedIn: "1.0.0",
			Reason:       reason,
		}
		return lifecycle
	}
	definition := cli.Definition[configuration]{
		Name:    "tool",
		Release: cli.Release.SemVer("2.0.0"),
		Description: cli.Description{
			Short: "command short",
			Long:  "command long",
		},
		Examples: []cli.Example{{
			Description: "command example",
			CommandLine: "tool",
		}},
		Localization: cli.Localization{
			DefaultLocale: "en",
			Bundles: []cli.TranslationBundle{{
				Locale:       "fr",
				Translations: translations,
			}},
		},
		Help: cli.HelpConfig{
			ReplaceEntries: func(entries *cli.HelpActionEntries) {
				entries.Long("help").Description(cli.Description{
					Short: "action short",
					Long:  "action long",
				}).Release(release("action release"))
			},
		},
		Declare: func(root *cli.CommandBuilder[configuration]) {
			root.Flags.HelpGroup("flag group", func(flags *cli.Flags[configuration]) {
				flag := flags.String(&root.Config.Flag).Description("flag description").Release(release("flag release"))
				flag.Long("flag").Release(release("spelling release"))
			})
			domain := cli.Value.Domain(cli.Value.Assign[string](), func(values *cli.ValueDomainBuilder[string]) {
				values.Value("mode", "mode").Description("domain short").Release(release("domain release"))
			})
			value := root.Values.Value(&root.Config.Domain, domain)
			root.Values.Environment(value, "TOOL_MODE").Release(release("environment release"))
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[configuration]) {
				form.String(&form.Config.Term, "term").Description("term description").Release(release("term release"))
			}).Release(release("form release"))
			root.Subcommands.HelpGroup("command group", func(commands *cli.Subcommands[configuration]) {
				command := cli.Command[struct{}]{
					Name:    "child",
					Release: release("canonical release"),
					Aliases: cli.CommandAliases{{
						Name: "alias",
						Description: cli.Description{
							Short: "alias short",
							Long:  "alias long",
						},
						Release: release("alias release"),
					}},
					Declare: func(child *cli.CommandBuilder[struct{}]) {
						child.Shortcut(cli.CommandShortcut{
							Name: "quick",
							Args: []string{"--help"},
							Description: cli.Description{
								Short: "shortcut short",
								Long:  "shortcut long",
							},
							Examples: []cli.Example{{
								Description: "shortcut example",
								CommandLine: "tool quick",
							}},
							Release: release("shortcut release"),
						})
					},
				}
				commands.Command(command)
			})
			root.Advisory.Always(cli.Advisory{
				Code:     "example",
				Severity: cli.NoticeSeverityWarning,
				Message:  "advisory message",
				Reason:   "advisory reason",
				Hint:     "advisory hint",
			})
			root.Signals.Policy(root.Signals.Match.Interrupt().Each().Hint("signal hint"), root.Signals.Action.Ignore())
		},
	}
	app := clitest.Compile(t, definition)
	policy := clitest.LocalizationPolicy{
		RequireCompleteLocales:         []cli.Locale{"fr-CA", "en"},
		RequireExactLocales:            []cli.Locale{"fr"},
		RejectUnreferencedTranslations: true,
		RejectSharedSources:            true,
	}
	clitest.RequireLocalization(t, app, policy)
}

func TestLocalizationFallbackRetainsLanguageIdentity(t *testing.T) {
	t.Parallel()
	// Distinct sources at each parent make skipping a parent observable.
	bundles := []cli.TranslationBundle{
		{
			Locale:       "zh-cmn-Hans-CN-variant",
			Translations: cli.Translations{"variant": "translated variant"},
		},
		{
			Locale:       "zh-cmn-Hans-CN",
			Translations: cli.Translations{"region": "translated region"},
		},
		{
			Locale:       "zh-cmn-Hans",
			Translations: cli.Translations{"script": "translated script"},
		},
		{
			Locale:       "zh-cmn",
			Translations: cli.Translations{"base": "translated base"},
		},
		{
			Locale:       "zh",
			Translations: cli.Translations{"language only": "translated language only"},
		},
		{
			Locale:       "zh-cmn-yue-Hans-CN",
			Translations: cli.Translations{"region": "translated region"},
		},
		{
			Locale:       "zh-cmn-yue-Hans",
			Translations: cli.Translations{"script": "translated script"},
		},
		{
			Locale:       "zh-cmn-yue",
			Translations: cli.Translations{"base": "translated base"},
		},
	}
	definition := cli.Definition[struct{}]{
		Name: "tool",
		Localization: cli.Localization{
			DefaultLocale: "en",
			Bundles:       bundles,
		},
	}
	app := clitest.Compile(t, definition)
	policy := clitest.LocalizationPolicy{
		RequireCompleteLocales: []cli.Locale{"zh-cmn-Hans-CN-variant-u-co-phonebk-x-private"},
		RuntimeSources:         []string{"variant", "region", "script", "base"},
	}
	clitest.RequireLocalization(t, app, policy)
	policyForFixture := clitest.LocalizationPolicy{
		RequireCompleteLocales: []cli.Locale{"zh-cmn-yue-Hans-CN-x-private"},
		RuntimeSources:         []string{"region", "script", "base"},
	}
	clitest.RequireLocalization(t, app, policyForFixture)
	policyForCase := clitest.LocalizationPolicy{
		RequireCompleteLocales: []cli.Locale{"en"},
		RuntimeSources:         []string{"missing"},
	}
	clitest.RequireLocalization(t, app, policyForCase)
}

type embeddedHelpPresentationExpectation struct {
	clitest.HelpPresentationExpectation
}

func TestHelpPresentationRejectsUnsupportedImplementation(t *testing.T) {
	t.Parallel()
	defer func() {
		got, ok := recover().(string)
		if !ok || !strings.Contains(got, "invalid HelpPresentationExpectation implementation") {
			t.Fatalf("admission panic = %q", got)
		}
	}()
	clitest.RequireHelpPresentation(t, cli.HelpPage{}, embeddedHelpPresentationExpectation{})
}

// The static audit excludes frontend-owned presentation even when that
// presentation is actually present in the public Schema.
func TestLocalizationInventoryExcludesFrontendPresentation(t *testing.T) {
	t.Parallel()
	definition := cli.Definition[struct{}]{
		Name: "tool",
		Description: cli.Description{
			Short: "application source",
		},
		Localization: cli.Localization{
			DefaultLocale: "en",
			Bundles: []cli.TranslationBundle{{
				Locale:       "fr",
				Translations: cli.Translations{"application source": "translated"},
			}},
		},
	}
	app := clitest.Compile(t, definition)
	const frontendSource = "Generate shell completion source"
	var found bool
	for _, command := range app.Schema().Commands {
		if command.Name == "completion" && command.Origin == cli.DeclarationOriginFrontend && command.Description.Short == frontendSource {
			found = true
		}
	}
	if !found {
		t.Fatal("expected actual synthesized frontend presentation in Schema")
	}
	policy := clitest.LocalizationPolicy{
		RequireCompleteLocales:         []cli.Locale{"fr"},
		RequireExactLocales:            []cli.Locale{"fr"},
		RejectUnreferencedTranslations: true,
	}
	clitest.RequireLocalization(t, app, policy)
}

func TestLocalizationAllowsExplicitSourceAndParentLocales(t *testing.T) {
	t.Parallel()
	definition := cli.Definition[struct{}]{
		Name: "tool",
		Localization: cli.Localization{
			DefaultLocale: "en-US",
			Bundles: []cli.TranslationBundle{{
				Locale:       "en",
				Translations: cli.Translations{"runtime": "translated runtime"},
			}},
		},
	}
	app := clitest.Compile(t, definition)
	policy := clitest.LocalizationPolicy{
		RequireCompleteLocales: []cli.Locale{"en-US", "en"},
		RuntimeSources:         []string{"runtime"},
	}
	clitest.RequireLocalization(t, app, policy)
}

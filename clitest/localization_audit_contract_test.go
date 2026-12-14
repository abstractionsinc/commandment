package clitest_test

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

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

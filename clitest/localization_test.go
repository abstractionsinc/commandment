package clitest_test

import (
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

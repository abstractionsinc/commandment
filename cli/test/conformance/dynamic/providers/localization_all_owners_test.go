package conformance

import (
	"context"
	"strings"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestSourcePresentationBypassRetainsApplicationFrameworkAndProviderOwnerText(t *testing.T) { //nolint:tparallel // Subtests share mutable capture/counter state; parallel execution would race.
	t.Parallel()
	calls := 0
	var page cli.HelpPage
	definition := cli.Definition[struct{}]{
		Name:        "tool",
		Description: cli.Description{Short: "application source"},
		Localization: cli.Localization{DefaultLocale: "de", Bundles: []cli.TranslationBundle{{
			Locale: "fr", Translations: cli.Translations{"application source": "application cible"},
		}}},
		FrameworkTranslations: []cli.TranslationBundle{{Locale: "fr", Translations: cli.Translations{"Usage": "CADRE FR"}}},
		Help: cli.HelpConfig{Renderer: func(_ context.Context, got cli.HelpPage, _ cli.TextFormat) (string, error) {
			page = got
			return "help", nil
		}},
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[struct{}]) error {
				calls++
				batch.Localization(cli.Localization{DefaultLocale: "es", Bundles: []cli.TranslationBundle{{
					Locale: "fr", Translations: cli.Translations{"provider source": "fournisseur cible"},
				}}})
				batch.Command(cli.Command[struct{}]{Name: "remote", Description: cli.Description{Short: "provider source"}})
				return nil
			})
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct { //nolint:paralleltest // Subtests share mutable capture/counter state; parallel execution would race.
		locale, effective    cli.Locale
		app, provider, label string
	}{
		{"fr", "fr", "application cible", "fournisseur cible", "CADRE FR"},
		{"C", "C", "application source", "provider source", "Usage"},
		{"POSIX", "C", "application source", "provider source", "Usage"},
	} {
		t.Run(string(tt.locale), func(t *testing.T) {
			before := calls
			clitest.Inspect(t.Context(), app, cli.InspectionRequest{Args: []string{"remote"}, Locale: tt.locale}).Require(t,
				clitest.InspectionReady(), clitest.EffectiveLocale(tt.effective),
				clitest.RootCommand().PresentedDescription(cli.Description{Short: tt.app}),
				clitest.Command("remote").PresentedDescription(cli.Description{Short: tt.provider}),
			)
			if calls != before+1 {
				t.Fatalf("Inspect provider calls=%d want=%d", calls, before+1)
			}
			var output strings.Builder
			request := cli.RunRequest{Args: []string{"remote", "--help"}, Locale: tt.locale, Stdout: &output}
			if err := app.Run(t.Context(), request); err != nil {
				t.Fatal(err)
			}
			if calls != before+2 {
				t.Fatalf("Help provider calls=%d want=%d", calls, before+2)
			}
			if page.Locale != tt.effective || page.Labels.Usage != tt.label || page.Description.Short != tt.provider || output.String() != "help" {
				t.Fatalf("Help source separation locale=%q label=%q short=%q output=%q", page.Locale, page.Labels.Usage, page.Description.Short, output.String())
			}
		})
	}
}

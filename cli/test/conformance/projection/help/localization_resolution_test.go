package conformance

import (
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestLocalizationResolutionUsesStructuralParentsAndStopsAtOwnerSource(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name      string
		source    cli.Locale
		bundles   []cli.TranslationBundle
		selected  cli.Locale
		effective cli.Locale
		want      string
	}{
		{
			name:   "region falls back to its language not a sibling region",
			source: "en", selected: "fr-CA", effective: "fr-CA", want: "fr language",
			bundles: []cli.TranslationBundle{
				{Locale: "fr-FR", Translations: cli.Translations{"word": "wrong sibling"}},
				{Locale: "fr", Translations: cli.Translations{"word": "fr language"}},
			},
		},
		{
			name:   "region does not search another region when parent is absent",
			source: "en", selected: "pt-AO", effective: "pt-AO", want: "word",
			bundles: []cli.TranslationBundle{
				{Locale: "pt-BR", Translations: cli.Translations{"word": "wrong sibling"}},
			},
		},
		{
			name:   "source locale stops lookup before a less specific target bundle",
			source: "en-US", selected: "en-US-x-private", effective: "en-US-x-private", want: "word",
			bundles: []cli.TranslationBundle{
				{Locale: "en", Translations: cli.Translations{"word": "wrong general target"}},
			},
		},
		{
			name:   "irrelevant extension does not change lookup parent chain",
			source: "en", selected: "fr-CA-u-ca-gregory", effective: "fr-CA-u-ca-gregory", want: "fr language",
			bundles: []cli.TranslationBundle{
				{Locale: "fr", Translations: cli.Translations{"word": "fr language"}},
				{Locale: "fr-FR", Translations: cli.Translations{"word": "wrong sibling"}},
			},
		},
		{
			name:   "exact empty target translation stops parent and source fallback",
			source: "en", selected: "fr-CA", effective: "fr-CA", want: "",
			bundles: []cli.TranslationBundle{
				{Locale: "fr-CA", Translations: cli.Translations{"word": ""}},
				{Locale: "fr", Translations: cli.Translations{"word": "wrong parent"}},
			},
		},
		{
			name:   "C bypasses all installed translation bundles",
			source: "en", selected: "C", effective: "C", want: "word",
			bundles: []cli.TranslationBundle{
				{Locale: "fr", Translations: cli.Translations{"word": "wrong foreign"}},
			},
		},
		{
			name:   "POSIX selects C source presentation",
			source: "en", selected: "POSIX", effective: "C", want: "word",
			bundles: []cli.TranslationBundle{
				{Locale: "fr", Translations: cli.Translations{"word": "wrong foreign"}},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			definition := cli.Definition[struct{}]{
				Name:         "tool",
				Description:  cli.Description{Short: "word"},
				Localization: cli.Localization{DefaultLocale: tt.source, Bundles: tt.bundles},
			}
			app, err := cli.Compile(definition)
			if err != nil {
				t.Fatalf("Compile: %v", err)
			}
			clitest.Inspect(t.Context(), app, cli.InspectionRequest{Locale: tt.selected}).Require(t,
				clitest.InspectionReady(),
				clitest.EffectiveLocale(tt.effective),
				clitest.RootCommand().PresentedDescription(cli.Description{Short: tt.want}),
			)
			clitest.Reference(app, cli.ReferenceOptions{Locale: tt.selected}).Require(t,
				clitest.EffectiveLocale(tt.effective),
				clitest.RootCommand().PresentedDescription(cli.Description{Short: tt.want}),
			)
		})
	}
}

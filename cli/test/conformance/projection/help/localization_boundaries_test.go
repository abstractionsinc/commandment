package conformance

import (
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

// The application must not retain any caller-owned slice or map aliases after Compile.
func TestLocalizationBundleSliceAndLocaleMetadataAreDetachedAfterCompile(t *testing.T) {
	t.Parallel()
	translations := cli.Translations{"word": "old target"}
	bundles := []cli.TranslationBundle{{Locale: "fr", Translations: translations}}
	definition := cli.Definition[struct{}]{
		Name:         "tool",
		Description:  cli.Description{Short: "word"},
		Localization: cli.Localization{DefaultLocale: "en", Bundles: bundles},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatal(err)
	}
	bundles[0] = cli.TranslationBundle{Locale: "de", Translations: cli.Translations{"word": "new target"}}
	translations["word"] = "mutated original"
	clitest.Schema(app).Require(t, clitest.LocalizationExactly(cli.Localization{
		DefaultLocale: "en", Bundles: []cli.TranslationBundle{{
			Locale: "fr", Translations: cli.Translations{"word": "old target"},
		}},
	}))
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{Locale: "fr"}).Require(t,
		clitest.InspectionReady(), clitest.RootCommand().PresentedDescription(cli.Description{Short: "old target"}),
	)
	clitest.Reference(app, cli.ReferenceOptions{Locale: "fr"}).Require(t,
		clitest.RootCommand().PresentedDescription(cli.Description{Short: "old target"}),
	)
}

func TestInvalidStoredLocaleCategoriesRejectIndependentOfSourceOrBundle(t *testing.T) {
	t.Parallel()
	invalid := []struct {
		name   string
		locale cli.Locale
	}{
		{"C directive", "C"},
		{"POSIX directive", "POSIX"},
		{"private use only", "x-private"},
		{"underscore", "fr_FR"},
		{"encoding suffix", "fr.UTF-8"},
		{"leading whitespace", " fr"},
		{"trailing whitespace", "fr "},
		{"preference extension", "fr-u-ca-gregory"},
	}
	for _, tt := range invalid {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			for _, side := range []string{"source", "target"} {
				t.Run(side, func(t *testing.T) {
					t.Parallel()
					cfg := cli.Localization{DefaultLocale: "en"}
					if side == "source" {
						cfg.DefaultLocale = tt.locale
					} else {
						cfg.Bundles = []cli.TranslationBundle{{Locale: tt.locale, Translations: cli.Translations{"word": "target"}}}
					}
					definition := cli.Definition[struct{}]{Name: "tool", Localization: cfg}
					_, err := cli.Compile(definition)
					clitest.Diagnostics(err).Require(t, clitest.Diagnostic(cli.DiagnosticInvalidDeclaration).Present())
				})
			}
		})
	}
}

func TestVariantRegionScriptResolutionUsesNearestStructuralAncestor(t *testing.T) {
	t.Parallel()
	bundles := []cli.TranslationBundle{
		{Locale: "zh", Translations: cli.Translations{"word": "language"}},
		{Locale: "zh-Hant", Translations: cli.Translations{"word": "script"}},
		{Locale: "zh-Hant-TW", Translations: cli.Translations{"word": "region"}},
		{Locale: "zh-Hant-TW-variant1", Translations: cli.Translations{"word": "first variant"}},
	}
	definition := cli.Definition[struct{}]{
		Name: "tool", Description: cli.Description{Short: "word"},
		Localization: cli.Localization{DefaultLocale: "en", Bundles: bundles},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		locale cli.Locale
		want   string
	}{
		{"zh-Hant-TW-variant1-variant2", "first variant"},
		{"zh-Hant-TW-variant3", "region"},
		{"zh-Hant-HK", "script"},
		{"zh-Hans-HK", "language"},
	}
	for _, tt := range cases {
		t.Run(string(tt.locale), func(t *testing.T) {
			t.Parallel()
			want := cli.Description{Short: tt.want}
			clitest.Inspect(t.Context(), app, cli.InspectionRequest{Locale: tt.locale}).Require(t,
				clitest.InspectionReady(), clitest.EffectiveLocale(tt.locale), clitest.RootCommand().PresentedDescription(want))
			clitest.Reference(app, cli.ReferenceOptions{Locale: tt.locale}).Require(t,
				clitest.EffectiveLocale(tt.locale), clitest.RootCommand().PresentedDescription(want))
		})
	}
}

func TestUntranslatedLongDescriptionDoesNotSubstituteTranslatedShort(t *testing.T) {
	t.Parallel()
	definition := cli.Definition[struct{}]{
		Name:        "tool",
		Description: cli.Description{Short: "short source", Long: "long source"},
		Localization: cli.Localization{DefaultLocale: "en", Bundles: []cli.TranslationBundle{{
			Locale: "fr", Translations: cli.Translations{"short source": "court"},
		}}},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatal(err)
	}
	want := cli.Description{Short: "court", Long: "long source"}
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{Locale: "fr"}).Require(t,
		clitest.InspectionReady(), clitest.RootCommand().PresentedDescription(want))
	clitest.Reference(app, cli.ReferenceOptions{Locale: "fr"}).Require(t,
		clitest.RootCommand().PresentedDescription(want))
}

func TestSameSourceStringResolvesAcrossIndependentDescriptionAndExampleSlots(t *testing.T) {
	t.Parallel()
	original := cli.Description{Short: "shared"}
	originalExample := cli.Example{Description: "shared", CommandLine: "tool"}
	definition := cli.Definition[struct{}]{
		Name: "tool", Description: original,
		Examples: []cli.Example{originalExample},
		Localization: cli.Localization{DefaultLocale: "en", Bundles: []cli.TranslationBundle{{
			Locale: "fr", Translations: cli.Translations{"shared": "commun"},
		}}},
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			root.Subcommands.Command(cli.Command[struct{}]{Name: "child", Description: cli.Description{Short: "shared"}})
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatal(err)
	}
	clitest.Schema(app).Require(t,
		clitest.RootCommand().SourceDescription(original),
		clitest.RootCommand().SourceExamplesExactly(originalExample),
		clitest.Command("child").SourceDescription(original),
	)
	present := cli.Description{Short: "commun"}
	translatedExample := cli.Example{Description: "commun", CommandLine: "tool"}
	clitest.Reference(app, cli.ReferenceOptions{Locale: "fr"}).Require(t,
		clitest.RootCommand().PresentedDescription(present),
		clitest.RootCommand().PresentedExamplesExactly(translatedExample),
		clitest.Command("child").PresentedDescription(present),
	)
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{Locale: "fr"}).Require(t,
		clitest.InspectionReady(),
		clitest.RootCommand().PresentedDescription(present),
		clitest.RootCommand().PresentedExamplesExactly(translatedExample),
		clitest.Command("child").PresentedDescription(present),
	)
}

func TestLocaleCanonicalizationDoesNotRewriteCallerBundleLocaleOrSource(t *testing.T) {
	t.Parallel()
	source := cli.Locale("en-us")
	bundles := []cli.TranslationBundle{{Locale: "fr-fr", Translations: cli.Translations{"word": "target"}}}
	cfg := cli.Localization{DefaultLocale: source, Bundles: bundles}
	definition := cli.Definition[struct{}]{Name: "tool", Description: cli.Description{Short: "word"}, Localization: cfg}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.DefaultLocale != "en-us" || cfg.Bundles[0].Locale != "fr-fr" || bundles[0].Locale != "fr-fr" || source != "en-us" {
		t.Fatalf("Compile rewrote caller locale source=%q cfg=%#v", source, cfg)
	}
	clitest.Schema(app).Require(t, clitest.LocalizationExactly(cli.Localization{DefaultLocale: "en-US", Bundles: []cli.TranslationBundle{{Locale: "fr-FR", Translations: cli.Translations{"word": "target"}}}}))
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{Locale: "fr-FR"}).Require(t,
		clitest.InspectionReady(), clitest.EffectiveLocale("fr-FR"), clitest.RootCommand().PresentedDescription(cli.Description{Short: "target"}))
	clitest.Reference(app, cli.ReferenceOptions{Locale: "fr-FR"}).Require(t,
		clitest.EffectiveLocale("fr-FR"), clitest.RootCommand().PresentedDescription(cli.Description{Short: "target"}))
}

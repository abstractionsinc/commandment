package conformance

import (
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestDisjointCanonicalLocaleFragmentsComposeIndependentSourceKeys(t *testing.T) {
	t.Parallel()
	for _, reverse := range []bool{false, true} {
		name := "original order"
		if reverse {
			name = "reverse order"
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			bundles := []cli.TranslationBundle{
				{Locale: "fr", Translations: cli.Translations{"short source": "{placeholder} %s"}},
				{Locale: "FR", Translations: cli.Translations{"long source": "longue"}},
			}
			if reverse {
				bundles[0], bundles[1] = bundles[1], bundles[0]
			}
			definition := cli.Definition[struct{}]{
				Name:         "tool",
				Description:  cli.Description{Short: "short source", Long: "long source"},
				Localization: cli.Localization{DefaultLocale: "en", Bundles: bundles},
			}
			app, err := cli.Compile(definition)
			if err != nil {
				t.Fatalf("disjoint equal locale bundles rejected: %v", err)
			}
			want := cli.Description{Short: "{placeholder} %s", Long: "longue"}
			clitest.Inspect(t.Context(), app, cli.InspectionRequest{Locale: "fr-CA"}).Require(t,
				clitest.InspectionReady(), clitest.RootCommand().PresentedDescription(want),
			)
			clitest.Reference(app, cli.ReferenceOptions{Locale: "fr-CA"}).Require(t,
				clitest.RootCommand().PresentedDescription(want),
			)
		})
	}
}

func TestDuplicateCanonicalLocaleKeyRejectsEvenIdenticalTranslations(t *testing.T) {
	t.Parallel()
	definition := cli.Definition[struct{}]{
		Name: "tool",
		Localization: cli.Localization{DefaultLocale: "en", Bundles: []cli.TranslationBundle{
			{Locale: "fr", Translations: cli.Translations{"word": "same"}},
			{Locale: "FR", Translations: cli.Translations{"word": "same"}},
		}},
	}
	_, err := cli.Compile(definition)
	clitest.Diagnostics(err).Require(t, clitest.Diagnostic(cli.DiagnosticInvalidDeclaration).Present())
}

func TestLocalizationSourceKeyDoesNotTrimCaseFoldOrUnicodeNormalize(t *testing.T) {
	t.Parallel()
	definition := cli.Definition[struct{}]{
		Name:        "tool",
		Description: cli.Description{Short: " Word", Long: "cafe\u0301"},
		Localization: cli.Localization{DefaultLocale: "en", Bundles: []cli.TranslationBundle{{
			Locale: "fr", Translations: cli.Translations{
				"Word": "wrong trimmed", " word": "wrong case", " Word": "exact target",
				"café": "wrong normalized",
			},
		}}},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	want := cli.Description{Short: "exact target", Long: "cafe\u0301"}
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{Locale: "fr"}).Require(t,
		clitest.InspectionReady(), clitest.RootCommand().PresentedDescription(want))
	clitest.Reference(app, cli.ReferenceOptions{Locale: "fr"}).Require(t,
		clitest.RootCommand().PresentedDescription(want))
}

func TestInvalidReferenceLocaleRejectsInsteadOfUsingValidDefault(t *testing.T) {
	t.Parallel()
	definition := cli.Definition[struct{}]{
		Name: "tool", Description: cli.Description{Short: "word"},
		Localization: cli.Localization{DefaultLocale: "en"},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatal(err)
	}
	_, err = app.Reference(cli.ReferenceOptions{Locale: "not_a_locale"})
	if err == nil {
		t.Fatal("invalid reference locale silently fell back")
	}
	clitest.Reference(app, cli.ReferenceOptions{}).Require(t,
		clitest.EffectiveLocale("en"), clitest.RootCommand().PresentedDescription(cli.Description{Short: "word"}),
	)
}

func TestCAndPOSIXOverrideResolvedSelectorWithoutTranslationFallback(t *testing.T) {
	t.Parallel()
	type config struct{ Locale string }
	definition := cli.Definition[config]{
		Name: "tool", Description: cli.Description{Short: "source text"},
		Localization: cli.Localization{DefaultLocale: "en", Bundles: []cli.TranslationBundle{{
			Locale: "fr", Translations: cli.Translations{"source text": "traduction"},
		}}},
		Declare: func(root *cli.CommandBuilder[config]) {
			selected := root.Values.String(&root.Config.Locale)
			root.Flags.ValueFor(selected).LocaleSelector().Occurrences(cli.Count.Optional()).Long("locale")
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatal(err)
	}
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{Args: []string{"--locale", "fr"}}).Require(t,
		clitest.InspectionReady(), clitest.EffectiveLocale("fr"),
		clitest.RootCommand().PresentedDescription(cli.Description{Short: "traduction"}),
	)
	for _, directive := range []cli.Locale{"C", "POSIX"} {
		t.Run(string(directive), func(t *testing.T) {
			t.Parallel()
			clitest.Inspect(t.Context(), app, cli.InspectionRequest{
				Args: []string{"--locale", "fr"}, Locale: directive,
			}).Require(t, clitest.InspectionReady(), clitest.EffectiveLocale("C"),
				clitest.RootCommand().PresentedDescription(cli.Description{Short: "source text"}),
			)
		})
	}
}

func TestEmptyTranslationSourceKeyIsInvalidEvenWithNonemptyTarget(t *testing.T) {
	t.Parallel()
	definition := cli.Definition[struct{}]{
		Name: "tool", Localization: cli.Localization{DefaultLocale: "en", Bundles: []cli.TranslationBundle{{
			Locale: "fr", Translations: cli.Translations{"": "invisible target"},
		}}},
	}
	_, err := cli.Compile(definition)
	clitest.Diagnostics(err).Require(t, clitest.Diagnostic(cli.DiagnosticInvalidDeclaration).Present())
}

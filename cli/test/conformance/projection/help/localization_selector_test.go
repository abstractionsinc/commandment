package conformance

import (
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestReferenceResolvesOptionLocaleWithoutEvaluatingInvocationSelector(t *testing.T) {
	t.Parallel()
	type config struct{ Locale string }
	definition := cli.Definition[config]{
		Name:        "tool",
		Description: cli.Description{Short: "word"},
		Localization: cli.Localization{DefaultLocale: "en", Bundles: []cli.TranslationBundle{
			{Locale: "fr", Translations: cli.Translations{"word": "fr target"}},
			{Locale: "de", Translations: cli.Translations{"word": "de target"}},
		}},
		Declare: func(root *cli.CommandBuilder[config]) {
			loc := root.Values.String(&root.Config.Locale)
			root.Flags.ValueFor(loc).LocaleSelector().Occurrences(cli.Count.Optional()).Long("locale")
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatal(err)
	}
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{Args: []string{"--locale", "de"}}).Require(t,
		clitest.InspectionReady(), clitest.EffectiveLocale("de"), clitest.RootCommand().PresentedDescription(cli.Description{Short: "de target"}))
	clitest.Reference(app, cli.ReferenceOptions{Locale: "fr"}).Require(t,
		clitest.EffectiveLocale("fr"), clitest.RootCommand().PresentedDescription(cli.Description{Short: "fr target"}))
	clitest.Reference(app, cli.ReferenceOptions{}).Require(t,
		clitest.EffectiveLocale("en"), clitest.RootCommand().PresentedDescription(cli.Description{Short: "word"}))
}

func TestReferenceIgnoresInvocationLocaleSelectorStaticDefault(t *testing.T) {
	t.Parallel()
	type config struct{ Locale string }
	definition := cli.Definition[config]{
		Name:        "tool",
		Description: cli.Description{Short: "word"},
		Localization: cli.Localization{DefaultLocale: "en", Bundles: []cli.TranslationBundle{
			{Locale: "fr", Translations: cli.Translations{"word": "french"}},
			{Locale: "de", Translations: cli.Translations{"word": "german"}},
		}},
		Declare: func(root *cli.CommandBuilder[config]) {
			locale := root.Values.String(&root.Config.Locale)
			root.Values.Default(locale, "de")
			root.Flags.ValueFor(locale).LocaleSelector().Occurrences(cli.Count.Optional()).Long("locale")
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatal(err)
	}
	clitest.Reference(app, cli.ReferenceOptions{Locale: "fr"}).Require(t,
		clitest.EffectiveLocale("fr"), clitest.RootCommand().PresentedDescription(cli.Description{Short: "french"}))
	clitest.Reference(app, cli.ReferenceOptions{}).Require(t,
		clitest.EffectiveLocale("en"), clitest.RootCommand().PresentedDescription(cli.Description{Short: "word"}))
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{}).Require(t,
		clitest.InspectionReady(), clitest.EffectiveLocale("de"), clitest.RootCommand().PresentedDescription(cli.Description{Short: "german"}))
}

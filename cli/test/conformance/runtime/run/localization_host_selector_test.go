package conformance

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestHostLocaleOverridesPresentationWithoutRewritingSelectedDestination(t *testing.T) {
	t.Parallel()
	type config struct {
		Selector  string
		Effective cli.Locale
	}
	runs := 0
	definition := cli.Definition[config]{
		Name:        "tool",
		Description: cli.Description{Short: "source"},
		Localization: cli.Localization{DefaultLocale: "en", Bundles: []cli.TranslationBundle{{
			Locale: "fr", Translations: cli.Translations{"source": "french"},
		}}},
		Declare: func(root *cli.CommandBuilder[config]) {
			selected := root.Values.String(&root.Config.Selector)
			root.Flags.ValueFor(selected).LocaleSelector().Occurrences(cli.Count.Optional()).Long("locale")
			root.Access.Locale(&root.Config.Effective)
		},
		Run: func(_ context.Context, cfg *config) error {
			runs++
			if cfg.Effective != "en" || cfg.Selector != "fr" {
				t.Errorf("Run got host effective=%q and selected destination=%q, want en/fr", cfg.Effective, cfg.Selector)
			}
			return nil
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatal(err)
	}
	request := cli.RunRequest{Args: []string{"--locale", "fr"}, Locale: "en"}
	if err := app.Run(t.Context(), request); err != nil {
		t.Fatal(err)
	}
	if runs != 1 {
		t.Fatalf("Run calls=%d, want 1", runs)
	}
	selectedValue := clitest.RootCommand().Flag("--locale").Value()
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{Args: request.Args, Locale: "en"}).Require(t,
		clitest.InspectionReady(), clitest.EffectiveLocale("en"),
		selectedValue.Text("fr"), clitest.RootCommand().PresentedDescription(cli.Description{Short: "source"}))
}

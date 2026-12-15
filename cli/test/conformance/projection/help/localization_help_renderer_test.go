package conformance

import (
	"context"
	"strings"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
)

func TestCustomHelpRendererReceivesAlreadyResolvedEmptyTarget(t *testing.T) {
	t.Parallel()
	calls := 0
	var observed cli.HelpPage
	definition := cli.Definition[struct{}]{
		Name:        "tool",
		Description: cli.Description{Short: "word"},
		Localization: cli.Localization{DefaultLocale: "en", Bundles: []cli.TranslationBundle{
			{Locale: "fr", Translations: cli.Translations{"word": ""}},
		}},
		Help: cli.HelpConfig{Renderer: func(_ context.Context, page cli.HelpPage, _ cli.TextFormat) (string, error) {
			calls++
			observed = page
			return "renderer output", nil
		}},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatal(err)
	}
	var stdout strings.Builder
	request := cli.RunRequest{Args: []string{"--help"}, Locale: "fr", Stdout: &stdout}
	if err := app.Run(t.Context(), request); err != nil {
		t.Fatal(err)
	}
	if calls != 1 || observed.Locale != "fr" || observed.Description.Short != "" || stdout.String() != "renderer output" {
		t.Fatalf("renderer got count=%d locale=%q resolved short=%q output=%q", calls, observed.Locale, observed.Description.Short, stdout.String())
	}
}

type helpRendererContextKey struct{}

// The custom renderer receives the original caller context, a fully resolved
// HelpPage, and the effective writer-derived TextFormat. It is not given a
// hidden semantic context channel.
func TestCustomHelpRendererReceivesOriginalContextResolvedPageAndEffectiveFormat(t *testing.T) {
	t.Parallel()
	ctx := context.WithValue(t.Context(), helpRendererContextKey{}, "caller-context-identity")
	var gotContext context.Context
	var gotPage cli.HelpPage
	var gotFormat cli.TextFormat
	calls := 0
	definition := cli.Definition[struct{}]{
		Name:        "tool",
		Description: cli.Description{Short: "source description"},
		Localization: cli.Localization{
			DefaultLocale: "en",
			Bundles: []cli.TranslationBundle{{
				Locale:       "fr",
				Translations: cli.Translations{"source description": "description traduite"},
			}},
		},
		FrameworkTranslations: []cli.TranslationBundle{{
			Locale:       "fr",
			Translations: cli.Translations{"Usage": "UTILISATION"},
		}},
		Help: cli.HelpConfig{Renderer: func(rendererContext context.Context, page cli.HelpPage, format cli.TextFormat) (string, error) {
			calls++
			gotContext = rendererContext //nolint:fatcontext // The renderer contract explicitly hands the caller context to the callback.
			gotPage = page
			gotFormat = format
			return "renderer output", nil
		}},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatal(err)
	}
	var stdout strings.Builder
	request := cli.RunRequest{Args: []string{"--help"}, Locale: "fr", Stdout: &stdout}
	if err := app.Run(ctx, request); err != nil {
		t.Fatal(err)
	}
	if calls != 1 {
		t.Fatalf("renderer calls = %d, want 1", calls)
	}
	if gotContext != ctx || gotContext.Value(helpRendererContextKey{}) != "caller-context-identity" {
		t.Fatalf("renderer context = %#v, want original caller context identity", gotContext)
	}
	if gotPage.Kind != cli.HelpPageApplication || gotPage.Locale != "fr" ||
		gotPage.ApplicationName != "tool" ||
		gotPage.Description.Short != "description traduite" ||
		gotPage.Labels.Usage != "UTILISATION" {
		t.Fatalf("renderer page = %#v, want fully resolved localized HelpPage", gotPage)
	}
	if gotFormat.Width != 80 || gotFormat.ANSI {
		t.Fatalf("renderer format = %#v, want nonterminal effective width 80 and no ANSI", gotFormat)
	}
	if stdout.String() != "renderer output" {
		t.Fatalf("help output = %q", stdout.String())
	}
}

// A custom renderer receives already-localized labels, never raw translation
// keys, and its per-publication captures preserve locale/label pairing order.
func TestCustomHelpRendererReceivesLocalizedLabelsRatherThanTranslationKeys(t *testing.T) {
	t.Parallel()
	type capture struct {
		locale   cli.Locale
		usage    string
		commands string
		short    string
	}
	var captures []capture
	definition := cli.Definition[struct{}]{
		Name:        "tool",
		Description: cli.Description{Short: "source phrase"},
		Localization: cli.Localization{
			DefaultLocale: "en",
			Bundles: []cli.TranslationBundle{{
				Locale:       "fr",
				Translations: cli.Translations{"source phrase": "phrase traduite"},
			}},
		},
		FrameworkTranslations: []cli.TranslationBundle{{
			Locale: "fr",
			Translations: cli.Translations{
				"Usage":    "UTILISATION",
				"Commands": "COMMANDES", //nolint:misspell // Deliberate French translation fixture.
			},
		}},
		Help: cli.HelpConfig{Renderer: func(_ context.Context, page cli.HelpPage, _ cli.TextFormat) (string, error) {
			captures = append(captures, capture{
				locale:   page.Locale,
				usage:    page.Labels.Usage,
				commands: page.Labels.Commands,
				short:    page.Description.Short,
			})
			return "page " + string(page.Locale), nil
		}},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatal(err)
	}
	for _, locale := range []cli.Locale{"fr", "C"} {
		var stdout strings.Builder
		request := cli.RunRequest{Args: []string{"--help"}, Locale: locale, Stdout: &stdout}
		if err := app.Run(t.Context(), request); err != nil {
			t.Fatalf("locale %q: %v", locale, err)
		}
		if stdout.String() != "page "+string(locale) {
			t.Fatalf("locale %q output = %q", locale, stdout.String())
		}
	}
	if len(captures) != 2 || captures[0].locale != "fr" || captures[1].locale != "C" {
		t.Fatalf("renderer capture order = %#v, want fr then C", captures)
	}
	fr := captures[0]
	if fr.usage != "UTILISATION" || fr.commands != "COMMANDES" || fr.short != "phrase traduite" { //nolint:misspell // Deliberate French translation fixture.
		t.Fatalf("fr labels/short = %#v, want resolved translations", fr)
	}
	if fr.usage == "Usage" || fr.commands == "Commands" {
		t.Fatalf("renderer received raw translation keys: %#v", fr)
	}
	source := captures[1]
	if source.usage != "Usage" || source.commands != "Commands" || source.short != "source phrase" {
		t.Fatalf("source-locale labels/short = %#v, want canonical source text", source)
	}
}

func TestFrameworkTranslationSourceDoesNotInheritApplicationDefaultLocale(t *testing.T) {
	t.Parallel()
	definition := cli.Definition[struct{}]{
		Name:        "tool",
		Description: cli.Description{Short: "deutsch source"},
		Localization: cli.Localization{DefaultLocale: "de", Bundles: []cli.TranslationBundle{{
			Locale: "fr", Translations: cli.Translations{"deutsch source": "application francais"},
		}}},
		FrameworkTranslations: []cli.TranslationBundle{{
			Locale: "fr", Translations: cli.Translations{"Usage": "CADRE FR"},
		}},
		Help: cli.HelpConfig{Renderer: func(_ context.Context, page cli.HelpPage, _ cli.TextFormat) (string, error) {
			switch page.Locale {
			case "fr":
				if page.Labels.Usage != "CADRE FR" || page.Description.Short != "application francais" {
					t.Errorf("fr page source separation: usage=%q short=%q", page.Labels.Usage, page.Description.Short)
				}
			case "C":
				if page.Labels.Usage != "Usage" || page.Description.Short != "deutsch source" {
					t.Errorf("C page source bypass: usage=%q short=%q", page.Labels.Usage, page.Description.Short)
				}
			default:
				t.Errorf("unexpected selected locale %q", page.Locale)
			}
			return "page", nil
		}},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatal(err)
	}
	for _, locale := range []cli.Locale{"fr", "C", "POSIX"} {
		t.Run(string(locale), func(t *testing.T) {
			t.Parallel()
			var stdout strings.Builder
			request := cli.RunRequest{Args: []string{"--help"}, Locale: locale, Stdout: &stdout}
			if err := app.Run(t.Context(), request); err != nil {
				t.Fatal(err)
			}
			if stdout.String() != "page" {
				t.Fatalf("help output=%q", stdout.String())
			}
		})
	}
}

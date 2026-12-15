package conformance

import (
	"context"
	"strings"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
)

// The framework localization owner distinguishes a present empty translation
// from a missing translation. A renderer-time English fallback destroys it.
func TestHelpPreservesPresentEmptyFrameworkTranslation(t *testing.T) {
	t.Parallel()
	definition := cli.Definition[struct{}]{
		Name: "alienctl",
		FrameworkTranslations: []cli.TranslationBundle{{
			Locale: "fr",
			Translations: map[string]string{
				"Usage": "",
			},
		}},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatal(err)
	}
	var output strings.Builder
	if err := app.Run(context.Background(), cli.RunRequest{
		Args:   []string{"--help"},
		Locale: "fr",
		Stdout: &output,
	}); err != nil {
		t.Fatal(err)
	}
	text := output.String()
	if strings.Contains(text, "Usage:") || !strings.Contains(text, ":\n") {
		t.Fatalf("present empty framework label was replaced: %q", text)
	}
}

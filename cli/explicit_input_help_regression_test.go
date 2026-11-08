package cli

import (
	"context"
	"errors"
	"strings"
	"testing"
)

// The framework localization owner distinguishes a present empty translation
// from a missing translation. A renderer-time English fallback destroys it.
func TestHelpPreservesPresentEmptyFrameworkTranslation(t *testing.T) {
	t.Parallel()
	definition := Definition[struct{}]{
		Name: "alienctl",
		FrameworkTranslations: []TranslationBundle{{
			Locale: "fr",
			Translations: map[string]string{
				"Usage": "",
			},
		}},
	}
	app, err := Compile(definition)
	if err != nil {
		t.Fatal(err)
	}
	var output strings.Builder
	if err := app.Run(context.Background(), RunRequest{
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

// Cancellation is propagated as a failure with its originating cause, not
// flattened to the generic context cancellation classification.
func TestRenderCancellationRetainsCustomCause(t *testing.T) {
	t.Parallel()
	cause := errors.New("renderer cancellation cause")
	ctx, cancel := context.WithCancelCause(context.Background())
	cancel(cause)
	page := HelpPage{}
	for name, renderPage := range map[string]func() error{
		"document": func() error {
			_, err := render(ctx, document{
				Blocks: []block{{
					payload: paragraphBlock{},
				}},
			}, TextFormat{Width: fallbackWidth})
			return err
		},
		"default-help": func() error {
			_, err := renderDefaultHelp(ctx, page, TextFormat{}, 0)
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if err := renderPage(); !errors.Is(err, cause) {
				t.Fatalf("cancellation lost original cause: got %v; want %v", err, cause)
			}
		})
	}
}

// The built-in renderer uses the presentation choice belonging to this Help
// operation. Terminal width affects wrapping; a nonterminal writer must use
// the stable plain-text width, without a context-based presentation override.
func TestDefaultHelpPreservesWriterPresentationWidth(t *testing.T) {
	t.Parallel()
	description := Description{
		Long: "A highly descriptive command summary that contains enough ordinary words to wrap differently between a narrow terminal and a wide terminal without requiring any special formatting.",
	}
	page := HelpPage{
		Description: description,
	}
	config := DefaultHelpConfig{
		Sections: []HelpSection{HelpSectionOverview},
	}
	renderer := DefaultHelp(config)
	narrowFormat := TextFormat{
		Width: 29,
	}
	narrow, err := renderer(t.Context(), page, narrowFormat)
	if err != nil {
		t.Fatal(err)
	}
	wideFormat := TextFormat{
		Width: 100,
	}
	wide, err := renderer(t.Context(), page, wideFormat)
	if err != nil {
		t.Fatal(err)
	}
	if narrow == wide || len(strings.Split(narrow, "\n")) <= len(strings.Split(wide, "\n")) {
		t.Fatalf("width did not alter Help wrapping: narrow=%q wide=%q", narrow, wide)
	}
	for line := range strings.SplitSeq(strings.TrimSuffix(narrow, "\n"), "\n") {
		if displayWidth(line) > 29 {
			t.Fatalf("narrow Help line exceeds width: %q", line)
		}
	}
	zero, err := renderer(t.Context(), page, TextFormat{})
	if err != nil {
		t.Fatal(err)
	}
	negativeFormat := TextFormat{
		Width: -1,
	}
	negative, err := renderer(t.Context(), page, negativeFormat)
	if err != nil {
		t.Fatal(err)
	}
	plainFormat := TextFormat{
		Width: 80,
	}
	plain, err := renderer(t.Context(), page, plainFormat)
	if err != nil {
		t.Fatal(err)
	}
	if zero != plain || negative != plain {
		t.Fatalf("invalid format width did not use fallback")
	}
}

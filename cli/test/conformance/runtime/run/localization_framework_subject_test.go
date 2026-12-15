package conformance

import (
	"strings"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestFrameworkDiagnosticTranslationIsStableAcrossDistinctStructuredCommandSubjects(t *testing.T) {
	t.Parallel()
	definition := cli.Definition[struct{}]{
		Name: "tool",
		Help: cli.HelpConfig{Disabled: true},
		Localization: cli.Localization{DefaultLocale: "en", Bundles: []cli.TranslationBundle{{
			Locale: "fr", Translations: cli.Translations{"selected command is not runnable": "WRONG APP"},
		}}},
		FrameworkTranslations: []cli.TranslationBundle{{Locale: "fr", Translations: cli.Translations{
			"selected command is not runnable": "stable localized framework prose",
		}}},
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			root.Subcommands.Command(cli.Command[struct{}]{Name: "alpha"})
			root.Subcommands.Command(cli.Command[struct{}]{Name: "beta"})
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatal(err)
	}
	commandIDs := map[string]cli.CommandID{}
	for _, command := range app.Schema().Commands {
		commandIDs[command.Name] = command.ID
	}
	if commandIDs["alpha"] == 0 || commandIDs["beta"] == 0 || commandIDs["alpha"] == commandIDs["beta"] {
		t.Fatalf("schema command identities=%#v", commandIDs)
	}
	for _, name := range []string{"alpha", "beta"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			request := cli.RunRequest{Args: []string{name}, Locale: "fr"}
			err := app.Run(t.Context(), request)
			clitest.Diagnostics(err).Require(t, clitest.Diagnostic(cli.DiagnosticNotRunnableCommand).Present())
			report := cli.Diagnostics(err)
			if len(report.Diagnostics) != 1 || report.Diagnostics[0].Message != "stable localized framework prose" || report.Diagnostics[0].Command != commandIDs[name] {
				t.Fatalf("framework message/subject %s=%#v", name, report.Diagnostics)
			}
		})
	}
}

func TestDelayedFrameworkDiagnosticsRetainOriginalOperationLocalesAfterCallerMutation(t *testing.T) {
	t.Parallel()
	fr := cli.Translations{"selected command is not runnable": "texte français"}
	de := cli.Translations{"selected command is not runnable": "deutscher text"}
	definition := cli.Definition[struct{}]{
		Name: "tool", Help: cli.HelpConfig{Disabled: true},
		Localization:          cli.Localization{DefaultLocale: "en"},
		FrameworkTranslations: []cli.TranslationBundle{{Locale: "fr", Translations: fr}, {Locale: "de", Translations: de}},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatal(err)
	}
	frErr := app.Run(t.Context(), cli.RunRequest{Locale: "fr"})
	deErr := app.Run(t.Context(), cli.RunRequest{Locale: "de"})
	cErr := app.Run(t.Context(), cli.RunRequest{Locale: "C"})
	if frErr == nil || deErr == nil || cErr == nil {
		t.Fatalf("expected all nonrunnable errors fr=%v de=%v C=%v", frErr, deErr, cErr)
	}
	fr["selected command is not runnable"] = "MUTATED FR"
	de["selected command is not runnable"] = "MUTATED DE"
	check := func(label string, issue error, want string) {
		t.Helper()
		report := cli.Diagnostics(issue)
		if len(report.Diagnostics) != 1 || report.Diagnostics[0].Message != want {
			t.Fatalf("%s delayed diagnostics=%#v, want %q", label, report.Diagnostics, want)
		}
		var written strings.Builder
		if err := cli.WriteError(&written, issue); err != nil {
			t.Fatalf("%s WriteError=%v", label, err)
		}
		if got := written.String(); got != "tool: "+want+"\n" {
			t.Fatalf("%s delayed written=%q want %q", label, got, "tool: "+want+"\n")
		}
	}
	check("A fr after B and caller mutation", frErr, "texte français")
	check("B de after caller mutation", deErr, "deutscher text")
	check("C after caller mutation", cErr, "selected command is not runnable")
}

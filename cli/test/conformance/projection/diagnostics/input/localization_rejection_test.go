package conformance

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestInputRejectionErrorRemainsSourceWhileOperationDiagnosticLocalizes(t *testing.T) {
	t.Parallel()
	rejection := cli.Rejection.Message("dock-code", "source error", cli.Rejection.Hint("source hint"))
	if got := rejection.Error(); got != "source error" {
		t.Fatalf("rejection.Error()=%q", got)
	}
	app := localizedRejectionApp(t, rejection, "dock", "dock-code", cli.Translations{"source error": "erreur traduite", "source hint": "indice traduit"})
	request := cli.InspectionRequest{Locale: "fr", Args: []string{"ZZ"}}
	_, err := app.Inspect(t.Context(), request)
	clitest.Diagnostics(err).Require(t, clitest.Diagnostic(cli.DiagnosticInvalidValue).Present())
	report := cli.Diagnostics(err)
	if len(report.Diagnostics) != 1 || report.Diagnostics[0].Message != "erreur traduite" || report.Diagnostics[0].Hint != "indice traduit" {
		t.Fatalf("localized rejection diagnostic=%#v", report.Diagnostics)
	}
	if got := rejection.Error(); got != "source error" {
		t.Fatalf("rejection.Error() localized after operation: %q", got)
	}
}

func TestSensitiveRejectionBypassesEvenMatchingApplicationTargetTranslations(t *testing.T) {
	t.Parallel()
	rejection := cli.Rejection.Message("secret-code", "source private", cli.Rejection.Hint("private hint"), cli.Rejection.Sensitive())
	if got := rejection.Error(); got != "cli: input rejected" {
		t.Fatalf("sensitive Error()=%q", got)
	}
	app := localizedRejectionApp(t, rejection, "value", "private-token", cli.Translations{"source private": "TARGET PRIVATE", "private hint": "TARGET HINT"})
	request := cli.InspectionRequest{Locale: "fr", Args: []string{"secret input"}}
	_, err := app.Inspect(t.Context(), request)
	clitest.Diagnostics(err).Require(t, clitest.Diagnostic(cli.DiagnosticInvalidValue).Present())
	report := cli.Diagnostics(err)
	if len(report.Diagnostics) != 1 || !report.Diagnostics[0].Sensitive || report.Diagnostics[0].Message != "" || report.Diagnostics[0].Hint != "" {
		t.Fatalf("sensitive rejection diagnostic=%#v", report.Diagnostics)
	}
	output := fmt.Sprintf("%+v", err)
	for _, secret := range []string{"source private", "private hint", "TARGET PRIVATE", "TARGET HINT", "secret input"} {
		if strings.Contains(output, secret) {
			t.Fatalf("sensitive error leaked %q: %q", secret, output)
		}
	}
}

type localizedRejectionConfig struct{ Value string }

func localizedRejectionApp(t *testing.T, rejection error, argumentName, tokenName string, translations cli.Translations) cli.Application {
	t.Helper()
	definition := cli.Definition[localizedRejectionConfig]{
		Name: "tool",
		Localization: cli.Localization{DefaultLocale: "en", Bundles: []cli.TranslationBundle{{
			Locale: "fr", Translations: translations,
		}}},
		Declare: func(root *cli.CommandBuilder[localizedRejectionConfig]) {
			value := root.Values.String(&root.Config.Value)
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[localizedRejectionConfig]) {
				form.Tokens(value, argumentName, cli.TokenLanguage[string]{
					Name: tokenName, Count: cli.Count.Exactly(1),
					Parse:  func(context.Context, []string) (string, error) { return "", rejection },
					Format: func(value string) []string { return []string{value} },
				})
			})
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatal(err)
	}
	return app
}

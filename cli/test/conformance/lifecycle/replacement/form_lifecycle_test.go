package conformance

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
)

// The diagnostic describes the unavailable form as a whole unless a unique
// inactive term owns a narrower class. Mixed lifecycle classes cannot give the
// current form a removed or not-introduced identity by declaration order.
func TestUnavailableArgumentFormLifecycleClass(t *testing.T) {
	t.Parallel()
	removed := cli.ReleaseLifecycle{RemovedIn: "2.0.0"}
	future := cli.ReleaseLifecycle{IntroducedIn: "3.0.0"}
	current := cli.ReleaseLifecycle{}
	for _, tc := range []struct {
		name                string
		first, second, form cli.ReleaseLifecycle
		code                cli.DiagnosticCode
		term                bool
	}{
		{name: "removed then future", first: removed, second: future, code: cli.DiagnosticUnavailableArgument},
		{name: "future then removed", first: future, second: removed, code: cli.DiagnosticUnavailableArgument},
		{name: "both removed", first: removed, second: removed, code: cli.DiagnosticRemovedArgument},
		{name: "both future", first: future, second: future, code: cli.DiagnosticNotIntroducedArgument},
		{name: "one removed", first: removed, second: current, code: cli.DiagnosticRemovedArgument, term: true},
		{name: "one future", first: future, second: current, code: cli.DiagnosticNotIntroducedArgument, term: true},
		{name: "form removed", form: removed, first: current, second: future, code: cli.DiagnosticRemovedArgument},
		{name: "form future", form: future, first: removed, second: current, code: cli.DiagnosticNotIntroducedArgument},
		{name: "available", first: current, second: current},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			type config struct{ A, B string }
			runs := 0
			definition := cli.Definition[config]{
				Name: "tool", Release: cli.Release.SemVer("2.0.0"),
				Help: cli.HelpConfig{Disabled: true}, ShellCompletion: cli.ShellCompletion{Disabled: true},
				Declare: func(root *cli.CommandBuilder[config]) {
					root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
						form.String(&form.Config.A, "a").Release(tc.first)
						form.String(&form.Config.B, "b").Release(tc.second)
					}).Release(tc.form)
				},
				Run: func(_ context.Context, c *config) error {
					runs++
					if *c != (config{A: "one", B: "two"}) {
						t.Errorf("configuration=%+v", *c)
					}
					return nil
				},
			}
			app, err := cli.Compile(definition)
			if err != nil {
				t.Fatal(err)
			}
			schema := app.Schema()
			forms := schema.Commands[schema.Root].ArgumentForms
			if len(forms) != 1 {
				t.Fatalf("forms=%v", forms)
			}
			form := schema.ArgumentForms[forms[0]]
			want := cli.DeclarationIdentity{Kind: cli.DeclarationKindArgumentForm, ArgumentForm: form.ID}
			if tc.term {
				want = cli.DeclarationIdentity{Kind: cli.DeclarationKindArgumentTerm, ArgumentTerm: form.Terms[0]}
			}
			args := []string{"one", "two"}
			request := cli.InspectionRequest{Args: args, Limits: cli.AnalysisLimits{Diagnostics: 1}}
			result, inspectErr := app.Inspect(t.Context(), request)
			runRequest := cli.RunRequest{Args: args, Limits: cli.AnalysisLimits{Diagnostics: 1}}
			runErr := app.Run(t.Context(), runRequest)
			inspectReport, runReport := cli.Diagnostics(inspectErr), cli.Diagnostics(runErr)
			if tc.code == "" {
				if inspectErr != nil || runErr != nil || runs != 1 || len(result.Diagnostics) != 0 {
					t.Fatalf("available form failed: inspect=%v run=%v runs=%d diagnostics=%+v", inspectErr, runErr, runs, result.Diagnostics)
				}
				return
			}
			if inspectErr == nil || runErr == nil || runs != 0 || result.Truncated || inspectReport.Truncated || runReport.Truncated {
				t.Fatalf("inspect=%v run=%v runs=%d truncation=%t/%t/%t", inspectErr, runErr, runs, result.Truncated, inspectReport.Truncated, runReport.Truncated)
			}
			for _, diagnostics := range [][]cli.Diagnostic{result.Diagnostics, inspectReport.Diagnostics, runReport.Diagnostics} {
				if len(diagnostics) != 1 || diagnostics[0].Code != tc.code || diagnostics[0].Declaration != want || diagnostics[0].Replacement != nil || diagnostics[0].Command != schema.Root {
					t.Errorf("diagnostics=%+v want %v on %+v", diagnostics, tc.code, want)
				}
			}
		})
	}
}

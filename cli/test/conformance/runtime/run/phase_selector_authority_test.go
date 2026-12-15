package conformance

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

// A grammar-profile selector resolves once at the early selection frontier.
// An invocation default admitted later may not replace the value that already
// selected the grammar profile.
func TestLateProfileSupplyDoesNotReplaceSelectionAuthority(t *testing.T) {
	t.Parallel()
	type config struct{ Mode string }
	domain := cli.Value.Domain(cli.Value.Assign[string](), func(builder *cli.ValueDomainBuilder[string]) {
		builder.Value("a", "a")
		builder.Value("b", "b")
	})
	var selector cli.Destination[config, string]
	definition := cli.Definition[config]{
		Name: "profile-phase",
		Help: cli.HelpConfig{Disabled: true},
		Declare: func(root *cli.CommandBuilder[config]) {
			selector = root.Values.Value(&root.Config.Mode, domain)
			root.Values.Default(selector, "a")
			root.Profiles.Switch(selector, func(cases *cli.GrammarProfileCases[config, string]) {
				cases.Case("a", func(*cli.CommandBuilder[config]) {})
				cases.Case("b", func(*cli.CommandBuilder[config]) {})
			})
		},
	}
	app := clitest.Compile(t, definition)

	clitest.Inspect(t.Context(), app, cli.InspectionRequest{}).Require(t,
		clitest.InspectionReady(),
		clitest.RootCommand().ValueAt(0).Resolved(),
		clitest.RootCommand().ValueAt(0).Text("a"),
	)

	late := cli.DefaultsFor[config](func(_ context.Context, supply *cli.DefaultSupply[config]) error {
		supply.Set(selector, "b")
		return nil
	})
	_, err := app.Inspect(t.Context(), cli.InspectionRequest{Defaults: []cli.DefaultProvider{late}})
	if err == nil {
		t.Fatal("late profile-selector supply was admitted")
	}
	clitest.Diagnostics(err).Require(t, clitest.Diagnostic(cli.DiagnosticDefaultSupplyFailure).Present())
}

// The locale selector has the same once-resolved early authority. A late Set
// or Load must neither change the typed selector value nor execute its loader.
func TestLateLocaleSelectorSupplyDoesNotReplaceSelectionAuthority(t *testing.T) {
	t.Parallel()
	for _, mode := range []string{"set", "load", "host-override-with-supply", "ordinary-default"} {
		t.Run(mode, func(t *testing.T) {
			t.Parallel()
			type config struct {
				Locale, Other string
				Effective     cli.Locale
			}
			var selector, other cli.Destination[config, string]
			var got config
			calls, loaderCalls := 0, 0
			definition := cli.Definition[config]{
				Name: "locale-phase",
				Declare: func(root *cli.CommandBuilder[config]) {
					selector = root.Values.String(&root.Config.Locale)
					root.Values.Default(selector, "en")
					root.Flags.ValueFor(selector).LocaleSelector().Occurrences(cli.Count.Optional()).Long("locale")
					other = root.Values.String(&root.Config.Other)
					root.Values.Default(other, "first")
					root.Access.Locale(&root.Config.Effective)
				},
				Run: func(_ context.Context, cfg *config) error {
					calls++
					got = *cfg
					return nil
				},
			}
			app := clitest.Compile(t, definition)
			request := cli.RunRequest{}
			if mode == "host-override-with-supply" {
				request.Locale = "de"
			}
			request.Defaults = []cli.DefaultProvider{cli.DefaultsFor[config](func(_ context.Context, supply *cli.DefaultSupply[config]) error {
				switch mode {
				case "set", "host-override-with-supply":
					supply.Set(selector, "fr")
				case "load":
					supply.Load(selector, func(context.Context) (string, error) {
						loaderCalls++
						return "fr", nil
					})
				case "ordinary-default":
					supply.Set(other, "second")
				}
				return nil
			})}

			err := app.Run(t.Context(), request)
			if mode == "set" || mode == "load" || mode == "host-override-with-supply" {
				if err == nil {
					t.Fatalf("late locale selector supply was admitted: %+v", got)
				}
				clitest.Diagnostics(err).Require(t, clitest.Diagnostic(cli.DiagnosticDefaultSupplyFailure).Present())
				if calls != 0 || loaderCalls != 0 {
					t.Fatalf("rejected selector supply ran handler/loader: calls=%d loader=%d", calls, loaderCalls)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			wantEffective := cli.Locale("en")
			if request.Locale != "" {
				wantEffective = request.Locale
			}
			wantOther := "first"
			if mode == "ordinary-default" {
				wantOther = "second"
			}
			if calls != 1 || loaderCalls != 0 || got.Locale != "en" || got.Effective != wantEffective || got.Other != wantOther {
				t.Fatalf("selector custody = %+v calls=%d loader=%d, want selector en effective %q other %q",
					got, calls, loaderCalls, wantEffective, wantOther)
			}
		})
	}
}
